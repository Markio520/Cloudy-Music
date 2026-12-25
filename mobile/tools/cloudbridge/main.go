// Command cloudbridge lets the Android unit tests use the real shared core and a
// real private cloud on the JVM: CLOUDY_CLOUD_BRIDGE names its executable, and
// CloudServerInteropTest starts it. Requests and replies are lines of JSON. The
// cloud keeps its data in a temporary folder and only listens on this computer.
package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/Markio520/Cloudy-Music/internal/privatecloud"
	"github.com/Markio520/Cloudy-Music/mobile/core"
)

type lab struct {
	root, addr string
	srv        *privatecloud.Server
}

func (l *lab) data() string  { return filepath.Join(l.root, "data") }
func (l *lab) saved() string { return filepath.Join(l.root, "saved") }

func (l *lab) start() (err error) {
	l.srv, err = privatecloud.Start(l.data(), l.addr, "")
	return err
}

// swap stops the server, puts the folder from in place of to and starts it at
// the same address again.
func (l *lab) swap(from, to string) error {
	l.srv.Close()
	if err := os.RemoveAll(to); err != nil {
		return err
	}
	if err := os.CopyFS(to, os.DirFS(from)); err != nil {
		return err
	}
	return l.start()
}

func (l *lab) handle(method, payload string) string {
	var err error
	switch method {
	case "test.invite":
		var code string
		if code, err = l.srv.Invite(); err == nil {
			b, _ := json.Marshal(map[string]any{"ok": true, "data": map[string]string{"invite": code}})
			return string(b)
		}
	case "test.save":
		err = l.swap(l.data(), l.saved())
	case "test.put_back":
		err = l.swap(l.saved(), l.data())
	default:
		return core.Invoke(method, payload)
	}
	reply := map[string]any{"ok": err == nil}
	if err != nil {
		reply["error"] = err.Error()
	}
	b, _ := json.Marshal(reply)
	return string(b)
}

func run() error {
	root, err := os.MkdirTemp("", "cloudy-bridge-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(root)
	l := &lab{root: root, addr: "127.0.0.1:0"}
	if err := os.Mkdir(l.data(), 0o700); err != nil {
		return err
	}
	if err := l.start(); err != nil {
		return err
	}
	defer func() { l.srv.Close() }()
	l.addr = l.srv.ListenAddr()

	in, out := bufio.NewReader(os.Stdin), bufio.NewWriter(os.Stdout)
	for {
		line, err := in.ReadBytes('\n')
		if err != nil {
			return nil // the test closed the pipe
		}
		var req struct{ Method, Payload string }
		if err := json.Unmarshal(line, &req); err != nil {
			return err
		}
		fmt.Fprintln(out, l.handle(req.Method, req.Payload))
		if err := out.Flush(); err != nil {
			return err
		}
	}
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
