package app

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf/ui"
)

var _ OrderDetailSource = (*network.Client)(nil)

type orderDetailStubSource struct {
	*fakeSource
	mu         sync.Mutex
	order      network.OrderDetail
	loadErr    error
	loads      int
	pinStatus  network.WalletPinStatus
	payErr     error
	paidOrder  string
	paidPin    string
	paidPayer  string
	payAttempt int
}

func (s *orderDetailStubSource) GetMyOrder(ctx context.Context, id string) (network.OrderDetail, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.loads++
	if s.loadErr != nil {
		return network.OrderDetail{}, s.loadErr
	}
	o := s.order
	if o.ID == "" {
		o.ID = id
	}
	return o, nil
}

func (s *orderDetailStubSource) GetWalletPinStatus(ctx context.Context) (network.WalletPinStatus, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.pinStatus, nil
}

func (s *orderDetailStubSource) PayOrder(ctx context.Context, orderID, pin, payerWalletID string) (network.WalletOrder, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.payAttempt++
	s.paidOrder = orderID
	s.paidPin = pin
	s.paidPayer = payerWalletID
	if s.payErr != nil {
		return network.WalletOrder{}, s.payErr
	}
	s.order.Status = network.OrderStatusPaid
	paidAt := testNow
	s.order.UpdatedAt = &paidAt
	if s.order.Transaction == nil {
		s.order.Transaction = &network.OrderTransaction{ID: "t-paid", Status: 2, Currency: s.order.Currency, Amount: s.order.Amount, CreatedAt: paidAt}
	}
	s.order.Transaction.ConfirmedAt = &paidAt
	return s.order.WalletOrder, nil
}

func (s *orderDetailStubSource) setLoadErr(err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.loadErr = err
}

func (s *orderDetailStubSource) setOrder(o network.OrderDetail) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.order = o
}

func (s *orderDetailStubSource) snapshot() (loads, payAttempt int, paidOrder, paidPin, paidPayer string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.loads, s.payAttempt, s.paidOrder, s.paidPin, s.paidPayer
}

func newOrderDetailTester(src Source, id string) (*App, *ui.Tester) {
	app := NewApp(src, network.DefaultServer)
	tt := ui.NewTesterWith(func() {
		app.snackbar()
		app.orderDetailPage(id, func() bool { return false })
	}, 1280, 900, ui.TesterOptions{Now: testNow})
	return app, tt
}

func orderDetailTestOrder(status int) network.OrderDetail {
	payer := "w-payer"
	expires := testNow.Add(2 * time.Hour)
	created := testNow.Add(-time.Hour)
	return network.OrderDetail{
		WalletOrder: network.WalletOrder{
			ID:            "o1",
			Status:        status,
			Currency:      "points",
			Remarks:       "Stellar membership",
			Amount:        300,
			ExpiredAt:     &expires,
			PayerWalletID: &payer,
			CreatedAt:     created,
			Meta: map[string]any{
				"product_identifier":      "solian.stellar.nova",
				"allowed_payment_methods": []any{"gift"},
				"gift_code":               "GIFT-CODE-9",
			},
		},
		ProductIdentifier: "solian.stellar.nova",
		App:               &network.OrderApp{ID: "a1", Slug: "internal", Name: "Solar Network"},
		Developer:         &network.OrderDeveloper{ID: "d1", PublisherName: "Solar Team"},
		IsSystemApp:       true,
		Items: []network.OrderItem{
			{ID: "i1", OrderID: "o1", ProductIdentifier: "solian.stellar.nova", Quantity: 2, UnitPrice: 150, Currency: "points"},
		},
	}
}

