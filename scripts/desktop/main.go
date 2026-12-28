// Command desktop assembles or verifies local cross-builds produced by
// build-candidates.ps1. It never runs the packaged app or an installer.
package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"debug/elf"
	_ "embed"
	"encoding/json"
	"flag"
	"fmt"
	"image/png"
	"io"
	"io/fs"
	"log"
	"maps"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

type appConfig struct {
	Name, Slug, Version, Identifier string
	MacOS                           struct{ MinimumSystemVersion string }
	FileAssociations                []struct {
		Ext                  []string
		Name, MIMEType, Role string
	}
}

func must(err error) {
	if err != nil {
		log.Fatal(err)
	}
}

func check(ok bool, msg string, args ...any) {
	if !ok {
		log.Fatalf(msg, args...)
	}
}

func read(path string) []byte {
	data, err := os.ReadFile(path)
	must(err)
	return data
}

func digest(r io.Reader) string {
	h := sha256.New()
	_, err := io.Copy(h, r)
	must(err)
	return fmt.Sprintf("%x", h.Sum(nil))
}

func fileDigest(path string) string {
	f, err := os.Open(path)
	must(err)
	defer f.Close()
	return digest(f)
}

const sums = "SHA256SUMS.txt"

//go:embed install.sh.tmpl
var installerTemplate string

func (c appConfig) installer(arch, sum string) []byte {
	safe := regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._+-]*$`)
	check(safe.MatchString(c.Slug) && safe.MatchString(c.Version), "invalid installer metadata")
	return []byte(strings.NewReplacer("@SLUG@", c.Slug, "@VERSION@", c.Version,
		"@ARCH@", arch, "@SHA256@", sum).Replace(strings.ReplaceAll(installerTemplate, "\r\n", "\n")))
}

func main() {
	log.SetFlags(0)
	batch := flag.String("batch", "", "candidate batch")
	target := flag.String("target", "", "linux-amd64, linux-arm64, darwin-amd64 or darwin-arm64")
	verify := flag.Bool("verify", false, "verify an existing candidate without modifying it")
	flag.Parse()
	check(regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,63}$`).MatchString(*batch), "invalid batch")
	check(regexp.MustCompile(`^(linux|darwin)-(amd64|arm64)$`).MatchString(*target), "invalid target")
	system, arch, _ := strings.Cut(*target, "-")
	if system == "darwin" {
		system = "macos"
	}
	var c appConfig
	must(json.Unmarshal(read("mygo.json"), &c))
	for _, value := range []string{c.Name, c.Slug, c.Version} {
		check(filepath.IsLocal(value) && filepath.Base(value) == value && value != ".", "invalid config name")
	}
	temp := filepath.Join("build", "temp", *batch, "platform")
	raw := filepath.Join(temp, "raw", *target)
	dest := filepath.Join("build", "desktop", system, *batch, *target)
	dir := dest
	if !*verify {
		_, err := os.Lstat(dest)
		check(os.IsNotExist(err), "destination already exists or is inaccessible: %s", dest)
		dir, err = os.MkdirTemp(temp, "candidate-"+*target+"-")
		must(err)
		must(regularTree(raw))
		must(os.CopyFS(dir, os.DirFS(raw)))
	}
	must(regularTree(dir))
	res := map[string]string{}
	for line := range strings.Lines(string(read("scripts/signedupdate/resources.txt"))) {
		name := strings.TrimSpace(line)
		if name == "" {
			continue
		}
		check(validName(name) && res[name] == "", "invalid or duplicate resource: %s", name)
		res[name] = fileDigest(filepath.Join("resources", name))
	}
	stem := c.Slug + "-" + c.Version + "-" + *target
	// Count loose files too: a stale installer or resource outside the
	// allowlisted archives must not be copied into the candidate folder.
	expected := len(res) + 5 // bundle executable, plist, PkgInfo, icns and ZIP
	if system == "linux" {
		expected = len(res) + 6 // program, desktop, icon, installer, tar and deb
		archive := stem + ".tar.gz"
		deb := c.Slug + "_" + c.Version + "_" + arch + ".deb"
		if !*verify {
			in, err := os.Open(filepath.Join(raw, archive))
			must(err)
			out, err := os.Create(filepath.Join(dir, archive))
			must(err)
			must(normalizeTar(in, out, c.Slug))
			must(out.Close())
			must(in.Close())
			normalizeDeb(filepath.Join(raw, deb), filepath.Join(dir, deb), "opt/"+c.Slug+"/"+c.Slug)
			must(os.WriteFile(filepath.Join(dir, "install.sh"), c.installer(arch, fileDigest(filepath.Join(dir, archive))), 0755))
		}
		c.verifyLinux(dir, arch, archive, deb, res)
	} else {
		app := c.Name + ".app"
		exe := app + "/Contents/MacOS/" + c.Name
		if !*verify {
			bundleZip(dir, app, stem+".zip", exe)
		}
		c.verifyMac(dir, arch, stem+".zip", exe, res)
	}
	var manifest strings.Builder
	count := 0
	must(filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		if rel == sums {
			check(*verify, "candidate contains a pre-existing manifest")
		} else {
			count++
			check(d.Type().IsRegular(), "unexpected special file %s", rel)
			fmt.Fprintf(&manifest, "%s  %s\n", fileDigest(path), filepath.ToSlash(rel))
		}
		return nil
	}))
	check(count == expected, "unexpected candidate files: found %d, want %d", count, expected)
	fmt.Print(manifest.String())
	if *verify {
		check(string(read(filepath.Join(dir, sums))) == manifest.String(), "checksum manifest differs")
	} else {
		must(os.WriteFile(filepath.Join(dir, sums), []byte(manifest.String()), 0644))
		must(os.MkdirAll(filepath.Dir(dest), 0755))
		must(os.Rename(dir, dest))
	}
	fmt.Printf("Verified package contents: %s (target OS not executed)\n", dest)
}

