package network

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestClientAccountFactorsEndpoints(t *testing.T) {
	var bodies []string
	var methods []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		bodies = append(bodies, string(raw))
		methods = append(methods, r.Method+" "+r.URL.Path)
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/stargate/factors" && r.Method == http.MethodGet:
			fmt.Fprint(w, `[{"id":"f1","type":0,"trustworthy":1,"enabled_at":"2026-12-01T00:00:00Z","account_id":"u1","created_at":"2026-12-01T00:00:00Z","updated_at":"2026-12-01T00:00:00Z"}]`)
		case r.URL.Path == "/stargate/factors" && r.Method == http.MethodPost:
			fmt.Fprint(w, `{"id":"f5","type":5,"trustworthy":0,"enabled_at":"2026-12-02T00:00:00Z","account_id":"u1","created_response":{"recovery_code":"abc123"},"created_at":"2026-12-02T00:00:00Z","updated_at":"2026-12-02T00:00:00Z"}`)
		case r.URL.Path == "/stargate/factors/f3/enable" && r.Method == http.MethodPost:
			fmt.Fprint(w, `{"id":"f3","type":3,"enabled_at":"2026-12-03T00:00:00Z","account_id":"u1","created_at":"2026-12-03T00:00:00Z","updated_at":"2026-12-03T00:00:00Z"}`)
		case r.URL.Path == "/stargate/factors/f3/disable" && r.Method == http.MethodPost:
			fmt.Fprint(w, `{"id":"f3","type":3,"account_id":"u1","created_at":"2026-12-03T00:00:00Z","updated_at":"2026-12-03T00:00:00Z"}`)
		case r.URL.Path == "/stargate/factors/f3" && r.Method == http.MethodDelete:
			w.WriteHeader(http.StatusNoContent)
		case r.URL.Path == "/stargate/factors/password" && r.Method == http.MethodPost:
			w.WriteHeader(http.StatusOK)
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	c := NewClient(srv.URL)
	c.SetToken("tok")
	ctx := context.Background()

	factors, err := c.ListAccountFactors(ctx)
	if err != nil || len(factors) != 1 || factors[0].ID != "f1" || !factors[0].IsEnabled() || factors[0].Trustworthy != 1 {
		t.Fatalf("ListAccountFactors = %+v, %v", factors, err)
	}
	secret := "hunter2"
	created, err := c.CreateAccountFactor(ctx, AuthFactorTypeRecovery, &secret)
	if err != nil || created.ID != "f5" || created.SecretText() != "abc123" || created.ProvisioningURI() != "" {
		t.Fatalf("CreateAccountFactor = %+v, %v", created, err)
	}
	if body := bodies[1]; !strings.Contains(body, `"type":5`) || !strings.Contains(body, `"secret":"hunter2"`) {
		t.Fatalf("create factor body = %q", body)
	}
	// Without a secret the request carries only the type.
	if _, err := c.CreateAccountFactor(ctx, AuthFactorTypeEmail, nil); err != nil {
		t.Fatalf("CreateAccountFactor(email): %v", err)
	}
	enabled, err := c.EnableAccountFactor(ctx, "f3", "123456")
	if err != nil || !enabled.IsEnabled() {
		t.Fatalf("EnableAccountFactor = %+v, %v", enabled, err)
	}
	if last := bodies[len(bodies)-1]; last != `"123456"` {
		t.Fatalf("enable body = %q, want bare JSON string", last)
	}
	// An empty code sends no body at all.
	if _, err := c.EnableAccountFactor(ctx, "f3", ""); err != nil {
		t.Fatalf("EnableAccountFactor(empty): %v", err)
	}
	if last := bodies[len(bodies)-1]; last != "" {
		t.Fatalf("enable empty body = %q, want empty", last)
	}
	disabled, err := c.DisableAccountFactor(ctx, "f3")
	if err != nil || disabled.IsEnabled() {
		t.Fatalf("DisableAccountFactor = %+v, %v", disabled, err)
	}
	if err := c.DeleteAccountFactor(ctx, "f3"); err != nil {
		t.Fatalf("DeleteAccountFactor: %v", err)
	}
	if err := c.ChangeAccountPassword(ctx, "old", "new"); err != nil {
		t.Fatalf("ChangeAccountPassword: %v", err)
	}
	if !strings.Contains(bodies[len(bodies)-1], `"current_password":"old"`) || !strings.Contains(bodies[len(bodies)-1], `"new_password":"new"`) {
		t.Fatalf("change password body = %q", bodies[len(bodies)-1])
	}
	_ = methods
}

