package app

import (
	"context"
	"sync"
	"testing"

	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf/ui"
)

type collectionStubSource struct {
	*fakeSource
	mu          sync.Mutex
	collections []network.PostCollection
	posts       map[string][]network.Post
	created     []network.CollectionInput
	deleted     []string
	added       []string
	removed     []string
}

func (s *collectionStubSource) ListPublisherCollections(ctx context.Context, publisher string) ([]network.PostCollection, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]network.PostCollection(nil), s.collections...), nil
}

func (s *collectionStubSource) GetPublisherCollection(ctx context.Context, publisher, slug string) (network.PostCollection, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, item := range s.collections {
		if item.Slug == slug {
			return item, nil
		}
	}
	return network.PostCollection{Slug: slug}, nil
}

func (s *collectionStubSource) CreatePublisherCollection(ctx context.Context, publisher string, in network.CollectionInput) (network.PostCollection, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.created = append(s.created, in)
	created := network.PostCollection{ID: "c-" + in.Slug, Slug: in.Slug, Name: in.Name, Description: in.Description, PublisherID: "p1"}
	s.collections = append(s.collections, created)
	return created, nil
}

func (s *collectionStubSource) UpdatePublisherCollection(ctx context.Context, publisher, slug string, upd network.CollectionUpdate) (network.PostCollection, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, item := range s.collections {
		if item.Slug == slug {
			item.Name = upd.Name
			item.Description = upd.Description
			s.collections[i] = item
			return item, nil
		}
	}
	return network.PostCollection{Slug: slug, Name: upd.Name}, nil
}

func (s *collectionStubSource) DeletePublisherCollection(ctx context.Context, publisher, slug string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.deleted = append(s.deleted, slug)
	next := make([]network.PostCollection, 0, len(s.collections))
	for _, item := range s.collections {
		if item.Slug != slug {
			next = append(next, item)
		}
	}
	s.collections = next
	return nil
}

func (s *collectionStubSource) ListCollectionPosts(ctx context.Context, publisher, slug string, offset, take int) (network.Page, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	list := append([]network.Post(nil), s.posts[slug]...)
	if offset >= len(list) {
		return network.Page{Total: len(list)}, nil
	}
	end := offset + take
	if take <= 0 || end > len(list) {
		end = len(list)
	}
	return network.Page{Posts: list[offset:end], Total: len(list)}, nil
}

func (s *collectionStubSource) AddPostToCollection(ctx context.Context, publisher, slug, postID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.added = append(s.added, slug+":"+postID)
	return nil
}

func (s *collectionStubSource) RemovePostFromCollection(ctx context.Context, publisher, slug, postID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.removed = append(s.removed, slug+":"+postID)
	return nil
}

func (s *collectionStubSource) BatchAddPostsToCollection(ctx context.Context, publisher, slug string, postIDs []string) error {
	return nil
}

func (s *collectionStubSource) BatchRemovePostsFromCollection(ctx context.Context, publisher, slug string, postIDs []string) error {
	return nil
}

func TestPostCollectionsPageListsAndCreates(t *testing.T) {
	src := &collectionStubSource{
		fakeSource: &fakeSource{},
		collections: []network.PostCollection{
			{ID: "c1", Slug: "go", Name: "Go Notes", Description: "Server side"},
		},
	}
	app := NewApp(src, network.DefaultServer)
	tt := ui.NewTesterWith(func() {
		app.postCollectionsPage("icat", func() bool { return false })
	}, 900, 900, ui.TesterOptions{Now: testNow})
	defer tt.Close()

	pumpUntil(t, tt, "collections list", func() bool {
		return tt.HasText(locales.Collections()) && tt.HasText("Go Notes") && tt.HasText("Server side")
	})

	if err := tt.Click(locales.CollectionNew()); err != nil {
		t.Fatalf("open create dialog: %v", err)
	}
	pumpUntil(t, tt, "collection dialog", func() bool {
		return tt.HasText(locales.CollectionSlug())
	})
	settleMotion(tt)

	if err := tt.Click(locales.CollectionSlug()); err != nil {
		t.Fatalf("focus slug field: %v", err)
	}
	tt.Type("web")
	if err := tt.Click(locales.CollectionNameField()); err != nil {
		t.Fatalf("focus name field: %v", err)
	}
	tt.Type("Web Notes")
	if err := tt.Click(locales.Create()); err != nil {
		t.Fatalf("save collection: %v", err)
	}
	pumpUntil(t, tt, "collection created", func() bool {
		src.mu.Lock()
		defer src.mu.Unlock()
		return len(src.created) == 1 && tt.HasText("Web Notes")
	})
	src.mu.Lock()
	got := src.created[0]
	src.mu.Unlock()
	if got.Slug != "web" || got.Name != "Web Notes" {
		t.Fatalf("CreatePublisherCollection input = %+v, want slug web name Web Notes", got)
	}
}

func TestPostCollectionsDetailAddsRemovesAndDeletes(t *testing.T) {
	src := &collectionStubSource{
		fakeSource: &fakeSource{},
		collections: []network.PostCollection{
			{ID: "c1", Slug: "go", Name: "Go Notes", Description: "Server side"},
		},
		posts: map[string][]network.Post{
			"go": {{
				ID:           "p1",
				Title:        "Existing post",
				Content:      "body",
				Publisher:    &network.Publisher{ID: "p1", Name: "icat", Nick: "iCat"},
				PublishedAt:  &testNow,
				CreatedAt:    testNow,
				UpdatedAt:    testNow,
				RepliesCount: 1,
			}},
		},
	}
	app := NewApp(src, network.DefaultServer)
	tt := ui.NewTesterWith(func() {
		app.postCollectionsPage("icat", func() bool { return false })
	}, 900, 900, ui.TesterOptions{Now: testNow})
	defer tt.Close()

	pumpUntil(t, tt, "collections list", func() bool { return tt.HasText("Go Notes") })
	if err := tt.Click("Go Notes"); err != nil {
		t.Fatalf("open collection detail: %v", err)
	}
	pumpUntil(t, tt, "collection detail", func() bool {
		return tt.HasText("Existing post") && tt.HasText(locales.CollectionPosts())
	})

	if err := tt.Click(locales.CollectionPostID()); err != nil {
		t.Fatalf("focus post id field: %v", err)
	}
	tt.Type("post-9")
	if err := tt.Click(locales.CollectionAddPost()); err != nil {
		t.Fatalf("add post: %v", err)
	}
	pumpUntil(t, tt, "post added", func() bool {
		src.mu.Lock()
		defer src.mu.Unlock()
		return len(src.added) == 1 && src.added[0] == "go:post-9"
	})

	if err := tt.Click(locales.CollectionRemovePost()); err != nil {
		t.Fatalf("remove post: %v", err)
	}
	pumpUntil(t, tt, "post removed", func() bool {
		src.mu.Lock()
		defer src.mu.Unlock()
		return len(src.removed) == 1 && src.removed[0] == "go:p1"
	})

	// Deleting the collection from its detail header confirms and returns to list.
	if err := tt.Click(locales.Delete()); err != nil {
		t.Fatalf("open delete confirm: %v", err)
	}
	pumpUntil(t, tt, "delete confirm dialog", func() bool {
		return tt.HasText(locales.CollectionDeleteConfirm())
	})
	if err := tt.Click(locales.CollectionDelete()); err != nil {
		t.Fatalf("confirm collection delete: %v", err)
	}
	pumpUntil(t, tt, "collection deleted", func() bool {
		src.mu.Lock()
		defer src.mu.Unlock()
		return len(src.deleted) == 1 && src.deleted[0] == "go"
	})
}
