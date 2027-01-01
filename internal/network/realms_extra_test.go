package network

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func decodeBody(t *testing.T, r *http.Request, dst any) {
	t.Helper()
	raw, err := io.ReadAll(r.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	if err := json.Unmarshal(raw, dst); err != nil {
		t.Fatalf("decode body %q: %v", raw, err)
	}
}

func TestClientUpdateAndDeleteRealm(t *testing.T) {
	var gotMethod, gotPath string
	var got map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod, gotPath = r.Method, r.URL.Path
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodPatch && r.URL.Path == "/stargate/realms/solar":
			decodeBody(t, r, &got)
			w.Write([]byte(`{"id":"r1","slug":"solar-hub","name":"Solar Hub","description":"Updated","is_public":true,"is_community":true,"boost_level":2}`))
		case r.Method == http.MethodDelete && r.URL.Path == "/stargate/realms/solar":
			w.WriteHeader(http.StatusNoContent)
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	c := NewClient(srv.URL)
	c.Token = "tok"
	name := "Solar Hub"
	slug := "solar-hub"
	desc := "Updated"
	pub := true
	comm := true
	pic := "file-pic"
	bg := "file-bg"
	realm, err := c.UpdateRealm(context.Background(), "solar", RealmUpdateRequest{
		Slug: &slug, Name: &name, Description: &desc,
		PictureID: &pic, BackgroundID: &bg, IsCommunity: &comm, IsPublic: &pub,
	})
	if err != nil {
		t.Fatalf("UpdateRealm: %v", err)
	}
	if gotMethod != http.MethodPatch || gotPath != "/stargate/realms/solar" {
		t.Fatalf("request = %s %s", gotMethod, gotPath)
	}
	for key, want := range map[string]any{
		"slug": "solar-hub", "name": "Solar Hub", "description": "Updated",
		"picture_id": "file-pic", "background_id": "file-bg",
		"is_community": true, "is_public": true,
	} {
		if got[key] != want {
			t.Errorf("body[%q] = %v, want %v", key, got[key], want)
		}
	}
	if realm.Slug != "solar-hub" || realm.Name != "Solar Hub" || realm.BoostLevel != 2 {
		t.Fatalf("updated realm = %+v", realm)
	}

	// A partial update only sends the fields it carries.
	got = nil
	if err := c.DeleteRealm(context.Background(), "solar"); err != nil {
		t.Fatalf("DeleteRealm: %v", err)
	}
	if gotMethod != http.MethodDelete {
		t.Fatalf("DeleteRealm method = %s", gotMethod)
	}

	// Partial update omits untouched fields.
	got = nil
	srv2 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		decodeBody(t, r, &got)
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"id":"r1","slug":"solar","name":"Renamed"}`))
	}))
	defer srv2.Close()
	c2 := NewClient(srv2.URL)
	renamed := "Renamed"
	if _, err := c2.UpdateRealm(context.Background(), "solar", RealmUpdateRequest{Name: &renamed}); err != nil {
		t.Fatalf("partial UpdateRealm: %v", err)
	}
	if len(got) != 1 || got["name"] != "Renamed" {
		t.Fatalf("partial update body = %+v, want only name", got)
	}
}

func TestClientQueryRealmMembersAndActions(t *testing.T) {
	var seen []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		seen = append(seen, r.Method+" "+r.URL.Path)
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/stargate/realms/solar/members":
			q := r.URL.Query()
			if q.Get("offset") != "10" || q.Get("take") != "25" || q.Get("withStatus") != "true" ||
				q.Get("accountName") != "alice" || q.Get("labelId") != "l1" {
				t.Errorf("member query = %q", r.URL.RawQuery)
			}
			w.Header().Set("X-Total", "1")
			w.Write([]byte(`[{"realm_id":"r1","account_id":"acc-1","nick":"Alicia","role":50,"label_id":"l1","experience":320,"level":3,"joined_at":"2026-12-01T10:00:00Z","account":{"id":"acc-1","name":"alice","nick":"Alice"}}]`))
		case r.Method == http.MethodPatch && r.URL.Path == "/stargate/realms/solar/members/acc-1/role":
			raw, _ := io.ReadAll(r.Body)
			if strings.TrimSpace(string(raw)) != "0" {
				t.Errorf("role body = %q, want bare integer 0", raw)
			}
			w.Write([]byte(`{"realm_id":"r1","account_id":"acc-1","role":0}`))
		case r.Method == http.MethodPatch && r.URL.Path == "/stargate/realms/solar/members/acc-1/label":
			var body RealmMemberLabelRequest
			decodeBody(t, r, &body)
			if body.LabelID == nil || *body.LabelID != "l2" {
				t.Errorf("assign label body = %+v", body)
			}
			w.Write([]byte(`{"realm_id":"r1","account_id":"acc-1","role":50,"label_id":"l2","account":{"id":"acc-1","name":"alice","nick":"Alice"}}`))
		case r.Method == http.MethodDelete && r.URL.Path == "/stargate/realms/solar/members/acc-1":
			w.WriteHeader(http.StatusNoContent)
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	c := NewClient(srv.URL)
	page, err := c.QueryRealmMembers(context.Background(), "solar", RealmMemberQuery{
		Offset: 10, Take: 25, AccountName: " alice ", LabelID: "l1", WithStatus: true,
	})
	if err != nil {
		t.Fatalf("QueryRealmMembers: %v", err)
	}
	if page.Total != 1 || len(page.Members) != 1 {
		t.Fatalf("member page = %+v", page)
	}
	m := page.Members[0]
	if m.AccountID != "acc-1" || m.DisplayName() != "Alicia" || m.Role != 50 ||
		m.LabelID == nil || *m.LabelID != "l1" || m.Level != 3 || m.JoinedAt == nil || m.Account == nil || m.Account.Nick != "Alice" {
		t.Fatalf("member = %+v", m)
	}

	updated, err := c.UpdateRealmMemberRole(context.Background(), "solar", "acc-1", 0)
	if err != nil || updated.Role != 0 || updated.AccountID != "acc-1" {
		t.Fatalf("UpdateRealmMemberRole = %+v, err=%v", updated, err)
	}

	l2 := "l2"
	assigned, err := c.UpdateRealmMemberLabel(context.Background(), "solar", "acc-1", &l2)
	if err != nil || assigned.LabelID == nil || *assigned.LabelID != "l2" || assigned.Account == nil || assigned.Account.Nick != "Alice" {
		t.Fatalf("UpdateRealmMemberLabel = %+v, err=%v", assigned, err)
	}

	// Clearing a label sends an explicit null label_id.
	var clearRaw string
	srv2 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		clearRaw = strings.TrimSpace(string(raw))
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"realm_id":"r1","account_id":"acc-2","role":0}`))
	}))
	defer srv2.Close()
	c2 := NewClient(srv2.URL)
	if _, err := c2.UpdateRealmMemberLabel(context.Background(), "solar", "acc-2", nil); err != nil {
		t.Fatalf("clear label: %v", err)
	}
	if clearRaw != `{"label_id":null}` {
		t.Fatalf("clear label body = %q, want {\"label_id\":null}", clearRaw)
	}

	if err := c.RemoveRealmMember(context.Background(), "solar", "acc-1"); err != nil {
		t.Fatalf("RemoveRealmMember: %v", err)
	}
	want := []string{
		"GET /stargate/realms/solar/members",
		"PATCH /stargate/realms/solar/members/acc-1/role",
		"PATCH /stargate/realms/solar/members/acc-1/label",
		"DELETE /stargate/realms/solar/members/acc-1",
	}
	for _, w := range want {
		found := false
		for _, s := range seen {
			if s == w {
				found = true
			}
		}
		if !found {
			t.Errorf("missing request %q in %v", w, seen)
		}
	}
}

