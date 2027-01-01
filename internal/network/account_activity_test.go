package network

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestClientAccountActivity(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/stargate/actions":
			if r.URL.Query().Get("action") != "account.login" || r.URL.Query().Get("take") != "20" || r.URL.Query().Get("offset") != "0" {
				t.Errorf("actions query = %q", r.URL.RawQuery)
			}
			w.Header().Set("X-Total", "2")
			fmt.Fprint(w, `[{"id":"a1","action":"account.login","ip_address":"203.0.113.7","location":{"city":"Shanghai","country":"China"},"account_id":"u1","created_at":"2027-01-01T00:00:00Z"}]`)
		case "/stargate/accounts/me/punishments":
			w.Header().Set("X-Total", "1")
			fmt.Fprint(w, `{"punishments":[{"id":"p1","reason":"Spam","type":1,"account_id":"u1","blocked_permissions":["chat.send"],"creator":{"id":"c1","name":"mod","nick":"Mod"},"created_at":"2026-12-31T00:00:00Z"}]}`)
		case "/stargate/accounts/alice/punishments":
			w.Header().Set("X-Total", "0")
			fmt.Fprint(w, `{"punishments":[]}`)
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	c := NewClient(srv.URL)
	c.SetToken("tok")
	ctx := context.Background()

	logs, total, err := c.ListActionLogs(ctx, 0, 20, "account.login")
	if err != nil || total != 2 || len(logs) != 1 || logs[0].Action != "account.login" ||
		logs[0].IPAddress == nil || *logs[0].IPAddress != "203.0.113.7" ||
		logs[0].Location == nil || logs[0].Location.City != "Shanghai" || logs[0].Location.Country != "China" {
		t.Fatalf("ListActionLogs = %+v, total %d, %v", logs, total, err)
	}
	mine, total, err := c.ListMyPunishments(ctx, 0, 50)
	if err != nil || total != 1 || len(mine) != 1 || mine[0].Type != PunishmentTypeBlockLogin ||
		mine[0].Reason != "Spam" || len(mine[0].BlockedPermissions) != 1 ||
		mine[0].Creator == nil || mine[0].Creator.DisplayName() != "Mod" {
		t.Fatalf("ListMyPunishments = %+v, total %d, %v", mine, total, err)
	}
	other, total, err := c.ListAccountPunishments(ctx, "alice", 0, 20)
	if err != nil || total != 0 || len(other) != 0 {
		t.Fatalf("ListAccountPunishments = %+v, total %d, %v", other, total, err)
	}
}
