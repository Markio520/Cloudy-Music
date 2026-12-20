//go:build windows

package acceptance

import (
	"bufio"
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"database/sql"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
	"github.com/Markio520/Cloudy-Music/internal/sourcepack"
)

func freePort(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	_ = ln.Close()
	return addr
}

func startCloudyd(t *testing.T, exe, dir, addr string) (*exec.Cmd, string) {
	t.Helper()
	cmd := exec.Command(exe, "-dir", dir, "-invite", "-listen", addr)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	if _, err := bufio.NewReader(stdout).ReadString('\n'); err != nil {
		_ = cmd.Process.Kill()
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "invite.txt"))
	if err != nil {
		_ = cmd.Process.Kill()
		t.Fatal(err)
	}
	return cmd, strings.TrimSpace(string(raw))
}

// startCloudydWait starts the server on a fixed address and waits until it
// answers, for a restart where the device already knows that address.
func startCloudydWait(t *testing.T, exe, dir, addr string) *exec.Cmd {
	t.Helper()
	cmd := exec.Command(exe, "-dir", dir, "-listen", addr)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	if _, err := bufio.NewReader(stdout).ReadString('\n'); err != nil {
		_ = cmd.Process.Kill()
		t.Fatal(err)
	}
	for i := 0; i < 100; i++ {
		conn, err := net.DialTimeout("tcp", addr, 200*time.Millisecond)
		if err == nil {
			_ = conn.Close()
			return cmd
		}
		time.Sleep(50 * time.Millisecond)
	}
	_ = cmd.Process.Kill()
	t.Fatalf("cloudyd did not listen on %s", addr)
	return nil
}

func stopCloudyd(cmd *exec.Cmd) {
	_ = cmd.Process.Kill()
	_ = cmd.Wait()
}

