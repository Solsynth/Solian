package ui

import (
	"testing"

	"solian/internal/network"
	"solian/locales"
)

func TestDeepLinkParsingMirrorsSolian(t *testing.T) {
	for _, tc := range []struct {
		raw  string
		path string
		ok   bool
	}{
		{"solian://posts/abc", "/posts/abc", true},
		{"https://solian.app/posts/abc/", "/posts/abc", true},
		{"https://solian.app", "/", true},
		{"solian:///posts/abc", "/posts/abc", true},
		{"solian://search?q=solar", "/search", true},
		{"https://api.solian.app/posts/abc", "", false},
		{"https://example.com/posts/abc", "", false},
	} {
		got, ok := actionURIToRoutePath(tc.raw)
		if ok != tc.ok || got != tc.path {
			t.Errorf("actionURIToRoutePath(%q) = %q, %v; want %q, %v", tc.raw, got, ok, tc.path, tc.ok)
		}
	}
	if got, ok := actionURIToRoutePath("/dashboard"); !ok || got != "/dashboard" {
		t.Errorf("bare path = %q, %v", got, ok)
	}

	if got, ok := parseWalletTransferRequestID("solian://wallet/transfer/requests/req-1"); !ok || got != "req-1" {
		t.Errorf("wallet transfer scheme = %q, %v", got, ok)
	}
	if got, ok := parseWalletTransferRequestID("https://solian.app/wallet/transfer/requests/req-2/"); !ok || got != "req-2" {
		t.Errorf("wallet transfer web = %q, %v", got, ok)
	}
	if got, ok := parseAuthQRChallengeID("solian://auth/qr/challenge-1"); !ok || got != "challenge-1" {
		t.Errorf("auth qr = %q, %v", got, ok)
	}
	if got, ok := parseWalletOrderID("solian://orders/order-1"); !ok || got != "order-1" {
		t.Errorf("order = %q, %v", got, ok)
	}
	if got, ok := parsePostLinkID("https://solian.app/posts/post-1"); !ok || got != "post-1" {
		t.Errorf("post link = %q, %v", got, ok)
	}
	if got, ok := parseShareMediaRef("solian://share/m/media-1"); !ok || got != "media-1" {
		t.Errorf("share ref = %q, %v", got, ok)
	}
	if got, ok := parseChatRoomShareLink("https://solian.app/chat/solsynth/design"); !ok || got.Scope != "solsynth" || got.Slug != "design" {
		t.Errorf("chat share = %+v, %v", got, ok)
	}
	if got, ok := parsePhysicalPassportDeepLink("solian://phpass/tag-1"); !ok || got.TagID != "tag-1" {
		t.Errorf("passport = %+v, %v", got, ok)
	}
	if got, ok := parsePhysicalPassportDeepLink("https://solian.app/phpass/tag-2?x=1"); !ok || got.TagID != "tag-2" {
		t.Errorf("passport web = %+v, %v", got, ok)
	}
	if got, ok := solianLinkBrowserURL("solian://posts/123"); !ok || got != "https://www.solian.app/posts/123" {
		t.Errorf("browser url = %q, %v", got, ok)
	}
}

func TestOpenDeepLinkRoutesNativeDestinations(t *testing.T) {
	src := &fakeSource{}
	src.setList(func(q network.Query) (network.Page, error) {
		return network.Page{}, nil
	})
	app, tt := newTestApp(src, 1280, 800)
	defer tt.Close()
	pumpUntil(t, tt, "app ready", func() bool { return tt.HasText(locales.NavExplore()) })

	app.OpenDeepLink("https://solian.app/search?q=solar")
	pumpUntil(t, tt, "search deep link", func() bool {
		return app.nav.Router.Path() == pathSearch && app.nav.Router.Query("q") == "solar"
	})

	app.OpenDeepLink("solian://chat/room-1")
	pumpUntil(t, tt, "chat deep link", func() bool {
		return app.nav.Router.Path() == chatRoomPath("room-1")
	})

	app.OpenDeepLink("solian://dashboard")
	pumpUntil(t, tt, "dashboard deep link", func() bool {
		return app.nav.Router.Path() == pathDashboard
	})

	// The wallet's old nested web path still opens the standalone wallet page.
	app.OpenDeepLink("https://solian.app/account/wallet")
	pumpUntil(t, tt, "wallet deep link", func() bool {
		return app.nav.Router.Path() == pathWallet && !tt.HasText(locales.PageNotFound())
	})

	app.OpenDeepLink("solian://notifications")
	pumpUntil(t, tt, "notifications deep link", func() bool {
		return app.notices.dialogOpen.Get()
	})

	if app.applyDeepLink("https://example.com/nope") {
		t.Error("unknown non-Solian link should not be handled in-app")
	}
	if !app.applyDeepLink("solian://posts/post-9") {
		t.Error("post link should be handled in-app")
	}
}
