package app

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	_ "image/png"
	"math"
	"slices"
	"sync"
	"time"
	"weak"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	xdraw "golang.org/x/image/draw"
	_ "golang.org/x/image/webp"

	coverfile "github.com/Markio520/Cloudy-Music/internal/cover"
	"github.com/Markio520/Cloudy-Music/internal/scene"
)

// artwork is a cover, decoded and ready to draw, with what the player
// derives from it: its color, and a blurred copy to fill a backdrop.
type artwork struct {
	bmp      *ui.Bitmap
	backdrop *ui.Bitmap
	tint     ui.Color // the cover's most vivid color
	// light is how light the cover is on the whole, 0 black to 1 white,
	// for a cover with a backdrop: a dark one is lifted on a light page.
	light float32
	// palette is what the cover is made of, its ground first
	// (coverPalette), for Now Playing's covers, which have a backdrop.
	palette []ui.Color
	// scene is what 换景 sees of it, for a cover with a backdrop.
	scene   scene.Cover
	failed  bool
	retryAt time.Time // a failed request can be tried again after this time
	used    time.Time // when it was last asked for
	size    int       // the bytes it keeps: its data, and the backdrop's pixels
}

// artCache loads covers on goroutines and keeps them, up to artLimit
// bytes: their pixels on the GPU while they show, and on the CPU only
// their data, which takes a fraction of the pixels. Its methods run on
// the main thread; post runs a function there.
type artCache struct {
	art map[string]*artwork
	// gone are the covers dropped, for as long as something else holds
	// them: Now Playing keeps the cover it shows, which comes back as it
	// was rather than loading again.
	gone  map[string]weak.Pointer[artwork]
	busy  map[string]bool
	queue artQueue
	load  func(disk *artDisk, url string, backdrop bool) (*artwork, error)
	post  func(func())
	ready func(url string, backdrop bool)
	now   func() time.Time
	size  int // the bytes the covers in art keep
	limit int
	// adds counts the covers put in, for sweepGone to look now and then.
	adds int
	// disk keeps the bytes fetched, for them to come back without the
	// network (art_disk.go); nil keeps none.
	disk *artDisk

	releaseMu    sync.Mutex
	releaseQueue []artReleaseItem
	releaseTimer *time.Timer
}

type artReleaseItem struct {
	bmp *ui.Bitmap
	at  time.Time
}

// artLimit is how many bytes of covers the cache keeps. A cover keeps its
// data, some 50–100 KB for Now Playing's and a few for a row's, so this
// is still a thousand or more: going back to a page shows its covers as
// they were rather than loading them again. Hidden to the tray, the cache
// keeps only hiddenArtLimit (see releaseHidden).
const (
	artLimit        = 32 << 20
	failedArtWeight = 1024 // virtual weight so failed entries still count toward eviction
	maxArtEntries   = 4096 // cap map cardinality even for tiny/failed items
)

func newArtCache(post func(func())) *artCache {
	return &artCache{art: map[string]*artwork{}, gone: map[string]weak.Pointer[artwork]{}, busy: map[string]bool{}, load: loadArtVia, post: post, now: time.Now, limit: artLimit}
}

// add keeps a cover, and drops those asked for least recently once the
// covers take more than the limit, down to three quarters of it, so that
// it sorts them seldom. Those showing were asked for last, and stay.
func (c *artCache) add(key string, a *artwork) {
	// The covers let go of are swept now and then, not only once the cache
	// is over its limit: browsing for hours leaves thousands of them.
	if c.adds++; c.adds%32 == 0 {
		c.sweepGone()
	}
	if old, ok := c.art[key]; ok {
		c.size -= old.size
	}
	c.art[key] = a
	c.size += a.size
	if c.size > c.limit {
		c.trim(c.limit * 3 / 4)
		return
	}
	if c.limit > 0 && len(c.art) > maxArtEntries {
		c.trimEntries(maxArtEntries * 3 / 4)
	}
}

// trim drops the covers asked for least recently until those kept take
// no more than target bytes.
func (c *artCache) trim(target int) {
	c.sweepGone()
	keys := make([]string, 0, len(c.art))
	for key := range c.art {
		keys = append(keys, key)
	}
	slices.SortFunc(keys, func(x, y string) int { return c.art[x].used.Compare(c.art[y].used) })
	for _, key := range keys {
		if c.size <= target {
			break
		}
		a := c.art[key]
		delete(c.art, key)
		c.size -= a.size
		if !a.failed {
			c.gone[key] = weak.Make(a)
		}
	}
}

