package privatecloud

import (
	"context"
	"encoding/hex"
	"errors"
	"regexp"
)

const CapProfileV1 = "profile-v1"

// Profile is opt-in. An absent preferences block or nil Sources means the
// user did not include that category. An empty source list is intentional.
type Profile struct {
	Version     int64
	Preferences *Preferences
	Sources     []ProfileSource
}

// Never embed application settings, URLs, mappings or script bodies here.
type Preferences struct {
	Appearance, Motion                                                                    string
	LiquidGlass, GlobalGlass, SidebarGlass, MainGlass, GlassPanels, LyricTrans, LyricBlur bool

	// LyricDisplayMode is original, translation, bilingual or roman. LyricTrans
	// stays in step with it: on for translation and bilingual.
	LyricDisplayMode string `json:",omitempty"`
}

// Sources and children are listed in priority order. The client must match
// both ID and verified publisher fingerprint before applying any switches.
type ProfileSource struct {
	ID, Fingerprint string
	Enabled         bool
	Children        []ProfileChild
}
type ProfileChild struct {
	ID      string
	Enabled bool
}

var (
	ErrProfileConflict    = errors.New("另一台设备已更新配置，请重新预览")
	ErrProfileUnsupported = errors.New("此服务器尚不支持个人配置")
	errProfileInvalid     = errors.New("个人配置格式无效，请检查主题和音源信息")
	profileID             = regexp.MustCompile(`^[a-z][a-z0-9-]{0,62}$`)
)

func (p Profile) Validate() error {
	if p.Version < 0 || len(p.Sources) > 256 {
		return errProfileInvalid
	}
	if prefs := p.Preferences; prefs != nil {
		switch prefs.Appearance {
		case "", "light", "dark", "system":
		default:
			return errProfileInvalid
		}
		switch prefs.LyricDisplayMode {
		case "", "original", "translation", "bilingual", "roman":
		default:
			return errProfileInvalid
		}
		switch prefs.Motion {
		case "", "full", "lite", "off":
		default:
			return errProfileInvalid
		}
	}
	seen := make(map[string]bool)
	for _, src := range p.Sources {
		if !profileID.MatchString(src.ID) || seen[src.ID] || len(src.Fingerprint) != 64 || len(src.Children) > 32 {
			return errProfileInvalid
		}
		if _, err := hex.DecodeString(src.Fingerprint); err != nil {
			return errProfileInvalid
		}
		seen[src.ID] = true
		children := make(map[string]bool)
		for _, c := range src.Children {
			if !profileID.MatchString(c.ID) || children[c.ID] {
				return errProfileInvalid
			}
			children[c.ID] = true
		}
	}
	return nil
}

type profileRequest struct{ Save *Profile }

func (d Device) LoadProfile(ctx context.Context) (Profile, error) {
	return d.exchangeProfile(ctx, nil)
}

// SaveProfile replaces the complete profile if Version still matches. Keep
// unselected categories from the last LoadProfile when updating only one.
func (d Device) SaveProfile(ctx context.Context, p Profile) (Profile, error) {
	if err := p.Validate(); err != nil {
		return Profile{}, err
	}
	return d.exchangeProfile(ctx, &p)
}

func (d Device) exchangeProfile(ctx context.Context, p *Profile) (Profile, error) {
	var reply Profile
	ok, _, err := d.postOptional(ctx, "profile", profileRequest{Save: p}, &reply)
	if err != nil {
		return Profile{}, err
	}
	if !ok {
		return Profile{}, ErrProfileUnsupported
	}
	if err = reply.Validate(); err != nil {
		return Profile{}, err
	}
	return reply, nil
}
