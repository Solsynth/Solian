package app

import (
	"testing"

	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf/ui"
)

func newSettingsTestApp(t *testing.T, opts ui.TesterOptions, width, height float32) (*App, *ui.Tester, string) {
	t.Helper()
	src := &fakeSource{}
	app := NewApp(src, network.DefaultServer)
	path := testPreferencesPath(t)
	app.EnablePreferencesPersistence(path)
	tt := ui.NewTesterWith(app.View, width, height, opts)
	t.Cleanup(tt.Close)
	pumpUntil(t, tt, "initial explore frame", func() bool { return len(src.timelineRequests()) > 0 })
	app.openSettings()
	pumpUntil(t, tt, "settings page", func() bool { return tt.HasText(locales.SettingsAppearance()) })
	settleMotion(tt)
	return app, tt, path
}

func TestSettingsSectionsQuickLinksAndServerApply(t *testing.T) {
	app, tt, _ := newSettingsTestApp(t, ui.TesterOptions{Now: testNow}, 1280, 1500)

	for _, want := range []string{
		locales.SettingsAppearance(),
		locales.SettingsThemeMode(),
		locales.SeedColor(),
		locales.SettingsWindowOpacity(),
		locales.SettingsDisableAnimation(),
		locales.NavTools(),
		locales.CommunityRealms(),
		locales.NotificationsTitle(),
		locales.CategoriesAndTags(),
		locales.AboutTitle(),
		locales.Language(),
		locales.LanguageFollowSystem(),
		locales.SettingsConnection(),
		locales.SettingsServer(),
		locales.ConnectivitySelfCheck(),
		locales.SettingsCategoryGeneral(),
		locales.SettingsDefaultScreen(),
		locales.NotificationPreferences(),
		locales.SettingsStorage(),
		locales.SettingsClearCache(),
		locales.SettingsStorageDescription(),
		locales.AboutVersion(appVersion),
	} {
		if !tt.HasText(want) {
			t.Errorf("settings page missing %q", want)
		}
	}
	if !tt.HasText("English") || !tt.HasText("简体中文") {
		t.Error("language choices missing endonyms")
	}
	for _, seed := range accentSeeds {
		if !tt.HasText(seed.hex()) {
			t.Errorf("seed swatch %s missing", seed.hex())
		}
	}

	// Existing quick links still open About and return.
	if err := tt.Click(locales.AboutTitle()); err != nil {
		t.Fatalf("open about: %v", err)
	}
	pumpUntil(t, tt, "about page", func() bool { return tt.HasText(locales.AboutDescription()) })
	settleMotion(tt)
	if err := tt.Click(locales.Back()); err != nil {
		t.Fatalf("back from about: %v", err)
	}
	pumpUntil(t, tt, "settings page again", func() bool { return tt.HasText(locales.SettingsAppearance()) })
	settleMotion(tt)

	// The server controls keep applying and reporting as before.
	if err := tt.Click(locales.SettingsApply()); err != nil {
		t.Fatalf("apply server: %v", err)
	}
	pumpUntil(t, tt, "server applied snackbar", func() bool {
		return tt.HasText(locales.SettingsServerApplied(network.DefaultServer))
	})
	if app.session.server != network.DefaultServer {
		t.Errorf("server = %q", app.session.server)
	}
}

func TestSettingsThemeModeEffectAndReload(t *testing.T) {
	app, tt, path := newSettingsTestApp(t, ui.TesterOptions{Now: testNow, Dark: true}, 1280, 1500)
	if app.shell.dark == nil || !app.shell.dark.Peek() {
		t.Fatal("system theme should start dark in a dark appearance")
	}

	if err := tt.Click(locales.SettingsThemeModeLight()); err != nil {
		t.Fatalf("choose light: %v", err)
	}
	pumpUntil(t, tt, "light theme", func() bool {
		return app.Preferences().ThemeMode == ThemeModeLight && app.shell.dark != nil && !app.shell.dark.Peek()
	})
	if raw := readPreferencesFile(t, path); raw["theme_mode"] != ThemeModeLight {
		t.Errorf("theme_mode JSON = %#v, want light", raw["theme_mode"])
	}

	if err := tt.Click(locales.SettingsThemeModeDark()); err != nil {
		t.Fatalf("choose dark: %v", err)
	}
	pumpUntil(t, tt, "dark theme", func() bool {
		return app.Preferences().ThemeMode == ThemeModeDark && app.shell.dark.Peek()
	})
	if raw := readPreferencesFile(t, path); raw["theme_mode"] != ThemeModeDark {
		t.Errorf("theme_mode JSON = %#v, want dark", raw["theme_mode"])
	}

	if err := tt.Click(locales.SettingsThemeModeSystem()); err != nil {
		t.Fatalf("choose system: %v", err)
	}
	pumpUntil(t, tt, "system theme", func() bool {
		return app.Preferences().ThemeMode == ThemeModeSystem && app.shell.dark.Peek()
	})

	// Leave dark saved, then mount a new App in a light appearance.
	app.setThemeMode(ThemeModeDark)
	pumpUntil(t, tt, "dark saved", func() bool { return app.Preferences().ThemeMode == ThemeModeDark })
	tt.Close()

	reloaded := NewApp(&fakeSource{}, network.DefaultServer)
	reloaded.EnablePreferencesPersistence(path)
	tt2 := ui.NewTesterWith(reloaded.View, 1280, 900, ui.TesterOptions{Now: testNow, Dark: false})
	defer tt2.Close()
	pumpUntil(t, tt2, "restored dark theme", func() bool {
		return reloaded.shell.dark != nil && reloaded.shell.dark.Peek()
	})
	if reloaded.Preferences().ThemeMode != ThemeModeDark {
		t.Errorf("reloaded theme mode = %q", reloaded.Preferences().ThemeMode)
	}
}

