package customsource

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"time"
	"unicode/utf8"
)

// Config is the editable, versioned JSON document shared by Cloudy and the checker.
type Config struct {
	StrictLossless  bool           `json:"strictLossless,omitempty"`
	MinAACKbps      int            `json:"minAacKbps,omitempty"`
	RejectUnknown   bool           `json:"rejectUnknownBitrate,omitempty"`
	MinKbps         int            `json:"minKbps,omitempty"`
	PreferLossy     bool           `json:"preferLossy,omitempty"`
	Version         int            `json:"version"`
	Enabled         bool           `json:"enabled"`
	PreferHiRes     bool           `json:"preferHiRes"`
	DisableFailover bool           `json:"disableFailover,omitempty"`
	TimeoutMS       int            `json:"timeoutMs"`
	TotalTimeoutMS  int            `json:"totalTimeoutMs"`
	LogEnabled      bool           `json:"logEnabled"`
	Sources         []SourceConfig `json:"sources"`
}

type SourceConfig struct {
	// Script updates are local only. Never expose these through exported JSON
	// or signed declarative sources.
	ScriptURL      string      `json:"scriptURL,omitempty"`
	ScriptAuto     bool        `json:"scriptAuto,omitempty"`
	PreviousScript string      `json:"previousScript,omitempty"`
	Script         string      `json:"script,omitempty"`
	Pack           *Descriptor `json:"-"` // Verified in-memory restrictions only.
	Mapping        *Mapping    `json:"mapping,omitempty"`
	Description    string      `json:"description,omitempty"`
	Icon           string      `json:"icon,omitempty"`
	TimeoutMS      int         `json:"timeoutMs,omitempty"`
	Name           string      `json:"name"`
	Type           string      `json:"type"`
	Enabled        bool        `json:"enabled"`
	Endpoint       string      `json:"endpoint"`
	HealthEndpoint string      `json:"healthEndpoint,omitempty"`
	SearchEndpoint string      `json:"searchEndpoint,omitempty"`
}

func (s SourceConfig) HasScriptData() bool {
	return s.Script != "" || s.ScriptURL != "" || s.ScriptAuto || s.PreviousScript != ""
}

func DefaultConfig() Config {
	return Config{Version: 1, Enabled: true, PreferHiRes: true, TimeoutMS: 5000, TotalTimeoutMS: 8000}
}

const configLimit = 1 << 20

// Load returns nil, nil when disabled. A missing file is an os.ErrNotExist
// so the player can silently ignore it and the checker can explain it.
func Load(path string, logf func(string, ...any)) (*Manager, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, configLimit+1))
	if err != nil {
		return nil, err
	}
	cfg, err := Parse(b)
	if err != nil {
		return nil, err
	}
	return New(cfg, logf)
}

// Parse keeps disabled entries editable. New validates enabled sources.
func Parse(b []byte) (Config, error) {
	if len(b) > configLimit {
		return Config{}, errors.New("config exceeds 1 MiB")
	}
	b = bytes.TrimPrefix(b, []byte{0xef, 0xbb, 0xbf}) // Windows UTF-8 BOM
	if !utf8.Valid(b) || bytes.Equal(bytes.TrimSpace(b), []byte("null")) {
		return Config{}, errors.New("expected a UTF-8 config object")
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	cfg := DefaultConfig()
	// A saved file must state its switch; only a fresh install defaults on.
	cfg.Enabled = false
	cfg.Version = 0
	if dec.Decode(&cfg) != nil || dec.Decode(new(any)) != io.EOF {
		return Config{}, errors.New("invalid config JSON or unknown field")
	}
	if !cfg.Enabled && cfg.Version == 0 {
		cfg.Version = 1
	}
	return cfg, cfg.checkOptions()
}

func (cfg Config) checkOptions() error {
	switch cfg.MinAACKbps {
	case 0, 1, 64, 128, 192, 256, 320:
	default:
		return errors.New("invalid minimum AAC bitrate")
	}
	switch cfg.MinKbps {
	case 0, 1, 64, 128, 192, 256, 320:
	default:
		return errors.New("invalid minimum bitrate")
	}
	if cfg.Version != 1 {
		return errors.New("expected config version 1")
	}
	if cfg.TimeoutMS < 0 || cfg.TimeoutMS > 60000 || cfg.TotalTimeoutMS < 0 || cfg.TotalTimeoutMS > 60000 {
		return errors.New("timeout outside 0–60000 ms")
	}
	return nil
}

// New takes a snapshot of enabled sources. The UI can keep editing cfg.
func New(cfg Config, logf func(string, ...any)) (*Manager, error) {
	if !cfg.Enabled {
		return nil, nil
	}
	m, err := newManager(cfg, logf)
	if err != nil {
		return nil, err
	}
	for i, spec := range cfg.Sources {
		if !spec.Enabled {
			continue
		}
		s, err := registeredSource(spec)
		if err != nil {
			return nil, fmt.Errorf("source %d: %w", i+1, err)
		}
		m.sources = append(m.sources, s)
		if spec.TimeoutMS > 0 {
			m.limits[s.ID()] = time.Duration(spec.TimeoutMS) * time.Millisecond
		}
	}
	if len(m.sources) == 0 {
		return nil, nil
	}
	return m, nil
}

// newManager has cfg's options and no sources yet.
func newManager(cfg Config, logf func(string, ...any)) (*Manager, error) {
	if err := cfg.checkOptions(); err != nil {
		return nil, err
	}
	if cfg.TimeoutMS == 0 {
		cfg.TimeoutMS = DefaultConfig().TimeoutMS
	}
	if cfg.TotalTimeoutMS == 0 {
		cfg.TotalTimeoutMS = DefaultConfig().TotalTimeoutMS
	}
	m := &Manager{
		minKbps: cfg.MinKbps, minAACKbps: cfg.MinAACKbps, rejectUnknown: cfg.RejectUnknown, preferLossy: cfg.PreferLossy, limits: make(map[string]time.Duration),
		timeout:         time.Duration(cfg.TimeoutMS) * time.Millisecond,
		total:           time.Duration(cfg.TotalTimeoutMS) * time.Millisecond,
		preferHiRes:     cfg.PreferHiRes,
		disableFailover: cfg.DisableFailover,
	}
	if cfg.StrictLossless {
		m.minKbps = 0
	}
	if cfg.LogEnabled {
		m.logf = logf
	}
	return m, nil
}

func ValidateSource(spec SourceConfig) error {
	_, err := registeredSource(spec)
	return err
}

// CheckSource probes a single draft before the listener has enabled or saved it.
func CheckSource(ctx context.Context, spec SourceConfig, timeoutMS int) error {
	cfg := DefaultConfig()
	cfg.Enabled = true
	cfg.TimeoutMS = timeoutMS
	if spec.TimeoutMS > 0 {
		if spec.TimeoutMS > 60000 {
			return errors.New("invalid source timeout")
		}
		cfg.TimeoutMS = spec.TimeoutMS
	}
	spec.Enabled = true
	cfg.Sources = []SourceConfig{spec}
	m, err := New(cfg, nil)
	if err != nil {
		return err
	}
	return m.Check(ctx, nil)
}
