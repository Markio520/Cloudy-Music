package syncclient

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/Markio520/Cloudy-Music/internal/customsource"
	"github.com/Markio520/Cloudy-Music/internal/model"
	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
)

func TestCommitPlanLargeBlockedCleanupPerformanceAndCorrectness(t *testing.T) {
	db := openTestLibraryDB(t)
	hooks := testStoreHooks()
	pid := createTestPlaylist(t, db, "LargeBlocked")

	const totalTracks = 800
	if _, err := db.Exec("BEGIN"); err != nil {
		t.Fatal(err)
	}
	tracks := make([]model.Track, 0, totalTracks)
	serverSongs := make([]cloud.Song, 0, totalTracks)
	blocked := make([]BlockedChange, 0, totalTracks+10)

	for i := range totalTracks {
		// Half are local-file tracks (exercising SHA-256 in ShareSong/TrackSongKeys),
		// half are multi-candidate tracks.
		var tr model.Track
		if i%2 == 0 {
			tr = model.Track{
				ID:        int64(i + 1),
				Name:      fmt.Sprintf("Local Track %d", i),
				LocalPath: fmt.Sprintf("D:/Music/track_%04d.flac", i),
				SourceID:  "srcA",
				SourceKey: fmt.Sprintf("k%d", i),
			}
		} else {
			tr = model.Track{
				ID:         int64(i + 1),
				Name:       fmt.Sprintf("Cloud Track %d", i),
				SourceID:   "srcA",
				SourceKey:  fmt.Sprintf("k%d", i),
				Candidates: []customsource.Candidate{{SourceID: "srcB", Key: fmt.Sprintf("alt%d", i)}},
			}
		}
		tracks = append(tracks, tr)
		addTestTrack(t, db, pid, tr)

		switch {
		case i < 300:
			// Direct hit in l.Songs.
			s := ShareSong(tr)
			serverSongs = append(serverSongs, s)
			blocked = append(blocked, BlockedChange{Kind: "add", List: "pl1", Source: s.Source, Key: s.Key, Reason: "blocked"})
		case i < 600:
			// Alternate-key resolution via curByLocal[l.Local].Tracks:
			// server has ShareSong(tr) (or srcA:k{i}), blocked has an alternate key from TrackSongKeys(tr).
			s := ShareSong(tr)
			serverSongs = append(serverSongs, s)
			if i%2 == 0 {
				blocked = append(blocked, BlockedChange{Kind: "add", List: "pl1", Source: "srcA", Key: fmt.Sprintf("k%d", i), Reason: "blocked-alt"})
			} else {
				blocked = append(blocked, BlockedChange{Kind: "add", List: "pl1", Source: "srcB", Key: fmt.Sprintf("alt%d", i), Reason: "blocked-alt"})
			}
		default:
			// Unresolved: NOT in serverSongs, must remain in r.Blocked.
			s := ShareSong(tr)
			blocked = append(blocked, BlockedChange{Kind: "add", List: "pl1", Source: s.Source, Key: s.Key, Reason: "still-blocked"})
		}
	}
	if _, err := db.Exec("COMMIT"); err != nil {
		t.Fatal(err)
	}

	// Add non-add blocked entry (must be kept) and deleted-list blocked entry (must be dropped).
	blocked = append(blocked,
		BlockedChange{Kind: "order", List: "pl1", Title: "LargeBlocked", Reason: "too-large"},
		BlockedChange{Kind: "add", List: "pl-deleted", Source: "srcA", Key: "gone", Reason: "deleted-list"},
	)

	r := &Replica{
		Library: "lib1",
		State:   ReplicaStateVersion,
		Lists: map[string]*SharedList{
			"likes":      {Local: LikedCollectionID, Name: "我喜欢的音乐", Confirmed: true},
			"pl1":        {Local: pid, Name: "LargeBlocked", Confirmed: true, Songs: serverSongs},
			"pl-deleted": {Local: 0, Name: "Gone", Confirmed: true, Deleted: true},
		},
		Blocked: blocked,
	}
	plan := &Plan{
		Replica: r,
		PrepLists: []model.Playlist{
			{ID: LikedCollectionID, Name: "我喜欢的音乐"},
			{ID: pid, Name: "LargeBlocked", Tracks: tracks},
		},
	}

	start := time.Now()
	_, err := CommitPlan(db, plan, false, hooks)
	elapsed := time.Since(start)
	var blockedErr *SyncBlockedError
	if err == nil || !errorsAsSyncBlocked(err, &blockedErr) {
		t.Fatalf("expected SyncBlockedError for remaining unresolved blocked items, got: %v", err)
	}
	// Expected remaining: 200 unresolved adds (i in [600, 800)) + 1 non-add ("order") = 201.
	const wantRemaining = 201
	if len(r.Blocked) != wantRemaining {
		t.Fatalf("remaining Blocked = %d, want %d", len(r.Blocked), wantRemaining)
	}
	t.Logf("CommitPlan large Blocked cleanup (%d tracks, %d blocked) completed in %v", totalTracks, len(blocked), elapsed)
	if elapsed > 3*time.Second {
		t.Fatalf("CommitPlan large Blocked cleanup too slow: %v", elapsed)
	}
}

