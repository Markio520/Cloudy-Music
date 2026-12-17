package sourcepack

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"

	"github.com/Markio520/Cloudy-Music/internal/customsource"
)

const domainV2 = "cloudymusic.source.v2\x00"

type ManifestV2 struct {
	Format    int     `json:"format"`
	ID        string  `json:"id"`
	Version   string  `json:"version"`
	MinClient string  `json:"minClient"`
	MaxClient string  `json:"maxClient,omitempty"`
	Sources   []Child `json:"sources"`
}
type Child struct {
	ID          string                    `json:"id"`
	Origin      string                    `json:"origin"`
	Permissions []string                  `json:"permissions"`
	Codecs      []string                  `json:"codecs"`
	Source      customsource.SourceConfig `json:"source"`
}

func signingInput(data []byte) ([]byte, string, error) {
	var header struct{ Format int }
	if len(data) > MaxSize || json.Unmarshal(data, &header) != nil {
		return nil, "", errors.New("音源包清单无效")
	}
	if header.Format == 2 {
		var m ManifestV2
		if err := decode(data, &m); err != nil {
			return nil, "", err
		}
		if err := m.validate(); err != nil {
			return nil, "", err
		}
		b, err := json.Marshal(m)
		return b, domainV2, err
	}
	var m Manifest
	if err := decode(data, &m); err != nil {
		return nil, "", err
	}
	if err := m.validate(); err != nil {
		return nil, "", err
	}
	b, err := json.Marshal(m)
	return b, domain, err
}

var operations = []struct {
	name string
	cap  customsource.Capability
}{
	{"search", customsource.CapSearch}, {"resolve", customsource.CapResolve}, {"check", customsource.CapCheck},
	{"lyrics", customsource.CapLyrics}, {"cover", customsource.CapCover}, {"download", customsource.CapDownload},
}

func legacy(m Manifest) Child {
	d := customsource.Describe(m.Source)
	c := Child{ID: "legacy", Origin: m.Origin, Source: m.Source, Permissions: []string{"network"}, Codecs: d.Codecs}
	for _, op := range operations {
		if d.Capabilities&op.cap != 0 {
			c.Permissions = append(c.Permissions, op.name)
		}
	}
	return c
}
func overlaps(a, b Child) bool {
	return a.Source.Endpoint == b.Source.Endpoint || strings.EqualFold(strings.TrimSpace(a.Source.Name), strings.TrimSpace(b.Source.Name))
}

func (m ManifestV2) validate() error {
	if m.Format != 2 || len(m.Sources) == 0 || len(m.Sources) > 32 {
		return errors.New("v2 音源包需要 1 至 32 个子源")
	}
	if m.MaxClient != "" && (!versionPattern.MatchString(m.MaxClient) || compare(m.MaxClient, ClientVersion) < 0) {
		return errors.New("不支持此客户端版本")
	}
	for i := range m.Sources {
		c := &m.Sources[i]
		if !validID.MatchString(c.ID) {
			return errors.New("子源标识无效")
		}
		for _, other := range m.Sources[:i] {
			if other.ID == c.ID || overlaps(other, *c) {
				return errors.New("子源标识、名称或解析地址冲突")
			}
		}
		// Use the same adapter and origin restrictions for every signed child.
		base := Manifest{1, m.ID, m.Version, m.MinClient, c.Origin, []string{"network"}, c.Source}
		if err := base.validate(); err != nil {
			return err
		}
		d := customsource.Describe(c.Source)
		var caps customsource.Capability
		n := 0
		for _, op := range operations {
			if slices.Contains(c.Permissions, op.name) {
				caps |= op.cap
				n++
			}
		}
		if !slices.Contains(c.Permissions, "network") || len(c.Permissions) != n+1 || n == 0 || caps&^d.Capabilities != 0 {
			return errors.New("未知、重复或不支持的权限")
		}
		if caps&(customsource.CapLyrics|customsource.CapCover|customsource.CapDownload) != 0 && caps&customsource.CapSearch == 0 || caps&customsource.CapDownload != 0 && caps&customsource.CapResolve == 0 {
			return errors.New("缺少必要的搜索或解析权限")
		}
		if len(c.Codecs) == 0 || len(c.Codecs) > 4 {
			return errors.New("请声明支持的音频编码")
		}
		for j, codec := range c.Codecs {
			if !slices.Contains([]string{"FLAC", "WAV", "MP3", "AAC"}, codec) || slices.Contains(c.Codecs[:j], codec) {
				return errors.New("未知或重复的音频编码")
			}
		}
		if c.ID != "legacy" {
			d.ID = "pack-" + m.ID + "." + c.ID
		}
		d.Capabilities, d.Codecs, d.Version = caps, c.Codecs, m.Version
		c.Source.Pack = &d
	}
	return nil
}

// Changes lists authority added to an existing trust record. Rollback and
// rejected previews never grant additional hosts to future versions.
func (p Preview) Changes(old Preview) []string {
	var out []string
	for _, c := range p.Sources {
		idx := slices.IndexFunc(old.Sources, func(prev Child) bool { return prev.ID == c.ID })
		if idx < 0 {
			out = append(out, "新增子源 "+c.ID+" · "+c.Origin)
			continue
		}
		prev := old.Sources[idx]
		if prev.Origin != c.Origin {
			out = append(out, c.ID+" 更改来源 "+prev.Origin+" → "+c.Origin)
		}
		for _, op := range c.Permissions {
			if !slices.Contains(prev.Permissions, op) {
				out = append(out, c.ID+" 新增权限 "+PermissionName(op))
			}
		}
	}
	return out
}
func PermissionName(op string) string {
	return map[string]string{"network": "同源网络", "search": "搜索", "resolve": "解析", "lyrics": "歌词", "cover": "封面", "download": "下载", "check": "连接测试"}[op]
}