func TestClientSessionsAndDevicesEndpoints(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/stargate/sessions" && r.Method == http.MethodGet:
			if r.URL.Query().Get("type") != "" {
				if r.URL.Query().Get("offset") != "20" || r.URL.Query().Get("take") != "10" || r.URL.Query().Get("type") != "2" {
					t.Errorf("sessions query = %q", r.URL.RawQuery)
				}
			} else if r.URL.Query().Get("offset") != "0" || r.URL.Query().Get("take") != "20" {
				t.Errorf("sessions unfiltered query = %q", r.URL.RawQuery)
			}
			w.Header().Set("X-Total", "31")
			fmt.Fprint(w, `[{"id":"s1","label":"Mac","last_granted_at":"2026-12-30T00:00:00Z","ip_address":"203.0.113.9","location":{"city":"Shanghai","country":"China"},"type":2,"account_id":"u1","created_at":"2026-12-30T00:00:00Z","updated_at":"2026-12-30T00:00:00Z","is_current":true,"children_count":2,"category":"device","trusted":true,"is_online":true}]`)
		case r.URL.Path == "/stargate/sessions/s1/children" && r.Method == http.MethodGet:
			if r.URL.Query().Get("offset") != "0" || r.URL.Query().Get("take") != "20" {
				t.Errorf("children query = %q", r.URL.RawQuery)
			}
			w.Header().Set("X-Total", "1")
			fmt.Fprint(w, `[{"id":"c1","type":1,"account_id":"u1","created_at":"2026-12-30T00:00:00Z","updated_at":"2026-12-30T00:00:00Z"}]`)
		case r.URL.Path == "/stargate/sessions/s1" && r.Method == http.MethodDelete:
			w.WriteHeader(http.StatusNoContent)
		case r.URL.Path == "/stargate/devices" && r.Method == http.MethodGet:
			if r.URL.Query().Get("offset") != "0" || r.URL.Query().Get("take") != "20" {
				t.Errorf("devices query = %q", r.URL.RawQuery)
			}
			w.Header().Set("X-Total", "1")
			fmt.Fprint(w, `[{"id":"d-row","platform":4,"device_name":"MacBook","device_label":"Work Mac","device_id":"dev-1","account_id":"u1","is_online":true,"sessions":[{"id":"s1","type":0,"account_id":"u1","is_current":true,"created_at":"2026-12-30T00:00:00Z","updated_at":"2026-12-30T00:00:00Z"}]}]`)
		case r.URL.Path == "/stargate/devices/dev-1/label" && r.Method == http.MethodPatch:
			raw, _ := io.ReadAll(r.Body)
			if strings.TrimSpace(string(raw)) != `"Renamed"` {
				t.Errorf("device label body = %q, want bare JSON string", string(raw))
			}
			w.WriteHeader(http.StatusNoContent)
		case r.URL.Path == "/stargate/devices/dev-1" && r.Method == http.MethodDelete:
			w.WriteHeader(http.StatusNoContent)
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	c := NewClient(srv.URL)
	c.SetToken("tok")
	ctx := context.Background()

	typ := SessionTypeOidc
	sessions, total, err := c.ListAuthSessions(ctx, 20, 10, &typ)
	if err != nil || total != 31 || len(sessions) != 1 {
		t.Fatalf("ListAuthSessions = %+v, total %d, %v", sessions, total, err)
	}
	s := sessions[0]
	if s.ID != "s1" || !s.IsCurrent || s.Location == nil || s.Location.City != "Shanghai" ||
		s.ChildrenCount == nil || *s.ChildrenCount != 2 || !s.Trusted || !s.IsOnline {
		t.Fatalf("session = %+v", s)
	}
	// No type filter omits the query parameter.
	if _, _, err := c.ListAuthSessions(ctx, 0, 0, nil); err != nil {
		t.Fatalf("ListAuthSessions(nil type): %v", err)
	}
	children, childTotal, err := c.ListAuthSessionChildren(ctx, "s1", 0, 20)
	if err != nil || childTotal != 1 || len(children) != 1 || children[0].ID != "c1" {
		t.Fatalf("ListAuthSessionChildren = %+v, total %d, %v", children, childTotal, err)
	}
	if err := c.RevokeAuthSession(ctx, "s1"); err != nil {
		t.Fatalf("RevokeAuthSession: %v", err)
	}
	devices, devTotal, err := c.ListAuthDevices(ctx, 0, 20)
	if err != nil || devTotal != 1 || len(devices) != 1 {
		t.Fatalf("ListAuthDevices = %+v, total %d, %v", devices, devTotal, err)
	}
	dev := devices[0]
	if dev.DeviceID != "dev-1" || dev.DisplayName() != "Work Mac" || !dev.IsCurrent() || dev.Platform != 4 || len(dev.Sessions) != 1 {
		t.Fatalf("device = %+v", dev)
	}
	if err := c.UpdateAuthDeviceLabel(ctx, "dev-1", "Renamed"); err != nil {
		t.Fatalf("UpdateAuthDeviceLabel: %v", err)
	}
	if err := c.RevokeAuthDevice(ctx, "dev-1"); err != nil {
		t.Fatalf("RevokeAuthDevice: %v", err)
	}
}

