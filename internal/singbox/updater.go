package singbox

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/st5v5-ran4i11/Skibidi_toilet_VPN/internal/config"
	"go.uber.org/zap"
)

const (
	// DefaultGithubRepo — default upstream sing-box-lx repo.
	DefaultGithubRepo = "Leadaxe/sing-box-lx"
	// DefaultReleaseTagPrefix — default prefix for release tags.
	DefaultReleaseTagPrefix = "v"
	// DefaultCheckIntervalHours — default interval for checks (7 days).
	DefaultCheckIntervalHours = 168
	// WindowsPlatform — Windows x64 platform identifier.
	WindowsPlatform = "windows-amd64"
	// CacheFilename — file for storing last check info.
	CacheFilename = "singbox-updater-cache.json"
)

// CacheData — cached update check data.
type CacheData struct {
	LastChecked   time.Time `json:"last_checked"`
	LocalVersion  string    `json:"local_version"`
	RemoteVersion string    `json:"remote_version"`
	UpdateNeeded  bool      `json:"update_needed"`
}

// UpdateReport — report from update check/apply.
type UpdateReport struct {
	LocalVersion  string
	RemoteVersion string
	LocalSHA256   string
	RemoteSHA256  string
	UpdateNeeded  bool
	Downloaded    bool
	Applied       bool
	Error         error
}

// Updater — sing-box-lx updater.
type Updater struct {
	cfg      config.SingBoxUpdaterSettings
	logger   *zap.Logger
	cacheDir string
}

// ExePath returns the managed sing-box executable path.
func (u *Updater) ExePath() string {
	return filepath.Join(u.cacheDir, "..", "..", "tools", "sing-box-lx", "sing-box.exe")
}

// ExeMissing reports whether the managed sing-box executable is absent.
func (u *Updater) ExeMissing() bool {
	_, err := os.Stat(u.ExePath())
	return os.IsNotExist(err)
}

// NewUpdater creates new sing-box-lx updater.
func NewUpdater(cfg config.SingBoxUpdaterSettings, logger *zap.Logger, cacheDir string) *Updater {
	if cfg.GithubRepo == "" {
		cfg.GithubRepo = DefaultGithubRepo
	}
	if cfg.ReleaseTagPrefix == "" {
		cfg.ReleaseTagPrefix = DefaultReleaseTagPrefix
	}
	if cfg.CheckIntervalHours == 0 {
		cfg.CheckIntervalHours = DefaultCheckIntervalHours
	}

	return &Updater{
		cfg:      cfg,
		logger:   logger,
		cacheDir: cacheDir,
	}
}

// CheckIfNeeded checks for updates if needed (respecting interval and cache).
func (u *Updater) CheckIfNeeded(ctx context.Context) (*UpdateReport, error) {
	// Check cache first
	cache, err := u.loadCache()
	if err != nil {
		u.logger.Warn("failed to load updater cache", zap.Error(err))
		cache = &CacheData{}
	}

	// Skip cache check if not needed; a missing exe invalidates any cache.
	if !u.cfg.SkipCache && !u.shouldCheck(cache) && !u.ExeMissing() {
		u.logger.Info("skipping sing-box update check (cache still valid)")
		return u.makeReportFromCache(cache), nil
	}

	// Check for updates
	report, err := u.CheckForUpdates(ctx)
	if err != nil {
		return report, err
	}

	// Update cache
	if err := u.saveCache(report); err != nil {
		u.logger.Warn("failed to save updater cache", zap.Error(err))
	}

	return report, nil
}

// CheckForUpdates checks for sing-box-lx updates.
func (u *Updater) CheckForUpdates(ctx context.Context) (*UpdateReport, error) {
	u.logger.Info("checking for sing-box-lx updates")

	// Get latest release info
	tag, err := u.getLatestReleaseTag(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get latest release tag: %w", err)
	}

	// Parse version from tag
	version := strings.TrimPrefix(tag, u.cfg.ReleaseTagPrefix)
	report := &UpdateReport{
		RemoteVersion: version,
	}

	// Get local version
	localVersion, localSHA, err := u.getLocalVersion()
	if err != nil {
		if os.IsNotExist(err) {
			// sing-box.exe отсутствует — скачиваем последнюю версию.
			report.UpdateNeeded = true
		} else {
			report.Error = fmt.Errorf("failed to get local version: %w", err)
			return report, nil
		}
	} else {
		report.LocalVersion = localVersion
		report.LocalSHA256 = localSHA
		report.UpdateNeeded = u.versionLessThan(localVersion, version)
	}

	// Get remote SHA256
	if report.UpdateNeeded {
		remoteSHA, err := u.getRemoteSHA256(ctx, tag)
		if err != nil {
			report.Error = fmt.Errorf("failed to get remote SHA256: %w", err)
			return report, nil
		}
		report.RemoteSHA256 = remoteSHA

		u.logger.Info("sing-box update check result",
			zap.String("local", localVersion),
			zap.String("remote", version),
			zap.String("local_sha", localSHA),
			zap.String("remote_sha", remoteSHA),
			zap.Bool("needed", report.UpdateNeeded))
	}

	return report, nil
}

