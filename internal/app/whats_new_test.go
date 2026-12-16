package app

import (
	"path/filepath"
	"testing"
)

// Only the newly installed version consumes the update notes, exactly once.
func TestNoteVersion(t *testing.T) {
	a := newTestApp()
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	a.settings.UpdateNotes = &updateNotes{Version: "v1.0.1", Notes: "- 更新"}
	a.noteVersion("1.0.0")
	if a.whatsNew.open || a.settings.UpdateNotes == nil {
		t.Fatal("premature notes")
	}
	a.noteVersion("1.0.1")
	if !a.whatsNew.open || a.whatsNew.notes != "- 更新" {
		t.Fatal("missing notes")
	}
	if loadSettingsFrom(a.settings.path).UpdateNotes != nil {
		t.Fatal("notes repeated after restart")
	}
}
