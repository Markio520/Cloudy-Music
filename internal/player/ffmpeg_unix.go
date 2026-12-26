//go:build (linux && !android) || (darwin && !ios)

package player

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"math"
	"os"
	"os/exec"
	"strconv"
	"sync"
	"time"

	"github.com/Markio520/Cloudy-Music/internal/local"
)

// The optional decoder consumes only bytes already held by the player.
// cache:pipe makes a trailing MP4 moov atom seekable without exposing any
// pathname, URL, credentials or file/network protocol to the demuxer.
const ffInputLimit = 512 << 20

var ffSlots = make(chan struct{}, 4)

type ffStream struct {
	dl          *download
	spec        *spectrum
	decoder     string
	input       []string
	rate, kbps  int
	aac         bool
	frames, pos int64
	ctx         context.Context
	cancel      context.CancelFunc
	mu          sync.Mutex
	cmd         *exec.Cmd
	out         io.ReadCloser
	buf         []byte
	readErr     error
	closeOnce   sync.Once
}

func ffInput(format string) []string {
	args := []string{"-v", "error", "-max_alloc", "33554432", "-threads", "1",
		"-protocol_whitelist", "cache,pipe", "-read_ahead_limit", "-1"}
	switch format {
	case "AAC":
		args = append(args, "-f", "aac", "-codec_whitelist", "aac")
	case "AAC (M4A)":
		args = append(args, "-f", "mov", "-codec_whitelist", "aac,alac", "-enable_drefs", "0", "-use_absolute_path", "0")
	case "WMA":
		args = append(args, "-f", "asf", "-codec_whitelist", "wmav1,wmav2,wmapro,wmalossless")
	default:
		return nil
	}
	return append(args, "-i", "cache:pipe:0")
}

func (s *ffStream) command(ctx context.Context, tool string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, tool, args...)
	cmd.Env = []string{"LC_ALL=C", "TMPDIR=" + os.TempDir()}
	cmd.Stdin = io.LimitReader(&downloadReader{d: s.dl}, ffInputLimit)
	cmd.WaitDelay = 2 * time.Second
	return cmd
}

func openFFmpeg(dl *download, format, probe, decoder string) (*ffStream, error) {
	input := ffInput(format)
	if input == nil || dl.totalSize() > ffInputLimit {
		return nil, &UnsupportedError{Format: format}
	}
	parent := dl.ctx
	if parent == nil {
		parent = dl.root().base
	}
	if parent == nil {
		parent = context.Background()
	}
	ctx, cancel := context.WithTimeout(parent, 15*time.Second)
	defer cancel()
	// A complete bounded input also ensures a stopped subprocess cannot
	// strand an os/exec stdin copier waiting on a network read.
	root := dl.root()
	view := &download{parent: root, ctx: ctx}
	stop := context.AfterFunc(ctx, func() {
		root.mu.Lock()
		root.cond.Broadcast()
		root.mu.Unlock()
	})
	n := view.waitFor(ffInputLimit + 1)
	stop()
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if n <= 0 || n > ffInputLimit || root.errSnapshot() != nil || n < dl.totalSize() {
		return nil, errQuality
	}
	select {
	case ffSlots <- struct{}{}:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	s := &ffStream{dl: dl, decoder: decoder, input: input}
	if err := s.probe(ctx, probe); err != nil {
		<-ffSlots
		return nil, err
	}
	if format == "AAC" {
		// FFprobe estimates raw ADTS duration from the early bitrate.
		// Count its frame headers instead so longer VBR files pass the
		// same complete-decode checks as other formats.
		if song, err := local.ReadFrom("input.aac", ffReaderAt{ctx, root}, n); err == nil && song.Duration > 0 {
			s.frames = int64(math.Round(song.Duration.Seconds() * float64(s.rate)))
		}
	}
	if err := ctx.Err(); err != nil {
		<-ffSlots
		return nil, err
	}
	s.ctx, s.cancel = context.WithCancel(parent)
	s.spec = dl.spectrum(s.rate, s.frames)
	context.AfterFunc(s.ctx, func() { s.Close() })
	return s, nil
}

type ffReaderAt struct {
	ctx context.Context
	dl  *download
}

func (r ffReaderAt) ReadAt(p []byte, off int64) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	r.dl.mu.Lock()
	defer r.dl.mu.Unlock()
	n, err := r.dl.readAt(p, off)
	if n < len(p) && err == nil {
		err = io.EOF
	}
	return n, err
}