func TestClientRealmLabelsCRUD(t *testing.T) {
	var got map[string]any
	var methods []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		methods = append(methods, r.Method+" "+r.URL.Path)
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/stargate/realms/solar/labels":
			decodeBody(t, r, &got)
			w.Write([]byte(`{"id":"l1","name":"News","description":"Updates","color":"#ff8800","icon":"📰"}`))
		case r.Method == http.MethodPatch && r.URL.Path == "/stargate/realms/solar/labels/l1":
			got = nil
			decodeBody(t, r, &got)
			w.Write([]byte(`{"id":"l1","name":"Announcements","description":"","color":"","icon":""}`))
		case r.Method == http.MethodDelete && r.URL.Path == "/stargate/realms/solar/labels/l1":
			w.WriteHeader(http.StatusNoContent)
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	c := NewClient(srv.URL)
	desc := "Updates"
	col := "#ff8800"
	icon := "📰"
	created, err := c.CreateRealmLabel(context.Background(), "solar", RealmLabelRequest{
		Name: "News", Description: &desc, Color: &col, Icon: &icon,
	})
	if err != nil {
		t.Fatalf("CreateRealmLabel: %v", err)
	}
	if created.ID != "l1" || created.Name != "News" || created.Color != "#ff8800" || created.Icon != "📰" {
		t.Fatalf("created label = %+v", created)
	}
	for key, want := range map[string]any{"name": "News", "description": "Updates", "color": "#ff8800", "icon": "📰"} {
		if got[key] != want {
			t.Errorf("create body[%q] = %v, want %v", key, got[key], want)
		}
	}

	updated, err := c.UpdateRealmLabel(context.Background(), "solar", "l1", RealmLabelRequest{Name: "Announcements"})
	if err != nil {
		t.Fatalf("UpdateRealmLabel: %v", err)
	}
	if updated.Name != "Announcements" {
		t.Fatalf("updated label = %+v", updated)
	}
	if _, present := got["description"]; present {
		t.Errorf("update body unexpectedly carried description: %+v", got)
	}

	if err := c.DeleteRealmLabel(context.Background(), "solar", "l1"); err != nil {
		t.Fatalf("DeleteRealmLabel: %v", err)
	}
	if len(methods) != 3 {
		t.Fatalf("methods = %v", methods)
	}
}

