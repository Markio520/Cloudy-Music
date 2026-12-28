package player

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"io"
	"math"
	"net/http"
	"os"
	"time"

	"golang.org/x/image/draw"

	"github.com/Markio520/Cloudy-Music/internal/cover"
	"github.com/Markio520/Cloudy-Music/internal/customsource"
	"github.com/Markio520/Cloudy-Music/internal/local"
	"github.com/Markio520/Cloudy-Music/internal/model"
)

// SourcesChanged runs on the main thread after publishing the new manager.
// Drop even a paused remote decoder, otherwise Play would resume the old URL.
// Keep the selection and position for the next explicit Play.
func (p *Player) SourcesChanged() {
	if n := p.pre; n != nil {
		p.pre = nil
		n.discard()
	}
	p.disarm()
	p.cutTail()
	p.fadeInNext, p.crossNext, p.startAt = 0, nil, 0
	// An online song playing from its downloaded file needs no source either.
	if p.track != nil && (p.track.LocalPath != "" || p.Ready() && p.infoPath() != "") {
		if p.endFade == p.gen {
			p.endFade = 0
			if p.playing {
				p.fade.fade(1, fadeIn, nil)
			}
		}
		return
	}
	p.pending = p.Position()
	p.stop()
	p.playing, p.err, p.retries = false, "", 0
	p.crossing = nil
	p.sync()
}

// SourcesPolicyChanged clears only idle next-track preloads after non-revoking
// runtime policy updates (quality, failover, timeout, logging) so active
// playback continues uninterrupted while upcoming tracks adopt the new policy.
func (p *Player) SourcesPolicyChanged() {
	if n := p.pre; n != nil && p.crossNext == nil {
		p.pre = nil
		n.discard()
	}
}

func (p *Player) openCustom(ctx context.Context, t model.Track, level string) (*model.Stream, stream, error) {
	m := p.CustomSources.Load()
	if m == nil {
		return nil, nil, errors.New("请先在设置中添加并启用自定义音源")
	}
	// The manager owns the quality preference in independent mode.
	if level != "hires" {
		level = ""
	}
	info, s, err := resolveAudio(ctx, m, sourceTrack(t, level))
	switch {
	case err == nil:
		return info, s, nil
	case errors.Is(err, context.Canceled):
		return nil, nil, context.Canceled
	case errors.Is(err, context.DeadlineExceeded):
		return nil, nil, errors.New("自定义音源响应超时，请检查连接后重试")
	case errors.Is(err, errQuality):
		return nil, nil, &songError{"未能获取符合音质和时长要求的音频，可在音质菜单中调整码率档位"}
	case errors.Is(err, customsource.ErrNoAudio):
		return nil, nil, &songError{"当前音源暂无法播放此歌曲，请切换其他音源或换一首歌"}
	default:
		return nil, nil, errors.New("当前音源暂无法播放此歌曲，请切换其他音源或换一首歌")
	}
}

func openLosslessFile(path string, durationMS int64) (*model.Stream, stream, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, nil, &songError{"无法打开本地音频文件"}
	}
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() {
		f.Close()
		return nil, nil, &songError{"无法读取本地音频文件"}
	}
	dl := opened(f, st.Size())
	info, s, err := openLossless(dl, durationMS)
	if err != nil {
		dl.Close()
		return nil, nil, &songError{"仅支持完整且时长匹配的 FLAC 或 WAV 无损音频（至少 16 位、44100 Hz）"}
	}
	info.Path, info.SourceName = path, "本地音乐"
	return info, s, nil
}

// CheckLosslessFile verifies the decoded frame count too. A truncated FLAC
// can still have a valid header, duration and first frame.
func CheckLosslessFile(path string, durationMS int64) error {
	return CheckLosslessFileContext(context.Background(), path, durationMS)
}

// CheckLosslessFileContext interrupts validation between decoded blocks.
func CheckLosslessFileContext(ctx context.Context, path string, durationMS int64) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	_, s, err := openLosslessFile(path, durationMS)
	if err != nil {
		return err
	}
	defer s.Close()
	_, err = decodeSource(ctx, s)
	return err
}

// CheckFullSource decodes a recording without an audio device. Only opening
// uses the resolver deadline. The caller's context bounds the entire check.
func CheckFullSource(ctx context.Context, m *customsource.Manager, q customsource.Track) (string, error) {
	return CheckFullSourceProgress(ctx, m, q, nil)
}

// CheckFullSourceProgress behaves like CheckFullSource and invokes onFirstFrame
// once resolving and first-frame decoding succeed, before full decoding starts.
func CheckFullSourceProgress(ctx context.Context, m *customsource.Manager, q customsource.Track, onFirstFrame func()) (string, error) {
	info, s, err := resolveAudio(ctx, m, q)
	if err != nil {
		return "", err
	}
	defer s.Close()
	if onFirstFrame != nil {
		onFirstFrame()
	}
	dl, _ := s.source()
	stop := context.AfterFunc(ctx, dl.cancel)
	defer stop()
	// A silent decoder runs much faster than playback. Let the temporary
	// spool fill first so the player's starvation watch won't reconnect a
	// healthy stream merely because this check outran the connection.
	size := dl.waitFor(math.MaxInt64)
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	if dl.errSnapshot() != nil || size < dl.totalSize() {
		return "", errors.New("音频传输不完整")
	}
	frames, err := decodeSource(ctx, s)
	if err != nil {
		return "", err
	}
	ms := frames * 1000 / int64(s.SampleRate())
	if !matchesDuration(ms, q.DurationMS) {
		return "", errQuality
	}
	if mp3, ok := s.(*mp3Stream); ok {
		actual, err := probeMP3(dl, mp3.start, size, true)
		if err != nil || actual.frames != frames || actual.kbps < mp3.minKbps {
			return "", errors.New("MP3 帧不完整或实际码率过低")
		}
		info.SourceQuality = actual.label()
	}
	return fmt.Sprintf("%s · %s · %d ms", info.SourceName, info.SourceQuality, ms), nil
}

