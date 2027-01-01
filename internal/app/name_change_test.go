package app

import (
	"context"
	"sync"
	"testing"

	"solian/internal/network"
	"solian/locales"
)

type nameChangeStub struct {
	*fakeSource
	mu          sync.Mutex
	cards       []network.NameChangeCardPurchase
	ordered     bool
	usedTarget  string
	usedNewName string
	paidOrder   string
}

func (s *nameChangeStub) ListNameChangeCards(ctx context.Context) ([]network.NameChangeCardPurchase, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]network.NameChangeCardPurchase(nil), s.cards...), nil
}
func (s *nameChangeStub) OrderNameChangeCard(ctx context.Context) (network.NameChangeCardOrder, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ordered = true
	return network.NameChangeCardOrder{PurchaseID: "c2", OrderID: "o2", Amount: 100}, nil
}
func (s *nameChangeStub) UseNameChangeCard(ctx context.Context, target, targetID, newName string) (network.NameChangeCardPurchase, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.usedTarget = target
	s.usedNewName = newName
	return network.NameChangeCardPurchase{ID: "c1", NewName: &newName}, nil
}
func (s *nameChangeStub) GetWalletOrder(ctx context.Context, id string) (network.WalletOrder, error) {
	return network.WalletOrder{ID: id, Amount: 100, Currency: "points"}, nil
}
func (s *nameChangeStub) GetWalletPinStatus(ctx context.Context) (network.WalletPinStatus, error) {
	return network.WalletPinStatus{HasPin: true, ValidationRequired: false}, nil
}
func (s *nameChangeStub) PayOrder(ctx context.Context, orderID, pin, payerWalletID string) (network.WalletOrder, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.paidOrder = orderID
	return network.WalletOrder{ID: orderID, Status: 1}, nil
}

func TestNameChangeCardDialogPurchaseAndUse(t *testing.T) {
	src := &nameChangeStub{
		fakeSource: &fakeSource{},
		cards: []network.NameChangeCardPurchase{
			{ID: "c1", OrderID: "o1", Amount: 100, FulfilledAt: new(testNow), CreatedAt: testNow, UpdatedAt: testNow},
		},
	}
	app, tt := newTestApp(src, 1280, 900)
	tt.Frame()
	app.session.me.Set(&network.CurrentAccount{ID: "u1", Name: "me", Nick: "Me"})
	tt.Frame()
	app.openAccountSettings()
	pumpUntil(t, tt, "settings", func() bool { return tt.HasText(locales.ChangeName()) })
	if err := tt.Click(locales.ChangeName()); err != nil {
		t.Fatalf("open name change: %v", err)
	}
	pumpUntil(t, tt, "name change dialog", func() bool {
		return tt.HasText(locales.NameChangeCardReady()) && tt.HasText(locales.NameChangeCardUse())
	})
	// Use the fulfilled card.
	if err := tt.Click(locales.NameChangeCardUse()); err != nil {
		t.Fatalf("use card: %v", err)
	}
	pumpUntil(t, tt, "use dialog", func() bool { return tt.HasText(locales.NameChangeCardNewName()) })
	if err := tt.Focus(locales.NameChangeCardNewName()); err != nil {
		t.Fatalf("focus new name: %v", err)
	}
	tt.Type("new_me")
	if err := tt.Click(locales.NameChangeCardRename()); err != nil {
		t.Fatalf("rename: %v", err)
	}
	pumpUntil(t, tt, "renamed", func() bool {
		src.mu.Lock()
		defer src.mu.Unlock()
		return src.usedTarget == "account" && src.usedNewName == "new_me" &&
			tt.HasText(locales.NameChangeCardUseSuccess())
	})
	// Purchase a card: confirm -> order -> pay.
	if err := tt.Click(locales.NameChangeCardPurchase()); err != nil {
		t.Fatalf("open purchase confirm: %v", err)
	}
	pumpUntil(t, tt, "purchase confirm", func() bool {
		return tt.HasText(locales.NameChangeCardPurchaseConfirmTitle())
	})
	if err := tt.Click(locales.NameChangeCardPurchase()); err != nil {
		t.Fatalf("confirm purchase: %v", err)
	}
	pumpUntil(t, tt, "payment", func() bool {
		return tt.HasText(locales.PaymentPayNow()) && tt.HasText(locales.NameChangeCardSheetTitle())
	})
	if err := tt.Click(locales.PaymentPayNow()); err != nil {
		t.Fatalf("pay: %v", err)
	}
	pumpUntil(t, tt, "paid", func() bool {
		src.mu.Lock()
		defer src.mu.Unlock()
		return src.ordered && src.paidOrder == "o2" && tt.HasText(locales.NameChangeCardPurchaseSuccess())
	})
}
