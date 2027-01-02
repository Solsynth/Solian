package ui

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"solian/internal/network"

	"src.solsynth.dev/islandui/iuf/blueprints/iui"
	"src.solsynth.dev/islandui/iuf/icons"
	s "src.solsynth.dev/islandui/iuf/style"
	"src.solsynth.dev/islandui/iuf/ui"
)

type rgbColor struct {
	r, g, b uint8
}

func (c rgbColor) toStyleColor() s.Color {
	return s.RGB(c.r, c.g, c.b)
}

// usernamePlainColors matches Solian's kUsernamePlainColors (Material palette 500s).
var usernamePlainColors = map[string]rgbColor{
	"red":    {0xF4, 0x43, 0x36},
	"blue":   {0x21, 0x96, 0xF3},
	"green":  {0x4C, 0xAF, 0x50},
	"yellow": {0xFF, 0xEB, 0x3B},
	"purple": {0x9C, 0x27, 0xB0},
	"orange": {0xFF, 0x98, 0x00},
	"pink":   {0xE9, 0x1E, 0x63},
	"cyan":   {0x00, 0xBC, 0xD4},
	"lime":   {0xCD, 0xDC, 0x39},
	"indigo": {0x3F, 0x51, 0xB5},
	"teal":   {0x00, 0x96, 0x88},
	"amber":  {0xFF, 0xC1, 0x07},
	"brown":  {0x79, 0x55, 0x48},
	"grey":   {0x9E, 0x9E, 0x9E},
	"black":  {0x00, 0x00, 0x00},
	"white":  {0xFF, 0xFF, 0xFF},
}

func parseUsernameColorToken(raw string) (rgbColor, bool) {
	v := strings.TrimSpace(raw)
	if v == "" {
		return rgbColor{}, false
	}
	if c, ok := usernamePlainColors[strings.ToLower(v)]; ok {
		return c, true
	}
	hex := strings.TrimPrefix(v, "#")
	if len(hex) == 8 {
		// AARRGGBB -> strip alpha
		hex = hex[2:]
	}
	if len(hex) != 6 {
		return rgbColor{}, false
	}
	n, err := strconv.ParseUint(hex, 16, 32)
	if err != nil {
		return rgbColor{}, false
	}
	return rgbColor{
		r: uint8((n >> 16) & 0xFF),
		g: uint8((n >> 8) & 0xFF),
		b: uint8(n & 0xFF),
	}, true
}

func usernameGradientAngle(direction string) float32 {
	switch strings.ToLower(strings.TrimSpace(direction)) {
	case "to top":
		return 0
	case "to top right":
		return 45
	case "to bottom right":
		return 135
	case "to bottom":
		return 180
	case "to bottom left":
		return 225
	case "to left":
		return 270
	case "to top left":
		return 315
	default: // "to right"
		return 90
	}
}

func usernameGradient(uc *network.UsernameColor) (ui.LinearGradient, bool) {
	if uc == nil || uc.Type != "gradient" || len(uc.Colors) == 0 {
		return ui.LinearGradient{}, false
	}
	parsed := make([]rgbColor, 0, len(uc.Colors))
	for _, raw := range uc.Colors {
		if c, ok := parseUsernameColorToken(raw); ok {
			parsed = append(parsed, c)
		}
	}
	if len(parsed) < 2 {
		return ui.LinearGradient{}, false
	}
	stops := make([]ui.GradientStop, len(parsed))
	denom := float32(len(parsed) - 1)
	for i, c := range parsed {
		stops[i] = ui.GradientStop{
			Color: c.toStyleColor(),
			At:    float32(i) / denom,
		}
	}
	return ui.LinearGradient{
		Angle: usernameGradientAngle(uc.Direction),
		Stops: stops,
	}, true
}

