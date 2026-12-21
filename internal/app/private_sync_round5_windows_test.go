package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
)

func TestRound5CredentialDPAPIMigration(t *testing.T) {
	dir := t.TempDir()
	orig := cloud.Device{
		Base:    "https://sync.example.com",
		Token:   cloud.ID(),
		Library: cloud.ID(),
	}
	raw, err := json.Marshal(orig)
	if err != nil {
		t.Fatal(err)
	}
	legacyPath := filepath.Join(dir, legacyDeviceFile)
	if err := os.WriteFile(legacyPath, raw, 0600); err != nil {
		t.Fatal(err)
	}

	// Failure during protection must leave the legacy file intact and not downgrade.
	oldHook := protectBytesHook
	protectBytesHook = func([]byte) ([]byte, error) { return nil, os.ErrPermission }
	_, _, err = loadProtectedDevice(dir)
	protectBytesHook = oldHook
	if err == nil {
		t.Fatal("expected migration error when DPAPI fails")
	}
	if _, statErr := os.Stat(legacyPath); statErr != nil {
		t.Fatalf("legacy plaintext file lost after failed migration: %v", statErr)
	}

	// Normal migration writes DPAPI protected file, reads back, verifies, then removes legacy plaintext.
	got, ok, err := loadProtectedDevice(dir)
	if err != nil || !ok || got != orig {
		t.Fatalf("migration failed: got=%+v ok=%v err=%v", got, ok, err)
	}
	if _, statErr := os.Stat(legacyPath); !os.IsNotExist(statErr) {
		t.Fatalf("legacy plaintext file still present after verified migration: %v", statErr)
	}
	protBytes, err := os.ReadFile(filepath.Join(dir, protectedDeviceFile))
	if err != nil || strings.Contains(string(protBytes), orig.Token) {
		t.Fatalf("protected file missing or exposes plaintext token: err=%v", err)
	}

	// Corrupted protected file must fail explicitly without silent downgrade.
	if err := os.WriteFile(filepath.Join(dir, protectedDeviceFile), []byte(`{"format":1,"dpapi":"AAAA"}`), 0600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := loadProtectedDevice(dir); err == nil {
		t.Fatal("expected corrupted protected file to fail")
	}
}
