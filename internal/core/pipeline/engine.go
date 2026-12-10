package pipeline

import (
	"bufio"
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

	"github.com/st5v5-ran4i11/Skibidi_toilet_VPN/internal/awg"
	"github.com/st5v5-ran4i11/Skibidi_toilet_VPN/internal/checker/deep"
	"github.com/st5v5-ran4i11/Skibidi_toilet_VPN/internal/checker/output"
	checkerparser "github.com/st5v5-ran4i11/Skibidi_toilet_VPN/internal/checker/parser"
	"github.com/st5v5-ran4i11/Skibidi_toilet_VPN/internal/config"
	"github.com/st5v5-ran4i11/Skibidi_toilet_VPN/internal/core"
	"github.com/st5v5-ran4i11/Skibidi_toilet_VPN/internal/core/collector"
	coreprocessor "github.com/st5v5-ran4i11/Skibidi_toilet_VPN/internal/core/processor"
	"github.com/st5v5-ran4i11/Skibidi_toilet_VPN/internal/fetcher"
	"github.com/st5v5-ran4i11/Skibidi_toilet_VPN/internal/logger"
	"github.com/st5v5-ran4i11/Skibidi_toilet_VPN/internal/model"
	"github.com/st5v5-ran4i11/Skibidi_toilet_VPN/internal/processor"
	"github.com/st5v5-ran4i11/Skibidi_toilet_VPN/internal/progress"
	"go.uber.org/zap"
)

type Status string

const (
	StatusIdle      Status = "IDLE"
	StatusRunning   Status = "RUNNING"
	StatusPausing   Status = "PAUSING"
	StatusPaused    Status = "PAUSED"
	StatusResuming  Status = "RESUMING"
	StatusCompleted Status = "COMPLETED"
	StatusError     Status = "ERROR"
)

type Controller interface {
	Start(context.Context) error
	Stop()
	Pause()
	Resume()
	Status() string
	Progress() *progress.Manager
	Events() *core.Bus
}

type Engine struct {
	cfg      *config.Config
	root     string
	pm       *progress.Manager
	bus      *core.Bus
	gate     *core.PauseGate
	mu       sync.RWMutex
	status   Status
	cancel   context.CancelFunc
	running  bool
	shareCmd *exec.Cmd // запущенный share-сервер (трея), если он ещё жив
	srcMap   *fetcher.SourceMap
}

