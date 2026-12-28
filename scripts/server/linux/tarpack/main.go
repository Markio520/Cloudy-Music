// Command tarpack creates and verifies POSIX-compliant .tar.gz release archives
// for Linux Cloudy Server packages.
package main

import (
	"archive/tar"
	"bufio"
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

// Archive and checksum paths are literal slash-separated names, independent
// of the host. Never clean a different spelling into an accepted file.
func validPackagePath(name string) bool {
	return name != "." && fs.ValidPath(name) && !strings.ContainsAny(name, "\\\r\n\x00") &&
		!(len(name) >= 2 && name[1] == ':')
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
	rootName = strings.TrimSuffix(rootName, "/")
	if !validPackagePath(rootName) || strings.Contains(rootName, "/") {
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
		rel = filepath.ToSlash(rel)
		if !validPackagePath(rel) {
			return fmt.Errorf("invalid package path: %q", rel)
		}
		items = append(items, item{
			relSlash: rel,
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
	f, err := os.OpenFile(outPath, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0644)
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
	return verifyTarget(archivePath, execSet, "")
}

func verifyTarget(archivePath string, execSet map[string]bool, arch string) error {
	if arch != "" {
		if arch != "amd64" && arch != "arm64" {
			return fmt.Errorf("unsupported Linux server architecture %q", arch)
		}
		execSet = parseExecSet(defaultExecNames)
	}
	f, err := os.Open(archivePath)
	if err != nil {
		return fmt.Errorf("open archive: %w", err)
	}
	defer f.Close()

	input := bufio.NewReader(f)
	gr, err := gzip.NewReader(input)
	if err != nil {
		return fmt.Errorf("open gzip stream: %w", err)
	}
	defer gr.Close()
	gr.Multistream(false)

	tr := tar.NewReader(gr)
	fileHashes := make(map[string]string)
	execSeen := make(map[string]bool)
	dirs := make(map[string]bool)
	var root, manifest string

	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return fmt.Errorf("read tar entry: %w", err)
		}
		name := hdr.Name
		if hdr.Typeflag == tar.TypeDir {
			name = strings.TrimSuffix(name, "/")
		}
		if !validPackagePath(name) {
			return fmt.Errorf("invalid archive path: %q", hdr.Name)
		}
		if root == "" {
			if hdr.Typeflag != tar.TypeDir || strings.Contains(name, "/") {
				return fmt.Errorf("expected package root directory, got %q", hdr.Name)
			}
			root = name
			if arch != "" && root != "cloudy-server-linux-"+arch {
				return fmt.Errorf("unexpected Linux server root %q for %s", root, arch)
			}
		} else if arch != "" && (hdr.Typeflag != tar.TypeReg || path.Dir(name) != root) {
			return fmt.Errorf("unexpected Linux server entry %q", name)
		} else if !dirs[path.Dir(name)] {
			return fmt.Errorf("missing parent directory in package: %q", hdr.Name)
		}
		if dirs[name] || fileHashes[name] != "" {
			return fmt.Errorf("duplicate archive path: %q", hdr.Name)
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
			dirs[name] = true
		case tar.TypeReg:
			data, err := io.ReadAll(tr)
			if err != nil {
				return fmt.Errorf("read entry %s: %w", hdr.Name, err)
			}
			if err := checkNoCRLF(hdr.Name, data); err != nil {
				return err
			}
			base := path.Base(name)
			if arch != "" {
				if err := verifyServerFile(base, data, arch); err != nil {
					return fmt.Errorf("%s: %w", base, err)
				}
			}
			if execSet[base] {
				if mode != 0o755 {
					return fmt.Errorf("executable %s has mode %04o, want 0755", hdr.Name, mode)
				}
				execSeen[base] = true
			} else if mode != 0o644 {
				return fmt.Errorf("file %s has mode %04o, want 0644", hdr.Name, mode)
			}
			sum := sha256.Sum256(data)
			fileHashes[name] = hex.EncodeToString(sum[:])
			if base == "SHA256SUMS.txt" {
				if path.Dir(name) != root {
					return fmt.Errorf("misplaced checksum manifest: %q", name)
				}
				manifest = string(data)
			}
		default:
			return fmt.Errorf("unsupported tar entry type %q for %s", hdr.Typeflag, hdr.Name)
		}
	}

	// tar.Reader stops at the end blocks. Only reading the gzip stream to
	// EOF checks its CRC and size; Close alone does not. Expect one member.
	if n, err := io.CopyN(io.Discard, gr, 1); n != 0 {
		return errors.New("unexpected data after tar end")
	} else if err != io.EOF {
		return fmt.Errorf("read gzip trailer: %w", err)
	}
	if _, err := input.Peek(1); err != io.EOF {
		return errors.New("unexpected data after gzip stream")
	}
	if root == "" {
		return errors.New("archive is empty")
	}

	var missingExecs []string
	// The install commands refer to the three standard names directly from
	// the package root. Additional -exec basenames may live in subfolders.
	standard := parseExecSet(defaultExecNames)
	for name := range execSet {
		if !execSeen[name] || standard[name] && fileHashes[root+"/"+name] == "" {
			missingExecs = append(missingExecs, name)
		}
	}
	if len(missingExecs) > 0 {
		sort.Strings(missingExecs)
		return fmt.Errorf("missing required executable(s) in archive: %s", strings.Join(missingExecs, ", "))
	}

	if manifest == "" {
		return errors.New("archive is missing SHA256SUMS.txt")
	}
	delete(fileHashes, root+"/SHA256SUMS.txt")
	if arch != "" {
		if len(fileHashes) != len(serverPayload) {
			return fmt.Errorf("want %d Linux server files, got %d", len(serverPayload), len(fileHashes))
		}
		for _, name := range serverPayload {
			if fileHashes[root+"/"+name] == "" {
				return fmt.Errorf("missing Linux server file %s", name)
			}
		}
		if len(strings.Split(strings.TrimSuffix(manifest, "\n"), "\n")) != len(serverPayload) {
			return errors.New("unexpected Linux server checksum line count")
		}
	}
	if len(fileHashes) == 0 {
		return errors.New("archive has no package files")
	}
	for lineNo, line := range strings.Split(manifest, "\n") {
		if line == "" {
			continue
		}
		wantHash, relFile, ok := strings.Cut(line, "  ")
		if !ok || len(wantHash) != 64 || !validPackagePath(relFile) {
			return fmt.Errorf("SHA256SUMS.txt line %d has invalid hash or filename", lineNo+1)
		}
		target := root + "/" + relFile
		gotHash, ok := fileHashes[target]
		if !ok {
			return fmt.Errorf("SHA256SUMS.txt references missing or repeated file %q", target)
		}
		if !strings.EqualFold(gotHash, wantHash) {
			return fmt.Errorf("checksum mismatch for %s: got %s, want %s", target, gotHash, wantHash)
		}
		delete(fileHashes, target)
	}
	for name := range fileHashes {
		return fmt.Errorf("SHA256SUMS.txt missing entry for %q", name)
	}

	return nil
}

func main() {
	srcDir := flag.String("src", "", "Source directory to pack into a .tar.gz archive")
	outPath := flag.String("out", "", "Output .tar.gz archive path")
	rootName := flag.String("root", "", "Top-level directory name inside the archive (defaults to basename of -src)")
	verifyPath := flag.String("verify", "", "Verify an existing .tar.gz archive (POSIX modes, LF endings, SHA256SUMS.txt)")
	arch := flag.String("arch", "", "With -verify, check a complete Linux server candidate (amd64 or arm64) against the repository license")
	license := flag.String("server-license", "", "Write the combined server license to a new file")
	execCSV := flag.String("exec", defaultExecNames, "Comma-separated basenames that must have mode 0755")
	flag.Parse()

	execSet := parseExecSet(*execCSV)
	if *license != "" {
		if flag.NFlag() != 1 {
			fmt.Fprintln(os.Stderr, "-server-license cannot be combined with packaging or verification")
			os.Exit(2)
		}
		if err := writeServerLicense(*license); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	if *arch != "" && *verifyPath == "" {
		fmt.Fprintln(os.Stderr, "-arch requires -verify")
		os.Exit(2)
	}

	if *verifyPath != "" {
		if err := verifyTarget(*verifyPath, execSet, *arch); err != nil {
			fmt.Fprintf(os.Stderr, "tarpack verify failed: %v\n", err)
			os.Exit(1)
		}
		if *arch != "" {
			fmt.Printf("Verified Linux/%s server inventory, ELF and Go metadata, license and checksums: %s\n", *arch, *verifyPath)
		} else {
			fmt.Printf("Verified %s\n", *verifyPath)
		}
		return
	}

	if *srcDir == "" || *outPath == "" {
		fmt.Fprintln(os.Stderr, "Usage:")
		fmt.Fprintln(os.Stderr, "  tarpack -src <dir> -out <archive.tar.gz> [-root <prefix>] [-exec cloudyd,cloudyd-ctl,manage-server.sh]")
		fmt.Fprintln(os.Stderr, "  tarpack -verify <archive.tar.gz> [-exec cloudyd,cloudyd-ctl,manage-server.sh]")
		fmt.Fprintln(os.Stderr, "  tarpack -verify <archive.tar.gz> -arch amd64|arm64 (from the repository root)")
		fmt.Fprintln(os.Stderr, "  tarpack -server-license <new-file>")
		os.Exit(2)
	}

	if err := packDir(*srcDir, *outPath, *rootName, execSet); err != nil {
		fmt.Fprintf(os.Stderr, "tarpack pack failed: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("Packed %s\n", *outPath)
}
