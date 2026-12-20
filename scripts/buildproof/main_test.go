package main

import (
	"runtime/debug"
	"testing"
)

func TestVerify(t *testing.T) {
	const sum = "\nexample.org/m v1.2.3 h1:abc\n"
	const credits = "### example.org/m v1.2.3 (LICENSE)\n"
	for _, name := range []string{"replacement", "local", "wrong revision", "dirty", "toolchain", "no trimpath", "checksum", "attribution", "version prefix", "package", "empty"} {
		t.Run(name, func(t *testing.T) {
			m := &debug.Module{Path: "example.org/m", Version: "v1.2.3", Sum: "h1:abc"}
			b := &debug.BuildInfo{GoVersion: "go1.27.5", Path: module, Main: debug.Module{Path: module}, Deps: []*debug.Module{{Path: "example.org/old", Version: "v1.0.0", Replace: m}}}
			settings := map[string]string{"GOOS": "windows", "GOARCH": "amd64", "GOAMD64": "v1", "CGO_ENABLED": "0", "-trimpath": "true", "vcs": "git", "vcs.revision": "rev", "vcs.modified": "false", "-buildmode": "exe", "-tags": "mygo_noinspector"}
			text := credits
			switch name {
			case "local":
				m.Version = ""
			case "wrong revision":
				settings["vcs.revision"] = "other"
			case "dirty":
				settings["vcs.modified"] = "true"
			case "toolchain":
				b.GoVersion = "go1.27.4"
			case "no trimpath":
				delete(settings, "-trimpath")
			case "checksum":
				m.Sum = "h1:def"
			case "attribution":
				text = ""
			case "version prefix":
				text = "### example.org/m v1.2.30 (LICENSE)\n"
			case "package":
				b.Path += "/cmd/other"
			case "empty":
				b.Deps = nil
			}
			for k, v := range settings {
				b.Settings = append(b.Settings, debug.BuildSetting{Key: k, Value: v})
			}
			_, err := verify(b, "", "rev", "go1.27.5", sum, text)
			if (err == nil) != (name == "replacement") {
				t.Fatalf("unexpected result: %v", err)
			}
		})
	}
}
