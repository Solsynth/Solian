package ui

import (
	"testing"

	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf/ui"
)

// The Settings quick links offer the updater the app wires in, under the
// label it gives for the current language.
func TestSettingsUpdateCheckerRow(t *testing.T) {
	src := &fakeSource{}
	app := NewApp(src, network.DefaultServer)
	app.EnablePreferencesPersistence(testPreferencesPath(t))
	checked := 0
	app.SetUpdateChecker(
		func() string { return "Check for Updates…" },
		func() { checked++ },
	)
	tt := ui.NewTesterWith(app.View, 1280, 1500, ui.TesterOptions{Now: testNow})
	t.Cleanup(tt.Close)
	pumpUntil(t, tt, "initial explore frame", func() bool { return len(src.timelineRequests()) > 0 })
	app.openSettings()
	pumpUntil(t, tt, "settings page", func() bool { return tt.HasText(locales.SettingsAppearance()) })
	settleMotion(tt)

	if !tt.HasText("Check for Updates…") {
		t.Fatalf("settings missing update row; texts = %q", tt.Texts())
	}
	if err := tt.Click("Check for Updates…"); err != nil {
		t.Fatalf("click update row: %v", err)
	}
	if checked != 1 {
		t.Fatalf("update check ran %d times, want 1", checked)
	}
}
