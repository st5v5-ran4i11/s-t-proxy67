package fetcher

import (
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/st5v5-ran4i11/Skibidi_toilet_VPN/internal/config"
)

func TestWeightStoreOrderAndApply(t *testing.T) {
	s := &WeightStore{W: map[string]float64{
		"a": 2.0,
		"b": 1.0,
		"c": 0.5,
	}}

	srcs := []config.Source{
		{Name: "c"},
		{Name: "a"},
		{Name: "b"},
	}

	ordered := s.OrderSources(srcs)
	if ordered[0].Name != "a" ||
		ordered[1].Name != "b" ||
		ordered[2].Name != "c" {
		t.Fatalf("order = %v, want a b c", ordered)
	}

	set := config.WeightsSettings{
		SuccessFactor:     1.01,
		FailFactor:        0.7,
		UnavailableFactor: 0.2,
		MinWeight:         0.05,
		MaxWeight:         5.0,
	}

	stats := map[string]SourceStat{
		"a": {Candidates: 10, Alive: 3}, // success: ×1.01^3
		"b": {Candidates: 10},           // all failed
		"c": {FetchFail: 1},             // unavailable
	}
	s.Apply(stats, set)

	// a: 2.0 * 1.01^3 = 2.060602
	if got := s.Get("a"); math.Abs(got-2.060602) > 1e-9 {
		t.Errorf("a weight = %v, want 2.060602 (2.0*1.01^3)", got)
	}
	if got := s.Get("b"); got != 0.7 {
		t.Errorf("b weight = %v, want 0.7", got)
	}
	if got := s.Get("c"); got != 0.1 {
		t.Errorf("c weight = %v, want 0.1", got)
	}

	// Unknown source keeps default 1.0
	if got := s.Get("unknown"); got != 1.0 {
		t.Errorf("unknown weight = %v, want 1.0", got)
	}

	// Clamp to MaxWeight
	s.W["big"] = 4.9
	s.Apply(map[string]SourceStat{"big": {Alive: 100}}, set) // 4.9*1.01^100 >> 5.0
	if got := s.Get("big"); got != 5.0 {
		t.Errorf("big weight = %v, want 5.0 (clamped)", got)
	}

	// Persist / load round-trip
	dir := t.TempDir()
	path := filepath.Join(dir, "w.json")
	s.path = path
	if err := s.Save(); err != nil {
		t.Fatalf("Save: %v", err)
	}
	loaded := LoadWeights(path)
	if math.Abs(loaded.Get("a")-2.060602) > 1e-9 || loaded.Get("big") != 5.0 {
		t.Errorf("loaded weights = %v, want a=2.060602 big=5.0", loaded.W)
	}
	if _, err := os.Stat(path); err != nil {
		t.Errorf("weight file missing: %v", err)
	}
}

func TestSourceMapRecordAndStats(t *testing.T) {
	m := NewSourceMap()

	// Two raw lines for the same host:port collapse to one fingerprint.
	line1 := "vless://abcd@1.2.3.4:443?security=reality"
	line2 := "vless://abcd@1.2.3.4:443?security=ws"
	other := "vless://efgh@5.6.7.8:8443?security=reality"

	m.Record("srcA", line1)
	m.Record("srcB", line2) // same node, but srcA fetched it first
	m.Record("srcC", other)

	if st := m.Stats()["srcA"]; st.Candidates != 1 || st.Alive != 0 {
		t.Errorf("srcA stats = %+v, want candidates=1", st)
	}
	if st := m.Stats()["srcB"]; st.Candidates != 0 {
		t.Errorf("srcB stats = %+v, want candidates=0 (deduped away)", st)
	}
	if st := m.Stats()["srcC"]; st.Candidates != 1 {
		t.Errorf("srcC stats = %+v, want candidates=1", st)
	}

	// Deep results are attributed to the first-fetching source. Both
	// lines share the same host:port, so they count as one node.
	m.RecordResult(line1, true)
	m.RecordResult(line2, true)
	m.RecordResult(other, false)

	stats := m.Stats()
	if stats["srcA"].Alive != 1 {
		t.Errorf("srcA alive = %d, want 1", stats["srcA"].Alive)
	}
	if stats["srcC"].Alive != 0 {
		t.Errorf("srcC alive = %d, want 0", stats["srcC"].Alive)
	}

	// MarkFetchFail path
	m.MarkFetchFail("srcD")
	if st := m.Stats()["srcD"]; st.FetchFail != 1 {
		t.Errorf("srcD stats = %+v, want fetch_fail=1", st)
	}
}
