package ui

import (
	"context"
	"testing"
	"time"

	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf/ui"
)

type extendedSource struct {
	*fakeSource
	realms                   []network.Realm
	boost                    network.RealmBoostStatus
	labels                   []network.RealmLabel
	members                  []network.RealmMember
	status                   network.AccountStatus
	badges                   []network.AccountBadge
	board                    []network.AccountBoardItem
	credits                  float64
	timeline                 []network.AccountTimelineItem
	wallets                  []network.Wallet
	txs                      []network.Transaction
	funds                    []network.WalletFund
	orders                   []network.WalletOrder
	rooms                    []network.ChatRoom
	messages                 []network.ChatMessage
	notifications            []network.Notification
	markAllNotificationsRead int
	createdPosts             []network.CreatePostRequest
}

func (e *extendedSource) ListChatRooms(ctx context.Context) ([]network.ChatRoom, error) {
	return e.rooms, nil
}

func (e *extendedSource) ListChatMessages(ctx context.Context, roomID string, offset, take int) ([]network.ChatMessage, error) {
	return e.messages, nil
}

func (e *extendedSource) SendChatMessage(ctx context.Context, roomID, content string) (network.ChatMessage, error) {
	return network.ChatMessage{ID: "m-new", RoomID: roomID, Content: content, CreatedAt: time.Now()}, nil
}

func (e *extendedSource) ListNotifications(ctx context.Context, offset, take int) ([]network.Notification, error) {
	return e.notifications, nil
}

func (e *extendedSource) MarkAllNotificationsRead(ctx context.Context) error {
	e.mu.Lock()
	e.markAllNotificationsRead++
	e.mu.Unlock()
	return nil
}

func (e *extendedSource) CreatePost(ctx context.Context, req network.CreatePostRequest) (network.Post, error) {
	e.mu.Lock()
	e.createdPosts = append(e.createdPosts, req)
	e.mu.Unlock()
	return network.Post{ID: "new-post", Title: req.Title, Content: req.Content, Type: req.Type}, nil
}

func (e *extendedSource) lastCreatedPost() (network.CreatePostRequest, bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if len(e.createdPosts) == 0 {
		return network.CreatePostRequest{}, false
	}
	return e.createdPosts[len(e.createdPosts)-1], true
}

func (e *extendedSource) GetCurrentAccount(ctx context.Context) (network.CurrentAccount, error) {
	return network.CurrentAccount{ID: "u1", Name: "icat", Nick: "iCat"}, nil
}

func (e *extendedSource) GetMyCredits(ctx context.Context) (float64, error) {
	return e.credits, nil
}

func (e *extendedSource) GetMyLeveling(ctx context.Context) (network.AccountLeveling, error) {
	return network.AccountLeveling{Level: 5, XP: 250}, nil
}

func (e *extendedSource) GetMyBadges(ctx context.Context) ([]network.AccountBadge, error) {
	return e.badges, nil
}

func (e *extendedSource) GetRealmBoostStatus(ctx context.Context, slug string) (network.RealmBoostStatus, error) {
	return e.boost, nil
}

func (e *extendedSource) ListRealmLabels(ctx context.Context, slug string) ([]network.RealmLabel, error) {
	return e.labels, nil
}

func (e *extendedSource) ListRealmMembers(ctx context.Context, slug string, offset, take int) ([]network.RealmMember, error) {
	return e.members, nil
}

func (e *extendedSource) ListWallets(ctx context.Context) ([]network.Wallet, error) {
	return e.wallets, nil
}

func (e *extendedSource) ListTransactions(ctx context.Context, offset, take int) ([]network.Transaction, error) {
	return e.txs, nil
}

func (e *extendedSource) GetTransaction(ctx context.Context, id string) (network.Transaction, error) {
	for _, tx := range e.txs {
		if tx.ID == id {
			return tx, nil
		}
	}
	return network.Transaction{}, nil
}

