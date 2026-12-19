package customsource

import (
	"context"
	"testing"
	"time"
)

func TestResolvePreservesSingleRecording(t *testing.T) {
	for _, explicit := range []bool{false, true} {
		var seen Track
		r := resolver(func(_ context.Context, q Track) (Result, error) { seen = q; return Result{}, nil })
		m := Manager{sources: []Source{r}, total: time.Second, timeout: time.Second, preferHiRes: true, minKbps: 128}
		tr := Track{SourceID: "test", PinnedSource: "test", Key: "123", Codec: "mp3", Bitrate: 256, Attribution: "test artist", DurationMS: 162500}
		if explicit {
			tr.Candidates = []Candidate{{SourceID: "test", Key: "123", Codec: "mp3", Bitrate: 256, Attribution: "test artist", DurationMS: 162500}}
			tr.Codec = "flac"
			tr.Bitrate = 0
			tr.DurationMS = 163100
		}
		if err := m.Try(t.Context(), tr, func(context.Context, Result) error { return nil }); err != nil {
			t.Fatal(err)
		}
		if seen.Quality != "high" || seen.Codec != "mp3" || seen.Bitrate != 256 || seen.DurationMS != 162500 || seen.Attribution != "test artist" || seen.Key != "123" {
			t.Errorf("explicit=%v: quality=%q codec=%q bitrate=%d duration=%d attribution=%q", explicit, seen.Quality, seen.Codec, seen.Bitrate, seen.DurationMS, seen.Attribution)
		}
	}
}
