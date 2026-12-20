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

func TestRetainedGuestArtifacts(t *testing.T) {
	// No real profiles, executables or registry access. Repeat the exact same
	// checks with and without the optional previous-candidate fixtures.
	for _, name := range []string{"single", "upgrade", "old portable", "new portable", "extra file", "settings", "new marker", "server directory"} {
		t.Run(name, func(t *testing.T) {
			data, previous, next := t.TempDir(), t.TempDir(), t.TempDir()
			write := func(root, name, value string) {
				t.Helper()
				if err := os.WriteFile(filepath.Join(root, name), []byte(value), 0600); err != nil {
					t.Fatal(err)
				}
			}
			portable := func(root, text string) manifest {
				write(root, player, text)
				return manifest{`Player\` + player: hashReader(strings.NewReader(text))}
			}
			r := retainedState{
				serverDir: filepath.Join(t.TempDir(), "Cloudy Server"),
				portables: map[string]manifest{next: portable(next, "new")},
				markers:   []func(){seedUserData(data)},
			}
			if name != "single" {
				r.portables[previous] = portable(previous, "old")
				r.check()
				r.markers = append(r.markers, seedUpgradeData(data))
				mustRefuse(t, func() { seedUpgradeData(data) })
			}
			r.check()
			switch name {
			case "single", "upgrade":
				r.check()
				return
			case "old portable":
				write(previous, player, "new")
			case "new portable":
				write(next, player, "old")
			case "extra file":
				write(previous, "Uninstall.exe", "unexpected")
			case "settings":
				write(data, "settings.json", "changed")
			case "new marker":
				must(os.Remove(filepath.Join(data, upgradedMarker)))
			case "server directory":
				must(os.Mkdir(r.serverDir, 0700))
			}
			mustRefuse(t, r.check)
		})
	}
}
