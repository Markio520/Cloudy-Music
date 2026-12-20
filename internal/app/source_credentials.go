package app

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/Markio520/Cloudy-Music/internal/customsource"
)

const loginEnv = "CLOUDY_MUSIC_SOURCE_CREDENTIALS"

var inheritedLogins = os.Getenv(loginEnv)
var loginLock sync.Mutex

type libraryLogin struct{ Type, Endpoint, Username, Password, Token string }

func (l libraryLogin) matches(d customsource.SourceConfig) bool {
	return l.Type == d.Type && l.Endpoint == d.Endpoint
}
func (s *sourceSettings) login(d customsource.SourceConfig) libraryLogin {
	l := libraryLogin{Type: d.Type, Endpoint: d.Endpoint}
	switch d.Type {
	case "webdav", "navidrome":
		l.Username, l.Password = strings.TrimSpace(s.username), s.secret
	case "jellyfin", "openlist":
		l.Token = s.secret
	default:
		return libraryLogin{}
	}
	return l
}

func (s *sourceSettings) nextLogins(cfg customsource.Config) ([]libraryLogin, bool) {
	var next []libraryLogin
	var add libraryLogin
	if s.open && !s.removing && s.secret != "" {
		add = s.login(s.draft)
		add.Endpoint = strings.TrimSpace(add.Endpoint)
	}
	for _, old := range s.credentials {
		for _, d := range cfg.Sources {
			if old.matches(d) && !add.matches(d) {
				next = append(next, old)
				break
			}
		}
	}
	if add.Type != "" {
		return append(next, add), true
	}
	return next, len(next) != len(s.credentials)
}

func loginFile(path string) string { return filepath.Join(filepath.Dir(path), "source-logins.bin") }
func readLibraryLogins(path string) ([]libraryLogin, error) {
	b, err := os.ReadFile(loginFile(path))
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	raw, err := decodeLibraryLogins(b)
	if err != nil {
		return nil, err
	}
	var list []libraryLogin
	err = json.Unmarshal(raw, &list)
	return list, err
}
func writeLibraryLogins(path string, list []libraryLogin) error {
	raw, err := json.Marshal(list)
	if err != nil {
		return err
	}
	cipher, err := encodeLibraryLogins(raw)
	if err != nil {
		return err
	}
	return writeFileAtomic(loginFile(path), cipher, 0600)
}

// The existing adapters read only the process environment. Never write the
// combined list to a config file or pass it to the server or bridge.
func publishLogins(list []libraryLogin) error {
	loginLock.Lock()
	defer loginLock.Unlock()
	return setLogins(list, inheritedLogins)
}
func setLogins(list []libraryLogin, base string) error {
	var entries []json.RawMessage
	for _, l := range list {
		b, err := json.Marshal(l)
		if err != nil {
			return err
		}
		entries = append(entries, b)
	}
	var inherited []json.RawMessage
	if json.Unmarshal([]byte(base), &inherited) == nil {
		entries = append(entries, inherited...)
	}
	raw, err := json.Marshal(entries)
	if err != nil {
		return err
	}
	return os.Setenv(loginEnv, string(raw))
}
func checkWithLogin(ctx context.Context, d customsource.SourceConfig, timeout int, l libraryLogin) error {
	if l.Type != "" {
		loginLock.Lock()
		defer loginLock.Unlock()
		base, ok := os.LookupEnv(loginEnv)
		if err := setLogins([]libraryLogin{l}, base); err != nil {
			return err
		}
		if ok {
			defer os.Setenv(loginEnv, base)
		} else {
			defer os.Unsetenv(loginEnv)
		}
	}
	return customsource.CheckSource(ctx, d, timeout)
}
func childEnvironment() []string {
	env := os.Environ()
	out := env[:0]
	for _, v := range env {
		k, _, _ := strings.Cut(v, "=")
		if !strings.EqualFold(k, loginEnv) {
			out = append(out, v)
		}
	}
	return out
}
