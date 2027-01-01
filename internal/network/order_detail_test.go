package network

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestClientGetMyOrderDetail(t *testing.T) {
	var gotAuth, gotPath, gotMethod string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		gotPath = r.URL.Path
		gotMethod = r.Method
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/stargate/orders/mine/o1":
			fmt.Fprint(w, `{
				"id":"o1","status":1,"currency":"points","remarks":"Stellar Nova",
				"app_identifier":"developer.app:abc","product_identifier":"solian.stellar.nova",
				"amount":300,"expired_at":"2027-01-01T12:00:00Z",
				"payer_wallet_id":"w-payer","payee_wallet_id":"w-payee","transaction_id":"t1",
				"created_at":"2026-12-31T12:00:00Z","updated_at":"2026-12-31T12:05:00Z",
				"meta":{
					"payment_method":"solian.wallet",
					"allowed_payment_methods":["solian.wallet","gift"],
					"app_subscription":{"payment_method":"solian.wallet"},
					"gift":{"gift_code":"GIFT-NESTED"},
					"redeem_code":"REDEEM-1"
				},
				"items":[
					{"id":"i1","order_id":"o1","product_identifier":"solian.stellar.nova","quantity":2,"unit_price":150,"currency":"points","created_at":"2026-12-31T12:00:00Z"}
				],
				"transaction":{"id":"t1","status":2,"currency":"points","amount":300,"confirmed_at":"2026-12-31T12:05:00Z","created_at":"2026-12-31T12:04:00Z"},
				"app":{"id":"a1","slug":"internal","name":"Solar Network","description":"Built-in","picture":{"id":"f1","name":"icon","url":"https://cdn.example/icon.webp"}},
				"developer":{"id":"d1","publisher_id":"p1","publisher_name":"Solar Team"},
				"is_system_app":true
			}`)
		case "/stargate/orders/mine/missing":
			w.WriteHeader(http.StatusNotFound)
			fmt.Fprint(w, `{"code":"WALLET_ORDER_NOT_FOUND","message":"Order was not found."}`)
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	c := NewClient(srv.URL)
	c.SetToken("tok")
	ctx := context.Background()

	order, err := c.GetMyOrder(ctx, "o1")
	if err != nil {
		t.Fatalf("GetMyOrder: %v", err)
	}
	if gotMethod != http.MethodGet || gotPath != "/stargate/orders/mine/o1" || gotAuth != "Bearer tok" {
		t.Fatalf("request = %s %s auth=%q", gotMethod, gotPath, gotAuth)
	}
	if order.ID != "o1" || order.Status != OrderStatusPaid || order.Currency != "points" ||
		order.Amount != 300 || order.Remarks != "Stellar Nova" ||
		order.ProductIdentifier != "solian.stellar.nova" || order.AppIdentifier != "developer.app:abc" {
		t.Fatalf("decoded order = %+v", order)
	}
	if order.PayerWalletID == nil || *order.PayerWalletID != "w-payer" ||
		order.TransactionID == nil || *order.TransactionID != "t1" {
		t.Fatalf("wallet/transaction refs = %+v", order)
	}
	if order.ExpiredAt == nil || !order.ExpiredAt.Equal(time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)) {
		t.Fatalf("expired_at = %v", order.ExpiredAt)
	}
	if len(order.Items) != 1 || order.Items[0].ProductIdentifier != "solian.stellar.nova" ||
		order.Items[0].Quantity != 2 || order.Items[0].UnitPrice != 150 {
		t.Fatalf("items = %+v", order.Items)
	}
	if order.App == nil || order.App.Name != "Solar Network" || order.App.Slug != "internal" ||
		order.App.Picture == nil || order.App.Picture.URL != "https://cdn.example/icon.webp" {
		t.Fatalf("app = %+v", order.App)
	}
	if order.Developer == nil || order.Developer.PublisherName != "Solar Team" {
		t.Fatalf("developer = %+v", order.Developer)
	}
	if !order.IsSystemApp || order.Transaction == nil || order.Transaction.Status != 2 ||
		order.Transaction.ConfirmedAt == nil {
		t.Fatalf("system/transaction = %+v %+v", order, order.Transaction)
	}
	if got := order.PaidAt(); got == nil || !got.Equal(time.Date(2026, 12, 31, 12, 5, 0, 0, time.UTC)) {
		t.Fatalf("PaidAt = %v", got)
	}
	if order.IsPayable(time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)) {
		t.Fatalf("paid order reported payable")
	}
	if got := order.GiftCodeValue(); got != "GIFT-NESTED" {
		t.Fatalf("GiftCodeValue = %q", got)
	}
	if got := order.RedeemCodeValue(); got != "REDEEM-1" {
		t.Fatalf("RedeemCodeValue = %q", got)
	}
	methods := order.PaymentMethods()
	if len(methods) != 2 || methods[0] != "solian.wallet" || methods[1] != "gift" {
		t.Fatalf("PaymentMethods = %v", methods)
	}

	_, err = c.GetMyOrder(ctx, "missing")
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.Status != http.StatusNotFound || apiErr.Code != "WALLET_ORDER_NOT_FOUND" {
		t.Fatalf("missing order err = %v", err)
	}
}

