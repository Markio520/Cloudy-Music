package app

import (
	"testing"

	"github.com/Markio520/Cloudy-Music/internal/model"
	"github.com/Markio520/Cloudy-Music/internal/player"
	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
	"github.com/Markio520/Cloudy-Music/internal/syncclient"
)

func TestPolishCloudRevocationDropsQueuedContinuation(t *testing.T) {
	a := syncTestApp(t)
	song := syncclient.ShareSong(syncTestTrack("remote"))
	a.privateCloud.pendingResume = &cloud.ProgressExtra{Song: song}
	a.privateCloud.pendingRemoteQueue = &cloud.QueueExtra{Songs: []cloud.Song{song}}
	a.markCloudRevoked()
	a.applyPendingRemoteQueueIfIdle()
	if a.privateCloud.pendingResume != nil || len(a.pl.Queue()) != 0 {
		t.Fatal("a revoked device applied a deferred queue or offered its seek position")
	}
}

func TestPolishCloudUnavailableSourceKeepsQueue(t *testing.T) {
	a := syncTestApp(t)
	a.sources.rev = 1 // Empty source catalog has finished loading.
	old := syncTestTrack("kept")
	if !a.pl.Restore(player.Session{Queue: []model.Track{old}, Order: []int{0}, Position: 4100}) {
		t.Fatal("seed paused session")
	}
	song := cloud.Song{Source: "uninstalled", Key: "7", Title: old.Name}
	a.applyRemoteQueue(cloud.QueueExtra{Songs: []cloud.Song{song}})
	if s, ok := a.pl.Session(); !ok || len(s.Queue) != 1 || s.Queue[0].SourceKey != old.SourceKey || s.Position != 4100 {
		t.Fatal("uninstalled source replaced local queue")
	}
	if a.confirmRemoteResume(cloud.ProgressExtra{Song: song, PositionMS: 123}) {
		t.Fatal("offered unavailable source for playback")
	}
}

func TestPolishCloudUnmatchedLocalIdentityKeepsPause(t *testing.T) {
	for _, source := range []string{"local", "legacy-id"} {
		t.Run(source, func(t *testing.T) {
			a := syncTestApp(t)
			old := syncTestTrack("kept")
			if !a.pl.Restore(player.Session{Queue: []model.Track{old}, Order: []int{0}, Position: 4100}) {
				t.Fatal("seed paused session")
			}
			song := cloud.Song{Source: source, Key: "ms:7", Title: old.Name}
			// A previously synced metadata-only row is not a playable file.
			a.library.likes.Tracks = []model.Track{{SourceID: source, SourceKey: song.Key, Name: song.Title}}
			a.applyRemoteQueue(cloud.QueueExtra{Songs: []cloud.Song{syncclient.ShareSong(old), song}, Index: 1})
			s, ok := a.pl.Session()
			if !ok || len(s.Queue) != 1 || s.Queue[0].SourceKey != old.SourceKey || s.Position != 4100 || a.pl.Playing() {
				t.Fatal("unavailable recording displaced the local queue")
			}
			if _, ok := a.cloudPlaybackTracks([]cloud.Song{song}, 0); ok {
				t.Fatal("accepted a placeholder for confirmation")
			}
		})
	}
}
