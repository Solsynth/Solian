package network

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestClientPunishmentsExtra(t *testing.T) {
	var (
		createdBody map[string]any
		updateBody  map[string]any
		deletedPath string
		createdHits int
	)
	expires := time.Date(2027, 1, 8, 12, 0, 0, 0, time.UTC)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer tok" {
			t.Errorf("%s %s auth = %q", r.Method, r.URL.Path, r.Header.Get("Authorization"))
		}
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/stargate/accounts/alice/punishments/overview":
			fmt.Fprint(w, `{"id":"p1","reason":"Spam","type":1,"account_id":"u1","blocked_permissions":["chat.send"],"expired_at":"2027-01-08T12:00:00Z","creator":{"id":"c1","name":"mod","nick":"Mod"},"created_at":"2026-12-31T00:00:00Z","updated_at":"2026-12-31T00:00:00Z"}`)
		case r.Method == http.MethodGet && r.URL.Path == "/stargate/accounts/clean/punishments/overview":
			fmt.Fprint(w, `{}`)
		case r.Method == http.MethodGet && r.URL.Path == "/stargate/accounts/ghost/punishments/overview":
			w.WriteHeader(http.StatusNotFound)
			fmt.Fprint(w, `{"code":"PADLOCK_ACCOUNT_NOT_FOUND","message":"Account not found."}`)
		case r.Method == http.MethodPost && r.URL.Path == "/stargate/admin/accounts/alice/punishments":
			if err := json.NewDecoder(r.Body).Decode(&createdBody); err != nil {
				t.Errorf("decode create body: %v", err)
			}
			fmt.Fprint(w, `{"id":"new1","reason":"Abuse","type":0,"blocked_permissions":["drive.*"],"account_id":"u1","created_at":"2027-01-01T00:00:00Z","updated_at":"2027-01-01T00:00:00Z"}`)
		case r.Method == http.MethodPost && r.URL.Path == "/stargate/admin/accounts/denied/punishments":
			w.WriteHeader(http.StatusForbidden)
			fmt.Fprint(w, `{"code":"PADLOCK_PERMISSION_DENIED","message":"Missing permission punishments.create."}`)
		case r.Method == http.MethodPatch && r.URL.Path == "/stargate/admin/accounts/alice/punishments/new1":
			if err := json.NewDecoder(r.Body).Decode(&updateBody); err != nil {
				t.Errorf("decode update body: %v", err)
			}
			fmt.Fprint(w, `{"id":"new1","reason":"Updated","type":3,"account_id":"u1","created_at":"2027-01-01T00:00:00Z","updated_at":"2027-01-02T00:00:00Z"}`)
		case r.Method == http.MethodDelete && r.URL.Path == "/stargate/admin/accounts/alice/punishments/new1":
			deletedPath = r.URL.Path
			fmt.Fprint(w, `{}`)
		case r.Method == http.MethodDelete && r.URL.Path == "/stargate/admin/accounts/alice/punishments/missing":
			w.WriteHeader(http.StatusNotFound)
			fmt.Fprint(w, `{"code":"PADLOCK_PUNISHMENT_NOT_FOUND","message":"Punishment not found."}`)
		case r.Method == http.MethodGet && r.URL.Path == "/stargate/admin/accounts/punishments/created":
			if r.URL.Query().Get("offset") != "20" || r.URL.Query().Get("take") != "10" {
				t.Errorf("created query = %q", r.URL.RawQuery)
			}
			createdHits++
			w.Header().Set("X-Total", "42")
			fmt.Fprint(w, `[{"id":"c1","reason":"By me","type":3,"account_id":"u1","account":{"id":"u1","name":"alice","nick":"Alice"},"created_at":"2026-12-30T00:00:00Z","updated_at":"2026-12-30T00:00:00Z"}]`)
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	c := NewClient(srv.URL)
	c.SetToken("tok")
	ctx := context.Background()

	ov, err := c.GetAccountPunishmentOverview(ctx, "alice")
	if err != nil || ov == nil || ov.ID != "p1" || ov.Type != PunishmentTypeBlockLogin ||
		ov.Reason != "Spam" || ov.ExpiredAt == nil || !ov.ExpiredAt.Equal(expires) ||
		len(ov.BlockedPermissions) != 1 || ov.Creator == nil || ov.Creator.DisplayName() != "Mod" {
		t.Fatalf("GetAccountPunishmentOverview = %+v, %v", ov, err)
	}
	if clean, err := c.GetAccountPunishmentOverview(ctx, "clean"); err != nil || clean != nil {
		t.Fatalf("empty overview = %+v, %v", clean, err)
	}
	if _, err := c.GetAccountPunishmentOverview(ctx, "ghost"); err == nil {
		t.Fatal("overview ghost: want 404 error")
	} else {
		var apiErr *APIError
		if !errors.As(err, &apiErr) || apiErr.Status != http.StatusNotFound {
			t.Fatalf("overview ghost error = %#v", err)
		}
	}

	credit := 12.5
	created, err := c.CreatePunishment(ctx, CreatePunishmentRequest{
		Username:              "alice",
		Reason:                "Abuse",
		Type:                  PunishmentTypePermissionModification,
		ExpiredAt:             &expires,
		BlockedPermissions:    []string{"drive.*"},
		SocialCreditReduction: &credit,
	})
	if err != nil || created.ID != "new1" || created.Type != PunishmentTypePermissionModification {
		t.Fatalf("CreatePunishment = %+v, %v", created, err)
	}
	if createdBody["reason"] != "Abuse" || createdBody["type"] != float64(PunishmentTypePermissionModification) ||
		createdBody["expired_at"] != "2027-01-08T12:00:00Z" ||
		createdBody["social_credit_reduction"] != 12.5 {
		t.Fatalf("create body = %#v", createdBody)
	}
	perms, ok := createdBody["blocked_permissions"].([]any)
	if !ok || len(perms) != 1 || perms[0] != "drive.*" {
		t.Fatalf("create blocked_permissions = %#v", createdBody["blocked_permissions"])
	}

	if _, err := c.CreatePunishment(ctx, CreatePunishmentRequest{Username: "denied", Reason: "x", Type: PunishmentTypeStrike}); err == nil {
		t.Fatal("denied create: want 403 error")
	} else {
		var apiErr *APIError
		if !errors.As(err, &apiErr) || apiErr.Status != http.StatusForbidden ||
			apiErr.Code != "PADLOCK_PERMISSION_DENIED" || apiErr.Message != "Missing permission punishments.create." {
			t.Fatalf("denied create error = %#v", err)
		}
	}

	reason := "Updated"
	ptype := PunishmentTypeStrike
	blocked := []string{"chat.send", "drive.*"}
	updated, err := c.UpdatePunishment(ctx, UpdatePunishmentRequest{
		Username:           "alice",
		PunishmentID:       "new1",
		Reason:             &reason,
		Type:               &ptype,
		BlockedPermissions: &blocked,
	})
	if err != nil || updated.ID != "new1" || updated.Reason != "Updated" || updated.Type != PunishmentTypeStrike {
		t.Fatalf("UpdatePunishment = %+v, %v", updated, err)
	}
	if updateBody["reason"] != "Updated" || updateBody["type"] != float64(PunishmentTypeStrike) {
		t.Fatalf("update body = %#v", updateBody)
	}
	if _, has := updateBody["expired_at"]; has {
		t.Fatalf("update body should omit unset expired_at: %#v", updateBody)
	}
	updatedPerms, ok := updateBody["blocked_permissions"].([]any)
	if !ok || len(updatedPerms) != 2 || updatedPerms[0] != "chat.send" || updatedPerms[1] != "drive.*" {
		t.Fatalf("update blocked_permissions = %#v", updateBody["blocked_permissions"])
	}

	if err := c.DeletePunishment(ctx, "alice", "new1"); err != nil {
		t.Fatalf("DeletePunishment: %v", err)
	}
	if deletedPath != "/stargate/admin/accounts/alice/punishments/new1" {
		t.Fatalf("deleted path = %q", deletedPath)
	}
	if err := c.DeletePunishment(ctx, "alice", "missing"); err == nil {
		t.Fatal("delete missing: want 404 error")
	} else {
		var apiErr *APIError
		if !errors.As(err, &apiErr) || apiErr.Status != http.StatusNotFound {
			t.Fatalf("delete missing error = %#v", err)
		}
	}

	createdList, total, err := c.ListCreatedPunishments(ctx, 20, 10)
	if err != nil || total != 42 || len(createdList) != 1 || createdHits != 1 ||
		createdList[0].ID != "c1" || createdList[0].Account == nil || createdList[0].Account.Name != "alice" {
		t.Fatalf("ListCreatedPunishments = %+v, total %d, hits %d, %v", createdList, total, createdHits, err)
	}
}