// trimEntries evicts the least recently used entries down to maxCount items.
func (c *artCache) trimEntries(maxCount int) {
	c.sweepGone()
	if len(c.art) <= maxCount {
		return
	}
	keys := make([]string, 0, len(c.art))
	for key := range c.art {
		keys = append(keys, key)
	}
	slices.SortFunc(keys, func(x, y string) int { return c.art[x].used.Compare(c.art[y].used) })
	for _, key := range keys {
		if len(c.art) <= maxCount {
			break
		}
		a := c.art[key]
		delete(c.art, key)
		c.size -= a.size
		if !a.failed {
			c.gone[key] = weak.Make(a)
		}
	}
}

// sweepGone drops the covers let go of that nothing holds any more.
func (c *artCache) sweepGone() {
	for key, p := range c.gone {
		if p.Value() == nil {
			delete(c.gone, key)
		}
	}
}

// letGo stops keeping the covers at keys, as the view that asked for them
// goes: they stay found only while something else still holds them.
func (c *artCache) letGo(keys map[string]bool) {
	for key := range keys {
		if a, ok := c.art[key]; ok {
			delete(c.art, key)
			c.size -= a.size
			c.gone[key] = weak.Make(a)
		}
	}
}

// peek returns the cover at url if it is here, without asking for it.
func (c *artCache) peek(url string) *artwork {
	if a, ok := c.art[url]; ok {
		a.used = c.now()
		return a
	}
	return c.gone[url].Value()
}

// get returns the cover at url, or nil while it loads.
func (c *artCache) get(url string, backdrop bool) *artwork {
	if url == "" {
		return nil
	}
	key := url
	if backdrop {
		key += "#backdrop"
	}
	now := c.now()
	if a, ok := c.art[key]; ok {
		if !a.failed || now.Before(a.retryAt) {
			a.used = now
			return a
		}
		delete(c.art, key)
		c.size -= a.size
	}
	if a := c.gone[key].Value(); a != nil {
		delete(c.gone, key)
		if !a.failed || now.Before(a.retryAt) {
			a.used = now
			c.add(key, a)
			return a
		}
	}
	if c.busy[key] {
		c.queue.again(key, now)
		return nil
	}
	c.busy[key] = true
	dropped, start := c.queue.push(artAsk{key: key, url: url, backdrop: backdrop, at: now})
	if dropped != "" {
		delete(c.busy, dropped)
	}
	if start {
		go func() {
			for {
				ask, ok := c.queue.next()
				if !ok {
					return
				}
				c.loadAsked(ask)
			}
		}()
	}
	return nil
}

// loadAsked loads a cover asked for, off the main thread.
func (c *artCache) loadAsked(ask artAsk) {
	a, err := c.load(c.disk, ask.url, ask.backdrop)
	c.post(func() {
		delete(c.busy, ask.key)
		if err != nil {
			now := c.now()
			c.add(ask.key, &artwork{failed: true, used: now, retryAt: now.Add(artRetry), size: failedArtWeight})
			return
		}
		a.used = c.now()
		c.add(ask.key, a)
		if c.ready != nil {
			c.ready(ask.url, ask.backdrop)
		}
		// Shown by the frame post draws, the cover drops its pixels,
		// which its data decodes again if they are needed.
		c.scheduleRelease(a.bmp)
	})
}

func (c *artCache) scheduleRelease(bmp *ui.Bitmap) {
	if bmp == nil {
		return
	}
	due := c.now().Add(artRelease)
	c.releaseMu.Lock()
	c.releaseQueue = append(c.releaseQueue, artReleaseItem{bmp: bmp, at: due})
	if c.releaseTimer == nil {
		c.releaseTimer = time.AfterFunc(artRelease, func() {
			mygo.RunOnMain(c.flushReleases)
		})
	}
	c.releaseMu.Unlock()
}

