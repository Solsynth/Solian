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

func TestClientNameChangeCards(t *testing.T) {
	var bodies []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		bodies = append(bodies, string(raw))
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/stargate/accounts/me/name-change-card" && r.Method == http.MethodGet:
			fmt.Fprint(w, `[{"id":"c1","account_id":"u1","order_id":"o1","amount":100,"fulfilled_at":"2027-01-01T00:00:00Z","created_at":"2027-01-01T00:00:00Z","updated_at":"2027-01-01T00:00:00Z"}]`)
		case r.URL.Path == "/stargate/accounts/me/name-change-card/order" && r.Method == http.MethodPost:
			fmt.Fprint(w, `{"purchase_id":"c2","order_id":"o2","amount":100}`)
		case r.URL.Path == "/stargate/accounts/me/name-change-card/use" && r.Method == http.MethodPost:
			fmt.Fprint(w, `{"id":"c1","account_id":"u1","order_id":"o1","amount":100,"consumed_at":"2027-01-02T00:00:00Z","target_type":"account","old_name":"me","new_name":"new_me","created_at":"2027-01-01T00:00:00Z","updated_at":"2027-01-02T00:00:00Z"}`)
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	c := NewClient(srv.URL)
	c.SetToken("tok")
	ctx := context.Background()
	cards, err := c.ListNameChangeCards(ctx)
	if err != nil || len(cards) != 1 || cards[0].ID != "c1" || !cards[0].Fulfilled() || cards[0].Consumed() {
		t.Fatalf("ListNameChangeCards = %+v, %v", cards, err)
	}
	order, err := c.OrderNameChangeCard(ctx)
	if err != nil || order.OrderID != "o2" || order.Amount != 100 {
		t.Fatalf("OrderNameChangeCard = %+v, %v", order, err)
	}
	used, err := c.UseNameChangeCard(ctx, "account", "", "new_me")
	if err != nil || used.NewName == nil || *used.NewName != "new_me" || !used.Consumed() {
		t.Fatalf("UseNameChangeCard = %+v, %v", used, err)
	}
	if !strings.Contains(bodies[2], `"target":"account"`) || !strings.Contains(bodies[2], `"new_name":"new_me"`) || strings.Contains(bodies[2], "target_id") {
		t.Fatalf("use body = %q", bodies[2])
	}
}
