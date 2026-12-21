package main

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"io/fs"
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
		candidates = append(candidates, filepath.Join(localAppData, "SourceTree", "app-3.4.9", "tools", "7z.exe"))
		if matches, err := filepath.Glob(filepath.Join(localAppData, "SourceTree", "app-*", "tools", "7z.exe")); err == nil {
			sort.Sort(sort.Reverse(sort.StringSlice(matches)))
			candidates = append(candidates, matches...)
		}
	}
	candidates = append(candidates, `C:\Users\26237\AppData\Local\SourceTree\app-3.4.9\tools\7z.exe`)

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

func extractZipArchive(zipPath, destDir string) error {
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return fmt.Errorf("open zip %s: %w", zipPath, err)
	}
	defer zr.Close()

	cleanDest := filepath.Clean(destDir)
	for _, f := range zr.File {
		if f.FileInfo().IsDir() {
			continue
		}
		name := filepath.ToSlash(f.Name)
		if strings.HasPrefix(name, "/") || strings.Contains(name, "..") {
			return fmt.Errorf("invalid zip member path %q in %s", f.Name, zipPath)
		}
		target := filepath.Join(cleanDest, filepath.FromSlash(name))
		if !strings.HasPrefix(filepath.Clean(target), cleanDest+string(os.PathSeparator)) {
			return fmt.Errorf("zip path escapes destination %q in %s", f.Name, zipPath)
		}
		if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
			return err
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0644)
		if err != nil {
			rc.Close()
			return err
		}
		n, copyErr := io.Copy(out, rc)
		closeErr := out.Close()
		rcCloseErr := rc.Close()
		if copyErr != nil {
			return copyErr
		}
		if closeErr != nil {
			return closeErr
		}
		if rcCloseErr != nil {
			return rcCloseErr
		}
		if n == 0 {
			return fmt.Errorf("empty zip member %q in %s", f.Name, zipPath)
		}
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
	info, err := os.Stat(manifestPath)
	if err != nil {
		return fmt.Errorf("stat server manifest %s: %w", manifestPath, err)
	}
	if info.Size() == 0 || info.Size() > 4096 {
		return fmt.Errorf("invalid server manifest size for %s: %d", manifestPath, info.Size())
	}
	raw, err := os.ReadFile(manifestPath)
	if err != nil {
		return fmt.Errorf("read server manifest %s: %w", manifestPath, err)
	}
	text := string(raw)
	if strings.HasSuffix(text, "\r\n") {
		text = strings.TrimSuffix(text, "\r\n")
	} else {
		text = strings.TrimSuffix(text, "\n")
	}
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")

	remaining := map[string]bool{}
	for _, f := range serverPayloadFiles {
		if f != "SHA256SUMS.txt" {
			remaining[f] = true
		}
	}

	for _, line := range lines {
		m := sha256LinePattern.FindStringSubmatch(line)
		if m == nil {
			return fmt.Errorf("malformed line in %s: %q", manifestPath, line)
		}
		wantHash := strings.ToLower(m[1])
		name := m[2]
		if !remaining[name] {
			return fmt.Errorf("unexpected or duplicate entry %q in %s", name, manifestPath)
		}
		delete(remaining, name)
		key := name
		if prefix != "" {
			key = prefix + "/" + name
		}
		gotHash, ok := actualHashes[key]
		if !ok {
			return fmt.Errorf("missing file %q referenced by %s", name, manifestPath)
		}
		if !strings.EqualFold(gotHash, wantHash) {
			return fmt.Errorf("server manifest digest mismatch for %s in %s: manifest=%s actual=%s", name, manifestPath, wantHash, gotHash)
		}
	}
	if len(remaining) > 0 {
		var missing []string
		for k := range remaining {
			missing = append(missing, k)
		}
		sort.Strings(missing)
		return fmt.Errorf("server manifest %s missing entries: %s", manifestPath, strings.Join(missing, ", "))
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

	// Create an isolated temporary workspace for extracting ZIPs and NSIS installer.
	tmpDir, err := os.MkdirTemp("", "cloudy-payload-verify-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmpDir)

	// 4. Verify Portable/Cloudy-Music-Portable.zip.
	portableZip := filepath.Join(absRoot, "Portable", "Cloudy-Music-Portable.zip")
	if _, err := sha256File(portableZip); err != nil {
		return fmt.Errorf("check Portable/Cloudy-Music-Portable.zip: %w", err)
	}
	portableExtract := filepath.Join(tmpDir, "portable")
	if err := extractZipArchive(portableZip, portableExtract); err != nil {
		return fmt.Errorf("extract Portable/Cloudy-Music-Portable.zip: %w", err)
	}
	portableHashes, err := collectFiles(portableExtract)
	if err != nil {
		return fmt.Errorf("inspect extracted portable zip: %w", err)
	}
	if err := verifyExactInventory("Portable/Cloudy-Music-Portable.zip", playerRequired, portableHashes); err != nil {
		return err
	}
	for _, rel := range playerRequired {
		if !strings.EqualFold(portableHashes[rel], playerHashes[rel]) {
			return fmt.Errorf("portable zip payload hash mismatch for %s", rel)
		}
	}

	// 5. Verify Server/Cloudy-Server-Windows.zip.
	serverZip := filepath.Join(absRoot, "Server", "Cloudy-Server-Windows.zip")
	serverZipExtract := filepath.Join(tmpDir, "server-zip")
	if err := extractZipArchive(serverZip, serverZipExtract); err != nil {
		return fmt.Errorf("extract Server/Cloudy-Server-Windows.zip: %w", err)
	}
	serverZipHashes, err := collectFiles(serverZipExtract)
	if err != nil {
		return fmt.Errorf("inspect extracted server zip: %w", err)
	}
	if err := verifyExactInventory("Server/Cloudy-Server-Windows.zip", serverPayloadFiles, serverZipHashes); err != nil {
		return err
	}
	for _, f := range serverPayloadFiles {
		if !strings.EqualFold(serverZipHashes[f], playerHashes["Server/"+f]) {
			return fmt.Errorf("server zip payload hash mismatch for %s", f)
		}
	}

	// 6. Extract and verify Installer/Cloudy-Music-Setup.exe.
	installerPath := filepath.Join(absRoot, "Installer", "Cloudy-Music-Setup.exe")
	if _, err := sha256File(installerPath); err != nil {
		return fmt.Errorf("check Installer/Cloudy-Music-Setup.exe: %w", err)
	}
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
	var unexpected []string
	for rel := range installerHashes {
		if reqSet[rel] || nsisAllowedExtras[rel] || strings.HasPrefix(rel, "$PLUGINSDIR/") {
			continue
		}
		unexpected = append(unexpected, rel)
	}
	if len(unexpected) > 0 {
		sort.Strings(unexpected)
		return fmt.Errorf("installer contains unexpected files: %s", strings.Join(unexpected, ", "))
	}

	// 7. If top-level SHA256SUMS.txt exists, verify every listed entry matches disk.
	rootManifest := filepath.Join(absRoot, "SHA256SUMS.txt")
	if _, err := os.Stat(rootManifest); err == nil {
		if err := verifyRootManifest(absRoot, rootManifest); err != nil {
			return err
		}
	}
	return nil
}

func verifyRootManifest(absRoot, manifestPath string) error {
	raw, err := os.ReadFile(manifestPath)
	if err != nil {
		return err
	}
	text := strings.TrimSpace(string(raw))
	if text == "" {
		return fmt.Errorf("empty root manifest %s", manifestPath)
	}
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	for _, line := range lines {
		m := sha256LinePattern.FindStringSubmatch(line)
		if m == nil {
			return fmt.Errorf("malformed line in root SHA256SUMS.txt: %q", line)
		}
		wantHash := strings.ToLower(m[1])
		rel := filepath.ToSlash(m[2])
		full := filepath.Join(absRoot, filepath.FromSlash(rel))
		gotHash, err := sha256File(full)
		if err != nil {
			return fmt.Errorf("root SHA256SUMS.txt entry %s: %w", rel, err)
		}
		if !strings.EqualFold(gotHash, wantHash) {
			return fmt.Errorf("root SHA256SUMS.txt digest mismatch for %s", rel)
		}
	}
	return nil
}
