package syncclient

import (
	"testing"

	"github.com/Markio520/Cloudy-Music/internal/model"
)

func TestComputeRestoredScopeInitializesLikesName(t *testing.T) {
	cur := &Replica{State: ReplicaStateVersion, Library: "lib-1"}
	got, err := ComputeRestoredScope(cur, nil)
	if err != nil {
		t.Fatalf("ComputeRestoredScope(cur, nil): %v", err)
	}
	likes := got.Lists["likes"]
	if likes == nil || likes.Local != LikedCollectionID || likes.Name != "我喜欢的音乐" || !likes.Confirmed {
		t.Fatalf("unexpected likes list: %+v", likes)
	}
}

func TestCommitPlanDoesNotRenameBuiltinLikedPlaylist(t *testing.T) {
	db := openTestLibraryDB(t)
	hooks := testStoreHooks()

	plan := &Plan{
		Replica: &Replica{
			State:   ReplicaStateVersion,
			Library: "lib-1",
			Lists: map[string]*SharedList{
				"likes": {
					Local:     LikedCollectionID,
					Name:      "", // must never overwrite built-in "我喜欢的音乐"
					Confirmed: true,
				},
			},
		},
		PrepLists: []model.Playlist{
			{ID: LikedCollectionID, Name: "我喜欢的音乐"},
		},
	}

	if _, err := CommitPlan(db, plan, false, hooks); err != nil {
		t.Fatalf("CommitPlan: %v", err)
	}
	var gotName string
	if err := db.QueryRow("SELECT name FROM playlists WHERE id=?", LikedCollectionID).Scan(&gotName); err != nil {
		t.Fatal(err)
	}
	if gotName != "我喜欢的音乐" {
		t.Fatalf("built-in liked collection name overwritten to %q, want 我喜欢的音乐", gotName)
	}
}
