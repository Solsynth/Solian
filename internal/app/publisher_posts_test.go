package app

import (
	"context"
	"sync"
	"testing"
	"time"

	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf/ui"
)

type publisherPostsStubSource struct {
	*fakeSource
	mu      sync.Mutex
	deleted []string
	updated []network.CreatePostRequest
	editID  string
}

func (s *publisherPostsStubSource) DeletePost(ctx context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.deleted = append(s.deleted, id)
	return nil
}

func (s *publisherPostsStubSource) UpdatePost(ctx context.Context, id string, req network.CreatePostRequest) (network.Post, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.editID = id
	s.updated = append(s.updated, req)
	return network.Post{ID: id, Title: req.Title, Description: req.Description, Content: req.Content, Type: req.Type}, nil
}

func TestPublisherPostsPageDeletesPost(t *testing.T) {
	src := &publisherPostsStubSource{fakeSource: &fakeSource{}}
	post := makePost("p1", "Publisher post", "body text", 10*time.Minute)
	src.setList(func(q network.Query) (network.Page, error) {
		if q.Publisher != "icat" {
			t.Errorf("ListPosts publisher = %q, want icat", q.Publisher)
		}
		src.mu.Lock()
		deleted := len(src.deleted) > 0
		src.mu.Unlock()
		if deleted {
			return network.Page{}, nil
		}
		return network.Page{Posts: []network.Post{post}, Total: 1}, nil
	})

	app := NewApp(src, network.DefaultServer)
	tt := ui.NewTesterWith(func() {
		app.publisherPostsPage("icat", func() bool { return false })
	}, 900, 900, ui.TesterOptions{Now: testNow})
	defer tt.Close()

	pumpUntil(t, tt, "publisher posts", func() bool {
		return tt.HasText(locales.PublisherPosts()) && tt.HasText("Publisher post")
	})
	// Editing opens prefilled fields and saves through UpdatePost.
	if err := tt.Click(locales.MoreActions()); err != nil {
		t.Fatalf("open post menu: %v", err)
	}
	if err := tt.ChooseMenuItem(locales.Edit()); err != nil {
		t.Fatalf("choose edit: %v", err)
	}
	pumpUntil(t, tt, "edit dialog", func() bool { return tt.HasText(locales.PublisherPostEdit()) })
	settleMotion(tt)
	if err := tt.Click(locales.Save()); err != nil {
		t.Fatalf("save post edit: %v", err)
	}
	pumpUntil(t, tt, "post updated", func() bool {
		src.mu.Lock()
		defer src.mu.Unlock()
		return len(src.updated) == 1
	})
	src.mu.Lock()
	if src.editID != "p1" || src.updated[0].Title != "Publisher post" || src.updated[0].Content != "body text" || src.updated[0].Type != post.Type {
		t.Fatalf("UpdatePost(%q, %+v), want preserved post fields", src.editID, src.updated[0])
	}
	src.mu.Unlock()

	if err := tt.Click(locales.MoreActions()); err != nil {
		t.Fatalf("reopen post menu: %v", err)
	}
	if err := tt.ChooseMenuItem(locales.Delete()); err != nil {
		t.Fatalf("choose delete: %v", err)
	}
	pumpUntil(t, tt, "delete confirm", func() bool {
		return tt.HasText(locales.PublisherPostDeleteConfirm())
	})
	if err := tt.Click(locales.Delete()); err != nil {
		t.Fatalf("confirm delete: %v", err)
	}
	pumpUntil(t, tt, "post deleted", func() bool {
		src.mu.Lock()
		defer src.mu.Unlock()
		return len(src.deleted) == 1 && src.deleted[0] == "p1" && tt.HasText(locales.PublisherPostsEmpty())
	})

}