func TestOrderDetailPagePendingPayAndCodes(t *testing.T) {
	src := &orderDetailStubSource{
		fakeSource: &fakeSource{},
		order:      orderDetailTestOrder(network.OrderStatusUnpaid),
		pinStatus:  network.WalletPinStatus{HasPin: true, ValidationRequired: true},
	}
	_, tt := newOrderDetailTester(src, "o1")
	defer tt.Close()

	pumpUntil(t, tt, "order loaded", func() bool {
		return tt.HasText(locales.WalletOrder()) &&
			tt.HasText("Nova") &&
			tt.HasText("Solar Network") &&
			tt.HasText("300.00") &&
			tt.HasText(locales.WalletCurrencyShortPoints()) &&
			tt.HasText(locales.OrderStatusUnpaid()) &&
			tt.HasText(locales.PaymentSummary()) &&
			tt.HasText(locales.Details()) &&
			tt.HasText(locales.OrderId()) &&
			tt.HasText("o1")
	})
	for _, want := range []string{
		locales.WalletMerchant(), locales.DeveloperBadgeName(), "Solar Team",
		locales.WalletPaymentSource(), "w-payer", locales.Date(), locales.ExpiresAt(),
		locales.Remarks(), "Stellar membership",
		locales.PaymentMethods(), locales.GiftSubscriptions(),
		locales.WalletOrderPayNow(),
	} {
		if !tt.HasText(want) {
			t.Fatalf("pending order page missing %q; texts=%q", want, tt.Texts())
		}
	}
	// Scroll to the reference/code/pay actions at the bottom of the page.
	tt.Scroll(ui.Point{X: 640, Y: 500}, 0, 10000)
	tt.Frame()
	// The gift code is masked until revealed.
	if tt.HasText("GIFT-CODE-9") {
		t.Fatalf("gift code visible before reveal; texts=%q", tt.Texts())
	}
	if err := tt.Click(locales.RevealCode()); err != nil {
		t.Fatalf("reveal code: %v", err)
	}
	pumpUntil(t, tt, "gift code revealed", func() bool {
		return tt.HasText("GIFT-CODE-9") && tt.HasText(locales.HideCode())
	})
	if err := tt.Click(locales.Copy()); err != nil {
		t.Fatalf("copy code: %v", err)
	}
	if got := tt.Clipboard(); got != "GIFT-CODE-9" {
		t.Fatalf("gift code clipboard = %q", got)
	}
	pumpUntil(t, tt, "gift code copied toast", func() bool {
		return tt.HasText(locales.StoreGiftCodeCopied())
	})
	tt.SetClipboard("")
	if err := tt.Click(locales.OrderId()); err != nil {
		t.Fatalf("copy order id: %v", err)
	}
	if got := tt.Clipboard(); got != "o1" {
		t.Fatalf("order id clipboard = %q", got)
	}
	pumpUntil(t, tt, "order id copied toast", func() bool {
		return tt.HasText(locales.CopiedToClipboard())
	})
	// Let the snackbars clear before clicking the bottom pay button.
	tt.Advance(2 * time.Second)
	tt.Frame()

	// Pay: dialog asks for the PIN, pays, then the page reloads as paid.
	if err := tt.Click(locales.WalletOrderPayNow()); err != nil {
		t.Fatalf("open pay dialog: %v", err)
	}
	pumpUntil(t, tt, "payment dialog", func() bool {
		return tt.HasText(locales.PaymentTitle()) && tt.HasText(locales.PaymentPin())
	})
	if err := tt.Focus(locales.PaymentPin()); err != nil {
		t.Fatalf("focus pin: %v", err)
	}
	tt.Type("123456")
	if err := tt.Click(locales.PaymentPayNow()); err != nil {
		t.Fatalf("confirm pay: %v", err)
	}
	pumpUntil(t, tt, "order paid", func() bool {
		loads, _, paidOrder, paidPin, paidPayer := src.snapshot()
		return paidOrder == "o1" && paidPin == "123456" && paidPayer == "w-payer" &&
			loads >= 2 && tt.HasText(locales.OrderStatusPaid()) &&
			tt.HasText(locales.PaidAt()) &&
			!tt.HasText(locales.WalletOrderPayNow())
	})
	if !tt.HasText(locales.PaymentSuccess()) {
		t.Fatalf("payment success toast missing; texts=%q", tt.Texts())
	}
}

