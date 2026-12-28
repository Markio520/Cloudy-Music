package main

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func fixtureTar(t *testing.T, names ...string) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for _, name := range names {
		if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0666, Size: 3}); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write([]byte("abc")); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestNormalizeTarRejectsUnsafeOrDamagedInput(t *testing.T) {
	bad := fixtureTar(t, "app")
	bad[len(bad)-1] ^= 1
	for _, data := range [][]byte{bad, fixtureTar(t, "../outside"), fixtureTar(t, "/absolute"),
		fixtureTar(t, "x\\..\\outside"), fixtureTar(t, "D:/outside"), fixtureTar(t, "app", "./app"),
		append(fixtureTar(t, "app"), fixtureTar(t, "app2")...)} {
		if err := normalizeTar(bytes.NewReader(data), io.Discard, "app"); err == nil {
			t.Fatal("invalid archive accepted")
		}
	}
}

func TestDebPreservesPayloadAndCorrectsPermissions(t *testing.T) {
	dir := t.TempDir()
	src, dst := filepath.Join(dir, "src.deb"), filepath.Join(dir, "out.deb")
	var buf bytes.Buffer
	buf.WriteString("!<arch>\n")
	for _, m := range []struct {
		name string
		data []byte
	}{
		{"debian-binary", []byte("2.0\n")},
		{"control.tar.gz", []byte("odd")},
		{"data.tar.gz", fixtureTar(t, "./opt/app/app", "./opt/app/icon.png")},
	} {
		fmt.Fprintf(&buf, "%-16s%-12d%-6d%-6d%-8s%-10d%c\n", m.name, 0, 0, 0, "100644", len(m.data), 96)
		buf.Write(m.data)
		if len(m.data)%2 == 1 {
			buf.WriteByte('\n')
		}
	}
	checkDeb := func(data []byte) error {
		return walkDeb(data, func(string, []byte, []byte) {})
	}
	input := buf.Bytes()
	invalidPad := bytes.Clone(input)
	invalidPad[8+60+4+60+3] = 0
	for _, invalid := range [][]byte{invalidPad, input[:len(input)-1], input[1:], append(bytes.Clone(input), 0)} {
		if err := checkDeb(invalid); err == nil {
			t.Fatal("invalid deb was accepted")
		}
	}
	if err := os.WriteFile(src, buf.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	normalizeDeb(src, dst, "opt/app/app")
	want := map[string]int64{"./opt/app/app": 0755, "./opt/app/icon.png": 0644}
	debMembers(read(dst), func(name string, _ []byte, data []byte) {
		if name == "control.tar.gz" && string(data) != "odd" {
			t.Fatal("control data changed")
		}
		if name == "data.tar.gz" {
			inspectTar(bytes.NewReader(data), func(h *tar.Header, r io.Reader) {
				b, err := io.ReadAll(r)
				if err != nil || h.Mode != want[h.Name] || string(b) != "abc" {
					t.Fatalf("damaged %s: %o %v", h.Name, h.Mode, err)
				}
				delete(want, h.Name)
			})
		}
	})
	if len(want) > 0 {
		t.Fatalf("missing %v", want)
	}
}

func TestDesktopArchiveMemberContract(t *testing.T) {
	for _, target := range []string{"linux-amd64", "linux-arm64", "darwin-amd64", "darwin-arm64"} {
		t.Run(target, func(t *testing.T) {
			exe := "opt/cloudy-music/cloudy-music"
			if strings.HasPrefix(target, "darwin") {
				exe = "Cloudy Music.app/Contents/MacOS/Cloudy Music"
			}
			dir := strings.Split(exe, "/")[0] + "/"
			want := map[string]string{exe: digest(strings.NewReader(target))}
			requireDirs(want)
			for _, test := range []struct {
				name    string
				mode    fs.FileMode
				payload string
			}{
				{exe, 0644, target}, {exe, 0755, "other build"}, {exe, fs.ModeSymlink | 0755, target},
				{"../" + exe, 0755, target}, {dir, fs.ModeDir | 0777, ""}, {dir, fs.ModeDir | 0755, "invalid"},
				{"extra/", fs.ModeDir | 0755, ""}, {dir, fs.ModeDir | fs.ModeSetgid | 0755, ""},
			} {
				if err := verifyMember(test.name, test.mode, strings.NewReader(test.payload), exe, want); err == nil {
					t.Fatalf("accepted invalid member: %+v", test)
				}
			}
			for _, name := range []string{dir, exe} {
				mode, body := fs.FileMode(0755), target
				if name == dir {
					mode |= fs.ModeDir
					body = ""
				}
				if err := verifyMember(name, mode, strings.NewReader(body), exe, want); err != nil {
					t.Fatal(err)
				}
				if err := verifyMember(name, mode, strings.NewReader(body), exe, want); err == nil {
					t.Fatal("duplicate accepted")
				}
			}
			if len(want) == 0 {
				t.Fatal("missing nested directories not detected")
			}
		})
	}
}

func TestLinuxInstallerMatchesArchive(t *testing.T) {
	c := appConfig{Slug: "cloudy-music", Version: "1.0.0"}
	for _, arch := range []string{"amd64", "arm64"} {
		sum := digest(strings.NewReader(arch))
		script := string(c.installer(arch, sum))
		for _, line := range []string{"#!/bin/sh\n", "arch='" + arch + "'", "expected='" + sum + "'", "version='1.0.0'", "name='cloudy-music'"} {
			if !strings.Contains(script, line) {
				t.Fatalf("%s installer missing %q", arch, line)
			}
		}
		if strings.ContainsAny(script, "@\r") || !strings.Contains(script, "sha256sum <") ||
			strings.Index(script, "sha256sum <") > strings.Index(script, "tar -xzf") {
			t.Fatal("incomplete or unverified archive template")
		}
	}
}

func TestBundleZipSetsUnixMode(t *testing.T) {
	dir := t.TempDir()
	const app = "Test App.app"
	const exe = app + "/Contents/MacOS/Test App"
	if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, exe)), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, exe), []byte("sample"), 0600); err != nil {
		t.Fatal(err)
	}
	bundleZip(dir, app, "app.zip", exe)
	z, err := zip.OpenReader(filepath.Join(dir, "app.zip"))
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	for _, f := range z.File {
		if f.Name == exe && f.Mode() == 0755 && f.Modified.Year() >= 1980 {
			return
		}
	}
	t.Fatal("missing executable, incorrect mode or invalid build date")
}

func TestBundleZipRejectsDamagedPayload(t *testing.T) {
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	const exe = "Cloudy Music.app/Contents/MacOS/Cloudy Music"
	h := zip.FileHeader{Name: exe, Method: zip.Store}
	h.SetMode(0755)
	dst, err := w.CreateHeader(&h)
	if err != nil {
		t.Fatal(err)
	}
	const payload = "synthetic executable"
	if _, err = io.WriteString(dst, payload); err != nil {
		t.Fatal(err)
	}
	if err = w.Close(); err != nil {
		t.Fatal(err)
	}
	data := buf.Bytes()
	pos := bytes.Index(data, []byte(payload))
	if pos < 0 {
		t.Fatal("missing test payload")
	}
	data[pos] ^= 1
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	r, err := z.File[0].Open()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	want := map[string]string{exe: digest(strings.NewReader(payload))}
	if err := verifyMember(exe, z.File[0].Mode(), r, exe, want); err != zip.ErrChecksum {
		t.Fatalf("damaged ZIP returned %v", err)
	}
}
