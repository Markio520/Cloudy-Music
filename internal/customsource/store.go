package customsource

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/Markio520/Cloudy-Music/internal/atomicfile"
)

// ReadConfig reads and parses a custom-sources JSON config file from path.
func ReadConfig(path string) (Config, error) {
	f, err := os.Open(path)
	if err != nil {
		return Config{}, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, configLimit+1))
	if err != nil {
		return Config{}, err
	}
	return Parse(b)
}

// WriteConfig serializes cfg as indented JSON (capped at 1 MiB) and writes it
// atomically to path.
func WriteConfig(path string, cfg Config) error {
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	if len(data)+1 > configLimit {
		return errors.New("source configuration exceeds 1 MiB")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	part := path + ".part"
	if err := os.WriteFile(part, append(data, '\n'), 0o600); err != nil {
		_ = os.Remove(part)
		return err
	}
	if err := atomicfile.Replace(part, path); err != nil {
		_ = os.Remove(part)
		return err
	}
	return nil
}

// PlaybackConfig returns the enabled source order seen by New after merging
// packages. Subscription metadata and rollback copies never reach playback.
func PlaybackConfig(cfg Config) Config {
	sources := cfg.Sources
	cfg.Sources = nil
	if cfg.Enabled {
		for _, spec := range sources {
			if spec.Enabled {
				spec.ScriptURL, spec.ScriptAuto, spec.PreviousScript = "", false, ""
				cfg.Sources = append(cfg.Sources, spec)
			}
		}
	}
	return cfg
}

// TopologyConfig isolates the enabled source set, order, endpoints, scripts
// and pack/mapping restrictions from non-interrupting runtime policy and
// diagnostic preferences.
func TopologyConfig(cfg Config) Config {
	cfg = PlaybackConfig(cfg)
	cfg.LogEnabled = false
	cfg.DisableFailover = false
	cfg.TimeoutMS = 0
	cfg.TotalTimeoutMS = 0
	cfg.StrictLossless = false
	cfg.PreferLossy = false
	cfg.PreferHiRes = false
	cfg.MinKbps = 0
	cfg.MinAACKbps = 0
	cfg.RejectUnknown = false
	return cfg
}

// IsScriptSource reports whether spec is an executable LX script source or
// carries local script update/rollback metadata.
func IsScriptSource(spec SourceConfig) bool {
	return strings.EqualFold(strings.TrimSpace(spec.Type), "lx") || spec.HasScriptData()
}

// ExportConfig returns a copy of cfg with all script sources removed so local
// scripts are never exported in shared JSON files.
func ExportConfig(cfg Config) Config {
	out := cfg
	out.Sources = slices.DeleteFunc(slices.Clone(cfg.Sources), IsScriptSource)
	return out
}

// SourceOrder returns a map from source ID (via Describe) to its first index
// in cfg.Sources, preserving configured priority order.
func SourceOrder(cfg Config) map[string]int {
	order := map[string]int{}
	for i, spec := range cfg.Sources {
		if id := Describe(spec).ID; id != "" {
			if _, seen := order[id]; !seen {
				order[id] = i
			}
		}
	}
	return order
}

// ValidateDraft normalizes a source draft and checks name length, endpoint
// presence, and protocol/origin constraints via ValidateSource.
func ValidateDraft(d SourceConfig) (SourceConfig, string, bool) {
	d.Name, d.Endpoint = strings.TrimSpace(d.Name), strings.TrimSpace(d.Endpoint)
	d.HealthEndpoint, d.SearchEndpoint = strings.TrimSpace(d.HealthEndpoint), strings.TrimSpace(d.SearchEndpoint)
	if d.Type == "" {
		d.Type = "http"
	}
	switch {
	case d.Name == "":
		return d, "请填写音源名称", false
	case len([]rune(d.Name)) > 48:
		return d, "音源名称最多 48 个字符", false
	case d.Endpoint == "":
		return d, "请填写解析地址", false
	case ValidateSource(d) != nil:
		return d, "请使用同一服务的 HTTPS 地址，本机可使用 HTTP", false
	default:
		return d, "", true
	}
}

// ParseImportedSources accepts a full Config (through the strict config
// parser), a single SourceConfig object, or an array of SourceConfig objects.
// Imported entries are always disabled regardless of what the input claims,
// and script sources are rejected.
func ParseImportedSources(b []byte) ([]SourceConfig, error) {
	if len(b) > configLimit {
		return nil, errors.New("source import exceeds 1 MiB")
	}
	trimmed := bytes.TrimSpace(bytes.TrimPrefix(b, []byte{0xef, 0xbb, 0xbf}))
	if len(trimmed) == 0 || !utf8.Valid(trimmed) || bytes.Equal(trimmed, []byte("null")) {
		return nil, errors.New("expected a UTF-8 source object, array or config")
	}
	var specs []SourceConfig
	switch trimmed[0] {
	case '[':
		if err := decodeStrictSources(trimmed, &specs); err != nil {
			return nil, errors.New("invalid source array JSON or unknown field")
		}
	case '{':
		if cfg, err := Parse(b); err == nil {
			specs = cfg.Sources
		} else {
			var one SourceConfig
			if err := decodeStrictSources(trimmed, &one); err != nil {
				return nil, errors.New("invalid source JSON or unknown field")
			}
			specs = []SourceConfig{one}
		}
	default:
		return nil, errors.New("expected a source object, array or config")
	}
	for i := range specs {
		if IsScriptSource(specs[i]) {
			return nil, errors.New("scripts require separate permission review")
		}
		specs[i].Enabled = false
		specs[i].Pack = nil
	}
	return specs, nil
}

func decodeStrictSources(b []byte, out any) error {
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if err := dec.Decode(out); err != nil {
		return err
	}
	if err := dec.Decode(new(any)); err != io.EOF {
		return errors.New("trailing JSON data")
	}
	return nil
}

// ReadImportedSources reads a regular JSON file (up to 1 MiB) and parses it
// via ParseImportedSources.
func ReadImportedSources(path string) ([]SourceConfig, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if info, err := f.Stat(); err != nil || !info.Mode().IsRegular() {
		return nil, os.ErrInvalid
	}
	b, err := io.ReadAll(io.LimitReader(f, configLimit+1))
	if err != nil {
		return nil, err
	}
	return ParseImportedSources(b)
}

// FilterImportCandidates returns only valid, non-script, non-conflicting new
// sources from specs compared against existing, all forced to Enabled=false.
func FilterImportCandidates(existing, specs []SourceConfig, conflict func(SourceConfig) bool) []SourceConfig {
	var valid []SourceConfig
	names, urls := map[string]bool{}, map[string]bool{}
	for _, d := range existing {
		names[strings.ToLower(strings.TrimSpace(d.Name))], urls[d.Endpoint] = true, true
	}
	for _, d := range specs {
		d.Name = strings.TrimSpace(d.Name)
		name := strings.ToLower(d.Name)
		if IsScriptSource(d) || (conflict != nil && conflict(d)) || names[name] || urls[d.Endpoint] || ValidateSource(d) != nil || len([]rune(d.Name)) > 48 {
			continue
		}
		names[name], urls[d.Endpoint] = true, true
		d.Enabled = false
		valid = append(valid, d)
	}
	return valid
}

// FullCheckCandidates selects up to 5 tracks suitable for full-decode source
// verification (skipping >10min tracks and preferring tracks >=30s or unknown).
func FullCheckCandidates(tracks []Track) []Track {
	const limit = 5
	var preferred, fallback []Track
	for _, tr := range tracks {
		if tr.DurationMS > 600000 {
			continue
		}
		if tr.DurationMS == 0 || tr.DurationMS >= 30000 {
			preferred = append(preferred, tr)
			if len(preferred) >= limit {
				return preferred
			}
		} else if len(fallback) < limit {
			fallback = append(fallback, tr)
		}
	}
	if len(preferred) > 0 {
		return preferred
	}
	return fallback
}
