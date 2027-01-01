package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"solian/internal/network"
)

func testPreferencesPath(t *testing.T) string {
	t.Helper()
	return filepath.Join(t.TempDir(), "SolianNext", "preferences.json")
}

func readPreferencesFile(t *testing.T, path string) map[string]any {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read preferences: %v", err)
	}
	var got map[string]any
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("preferences JSON: %v\n%s", err, raw)
	}
	return got
}

func TestPreferencesDefaultsMatchCurrentBehaviour(t *testing.T) {
	def := defaultPreferences("https://api.example.test/")
	if def.Server != "https://api.example.test" {
		t.Errorf("default server = %q", def.Server)
	}
	if def.Language != DefaultLanguage || DefaultLanguage != "zh-Hans" {
		t.Errorf("default language = %q, want zh-Hans", def.Language)
	}
	if def.ThemeMode != ThemeModeSystem {
		t.Errorf("default theme mode = %q, want system", def.ThemeMode)
	}
	if def.Accent != "" {
		t.Errorf("default accent = %q, want none", def.Accent)
	}
	if def.DisableAnimation {
		t.Error("animations disabled by default")
	}
	if def.WindowOpacity != 1 {
		t.Errorf("default opacity = %v, want 1", def.WindowOpacity)
	}
	if def.DefaultScreen != DefaultScreenExplore {
		t.Errorf("default screen = %q, want explore", def.DefaultScreen)
	}
	if !def.BottomNavHideOnScroll {
		t.Error("bottom nav hide on scroll should default on")
	}
	if !def.EnterToSend {
		t.Error("enter to send should default on")
	}
	if def.ExploreMode != string(network.TimelinePersonalized) {
		t.Errorf("explore mode = %q", def.ExploreMode)
	}
	if !def.ExploreAggressive || def.ExploreExcludedEvents != "" {
		t.Errorf("explore config defaults = aggressive %v, excluded %q", def.ExploreAggressive, def.ExploreExcludedEvents)
	}
	if def.LinkCollapseMode != "expand" {
		t.Errorf("link collapse mode = %q", def.LinkCollapseMode)
	}
	if def.IPOverrideEnabled || def.IPOverrideMode != "off" {
		t.Errorf("IP override defaults = %v %q", def.IPOverrideEnabled, def.IPOverrideMode)
	}

	app := NewApp(&fakeSource{}, "https://api.solian.app")
	if got := app.Preferences(); got.Language != DefaultLanguage || got.Server != "https://api.solian.app" {
		t.Errorf("NewApp preferences = %+v", got)
	}
	if app.WindowOpacity() != 1 {
		t.Errorf("WindowOpacity() = %v", app.WindowOpacity())
	}
}

func TestPreferencesPersistReloadAndStartScreen(t *testing.T) {
	path := testPreferencesPath(t)
	app := NewApp(&fakeSource{}, network.DefaultServer)
	app.EnablePreferencesPersistence(path)
	app.prefs.applier = func(string) {}

	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("preferences file written before a change: %v", err)
	}

	app.setThemeMode(ThemeModeDark)
	app.setAccent(accentSeeds[1].hex())
	app.setLanguage("en")
	app.setWindowOpacity(0.62)
	app.setDefaultScreen(DefaultScreenChat)
	app.updatePrefs(func(p *Preferences) {
		p.DisableAnimation = true
		p.BottomNavHideOnScroll = false
		p.IPOverrideEnabled = true
		p.IPOverrideMode = "mixed"
		p.IPOverrideEntries = "10.0.0.1\n 10.0.0.2:443 \n\n"
		p.IPOverrideDomains = ".solian.app\napi.solian.app\n"
	})
	app.setServer("https://api.example.test")
	app.updatePrefs(func(p *Preferences) { p.Server = "https://api.example.test" })

	raw := readPreferencesFile(t, path)
	for key, want := range map[string]any{
		"version":                   float64(preferencesVersion),
		"server":                    "https://api.example.test",
		"language":                  "en",
		"theme_mode":                ThemeModeDark,
		"accent":                    accentSeeds[1].hex(),
		"disable_animation":         true,
		"window_opacity":            0.62,
		"default_screen":            DefaultScreenChat,
		"bottom_nav_hide_on_scroll": false,
		"ip_override_enabled":       true,
		"ip_override_mode":          "mixed",
		"ip_override_entries":       "10.0.0.1\n10.0.0.2:443",
		"ip_override_domains":       ".solian.app\napi.solian.app",
	} {
		if got := raw[key]; !reflect.DeepEqual(got, want) {
			t.Errorf("preferences JSON %q = %#v, want %#v", key, got, want)
		}
	}
	if _, err := os.Stat(path + ".tmp"); !os.IsNotExist(err) {
		t.Errorf("temporary preferences file left behind: %v", err)
	}

	// A second App loads the same JSON.
	reloaded := NewApp(&fakeSource{}, network.DefaultServer)
	reloaded.EnablePreferencesPersistence(path)
	if got, want := reloaded.Preferences(), app.Preferences(); got != want {
		t.Errorf("reloaded preferences = %+v, want %+v", got, want)
	}
	if reloaded.session.server != "https://api.example.test" {
		t.Errorf("saved server not applied: %q", reloaded.session.server)
	}
	if reloaded.nav.router.Path() != pathChat {
		t.Errorf("start screen path = %q, want %q", reloaded.nav.router.Path(), pathChat)
	}
	if _, ok := reloaded.session.source.(*fakeSource); !ok {
		t.Errorf("fake source should stay when not a network client: %T", reloaded.session.source)
	}

	// IP override and behaviour hooks expose the same persisted values.
	ip := reloaded.IPOverride()
	if !ip.Enabled || ip.Mode != "mixed" {
		t.Errorf("IPOverride = %+v", ip)
	}
	if want := []string{"10.0.0.1", "10.0.0.2:443"}; !reflect.DeepEqual(ip.Entries, want) {
		t.Errorf("IPOverride.Entries = %v, want %v", ip.Entries, want)
	}
	if want := []string{".solian.app", "api.solian.app"}; !reflect.DeepEqual(ip.Domains, want) {
		t.Errorf("IPOverride.Domains = %v, want %v", ip.Domains, want)
	}
	if reloaded.BottomNavHideOnScroll() {
		t.Error("BottomNavHideOnScroll hook should be false")
	}
	if !reloaded.EnterToSend() || reloaded.ExploreMode() != string(network.TimelinePersonalized) || reloaded.LinkCollapseMode() != "expand" {
		t.Errorf("behaviour hooks = %v %q %q", reloaded.EnterToSend(), reloaded.ExploreMode(), reloaded.LinkCollapseMode())
	}
}

