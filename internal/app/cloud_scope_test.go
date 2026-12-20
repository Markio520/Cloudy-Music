package app

import (
	"database/sql"
	"path/filepath"
	"testing"

	"github.com/Markio520/Cloudy-Music/internal/model"
	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
	"github.com/egoist/mygo/ui"
)

func TestLibraryScopeSwitchLostReply(t *testing.T) {
	db, path := round2DB(t)
	_, from := round2Cloud(t)
	_, target := round2Cloud(t)
	integrationEdit(t, db, "create", 0, "only once", round2bTrack("key"))
	repairSync(t, db, from)
	plan, err := prepareScopedSyncPlan(db, target, true, 0, nil)
	repairCheck(t, err)
	repairCheck(t, executeSyncPlan(t.Context(), plan))
	if r := round2State(t, db); r.Library != from.Library {
		t.Fatal("replaced original library before commit")
	}
	repairCheck(t, db.Close())
	db, err = sql.Open("sqlite", path)
	repairCheck(t, err)
	defer db.Close()
	db.SetMaxOpenConns(1)
	integrationSync(t, db, target, nil, true, nil)
	integrationSync(t, db, target, nil, true, nil)
	batch, err := target.Exchange(t.Context(), cloud.Batch{})
	repairCheck(t, err)
	creates := 0
	for _, op := range batch.Changes {
		if op.Kind == "create" {
			creates++
		}
	}
	if creates != 1 || round2bPlaylistCount(t, db) != 1 {
		t.Fatalf("duplicated after retry: creates=%d", creates)
	}
	var n int
	repairCheck(t, db.QueryRow("SELECT count(*) FROM cloud_state WHERE id=2").Scan(&n))
	if n != 0 {
		t.Fatal("left a staged switch after commit")
	}
}

func TestLibraryScopeCorruption(t *testing.T) {
	db, _ := round2DB(t)
	_, dev := round2Cloud(t)
	choice := scopeNeither
	integrationSync(t, db, dev, &choice, false, nil)
	r := round2State(t, db)
	r.Scope = nil
	round2StateWrite(t, db, r)
	if _, err := prepareSyncPlan(db, dev, false, 0); err == nil {
		t.Fatal("missing scope opted back into both")
	}
}

func TestLibraryScopeUI(t *testing.T) {
	dev, r := firstRestoreFixture(t)
	dir := t.TempDir()
	settings := loadSettingsFrom(filepath.Join(dir, "settings.json"))
	settings.setAutoSyncChoice(false)
	h := newAutoSyncHarness(t, dir, settings, dev, true)
	h.read(func(a *app) bool {
		a.privateCloud.restore = r
		a.privateCloud.summary = "1 首收藏 · 1 张歌单"
		tt := ui.NewTester(func(c *ui.Context) {
			a.pal = paletteFor(c.Theme())
			c.Root().Background(a.pal.bg)
			k := &settingsKit{a: a, context: func() *ui.Context { return c }, ink: a.inkOn(false)}
			k.group("首次绑定", func() { a.firstRestoreRows(k, dir) })
		}, 690, 950)
		settle(tt)
		if r.scope != scopeBoth {
			t.Error("wrong default")
		}
		if err := tt.Click("同步歌单开关"); err != nil {
			t.Error(err)
		}
		settle(tt)
		saveFixFrame(t, tt, "scope-likes.png")
		if r.scope != scopeLikes || a.currentScope() != scopeBoth {
			t.Error("premature choice")
		}
		if err := tt.Click("先备份并确认绑定"); err != nil {
			t.Error(err)
		}
		return true
	})
	h.wait("likes only", func(a *app) bool { return !a.privateCloud.pendingBind && !a.privateCloud.busy })
	h.read(func(a *app) bool {
		if len(a.library.likes.Tracks) != 1 || len(a.library.lists) != 0 || a.currentScope() != scopeLikes || a.settings.CloudAutoSync {
			t.Error("unselected list merged or manual off lost")
		}
		tt := ui.NewTester(func(c *ui.Context) {
			c.SetTheme(ui.DarkTheme())
			a.pal = paletteFor(c.Theme())
			c.Root().Background(a.pal.bg)
			k := &settingsKit{a: a, context: func() *ui.Context { return c }, ink: a.inkOn(false), plain: true}
			k.group("同步", func() { a.boundScopeRows(k, dir) })
		}, 410, 540)
		settle(tt)
		click := func(label string) {
			if err := tt.Click(label); err != nil {
				t.Error(err)
			}
			settle(tt)
		}
		click("调整范围…")
		click("同步歌单开关")
		click("取消调整")
		if a.currentScope() != scopeLikes || a.privateCloud.busy {
			t.Error("cancel changed choice")
		}
		click("调整范围…")
		click("同步歌单开关")
		saveFixFrame(t, tt, "scope-resume-dark.png")
		click("备份并应用")
		return true
	})
	h.wait("both enabled", func(a *app) bool {
		return !a.privateCloud.busy && a.currentScope() == scopeBoth && len(a.library.lists) == 1 && len(a.library.likes.Tracks) == 1 && !a.settings.CloudAutoSync
	})
}

func TestLibraryScopeConcurrentOrder(t *testing.T) {
	a, b, c := round2bTrack("a"), round2bTrack("b"), round2bTrack("remote")
	prep := &model.Playlist{Tracks: []model.Track{a, b}}
	cur := &model.Playlist{Tracks: []model.Track{b, a}}
	for _, reverse := range []bool{false, true} {
		out := preserveConcurrentTrackEdits([]model.Track{a, c, b}, prep, cur, reverse)
		if len(out) != 3 || out[1].SourceKey != c.SourceKey || (out[0].SourceKey == b.SourceKey) == reverse {
			t.Fatalf("reorder lost: %v", integrationKeys(out))
		}
	}
	out := preserveConcurrentTrackEdits([]model.Track{b, c, a}, prep, prep, false)
	if len(out) != 3 || out[0].SourceKey != b.SourceKey {
		t.Fatal("unrelated local edit reverted a remote reorder")
	}
}
