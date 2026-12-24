package main

import (
	"bufio"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/Markio520/Cloudy-Music/internal/privatecloud"
	"strings"
	"testing"
)

func TestAdminPasswordStdin(t *testing.T) {
	for _, s := range []string{"", "  ", strings.Repeat("a", 257)} {
		if _, err := readAdminHash(strings.NewReader(s)); err == nil {
			t.Fatal("invalid password accepted")
		}
	}
	for _, s := range []string{" 测试 \n", strings.Repeat("a", 256)} {
		if got, err := readAdminHash(strings.NewReader(s)); err != nil || !privatecloud.VerifyAdminPassword(got, s) {
			t.Fatal("password bytes changed")
		}
	}
}

func TestAdminBinary(t *testing.T) {
	exe := os.Getenv("CLOUDY_MUSIC_TEST_SERVER")
	if exe == "" {
		t.Skip("requires a built cloudyd")
	}
	dir := filepath.Join(t.TempDir(), "隔离 云")
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	ln.Close()
	pass := privatecloud.ID()
	cmd := exec.CommandContext(t.Context(), exe, "-listen", "127.0.0.1:0", "-dir", dir, "-admin-listen", addr, "-admin-password-stdin")
	cmd.Stdin = strings.NewReader(pass)
	pipe, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err = cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { cmd.Process.Kill(); cmd.Wait() }()
	if _, err = bufio.NewReader(pipe).ReadString('\n'); err != nil {
		t.Fatal(err)
	}
	client := http.Client{Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.PostForm("http://"+addr+"/admin/login", url.Values{"password": {pass}})
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != 303 || len(res.Cookies()) != 1 {
		t.Fatal("stdin login failed")
	}
	if _, err = os.Stat(filepath.Join(dir, "admin-secret.txt")); !os.IsNotExist(err) {
		t.Fatal("unexpected secret file")
	}
	if ok, err := privatecloud.CallLocalShutdown(dir); err != nil || !ok {
		t.Fatal("shutdown unavailable")
	}
}
