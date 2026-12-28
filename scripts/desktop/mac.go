package main

import (
	"archive/zip"
	"bytes"
	"debug/macho"
	"encoding/binary"
	"encoding/xml"
	"fmt"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

func (c appConfig) verifyMac(dir, arch, archive, exe string, res map[string]string) {
	file := func(name string) string { return filepath.Join(dir, name) }
	bin, err := os.Open(file(exe))
	must(err)
	defer bin.Close()
	f, err := macho.NewFile(bin)
	must(err)
	cpu := map[string]macho.Cpu{"amd64": macho.CpuAmd64, "arm64": macho.CpuArm64}[arch]
	check(f.Magic == macho.Magic64 && f.Cpu == cpu && f.Type == macho.TypeExec, "wrong Mach-O architecture")
	status, err := macBuildMetadata(f, bin, c.MacOS.MinimumSystemVersion)
	must(err)
	fmt.Printf("Mach-O %s %s, %s; metadata only, no Developer ID signing or notarization\n", f.Cpu, f.Type, status)
	base := c.Name + ".app/Contents/"
	must(c.checkMacPlist(read(file(base + "Info.plist"))))
	check(string(read(file(base+"PkgInfo"))) == "APPL????", "invalid PkgInfo")
	fmt.Printf("Identifier %s, version %s, minimum macOS %s (plist and Mach-O), Retina, WAV/FLAC Viewer\n", c.Identifier, c.Version, c.MacOS.MinimumSystemVersion)
	must(checkMacIcon(read(file(base + "Resources/AppIcon.icns"))))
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
	requireDirs(want)
	for _, f := range z.File {
		check(f.CreatorVersion>>8 == 3, "missing Unix ZIP permissions for %s", f.Name)
		r, err := f.Open()
		must(err)
		member(f.Name, f.Mode(), r, exe, want)
		must(r.Close())
	}
	check(len(want) == 0, "missing bundle files: %v", want)
}

// The pinned Go linker emits LC_BUILD_VERSION for macOS. A plist alone
// cannot establish the target platform or the binary's deployment floor.
func macBuildMetadata(f *macho.File, bin io.ReaderAt, minimum string) (string, error) {
	const buildVersion, codeSignature = 0x32, 0x1d
	get := f.ByteOrder.Uint32
	var built, signed bool
	for _, load := range f.Loads {
		raw := load.Raw()
		if len(raw) < 8 || int(get(raw[4:])) != len(raw) {
			return "", fmt.Errorf("invalid Mach-O load command length")
		}
		switch get(raw) {
		case buildVersion:
			if built || len(raw) < 24 || get(raw[8:]) != 1 || uint64(len(raw)) != 24+8*uint64(get(raw[20:])) {
				return "", fmt.Errorf("invalid macOS LC_BUILD_VERSION")
			}
			v := get(raw[12:])
			if v&255 != 0 || fmt.Sprintf("%d.%d", v>>16, (v>>8)&255) != minimum {
				return "", fmt.Errorf("Mach-O deployment target %#x differs from minimum macOS %s", v, minimum)
			}
			built = true
		case codeSignature:
			if signed || len(raw) != 16 {
				return "", fmt.Errorf("invalid LC_CODE_SIGNATURE")
			}
			off, size := get(raw[8:]), get(raw[12:])
			if size < 36 || size > 16<<20 {
				return "", fmt.Errorf("unexpected embedded signature size")
			}
			blob := make([]byte, size)
			if _, err := bin.ReadAt(blob, int64(off)); err != nil {
				return "", err
			}
			if !linkerAdHoc(blob) || binary.BigEndian.Uint32(blob[52:]) != off {
				return "", fmt.Errorf("unexpected signing metadata; only Go linker ad hoc candidates allowed")
			}
			signed = true
		}
	}
	if !built {
		return "", fmt.Errorf("missing macOS LC_BUILD_VERSION")
	}
	if signed {
		return "ad hoc (Go linker, no identity)", nil
	}
	if f.Cpu == macho.CpuArm64 {
		return "", fmt.Errorf("missing arm64 Go linker ad hoc metadata")
	}
	return "unsigned (no LC_CODE_SIGNATURE)", nil
}

// Match the single CodeDirectory emitted by cmd/internal/codesign. This is
// a packaging metadata check; the target OS still has to verify the binary.
func linkerAdHoc(blob []byte) bool {
	be := binary.BigEndian
	const header = 20    // SuperBlob and one index
	const directory = 88 // CodeDirectory v0x20400
	if len(blob) < header+directory || be.Uint32(blob) != 0xfade0cc0 || int(be.Uint32(blob[4:])) != len(blob) ||
		be.Uint32(blob[8:]) != 1 || be.Uint32(blob[12:]) != 0 || be.Uint32(blob[16:]) != header {
		return false
	}
	cd := blob[header:]
	hashes, slots, limit := be.Uint32(cd[16:]), be.Uint32(cd[28:]), be.Uint32(cd[32:])
	return be.Uint32(cd) == 0xfade0c02 && int(be.Uint32(cd[4:])) == len(cd) &&
		be.Uint32(cd[8:]) == 0x20400 && be.Uint32(cd[12:]) == 0x20002 &&
		be.Uint32(cd[20:]) == directory && be.Uint32(cd[24:]) == 0 &&
		hashes > directory && uint64(hashes)+32*uint64(slots) == uint64(len(cd)) && cd[hashes-1] == 0 &&
		limit > 0 && slots == (limit-1)/4096+1 && cd[36] == 32 && cd[37] == 2 && cd[39] == 12
}

// Retain the structure of MyGo's XML plist. Keys in document dictionaries
// must never satisfy missing or duplicate application-level properties.
type plistNode struct {
	XMLName  xml.Name
	Text     string      `xml:",chardata"`
	Children []plistNode `xml:",any"`
}

func (n plistNode) dict() (map[string]plistNode, error) {
	if n.XMLName.Local != "dict" || len(n.Children)%2 != 0 || strings.TrimSpace(n.Text) != "" {
		return nil, fmt.Errorf("invalid plist dictionary")
	}
	values := map[string]plistNode{}
	for i := 0; i < len(n.Children); i += 2 {
		k := n.Children[i]
		if k.XMLName.Local != "key" || k.Text == "" || len(k.Children) > 0 {
			return nil, fmt.Errorf("invalid plist key")
		}
		if _, ok := values[k.Text]; ok {
			return nil, fmt.Errorf("duplicate plist key %s", k.Text)
		}
		values[k.Text] = n.Children[i+1]
	}
	return values, nil
}

func (n plistNode) scalar(kind, value string) bool {
	return n.XMLName.Local == kind && len(n.Children) == 0 && n.Text == value
}
func (n plistNode) stringArray(want []string) bool {
	if n.XMLName.Local != "array" || len(n.Children) != len(want) || strings.TrimSpace(n.Text) != "" {
		return false
	}
	for i, v := range want {
		if !n.Children[i].scalar("string", v) {
			return false
		}
	}
	return true
}

func (c appConfig) checkMacPlist(data []byte) error {
	var root plistNode
	d := xml.NewDecoder(bytes.NewReader(data))
	if err := d.Decode(&root); err != nil {
		return err
	}
	if root.XMLName.Local != "plist" || len(root.Children) != 1 || strings.TrimSpace(root.Text) != "" {
		return fmt.Errorf("invalid Info.plist root")
	}
	for {
		tok, err := d.Token()
		if err == io.EOF {
			break
		}
		if text, ok := tok.(xml.CharData); err != nil || !ok || len(bytes.TrimSpace(text)) != 0 {
			return fmt.Errorf("extra content after Info.plist")
		}
	}
	values, err := root.Children[0].dict()
	if err != nil {
		return err
	}
	for k, v := range map[string]string{"CFBundleName": c.Name, "CFBundleDisplayName": c.Name, "CFBundleExecutable": c.Name, "CFBundleIdentifier": c.Identifier,
		"CFBundleVersion": c.Version, "CFBundleShortVersionString": c.Version, "CFBundleIconFile": "AppIcon.icns", "LSMinimumSystemVersion": c.MacOS.MinimumSystemVersion,
		"CFBundlePackageType": "APPL", "NSPrincipalClass": "NSApplication"} {
		if !values[k].scalar("string", v) {
			return fmt.Errorf("invalid Info.plist %s", k)
		}
	}
	if !values["NSHighResolutionCapable"].scalar("true", "") {
		return fmt.Errorf("missing Retina support")
	}
	docs := values["CFBundleDocumentTypes"]
	if docs.XMLName.Local != "array" || len(docs.Children) != len(c.FileAssociations) || len(docs.Children) != 2 {
		return fmt.Errorf("invalid Finder file associations")
	}
	var extensions []string
	for i, fa := range c.FileAssociations {
		doc, err := docs.Children[i].dict()
		if err != nil {
			return err
		}
		if fa.Role != "Viewer" || !doc["CFBundleTypeRole"].scalar("string", fa.Role) || !doc["LSHandlerRank"].scalar("string", "Default") ||
			!doc["CFBundleTypeName"].scalar("string", fa.Name) || !doc["CFBundleTypeExtensions"].stringArray(fa.Ext) || !doc["CFBundleTypeMIMETypes"].stringArray([]string{fa.MIMEType}) {
			return fmt.Errorf("invalid Finder association for %s", fa.Name)
		}
		extensions = append(extensions, fa.Ext...)
	}
	slices.Sort(extensions)
	if !slices.Equal(extensions, []string{"flac", "wav"}) {
		return fmt.Errorf("unexpected Finder extensions")
	}
	return nil
}

func checkMacIcon(icon []byte) error {
	if len(icon) <= 8 || string(icon[:4]) != "icns" || int(binary.BigEndian.Uint32(icon[4:])) != len(icon) {
		return fmt.Errorf("invalid icns")
	}
	sizes := map[string]int{"ic11": 32, "ic12": 64, "ic07": 128, "ic13": 256, "ic08": 256, "ic14": 512, "ic09": 512, "ic10": 1024}
	for b := icon[8:]; len(b) > 0; {
		if len(b) < 8 {
			return fmt.Errorf("truncated icns chunk")
		}
		id, n := string(b[:4]), int(binary.BigEndian.Uint32(b[4:]))
		if n <= 8 || n > len(b) {
			return fmt.Errorf("invalid icns length")
		}
		cfg, err := png.DecodeConfig(bytes.NewReader(b[8:n]))
		if err != nil || cfg.Width != sizes[id] || cfg.Height != sizes[id] {
			return fmt.Errorf("wrong icon size or header %s", id)
		}
		if _, err := png.Decode(bytes.NewReader(b[8:n])); err != nil {
			return fmt.Errorf("broken icns PNG %s: %w", id, err)
		}
		delete(sizes, id)
		b = b[n:]
	}
	if len(sizes) != 0 {
		return fmt.Errorf("incomplete icon: %v", sizes)
	}
	return nil
}
