package app

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf/ui"
)

type activityStubSource struct {
	*fakeSource
	mu        sync.Mutex
	logs      []network.ActionLog
	lastQuery string
	punished  []network.Punishment
}

func (s *activityStubSource) ListActionLogs(ctx context.Context, offset, take int, action string) ([]network.ActionLog, int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.lastQuery = action
	filtered := make([]network.ActionLog, 0, len(s.logs))
	for _, l := range s.logs {
		if action == "" || strings.Contains(l.Action, action) {
			filtered = append(filtered, l)
		}
	}
	return filtered, len(filtered), nil
}

func (s *activityStubSource) ListMyPunishments(ctx context.Context, offset, take int) ([]network.Punishment, int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]network.Punishment(nil), s.punished...), len(s.punished), nil
}

func TestActionLogsPageFilterAndCards(t *testing.T) {
	ip := "203.0.113.7"
	src := &activityStubSource{
		fakeSource: &fakeSource{},
		logs: []network.ActionLog{
			{
				ID: "l1", Action: "account.login", IPAddress: &ip,
				Location:  &network.GeoPoint{City: "Shanghai", Country: "China"},
				AccountID: "u1", CreatedAt: testNow.Add(-10 * time.Minute),
			},
			{
				ID: "l2", Action: "account.password_change",
				AccountID: "u1", CreatedAt: testNow.Add(-2 * time.Hour),
			},
		},
	}
	app, tt := newTestApp(src, 1280, 900)
	tt.Frame()
	app.openActionLogs()
	pumpUntil(t, tt, "action logs loaded", func() bool {
		return tt.HasText("account.login") && tt.HasText("account.password_change")
	})
	if !tt.HasText("Shanghai, China") || !tt.HasText("203.0.113.7") {
		t.Fatalf("action log location/IP missing; texts=%q", tt.Texts())
	}
	if err := tt.Focus(locales.SearchByAction()); err != nil {
		t.Fatalf("focus action search: %v", err)
	}
	tt.Type("password")
	pumpUntil(t, tt, "filtered by action", func() bool {
		src.mu.Lock()
		defer src.mu.Unlock()
		return src.lastQuery == "password" && tt.HasText("account.password_change") && !tt.HasText("account.login")
	})
}

func TestPunishmentsPageCards(t *testing.T) {
	expires := testNow.Add(48 * time.Hour)
	creator := &network.Account{
		ID: "a1", Name: "mod", Nick: "Moderator",
		Profile: &network.AccountProfile{},
	}
	src := &activityStubSource{
		fakeSource: &fakeSource{},
		punished: []network.Punishment{
			{
				ID: "abcdef1234567890", Reason: "Spamming links", Type: network.PunishmentTypeBlockLogin,
				ExpiredAt: &expires, BlockedPermissions: []string{"chat.send", "drive.*"},
				AccountID: "u1", Creator: creator, CreatedAt: testNow.Add(-24 * time.Hour),
			},
			{
				ID: "fedcba0987654321", Reason: "Warned", Type: network.PunishmentTypeStrike,
				AccountID: "u1", CreatedAt: testNow.Add(-72 * time.Hour),
			},
		},
	}
	app, tt := newTestApp(src, 1280, 900)
	tt.Frame()
	app.openPunishments()
	pumpUntil(t, tt, "punishments loaded", func() bool {
		return tt.HasText("Spamming links") && tt.HasText("Warned")
	})
	for _, want := range []string{
		locales.PunishmentTypeBlockLogin(), locales.PunishmentTypeStrike(),
		"#abcdef12", "chat.send", "drive.*", locales.PunishmentBlockedPermissions(),
		locales.PunishmentFrom("Moderator"),
	} {
		if !tt.HasText(want) {
			t.Fatalf("punishment card missing %q; texts=%q", want, tt.Texts())
		}
	}
}

func TestAccountSettingsOpensActivityPages(t *testing.T) {
	app, tt := newTestApp(&activityStubSource{fakeSource: &fakeSource{}}, 1280, 900)
	tt.Frame()
	app.session.me.Set(&network.CurrentAccount{ID: "u1", Name: "me", Nick: "Me"})
	tt.Frame()
	app.openAccountSettings()
	pumpUntil(t, tt, "account settings", func() bool {
		return tt.HasText(locales.AccountSettings()) && tt.HasText(locales.ActionLogs()) && tt.HasText(locales.Punishments())
	})
	tt.Scroll(ui.Point{X: 900, Y: 500}, 0, 1100)
	tt.Frame()
	if err := tt.Click(locales.ActionLogs()); err != nil {
		t.Fatalf("open action logs: %v", err)
	}
	pumpUntil(t, tt, "action logs page", func() bool {
		return app.nav.router.Path() == pathActionLogs && tt.HasText(locales.NoActionLogs()) &&
			tt.HasText(locales.SignOut())
	})
	// The left account sidebar stays mounted beside the nested page and the
	// nested header pops back to the previous account page.
	if !tt.HasText(locales.AccountSettings()) {
		t.Fatalf("account sidebar missing beside nested page; texts=%q", tt.Texts())
	}
	if err := tt.Click(locales.Back()); err != nil {
		t.Fatalf("nested back: %v", err)
	}
	pumpUntil(t, tt, "back to account settings", func() bool {
		return app.nav.router.Path() == pathAccountSettings &&
			tt.HasText(locales.AccountActivityTitle())
	})
}

