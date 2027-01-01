package network

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestClientPublisherPostDetailActions(t *testing.T) {
	var calls, bodies []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls = append(calls, r.Method+" "+r.URL.Path+"?"+r.URL.RawQuery)
		raw, _ := io.ReadAll(r.Body)
		bodies = append(bodies, string(raw))
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/sphere/posts/p1/pin":
			w.Write([]byte(`{"id":"p1","pin_mode":1}`))
		case r.Method == http.MethodDelete && r.URL.Path == "/sphere/posts/p1/pin":
			w.Write([]byte(`{"id":"p1","pin_mode":null}`))
		case r.Method == http.MethodPost && r.URL.Path == "/sphere/posts/p1/publish":
			w.Write([]byte(`{"id":"p1","published_at":"2027-01-01T00:00:00Z"}`))
		case r.Method == http.MethodPost && r.URL.Path == "/sphere/posts/batch/visibility":
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodGet && r.URL.Path == "/sphere/posts/p1/analytics":
			w.Write([]byte(`{"kind":"post","resource_id":"p1","window_days":7,"events":[{"event":"view","total":12,"humans":10,"bots":2,"unique_visitors":7}]}`))
		case r.Method == http.MethodGet && r.URL.Path == "/sphere/posts/missing/analytics":
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusNotFound)
			w.Write([]byte(`{"code":"POST_NOT_FOUND","message":"Post not found."}`))
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	c := NewClient(srv.URL)
	c.SetToken("tok")
	ctx := context.Background()

	pinned, err := c.PinPost(ctx, "p1", PostPinModeRealm)
	if err != nil || pinned.ID != "p1" || pinned.PinMode == nil || *pinned.PinMode != PostPinModeRealm {
		t.Fatalf("PinPost = %+v, %v", pinned, err)
	}
	if calls[0] != "POST /sphere/posts/p1/pin?" || !strings.Contains(bodies[0], `"mode":1`) {
		t.Fatalf("PinPost sent %q %q", calls[0], bodies[0])
	}

	unpinned, err := c.UnpinPost(ctx, "p1")
	if err != nil || unpinned.ID != "p1" || unpinned.PinMode != nil {
		t.Fatalf("UnpinPost = %+v, %v", unpinned, err)
	}
	if calls[1] != "DELETE /sphere/posts/p1/pin?" {
		t.Fatalf("UnpinPost sent %q", calls[1])
	}

	if err := c.SetPostVisibility(ctx, "p1", PostVisibilityPrivate); err != nil {
		t.Fatalf("SetPostVisibility = %v", err)
	}
	if !strings.Contains(bodies[2], `"post_ids":["p1"]`) || !strings.Contains(bodies[2], `"visibility":3`) ||
		strings.Contains(bodies[2], "drafted_at") || strings.Contains(bodies[2], "published_at") {
		t.Fatalf("SetPostVisibility body = %q", bodies[2])
	}

	published, err := c.PublishPost(ctx, "p1")
	if err != nil || published.ID != "p1" || published.PublishedAt == nil {
		t.Fatalf("PublishPost = %+v, %v", published, err)
	}

	if err := c.UnpublishPost(ctx, "p1"); err != nil {
		t.Fatalf("UnpublishPost = %v", err)
	}
	if !strings.Contains(bodies[4], `"post_ids":["p1"]`) || !strings.Contains(bodies[4], `"drafted_at":"`) ||
		strings.Contains(bodies[4], "visibility") || strings.Contains(bodies[4], "published_at") {
		t.Fatalf("UnpublishPost body = %q", bodies[4])
	}

	summary, err := c.GetPostAnalytics(ctx, "p1", 7)
	if err != nil || summary.Kind != "post" || summary.ResourceID != "p1" || summary.WindowDays != 7 ||
		len(summary.Events) != 1 {
		t.Fatalf("GetPostAnalytics = %+v, %v", summary, err)
	}
	view := summary.Events[0]
	if view.Event != "view" || view.Total != 12 || view.Humans != 10 || view.Bots != 2 || view.UniqueVisitors != 7 {
		t.Fatalf("analytics event = %+v", view)
	}
	if calls[5] != "GET /sphere/posts/p1/analytics?days=7" {
		t.Fatalf("GetPostAnalytics sent %q", calls[5])
	}

	if _, err := c.GetPostAnalytics(ctx, "p1", 0); err != nil {
		t.Fatalf("GetPostAnalytics default window = %v", err)
	}
	if calls[6] != "GET /sphere/posts/p1/analytics?days=30" {
		t.Fatalf("GetPostAnalytics default window sent %q", calls[6])
	}

	_, err = c.GetPostAnalytics(ctx, "missing", 7)
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.Status != http.StatusNotFound {
		t.Fatalf("GetPostAnalytics missing = %v, want 404 APIError", err)
	}
}
