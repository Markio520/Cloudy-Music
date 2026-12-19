package main

import (
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// stageServer builds from the checkout into a new directory in the staging
// tree. Never copy a local server installation, configuration or signing key.
func stageServer(stage string) error {
	root := filepath.Join(stage, "resources", "windows-amd64")
	if err := os.MkdirAll(root, 0700); err != nil {
		return err
	}
	dir := filepath.Join(root, "Server")
	if err := os.Mkdir(dir, 0700); err != nil {
		return err
	}
	var env []string
	for _, pair := range os.Environ() {
		name, _, _ := strings.Cut(pair, "=")
		switch strings.ToUpper(name) {
		case "GOOS", "GOARCH", "GOWORK", "GOFIPS140", "MYGO_UPDATER_PRIVATE_KEY", "MYGO_UPDATER_DELTA_FEEDS":
			continue
		}
		env = append(env, pair)
	}
	env = append(env, "GOOS=windows", "GOARCH=amd64", "GOWORK=off", "GOFIPS140=certified")
	for _, exe := range []struct{ pkg, name, flags string }{
		{"./cmd/cloudyd", "cloudyd.exe", "-s -w"},
		{"./cmd/cloudyd-ctl", "cloudyd-ctl.exe", "-s -w"},
		{"./cmd/cloudy-server", "Cloudy Server.exe", "-s -w -H=windowsgui"},
	} {
		cmd := exec.Command("go", "build", "-trimpath", "-ldflags="+exe.flags, "-o", filepath.Join(dir, exe.name), exe.pkg)
		cmd.Env = env
		cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
		if err := cmd.Run(); err != nil {
			return err
		}
	}
	for _, file := range []struct{ src, dst string }{{"LICENSE", "LICENSE"}, {"docs/windows-server.txt", "README.txt"}} {
		data, err := os.ReadFile(file.src)
		if err != nil {
			return err
		}
		if err = os.WriteFile(filepath.Join(dir, file.dst), data, 0600); err != nil {
			return err
		}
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
