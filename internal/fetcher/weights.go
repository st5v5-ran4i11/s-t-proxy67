package fetcher

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"sort"
	"sync"

	"github.com/st5v5-ran4i11/Skibidi_toilet_VPN/internal/config"
	"github.com/st5v5-ran4i11/Skibidi_toilet_VPN/internal/processor"
)

// SourceMap attributions: fingerprint(host:port) -> source name.
// Populated during fetch, consulted after deep check to tally how many
// nodes of each source survived. Thread-safe.
type SourceMap struct {
	mu    sync.Mutex
	fp    map[string]string
	stats map[string]*SourceStat
	seen  map[string]bool
	alive map[string]bool
}

type SourceStat struct {
	Candidates int `json:"candidates"`
	Alive      int `json:"alive"`
	FetchFail  int `json:"fetch_fail"`
}

func NewSourceMap() *SourceMap {
	return &SourceMap{
		fp:    make(map[string]string),
		stats: make(map[string]*SourceStat),
		seen:  make(map[string]bool),
		alive: make(map[string]bool),
	}
}

func (m *SourceMap) stat(name string) *SourceStat {
	st, ok := m.stats[name]
	if !ok {
		st = &SourceStat{}
		m.stats[name] = st
	}
	return st
}

// Record links a fetched line to its source. Only the first source that
// provided a fingerprint is kept (fetch order == weight order).
func (m *SourceMap) Record(sourceName, line string) {
	if m == nil || sourceName == "" {
		return
	}
	fp := processor.FingerprintLine(line)
	if fp == "" {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.fp[fp]; !ok {
		m.fp[fp] = sourceName
	}
	if !m.seen[fp] {
		m.seen[fp] = true
		m.stat(sourceName).Candidates++
	}
}

// MarkFetchFail records that a source was unavailable (all retries failed).
func (m *SourceMap) MarkFetchFail(sourceName string) {
	if m == nil || sourceName == "" {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.stat(sourceName).FetchFail++
}

// RecordResult tallies a deep-check result. Alive is counted once per node
// even if both home and mobile pipelines checked it.
func (m *SourceMap) RecordResult(line string, alive bool) {
	if m == nil {
		return
	}
	fp := processor.FingerprintLine(line)
	m.mu.Lock()
	defer m.mu.Unlock()
	name, ok := m.fp[fp]
	if !ok {
		return
	}
	if alive && !m.alive[fp] {
		m.alive[fp] = true
		m.stat(name).Alive++
	}
}

func (m *SourceMap) Stats() map[string]SourceStat {
	if m == nil {
		return nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make(map[string]SourceStat, len(m.stats))
	for k, v := range m.stats {
		out[k] = *v
	}
	return out
}

// SaveSourceMap persists fingerprint attribution for the engine stage.
func (m *SourceMap) Save(path string) error {
	if m == nil {
		return nil
	}
	m.mu.Lock()
	data := make(map[string]string, len(m.fp))
	for k, v := range m.fp {
		data[k] = v
	}
	m.mu.Unlock()

	return writeJSON(path, data)
}

// LoadSourceMap restores attribution written by Save.
func LoadSourceMap(path string) (*SourceMap, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	raw := make(map[string]string)
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, err
	}
	m := NewSourceMap()
	m.fp = raw
	return m, nil
}

// WeightStore persists per-source weights across runs (JSON file).
type WeightStore struct {
	mu   sync.Mutex
	path string
	W    map[string]float64 `json:"weights"`
}

func LoadWeights(path string) *WeightStore {
	s := &WeightStore{path: path, W: make(map[string]float64)}
	data, err := os.ReadFile(path)
	if err != nil {
		return s
	}
	var file weightFile
	if json.Unmarshal(data, &file) == nil {
		s.W = file.W
	}
	if s.W == nil {
		s.W = make(map[string]float64)
	}
	return s
}

// weightFile is the on-disk format of the weight store.
type weightFile struct {
	W map[string]float64 `json:"weights"`
}

func (s *WeightStore) Get(name string) float64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	if w, ok := s.W[name]; ok && w > 0 {
		return w
	}
	return 1.0
}

// Apply updates weights from the stats of a finished run, clamped to
// [MinWeight, MaxWeight]. A source that provided alive nodes is boosted by
// SuccessFactor; one whose nodes all failed is reduced by FailFactor; an
// unreachable source is reduced by UnavailableFactor (multiplicative, so
// repeated failures decay towards MinWeight and recoveries climb back).
func (s *WeightStore) Apply(stats map[string]SourceStat, settings config.WeightsSettings) {
	s.mu.Lock()
	defer s.mu.Unlock()

	for name, st := range stats {
		w, ok := s.W[name]
		if !ok || w <= 0 {
			w = 1.0
		}
		switch {
		case st.Alive > 0:
			// ×SuccessFactor за каждую рабочую ноду, клампится в MaxWeight
			w *= math.Pow(settings.SuccessFactor, float64(st.Alive))
		case st.Candidates > 0:
			w *= settings.FailFactor
		case st.FetchFail > 0:
			w *= settings.UnavailableFactor
		}
		if w < settings.MinWeight {
			w = settings.MinWeight
		}
		if w > settings.MaxWeight {
			w = settings.MaxWeight
		}
		s.W[name] = w
	}
}

func (s *WeightStore) Save() error {
	s.mu.Lock()
	data, err := json.MarshalIndent(weightFile{W: s.W}, "", "  ")
	s.mu.Unlock()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

// OrderSources returns enabled sources sorted by weight (desc, stable).
func (s *WeightStore) OrderSources(sources []config.Source) []config.Source {
	out := make([]config.Source, len(sources))
	copy(out, sources)
	sort.SliceStable(out, func(i, j int) bool {
		return s.Get(out[i].Name) > s.Get(out[j].Name)
	})
	return out
}

func writeJSON(path string, v interface{}) error {
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
