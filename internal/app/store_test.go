package app

import (
	"context"
	"sync"
	"testing"

	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf/ui"
)

type storeStubSource struct {
	*fakeSource
	mu             sync.Mutex
	group          network.SubscriptionGroup
	loads          int
	createdTier    string
	createdDays    int
	orderFor       string
	cancelledID    string
	activatedGroup string
	activatedID    string
	paidOrder      string
	redeemedCode   string
	billing        []network.BillingRecord
	pinStatus      network.WalletPinStatus
	gift           network.WalletGift
}

func (s *storeStubSource) GetSubscriptionGroup(ctx context.Context, group string) (network.SubscriptionGroup, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.loads++
	return s.group, nil
}
func (s *storeStubSource) CreateSubscription(ctx context.Context, identifier string, days int) (network.WalletSubscription, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.createdTier = identifier
	s.createdDays = days
	return network.WalletSubscription{ID: "sub-new", Identifier: identifier, Status: 0}, nil
}
func (s *storeStubSource) CreateSubscriptionOrder(ctx context.Context, subscriptionID string) (network.WalletOrder, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.orderFor = subscriptionID
	return network.WalletOrder{ID: "order-sub", Amount: 300, Currency: "points", Remarks: "Nova", Status: 0}, nil
}
func (s *storeStubSource) CancelSubscription(ctx context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.cancelledID = id
	return nil
}
func (s *storeStubSource) ActivateSubscription(ctx context.Context, group, subscriptionID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.activatedGroup = group
	s.activatedID = subscriptionID
	return nil
}
func (s *storeStubSource) ListSentGifts(ctx context.Context, offset, take int) ([]network.WalletGift, error) {
	return nil, nil
}
func (s *storeStubSource) ListReceivedGifts(ctx context.Context, offset, take int) ([]network.WalletGift, error) {
	return nil, nil
}
func (s *storeStubSource) GetGift(ctx context.Context, id string) (network.WalletGift, error) {
	return s.gift, nil
}
func (s *storeStubSource) PurchaseGift(ctx context.Context, req network.PurchaseGiftRequest) (network.WalletGift, error) {
	return s.gift, nil
}
func (s *storeStubSource) CreateGiftOrder(ctx context.Context, giftID string) (network.WalletOrder, error) {
	return network.WalletOrder{ID: "order-gift", Amount: 10, Currency: "golds"}, nil
}
func (s *storeStubSource) CancelGift(ctx context.Context, id string) error { return nil }
func (s *storeStubSource) CheckGift(ctx context.Context, code string) (network.GiftCheckResult, error) {
	return network.GiftCheckResult{CanRedeem: true}, nil
}
func (s *storeStubSource) RedeemGift(ctx context.Context, code string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.redeemedCode = code
	return nil
}
func (s *storeStubSource) ListBillingRecords(ctx context.Context, offset, take int) ([]network.BillingRecord, int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]network.BillingRecord(nil), s.billing...), len(s.billing), nil
}
func (s *storeStubSource) GetWalletPinStatus(ctx context.Context) (network.WalletPinStatus, error) {
	return s.pinStatus, nil
}
func (s *storeStubSource) PayOrder(ctx context.Context, orderID, pin, payerWalletID string) (network.WalletOrder, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.paidOrder = orderID
	return network.WalletOrder{ID: orderID, Status: 1}, nil
}