func errorsAsSyncBlocked(err error, target **SyncBlockedError) bool {
	if sb, ok := err.(*SyncBlockedError); ok {
		*target = sb
		return true
	}
	return false
}

func TestCommitPlanSkipsRewriteForUnchangedPlaylist(t *testing.T) {
	db := openTestLibraryDB(t)
	hooks := testStoreHooks()
	pid := createTestPlaylist(t, db, "Steady")

	tr1 := model.Track{ID: 1, Name: "One", SourceID: "s", SourceKey: "1"}
	tr2 := model.Track{ID: 2, Name: "Two", SourceID: "s", SourceKey: "2"}
	addTestTrack(t, db, pid, tr1)
	addTestTrack(t, db, pid, tr2)

	readSeqs := func(playlistID int64) []int64 {
		t.Helper()
		tx, err := db.Begin()
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback()
		seqs, err := entrySeqs(tx, playlistID)
		if err != nil {
			t.Fatal(err)
		}
		return seqs
	}

	seqsBefore := readSeqs(pid)
	if len(seqsBefore) != 2 {
		t.Fatalf("unexpected initial seqs: %v", seqsBefore)
	}

	// Commit with identical songs and name: entries must NOT be deleted/reinserted.
	r := &Replica{
		Library: "lib1",
		State:   ReplicaStateVersion,
		Lists: map[string]*SharedList{
			"likes": {Local: LikedCollectionID, Name: "我喜欢的音乐", Confirmed: true},
			"pl1": {
				Local:     pid,
				Name:      "Steady",
				Confirmed: true,
				Songs:     []cloud.Song{ShareSong(tr1), ShareSong(tr2)},
			},
		},
	}
	plan := &Plan{
		Replica: r,
		PrepLists: []model.Playlist{
			{ID: LikedCollectionID, Name: "我喜欢的音乐"},
			{ID: pid, Name: "Steady", Tracks: []model.Track{tr1, tr2}},
		},
	}
	if _, err := CommitPlan(db, plan, false, hooks); err != nil {
		t.Fatalf("CommitPlan unchanged: %v", err)
	}
	seqsAfter := readSeqs(pid)
	if !slices.Equal(seqsBefore, seqsAfter) {
		t.Fatalf("unchanged playlist was rewritten: seqs before=%v after=%v", seqsBefore, seqsAfter)
	}

	// Rename-only commit: playlist name updates, but entries still must NOT be rewritten.
	r.Lists["pl1"].Name = "Steady Renamed"
	if _, err := CommitPlan(db, plan, false, hooks); err != nil {
		t.Fatalf("CommitPlan rename-only: %v", err)
	}
	seqsAfterRename := readSeqs(pid)
	if !slices.Equal(seqsBefore, seqsAfterRename) {
		t.Fatalf("rename-only playlist rewrote entries: seqs before=%v after=%v", seqsBefore, seqsAfterRename)
	}
	var name string
	if err := db.QueryRow("SELECT name FROM playlists WHERE id=?", pid).Scan(&name); err != nil || name != "Steady Renamed" {
		t.Fatalf("playlist name = %q (err=%v), want Steady Renamed", name, err)
	}

	// Now change tracks (reorder) and verify entries ARE rewritten.
	tr3 := model.Track{ID: 3, Name: "Three", SourceID: "s", SourceKey: "3"}
	r.Lists["pl1"].Songs = []cloud.Song{ShareSong(tr2), ShareSong(tr1), ShareSong(tr3)}
	plan.PrepLists[1].Name = "Steady Renamed"
	if _, err := CommitPlan(db, plan, false, hooks); err != nil {
		t.Fatalf("CommitPlan changed: %v", err)
	}
	seqsAfterChange := readSeqs(pid)
	if len(seqsAfterChange) != 3 || seqsAfterChange[0] == seqsBefore[0] {
		t.Fatalf("changed playlist did not rewrite entries as expected: before=%v after=%v", seqsBefore, seqsAfterChange)
	}
}