func (c *artCache) flushReleases() {
	now := c.now()
	c.releaseMu.Lock()
	var due []*ui.Bitmap
	var nextWait time.Duration
	n := 0
	for _, item := range c.releaseQueue {
		if !item.at.After(now) {
			due = append(due, item.bmp)
		} else {
			c.releaseQueue[n] = item
			n++
			if wait := item.at.Sub(now); nextWait == 0 || wait < nextWait {
				nextWait = wait
			}
		}
	}
	clear(c.releaseQueue[n:])
	c.releaseQueue = c.releaseQueue[:n]
	if n > 0 {
		if nextWait < 50*time.Millisecond {
			nextWait = 50 * time.Millisecond
		}
		c.releaseTimer = time.AfterFunc(nextWait, func() {
			mygo.RunOnMain(c.flushReleases)
		})
	} else {
		c.releaseTimer = nil
	}
	c.releaseMu.Unlock()
	for _, bmp := range due {
		bmp.ReleasePixels()
	}
}

func (c *artCache) stop() {
	c.releaseMu.Lock()
	if c.releaseTimer != nil {
		c.releaseTimer.Stop()
		c.releaseTimer = nil
	}
	clear(c.releaseQueue)
	c.releaseQueue = nil
	c.releaseMu.Unlock()
}

const (
	artWorkers = 8 // covers loading at once
	// artWaiting is how many covers wait at most, more than a window shows:
	// those asked for longest ago have scrolled away, and are asked for
	// again if they come back.
	artWaiting = 128
	// artTogether is how close covers are asked for to be of one frame,
	// which loads them in the order it lists them.
	artTogether = 50 * time.Millisecond
)

// artAsk is a cover waiting to load.
type artAsk struct {
	key, url string
	backdrop bool
	at       time.Time // when a frame last asked for it
}

// artQueue holds the covers waiting to load, those asked for last at the
// end: they load first, being the ones on screen.
type artQueue struct {
	mu      sync.Mutex
	waiting []artAsk
	running int
}

// push adds a cover, and says which waiting one it dropped for it, if any,
// and whether to start another worker.
func (q *artQueue) push(ask artAsk) (dropped string, start bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.waiting = append(q.waiting, ask)
	if len(q.waiting) > artWaiting {
		dropped = q.waiting[0].key
		q.waiting = slices.Delete(q.waiting, 0, 1)
	}
	if q.running < artWorkers {
		q.running++
		start = true
	}
	return dropped, start
}

// again notes that a frame still asks for the cover of key.
func (q *artQueue) again(key string, now time.Time) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if i := slices.IndexFunc(q.waiting, func(a artAsk) bool { return a.key == key }); i >= 0 {
		ask := q.waiting[i]
		ask.at = now
		q.waiting = append(slices.Delete(q.waiting, i, i+1), ask)
	}
}

// next takes the cover to load next, or ends the worker asking.
func (q *artQueue) next() (artAsk, bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	i := len(q.waiting) - 1
	if i < 0 {
		q.running--
		return artAsk{}, false
	}
	for last := q.waiting[i].at; i > 0 && last.Sub(q.waiting[i-1].at) < artTogether; {
		i--
	}
	ask := q.waiting[i]
	q.waiting = slices.Delete(q.waiting, i, i+1)
	return ask, true
}

// artRelease is how long a cover keeps its pixels once loaded: past the
// frame that first shows it, and the smaller copies it shows from there.
// Longer, a fast scroll through a long list keeps megabytes of pixels.
const artRelease = time.Second

// Failed covers retry after a short backoff, rather than remaining blank
// until restart or making a new request on every frame while offline.
const artRetry = 30 * time.Second

func loadArtVia(disk *artDisk, url string, backdrop bool) (*artwork, error) {
	if b, kept := disk.read(url); kept {
		if a, err := artOf(b, url, backdrop); err == nil {
			return a, nil
		}
	}
	// Retry a damaged disk entry through the configured provider. Replace
	// it only after a successful full decode.
	b, err := coverfile.Fetch(url)
	if err != nil {
		return nil, err
	}
	a, err := artOf(b, url, backdrop)
	if err == nil {
		disk.write(url, b)
	}
	return a, err
}

// A small compressed JPEG can expand into tens of MB. Keep the existing
// eight fetch workers for small covers, but avoid eight concurrent full-size
// decodes. A normal 8K square album scan still fits the pixel safety limit.
const maxArtworkPixels = 8192 * 8192

func reserveArtwork(b []byte, _ int) (func(), error) {
	_, release, err := reserveArtworkStill(stillCover(b))
	return release, err
}

