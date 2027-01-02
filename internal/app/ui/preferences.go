package ui

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"solian/internal/app/store"
	"solian/internal/network"

	"src.solsynth.dev/islandui/iuf"
	s "src.solsynth.dev/islandui/iuf/style"
)

// Preferences and its constants live in the store package; the aliases keep
// the app's existing preference expressions short in views and tests.
type Preferences = store.Preferences

const (
	preferencesVersion     = store.PreferencesVersion
	DefaultLanguage        = store.DefaultLanguage
	ThemeModeSystem        = store.ThemeModeSystem
	ThemeModeLight         = store.ThemeModeLight
	ThemeModeDark          = store.ThemeModeDark
	DefaultScreenExplore   = store.DefaultScreenExplore
	DefaultScreenDashboard = store.DefaultScreenDashboard
	DefaultScreenChat      = store.DefaultScreenChat
	DefaultScreenAccount   = store.DefaultScreenAccount
)

func DefaultPreferencesPath() string { return store.DefaultPreferencesPath() }

func defaultPreferences(server string) Preferences { return store.DefaultPreferences(server) }
func clampWindowOpacity(v float64) float64         { return store.ClampWindowOpacity(v) }
func normalizeLanguageTag(tag string) string       { return store.NormalizeLanguageTag(tag) }
func normalizeAccent(v string) string              { return store.NormalizeAccent(v) }

// parseAccentSeed returns the accent color seeded by the stored value, if any.
func parseAccentSeed(v string) (s.Color, bool) { return store.ParseAccentSeed(v) }

func normalizePreferences(p Preferences) Preferences { return store.NormalizePreferences(p) }
func normalizeEventTypes(raw string) string          { return store.NormalizeEventTypes(raw) }
func normalizePreferenceLines(raw string) string     { return store.NormalizePreferenceLines(raw) }
func preferenceLines(raw string) []string            { return store.PreferenceLines(raw) }

// EnablePreferencesPersistence loads preferences from path and saves every
// change there, as EnableSessionPersistence does for the session. Settings
// changed before the store is enabled stay in memory only.
func (a *App) EnablePreferencesPersistence(path string) {
	a.prefs.Path = strings.TrimSpace(path)
	if a.prefs.Path == "" {
		return
	}
	p := defaultPreferences(a.session.Server)
	if raw, err := os.ReadFile(a.prefs.Path); err == nil {
		if err := json.Unmarshal(raw, &p); err != nil {
			p = defaultPreferences(a.session.Server)
		}
	}
	p = normalizePreferences(p)
	// A server applied in Settings applies on the next launch unless the
	// launch named its own with -server or SOLIAN_SERVER.
	if a.session.Server == network.DefaultServer && p.Server != "" && p.Server != a.session.Server {
		a.setServer(p.Server)
	}
	if p.Server == "" {
		p.Server = a.session.Server
	}
	a.prefs.Set(p)
	a.background.setPath(store.BackgroundImagePath(a.prefs.Path))
	a.applyStartScreen(p)
}

func (a *App) persistPreferences() {
	if a.prefs.Path == "" {
		return
	}
	dir := filepath.Dir(a.prefs.Path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return
	}
	raw, err := json.MarshalIndent(a.prefs.Peek(), "", "  ")
	if err != nil {
		return
	}
	tmp := a.prefs.Path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return
	}
	_ = os.Rename(tmp, a.prefs.Path)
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
		if a.nav.Router == nil || a.nav.Router.Path() != pathExplore {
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
	if path != "" && a.nav.Router.Path() != path {
		a.nav.Router.Reset(path)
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
	if a.prefs.Applier != nil {
		a.prefs.Applier(tag)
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
