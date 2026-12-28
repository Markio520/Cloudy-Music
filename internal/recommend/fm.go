package recommend

import (
	"context"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/Markio520/Cloudy-Music/internal/model"
)

// FMStatus classifies the presentation state of Private FM, cleanly
// separating ready playback, background loading, source error, session
// exhaustion, and an empty library.
type FMStatus int

const (
	FMStatusEmpty FMStatus = iota
	FMStatusReady
	FMStatusLoading
	FMStatusError
	FMStatusExhausted
)

// FMState holds the UI-independent business state machine for Private FM:
// candidate queue, session seen history, player-following state, exhaustion,
// and async search generation/cancellation token.
type FMState struct {
	Queue       []model.Track
	Index       int
	Seen        map[string]bool
	Active      bool
	PlayerQueue []model.Track
	Exhausted   bool
	Searching   bool
	Err         string
	Cancel      context.CancelFunc
	Gen         int
	LastQueryAt time.Time
	LastLibRev  int
	LastSrcRev  int
	LastDislike int
}

// FMEnsureInput supplies the current library/source revisions, player snapshot,
// and daily recommendation inputs used when FMState needs to refresh candidates.
type FMEnsureInput struct {
	// Daily provides candidate pools and preferences. When BuildDaily is non-nil,
	// BuildDaily is invoked lazily only when the FM queue is stale or depleted.
	Daily          DailyInput
	BuildDaily     func() DailyInput
	DislikeCount   int
	HasDislikeInfo bool
	DislikedTracks []string
	LibRev         int
	SrcRev         int
	PlayerQueue    []model.Track
	PlayerCurrent  *model.Track
}

// Status returns the current FMStatus given external loading indicators.
func (f *FMState) Status(sourcesLoading, catalogListing bool) FMStatus {
	if !f.Exhausted && f.Index >= 0 && f.Index < len(f.Queue) {
		return FMStatusReady
	}
	if f.Searching || sourcesLoading || (catalogListing && len(f.Seen) == 0) {
		return FMStatusLoading
	}
	if f.Err != "" {
		return FMStatusError
	}
	if f.Exhausted && len(f.Seen) > 0 {
		return FMStatusExhausted
	}
	return FMStatusEmpty
}

// CancelSearch advances the search generation token and cancels any in-flight
// catalog fetch so late callbacks are ignored.
func (f *FMState) CancelSearch() {
	f.Gen++
	if f.Cancel != nil {
		f.Cancel()
		f.Cancel = nil
	}
	f.Searching = false
}

// SourcesChanged reacts to a custom source configuration change.
// A local-only FM queue continues following the player, whereas a mixed or
// remote queue detaches rather than following retired remote tracks.
func (f *FMState) SourcesChanged() {
	f.CancelSearch()
	f.LastQueryAt = time.Time{}
	for _, track := range f.PlayerQueue {
		if track.LocalPath == "" {
			f.Active, f.PlayerQueue = false, nil
			break
		}
	}
	if f.Index >= 0 && f.Index < len(f.Queue) && f.Queue[f.Index].LocalPath != "" {
		f.Queue = []model.Track{f.Queue[f.Index]}
	} else {
		f.Queue = nil
	}
	f.Index, f.Exhausted = 0, false
}

// StartFollowing marks the FM state as actively following the player queue
// starting from the current index and returns a cloned slice to load into the player.
func (f *FMState) StartFollowing() []model.Track {
	if f.Index < 0 || f.Index >= len(f.Queue) {
		return nil
	}
	tracks := slices.Clone(f.Queue[f.Index:])
	f.Active = true
	f.PlayerQueue = slices.Clone(tracks)
	return tracks
}

// IsFollowing reports whether playerQueue still matches the active FM queue.
// If the player switched to a normal queue, FM stops following and clears Active.
func (f *FMState) IsFollowing(playerQueue []model.Track) bool {
	if !f.Active || len(f.PlayerQueue) == 0 {
		return false
	}
	if len(playerQueue) != len(f.PlayerQueue) {
		f.Active = false
		f.PlayerQueue = nil
		return false
	}
	for i := range playerQueue {
		if !playerQueue[i].SameRecording(&f.PlayerQueue[i]) {
			f.Active = false
			f.PlayerQueue = nil
			return false
		}
	}
	return true
}

