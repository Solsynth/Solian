package network

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestClientListTimeline(t *testing.T) {
	var gotPath, gotQuery string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotQuery = r.URL.RawQuery
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{
			"items": [
				{"id": "e1", "type": "posts.new", "resource_identifier": "p1", "data": {"id": "p1"}, "created_at": "2026-12-31T10:00:00Z"},
				{"id": "e2", "type": "service.event", "resource_identifier": "e2", "data": {"event_type": "realm.joined"}, "created_at": "2026-12-31T09:00:00Z"}
			],
			"next_cursor": "2026-12-31T09:00:00Z",
			"mode": "personalized"
		}`))
	}))
	defer srv.Close()

	aggressive := false
	page, err := NewClient(srv.URL).ListTimeline(context.Background(), TimelineQuery{
		Cursor:        "2026-12-31T11:00:00Z",
		Take:          10,
		Mode:          TimelineTop,
		Filter:        "friends",
		ExcludeEvents: []string{"work.reviewed", " ", "presence.friend"},
		Aggressive:    &aggressive,
	})
	if err != nil {
		t.Fatalf("ListTimeline: %v", err)
	}
	if gotPath != "/sphere/timeline" {
		t.Errorf("path = %q, want /sphere/timeline", gotPath)
	}
	for _, want := range []string{
		"cursor=2026-12-31T11%3A00%3A00Z",
		"take=10",
		"mode=top",
		"filter=friends",
		"exclude_events=work.reviewed%2Cpresence.friend",
		"aggressive=false",
	} {
		if !strings.Contains(gotQuery, want) {
			t.Errorf("query %q lacks %q", gotQuery, want)
		}
	}
	if page.NextCursor != "2026-12-31T09:00:00Z" || page.Mode != "personalized" || len(page.Items) != 2 {
		t.Fatalf("page = %+v", page)
	}
	if page.Items[0].ID != "e1" || page.Items[0].Type != "posts.new" || page.Items[0].ResourceIdentifier != "p1" {
		t.Errorf("event = %+v", page.Items[0])
	}
	var post struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(page.Items[0].Data, &post); err != nil || post.ID != "p1" {
		t.Errorf("post data = %s, err=%v", page.Items[0].Data, err)
	}
}

func TestClientListTimelineDefaults(t *testing.T) {
	var gotQuery string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotQuery = r.URL.RawQuery
		w.Write([]byte(`{"items": [], "next_cursor": null, "mode": "personalized"}`))
	}))
	defer srv.Close()
	if _, err := NewClient(srv.URL).ListTimeline(context.Background(), TimelineQuery{}); err != nil {
		t.Fatalf("ListTimeline: %v", err)
	}
	for _, want := range []string{"take=20", "mode=personalized"} {
		if !strings.Contains(gotQuery, want) {
			t.Errorf("query %q lacks %q", gotQuery, want)
		}
	}
}

func TestAccountStatusAcceptsStringAndNumericEnums(t *testing.T) {
	var stringForm AccountStatus
	if err := json.Unmarshal([]byte(`{"id":"s1","type":"DoNotDisturb","attitude":"Negative","label":"Focus","is_online":true}`), &stringForm); err != nil {
		t.Fatalf("string form: %v", err)
	}
	if stringForm.Type != 2 || stringForm.Attitude != 2 || stringForm.Label != "Focus" || !stringForm.IsOnline {
		t.Errorf("string form = %+v", stringForm)
	}
	var numeric AccountStatus
	if err := json.Unmarshal([]byte(`{"id":"s2","type":1,"attitude":1}`), &numeric); err != nil {
		t.Fatalf("numeric form: %v", err)
	}
	if numeric.Type != 1 || numeric.Attitude != 1 {
		t.Errorf("numeric form = %+v", numeric)
	}
}
