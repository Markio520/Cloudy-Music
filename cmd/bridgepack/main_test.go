package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Markio520/Cloudy-Music/internal/bridgecomponent"
)

func TestBridgePackLifecycle(t *testing.T) {
	dir := t.TempDir()
	seed := filepath.Join(dir, "bridge.seed")
	if err := run([]string{"keygen", seed}); err != nil {
		t.Fatal(err)
	}
	if err := run([]string{"keygen", seed}); err == nil {
		t.Fatal("keygen overwrote an existing seed")
	}
	info, err := os.Stat(seed)
	if err != nil || info.Size() != 32 {
		t.Fatalf("seed not 32 bytes: %v", err)
	}

	bin := make([]byte, bridgecomponent.MinBinary+5)
	for i := range bin {
		bin[i] = byte(i)
	}
	binPath := filepath.Join(dir, "cloudy-sources-bridge.exe")
	if err := os.WriteFile(binPath, bin, 0600); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(bin)
	m := bridgecomponent.Manifest{
		Schema: 1, Component: bridgecomponent.Component, Version: "1.3.0", OS: "windows", Arch: "amd64",
		Protocol: bridgecomponent.Protocol, Size: int64(len(bin)), SHA256: hex.EncodeToString(sum[:]),
		MinClient: "1.0.0", Notes: "test bridge",
	}
	mj, _ := json.Marshal(m)
	manifest := filepath.Join(dir, "manifest.json")
	if err := os.WriteFile(manifest, mj, 0600); err != nil {
		t.Fatal(err)
	}
	signed := filepath.Join(dir, "bridge.cloudybridge")
	if err := run([]string{"sign", seed, manifest, signed}); err != nil {
		t.Fatal(err)
	}
	if err := run([]string{"sign", seed, manifest, signed}); err == nil {
		t.Fatal("sign overwrote an existing manifest")
	}
	if err := run([]string{"verify", signed}); err != nil {
		t.Fatal(err)
	}

	stageDir := filepath.Join(dir, "server-bridge")
	if err := run([]string{"stage", signed, binPath, stageDir}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(stageDir, hex.EncodeToString(sum[:])+".exe")); err != nil {
		t.Fatal("staged binary missing")
	}
	if _, err := os.Stat(filepath.Join(stageDir, "cloudy-sources-bridge-1.3.0-windows-amd64.cloudybridge")); err != nil {
		t.Fatal("staged manifest missing")
	}
	// Staging again with the same files is idempotent.
	if err := run([]string{"stage", signed, binPath, stageDir}); err != nil {
		t.Fatalf("idempotent stage failed: %v", err)
	}
	// A different binary is refused and nothing is written for it.
	wrong := filepath.Join(dir, "wrong.exe")
	badBin := append([]byte(nil), bin...)
	badBin[0] ^= 0xff
	if err := os.WriteFile(wrong, badBin, 0600); err != nil {
		t.Fatal(err)
	}
	if err := run([]string{"stage", signed, wrong, filepath.Join(dir, "other")}); err == nil || !strings.Contains(err.Error(), "摘要") {
		t.Fatalf("mismatched binary staged: %v", err)
	}
	// A manifest with an unknown field cannot be signed.
	var raw map[string]any
	_ = json.Unmarshal(mj, &raw)
	raw["args"] = []string{"--evil"}
	badJSON, _ := json.Marshal(raw)
	badManifest := filepath.Join(dir, "bad.json")
	_ = os.WriteFile(badManifest, badJSON, 0600)
	if err := run([]string{"sign", seed, badManifest, filepath.Join(dir, "bad.cloudybridge")}); err == nil {
		t.Fatal("manifest with args signed")
	}
}
