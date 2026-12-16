package client

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/Markio520/Cloudy-Music/internal/lyrics"
	"github.com/Markio520/Cloudy-Music/internal/privatecloud"
	"github.com/Markio520/Cloudy-Music/internal/sourcepack"
)

// Library keeps the token in memory only. The preview never sends local changes.
type Library struct {
	device privatecloud.Device
	cursor int64
	likes  map[[2]string]bool
}

func (l *Library) Refresh(ctx context.Context, invite string) (string, error) {
	if invite != "" {
		d, err := privatecloud.Pair(ctx, invite)
		if err != nil {
			return "", err
		}
		*l = Library{device: d, likes: make(map[[2]string]bool)}
	}
	for {
		b, err := l.device.Exchange(ctx, privatecloud.Batch{After: l.cursor})
		if err != nil {
			return "", err
		}
		for _, c := range b.Changes {
			if c.List != "likes" {
				continue
			}
			key := [2]string{c.Song.Source, c.Song.Key}
			switch c.Kind {
			case "add":
				l.likes[key] = true
			case "remove":
				delete(l.likes, key)
			}
		}
		l.cursor = b.After
		if len(b.Changes) < 100 {
			break
		}
	}
	return fmt.Sprintf("已读取 %d 条变更，共收藏 %d 首", l.cursor, len(l.likes)), nil
}

func Preview(ctx context.Context, rawURL string) (string, error) {
	p, err := sourcepack.Fetch(ctx, rawURL)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%s %s\n%s\n权限 %s\n签名指纹 %s", p.ID, p.Version, p.Origin, strings.Join(p.Permissions, "、"), p.Fingerprint), nil
}

func CurrentLine(lrc string, position time.Duration) string {
	lines := lyrics.Build(lrc, "", "")
	i := lyrics.Index(lines, position)
	if i < 0 {
		return ""
	}
	return lines[i].Text
}
