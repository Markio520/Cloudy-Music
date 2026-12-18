package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseImportedSourcesFormats(t *testing.T) {
	const single = `{"name":"One","type":"http","endpoint":"https://music.example/resolve","enabled":true}`
	const full = `{"version":1,"enabled":true,"sources":[{"name":"Full","type":"http","endpoint":"https://full.example/resolve","enabled":true}]}`
	const list = `[{"name":"A","type":"http","endpoint":"https://a.example/resolve","enabled":true},{"name":"B","type":"http","endpoint":"https://b.example/resolve"}]`
	for _, tc := range []struct {
		name, input string
		want        []string
	}{
		{"config", full, []string{"Full"}},
		{"single", single, []string{"One"}},
		{"array", list, []string{"A", "B"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			specs, err := parseImportedSources([]byte(tc.input))
			if err != nil || len(specs) != len(tc.want) {
				t.Fatalf("specs=%+v err=%v", specs, err)
			}
			for i, spec := range specs {
				if spec.Name != tc.want[i] || spec.Enabled {
					t.Fatalf("spec %d = %+v", i, spec)
				}
			}
		})
	}
	for _, bad := range []string{
		`{"name":"x","type":"http","endpoint":"https://x.example/resolve","secret":1}`,
		`[{"name":"x","type":"http","endpoint":"https://x.example/resolve","secret":1}]`,
		`{"version":1,"enabled":true,"unknown":true,"sources":[]}`,
		`{not json`,
		`null`,
		`"string"`,
		strings.Repeat(" ", 1<<20) + `[]`,
	} {
		if _, err := parseImportedSources([]byte(bad)); err == nil {
			t.Errorf("accepted %q", bad[:min(len(bad), 60)])
		}
	}
	path := filepath.Join(t.TempDir(), "single.json")
	if err := os.WriteFile(path, []byte(single), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := readSources(path); err == nil {
		t.Fatal("readSources accepted a single source object")
	}
}

func TestImportSourcesSkipsDuplicatesAndDisables(t *testing.T) {
	a, _, posts := sourceTester(t, testCustomSources, 880, 580)
	specs, err := parseImportedSources([]byte(`[
		{"name":"Library","type":"http","endpoint":"https://dup-name.example/resolve","enabled":true},
		{"name":"Other","type":"http","endpoint":"http://127.0.0.1:8080/resolve","enabled":true},
		{"name":"Fresh","type":"http","endpoint":"https://fresh.example/resolve","enabled":true},
		{"name":"Fresh","type":"http","endpoint":"https://fresh2.example/resolve","enabled":true},
		{"name":"Bad","type":"http","endpoint":"file:///invalid","enabled":true}
	]`))
	if err != nil {
		t.Fatal(err)
	}
	a.appendSources(specs)
	wait(t, posts, "append imported sources")()
	cfg, err := readSources(a.sources.path)
	if err != nil || len(cfg.Sources) != 2 {
		t.Fatalf("cfg=%+v err=%v", cfg, err)
	}
	if cfg.Sources[0].Name != "Library" || cfg.Sources[1].Name != "Fresh" || cfg.Sources[1].Enabled {
		t.Fatalf("unexpected import: %+v", cfg.Sources)
	}
}