func TestAccountWideRootKeepsNestedSplitShell(t *testing.T) {
	app, tt := newTestApp(&activityStubSource{fakeSource: &fakeSource{}}, 1280, 900)
	tt.Frame()
	app.session.me.Set(&network.CurrentAccount{ID: "u1", Name: "me", Nick: "Me"})
	tt.Frame()
	app.replaceRoute(pathAccountHub)
	pumpUntil(t, tt, "account hub split", func() bool {
		return app.nav.router.Path() == pathAccountHub && tt.HasText(locales.NotificationsTitle())
	})
	settleMotion(tt)
	rootRow, ok := tt.Find(locales.NotificationsTitle())
	if !ok {
		t.Fatalf("hub row missing on wide root; texts=%q", tt.Texts())
	}
	// Solian's AccountScreen keeps the hub in the left sidebar even when no
	// nested route is open, leaving the nested AutoRouter's card empty: the
	// hub row sits left of the window midpoint instead of in a centered
	// full-width column.
	if rootRow.X+rootRow.W > 640 {
		t.Fatalf("wide account root spans the window: hub row %+v", rootRow)
	}

	// Opening a nested route keeps the hub at the same rail position.
	app.openAccountSettings()
	pumpUntil(t, tt, "account settings nested", func() bool {
		return app.nav.router.Path() == pathAccountSettings && tt.HasText(locales.AccountActivityTitle())
	})
	settleMotion(tt)
	nestedRow, ok := tt.Find(locales.NotificationsTitle())
	if !ok {
		t.Fatalf("hub row missing beside nested page; texts=%q", tt.Texts())
	}
	if nestedRow != rootRow {
		t.Fatalf("hub moved between root and nested: root=%+v nested=%+v", rootRow, nestedRow)
	}

	// Back to the root keeps the split shell.
	if err := tt.Click(locales.Back()); err != nil {
		t.Fatalf("back to hub: %v", err)
	}
	pumpUntil(t, tt, "back to hub root", func() bool {
		return app.nav.router.Path() == pathAccountHub && !tt.HasText(locales.AccountActivityTitle())
	})
	settleMotion(tt)
	backRow, ok := tt.Find(locales.NotificationsTitle())
	if !ok {
		t.Fatalf("hub row missing after back; texts=%q", tt.Texts())
	}
	if backRow != rootRow {
		t.Fatalf("hub moved after back: root=%+v back=%+v", rootRow, backRow)
	}
}

func TestAccountNestedPushKeepsShellStill(t *testing.T) {
	app, tt := newTestApp(&activityStubSource{fakeSource: &fakeSource{}}, 1280, 900)
	defer tt.Close()
	tt.Frame()
	app.session.me.Set(&network.CurrentAccount{ID: "u1", Name: "me", Nick: "Me"})
	tt.Frame()
	app.replaceRoute(pathAccountHub)
	pumpUntil(t, tt, "account hub split", func() bool {
		return app.nav.router.Path() == pathAccountHub && tt.HasText(locales.NotificationsTitle())
	})
	settleMotion(tt)
	before, ok := tt.Find(locales.NotificationsTitle())
	if !ok {
		t.Fatalf("hub row missing; texts=%q", tt.Texts())
	}
	app.openAccountSettings()
	tt.Advance(120 * time.Millisecond)
	if !app.nav.router.Transitioning() {
		t.Fatal("nested push did not transition")
	}
	mid, ok := tt.Find(locales.NotificationsTitle())
	if !ok || mid != before {
		t.Fatalf("shell moved while nested page pushed: before=%+v mid=%+v ok=%v", before, mid, ok)
	}
	tt.Advance(time.Second)
	after, ok := tt.Find(locales.NotificationsTitle())
	if !ok || after != before {
		t.Fatalf("shell moved after nested push: before=%+v after=%+v ok=%v", before, after, ok)
	}
}

func TestAccountNestedPageNarrowHidesSidebarAndPopsToHub(t *testing.T) {
	app, tt := newTestApp(&activityStubSource{fakeSource: &fakeSource{}}, 420, 760)
	tt.Frame()
	app.session.me.Set(&network.CurrentAccount{ID: "u1", Name: "me", Nick: "Me"})
	tt.Frame()
	app.replaceRoute(pathAccountHub)
	pumpUntil(t, tt, "account hub", func() bool {
		return app.nav.router.Path() == pathAccountHub && tt.HasText(locales.AccountSettings())
	})
	tt.Scroll(ui.Point{X: 210, Y: 400}, 0, 900)
	tt.Frame()
	if err := tt.Click(locales.AccountSettings()); err != nil {
		t.Fatalf("open account settings: %v", err)
	}
	pumpUntil(t, tt, "settings narrow", func() bool {
		return app.nav.router.Path() == pathAccountSettings && tt.HasText(locales.AccountActivityTitle())
	})
	settleMotion(tt)
	if tt.HasText(locales.SignOut()) {
		t.Fatalf("narrow nested page should not keep the sidebar; texts=%q", tt.Texts())
	}
	if err := tt.Click(locales.Back()); err != nil {
		t.Fatalf("narrow back: %v", err)
	}
	pumpUntil(t, tt, "narrow back to hub", func() bool {
		return app.nav.router.Path() == pathAccountHub && tt.HasText(locales.AccountSettings()) &&
			!tt.HasText(locales.AccountActivityTitle())
	})
}