func reserveArtworkStill(still []byte) (image.Config, func(), error) {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(still))
	if err != nil {
		return image.Config{}, nil, err
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > maxArtworkPixels/cfg.Height {
		return image.Config{}, nil, errors.New("cover exceeds pixel limit")
	}
	release, err := coverfile.ReserveLarge(context.Background(), cfg.Width*cfg.Height)
	if err != nil {
		return image.Config{}, nil, err
	}
	return cfg, release, nil
}

// artOf makes the artwork of b, the bytes of the picture at url.
func artOf(b []byte, url string, backdrop bool) (*artwork, error) {
	_, n := coverfile.LocalSize(url)
	still := stillCover(b)
	cfg, release, err := reserveArtworkStill(still)
	if err != nil {
		return nil, err
	}
	defer release()
	var img image.Image
	if n > 0 {
		b, img = thumbnailImageWithConfig(b, still, cfg, n)
	}
	if img == nil {
		b = stripPNGAlphaTransparency(still)
		img, _, err = image.Decode(bytes.NewReader(b))
		if err != nil {
			return nil, err
		}
	}
	a := &artwork{tint: dominantColor(img), size: len(b)}
	if backdrop {
		blurred := blurImage(img)
		a.backdrop = ui.NewBitmap(blurred)
		a.size += len(blurred.Pix)
		a.palette = coverPalette(img)
		a.light = meanLight(img)
		a.scene = scene.CoverOf(img)
	}
	// Release the full-size decoded image before decoding the bitmap so 4K covers
	// do not hold two full pixel buffers simultaneously.
	img = nil
	bmp, err := ui.DecodeBitmap(b)
	if err != nil {
		return nil, err
	}
	a.bmp = bmp
	return a, nil
}

// thumbnail makes a local cover, b, no larger than n pixels across, as the
// image CDN makes NetEase's: kept small, its pixels are decoded again
// quickly as a row comes back into view. Already small, or not a picture
// it reads, it stays as it is.
func thumbnail(b []byte, n int) []byte {
	out, _ := thumbnailImage(b, n)
	return out
}

// thumbnailImage scales b down to at most n pixels across and returns both the
// re-encoded JPEG bytes and the decoded RGBA result so callers can reuse img
// without decoding the thumbnail a second time.
func thumbnailImage(b []byte, n int) ([]byte, image.Image) {
	still := stillCover(b)
	cfg, _, err := image.DecodeConfig(bytes.NewReader(still))
	if err != nil {
		return b, nil
	}
	return thumbnailImageWithConfig(b, still, cfg, n)
}

func thumbnailImageWithConfig(b, still []byte, cfg image.Config, n int) ([]byte, image.Image) {
	if cfg.Width <= n && cfg.Height <= n {
		return b, nil
	}
	img, _, err := image.Decode(bytes.NewReader(still))
	if err != nil {
		return b, nil
	}
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	if w <= n && h <= n || w <= 0 || h <= 0 {
		return b, nil
	}
	tw, th := n, max(1, h*n/w)
	if h > w {
		tw, th = max(1, w*n/h), n
	}
	// CatmullRom allocates a float64 RGBA intermediate of tw × h.
	// Pre-downsample by 2×2 steps with ApproxBiLinear whenever the source is
	// at least twice the target size in both dimensions.
	for w >= 2*tw && h >= 2*th {
		half := image.NewRGBA(image.Rect(0, 0, w/2, h/2))
		xdraw.ApproxBiLinear.Scale(half, half.Bounds(), img, img.Bounds(), xdraw.Src, nil)
		img = half
		w, h = w/2, h/2
	}
	out := image.NewRGBA(image.Rect(0, 0, tw, th))
	xdraw.CatmullRom.Scale(out, out.Bounds(), img, img.Bounds(), xdraw.Src, nil)
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, out, &jpeg.Options{Quality: 90}); err != nil {
		return b, nil
	}
	return buf.Bytes(), out
}

// decodeArt decodes a cover twice: as a bitmap, which keeps the data to
// decode its pixels again after it drops them, and as an image.
func decodeArt(b []byte) (*ui.Bitmap, image.Image, error) {
	b = stripPNGAlphaTransparency(stillCover(b))
	img, _, err := image.Decode(bytes.NewReader(b))
	if err != nil {
		return nil, nil, err
	}
	bmp, err := ui.DecodeBitmap(b)
	return bmp, img, err
}

