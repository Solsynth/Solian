package ui

import (
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf/licenses"
	"src.solsynth.dev/islandui/iuf/ui"
)

func TestAboutPageLayoutAndActions(t *testing.T) {
	src := &fakeSource{}
	app := NewApp(src, network.DefaultServer)
	tt := ui.NewTesterWith(app.View, 1280, 1200, ui.TesterOptions{Now: testNow})
	t.Cleanup(tt.Close)
	pumpUntil(t, tt, "initial explore frame", func() bool { return len(src.timelineRequests()) > 0 })

	app.openAbout()
	pumpUntil(t, tt, "about page", func() bool { return tt.HasText(locales.AboutDescription()) })
	settleMotion(tt)

	for _, want := range []string{
		"Solian",
		locales.AboutVersion(appVersion),
		locales.AboutDescription(),
		strings.ToUpper(locales.AboutAppInfo()),
		network.DefaultServer,
		appBundleID,
		runtime.Version(),
		strings.ToUpper(locales.AboutLinks()),
		locales.AboutWebsite(),
		locales.AboutPrivacyPolicy(),
		locales.TermsLink(),
		locales.AboutOpenSourceLicenses(),
		strings.ToUpper(locales.AboutDeveloper()),
		locales.AboutContactUs(),
		solianContactMail,
		locales.AboutLicense(),
		locales.AboutLicenseContent(),
		locales.AboutCopyright(strconv.Itoa(time.Now().Year())),
		locales.AboutMadeWith(),
	} {
		if !tt.HasText(want) {
			t.Errorf("about page missing %q", want)
		}
	}

	// Copy button writes to clipboard and shows confirmation snackbar.
	if err := tt.Click(locales.CopyToClipboardTooltip()); err != nil {
		t.Fatalf("copy button click: %v", err)
	}
	pumpUntil(t, tt, "copied snackbar", func() bool { return tt.HasText(locales.CopiedToClipboard()) })
	if got := tt.Clipboard(); got != network.DefaultServer {
		t.Errorf("clipboard = %q, want %q", got, network.DefaultServer)
	}
}

func TestOpenSourceLicensesPageBrowseExpandSearchCopy(t *testing.T) {
	src := &fakeSource{}
	app := NewApp(src, network.DefaultServer)
	tt := ui.NewTesterWith(app.View, 1280, 1200, ui.TesterOptions{Now: testNow})
	t.Cleanup(tt.Close)
	pumpUntil(t, tt, "initial explore frame", func() bool { return len(src.timelineRequests()) > 0 })

	app.openAbout()
	pumpUntil(t, tt, "about page", func() bool { return tt.HasText(locales.AboutOpenSourceLicenses()) })
	settleMotion(tt)

	if err := tt.Click(locales.AboutOpenSourceLicenses()); err != nil {
		t.Fatalf("open licenses: %v", err)
	}
	pumpUntil(t, tt, "licenses page", func() bool {
		return tt.HasText("github.com/coder/websocket") && tt.HasText("Nunito")
	})
	settleMotion(tt)

	// Verify SPDX badges from generated JSON and registered assets.
	for _, want := range []string{
		locales.AboutLicensesSummary(len(licenses.All())),
		"github.com/coder/websocket",
		"ISC",
		"github.com/go-text/typesetting",
		"Unlicense OR BSD-3-Clause",
		"src.solsynth.dev/islandui/iuf",
		"OFL-1.1",
		"Material Symbols",
	} {
		if !tt.HasText(want) {
			t.Errorf("licenses page missing %q", want)
		}
	}

	// Expanding a row reveals the license text with motion and copy button.
	if err := tt.Click("github.com/coder/websocket"); err != nil {
		t.Fatalf("expand websocket license: %v", err)
	}
	if !tt.Animating() {
		t.Error("expected animation when expanding license row")
	}
	pumpUntil(t, tt, "expanded license text", func() bool {
		return tt.HasText(locales.AboutLicensesCopy()) && tt.HasText("Permission to use, copy, modify")
	})
	settleMotion(tt)

	if err := tt.Click(locales.AboutLicensesCopy()); err != nil {
		t.Fatalf("copy license: %v", err)
	}
	pumpUntil(t, tt, "copied license snackbar", func() bool { return tt.HasText(locales.CopiedToClipboard()) })
	if !strings.Contains(tt.Clipboard(), "Permission to use, copy, modify") {
		t.Errorf("clipboard missing license text: %q", tt.Clipboard())
	}

	// Search filters rows and shows empty state for no matches.
	if err := tt.Click(locales.AboutLicensesSearchPlaceholder()); err != nil {
		t.Fatalf("focus search field: %v", err)
	}
	tt.Type("no-such-package-xyz")
	pumpUntil(t, tt, "empty search state", func() bool {
		return tt.HasText(locales.SearchNoResults())
	})

	// Back returns to About.
	if err := tt.Click(locales.Back()); err != nil {
		t.Fatalf("back from licenses: %v", err)
	}
	pumpUntil(t, tt, "about page again", func() bool {
		return tt.HasText(locales.AboutDescription())
	})
}
