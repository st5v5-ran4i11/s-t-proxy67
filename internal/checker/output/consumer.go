package output

import (
	"bufio"
	"context"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"go.uber.org/zap"

	"github.com/st5v5-ran4i11/Skibidi_toilet_VPN/internal/checker/parser"
	"github.com/st5v5-ran4i11/Skibidi_toilet_VPN/internal/core"
	"github.com/st5v5-ran4i11/Skibidi_toilet_VPN/internal/logger"
	"github.com/st5v5-ran4i11/Skibidi_toilet_VPN/internal/model"
	"github.com/st5v5-ran4i11/Skibidi_toilet_VPN/internal/processor"
	"github.com/st5v5-ran4i11/Skibidi_toilet_VPN/internal/progress"
)

const modePoolLimit = 1500

// PipelineConsumer сохраняет только общие пулы.
//
// Генерируются ровно эти файлы:
//
//	all.txt / all_home.txt / all_mobile.txt
//	current.txt / current_home.txt / current_mobile.txt
//	stable.txt / stable_home.txt / stable_mobile.txt
//	tv.txt (up to 100 top-ranked nodes from this run)
//
// Пер-сервисные файлы в папке services/<svc>/: для каждого выбранного сервиса SVC:
//
//	<class>_<mode>.txt — ноды класса, прошедшие SVC (class: current/all/stable)
//	<class>.txt        — union по home+mobile
//
// Классовые файлы без сервиса (current_<mode>/all_<mode>/stable_<mode>) — ноды,
// прошедшие ХОТЯ БЫ 1 выбранный сервис, рангируются по стабильности.
// union'ы (current/all/stable.txt) — merge раздельных mobile/home пулов.
//
// Отдельных youtube/telegram/global/universal подписок больше нет.
// Результаты Deep Check по сервисам используются только для общего Score.
// services — активные сервисы прогона (имя → URL). Используются для
// per-service файлов (<class>_<svc>_<mode>.txt) и union'ов по сервисам.
func PipelineConsumer(ctx context.Context, in <-chan model.FinalResult, outputDir, mode string, limit, stableLimit int, historyDir string, pm *progress.Manager, services map[string]string, tvEnabled bool) error {
	if pm != nil {
		pm.AddStage("RANKING", progress.UnknownTotal, 1)
		pm.StartStage("RANKING")
	}
	if err := os.MkdirAll(outputDir, 0755); err != nil {
		return err
	}
	if err := os.MkdirAll(historyDir, 0755); err != nil {
		return err
	}
	mode = normalizeMode(mode)
	if limit <= 0 || limit > modePoolLimit {
		limit = modePoolLimit
	}
	if stableLimit <= 0 || stableLimit > modePoolLimit {
		stableLimit = modePoolLimit
	}
	dedup := processor.NewConcurrentDedup()
	historyPath := filepath.Join(historyDir, mode+".json")
	history, err := loadNodeHistory(historyPath)
	if err != nil {
		return err
	}
	now := time.Now()
	current := make([]model.FinalResult, 0, 2048)
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case result, ok := <-in:
			if !ok {
				goto done
			}
			core.Generate(&result.Node)
			updateNodeHistory(history, result, now, dedup)
			if result.Alive && dedup.Fingerprint(result.Node.Raw) != "" {
				current = append(current, result)
				if pm != nil {
					pm.Success("RANKING")
					pm.Produce("RANKING", 1)
				}
			} else if pm != nil {
				pm.Fail("RANKING")
			}
		}
	}
