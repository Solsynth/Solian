package app

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"solian/internal/network"

	"src.solsynth.dev/islandui/iuf"
	"src.solsynth.dev/islandui/iuf/i18n"
	s "src.solsynth.dev/islandui/iuf/style"
	"src.solsynth.dev/islandui/iuf/ui"
)

const preferencesVersion = 1

// preferencesStore owns the persisted user settings and the signal views
// read them through. It also carries the locale hook the app installs once
// the window exists.
type preferencesStore struct {
	sig     *ui.Signal[Preferences]
	path    string
	applier func(string)
}

func newPreferencesStore(server string) *preferencesStore {
	return &preferencesStore{sig: ui.NewSignal(defaultPreferences(server))}
}

func (p *preferencesStore) Get() Preferences  { return p.sig.Get() }
func (p *preferencesStore) Peek() Preferences { return p.sig.Peek() }
func (p *preferencesStore) Set(v Preferences) { p.sig.Set(v) }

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
// defaultPreferences gives the defaults matching the app's behaviour before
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

// DefaultPreferencesPath returns the per-user path used to persist preferences
// across app restarts, beside DefaultSessionPath.
func DefaultPreferencesPath() string {
	dir, err := os.UserConfigDir()
	if err != nil || strings.TrimSpace(dir) == "" {
		return ""
	}
	return filepath.Join(dir, "SolianNext", "preferences.json")
}

func defaultPreferences(server string) Preferences {
	server = strings.TrimRight(strings.TrimSpace(server), "/")
	if server == "" {
		server = network.DefaultServer
	}
	return Preferences{
		Version:               preferencesVersion,
		Server:                server,
		Language:              DefaultLanguage,
		ThemeMode:             ThemeModeSystem,
		WindowOpacity:         1,
		DefaultScreen:         DefaultScreenExplore,
		BottomNavHideOnScroll: true,
		EnterToSend:           true,
		ExploreMode:           string(network.TimelinePersonalized),
		ExploreAggressive:     true,
		LinkCollapseMode:      "expand",
		IPOverrideMode:        "off",
	}
}

