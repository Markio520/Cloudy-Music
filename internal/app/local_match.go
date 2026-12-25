package app

import (
	"os"
	"time"

	"github.com/Markio520/Cloudy-Music/internal/download"
	"github.com/Markio520/Cloudy-Music/internal/local"
	"github.com/Markio520/Cloudy-Music/internal/model"
)

// localIndex is what the player looks a NetEase song up in, to play it from
// a file the listener has rather than from the network (#84): the local
// music folders' files that say which NetEase song they are, by its ID, and
// with PreferLocal, every file of theirs that does not, by its title and
// first artist. The downloads' own are a.dl.files.
type localIndex struct {
	index *local.MatchIndex
}

// localCandidate is a file a song might be, and how long it plays.
type localCandidate = local.MatchCandidate

// localMatchSlack is how far apart a file and a song may run and still be
// taken for one another: a live take or a remix of the same name runs
// longer or shorter than that.
const localMatchSlack = local.MatchSlackMS

func trackFirstArtist(t model.Track) string {
	if len(t.Artists) > 0 {
		return t.Artists[0].Name
	}
	return ""
}

// noteLocalFiles builds the index again, after the library, the downloads
// or the setting changed. On the main thread; the player reads it on its
// own.
func (a *app) noteLocalFiles() {
	mi := local.NewMatchIndex(a.settings.PreferLocal)
	for _, it := range a.lib.items {
		mi.AddByID(it.Track.ID, it.Path)
	}
	if a.settings.PreferLocal {
		for _, it := range a.lib.items {
			mi.AddByName(it.Track.ID, it.Track.Name, trackFirstArtist(it.Track), it.Track.Duration, it.Path)
		}
		for _, it := range a.dl.items {
			mi.AddByName(it.Track.ID, it.Track.Name, trackFirstArtist(it.Track), it.Track.Duration, it.Path)
		}
	}
	for _, items := range [][]download.Item{a.lib.items, a.dl.items} {
		for _, it := range items {
			mi.AddSong(it.Track.Name, it.Track.ArtistNames(), it.Track.Duration, it.Path)
		}
	}
	a.localFiles.Store(&localIndex{index: mi})
}

// fileOfOtherDevice is the file here of a song that another device keeps as a
// file of its own. The song itself stays the other device's.
func (a *app) fileOfOtherDevice(t model.Track) string {
	if t.LocalPath != "" || t.SourceID != "device-file" && t.SourceID != "local" {
		return ""
	}
	idx, _ := a.localFiles.Load().(*localIndex)
	if idx == nil {
		return ""
	}
	return idx.index.LookupSong(t.Name, t.ArtistNames(), t.Duration)
}

// localFileFor is the file the song t plays from, or "" for the network: a
// download of it, a file of the local music folders that says it is the
// song, or, with PreferLocal, one by its title and first artist and as
// long. It is safe on any goroutine.
func (a *app) localFileFor(t model.Track) string {
	if path := a.downloadedFile(t); path != "" {
		return path
	}
	idx, _ := a.localFiles.Load().(*localIndex)
	if idx == nil || idx.index == nil {
		return ""
	}
	return idx.index.Lookup(t.ID, t.Name, trackFirstArtist(t), t.Duration)
}

// localMatchKey is a song's title and first artist, as a file's tags and
// NetEase may each write them: in any case, full-width or not, spaced
// anyhow. "" without either.
func localMatchKey(t model.Track) string {
	return local.MatchKey(t.Name, trackFirstArtist(t))
}

// localFold folds a name for matching.
func localFold(s string) string {
	return local.Fold(s)
}

// scanDownloadsSoon reads the download folder a while after the window
// opens, for the songs the listener put there since: they play from their
// files at once, the Downloads page not opened first (#84). Only a folder
// there already: none is made for it.
func (a *app) scanDownloadsSoon() {
	time.AfterFunc(6*time.Second, func() {
		a.post(func() {
			a.checkOrigins()
			if a.dl.loaded {
				return
			}
			if info, err := os.Stat(a.downloadFolder()); err == nil && info.IsDir() {
				a.loadDownloads(true)
			}
		})
	})
}