func TestClientRealmBoostAndChatRooms(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/stargate/realms/solar/boosts":
			var body struct {
				Shares   int     `json:"shares"`
				Currency *string `json:"currency"`
			}
			decodeBody(t, r, &body)
			if body.Shares != 10 || body.Currency == nil || *body.Currency != "golds" {
				t.Errorf("boost body = %+v", body)
			}
			w.Write([]byte(`{"order_id":"o1","shares":10,"currency":"golds","amount":99.5}`))
		case r.Method == http.MethodGet && r.URL.Path == "/stargate/realms/solar/boosts/leaderboard":
			if r.URL.Query().Get("take") != "5" {
				t.Errorf("leaderboard query = %q", r.URL.RawQuery)
			}
			w.Write([]byte(`[{"account_id":"acc-1","account":{"id":"acc-1","name":"alice","nick":"Alice"},"amount_golds":99.5,"amount_points":0,"shares":10,"boosts":2,"last_boosted_at":"2026-12-30T08:00:00Z"}]`))
		case r.Method == http.MethodGet && r.URL.Path == "/messager/realms/solar/chat":
			w.Write([]byte(`[{"id":"room-1","name":"Solar Lounge","slug":"solar-lounge","type":1,"realm_id":"r1","is_public":true}]`))
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	c := NewClient(srv.URL)
	order, err := c.BoostRealm(context.Background(), "solar", 10, "golds")
	if err != nil {
		t.Fatalf("BoostRealm: %v", err)
	}
	if order.OrderID != "o1" || order.Shares != 10 || order.Currency != "golds" || order.Amount != 99.5 {
		t.Fatalf("boost order = %+v", order)
	}

	leaders, err := c.ListRealmBoostLeaderboard(context.Background(), "solar", 5)
	if err != nil {
		t.Fatalf("ListRealmBoostLeaderboard: %v", err)
	}
	if len(leaders) != 1 || leaders[0].AccountID != "acc-1" || leaders[0].Boosts != 2 ||
		leaders[0].AmountGolds != 99.5 || leaders[0].Account == nil || leaders[0].Account.Nick != "Alice" ||
		leaders[0].LastBoostedAt == nil {
		t.Fatalf("leaderboard = %+v", leaders)
	}

	rooms, err := c.ListRealmChatRooms(context.Background(), "solar")
	if err != nil {
		t.Fatalf("ListRealmChatRooms: %v", err)
	}
	if len(rooms) != 1 || rooms[0].ID != "room-1" || rooms[0].Name != "Solar Lounge" || !rooms[0].IsPublic {
		t.Fatalf("realm chat rooms = %+v", rooms)
	}
}

func TestClientRealmManageErrorPropagates(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusForbidden)
		w.Write([]byte(`{"code":"FORBIDDEN","message":"You do not have permission to update this realm.","status":403}`))
	}))
	defer srv.Close()

	c := NewClient(srv.URL)
	newName := "Nope"
	_, err := c.UpdateRealm(context.Background(), "solar", RealmUpdateRequest{Name: &newName})
	if err == nil {
		t.Fatal("UpdateRealm succeeded against a 403")
	}
	apiErr, ok := err.(*APIError)
	if !ok {
		t.Fatalf("error = %T %v, want *APIError", err, err)
	}
	if apiErr.Code != "FORBIDDEN" || apiErr.Status != http.StatusForbidden {
		t.Fatalf("APIError = %+v", apiErr)
	}
}
