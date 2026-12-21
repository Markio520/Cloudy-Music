package main

import (
	"archive/tar"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func writePackageFixture(t *testing.T, dir string, manageContent []byte) {
	t.Helper()
	files := map[string][]byte{
		"cloudyd":                   {0x7f, 'E', 'L', 'F', 0x02, 0x01, 0x01, 0x00, '\r', '\n'}, // ELF binary may contain arbitrary bytes
		"cloudyd-ctl":               {0x7f, 'E', 'L', 'F', 0x02, 0x01, 0x01, 0x00},
		"manage-server.sh":          manageContent,
		"cloudy-server.service":     []byte("[Unit]\nDescription=Test\n"),
		"cloudy-server.env.example": []byte("CLOUDYD_DIR=/var/lib/cloudy-server\n"),
		"README-LINUX.txt":          []byte("Cloudy Server\n"),
		"LICENSE":                   []byte("GNU AGPL v3\n"),
	}
	var sumLines []string
	for name, data := range files {
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o644); err != nil {
			t.Fatalf("write fixture %s: %v", name, err)
		}
		sumLines = append(sumLines, sha256Hex(data)+"  "+name)
	}
	if err := os.WriteFile(filepath.Join(dir, "SHA256SUMS.txt"), []byte(strings.Join(sumLines, "\n")+"\n"), 0o644); err != nil {
		t.Fatalf("write SHA256SUMS.txt: %v", err)
	}
}

type rawTarEntry struct {
	name     string
	typeflag byte
	mode     int64
	body     []byte
}