// DownloadAndApply downloads and applies update if needed.
func (u *Updater) DownloadAndApply(ctx context.Context, report *UpdateReport) (*UpdateReport, error) {
	if !report.UpdateNeeded {
		u.logger.Info("no sing-box update needed")
		return report, nil
	}

	u.logger.Info("downloading sing-box update",
		zap.String("version", report.RemoteVersion),
		zap.String("sha256", report.RemoteSHA256))

	// Download zip
	zipPath, err := u.downloadRelease(ctx, report.RemoteVersion)
	if err != nil {
		report.Error = fmt.Errorf("failed to download release: %w", err)
		return report, nil
	}
	defer os.Remove(zipPath)

	// Verify SHA256
	actualSHA, err := u.computeFileSHA256(zipPath)
	if err != nil {
		report.Error = fmt.Errorf("failed to compute downloaded SHA256: %w", err)
		return report, nil
	}

	if actualSHA != report.RemoteSHA256 {
		report.Error = fmt.Errorf("SHA256 mismatch: expected %s, got %s", report.RemoteSHA256, actualSHA)
		return report, nil
	}

	// Extract and apply
	if err := u.extractAndApply(zipPath); err != nil {
		report.Error = fmt.Errorf("failed to apply update: %w", err)
		return report, nil
	}

	report.Downloaded = true
	report.Applied = true

	u.logger.Info("sing-box update applied successfully",
		zap.String("version", report.RemoteVersion))

	return report, nil
}

// getLatestReleaseTag gets latest release tag from GitHub.
func (u *Updater) getLatestReleaseTag(ctx context.Context) (string, error) {
	url := fmt.Sprintf("https://api.github.com/repos/%s/releases/latest", u.cfg.GithubRepo)

	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return "", err
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("GitHub API error: %s", resp.Status)
	}

	// Parse JSON response (simple tag extraction)
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}

	// Extract tag from JSON (simple regex)
	tagRegex := `"tag_name":\s*"([^"]+)"`
	re := regexp.MustCompile(tagRegex)
	matches := re.FindSubmatch(body)
	if len(matches) < 2 {
		return "", fmt.Errorf("no tag found in response")
	}

	return string(matches[1]), nil
}

// GetCurrentVersion returns the local sing-box version (without network request).
func (u *Updater) GetCurrentVersion() (string, string, error) {
	localVersion, localSHA, err := u.getLocalVersion()
	if err != nil {
		return "", "", err
	}
	return localVersion, localSHA, nil
}
func (u *Updater) getLocalVersion() (string, string, error) {
	// Find sing-box executable path
	singBoxPath := u.ExePath()

	if _, err := os.Stat(singBoxPath); os.IsNotExist(err) {
		return "", "", fmt.Errorf("sing-box not found at %s: %w", singBoxPath, err)
	}

	// Get file info for version (modification time as version)
	info, err := os.Stat(singBoxPath)
	if err != nil {
		return "", "", err
	}

	version := info.ModTime().Format("20060102-150405") // Simple version from timestamp
	sha256, err := u.computeFileSHA256(singBoxPath)
	if err != nil {
		return "", "", err
	}

	return version, sha256, nil
}

// getRemoteSHA256 gets SHA256 for specific file from release.
func (u *Updater) getRemoteSHA256(ctx context.Context, tag string) (string, error) {
	url := fmt.Sprintf("https://github.com/%s/releases/download/%s/SHA256SUMS", u.cfg.GithubRepo, tag)

	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return "", err
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("SHA256SUMS download failed: %s", resp.Status)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}

	// Parse SHA256SUMS for windows-amd64 file
	expectedFile := fmt.Sprintf("sing-box-%s-%s.zip", tag, WindowsPlatform)
	re := regexp.MustCompile(fmt.Sprintf(`^([a-f0-9]{64})\s+%s$`, expectedFile))
	matches := re.FindStringSubmatch(string(body))
	if len(matches) < 2 {
		return "", fmt.Errorf("SHA256 for %s not found in SHA256SUMS", expectedFile)
	}

	return matches[1], nil
}