done:
	if pm != nil {
		pm.Complete("RANKING")
		pm.AddStage("WRITING", progress.UnknownTotal, 1)
		pm.StartStage("WRITING")
	}
	pruneNodeHistory(history, now)
	if err := saveNodeHistory(historyPath, history); err != nil {
		return err
	}
	core.NodeRanker{}.Rank(current)

	serviceNames := make([]string, 0, len(services))
	for name := range services {
		serviceNames = append(serviceNames, name)
	}

	// CURRENT: класс-файл current_<mode>.txt — ноды, прошедшие ХОТЯ БЫ 1 выбранный
	// сервис; per-service current_<svc>_<mode>.txt — ноды, прошедшие <svc> в этом прогоне.
	full := make([]model.FinalResult, 0, len(current))
	byService := make(map[string][]model.FinalResult, len(serviceNames))
	aliveRaws := make(map[string]struct{}, len(current))
	for _, r := range current {
		if r.Alive {
			aliveRaws[dedup.Fingerprint(r.Node.Raw)] = struct{}{}
		}
		if len(r.SuccessServices) > 0 {
			full = append(full, r)
		}
		for name := range r.SuccessServices {
			byService[name] = append(byService[name], r)
		}
	}
	if err := writeResultPool(outputDir, "current_"+mode+".txt", full, limit, "CURRENT", false, dedup); err != nil {
		return err
	}
	for _, name := range serviceNames {
		svc := sanitizeServiceName(name)
		svcDir := filepath.Join(outputDir, "services", svc)
		if err := writeResultPool(svcDir, "current_"+mode+".txt", byService[name], limit, "CURRENT-"+strings.ToUpper(svc), false, dedup); err != nil {
			return err
		}
	}

	// ГЛОБАЛЬНЫЙ раздельный пул all_<mode>.txt (mobile/home): кумулятивно,
	// ноды, прошедшие ХОТЯ БЫ 1 выбранный сервис в этом прогоне.
	// Carry-over: из старого глобального пула остаются только ноды, снова живые
	// в этом прогоне (всё содержимое ре-чекается движком через loadExistingPool).
	previous, err := readPool(filepath.Join(outputDir, "all_"+mode+".txt"))
	if err != nil {
		return err
	}
	carry := make([]model.NodeInfo, 0, len(previous))
	for _, n := range previous {
		if _, ok := aliveRaws[dedup.Fingerprint(n.Raw)]; ok {
			carry = append(carry, n)
		}
	}
	cumulative := append(carry, resultsToNodes(full)...)
	cumulative = dedupNodeInfos(cumulative)
	ranked := rankByStability(cumulative, history)
	if len(ranked) > modePoolLimit {
		ranked = ranked[:modePoolLimit]
	}
	if err := writeNodePool(outputDir, "all_"+mode+".txt", ranked, modePoolLimit, "ALL-"+strings.ToUpper(mode)); err != nil {
		return err
	}

	// Per-service кумулятивные пулы: all_<svc>_<mode>.txt = предыдущий ∪ (прошли <svc> в этом прогоне).
	for _, name := range serviceNames {
		svc := sanitizeServiceName(name)
		prevSvc, err := readPool(filepath.Join(outputDir, "services", svc, "all_"+mode+".txt"))
		if err != nil {
			return err
		}
		cumSvc := append(prevSvc, resultsToNodes(byService[name])...)
		cumSvc = dedupNodeInfos(cumSvc)
		rankedSvc := rankNodesByHistory(cumSvc, history)
		if len(rankedSvc) > modePoolLimit {
			rankedSvc = rankedSvc[:modePoolLimit]
		}
		if err := writeNodePool(filepath.Join(outputDir, "services", svc), "all_"+mode+".txt", rankedSvc, modePoolLimit, "ALL-"+strings.ToUpper(svc)+"-"+strings.ToUpper(mode)); err != nil {
			return err
		}
	}

	// STABLE: записи с достаточными последовательными успехами; разбивка по покрытию.
	allStable := stableHistoryEntries(history)
	stableFull := make([]HistoryEntry, 0, len(allStable))
	stableByService := make(map[string][]HistoryEntry, len(serviceNames))
	for _, e := range allStable {
		if len(e.SuccessServices) > 0 {
			stableFull = append(stableFull, e)
		}
		for name := range e.SuccessServices {
			if _, active := services[name]; active {
				stableByService[name] = append(stableByService[name], e)
			}
		}
	}
	if err := writeHistoryPool(outputDir, "stable_"+mode+".txt", stableFull, stableLimit, "STABLE-"+strings.ToUpper(mode), dedup); err != nil {
		return err
	}
	for _, name := range serviceNames {
		svc := sanitizeServiceName(name)
		if err := writeHistoryPool(filepath.Join(outputDir, "services", svc), "stable_"+mode+".txt", stableByService[name], stableLimit, "STABLE-"+strings.ToUpper(svc)+"-"+strings.ToUpper(mode), dedup); err != nil {
			return err
		}
	}

	// TV: tv.txt публикуется только в режиме home (и только если пункт TV включён в настройках)
	// и содержит только ноды YouTube: N наиболее стабильных (не более 50) из
	// stable_youtube_home, далее быстрейшие из current_youtube_home (не более 100 всего).
	// В mobile и при выключенном TV tv.txt не меняется.
	if mode == "home" && tvEnabled {
		var ytStable []HistoryEntry
		var ytCurrent []model.FinalResult
		for _, name := range serviceNames {
			if sanitizeServiceName(name) == "youtube" {
				ytStable = stableByService[name]
				ytCurrent = byService[name]
				break
			}
		}
		if err := writeTVYoutubePool(outputDir, ytStable, ytCurrent); err != nil {
			return err
		}
	}
	if err := rebuildUnionFiles(outputDir, dedup, serviceNames); err != nil {
		if pm != nil {
			pm.FailStage("WRITING")
		}
		return err
	}
	if pm != nil {
		pm.SetTotal("WRITING", len(current))
		pm.Add("WRITING", len(current))
		pm.AddSuccess("WRITING", len(current))
		pm.Produce("WRITING", len(current))
		pm.Complete("WRITING")
	}
	return nil
}