func decodeSource(ctx context.Context, s stream) (int64, error) {
	buf := make([]float32, 8192)
	var frames int64
	// Untagged CBR length is an estimate. The full check compares each
	// encoded frame with the PCM count once all bytes are in.
	var tolerance int64
	// AAC access units are 1024 frames. The decoder can deliver the
	// encoder delay and final padding outside the container's edit list.
	if _, ok := s.(interface{ aacBitrate() (int, bool) }); ok {
		tolerance = 2048
	}
	if _, mp3 := s.(*mp3Stream); mp3 {
		tolerance = 2 * int64(s.SampleRate())
	}
	for ctx.Err() == nil {
		n, err := s.Read(buf)
		if pcm, ok := s.(*wavStream); ok && pcm.badSample {
			return 0, errors.New("解码得到无效采样值")
		}
		for _, sample := range buf[:n] {
			if math.IsNaN(float64(sample)) || math.IsInf(float64(sample), 0) {
				return 0, errors.New("解码得到无效采样值")
			}
		}
		frames += int64(n / s.Channels())
		if err == io.EOF && frames > 0 && frames >= s.Len()-tolerance && frames <= s.Len()+tolerance {
			return frames, nil
		}
		if err != nil || n == 0 || frames > s.Len()+tolerance {
			return 0, errors.New("音频损坏或下载不完整")
		}
	}
	return 0, ctx.Err()
}

// trackCover never sends a restored URL to an origin outside the active library.
func (p *Player) trackCover(ctx context.Context, t model.Track) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	var b []byte
	var err error
	switch {
	case !p.Independent && p.fetchCover != nil:
		b, err = p.fetchCover(t)
	case !p.Independent:
		b, err = cover.Fetch(coverURL(t))
	case t.LocalPath != "":
		song, err := local.Read(t.LocalPath)
		if err != nil {
			return nil, err
		}
		b = song.Picture
	default:
		b, err = p.FetchSourceCover(ctx, t.Album.PicURL, 0)
	}
	if err != nil {
		return nil, err
	}
	return mediaArtwork(ctx, b, int(CoverSize.Load()))
}

// Scale only the copy sent to system media controls. The source URL may
// be signed and the original artwork is also used by the library.
func mediaArtwork(ctx context.Context, b []byte, size int) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if size <= 0 || len(b) == 0 {
		return b, nil
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(b))
	if err != nil || max(cfg.Width, cfg.Height) <= size {
		return b, nil
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > (8192*8192)/cfg.Height {
		return nil, errors.New("cover exceeds pixel limit")
	}
	release, err := cover.ReserveLarge(ctx, cfg.Width*cfg.Height)
	if err != nil {
		return nil, err
	}
	defer release()
	src, _, err := image.Decode(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	long := max(cfg.Width, cfg.Height)
	w, h := max(1, cfg.Width*size/long), max(1, cfg.Height*size/long)
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.ApproxBiLinear.Scale(dst, dst.Bounds(), src, src.Bounds(), draw.Src, nil)
	var out bytes.Buffer
	if dst.Opaque() {
		err = jpeg.Encode(&out, dst, &jpeg.Options{Quality: 92})
	} else {
		err = png.Encode(&out, dst)
	}
	if err != nil {
		return nil, err
	}
	return out.Bytes(), ctx.Err()
}

// FetchSourceCover shares the resolver, cancellation and image limits used
// by the catalogue, current media controls and next-track preload.
func (p *Player) FetchSourceCover(ctx context.Context, raw string, limit int64) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	m := p.CustomSources.Load()
	if ref, ok := model.DecodeCoverRef(raw); ok {
		lookup, cancel := context.WithTimeout(ctx, 5*time.Second)
		fresh, err := m.CoverFor(lookup, ref.SourceID, ref.SourceKey, ref.Title, ref.Artist)
		cancel()
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if err != nil {
			return nil, errors.New("封面不可用")
		}
		raw = fresh
	}
	if m != p.CustomSources.Load() || !m.AllowsURL(raw) {
		return nil, errors.New("未启用此封面来源")
	}
	if limit <= 0 || limit > 8<<20 {
		limit = 8 << 20
	}
	client := m.CoverClient(raw)
	client.Timeout = 8 * time.Second
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, raw, nil)
	if err != nil {
		return nil, errors.New("封面地址无效")
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, errors.New("无法获取封面")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK || resp.ContentLength > limit {
		return nil, errors.New("封面不可用")
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil || int64(len(b)) > limit {
		return nil, errors.New("无法读取封面")
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(b))
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > 8192 || cfg.Height > 8192 || cfg.Width*cfg.Height > 24<<20 {
		return nil, errors.New("无效的封面图片")
	}
	return b, nil
}
