package network

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

type publisherStickerCall struct {
	method  string
	path    string
	escaped string
	query   url.Values
	raw     string
	body    map[string]any
}

func TestPublisherStickerPackAndStickerEndpoints(t *testing.T) {
	var calls []publisherStickerCall
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		var body map[string]any
		if len(strings.TrimSpace(string(raw))) > 0 {
			_ = json.Unmarshal(raw, &body)
		}
		escaped := r.URL.EscapedPath()
		calls = append(calls, publisherStickerCall{
			method: r.Method, path: r.URL.Path, escaped: escaped, query: r.URL.Query(),
			raw: string(raw), body: body,
		})
		if got := r.Header.Get("Authorization"); got != "Bearer tok" {
			t.Errorf("%s %s auth = %q", r.Method, r.URL.Path, got)
		}
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/sphere/stickers":
			w.Header().Set("X-Total", "3")
			w.Write([]byte(`[{"id":"p1","name":"Cats","description":"Cat stickers","prefix":"cat","publisher_id":"pub1","icon":{"id":"f-icon"},"stickers":[{"id":"s1","slug":"wave","name":"Wave","image":{"id":"f1"},"size":3,"mode":1}]}]`))
		case r.Method == http.MethodGet && r.URL.Path == "/sphere/stickers/p1":
			w.Write([]byte(`{"id":"p1","name":"Cats","description":"Cat stickers","prefix":"cat","publisher_id":"pub1"}`))
		case r.Method == http.MethodGet && r.URL.Path == "/sphere/stickers/p1/content":
			w.Write([]byte(`[{"id":"s1","slug":"wave","name":"Wave","image":{"id":"f1"},"size":3,"mode":1},{"id":"s2","slug":"sleep","name":"","image":{"id":"f2"},"size":0,"mode":0}]`))
		case r.Method == http.MethodPost && r.URL.Path == "/sphere/stickers":
			w.Write([]byte(`{"id":"p2","name":"Dogs","description":"Dog stickers","prefix":"dog","publisher_id":"pub1"}`))
		case r.Method == http.MethodPatch && r.URL.Path == "/sphere/stickers/p1":
			w.Write([]byte(`{"id":"p1","name":"Cats+","description":"","prefix":"cat2","publisher_id":"pub1"}`))
		case r.Method == http.MethodDelete && r.URL.Path == "/sphere/stickers/p1":
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodPost && r.URL.Path == "/sphere/stickers/p1/content":
			w.Write([]byte(`{"id":"s3","slug":"smile","name":"Smile","image":{"id":"f3"},"size":2,"mode":0,"pack":{"id":"p1","prefix":"cat"}}`))
		case r.Method == http.MethodPatch && r.URL.Path == "/sphere/stickers/p1/content/s1":
			w.Write([]byte(`{"id":"s1","slug":"waving","name":"","image":{"id":"f4"},"size":1,"mode":1,"pack":{"id":"p1","prefix":"cat"}}`))
		case r.Method == http.MethodDelete && escaped == "/sphere/stickers/p1/content/s%2F1":
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodDelete && r.URL.Path == "/sphere/stickers/p1/content/s1":
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodPatch && r.URL.Path == "/sphere/stickers/p1/content/order":
			w.Write([]byte(`{}`))
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	c := NewClient(srv.URL)
	c.SetToken("tok")
	ctx := context.Background()

	page, err := c.ListPublisherStickerPacks(ctx, " acme ", StickerPackQuery{Offset: 20, Take: 10, Order: "usage", Query: "cat"})
	if err != nil || page.Total != 3 || len(page.Packs) != 1 || page.Packs[0].Prefix != "cat" {
		t.Fatalf("ListPublisherStickerPacks = %+v, err=%v", page, err)
	}
	listCall := calls[len(calls)-1]
	if listCall.query.Get("pub") != "acme" || listCall.query.Get("offset") != "20" ||
		listCall.query.Get("take") != "10" || listCall.query.Get("order") != "usage" ||
		listCall.query.Get("query") != "cat" {
		t.Errorf("list query = %v", listCall.query)
	}

	full, err := c.GetPublisherStickerPack(ctx, "p1")
	if err != nil || full.Pack.Name != "Cats" || len(full.Stickers) != 2 || len(full.Pack.Stickers) != 2 {
		t.Fatalf("GetPublisherStickerPack = %+v, err=%v", full, err)
	}
	if full.Stickers[0].Size != StickerSizeLarge || full.Stickers[0].Mode != StickerModeEmote ||
		full.Stickers[1].DisplayName() != "sleep" {
		t.Errorf("stickers = %+v", full.Stickers)
	}

	created, err := c.CreateStickerPack(ctx, "acme", StickerPackInput{
		Name: "Dogs", Description: "Dog stickers", Prefix: "dog", IconID: "f-icon",
	})
	if err != nil || created.ID != "p2" || created.Prefix != "dog" {
		t.Fatalf("CreateStickerPack = %+v, err=%v", created, err)
	}
	createCall := calls[len(calls)-1]
	if createCall.query.Get("pub") != "acme" {
		t.Errorf("create query = %v", createCall.query)
	}
	if createCall.body["name"] != "Dogs" || createCall.body["description"] != "Dog stickers" ||
		createCall.body["prefix"] != "dog" || createCall.body["icon_id"] != "f-icon" {
		t.Errorf("create body = %v", createCall.body)
	}

	updated, err := c.UpdateStickerPack(ctx, "p1", StickerPackInput{
		Name: " Cats+ ", Description: "", Prefix: "cat2",
	})
	if err != nil || updated.Name != "Cats+" {
		t.Fatalf("UpdateStickerPack = %+v, err=%v", updated, err)
	}
	updateCall := calls[len(calls)-1]
	if updateCall.body["name"] != "Cats+" || updateCall.body["prefix"] != "cat2" {
		t.Errorf("update body = %v", updateCall.body)
	}
	if desc, ok := updateCall.body["description"]; !ok || desc != "" {
		t.Errorf("update description = %v present=%v, want empty string to clear", desc, ok)
	}
	if _, ok := updateCall.body["icon_id"]; ok {
		t.Errorf("update body sent icon_id without a cover: %v", updateCall.body)
	}

	// A blank name or prefix must be omitted so the server keeps it.
	if _, err := c.UpdateStickerPack(ctx, "p1", StickerPackInput{Description: "New"}); err != nil {
		t.Fatalf("UpdateStickerPack partial: %v", err)
	}
	partial := calls[len(calls)-1]
	if _, ok := partial.body["name"]; ok {
		t.Errorf("partial update sent name: %v", partial.body)
	}
	if _, ok := partial.body["prefix"]; ok {
		t.Errorf("partial update sent prefix: %v", partial.body)
	}
	if partial.body["description"] != "New" {
		t.Errorf("partial update description = %v", partial.body["description"])
	}

	if err := c.DeleteStickerPack(ctx, "p1"); err != nil {
		t.Fatalf("DeleteStickerPack: %v", err)
	}

	sticker, err := c.CreateSticker(ctx, "p1", StickerInput{
		Slug: " smile ", Name: "Smile", ImageID: "f3", Size: StickerSizeMedium,
	})
	if err != nil || sticker.ID != "s3" || sticker.Pack == nil || sticker.Pack.Prefix != "cat" {
		t.Fatalf("CreateSticker = %+v, err=%v", sticker, err)
	}
	stickerCreate := calls[len(calls)-1]
	if stickerCreate.body["slug"] != "smile" || stickerCreate.body["name"] != "Smile" ||
		stickerCreate.body["image_id"] != "f3" || stickerCreate.body["size"] != float64(2) ||
		stickerCreate.body["mode"] != float64(0) {
		t.Errorf("sticker create body = %v", stickerCreate.body)
	}

	// Blank sticker name is omitted on create so the server falls back to the slug.
	if _, err := c.CreateSticker(ctx, "p1", StickerInput{Slug: "plain", ImageID: "f4"}); err != nil {
		t.Fatalf("CreateSticker plain: %v", err)
	}
	plain := calls[len(calls)-1]
	if _, ok := plain.body["name"]; ok {
		t.Errorf("plain sticker create sent name: %v", plain.body)
	}

	changed, err := c.UpdateSticker(ctx, "p1", "s1", StickerInput{
		Slug: "waving", Name: "  ", ImageID: "f4", Size: StickerSizeSmall, Mode: StickerModeEmote,
	})
	if err != nil || changed.Slug != "waving" || changed.Size != StickerSizeSmall || changed.Mode != StickerModeEmote {
		t.Fatalf("UpdateSticker = %+v, err=%v", changed, err)
	}
	stickerUpdate := calls[len(calls)-1]
	if stickerUpdate.body["slug"] != "waving" || stickerUpdate.body["image_id"] != "f4" ||
		stickerUpdate.body["size"] != float64(1) || stickerUpdate.body["mode"] != float64(1) {
		t.Errorf("sticker update body = %v", stickerUpdate.body)
	}
	if name, ok := stickerUpdate.body["name"]; !ok || name != "" {
		t.Errorf("sticker update name = %v present=%v, want empty string to clear", name, ok)
	}

	// Without a new picture the image_id stays out of the request.
	if _, err := c.UpdateSticker(ctx, "p1", "s1", StickerInput{Slug: "waving", Size: StickerSizeLarge}); err != nil {
		t.Fatalf("UpdateSticker without image: %v", err)
	}
	noImage := calls[len(calls)-1]
	if _, ok := noImage.body["image_id"]; ok {
		t.Errorf("sticker update sent image_id without a picture: %v", noImage.body)
	}

	if err := c.DeleteSticker(ctx, "p1", "s1"); err != nil {
		t.Fatalf("DeleteSticker: %v", err)
	}

	// Sticker IDs need escaping when they are not plain path segments.
	if err := c.DeleteSticker(ctx, "p1", "s/1"); err != nil {
		t.Fatalf("DeleteSticker escaped: %v", err)
	}
	if got := calls[len(calls)-1].escaped; got != "/sphere/stickers/p1/content/s%2F1" {
		t.Errorf("escaped path = %q", got)
	}

	if err := c.ReorderStickers(ctx, "p1", []StickerOrderItem{{ID: "s2", Order: 0}, {ID: "s1", Order: 1}}); err != nil {
		t.Fatalf("ReorderStickers: %v", err)
	}
	reorder := calls[len(calls)-1]
	if reorder.method != http.MethodPatch || reorder.path != "/sphere/stickers/p1/content/order" {
		t.Errorf("reorder call = %s %s", reorder.method, reorder.path)
	}
	if reorder.raw != `{"items":[{"id":"s2","order":0},{"id":"s1","order":1}]}` {
		t.Errorf("reorder body = %q", reorder.raw)
	}
}