// MarkSeen records all identity keys and the recording key of t in the session
// seen map so it is not repeated during the current FM session.
func (f *FMState) MarkSeen(t model.Track) {
	if f.Seen == nil {
		f.Seen = make(map[string]bool)
	}
	for _, k := range t.IdentityKeys() {
		f.Seen[k] = true
	}
	f.Seen[TrackRecKey(&t)] = true
}

// Candidates ranks the next FM candidate pool using the FM day offset and
// excluding tracks already seen in this session.
func (f *FMState) Candidates(in DailyInput, seedOffset int) []model.Track {
	opts := in
	if opts.Day == 0 && !opts.Now.IsZero() {
		opts.Day = DailySeed(opts.Now)
	}
	opts.Day += 17 + seedOffset
	opts.ExcludeKeys = f.Seen
	if len(in.ExcludeKeys) > 0 {
		opts.ExcludeKeys = maps.Clone(in.ExcludeKeys)
		maps.Copy(opts.ExcludeKeys, f.Seen)
	}
	if opts.Limit <= 0 {
		opts.Limit = 40
	}
	return RankDailyTracks(opts)
}

// SyncWithPlayer advances the FM index when the player is actively following
// the FM queue and has moved forward to a later track. A paused or playing
// non-FM queue never consumes FM candidates.
func (f *FMState) SyncWithPlayer(playerQueue []model.Track, current *model.Track) bool {
	if f.Exhausted || len(f.Queue) == 0 || !f.IsFollowing(playerQueue) {
		return false
	}
	if current == nil {
		return false
	}
	if f.Index >= 0 && f.Index < len(f.Queue) && f.Queue[f.Index].SameRecording(current) {
		return false
	}
	for i := f.Index + 1; i < len(f.Queue); i++ {
		if f.Queue[i].SameRecording(current) {
			for j := f.Index; j < i; j++ {
				f.MarkSeen(f.Queue[j])
			}
			f.Index = i
			return true
		}
	}
	return false
}

// dislikeDigest computes a non-negative 31-bit content hash of the dislike
// lists so same-length replacements (e.g. capped at maxDisliked) still trigger
// an FM queue refresh, while 0 represents empty dislikes and -1 remains the
// explicit invalidation sentinel.
func dislikeDigest(in FMEnsureInput) int {
	tracks := in.Daily.DislikedTracks
	artists := in.Daily.DislikedArtists
	count := len(tracks) + len(artists)
	if in.HasDislikeInfo {
		tracks = in.DislikedTracks
		count = in.DislikeCount
	}
	if count == 0 && len(tracks) == 0 && len(artists) == 0 {
		return 0
	}
	h := uint64(14695981039346656037)
	mix := func(s string) {
		for i := 0; i < len(s); i++ {
			h ^= uint64(s[i])
			h *= 1099511628211
		}
		h ^= 0xff
		h *= 1099511628211
	}
	h ^= uint64(count)
	h *= 1099511628211
	for _, s := range tracks {
		mix(s)
	}
	h ^= 0xfe
	h *= 1099511628211
	for _, s := range artists {
		mix(s)
	}
	d := int(h & 0x7fffffff)
	if d == 0 {
		d = 1
	}
	return d
}

// queueSuffixMatches reports whether next matches the trailing suffix of
// playerQueue (starting from the currently playing track).
func queueSuffixMatches(playerQueue, next []model.Track) bool {
	if len(next) == 0 || len(playerQueue) < len(next) {
		return false
	}
	start := len(playerQueue) - len(next)
	for i := range next {
		if !playerQueue[start+i].SameRecording(&next[i]) {
			return false
		}
	}
	return true
}

