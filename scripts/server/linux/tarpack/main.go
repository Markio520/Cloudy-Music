// Command tarpack creates and verifies POSIX-compliant .tar.gz release archives
// for Linux Cloudy Server packages using only the Go standard library.
package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
)

const defaultExecNames = "cloudyd,cloudyd-ctl,manage-server.sh"

func parseExecSet(csv string) map[string]bool {
	out := make(map[string]bool)
	for _, part := range strings.Split(csv, ",") {
		name := strings.TrimSpace(part)
		if name != "" {
			out[name] = true
		}
	}
	return out
}

func isLikelyText(data []byte) bool {
	if len(data) == 0 {
		return false
	}
	if len(data) >= 4 && data[0] == 0x7f && data[1] == 'E' && data[2] == 'L' && data[3] == 'F' {
		return false
	}
	return bytes.IndexByte(data, 0) < 0
}

func checkNoCRLF(name string, data []byte) error {
	if !isLikelyText(data) {
		return nil
	}
	if bytes.Contains(data, []byte("\r\n")) {
		return fmt.Errorf("%s contains CRLF line endings", name)
	}
	if bytes.IndexByte(data, '\r') >= 0 {
		return fmt.Errorf("%s contains CR line endings", name)
	}
	return nil
}

func packDir(srcDir, outPath, rootName string, execSet map[string]bool) (retErr error) {
	info, err := os.Stat(srcDir)
	if err != nil {
		return fmt.Errorf("stat source dir: %w", err)
	}
	if !info.IsDir() {
		return fmt.Errorf("source path is not a directory: %s", srcDir)
	}
	if rootName == "" {
		rootName = filepath.Base(filepath.Clean(srcDir))
	}
	rootName = strings.Trim(path.Clean(strings.ReplaceAll(rootName, "\\", "/")), "/")
	if rootName == "" || rootName == "." || rootName == ".." {
		return fmt.Errorf("invalid archive root name: %q", rootName)
	}

	type item struct {
		relSlash string
		fullPath string
		info     fs.FileInfo
	}
	var items []item
	err = filepath.WalkDir(srcDir, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if p == srcDir {
			return nil
		}
		rel, err := filepath.Rel(srcDir, p)
		if err != nil {
			return err
		}
		fi, err := d.Info()
		if err != nil {
			return err
		}
		items = append(items, item{
			relSlash: filepath.ToSlash(rel),
			fullPath: p,
			info:     fi,
		})
		return nil
	})
	if err != nil {
		return fmt.Errorf("walk source dir: %w", err)
	}
	sort.Slice(items, func(i, j int) bool {
		return items[i].relSlash < items[j].relSlash
	})

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return fmt.Errorf("create output dir: %w", err)
	}
	f, err := os.Create(outPath)
	if err != nil {
		return fmt.Errorf("create archive: %w", err)
	}
	defer func() {
		if cerr := f.Close(); cerr != nil && retErr == nil {
			retErr = fmt.Errorf("close archive file: %w", cerr)
		}
	}()

	gw, err := gzip.NewWriterLevel(f, gzip.BestCompression)
	if err != nil {
		return fmt.Errorf("init gzip writer: %w", err)
	}
	defer func() {
		if cerr := gw.Close(); cerr != nil && retErr == nil {
			retErr = fmt.Errorf("close gzip writer: %w", cerr)
		}
	}()

	tw := tar.NewWriter(gw)
	defer func() {
		if cerr := tw.Close(); cerr != nil && retErr == nil {
			retErr = fmt.Errorf("close tar writer: %w", cerr)
		}
	}()

	rootHdr := &tar.Header{
		Name:     rootName + "/",
		Typeflag: tar.TypeDir,
		Mode:     0o755,
		Uid:      0,
		Gid:      0,
		Uname:    "root",
		Gname:    "root",
		ModTime:  info.ModTime().UTC(),
		Format:   tar.FormatPAX,
	}
	if err := tw.WriteHeader(rootHdr); err != nil {
		return fmt.Errorf("write root header: %w", err)
	}

	for _, it := range items {
		arcName := path.Join(rootName, it.relSlash)
		if it.info.IsDir() {
			hdr := &tar.Header{
				Name:     arcName + "/",
				Typeflag: tar.TypeDir,
				Mode:     0o755,
				Uid:      0,
				Gid:      0,
				Uname:    "root",
				Gname:    "root",
				ModTime:  it.info.ModTime().UTC(),
				Format:   tar.FormatPAX,
			}
			if err := tw.WriteHeader(hdr); err != nil {
				return fmt.Errorf("write dir header %s: %w", arcName, err)
			}
			continue
		}
		if !it.info.Mode().IsRegular() {
			return fmt.Errorf("unsupported non-regular file in package: %s", it.relSlash)
		}

		data, err := os.ReadFile(it.fullPath)
		if err != nil {
			return fmt.Errorf("read file %s: %w", it.relSlash, err)
		}
		if err := checkNoCRLF(it.relSlash, data); err != nil {
			return err
		}

		mode := int64(0o644)
		if execSet[path.Base(it.relSlash)] {
			mode = 0o755
		}
		hdr := &tar.Header{
			Name:     arcName,
			Typeflag: tar.TypeReg,
			Mode:     mode,
			Size:     int64(len(data)),
			Uid:      0,
			Gid:      0,
			Uname:    "root",
			Gname:    "root",
			ModTime:  it.info.ModTime().UTC(),
			Format:   tar.FormatPAX,
		}
		if err := tw.WriteHeader(hdr); err != nil {
			return fmt.Errorf("write file header %s: %w", arcName, err)
		}
		if _, err := tw.Write(data); err != nil {
			return fmt.Errorf("write file body %s: %w", arcName, err)
		}
	}

	return nil
}

