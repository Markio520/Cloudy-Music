package app

import (
	"slices"

	"github.com/Markio520/Cloudy-Music/internal/model"
	"github.com/egoist/mygo/ui"
)

func (a *app) addAllMenu(b ui.Element, onDark bool, tracks []model.Track) {
	a.menuBelow(b, onDark, a.localAddMenu(slices.Clone(tracks)), nil)
}

func (a *app) playlistActions(tr *model.Track, pid int64) []menuAction {
	return a.localPlaylistActions(*tr)
}