// downloadRelease downloads release zip file.
func (u *Updater) downloadRelease(ctx context.Context, version string) (string, error) {
	url := fmt.Sprintf("https://github.com/%s/releases/download/%s/sing-box-%s-%s.zip",
		u.cfg.GithubRepo, version, version, WindowsPlatform)

	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return "", err
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("download failed: %s", resp.Status)
	}

	// Create temp file
	tmpFile := filepath.Join(os.TempDir(), fmt.Sprintf("sing-box-update-%s.zip", version))
	out, err := os.Create(tmpFile)
	if err != nil {
		return "", err
	}
	defer out.Close()

	// Copy response to file
	_, err = io.Copy(out, resp.Body)
	if err != nil {
		return "", err
	}

	return tmpFile, nil
}

// computeFileSHA256 computes SHA256 hash of file.
func (u *Updater) computeFileSHA256(filePath string) (string, error) {
	file, err := os.Open(filePath)
	if err != nil {
		return "", err
	}
	defer file.Close()

	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		return "", err
	}

	return hex.EncodeToString(hash.Sum(nil)), nil
}

// extractAndApply extracts zip and applies update.
func (u *Updater) extractAndApply(zipPath string) error {
	// Create target directory
	targetDir := filepath.Join(u.cacheDir, "..", "..", "tools", "sing-box-lx")
	if err := os.MkdirAll(targetDir, 0755); err != nil {
		return err
	}

	// Open zip file
	zipReader, err := os.Open(zipPath)
	if err != nil {
		return err
	}
	defer zipReader.Close()

	zipFile, err := zip.NewReader(zipReader, 0)
	if err != nil {
		return err
	}

	// Extract files
	for _, file := range zipFile.File {
		if file.FileInfo().IsDir() {
			continue
		}

		// Extract only sing-box.exe and libcronet.dll
		if file.Name != "sing-box.exe" && file.Name != "libcronet.dll" {
			continue
		}

		// Create target file
		targetPath := filepath.Join(targetDir, file.Name)
		outFile, err := os.Create(targetPath)
		if err != nil {
			return err
		}

		// Copy file content
		fileReader, err := file.Open()
		if err != nil {
			outFile.Close()
			return err
		}

		_, err = io.Copy(outFile, fileReader)
		outFile.Close()
		fileReader.Close()

		if err != nil {
			return err
		}

		// Set permissions
		if err := os.Chmod(targetPath, 0755); err != nil {
			return err
		}
	}

	return nil
}

// shouldCheck checks if update check is needed.
func (u *Updater) shouldCheck(cache *CacheData) bool {
	if cache.LastChecked.IsZero() {
		return true
	}

	interval := time.Duration(u.cfg.CheckIntervalHours) * time.Hour
	return time.Since(cache.LastChecked) >= interval
}

// versionLessThan compares version strings (simple numeric comparison).
func (u *Updater) versionLessThan(a, b string) bool {
	// Simple version comparison (works for dates like 20240101-150405)
	return a < b
}

// loadCache loads update check cache.
func (u *Updater) loadCache() (*CacheData, error) {
	cachePath := filepath.Join(u.cacheDir, CacheFilename)
	data, err := os.ReadFile(cachePath)
	if err != nil {
		if os.IsNotExist(err) {
			return &CacheData{}, nil
		}
		return nil, err
	}

	var cache CacheData
	if err := json.Unmarshal(data, &cache); err != nil {
		return nil, err
	}

	return &cache, nil
}

// saveCache saves update check cache.
func (u *Updater) saveCache(report *UpdateReport) error {
	cachePath := filepath.Join(u.cacheDir, CacheFilename)
	cache := CacheData{
		LastChecked:   time.Now(),
		LocalVersion:  report.LocalVersion,
		RemoteVersion: report.RemoteVersion,
		UpdateNeeded:  report.UpdateNeeded,
	}

	data, err := json.Marshal(cache)
	if err != nil {
		return err
	}

	return os.WriteFile(cachePath, data, 0644)
}

// makeReportFromCache creates report from cache.
func (u *Updater) makeReportFromCache(cache *CacheData) *UpdateReport {
	return &UpdateReport{
		LocalVersion:  cache.LocalVersion,
		RemoteVersion: cache.RemoteVersion,
		UpdateNeeded:  cache.UpdateNeeded,
	}
}