func New(cfg *config.Config, root string) *Engine {
	return &Engine{cfg: cfg, root: root, pm: progress.NewManager(), bus: core.NewBus(), gate: core.NewPauseGate(), status: StatusIdle}
}
func (e *Engine) ValidateRuntime() error {
	if e.cfg == nil {
		return errors.New("nil config")
	}
	binary := filepath.Join(e.root, "tools", "sing-box-lx", "sing-box.exe")
	if _, err := os.Stat(binary); err != nil {
		legacy := filepath.Join(e.root, "tools", "sing-box", "sing-box.exe")
		if _, err2 := os.Stat(legacy); err2 != nil {
			return fmt.Errorf("sing-box-lx/sing-box not found: %w", err)
		}
	}
	return nil
}
func (e *Engine) Progress() *progress.Manager { return e.pm }
func (e *Engine) Events() *core.Bus           { return e.bus }
func (e *Engine) Status() string              { e.mu.RLock(); defer e.mu.RUnlock(); return string(e.status) }
func (e *Engine) Start(parent context.Context) error {
	e.mu.Lock()
	if e.running {
		e.mu.Unlock()
		return errors.New("engine is already running")
	}
	ctx, cancel := context.WithCancel(parent)
	e.cancel = cancel
	e.running = true
	e.status = StatusRunning
	e.gate.Resume()
	e.mu.Unlock()
	e.bus.Publish(core.Event{Type: core.Start})
	go e.run(ctx)
	return nil
}
func (e *Engine) Stop() {
	e.mu.Lock()
	c := e.cancel
	e.mu.Unlock()
	if c != nil {
		c()
	}
}
func (e *Engine) Pause() {
	e.mu.Lock()
	if !e.running {
		e.mu.Unlock()
		return
	}
	e.status = StatusPausing
	e.mu.Unlock()
	e.gate.Pause()
	e.pm.PauseAll()
	e.mu.Lock()
	e.status = StatusPaused
	e.mu.Unlock()
	e.bus.Publish(core.Event{Type: core.Pause})
}
func (e *Engine) Resume() {
	e.mu.Lock()
	if !e.running {
		e.mu.Unlock()
		return
	}
	e.status = StatusResuming
	e.mu.Unlock()
	e.gate.Resume()
	e.pm.ResumeAll()
	e.mu.Lock()
	e.status = StatusRunning
	e.mu.Unlock()
	e.bus.Publish(core.Event{Type: core.Resume})
}
func (e *Engine) finish(status Status) {
	e.mu.Lock()
	e.running = false
	e.cancel = nil
	e.status = status
	e.mu.Unlock()
	e.bus.Publish(core.Event{Type: core.Complete})
}
func (e *Engine) run(ctx context.Context) {
	err := e.pipeline(ctx)
	if err != nil && ctx.Err() == nil {
		if logger.Log != nil {
			logger.Log.Error("pipeline failed", zap.Error(err))
		}
		e.bus.Publish(core.Event{Type: core.Error, Message: err.Error()})
		e.finish(StatusError)
		return
	}
	if ctx.Err() != nil {
		e.finish(StatusIdle)
		return
	}
	e.finish(StatusCompleted)
}
func (e *Engine) pipeline(ctx context.Context) error {
	emode := e.cfg.NetworkMode
	profile := e.cfg.GetActiveProfile()

	e.pm.AddStage("FETCHER", progress.UnknownTotal, profile.FetcherWorkers)
	e.pm.AddStage("COLLECTOR", progress.UnknownTotal, 1)
	e.pm.AddStage("PROCESSOR", progress.UnknownTotal, 1)
	e.pm.AddStage("PARSER", progress.UnknownTotal, profile.ParseWorkers)
	e.pm.AddStage("TCP CHECK", progress.UnknownTotal, profile.TCPWorkers)
	e.pm.AddStage("DEEP CHECK", progress.UnknownTotal, e.cfg.GetDeepWorkersCount())
	e.pm.Link("FETCHER", "PARSER")
	e.pm.Link("PARSER", "TCP CHECK")
	e.pm.Link("TCP CHECK", "DEEP CHECK")

	sources, err := config.LoadSources(filepath.Join(e.root, "configs", "sources.yaml"))
	if err != nil {
		return err
	}
	dedup := processor.NewConcurrentDedup()
	f := fetcher.New(e.cfg, sources, e.pm, e.gate)
	// Source attribution for the weight system: fetched lines are linked to
	// their source here, deep results are tallied in lightCutoff, and the
	// aggregated stats update the weight store after both modes finish.
	e.srcMap = fetcher.NewSourceMap()
	f.SetSourceMap(e.srcMap)
	raw := f.StreamFetch(ctx, dedup)
	collected := collector.Stream(ctx, raw, e.pm)
	processed := coreprocessor.Stream(ctx, collected, e.pm)

	// Buffer all processed strings so both modes can reuse the same data.
	var processedStrings []string
	for s := range processed {
		processedStrings = append(processedStrings, s)
	}

	// Run the per-mode pipeline.
	// Если RunBothModes == false — гоняем только активный режим.
	if !e.cfg.RunBothModes {
		if err := e.runModePipeline(ctx, emode, processedStrings); err != nil {
			return err
		}
	} else {
		// Иначе — оба режима (active first).
		modes := []string{"home", "mobile"}
		if normalizeMode(emode) == "mobile" {
			modes = []string{"mobile", "home"}
		}
		for _, m := range modes {
			if err := e.runModePipeline(ctx, m, processedStrings); err != nil {
				return err
			}
		}
	}

	// Source scoring: apply the per-source result stats to the weight store
	// so the next run fetches the best-performing sources first.
	e.scoreAndApplyWeights()
	if e.srcMap != nil {
		_ = e.srcMap.Save(filepath.Join(e.root, "data", "source_map.json"))
	}

	if e.cfg.RunShareServer {
		return e.startShareServer()
	}
	return nil
}