func TestOrderDetailPagePayError(t *testing.T) {
	src := &orderDetailStubSource{
		fakeSource: &fakeSource{},
		order:      orderDetailTestOrder(network.OrderStatusUnpaid),
		pinStatus:  network.WalletPinStatus{HasPin: true, ValidationRequired: true},
		payErr:     &network.APIError{Status: 403, Message: "Forbidden"},
	}
	_, tt := newOrderDetailTester(src, "o1")
	defer tt.Close()

	pumpUntil(t, tt, "order loaded", func() bool {
		return tt.HasText(locales.OrderStatusUnpaid()) && tt.HasText(locales.WalletOrderPayNow())
	})
	tt.Scroll(ui.Point{X: 640, Y: 500}, 0, 10000)
	tt.Frame()
	if err := tt.Click(locales.WalletOrderPayNow()); err != nil {
		t.Fatalf("open pay dialog: %v", err)
	}
	pumpUntil(t, tt, "payment dialog", func() bool {
		return tt.HasText(locales.PaymentTitle()) && tt.HasText(locales.PaymentPin())
	})
	if err := tt.Focus(locales.PaymentPin()); err != nil {
		t.Fatalf("focus pin: %v", err)
	}
	tt.Type("123456")
	if err := tt.Click(locales.PaymentPayNow()); err != nil {
		t.Fatalf("confirm pay: %v", err)
	}
	pumpUntil(t, tt, "payment error", func() bool {
		_, attempts, _, _, _ := src.snapshot()
		return attempts == 1 && tt.HasText(locales.InvalidPin()) &&
			tt.HasText(locales.PaymentPayNow())
	})
	// The order stays unpaid and the page still offers paying again.
	if !tt.HasText(locales.OrderStatusUnpaid()) {
		t.Fatalf("order changed after failed pay; texts=%q", tt.Texts())
	}
}

func TestOrderDetailPageExpiredAndRefundedStates(t *testing.T) {
	expiredOrder := orderDetailTestOrder(network.OrderStatusUnpaid)
	past := testNow.Add(-time.Minute)
	expiredOrder.ExpiredAt = &past
	src := &orderDetailStubSource{fakeSource: &fakeSource{}, order: expiredOrder}
	_, tt := newOrderDetailTester(src, "o1")
	defer tt.Close()
	pumpUntil(t, tt, "expired order", func() bool {
		return tt.HasText(locales.OrderStatusExpired()) && !tt.HasText(locales.WalletOrderPayNow())
	})
	tt.Close()

	refunded := orderDetailTestOrder(network.OrderStatusCancelled)
	refunded.Transaction = &network.OrderTransaction{ID: "t1", Status: 3}
	refundedSrc := &orderDetailStubSource{fakeSource: &fakeSource{}, order: refunded}
	_, rtt := newOrderDetailTester(refundedSrc, "o1")
	defer rtt.Close()
	pumpUntil(t, rtt, "refunded order", func() bool {
		return rtt.HasText(locales.TransactionStatusRefunded()) &&
			!rtt.HasText(locales.WalletOrderPayNow())
	})
}

func TestOrderDetailPageLoadErrorRetryAndSignIn(t *testing.T) {
	src := &orderDetailStubSource{
		fakeSource: &fakeSource{},
		order:      orderDetailTestOrder(network.OrderStatusUnpaid),
		loadErr:    errors.New("order offline"),
	}
	_, tt := newOrderDetailTester(src, "o1")
	defer tt.Close()

	pumpUntil(t, tt, "load error", func() bool {
		return tt.HasText(locales.FailedLoad()) &&
			tt.HasText("order offline") &&
			tt.HasText(locales.Retry())
	})
	src.setLoadErr(nil)
	if err := tt.Click(locales.Retry()); err != nil {
		t.Fatalf("retry load: %v", err)
	}
	pumpUntil(t, tt, "order after retry", func() bool {
		return tt.HasText("Nova") && tt.HasText(locales.OrderStatusUnpaid())
	})
	tt.Close()

	// A source without the order interface shows the sign-in empty state.
	signInApp := NewApp(&fakeSource{}, network.DefaultServer)
	signInTT := ui.NewTesterWith(func() {
		signInApp.snackbar()
		signInApp.orderDetailPage("o1", func() bool { return false })
	}, 1280, 900, ui.TesterOptions{Now: testNow})
	defer signInTT.Close()
	pumpUntil(t, signInTT, "order sign-in", func() bool {
		return signInTT.HasText(locales.WalletSignInTitle()) &&
			signInTT.HasText(locales.WalletSignInBody()) &&
			signInTT.HasText(locales.SettingsTitle())
	})
	if strings.TrimSpace(signInTT.Clipboard()) != "" {
		t.Fatalf("unexpected clipboard on sign-in")
	}
}
