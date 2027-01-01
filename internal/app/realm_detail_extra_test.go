package app

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf/ui"
)

var (
	_ RealmSource            = (*realmDetailStubSource)(nil)
	_ RealmDetailSource      = (*realmDetailStubSource)(nil)
	_ RealmManageSource      = (*realmDetailStubSource)(nil)
	_ WalletSource           = (*realmDetailStubSource)(nil)
	_ PaymentSource          = (*realmDetailStubSource)(nil)
	_ realmBoostOrderSource  = (*realmDetailStubSource)(nil)
	_ realmBoostStatusSource = (*realmDetailStubSource)(nil)
)

type realmBoostOrderCall struct {
	slug     string
	shares   int
	currency string
}

type realmPayCall struct {
	orderID string
	pin     string
	payer   string
}

// realmDetailStubSource is both a signed-in data source and a wallet/payment
// stub for the realm detail extras: boosts, leaderboard, chat rooms and pay.
type realmDetailStubSource struct {
	*fakeSource
	mu      sync.Mutex
	realm   network.Realm
	boost   network.RealmBoostStatus
	labels  []network.RealmLabel
	members []network.RealmMember

	boostStatusCalls int

	orderCalls       []realmBoostOrderCall
	orderID          string
	orderAmount      float64
	orderCurrency    string
	orderErr         error
	walletOrders     map[string]network.WalletOrder
	walletOrderCalls []string

	leaders    []network.RealmBoostLeader
	leaderErr  error
	leaderTake []int

	rooms      []network.ChatRoom
	roomsErr   error
	roomsCalls int

	wallets    []network.Wallet
	walletsErr error

	pinRequired bool
	payCalls    []realmPayCall
}

func (s *realmDetailStubSource) GetRealm(ctx context.Context, slug string) (network.Realm, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r := s.realm
	if r.Slug == "" {
		r.Slug = slug
	}
	return r, nil
}

func (s *realmDetailStubSource) ListPublicRealms(ctx context.Context, query string, offset, take int) (network.RealmPage, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return network.RealmPage{Realms: []network.Realm{s.realm}, Total: 1}, nil
}

func (s *realmDetailStubSource) UpdateRealm(ctx context.Context, slug string, req network.RealmUpdateRequest) (network.Realm, error) {
	return network.Realm{}, nil
}

func (s *realmDetailStubSource) DeleteRealm(ctx context.Context, slug string) error { return nil }

func (s *realmDetailStubSource) QueryRealmMembers(ctx context.Context, slug string, q network.RealmMemberQuery) (network.RealmMemberPage, error) {
	return network.RealmMemberPage{}, nil
}

func (s *realmDetailStubSource) UpdateRealmMemberRole(ctx context.Context, slug, accountID string, role int) (network.RealmMember, error) {
	return network.RealmMember{}, nil
}

func (s *realmDetailStubSource) RemoveRealmMember(ctx context.Context, slug, accountID string) error {
	return nil
}

func (s *realmDetailStubSource) UpdateRealmMemberLabel(ctx context.Context, slug, accountID string, labelID *string) (network.RealmMemberDetail, error) {
	return network.RealmMemberDetail{}, nil
}

func (s *realmDetailStubSource) ListRealmLabels(ctx context.Context, slug string) ([]network.RealmLabel, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]network.RealmLabel(nil), s.labels...), nil
}

func (s *realmDetailStubSource) CreateRealmLabel(ctx context.Context, slug string, req network.RealmLabelRequest) (network.RealmLabel, error) {
	return network.RealmLabel{}, nil
}

func (s *realmDetailStubSource) UpdateRealmLabel(ctx context.Context, slug, labelID string, req network.RealmLabelRequest) (network.RealmLabel, error) {
	return network.RealmLabel{}, nil
}

func (s *realmDetailStubSource) DeleteRealmLabel(ctx context.Context, slug, labelID string) error {
	return nil
}

func (s *realmDetailStubSource) GetRealmBoostStatus(ctx context.Context, slug string) (network.RealmBoostStatus, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.boostStatusCalls++
	return s.boost, nil
}

func (s *realmDetailStubSource) BoostRealm(ctx context.Context, slug string, shares int, currency string) (network.RealmBoostOrder, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.orderCalls = append(s.orderCalls, realmBoostOrderCall{slug: slug, shares: shares, currency: currency})
	if s.orderErr != nil {
		return network.RealmBoostOrder{}, s.orderErr
	}
	id := s.orderID
	if id == "" {
		id = "ord-boost-1"
	}
	cur := s.orderCurrency
	if cur == "" {
		cur = currency
	}
	amount := s.orderAmount
	if amount <= 0 {
		amount = realmBoostShareCost(shares, cur)
	}
	return network.RealmBoostOrder{OrderID: id, Shares: shares, Currency: cur, Amount: amount}, nil
}