func gradientStopsForUsernameColor(uc *network.UsernameColor) []rgbColor {
	if uc == nil || uc.Type != "gradient" || len(uc.Colors) == 0 {
		return nil
	}
	stops := make([]rgbColor, 0, len(uc.Colors))
	for _, raw := range uc.Colors {
		if c, ok := parseUsernameColorToken(raw); ok {
			stops = append(stops, c)
		}
	}
	if len(stops) < 2 {
		return stops
	}
	switch strings.ToLower(strings.TrimSpace(uc.Direction)) {
	case "to left", "to top", "to bottom left", "to top left":
		slices.Reverse(stops)
	}
	return stops
}

func interpolateGradientRGB(stops []rgbColor, t float64) s.Color {
	if len(stops) == 0 {
		return s.Color{}
	}
	if len(stops) == 1 || t <= 0 {
		return stops[0].toStyleColor()
	}
	if t >= 1 {
		return stops[len(stops)-1].toStyleColor()
	}
	scaled := t * float64(len(stops)-1)
	idx := int(math.Floor(scaled))
	if idx >= len(stops)-1 {
		return stops[len(stops)-1].toStyleColor()
	}
	frac := scaled - float64(idx)
	a, b := stops[idx], stops[idx+1]
	lerp := func(x, y uint8) uint8 {
		return uint8(math.Round(float64(x) + (float64(y)-float64(x))*frac))
	}
	return s.RGB(lerp(a.r, b.r), lerp(a.g, b.g), lerp(a.b, b.b))
}

func defaultMembershipNameColor(perk *network.PerkSubscription) (s.Color, bool) {
	if !perk.Active() {
		return s.Color{}, false
	}
	switch perk.Identifier {
	case "solian.stellar.primary":
		return s.RGB(0x44, 0x8A, 0xFF), true // Colors.blueAccent
	case "solian.stellar.nova":
		return s.RGB(57, 197, 187), true // Miku teal
	case "solian.stellar.supernova":
		return s.RGB(0xFF, 0xD7, 0x40), true // Colors.amberAccent
	default:
		return s.Color{}, false
	}
}

func membershipMarkColor(identifier string) s.Color {
	switch identifier {
	case "solian.stellar.primary":
		return s.RGB(0x21, 0x96, 0xF3) // Colors.blue
	case "solian.stellar.nova":
		return s.RGB(57, 197, 187)
	case "solian.stellar.supernova":
		return s.RGB(0xFF, 0xC1, 0x07) // Colors.amber
	default:
		return s.RGB(0x9E, 0x9E, 0x9E)
	}
}

func membershipTierLabel(identifier string) string {
	switch identifier {
	case "solian.stellar.primary":
		return "Stellar"
	case "solian.stellar.nova":
		return "Nova"
	case "solian.stellar.supernova":
		return "Supernova"
	default:
		return "Stellar"
	}
}

func verificationMarkVisual(mark *network.VerificationMark) (iui.Icon, s.Color) {
	if mark == nil {
		return iui.FilledGlyphIcon(icons.MaterialVerified), s.RGB(0x21, 0x96, 0xF3)
	}
	switch mark.Type {
	case 0:
		return iui.FilledGlyphIcon(icons.MaterialBuildCircle), s.RGB(0x00, 0x96, 0x88) // teal
	case 1:
		return iui.FilledGlyphIcon(icons.MaterialVerified), s.RGB(0x03, 0xA9, 0xF4) // lightBlue
	case 2:
		return iui.FilledGlyphIcon(icons.MaterialVerified), s.RGB(0x3F, 0x51, 0xB5) // indigo
	case 3:
		return iui.FilledGlyphIcon(icons.MaterialAccountBalance), s.RGB(0xF4, 0x43, 0x36) // red
	case 4:
		return iui.FilledGlyphIcon(icons.MaterialPalette), s.RGB(0xFF, 0x98, 0x00) // orange
	case 5:
		return iui.GlyphIcon(icons.MaterialCode), s.RGB(0x21, 0x96, 0xF3) // blue
	case 6:
		return iui.FilledGlyphIcon(icons.MaterialMasks), s.RGB(0x44, 0x8A, 0xFF) // blueAccent
	default:
		return iui.FilledGlyphIcon(icons.MaterialVerified), s.RGB(0x21, 0x96, 0xF3)
	}
}

