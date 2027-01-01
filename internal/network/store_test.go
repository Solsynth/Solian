package network

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestClientStoreSubscriptionsGiftsAndBilling(t *testing.T) {
	var calls []string
	var bodies []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		calls = append(calls, r.Method+" "+r.URL.Path)
		bodies = append(bodies, string(raw))
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/stargate/subscriptions/groups/solian.stellar" && r.Method == http.MethodGet:
			fmt.Fprint(w, `{"group_identifier":"solian.stellar","catalog":{"group_identifier":"solian.stellar","display_name":"Stellar Program","max_perk_level":3,"items":[{"identifier":"solian.stellar.primary","display_name":"Stellar","currency":"points","base_price":100,"perk_level":1,"allowed_payment_methods":["solian.wallet","gift"]}]},"current":{"subscription":{"id":"sub1","identifier":"solian.stellar.primary","is_active":true,"begun_at":"2027-01-01T00:00:00Z","created_at":"2027-01-01T00:00:00Z","updated_at":"2027-01-01T00:00:00Z"},"definition":{"identifier":"solian.stellar.primary","display_name":"Stellar"}},"subscriptions":[]}`)
		case r.URL.Path == "/stargate/subscriptions" && r.Method == http.MethodPost:
			fmt.Fprint(w, `{"id":"sub2","identifier":"solian.stellar.nova","status":0,"begun_at":"2027-01-01T00:00:00Z","created_at":"2027-01-01T00:00:00Z","updated_at":"2027-01-01T00:00:00Z"}`)
		case r.URL.Path == "/stargate/subscriptions/sub2/order" && r.Method == http.MethodPost:
			fmt.Fprint(w, `{"id":"o1","status":0,"currency":"points","amount":300,"created_at":"2027-01-01T00:00:00Z"}`)
		case r.URL.Path == "/stargate/subscriptions/sub1/cancel" && r.Method == http.MethodPost:
			w.WriteHeader(http.StatusOK)
		case r.URL.Path == "/stargate/subscriptions/groups/solian.stellar/activate" && r.Method == http.MethodPost:
			w.WriteHeader(http.StatusOK)
		case r.URL.Path == "/stargate/subscriptions/gifts/purchase" && r.Method == http.MethodPost:
			fmt.Fprint(w, `{"id":"g1","gift_code":"GIFT1234","subscription_identifier":"solian.stellar.primary","gifter_id":"u1","status":0,"created_at":"2027-01-01T00:00:00Z","updated_at":"2027-01-01T00:00:00Z"}`)
		case r.URL.Path == "/stargate/subscriptions/gifts/g1/order" && r.Method == http.MethodPost:
			fmt.Fprint(w, `{"id":"o2","status":0,"currency":"golds","amount":10,"created_at":"2027-01-01T00:00:00Z"}`)
		case r.URL.Path == "/stargate/subscriptions/gifts/g1" && r.Method == http.MethodGet:
			fmt.Fprint(w, `{"id":"g1","gift_code":"GIFT1234","subscription_identifier":"solian.stellar.primary","gifter_id":"u1","status":1,"created_at":"2027-01-01T00:00:00Z","updated_at":"2027-01-01T00:00:00Z"}`)
		case r.URL.Path == "/stargate/subscriptions/gifts/g1/cancel" && r.Method == http.MethodPost:
			w.WriteHeader(http.StatusOK)
		case r.URL.Path == "/stargate/subscriptions/gifts/sent" && r.Method == http.MethodGet:
			fmt.Fprint(w, `[{"id":"g1","gift_code":"GIFT1234","subscription_identifier":"solian.stellar.primary","gifter_id":"u1","status":1,"created_at":"2027-01-01T00:00:00Z","updated_at":"2027-01-01T00:00:00Z"}]`)
		case r.URL.Path == "/stargate/subscriptions/gifts/received" && r.Method == http.MethodGet:
			fmt.Fprint(w, `[]`)
		case r.URL.Path == "/stargate/subscriptions/gifts/check/GIFT1234" && r.Method == http.MethodGet:
			fmt.Fprint(w, `{"can_redeem":true}`)
		case r.URL.Path == "/stargate/subscriptions/gifts/redeem" && r.Method == http.MethodPost:
			w.WriteHeader(http.StatusOK)
		case r.URL.Path == "/stargate/subscriptions/billing" && r.Method == http.MethodGet:
			w.Header().Set("X-Total", "1")
			fmt.Fprint(w, `[{"id":"br1","provider":"solian.wallet","external_id":"ext1","product_identifier":"solian.stellar.primary","begun_at":"2027-01-01T00:00:00Z","is_testing":false,"orders":[{"id":"o1","status":1,"currency":"points","amount":100}],"subscriptions":[],"created_at":"2027-01-01T00:00:00Z"}]`)
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	c := NewClient(srv.URL)
	c.SetToken("tok")
	ctx := context.Background()

	group, err := c.GetSubscriptionGroup(ctx, stellarGroupIDForTest)
	if err != nil || len(group.Catalog.Items) != 1 || group.Current == nil || group.Current.Subscription.ID != "sub1" ||
		group.Catalog.Items[0].BasePrice != 100 || group.Catalog.Items[0].AllowedPaymentMethods[0] != "solian.wallet" {
		t.Fatalf("GetSubscriptionGroup = %+v, %v", group, err)
	}
	sub, err := c.CreateSubscription(ctx, "solian.stellar.nova", 90)
	if err != nil || sub.ID != "sub2" || !strings.Contains(bodies[1], `"cycle_duration_days":90`) || !strings.Contains(bodies[1], `"identifier":"solian.stellar.nova"`) {
		t.Fatalf("CreateSubscription = %+v, %v, body %q", sub, err, bodies[1])
	}
	order, err := c.CreateSubscriptionOrder(ctx, "sub2")
	if err != nil || order.ID != "o1" {
		t.Fatalf("CreateSubscriptionOrder = %+v, %v", order, err)
	}
	if err := c.CancelSubscription(ctx, "sub1"); err != nil {
		t.Fatal(err)
	}
	if err := c.ActivateSubscription(ctx, "solian.stellar", "sub2"); err != nil || !strings.Contains(bodies[4], `"subscription_id":"sub2"`) {
		t.Fatalf("ActivateSubscription = %v, body %q", err, bodies[4])
	}
	gift, err := c.PurchaseGift(ctx, PurchaseGiftRequest{SubscriptionIdentifier: "solian.stellar.primary", RecipientID: "u2", Message: "enjoy"})
	if err != nil || gift.ID != "g1" || !strings.Contains(bodies[5], `"recipient_id":"u2"`) || !strings.Contains(bodies[5], `"message":"enjoy"`) || !strings.Contains(bodies[5], `"gift_duration_days":30`) {
		t.Fatalf("PurchaseGift = %+v, %v, body %q", gift, err, bodies[5])
	}
	if _, err := c.CreateGiftOrder(ctx, "g1"); err != nil {
		t.Fatal(err)
	}
	got, err := c.GetGift(ctx, "g1")
	if err != nil || got.Status != 1 || got.GiftCode != "GIFT1234" {
		t.Fatalf("GetGift = %+v, %v", got, err)
	}
	if err := c.CancelGift(ctx, "g1"); err != nil {
		t.Fatal(err)
	}
	sent, err := c.ListSentGifts(ctx, 0, 20)
	if err != nil || len(sent) != 1 || sent[0].ID != "g1" {
		t.Fatalf("ListSentGifts = %+v, %v", sent, err)
	}
	received, err := c.ListReceivedGifts(ctx, 0, 20)
	if err != nil || len(received) != 0 {
		t.Fatalf("ListReceivedGifts = %+v, %v", received, err)
	}
	check, err := c.CheckGift(ctx, "GIFT1234")
	if err != nil || !check.CanRedeem {
		t.Fatalf("CheckGift = %+v, %v", check, err)
	}
	if err := c.RedeemGift(ctx, "GIFT1234"); err != nil {
		t.Fatalf("RedeemGift = %v", err)
	}
	foundRedeem := false
	for _, b := range bodies {
		if strings.Contains(b, `"gift_code":"GIFT1234"`) {
			foundRedeem = true
		}
	}
	if !foundRedeem {
		t.Fatalf("redeem body not sent: %v", bodies)
	}
	records, total, err := c.ListBillingRecords(ctx, 0, 20)
	if err != nil || total != 1 || len(records) != 1 || records[0].Provider != "solian.wallet" || records[0].Orders[0].Status != 1 {
		t.Fatalf("ListBillingRecords = %+v, total %d, %v", records, total, err)
	}
	if !strings.Contains(calls[len(calls)-1], "subscriptions/billing") {
		t.Fatalf("calls = %v", calls)
	}
}

const stellarGroupIDForTest = "solian.stellar"