func (s *realmDetailStubSource) GetWalletOrder(ctx context.Context, id string) (network.WalletOrder, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.walletOrderCalls = append(s.walletOrderCalls, id)
	if o, ok := s.walletOrders[id]; ok {
		return o, nil
	}
	return network.WalletOrder{}, errors.New("order not found")
}

func (s *realmDetailStubSource) ListRealmBoostLeaderboard(ctx context.Context, slug string, take int) ([]network.RealmBoostLeader, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.leaderTake = append(s.leaderTake, take)
	if s.leaderErr != nil {
		return nil, s.leaderErr
	}
	return append([]network.RealmBoostLeader(nil), s.leaders...), nil
}

func (s *realmDetailStubSource) ListRealmChatRooms(ctx context.Context, slug string) ([]network.ChatRoom, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.roomsCalls++
	if s.roomsErr != nil {
		return nil, s.roomsErr
	}
	return append([]network.ChatRoom(nil), s.rooms...), nil
}

func (s *realmDetailStubSource) ListRealmMembers(ctx context.Context, slug string, offset, take int) ([]network.RealmMember, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]network.RealmMember(nil), s.members...), nil
}

func (s *realmDetailStubSource) ListWallets(ctx context.Context) ([]network.Wallet, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.walletsErr != nil {
		return nil, s.walletsErr
	}
	return append([]network.Wallet(nil), s.wallets...), nil
}

func (s *realmDetailStubSource) ListTransactions(ctx context.Context, offset, take int) ([]network.Transaction, error) {
	return nil, nil
}

func (s *realmDetailStubSource) GetTransaction(ctx context.Context, id string) (network.Transaction, error) {
	return network.Transaction{}, nil
}

func (s *realmDetailStubSource) ListWalletFunds(ctx context.Context, offset, take int) ([]network.WalletFund, error) {
	return nil, nil
}

func (s *realmDetailStubSource) ListWalletOrders(ctx context.Context, offset, take int) ([]network.WalletOrder, error) {
	return nil, nil
}

func (s *realmDetailStubSource) GetWalletPinStatus(ctx context.Context) (network.WalletPinStatus, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return network.WalletPinStatus{HasPin: s.pinRequired, ValidationRequired: s.pinRequired}, nil
}

func (s *realmDetailStubSource) PayOrder(ctx context.Context, orderID, pin, payerWalletID string) (network.WalletOrder, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.payCalls = append(s.payCalls, realmPayCall{orderID: orderID, pin: pin, payer: payerWalletID})
	if o, ok := s.walletOrders[orderID]; ok {
		o.Status = 1
		return o, nil
	}
	return network.WalletOrder{ID: orderID, Status: 1, PayerWalletID: &payerWalletID}, nil
}

func newRealmDetailTester(t *testing.T, app *App, realm network.Realm, wide bool) *ui.Tester {
	t.Helper()
	tt := ui.NewTesterWith(func() {
		app.snackbar()
		app.realmDetailPage(realm, func() bool { return wide })
	}, 1280, 900, ui.TesterOptions{Now: testNow})
	t.Cleanup(tt.Close)
	return tt
}