func fetchImage(url string) (image.Image, error) {
	b, err := coverfile.Fetch(url)
	if err != nil {
		return nil, err
	}
	return decodeImage(b)
}

func decodeImage(b []byte) (image.Image, error) {
	release, err := reserveArtwork(b, 0)
	if err != nil {
		return nil, err
	}
	defer release()
	img, _, err := image.Decode(bytes.NewReader(stillCover(b)))
	return img, err
}

// stillCover prepares an image for the standard decoders, which show one frame.
func stillCover(b []byte) []byte {
	if still := firstWebPFrame(b); still != nil {
		return still
	}
	return b
}

// firstWebPFrame returns the first frame of an animated WebP as a still
// WebP of its own, or nil if b is not one.
func firstWebPFrame(b []byte) []byte {
	if len(b) < 12 || string(b[:4]) != "RIFF" || string(b[8:12]) != "WEBP" {
		return nil
	}
	chunk := func(b []byte) (name string, body, rest []byte, ok bool) {
		if len(b) < 8 {
			return "", nil, nil, false
		}
		n := int(binary.LittleEndian.Uint32(b[4:8]))
		if n > len(b)-8 {
			return "", nil, nil, false
		}
		end := min(len(b), 8+n+n&1)
		return string(b[:4]), b[8 : 8+n], b[end:], true
	}
	riff := func(chunks ...[]byte) []byte {
		body := []byte("WEBP")
		for _, c := range chunks {
			body = append(body, c...)
		}
		out := binary.LittleEndian.AppendUint32([]byte("RIFF"), uint32(len(body)))
		return append(out, body...)
	}
	for rest := b[12:]; ; {
		name, body, next, ok := chunk(rest)
		if !ok {
			return nil
		}
		rest = next
		if name != "ANMF" || len(body) < 16 {
			continue
		}
		// A frame: where it sits, its size, how long it shows, then its
		// image as the chunks of a still WebP, its alpha first if any.
		w, h := body[6:9], body[9:12]
		frame := body[16:]
		var alpha []byte
		for len(frame) > 0 {
			name, _, after, ok := chunk(frame)
			if !ok {
				return nil
			}
			whole := frame[:len(frame)-len(after)]
			switch name {
			case "ALPH":
				alpha = whole
			case "VP8L":
				return riff(whole)
			case "VP8 ":
				if alpha == nil {
					return riff(whole)
				}
				// Alpha needs the extended header, which carries the size.
				vp8x := []byte{'V', 'P', '8', 'X', 10, 0, 0, 0, 0x10, 0, 0, 0}
				vp8x = append(append(vp8x, w...), h...)
				return riff(vp8x, alpha, whole)
			}
			frame = after
		}
		return nil
	}
}

// meanLight is how light img is on the whole, 0 black to 1 white.
func meanLight(img image.Image) float32 {
	small := shrink(img, 16)
	sum, n := 0.0, 0
	for i := 0; i < len(small.Pix); i += 4 {
		sum += luminance(ui.RGB(small.Pix[i], small.Pix[i+1], small.Pix[i+2]))
		n++
	}
	if n == 0 {
		return 0.5
	}
	return float32(sum / float64(n))
}

// shrink averages img down to n×n pixels.
func shrink(img image.Image, n int) *image.RGBA {
	b := img.Bounds()
	out := image.NewRGBA(image.Rect(0, 0, n, n))
	fast, _ := img.(image.RGBA64Image)
	for y := range n {
		for x := range n {
			x0, x1 := b.Min.X+x*b.Dx()/n, b.Min.X+(x+1)*b.Dx()/n
			y0, y1 := b.Min.Y+y*b.Dy()/n, b.Min.Y+(y+1)*b.Dy()/n
			var r, g, bl, cnt uint32
			for yy := y0; yy < max(y1, y0+1); yy += max(1, (y1-y0)/4) {
				for xx := x0; xx < max(x1, x0+1); xx += max(1, (x1-x0)/4) {
					if fast != nil {
						p := fast.RGBA64At(xx, yy)
						r, g, bl = r+uint32(p.R>>8), g+uint32(p.G>>8), bl+uint32(p.B>>8)
					} else {
						cr, cg, cb, _ := img.At(xx, yy).RGBA()
						r, g, bl = r+cr>>8, g+cg>>8, bl+cb>>8
					}
					cnt++
				}
			}
			out.SetRGBA(x, y, color.RGBA{uint8(r / cnt), uint8(g / cnt), uint8(bl / cnt), 255})
		}
	}
	return out
}

