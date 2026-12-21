package customsource

import (
	"path/filepath"
	"reflect"
	"testing"
)

func TestWriteAndReadConfigRoundTrip(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "sub", "custom-sources.json")

	cfg := DefaultConfig()
	cfg.Sources = []SourceConfig{
		{Name: "Local", Type: "http", Enabled: true, Endpoint: "http://127.0.0.1:8080/resolve"},
		{Name: "Disabled", Type: "http", Enabled: false, Endpoint: "https://example.com/resolve"},
	}

	if err := WriteConfig(path, cfg); err != nil {
		t.Fatalf("WriteConfig failed: %v", err)
	}
	got, err := ReadConfig(path)
	if err != nil {
		t.Fatalf("ReadConfig failed: %v", err)
	}
	if !reflect.DeepEqual(got, cfg) {
		t.Fatalf("round-trip mismatch:\ngot:  %+v\nwant: %+v", got, cfg)
	}
}

func TestPlaybackAndTopologyConfig(t *testing.T) {
	cfg := DefaultConfig()
	cfg.LogEnabled = true
	cfg.MinKbps = 320
	cfg.Sources = []SourceConfig{
		{Name: "A", Type: "http", Enabled: true, Endpoint: "http://127.0.0.1:8080/a", ScriptURL: "https://x/a.js", ScriptAuto: true, PreviousScript: "old"},
		{Name: "B", Type: "http", Enabled: false, Endpoint: "http://127.0.0.1:8080/b"},
	}

	pb := PlaybackConfig(cfg)
	if len(pb.Sources) != 1 || pb.Sources[0].Name != "A" {
		t.Fatalf("PlaybackConfig kept unexpected sources: %+v", pb.Sources)
	}
	if pb.Sources[0].ScriptURL != "" || pb.Sources[0].ScriptAuto || pb.Sources[0].PreviousScript != "" {
		t.Fatalf("PlaybackConfig leaked script update metadata: %+v", pb.Sources[0])
	}

	cfg2 := cfg
	cfg2.LogEnabled = false
	cfg2.MinKbps = 128
	cfg2.TimeoutMS = 9000
	if !reflect.DeepEqual(TopologyConfig(cfg), TopologyConfig(cfg2)) {
		t.Fatal("TopologyConfig should ignore non-interrupting runtime policy differences")
	}
}

func TestParseAndFilterImportedSources(t *testing.T) {
	// Single object, array, and full config should all parse and disable entries.
	single := `{"name":"One","type":"http","enabled":true,"endpoint":"http://127.0.0.1:9001/resolve"}`
	specs, err := ParseImportedSources([]byte(single))
	if err != nil || len(specs) != 1 || specs[0].Enabled {
		t.Fatalf("ParseImportedSources(single) = (%+v, %v)", specs, err)
	}

	// Script source must be rejected.
	script := `{"name":"LX","type":"lx","enabled":true,"script":"console.log(1)"}`
	if _, err := ParseImportedSources([]byte(script)); err == nil {
		t.Fatal("expected script source import to be rejected")
	}

	existing := []SourceConfig{{Name: "Existing", Type: "http", Endpoint: "http://127.0.0.1:9000/r"}}
	candidates := []SourceConfig{
		{Name: "existing", Type: "http", Endpoint: "http://127.0.0.1:9002/r"}, // duplicate name
		{Name: "DupURL", Type: "http", Endpoint: "http://127.0.0.1:9000/r"},   // duplicate URL
		{Name: "Valid", Type: "http", Enabled: true, Endpoint: "http://127.0.0.1:9003/r"},
		{Name: "BadScheme", Type: "http", Endpoint: "http://remote.example.com/r"}, // non-loopback HTTP
	}
	filtered := FilterImportCandidates(existing, candidates, nil)
	if len(filtered) != 1 || filtered[0].Name != "Valid" || filtered[0].Enabled {
		t.Fatalf("FilterImportCandidates = %+v", filtered)
	}
}

func TestExportConfigStripsScriptsAndOrder(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Sources = []SourceConfig{
		{Name: "HTTP1", Type: "http", Endpoint: "http://127.0.0.1:8081/r"},
		{Name: "Script1", Type: "lx", Script: "x"},
		{Name: "HTTP2", Type: "http", Endpoint: "http://127.0.0.1:8082/r"},
	}
	exported := ExportConfig(cfg)
	if len(exported.Sources) != 2 {
		t.Fatalf("ExportConfig kept %d sources, want 2", len(exported.Sources))
	}
	order := SourceOrder(exported)
	id1 := Describe(exported.Sources[0]).ID
	id2 := Describe(exported.Sources[1]).ID
	if order[id1] != 0 || order[id2] != 1 {
		t.Fatalf("SourceOrder = %v, want %s:0, %s:1", order, id1, id2)
	}
}

func TestValidateDraftAndFullCheckCandidates(t *testing.T) {
	if _, msg, ok := ValidateDraft(SourceConfig{Name: " ", Endpoint: "http://127.0.0.1:8080/r"}); ok || msg == "" {
		t.Fatal("expected empty name to fail ValidateDraft")
	}
	d, msg, ok := ValidateDraft(SourceConfig{Name: " MySource ", Endpoint: " http://127.0.0.1:8080/r "})
	if !ok || msg != "" || d.Type != "http" || d.Name != "MySource" {
		t.Fatalf("ValidateDraft valid = (%+v, %q, %v)", d, msg, ok)
	}

	tracks := []Track{
		{Title: "TooLong", DurationMS: 700000},
		{Title: "Short", DurationMS: 10000},
		{Title: "Good", DurationMS: 200000},
	}
	cands := FullCheckCandidates(tracks)
	if len(cands) != 1 || cands[0].Title != "Good" {
		t.Fatalf("FullCheckCandidates = %+v, want [Good]", cands)
	}
}
