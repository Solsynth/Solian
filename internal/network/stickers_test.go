package network

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestClientStickerEndpoints(t *testing.T) {
	var calls []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		body, _ := io.ReadAll(r.Body)
		calls = append(calls, r.Method+" "+r.URL.Path+"?"+r.URL.RawQuery+" "+string(body))
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/sphere/stickers/me":
			w.Write([]byte(`[{"id":"own1","pack_id":"p1","order":2,"pack":{"id":"p1","name":"Cats","prefix":"cat","stickers":[{"id":"s1","slug":"wave","name":"Wave","image":{"id":"f1"},"size":3,"mode":1,"order":0}]}}]`))
		case r.Method == http.MethodGet && r.URL.Path == "/sphere/stickers":
			w.Header().Set("X-Total", "7")
			w.Write([]byte(`[{"id":"p1","name":"Cats","prefix":"cat","stickers":[{"id":"s1","slug":"wave","image":{"id":"f1"}}]}]`))
		case r.Method == http.MethodGet && r.URL.Path == "/sphere/stickers/p1/content":
			w.Write([]byte(`[{"id":"s1","slug":"wave","name":"Wave","image":{"id":"f1"},"size":"large","mode":"emote"}]`))
		case r.Method == http.MethodGet && r.URL.Path == "/sphere/stickers/lookup/cat+wave":
			w.Write([]byte(`{"id":"s1","slug":"wave","pack_id":"p1","pack":{"prefix":"cat"}}`))
		case r.Method == http.MethodGet && r.URL.Path == "/sphere/stickers/by-prefix/cat":
			w.Write([]byte(`{"id":"p1","name":"Cats","prefix":"cat"}`))
		case r.Method == http.MethodGet && r.URL.Path == "/sphere/stickers/p1/own":
			if r.Header.Get("Authorization") != "Bearer tok" {
				t.Errorf("ownership without auth: %q", r.Header.Get("Authorization"))
			}
			if r.URL.Query().Get("missing") == "" {
				w.WriteHeader(http.StatusNotFound)
				w.Write([]byte(`{"code":"NOT_FOUND","message":"nope"}`))
				return
			}
		case r.Method == http.MethodPost && r.URL.Path == "/sphere/stickers/p1/own":
		case r.Method == http.MethodDelete && r.URL.Path == "/sphere/stickers/p1/own":
		case r.Method == http.MethodPatch && r.URL.Path == "/sphere/stickers/me/order":
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	c := NewClient(srv.URL)
	c.SetToken("tok")
	ctx := context.Background()

	owned, err := c.ListOwnedStickerPacks(ctx)
	if err != nil || len(owned) != 1 || owned[0].Pack == nil || owned[0].Pack.Name != "Cats" {
		t.Fatalf("ListOwnedStickerPacks = %+v, err=%v", owned, err)
	}
	st := owned[0].Pack.Stickers[0]
	if st.Size != StickerSizeLarge || st.Mode != StickerModeEmote || st.DisplayName() != "Wave" {
		t.Errorf("sticker = %+v", st)
	}

	page, err := c.ListStickerPacks(ctx, StickerPackQuery{Offset: 20, Take: 10, Order: "usage", Query: "cat", Publisher: "solar"})
	if err != nil || page.Total != 7 || len(page.Packs) != 1 || page.Packs[0].Prefix != "cat" {
		t.Fatalf("ListStickerPacks = %+v, err=%v", page, err)
	}

	content, err := c.ListStickerContent(ctx, "p1")
	if err != nil || len(content) != 1 || content[0].Size != StickerSizeLarge || content[0].Mode != StickerModeEmote {
		t.Fatalf("ListStickerContent = %+v, err=%v", content, err)
	}

	looked, err := c.GetStickerByIdentifier(ctx, "cat+wave")
	if err != nil || looked.ID != "s1" || looked.Pack == nil || looked.Pack.Prefix != "cat" {
		t.Fatalf("GetStickerByIdentifier = %+v, err=%v", looked, err)
	}

	pack, err := c.GetStickerPackByPrefix(ctx, "cat")
	if err != nil || pack.ID != "p1" {
		t.Fatalf("GetStickerPackByPrefix = %+v, err=%v", pack, err)
	}

	ownedBool, err := c.IsStickerPackOwned(ctx, "p1")
	if err != nil || ownedBool {
		t.Fatalf("IsStickerPackOwned = %v, err=%v, want false on 404", ownedBool, err)
	}

	if err := c.AcquireStickerPack(ctx, "p1"); err != nil {
		t.Fatalf("AcquireStickerPack: %v", err)
	}
	if err := c.ReleaseStickerPack(ctx, "p1"); err != nil {
		t.Fatalf("ReleaseStickerPack: %v", err)
	}
	if err := c.ReorderOwnedStickerPacks(ctx, []StickerOrderItem{{ID: "own1", Order: 0}}); err != nil {
		t.Fatalf("ReorderOwnedStickerPacks: %v", err)
	}
	var sawReorder bool
	for _, call := range calls {
		if strings.HasPrefix(call, "PATCH /sphere/stickers/me/order") {
			sawReorder = true
			if !strings.Contains(call, `"items":[{"id":"own1","order":0}]`) {
				t.Errorf("reorder body = %q", call)
			}
		}
	}
	if !sawReorder {
		t.Error("no reorder request")
	}
}

func TestStickerOwned404AndStickerImageURL(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusNotFound)
		w.Write([]byte(`{"code":"NOT_FOUND","message":"not owned"}`))
	}))
	defer srv.Close()
	c := NewClient(srv.URL)
	owned, err := c.IsStickerPackOwned(context.Background(), "p1")
	if err != nil || owned {
		t.Fatalf("IsStickerPackOwned = %v, err=%v", owned, err)
	}

	// A 500 is an error, not "not owned".
	srv2 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "boom", http.StatusInternalServerError)
	}))
	defer srv2.Close()
	_, err = NewClient(srv2.URL).IsStickerPackOwned(context.Background(), "p1")
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.Status != 500 {
		t.Fatalf("500 err = %#v", err)
	}

	if got := StickerImageURL("https://api.solian.app", Sticker{Image: &File{ID: "f1"}}); got != "https://api.solian.app/drive/files/f1" {
		t.Errorf("StickerImageURL = %q", got)
	}
	if got := StickerImageURL("https://api.solian.app", Sticker{}); got != "" {
		t.Errorf("empty StickerImageURL = %q", got)
	}

	var size StickerSize
	if err := json.Unmarshal([]byte(`"small"`), &size); err != nil || size != StickerSizeSmall {
		t.Errorf("size small = %v, err=%v", size, err)
	}
	if err := json.Unmarshal([]byte(`2`), &size); err != nil || size != StickerSizeMedium {
		t.Errorf("size 2 = %v, err=%v", size, err)
	}
}
