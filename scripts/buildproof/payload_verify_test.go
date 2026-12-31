package main

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"
	"testing"
)

type testCandidateSpec struct {
	omitFromInstaller      map[string]bool
	overrideInstallerBytes map[string][]byte
	extraInstallerFiles    map[string][]byte
	overrideServerZipBytes map[string][]byte
	corruptServerSums      bool
	overrideAliasBytes     []byte
}

func buildTestCandidate(t *testing.T, spec testCandidateSpec) string {
	t.Helper()
	root := t.TempDir()

	// Base file contents for the 15 non-manifest Player files.
	contents := map[string][]byte{
		"Cloudy Music.exe":             []byte("cloudy-music-exe-v2"),
		"fonts/LXGWWenKai-Medium.ttf":  []byte("font-medium-data"),
		"fonts/LXGWWenKai-Regular.ttf": []byte("font-regular-data"),
		"fonts/OFL.txt":                []byte("OFL license text"),
		"icon.png":                     []byte("png-icon-bytes"),
		"licenses/LICENSE":             []byte("AGPL-3.0"),
		"licenses/beat.txt":            []byte("beat license"),
		"licenses/credits.md":          []byte("credits"),
		"licenses/flacframe.txt":       []byte("flacframe license"),
		"licenses/lx-runtime.txt":      []byte("lx-runtime license"),
		"Server/Cloudy Server.exe":     []byte("cloudy-server-exe-v2"),
		"Server/cloudyd.exe":           []byte("cloudyd-exe-v2"),
		"Server/cloudyd-ctl.exe":       []byte("cloudyd-ctl-exe-v2"),
		"Server/LICENSE":               []byte("combined server license"),
		"Server/README.txt":            []byte("windows server readme"),
	}

	// Build Server/SHA256SUMS.txt from the 5 server payload files.
	var sumLines []string
	for _, name := range serverPayloadFiles {
		if name == "SHA256SUMS.txt" {
			continue
		}
		data := contents["Server/"+name]
		sum := sha256.Sum256(data)
		h := strings.ToUpper(hex.EncodeToString(sum[:]))
		if spec.corruptServerSums && name == "cloudyd.exe" {
			h = strings.Repeat("0", 64)
		}
		sumLines = append(sumLines, fmt.Sprintf("%s  %s", h, name))
	}
	contents["Server/SHA256SUMS.txt"] = []byte(strings.Join(sumLines, "\r\n") + "\r\n")

	writeFile := func(rel string, data []byte) {
		full := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, data, 0644); err != nil {
			t.Fatal(err)
		}
	}

	// 1. Write Player/*
	for _, rel := range requiredPlayerFiles() {
		writeFile("Player/"+rel, contents[rel])
	}

	// 2. Write Server/* + Cloudy-Server.exe
	for _, name := range serverPayloadFiles {
		writeFile("Server/"+name, contents["Server/"+name])
	}
	aliasData := contents["Server/Cloudy Server.exe"]
	if spec.overrideAliasBytes != nil {
		aliasData = spec.overrideAliasBytes
	}
	writeFile("Server/Cloudy-Server.exe", aliasData)

	// 3. Write Portable/Cloudy-Music-Portable.zip
	portableMap := map[string][]byte{}
	for _, rel := range requiredPlayerFiles() {
		portableMap[rel] = contents[rel]
	}
	writeZipFile(t, filepath.Join(root, "Portable", "Cloudy-Music-Portable.zip"), portableMap)

	// 4. Write Server/Cloudy-Server-Windows.zip
	serverZipMap := map[string][]byte{}
	for _, name := range serverPayloadFiles {
		data := contents["Server/"+name]
		if ov, ok := spec.overrideServerZipBytes[name]; ok {
			data = ov
		}
		serverZipMap[name] = data
	}
	writeZipFile(t, filepath.Join(root, "Server", "Cloudy-Server-Windows.zip"), serverZipMap)

	// 5. Write Installer/Cloudy-Music-Setup.exe (stored as a ZIP archive for isolated extraction tests).
	installerMap := map[string][]byte{
		"$PLUGINSDIR/modern-wizard.bmp": []byte("bmp"),
		"$PLUGINSDIR/nsDialogs.dll":     []byte("dll"),
		"$PLUGINSDIR/nsExec.dll":        []byte("dll"),
		"$PLUGINSDIR/System.dll":        []byte("dll"),
	}
	for _, rel := range requiredPlayerFiles() {
		if spec.omitFromInstaller[rel] {
			continue
		}
		data := contents[rel]
		if ov, ok := spec.overrideInstallerBytes[rel]; ok {
			data = ov
		}
		installerMap[rel] = data
	}
	for rel, data := range spec.extraInstallerFiles {
		installerMap[rel] = data
	}
	writeZipFile(t, filepath.Join(root, "Installer", "Cloudy-Music-Setup.exe"), installerMap)

	writeTestRootManifest(t, root)
	return root
}

