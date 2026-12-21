package main

import (
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/Markio520/Cloudy-Music/internal/buildproof"
)

// stageServer builds from the same archive into a new directory in the staging
// tree. Never copy a local server installation, configuration or signing key.
func stageServer(stage string) error {
	license, err := buildproof.ServerLicense(stage)
	if err != nil {
		return err
	}
	readme, err := os.ReadFile(filepath.Join(stage, "docs", "server", "windows-server.txt"))
	if err != nil {
		return err
	}
	root := filepath.Join(stage, "resources", "windows-amd64")
	if err := os.MkdirAll(root, 0700); err != nil {
		return err
	}
	dir := filepath.Join(root, "Server")
	if err := os.Mkdir(dir, 0700); err != nil {
		return err
	}
	for _, exe := range []struct{ pkg, name, flags string }{
		{"./cmd/cloudyd", "cloudyd.exe", "-s -w"},
		{"./cmd/cloudyd-ctl", "cloudyd-ctl.exe", "-s -w"},
		{"./cmd/cloudy-server", "Cloudy Server.exe", "-s -w -H=windowsgui"},
	} {
		cmd := exec.Command("go", "build", "-trimpath", "-ldflags="+exe.flags, "-o", filepath.Join(dir, exe.name), exe.pkg)
		cmd.Dir = stage
		cmd.Env = append(buildEnvironment(os.Environ()), "GOOS=windows", "GOARCH=amd64", "GOFIPS140=certified")
		cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
		if err := cmd.Run(); err != nil {
			return err
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "LICENSE"), license, 0600); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, "README.txt"), readme, 0600); err != nil {
		return err
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	var sums strings.Builder
	for _, entry := range entries {
		f, err := os.Open(filepath.Join(dir, entry.Name()))
		if err != nil {
			return err
		}
		h := sha256.New()
		n, err := io.Copy(h, f)
		f.Close()
		if err != nil {
			return err
		}
		if n == 0 {
			return fmt.Errorf("empty server payload: %s", entry.Name())
		}
		fmt.Fprintf(&sums, "%X  %s\n", h.Sum(nil), entry.Name())
	}
	return os.WriteFile(filepath.Join(dir, "SHA256SUMS.txt"), []byte(sums.String()), 0600)
}
