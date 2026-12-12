package deep

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/st5v5-ran4i11/Skibidi_toilet_VPN/internal/config"
	"github.com/st5v5-ran4i11/Skibidi_toilet_VPN/internal/core"
	"github.com/st5v5-ran4i11/Skibidi_toilet_VPN/internal/logger"
	"github.com/st5v5-ran4i11/Skibidi_toilet_VPN/internal/model" // ПОДКЛЮЧЕНО
	"github.com/st5v5-ran4i11/Skibidi_toilet_VPN/internal/platform"
	"github.com/st5v5-ran4i11/Skibidi_toilet_VPN/internal/progress"

	"go.uber.org/zap"
)

type DeepChecker struct {
	Binary         string
	WorkDir        string
	Workers        int
	Timeout        time.Duration
	ActiveServices map[string]string
	cfg            *config.ProfileSettings
}

func NewDeepChecker(
	binary string,
	workDir string,
	workers int,
	timeout time.Duration,
	services map[string]string,
	cfg *config.ProfileSettings,
) *DeepChecker {
	if workers < 1 {
		workers = 1
	}

	if timeout <= 0 {
		timeout = 30 * time.Second
	}

	return &DeepChecker{
		Binary:         binary,
		WorkDir:        workDir,
		Workers:        workers,
		Timeout:        timeout,
		ActiveServices: services,
		cfg:            cfg,
	}
}

// StreamDeepCheck принимает поток нод и проверяет их параллельно.
// ИСПРАВЛЕНО: Сигнатура метода переведена на типы из пакета model.
// Опциональный аргумент pool позволяет синхронизировать воркеры через
// динамический общий SharedPool — слоты перераспределяются между TCP и DEEP.
func (d *DeepChecker) StreamDeepCheck(
	ctx context.Context,
	in <-chan model.NodeInfo,
	pm *progress.Manager,
	pool *SharedPool, // опциональный: динамический общий пул слотов
	gate ...core.Gate,
) <-chan model.FinalResult {
	var pauseGate core.Gate
	if len(gate) > 0 {
		pauseGate = gate[0]
	}
	workers := d.Workers
	if workers < 1 {
		workers = 1
	}

	out := make(chan model.FinalResult, workers)
	var wg sync.WaitGroup

	if pm != nil {
		pm.SetWorkers("DEEP CHECK", workers)
		pm.StartStage("DEEP CHECK")
	}

	for i := 0; i < workers; i++ {
		wg.Add(1)

		go func() {
			defer wg.Done()

			for {
				select {
				case <-ctx.Done():
					return

				case node, ok := <-in:
					if !ok {
						return
					}

					if pauseGate != nil && pauseGate.Wait(ctx) != nil {
						return
					}

					// Динамический общий пул слотов (если передан).
					if pool != nil {
						if pool.Acquire(ctx) != nil {
							return
						}
					}

					result := d.AdvancedCheck(ctx, node)

					if pool != nil {
						pool.Put()
					}

					if pm != nil {
						if result.Alive {
							pm.Success("DEEP CHECK")

							// Подсчёт прошедших нод по каждому сервису.
							for svc := range result.SuccessServices {
								pm.ServiceSuccess("DEEP CHECK", svc)
							}
						} else {
							pm.Fail("DEEP CHECK")
						}
					}

					select {
					case <-ctx.Done():
						return

					case out <- result:
					}
				}
			}
		}()
	}

	go func() {
		wg.Wait()
		if pm != nil {
			pm.Complete("DEEP CHECK")
		}
		close(out)
	}()

	return out
}