func (e *extendedSource) ListWalletFunds(ctx context.Context, offset, take int) ([]network.WalletFund, error) {
	return e.funds, nil
}

func (e *extendedSource) ListWalletOrders(ctx context.Context, offset, take int) ([]network.WalletOrder, error) {
	return e.orders, nil
}

func (e *extendedSource) ListPublicRealms(ctx context.Context, query string, offset, take int) (network.RealmPage, error) {
	return network.RealmPage{Realms: e.realms, Total: len(e.realms)}, nil
}

func (e *extendedSource) GetRealm(ctx context.Context, slug string) (network.Realm, error) {
	for _, r := range e.realms {
		if r.Slug == slug {
			return r, nil
		}
	}
	return network.Realm{Slug: slug, Name: slug}, nil
}

func (e *extendedSource) GetAccountStatus(ctx context.Context, name string) (network.AccountStatus, error) {
	return e.status, nil
}

func (e *extendedSource) GetAccountBadges(ctx context.Context, name string) ([]network.AccountBadge, error) {
	return e.badges, nil
}

func (e *extendedSource) GetAccountBoard(ctx context.Context, name string) ([]network.AccountBoardItem, error) {
	return e.board, nil
}

func (e *extendedSource) GetAccountCredits(ctx context.Context, name string) (float64, error) {
	return e.credits, nil
}

func (e *extendedSource) ListAccountTimeline(ctx context.Context, name string, offset, take int) (network.AccountTimelinePage, error) {
	return network.AccountTimelinePage{Items: e.timeline, Total: len(e.timeline)}, nil
}