func TestStorePagePlansPurchaseCancelGiftAndBilling(t *testing.T) {
	productID := "solian.stellar.primary"
	src := &storeStubSource{
		fakeSource: &fakeSource{},
		group: network.SubscriptionGroup{
			GroupIdentifier: "solian.stellar",
			Catalog: network.SubscriptionGroupCatalog{
				GroupIdentifier: "solian.stellar",
				DisplayName:     "Stellar Program",
				MaxPerkLevel:    2,
				Items: []network.SubscriptionCatalog{
					{
						Identifier: "solian.stellar.primary", DisplayName: "Stellar",
						Currency: "points", BasePrice: 100, PerkLevel: 1,
						AllowedPaymentMethods: []string{"solian.wallet", "gift"},
					},
					{
						Identifier: "solian.stellar.nova", DisplayName: "Nova",
						Currency: "points", BasePrice: 300, PerkLevel: 2,
						AllowedPaymentMethods: []string{"solian.wallet", "gift"},
					},
				},
			},
			Current: &network.ActiveSubscription{
				Subscription: network.WalletSubscription{ID: "sub1", Identifier: "solian.stellar.primary", IsActive: true},
				Definition:   network.SubscriptionCatalog{Identifier: "solian.stellar.primary", DisplayName: "Stellar"},
			},
		},
		billing: []network.BillingRecord{{
			ID: "br1", Provider: "solian.wallet", ExternalID: "ext1", ProductIdentifier: &productID,
			Orders: []network.BillingOrder{{ID: "o1", Status: 1, Currency: "points", Amount: 100}},
		}},
	}
	app, tt := newTestApp(src, 1280, 900)
	tt.Frame()
	app.session.me.Set(&network.CurrentAccount{ID: "u1", Name: "me", Nick: "Me"})
	tt.Frame()
	app.replaceRoute(pathAccountHub)
	tt.Frame()
	pumpUntil(t, tt, "account hub store", func() bool { return tt.HasText(locales.AccountStore()) })
	tt.Scroll(ui.Point{X: 300, Y: 500}, 0, 1200)
	tt.Frame()
	if err := tt.Click(locales.AccountStore()); err != nil {
		t.Fatalf("open store: %v", err)
	}
	pumpUntil(t, tt, "store loaded", func() bool {
		return app.nav.router.Path() == pathStore && tt.HasText("Stellar") && tt.HasText("Nova") &&
			tt.HasText(locales.StoreCurrentPlan()) && tt.HasText(locales.SignOut())
	})

	// Purchase Nova for 3 months: order -> payment dialog -> paid.
	if err := tt.Click(locales.SubscribeNow()); err != nil {
		t.Fatalf("subscribe: %v", err)
	}
	pumpUntil(t, tt, "purchase dialog", func() bool { return tt.HasText(locales.StorePlanMonths(3)) })
	if err := tt.Click(locales.StorePlanMonths(3)); err != nil {
		t.Fatalf("choose 3 months: %v", err)
	}
	tt.Frame()
	if err := tt.Click(locales.SubscribeNow()); err != nil {
		t.Fatalf("confirm purchase: %v", err)
	}
	pumpUntil(t, tt, "payment dialog", func() bool {
		src.mu.Lock()
		defer src.mu.Unlock()
		return src.createdTier == "solian.stellar.nova" && src.createdDays == 90 &&
			src.orderFor == "solian.stellar.nova" && tt.HasText(locales.PaymentPayNow())
	})
	if err := tt.Click(locales.PaymentPayNow()); err != nil {
		t.Fatalf("pay subscription: %v", err)
	}
	pumpUntil(t, tt, "subscription paid", func() bool {
		src.mu.Lock()
		defer src.mu.Unlock()
		return src.paidOrder == "order-sub" && tt.HasText(locales.StorePurchaseSuccess())
	})

	// Cancel current membership.
	if err := tt.Click(locales.MembershipCancel()); err != nil {
		t.Fatalf("open cancel: %v", err)
	}
	pumpUntil(t, tt, "cancel confirm", func() bool { return tt.HasText(locales.StoreCancelConfirm()) })
	if err := tt.Click(locales.MembershipCancel()); err != nil {
		t.Fatalf("confirm cancel: %v", err)
	}
	pumpUntil(t, tt, "cancelled", func() bool {
		src.mu.Lock()
		defer src.mu.Unlock()
		return src.cancelledID == "sub1" && tt.HasText(locales.MembershipCancelSuccess())
	})

	// Gift dialog: redeem a code.
	if err := tt.Click(locales.GiftSubscriptions()); err != nil {
		t.Fatalf("open gifts: %v", err)
	}
	pumpUntil(t, tt, "gift dialog", func() bool { return tt.HasText(locales.EnterGiftCodeToRedeem()) })
	if err := tt.Focus(locales.EnterGiftCode()); err != nil {
		t.Fatalf("focus gift code: %v", err)
	}
	tt.Type("GIFT1234")
	if err := tt.Click(locales.StoreRedeem()); err != nil {
		t.Fatalf("redeem gift: %v", err)
	}
	pumpUntil(t, tt, "gift redeemed", func() bool {
		src.mu.Lock()
		defer src.mu.Unlock()
		return src.redeemedCode == "GIFT1234" && tt.HasText(locales.GiftRedeemedSuccessfully())
	})
	tt.Key(0, ui.KeyEscape)
	tt.Frame()

	// Billing dialog shows the billing record.
	if err := tt.Click(locales.StoreBilling()); err != nil {
		t.Fatalf("open billing: %v", err)
	}
	pumpUntil(t, tt, "billing dialog", func() bool {
		return tt.HasText(locales.StoreBillingTitle()) && tt.HasText("solian.stellar.primary")
	})
}