func TestOrderDetailStatusHelpers(t *testing.T) {
	now := time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)
	past := now.Add(-time.Minute)
	future := now.Add(time.Hour)

	pending := OrderDetail{WalletOrder: WalletOrder{ID: "o1", Status: OrderStatusUnpaid, ExpiredAt: &future}}
	if !pending.IsPayable(now) {
		t.Fatalf("unexpired unpaid order should be payable")
	}
	expired := pending
	expired.ExpiredAt = &past
	if expired.IsPayable(now) {
		t.Fatalf("expired unpaid order should not be payable")
	}
	paid := OrderDetail{WalletOrder: WalletOrder{ID: "o2", Status: OrderStatusPaid}}
	if paid.IsPayable(now) {
		t.Fatalf("paid order should not be payable")
	}
	confirmed := now.Add(-time.Hour)
	paid.Transaction = &OrderTransaction{ConfirmedAt: &confirmed}
	if got := paid.PaidAt(); got == nil || !got.Equal(confirmed) {
		t.Fatalf("PaidAt from transaction = %v", got)
	}
	updated := now.Add(-2 * time.Hour)
	finished := OrderDetail{WalletOrder: WalletOrder{ID: "o3", Status: OrderStatusFinished, UpdatedAt: &updated}}
	if got := finished.PaidAt(); got == nil || !got.Equal(updated) {
		t.Fatalf("PaidAt fallback = %v", got)
	}

	// Top-level codes win over meta; meta fallbacks still resolve.
	top := OrderDetail{
		GiftCode:   "GIFT-TOP",
		RedeemCode: "REDEEM-TOP",
		WalletOrder: WalletOrder{Meta: map[string]any{
			"gift_code": "GIFT-META", "voucher_code": "VOUCHER-META",
		}},
	}
	if top.GiftCodeValue() != "GIFT-TOP" || top.RedeemCodeValue() != "REDEEM-TOP" {
		t.Fatalf("top-level codes = %q %q", top.GiftCodeValue(), top.RedeemCodeValue())
	}
	meta := OrderDetail{WalletOrder: WalletOrder{Meta: map[string]any{
		"gift_code": "GIFT-META", "fulfillment": map[string]any{"redeem_code": "REDEEM-NESTED"},
	}}}
	if meta.GiftCodeValue() != "GIFT-META" || meta.RedeemCodeValue() != "REDEEM-NESTED" {
		t.Fatalf("meta codes = %q %q", meta.GiftCodeValue(), meta.RedeemCodeValue())
	}
	if methods := meta.PaymentMethods(); len(methods) != 0 {
		t.Fatalf("PaymentMethods empty meta = %v", methods)
	}
}
