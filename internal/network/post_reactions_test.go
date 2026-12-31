package network

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestPostHelpers(t *testing.T) {
	p := Post{
		ID:      "p1",
		Type:    2,
		Content: "https://blog.example.com/hello",
		Attachments: []Attachment{
			{ID: "att-1", Name: "cover.webp", MimeType: "image/webp"},
		},
		Meta: map[string]any{
			"thumbnail": "att-1",
			"embeds": []any{
				map[string]any{
					"type":        "link",
					"url":         "https://blog.example.com/hello",
					"title":       "Hello Blog",
					"description": "Blog desc",
				},
				map[string]any{
					"type":  "link",
					"url":   "https://other.example.com/ref",
					"title": "Other Link",
				},
			},
		},
	}

	if got := p.BlogURL(); got != "https://blog.example.com/hello" {
		t.Fatalf("BlogURL() = %q", got)
	}
	if thumb := p.Thumbnail(); thumb == nil || thumb.ID != "att-1" {
		t.Fatalf("Thumbnail() = %+v, want att-1", thumb)
	}
	if bp := p.BlogLinkPreview(); bp == nil || bp.Title != "Hello Blog" {
		t.Fatalf("BlogLinkPreview() = %+v, want Hello Blog", bp)
	}
	vis := p.VisibleLinkEmbeds()
	if len(vis) != 1 || vis[0].Title != "Other Link" {
		t.Fatalf("VisibleLinkEmbeds() = %+v, want only Other Link", vis)
	}
}

func TestReactPostAndListPostReactions(t *testing.T) {
	var gotMethod, gotPath, gotSymbol string
	var gotBody map[string]any
	returnNoContent := false

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotPath = r.URL.Path
		gotSymbol = r.URL.Query().Get("symbol")
		if r.Method == http.MethodPost {
			_ = json.NewDecoder(r.Body).Decode(&gotBody)
			if returnNoContent {
				w.WriteHeader(http.StatusNoContent)
				return
			}
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{}`))
			return
		}
		w.Header().Set("X-Total", "1")
		_, _ = w.Write([]byte(`[{"id":"r1","symbol":"party","attitude":0,"post_id":"p1"}]`))
	}))
	defer srv.Close()

	cl := NewClient(srv.URL)
	cl.Token = "tok"

	removed, err := cl.ReactPost(context.Background(), "p1", "party", 0)
	if err != nil || removed {
		t.Fatalf("ReactPost add: removed=%v err=%v", removed, err)
	}
	if gotMethod != http.MethodPost || gotPath != "/sphere/posts/p1/reactions" || gotBody["symbol"] != "party" {
		t.Fatalf("unexpected add request: %s %s %+v", gotMethod, gotPath, gotBody)
	}

	returnNoContent = true
	removed, err = cl.ReactPost(context.Background(), "p1", "party", 0)
	if err != nil || !removed {
		t.Fatalf("ReactPost remove: removed=%v err=%v", removed, err)
	}

	page, err := cl.ListPostReactions(context.Background(), "p1", "party", 0, 20)
	if err != nil {
		t.Fatalf("ListPostReactions: %v", err)
	}
	if gotSymbol != "party" || page.Total != 1 || len(page.Reactions) != 1 || page.Reactions[0].Symbol != "party" {
		t.Fatalf("ListPostReactions got symbol=%q page=%+v", gotSymbol, page)
	}
}
