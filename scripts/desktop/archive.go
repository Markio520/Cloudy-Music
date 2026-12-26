package main

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Windows does not expose Unix executable bits. Correct only tar metadata,
// keeping MyGo's filenames, payloads, desktop registration and control data.
func normalizeTar(src io.Reader, dst io.Writer, executable string) error {
	in, err := gzip.NewReader(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out := gzip.NewWriter(dst)
	tr, tw := tar.NewReader(in), tar.NewWriter(out)
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		name := strings.TrimSuffix(strings.TrimPrefix(h.Name, "./"), "/")
		if !fs.ValidPath(name) || h.Typeflag != tar.TypeDir && h.Typeflag != tar.TypeReg {
			return fmt.Errorf("unexpected archive entry %q", h.Name)
		}
		h.Mode = 0644
		if h.Typeflag == tar.TypeDir || name == executable {
			h.Mode = 0755
		}
		if err := tw.WriteHeader(h); err != nil {
			return err
		}
		if _, err := io.Copy(tw, tr); err != nil {
			return err
		}
	}
	if _, err := io.Copy(io.Discard, in); err != nil {
		return err
	}
	if err := tw.Close(); err != nil {
		return err
	}
	return out.Close()
}

// The pinned MyGo creates a three-member ar with gzip-compressed tar files.
// The first two members are passed through byte for byte. The data member
// changes size because its executable mode changes.
func debMembers(data []byte, visit func(name string, header, body []byte)) {
	check(bytes.HasPrefix(data, []byte("!<arch>\n")), "invalid deb magic")
	data = data[8:]
	for _, name := range []string{"debian-binary", "control.tar.gz", "data.tar.gz"} {
		check(len(data) >= 60 && bytes.Equal(data[58:60], []byte{96, 10}) &&
			strings.TrimSpace(string(data[:16])) == name, "invalid deb member %s", name)
		n, err := strconv.Atoi(strings.TrimSpace(string(data[48:58])))
		must(err)
		check(n >= 0 && n <= len(data)-60 && n+n%2 <= len(data)-60, "truncated deb member %s", name)
		visit(name, data[:60], data[60:60+n])
		data = data[60+n+n%2:]
	}
	check(len(data) == 0, "unexpected deb trailer")
}

func normalizeDeb(src, dst, executable string) {
	out, err := os.Create(dst)
	must(err)
	_, err = io.WriteString(out, "!<arch>\n")
	must(err)
	debMembers(read(src), func(name string, header, body []byte) {
		if name == "data.tar.gz" {
			var buf bytes.Buffer
			must(normalizeTar(bytes.NewReader(body), &buf, executable))
			body = buf.Bytes()
			copy(header[48:58], fmt.Sprintf("%-10d", len(body)))
		}
		_, err := out.Write(header)
		must(err)
		_, err = out.Write(body)
		must(err)
		if len(body)%2 != 0 {
			_, err = out.Write([]byte{'\n'})
			must(err)
		}
	})
	must(out.Close())
}

func bundleZip(dir, app, name, executable string) {
	f, err := os.Create(filepath.Join(dir, name))
	must(err)
	w := zip.NewWriter(f)
	must(filepath.WalkDir(filepath.Join(dir, app), func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		h := zip.FileHeader{Name: filepath.ToSlash(rel), Method: zip.Deflate, Modified: info.ModTime().UTC()}
		h.SetMode(0644)
		switch {
		case d.IsDir():
			h.Name += "/"
			h.Method = zip.Store
			h.SetMode(fs.ModeDir | 0755)
		case h.Name == executable:
			h.SetMode(0755)
		}
		dst, err := w.CreateHeader(&h)
		if err != nil || d.IsDir() {
			return err
		}
		in, err := os.Open(path)
		if err != nil {
			return err
		}
		defer in.Close()
		_, err = io.Copy(dst, in)
		return err
	}))
	must(w.Close())
	must(f.Close())
}
