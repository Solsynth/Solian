package app

import (
	"testing"
	"time"

	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf/ui"
)

func narrowSource(n int) *fakeSource {
	src := &fakeSource{}
	posts := make([]network.Post, 0, n)
	for i := 0; i < n; i++ {
		posts = append(posts, makePost(
			"p"+string(rune('a'+i)),
			"Post title "+string(rune('A'+i)),
			"Body content for card",
			time.Duration(i+1)*time.Minute,
		))
	}
	src.setList(func(q network.Query) (network.Page, error) {
		if q.Offset > 0 {
			return network.Page{}, nil
		}
		return network.Page{Posts: posts, Total: len(posts)}, nil
	})
	return src
}

func TestNarrowPostPushesDetailAndSwipeBackClosesIt(t *testing.T) {
	src := narrowSource(2)
	app, tt := newTestApp(src, 430, 780)
	defer tt.Close()
	pumpUntil(t, tt, "feed", func() bool { return tt.HasText("Post title A") })
	if err := tt.Click("Post by iCat: Post title A"); err != nil {
		t.Fatalf("click post: %v", err)
	}
	pumpUntil(t, tt, "detail route", func() bool {
		return app.nav.router.Path() == postPath("pa") && tt.HasText(locales.PostDetails())
	})
	if tt.HasText("Main navigation") {
		t.Error("bottom navigation still shown on post detail")
	}
	if !tt.HasText(locales.Back()) {
		t.Errorf("back button missing on detail: %q", tt.Texts())
	}
	settleMotion(tt)

	// A left-edge swipe right drags the page and closes it.
	tt.Touch(1, ui.TouchBegan, ui.Point{X: 5, Y: 300})
	tt.Touch(1, ui.TouchMoved, ui.Point{X: 200, Y: 305})
	if !app.nav.router.Transitioning() {
		t.Error("swipe back did not preview the page going back")
	}
	settleMotion(tt)
	tt.Touch(1, ui.TouchEnded, ui.Point{X: 200, Y: 305})
	pumpUntil(t, tt, "back on explore", func() bool { return app.nav.router.Path() == pathExplore })
	settleMotion(tt)
	if !tt.HasText("Main navigation") {
		t.Error("bottom navigation missing after returning to explore")
	}
}

func TestNarrowSwipeBackShortDragCancels(t *testing.T) {
	src := narrowSource(2)
	app, tt := newTestApp(src, 430, 780)
	defer tt.Close()
	pumpUntil(t, tt, "feed", func() bool { return tt.HasText("Post title A") })
	if err := tt.Click("Post by iCat: Post title A"); err != nil {
		t.Fatalf("click post: %v", err)
	}
	pumpUntil(t, tt, "detail route", func() bool { return app.nav.router.Path() == postPath("pa") })
	settleMotion(tt)
	tt.Touch(1, ui.TouchBegan, ui.Point{X: 5, Y: 300})
	tt.Touch(1, ui.TouchMoved, ui.Point{X: 60, Y: 300})
	tt.Touch(1, ui.TouchEnded, ui.Point{X: 60, Y: 300})
	settleMotion(tt)
	if app.nav.router.Path() != postPath("pa") {
		t.Fatalf("short swipe closed the page: %s", app.nav.router.Path())
	}
	if app.nav.router.Transitioning() {
		t.Error("cancelled swipe left the router transitioning")
	}
}