// AdvancedCheck запускает отдельный sing-box для одной ноды.
// ИСПРАВЛЕНО: Сигнатура метода переведена на типы из пакета model
func (d *DeepChecker) AdvancedCheck(
	parentCtx context.Context,
	node model.NodeInfo,
) model.FinalResult {
	result := model.FinalResult{
		Node:            node,
		SuccessServices: make(map[string]bool),
	}

	if parentCtx.Err() != nil {
		result.Error = parentCtx.Err()
		return result
	}

	if len(d.ActiveServices) == 0 {
		result.Error = errors.New("no active services configured")
		return result
	}

	port, err := reservePort()
	if err != nil {
		result.Error = fmt.Errorf("allocate proxy port: %w", err)
		return result
	}
	defer releasePort(port)

	// ============================================================
	// Генерация полного sing-box config
	// ============================================================
	configBytes, err := MarshalSingBoxConfig(node, port)
	if err != nil {
		result.Error = err

		if logger.Log != nil {
			logger.Log.Warn(
				"Пропуск невалидной прокси-ноды",
				zap.String("protocol", node.Protocol),
				zap.String("host", node.Host),
				zap.Error(err),
			)
		}

		return result
	}

	// ============================================================
	// Отдельный config файл для конкретной проверки
	// ============================================================
	if err := os.MkdirAll(d.WorkDir, 0755); err != nil {
		result.Error = fmt.Errorf("create sing-box workdir: %w", err)
		return result
	}

	configFile, err := os.CreateTemp(d.WorkDir, "deep-singbox-*.json")
	if err != nil {
		result.Error = fmt.Errorf("create sing-box config: %w", err)
		return result
	}

	configPath := configFile.Name()
	defer func() {
		_ = os.Remove(configPath)
	}()

	if _, err := configFile.Write(configBytes); err != nil {
		_ = configFile.Close()
		result.Error = fmt.Errorf("write sing-box config: %w", err)
		return result
	}

	if err := configFile.Close(); err != nil {
		result.Error = fmt.Errorf("close sing-box config: %w", err)
		return result
	}

	configPath, err = filepath.Abs(configPath)
	if err != nil {
		result.Error = fmt.Errorf("resolve config path: %w", err)
		return result
	}

	// ============================================================
	// Контекст жизни одной проверки
	// ============================================================
	timeout := d.Timeout
	if timeout <= 0 {
		timeout = 30 * time.Second
	}

	cmdCtx, cmdCancel := context.WithTimeout(parentCtx, timeout)
	defer cmdCancel()

	// ============================================================
	// Запуск sing-box
	// ============================================================
	cmd := exec.CommandContext(cmdCtx, d.Binary, "run", "-c", configPath)
	cmd.Dir = d.WorkDir

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	output := func() string { return stdout.String() + "\n" + stderr.String() }

	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: 0x08000000,
	}

	if err := cmd.Start(); err != nil {
		result.Error = fmt.Errorf("start sing-box: %w", err)
		return result
	}

	// Track the child PID so a backend shutdown can force-kill any sing-box
	// that outlives its check (leaked/orphaned), independent of the per-check
	// defer below.
	childPid := 0
	if cmd.Process != nil {
		childPid = cmd.Process.Pid
		platform.TrackProcess(childPid)
	}

	defer func() {
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
		_ = cmd.Wait()
		platform.UntrackProcess(childPid)
	}()

	// ============================================================
	// Ожидание локального proxy
	// ============================================================
	// 2с вместо 4с: живой proxy поднимается за <1с, а мёртвые ноды
	// съедают только это окно — хвост прогона срезается вдвое.
	proxyReady := waitProxy(cmdCtx, port, 2*time.Second)

	if !proxyReady {
		logOutput := strings.TrimSpace(output())

		if cmdCtx.Err() != nil {
			result.Error = fmt.Errorf("sing-box context ended: %w", cmdCtx.Err())
			return result
		}

		if logOutput != "" {
			result.Error = fmt.Errorf("sing-box proxy startup failed: %s", logOutput)
		} else {
			result.Error = errors.New("sing-box proxy startup timeout")
		}

		if logger.Log != nil {
			logger.Log.Debug(
				"sing-box не поднял proxy",
				zap.String("host", node.Host),
				zap.String("protocol", node.Protocol),
				zap.String("config", configPath),
				zap.Error(result.Error),
			)
		}

		return result
	}

	// ============================================================
	// HTTP-клиент через локальный mixed proxy
	// ============================================================
	proxyURL := fmt.Sprintf("http://127.0.0.1:%d", port)
	serviceTimeout := 5 * time.Second

	if remaining := time.Until(time.Now().Add(timeout)); remaining > 0 && remaining < serviceTimeout {
		serviceTimeout = remaining
	}

	client := newProxyClient(proxyURL, serviceTimeout)
	defer client.CloseIdleConnections()

	// ============================================================
	// Проверка сервисов
	// ============================================================
	var (
		runsPerService = d.cfg.DeepRequestsPerService
		minSuccessRate = d.cfg.DeepMinSuccessRate
	)

	var (
		totalLatency    time.Duration
		successRequests int
		totalRequests   int
		mu              sync.Mutex
		serviceWG       sync.WaitGroup
	)

	localSuccessMap := make(map[string]bool)

	// Лимит параллелизма сервисов: ноды со 100 сервисами не должны
	// грузить один sing-box сотней соединений одновременно.
	const serviceConcurrency = 8
	serviceSem := make(chan struct{}, serviceConcurrency)

	for serviceName, serviceURL := range d.ActiveServices {
		serviceName := serviceName
		serviceURL := serviceURL

		serviceSem <- struct{}{}
		serviceWG.Add(1)
		go func() {
			defer serviceWG.Done()
			defer func() { <-serviceSem }()

			var (
				serviceLatency   time.Duration
				serviceSuccesses int
			)

			for i := 0; i < runsPerService; i++ {
				if cmdCtx.Err() != nil {
					return
				}

				ok, latency := checkService(cmdCtx, client, serviceURL)

				mu.Lock()
				totalRequests++
				if ok {
					successRequests++
					serviceSuccesses++
					serviceLatency += latency
				}
				mu.Unlock()

				if !ok && runsPerService > 1 {
					// Продолжаем остальные запросы для оценки стабильности
				} else if !ok && runsPerService == 1 {
					return
				}

				select {
				case <-cmdCtx.Done():
					return
				case <-time.After(50 * time.Millisecond):
				}
			}

			// Проверяем порог стабильности для сервиса
			serviceRate := float64(serviceSuccesses) / float64(runsPerService)
			if serviceRate >= minSuccessRate && serviceSuccesses > 0 {
				mu.Lock()
				totalLatency += serviceLatency
				localSuccessMap[serviceName] = true
				mu.Unlock()
			}
		}()
	}

	serviceWG.Wait()

	mu.Lock()
	for serviceName, ok := range localSuccessMap {
		if ok {
			result.SuccessServices[serviceName] = true
		}
	}

	if totalRequests > 0 {
		result.SuccessRate = float64(successRequests) / float64(totalRequests)
	}

	// AllServices: нода прошла все выбранные сервисы (ключи SuccessServices
	// ⊆ ключей ActiveServices, поэтому равенство длин = полное покрытие).
	// Используется для общих пулов mobile/home.
	result.AllServices = len(d.ActiveServices) > 0 && len(result.SuccessServices) == len(d.ActiveServices)

	if successRequests > 0 {
		result.Alive = true
		result.Latency = totalLatency / time.Duration(successRequests)
		result.StabilityScore = int(result.SuccessRate * 100)

		serviceBonus := len(result.SuccessServices) * 50
		result.Score = CalculateScore(result.Latency) + result.StabilityScore + serviceBonus
	}
	mu.Unlock()

	if result.Alive {
		return result
	}

	logOutput := strings.TrimSpace(output())
	if logOutput != "" {
		result.Error = fmt.Errorf("all services failed; sing-box: %s", logOutput)
	} else if cmdCtx.Err() != nil {
		result.Error = cmdCtx.Err()
	} else {
		result.Error = errors.New("all services failed")
	}

	return result
}