func TestSettingsLanguageSwitchPersistsAndCatalogFollows(t *testing.T) {
	app, tt, path := newSettingsTestApp(t, ui.TesterOptions{Now: testNow}, 1280, 1500)
	var applied []string
	app.prefs.applier = func(tag string) { applied = append(applied, tag) }

	if err := tt.Click("English"); err != nil {
		t.Fatalf("choose English: %v", err)
	}
	pumpUntil(t, tt, "language en", func() bool { return app.Preferences().Language == "en" })
	if len(applied) == 0 || applied[len(applied)-1] != "en" {
		t.Errorf("locale applier calls = %v, want en", applied)
	}
	if raw := readPreferencesFile(t, path); raw["language"] != "en" {
		t.Errorf("language JSON = %#v, want en", raw["language"])
	}

	if err := tt.Click(locales.LanguageFollowSystem()); err != nil {
		t.Fatalf("choose follow system: %v", err)
	}
	pumpUntil(t, tt, "language system", func() bool { return app.Preferences().Language == "" })
	if len(applied) == 0 || applied[len(applied)-1] != "" {
		t.Errorf("locale applier calls = %v, want trailing empty tag", applied)
	}
	if raw := readPreferencesFile(t, path); raw["language"] != "" {
		t.Errorf("language JSON = %#v, want empty (follow system)", raw["language"])
	}

	// The catalog switches at runtime and the settings page follows.
	defer tt.SetLocale("")
	tt.SetLocale("zh-Hans")
	pumpUntil(t, tt, "settings in zh-Hans", func() bool {
		return locales.SettingsTitle() == locales.In("zh-Hans").SettingsTitle() &&
			tt.HasText(locales.In("zh-Hans").SettingsTitle())
	})
	tt.SetLocale("en")
	pumpUntil(t, tt, "settings in en", func() bool {
		return locales.SettingsTitle() == locales.In("en").SettingsTitle() &&
			tt.HasText(locales.In("en").SettingsTitle())
	})
}

func TestSettingsReduceMotionAccentAndOpacity(t *testing.T) {
	app, tt, path := newSettingsTestApp(t, ui.TesterOptions{Now: testNow}, 1280, 1500)

	if got := motionSetting(true); got != ui.MotionReduced {
		t.Errorf("motionSetting(true) = %v, want MotionReduced", got)
	}
	if got := motionSetting(false); got != ui.MotionSystem {
		t.Errorf("motionSetting(false) = %v, want MotionSystem", got)
	}

	// Disabling animation switches the window to reduced motion through IUF
	// and persists.
	if err := tt.Click(locales.SettingsDisableAnimation()); err != nil {
		t.Fatalf("toggle disable animation: %v", err)
	}
	pumpUntil(t, tt, "animations disabled", func() bool { return app.Preferences().DisableAnimation })
	if raw := readPreferencesFile(t, path); raw["disable_animation"] != true {
		t.Errorf("disable_animation JSON = %#v, want true", raw["disable_animation"])
	}
	settleMotion(tt)

	// Tapping the switch again turns animations back on.
	if err := tt.Click(locales.SettingsDisableAnimation()); err != nil {
		t.Fatalf("toggle animations back: %v", err)
	}
	pumpUntil(t, tt, "animations on", func() bool { return !app.Preferences().DisableAnimation })

	// An accent seed persists and can be reset.
	seed := accentSeeds[2]
	if err := tt.Click(seed.hex()); err != nil {
		t.Fatalf("choose seed %s: %v", seed.hex(), err)
	}
	pumpUntil(t, tt, "accent chosen", func() bool { return app.Preferences().Accent == seed.hex() })
	if raw := readPreferencesFile(t, path); raw["accent"] != seed.hex() {
		t.Errorf("accent JSON = %#v, want %s", raw["accent"], seed.hex())
	}
	// The reset control appears once a seed is set; the server's Reset button
	// shares its label further down, so clear through the same method.
	app.setAccent("")
	pumpUntil(t, tt, "accent cleared", func() bool { return app.Preferences().Accent == "" })

	// Window opacity persists, clamps, and shows its percentage.
	app.setWindowOpacity(0.45)
	pumpUntil(t, tt, "opacity 45%", func() bool {
		return app.Preferences().WindowOpacity == 0.45 && tt.HasText("45%")
	})
	if raw := readPreferencesFile(t, path); raw["window_opacity"] != 0.45 {
		t.Errorf("window_opacity JSON = %#v, want 0.45", raw["window_opacity"])
	}
}

