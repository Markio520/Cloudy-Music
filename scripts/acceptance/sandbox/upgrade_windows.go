package main

import (
	"debug/buildinfo"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	previousFolder = "Previous"
	revisionFile   = `Evidence\revision.txt`
)

type release struct {
	files     manifest
	version   [4]uint16
	revision  string
	committed time.Time
}

func (r release) displayVersion() string {
	v := r.version
	text := fmt.Sprintf("%d.%d.%d", v[0], v[1], v[2])
	if v[3] != 0 {
		text += fmt.Sprintf(".%d", v[3])
	}
	return text
}

// Read version resources and Go build metadata, without loading or executing
// either player. RCs can legitimately share a product version.
func inspectRelease(root, tree string, files manifest) release {
	checkTree(tree, files)
	exe := filepath.Join(tree, player)
	var zero windows.Handle
	size, err := windows.GetFileVersionInfoSize(exe, &zero)
	must(err)
	require(size > 0 && size <= 1<<20, "invalid player version resource")
	data := make([]byte, size)
	must(windows.GetFileVersionInfo(exe, 0, size, unsafe.Pointer(&data[0])))
	var info *windows.VS_FIXEDFILEINFO
	var length uint32
	must(windows.VerQueryValue(unsafe.Pointer(&data[0]), `\`, unsafe.Pointer(&info), &length))
	require(info != nil && uintptr(length) >= unsafe.Sizeof(*info) && info.Signature == 0xfeef04bd, "missing player version")
	v := [4]uint16{uint16(info.FileVersionMS >> 16), uint16(info.FileVersionMS), uint16(info.FileVersionLS >> 16), uint16(info.FileVersionLS)}
	require(v != [4]uint16{}, "empty player version")
	bi, err := buildinfo.ReadFile(exe)
	must(err)
	tags := map[string]string{}
	for _, tag := range bi.Settings {
		tags[tag.Key] = tag.Value
	}
	require(bi.Main.Path == "github.com/Markio520/Cloudy-Music" && tags["GOOS"] == "windows" && tags["GOARCH"] == "amd64" && tags["vcs.modified"] == "false", "unexpected player build")
	raw, err := os.ReadFile(filepath.Join(root, revisionFile))
	must(err)
	revision := strings.TrimSpace(string(raw))
	_, err = hex.DecodeString(revision)
	require(err == nil && len(revision) == 40 && tags["vcs.revision"] == revision, "player and revision.txt disagree")
	committed, err := time.Parse(time.RFC3339, tags["vcs.time"])
	must(err)
	return release{files: files, version: v, revision: revision, committed: committed}
}

func validateUpgrade(old, next release) error {
	if old.revision == next.revision || !next.committed.After(old.committed) || slices.Compare(old.version[:], next.version[:]) > 0 {
		return errors.New("expected an earlier, distinct previous build and no product version downgrade")
	}
	for _, key := range []string{setup, portable, `Player\` + player} {
		if old.files[key] == "" || next.files[key] == "" || old.files[key] == next.files[key] {
			return fmt.Errorf("missing or identical upgrade input: %s", key)
		}
	}
	return nil
}

func describePair(log io.Writer, old, next release) {
	must(validateUpgrade(old, next))
	for i, r := range []release{old, next} {
		fmt.Fprintf(log, "%s version=%s revision=%s committed=%s player=%s setup=%s portable=%s\n", []string{"previous", "target"}[i], r.displayVersion(), r.revision, r.committed.Format(time.RFC3339), r.files[`Player\`+player], r.files[setup], r.files[portable])
	}
}

// The vendor uninstaller is the only extra file generated in this fresh
// destination. Reject obsolete payloads and reparse points before launch.
func checkInstalled(root string, files manifest) {
	checkPackageTree(root, files, true)
}

func checkPackageTree(root string, files manifest, installed bool) {
	must(filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.Type()&os.ModeSymlink != 0 {
			return errors.New("unexpected link in installation")
		}
		if d.IsDir() {
			return nil
		}
		name, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		allowed := files[`Player\`+name] != "" || installed && name == "Uninstall.exe"
		if !d.Type().IsRegular() || !allowed {
			return fmt.Errorf("unexpected package file: %s", name)
		}
		return nil
	}))
	checkTree(root, files)
	if !installed {
		return
	}
	uninstaller, err := os.Lstat(filepath.Join(root, "Uninstall.exe"))
	must(err)
	require(uninstaller.Mode().IsRegular(), "missing regular uninstaller")
}

// Reuse the same assertions before and after the asynchronous uninstaller.
// Portable copies are independent of the installation and have no uninstaller.
type retainedState struct {
	serverDir string
	portables map[string]manifest
	markers   []func()
}

func (r retainedState) check() {
	require(absent(r.serverDir), "unexpected server data")
	for _, check := range r.markers {
		check()
	}
	for root, files := range r.portables {
		checkPackageTree(root, files, false)
	}
}

const upgradedMarker = "升级后 用户数据.txt"

func seedUpgradeData(dir string) func() {
	return seedMarkers(dir, map[string]string{upgradedMarker: "Created after verifying the upgraded player"})
}

// Synthetic markers only. No credentials or real library data are copied.
func seedUserData(dir string) func() {
	return seedMarkers(dir, map[string]string{
		"settings.json": `{"volume":0,"motion":"off","testOnly":"sandbox"}`,
		"用户数据 样本.txt":   "Guest-only preservation marker",
	})
}

func seedMarkers(dir string, markers map[string]string) func() {
	info, err := os.Lstat(dir)
	must(err)
	require(info.IsDir(), "expected a synthetic guest data directory")
	for name, text := range markers {
		f, err := os.OpenFile(filepath.Join(dir, name), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		must(err)
		_, err = f.WriteString(text)
		must(errors.Join(err, f.Close()))
	}
	return func() {
		for name, text := range markers {
			checkFile(filepath.Join(dir, name), hashReader(strings.NewReader(text)))
		}
	}
}