// badgeVisual returns Solian's built-in badge icon and color (matching
// kBadgeTemplates and getBadgeColor in lib/accounts/badge.dart).
func badgeVisual(b network.AccountBadge) (iui.Icon, s.Color) {
	switch b.Type {
	case "sponsor":
		level := 0
		if b.Meta != nil {
			switch v := b.Meta["level"].(type) {
			case float64:
				level = int(v)
			case int:
				level = v
			case string:
				n, _ := strconv.Atoi(strings.Trim(v, `"`))
				level = n
			}
		}
		if level < 0 {
			level = 0
		}
		if level > 36 {
			level = 36
		}
		t := float64(level) / 36.0
		col := interpolateGradientRGB([]rgbColor{{0xF4, 0x43, 0x36}, {0xDA, 0xA5, 0x20}}, t)
		return iui.FilledGlyphIcon(icons.MaterialFavorite), col
	case "special.contributor":
		return iui.FilledGlyphIcon(icons.MaterialStar), s.RGB(0x9C, 0x27, 0xB0) // purple
	case "special.founder":
		return iui.FilledGlyphIcon(icons.MaterialWorkspacePremium), s.RGB(0x67, 0x3A, 0xB7) // deepPurple
	case "special.developer":
		return iui.GlyphIcon(icons.MaterialCode), s.RGB(0x3F, 0x51, 0xB5) // indigo
	case "special.translator":
		return iui.GlyphIcon(icons.MaterialCode), s.RGB(0x9E, 0x9E, 0x9E) // grey
	default:
		return iui.FilledGlyphIcon(icons.MaterialStar), s.RGB(0x21, 0x96, 0xF3) // blue
	}
}

type accountNameMeta struct {
	usernameColor    *network.UsernameColor
	perkSubscription *network.PerkSubscription
	verification     *network.VerificationMark
	activeBadge      *network.AccountBadge
	automated        bool
}

// accountNameText renders a user's display name applying Solian's
// UsernameColor (plain named/hex color, or multi-stop linear gradient across
// runes) on top of baseStyle.
func accountNameText(name string, uc *network.UsernameColor, baseStyle s.Attr) ui.Element {
	if uc != nil {
		switch uc.Type {
		case "plain":
			if c, ok := parseUsernameColorToken(uc.Value); ok {
				return ui.Text(name).Style(s.Of(baseStyle, s.TextColor(c.toStyleColor())))
			}
		case "gradient":
			if grad, ok := usernameGradient(uc); ok {
				return ui.Text(name).Style(s.Of(baseStyle, ui.TextGradient(grad)))
			}
			stops := gradientStopsForUsernameColor(uc)
			if len(stops) == 1 {
				return ui.Text(name).Style(s.Of(baseStyle, s.TextColor(stops[0].toStyleColor())))
			}
		}
	}
	return ui.Text(name).Style(baseStyle)
}

