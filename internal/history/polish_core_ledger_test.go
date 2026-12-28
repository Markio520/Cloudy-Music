package history

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestPolishCoreMigrationProtectsUnreadableWeek(t *testing.T) {
	dir := t.TempDir()
	account := filepath.Join(dir, "42")
	if err := os.MkdirAll(account, 0700); err != nil {
		t.Fatal(err)
	}
	mon := time.Date(2026, 11, 23, 0, 0, 0, 0, Beijing)
	old := filepath.Join(account, WeekFile(mon))
	target := filepath.Join(account, WeekFile(WeekStartOf(mon)))
	data, err := json.Marshal([]ListenEntry{playAt(testTrack(1, "fixture"), mon, 30, "")})
	if err != nil {
		t.Fatal(err)
	}
	for path, b := range map[string][]byte{old: data, target: []byte("[{")} {
		if err := os.WriteFile(path, b, 0600); err != nil {
			t.Fatal(err)
		}
	}
	plays, _ := ReadLedger(dir, 42)
	if len(plays) != 1 {
		t.Fatal("readable history was hidden")
	}
	for path, want := range map[string]string{old: string(data), target: "[{"} {
		if raw, err := os.ReadFile(path); err != nil || string(raw) != want {
			t.Errorf("migration changed %s despite incomplete input (error=%v)", filepath.Base(path), err)
		}
	}
}
