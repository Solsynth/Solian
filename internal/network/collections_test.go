package network

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestCollectionsClientEndpoints(t *testing.T) {
	var paths []string
	var got map[string]map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := r.Method + " " + r.URL.Path
		paths = append(paths, key)
		w.Header().Set("Content-Type", "application/json")
		decode := func() {
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			if got == nil {
				got = map[string]map[string]any{}
			}
			got[key] = body
		}
		switch key {
		case "GET /sphere/publishers/icat/collections":
			_, _ = w.Write([]byte(`[
				{"id":"c1","slug":"go","name":"Go Notes","description":"Server side","publisher_id":"p1"},
				{"id":"c2","slug":"empty","publisher_id":"p1"}
			]`))
		case "GET /sphere/publishers/icat/collections/go":
			_, _ = w.Write([]byte(`{"id":"c1","slug":"go","name":"Go Notes","description":"Server side","publisher_id":"p1","background":{"id":"f1","url":"https://cdn.example/bg.webp"}}`))
		case "POST /sphere/publishers/icat/collections":
			decode()
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"id":"c3","slug":"web","name":"Web","description":"Frontend","publisher_id":"p1"}`))
		case "PATCH /sphere/publishers/icat/collections/go":
			decode()
			_, _ = w.Write([]byte(`{"id":"c1","slug":"go","name":"Go Lang","description":"Server side","publisher_id":"p1"}`))
		case "DELETE /sphere/publishers/icat/collections/web":
			w.WriteHeader(http.StatusNoContent)
		case "GET /sphere/publishers/icat/collections/go/posts":
			w.Header().Set("X-Total", "2")
			_, _ = w.Write([]byte(`[{"id":"post-1","title":"One","content":"body","created_at":"2026-12-30T08:00:00Z","updated_at":"2026-12-30T08:00:00Z"}]`))
		case "POST /sphere/publishers/icat/collections/go/posts":
			decode()
			w.WriteHeader(http.StatusNoContent)
		case "DELETE /sphere/publishers/icat/collections/go/posts/post-1":
			w.WriteHeader(http.StatusNoContent)
		case "POST /sphere/publishers/icat/collections/go/posts/batch":
			decode()
			w.WriteHeader(http.StatusNoContent)
		case "POST /sphere/publishers/icat/collections/go/posts/batch/remove":
			decode()
			w.WriteHeader(http.StatusNoContent)
		case "DELETE /sphere/posts/post-1":
			w.WriteHeader(http.StatusNoContent)
		default:
			t.Errorf("unexpected request %s", key)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	c := NewClient(srv.URL)
	ctx := context.Background()

	list, err := c.ListPublisherCollections(ctx, "icat")
	if err != nil || len(list) != 2 {
		t.Fatalf("ListPublisherCollections = %+v, %v", list, err)
	}
	if list[0].DisplayName() != "Go Notes" || list[1].DisplayName() != "empty" {
		t.Fatalf("DisplayName = %q, %q", list[0].DisplayName(), list[1].DisplayName())
	}

	col, err := c.GetPublisherCollection(ctx, "icat", "go")
	if err != nil || col.Background == nil || col.Background.ID != "f1" || col.Description != "Server side" {
		t.Fatalf("GetPublisherCollection = %+v, %v", col, err)
	}

	bgID, iconID := "file-bg", "file-icon"
	created, err := c.CreatePublisherCollection(ctx, "icat", CollectionInput{
		Slug: " Web ", Name: "Web", Description: "Frontend", BackgroundID: &bgID, IconID: &iconID,
	})
	if err != nil || created.ID != "c3" || created.Slug != "web" {
		t.Fatalf("CreatePublisherCollection = %+v, %v", created, err)
	}
	createBody := got["POST /sphere/publishers/icat/collections"]
	if createBody["slug"] != "web" || createBody["name"] != "Web" || createBody["background_id"] != "file-bg" || createBody["icon_id"] != "file-icon" {
		t.Fatalf("create body = %+v", createBody)
	}

	updated, err := c.UpdatePublisherCollection(ctx, "icat", "go", CollectionUpdate{
		Name: "Go Lang", Description: "Server side", ClearBackground: true,
	})
	if err != nil || updated.Name != "Go Lang" {
		t.Fatalf("UpdatePublisherCollection = %+v, %v", updated, err)
	}
	patchBody := got["PATCH /sphere/publishers/icat/collections/go"]
	if v, has := patchBody["background_id"]; !has || v != nil {
		t.Fatalf("patch background_id = %v (present=%v), want explicit null", v, has)
	}
	if _, has := patchBody["icon_id"]; has {
		t.Fatalf("patch should omit icon_id when untouched: %+v", patchBody)
	}

	if err := c.DeletePublisherCollection(ctx, "icat", "web"); err != nil {
		t.Fatalf("DeletePublisherCollection: %v", err)
	}

	page, err := c.ListCollectionPosts(ctx, "icat", "go", 0, 20)
	if err != nil || len(page.Posts) != 1 || page.Total != 2 || page.Posts[0].ID != "post-1" {
		t.Fatalf("ListCollectionPosts = %+v, %v", page, err)
	}

	if err := c.AddPostToCollection(ctx, "icat", "go", "post-1"); err != nil {
		t.Fatalf("AddPostToCollection: %v", err)
	}
	addBody := got["POST /sphere/publishers/icat/collections/go/posts"]
	if addBody["post_id"] != "post-1" {
		t.Fatalf("add body = %+v", addBody)
	}
	if _, has := addBody["order"]; has {
		t.Fatalf("add body must not send order: %+v", addBody)
	}

	if err := c.RemovePostFromCollection(ctx, "icat", "go", "post-1"); err != nil {
		t.Fatalf("RemovePostFromCollection: %v", err)
	}
	if err := c.BatchAddPostsToCollection(ctx, "icat", "go", []string{"post-1", "post-2"}); err != nil {
		t.Fatalf("BatchAddPostsToCollection: %v", err)
	}
	batch := got["POST /sphere/publishers/icat/collections/go/posts/batch"]
	if ids, _ := batch["post_ids"].([]any); len(ids) != 2 || ids[1] != "post-2" {
		t.Fatalf("batch add body = %+v", batch)
	}
	if err := c.BatchRemovePostsFromCollection(ctx, "icat", "go", []string{"post-2"}); err != nil {
		t.Fatalf("BatchRemovePostsFromCollection: %v", err)
	}
	removed := got["POST /sphere/publishers/icat/collections/go/posts/batch/remove"]
	if ids, _ := removed["post_ids"].([]any); len(ids) != 1 || ids[0] != "post-2" {
		t.Fatalf("batch remove body = %+v", removed)
	}

	if err := c.DeletePost(ctx, "post-1"); err != nil {
		t.Fatalf("DeletePost: %v", err)
	}
}
