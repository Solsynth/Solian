package network

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestListPostsAdvancedFilters(t *testing.T) {
	var gotRaw string
	var gotRepliesPresent bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/sphere/posts" {
			http.NotFound(w, r)
			return
		}
		gotRaw = r.URL.RawQuery
		_, gotRepliesPresent = r.URL.Query()["replies"]
		w.Write([]byte(`[]`))
	}))
	defer srv.Close()

	c := NewClient(srv.URL)
	ctx := context.Background()

	postType := 1
	start := int64(1700000000)
	end := int64(1700086400)
	_, err := c.ListPosts(ctx, Query{
		QueryString:  "solar",
		Order:        OrderPopular,
		OrderAsc:     true,
		SearchEngine: "semantic",
		Type:         &postType,
		Replies:      RepliesOnly,
		OnlyMedia:    true,
		PeriodStart:  &start,
		PeriodEnd:    &end,
	})
	if err != nil {
		t.Fatalf("ListPosts: %v", err)
	}
	q, err := http.NewRequest("GET", "http://x/?"+gotRaw, nil)
	if err != nil {
		t.Fatal(err)
	}
	v := q.URL.Query()
	for k, want := range map[string]string{
		"query":        "solar",
		"order":        "popularity",
		"orderDesc":    "false",
		"searchEngine": "semantic",
		"type":         "1",
		"replies":      "true",
		"media":        "true",
		"periodStart":  "1700000000",
		"periodEnd":    "1700086400",
	} {
		if got := v.Get(k); got != want {
			t.Errorf("param %s = %q, want %q (raw=%s)", k, got, want, gotRaw)
		}
	}

	// RepliesAny omits the replies query parameter.
	if _, err := c.ListPosts(ctx, Query{Replies: RepliesAny}); err != nil {
		t.Fatalf("ListPosts RepliesAny: %v", err)
	}
	if gotRepliesPresent {
		t.Errorf("RepliesAny should omit replies param, got %q", gotRaw)
	}
}

func TestSearchPublishersAndFediverseActors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/sphere/publishers/search":
			if got := r.URL.Query().Get("query"); got != "solar" {
				http.Error(w, "bad query: "+got, http.StatusBadRequest)
				return
			}
			w.Write([]byte(`[{"id":"pub-1","name":"solar","nick":"Solar Team","bio":"Official","type":1}]`))
		case "/sphere/fediverse/actors/search":
			if got := r.URL.Query().Get("query"); got != "alice" || r.URL.Query().Get("limit") != "20" {
				http.Error(w, "bad query: "+r.URL.RawQuery, http.StatusBadRequest)
				return
			}
			w.Write([]byte(`[{"id":"actor-1","name":"alice","nick":"Alice","bio":"<p>Remote</p>","type":2,"activitypub":{"username":"alice","instance_domain":"mastodon.social","full_handle":"@alice@mastodon.social"}}]`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	c := NewClient(srv.URL)
	ctx := context.Background()

	pubs, err := c.SearchPublishers(ctx, " solar ")
	if err != nil {
		t.Fatalf("SearchPublishers: %v", err)
	}
	if len(pubs) != 1 || pubs[0].Name != "solar" || !pubs[0].IsOrganization() {
		t.Fatalf("SearchPublishers = %+v", pubs)
	}

	actors, err := c.SearchFediverseActors(ctx, "alice", 0)
	if err != nil {
		t.Fatalf("SearchFediverseActors: %v", err)
	}
	if len(actors) != 1 || !actors[0].IsFediverse() || actors[0].Domain() != "mastodon.social" {
		t.Fatalf("SearchFediverseActors = %+v", actors)
	}

	// Empty query short-circuits without hitting the server.
	if empty, err := c.SearchPublishers(ctx, "  "); err != nil || len(empty) != 0 {
		t.Fatalf("empty SearchPublishers = %+v, %v", empty, err)
	}
	if empty, err := c.SearchFediverseActors(ctx, "", 10); err != nil || len(empty) != 0 {
		t.Fatalf("empty SearchFediverseActors = %+v, %v", empty, err)
	}
}
