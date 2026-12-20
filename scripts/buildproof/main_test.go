package main

import (
	"archive/zip"
	"os"
	"path/filepath"
	"runtime/debug"
	"testing"
	"testing/fstest"
)

func TestVerify(t *testing.T) {
	const sum = "\nexample.org/m v1.2.3 h1:abc\n"
	const credits = "### example.org/m v1.2.3 (LICENSE)\n"
	for _, name := range []string{"replacement", "local", "wrong revision", "dirty", "toolchain", "no trimpath", "checksum", "attribution", "version prefix", "package", "empty", "ctl"} {
		t.Run(name, func(t *testing.T) {
			m := &debug.Module{Path: "example.org/m", Version: "v1.2.3", Sum: "h1:abc"}
			b := &debug.BuildInfo{GoVersion: "go1.27.5", Path: module, Main: debug.Module{Path: module}, Deps: []*debug.Module{{Path: "example.org/old", Version: "v1.0.0", Replace: m}}}
			settings := map[string]string{"GOOS": "windows", "GOARCH": "amd64", "GOAMD64": "v1", "CGO_ENABLED": "0", "-trimpath": "true", "vcs": "git", "vcs.revision": "rev", "vcs.modified": "false", "-buildmode": "exe", "-tags": "mygo_noinspector"}
			text := credits
			pkg := ""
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
			case "ctl":
				pkg = "/cmd/cloudyd-ctl"
				b.Path += pkg
				b.Deps = nil
				settings["-tags"] = "fips140v1.0"
				settings["GOFIPS140"] = "v1.0.0-c2097c7c"
			case "empty":
				b.Deps = nil
			}
			for k, v := range settings {
				b.Settings = append(b.Settings, debug.BuildSetting{Key: k, Value: v})
			}
			_, err := verify(b, pkg, "rev", "go1.27.5", sum, text)
			if (err == nil) != (name == "replacement" || name == "ctl") {
				t.Fatalf("unexpected result: %v", err)
			}
		})
	}
}

func TestSource(t *testing.T) {
	path := filepath.Join(t.TempDir(), "source.zip")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	z := zip.NewWriter(f)
	if err := z.SetComment("rev"); err != nil {
		t.Fatal(err)
	}
	w, err := z.Create("go.mod")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = w.Write([]byte("ok")); err != nil {
		t.Fatal(err)
	}
	if err = z.Close(); err != nil {
		t.Fatal(err)
	}
	if err = f.Close(); err != nil {
		t.Fatal(err)
	}
	tree := fstest.MapFS{"go.mod": {Data: []byte("ok")}}
	if err = verifySource(path, "rev", tree, false); err != nil {
		t.Fatal(err)
	}
	if verifySource(path, "other", tree, false) == nil {
		t.Fatal("wrong revision")
	}
	if verifySource(path, "rev", tree, true) == nil {
		t.Fatal("missing server files")
	}
	tree["extra.go"] = &fstest.MapFile{}
	if verifySource(path, "rev", tree, false) == nil {
		t.Fatal("extra input")
	}
	delete(tree, "extra.go")
	tree["go.mod"].Data = []byte("no")
	if verifySource(path, "rev", tree, false) == nil {
		t.Fatal("changed bytes")
	}
	delete(tree, "go.mod")
	if verifySource(path, "rev", tree, false) == nil {
		t.Fatal("missing input")
	}
}
