package main

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

var (
	serverPayloadFiles = []string{
		"Cloudy Server.exe",
		"cloudyd.exe",
		"cloudyd-ctl.exe",
		"LICENSE",
		"README.txt",
		"SHA256SUMS.txt",
	}

	playerResourceFiles = []string{
		"fonts/LXGWWenKai-Medium.ttf",
		"fonts/LXGWWenKai-Regular.ttf",
		"fonts/OFL.txt",
		"icon.png",
		"licenses/LICENSE",
		"licenses/beat.txt",
		"licenses/credits.md",
		"licenses/flacframe.txt",
		"licenses/lx-runtime.txt",
	}

	nsisAllowedExtras = map[string]bool{
		"$PLUGINSDIR/modern-wizard.bmp": true,
		"$PLUGINSDIR/nsDialogs.dll":     true,
		"$PLUGINSDIR/nsExec.dll":        true,
		"$PLUGINSDIR/System.dll":        true,
	}

	// Newer 7-Zip versions extract the NSIS-generated uninstaller stub as
	// Uninstall.exe; allow it when present without requiring older extractors
	// to emit it.
	nsisOptionalExtras = map[string]bool{
		"Uninstall.exe": true,
	}

	sha256LinePattern = regexp.MustCompile(`^([0-9a-fA-F]{64})  ([ -~]+)$`)
)

type payloadVerifyOptions struct {
	SevenZip         string
	ExtractInstaller func(installerPath, destDir string) error
}

func requiredPlayerFiles() []string {
	out := make([]string, 0, 1+len(playerResourceFiles)+len(serverPayloadFiles))
	out = append(out, "Cloudy Music.exe")
	out = append(out, playerResourceFiles...)
	for _, f := range serverPayloadFiles {
		out = append(out, "Server/"+f)
	}
	return out
}

func findSevenZip(explicit string) (string, error) {
	if strings.TrimSpace(explicit) != "" {
		info, err := os.Stat(explicit)
		if err != nil || info.IsDir() {
			return "", fmt.Errorf("specified 7z executable not found: %s", explicit)
		}
		return explicit, nil
	}
	for _, name := range []string{"7z.exe", "7z"} {
		if p, err := exec.LookPath(name); err == nil {
			return p, nil
		}
	}
	candidates := []string{}
	if pf := os.Getenv("ProgramFiles"); pf != "" {
		candidates = append(candidates, filepath.Join(pf, "7-Zip", "7z.exe"))
	}
	if pf86 := os.Getenv("ProgramFiles(x86)"); pf86 != "" {
		candidates = append(candidates, filepath.Join(pf86, "7-Zip", "7z.exe"))
	}
	candidates = append(candidates,
		`C:\Program Files\7-Zip\7z.exe`,
		`C:\Program Files (x86)\7-Zip\7z.exe`,
	)
	if localAppData := os.Getenv("LOCALAPPDATA"); localAppData != "" {
		if matches, err := filepath.Glob(filepath.Join(localAppData, "SourceTree", "app-*", "tools", "7z.exe")); err == nil {
			sort.Sort(sort.Reverse(sort.StringSlice(matches)))
			candidates = append(candidates, matches...)
		}
	}

	seen := map[string]bool{}
	for _, c := range candidates {
		if c == "" {
			continue
		}
		clean := filepath.Clean(c)
		if seen[clean] {
			continue
		}
		seen[clean] = true
		if info, err := os.Stat(clean); err == nil && !info.IsDir() {
			return clean, nil
		}
	}
	return "", fmt.Errorf("7z.exe not found in PATH or standard locations; pass -sevenzip <path>")
}

func extractWithSevenZip(sevenZip, archivePath, destDir string) error {
	cmd := exec.Command(sevenZip, "x", archivePath, "-o"+destDir, "-y")
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("7z extract %s failed: %w: %s", archivePath, err, strings.TrimSpace(string(out)))
	}
	return nil
}

