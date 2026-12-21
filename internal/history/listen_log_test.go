package history

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/Markio520/Cloudy-Music/internal/model"
)

func playAt(t model.Track, at time.Time, secs int, dev string) ListenEntry {
	return ListenEntry{Track: t, At: at.UnixMilli(), Secs: secs, Dev: dev}
}

func TestLedgerReadWriteAndSundayMigration(t *testing.T) {
	dir := t.TempDir()
	account := filepath.Join(dir, "42")
	if err := os.MkdirAll(account, 0o700); err != nil {
		t.Fatal(err)
	}
	mon := time.Date(2026, 11, 23, 0, 0, 0, 0, Beijing)
	sat := playAt(testTrack(1, "sat"), mon.Add(-36*time.Hour), 100, "")
	monday := playAt(testTrack(2, "mon"), mon.Add(time.Hour), 120, "android")
	sunday := playAt(testTrack(3, "sun"), mon.Add(6*24*time.Hour+time.Hour), 140, "")
	monday.DevID = "dev-a"
	sunday.Told = true

	write := func(start time.Time, plays ...ListenEntry) {
		b, _ := json.Marshal(plays)
		if err := os.WriteFile(filepath.Join(account, WeekFile(start)), b, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(mon.AddDate(0, 0, -7), sat)
	write(mon, monday, sunday)
	write(time.Date(2026, 11, 29, 0, 0, 0, 0, Beijing), sunday)

	if err := WriteLedgerMeta(dir, 42, 12345); err != nil {
		t.Fatalf("WriteLedgerMeta: %v", err)
	}

	plays, since := ReadLedger(dir, 42)
	if since != 12345 {
		t.Fatalf("since=%d, want 12345", since)
	}
	want := []ListenEntry{sat, monday, sunday}
	if !reflect.DeepEqual(plays, want) {
		t.Fatalf("plays=%+v, want %+v", plays, want)
	}

	// Verify old Monday files were migrated to Sunday files.
	files, _ := filepath.Glob(filepath.Join(account, "week-*.json"))
	var names []string
	for _, f := range files {
		names = append(names, filepath.Base(f))
	}
	if got := strings.Join(names, " "); got != "week-2026-11-15.json week-2026-11-22.json week-2026-11-29.json" {
		t.Fatalf("migrated files: %s", got)
	}

	// LedgerWriter async write + MissingFromWeeks merge.
	var lw LedgerWriter
	sunStart := time.Date(2026, 11, 29, 0, 0, 0, 0, Beijing)
	extra := playAt(testTrack(4, "extra"), sunStart.Add(2*time.Hour), 90, "")
	updated := append(append([]ListenEntry(nil), plays...), extra)
	lw.WriteWeeks(dir, 42, updated, map[int64]bool{sunStart.Unix(): true})
	lw.Wait()

	missing := MissingFromWeeks(dir, 42, plays, map[int64]bool{sunStart.Unix(): true})
	if len(missing) != 1 || missing[0].Track.ID != 4 {
		t.Fatalf("missing=%+v, want track 4", missing)
	}
}

func TestNDJSONAppendReadFilterAndAggregate(t *testing.T) {
	path := filepath.Join(t.TempDir(), "logs", "listen.ndjson")
	base := time.Date(2026, 11, 22, 10, 0, 0, 0, Beijing)
	e1 := playAt(testTrack(1, "one"), base, 120, "")
	e2 := playAt(testTrack(2, "two"), base.Add(time.Hour), 180, "android")
	e3 := playAt(testTrack(3, "three"), base.Add(2*time.Hour), 240, "")

	// Append out of order + duplicate to verify sort and dedup on read.
	for _, e := range []ListenEntry{e3, e1, e2, e1} {
		if err := AppendNDJSON(path, e); err != nil {
			t.Fatalf("AppendNDJSON: %v", err)
		}
	}
	// Inject a blank line and a malformed JSON line to verify resilience.
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = f.WriteString("\n{not-json}\n")
	f.Close()

	got, err := ReadNDJSON(path)
	if err != nil {
		t.Fatalf("ReadNDJSON: %v", err)
	}
	want := []ListenEntry{e1, e2, e3}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ReadNDJSON=%+v, want %+v", got, want)
	}

	ranged := FilterByTimeRange(got, base.Add(30*time.Minute), base.Add(2*time.Hour))
	if len(ranged) != 1 || ranged[0].Track.ID != 2 {
		t.Fatalf("FilterByTimeRange=%+v, want only track 2", ranged)
	}
	if total := TotalSeconds(got); total != 540 {
		t.Fatalf("TotalSeconds=%d, want 540", total)
	}
}

func TestCountsAsSongAndStripTrack(t *testing.T) {
	if CountsAsSong(&model.Track{ID: 1, ProgramID: 9}) {
		t.Fatal("podcast episode should not count as song")
	}
	if !CountsAsSong(&model.Track{ID: 1}) {
		t.Fatal("track with ID should count as song")
	}
	if !CountsAsSong(&model.Track{LocalPath: "/tmp/a.mp3"}) {
		t.Fatal("local track should count as song")
	}
	if CountsAsSong(&model.Track{}) {
		t.Fatal("empty track should not count as song")
	}
	tr := StripTrackForLedger(model.Track{ID: 1, Reason: "r", Description: "d"})
	if tr.Reason != "" || tr.Description != "" || tr.Privilege != nil {
		t.Fatalf("StripTrackForLedger did not strip fields: %+v", tr)
	}
}