func TestPreferencesExploreTimelineConfigPersistAndNormalize(t *testing.T) {
	path := testPreferencesPath(t)
	app := NewApp(&fakeSource{}, network.DefaultServer)
	app.EnablePreferencesPersistence(path)
	app.updatePrefs(func(p *Preferences) {
		p.ExploreAggressive = false
		p.ExploreExcludedEvents = "presence.friend, DISCOVERY ,presence.friend,,"
	})
	got := app.Preferences()
	if got.ExploreAggressive || got.ExploreExcludedEvents != "discovery,presence.friend" {
		t.Fatalf("normalized explore config = aggressive %v, excluded %q", got.ExploreAggressive, got.ExploreExcludedEvents)
	}
	raw := readPreferencesFile(t, path)
	if raw["explore_aggressive"] != false || raw["explore_excluded_events"] != "discovery,presence.friend" {
		t.Errorf("persisted explore config = %#v / %#v", raw["explore_aggressive"], raw["explore_excluded_events"])
	}
	reloaded := NewApp(&fakeSource{}, network.DefaultServer)
	reloaded.EnablePreferencesPersistence(path)
	if reloaded.Preferences().ExploreAggressive || reloaded.ExploreExcludedEvents() != "discovery,presence.friend" {
		t.Errorf("reloaded explore config = %v / %q", reloaded.ExploreAggressive(), reloaded.ExploreExcludedEvents())
	}
}

func TestPreferencesExplicitServerWinsOverSaved(t *testing.T) {
	path := testPreferencesPath(t)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	raw := []byte(`{"server":"https://saved.example.test","default_screen":"dashboard"}`)
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	app := NewApp(&fakeSource{}, "https://override.example.test")
	app.EnablePreferencesPersistence(path)
	if app.session.server != "https://override.example.test" {
		t.Errorf("startup server = %q, want override", app.session.server)
	}
	if got := app.Preferences().Server; got != "https://saved.example.test" {
		t.Errorf("saved server pref = %q", got)
	}
	if app.nav.router.Path() != pathDashboard {
		t.Errorf("start screen path = %q, want %q", app.nav.router.Path(), pathDashboard)
	}
}

