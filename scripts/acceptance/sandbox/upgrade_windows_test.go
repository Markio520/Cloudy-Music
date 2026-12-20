package main

import (
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestUpgradeIdentity(t *testing.T) {
	first := release{version: [4]uint16{1}, revision: strings.Repeat("1", 40), committed: time.Unix(1, 0), files: manifest{setup: "s1", portable: "p1", `Player\` + player: "exe1"}}
	next := release{version: first.version, revision: strings.Repeat("2", 40), committed: time.Unix(2, 0), files: manifest{setup: "s2", portable: "p2", `Player\` + player: "exe2"}}
	if err := validateUpgrade(first, next); err != nil || next.displayVersion() != "1.0.0" {
		t.Fatal("distinct builds of the same product version", err)
	}
	if validateUpgrade(next, first) == nil || validateUpgrade(first, first) == nil {
		t.Fatal("repeated or reversed builds accepted")
	}
	for _, key := range []string{setup, portable, `Player\` + player} {
		mixed := next
		mixed.files = maps.Clone(next.files)
		mixed.files[key] = first.files[key]
		if validateUpgrade(first, mixed) == nil {
			t.Fatal("mixed input", key)
		}
	}
	same := next
	same.revision = first.revision
	if validateUpgrade(first, same) == nil {
		t.Fatal("same revision accepted")
	}
	same = next
	same.committed = first.committed
	if validateUpgrade(first, same) == nil {
		t.Fatal("ambiguous order accepted")
	}
	downgrade := next
	downgrade.version = [4]uint16{0, 9, 9, 9}
	if validateUpgrade(first, downgrade) == nil {
		t.Fatal("newer commit with lower version accepted")
	}
}

func mustRefuse(t *testing.T, fn func()) {
	t.Helper()
	defer func() {
		if recover() == nil {
			t.Fatal("unsafe input accepted")
		}
	}()
	fn()
}

func TestUpgradeSyntheticTreeAndData(t *testing.T) {
	// All files here are inert markers inside a private temporary directory.
	root := t.TempDir()
	write := func(name, text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, name), []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	data := t.TempDir()
	intact := seedUserData(data)
	old := manifest{`Player\` + player: hashReader(strings.NewReader("old"))}
	target := manifest{`Player\` + player: hashReader(strings.NewReader("new"))}
	write(player, "old")
	mustRefuse(t, func() { checkInstalled(root, old) })
	write("Uninstall.exe", "inert test file")
	checkInstalled(root, old)
	mustRefuse(t, func() { checkInstalled(root, target) })
	write(player, "new")
	checkInstalled(root, target)
	mustRefuse(t, func() { checkInstalled(root, old) })
	write("obsolete.txt", "stale")
	mustRefuse(t, func() { checkInstalled(root, target) })
	intact()
	mustRefuse(t, func() { seedUserData(data) })
	if err := os.WriteFile(filepath.Join(data, "settings.json"), []byte("changed"), 0600); err != nil {
		t.Fatal(err)
	}
	mustRefuse(t, intact)
}
