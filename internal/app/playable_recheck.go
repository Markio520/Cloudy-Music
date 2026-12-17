package app

import "github.com/Markio520/Cloudy-Music/internal/model"

// Unavailable legacy entries can only fall back through configured sources.
func (a *app) playGrey(tracks []model.Track, i int, play func()) {
	if i >= 0 && i < len(tracks) && (tracks[i].Playable() || a.pl.CanFallback(tracks[i])) {
		play()
		return
	}
	a.say("unplayable", "这首歌暂时无法播放，请检查音源")
}
