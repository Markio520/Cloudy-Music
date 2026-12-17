package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

// A ledger kept in weeks from Monday moves into weeks from Sunday when it
// is read: every play once, in the week it is in now, and the old files go.
func TestListenMovesWeeksToSunday(t *testing.T) {
	dir := t.TempDir()
	old := listenDir
	listenDir = func() (string, error) { return dir, nil }
	t.Cleanup(func() { listenDir = old })
	account := filepath.Join(dir, "42")
	if err := os.MkdirAll(account, 0o700); err != nil {
		t.Fatal(err)
	}
	mon := time.Date(2026, 11, 23, 0, 0, 0, 0, beijing)
	sat := playAt(song(1, "saturday"), mon.Add(-36*time.Hour), 100, "")
	monday := playAt(song(2, "monday"), mon.Add(time.Hour), 100, "android")
	sunday := playAt(song(3, "sunday"), mon.Add(6*24*time.Hour+time.Hour), 100, "")
	monday.DevID = "device-a"
	sunday.Told = true
	write := func(start time.Time, plays ...listenEntry) {
		b, _ := json.Marshal(plays)
		if err := os.WriteFile(filepath.Join(account, weekFile(start)), b, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(mon.AddDate(0, 0, -7), sat)
	write(mon, monday, sunday)
	// An older Cloudy wrote the Sunday file too, with a play the Monday file
	// also has.
	write(time.Date(2026, 11, 29, 0, 0, 0, 0, beijing), sunday)

	plays, _ := readLedger(42)
	if want := []listenEntry{sat, monday, sunday}; !reflect.DeepEqual(plays, want) {
		t.Fatalf("read %v, want %v", plays, want)
	}
	files, _ := filepath.Glob(filepath.Join(account, "week-*.json"))
	var names []string
	for _, f := range files {
		names = append(names, filepath.Base(f))
	}
	if strings.Join(names, " ") != "week-2026-11-15.json week-2026-11-22.json week-2026-11-29.json" {
		t.Fatalf("files %v", names)
	}
	read := func(name string) []listenEntry {
		b, _ := os.ReadFile(filepath.Join(account, name))
		var week []listenEntry
		json.Unmarshal(b, &week)
		return week
	}
	if w := read("week-2026-11-15.json"); !reflect.DeepEqual(w, []listenEntry{sat}) {
		t.Fatalf("week 11-15 %v", w)
	}
	if w := read("week-2026-11-22.json"); !reflect.DeepEqual(w, []listenEntry{monday}) {
		t.Fatalf("week 11-22 %v", w)
	}
	if w := read("week-2026-11-29.json"); !reflect.DeepEqual(w, []listenEntry{sunday}) {
		t.Fatalf("week 11-29 %v", w)
	}
	if note, _ := os.ReadFile(filepath.Join(account, "ledger.log")); !strings.Contains(string(note), "weeks now begin on Sunday: 3 plays moved out of 2 files") {
		t.Fatalf("ledger.log %q", note)
	}
	// Read again, nothing moves.
	if again, _ := readLedger(42); !reflect.DeepEqual(again, plays) {
		t.Fatalf("again %v", again)
	}
}