func TestSearchRealmsSettingsAboutAndAccountPages(t *testing.T) {
	now := time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)
	fs := &fakeSource{
		list: func(q network.Query) (network.Page, error) {
			return network.Page{
				Posts: []network.Post{{
					ID:        "p1",
					Title:     "Solar post",
					Content:   "Hello from realm",
					CreatedAt: now,
					Publisher: &network.Publisher{
						Name:    "iCat",
						Nick:    "iCat",
						Account: &network.Account{Name: "icat"},
					},
				}},
				Total: 1,
			}, nil
		},
	}
	src := &extendedSource{
		fakeSource: fs,
		realms: []network.Realm{{
			ID:          "r1",
			Slug:        "solar",
			Name:        "Solar Hub",
			Description: "Community realm",
			IsCommunity: true,
			BoostLevel:  2,
		}},
		boost: network.RealmBoostStatus{BoostLevel: 2},
		labels: []network.RealmLabel{{
			ID:   "l1",
			Name: "News",
		}},
		members: []network.RealmMember{{
			ID:      "m1",
			Nick:    "Alice",
			Account: &network.Account{Name: "alice"},
		}},
		wallets: []network.Wallet{{
			ID:        "w1",
			Name:      "Main Wallet",
			IsPrimary: true,
			Pockets: []network.WalletPocket{
				{Currency: "points", Amount: 120.5},
				{Currency: "golds", Amount: 5.0},
			},
		}},
		txs: []network.Transaction{{
			ID:        "tx-1",
			Amount:    12.5,
			Currency:  "points",
			Status:    2,
			Remarks:   "Coffee reward",
			CreatedAt: now.Add(-10 * time.Minute),
		}},
		funds: []network.WalletFund{{
			ID:           "f1",
			Message:      "Server fund",
			Currency:     "golds",
			IsRaising:    true,
			TargetAmount: 10,
			RaisedAmount: 2,
			Status:       1,
		}},
		orders: []network.WalletOrder{{
			ID:       "o1",
			Remarks:  "Stickers pack",
			Currency: "points",
			Amount:   30,
			Status:   1,
		}},
		rooms: []network.ChatRoom{{
			ID:          "room-1",
			Name:        "General Chat",
			Description: "Say hi",
		}},
		messages: []network.ChatMessage{{
			ID:        "msg-1",
			RoomID:    "room-1",
			Content:   "Welcome to chat!",
			CreatedAt: now.Add(-2 * time.Minute),
		}},
		notifications: []network.Notification{{
			ID:        "n1",
			Title:     "New reply",
			Body:      "Alice replied to your post",
			CreatedAt: now.Add(-1 * time.Minute),
		}},
		status: network.AccountStatus{
			IsOnline: true,
			Label:    "Building SolianNext",
		},
		badges: []network.AccountBadge{{
			ID:      "b1",
			Type:    "founder",
			Label:   "Founder",
			Caption: "Early member",
		}},
		board: []network.AccountBoardItem{{
			ID:        "w1",
			WidgetKey: "pinned_note",
			IsEnabled: true,
		}},
		credits: 42.5,
		timeline: []network.AccountTimelineItem{{
			ID:        "t1",
			CreatedAt: now.Add(-5 * time.Minute),
			Status:    &network.AccountStatus{Label: "Online now"},
		}},
	}

	app := NewApp(src, "https://api.solian.app")
	tt := ui.NewTesterWith(app.View, 1280, 800, ui.TesterOptions{Now: now, Dark: true})
	pumpUntil(t, tt, "initial feed", func() bool { return tt.HasText("Solar post") })

	// Search page opens from the rail and replaces the stack (no history).
	if err := tt.Click(locales.NavSearch()); err != nil {
		t.Fatalf("open search: %v", err)
	}
	pumpUntil(t, tt, "search posts loaded", func() bool { return tt.HasText(locales.TabPosts()) && tt.HasText("Solar post") })
	if app.nav.Router.CanGoBack() {
		t.Fatal("rail search left history behind, want a fresh root")
	}
	if tt.HasText(locales.Back()) {
		t.Error("expected Back button to be hidden on non-popable top-level Search page")
	}
	// Switching to Accounts tab shows the empty prompt and ensures the Explore
	// post underneath the Search route cannot be clicked through.
	if err := tt.Click(locales.SearchSectionPicker()); err != nil {
		t.Fatalf("open search section picker: %v", err)
	}
	pumpUntil(t, tt, "section sheet", func() bool { return tt.HasText(locales.SearchTabAccounts()) })
	if err := tt.Click(locales.SearchTabAccounts()); err != nil {
		t.Fatalf("select accounts section: %v", err)
	}
	pumpUntil(t, tt, "accounts empty state", func() bool { return tt.HasText(locales.SearchAccountsEmpty()) })
	if err := tt.Click("Post by iCat: Solar post"); err == nil {
		t.Error("expected timeline post underneath Search overlay to be unclickable")
	}

	// Realms browse -> Realm detail (inside the unified /spaces shell).
	app.replaceRoute(pathRealms)
	pumpUntil(t, tt, "realms list", func() bool { return tt.HasText("Solar Hub") })
	if app.nav.Router.CanGoBack() {
		t.Fatal("rail realms left history behind, want a fresh root")
	}
	if err := tt.Click("Solar Hub"); err != nil {
		t.Fatalf("open realm detail: %v", err)
	}
	pumpUntil(t, tt, "realm detail posts", func() bool { return tt.HasText(locales.RealmPosts()) && tt.HasText("Solar post") })
	if err := tt.Click(locales.Back()); err != nil {
		t.Fatalf("back from realm detail: %v", err)
	}
	if err := tt.Click(locales.NavExplore()); err != nil {
		t.Fatalf("back to explore: %v", err)
	}

	// Account profile route renders status, credits, and tabs.
	app.openAccount("icat")
	pumpUntil(t, tt, "account profile", func() bool {
		return tt.HasText("Building SolianNext") && tt.HasText("Online now")
	})
	if err := tt.Click(locales.TabBadges()); err != nil {
		t.Fatalf("open badges tab: %v", err)
	}
	pumpUntil(t, tt, "badges tab", func() bool { return tt.HasText("Founder") })
	if err := tt.Click(locales.TabBoard()); err != nil {
		t.Fatalf("open board tab: %v", err)
	}
	pumpUntil(t, tt, "board tab", func() bool { return tt.HasText("pinned_note") })
	if err := tt.Click(locales.Back()); err != nil {
		t.Fatalf("back from account: %v", err)
	}

	// Settings -> About.
	if err := tt.Click(locales.SettingsTitle()); err != nil {
		t.Fatalf("open settings: %v", err)
	}
	pumpUntil(t, tt, "settings page", func() bool { return tt.HasText(locales.SettingsAppearance()) })
	if err := tt.Click(locales.AboutTitle()); err != nil {
		t.Fatalf("open about: %v", err)
	}
	pumpUntil(t, tt, "about page", func() bool { return tt.HasText(locales.AboutDescription()) })
	if err := tt.Click(locales.Back()); err != nil {
		t.Fatalf("back from about: %v", err)
	}

	// Dashboard signed out shows strictly the centered _UnauthorizedCard.
	if err := tt.Click(locales.NavDashboard()); err != nil {
		t.Fatalf("open dashboard: %v", err)
	}
	pumpUntil(t, tt, "dashboard unauthorized card", func() bool {
		return tt.HasText(locales.WelcomeToSolarNetwork()) && tt.HasText(locales.SignIn())
	})
	if app.nav.Router.CanGoBack() {
		t.Fatal("rail dashboard left history behind, want a fresh root")
	}

	// Dashboard signed in renders floating ClockCard and overview cards.
	app.session.Me.Set(&network.CurrentAccount{ID: "u1", Name: "icat", Nick: "iCat"})
	app.replaceRoute(pathExplore)
	app.replaceRoute(pathDashboard)
	pumpUntil(t, tt, "dashboard signed-in cards", func() bool {
		return tt.HasText("New reply") && tt.HasText("General Chat")
	})
	app.session.Me.Set(nil)
	tt.Frame()

	// Wallet renders hero balance, SegmentedTabs, and Transaction Detail.
	if err := tt.Click(locales.NavWallet()); err != nil {
		t.Fatalf("open wallet: %v", err)
	}
	pumpUntil(t, tt, "wallet page", func() bool {
		return tt.HasText("120.50 POINTS") && tt.HasText("Coffee reward")
	})
	settleMotion(tt)
	if err := tt.Click(locales.WalletHideBalance()); err != nil {
		t.Fatalf("hide balance: %v", err)
	}
	pumpUntil(t, tt, "hidden balance", func() bool { return tt.HasText("••••••") })
	if err := tt.Click("Coffee reward"); err != nil {
		t.Fatalf("open transaction: %v", err)
	}
	pumpUntil(t, tt, "transaction detail", func() bool {
		return tt.HasText(locales.TransactionDetails()) && tt.HasText("tx-1")
	})
	settleMotion(tt)
	if err := tt.Click(locales.Back()); err != nil {
		t.Fatalf("back from transaction: %v", err)
	}
	settleMotion(tt)
	if err := tt.Click(locales.WalletFunds()); err != nil {
		t.Fatalf("open funds tab: %v", err)
	}
	pumpUntil(t, tt, "funds tab", func() bool { return tt.HasText("Server fund") })
	if err := tt.Click(locales.WalletOrders()); err != nil {
		t.Fatalf("open orders tab: %v", err)
	}
	pumpUntil(t, tt, "orders tab", func() bool { return tt.HasText("Stickers pack") })

	// Chat renders rooms; selecting one opens its thread messages.
	if err := tt.Click(locales.NavMessages()); err != nil {
		t.Fatalf("open chat: %v", err)
	}
	pumpUntil(t, tt, "chat room list", func() bool {
		return tt.HasText("General Chat") && tt.HasText(locales.ChatSelectRoom())
	})
	settleMotion(tt)
	if err := tt.Click("General Chat"); err != nil {
		t.Fatalf("open chat room: %v", err)
	}
	pumpUntil(t, tt, "chat room and message", func() bool {
		return tt.HasText("Welcome to chat!")
	})
	if err := tt.Click(locales.NavExplore()); err != nil {
		t.Fatalf("return to explore: %v", err)
	}

	// Notifications opens as a dialog over the current page; marking all read
	// stays on the route.
	app.openNotifications()
	pumpUntil(t, tt, "notifications dialog", func() bool {
		return tt.HasText("New reply") && tt.HasText(locales.Close())
	})
	if got := app.nav.Router.Path(); got != pathExplore {
		t.Fatalf("notifications dialog navigated to %q, want %q", got, pathExplore)
	}
	settleMotion(tt)
	if err := tt.Click(locales.NotificationsMarkAllRead()); err != nil {
		t.Fatalf("mark notifications read: %v", err)
	}
	pumpUntil(t, tt, "notifications marked read", func() bool {
		src.mu.Lock()
		defer src.mu.Unlock()
		return src.markAllNotificationsRead == 1
	})
	if err := tt.Click(locales.Close()); err != nil {
		t.Fatalf("close notifications dialog: %v", err)
	}
	pumpUntil(t, tt, "notifications dialog closed", func() bool { return !tt.HasText("New reply") })

	// Floating compose FAB opens the compose chooser; its Post option opens
	// the post composer.
	if err := tt.Click(locales.Compose()); err != nil {
		t.Fatalf("open compose: %v", err)
	}
	pumpUntil(t, tt, "compose chooser", func() bool { return tt.HasText(locales.ComposeMenuTitle()) })
	if err := tt.Click(locales.ComposeOptionPost()); err != nil {
		t.Fatalf("choose post compose: %v", err)
	}
	pumpUntil(t, tt, "post compose overlay", func() bool { return tt.HasText(locales.ComposeMomentTitle()) })
	if err := tt.Click(locales.Close()); err != nil {
		t.Fatalf("close post compose overlay: %v", err)
	}
	pumpUntil(t, tt, "post compose overlay closed", func() bool { return !tt.HasText(locales.ComposeMomentTitle()) })

	// Account hub loads profile when signed in and returns to the unauthorized
	// Account screen on sign out.
	app.session.Me.Set(&network.CurrentAccount{ID: "u1", Name: "icat", Nick: "iCat"})
	tt.Frame()
	if err := tt.Click(locales.NavAccount()); err != nil {
		t.Fatalf("open account hub: %v", err)
	}
	pumpUntil(t, tt, "account hub signed in", func() bool {
		return tt.HasText("@icat") && tt.HasText(locales.LevelingProgressLevel(5))
	})
	tt.Scroll(ui.Point{X: 300, Y: 400}, 0, 1200)
	tt.Advance(200 * time.Millisecond)
	if err := tt.Click(locales.SignOut()); err != nil {
		t.Fatalf("sign out: %v", err)
	}
	pumpUntil(t, tt, "unauthorized account screen", func() bool {
		return tt.HasText(locales.CreateAccount()) && tt.HasText(locales.LoginTitle()) && tt.HasText(locales.LoginDescription())
	})
}