func resultsToNodes(in []model.FinalResult) []model.NodeInfo {
	out := make([]model.NodeInfo, 0, len(in))
	for _, r := range in {
		out = append(out, r.Node)
	}
	return out
}

func readPool(path string) ([]model.NodeInfo, error) {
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
		n, err := parser.ParseNode(stripRemark(line))
		if err == nil {
			out = append(out, n)
		}
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

func stripRemark(s string) string {
	if i := strings.Index(s, "#"); i >= 0 {
		return s[:i]
	}
	return s
}

func dedupNodeInfos(in []model.NodeInfo) []model.NodeInfo {
	d := processor.NewConcurrentDedup()
	out := make([]model.NodeInfo, 0, len(in))
	for _, n := range in {
		if d.IsUnique(n.Raw) {
			out = append(out, n)
		}
	}
	return out
}

func filterCumulative(nodes []model.NodeInfo, h *NodeHistory) []model.NodeInfo {
	if h == nil {
		return nodes
	}
	d := processor.NewConcurrentDedup()
	out := make([]model.NodeInfo, 0, len(nodes))
	for _, n := range nodes {
		fp := d.Fingerprint(n.Raw)
		if fp == "" {
			continue
		}
		entry, ok := h.Nodes[fp]
		if ok && entry.ConsecutiveFailures >= stableFailureTolerance {
			continue
		}
		out = append(out, n)
	}
	return out
}

func rankNodesByHistory(nodes []model.NodeInfo, h *NodeHistory) []model.NodeInfo {
	// Fingerprint stateless — считаем его один раз на ноду, а не в каждом
	// сравнении сортировки (там аллоцировалась ConcurrentDedup с map+mutex).
	dedup := processor.NewConcurrentDedup()
	fp := make([]string, len(nodes))
	entries := make([]HistoryEntry, len(nodes))
	for i := range nodes {
		fp[i] = dedup.Fingerprint(nodes[i].Raw)
		entries[i] = h.Nodes[fp[i]]
	}
	sort.SliceStable(nodes, func(i, j int) bool {
		a, b := entries[i], entries[j]
		if a.LastScore != b.LastScore {
			return a.LastScore > b.LastScore
		}
		if a.Successes != b.Successes {
			return a.Successes > b.Successes
		}
		return a.LastLatency < b.LastLatency
	})
	return nodes
}

// rankByStability выносит вперёд максимально стабильные ноды: сначала число
// последовательных успехов в истории (повторные прогоны), затем меньшая
// задержка и больший свежий Score. Используется для общих пулов mobile/home.
func rankByStability(nodes []model.NodeInfo, h *NodeHistory) []model.NodeInfo {
	dedup := processor.NewConcurrentDedup()
	fp := make([]string, len(nodes))
	entries := make([]HistoryEntry, len(nodes))
	for i := range nodes {
		fp[i] = dedup.Fingerprint(nodes[i].Raw)
		entries[i] = h.Nodes[fp[i]]
	}
	sort.SliceStable(nodes, func(i, j int) bool {
		a, b := entries[i], entries[j]
		if a.Successes != b.Successes {
			return a.Successes > b.Successes
		}
		if a.LastLatency != b.LastLatency {
			return a.LastLatency < b.LastLatency
		}
		return a.LastScore > b.LastScore
	})
	return nodes
}

func writeNodePool(dir, file string, nodes []model.NodeInfo, limit int, label string) error {
	if len(nodes) > limit {
		nodes = nodes[:limit]
	}
	lines := make([]string, 0, len(nodes))
	for i, n := range nodes {
		displayName := n.DisplayName
		if displayName == "" {
			displayName = n.Remark
		}
		raw := stripRemark(n.Raw)
		if raw != "" {
			lines = append(lines, cleanPoolLine(raw, displayName, label, i, 0, false))
		}
	}
	return writeLines(dir, file, lines)
}

func normalizeMode(mode string) string {
	if strings.EqualFold(strings.TrimSpace(mode), "mobile") {
		return "mobile"
	}
	return "home"
}

func sortFinalResults(results []model.FinalResult) {
	sort.SliceStable(results, func(i, j int) bool {
		if results[i].Score != results[j].Score {
			return results[i].Score > results[j].Score
		}
		if results[i].Latency != results[j].Latency {
			return results[i].Latency < results[j].Latency
		}
		if results[i].Node.TCPDelay != results[j].Node.TCPDelay {
			return results[i].Node.TCPDelay < results[j].Node.TCPDelay
		}
		return results[i].Node.Host+":"+results[i].Node.Port < results[j].Node.Host+":"+results[j].Node.Port
	})
}

// writeTVYoutubePool атомарно публикует tv.txt: только ноды YouTube.
// Сначала до 50 наиболее стабильных из stable (services/youtube) — порядок уже по стабильности,
// затем быстрейшие (по нарастанию латентности) из current (services/youtube) — итого не более 100.
// Дедупликация между двумя частями по fingerprint узла.
func writeTVYoutubePool(outputDir string, stableYt []HistoryEntry, currentYt []model.FinalResult) error {
	const (
		tvMaxStable = 50
		tvMaxTotal  = 100
	)
	seen := processor.NewConcurrentDedup()
	lines := make([]string, 0, tvMaxTotal)

	n := len(stableYt)
	if n > tvMaxStable {
		n = tvMaxStable
	}
	for i := 0; i < n; i++ {
		entry := stableYt[i]
		if !seen.IsUnique(entry.Raw) {
			continue
		}
		displayName := ""
		if node, err := parser.ParseNode(entry.Raw); err == nil {
			core.Generate(&node)
			displayName = node.DisplayName
		}
		lines = append(lines, cleanPoolLine(entry.Raw, displayName, "TV", len(lines), entry.Successes, true))
	}

	if len(lines) < tvMaxTotal {
		sorted := make([]model.FinalResult, len(currentYt))
		copy(sorted, currentYt)
		sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].Latency < sorted[j].Latency })
		for _, result := range sorted {
			if len(lines) >= tvMaxTotal {
				break
			}
			if !result.Alive || !seen.IsUnique(result.Node.Raw) {
				continue
			}
			lines = append(lines, cleanPoolLine(result.Node.Raw, result.Node.DisplayName, "TV", len(lines), 1, false))
		}
	}
	return writeLinesAtomic(outputDir, "tv.txt", lines)
}

