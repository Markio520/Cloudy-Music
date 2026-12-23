package app

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/Markio520/Cloudy-Music/internal/privatecloud"
	"github.com/Markio520/Cloudy-Music/internal/serverbundle"
)

func writeInstallationManifest(t *testing.T, dir string) {
	t.Helper()
	var sums bytes.Buffer
	for _, name := range serverbundle.FileNames() {
		if name == serverbundle.Manifest {
			continue
		}
		b, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		fmt.Fprintf(&sums, "%X  %s\r\n", sha256.Sum256(b), name)
	}
	if err := os.WriteFile(filepath.Join(dir, serverbundle.Manifest), sums.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
}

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
	if !errors.Is(exportServer(dir, dest), serverbundle.ErrIntegrity) {
		t.Fatal("missing manifest accepted")
	}
	writeInstallationManifest(t, dir)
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
		original, e := os.ReadFile(filepath.Join(dir, f.Name))
		if err != nil || e != nil || len(b) == 0 || !bytes.Equal(b, original) {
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

var runExportedServer func(*testing.T, string)

// Exercise the same exporter used by the settings button, away from the
// installation, with a new data directory and no network other than loopback.
func TestInstalledServerExport(t *testing.T) {
	dir := os.Getenv("CLOUDY_TEST_BUNDLED_SERVER")
	if dir == "" {
		t.Skip("requires a packaged Windows Server directory")
	}
	out := filepath.Join(t.TempDir(), "独立 部署")
	if err := os.Mkdir(out, 0700); err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(out, "独立 服务.zip")
	if err := exportServer(dir, dest); err != nil {
		t.Fatal(err)
	}
	z, err := zip.OpenReader(dest)
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	if len(z.File) != 6 {
		t.Fatal("unexpected export count")
	}
	sums, err := z.Open("SHA256SUMS.txt")
	if err != nil {
		t.Fatal(err)
	}
	data, err := io.ReadAll(sums)
	sums.Close()
	if err != nil {
		t.Fatal(err)
	}
	original, err := os.ReadFile(filepath.Join(dir, serverbundle.Manifest))
	if err != nil || !bytes.Equal(data, original) {
		t.Fatal("export did not preserve original manifest")
	}
	if err = os.WriteFile(filepath.Join(out, serverbundle.Manifest), data, 0600); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{serverProgram, "cloudyd.exe", "cloudyd-ctl.exe", "README.txt", "LICENSE"} {
		r, err := z.Open(name)
		if err != nil {
			t.Fatal(err)
		}
		b, err := io.ReadAll(r)
		r.Close()
		if err != nil {
			t.Fatal(err)
		}
		installed, e := os.ReadFile(filepath.Join(dir, name))
		if e != nil || sha256.Sum256(installed) != sha256.Sum256(b) {
			t.Fatal("hash mismatch", name)
		}
		if err = os.WriteFile(filepath.Join(out, name), b, 0700); err != nil {
			t.Fatal(err)
		}
	}
	if err = serverbundle.Verify(out); err != nil {
		t.Fatal(err)
	}
	t.Log("verified all five exported payloads against the unmodified installation manifest")
	dataDir := filepath.Join(t.TempDir(), "隔离 数据")
	// -devices is read-only and refuses to initialize a nonexistent database.
	empty, err := privatecloud.Start(dataDir, "127.0.0.1:0", "")
	if err != nil {
		t.Fatal(err)
	}
	empty.Close()
	cmd := exec.CommandContext(t.Context(), filepath.Join(out, "cloudyd.exe"), "-dir", dataDir, "-listen", "127.0.0.1:0", "-devices")
	cmd.Dir = out
	var inventory, diagnostics bytes.Buffer
	cmd.Stdout, cmd.Stderr = &inventory, &diagnostics
	if err = serverbundle.WithVerified(out, cmd.Run); err != nil {
		t.Fatalf("device inventory: %v: %s", err, &diagnostics)
	}
	if len(bytes.TrimSpace(inventory.Bytes())) != 0 {
		t.Fatal("expected an empty device inventory")
	}
	t.Log("started exported cloudyd.exe in an isolated Chinese path with an empty device inventory")
	if runExportedServer != nil {
		runExportedServer(t, out)
	}
}

func TestServerExportAndLaunchRejectDamage(t *testing.T) {
	for _, name := range serverbundle.FileNames() {
		for _, issue := range []string{"missing", "modified"} {
			t.Run(issue+"/"+name, func(t *testing.T) {
				dir := syntheticDeployment(t)
				path := filepath.Join(dir, name)
				if issue == "missing" {
					if err := os.Remove(path); err != nil {
						t.Fatal(err)
					}
				} else if err := os.WriteFile(path, []byte("damaged fixture"), 0600); err != nil {
					t.Fatal(err)
				}
				assertBundleRejected(t, dir)
			})
		}
	}
}

func syntheticDeployment(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	for _, name := range serverbundle.FileNames() {
		if name == serverbundle.Manifest {
			continue
		}
		if err := os.WriteFile(filepath.Join(dir, name), []byte(name), 0600); err != nil {
			t.Fatal(err)
		}
	}
	writeInstallationManifest(t, dir)
	return dir
}

func assertBundleRejected(t *testing.T, dir string) {
	t.Helper()
	dest := filepath.Join(t.TempDir(), "拒绝 导出.zip")
	if !errors.Is(exportServer(dir, dest), serverbundle.ErrIntegrity) {
		t.Fatal("export failed to reject unsafe deployment")
	}
	if _, e := os.Stat(dest); !os.IsNotExist(e) {
		t.Fatal("unexpected archive after failed verification")
	}
	if !errors.Is(launchBundledServer(dir), serverbundle.ErrIntegrity) {
		t.Fatal("launcher failed to reject unsafe deployment")
	}
}