type fakeAuthSource struct {
	*extendedSource
	verifyCalls int
	codeSent    int
}

func (f *fakeAuthSource) CreateAuthChallenge(ctx context.Context, account, deviceID, deviceName string) (network.AuthChallenge, error) {
	return network.AuthChallenge{ID: "ch-1", StepTotal: 2, StepRemain: 2}, nil
}

func (f *fakeAuthSource) ListAuthFactors(ctx context.Context, challengeID string) ([]network.AuthFactor, error) {
	return []network.AuthFactor{
		{ID: "f-pwd", Type: network.FactorPassword, Label: "Password"},
		{ID: "f-email", Type: network.FactorEmail, Label: "Email"},
	}, nil
}

func (f *fakeAuthSource) RequestAuthFactorCode(ctx context.Context, challengeID, factorID string) error {
	f.codeSent++
	return nil
}

func (f *fakeAuthSource) VerifyAuthFactor(ctx context.Context, challengeID, factorID, secret string) (network.AuthChallenge, error) {
	f.verifyCalls++
	if f.verifyCalls == 1 {
		return network.AuthChallenge{
			ID:               challengeID,
			StepTotal:        2,
			StepRemain:       1,
			BlacklistFactors: []string{"f-pwd"},
		}, nil
	}
	return network.AuthChallenge{
		ID:               challengeID,
		StepTotal:        2,
		StepRemain:       0,
		BlacklistFactors: []string{"f-pwd", "f-email"},
	}, nil
}