func sha256File(path string) (string, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", fmt.Errorf("not a regular file: %s", path)
	}
	if info.Size() == 0 {
		return "", fmt.Errorf("empty file: %s", path)
	}
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func collectFiles(root string) (map[string]string, error) {
	result := map[string]string{}
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		if !d.Type().IsRegular() {
			return fmt.Errorf("non-regular file in %s: %s", root, p)
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		hash, err := sha256File(p)
		if err != nil {
			return err
		}
		result[rel] = hash
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

// Read the original ZIP entries, before a filesystem could collapse duplicate
// names, case variations, backslashes or other aliases. Only exact names from
// the already verified loose payload are allowed.
func verifyPayloadZip(zipPath, label string, expected map[string]string) error {
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return fmt.Errorf("open zip %s: %w", zipPath, err)
	}
	defer zr.Close()

	remaining := maps.Clone(expected)
	for _, f := range zr.File {
		want, ok := remaining[f.Name]
		if !ok {
			return fmt.Errorf("%s unexpected or duplicate member %q", label, f.Name)
		}
		delete(remaining, f.Name)
		// Check both UNIX type and Windows directory/device/reparse attributes,
		// regardless of the creator OS declared by the ZIP header.
		kind := (f.ExternalAttrs >> 16) & 0xf000
		if !f.Mode().IsRegular() || (kind != 0 && kind != 0x8000) || f.ExternalAttrs&0x450 != 0 || f.UncompressedSize64 == 0 {
			return fmt.Errorf("%s invalid member type or empty file: %q", label, f.Name)
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		h := sha256.New()
		_, copyErr := io.Copy(h, rc)
		closeErr := rc.Close()
		if copyErr != nil {
			return fmt.Errorf("%s read %s: %w", label, f.Name, copyErr)
		}
		if closeErr != nil {
			return closeErr
		}
		if !strings.EqualFold(hex.EncodeToString(h.Sum(nil)), want) {
			return fmt.Errorf("%s payload hash mismatch for %s", label, f.Name)
		}
	}
	if len(remaining) != 0 {
		return fmt.Errorf("%s missing %d required members", label, len(remaining))
	}
	return nil
}

func verifyExactInventory(label string, required []string, actual map[string]string) error {
	reqSet := make(map[string]bool, len(required))
	for _, r := range required {
		reqSet[r] = true
		if _, ok := actual[r]; !ok {
			return fmt.Errorf("%s missing required file: %s", label, r)
		}
	}
	var extras []string
	for k := range actual {
		if !reqSet[k] {
			extras = append(extras, k)
		}
	}
	if len(extras) > 0 {
		sort.Strings(extras)
		return fmt.Errorf("%s contains unexpected files: %s", label, strings.Join(extras, ", "))
	}
	return nil
}

func verifyServerSumsFile(manifestPath string, actualHashes map[string]string, prefix string) error {
	expected := map[string]string{}
	for _, f := range serverPayloadFiles {
		if f != "SHA256SUMS.txt" {
			key := f
			if prefix != "" {
				key = prefix + "/" + f
			}
			expected[f] = actualHashes[key]
		}
	}
	return verifyManifest(manifestPath, "server", expected)
}

// Match each line to a known file, never use a path supplied by the manifest
// to read the filesystem. Only the root list uses Windows path separators.
func verifyManifest(manifestPath, label string, expected map[string]string) error {
	info, err := os.Lstat(manifestPath)
	if err != nil {
		return fmt.Errorf("stat %s manifest %s: %w", label, manifestPath, err)
	}
	if !info.Mode().IsRegular() || info.Size() == 0 || info.Size() > 4096 {
		return fmt.Errorf("invalid %s manifest type or size for %s", label, manifestPath)
	}
	raw, err := os.ReadFile(manifestPath)
	if err != nil {
		return err
	}
	text := strings.TrimSuffix(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n")
	remaining := maps.Clone(expected)
	for _, line := range strings.Split(text, "\n") {
		m := sha256LinePattern.FindStringSubmatch(line)
		if m == nil {
			return fmt.Errorf("malformed line in %s: %q", manifestPath, line)
		}
		name := m[2]
		if label == "root" {
			name = strings.ReplaceAll(name, "\\", "/")
		}
		gotHash, ok := remaining[name]
		if !ok {
			return fmt.Errorf("unexpected or duplicate entry %q in %s", name, manifestPath)
		}
		delete(remaining, name)
		if !strings.EqualFold(gotHash, m[1]) {
			return fmt.Errorf("%s manifest digest mismatch for %s in %s", label, name, manifestPath)
		}
	}
	if len(remaining) > 0 {
		return fmt.Errorf("%s manifest %s missing %d entries", label, manifestPath, len(remaining))
	}
	return nil
}

func verifyCandidatePayload(root string, opts payloadVerifyOptions) error {
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return err
	}
	playerRequired := requiredPlayerFiles()

	// 1. Verify Player/ directory inventory & hashes (all 16 required files).
	playerDir := filepath.Join(absRoot, "Player")
	playerHashes, err := collectFiles(playerDir)
	if err != nil {
		return fmt.Errorf("inspect Player/: %w", err)
	}
	if err := verifyExactInventory("Player/", playerRequired, playerHashes); err != nil {
		return err
	}

	// 2. Verify Server/ directory inventory & hashes match Player/Server/.
	serverDir := filepath.Join(absRoot, "Server")
	serverHashes, err := collectFiles(serverDir)
	if err != nil {
		return fmt.Errorf("inspect Server/: %w", err)
	}
	serverRequired := append(append([]string{}, serverPayloadFiles...), "Cloudy-Server.exe", "Cloudy-Server-Windows.zip")
	if err := verifyExactInventory("Server/", serverRequired, serverHashes); err != nil {
		return err
	}
	for _, f := range serverPayloadFiles {
		if !strings.EqualFold(serverHashes[f], playerHashes["Server/"+f]) {
			return fmt.Errorf("Server/%s hash mismatch against Player/Server/%s", f, f)
		}
	}
	if !strings.EqualFold(serverHashes["Cloudy-Server.exe"], serverHashes["Cloudy Server.exe"]) {
		return fmt.Errorf("Server/Cloudy-Server.exe hash mismatch against Server/Cloudy Server.exe")
	}

	// 3. Verify both Server/SHA256SUMS.txt manifests against actual file hashes.
	if err := verifyServerSumsFile(filepath.Join(playerDir, "Server", "SHA256SUMS.txt"), playerHashes, "Server"); err != nil {
		return err
	}
	if err := verifyServerSumsFile(filepath.Join(serverDir, "SHA256SUMS.txt"), serverHashes, ""); err != nil {
		return err
	}

	// Require all 26 root entries, including both packages, before extraction.
	rootHashes := map[string]string{}
	for name, hash := range playerHashes {
		rootHashes["Player/"+name] = hash
	}
	for name, hash := range serverHashes {
		rootHashes["Server/"+name] = hash
	}
	for dir, name := range map[string]string{"Portable": "Cloudy-Music-Portable.zip", "Installer": "Cloudy-Music-Setup.exe"} {
		files, err := collectFiles(filepath.Join(absRoot, dir))
		if err != nil {
			return err
		}
		if err := verifyExactInventory(dir, []string{name}, files); err != nil {
			return err
		}
		rootHashes[dir+"/"+name] = files[name]
	}
	if err := verifyManifest(filepath.Join(absRoot, "SHA256SUMS.txt"), "root", rootHashes); err != nil {
		return err
	}

	// 4–5. Verify archive contents directly without writing any ZIP member.
	if err := verifyPayloadZip(filepath.Join(absRoot, "Portable", "Cloudy-Music-Portable.zip"), "portable zip", playerHashes); err != nil {
		return err
	}
	serverZipHashes := map[string]string{}
	for _, f := range serverPayloadFiles {
		serverZipHashes[f] = serverHashes[f]
	}
	if err := verifyPayloadZip(filepath.Join(serverDir, "Cloudy-Server-Windows.zip"), "server zip", serverZipHashes); err != nil {
		return err
	}

	// 6. Extract the NSIS payload using 7-Zip, without executing the installer.
	installerPath := filepath.Join(absRoot, "Installer", "Cloudy-Music-Setup.exe")
	tmpDir, err := os.MkdirTemp("", "cloudy-payload-verify-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmpDir)
	installerExtract := filepath.Join(tmpDir, "installer")
	if err := os.MkdirAll(installerExtract, 0755); err != nil {
		return err
	}
	extractor := opts.ExtractInstaller
	if extractor == nil {
		sevenZip, err := findSevenZip(opts.SevenZip)
		if err != nil {
			return err
		}
		extractor = func(src, dst string) error {
			return extractWithSevenZip(sevenZip, src, dst)
		}
	}
	if err := extractor(installerPath, installerExtract); err != nil {
		return err
	}
	installerHashes, err := collectFiles(installerExtract)
	if err != nil {
		return fmt.Errorf("inspect extracted installer: %w", err)
	}
	reqSet := make(map[string]bool, len(playerRequired))
	for _, rel := range playerRequired {
		reqSet[rel] = true
		got, ok := installerHashes[rel]
		if !ok {
			return fmt.Errorf("installer missing required payload file: %s", rel)
		}
		if !strings.EqualFold(got, playerHashes[rel]) {
			return fmt.Errorf("installer payload hash mismatch for %s", rel)
		}
	}
	for name := range nsisAllowedExtras {
		if _, ok := installerHashes[name]; !ok {
			return fmt.Errorf("installer missing required plugin: %s", name)
		}
	}
	for rel := range installerHashes {
		if !reqSet[rel] && !nsisAllowedExtras[rel] && !nsisOptionalExtras[rel] {
			return fmt.Errorf("installer contains unexpected file: %s", rel)
		}
	}
	return nil
}
