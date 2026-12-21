package main

import (
	"archive/zip"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
)

// Only git sees the checkout. One archive resolves HEAD exactly once for
// the app, daemon, module files, resource list and installer metadata.
func stageReleaseSource(repo, stage string) error {
	if !filepath.IsAbs(stage) {
		return fmt.Errorf("release staging directory must be absolute")
	}
	archive := filepath.Join(stage, "source.zip")
	args := []string{"archive", "--format=zip", "--output=" + archive, "HEAD", "--",
		".go-version", "go.mod", "go.sum", "main.go", "mygo.json", "LICENSE", "internal", "icon", "resources",
		"cmd/cloudyd", "cmd/cloudyd-ctl", "cmd/cloudy-server", "docs/server/windows-server.txt", "scripts/signedupdate/resources.txt"}
	cmd := exec.Command("git", args...)
	cmd.Dir = repo
	cmd.Env = append(buildEnvironment(os.Environ()), "GIT_NO_LAZY_FETCH=1")
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("archive committed release sources: %w", err)
	}
	defer os.Remove(archive)
	z, err := zip.OpenReader(archive)
	if err != nil {
		return err
	}
	defer z.Close()
	for _, f := range z.File {
		if !f.Mode().IsRegular() && !f.Mode().IsDir() {
			return fmt.Errorf("unsupported release entry %q", f.Name)
		}
	}
	list, err := fs.ReadFile(z, "scripts/signedupdate/resources.txt")
	if err != nil {
		return err
	}
	if !slices.Equal(strings.Fields(string(list)), strings.Fields(runtimeResources)) {
		return fmt.Errorf("resource list differs from HEAD; rebuild signedupdate from the committed checkout")
	}
	resources, err := fs.Sub(z, "resources")
	if err != nil {
		return err
	}
	if err := stageResources(resources, filepath.Join(stage, "resources")); err != nil {
		return err
	}
	for _, name := range []string{"internal", "icon", "cmd", "docs"} {
		dir, err := fs.Sub(z, name)
		if err != nil {
			return err
		}
		if err := os.CopyFS(filepath.Join(stage, name), dir); err != nil {
			return err
		}
	}
	for _, name := range []string{".go-version", "go.mod", "go.sum", "main.go", "mygo.json", "LICENSE"} {
		data, err := fs.ReadFile(z, name)
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(stage, name), data, 0600); err != nil {
			return err
		}
	}
	return verifyGoToolchain(stage)
}

// The binary running this command and the Go on PATH can differ, e.g.
// when go run switched toolchains but our child builds use GOTOOLCHAIN=local.
func verifyGoToolchain(stage string) error {
	pin, err := os.ReadFile(filepath.Join(stage, ".go-version"))
	if err != nil {
		return err
	}
	want := "go" + strings.TrimSpace(string(pin))
	if runtime.Version() != want {
		return fmt.Errorf("signedupdate built with %s; HEAD .go-version requires %s", runtime.Version(), want)
	}
	cmd := exec.Command("go", "env", "GOVERSION")
	cmd.Dir, cmd.Env = stage, buildEnvironment(os.Environ())
	data, err := cmd.Output()
	if err != nil {
		return fmt.Errorf("check staged Go toolchain: %w", err)
	}
	if actual := strings.TrimSpace(string(data)); actual != want {
		return fmt.Errorf("local Go compiler is %s; HEAD .go-version requires %s", actual, want)
	}
	return nil
}

// Keep local workspace files, compiler overlays and signing inputs out of
// every child process. Only the final MyGo invocation receives a signing key.
func buildEnvironment(environ []string) []string {
	env := make([]string, 0, len(environ))
	for _, pair := range environ {
		name, _, _ := strings.Cut(pair, "=")
		switch strings.ToUpper(name) {
		case "GOENV", "GOFLAGS", "GOWORK", "GOOS", "GOARCH", "GOAMD64", "GOFIPS140", "GOEXPERIMENT", "CGO_ENABLED", "GOTOOLCHAIN", "GOCACHEPROG",
			"MYGO_UPDATER_PRIVATE_KEY", "MYGO_UPDATER_DELTA_FEEDS", "MYGO_SIGNER", "MYGO_SIGN_SETTINGS",
			"GIT_CONFIG_COUNT", "GIT_CONFIG_PARAMETERS", "GIT_NAMESPACE", "GIT_DIR", "GIT_WORK_TREE", "GIT_COMMON_DIR", "GIT_INDEX_FILE", "GIT_OBJECT_DIRECTORY", "GIT_ALTERNATE_OBJECT_DIRECTORIES", "GIT_REPLACE_REF_BASE", "GIT_NO_REPLACE_OBJECTS":
			continue
		}
		env = append(env, pair)
	}
	return append(env, "GOENV=off", "GOFLAGS=", "GOWORK=off", "CGO_ENABLED=0", "GOTOOLCHAIN=local", "GIT_NO_REPLACE_OBJECTS=1")
}
