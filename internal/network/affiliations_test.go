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

func TestClientAffiliationsAndPayment(t *testing.T) {
	var bodies []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		bodies = append(bodies, string(raw))
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/stargate/affiliations" && r.Method == http.MethodGet:
			if r.URL.Query().Get("order") != "usage" || r.URL.Query().Get("desc") != "true" {
				t.Errorf("list query = %q", r.URL.RawQuery)
			}
			w.Header().Set("X-Total", "1")
			fmt.Fprint(w, `[{"id":"s1","spell":"SAVE10","type":1,"meta":{"max_usages":5,"skip_tests":false},"created_at":"2027-01-01T00:00:00Z","updated_at":"2027-01-01T00:00:00Z"}]`)
		case r.URL.Path == "/stargate/affiliations/s1" && r.Method == http.MethodGet:
			fmt.Fprint(w, `{"id":"s1","spell":"SAVE10","type":1,"meta":{"max_usages":5},"created_at":"2027-01-01T00:00:00Z","updated_at":"2027-01-01T00:00:00Z"}`)
		case r.URL.Path == "/stargate/affiliations/s1/results" && r.Method == http.MethodGet:
			w.Header().Set("X-Total", "1")
			fmt.Fprint(w, `[{"id":"r1","resource_identifier":"alice@example.com","spell_id":"s1","created_at":"2027-01-01T00:00:00Z","updated_at":"2027-01-01T00:00:00Z"}]`)
		case r.URL.Path == "/stargate/affiliations" && r.Method == http.MethodPost:
			fmt.Fprint(w, `{"id":"s2","spell":"INVITE2027","type":1,"meta":{"skip_tests":true},"created_at":"2027-01-01T00:00:00Z","updated_at":"2027-01-01T00:00:00Z"}`)
		case r.URL.Path == "/stargate/affiliations/s2" && r.Method == http.MethodDelete:
			w.WriteHeader(http.StatusOK)
		case r.URL.Path == "/stargate/affiliations/purchase" && r.Method == http.MethodPost:
			fmt.Fprint(w, `{"purchase_id":"p1","order_id":"o1","amount":100}`)
		case r.URL.Path == "/stargate/orders/o1" && r.Method == http.MethodGet:
			fmt.Fprint(w, `{"id":"o1","status":0,"currency":"points","remarks":"Registration invite","amount":100,"created_at":"2027-01-01T00:00:00Z"}`)
		case r.URL.Path == "/stargate/accounts/me/pin-status" && r.Method == http.MethodGet:
			fmt.Fprint(w, `{"has_pin":true,"validation_required":true}`)
		case r.URL.Path == "/stargate/orders/o1/pay" && r.Method == http.MethodPost:
			fmt.Fprint(w, `{"id":"o1","status":1,"currency":"points","remarks":"Registration invite","amount":100,"created_at":"2027-01-01T00:00:00Z"}`)
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	c := NewClient(srv.URL)
	c.SetToken("tok")
	ctx := context.Background()

	spells, total, err := c.ListAffiliationSpells(ctx, "usage", true, 0, 20)
	if err != nil || total != 1 || len(spells) != 1 || spells[0].Spell != "SAVE10" || spells[0].IsRegistrationInvite() ||
		spells[0].MaxUsages() == nil || *spells[0].MaxUsages() != 5 || spells[0].SkipTests() {
		t.Fatalf("ListAffiliationSpells = %+v, total %d, %v", spells, total, err)
	}
	sp, err := c.GetAffiliationSpell(ctx, "s1")
	if err != nil || sp.ID != "s1" {
		t.Fatalf("GetAffiliationSpell = %+v, %v", sp, err)
	}
	results, total, err := c.ListAffiliationResults(ctx, "s1", true, 0, 20)
	if err != nil || total != 1 || len(results) != 1 || results[0].ResourceIdentifier != "alice@example.com" {
		t.Fatalf("ListAffiliationResults = %+v, total %d, %v", results, total, err)
	}
	max := 7
	created, err := c.CreateAffiliationSpell(ctx, "INVITE2027", &max, true)
	if err != nil || created.ID != "s2" || !strings.Contains(bodies[3], `"spell":"INVITE2027"`) || !strings.Contains(bodies[3], `"max_usages":7`) {
		t.Fatalf("CreateAffiliationSpell = %+v, %v, body %q", created, err, bodies[3])
	}
	if err := c.DeleteAffiliationSpell(ctx, "s2"); err != nil {
		t.Fatalf("DeleteAffiliationSpell: %v", err)
	}
	purchase, err := c.PurchaseAffiliationSpell(ctx)
	if err != nil || purchase.OrderID != "o1" || purchase.Amount != 100 || purchase.PurchaseID != "p1" {
		t.Fatalf("PurchaseAffiliationSpell = %+v, %v", purchase, err)
	}
	order, err := c.GetWalletOrder(ctx, "o1")
	if err != nil || order.ID != "o1" || order.Amount != 100 {
		t.Fatalf("GetWalletOrder = %+v, %v", order, err)
	}
	pinStatus, err := c.GetWalletPinStatus(ctx)
	if err != nil || !pinStatus.HasPin || !pinStatus.ValidationRequired {
		t.Fatalf("GetWalletPinStatus = %+v, %v", pinStatus, err)
	}
	paid, err := c.PayOrder(ctx, "o1", "123456", "w1")
	if err != nil || paid.Status != 1 || !strings.Contains(bodies[len(bodies)-1], `"pin_code":"123456"`) ||
		!strings.Contains(bodies[len(bodies)-1], `"payer_wallet_id":"w1"`) {
		t.Fatalf("PayOrder = %+v, %v, body %q", paid, err, bodies[len(bodies)-1])
	}
}