func TestApplyRemoveCaptureImportedAndMergeBlockedEdgeCases(t *testing.T) {
	t.Run("apply_remove_indexed_matches_plain", func(t *testing.T) {
		plain := &Replica{Lists: map[string]*SharedList{"likes": {Confirmed: true}}}
		fast := NewHistory()

		apply := func(c cloud.Change) {
			plain.Apply(c)
			fast.Apply(c)
		}

		// Add 200 songs, remove head, middle, tail, missing, re-add removed, delete & recreate.
		for i := range 200 {
			apply(cloud.Change{Kind: "add", List: "likes", Song: cloud.Song{Source: "s", Key: fmt.Sprintf("k%d", i)}})
		}
		for _, idx := range []int{0, 99, 199, 50, 99, 999} {
			apply(cloud.Change{Kind: "remove", List: "likes", Song: cloud.Song{Source: "s", Key: fmt.Sprintf("k%d", idx)}})
		}
		apply(cloud.Change{Kind: "add", List: "likes", Song: cloud.Song{Source: "s", Key: "k0"}})
		apply(cloud.Change{Kind: "add", List: "likes", Song: cloud.Song{Source: "s", Key: "k99"}})

		if !slices.Equal(plain.Lists["likes"].Songs, fast.Lists["likes"].Songs) {
			t.Fatalf("indexed Apply diverged from plain Apply: plain=%d fast=%d", len(plain.Lists["likes"].Songs), len(fast.Lists["likes"].Songs))
		}

		// Create, populate, delete a custom list.
		apply(cloud.Change{Kind: "create", List: "p1", Name: "P1"})
		apply(cloud.Change{Kind: "add", List: "p1", Song: cloud.Song{Source: "s", Key: "a"}})
		apply(cloud.Change{Kind: "delete", List: "p1"})
		apply(cloud.Change{Kind: "add", List: "p1", Song: cloud.Song{Source: "s", Key: "b"}})
		if !fast.Lists["p1"].Deleted || len(fast.Lists["p1"].Songs) != 0 {
			t.Fatalf("deleted list state corrupted: %+v", fast.Lists["p1"])
		}
	})

	t.Run("capture_imported_playlist_bulk_replace", func(t *testing.T) {
		const n = 300
		oldSongs := make([]cloud.Song, n)
		localTracks := make([]model.Track, n)
		for i := range n {
			oldSongs[i] = cloud.Song{Source: "s", Key: fmt.Sprintf("old-%d", i), Title: fmt.Sprintf("Song %d", i)}
			if i%2 == 0 {
				// Replaced in-place by a new match.
				localTracks[i] = model.Track{SourceID: "s", SourceKey: fmt.Sprintf("new-%d", i), Name: fmt.Sprintf("Song %d", i)}
			} else {
				localTracks[i] = model.Track{SourceID: "s", SourceKey: fmt.Sprintf("old-%d", i), Name: fmt.Sprintf("Song %d", i)}
			}
		}
		listID := cloud.ID()
		r := &Replica{
			Library: "lib1",
			State:   ReplicaStateVersion,
			Lists: map[string]*SharedList{
				"likes": {Local: LikedCollectionID, Name: "我喜欢的音乐", Confirmed: true},
				listID:  {Local: 10, Name: "Imported", Confirmed: true, Songs: oldSongs},
			},
		}
		r.Capture([]model.Playlist{
			{ID: LikedCollectionID, Name: "我喜欢的音乐"},
			{ID: 10, Name: "Imported", Imported: true, Tracks: localTracks},
		})
		// Expect 150 adds + 150 removes = 300 pending ops, plus 1 order update because replaced songs
		// would be appended at the end by add/remove rather than staying in their interleaved positions.
		if len(r.Pending) != 300 {
			t.Fatalf("Pending = %d, want 300 (blocked=%d)", len(r.Pending), len(r.Blocked))
		}
		if len(r.PendingOrders) != 1 || r.PendingOrders[0].List != listID {
			t.Fatalf("expected 1 PendingOrder for imported list, got %+v", r.PendingOrders)
		}
	})

	t.Run("merge_playlist_songs_preserves_blocked_gaps", func(t *testing.T) {
		t1 := model.Track{SourceID: "s", SourceKey: "1", Name: "One"}
		tb1 := model.Track{SourceID: "s", SourceKey: "b1", Name: "Blocked 1"}
		t2 := model.Track{SourceID: "s", SourceKey: "2", Name: "Two"}
		tb2 := model.Track{SourceID: "s", SourceKey: "b2", Name: "Blocked 2"}
		tGone := model.Track{SourceID: "s", SourceKey: "gone", Name: "Removed"}

		l := &SharedList{
			Songs: []cloud.Song{ShareSong(t1), ShareSong(t2)},
		}
		local := []model.Track{tb1, t1, tGone, tb2, t2}
		blocked := []BlockedChange{
			{Kind: "add", Source: "s", Key: "b1"},
			{Kind: "legacy", Source: "s", Key: "b2", Title: "Blocked 2"},
			{Kind: "order", Source: "s", Key: "gone"}, // non-add/legacy must not retain tGone
		}
		got := l.MergePlaylistSongs(local, blocked)
		wantKeys := []string{"b1", "1", "b2", "2"}
		if len(got) != len(wantKeys) {
			t.Fatalf("merged len = %d, want %d (%+v)", len(got), len(wantKeys), got)
		}
		for i, wk := range wantKeys {
			if got[i].SourceKey != wk {
				t.Fatalf("merged[%d].SourceKey = %q, want %q", i, got[i].SourceKey, wk)
			}
		}
	})
}