// runModePipeline runs parse → TCP check → deep check → output for a single mode.
func (e *Engine) runModePipeline(ctx context.Context, mode string, processedStrings []string) error {
	profile := e.cfg.GetProfile(mode)

	services := make(map[string]string, len(profile.EnabledServices))
	for _, name := range profile.EnabledServices {
		if u, ok := e.cfg.AllServices[name]; ok {
			services[name] = u
		}
	}
	if len(services) == 0 {
		logger.Log.Info("no services configured for mode, skipping", zap.String("mode", mode))
		return nil
	}

	// Re-feed the buffered processed strings into a fresh channel.
	// Если AWG включён — генерируем WARP-комбинации и добавляем в поток.
	if e.cfg.AWG.Enabled {
		awgConfigs := awg.GenerateAllWith(
			awg.DefaultWARPHostname,
			e.cfg.AWG.Modes,
			e.cfg.AWG.DNSIDs,
			e.cfg.AWG.CPS,
			e.cfg.AWG.CPS5,
			e.cfg.AWG.WARPPorts,
		)
		for _, c := range awgConfigs {
			line := awg.RenderLine(c.Endpoint, c.UDPPort, c.Mode, c.DnsPresetID, c.CpsProtocol, c.Cps5)
			processedStrings = append(processedStrings, line)
		}
		logger.Log.Info("awg: generated warp combinations", zap.Int("count", len(awgConfigs)), zap.String("mode", mode))
	}

	processedChan := make(chan string, 4096)
	go func() {
		defer close(processedChan)
		for _, s := range processedStrings {
			select {
			case <-ctx.Done():
				return
			case processedChan <- s:
			}
		}
	}()

	// checkCtx can be cancelled early by the light-mode cutoff without
	// stopping the output consumer.
	checkCtx, checkCancel := context.WithCancel(ctx)
	defer checkCancel()

	parsed := deep.StreamParseNodes(checkCtx, processedChan, profile.ParseWorkers, e.pm, e.gate)

	// Динамический общий пул слотов для TCP и DEEP: размер = max(TCP, DEEP)
	// При завершении TCP-этапа слоты освобождаются и добавляются в пул.
	pool := deep.NewSharedPool(max(profile.TCPWorkers, e.cfg.GetDeepWorkersCount()))
	tcp := deep.StreamTCPCheck(checkCtx, parsed, time.Duration(profile.TCPTimeoutMs)*time.Millisecond, profile.TCPWorkers, e.pm, pool, e.gate)

	// NB: no drain goroutine on `tcp` — it would race mergeNodeStreams for
	// channel values and silently drop most TCP survivors from DEEP CHECK
	// (a Go channel delivers each value to exactly one waiting goroutine).
	// Pool capacity is already max(TCP, DEEP), so no pool.Add is needed here.

	existing := make(chan model.NodeInfo, 102400)
	existingNodes, err := loadExistingPool(filepath.Join(e.root, "output", e.cfg.SubscriptionsDir(), "all_"+mode+".txt"))
	if err != nil {
		return err
	}
	go func() {
		defer close(existing)
		for _, n := range existingNodes {
			if err := e.gate.Wait(ctx); err != nil {
				return
			}
			select {
			case <-ctx.Done():
				return
			case existing <- n:
			}
		}
	}()
	candidates := mergeNodeStreams(ctx, existing, tcp)

	deepChecker := deep.NewDeepChecker(e.singboxPath(), filepath.Join(e.root, "data", "cache"), e.cfg.GetDeepWorkersCount(), time.Duration(profile.DeepTimeoutSec)*time.Second, services)
	results := deepChecker.StreamDeepCheck(checkCtx, candidates, e.pm, pool, e.gate)

	// Record source attribution for every deep result so the weight store
	// is updated in both modes.
	results = e.recordResults(results)

	// In light mode, stop the check pipeline once the per-service target has been
	// reached, then let the consumer flush all collected results to disk.
	if e.cfg.IsLightMode() && len(services) > 0 {
		results = e.lightCutoff(ctx, results, checkCancel, services)
	}

	outDir := filepath.Join(e.root, "output", e.cfg.SubscriptionsDir())
	return output.PipelineConsumer(ctx, results, outDir, mode, profile.MaxOutputLimit, profile.StableOutputLimit, filepath.Join(e.root, "data", "history"), e.pm, services, e.cfg.TV.Enabled)
}

// recordResults forwards all deep results while linking each node to its
// source for the weight store.
func (e *Engine) recordResults(in <-chan model.FinalResult) <-chan model.FinalResult {
	out := make(chan model.FinalResult, 128)

	go func() {
		defer close(out)

		for r := range in {
			if e.srcMap != nil {
				e.srcMap.RecordResult(r.Node.Raw, r.Alive)
			}
			out <- r
		}
	}()

	return out
}