func TestRealmDetailBoostSheetOrdersAndPaysWithPoints(t *testing.T) {
	payer := "w1"
	src := &realmDetailStubSource{
		fakeSource: &fakeSource{},
		realm:      network.Realm{ID: "r1", Slug: "solar", Name: "Solar Hub", IsPublic: true},
		boost: network.RealmBoostStatus{
			BoostPoints: 30, BoostLevel: 2, LabelCap: 10, ExpiresAfterDays: 30,
			Currencies: []string{"golds", "points"}, DefaultCurrency: "golds",
		},
		wallets: []network.Wallet{
			{
				ID: "w1", IsPrimary: true,
				Pockets: []network.WalletPocket{
					{Currency: "golds", Amount: 10},
					{Currency: "points", Amount: 5000},
				},
			},
		},
		orderID:       "ord-boost-1",
		orderAmount:   2000,
		orderCurrency: "points",
		walletOrders: map[string]network.WalletOrder{
			"ord-boost-1": {
				ID: "ord-boost-1", Amount: 2000, Currency: "points",
				Remarks:       realmDetailFormat("realmBoostOrderRemarks", map[string]any{"name": "Solar Hub"}),
				PayerWalletID: &payer,
			},
		},
	}
	app := NewApp(src, network.DefaultServer)
	app.session.token = "tok"
	tt := newRealmDetailTester(t, app, network.Realm{Slug: "solar", Name: "Solar Hub"}, true)

	// The boost card fills with the loaded status and its Solian tier hint.
	pumpUntil(t, tt, "boost card status", func() bool {
		return tt.HasText(locales.RealmBoostLevel(2)) &&
			tt.HasText(realmDetailText("boostLevel3Hint")) &&
			tt.HasText(realmDetailFormat("boostInfo", map[string]any{"days": 30, "currencies": "golds, points"}))
	})

	if err := tt.Click(locales.RealmBoostTitle()); err != nil {
		t.Fatalf("open boost sheet: %v", err)
	}
	pumpUntil(t, tt, "boost sheet", func() bool {
		return tt.HasText(realmDetailText("realmBoostSheetTitle")) &&
			tt.HasText(realmDetailText("realmBoostSharesLabel")) &&
			tt.HasText(realmDetailText("currency")) &&
			tt.HasText(realmDetailText("realmBoostDonate")) &&
			tt.HasText(accountQRCurrencyShort("golds")) &&
			tt.HasText(accountQRCurrencyShort("points"))
	})
	pumpUntil(t, tt, "wallet balance loaded", func() bool {
		return tt.HasText(realmDetailFormat("realmBoostWalletBalance", map[string]any{
			"balance": "10.00 " + accountQRCurrencyShort("golds"),
		}))
	})

	// Invalid share counts are rejected before any order is opened.
	if err := tt.Focus(realmDetailText("realmBoostSharesLabel")); err != nil {
		t.Fatalf("focus shares: %v", err)
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("0")
	if err := tt.Click(realmDetailText("realmBoostDonate")); err != nil {
		t.Fatalf("submit invalid shares: %v", err)
	}
	pumpUntil(t, tt, "invalid shares error", func() bool {
		return tt.HasText(realmDetailText("realmBoostSharesInvalid"))
	})
	src.mu.Lock()
	orders := len(src.orderCalls)
	walletOrderCalls := len(src.walletOrderCalls)
	src.mu.Unlock()
	if orders != 0 || walletOrderCalls != 0 {
		t.Fatalf("invalid shares opened an order: calls=%d walletOrders=%d", orders, walletOrderCalls)
	}

	// Two shares in points cost 2000 bits and update the summary.
	if err := tt.Focus(realmDetailText("realmBoostSharesLabel")); err != nil {
		t.Fatalf("refocus shares: %v", err)
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("2")
	if err := tt.Click(accountQRCurrencyShort("points")); err != nil {
		t.Fatalf("choose points currency: %v", err)
	}
	pumpUntil(t, tt, "points cost summary", func() bool {
		return tt.HasText("2000 " + accountQRCurrencyShort("points"))
	})

	if err := tt.Click(realmDetailText("realmBoostDonate")); err != nil {
		t.Fatalf("donate boost: %v", err)
	}
	pumpUntil(t, tt, "boost order created", func() bool {
		src.mu.Lock()
		defer src.mu.Unlock()
		return len(src.orderCalls) == 1
	})
	src.mu.Lock()
	call := src.orderCalls[0]
	gotWalletOrders := append([]string(nil), src.walletOrderCalls...)
	src.mu.Unlock()
	if call.slug != "solar" || call.shares != 2 || call.currency != "points" {
		t.Fatalf("boost order call = %+v, want solar/2/points", call)
	}
	if len(gotWalletOrders) != 1 || gotWalletOrders[0] != "ord-boost-1" {
		t.Fatalf("wallet order lookups = %v, want [ord-boost-1]", gotWalletOrders)
	}
	pumpUntil(t, tt, "payment dialog", func() bool {
		return tt.HasText(locales.PaymentTitle()) &&
			tt.HasText(locales.PaymentPayNow()) &&
			tt.HasText("2000.00 POINTS")
	})
	if err := tt.Click(locales.PaymentPayNow()); err != nil {
		t.Fatalf("pay boost order: %v", err)
	}
	pumpUntil(t, tt, "boost paid and sheet closed", func() bool {
		src.mu.Lock()
		pays := append([]realmPayCall(nil), src.payCalls...)
		statusCalls := src.boostStatusCalls
		src.mu.Unlock()
		return len(pays) == 1 && pays[0].orderID == "ord-boost-1" && pays[0].payer == payer &&
			statusCalls >= 2 &&
			!tt.HasText(locales.PaymentPayNow()) &&
			!tt.HasText(realmDetailText("realmBoostSheetTitle")) &&
			tt.HasText(realmDetailText("realmBoostPaymentSuccess"))
	})
}

func TestRealmDetailBoostSheetRejectsInsufficientBalance(t *testing.T) {
	src := &realmDetailStubSource{
		fakeSource: &fakeSource{},
		realm:      network.Realm{ID: "r1", Slug: "solar", Name: "Solar Hub"},
		boost: network.RealmBoostStatus{
			BoostPoints: 12, BoostLevel: 1, LabelCap: 3, ExpiresAfterDays: 30,
			Currencies: []string{"golds", "points"}, DefaultCurrency: "golds",
		},
		wallets: []network.Wallet{
			{
				ID: "w1", IsPrimary: true,
				Pockets: []network.WalletPocket{
					{Currency: "golds", Amount: 1},
					{Currency: "points", Amount: 100},
				},
			},
		},
	}
	app := NewApp(src, network.DefaultServer)
	app.session.token = "tok"
	tt := newRealmDetailTester(t, app, network.Realm{Slug: "solar", Name: "Solar Hub"}, true)

	pumpUntil(t, tt, "boost card loaded", func() bool {
		return tt.HasText(locales.RealmBoostLevel(1))
	})
	if err := tt.Click(locales.RealmBoostTitle()); err != nil {
		t.Fatalf("open boost sheet: %v", err)
	}
	pumpUntil(t, tt, "boost sheet", func() bool {
		return tt.HasText(realmDetailText("realmBoostSharesLabel")) &&
			tt.HasText(realmDetailText("realmBoostDonate"))
	})
	pumpUntil(t, tt, "golds balance", func() bool {
		return tt.HasText(realmDetailFormat("realmBoostWalletBalance", map[string]any{
			"balance": "1.00 " + accountQRCurrencyShort("golds"),
		}))
	})

	if err := tt.Focus(realmDetailText("realmBoostSharesLabel")); err != nil {
		t.Fatalf("focus shares: %v", err)
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("2")
	if err := tt.Click(realmDetailText("realmBoostDonate")); err != nil {
		t.Fatalf("submit unaffordable boost: %v", err)
	}
	pumpUntil(t, tt, "insufficient balance error", func() bool {
		return tt.HasText(realmDetailText("realmBoostInsufficientBalance"))
	})
	src.mu.Lock()
	calls := len(src.orderCalls)
	src.mu.Unlock()
	if calls != 0 {
		t.Fatalf("insufficient balance opened an order: calls=%d", calls)
	}
}

func TestRealmDetailBoostSheetShowsWalletUnavailableAndStillOrders(t *testing.T) {
	src := &realmDetailStubSource{
		fakeSource: &fakeSource{},
		realm:      network.Realm{ID: "r1", Slug: "solar", Name: "Solar Hub"},
		boost: network.RealmBoostStatus{
			BoostPoints: 0, BoostLevel: 0, LabelCap: 0, ExpiresAfterDays: 30,
			Currencies: []string{"golds", "points"}, DefaultCurrency: "golds",
		},
		walletsErr: errors.New("wallet offline"),
	}
	app := NewApp(src, network.DefaultServer)
	app.session.token = "tok"
	tt := newRealmDetailTester(t, app, network.Realm{Slug: "solar", Name: "Solar Hub"}, true)

	pumpUntil(t, tt, "boost card", func() bool {
		return tt.HasText(locales.RealmBoostTitle()) && tt.HasText(locales.RealmBoostLevel(0))
	})
	if err := tt.Click(locales.RealmBoostTitle()); err != nil {
		t.Fatalf("open boost sheet: %v", err)
	}
	pumpUntil(t, tt, "wallet unavailable hint", func() bool {
		return tt.HasText(realmDetailFormat("realmBoostSheetHint", map[string]any{"days": 30})) &&
			tt.HasText(realmDetailText("realmBoostWalletUnavailable"))
	})
	if err := tt.Click(realmDetailText("realmBoostDonate")); err != nil {
		t.Fatalf("donate without wallet balance: %v", err)
	}
	pumpUntil(t, tt, "order still created", func() bool {
		src.mu.Lock()
		defer src.mu.Unlock()
		return len(src.orderCalls) == 1 && tt.HasText(locales.PaymentTitle())
	})
	src.mu.Lock()
	call := src.orderCalls[0]
	src.mu.Unlock()
	if call.shares != 1 || call.currency != "golds" {
		t.Fatalf("default boost order = %+v, want 1 share in golds", call)
	}
	pumpUntil(t, tt, "fallback payment amount", func() bool {
		return tt.HasText("1.00 GOLDS")
	})
}

func TestRealmDetailBoostLeaderboardErrorRetryAndRows(t *testing.T) {
	last := testNow.Add(-2 * time.Hour)
	src := &realmDetailStubSource{
		fakeSource: &fakeSource{},
		realm:      network.Realm{ID: "r1", Slug: "solar", Name: "Solar Hub"},
		boost:      network.RealmBoostStatus{Currencies: []string{"golds", "points"}, DefaultCurrency: "golds"},
		leaderErr:  errors.New("leaderboard offline"),
		leaders: []network.RealmBoostLeader{
			{
				AccountID:   "a1",
				Account:     &network.Account{ID: "a1", Name: "alice", Nick: "Alice"},
				AmountGolds: 12, AmountPoints: 3400, Shares: 8, Boosts: 3,
				LastBoostedAt: &last,
			},
			{AccountID: "a2", AmountGolds: 5, Shares: 5, Boosts: 1},
		},
	}
	app := NewApp(src, network.DefaultServer)
	tt := newRealmDetailTester(t, app, network.Realm{Slug: "solar", Name: "Solar Hub"}, true)

	pumpUntil(t, tt, "leaderboard icon", func() bool {
		return tt.HasText(realmDetailText("actionOpenBoostLeaderboard"))
	})
	if err := tt.Click(realmDetailText("actionOpenBoostLeaderboard")); err != nil {
		t.Fatalf("open leaderboard: %v", err)
	}
	pumpUntil(t, tt, "leaderboard load error", func() bool {
		return tt.HasText(realmDetailText("realmBoostLeaderboardTitle")) &&
			tt.HasText(realmDetailText("realmBoostLeaderboardFailed")) &&
			tt.HasText("leaderboard offline") &&
			tt.HasText(locales.Retry())
	})
	src.mu.Lock()
	src.leaderErr = nil
	src.mu.Unlock()
	if err := tt.Click(locales.Retry()); err != nil {
		t.Fatalf("retry leaderboard: %v", err)
	}
	pumpUntil(t, tt, "leaderboard rows", func() bool {
		return tt.HasText("Alice") &&
			tt.HasText("a2") &&
			tt.HasText("12 "+accountQRCurrencyShort("golds")) &&
			tt.HasText("3400 "+accountQRCurrencyShort("points")) &&
			tt.HasText("5 "+accountQRCurrencyShort("golds")) &&
			tt.HasText(realmDetailFormat("realmBoostLeaderboardOrders", map[string]any{"count": "3"})) &&
			tt.HasText(realmDetailFormat("realmBoostLeaderboardLast", map[string]any{
				"time": absoluteTime("en", last),
			}))
	})
	src.mu.Lock()
	takes := append([]int(nil), src.leaderTake...)
	src.mu.Unlock()
	if len(takes) < 2 || takes[len(takes)-1] != 20 {
		t.Fatalf("leaderboard take requests = %v, want last take 20", takes)
	}
}

func TestRealmDetailBoostLeaderboardEmpty(t *testing.T) {
	src := &realmDetailStubSource{
		fakeSource: &fakeSource{},
		realm:      network.Realm{ID: "r1", Slug: "solar", Name: "Solar Hub"},
		boost:      network.RealmBoostStatus{Currencies: []string{"golds", "points"}, DefaultCurrency: "golds"},
	}
	app := NewApp(src, network.DefaultServer)
	tt := newRealmDetailTester(t, app, network.Realm{Slug: "solar", Name: "Solar Hub"}, true)

	pumpUntil(t, tt, "leaderboard icon", func() bool {
		return tt.HasText(realmDetailText("actionOpenBoostLeaderboard"))
	})
	if err := tt.Click(realmDetailText("actionOpenBoostLeaderboard")); err != nil {
		t.Fatalf("open leaderboard: %v", err)
	}
	pumpUntil(t, tt, "leaderboard empty state", func() bool {
		return tt.HasText(realmDetailText("realmBoostLeaderboardTitle")) &&
			tt.HasText(realmDetailText("realmBoostLeaderboardEmpty"))
	})
}

func TestRealmDetailChatRoomsSectionErrorRetryRowsAndNavigation(t *testing.T) {
	src := &realmDetailStubSource{
		fakeSource: &fakeSource{},
		realm:      network.Realm{ID: "r1", Slug: "solar", Name: "Solar Hub", IsPublic: true},
		boost:      network.RealmBoostStatus{Currencies: []string{"golds", "points"}, DefaultCurrency: "golds"},
		roomsErr:   errors.New("chat offline"),
		rooms: []network.ChatRoom{
			{ID: "room-1", Name: "General", Description: "Daily chatter", IsPublic: true, UnreadCount: 42},
			{ID: "room-2", Name: "Ops", Slug: "ops", IsPublic: false},
		},
	}
	app := NewApp(src, network.DefaultServer)
	tt := newRealmDetailTester(t, app, network.Realm{Slug: "solar", Name: "Solar Hub"}, true)

	pumpUntil(t, tt, "chat rooms load error", func() bool {
		return tt.HasText(locales.ChatTabGroup()) &&
			tt.HasText("chat offline") &&
			tt.HasText(locales.Retry())
	})
	src.mu.Lock()
	src.roomsErr = nil
	src.mu.Unlock()
	if err := tt.Click(locales.Retry()); err != nil {
		t.Fatalf("retry chat rooms: %v", err)
	}
	pumpUntil(t, tt, "chat room rows", func() bool {
		return tt.HasText("General") &&
			tt.HasText("Daily chatter") &&
			tt.HasText("42") &&
			tt.HasText(locales.ChatRoomIsPublic()) &&
			tt.HasText("Ops") &&
			tt.HasText("#ops")
	})
	if err := tt.Click("General"); err != nil {
		t.Fatalf("open realm chat room: %v", err)
	}
	pumpUntil(t, tt, "chat route opened", func() bool {
		return app.nav.router.Path() == pathChat
	})
}

func TestRealmDetailChatRoomsEmpty(t *testing.T) {
	src := &realmDetailStubSource{
		fakeSource: &fakeSource{},
		realm:      network.Realm{ID: "r1", Slug: "solar", Name: "Solar Hub"},
		boost:      network.RealmBoostStatus{Currencies: []string{"golds", "points"}, DefaultCurrency: "golds"},
	}
	app := NewApp(src, network.DefaultServer)
	tt := newRealmDetailTester(t, app, network.Realm{Slug: "solar", Name: "Solar Hub"}, false)

	pumpUntil(t, tt, "chat rooms empty", func() bool {
		return tt.HasText(locales.ChatTabGroup()) && tt.HasText(locales.DataEmpty())
	})
}

func TestRealmDetailExtrasSignedOutStates(t *testing.T) {
	// A real client without a token is the signed-out state; the extras views
	// are rendered directly so no network request is made.
	client := network.NewClient(network.DefaultServer)
	app := NewApp(client, network.DefaultServer)
	var extras *realmDetailExtras
	tt := ui.NewTesterWith(func() {
		if extras == nil {
			c := ui.Current()
			realmSig := ui.NewSignal(network.Realm{Slug: "solar", Name: "Solar Hub"})
			boostSig := ui.NewSignalFunc[*network.RealmBoostStatus](nil, nil)
			extras = newRealmDetailExtras(app, c, "solar", realmSig, boostSig)
		}
		extras.registerDialogs()
		extras.chatRoomsCard()
	}, 1000, 900, ui.TesterOptions{Now: testNow})
	defer tt.Close()
	tt.Frame()

	extras.openBoostSheet()
	pumpUntil(t, tt, "signed-out boost sheet", func() bool {
		return tt.HasText(realmDetailText("realmBoostSheetTitle")) &&
			tt.HasText(realmDetailText("realmBoostSignInTitle")) &&
			tt.HasText(realmDetailText("realmBoostSignInBody")) &&
			tt.HasText(locales.SettingsTitle())
	})

	extras.roomsLoading.Set(false)
	extras.roomsErr.Set("unauthorized")
	pumpUntil(t, tt, "signed-out chat rooms card", func() bool {
		return tt.HasText(locales.ChatTabGroup()) &&
			tt.HasText(locales.ChatSignInTitle()) &&
			tt.HasText(locales.ChatSignInBody()) &&
			!tt.HasText("unauthorized")
	})
}
