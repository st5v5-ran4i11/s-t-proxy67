package config

import (
	"errors"
	"os"
	"strings"

	"gopkg.in/yaml.v3"
)

type ProfileSettings struct {
	ParseWorkers          int      `yaml:"parser_workers"`
	FetcherWorkers        int      `yaml:"fetcher_workers"`
	TCPWorkers            int      `yaml:"tcp_workers"`
	TCPTimeoutMs          int      `yaml:"tcp_timeout_ms"`
	DeepNodesParallel     int      `yaml:"deep_nodes_parallel"`
	DeepTimeoutSec        int      `yaml:"deep_timeout_sec"`
	DeepRequestsPerService int      `yaml:"deep_requests_per_service"`
	DeepMinSuccessRate    float64  `yaml:"deep_min_success_rate"`
	MaxOutputLimit        int      `yaml:"max_output_limit"`
	StableOutputLimit     int      `yaml:"stable_output_limit"`
	EnabledServices       []string `yaml:"enabled_services"`
}

// TVSettings управляет генерацией tv.txt (только YouTube, только домашний режим).
type TVSettings struct {
	Enabled bool `yaml:"enabled"`
}

// SingBoxUpdaterSettings управляет авто‑проверкой и авто‑обновлением sing‑box‑lx.
type SingBoxUpdaterSettings struct {
	// AutoCheck — включить проверку обновлений при запуске.
	AutoCheck bool `yaml:"auto_check_singbox_update"`

	// GithubRepo — репозиторий sing-box-lx (GitHub).
	GithubRepo string `yaml:"github_repo"`

	// ReleaseTagPrefix — префикс тега релиза (обычно "v").
	ReleaseTagPrefix string `yaml:"release_tag_prefix"`

	// CheckIntervalHours — интервал проверки в часах (0 = каждый запуск).
	CheckIntervalHours int `yaml:"check_interval_hours"`

	// SkipCache — игнорировать кэш и проверять каждый раз.
	SkipCache bool `yaml:"skip_cache"`
}

// AWGSettings управляет генерацией AmneziaWG/WARP-нод и записью в файлы сервисов.
type AWGSettings struct {
	// Enabled — включить генерацию WARP-AWG-комбинаций в пайплайн проверки.
	Enabled bool `yaml:"enabled"`

	// Modes — какие версии AmneziaWG генерировать (awg2, awg3, awg31).
	// Если пусто — все три.
	Modes []string `yaml:"modes"`

	// DNSIDs — какие DNS-пресеты (cloudflare, google, yandex, yandex_safe, adguard, quad9, comss_one, malw_link).
	// Если пусто — все.
	DNSIDs []string `yaml:"dns_ids"`

	// CPS — какие CPS-протоколы (static, sip, stun, dns).
	// Если пусто — все.
	CPS []string `yaml:"cps"`

	// CPS5 — варианты: добавлять ли I2..I5 pre-handshake пакеты.
	// Если пусто — оба (true и false).
	CPS5 []bool `yaml:"cps5"`

	// WARPUDPPorts — какие WARP UDP-порты.
	// Если пусто — стандартные 6.
	WARPPorts []int `yaml:"warp_ports"`

	// Services — в файлы каких сервисов записывать AWG-ноды (подмножество AllServices).
	// Если пусто — AWG-ноды пишутся во все активные сервисы.
	Services []string `yaml:"services"`
}

type Config struct {
	App struct {
		Name    string `yaml:"name"`
		Version string `yaml:"version"`
	} `yaml:"app"`

	Paths struct {
		Data   string `yaml:"data"`
		Logs   string `yaml:"logs"`
		Output string `yaml:"output"`
	} `yaml:"paths"`

	NetworkMode        string            `yaml:"network_mode"`
	RunShareServer     bool              `yaml:"run_share_server"`
	CheckMode          string            `yaml:"check_mode"` // light | full
	LightMinPerService int               `yaml:"light_min_per_service"`
	LightMaxSources    int               `yaml:"light_max_sources"`
	Weights            WeightsSettings   `yaml:"weights"`
	TV                 TVSettings        `yaml:"tv"`
	AWG                AWGSettings       `yaml:"awg"`
	SingBoxUpdater     SingBoxUpdaterSettings `yaml:"singbox_updater"`
	AllServices        map[string]string `yaml:"all_services"`

	Fetcher struct {
		Timeout    int    `yaml:"timeout"`
		RawPath    string `yaml:"raw_path"`
		OutputFile string `yaml:"output_file"`
	} `yaml:"fetcher"`

	HomeProfile   ProfileSettings `yaml:"home_profile"`
	MobileProfile ProfileSettings `yaml:"mobile_profile"`
}

// WeightsSettings настраивает систему весов источников: если ноды источника
// прошли проверку, вес умножается на SuccessFactor за каждую рабочую ноду
// (насыщая экспонента, клампится в [MinWeight, MaxWeight]); на FailFactor —
// если ни одна не прошла, и на UnavailableFactor — если источник был
// недоступен. Веса хранятся в data/source_weights.json и задают порядок
// обхода источников (лучшие проверяются раньше).
type WeightsSettings struct {
	SuccessFactor     float64 `yaml:"success_factor"`
	FailFactor        float64 `yaml:"fail_factor"`
	UnavailableFactor float64 `yaml:"unavailable_factor"`
	MinWeight         float64 `yaml:"min_weight"`
	MaxWeight         float64 `yaml:"max_weight"`
}

