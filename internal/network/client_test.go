package network

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const samplePostsJSON = `[
  {
    "id": "11111111-1111-1111-1111-111111111111",
    "title": "First light",
    "content": "Hello **Solian**",
    "type": 0,
    "published_at": "2026-12-31T10:51:01Z",
    "edited_at": "2026-12-31T10:55:00Z",
    "created_at": "2026-12-31T10:50:00Z",
    "publisher": {
      "id": "pub-1",
      "name": "iCat",
      "nick": "小猫",
      "picture": {"id": "pic-1", "name": "avatar.jpg", "url": null},
      "account": {"id": "acc-1", "name": "icat", "profile": {"last_seen_at": "2026-12-31T10:50:00Z"}},
      "activitypub": {"full_handle": "iCat@solian.app"}
    },
    "attachments": [
      {"id": "att-1", "name": "demo.mp4", "mime_type": "video/mp4", "url": null, "width": 1920, "height": 1080}
    ],
    "reactions_count": {"party": 6, "clap": 2},
    "replies_count": 2,
    "boost_count": 1,
    "upvotes": 6,
    "downvotes": 0,
    "views_total": 154,
    "tags": [{"slug": "go", "name": "Go"}],
    "categories": [{"slug": "programming", "name": "Programming"}]
  },
  {
    "id": "22222222-2222-2222-2222-222222222222",
    "title": null,
    "content": "No title here",
    "created_at": "2026-12-30T09:00:00Z",
    "publisher": {"id": "pub-2", "name": "afingpo", "nick": ""},
    "attachments": [],
    "reactions_count": {},
    "replies_count": 0,
    "views_total": 31
  }
]`

func TestClientListPosts(t *testing.T) {
	var gotPath, gotQuery string
	var gotAccept, gotUserAgent string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotQuery = r.URL.RawQuery
		gotAccept = r.Header.Get("Accept")
		gotUserAgent = r.Header.Get("User-Agent")
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("X-Total", "31143")
		w.Write([]byte(samplePostsJSON))
	}))
	defer srv.Close()

	c := NewClient(srv.URL + "/")
	if c.Server != srv.URL {
		t.Errorf("server = %q, want trailing slash trimmed", c.Server)
	}
	page, err := c.ListPosts(context.Background(), Query{Order: OrderPopular, Offset: 20, Take: 10})
	if err != nil {
		t.Fatalf("ListPosts: %v", err)
	}
	if gotPath != "/sphere/posts" {
		t.Errorf("path = %q, want /sphere/posts", gotPath)
	}
	for _, want := range []string{"offset=20", "take=10", "replies=false", "order=popularity", "orderDesc=true"} {
		if !strings.Contains(gotQuery, want) {
			t.Errorf("query %q lacks %q", gotQuery, want)
		}
	}
	if gotAccept != "application/json" || gotUserAgent == "" {
		t.Errorf("headers Accept=%q User-Agent=%q", gotAccept, gotUserAgent)
	}
	if page.Total != 31143 {
		t.Errorf("total = %d, want 31143", page.Total)
	}
	if len(page.Posts) != 2 {
		t.Fatalf("posts = %d, want 2", len(page.Posts))
	}
	p := page.Posts[0]
	if p.ID != "11111111-1111-1111-1111-111111111111" || p.Title != "First light" || p.Content != "Hello **Solian**" {
		t.Errorf("post = %+v", p)
	}
	if p.Publisher == nil || p.Publisher.DisplayName() != "小猫" || p.Publisher.Handle() != "@icat" {
		t.Errorf("publisher = %+v", p.Publisher)
	}
	seen := time.Date(2026, 12, 31, 10, 52, 0, 0, time.UTC)
	if !p.Publisher.Online(seen) || p.Publisher.Online(seen.Add(4*time.Minute)) {
		t.Errorf("Online() did not follow the five-minute window")
	}
	if p.EditedAt == nil || !p.EditedAt.Equal(time.Date(2026, 12, 31, 10, 55, 0, 0, time.UTC)) {
		t.Errorf("EditedAt = %v", p.EditedAt)
	}
	if p.Publisher.Picture == nil || p.Publisher.Picture.ID != "pic-1" {
		t.Errorf("publisher picture = %+v", p.Publisher.Picture)
	}
	if len(p.Attachments) != 1 || p.Attachments[0].MimeType != "video/mp4" || p.Attachments[0].IsImage() {
		t.Errorf("attachments = %+v", p.Attachments)
	}
	if p.ReactionsCount["party"] != 6 || p.RepliesCount != 2 || p.BoostCount != 1 || p.Upvotes != 6 || p.ViewsTotal != 154 {
		t.Errorf("counts = %+v", p)
	}
	if len(p.Categories) != 1 || p.Categories[0].Name != "Programming" || len(p.Tags) != 1 || p.Tags[0].Name != "Go" {
		t.Errorf("tags/categories = %+v / %+v", p.Tags, p.Categories)
	}
	if want := time.Date(2026, 12, 31, 10, 51, 1, 0, time.UTC); !p.When().Equal(want) {
		t.Errorf("When() = %v, want %v", p.When(), want)
	}
	p2 := page.Posts[1]
	if p2.PublishedAt != nil {
		t.Errorf("published_at = %v, want nil", p2.PublishedAt)
	}
	if want := time.Date(2026, 12, 30, 9, 0, 0, 0, time.UTC); !p2.When().Equal(want) {
		t.Errorf("When() fallback = %v, want created_at %v", p2.When(), want)
	}
	if p2.Publisher.DisplayName() != "afingpo" || p2.Publisher.Handle() != "@afingpo" {
		t.Errorf("publisher fallbacks = %q / %q", p2.Publisher.DisplayName(), p2.Publisher.Handle())
	}
}