func TestNarrowBottomNavFollowsTabRoutesAndDrawerMenu(t *testing.T) {
	src := narrowSource(2)
	app, tt := newTestApp(src, 430, 780)
	defer tt.Close()
	pumpUntil(t, tt, "feed", func() bool { return tt.HasText("Post title A") })
	if !tt.HasText("Main navigation") || !tt.HasText("Open navigation") {
		t.Fatalf("explore missing navigation: %q", tt.Texts())
	}
	// Drawer to Realms: not a bottom-tab route, so the bar leaves and the
	// header keeps the burger.
	if err := tt.Click("Open navigation"); err != nil {
		t.Fatalf("open drawer: %v", err)
	}
	tt.Frame()
	if err := tt.Click(locales.TabRealms()); err != nil {
		t.Fatalf("go realms: %v", err)
	}
	pumpUntil(t, tt, "realms page", func() bool {
		return app.nav.router.Path() == pathRealms && tt.HasText(locales.CommunityRealms())
	})
	if tt.HasText("Main navigation") {
		t.Error("bottom navigation shown on realms")
	}
	if !tt.HasText("Open navigation") {
		t.Errorf("realms missing burger: %q", tt.Texts())
	}
	// Back to Explore via the drawer, then Account through the bottom bar.
	if err := tt.Click("Open navigation"); err != nil {
		t.Fatalf("open drawer on realms: %v", err)
	}
	tt.Frame()
	if err := tt.Click(locales.NavExplore()); err != nil {
		t.Fatalf("go explore: %v", err)
	}
	pumpUntil(t, tt, "explore again", func() bool { return tt.HasText("Post title A") && tt.HasText("Main navigation") })
	if err := tt.Click(locales.NavAccount()); err != nil {
		t.Fatalf("go account: %v", err)
	}
	pumpUntil(t, tt, "account hub", func() bool { return app.nav.router.Path() == pathAccountHub })
	tt.Frame()
	if !tt.HasText("Main navigation") {
		t.Error("bottom navigation missing on the account tab")
	}
	if !tt.HasText("Open navigation") {
		t.Errorf("account hub missing burger: %q", tt.Texts())
	}
	// Dashboard is a bottom-tab route too.
	if err := tt.Click(locales.NavDashboard()); err != nil {
		t.Fatalf("go dashboard: %v", err)
	}
	pumpUntil(t, tt, "dashboard", func() bool { return app.nav.router.Path() == pathDashboard })
	tt.Frame()
	if !tt.HasText("Main navigation") || !tt.HasText("Open navigation") {
		t.Errorf("dashboard missing navigation: %q", tt.Texts())
	}
}

func TestNarrowBottomNavSlidesAwayOnScroll(t *testing.T) {
	src := narrowSource(12)
	app, tt := newTestApp(src, 430, 780)
	defer tt.Close()
	pumpUntil(t, tt, "feed", func() bool { return tt.HasText("Post title A") && tt.HasText("Main navigation") })
	tt.Scroll(ui.Point{X: 215, Y: 400}, 0, 300)
	pumpUntil(t, tt, "scroll down hides bar", func() bool { return app.shell.bottomNavHidden.Peek() })
	settleMotion(tt)
	navDown, ok := tt.Find("Main navigation")
	if !ok {
		t.Fatal("hidden bottom nav was removed instead of sliding away")
	}
	if navDown.Y < 780 {
		t.Errorf("hidden bottom nav at Y=%v, want off screen", navDown.Y)
	}
	tt.Scroll(ui.Point{X: 215, Y: 400}, 0, -300)
	pumpUntil(t, tt, "scroll up shows bar", func() bool { return !app.shell.bottomNavHidden.Peek() })
	settleMotion(tt)
	navUp, _ := tt.Find("Main navigation")
	if navUp.Y >= 780 {
		t.Errorf("bottom nav did not return on screen: Y=%v", navUp.Y)
	}
}