func writeZipFile(t *testing.T, path string, files map[string][]byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	for name, data := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(data); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestVerifyCandidatePayload_CompleteAndConsistent(t *testing.T) {
	root := buildTestCandidate(t, testCandidateSpec{})
	err := verifyCandidatePayload(root, payloadVerifyOptions{
		ExtractInstaller: extractZipArchive,
	})
	if err != nil {
		t.Fatalf("expected valid candidate to pass, got error: %v", err)
	}

	// If 7z.exe is available on this machine, also verify end-to-end extraction with real 7z.exe.
	if sevenZip, err := findSevenZip(""); err == nil {
		if err := verifyCandidatePayload(root, payloadVerifyOptions{SevenZip: sevenZip}); err != nil {
			t.Fatalf("expected valid candidate to pass with real 7z (%s), got error: %v", sevenZip, err)
		}
	}
}

func TestVerifyCandidatePayload_MissingServerComponent(t *testing.T) {
	t.Run("missing server binary inside installer", func(t *testing.T) {
		root := buildTestCandidate(t, testCandidateSpec{
			omitFromInstaller: map[string]bool{
				"Server/cloudyd.exe": true,
			},
		})
		err := verifyCandidatePayload(root, payloadVerifyOptions{
			ExtractInstaller: extractZipArchive,
		})
		if err == nil {
			t.Fatal("expected failure when installer is missing Server/cloudyd.exe")
		}
		if !strings.Contains(err.Error(), "Server/cloudyd.exe") {
			t.Fatalf("expected error mentioning Server/cloudyd.exe, got: %v", err)
		}
	})

	t.Run("missing entire server directory inside installer", func(t *testing.T) {
		omit := map[string]bool{}
		for _, f := range serverPayloadFiles {
			omit["Server/"+f] = true
		}
		root := buildTestCandidate(t, testCandidateSpec{
			omitFromInstaller: omit,
		})
		err := verifyCandidatePayload(root, payloadVerifyOptions{
			ExtractInstaller: extractZipArchive,
		})
		if err == nil {
			t.Fatal("expected failure when installer is missing all Server/* components")
		}
		if !strings.Contains(err.Error(), "installer missing required payload file") {
			t.Fatalf("unexpected error: %v", err)
		}
	})
}

func TestVerifyCandidatePayload_StaleServerVersionMismatch(t *testing.T) {
	t.Run("stale cloudyd inside installer", func(t *testing.T) {
		root := buildTestCandidate(t, testCandidateSpec{
			overrideInstallerBytes: map[string][]byte{
				"Server/cloudyd.exe": []byte("cloudyd-exe-v1-stale"),
			},
		})
		err := verifyCandidatePayload(root, payloadVerifyOptions{
			ExtractInstaller: extractZipArchive,
		})
		if err == nil {
			t.Fatal("expected failure when installer contains stale Server/cloudyd.exe")
		}
		if !strings.Contains(err.Error(), "installer payload hash mismatch") {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	t.Run("stale cloudyd inside standalone server zip", func(t *testing.T) {
		root := buildTestCandidate(t, testCandidateSpec{
			overrideServerZipBytes: map[string][]byte{
				"cloudyd.exe": []byte("cloudyd-exe-v1-stale"),
			},
		})
		err := verifyCandidatePayload(root, payloadVerifyOptions{
			ExtractInstaller: extractZipArchive,
		})
		if err == nil {
			t.Fatal("expected failure when standalone server zip contains stale cloudyd.exe")
		}
		if !strings.Contains(err.Error(), "server zip payload hash mismatch") {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	t.Run("stale Cloudy-Server.exe alias", func(t *testing.T) {
		root := buildTestCandidate(t, testCandidateSpec{
			overrideAliasBytes: []byte("cloudy-server-exe-v1-stale"),
		})
		err := verifyCandidatePayload(root, payloadVerifyOptions{
			ExtractInstaller: extractZipArchive,
		})
		if err == nil {
			t.Fatal("expected failure when Server/Cloudy-Server.exe does not match Server/Cloudy Server.exe")
		}
		if !strings.Contains(err.Error(), "Cloudy-Server.exe hash mismatch") {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	t.Run("optional Uninstall.exe extracted by 7z is allowed", func(t *testing.T) {
		root := buildTestCandidate(t, testCandidateSpec{
			extraInstallerFiles: map[string][]byte{
				"Uninstall.exe": []byte("nsis-uninstaller-stub"),
			},
		})
		if err := verifyCandidatePayload(root, payloadVerifyOptions{
			ExtractInstaller: extractZipArchive,
		}); err != nil {
			t.Fatalf("expected Uninstall.exe to be allowed, got: %v", err)
		}
	})

	t.Run("unexpected extra file inside installer is rejected", func(t *testing.T) {
		root := buildTestCandidate(t, testCandidateSpec{
			extraInstallerFiles: map[string][]byte{
				"unexpected.exe": []byte("unexpected"),
			},
		})
		err := verifyCandidatePayload(root, payloadVerifyOptions{
			ExtractInstaller: extractZipArchive,
		})
		if err == nil || !strings.Contains(err.Error(), "installer contains unexpected file: unexpected.exe") {
			t.Fatalf("expected unexpected file rejection, got: %v", err)
		}
	})
}

func TestVerifyCandidatePayload_ServerManifestDigestMismatch(t *testing.T) {
	root := buildTestCandidate(t, testCandidateSpec{
		corruptServerSums: true,
	})
	err := verifyCandidatePayload(root, payloadVerifyOptions{
		ExtractInstaller: extractZipArchive,
	})
	if err == nil {
		t.Fatal("expected failure when Server/SHA256SUMS.txt digest does not match actual file")
	}
	if !strings.Contains(err.Error(), "server manifest digest mismatch") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestVerifyWithOptions_WorkingTreeSnapshot(t *testing.T) {
	const sum = "\nexample.org/m v1.2.3 h1:abc\n"
	const credits = "### example.org/m v1.2.3 (LICENSE)\n"
	makeInfo := func(modified, rev string) *debug.BuildInfo {
		m := &debug.Module{Path: "example.org/m", Version: "v1.2.3", Sum: "h1:abc"}
		b := &debug.BuildInfo{
			GoVersion: "go1.27.5",
			Path:      module,
			Main:      debug.Module{Path: module},
			Deps:      []*debug.Module{m},
		}
		settings := map[string]string{
			"GOOS":         "windows",
			"GOARCH":       "amd64",
			"GOAMD64":      "v1",
			"CGO_ENABLED":  "0",
			"-trimpath":    "true",
			"vcs":          "git",
			"vcs.revision": rev,
			"vcs.modified": modified,
			"-buildmode":   "exe",
			"-tags":        "mygo_noinspector",
		}
		for k, v := range settings {
			b.Settings = append(b.Settings, debug.BuildSetting{Key: k, Value: v})
		}
		return b
	}

	// Default mode still rejects vcs.modified=true.
	if _, err := verifyWithOptions(makeInfo("true", "rev"), "", "rev", "go1.27.5", sum, credits, false); err == nil {
		t.Fatal("default mode must reject vcs.modified=true")
	}
	// Working-tree snapshot mode accepts vcs.modified=true when base revision & all other checks match.
	if _, err := verifyWithOptions(makeInfo("true", "rev"), "", "rev", "go1.27.5", sum, credits, true); err != nil {
		t.Fatalf("working-tree mode should accept vcs.modified=true, got: %v", err)
	}
	// Working-tree snapshot mode still rejects mismatched base revision.
	if _, err := verifyWithOptions(makeInfo("true", "other"), "", "rev", "go1.27.5", sum, credits, true); err == nil {
		t.Fatal("working-tree mode must still reject wrong base revision")
	}
}

func TestPackSnapshotAndVerifySource(t *testing.T) {
	srcDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(srcDir, "go.mod"), []byte("module example.com/test\n"), 0644); err != nil {
		t.Fatal(err)
	}
	sub := filepath.Join(srcDir, "internal", "demo")
	if err := os.MkdirAll(sub, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sub, "a.go"), []byte("package demo\n"), 0644); err != nil {
		t.Fatal(err)
	}
	archivePath := filepath.Join(t.TempDir(), "source.zip")
	if err := packSnapshot(srcDir, archivePath, "deadbeef"); err != nil {
		t.Fatalf("packSnapshot failed: %v", err)
	}
	if err := verifySource(archivePath, "deadbeef", os.DirFS(srcDir), false); err != nil {
		t.Fatalf("verifySource on packed snapshot failed: %v", err)
	}
	// Mutating a file after snapshotting must be caught by verifySource.
	if err := os.WriteFile(filepath.Join(sub, "a.go"), []byte("package demo // mutated\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := verifySource(archivePath, "deadbeef", os.DirFS(srcDir), false); err == nil {
		t.Fatal("expected verifySource to detect mutated snapshot file")
	}
}