func verifyArchive(archivePath string, execSet map[string]bool) error {
	f, err := os.Open(archivePath)
	if err != nil {
		return fmt.Errorf("open archive: %w", err)
	}
	defer f.Close()

	gr, err := gzip.NewReader(f)
	if err != nil {
		return fmt.Errorf("open gzip stream: %w", err)
	}
	defer gr.Close()

	tr := tar.NewReader(gr)
	fileHashes := make(map[string]string)
	execSeen := make(map[string]bool)
	sumsFiles := make(map[string]string)
	entryCount := 0

	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return fmt.Errorf("read tar entry: %w", err)
		}
		entryCount++

		if path.IsAbs(hdr.Name) {
			return fmt.Errorf("archive entry has absolute path: %s", hdr.Name)
		}
		cleanName := path.Clean(hdr.Name)
		if cleanName == ".." || strings.HasPrefix(cleanName, "../") {
			return fmt.Errorf("archive entry escapes root: %s", hdr.Name)
		}

		mode := hdr.Mode & 0o7777
		if mode == 0o666 || mode == 0o777 || (mode&0o022) != 0 {
			return fmt.Errorf("archive entry %s has overly permissive mode %04o", hdr.Name, mode)
		}

		switch hdr.Typeflag {
		case tar.TypeDir:
			if mode != 0o755 {
				return fmt.Errorf("directory %s has mode %04o, want 0755", hdr.Name, mode)
			}
		case tar.TypeReg:
			data, err := io.ReadAll(tr)
			if err != nil {
				return fmt.Errorf("read entry %s: %w", hdr.Name, err)
			}
			if err := checkNoCRLF(hdr.Name, data); err != nil {
				return err
			}
			base := path.Base(cleanName)
			if execSet[base] {
				if mode != 0o755 {
					return fmt.Errorf("executable %s has mode %04o, want 0755", hdr.Name, mode)
				}
				execSeen[base] = true
			} else if mode != 0o644 {
				return fmt.Errorf("file %s has mode %04o, want 0644", hdr.Name, mode)
			}
			sum := sha256.Sum256(data)
			fileHashes[cleanName] = hex.EncodeToString(sum[:])
			if base == "SHA256SUMS.txt" {
				sumsFiles[path.Dir(cleanName)] = string(data)
			}
		default:
			return fmt.Errorf("unsupported tar entry type %q for %s", hdr.Typeflag, hdr.Name)
		}
	}

	if entryCount == 0 {
		return errors.New("archive is empty")
	}

	var missingExecs []string
	for name := range execSet {
		if !execSeen[name] {
			missingExecs = append(missingExecs, name)
		}
	}
	if len(missingExecs) > 0 {
		sort.Strings(missingExecs)
		return fmt.Errorf("missing required executable(s) in archive: %s", strings.Join(missingExecs, ", "))
	}

	if len(sumsFiles) == 0 {
		return errors.New("archive is missing SHA256SUMS.txt")
	}

	for dir, content := range sumsFiles {
		checked := 0
		for lineNo, rawLine := range strings.Split(content, "\n") {
			line := strings.TrimSpace(rawLine)
			if line == "" {
				continue
			}
			parts := strings.SplitN(line, "  ", 2)
			if len(parts) != 2 {
				return fmt.Errorf("SHA256SUMS.txt line %d has invalid format: %q", lineNo+1, line)
			}
			wantHash := strings.ToLower(strings.TrimSpace(parts[0]))
			relFile := strings.TrimSpace(parts[1])
			if len(wantHash) != 64 || relFile == "" {
				return fmt.Errorf("SHA256SUMS.txt line %d has invalid hash or filename", lineNo+1)
			}
			target := path.Join(dir, relFile)
			gotHash, ok := fileHashes[target]
			if !ok {
				return fmt.Errorf("SHA256SUMS.txt references missing file %s", target)
			}
			if gotHash != wantHash {
				return fmt.Errorf("checksum mismatch for %s: got %s, want %s", target, gotHash, wantHash)
			}
			checked++
		}
		if checked == 0 {
			return errors.New("SHA256SUMS.txt contains no entries")
		}
	}

	return nil
}

func main() {
	srcDir := flag.String("src", "", "Source directory to pack into a .tar.gz archive")
	outPath := flag.String("out", "", "Output .tar.gz archive path")
	rootName := flag.String("root", "", "Top-level directory name inside the archive (defaults to basename of -src)")
	verifyPath := flag.String("verify", "", "Verify an existing .tar.gz archive (POSIX modes, LF endings, SHA256SUMS.txt)")
	execCSV := flag.String("exec", defaultExecNames, "Comma-separated basenames that must have mode 0755")
	flag.Parse()

	execSet := parseExecSet(*execCSV)

	if *verifyPath != "" {
		if err := verifyArchive(*verifyPath, execSet); err != nil {
			fmt.Fprintf(os.Stderr, "tarpack verify failed: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("Verified %s\n", *verifyPath)
		return
	}

	if *srcDir == "" || *outPath == "" {
		fmt.Fprintln(os.Stderr, "Usage:")
		fmt.Fprintln(os.Stderr, "  tarpack -src <dir> -out <archive.tar.gz> [-root <prefix>] [-exec cloudyd,cloudyd-ctl,manage-server.sh]")
		fmt.Fprintln(os.Stderr, "  tarpack -verify <archive.tar.gz> [-exec cloudyd,cloudyd-ctl,manage-server.sh]")
		os.Exit(2)
	}

	if err := packDir(*srcDir, *outPath, *rootName, execSet); err != nil {
		fmt.Fprintf(os.Stderr, "tarpack pack failed: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("Packed %s\n", *outPath)
}
