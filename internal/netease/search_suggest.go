package netease

// Suggestions are what a search may be after, as its query is typed, in
// the order their kinds are shown. It suggests no users or podcasts.
type Suggestions struct {
	Songs     []Track
	Artists   []Artist
	Albums    []AlbumProfile
	Playlists []Playlist
	Order     []string // "songs", "artists", "albums" and "playlists"
}

func SearchSuggest(string) (Suggestions, error) { return Suggestions{}, errNoCatalog }