func (w *WeightsSettings) normalize() {
	if w.SuccessFactor <= 1 {
		w.SuccessFactor = 1.01
	}
	if w.FailFactor <= 0 || w.FailFactor >= 1 {
		w.FailFactor = 0.7
	}
	if w.UnavailableFactor <= 0 || w.UnavailableFactor >= 1 {
		w.UnavailableFactor = 0.2
	}
	if w.MinWeight <= 0 {
		w.MinWeight = 0.05
	}
	if w.MaxWeight <= w.MinWeight {
		w.MaxWeight = 5.0
	}
}

func (c *Config) GetActiveProfile() ProfileSettings {
	if c.NetworkMode == "mobile" {
		return c.MobileProfile
	}
	return c.HomeProfile
}

// GetProfile возвращает профиль для указанного режима (home или mobile).
func (c *Config) GetProfile(mode string) ProfileSettings {
	if strings.EqualFold(strings.TrimSpace(mode), "mobile") {
		return c.MobileProfile
	}
	return c.HomeProfile
}

// IsLightMode reports whether the light check mode is active.
func (c *Config) IsLightMode() bool {
	return c.CheckMode == "light"
}

// SubscriptionsDir returns the per-mode output subdirectory name under
// output/: "light" or "full".
func (c *Config) SubscriptionsDir() string {
	if c.IsLightMode() {
		return "light"
	}
	return "full"
}

// EffectiveLightTarget returns the per-service node target for light mode
// (always >= 1).
func (c *Config) EffectiveLightTarget() int {
	if c.LightMinPerService < 1 {
		return 5
	}
	return c.LightMinPerService
}

// EffectiveLightMaxSources returns how many top-weighted sources light mode
// fetches and checks (always >= 1).
func (c *Config) EffectiveLightMaxSources() int {
	if c.LightMaxSources < 1 {
		return 10
	}
	return c.LightMaxSources
}

// GetDeepWorkersCount вычисляет воркеры с ограничением сверху (Максимум 25 процессов),
// чтобы защитить операционную систему от исчерпания сокетов и сетевых дескрипторов.
func (c *Config) GetDeepWorkersCount() int {
	profile := c.GetActiveProfile()
	count := profile.DeepNodesParallel

	// Один Deep Check уже проверяет все включённые сервисы параллельно
	// внутри одного sing-box процесса, поэтому умножать число процессов
	// на количество сервисов больше нельзя.
	if count > 25 {
		return 25
	}
	if count <= 0 {
		return 4
	}
	return count
}

// normalizeProfile устанавливает дефолтные значения для параметров проверки.
func (c *Config) normalizeProfile(p *ProfileSettings) {
	if p.DeepRequestsPerService <= 0 {
		p.DeepRequestsPerService = 1
	}
	if p.DeepMinSuccessRate <= 0 {
		p.DeepMinSuccessRate = 1.0
	}
}

// Validate проверяет критически важные параметры на нулевые значения,
// предотвращая деление на ноль и бесконечные циклы в конвейере.
func (c *Config) Validate() error {
	p := c.GetActiveProfile()
	if p.ParseWorkers <= 0 || p.FetcherWorkers <= 0 || p.TCPWorkers <= 0 {
		return errors.New("критическая ошибка конфигурации: число воркеров (parser/fetcher/tcp) должно быть больше 0")
	}
	if p.TCPTimeoutMs <= 0 {
		return errors.New("критическая ошибка конфигурации: tcp_timeout_ms не может быть равен нулю")
	}
	if p.DeepTimeoutSec <= 0 {
		return errors.New("критическая ошибка конфигурации: deep_timeout_sec не может быть равен нулю")
	}
	if len(p.EnabledServices) == 0 {
		return errors.New("критическая ошибка конфигурации: должен быть включён хотя бы один сервис для Deep Check")
	}
	for _, service := range p.EnabledServices {
		if _, ok := c.AllServices[service]; !ok {
			return errors.New("критическая ошибка конфигурации: неизвестный сервис: " + service)
		}
	}
	return nil
}

func Load(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var cfg Config
	err = yaml.Unmarshal(data, &cfg)
	if err != nil {
		return nil, err
	}

	// Запускаем валидацию данных сразу после чтения
	if err := cfg.Validate(); err != nil {
		return nil, err
	}

	if cfg.CheckMode != "light" {
		cfg.CheckMode = "full"
	}
	if cfg.LightMinPerService < 1 {
		cfg.LightMinPerService = 5
	}
	if cfg.LightMaxSources < 1 {
		cfg.LightMaxSources = 10
	}
	// AWG дефолты: если поля не заданы — используем полные наборы.
	if cfg.AWG.Modes == nil {
		cfg.AWG.Modes = []string{"awg2", "awg3", "awg31"}
	}
	if cfg.AWG.DNSIDs == nil {
		cfg.AWG.DNSIDs = []string{"cloudflare", "google", "yandex", "yandex_safe", "adguard", "quad9", "comss_one", "malw_link"}
	}
	if cfg.AWG.CPS == nil {
		cfg.AWG.CPS = []string{"static", "sip", "stun", "dns"}
	}
	if cfg.AWG.CPS5 == nil {
		cfg.AWG.CPS5 = []bool{true, false}
	}
	if cfg.AWG.WARPPorts == nil {
		cfg.AWG.WARPPorts = []int{4500, 1701, 80, 443, 2408, 500}
	}

	cfg.normalizeProfile(&cfg.HomeProfile)
	cfg.normalizeProfile(&cfg.MobileProfile)

	cfg.Weights.normalize()

	return &cfg, nil
}

func LoadSources(path string) (*SourcesConfig, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var cfg SourcesConfig
	err = yaml.Unmarshal(data, &cfg)
	if err != nil {
		return nil, err
	}
	return &cfg, nil
}
