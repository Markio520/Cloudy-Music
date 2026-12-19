package lxhost

import (
	"bufio"
	"context"
	"github.com/Markio520/Cloudy-Music/internal/lxwire"
	"github.com/Markio520/Cloudy-Music/internal/lxworker"
	"net/http"
	"net/http/httptest"
	"os"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestMain(m *testing.M) {
	if len(os.Args) == 2 && os.Args[1] == "--cloudy-lx-worker" {
		if !WorkerRestricted() {
			os.Exit(2)
		}
		in := bufio.NewReader(os.Stdin)
		var err error
		if b, _ := in.Peek(1); len(b) > 0 && b[0] == '!' {
			err = SimulateWorker(in, os.Stdout)
		} else {
			err = lxworker.Run(in, os.Stdout)
		}
		if err != nil {
			os.Exit(1)
		}
		return
	}
	os.Exit(m.Run())
}

func TestLXOrigins(t *testing.T) {
	for _, bad := range []string{"http://example.org", "https://localhost", "https://10.1.1.1", "https://169.254.169.254", "https://[::1]", "http://127.0.0.1", "https://music.example/path", "https://user:pw@music.example", "https://music.example?", "https://music.example:0"} {
		if ValidateOrigin(bad) == nil {
			t.Fatal(bad)
		}
	}
	if !Allowed("https://music.example", "https://music.example/lyrics?track=1") {
		t.Fatal("rejected allowed request")
	}
	for _, bad := range []string{"https://music.example.evil.net", "https://music.example:123", "https://u@music.example", "https://music.example/path#frag"} {
		if Allowed("https://music.example", bad) {
			t.Fatal("accepted wrong target")
		}
	}
}

func TestLXProcessBoundary(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows worker")
	}
	var forbidden atomic.Int32
	elsewhere := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { forbidden.Add(1) }))
	defer elsewhere.Close()
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/jump":
			http.Redirect(w, r, elsewhere.URL, 302)
		case "/large":
			w.Write([]byte(strings.Repeat("x", lxwire.MaxResponse+1)))
		default:
			w.Write([]byte("[1,2,3]"))
		}
	}))
	defer origin.Close()
	if resp, err := Client(origin.URL).Get(origin.URL + "/check"); err != nil {
		t.Fatal(err)
	} else {
		resp.Body.Close()
	}
	job := lxwire.Job{Origin: origin.URL, Action: "search"}
	pre := `lx.send("inited",{status:true,sources:{lab:{actions:["search"]}}}); lx.on("request", () => `
	for _, path := range []string{elsewhere.URL, origin.URL + "/jump", origin.URL + "/large", origin.URL + "/ok"} {
		job.Script = pre + `new Promise((resolve,reject)=>lx.request("` + path + `",{},(err,res)=>err?reject(err):resolve(res.body))))`
		value, err := Run(t.Context(), job)
		if strings.HasSuffix(path, "/ok") {
			if err != nil || string(value) != "[1,2,3]" {
				t.Fatal("valid callback", err)
			}
		} else if err == nil {
			t.Fatal("accepted invalid callback")
		}
	}
	if forbidden.Load() != 0 {
		t.Fatal("contacted second origin")
	}
	job.Script = "for(;;){}"
	ctx, cancel := context.WithTimeout(t.Context(), 250*time.Millisecond)
	defer cancel()
	start := time.Now()
	if _, err := Run(ctx, job); err == nil || time.Since(start) > 4*time.Second {
		t.Fatal("worker timeout")
	}
}

// Exercise the real limit in a disposable job. Do not run this allocation
// in the calling test process or via the unwrapped JavaScript VM.
func TestLXWorkerLimitAndRecovery(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows Job Object")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 12*time.Second)
	defer cancel()
	const register = `lx.send("inited",{status:true,sources:{lab:{actions:["search"]}}});lx.on("request",()=>`
	job := lxwire.Job{Action: "search", Origin: "https://fixture.invalid", Script: register + `[new ArrayBuffer(128*1024*1024).byteLength])`}
	if _, err := Run(ctx, job); err == nil {
		t.Fatal("worker exceeded 96 MiB limit")
	}
	job.Script = register + `[1])`
	raw, err := Run(ctx, job)
	if err != nil || string(raw) != "[1]" {
		t.Fatal("failed worker poisoned the next action", err)
	}
}
