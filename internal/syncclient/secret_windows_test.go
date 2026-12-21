//go:build windows

package syncclient

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
)

func TestWindowsSecretStoreDPAPIRoundTrip(t *testing.T) {
	dir := t.TempDir()
	store := DefaultSecretStore()
	want := cloud.Device{
		Base:    "http://127.0.0.1:8080",
		Library: "lib-dpapi-test",
		Token:   "secret-token-value-12345",
	}
	if err := store.SaveDevice(dir, want); err != nil {
		t.Fatalf("SaveDevice failed: %v", err)
	}
	protectedPath := filepath.Join(dir, ProtectedDeviceFile)
	raw, err := os.ReadFile(protectedPath)
	if err != nil {
		t.Fatalf("expected protected file: %v", err)
	}
	if strings.Contains(string(raw), want.Token) {
		t.Fatalf("protected file leaked plaintext token")
	}
	got, ok, err := store.LoadDevice(dir)
	if err != nil || !ok {
		t.Fatalf("LoadDevice failed: ok=%v err=%v", ok, err)
	}
	if got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}

	cipher, err := store.Protect([]byte("library-login-secret"))
	if err != nil {
		t.Fatalf("Protect failed: %v", err)
	}
	plain, err := store.Unprotect(cipher)
	if err != nil {
		t.Fatalf("Unprotect failed: %v", err)
	}
	if string(plain) != "library-login-secret" {
		t.Fatalf("unexpected plain: %q", string(plain))
	}

	store.ClearDevice(dir)
	if _, err := os.Stat(protectedPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected protected file removed, stat err=%v", err)
	}
}

func TestWindowsSecretStoreLegacyMigration(t *testing.T) {
	dir := t.TempDir()
	want := cloud.Device{
		Base:    "http://127.0.0.1:9090",
		Library: "lib-legacy",
		Token:   "legacy-token-xyz",
	}
	legacyBytes, err := json.Marshal(want)
	if err != nil {
		t.Fatal(err)
	}
	legacyPath := filepath.Join(dir, LegacyDeviceFile)
	if err := os.WriteFile(legacyPath, legacyBytes, 0600); err != nil {
		t.Fatal(err)
	}

	store := &WindowsSecretStore{}
	got, ok, err := store.LoadDevice(dir)
	if err != nil || !ok {
		t.Fatalf("LoadDevice migration failed: ok=%v err=%v", ok, err)
	}
	if got != want {
		t.Fatalf("migrated device = %+v, want %+v", got, want)
	}
	if _, err := os.Stat(legacyPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected legacy file removed after verified migration, err=%v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, ProtectedDeviceFile)); err != nil {
		t.Fatalf("expected protected file created, err=%v", err)
	}
}

func TestWindowsSecretStoreMigrationPreservesLegacyOnReadbackFailure(t *testing.T) {
	dir := t.TempDir()
	want := cloud.Device{
		Base:    "http://127.0.0.1:9091",
		Library: "lib-fail",
		Token:   "keep-me-safe",
	}
	legacyBytes, _ := json.Marshal(want)
	legacyPath := filepath.Join(dir, LegacyDeviceFile)
	if err := os.WriteFile(legacyPath, legacyBytes, 0600); err != nil {
		t.Fatal(err)
	}

	store := &WindowsSecretStore{
		ProtectFunc: func(b []byte) ([]byte, error) { return append([]byte("enc:"), b...), nil },
		UnprotectFunc: func([]byte) ([]byte, error) {
			return nil, errors.New("simulated decrypt failure")
		},
	}
	if _, _, err := store.LoadDevice(dir); err == nil {
		t.Fatalf("expected migration failure when readback fails")
	}
	if _, err := os.Stat(legacyPath); err != nil {
		t.Fatalf("legacy file must be preserved on migration failure: %v", err)
	}
}

func TestWindowsSecretStoreSaveDevicePreservesExistingProtectedOnUnprotectFailure(t *testing.T) {
	dir := t.TempDir()
	orig := cloud.Device{
		Base:    "http://127.0.0.1:9092",
		Library: "lib-orig",
		Token:   "intact-original-token",
	}
	goodStore := &WindowsSecretStore{}
	if err := goodStore.SaveDevice(dir, orig); err != nil {
		t.Fatalf("initial SaveDevice failed: %v", err)
	}

	brokenStore := &WindowsSecretStore{
		ProtectFunc: func(b []byte) ([]byte, error) { return append([]byte("broken:"), b...), nil },
		UnprotectFunc: func([]byte) ([]byte, error) {
			return nil, errors.New("unprotect failed")
		},
	}
	next := cloud.Device{
		Base:    "http://127.0.0.1:9093",
		Library: "lib-new",
		Token:   "new-token",
	}
	if err := brokenStore.SaveDevice(dir, next); err == nil {
		t.Fatal("expected SaveDevice to fail when unprotect fails")
	}

	// Original protected file must remain completely untouched and readable.
	got, ok, err := goodStore.LoadDevice(dir)
	if err != nil || !ok || got != orig {
		t.Fatalf("existing protected credential was clobbered: got=%+v ok=%v err=%v", got, ok, err)
	}
}