func TestClientListPostsDefaultsAndErrors(t *testing.T) {
	// The default order is the public "date" order, and a short take defaults
	// to 20.
	var gotQuery string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotQuery = r.URL.RawQuery
		if strings.HasPrefix(r.URL.Path, "/sphere/posts") && r.URL.Query().Get("fail") == "" {
			w.Write([]byte(`[]`))
			return
		}
	}))
	defer srv.Close()
	c := NewClient(srv.URL)
	if _, err := c.ListPosts(context.Background(), Query{}); err != nil {
		t.Fatalf("ListPosts: %v", err)
	}
	for _, want := range []string{"offset=0", "take=20", "order=date", "replies=false"} {
		if !strings.Contains(gotQuery, want) {
			t.Errorf("query %q lacks %q", gotQuery, want)
		}
	}

	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "nope", http.StatusBadGateway)
	}))
	defer bad.Close()
	_, err := NewClient(bad.URL).ListPosts(context.Background(), Query{})
	if err == nil || !strings.Contains(err.Error(), "502") {
		t.Errorf("error = %v, want the 502 status", err)
	}

	junk := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("not json"))
	}))
	defer junk.Close()
	if _, err := NewClient(junk.URL).ListPosts(context.Background(), Query{}); err == nil {
		t.Error("malformed JSON parsed without error")
	}

	if got := NewClient("").Server; got != DefaultServer {
		t.Errorf("default server = %q, want %q", got, DefaultServer)
	}
}

func TestClientPostRelatedEndpoints(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/sphere/posts/featured":
			w.Write([]byte(`[{"id":"f1","title":"Featured","content":"Hi","created_at":"2026-12-31T10:00:00Z"}]`))
		case "/sphere/posts/p1":
			w.Write([]byte(`{"id":"p1","title":"Detail","content":"Full","created_at":"2026-12-31T10:00:00Z"}`))
		case "/sphere/posts/p1/replies":
			w.Header().Set("X-Total", "1")
			w.Write([]byte(`[{"id":"r1","content":"Reply","created_at":"2026-12-31T10:05:00Z"}]`))
		case "/sphere/posts/categories":
			w.Header().Set("X-Total", "1")
			w.Write([]byte(`[{"slug":"study","name":"学习","usage":12}]`))
		case "/sphere/posts/tags":
			w.Header().Set("X-Total", "1")
			w.Write([]byte(`[{"slug":"go","name":"Go","usage":5}]`))
		case "/sphere/publishers/icat":
			w.Write([]byte(`{"id":"pub-1","name":"icat","nick":"小猫","description":"Bio"}`))
		case "/sphere/posts":
			q := r.URL.Query()
			if q.Get("categories") != "study" || q.Get("tags") != "go" || q.Get("pub") != "icat" || q.Get("shuffle") != "true" {
				http.Error(w, "bad query: "+r.URL.RawQuery, http.StatusBadRequest)
				return
			}
			w.Write([]byte(`[]`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	c := NewClient(srv.URL)
	ctx := context.Background()

	feat, err := c.ListFeaturedPosts(ctx)
	if err != nil || len(feat) != 1 || feat[0].ID != "f1" {
		t.Fatalf("ListFeaturedPosts = %+v, %v", feat, err)
	}
	post, err := c.GetPost(ctx, "p1")
	if err != nil || post.ID != "p1" || post.Title != "Detail" {
		t.Fatalf("GetPost = %+v, %v", post, err)
	}
	reps, err := c.ListPostReplies(ctx, "p1", 0, 20)
	if err != nil || reps.Total != 1 || len(reps.Posts) != 1 || reps.Posts[0].ID != "r1" {
		t.Fatalf("ListPostReplies = %+v, %v", reps, err)
	}
	cats, err := c.ListCategories(ctx, 0, 20)
	if err != nil || cats.Total != 1 || len(cats.Categories) != 1 || cats.Categories[0].Usage != 12 {
		t.Fatalf("ListCategories = %+v, %v", cats, err)
	}
	tags, err := c.ListTags(ctx, 0, 20)
	if err != nil || tags.Total != 1 || len(tags.Tags) != 1 || tags.Tags[0].Usage != 5 {
		t.Fatalf("ListTags = %+v, %v", tags, err)
	}
	pub, err := c.GetPublisher(ctx, "icat")
	if err != nil || pub.Description != "Bio" || pub.DisplayName() != "小猫" {
		t.Fatalf("GetPublisher = %+v, %v", pub, err)
	}
	if _, err := c.ListPosts(ctx, Query{Category: "study", Tag: "go", Publisher: "icat", Shuffle: true}); err != nil {
		t.Fatalf("ListPosts filtered: %v", err)
	}
}