// Ensure synchronizes with the player and refreshes the FM candidate queue
// whenever library, source, or dislike state changed or the queue is depleted.
// It returns true if the candidate pool is exhausted and the caller may try
// a bounded remote catalog search.
func (f *FMState) Ensure(in FMEnsureInput) (needSearch bool) {
	f.SyncWithPlayer(in.PlayerQueue, in.PlayerCurrent)
	dislikedTracks := in.Daily.DislikedTracks
	if in.HasDislikeInfo {
		dislikedTracks = in.DislikedTracks
	}
	digest := dislikeDigest(in)
	dislikeChanged := f.LastDislike != digest
	stale := f.LastLibRev != in.LibRev || f.LastSrcRev != in.SrcRev || dislikeChanged
	if f.Queue == nil && !f.Exhausted {
		stale = true
	}
	if !stale {
		if f.Index < len(f.Queue) {
			return false
		}
		if f.Exhausted {
			return true
		}
	}
	// Preserve the currently displayed/playing FM track when only library/source
	// metadata changed (e.g., user liked the current track) and it isn't disliked.
	var keepCurrent *model.Track
	if !dislikeChanged && f.Index >= 0 && f.Index < len(f.Queue) {
		cand := f.Queue[f.Index]
		if !slices.Contains(dislikedTracks, TrackRecKey(&cand)) {
			keepCurrent = &cand
		}
	}
	f.LastLibRev = in.LibRev
	f.LastSrcRev = in.SrcRev
	f.LastDislike = digest
	daily := in.Daily
	if in.BuildDaily != nil {
		daily = in.BuildDaily()
	}
	next := f.Candidates(daily, f.Gen)
	if keepCurrent != nil && IsPlayableCandidate(keepCurrent, daily.EnabledSources, daily.StrictLossless) &&
		!hasAnyKey(daily.ExcludeKeys, keepCurrent.IdentityKeys()) && !daily.ExcludeKeys[TrackRecKey(keepCurrent)] {
		currentKey := TrackRecKey(keepCurrent)
		filtered := make([]model.Track, 0, len(next)+1)
		filtered = append(filtered, *keepCurrent)
		for _, tr := range next {
			if !tr.SameRecording(keepCurrent) && TrackRecKey(&tr) != currentKey {
				filtered = append(filtered, tr)
			}
		}
		next = filtered
	}
	if f.Active {
		if keepCurrent == nil || len(next) == 0 || !next[0].SameRecording(keepCurrent) || !queueSuffixMatches(f.PlayerQueue, next) {
			f.Active = false
			f.PlayerQueue = nil
		}
	}
	f.Queue = next
	f.Index = 0
	f.Exhausted = len(next) == 0
	return f.Exhausted
}

// Current returns the currently selected FM track, or nil when exhausted or empty.
func (f *FMState) Current() *model.Track {
	if f.Exhausted || f.Index < 0 || f.Index >= len(f.Queue) {
		return nil
	}
	return &f.Queue[f.Index]
}

// Upcoming returns up to max tracks after the current FM track (all remaining
// tracks when max <= 0).
func (f *FMState) Upcoming(max int) []model.Track {
	if f.Exhausted || f.Index < 0 || f.Index+1 >= len(f.Queue) {
		return nil
	}
	rest := f.Queue[f.Index+1:]
	if max > 0 && len(rest) > max {
		return rest[:max]
	}
	return rest
}

// PlayCurrent resolves a Play/Pause action on the current FM track.
// If the player is already following FM on the current track, toggle is true.
// Otherwise the current track is marked seen and the remaining FM queue is
// returned for playback.
func (f *FMState) PlayCurrent(playerQueue []model.Track, playerCurrent *model.Track) (toggle bool, tracks []model.Track) {
	cur := f.Current()
	if cur == nil {
		return false, nil
	}
	if f.IsFollowing(playerQueue) && playerCurrent != nil && playerCurrent.SameRecording(cur) {
		return true, nil
	}
	f.MarkSeen(*cur)
	return false, f.StartFollowing()
}

// Next marks the current track seen, advances to the next candidate (refreshing
// via Ensure if the current queue reached the end), and returns the queue slice
// to play along with whether a remote search is warranted.
func (f *FMState) Next(in FMEnsureInput) (tracks []model.Track, needSearch bool) {
	needSearch = f.Ensure(in)
	cur := f.Current()
	if cur == nil {
		return nil, needSearch
	}
	f.MarkSeen(*cur)
	f.Index++
	if f.Index >= len(f.Queue) {
		f.LastLibRev = -1
		needSearch = f.Ensure(in)
	}
	if f.Current() != nil {
		return f.StartFollowing(), needSearch
	}
	return nil, needSearch
}

// JumpTo marks skipped tracks and the target track seen, moves the index to idx,
// and returns the queue slice to play.
func (f *FMState) JumpTo(idx int) []model.Track {
	if f.Exhausted || idx < 0 || idx >= len(f.Queue) {
		return nil
	}
	for j := f.Index; j < idx; j++ {
		if j >= 0 && j < len(f.Queue) {
			f.MarkSeen(f.Queue[j])
		}
	}
	f.Index = idx
	f.MarkSeen(f.Queue[idx])
	return f.StartFollowing()
}

