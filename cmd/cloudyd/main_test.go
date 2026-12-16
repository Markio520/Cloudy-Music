package main

import (
	"bufio"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Markio520/Cloudy-Music/internal/privatecloud"
)

// The standalone process must share authorizations and backup state with
// its management commands without opening an app window or a public port.
func TestHeadlessBinary(t *testing.T) {
	exe := os.Getenv("CLOUDY_MUSIC_TEST_SERVER")
	if exe == "" {
		t.Skip("requires a built cloudyd")
	}
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	dir := t.TempDir()
	cmd := exec.CommandContext(t.Context(), exe, "-dir", dir, "-invite", "-listen", "127.0.0.1:0")
	out, err := cmd.StdoutPipe()
	check(err)
	check(cmd.Start())
	defer func() { cmd.Process.Kill(); cmd.Wait() }()
	reader := bufio.NewReader(out)
	_, err = reader.ReadString('\n')
	check(err)
	invite, err := os.ReadFile(filepath.Join(dir, "invite.txt"))
	check(err)
	d, err := privatecloud.Pair(t.Context(), string(invite))
	check(err)
	_, err = d.Exchange(t.Context(), privatecloud.Batch{})
	check(err)
	run := func(args ...string) string {
		b, err := exec.CommandContext(t.Context(), exe, append([]string{"-dir", dir}, args...)...).Output()
		check(err)
		return strings.TrimSpace(string(b))
	}
	id := run("-devices")
	if len(id) != 64 {
		t.Fatal("device not listed")
	}
	run("-revoke", id)
	if _, err = d.Exchange(t.Context(), privatecloud.Batch{}); err == nil {
		t.Fatal("still authorized")
	}
	backup := run("-backup")
	info, err := os.Stat(backup)
	check(err)
	if info.Size() == 0 {
		t.Fatal("empty backup")
	}
}