func writeRawTarGz(t *testing.T, outPath string, entries []rawTarEntry) {
	t.Helper()
	f, err := os.Create(outPath)
	if err != nil {
		t.Fatalf("create raw tar.gz: %v", err)
	}
	defer f.Close()
	gw := gzip.NewWriter(f)
	tw := tar.NewWriter(gw)
	for _, e := range entries {
		hdr := &tar.Header{
			Name:     e.name,
			Typeflag: e.typeflag,
			Mode:     e.mode,
			Size:     int64(len(e.body)),
			Uid:      0,
			Gid:      0,
			Uname:    "root",
			Gname:    "root",
		}
		if err := tw.WriteHeader(hdr); err != nil {
			t.Fatalf("write header %s: %v", e.name, err)
		}
		if len(e.body) > 0 {
			if _, err := tw.Write(e.body); err != nil {
				t.Fatalf("write body %s: %v", e.name, err)
			}
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatalf("close tar: %v", err)
	}
	if err := gw.Close(); err != nil {
		t.Fatalf("close gzip: %v", err)
	}
}

func TestPackAndVerifySuccess(t *testing.T) {
	tmp := t.TempDir()
	pkgDir := filepath.Join(tmp, "cloudy-server-linux-amd64")
	if err := os.MkdirAll(pkgDir, 0o755); err != nil {
		t.Fatal(err)
	}
	writePackageFixture(t, pkgDir, []byte("#!/usr/bin/env bash\necho ok\n"))

	outArchive := filepath.Join(tmp, "cloudy-server-linux-amd64.tar.gz")
	execSet := parseExecSet(defaultExecNames)
	if err := packDir(pkgDir, outArchive, "", execSet); err != nil {
		t.Fatalf("packDir failed: %v", err)
	}
	if err := verifyArchive(outArchive, execSet); err != nil {
		t.Fatalf("verifyArchive failed on valid archive: %v", err)
	}

	// Inspect tar headers directly to confirm Uid/Gid/Uname/Gname and modes.
	f, err := os.Open(outArchive)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	gr, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	defer gr.Close()
	tr := tar.NewReader(gr)
	for {
		hdr, err := tr.Next()
		if err != nil {
			break
		}
		if hdr.Uid != 0 || hdr.Gid != 0 || hdr.Uname != "root" || hdr.Gname != "root" {
			t.Fatalf("entry %s has owner %d:%d (%s:%s), want 0:0 (root:root)", hdr.Name, hdr.Uid, hdr.Gid, hdr.Uname, hdr.Gname)
		}
	}
}

func TestPackRejectsCRLF(t *testing.T) {
	tmp := t.TempDir()
	pkgDir := filepath.Join(tmp, "cloudy-server-linux-amd64")
	if err := os.MkdirAll(pkgDir, 0o755); err != nil {
		t.Fatal(err)
	}
	writePackageFixture(t, pkgDir, []byte("#!/usr/bin/env bash\r\necho bad\r\n"))

	outArchive := filepath.Join(tmp, "bad-crlf.tar.gz")
	err := packDir(pkgDir, outArchive, "", parseExecSet(defaultExecNames))
	if err == nil || !strings.Contains(err.Error(), "CRLF") {
		t.Fatalf("expected CRLF error from packDir, got: %v", err)
	}
}

func TestVerifyRejectsMissingExecBit(t *testing.T) {
	tmp := t.TempDir()
	outArchive := filepath.Join(tmp, "missing-exec.tar.gz")
	elf := []byte{0x7f, 'E', 'L', 'F', 0x02, 0x01, 0x01, 0x00}
	sh := []byte("#!/usr/bin/env bash\necho hi\n")
	sums := []byte(sha256Hex(elf) + "  cloudyd\n" + sha256Hex(elf) + "  cloudyd-ctl\n" + sha256Hex(sh) + "  manage-server.sh\n")

	writeRawTarGz(t, outArchive, []rawTarEntry{
		{name: "pkg/", typeflag: tar.TypeDir, mode: 0o755},
		{name: "pkg/cloudyd", typeflag: tar.TypeReg, mode: 0o644, body: elf}, // missing +x
		{name: "pkg/cloudyd-ctl", typeflag: tar.TypeReg, mode: 0o755, body: elf},
		{name: "pkg/manage-server.sh", typeflag: tar.TypeReg, mode: 0o755, body: sh},
		{name: "pkg/SHA256SUMS.txt", typeflag: tar.TypeReg, mode: 0o644, body: sums},
	})

	err := verifyArchive(outArchive, parseExecSet(defaultExecNames))
	if err == nil || !strings.Contains(err.Error(), "0755") {
		t.Fatalf("expected 0755 mode error, got: %v", err)
	}
}

func TestVerifyRejectsPermissiveModes(t *testing.T) {
	tmp := t.TempDir()
	outArchive := filepath.Join(tmp, "mode-0666.tar.gz")
	elf := []byte{0x7f, 'E', 'L', 'F', 0x02, 0x01, 0x01, 0x00}
	sh := []byte("#!/usr/bin/env bash\necho hi\n")
	sums := []byte(sha256Hex(elf) + "  cloudyd\n" + sha256Hex(elf) + "  cloudyd-ctl\n" + sha256Hex(sh) + "  manage-server.sh\n")

	writeRawTarGz(t, outArchive, []rawTarEntry{
		{name: "pkg/", typeflag: tar.TypeDir, mode: 0o755},
		{name: "pkg/cloudyd", typeflag: tar.TypeReg, mode: 0o777, body: elf}, // forbidden 0777
		{name: "pkg/cloudyd-ctl", typeflag: tar.TypeReg, mode: 0o755, body: elf},
		{name: "pkg/manage-server.sh", typeflag: tar.TypeReg, mode: 0o755, body: sh},
		{name: "pkg/SHA256SUMS.txt", typeflag: tar.TypeReg, mode: 0o644, body: sums},
	})

	err := verifyArchive(outArchive, parseExecSet(defaultExecNames))
	if err == nil || !strings.Contains(err.Error(), "overly permissive") {
		t.Fatalf("expected overly permissive mode error, got: %v", err)
	}
}

func TestVerifyRejectsCRLFInArchive(t *testing.T) {
	tmp := t.TempDir()
	outArchive := filepath.Join(tmp, "crlf-in-archive.tar.gz")
	elf := []byte{0x7f, 'E', 'L', 'F', 0x02, 0x01, 0x01, 0x00}
	sh := []byte("#!/usr/bin/env bash\r\necho hi\r\n")
	sums := []byte(sha256Hex(elf) + "  cloudyd\n" + sha256Hex(elf) + "  cloudyd-ctl\n" + sha256Hex(sh) + "  manage-server.sh\n")

	writeRawTarGz(t, outArchive, []rawTarEntry{
		{name: "pkg/", typeflag: tar.TypeDir, mode: 0o755},
		{name: "pkg/cloudyd", typeflag: tar.TypeReg, mode: 0o755, body: elf},
		{name: "pkg/cloudyd-ctl", typeflag: tar.TypeReg, mode: 0o755, body: elf},
		{name: "pkg/manage-server.sh", typeflag: tar.TypeReg, mode: 0o755, body: sh},
		{name: "pkg/SHA256SUMS.txt", typeflag: tar.TypeReg, mode: 0o644, body: sums},
	})

	err := verifyArchive(outArchive, parseExecSet(defaultExecNames))
	if err == nil || !strings.Contains(err.Error(), "CRLF") {
		t.Fatalf("expected CRLF error from verifyArchive, got: %v", err)
	}
}

func TestVerifyRejectsChecksumMismatch(t *testing.T) {
	tmp := t.TempDir()
	outArchive := filepath.Join(tmp, "bad-checksum.tar.gz")
	elf := []byte{0x7f, 'E', 'L', 'F', 0x02, 0x01, 0x01, 0x00}
	sh := []byte("#!/usr/bin/env bash\necho hi\n")
	sums := []byte(strings.Repeat("0", 64) + "  cloudyd\n" + sha256Hex(elf) + "  cloudyd-ctl\n" + sha256Hex(sh) + "  manage-server.sh\n")

	writeRawTarGz(t, outArchive, []rawTarEntry{
		{name: "pkg/", typeflag: tar.TypeDir, mode: 0o755},
		{name: "pkg/cloudyd", typeflag: tar.TypeReg, mode: 0o755, body: elf},
		{name: "pkg/cloudyd-ctl", typeflag: tar.TypeReg, mode: 0o755, body: elf},
		{name: "pkg/manage-server.sh", typeflag: tar.TypeReg, mode: 0o755, body: sh},
		{name: "pkg/SHA256SUMS.txt", typeflag: tar.TypeReg, mode: 0o644, body: sums},
	})

	err := verifyArchive(outArchive, parseExecSet(defaultExecNames))
	if err == nil || !strings.Contains(err.Error(), "checksum mismatch") {
		t.Fatalf("expected checksum mismatch error, got: %v", err)
	}
}