func renderAccountNameWithMarks(name string, meta accountNameMeta, baseStyle s.Attr) ui.Element {
	// Default Stellar membership color when no custom username color is active.
	effectiveStyle := baseStyle
	if meta.usernameColor == nil {
		if col, ok := defaultMembershipNameColor(meta.perkSubscription); ok {
			effectiveStyle = s.Of(baseStyle, s.TextColor(col))
		}
	}

	hasMarks := meta.perkSubscription.Active() ||
		meta.verification != nil ||
		meta.activeBadge != nil ||
		meta.automated

	if !hasMarks {
		return accountNameText(name, meta.usernameColor, effectiveStyle)
	}

	row := ui.Row().Style(s.Of(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4), s.MinWidth(0),
	))
	row.Children(func() {
		accountNameText(name, meta.usernameColor, effectiveStyle)

		if meta.perkSubscription.Active() {
			tier := membershipTierLabel(meta.perkSubscription.Identifier)
			col := membershipMarkColor(meta.perkSubscription.Identifier)
			iui.FilledGlyphIcon(icons.MaterialKidStar).Element(16).Style(s.Of(s.Width(16), s.Height(16), s.TextColor(col), s.NoShrink(true))).Tooltip(fmt.Sprintf("Stellar Membership · %s", tier))
		}

		if meta.verification != nil {
			icon, col := verificationMarkVisual(meta.verification)
			tip := strings.TrimSpace(meta.verification.Title)
			if desc := strings.TrimSpace(meta.verification.Description); desc != "" {
				if tip != "" {
					tip += "\n" + desc
				} else {
					tip = desc
				}
			}
			el := icon.Element(16).Style(s.Of(s.Width(16), s.Height(16), s.TextColor(col), s.NoShrink(true)))
			if tip != "" {
				el.Tooltip(tip)
			}
		}

		if meta.activeBadge != nil {
			icon, col := badgeVisual(*meta.activeBadge)
			tip := meta.activeBadge.DisplayLabel()
			if capText := strings.TrimSpace(meta.activeBadge.Caption); capText != "" && capText != tip {
				tip += "\n" + capText
			}
			el := icon.Element(16).Style(s.Of(s.Width(16), s.Height(16), s.TextColor(col), s.NoShrink(true)))
			if tip != "" {
				el.Tooltip(tip)
			}
		}

		if meta.automated {
			iui.FilledGlyphIcon(icons.MaterialSmartToy).Element(16).Style(s.Of(s.Width(16), s.Height(16), s.TextColor(iui.Dim), s.NoShrink(true))).Tooltip("Automated")
		}
	})
	return row
}

func accountNameForAccount(a *network.Account, fallback string, baseStyle s.Attr) ui.Element {
	name := ""
	var meta accountNameMeta
	if a != nil {
		name = a.DisplayName()
		meta.usernameColor = a.EffectiveUsernameColor()
		meta.perkSubscription = a.PerkSubscription
		meta.automated = a.AutomatedID != nil && strings.TrimSpace(*a.AutomatedID) != ""
		if a.Profile != nil {
			meta.verification = a.Profile.Verification
			meta.activeBadge = a.Profile.ActiveBadge
		}
	}
	if name == "" {
		name = fallback
	}
	return renderAccountNameWithMarks(name, meta, baseStyle)
}

func accountNameForCurrent(me *network.CurrentAccount, fallback string, baseStyle s.Attr) ui.Element {
	name := ""
	var meta accountNameMeta
	if me != nil {
		name = me.DisplayName()
		meta.usernameColor = me.EffectiveUsernameColor()
		meta.perkSubscription = me.PerkSubscription
		meta.automated = me.AutomatedID != nil && strings.TrimSpace(*me.AutomatedID) != ""
		if me.Profile != nil {
			meta.verification = me.Profile.Verification
			meta.activeBadge = me.Profile.ActiveBadge
		}
	}
	if name == "" {
		name = fallback
	}
	return renderAccountNameWithMarks(name, meta, baseStyle)
}

func accountNameForPublisher(pub *network.Publisher, baseStyle s.Attr) ui.Element {
	name := pub.DisplayName()
	var meta accountNameMeta
	if pub != nil && pub.Account != nil {
		meta.usernameColor = pub.Account.EffectiveUsernameColor()
		meta.perkSubscription = pub.Account.PerkSubscription
		meta.automated = pub.Account.AutomatedID != nil && strings.TrimSpace(*pub.Account.AutomatedID) != ""
		if pub.Account.Profile != nil {
			meta.verification = pub.Account.Profile.Verification
			meta.activeBadge = pub.Account.Profile.ActiveBadge
		}
	}
	return renderAccountNameWithMarks(name, meta, baseStyle)
}
