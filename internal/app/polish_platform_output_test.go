package app

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/audio"
)

func TestPolishPlatformOutputReservedLabels(t *testing.T) {
	outs := []audio.Output{
		{ID: "headset", Name: outputGone},
		{ID: "speaker", Name: outputGone},
		{ID: "monitor", Name: outputFollow},
	}
	for _, id := range []string{"unplugged", "headset", "speaker", "monitor", ""} {
		labels, ids, chosen := outputChoices(outs, id)
		at := slices.Index(labels, chosen)
		if at < 0 || ids[at] != id || (chosen == outputGone) != (id == "unplugged") {
			t.Errorf("selected %q resolved incorrectly: chosen %q, labels %v, ids %v", id, chosen, labels, ids)
		}
	}
}
