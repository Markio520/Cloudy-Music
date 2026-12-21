package main

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
)

// packSnapshot archives a staged working-tree snapshot directory into a ZIP
// with the base Git revision recorded in the ZIP comment, so verifySource can
// validate the build tree before and after packaging identically to git archive.
func packSnapshot(srcDir, archivePath, rev string) error {
	if rev == "" {
		return fmt.Errorf("revision required for snapshot archive")
	}
	var files []string
	err := filepath.WalkDir(srcDir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		if !d.Type().IsRegular() {
			return fmt.Errorf("non-regular file in snapshot: %s", p)
		}
		rel, err := filepath.Rel(srcDir, p)
		if err != nil {
			return err
		}
		files = append(files, filepath.ToSlash(rel))
		return nil
	})
	if err != nil {
		return err
	}
	sort.Strings(files)

	if err := os.MkdirAll(filepath.Dir(archivePath), 0755); err != nil {
		return err
	}
	out, err := os.Create(archivePath)
	if err != nil {
		return err
	}
	defer out.Close()

	zw := zip.NewWriter(out)
	if err := zw.SetComment(rev); err != nil {
		zw.Close()
		return err
	}
	for _, rel := range files {
		full := filepath.Join(srcDir, filepath.FromSlash(rel))
		f, err := os.Open(full)
		if err != nil {
			zw.Close()
			return err
		}
		w, err := zw.Create(rel)
		if err != nil {
			f.Close()
			zw.Close()
			return err
		}
		_, copyErr := io.Copy(w, f)
		closeErr := f.Close()
		if copyErr != nil {
			zw.Close()
			return copyErr
		}
		if closeErr != nil {
			zw.Close()
			return closeErr
		}
	}
	if err := zw.Close(); err != nil {
		return err
	}
	return out.Close()
}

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
