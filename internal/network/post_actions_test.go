package network

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestClientCreatePostReplyForwardChainFields(t *testing.T) {
	var body, query string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		body = string(raw)
		query = r.URL.RawQuery
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"id":"new","content":"hello"}`))
	}))
	defer srv.Close()
	c := NewClient(srv.URL)
	c.SetToken("tok")
	ctx := context.Background()
	if _, err := c.CreatePost(ctx, CreatePostRequest{
		Content: "hello", RepliedPostID: "p-reply",
	}); err != nil {
		t.Fatalf("CreatePost reply: %v", err)
	}
	if !strings.Contains(body, `"replied_post_id":"p-reply"`) || strings.Contains(body, "forwarded_post_id") || strings.Contains(body, "chained_post_id") {
		t.Fatalf("reply body = %s", body)
	}
	if query != "" {
		t.Fatalf("publisherless post query = %q", query)
	}
	if _, err := c.CreatePost(ctx, CreatePostRequest{
		Content: "hello", ForwardedPostID: "p-forward", ChainedPostID: "p-chain",
		Publisher: "team",
	}); err != nil {
		t.Fatalf("CreatePost forward/chain: %v", err)
	}
	if !strings.Contains(body, `"forwarded_post_id":"p-forward"`) || !strings.Contains(body, `"chained_post_id":"p-chain"`) {
		t.Fatalf("forward/chain body = %s", body)
	}
	if strings.Contains(body, `"publisher"`) {
		t.Fatalf("publisher leaked into JSON body: %s", body)
	}
	if query != "pub=team" {
		t.Fatalf("publisher query = %q, want pub=team", query)
	}
}

func TestClientDraftsAndPostActions(t *testing.T) {
	var paths, methods, bodies, queries []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.Path)
		methods = append(methods, r.Method)
		queries = append(queries, r.URL.RawQuery)
		raw, _ := io.ReadAll(r.Body)
		bodies = append(bodies, string(raw))
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/sphere/posts/drafts" && r.Method == http.MethodGet:
			w.Header().Set("X-Total", "2")
			w.Write([]byte(`[{"id":"d1","title":"Draft","content":"Body","drafted_at":"2027-01-01T00:00:00Z","updated_at":"2027-01-01T00:00:00Z"}]`))
		case r.URL.Path == "/sphere/posts/d1" && r.Method == http.MethodPatch:
			w.Write([]byte(`{"id":"d1","title":"Draft 2","content":"Body 2","type":0}`))
		case r.URL.Path == "/sphere/posts/batch/delete" && r.Method == http.MethodPost:
			w.WriteHeader(http.StatusOK)
		case r.URL.Path == "/sphere/posts/batch/visibility" && r.Method == http.MethodPost:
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

	page, err := c.ListDrafts(ctx, 0, 20)
	if err != nil || len(page.Posts) != 1 || page.Posts[0].Title != "Draft" || page.Posts[0].DraftedAt == nil || page.Total != 2 {
		t.Fatalf("ListDrafts = %+v, %v", page, err)
	}
	if !strings.Contains(queries[0], "include_scheduled=true") {
		t.Fatalf("drafts query = %q", queries[0])
	}
	updated, err := c.UpdatePost(ctx, "d1", CreatePostRequest{Title: "Draft 2", Content: "Body 2", Type: 0, Publisher: "team"})
	if err != nil || updated.Title != "Draft 2" || methods[1] != http.MethodPatch || !strings.Contains(bodies[1], `"title":"Draft 2"`) || queries[1] != "pub=team" {
		t.Fatalf("UpdatePost = %+v, %v, last %s %s body %q", updated, err, methods[1], paths[1], bodies[1])
	}
	if err := c.BatchDeletePosts(ctx, []string{"d1", "d2"}); err != nil || !strings.Contains(bodies[2], `"post_ids":["d1","d2"]`) {
		t.Fatalf("BatchDeletePosts = %v, body %q", err, bodies[2])
	}
	now := time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)
	if err := c.BatchUpdatePostVisibility(ctx, []string{"d1"}, nil, nil, &now); err != nil || !strings.Contains(bodies[3], `"published_at":"2027-01-01T12:00:00Z"`) || strings.Contains(bodies[3], "drafted_at") {
		t.Fatalf("BatchUpdatePostVisibility = %v, body %q", err, bodies[3])
	}
	if err := c.BatchUpdatePostVisibility(ctx, []string{"d1"}, nil, &now, nil); err != nil || !strings.Contains(bodies[4], `"drafted_at":"2027-01-01T12:00:00Z"`) || strings.Contains(bodies[4], "published_at") {
		t.Fatalf("BatchUpdatePostVisibility unschedule = %v, body %q", err, bodies[4])
	}
}
