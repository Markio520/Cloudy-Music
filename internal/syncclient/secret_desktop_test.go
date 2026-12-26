//go:build !android && !ios

package syncclient

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"

	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
)

type memoryKeyring struct {
	mu     sync.Mutex
	keys   map[string][]byte
	locked bool
}

func (v *memoryKeyring) StoreKey(id string, key []byte) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.locked || v.keys[id] != nil || len(key) != 32 {
		return ErrKeyringUnavailable
	}
	if v.keys == nil {
		v.keys = map[string][]byte{}
	}
	v.keys[id] = bytes.Clone(key)
	return nil
}

func (v *memoryKeyring) LoadKey(id string) ([]byte, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.locked || v.keys[id] == nil {
		return nil, ErrKeyringUnavailable
	}
	return bytes.Clone(v.keys[id]), nil
}

func TestDesktopKeyringMigrationAndReopen(t *testing.T) {
	dir := t.TempDir()
	d := cloud.Device{Library: "example", Base: "http://127.0.0.1:8080", Token: "test-device-credential"}
	v := &memoryKeyring{locked: true}
	s := NewKeyringStore(v)
	legacy, dst := filepath.Join(dir, LegacyDeviceFile), filepath.Join(dir, ProtectedDeviceFile)
	data, err := json.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(legacy, data, 0600); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := s.LoadDevice(dir); ok || err == nil {
		t.Fatal("migration without an unlocked keyring")
	}
	if current, err := os.ReadFile(legacy); err != nil || !bytes.Equal(current, data) {
		t.Fatal("failed migration changed the legacy credential")
	}
	if _, err := os.Stat(dst); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("locked migration wrote a credential")
	}
	v.locked = false
	if got, ok, err := s.LoadDevice(dir); !ok || err != nil || got != d {
		t.Fatal("migration failed", err)
	}
	if _, err := os.Stat(legacy); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("plaintext survived migration")
	}
	raw, err := os.ReadFile(dst)
	if err != nil || bytes.Contains(raw, []byte(d.Token)) || !bytes.HasPrefix(raw, []byte(keyringHeader)) {
		t.Fatal("bad protected device file", err)
	}
	restart := NewKeyringStore(v)
	if got, ok, err := restart.LoadDevice(dir); !ok || err != nil || got != d {
		t.Fatal("restart lost credentials", err)
	}
	login := bytes.Repeat([]byte("synthetic"), 3000)
	cipher, err := restart.Protect(login)
	if err != nil || bytes.Contains(cipher, login) {
		t.Fatal("bad protected login", err)
	}
	if plain, err := s.Unprotect(cipher); err != nil || !bytes.Equal(plain, login) {
		t.Fatal("login did not survive restart", err)
	}
	if _, err := s.Unprotect(raw); err == nil {
		t.Fatal("device file accepted as login data")
	}
	if len(v.keys) != 1 {
		t.Fatal("unnecessary new key at restart")
	}
	v.locked = true
	if err := restart.SaveDevice(dir, d); err == nil {
		t.Fatal("reported a save with a locked keyring")
	}
	if current, err := os.ReadFile(dst); err != nil || !bytes.Equal(current, raw) {
		t.Fatal("failed save replaced protected credential")
	}
	v.locked = false
	if err := os.WriteFile(legacy, data, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dst, []byte("incomplete"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := s.LoadDevice(dir); ok || err == nil {
		t.Fatal("unreadable protected file restored obsolete legacy authorization")
	}
	if err := s.ClearDevice(dir); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := s.LoadDevice(dir); ok || err != nil {
		t.Fatal("disconnect failed", err)
	}
}

func TestDesktopKeyringParallelFirstUse(t *testing.T) {
	v := &memoryKeyring{}
	s := NewKeyringStore(v)
	var group sync.WaitGroup
	for i := range 16 {
		group.Go(func() {
			data := []byte{byte(i)}
			sealed, err := s.Protect(data)
			if err != nil {
				t.Error(err)
				return
			}
			if got, err := s.Unprotect(sealed); err != nil || !bytes.Equal(got, data) {
				t.Error("concurrent login lost", err)
			}
		})
	}
	group.Wait()
	if len(v.keys) != 1 {
		t.Fatalf("stored %d keys for one profile", len(v.keys))
	}
}

func TestDisconnectDoesNotResurrectLegacyDevice(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, ProtectedDeviceFile)
	legacy := filepath.Join(dir, LegacyDeviceFile)
	if err := os.WriteFile(path, []byte("current"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(legacy, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(legacy, "blocked"), []byte("test"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := removeDeviceFiles(dir); err == nil {
		t.Fatal("reported success with a blocked path")
	}
	if b, err := os.ReadFile(path); err != nil || string(b) != "current" {
		t.Fatal("removed active credential before clearing the legacy path")
	}
}