func (f *fakeAuthSource) RedeemAuthChallenge(ctx context.Context, challengeID string) (network.AuthToken, error) {
	return network.AuthToken{Token: "tok-123"}, nil
}

func TestLoginFlow(t *testing.T) {
	src := &fakeAuthSource{extendedSource: &extendedSource{fakeSource: &fakeSource{}}}
	app := NewApp(src, "https://api.solian.app")
	tt := ui.NewTesterWith(app.View, 1280, 820, ui.TesterOptions{
		Now: time.Date(2026, 4, 20, 12, 0, 0, 0, time.UTC),
	})

	if err := tt.Click(locales.NavAccount()); err != nil {
		t.Fatalf("open account tab: %v", err)
	}
	pumpUntil(t, tt, "unauthorized account screen", func() bool {
		return tt.HasText(locales.CreateAccount()) && tt.HasText(locales.LoginTitle())
	})
	if err := tt.Click(locales.LoginTitle()); err != nil {
		t.Fatalf("open login page: %v", err)
	}
	pumpUntil(t, tt, "login lookup screen", func() bool {
		return tt.HasText(locales.LoginGreeting()) &&
			tt.HasText(locales.LoginUsername()) &&
			tt.HasText(locales.LoginUsernameHint()) &&
			tt.HasText(locales.LoginForgotPassword()) &&
			tt.HasText(locales.LoginUseRecoveryCode()) &&
			tt.HasText(locales.LoginTermsLink())
	})

	// Stage 0 -> Stage 1 (factor picker) animates forward.
	if err := tt.Focus(locales.LoginUsername()); err != nil {
		t.Fatalf("focus username: %v", err)
	}
	tt.Type("icat")
	if err := tt.Click(locales.LoginNext()); err != nil {
		t.Fatalf("click next on lookup: %v", err)
	}
	pumpUntil(t, tt, "factor picker screen", func() bool {
		return tt.HasText(locales.LoginPickFactor()) &&
			tt.HasText(locales.LoginFactorPassword()) &&
			tt.HasText(locales.LoginFactorEmail())
	})
	if !tt.Animating() {
		t.Fatalf("expected stage 0 -> 1 transition to animate")
	}
	tt.Advance(400 * time.Millisecond)

	// Pick Password and advance to Stage 2 (animates forward).
	if err := tt.Click(locales.LoginFactorPassword()); err != nil {
		t.Fatalf("select password factor: %v", err)
	}
	if err := tt.Click(locales.LoginNext()); err != nil {
		t.Fatalf("advance to password verify: %v", err)
	}
	pumpUntil(t, tt, "password verification screen", func() bool {
		return tt.HasText(locales.LoginPassword()) && tt.HasText(locales.LoginUseAnotherMethod())
	})
	if !tt.Animating() {
		t.Fatalf("expected stage 1 -> 2 transition to animate")
	}
	tt.Advance(400 * time.Millisecond)

	// Going back to Stage 1 animates backward, then return to Password verify.
	if err := tt.Click(locales.LoginUseAnotherMethod()); err != nil {
		t.Fatalf("click use another method: %v", err)
	}
	pumpUntil(t, tt, "back to factor picker", func() bool {
		return tt.HasText(locales.LoginPickFactor())
	})
	if !tt.Animating() {
		t.Fatalf("expected stage 2 -> 1 backward transition to animate")
	}
	tt.Advance(400 * time.Millisecond)
	if err := tt.Click(locales.LoginFactorPassword()); err != nil {
		t.Fatalf("re-select password factor: %v", err)
	}
	if err := tt.Click(locales.LoginNext()); err != nil {
		t.Fatalf("re-advance to password verify: %v", err)
	}
	pumpUntil(t, tt, "password verification screen again", func() bool {
		return tt.HasText(locales.LoginPassword()) && tt.HasText(locales.LoginUseAnotherMethod())
	})
	tt.Advance(400 * time.Millisecond)

	// Verify password (masked) -> auto-picks remaining Email factor & animates.
	pwField, ok := tt.AccessByRole(ui.RoleTextField, locales.LoginPassword())
	if !ok {
		t.Fatalf("password text field not found in access tree")
	}
	tt.ClickAt(ui.Point{
		X: pwField.Bounds.X + pwField.Bounds.W/2,
		Y: pwField.Bounds.Y + pwField.Bounds.H/2,
	})
	tt.Type("secret123")
	if tt.HasText("secret123") {
		t.Fatalf("password input leaked plaintext in UI texts")
	}
	if err := tt.Click(locales.LoginNext()); err != nil {
		t.Fatalf("submit password: %v", err)
	}
	pumpUntil(t, tt, "email code verification screen", func() bool {
		return tt.HasText(locales.LoginFactorEmail()) &&
			tt.HasText(locales.LoginVerificationCode()) &&
			tt.HasText(locales.LoginResendCode())
	})
	if !tt.Animating() {
		t.Fatalf("expected password -> email factor transition to animate")
	}
	if src.codeSent != 1 {
		t.Fatalf("codeSent = %d, want 1", src.codeSent)
	}
	tt.Advance(400 * time.Millisecond)

	// Verify 6-digit email code -> signs in and loads account hub.
	if err := tt.Focus(locales.LoginVerificationCode()); err != nil {
		t.Fatalf("focus verification code: %v", err)
	}
	tt.Type("123456")
	if err := tt.Click(locales.LoginNext()); err != nil {
		t.Fatalf("submit email code: %v", err)
	}
	pumpUntil(t, tt, "signed-in account hub", func() bool {
		return tt.HasText("@icat") && tt.HasText(locales.SignOut())
	})
}

