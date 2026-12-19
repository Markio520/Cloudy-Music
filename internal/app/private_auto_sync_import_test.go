package app

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
)

func serverHasPlaylistNamed(t *testing.T, dev cloud.Device, name string) bool {
	t.Helper()
	after := int64(0)
	for {
		out, err := dev.Exchange(context.Background(), cloud.Batch{After: after})
		if err != nil {
			return false
		}
		for _, c := range out.Changes {
			if c.Kind == "create" && c.Name == name {
				return true
			}
		}
		if len(out.Changes) < 100 {
			return false
		}
		after = out.After
	}
}

func serverImportRevEntries(t *testing.T, dev cloud.Device) (rev int64, entries int) {
	t.Helper()
	out, _, err := dev.ExchangeExtras(context.Background(), cloud.ExtrasBatch{After: 0})
	if err != nil {
		return 0, 0
	}
	for _, it := range out.Items {
		if it.Kind != playlistImportExtraKind {
			continue
		}
		extra, err := cloud.DecodePlaylistImportExtra(it.Payload)
		if err != nil {
			continue
		}
		for _, l := range extra.Lists {
			if l.Rev > rev {
				rev, entries = l.Rev, len(l.Entries)
			}
		}
	}
	return rev, entries
}

// TestAutoSyncPlaylistImportAndReimportTriggerSync verifies that offline file
// import and re-import, like favorites and playlist edits, trigger automatic
// sync on their own once auto sync is on.
func TestAutoSyncPlaylistImportAndReimportTriggerSync(t *testing.T) {
	origDebounce := autoSyncDebounce
	autoSyncDebounce = 25 * time.Millisecond
	defer func() { autoSyncDebounce = origDebounce }()

	_, dev := round2Cloud(t)
	dir := t.TempDir()
	s := loadSettingsFrom(filepath.Join(dir, "settings.json"))
	h := newAutoSyncHarness(t, dir, s, dev, true)
	h.a.startLibrarySync(dir, false)
	h.wait("first bind", func(a *app) bool {
		return !a.privateCloud.pendingBind && !a.privateCloud.busy && !a.privateCloud.lastSuccess.IsZero()
	})
	if !h.read(func(a *app) bool { return a.settings.CloudAutoSync }) {
		t.Fatal("auto sync should default on after the first bind")
	}

	csv1 := filepath.Join(dir, "import-v1.csv")
	if err := os.WriteFile(csv1, []byte("title,artist\nMoon,Test\nSun,Test\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	var importErr error
	h.mu.Lock()
	importErr = h.a.automationPlaylistImport(automationRequest{Action: "playlist_import_file", Args: map[string]any{"path": csv1, "auto_match": false}})
	h.mu.Unlock()
	if importErr != nil {
		t.Fatalf("import: %v", importErr)
	}
	waitUntil(t, "imported playlist on the server by automatic sync", 6*time.Second, func() bool {
		return serverHasPlaylistNamed(t, dev, "import-v1")
	})
	// The import manifest is uploaded by the same automatic sync.
	waitUntil(t, "import manifest rev1 on the server", 6*time.Second, func() bool {
		rev, entries := serverImportRevEntries(t, dev)
		return rev == 1 && entries == 2
	})
	h.wait("import state page ready", func(a *app) bool { return a.playlistImport.playlistID != 0 })

	// Re-import with different entries: rev 2 with 3 entries.
	csv2 := filepath.Join(dir, "import-v2.csv")
	if err := os.WriteFile(csv2, []byte("title,artist\nRain,Test\nMoon,Test\nMoon,Test\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	h.mu.Lock()
	h.a.playlistImportStartReimport()
	h.a.playlistImport.path = csv2
	if !h.a.playlistImportPrepare() {
		h.mu.Unlock()
		t.Fatalf("reimport preview failed: %s", h.a.playlistImport.previewErr)
	}
	h.a.playlistImportReimportConfirm()
	h.mu.Unlock()
	waitUntil(t, "reimport manifest rev2 with 3 entries on the server", 8*time.Second, func() bool {
		rev, entries := serverImportRevEntries(t, dev)
		return rev == 2 && entries == 3
	})
}

// TestAutoSyncOffDoesNotUploadImport keeps the manual-off promise: with auto
// sync explicitly off, an import stays local and nothing is uploaded.
func TestAutoSyncOffDoesNotUploadImport(t *testing.T) {
	origDebounce := autoSyncDebounce
	autoSyncDebounce = 25 * time.Millisecond
	defer func() { autoSyncDebounce = origDebounce }()

	_, dev := round2Cloud(t)
	dir := t.TempDir()
	s := loadSettingsFrom(filepath.Join(dir, "settings.json"))
	s.setAutoSyncChoice(false)
	h := newAutoSyncHarness(t, dir, s, dev, false)
	csv := filepath.Join(dir, "local-only.csv")
	if err := os.WriteFile(csv, []byte("title,artist\nHidden,Test\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	h.mu.Lock()
	err := h.a.automationPlaylistImport(automationRequest{Action: "playlist_import_file", Args: map[string]any{"path": csv, "auto_match": false}})
	h.mu.Unlock()
	if err != nil {
		t.Fatalf("import: %v", err)
	}
	h.wait("import written locally", func(a *app) bool {
		for _, pl := range a.library.lists {
			if pl.Name == "local-only" {
				return true
			}
		}
		return false
	})
	time.Sleep(400 * time.Millisecond)
	if serverHasPlaylistNamed(t, dev, "local-only") {
		t.Fatal("import uploaded while auto sync was explicitly off")
	}
	if h.read(func(a *app) bool { return a.settings.CloudAutoSync || a.settings.autoSyncChoice() != "off" }) {
		t.Fatal("auto sync choice changed")
	}
}
