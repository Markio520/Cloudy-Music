package player

import (
	"runtime"
	"testing"
	"time"
	"weak"

	"github.com/egoist/mygo/audio"
)

// A closed MyGo output must be collectible while Cloudy and the audio
// cleanup registry are still alive. No audio device needs to be opened.
func TestReplacedOutputIsCollectible(t *testing.T) {
	p := &Player{}
	var retired []weak.Pointer[audio.Player]
	for range 6 {
		pd := newPlayerDecoder(&sineDecoder{n: 8000})
		p.outDec = pd
		p.out = audio.NewPlayer(pd)
		p.watchOutputEnd(p.gen, pd, nil)
		retired = append(retired, weak.Make(p.out))
		p.out.Close()
		p.out, p.outDec = nil, nil
	}
	defer runtime.KeepAlive(p)
	deadline := time.Now().Add(4 * time.Second)
	for {
		runtime.GC()
		retained := 0
		for _, old := range retired {
			if old.Value() != nil {
				retained++
			}
		}
		if retained == 0 {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("%d closed outputs still reachable", retained)
		}
		time.Sleep(20 * time.Millisecond)
	}
}
