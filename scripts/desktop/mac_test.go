package main

import (
	"bytes"
	"debug/macho"
	"encoding/binary"
	"encoding/json"
	"image"
	"image/png"
	"strings"
	"testing"
)

func TestLinkerAdHocMetadata(t *testing.T) {
	// One 4 KiB code page, a six-byte identifier and one SHA-256 slot.
	b := make([]byte, 20+88+6+32)
	copy(b[108:], "a.out")
	for offset, word := range map[int]uint32{
		0: 0xfade0cc0, 4: uint32(len(b)), 8: 1, 16: 20, 20: 0xfade0c02, 24: uint32(len(b) - 20),
		28: 0x20400, 32: 0x20002, 36: 94, 40: 88, 48: 1, 52: 4096, 56: 0x2002000c,
	} {
		binary.BigEndian.PutUint32(b[offset:], word)
	}
	if !linkerAdHoc(b) || linkerAdHoc(b[:35]) {
		t.Fatal("unexpected result for linker metadata")
	}
	for _, off := range []int{4, 8, 12, 16, 24, 28, 36, 40, 44, 48, 52, 56, 113} {
		corrupt := bytes.Clone(b)
		corrupt[off] ^= 1
		if linkerAdHoc(corrupt) {
			t.Fatalf("accepted malformed signature field at %d", off)
		}
	}
	binary.BigEndian.PutUint32(b[32:], 0)
	if linkerAdHoc(b) {
		t.Fatal("accepted non-ad-hoc metadata")
	}
}

func TestMacBuildMetadata(t *testing.T) {
	cmd := func(words ...uint32) macho.LoadBytes {
		b := make([]byte, len(words)*4)
		for i, w := range words {
			binary.LittleEndian.PutUint32(b[i*4:], w)
		}
		return b
	}
	version := cmd(0x32, 24, 1, 13<<16, 0, 0)
	f := &macho.File{ByteOrder: binary.LittleEndian, Loads: []macho.Load{version}}
	f.Cpu = macho.CpuAmd64
	read := func() error { _, err := macBuildMetadata(f, bytes.NewReader(nil), "13.0"); return err }
	if err := read(); err != nil {
		t.Fatal(err)
	}
	f.Cpu = macho.CpuArm64
	if read() == nil {
		t.Fatal("accepted ARM64 binary without linker metadata")
	}
	f.Cpu = macho.CpuAmd64
	for _, loads := range [][]macho.Load{
		nil, {version, version}, {version[:16]}, {cmd(0x32, 24, 2, 13<<16, 0, 0)},
		{cmd(0x32, 24, 1, 14<<16, 0, 0)}, {cmd(0x32, 24, 1, 13<<16|1, 0, 0)},
		{version, cmd(0x1d, 8)}, {version, cmd(0x1d, 16, 0, 64)},
	} {
		f.Loads = loads
		if read() == nil {
			t.Fatalf("accepted malformed or incompatible loads %x", loads)
		}
	}
}

func TestMacPlistFinderAndApplicationScope(t *testing.T) {
	var c appConfig
	if err := json.Unmarshal([]byte(`{"name":"Test App","identifier":"example.test","version":"1.2.3","macos":{"minimumSystemVersion":"13.0"},
 "fileAssociations":[{"ext":["wav"],"role":"Viewer","name":"WAV","mimeType":"audio/wav"},{"ext":["flac"],"role":"Viewer","name":"FLAC","mimeType":"audio/flac"}]}`), &c); err != nil {
		t.Fatal(err)
	}
	const id = "<key>CFBundleIdentifier</key><string>example.test</string>"
	const info = `<plist><dict><key>CFBundleName</key><string>Test App</string>
 <key>CFBundleDisplayName</key><string>Test App</string><key>CFBundleExecutable</key><string>Test App</string>
 <key>CFBundleIdentifier</key><string>example.test</string><key>CFBundlePackageType</key><string>APPL</string>
 <key>CFBundleVersion</key><string>1.2.3</string><key>CFBundleShortVersionString</key><string>1.2.3</string>
 <key>CFBundleIconFile</key><string>AppIcon.icns</string><key>LSMinimumSystemVersion</key><string>13.0</string>
 <key>NSPrincipalClass</key><string>NSApplication</string><key>NSHighResolutionCapable</key><true/>
 <key>CFBundleDocumentTypes</key><array><dict><key>CFBundleTypeName</key><string>WAV</string>
 <key>CFBundleTypeRole</key><string>Viewer</string><key>LSHandlerRank</key><string>Default</string>
 <key>CFBundleTypeExtensions</key><array><string>wav</string></array><key>CFBundleTypeMIMETypes</key><array><string>audio/wav</string></array></dict>
 <dict><key>CFBundleTypeName</key><string>FLAC</string><key>CFBundleTypeRole</key><string>Viewer</string>
 <key>LSHandlerRank</key><string>Default</string><key>CFBundleTypeExtensions</key><array><string>flac</string></array>
 <key>CFBundleTypeMIMETypes</key><array><string>audio/flac</string></array></dict></array></dict></plist>`
	if err := c.checkMacPlist([]byte(info)); err != nil {
		t.Fatal(err)
	}
	for _, change := range [][2]string{
		{id, "<key>extra</key><dict>" + id + "</dict>"}, {id, id + id}, {"<true/>", "<false/>"}, {"Viewer", "Editor"},
		{"audio/wav", "audio/flac"}, {"<string>flac</string>", "<string>mp3</string>"}, {"13.0", "12.0"}, {"</plist>", "</plist><dict/>"},
	} {
		if err := c.checkMacPlist([]byte(strings.Replace(info, change[0], change[1], 1))); err == nil {
			t.Fatalf("accepted change %v", change)
		}
	}
}

func TestMacIconRejectsDamagedPayload(t *testing.T) {
	var buf bytes.Buffer
	buf.WriteString("icns....ic11....")
	if err := png.Encode(&buf, image.NewNRGBA(image.Rect(0, 0, 32, 32))); err != nil {
		t.Fatal(err)
	}
	data := buf.Bytes()
	binary.BigEndian.PutUint32(data[4:], uint32(len(data)))
	binary.BigEndian.PutUint32(data[12:], uint32(len(data)-8))
	if err := checkMacIcon(data); err == nil || !strings.Contains(err.Error(), "incomplete") {
		t.Fatalf("missing sizes: %v", err)
	}
	data[len(data)-1] ^= 1
	if err := checkMacIcon(data); err == nil || !strings.Contains(err.Error(), "broken icns PNG") {
		t.Fatalf("damaged PNG trailer: %v", err)
	}
}