// lightCutoff wraps the deep results in light mode: when every enabled
// service has at least LightMinPerService alive nodes, checkCancel stops the
// check pipeline early to save time. Results already received are still
// forwarded so the consumer can write them out.
func (e *Engine) lightCutoff(ctx context.Context, in <-chan model.FinalResult, checkCancel context.CancelFunc, services map[string]string) <-chan model.FinalResult {
	target := e.cfg.EffectiveLightTarget()
	out := make(chan model.FinalResult, 128)

	var stopOnce sync.Once

	go func() {
		defer close(out)
		defer checkCancel()
		alive := make(map[string]int, len(services))
		for r := range in {
			if r.Alive {
				for svc := range r.SuccessServices {
					alive[svc]++
				}
				if len(alive) >= len(services) {
					reached := true
					for svc := range services {
						if alive[svc] < target {
							reached = false
							break
						}
					}
					if reached {
						stopOnce.Do(func() {
							checkCancel()
							if logger.Log != nil {
								logger.Log.Info("light mode target reached, stopping check pipeline", zap.Int("target", target))
							}
						})
						break
					}
				}
			}
			select {
			case out <- r:
			case <-ctx.Done():
				return
			}
		}
	}()

	return out
}

// scoreAndApplyWeights applies the per-source result statistics to the
// weight store, so that the next run fetches the best-performing sources first.
func (e *Engine) scoreAndApplyWeights() {
	if e.srcMap == nil {
		return
	}
	ws := fetcher.LoadWeights(filepath.Join(e.root, "data", "source_weights.json"))
	ws.Apply(e.srcMap.Stats(), e.cfg.Weights)
	if err := ws.Save(); err != nil {
		if logger.Log != nil {
			logger.Log.Warn("failed to save source weights", zap.Error(err))
		}
	}
}
func (e *Engine) singboxPath() string {
	p := filepath.Join(e.root, "tools", "sing-box-lx", "sing-box.exe")
	if _, err := os.Stat(p); err == nil {
		return p
	}
	return filepath.Join(e.root, "tools", "sing-box", "sing-box.exe")
}

// startShareServer поднимает сетевой share-сервер (share_server.ps1).
// Сервер живёт до ручной остановки из трея, поэтому повторный прогон
// конвейера НЕ должен спавнить второй: порт 8000 уже занят, и скрипт
// покажет ошибочный диалог вместо того, чтобы переиспользовать сервер.
func (e *Engine) startShareServer() error {
	e.mu.Lock()
	alive := e.shareCmd != nil && processRunning(e.shareCmd.Process.Pid)
	e.mu.Unlock()
	if alive {
		return nil // прошлый share-сервер ещё жив — переиспользуем его
	}

	cmdArgs := []string{"-NoProfile", "-ExecutionPolicy", "Bypass", "-WindowStyle", "Hidden", filepath.Join(e.root, "cmd", "vpn-manager", "share_server.ps1")}
	cmd := exec.Command("powershell", cmdArgs...)
	cmd.Dir = e.root
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	if err := cmd.Start(); err != nil {
		return err
	}

	e.mu.Lock()
	e.shareCmd = cmd
	e.mu.Unlock()
	return nil
}

// processRunning сообщает, жив ли процесс с данным pid (Windows).
func processRunning(pid int) bool {
	// PROCESS_QUERY_INFORMATION (0x0400) | SYNCHRONIZE (0x0010).
	h, err := syscall.OpenProcess(0x0410, false, uint32(pid))
	if err != nil {
		return false
	}
	_ = syscall.CloseHandle(h)
	return true
}
func mergeNodeStreams(ctx context.Context, a, b <-chan model.NodeInfo) <-chan model.NodeInfo {
	out := make(chan model.NodeInfo, 2048)
	dedup := processor.NewConcurrentDedup()
	go func() {
		defer close(out)
		for a != nil || b != nil {
			select {
			case <-ctx.Done():
				return
			case n, ok := <-a:
				if !ok {
					a = nil
					continue
				}
				if !dedup.IsUnique(n.Raw) {
					continue
				}
				select {
				case <-ctx.Done():
					return
				case out <- n:
				}
			case n, ok := <-b:
				if !ok {
					b = nil
					continue
				}
				if !dedup.IsUnique(n.Raw) {
					continue
				}
				select {
				case <-ctx.Done():
					return
				case out <- n:
				}
			}
		}
	}()
	return out
}

func loadExistingPool(path string) ([]model.NodeInfo, error) {
	f, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	defer f.Close()
	var out []model.NodeInfo
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64*1024), 32*1024*1024)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if i := strings.Index(line, "#"); i >= 0 {
			line = line[:i]
		}
		n, err := checkerparser.ParseNode(line)
		if err == nil {
			out = append(out, n)
		}
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	return out, nil
}
func normalizeMode(mode string) string {
	if strings.EqualFold(strings.TrimSpace(mode), "mobile") {
		return "mobile"
	}
	return "home"
}