func (s *ffStream) probe(ctx context.Context, tool string) error {
	args := append([]string{"-select_streams", "a:0", "-show_entries",
		"stream=codec_name,sample_rate,channels,bit_rate,duration", "-of", "json"}, s.input...)
	cmd := s.command(ctx, tool, args...)
	out, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	b, err := io.ReadAll(io.LimitReader(out, 16<<10))
	out.Close()
	if waitErr := cmd.Wait(); err != nil || waitErr != nil {
		return errQuality
	}
	var result struct {
		Streams []struct {
			Codec    string `json:"codec_name"`
			Rate     string `json:"sample_rate"`
			Channels int
			Bitrate  string `json:"bit_rate"`
			Duration string
		}
	}
	if json.Unmarshal(b, &result) != nil || len(result.Streams) != 1 {
		return errQuality
	}
	a := result.Streams[0]
	switch a.Codec {
	case "aac":
		s.aac = true
	case "alac", "wmav1", "wmav2", "wmapro", "wmalossless":
	default:
		return errQuality
	}
	s.rate, _ = strconv.Atoi(a.Rate)
	duration, _ := strconv.ParseFloat(a.Duration, 64)
	if !pcmShapeOK(a.Channels, s.rate) || !(duration > 0 && duration <= 24*3600) {
		return errQuality
	}
	s.frames = int64(math.Round(duration * float64(s.rate)))
	if bps, err := strconv.ParseInt(a.Bitrate, 10, 32); err == nil && bps > 0 {
		s.kbps = int(bps / 1000)
	}
	return nil
}

func (s *ffStream) SampleRate() int                { return s.rate }
func (s *ffStream) Channels() int                  { return 2 }
func (s *ffStream) Len() int64                     { return s.frames }
func (s *ffStream) aacBitrate() (int, bool)        { return s.kbps, s.aac }
func (s *ffStream) source() (*download, *spectrum) { return s.dl, s.spec }

func (s *ffStream) start() error {
	args := append([]string{"-nostdin", "-xerror", "-filter_threads", "1"}, s.input...)
	args = append(args, "-map", "0:a:0", "-vn", "-sn", "-dn", "-threads", "1")
	if s.pos > 0 {
		args = append(args, "-ss", strconv.FormatFloat(float64(s.pos)/float64(s.rate), 'f', 9, 64))
	}
	args = append(args, "-ac", "2", "-ar", strconv.Itoa(s.rate), "-c:a", "pcm_f32le", "-f", "f32le", "pipe:1")
	cmd := s.command(s.ctx, s.decoder, args...)
	out, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	s.cmd, s.out = cmd, out
	return nil
}

// finish always reaps the process, including after a seek or cancellation.
func (s *ffStream) finish(abort bool) error {
	if s.cmd == nil {
		return nil
	}
	if abort {
		s.cmd.Process.Kill()
		s.out.Close()
	}
	err := s.cmd.Wait()
	s.cmd, s.out = nil, nil
	return err
}

func (s *ffStream) Read(dst []float32) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ctx.Err(); err != nil {
		return 0, err
	}
	if s.readErr != nil || len(dst) < 2 {
		return 0, s.readErr
	}
	if s.cmd == nil {
		if err := s.start(); err != nil {
			return 0, err
		}
	}
	size := min(len(dst)/2, 8192) * 8
	if cap(s.buf) < size {
		s.buf = make([]byte, size)
	}
	timeout := time.AfterFunc(15*time.Second, s.cancel)
	n, err := io.ReadFull(s.out, s.buf[:size])
	if err != nil {
		if waitErr := s.finish(false); waitErr != nil || n%8 != 0 || err != io.EOF && err != io.ErrUnexpectedEOF {
			s.readErr = errors.New("音频解码失败")
		} else {
			s.readErr = io.EOF
		}
	}
	timeout.Stop()
	if err := s.ctx.Err(); err != nil {
		return 0, err
	}
	count := n / 8 * 2
	if count == 0 {
		return 0, s.readErr
	}
	for i := range count {
		dst[i] = math.Float32frombits(binary.LittleEndian.Uint32(s.buf[i*4:]))
	}
	s.spec.feed(s.pos, dst[:count])
	s.pos += int64(count / 2)
	return count, nil
}

func (s *ffStream) SetPosition(frame int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ctx.Err(); err != nil {
		return err
	}
	s.finish(true)
	s.pos, s.readErr = max(0, min(frame, s.frames)), nil
	if s.pos == s.frames {
		s.readErr = io.EOF
	}
	return nil
}

func (s *ffStream) Close() error {
	s.closeOnce.Do(func() {
		s.cancel()
		s.mu.Lock()
		s.finish(true)
		s.mu.Unlock()
		s.dl.Close()
		<-ffSlots
	})
	return nil
}