func TestClientContactsConnectionsAndPreferences(t *testing.T) {
	var bodies []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		bodies = append(bodies, string(raw))
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/stargate/contacts" && r.Method == http.MethodGet:
			fmt.Fprint(w, `[{"id":"c1","type":0,"verified_at":"2026-12-01T00:00:00Z","is_primary":true,"is_public":false,"content":"a@b.c","account_id":"u1","created_at":"2026-12-01T00:00:00Z","updated_at":"2026-12-01T00:00:00Z"}]`)
		case r.URL.Path == "/stargate/contacts" && r.Method == http.MethodPost:
			fmt.Fprint(w, `{"id":"c2","type":1,"is_primary":false,"is_public":false,"content":"+1555","account_id":"u1","created_at":"2026-12-02T00:00:00Z","updated_at":"2026-12-02T00:00:00Z"}`)
		case r.URL.Path == "/stargate/contacts/c2/verify" && r.Method == http.MethodPost:
			fmt.Fprint(w, `{"id":"c2","type":0,"content":"a@b.c","account_id":"u1","created_at":"2026-12-02T00:00:00Z","updated_at":"2026-12-02T00:00:00Z"}`)
		case r.URL.Path == "/stargate/contacts/c3/primary" && r.Method == http.MethodPost:
			fmt.Fprint(w, `{"id":"c3","type":0,"is_primary":true,"content":"b@b.c","account_id":"u1","created_at":"2026-12-02T00:00:00Z","updated_at":"2026-12-02T00:00:00Z"}`)
		case r.URL.Path == "/stargate/contacts/c3/public":
			fmt.Fprint(w, `{"id":"c3","type":0,"is_public":true,"content":"b@b.c","account_id":"u1","created_at":"2026-12-02T00:00:00Z","updated_at":"2026-12-02T00:00:00Z"}`)
		case r.URL.Path == "/stargate/contacts/c2" && r.Method == http.MethodDelete:
			w.WriteHeader(http.StatusNoContent)
		case r.URL.Path == "/stargate/connections" && r.Method == http.MethodGet:
			fmt.Fprint(w, `[{"id":"k1","provider":"github","provided_identifier":"alice","meta":{"email":"a@b.c"},"last_used_at":"2026-12-01T00:00:00Z","is_public":true,"account_id":"u1","created_at":"2026-12-01T00:00:00Z","updated_at":"2026-12-01T00:00:00Z"}]`)
		case r.URL.Path == "/stargate/connections/k1/visibility" && r.Method == http.MethodPost:
			fmt.Fprint(w, `{"id":"k1","provider":"github","provided_identifier":"alice","is_public":false,"account_id":"u1","created_at":"2026-12-01T00:00:00Z","updated_at":"2026-12-01T00:00:00Z"}`)
		case r.URL.Path == "/stargate/connections/k1" && r.Method == http.MethodDelete:
			w.WriteHeader(http.StatusOK)
		case r.URL.Path == "/stargate/security/preferences" && r.Method == http.MethodGet:
			fmt.Fprint(w, `{"mode":"lockdown"}`)
		case r.URL.Path == "/stargate/security/preferences" && r.Method == http.MethodPatch:
			fmt.Fprint(w, `{"mode":"default"}`)
		case r.URL.Path == "/stargate/factors/other/enable" && r.Method == http.MethodPost:
			w.WriteHeader(http.StatusForbidden)
			fmt.Fprint(w, `{"code":"AUTH_SUDO_REQUIRED","message":"This action requires re-authentication."}`)
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	c := NewClient(srv.URL)
	c.SetToken("tok")
	ctx := context.Background()

	contacts, err := c.ListContactMethods(ctx)
	if err != nil || len(contacts) != 1 || contacts[0].Content != "a@b.c" || contacts[0].VerifiedAt == nil || !contacts[0].IsPrimary {
		t.Fatalf("ListContactMethods = %+v, %v", contacts, err)
	}
	created, err := c.CreateContactMethod(ctx, ContactTypePhone, "+1555")
	if err != nil || created.ID != "c2" || created.Type != ContactTypePhone || contacts[0].IsPublic {
		t.Fatalf("CreateContactMethod = %+v, %v", created, err)
	}
	if body := bodies[1]; !strings.Contains(body, `"type":1`) || !strings.Contains(body, `"+1555"`) {
		t.Fatalf("create contact body = %q", body)
	}
	if verified, err := c.VerifyContactMethod(ctx, "c2"); err != nil || verified.ID != "c2" {
		t.Fatalf("VerifyContactMethod = %+v, %v", verified, err)
	}
	if primary, err := c.SetPrimaryContactMethod(ctx, "c3"); err != nil || !primary.IsPrimary {
		t.Fatalf("SetPrimaryContactMethod = %+v, %v", primary, err)
	}
	if pub, err := c.SetContactMethodPublic(ctx, "c3", true); err != nil || !pub.IsPublic {
		t.Fatalf("SetContactMethodPublic(true) = %+v, %v", pub, err)
	}
	if _, err := c.SetContactMethodPublic(ctx, "c3", false); err != nil {
		t.Fatalf("SetContactMethodPublic(false): %v", err)
	}
	if err := c.DeleteContactMethod(ctx, "c2"); err != nil {
		t.Fatalf("DeleteContactMethod: %v", err)
	}

	conns, err := c.ListAccountConnections(ctx)
	if err != nil || len(conns) != 1 || conns[0].Provider != "github" || !conns[0].IsPublic ||
		conns[0].Meta["email"] != "a@b.c" || conns[0].LastUsedAt == nil {
		t.Fatalf("ListAccountConnections = %+v, %v", conns, err)
	}
	updated, err := c.SetAccountConnectionVisibility(ctx, "k1", false)
	if err != nil || updated.IsPublic {
		t.Fatalf("SetAccountConnectionVisibility = %+v, %v", updated, err)
	}
	if body := bodies[len(bodies)-1]; !strings.Contains(body, `"is_public":false`) {
		t.Fatalf("visibility body = %q", body)
	}
	if err := c.RemoveAccountConnection(ctx, "k1"); err != nil {
		t.Fatalf("RemoveAccountConnection: %v", err)
	}

	prefs, err := c.GetSecurityPreferences(ctx)
	if err != nil || prefs.Mode != SecurityModeLockdown {
		t.Fatalf("GetSecurityPreferences = %+v, %v", prefs, err)
	}
	updatedPrefs, err := c.UpdateSecurityPreferences(ctx, SecurityModeDefault)
	if err != nil || updatedPrefs.Mode != SecurityModeDefault {
		t.Fatalf("UpdateSecurityPreferences = %+v, %v", updatedPrefs, err)
	}
	if !strings.Contains(bodies[len(bodies)-1], `"mode":"default"`) {
		t.Fatalf("preferences body = %q", bodies[len(bodies)-1])
	}

	// Sudo-gated answers surface the server's APIError code.
	_, err = c.EnableAccountFactor(ctx, "other", "")
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.Code != "AUTH_SUDO_REQUIRED" || apiErr.Status != http.StatusForbidden {
		t.Fatalf("sudo required err = %#v", err)
	}
}

