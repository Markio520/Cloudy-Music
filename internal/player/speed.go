package player

import (
	"io"
	"sync"
	"time"

	"github.com/egoist/mygo/audio"

	"github.com/Markio520/Cloudy-Music/internal/model"
)

// playerDecoder bridges a track's deck to an audio.Player so that rebuilding
// the audio.Player (e.g. on podcast speed changes) can detach the old player
// without closing the underlying stream/layer or racing on concurrent reads,
// and synchronous error shutdown can wait until the decode goroutine finishes
// releasing the underlying decoder.
type playerDecoder struct {
	mu        sync.Mutex
	d         audio.Decoder
	owned     bool
	detached  bool
	closed    chan struct{}
	closeOnce sync.Once
}

func newPlayerDecoder(d audio.Decoder) *playerDecoder {
	return &playerDecoder{
		d:      d,
		owned:  true,
		closed: make(chan struct{}),
	}
}

func (pd *playerDecoder) SampleRate() int { return pd.d.SampleRate() }
func (pd *playerDecoder) Channels() int   { return pd.d.Channels() }
func (pd *playerDecoder) Len() int64      { return pd.d.Len() }

func (pd *playerDecoder) Read(dst []float32) (int, error) {
	pd.mu.Lock()
	defer pd.mu.Unlock()
	if pd.detached {
		return 0, io.EOF
	}
	return pd.d.Read(dst)
}

func (pd *playerDecoder) SetPosition(frame int64) error {
	pd.mu.Lock()
	defer pd.mu.Unlock()
	if pd.detached {
		return nil
	}
	return pd.d.SetPosition(frame)
}

// detach waits for any active Read/SetPosition to finish and disowns the
// underlying decoder so closing the old audio.Player will not close it.
func (pd *playerDecoder) detach() {
	pd.mu.Lock()
	pd.detached = true
	pd.owned = false
	pd.mu.Unlock()
}

func (pd *playerDecoder) Close() error {
	var err error
	pd.closeOnce.Do(func() {
		pd.mu.Lock()
		owned := pd.owned
		pd.detached = true
		pd.mu.Unlock()
		if owned {
			if c, ok := pd.d.(io.Closer); ok {
				err = c.Close()
			}
		}
		close(pd.closed)
	})
	return err
}

// speedOf is how fast t plays: an episode at PodcastSpeed, a song as it is.
func (p *Player) speedOf(t *model.Track) float64 {
	if t == nil || t.ProgramID == 0 || p.PodcastSpeed <= 0 {
		return 1
	}
	return min(max(p.PodcastSpeed, 0.5), 3)
}

// speed is how fast the track playing plays.
func (p *Player) speed() float64 {
	if p.curSpeed <= 0 {
		return 1
	}
	return p.curSpeed
}

// heard is where in what plays a moment t of the track is: sooner at a
// speed above one.
func (p *Player) heard(t time.Duration) time.Duration {
	return time.Duration(float64(t) / p.speed())
}

// streamDuration returns the playing stream's length in source time (1x),
// or 0 if unknown.
func (p *Player) streamDuration() time.Duration {
	if p.stream != nil {
		if n, rate := p.stream.Len(), p.stream.SampleRate(); n >= 0 && rate > 0 {
			return time.Duration(float64(n) * float64(time.Second) / float64(rate))
		}
	}
	if p.out != nil {
		if d := p.out.Duration(); d > 0 {
			return time.Duration(float64(d) * p.speed())
		}
	}
	return 0
}

// Speed returns how fast the track playing plays.
func (p *Player) Speed() float64 { return p.speed() }

// SetPodcastSpeed has episodes play at speed, the one playing too, from
// where it is.
func (p *Player) SetPodcastSpeed(speed float64) {
	p.PodcastSpeed = speed
	if p.out == nil || p.stretcher == nil || p.track == nil || p.deck == nil {
		return
	}
	next := p.speedOf(p.track)
	if next == p.speed() {
		return
	}
	at := p.Position()
	if p.seeking {
		p.seekGen++
		p.seeking = false
	}
	wasPlaying := p.playing
	level, _ := p.fade.detach()
	if p.watchDone != nil {
		close(p.watchDone)
		p.watchDone = nil
	}
	if p.stream != nil {
		if dl, _ := p.stream.source(); dl != nil {
			dl.hurry()
		}
	}
	oldOut, oldDec := p.out, p.outDec
	if oldDec != nil {
		oldDec.detach()
	}
	oldOut.Pause()
	oldOut.Close()

	p.stretcher.setSpeedNow(next)
	p.curSpeed = next

	pd := newPlayerDecoder(p.deck)
	out := audio.NewPlayer(pd)
	p.out, p.outDec = out, pd
	p.fade.attach(out, level)
	p.applyGain()

	gen := p.gen
	checked, _ := p.stream.(*checkedStream)
	out.OnEnd(func() {
		p.post(func() {
			if gen == p.gen && p.out == out {
				p.finish(checked)
			}
		})
	})
	p.watchDone = make(chan struct{})
	p.watchEnd(gen, out, p.heard(p.track.Length()), p.watchDone)

	// The seek applies the speed: frames of what plays count from the
	// start at the speed now, against the rebuilt player's updated length.
	out.Seek(p.heard(at))
	if wasPlaying {
		out.Play()
		if level < 1 {
			p.fade.fade(1, fadeIn, nil)
		}
	}
	p.sync()
}

// tellListened tells Listened how long the track playing was listened to, once a
// load: as it ends, or as the listener moves on.
func (p *Player) tellListened(ended bool) {
	if p.Listened == nil || p.track == nil || p.out == nil || p.heardGen == p.gen {
		return
	}
	p.heardGen = p.gen
	p.Listened(*p.track, p.Position(), ended)
}
