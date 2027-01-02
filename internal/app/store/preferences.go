// Package store owns SolianNext's long-lived state: the signed-in session,
// preferences, navigation state, query cache and other app-wide stores. Views
// live in internal/app/ui and read these stores through exported state.
package store

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"solian/internal/network"

	"src.solsynth.dev/islandui/iuf/i18n"
	s "src.solsynth.dev/islandui/iuf/style"
	"src.solsynth.dev/islandui/iuf/ui"
)

// PreferencesVersion is the schema version written with saved preferences.
const PreferencesVersion = 1

// PreferencesStore owns the persisted user settings and the signal views read
// them through. It also carries the locale hook the app installs once the
// window exists.
type PreferencesStore struct {
	sig     *ui.Signal[Preferences]
	Path    string
	Applier func(string)
}

// NewPreferencesStore builds a preferences store holding the defaults for
// server.
func NewPreferencesStore(server string) *PreferencesStore {
	return &PreferencesStore{sig: ui.NewSignal(DefaultPreferences(server))}
}

func (p *PreferencesStore) Get() Preferences  { return p.sig.Get() }
func (p *PreferencesStore) Peek() Preferences { return p.sig.Peek() }
func (p *PreferencesStore) Set(v Preferences) { p.sig.Set(v) }

// DefaultLanguage is the language the app shows until the user chooses
// another: the zh-CN copy Solian targets, which the catalog holds as zh-Hans.
const DefaultLanguage = "zh-Hans"

// ThemeMode values. System follows the window's appearance.
const (
	ThemeModeSystem = "system"
	ThemeModeLight  = "light"
	ThemeModeDark   = "dark"
)

// DefaultScreen values: the tab the app opens on.
const (
	DefaultScreenExplore   = "explore"
	DefaultScreenDashboard = "dashboard"
	DefaultScreenChat      = "chat"
	DefaultScreenAccount   = "account"
)

// Preferences is the app's persisted user settings, saved as JSON beside the
// session in the user's config directory. The zero value is not meaningful;
// DefaultPreferences gives the defaults matching the app's behaviour before
// Settings had controls.
type Preferences struct {
	Version int `json:"version"`

	// Server is the Solar Network API base URL the user applied in Settings.
	Server string `json:"server"`

	// Language is the BCP 47 tag of the interface language, "" to follow the
	// user's system languages.
	Language string `json:"language"`

	// ThemeMode is "system", "light" or "dark".
	ThemeMode string `json:"theme_mode"`
	// Accent is the hex seed of the control accent color, "" for IslandUI's
	// default palette.
	Accent string `json:"accent"`
	// DisableAnimation asks the window for less motion (IUF's MotionReduced).
	DisableAnimation bool `json:"disable_animation"`
	// WindowOpacity is the host window's opacity, 0.1 to 1.
	WindowOpacity float64 `json:"window_opacity"`
	// ShowBackgroundImage draws the custom background image picked in
	// Settings behind the app's pages. It stays on when no image is set.
	ShowBackgroundImage bool `json:"show_background_image"`
	// DefaultScreen is the tab the app opens on: explore, dashboard, chat or
	// account.
	DefaultScreen string `json:"default_screen"`

	// Wiring hooks for several Solian preferences whose capabilities exist in
	// the app but whose call sites are outside Settings. Their defaults match
	// the current behaviour; see the getters on App.
	BottomNavHideOnScroll bool   `json:"bottom_nav_hide_on_scroll"`
	EnterToSend           bool   `json:"enter_to_send"`
	ExploreMode           string `json:"explore_mode"`
	ExploreAggressive     bool   `json:"explore_aggressive"`
	ExploreExcludedEvents string `json:"explore_excluded_events"`
	LinkCollapseMode      string `json:"link_collapse_mode"`

	// IPOverride is the persisted DNS override configuration Solian's
	// Connection section edits. The connectivity layer does not read it yet;
	// IPOverride() exposes it as a hook.
	IPOverrideEnabled bool   `json:"ip_override_enabled"`
	IPOverrideMode    string `json:"ip_override_mode"`
	IPOverrideEntries string `json:"ip_override_entries"`
	IPOverrideDomains string `json:"ip_override_domains"`
}

// DefaultPreferencesPath returns the per-user path used to persist
// preferences across app restarts, beside DefaultSessionPath.
func DefaultPreferencesPath() string {
	dir, err := os.UserConfigDir()
	if err != nil || strings.TrimSpace(dir) == "" {
		return ""
	}
	return filepath.Join(dir, "SolianNext", "preferences.json")
}

// BackgroundImageFileName is the file Solian's app background lives in: the
// picked picture is copied here, beside the preferences it survives with.
const BackgroundImageFileName = "island_app_background"

// BackgroundImagePath returns where the custom background image is kept
// beside the preferences file at preferencesPath. Without a preferences
// path it uses the default config directory.
func BackgroundImagePath(preferencesPath string) string {
	preferencesPath = strings.TrimSpace(preferencesPath)
	if preferencesPath == "" {
		dir, err := os.UserConfigDir()
		if err != nil || strings.TrimSpace(dir) == "" {
			return ""
		}
		return filepath.Join(dir, "SolianNext", BackgroundImageFileName)
	}
	return filepath.Join(filepath.Dir(preferencesPath), BackgroundImageFileName)
}