func regularTree(dir string) error {
	return filepath.WalkDir(dir, func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() && !d.Type().IsRegular() {
			return fmt.Errorf("unexpected special file %s", name)
		}
		return nil
	})
}

func requireDirs(want map[string]string) {
	for file := range want {
		for dir := path.Dir(file); dir != "."; dir = path.Dir(dir) {
			want[dir] = ""
		}
	}
}

// Verify the archive itself, independently from the loose executable. Match
// each member to its unpacked counterpart, allowing no extra files or links.
func member(name string, mode fs.FileMode, src io.Reader, exe string, want map[string]string) {
	must(verifyMember(name, mode, src, exe, want))
	fmt.Printf("%04o  %s\n", mode.Perm(), name)
}

func verifyMember(name string, mode fs.FileMode, src io.Reader, exe string, want map[string]string) error {
	name = strings.TrimPrefix(name, "./")
	if mode.IsDir() {
		name = strings.TrimSuffix(name, "/")
		hash, ok := want[name]
		if !validName(name) || !ok || hash != "" || mode != fs.ModeDir|0755 {
			return fmt.Errorf("unexpected directory or invalid permissions: %s", name)
		}
		if n, err := io.Copy(io.Discard, src); n != 0 || err != nil {
			return fmt.Errorf("unexpected directory payload: %s", name)
		}
		delete(want, name)
		return nil
	}
	if !validName(name) {
		return fmt.Errorf("unexpected member name %q", name)
	}
	perm := fs.FileMode(0644)
	if name == exe {
		perm = 0755
	}
	if !mode.IsRegular() || mode != perm {
		return fmt.Errorf("invalid permissions %s %v", name, mode)
	}
	hash, ok := want[name]
	if !ok || hash == "" {
		return fmt.Errorf("unexpected or duplicate member %s", name)
	}
	if hash == "256" || hash == "512" {
		img, err := png.Decode(src)
		if err != nil || fmt.Sprint(img.Bounds().Dx()) != hash || img.Bounds().Dx() != img.Bounds().Dy() {
			return fmt.Errorf("invalid desktop icon: %s", name)
		}
	} else {
		h := sha256.New()
		if _, err := io.Copy(h, src); err != nil {
			return err
		}
		if fmt.Sprintf("%x", h.Sum(nil)) != hash {
			return fmt.Errorf("payload mismatch: %s", name)
		}
	}
	delete(want, name)
	return nil
}

func inspectTar(src io.Reader, visit func(*tar.Header, io.Reader)) {
	gz, err := gzip.NewReader(src)
	must(err)
	defer gz.Close()
	r := tar.NewReader(gz)
	for {
		h, err := r.Next()
		if err == io.EOF {
			break
		}
		must(err)
		check(h.Typeflag == tar.TypeReg || h.Typeflag == tar.TypeDir, "unexpected tar member %s", h.Name)
		visit(h, r)
	}
	must(finishTar(gz))
}