func clampWindowOpacity(v float64) float64 {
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

func normalizeLanguageTag(tag string) string {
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

func normalizeAccent(v string) string {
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

// parseAccentSeed returns the accent color seeded by the stored value, if any.
func parseAccentSeed(v string) (s.Color, bool) {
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

func normalizePreferences(p Preferences) Preferences {
	p.Version = preferencesVersion
	p.Server = strings.TrimRight(strings.TrimSpace(p.Server), "/")
	if p.Server == "" {
		p.Server = network.DefaultServer
	}
	p.Language = normalizeLanguageTag(p.Language)
	switch p.ThemeMode {
	case ThemeModeLight, ThemeModeDark, ThemeModeSystem:
	default:
		p.ThemeMode = ThemeModeSystem
	}
	p.Accent = normalizeAccent(p.Accent)
	p.WindowOpacity = clampWindowOpacity(p.WindowOpacity)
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
	p.ExploreExcludedEvents = normalizeEventTypes(p.ExploreExcludedEvents)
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
	p.IPOverrideEntries = normalizePreferenceLines(p.IPOverrideEntries)
	p.IPOverrideDomains = normalizePreferenceLines(p.IPOverrideDomains)
	return p
}

func normalizeEventTypes(raw string) string {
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

func normalizePreferenceLines(raw string) string {
	raw = strings.ReplaceAll(raw, "\r\n", "\n")
	lines := make([]string, 0, 4)
	for line := range strings.SplitSeq(raw, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			lines = append(lines, line)
		}
	}
	return strings.Join(lines, "\n")
}

func preferenceLines(raw string) []string {
	raw = normalizePreferenceLines(raw)
	if raw == "" {
		return nil
	}
	return strings.Split(raw, "\n")
}

// EnablePreferencesPersistence loads preferences from path and saves every
// change there, as EnableSessionPersistence does for the session. Settings
// changed before the store is enabled stay in memory only.
func (a *App) EnablePreferencesPersistence(path string) {
	a.prefs.path = strings.TrimSpace(path)
	if a.prefs.path == "" {
		return
	}
	p := defaultPreferences(a.session.server)
	if raw, err := os.ReadFile(a.prefs.path); err == nil {
		if err := json.Unmarshal(raw, &p); err != nil {
			p = defaultPreferences(a.session.server)
		}
	}
	p = normalizePreferences(p)
	// A server applied in Settings applies on the next launch unless the
	// launch named its own with -server or SOLIAN_SERVER.
	if a.session.server == network.DefaultServer && p.Server != "" && p.Server != a.session.server {
		a.setServer(p.Server)
	}
	if p.Server == "" {
		p.Server = a.session.server
	}
	a.prefs.Set(p)
	a.applyStartScreen(p)
}

func (a *App) persistPreferences() {
	if a.prefs.path == "" {
		return
	}
	dir := filepath.Dir(a.prefs.path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return
	}
	raw, err := json.MarshalIndent(a.prefs.Peek(), "", "  ")
	if err != nil {
		return
	}
	tmp := a.prefs.path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return
	}
	_ = os.Rename(tmp, a.prefs.path)
}

// Preferences returns the preferences in force now.
func (a *App) Preferences() Preferences {
	return a.prefs.Peek()
}

// updatePrefs applies fn to a copy of the current preferences, normalizes it,
// publishes it to the view's bindings and saves it when it changed.
func (a *App) updatePrefs(fn func(*Preferences)) {
	cur := a.prefs.Peek()
	next := cur
	fn(&next)
	next = normalizePreferences(next)
	if next == cur {
		return
	}
	a.prefs.Set(next)
	a.persistPreferences()
	if next.ExploreMode != cur.ExploreMode {
		a.clearQueries()
		if a.nav.router == nil || a.nav.router.Path() != pathExplore {
			if a.timeline != nil {
				a.timeline = newTimeline(a)
			}
		}
	} else if next.ExploreAggressive != cur.ExploreAggressive || next.ExploreExcludedEvents != cur.ExploreExcludedEvents {
		if a.timeline != nil {
			a.timeline.refresh()
		}
	}
}

// applyStartScreen opens the default screen chosen in Settings before the
// window mounts. Explore is where the router already starts.
func (a *App) applyStartScreen(p Preferences) {
	path := ""
	switch p.DefaultScreen {
	case DefaultScreenDashboard:
		path = pathDashboard
	case DefaultScreenChat:
		path = pathChat
	case DefaultScreenAccount:
		path = pathAccountHub
	}
	if path != "" && a.nav.router.Path() != path {
		a.nav.router.Reset(path)
	}
}

// ApplyLocale tells IUF the interface language saved in preferences. main
// calls it once the app is ready, before the window mounts.
func (a *App) ApplyLocale() {
	iuf.App.SetLocale(a.Preferences().Language)
}

// WindowOpacity returns the persisted window opacity, ready for
// iuf.WindowOptions.Opacity.
func (a *App) WindowOpacity() float64 {
	return clampWindowOpacity(a.Preferences().WindowOpacity)
}

func (a *App) setLanguage(tag string) {
	tag = normalizeLanguageTag(tag)
	a.updatePrefs(func(p *Preferences) { p.Language = tag })
	if a.prefs.applier != nil {
		a.prefs.applier(tag)
	}
}

func (a *App) setThemeMode(mode string) {
	a.updatePrefs(func(p *Preferences) { p.ThemeMode = mode })
}

func (a *App) setAccent(seed string) {
	a.updatePrefs(func(p *Preferences) { p.Accent = seed })
}

func (a *App) setWindowOpacity(v float64) {
	v = clampWindowOpacity(v)
	a.updatePrefs(func(p *Preferences) { p.WindowOpacity = v })
	if a.shell.win != nil {
		a.shell.win.SetOpacity(v)
	}
}

func (a *App) setDefaultScreen(screen string) {
	a.updatePrefs(func(p *Preferences) { p.DefaultScreen = screen })
}

// IPOverridePreferences is the persisted DNS override configuration, as
// Solian's Connection section edits it.
type IPOverridePreferences struct {
	Enabled bool
	Mode    string
	Entries []string
	Domains []string
}

// IPOverride returns the saved IP override settings for the connectivity
// layer. connectivity.go does not consume them yet: wiring its transport or
// prober to this hook is what makes the setting take effect.
func (a *App) IPOverride() IPOverridePreferences {
	p := a.Preferences()
	return IPOverridePreferences{
		Enabled: p.IPOverrideEnabled,
		Mode:    p.IPOverrideMode,
		Entries: preferenceLines(p.IPOverrideEntries),
		Domains: preferenceLines(p.IPOverrideDomains),
	}
}

// BottomNavHideOnScroll reports whether the narrow layout's bottom navigation
// slides away on scroll (true by default). mobile_nav.go should return early
// from observeBottomNavScroll when it is false.
func (a *App) BottomNavHideOnScroll() bool {
	return a.Preferences().BottomNavHideOnScroll
}

// EnterToSend reports whether Enter submits a chat message by default; the
// chat composer reads it once wired.
func (a *App) EnterToSend() bool {
	return a.Preferences().EnterToSend
}

// ExploreMode returns the preferred Explore timeline ranking mode.
func (a *App) ExploreMode() string {
	return a.Preferences().ExploreMode
}

// ExploreAggressive reports whether Explore asks the server for aggressive
// ranking (hiding low-ranked posts).
func (a *App) ExploreAggressive() bool {
	return a.Preferences().ExploreAggressive
}

// ExploreExcludedEvents returns the normalized comma-separated timeline event
// types excluded from Explore.
func (a *App) ExploreExcludedEvents() string {
	return a.Preferences().ExploreExcludedEvents
}

// LinkCollapseMode returns "expand" (default) or "collapse" for link embeds
// in posts.
func (a *App) LinkCollapseMode() string {
	return a.Preferences().LinkCollapseMode
}
