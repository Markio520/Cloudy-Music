// Command desktop assembles or verifies local cross-builds produced by
// build-candidates.ps1. It never runs the packaged app or an installer.
package main

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"debug/elf"
	"debug/macho"
	"encoding/binary"
	"encoding/json"
	"encoding/xml"
	"flag"
	"fmt"
	"image/png"
	"io"
	"io/fs"
	"log"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

type appConfig struct {
	Name, Slug, Version, Identifier string
	MacOS                           struct{ MinimumSystemVersion string }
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
		must(os.CopyFS(dir, os.DirFS(raw)))
	}
	res := map[string]string{}
	for _, name := range strings.Fields(string(read("scripts/signedupdate/resources.txt"))) {
		check(fs.ValidPath(name) && filepath.IsLocal(name), "invalid resource: %s", name)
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
		if rel != sums {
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

// Verify the archive itself, independently from the loose executable. Match
// each member to its unpacked counterpart, allowing no extra files or links.
func member(name string, mode fs.FileMode, src io.Reader, exe string, want map[string]string) {
	name = strings.TrimSuffix(strings.TrimPrefix(name, "./"), "/")
	check(fs.ValidPath(name) && filepath.IsLocal(name), "unexpected member name %q", name)
	if mode.IsDir() {
		check(mode.Perm() == 0755, "invalid directory permissions: %s", name)
		return
	}
	perm := fs.FileMode(0644)
	if name == exe {
		perm = 0755
	}
	check(mode.IsRegular() && mode == perm, "invalid permissions %s %v", name, mode)
	hash, ok := want[name]
	check(ok, "unexpected or duplicate member %s", name)
	if hash == "256" || hash == "512" {
		img, err := png.Decode(src)
		must(err)
		check(fmt.Sprint(img.Bounds().Dx()) == hash && img.Bounds().Dx() == img.Bounds().Dy(), "invalid desktop icon")
	} else {
		check(digest(src) == hash, "payload mismatch: %s", name)
	}
	delete(want, name)
	fmt.Printf("%04o  %s\n", mode.Perm(), name)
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
	_, err = io.Copy(io.Discard, gz)
	must(err)
}

func (c appConfig) verifyLinux(dir, arch, archive, deb string, res map[string]string) {
	file := func(name string) string { return filepath.Join(dir, name) }
	f, err := elf.Open(file(c.Slug))
	must(err)
	defer f.Close()
	cpu := map[string]elf.Machine{"amd64": elf.EM_X86_64, "arm64": elf.EM_AARCH64}[arch]
	check(f.Class == elf.ELFCLASS64 && f.Machine == cpu && (f.Type == elf.ET_EXEC || f.Type == elf.ET_DYN), "wrong ELF architecture")
	fmt.Printf("Linux %s %s %s\n", f.Class, f.Machine, f.Type)
	entry := c.Slug + ".desktop"
	desktop := string(read(file(entry)))
	for _, line := range []string{"Name=" + c.Name, "Exec=" + c.Slug + " %U", "Icon=" + c.Slug, "MimeType=audio/wav;audio/flac;", "Terminal=false"} {
		check(slices.Contains(strings.Split(desktop, "\n"), line), "missing desktop line: %s", line)
	}
	sh := string(read(file("install.sh")))
	check(strings.HasPrefix(sh, "#!/bin/sh\n") && strings.Contains(sh, "releases=''\n"), "not an offline installer")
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
	inspectTar(tgz, func(h *tar.Header, r io.Reader) { member(h.Name, h.FileInfo().Mode(), r, c.Slug, want) })
	check(len(want) == 0, "missing archive files: %v", want)
	debMembers(read(file(deb)), func(name string, _ []byte, data []byte) {
		switch name {
		case "debian-binary":
			check(string(data) == "2.0\n", "invalid Debian format")
		case "control.tar.gz":
			control := ""
			inspectTar(bytes.NewReader(data), func(h *tar.Header, r io.Reader) {
				check(h.Name == "./control" || h.Name == "./md5sums", "unexpected Debian control member %s", h.Name)
				if h.Name == "./control" {
					b, err := io.ReadAll(r)
					must(err)
					control = string(b)
				}
			})
			for _, line := range []string{"Package: " + c.Slug, "Architecture: " + arch, "Version: " + c.Version} {
				check(slices.Contains(strings.Split(control, "\n"), line), "wrong Debian metadata: %s", line)
			}
			fmt.Print(control)
		case "data.tar.gz":
			inspectTar(bytes.NewReader(data), func(h *tar.Header, r io.Reader) { member(h.Name, h.FileInfo().Mode(), r, prefix+c.Slug, debWant) })
			check(len(debWant) == 0, "missing deb files: %v", debWant)
		}
	})
}

func (c appConfig) verifyMac(dir, arch, archive, exe string, res map[string]string) {
	file := func(name string) string { return filepath.Join(dir, name) }
	f, err := macho.Open(file(exe))
	must(err)
	defer f.Close()
	cpu := map[string]macho.Cpu{"amd64": macho.CpuAmd64, "arm64": macho.CpuArm64}[arch]
	check(f.Magic == macho.Magic64 && f.Cpu == cpu && f.Type == macho.TypeExec, "wrong Mach-O architecture")
	status := "unsigned (no LC_CODE_SIGNATURE)"
	for _, load := range f.Loads {
		raw := load.Raw()
		if len(raw) < 16 || f.ByteOrder.Uint32(raw) != 0x1d { // LC_CODE_SIGNATURE
			continue
		}
		off, size := f.ByteOrder.Uint32(raw[8:]), f.ByteOrder.Uint32(raw[12:])
		check(size >= 36 && size <= 16<<20, "unexpected embedded signature size")
		bin, err := os.Open(file(exe))
		must(err)
		blob := make([]byte, size)
		_, err = bin.ReadAt(blob, int64(off))
		must(bin.Close())
		must(err)
		check(linkerAdHoc(blob), "unexpected signing metadata; only unsigned or linker ad hoc candidates allowed")
		status = "ad hoc (Go linker, no identity)"
	}
	fmt.Printf("Mach-O %s %s, %s; metadata only, no Developer ID signing or notarization\n", f.Cpu, f.Type, status)
	base := c.Name + ".app/Contents/"
	plist := read(file(base + "Info.plist"))
	d := xml.NewDecoder(bytes.NewReader(plist))
	values := map[string]string{}
	key := ""
	for {
		t, err := d.Token()
		if err == io.EOF {
			break
		}
		must(err)
		if start, ok := t.(xml.StartElement); ok && (start.Name.Local == "key" || start.Name.Local == "string") {
			var text string
			must(d.DecodeElement(&text, &start))
			if start.Name.Local == "key" {
				key = text
			} else {
				values[key] = text
				key = ""
			}
		}
	}
	for k, v := range map[string]string{"CFBundleName": c.Name, "CFBundleExecutable": c.Name, "CFBundleIdentifier": c.Identifier,
		"CFBundleVersion": c.Version, "CFBundleShortVersionString": c.Version, "CFBundleIconFile": "AppIcon.icns", "LSMinimumSystemVersion": c.MacOS.MinimumSystemVersion} {
		check(values[k] == v, "invalid %s: %s", k, values[k])
	}
	fmt.Printf("Identifier %s, version %s, minimum macOS %s\n", c.Identifier, c.Version, c.MacOS.MinimumSystemVersion)
	icon := read(file(base + "Resources/AppIcon.icns"))
	check(len(icon) > 8 && string(icon[:4]) == "icns" && int(binary.BigEndian.Uint32(icon[4:])) == len(icon), "invalid icns")
	sizes := map[string]int{"ic11": 32, "ic12": 64, "ic07": 128, "ic13": 256, "ic08": 256, "ic14": 512, "ic09": 512, "ic10": 1024}
	for b := icon[8:]; len(b) > 0; {
		check(len(b) >= 8, "truncated icns chunk")
		id, n := string(b[:4]), int(binary.BigEndian.Uint32(b[4:]))
		check(n > 8 && n <= len(b), "invalid icns length")
		cfg, err := png.DecodeConfig(bytes.NewReader(b[8:n]))
		must(err)
		check(cfg.Width == sizes[id] && cfg.Height == sizes[id], "wrong icon size %s", id)
		delete(sizes, id)
		b = b[n:]
	}
	check(len(sizes) == 0, "incomplete icon: %v", sizes)
	want := map[string]string{exe: fileDigest(file(exe))}
	for _, name := range []string{"Info.plist", "PkgInfo", "Resources/AppIcon.icns"} {
		want[base+name] = fileDigest(file(base + name))
	}
	for path, hash := range res {
		name := base + "Resources/" + path
		check(fileDigest(file(name)) == hash, "resource mismatch: %s", name)
		want[name] = hash
	}
	z, err := zip.OpenReader(file(archive))
	must(err)
	defer z.Close()
	for _, f := range z.File {
		r, err := f.Open()
		must(err)
		member(f.Name, f.Mode(), r, exe, want)
		must(r.Close())
	}
	check(len(want) == 0, "missing bundle files: %v", want)
}

// Match the single CodeDirectory emitted by cmd/internal/codesign. This is
// a packaging metadata check; the target OS still has to verify the binary.
func linkerAdHoc(blob []byte) bool {
	be := binary.BigEndian
	if len(blob) < 36 || be.Uint32(blob) != 0xfade0cc0 || be.Uint32(blob[8:]) != 1 || be.Uint32(blob[12:]) != 0 {
		return false
	}
	off := be.Uint32(blob[16:])
	if off < 20 || uint64(off)+16 > uint64(len(blob)) {
		return false
	}
	cd := blob[off:]
	return be.Uint32(cd) == 0xfade0c02 && be.Uint32(cd[12:]) == 0x20002
}