func TestPublisherStickerForbiddenSurfacesAPIError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusForbidden)
		w.Write([]byte(`{"code":"FORBIDDEN","message":"You need to be at least an editor to update sticker packs"}`))
	}))
	defer srv.Close()

	c := NewClient(srv.URL)
	c.SetToken("tok")
	ctx := context.Background()

	_, err := c.UpdateStickerPack(ctx, "p1", StickerPackInput{Name: "Cats"})
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.Status != http.StatusForbidden || apiErr.Code != "FORBIDDEN" {
		t.Fatalf("UpdateStickerPack error = %#v, want a FORBIDDEN APIError", err)
	}
	if !strings.Contains(err.Error(), "editor") {
		t.Errorf("UpdateStickerPack error = %v", err)
	}
	if err := c.DeleteSticker(ctx, "p1", "s1"); !errors.As(err, &apiErr) {
		t.Errorf("DeleteSticker error = %v, want an APIError", err)
	}
	if _, err := c.CreateStickerPack(ctx, "acme", StickerPackInput{Name: "X", Prefix: "x"}); !errors.As(err, &apiErr) {
		t.Errorf("CreateStickerPack error = %v, want an APIError", err)
	}
	if _, err := c.GetPublisherStickerPack(ctx, "p1"); !errors.As(err, &apiErr) {
		t.Errorf("GetPublisherStickerPack error = %v, want an APIError", err)
	}
}
