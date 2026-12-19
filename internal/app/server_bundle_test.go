package app

import (
	"archive/zip"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestServerExportIsolation(t *testing.T) {
	dir := t.TempDir()
	dest := filepath.Join(dir, "中文 空格.zip")
	for _, name := range []string{serverProgram, "cloudyd.exe", "cloudyd-ctl.exe", "README.txt", "personal.db", "secret.key"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(name), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if exportServer(dir, dest) == nil {
		t.Fatal("missing license")
	}
	if err := os.WriteFile(filepath.Join(dir, "LICENSE"), []byte("license"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := exportServer(dir, dest); err != nil {
		t.Fatal(err)
	}
	if !errors.Is(exportServer(dir, dest), os.ErrExist) {
		t.Fatal("overwrite")
	}
	z, err := zip.OpenReader(dest)
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	if len(z.File) != 6 {
		t.Fatal(len(z.File))
	}
	for _, f := range z.File {
		switch f.Name {
		case serverProgram, "cloudyd.exe", "cloudyd-ctl.exe", "README.txt", "LICENSE", "SHA256SUMS.txt":
		default:
			t.Fatal(f.Name)
		}
		r, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		b, err := io.ReadAll(r)
		r.Close()
		if err != nil || len(b) == 0 || f.Name == "SHA256SUMS.txt" && strings.Count(string(b), "\n") != 5 {
			t.Fatal(f.Name, err)
		}
	}
}
func TestShortInvitation(t *testing.T) {
	if link, e := shortInvitation(" http://127.0.0.1:19763/ ", " 001234 "); e != nil || link != "http://127.0.0.1:19763#001234" {
		t.Fatal(link, e)
	}
	for _, base := range []string{"http://example.com", "https://u@example.com", "https://example.com?q", "https://example.com#tok", "https://example.com/path", ""} {
		if _, e := shortInvitation(base, "001234"); e == nil {
			t.Fatal(base)
		}
	}
	for _, code := range []string{"12345", "1234567", "123a56", "１２３４５６"} {
		if _, e := shortInvitation("https://example.com", code); e == nil {
			t.Fatal(code)
		}
	}
}
