package app

import (
	"context"
	"sync"
	"testing"
	"time"

	"solian/internal/network"
	"solian/locales"
)

type draftsStubSource struct {
	*fakeSource
	mu      sync.Mutex
	drafts  []network.Post
	visible []struct {
		ids         []string
		draftedAt   *time.Time
		publishedAt *time.Time
	}
	deleted []string
	editID  string
	editReq network.CreatePostRequest
}

func (s *draftsStubSource) ListDrafts(ctx context.Context, offset, take int) (network.Page, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	list := append([]network.Post(nil), s.drafts...)
	return network.Page{Posts: list, Total: len(list)}, nil
}
func (s *draftsStubSource) BatchDeletePosts(ctx context.Context, ids []string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.deleted = append(s.deleted, ids...)
	keep := s.drafts[:0]
	for _, p := range s.drafts {
		if len(ids) > 0 && p.ID == ids[0] {
			continue
		}
		keep = append(keep, p)
	}
	s.drafts = keep
	return nil
}
func (s *draftsStubSource) BatchUpdatePostVisibility(ctx context.Context, ids []string, visibility *int, draftedAt, publishedAt *time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.visible = append(s.visible, struct {
		ids         []string
		draftedAt   *time.Time
		publishedAt *time.Time
	}{append([]string(nil), ids...), draftedAt, publishedAt})
	for i := range s.drafts {
		if len(ids) > 0 && s.drafts[i].ID == ids[0] {
			if publishedAt != nil {
				t := *publishedAt
				s.drafts[i].DraftedAt = nil
				s.drafts[i].PublishedAt = &t
			}
			if draftedAt != nil {
				t := *draftedAt
				s.drafts[i].DraftedAt = &t
				s.drafts[i].PublishedAt = nil
			}
		}
	}
	return nil
}
func (s *draftsStubSource) CreatePost(ctx context.Context, req network.CreatePostRequest) (network.Post, error) {
	return network.Post{ID: "new"}, nil
}
func (s *draftsStubSource) UpdatePost(ctx context.Context, id string, req network.CreatePostRequest) (network.Post, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.editID = id
	s.editReq = req
	return network.Post{ID: id, Title: req.Title, Content: req.Content, Type: req.Type}, nil
}

func TestDraftsPageFiltersActionsAndEdit(t *testing.T) {
	draftedAt := testNow.Add(-30 * time.Minute)
	future := testNow.Add(24 * time.Hour)
	draft := network.Post{
		ID: "d1", Title: "My draft", Content: "Draft body", Type: 0,
		DraftedAt: &draftedAt, CreatedAt: draftedAt, UpdatedAt: draftedAt,
		Attachments: []network.Attachment{{ID: "att-1", Name: "pic.png", MimeType: "image/png"}},
	}
	scheduled := network.Post{
		ID: "s1", Title: "Scheduled post", Content: "Future body", Type: 0,
		PublishedAt: &future, CreatedAt: testNow, UpdatedAt: testNow,
	}
	src := &draftsStubSource{
		fakeSource: &fakeSource{},
		drafts:     []network.Post{scheduled, draft},
	}
	app, tt := newTestApp(src, 1280, 900)
	tt.Frame()
	app.openDrafts()
	pumpUntil(t, tt, "drafts list", func() bool {
		return tt.HasText("Scheduled post") && tt.HasText("My draft") &&
			tt.HasText(locales.Draft()+" (1)") && tt.HasText(locales.Scheduled()+" (1)")
	})

	// Filtering to drafts hides the scheduled post.
	if err := tt.Click(locales.Draft() + " (1)"); err != nil {
		t.Fatalf("filter drafts: %v", err)
	}
	pumpUntil(t, tt, "drafts filter", func() bool {
		return tt.HasText("My draft") && !tt.HasText("Scheduled post")
	})
	if err := tt.Click(locales.All()); err != nil {
		t.Fatalf("filter all: %v", err)
	}
	pumpUntil(t, tt, "all filter", func() bool { return tt.HasText("Scheduled post") })

	// Publishing the scheduled post now.
	if err := tt.Click(locales.MoreActions()); err != nil {
		t.Fatalf("open draft menu: %v", err)
	}
	if err := tt.ChooseMenuItem(locales.PostPublishNow()); err != nil {
		t.Fatalf("choose publish now: %v", err)
	}
	pumpUntil(t, tt, "published now", func() bool {
		src.mu.Lock()
		defer src.mu.Unlock()
		if len(src.visible) != 1 || src.visible[0].publishedAt == nil || src.visible[0].draftedAt != nil {
			return false
		}
		return len(src.visible[0].ids) == 1 && src.visible[0].ids[0] == "s1"
	})

	// Editing the draft opens the composer seeded with its content; saving
	// updates the post in place and keeps its cloud attachment.
	if err := tt.Click("My draft"); err != nil {
		t.Fatalf("open draft editor: %v", err)
	}
	pumpUntil(t, tt, "composer open", func() bool {
		return app.nav.router.Path() == pathComposePost && tt.HasText(locales.Save())
	})
	settleMotion(tt)
	app.compose.momentState.title.Set("My draft edited")
	if err := tt.Click(locales.Save()); err != nil {
		t.Fatalf("save draft: %v", err)
	}
	pumpUntil(t, tt, "draft updated", func() bool {
		src.mu.Lock()
		defer src.mu.Unlock()
		return src.editID == "d1" && src.editReq.Title == "My draft edited" &&
			len(src.editReq.Attachments) == 1 && src.editReq.Attachments[0] == "att-1"
	})
}
