package download

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/Markio520/Cloudy-Music/internal/model"
)

func TestLongNamesFitTheFileSystem(t *testing.T) {
	song := func(artist, title string) model.Track {
		return model.Track{Name: title, Artists: []model.Artist{{Name: artist}}}
	}
	family := "👨‍👩‍👧‍👦"
	for name, tr := range map[string]model.Track{
		"中文":    song("歌手", strings.Repeat("长", 200)),
		"都长":    song(strings.Repeat("手", 200), strings.Repeat("长", 200)),
		"emoji": song("a", strings.Repeat(family, 60)),
		"旗":     song("a", "x"+strings.Repeat("🇨🇳", 100)),
		"肤色":    song("ab", strings.Repeat("👍🏽", 100)),
		"组合符":   song("a", strings.Repeat("e\u0301\u0302", 200)),
	} {
		for _, file := range []string{FileName(tr, "flac"), LyricFileName(tr, "翻译", "lrc"), filepath.Base(Layout{Name: "{title}"}.RelPath(tr, "flac"))} {
			if len(file)+len(".pending-1735000000-")+len(" (99)") > 255 || !utf8.ValidString(file) {
				t.Errorf("%s: %d bytes: %q", name, len(file), file)
			}
			if err := os.WriteFile(filepath.Join(t.TempDir(), file), nil, 0o600); err != nil {
				t.Errorf("%s: %v", name, err)
			}
			stem := strings.TrimSuffix(strings.TrimSuffix(strings.TrimSuffix(file, ".flac"), ".lrc"), "-翻译")
			for piece, whole := range map[string]string{"👨": family, "🇨": "🇨🇳", "👍": "👍🏽", "e": "e\u0301\u0302"} {
				if strings.Contains(tr.Name, whole) && strings.Count(stem, piece) != strings.Count(stem, whole) {
					t.Errorf("%s: cut inside a character: %q", name, file)
				}
			}
		}
	}
	got := FileName(song(strings.Repeat("手", 200), "一首歌名字不太长的歌"), "mp3")
	if !strings.HasSuffix(got, " - 一首歌名字不太长的歌.mp3") {
		t.Errorf("the title gave way to the artists: %q", got)
	}
	if got := FileName(song("周杰伦", "晴天"), "mp3"); got != "周杰伦 - 晴天.mp3" {
		t.Errorf("%q", got)
	}
}