func writeLinesAtomic(outputDir, filename string, lines []string) error {
	if err := os.MkdirAll(outputDir, 0755); err != nil {
		return err
	}
	var b strings.Builder
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line != "" {
			b.WriteString(line)
			b.WriteByte('\n')
		}
	}
	tmp, err := os.CreateTemp(outputDir, "."+filename+"-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err = tmp.WriteString(b.String()); err != nil {
		_ = tmp.Close()
		return err
	}
	if err = tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err = tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, filepath.Join(outputDir, filename))
}

func writeResultPool(
	outputDir string,
	filename string,
	results []model.FinalResult,
	limit int,
	label string,
	stable bool,
	dedup *processor.ConcurrentDedup,
) error {
	if limit > 0 && len(results) > limit {
		results = results[:limit]
	}

	lines := make([]string, 0, len(results))
	for i, result := range results {
		counter := 1
		if stable {
			counter = result.StabilityScore
			if counter < 1 {
				counter = 1
			}
		}
		lines = append(lines, cleanPoolLine(result.Node.Raw, result.Node.DisplayName, label, i, counter, stable))
	}

	return writeLines(outputDir, filename, lines)
}

func writeHistoryPool(
	outputDir string,
	filename string,
	entries []HistoryEntry,
	limit int,
	label string,
	dedup *processor.ConcurrentDedup,
) error {
	if limit > 0 && len(entries) > limit {
		entries = entries[:limit]
	}

	lines := make([]string, 0, len(entries))
	for i, entry := range entries {
		if dedup.Fingerprint(entry.Raw) == "" {
			continue
		}
		displayName := ""
		if node, err := parser.ParseNode(entry.Raw); err == nil {
			core.Generate(&node)
			displayName = node.DisplayName
		}
		lines = append(lines, cleanPoolLine(entry.Raw, displayName, label, i, entry.Successes, true))
	}

	return writeLines(outputDir, filename, lines)
}

