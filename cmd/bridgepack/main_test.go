package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Markio520/Cloudy-Music/internal/bridgecomponent"
)

func TestConcurrentPublication(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "same.cloudybridge")
	data := bytes.Repeat([]byte("fixture"), 20000)
	const writers = 8
	start := make(chan struct{})
	results := make(chan error, writers)
	for range writers {
		go func() {
			<-start
			results <- publish(path, data)
		}()
	}
	close(start)
	for range writers {
		if err := <-results; err != nil {
			t.Error(err)
		}
	}
	if err := publish(path, []byte("different")); err == nil {
		t.Fatal("accepted conflicting publication")
	}
	if got, err := os.ReadFile(path); err != nil || !bytes.Equal(got, data) {
		t.Fatal("published file not intact")
	}
	if files, err := os.ReadDir(dir); err != nil || len(files) != 1 {
		t.Fatal("unexpected staging residue")
	}
	if err := publish(dir, data); err == nil {
		t.Fatal("accepted a directory as a published file")
	}
}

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
	for _, name := range []string{m.SHA256 + ".exe", manifestName(m)} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(stageDir, name)
			save, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			bad := append([]byte(nil), save...)
			bad[len(bad)-1] ^= 1
			if err = os.WriteFile(path, bad, 0600); err != nil {
				t.Fatal(err)
			}
			if err = stage(signed, binPath, stageDir); err == nil {
				t.Error("staging reported success despite conflicting destination")
			}
			if got, err := os.ReadFile(path); err != nil || sha256Hex(got) != sha256Hex(bad) {
				t.Fatal("staging silently replaced an existing file")
			}
			if err = os.WriteFile(path, save, 0600); err != nil {
				t.Fatal(err)
			}
		})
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