func TestPendingCountFromListsMatchesPendingSyncCount(t *testing.T) {
	db := openTestLibraryDB(t)
	hooks := testStoreHooks()
	pid := createTestPlaylist(t, db, "Mix")

	tr1 := model.Track{SourceID: "s", SourceKey: "1", Name: "One"}
	tr2 := model.Track{SourceID: "s", SourceKey: "2", Name: "Two"}
	addTestTrack(t, db, pid, tr1)

	listID := cloud.ID()
	r := &Replica{
		Library: "lib1",
		State:   ReplicaStateVersion,
		Lists: map[string]*SharedList{
			"likes": {Local: LikedCollectionID, Name: "我喜欢的音乐", Confirmed: true},
			listID:  {Local: pid, Name: "Mix", Confirmed: true, Songs: []cloud.Song{ShareSong(tr1)}},
		},
	}
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec("CREATE TABLE IF NOT EXISTS cloud_state(id INTEGER PRIMARY KEY,data BLOB)"); err != nil {
		t.Fatal(err)
	}
	if err := r.Save(tx); err != nil {
		t.Fatal(err)
	}
	lists, err := hooks.ReadPlaylists(tx)
	if err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}

	if got, want := r.PendingCountFromLists(lists), PendingSyncCount(db, hooks); got != want || got != 0 {
		t.Fatalf("clean pending mismatch: got=%d want=%d", got, want)
	}

	// Simulate an unsynced local addition.
	addTestTrack(t, db, pid, tr2)
	tx, err = db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	lists, err = hooks.ReadPlaylists(tx)
	_ = tx.Rollback()
	if err != nil {
		t.Fatal(err)
	}
	got := r.PendingCountFromLists(lists)
	want := PendingSyncCount(db, hooks)
	if got != want || got != 1 {
		t.Fatalf("dirty pending mismatch: got=%d want=%d", got, want)
	}
	// Receiver r must not have been mutated.
	if len(r.Pending) != 0 {
		t.Fatalf("PendingCountFromLists mutated receiver Pending: %+v", r.Pending)
	}
}