// DislikeCurrent marks the current track seen, appends its recording key to
// dislikedTracks (capped at maxDisliked when > 0), and invalidates LastDislike
// so the next Ensure re-ranks without it.
func (f *FMState) DislikeCurrent(dislikedTracks []string, maxDisliked int) (updated []string, recKey string, added bool) {
	cur := f.Current()
	if cur == nil {
		return dislikedTracks, "", false
	}
	f.MarkSeen(*cur)
	recKey = TrackRecKey(cur)
	updated = dislikedTracks
	if !slices.Contains(updated, recKey) {
		updated = append(updated, recKey)
		added = true
		if maxDisliked > 0 && len(updated) > maxDisliked {
			updated = updated[len(updated)-maxDisliked:]
		}
	}
	f.LastDislike = -1
	return updated, recKey, added
}

// LessArtistCurrent marks the current track seen, records its primary artist's
// normalized name into dislikedArtists if not already present, and invalidates
// LastDislike/LastLibRev so the next Ensure re-ranks immediately.
func (f *FMState) LessArtistCurrent(dislikedArtists []string) (updated []string, artistNorm, artistLabel string, added bool) {
	cur := f.Current()
	if cur == nil {
		return dislikedArtists, "", "", false
	}
	f.MarkSeen(*cur)
	updated = dislikedArtists
	if len(cur.Artists) > 0 {
		artistLabel = strings.TrimSpace(cur.Artists[0].Name)
		name := NormText(artistLabel)
		if name != "" && !slices.Contains(updated, name) {
			updated = append(updated, name)
			artistNorm = name
			added = true
		}
	}
	f.LastDislike = -1
	f.LastLibRev = -1
	return updated, artistNorm, artistLabel, added
}

// ResetSession clears session seen history, detaches following, cancels any
// in-flight search, clears errors/exhaustion, and marks the queue stale.
func (f *FMState) ResetSession() {
	f.Seen = make(map[string]bool)
	f.Active = false
	f.PlayerQueue = nil
	f.Exhausted = false
	f.Err = ""
	f.CancelSearch()
	f.LastLibRev = -1
}

// Retry clears error/exhaustion and search cooldown so the next Ensure retries.
func (f *FMState) Retry() {
	f.Err = ""
	f.Exhausted = false
	f.LastQueryAt = time.Time{}
	f.LastLibRev = -1
}

// CanStartSearch reports whether a bounded remote catalog search is allowed
// at now given the minimum cooldown duration.
func (f *FMState) CanStartSearch(now time.Time, cooldown time.Duration) bool {
	if f.Searching {
		return false
	}
	if !f.LastQueryAt.IsZero() && now.Sub(f.LastQueryAt) < cooldown {
		return false
	}
	return true
}

// BeginSearch transitions into the searching state, cancels any prior in-flight
// search context, stores cancel, and returns the new search generation token.
func (f *FMState) BeginSearch(now time.Time, cancel context.CancelFunc) int {
	if f.Cancel != nil {
		f.Cancel()
	}
	f.Searching = true
	f.Err = ""
	f.LastQueryAt = now
	f.Gen++
	f.Cancel = cancel
	return f.Gen
}

// FinishSearch completes an async search for gen. It returns false if gen is
// stale (canceled or superseded by a newer search).
func (f *FMState) FinishSearch(gen int, errMsg string) bool {
	if f.Gen != gen {
		return false
	}
	f.Searching = false
	f.Cancel = nil
	f.Err = errMsg
	return true
}

// PickSearchArtist returns the first usable primary artist name from likes for
// bounded remote catalog expansion, or "" if none is available.
func PickSearchArtist(likes []model.Track) string {
	for _, tr := range likes {
		if len(tr.Artists) > 0 {
			name := strings.TrimSpace(tr.Artists[0].Name)
			if name != "" && name != "未知歌手" {
				return name
			}
		}
	}
	return ""
}

// MergeCatalogTracks appends tracks from incoming that are not already present
// in existing (matched by IdentityKeys), returning the updated slice and
// whether any new track was added.
func MergeCatalogTracks(existing, incoming []model.Track) ([]model.Track, bool) {
	if len(incoming) == 0 {
		return existing, false
	}
	seen := make(map[string]bool, len(existing))
	for i := range existing {
		markIdentity(seen, &existing[i])
	}
	out := existing
	added := false
	for _, tr := range incoming {
		if !identitySeen(seen, &tr) {
			markIdentity(seen, &tr)
			out = append(out, tr)
			added = true
		}
	}
	return out, added
}