func TestSettingsClearCacheAction(t *testing.T) {
	app, tt, _ := newSettingsTestApp(t, ui.TesterOptions{Now: testNow}, 1280, 1500)
	if len(app.session.queries.cache.Snapshot()) == 0 {
		t.Fatal("expected a cached timeline query before clearing cache")
	}
	before := app.stickers.version.Peek()

	tt.Scroll(ui.Point{X: 640, Y: 700}, 0, 2400)
	tt.Frame()
	if err := tt.Click(locales.SettingsClearCache()); err != nil {
		t.Fatalf("open clear cache confirm: %v", err)
	}
	pumpUntil(t, tt, "clear cache confirmation", func() bool {
		return tt.HasText(locales.SettingsClearCacheConfirm())
	})
	if err := tt.Click(locales.SettingsClearCache()); err != nil {
		t.Fatalf("confirm clear cache: %v", err)
	}
	pumpUntil(t, tt, "cache cleared snackbar", func() bool {
		return tt.HasText(locales.SettingsCacheCleared())
	})
	if got := len(app.session.queries.cache.Snapshot()); got != 0 {
		t.Errorf("query cache entries after clear = %d, want 0", got)
	}
	if app.stickers.version.Peek() <= before {
		t.Errorf("sticker version %d did not advance past %d", app.stickers.version.Peek(), before)
	}
	if tt.HasText(locales.SettingsClearCacheConfirm()) {
		t.Error("confirmation dialog stayed open after clearing")
	}
}

func TestSettingsPersistAcrossNewAppAndStartScreen(t *testing.T) {
	app, tt, path := newSettingsTestApp(t, ui.TesterOptions{Now: testNow}, 1280, 1500)
	app.prefs.applier = func(string) {}

	if err := tt.Click(locales.SettingsDisableAnimation()); err != nil {
		t.Fatalf("disable animation: %v", err)
	}
	pumpUntil(t, tt, "disable animation saved", func() bool { return app.Preferences().DisableAnimation })
	if err := tt.Click(accentSeeds[0].hex()); err != nil {
		t.Fatalf("choose seed: %v", err)
	}
	pumpUntil(t, tt, "seed saved", func() bool { return app.Preferences().Accent == accentSeeds[0].hex() })
	if err := tt.Click("English"); err != nil {
		t.Fatalf("choose English: %v", err)
	}
	pumpUntil(t, tt, "language saved", func() bool { return app.Preferences().Language == "en" })
	app.setDefaultScreen(DefaultScreenChat)
	app.updatePrefs(func(p *Preferences) { p.BottomNavHideOnScroll = false })
	pumpUntil(t, tt, "default screen saved", func() bool {
		return app.Preferences().DefaultScreen == DefaultScreenChat &&
			!app.Preferences().BottomNavHideOnScroll
	})
	want := app.Preferences()
	tt.Close()

	reloaded := NewApp(&fakeSource{}, network.DefaultServer)
	reloaded.EnablePreferencesPersistence(path)
	if got := reloaded.Preferences(); got != want {
		t.Errorf("reloaded preferences = %+v, want %+v", got, want)
	}
	if reloaded.nav.router.Path() != pathChat {
		t.Errorf("start screen = %q, want %q", reloaded.nav.router.Path(), pathChat)
	}

	tt2 := ui.NewTesterWith(reloaded.View, 1280, 900, ui.TesterOptions{Now: testNow})
	defer tt2.Close()
	pumpUntil(t, tt2, "chat start screen", func() bool {
		return reloaded.nav.router.Path() == pathChat
	})
}