func TestNarrowSafeAreaContentAndComposeRoute(t *testing.T) {
	src := narrowSource(8)
	app, tt := newTestApp(src, 430, 932)
	defer tt.Close()
	tt.SetInsets(47, 0, 34, 0)
	pumpUntil(t, tt, "feed", func() bool { return tt.HasText("Post title A") })
	settleMotion(tt)

	// The feed paints into the bottom safe area below the floating nav.
	// The edge fade blends it slightly, so look for content over the page
	// background anywhere in the inset band.
	img := tt.Image()
	b := img.Bounds()
	painted := false
	for y := 898; y < 932; y++ {
		r, g, bl, _ := img.RGBAAt(b.Min.X+215, b.Min.Y+y).RGBA()
		if r>>8 != 250 || g>>8 != 247 || bl>>8 != 249 {
			painted = true
			break
		}
	}
	if !painted {
		t.Error("no feed content painted into the bottom safe area")
	}

	// At the end, the last card clears the bottom navigation (whose top
	// sits 12 + 56 above the bottom safe area).
	tt.Scroll(ui.Point{X: 215, Y: 500}, 0, 10000)
	settleMotion(tt)
	lastCard, ok := tt.Find("Post by iCat: Post title H")
	if !ok {
		t.Fatalf("last card missing at end: %q", tt.Texts())
	}
	navTop := float32(932 - 34 - 12 - 56)
	if lastCard.Y+lastCard.H > navTop+1 {
		t.Errorf("last card bottom = %v overlaps nav top %v", lastCard.Y+lastCard.H, navTop)
	}
	tt.Scroll(ui.Point{X: 215, Y: 500}, 0, -10000)
	settleMotion(tt)

	// The floating header clears the status bar.
	if btn, ok := tt.Find("Open navigation"); !ok || btn.Y < 47 {
		t.Errorf("header burger at %+v, want below top inset 47", btn)
	}

	// On narrow screens the composer is a pushed full-page route, not the
	// wide floating dock.
	if err := tt.Click(locales.Compose()); err != nil {
		t.Fatalf("open compose menu: %v", err)
	}
	pumpUntil(t, tt, "compose chooser", func() bool { return tt.HasText(locales.ComposeMenuTitle()) })
	if err := tt.Click(locales.ComposeOptionPost()); err != nil {
		t.Fatalf("choose post: %v", err)
	}
	pumpUntil(t, tt, "compose page", func() bool { return app.nav.router.Path() == pathComposePost })
	tt.Frame()
	if !tt.HasText(locales.ComposeMomentTitle()) {
		t.Errorf("compose page title missing: %q", tt.Texts())
	}
	if tt.HasText(locales.ComposeExpand()) {
		t.Error("wide floating dock shown on narrow compose")
	}
}

func TestNarrowDrawerAccountHeaderAndScrimDismiss(t *testing.T) {
	src := narrowSource(2)
	app, tt := newTestApp(src, 430, 780)
	defer tt.Close()
	pumpUntil(t, tt, "feed", func() bool { return tt.HasText("Post title A") })

	// Signed-in identity appears in the drawer's 120 DIP account banner card.
	app.session.me.Set(&network.CurrentAccount{ID: "u1", Name: "icat", Nick: "iCat"})
	if err := tt.Click("Open navigation"); err != nil {
		t.Fatalf("open drawer: %v", err)
	}
	settleMotion(tt)
	if !tt.HasText("iCat") || !tt.HasText("@icat") {
		t.Errorf("signed-in account header missing: %q", tt.Texts())
	}

	// Clicking the scrim outside the 304 DIP drawer dismisses it.
	tt.ClickAt(ui.Point{X: 380, Y: 400})
	settleMotion(tt)
	if app.shell.menuOpen.Peek() {
		t.Fatal("drawer stayed open after tapping scrim")
	}

	// Reopening and tapping the account banner navigates to Account Hub.
	if err := tt.Click("Open navigation"); err != nil {
		t.Fatalf("reopen drawer: %v", err)
	}
	settleMotion(tt)
	if err := tt.Click("@icat"); err != nil {
		t.Fatalf("tap drawer account banner: %v", err)
	}
	pumpUntil(t, tt, "account hub", func() bool {
		return app.nav.router.Path() == pathAccountHub && !app.shell.menuOpen.Peek()
	})
}

func TestWideRailMenuOpensDrawer(t *testing.T) {
	src := narrowSource(2)
	app, tt := newTestApp(src, 1280, 900)
	defer tt.Close()
	pumpUntil(t, tt, "feed", func() bool { return tt.HasText("Post title A") })

	// The rail's footer burger opens the navigation drawer, not Settings.
	if err := tt.Click(locales.NavMenu()); err != nil {
		t.Fatalf("click rail menu: %v", err)
	}
	pumpUntil(t, tt, "drawer open", func() bool { return app.shell.menuOpen.Peek() })
	settleMotion(tt)
	if app.nav.router.Path() == pathSettings {
		t.Fatal("rail menu navigated to settings instead of opening the drawer")
	}
	if tt.Animating() {
		t.Error("drawer transition still animating after settle")
	}
	if !tt.HasText(locales.NotLoggedIn()) {
		t.Errorf("drawer header missing on wide window: %q", tt.Texts())
	}

	// Picking a destination in the drawer navigates and dismisses it.
	if err := tt.Click(locales.NavWallet()); err != nil {
		t.Fatalf("click drawer wallet: %v", err)
	}
	pumpUntil(t, tt, "wallet via drawer", func() bool {
		return app.nav.router.Path() == pathWallet && !app.shell.menuOpen.Peek()
	})
}