func TestClientAuthorizedAppsAndAPIKeysEndpoints(t *testing.T) {
	var bodies []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		bodies = append(bodies, string(raw))
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/stargate/authorized-apps" && r.Method == http.MethodGet:
			if r.URL.Query().Get("offset") != "20" || r.URL.Query().Get("take") != "20" {
				t.Errorf("authorized apps query = %q", r.URL.RawQuery)
			}
			w.Header().Set("X-Total", "21")
			fmt.Fprint(w, `[{"id":"aa1","app_id":"app-1","type":0,"app_slug":"notes","app_name":"Notes","app_description":"Take notes","scopes":["profile.read","posts.write"],"last_authorized_at":"2026-12-01T00:00:00Z","last_used_at":"2026-12-20T00:00:00Z"}]`)
		case r.URL.Path == "/stargate/authorized-apps/aa1" && r.Method == http.MethodDelete:
			w.WriteHeader(http.StatusNoContent)
		case r.URL.Path == "/stargate/api-keys" && r.Method == http.MethodGet:
			fmt.Fprint(w, `[{"id":"k1","label":"CI","app_id":"app-9","created_at":"2026-12-01T00:00:00Z","expired_at":"2027-06-01T00:00:00Z"}]`)
		case r.URL.Path == "/stargate/api-keys" && r.Method == http.MethodPost:
			fmt.Fprint(w, `{"id":"k2","label":"Backup","token":"solar_secret","created_at":"2026-12-02T00:00:00Z"}`)
		case r.URL.Path == "/stargate/api-keys/k2/rotate" && r.Method == http.MethodPost:
			fmt.Fprint(w, `{"token":"solar_rotated"}`)
		case r.URL.Path == "/stargate/api-keys/k2" && r.Method == http.MethodDelete:
			w.WriteHeader(http.StatusOK)
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	c := NewClient(srv.URL)
	c.SetToken("tok")
	ctx := context.Background()

	apps, total, err := c.ListAuthorizedApps(ctx, 20, 20)
	if err != nil || total != 21 || len(apps) != 1 {
		t.Fatalf("ListAuthorizedApps = %+v, total %d, %v", apps, total, err)
	}
	app := apps[0]
	if app.ID != "aa1" || app.AppName == nil || *app.AppName != "Notes" || app.Type != AuthorizedAppTypeOidc ||
		len(app.Scopes) != 2 || app.LastUsedAt == nil || app.LastAuthorizedAt == nil {
		t.Fatalf("authorized app = %+v", app)
	}
	if err := c.RevokeAuthorizedApp(ctx, "aa1"); err != nil {
		t.Fatalf("RevokeAuthorizedApp: %v", err)
	}

	keys, err := c.ListAPIKeys(ctx)
	if err != nil || len(keys) != 1 || keys[0].ID != "k1" || keys[0].Label != "CI" ||
		keys[0].AppID == nil || *keys[0].AppID != "app-9" || keys[0].ExpiredAt == nil {
		t.Fatalf("ListAPIKeys = %+v, %v", keys, err)
	}
	expires := time.Date(2027, 1, 15, 0, 0, 0, 0, time.UTC)
	created, err := c.CreateAPIKey(ctx, "Backup", &expires)
	if err != nil || created.ID != "k2" || created.Token != "solar_secret" {
		t.Fatalf("CreateAPIKey = %+v, %v", created, err)
	}
	if body := bodies[len(bodies)-1]; !strings.Contains(body, `"label":"Backup"`) || !strings.Contains(body, `"expired_at":"2027-01-15T00:00:00Z"`) {
		t.Fatalf("create key body = %q", body)
	}
	rotated, err := c.RotateAPIKey(ctx, "k2")
	if err != nil || rotated != "solar_rotated" {
		t.Fatalf("RotateAPIKey = %q, %v", rotated, err)
	}
	if err := c.RevokeAPIKey(ctx, "k2"); err != nil {
		t.Fatalf("RevokeAPIKey: %v", err)
	}

}