func (c appConfig) verifyLinux(dir, arch, archive, deb string, res map[string]string) {
	file := func(name string) string { return filepath.Join(dir, name) }
	f, err := elf.Open(file(c.Slug))
	must(err)
	defer f.Close()
	cpu := map[string]elf.Machine{"amd64": elf.EM_X86_64, "arm64": elf.EM_AARCH64}[arch]
	check(f.Class == elf.ELFCLASS64 && f.Data == elf.ELFDATA2LSB && f.Machine == cpu && (f.Type == elf.ET_EXEC || f.Type == elf.ET_DYN), "wrong ELF architecture")
	loader := map[string]string{"amd64": "/lib64/ld-linux-x86-64.so.2", "arm64": "/lib/ld-linux-aarch64.so.1"}[arch]
	found := false
	for _, prog := range f.Progs {
		if prog.Type != elf.PT_INTERP {
			continue
		}
		b, err := io.ReadAll(io.LimitReader(prog.Open(), 256))
		must(err)
		check(!found && string(b) == loader+"\x00", "wrong ELF interpreter: %q", b)
		found = true
	}
	check(found, "missing ELF interpreter")
	fmt.Printf("Linux %s %s %s\n", f.Class, f.Machine, f.Type)
	entry := c.Slug + ".desktop"
	desktop := string(read(file(entry)))
	check(strings.HasPrefix(desktop, "[Desktop Entry]\n") && !strings.Contains(desktop, "\n["), "unexpected desktop group")
	for _, line := range []string{"Type=Application", "Name=" + c.Name, "Exec=" + c.Slug + " %U", "Icon=" + c.Slug, "MimeType=audio/wav;audio/flac;", "Terminal=false"} {
		key, _, _ := strings.Cut(line, "=")
		check(slices.Contains(strings.Split(desktop, "\n"), line) && strings.Count(desktop, "\n"+key+"=") == 1, "missing or duplicate desktop line: %s", line)
	}
	check(bytes.Equal(read(file("install.sh")), c.installer(arch, fileDigest(file(archive)))), "installer does not match this archive")
	want := maps.Clone(res)
	want[c.Slug] = fileDigest(file(c.Slug))
	want[entry] = digest(strings.NewReader(desktop))
	want[c.Slug+".png"] = res["icon.png"]
	for path, hash := range want {
		check(fileDigest(file(path)) == hash, "resource mismatch: %s", path)
	}
	debWant := map[string]string{}
	prefix := "opt/" + c.Slug + "/"
	for path, hash := range want {
		if path != entry && path != c.Slug+".png" {
			debWant[prefix+path] = hash
		}
	}
	debWant["usr/share/applications/"+entry] = digest(strings.NewReader(strings.Replace(desktop, "Exec=", "Exec=/"+prefix, 1)))
	for _, px := range []string{"256", "512"} {
		debWant["usr/share/icons/hicolor/"+px+"x"+px+"/apps/"+c.Slug+".png"] = px
	}
	tgz, err := os.Open(file(archive))
	must(err)
	defer tgz.Close()
	requireDirs(want)
	requireDirs(debWant)
	inspectTar(tgz, func(h *tar.Header, r io.Reader) { member(h.Name, h.FileInfo().Mode(), r, c.Slug, want) })
	check(len(want) == 0, "missing archive files: %v", want)
	debMembers(read(file(deb)), func(name string, _ []byte, data []byte) {
		switch name {
		case "debian-binary":
			check(string(data) == "2.0\n", "invalid Debian format")
		case "control.tar.gz":
			control := ""
			seen := map[string]bool{}
			inspectTar(bytes.NewReader(data), func(h *tar.Header, r io.Reader) {
				check((h.Name == "./control" || h.Name == "./md5sums") && !seen[h.Name] && h.Typeflag == tar.TypeReg && h.Mode == 0644, "unexpected Debian control member %s", h.Name)
				seen[h.Name] = true
				if h.Name == "./control" {
					b, err := io.ReadAll(r)
					must(err)
					control = string(b)
				}
			})
			check(len(seen) == 2, "missing Debian control member")
			for _, line := range []string{"Package: " + c.Slug, "Architecture: " + arch, "Version: " + c.Version, "Depends: libgtk-3-0 | libgtk-3-0t64"} {
				key, _, _ := strings.Cut(line, ":")
				check(slices.Contains(strings.Split(control, "\n"), line) && strings.Count("\n"+control, "\n"+key+":") == 1, "wrong Debian metadata: %s", line)
			}
			fmt.Print(control)
		case "data.tar.gz":
			inspectTar(bytes.NewReader(data), func(h *tar.Header, r io.Reader) { member(h.Name, h.FileInfo().Mode(), r, prefix+c.Slug, debWant) })
			check(len(debWant) == 0, "missing deb files: %v", debWant)
		}
	})
}
