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

func TestClientNotificationPreferencesAndSubscriptions(t *testing.T) {
	var bodies []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		bodies = append(bodies, string(raw))
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/metoer/notifications/preferences" && r.Method == http.MethodGet:
			fmt.Fprint(w, `[{"id":"p1","account_id":"u1","topic":"post.replies","preference":1,"created_at":"2027-01-01T00:00:00Z","updated_at":"2027-01-01T00:00:00Z"}]`)
		case r.URL.Path == "/metoer/notifications/preferences/post.replies" && r.Method == http.MethodPut:
			fmt.Fprint(w, `{"id":"p1","account_id":"u1","topic":"post.replies","preference":2}`)
		case r.URL.Path == "/metoer/notifications/preferences/post.replies" && r.Method == http.MethodDelete:
			w.WriteHeader(http.StatusNoContent)
		case r.URL.Path == "/metoer/notifications/topics" && r.Method == http.MethodPost:
			w.WriteHeader(http.StatusOK)
		case r.URL.Path == "/metoer/notifications/subscription" && r.Method == http.MethodGet:
			fmt.Fprint(w, `[{"id":"s1","account_id":"u1","device_id":"dev1","device_token":"tok","device_name":"My Mac","provider":0,"is_activated":true,"created_at":"2027-01-01T00:00:00Z","updated_at":"2027-01-01T00:00:00Z"}]`)
		case r.URL.Path == "/metoer/notifications/subscription" && r.Method == http.MethodPut:
			w.WriteHeader(http.StatusNoContent)
		case r.URL.Path == "/metoer/notifications/subscription/s1" && r.Method == http.MethodDelete:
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
	prefs, err := c.ListNotificationPreferences(ctx)
	if err != nil || len(prefs) != 1 || prefs[0].Topic != "post.replies" || prefs[0].Preference != 1 {
		t.Fatalf("ListNotificationPreferences = %+v, %v", prefs, err)
	}
	if err := c.SetNotificationPreference(ctx, "post.replies", 2); err != nil || !strings.Contains(bodies[1], `"preference":2`) {
		t.Fatalf("SetNotificationPreference = %v, body %q", err, bodies[1])
	}
	if err := c.DeleteNotificationPreference(ctx, "post.replies"); err != nil {
		t.Fatal(err)
	}
	if err := c.AddNotificationTopic(ctx, "custom.test", "My test"); err != nil || !strings.Contains(bodies[3], `"topic":"custom.test"`) || !strings.Contains(bodies[3], `"description":"My test"`) {
		t.Fatalf("AddNotificationTopic = %v, body %q", err, bodies[3])
	}
	subs, err := c.ListPushSubscriptions(ctx)
	if err != nil || len(subs) != 1 || subs[0].Provider != 0 || !subs[0].IsActivated || subs[0].DeviceName == nil || *subs[0].DeviceName != "My Mac" {
		t.Fatalf("ListPushSubscriptions = %+v, %v", subs, err)
	}
	if err := c.DeletePushSubscription(ctx, "s1"); err != nil {
		t.Fatal(err)
	}
	if err := c.PutPushSubscription(ctx, 0, "apns-token", "iPhone", solianPushAppIDForTest); err != nil {
		t.Fatal(err)
	}
	last := bodies[len(bodies)-1]
	if !strings.Contains(last, `"provider":0`) || !strings.Contains(last, `"device_token":"apns-token"`) ||
		!strings.Contains(last, `"app_id":"dev.solsynth.solian"`) || !strings.Contains(last, `"device_name":"iPhone"`) {
		t.Fatalf("PutPushSubscription body = %q", last)
	}
}

const solianPushAppIDForTest = "dev.solsynth.solian"
