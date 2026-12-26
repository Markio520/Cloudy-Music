package main

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"testing"
)

func TestLinkerAdHocMetadata(t *testing.T) {
	b := make([]byte, 36)
	for offset, word := range map[int]uint32{0: 0xfade0cc0, 4: 36, 8: 1, 16: 20, 20: 0xfade0c02, 24: 16, 32: 0x20002} {
		binary.BigEndian.PutUint32(b[offset:], word)
	}
	if !linkerAdHoc(b) || linkerAdHoc(b[:35]) {
		t.Fatal("unexpected result for linker metadata")
	}
	binary.BigEndian.PutUint32(b[32:], 0)
	if linkerAdHoc(b) {
		t.Fatal("accepted non-ad-hoc metadata")
	}
}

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
	for _, data := range [][]byte{bad, fixtureTar(t, "../outside"), fixtureTar(t, "/absolute")} {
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