func TestSessionPersistence(t *testing.T) {
	sessPath := t.TempDir() + "/session.json"
	src := &fakeAuthSource{extendedSource: &extendedSource{fakeSource: &fakeSource{}}}

	app1 := NewApp(src, "https://api.solian.app")
	app1.EnableSessionPersistence(sessPath)
	app1.setSession("persisted-tok", "persisted-ref")

	// A new App instance pointing at the same session file restores the session
	// and loads the signed-in account on mount.
	app2 := NewApp(src, "https://api.solian.app")
	app2.EnableSessionPersistence(sessPath)
	if app2.session.Token != "persisted-tok" {
		t.Fatalf("restored token = %q, want persisted-tok", app2.session.Token)
	}
	tt := ui.NewTesterWith(app2.View, 1280, 820, ui.TesterOptions{
		Now: time.Date(2026, 4, 20, 12, 0, 0, 0, time.UTC),
	})
	if err := tt.Click(locales.NavAccount()); err != nil {
		t.Fatalf("open account tab: %v", err)
	}
	pumpUntil(t, tt, "restored account hub", func() bool {
		return tt.HasText("@icat") && tt.HasText(locales.SignOut())
	})

	// Signing out clears the persisted session so the next launch is signed out.
	tt.Scroll(ui.Point{X: 300, Y: 400}, 0, 1200)
	tt.Advance(200 * time.Millisecond)
	if err := tt.Click(locales.SignOut()); err != nil {
		t.Fatalf("sign out: %v", err)
	}
	app3 := NewApp(src, "https://api.solian.app")
	app3.EnableSessionPersistence(sessPath)
	if app3.session.Token != "" {
		t.Fatalf("token after sign-out = %q, want empty", app3.session.Token)
	}
}