func TestPreferencesCorruptAndNormalized(t *testing.T) {
	path := testPreferencesPath(t)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	app := NewApp(&fakeSource{}, network.DefaultServer)
	app.EnablePreferencesPersistence(path)
	if got := app.Preferences(); got != defaultPreferences(network.DefaultServer) {
		t.Errorf("corrupt file preferences = %+v, want defaults", got)
	}

	raw := []byte(`{
		"version": 99,
		"server": " https://api.example.test/ ",
		"language": "en-US",
		"theme_mode": "neon",
		"accent": "not-a-color",
		"window_opacity": 4,
		"default_screen": "somewhere",
		"explore_mode": "weird",
		"link_collapse_mode": "weird",
		"ip_override_mode": "weird"
	}`)
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	app.EnablePreferencesPersistence(path)
	got := app.Preferences()
	if got.Version != preferencesVersion {
		t.Errorf("version = %d", got.Version)
	}
	if got.Server != "https://api.example.test" {
		t.Errorf("server = %q", got.Server)
	}
	if got.Language != "en" {
		t.Errorf("language en-US = %q, want en", got.Language)
	}
	if got.ThemeMode != ThemeModeSystem {
		t.Errorf("theme mode = %q, want system", got.ThemeMode)
	}
	if got.Accent != "" {
		t.Errorf("bad accent = %q, want empty", got.Accent)
	}
	if got.WindowOpacity != 1 {
		t.Errorf("opacity 4 = %v, want 1", got.WindowOpacity)
	}
	if got.DefaultScreen != DefaultScreenExplore {
		t.Errorf("default screen = %q", got.DefaultScreen)
	}
	if got.ExploreMode != string(network.TimelinePersonalized) || got.LinkCollapseMode != "expand" || got.IPOverrideMode != "off" {
		t.Errorf("hook normalization = %q %q %q", got.ExploreMode, got.LinkCollapseMode, got.IPOverrideMode)
	}
	// Booleans missing from the file keep their defaults.
	if !got.BottomNavHideOnScroll || !got.EnterToSend {
		t.Errorf("missing boolean hooks lost default true: %+v", got)
	}

	if err := os.WriteFile(path, []byte(`{"language":"zh-CN","window_opacity":0.01,"theme_mode":"light","accent":"#aabbcc"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	app.EnablePreferencesPersistence(path)
	got = app.Preferences()
	if got.Language != "zh-Hans" {
		t.Errorf("zh-CN = %q, want zh-Hans", got.Language)
	}
	if got.WindowOpacity != 0.1 {
		t.Errorf("opacity 0.01 = %v, want 0.1", got.WindowOpacity)
	}
	if got.ThemeMode != ThemeModeLight || got.Accent != "#AABBCC" {
		t.Errorf("theme/accent = %q %q", got.ThemeMode, got.Accent)
	}
}

func TestPreferencesStoreDisabledAndOpacityClamp(t *testing.T) {
	app := NewApp(&fakeSource{}, network.DefaultServer)
	// Without EnablePreferencesPersistence changes stay in memory.
	app.setThemeMode(ThemeModeLight)
	if got := app.Preferences().ThemeMode; got != ThemeModeLight {
		t.Errorf("in-memory theme = %q", got)
	}
	if app.prefs.path != "" {
		t.Errorf("prefsPath = %q, want empty", app.prefs.path)
	}

	app.setWindowOpacity(0)
	if got := app.WindowOpacity(); got != 1 {
		t.Errorf("opacity 0 clamped to %v, want 1", got)
	}
	app.setWindowOpacity(0.01)
	if got := app.WindowOpacity(); got != 0.1 {
		t.Errorf("opacity 0.01 clamped to %v, want 0.1", got)
	}
	app.setWindowOpacity(2)
	if got := app.WindowOpacity(); got != 1 {
		t.Errorf("opacity 2 clamped to %v, want 1", got)
	}
}

func TestSavedServerPrefReloadsSessionToken(t *testing.T) {
	dir := t.TempDir()
	prefPath := filepath.Join(dir, "preferences.json")
	sessPath := filepath.Join(dir, "session.json")

	first := NewApp(&fakeSource{}, "https://old.example.test")
	first.EnablePreferencesPersistence(prefPath)
	first.EnableSessionPersistence(sessPath)
	first.setToken("tok-1")

	// Changing the server in Settings keeps the session, as setServer does at
	// runtime, and records the new server in both the preferences and session.
	first.setServer("https://new.example.test")
	first.updatePrefs(func(p *Preferences) { p.Server = "https://new.example.test" })
	first.session.persist()

	// The next launch enables preferences before the session, as main does.
	next := NewApp(&fakeSource{}, network.DefaultServer)
	next.EnablePreferencesPersistence(prefPath)
	next.EnableSessionPersistence(sessPath)
	if next.session.server != "https://new.example.test" {
		t.Errorf("server after reload = %q, want saved server", next.session.server)
	}
	if next.session.token != "tok-1" {
		t.Errorf("token after reload = %q, want tok-1", next.session.token)
	}
}

func TestPreferencesDefaultPathAndLanguageAliases(t *testing.T) {
	if p := DefaultPreferencesPath(); p != "" && filepath.Base(p) != "preferences.json" {
		t.Errorf("DefaultPreferencesPath() = %q", p)
	}
	for in, want := range map[string]string{
		"":             "",
		"system":       "",
		"zh-CN":        "zh-Hans",
		"zh-Hans-CN":   "zh-Hans",
		"zh_TW":        "zh-Hans",
		"en":           "en",
		"en-US":        "en",
		"not a locale": DefaultLanguage,
	} {
		if got := normalizeLanguageTag(in); got != want {
			t.Errorf("normalizeLanguageTag(%q) = %q, want %q", in, got, want)
		}
	}
}
