package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/Markio520/Cloudy-Music/internal/serverbundle"
)

func TestSigningEnvironment(t *testing.T) {
	got := buildEnvironment([]string{
		"Path=tools", "goflags=-overlay=untrusted.json", "GOWORK=work", "GOENV=local", "GOARCH=arm64", "GOOS=linux", "GOAMD64=v4",
		"GOFIPS140=off", "GOCACHEPROG=other", "GOTOOLCHAIN=auto", "CGO_ENABLED=1", "MyGo_updater_private_key=fixture", "MYGO_UPDATER_DELTA_FEEDS=untrusted",
		"MYGO_SIGNER=other", "MYGO_SIGN_SETTINGS=fixture", "GIT_DIR=elsewhere", "GIT_WORK_TREE=old", "GIT_CONFIG_COUNT=1",
	})
	want := []string{"Path=tools", "GOENV=off", "GOFLAGS=", "GOWORK=off", "CGO_ENABLED=0", "GOTOOLCHAIN=local", "GIT_NO_REPLACE_OBJECTS=1"}
	if !slices.Equal(got, want) {
		t.Fatal("unexpected build environment", got)
	}
}

// Use only local synthetic inputs. The deliberately invalid working copy
// must not enter either the packaged player or the server compiler.
func TestReleaseSnapshot(t *testing.T) {
	repo := t.TempDir()
	t.Chdir(repo)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-c", "user.name=Fixture", "-c", "user.email=fixture@example.invalid", "-c", "commit.gpgsign=false", "-c", "core.autocrlf=false"}, args...)...)
		cmd.Env = buildEnvironment(os.Environ())
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	write := func(path, data string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	git("init", "-q", "--template=")
	write("go.mod", "module example.invalid/snapshot\n\ngo 1.27\n")
	write("go.sum", "")
	write(".go-version", strings.TrimPrefix(runtime.Version(), "go")+"\n")
	write("LICENSE", "fixture license")
	write("docs/server/windows-server.txt", "committed server")
	write("scripts/signedupdate/resources.txt", runtimeResources)
	write("mygo.json", `{"version":"1.0.0"}`)
	write("icon/fixture", "fixture")
	write("internal/app/source.go", "package app\n")
	for _, path := range []string{"main.go", "cmd/cloudyd/main.go", "cmd/cloudyd-ctl/main.go", "cmd/cloudy-server/main.go"} {
		write(path, "package main\nfunc main(){}\n")
	}
	for _, name := range strings.Fields(runtimeResources + " icon-dev.png") {
		write("resources/"+name, name)
	}
	write("resources/licenses/credits.md", "fixture credits")
	write("resources/private.db", "excluded even if tracked")
	git("add", "--", ".")
	git("commit", "-qm", "fixture")
	write("cmd/cloudyd/main.go", "broken staged server")
	git("add", "cmd/cloudyd/main.go")
	write("cmd/cloudyd-ctl/extra.go", "broken untracked command")
	write("internal/app/extra.go", "untracked app")
	write("internal/app/source.go", "dirty")
	write("resources/icon.png", "dirty")
	write("go.mod", "dirty")
	write(".go-version", "0.0.0")
	write("LICENSE", "dirty")
	write("resources/licenses/credits.md", "dirty")
	write("docs/server/windows-server.txt", "dirty")
	write("mygo.json", "dirty")
	t.Setenv("GOWORK", filepath.Join(repo, "missing.work"))
	t.Setenv("GOFLAGS", "-overlay=missing.json")
	stage := filepath.Join(t.TempDir(), "发布 输入")
	if err := os.Mkdir(stage, 0700); err != nil {
		t.Fatal(err)
	}
	if err := stageReleaseSource(repo, stage); err != nil {
		t.Fatal(err)
	}
	check := func(path, want string) {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(stage, path))
		if err != nil || string(b) != want {
			t.Errorf("%s did not come from HEAD: %v", path, err)
		}
	}
	check("internal/app/source.go", "package app\n")
	check("cmd/cloudyd/main.go", "package main\nfunc main(){}\n")
	check("mygo.json", `{"version":"1.0.0"}`)
	check("resources/icon.png", "icon.png")
	check(".go-version", strings.TrimPrefix(runtime.Version(), "go")+"\n")
	if err := checkReleaseVersion("1.0.0"); err == nil {
		t.Fatal("invalid local version accepted")
	}
	write("mygo.json", `{"version":"1.0.1"}`)
	if err := checkReleaseVersion("1.0.0"); err == nil || !strings.Contains(err.Error(), "version mismatch") {
		t.Fatalf("uncommitted version accepted: %v", err)
	}
	write("mygo.json", `{"version":"1.0.0","name":"uncommitted"}`)
	if err := checkReleaseVersion("1.0.0"); err != nil {
		t.Fatal(err)
	}
	check("mygo.json", `{"version":"1.0.0"}`)
	for _, name := range []string{"internal/app/extra.go", "cmd/cloudyd-ctl/extra.go", "resources/private.db", "source.zip"} {
		if _, err := os.Stat(filepath.Join(stage, name)); !os.IsNotExist(err) {
			t.Errorf("unexpected staging entry %s", name)
		}
	}
	if err := stageServer(stage); err != nil {
		t.Fatal(err)
	}
	check("resources/windows-amd64/Server/README.txt", "committed server")
	server := filepath.Join(stage, "resources", "windows-amd64", "Server")
	license, err := os.ReadFile(filepath.Join(server, "LICENSE"))
	if err != nil || !bytes.HasPrefix(license, []byte("fixture license")) || !bytes.HasSuffix(license, []byte("fixture credits")) {
		t.Fatal("server attribution did not come from the committed snapshot", err)
	}
	if err := serverbundle.Verify(server); err != nil {
		t.Fatal(err)
	}
	git("add", ".go-version")
	git("commit", "-qm", "incompatible toolchain")
	if err := stageReleaseSource(repo, t.TempDir()); err == nil || !strings.Contains(err.Error(), "requires go0.0.0") {
		t.Fatalf("wrong Go version accepted: %v", err)
	}
	write("scripts/signedupdate/resources.txt", runtimeResources+"\nprivate.db\n")
	git("add", "scripts/signedupdate/resources.txt")
	git("commit", "-qm", "resource list changed")
	if err := stageReleaseSource(repo, t.TempDir()); err == nil || !strings.Contains(err.Error(), "resource list differs") {
		t.Fatalf("mismatched embedded resources: %v", err)
	}
}
