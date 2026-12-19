// Package lxworker executes one action in a disposable, externally constrained
// process. Never call Run inside the player. The parent enforces network policy,
// a wall-clock deadline and OS resource limits independently of this runtime.
package lxworker

import (
	"bufio"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Markio520/Cloudy-Music/internal/lxwire"
	"github.com/dop251/goja"
	"github.com/dop251/goja/parser"
)

var errIPC = errors.New("LX worker output failed")

// Run writes exactly one terminal message. Script and engine errors never
// cross the wire, even if an exception has a hostile toString implementation.
func Run(in io.Reader, out io.Writer) error {
	return run(in, out, 2*time.Second)
}

func run(in io.Reader, out io.Writer, budget time.Duration) error {
	enc := json.NewEncoder(out)
	enc.SetEscapeHTML(false)
	msg := execute(in, enc, budget)
	if enc.Encode(msg) != nil {
		return errIPC
	}
	return nil
}

func execute(in io.Reader, enc *json.Encoder, budget time.Duration) (result lxwire.Message) {
	failed := lxwire.Message{Kind: "error"}
	defer func() {
		if recover() != nil {
			result = failed
		}
	}()
	scanner := bufio.NewScanner(in)
	// Permit JSON escaping of every input byte. Check decoded sizes separately.
	scanner.Buffer(nil, 6*lxwire.MaxResponse+4096)
	var job lxwire.Job
	if !scanner.Scan() || !utf8.Valid(scanner.Bytes()) || json.Unmarshal(scanner.Bytes(), &job) != nil ||
		len(job.Script) == 0 || len(job.Script) > lxwire.MaxScript || len(job.Origin) > lxwire.MaxURL ||
		len(job.Source) > 128 || len(job.Keyword) > 4096 || len(job.ID) > 1024 || len(job.Quality) > 64 {
		return failed
	}
	switch job.Action {
	case "init", "search", "musicUrl", "lyric", "pic":
	default:
		return failed
	}
	if job.Env == "" {
		job.Env = "desktop"
	}
	if job.Env != "desktop" && job.Env != "mobile" {
		return failed
	}
	script := job.Script
	job.Script = ""
	config, err := json.Marshal(job)
	if err != nil {
		return failed
	}
	vm := goja.New()
	vm.SetParserOptions(parser.WithDisableSourceMaps)
	vm.SetMaxCallStackSize(256)
	// Only CPU-side work consumes this secondary time budget. A parent watchdog
	// must also terminate a worker stuck in native code, parsing or IPC.
	start := time.Now()
	timer := time.AfterFunc(budget, func() { vm.Interrupt(nil) })
	defer timer.Stop()
	setup, err := vm.RunString(bootstrap)
	if err != nil {
		return failed
	}
	factory, ok := goja.AssertFunction(setup)
	if !ok {
		return failed
	}
	value, err := factory(goja.Undefined(), vm.ToValue(string(config)))
	if err != nil {
		return failed
	}
	driver, ok := goja.AssertFunction(value)
	if !ok {
		return failed
	}
	if _, err = vm.RunScript("source.js", script); err != nil {
		return failed
	}
	invoke := func(cmd, arg string) (string, bool) {
		v, e := driver(goja.Undefined(), vm.ToValue(cmd), vm.ToValue(arg))
		if e != nil {
			return "", false
		}
		str, ok := v.(goja.String)
		if !ok || str.Length() > lxwire.MaxResult+1 {
			return "", false
		}
		return str.String(), true
	}
	if _, ok = invoke("start", ""); !ok {
		return failed
	}
	for count := 0; count <= lxwire.MaxRequests; count++ {
		raw, ok := invoke("poll", "")
		if !ok || len(raw) < 2 {
			return failed
		}
		switch raw[0] {
		case '=':
			data := json.RawMessage(raw[1:])
			if len(data) > lxwire.MaxResult || !json.Valid(data) {
				return failed
			}
			return lxwire.Message{Kind: "result", Data: data}
		case '?':
			url := raw[1:]
			if count == lxwire.MaxRequests || len(url) > lxwire.MaxURL || strings.ContainsAny(url, "\r\n\x00") {
				return failed
			}
			if !timer.Stop() {
				return failed
			}
			budget -= time.Since(start)
			if budget <= 0 || enc.Encode(lxwire.Message{Kind: "request", URL: url}) != nil {
				return failed
			}
			var reply lxwire.Reply
			if !scanner.Scan() || !utf8.Valid(scanner.Bytes()) || json.Unmarshal(scanner.Bytes(), &reply) != nil || len(reply.Body) > lxwire.MaxResponse {
				return failed
			}
			// Discard any upstream error body before returning to the script.
			if reply.Failed || reply.Status < 200 || reply.Status >= 300 {
				reply = lxwire.Reply{Failed: true}
			}
			data, err := json.Marshal(reply)
			if err != nil {
				return failed
			}
			start = time.Now()
			timer.Reset(budget)
			if _, ok = invoke("reply", string(data)); !ok {
				return failed
			}
		default:
			return failed
		}
	}
	return failed
}