// TestCloudydBackupRestoreAndOldProtocol checks the rebuilt cloudyd
// executable: the old client protocol (pair, sync, extras, packages) still
// works unchanged, the new distribution endpoints answer, and a backup taken
// while the service is stopped verifies and restores without losing the
// device authorization or synced changes.
func TestCloudydBackupRestoreAndOldProtocol(t *testing.T) {
	exe := os.Getenv("CLOUDYD_EXE")
	if exe == "" {
		t.Skip("set CLOUDYD_EXE to the built cloudyd.exe")
	}
	dir := t.TempDir()
	addr := freePort(t)
	cmd, invite := startCloudyd(t, exe, dir, addr)
	ctx := context.Background()
	dev, err := cloud.Pair(ctx, invite)
	if err != nil {
		stopCloudyd(cmd)
		t.Fatal(err)
	}
	// Old client protocol: one like, read back, extras exchange.
	id := cloud.ID()
	song := cloud.Song{Source: "demo", Key: "old-client-1", Title: "Old Client Song", Artist: "Test", Duration: 1000}
	if _, err := dev.Exchange(ctx, cloud.Batch{After: 0, Changes: []cloud.Change{{ID: id, Kind: "add", List: "likes", Song: song}}}); err != nil {
		stopCloudyd(cmd)
		t.Fatal(err)
	}
	out, err := dev.Exchange(ctx, cloud.Batch{After: 0})
	if err != nil || len(out.Changes) != 1 || out.Changes[0].Song.Key != "old-client-1" {
		stopCloudyd(cmd)
		t.Fatalf("old sync protocol changed: %v %+v", err, out)
	}
	if _, ok, err := dev.ExchangeExtras(ctx, cloud.ExtrasBatch{}); err != nil || !ok {
		stopCloudyd(cmd)
		t.Fatalf("old extras protocol changed: %v %v", ok, err)
	}
	// Old package endpoints.
	_, packKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		stopCloudyd(cmd)
		t.Fatal(err)
	}
	pkg, err := sourcepack.Sign([]byte(`{"format":1,"id":"compat","version":"1.0.0","minClient":"1.0.0","origin":"https://library.example","permissions":["network"],"source":{"type":"http","name":"Compat","endpoint":"https://library.example/resolve"}}`), packKey)
	if err != nil {
		stopCloudyd(cmd)
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "packages", "compat.cloudysource"), pkg, 0o600); err != nil {
		stopCloudyd(cmd)
		t.Fatal(err)
	}
	ids, err := dev.Packages(ctx)
	if err != nil || len(ids) != 1 || ids[0] != "compat" {
		stopCloudyd(cmd)
		t.Fatalf("old package list changed: %v %v", ids, err)
	}
	if _, err := dev.Package(ctx, "compat"); err != nil {
		stopCloudyd(cmd)
		t.Fatalf("old package download changed: %v", err)
	}
	// New metadata endpoint answers on the rebuilt server.
	infos, err := dev.PackageInfos(ctx)
	if err != nil || len(infos) != 1 || infos[0].Version != "1.0.0" {
		stopCloudyd(cmd)
		t.Fatalf("package-info: %v %+v", err, infos)
	}
	stopCloudyd(cmd)

	// Offline backup, verify, restore preview and confirm.
	runCLI := func(args ...string) string {
		t.Helper()
		c := exec.Command(exe, append([]string{"-dir", dir}, args...)...)
		out, err := c.CombinedOutput()
		if err != nil {
			t.Fatalf("cloudyd %v failed: %v\n%s", args, err, out)
		}
		return string(out)
	}
	runCLI("-backup")
	backups, err := filepath.Glob(filepath.Join(dir, "backup-*.sqlite"))
	if err != nil || len(backups) == 0 {
		t.Fatalf("no backup created: %v", err)
	}
	runCLI("-verify-backup", backups[len(backups)-1])
	runCLI("-restore", backups[len(backups)-1])
	runCLI("-restore", backups[len(backups)-1], "-confirm")

	// Damage only an isolated copy, leaving the SQLite structure valid.
	// A rejected confirmed restore must leave the live file byte-identical.
	bad := filepath.Join(t.TempDir(), "invalid.sqlite")
	original, err := os.ReadFile(backups[len(backups)-1])
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(bad, original, 0600); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", bad)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	res, err := db.Exec("UPDATE changes SET data=x'7B'")
	if err != nil {
		t.Fatal(err)
	}
	if n, err := res.RowsAffected(); err != nil || n != 1 {
		t.Fatal("wrong fixture size")
	}
	var integrity string
	if err = db.QueryRow("PRAGMA integrity_check").Scan(&integrity); err != nil || integrity != "ok" {
		t.Fatal("expected structurally valid snapshot")
	}
	if err = db.Close(); err != nil {
		t.Fatal(err)
	}
	live := filepath.Join(dir, "server.sqlite")
	before, err := os.ReadFile(live)
	if err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"-verify-backup", bad}, {"-restore", bad}, {"-restore", bad, "-confirm"}} {
		msg, err := exec.Command(exe, append([]string{"-dir", dir}, args...)...).CombinedOutput()
		if err == nil || !bytes.Contains(msg, []byte("changes")) {
			t.Fatalf("%s did not reject damaged history", args[0])
		}
		if after, err := os.ReadFile(live); err != nil || !bytes.Equal(before, after) {
			t.Fatal("damaged restore changed current data")
		}
	}
	t.Log("malformed history rejected at verification, preview and confirmation; unchanged live file")

	// Restart on the same address: the device is still authorized and its
	// change is still there.
	cmd2 := startCloudydWait(t, exe, dir, addr)
	defer stopCloudyd(cmd2)
	out, err = dev.Exchange(ctx, cloud.Batch{After: 0})
	if err != nil || len(out.Changes) != 1 || out.Changes[0].Song.Key != "old-client-1" {
		t.Fatalf("after restore the device or its changes are gone: %v %+v", err, out)
	}
	t.Log("rebuilt cloudyd: old client protocol, package endpoints, package-info, backup/verify/restore, device and changes survived the restore")
}