// dominantColor returns the most vivid color that covers much of img: the
// hue that its saturated pixels share most, at their mean.
func dominantColor(img image.Image) ui.Color {
	small := shrink(img, 24)
	const buckets = 18
	var weight [buckets]float64
	var sum [buckets][3]float64
	var gray [3]float64
	for i := 0; i < len(small.Pix); i += 4 {
		r, g, b := float64(small.Pix[i])/255, float64(small.Pix[i+1])/255, float64(small.Pix[i+2])/255
		h, s, v := hsv(r, g, b)
		gray[0], gray[1], gray[2] = gray[0]+r, gray[1]+g, gray[2]+b
		w := s * s * v
		if s < 0.15 || v < 0.15 {
			continue
		}
		k := int(h/360*buckets) % buckets
		weight[k] += w
		sum[k][0], sum[k][1], sum[k][2] = sum[k][0]+r*w, sum[k][1]+g*w, sum[k][2]+b*w
	}
	best := 0
	for k := range weight {
		if weight[k] > weight[best] {
			best = k
		}
	}
	if weight[best] < 2 {
		n := float64(len(small.Pix) / 4)
		return ui.RGB(uint8(gray[0]/n*255), uint8(gray[1]/n*255), uint8(gray[2]/n*255))
	}
	w := weight[best]
	return ui.RGB(uint8(sum[best][0]/w*255), uint8(sum[best][1]/w*255), uint8(sum[best][2]/w*255))
}

func hsv(r, g, b float64) (h, s, v float64) {
	mx, mn := math.Max(r, math.Max(g, b)), math.Min(r, math.Min(g, b))
	v = mx
	if mx == 0 {
		return 0, 0, 0
	}
	s = (mx - mn) / mx
	d := mx - mn
	switch {
	case d == 0:
		h = 0
	case mx == r:
		h = math.Mod((g-b)/d, 6) * 60
	case mx == g:
		h = ((b-r)/d + 2) * 60
	default:
		h = ((r-g)/d + 4) * 60
	}
	if h < 0 {
		h += 360
	}
	return h, s, v
}

// blurImage returns img shrunk and blurred, more saturated, to fill a
// backdrop behind what plays, scaled up as smooth as it is.
func blurImage(img image.Image) *image.RGBA {
	const n = 48
	small := shrink(img, n)
	px := make([][3]float64, n*n)
	for i := range px {
		r, g, b := float64(small.Pix[4*i]), float64(small.Pix[4*i+1]), float64(small.Pix[4*i+2])
		// More saturated, as light through colored glass.
		l := 0.3*r + 0.59*g + 0.11*b
		px[i] = [3]float64{l + (r-l)*1.5, l + (g-l)*1.5, l + (b-l)*1.5}
	}
	tmp := make([][3]float64, n*n)
	for range 3 {
		boxBlur(px, tmp, n, 5)
	}
	out := image.NewRGBA(image.Rect(0, 0, n, n))
	for i, p := range px {
		for c := range 3 {
			out.Pix[4*i+c] = uint8(math.Max(0, math.Min(255, p[c])))
		}
		out.Pix[4*i+3] = 255
	}
	return out
}

// boxBlur blurs px of n×n pixels by a box of radius r, across then down,
// clamping at the edges.
func boxBlur(px, tmp [][3]float64, n, r int) {
	at := func(i int) int { return max(0, min(n-1, i)) }
	for y := range n {
		for x := range n {
			var s [3]float64
			for k := -r; k <= r; k++ {
				p := px[y*n+at(x+k)]
				s[0], s[1], s[2] = s[0]+p[0], s[1]+p[1], s[2]+p[2]
			}
			d := float64(2*r + 1)
			tmp[y*n+x] = [3]float64{s[0] / d, s[1] / d, s[2] / d}
		}
	}
	for y := range n {
		for x := range n {
			var s [3]float64
			for k := -r; k <= r; k++ {
				p := tmp[at(y+k)*n+x]
				s[0], s[1], s[2] = s[0]+p[0], s[1]+p[1], s[2]+p[2]
			}
			d := float64(2*r + 1)
			px[y*n+x] = [3]float64{s[0] / d, s[1] / d, s[2] / d}
		}
	}
}