func writeLines(outputDir, filename string, lines []string) error {
	var builder strings.Builder
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		builder.WriteString(line)
		builder.WriteByte('\n')
	}

	if err := os.MkdirAll(outputDir, 0755); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(outputDir, filename), []byte(builder.String()), 0644)
}

// rebuildUnionFiles собирает union'ы по home+mobile: классовые без сервиса
// (all/current/stable.txt в корне) и per-service (<class>.txt в services/<svc>/).
func rebuildUnionFiles(outputDir string, dedup *processor.ConcurrentDedup, serviceNames []string) error {
	classUnions := map[string][2]string{
		"all":     {"all_home.txt", "all_mobile.txt"},
		"current": {"current_home.txt", "current_mobile.txt"},
		"stable":  {"stable_home.txt", "stable_mobile.txt"},
	}
	for class, pairs := range classUnions {
		merged, err := mergeFiles(outputDir, dedup, pairs[0], pairs[1])
		if err != nil {
			return err
		}
		if err := writeLines(outputDir, class+".txt", merged); err != nil {
			return err
		}
	}

	for _, name := range serviceNames {
		svc := sanitizeServiceName(name)
		for class := range classUnions {
			merged, err := mergeFiles(outputDir, dedup,
				filepath.Join("services", svc, class+"_home.txt"),
				filepath.Join("services", svc, class+"_mobile.txt"),
			)
			if err != nil {
				return err
			}
			if err := writeLines(filepath.Join(outputDir, "services", svc), class+".txt", merged); err != nil {
				return err
			}
		}
	}
	return nil
}

// sanitizeServiceName приводит имя сервиса к безопасному для имени файла виду
// (lowercase, без разделителей).
func sanitizeServiceName(name string) string {
	name = strings.ToLower(strings.TrimSpace(name))
	replacer := strings.NewReplacer(" ", "_", "-", "_", "/", "_", ":", "_", "\\", "_")
	return replacer.Replace(name)
}

func mergeFiles(outputDir string, dedup *processor.ConcurrentDedup, filenames ...string) ([]string, error) {
	dedup.Reset()
	lines := make([]string, 0, 3000)

	for _, filename := range filenames {
		file, err := os.Open(filepath.Join(outputDir, filename))
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return nil, err
		}

		scanner := bufio.NewScanner(file)
		for scanner.Scan() {
			line := strings.TrimSpace(scanner.Text())
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			if dedup.IsUnique(line) {
				lines = append(lines, line)
			}
		}
		if err := scanner.Err(); err != nil {
			_ = file.Close()
			if logger.Log != nil {
				logger.Log.Error("ошибка чтения пула "+filename, zap.Error(err))
			}
			return nil, err
		}
		_ = file.Close()
	}

	return lines, nil
}
