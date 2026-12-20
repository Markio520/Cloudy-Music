package main

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io/fs"
)

// Go obtains VCS metadata from the enclosing checkout. Independently compare
// its archive against the actual build tree before and after packaging.
func verifySource(path, rev string, tree fs.FS, packaged bool) error {
	z, err := zip.OpenReader(path)
	if err != nil {
		return err
	}
	defer z.Close()
	if z.Comment != rev {
		return fmt.Errorf("archive revision mismatch")
	}
	expected := map[string]bool{}
	for _, f := range z.File {
		if f.FileInfo().IsDir() {
			continue
		}
		if !f.Mode().IsRegular() || expected[f.Name] {
			return fmt.Errorf("invalid source: %q", f.Name)
		}
		expected[f.Name] = true
	}
	if !expected["go.mod"] {
		return fmt.Errorf("missing module file")
	}
	if packaged {
		for _, name := range []string{"Cloudy Server.exe", "cloudyd.exe", "cloudyd-ctl.exe", "LICENSE", "README.txt", "SHA256SUMS.txt"} {
			key := "resources/windows-amd64/Server/" + name
			if expected[key] {
				return fmt.Errorf("tracked server payload")
			}
			expected[key] = false
		}
	}
	err = fs.WalkDir(tree, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		tracked, ok := expected[name]
		if !ok || !d.Type().IsRegular() {
			return fmt.Errorf("unexpected build input: %q", name)
		}
		delete(expected, name)
		if !tracked {
			return nil
		}
		original, err := fs.ReadFile(z, name)
		if err != nil {
			return err
		}
		data, err := fs.ReadFile(tree, name)
		if err != nil {
			return err
		}
		if !bytes.Equal(original, data) {
			return fmt.Errorf("changed build input: %q", name)
		}
		return nil
	})
	if err != nil {
		return err
	}
	if len(expected) > 0 {
		return fmt.Errorf("missing %d build inputs", len(expected))
	}
	return nil
}