// DefaultPreferences returns the preferences the app starts with for server.
func DefaultPreferences(server string) Preferences {
	server = strings.TrimRight(strings.TrimSpace(server), "/")
	if server == "" {
		server = network.DefaultServer
	}
	return Preferences{
		Version:               PreferencesVersion,
		Server:                server,
		Language:              DefaultLanguage,
		ThemeMode:             ThemeModeSystem,
		WindowOpacity:         1,
		ShowBackgroundImage:   true,
		DefaultScreen:         DefaultScreenExplore,
		BottomNavHideOnScroll: true,
		EnterToSend:           true,
		ExploreMode:           string(network.TimelinePersonalized),
		ExploreAggressive:     true,
		LinkCollapseMode:      "expand",
		IPOverrideMode:        "off",
	}
}

// ClampWindowOpacity rounds and clamps the window opacity to its valid range.
func ClampWindowOpacity(v float64) float64 {
	v = math.Round(v*100) / 100
	if v == 0 {
		return 1
	}
	if v < 0.1 {
		return 0.1
	}
	if v > 1 {
		return 1
	}
	return v
}

// NormalizeLanguageTag maps a saved or system locale to the app's catalog tag.
func NormalizeLanguageTag(tag string) string {
	t := strings.TrimSpace(tag)
	if t == "" {
		return ""
	}
	lower := strings.ToLower(strings.ReplaceAll(t, "_", "-"))
	if lower == "system" {
		return ""
	}
	if strings.HasPrefix(lower, "zh") {
		if i18n.Normalize(t) == "" {
			return DefaultLanguage
		}
		// The catalog is translated to zh-Hans; any Chinese tag maps to it.
		return "zh-Hans"
	}
	if strings.HasPrefix(lower, "en") {
		return "en"
	}
	if n := i18n.Normalize(t); n != "" {
		return n
	}
	return DefaultLanguage
}

// NormalizeAccent stores a valid hex seed in canonical uppercase form.
func NormalizeAccent(v string) string {
	v = strings.TrimSpace(v)
	if v == "" {
		return ""
	}
	c, err := s.ParseHex(v)
	if err != nil {
		return ""
	}
	return fmt.Sprintf("#%02X%02X%02X", c.R, c.G, c.B)
}

// ParseAccentSeed returns the accent color seeded by the stored value, if any.
func ParseAccentSeed(v string) (s.Color, bool) {
	v = strings.TrimSpace(v)
	if v == "" {
		return s.Color{}, false
	}
	c, err := s.ParseHex(v)
	if err != nil {
		return s.Color{}, false
	}
	return c, true
}

// NormalizePreferences repairs out-of-range or unknown saved values.
func NormalizePreferences(p Preferences) Preferences {
	p.Version = PreferencesVersion
	p.Server = strings.TrimRight(strings.TrimSpace(p.Server), "/")
	if p.Server == "" {
		p.Server = network.DefaultServer
	}
	p.Language = NormalizeLanguageTag(p.Language)
	switch p.ThemeMode {
	case ThemeModeLight, ThemeModeDark, ThemeModeSystem:
	default:
		p.ThemeMode = ThemeModeSystem
	}
	p.Accent = NormalizeAccent(p.Accent)
	p.WindowOpacity = ClampWindowOpacity(p.WindowOpacity)
	switch p.DefaultScreen {
	case DefaultScreenExplore, DefaultScreenDashboard, DefaultScreenChat, DefaultScreenAccount:
	default:
		p.DefaultScreen = DefaultScreenExplore
	}
	switch p.ExploreMode {
	case string(network.TimelinePersonalized), string(network.TimelineTop), string(network.TimelineLatest):
	default:
		p.ExploreMode = string(network.TimelinePersonalized)
	}
	p.ExploreExcludedEvents = NormalizeEventTypes(p.ExploreExcludedEvents)
	switch p.LinkCollapseMode {
	case "expand", "collapse":
	default:
		p.LinkCollapseMode = "expand"
	}
	switch p.IPOverrideMode {
	case "off", "mixed", "complete":
	default:
		p.IPOverrideMode = "off"
	}
	p.IPOverrideEntries = NormalizePreferenceLines(p.IPOverrideEntries)
	p.IPOverrideDomains = NormalizePreferenceLines(p.IPOverrideDomains)
	return p
}

// NormalizeEventTypes trims, lowercases and deduplicates a comma-separated
// list of timeline event types.
func NormalizeEventTypes(raw string) string {
	seen := map[string]bool{}
	var out []string
	for part := range strings.SplitSeq(raw, ",") {
		value := strings.ToLower(strings.TrimSpace(part))
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		out = append(out, value)
	}
	slices.Sort(out)
	return strings.Join(out, ",")
}

// NormalizePreferenceLines trims and drops blank lines from a saved list.
func NormalizePreferenceLines(raw string) string {
	raw = strings.ReplaceAll(raw, "\r\n", "\n")
	lines := make([]string, 0, 4)
	for line := range strings.SplitSeq(raw, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			lines = append(lines, line)
		}
	}
	return strings.Join(lines, "\n")
}

// PreferenceLines splits a normalized preference line list.
func PreferenceLines(raw string) []string {
	raw = NormalizePreferenceLines(raw)
	if raw == "" {
		return nil
	}
	return strings.Split(raw, "\n")
}
