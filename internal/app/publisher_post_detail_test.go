package app

import (
	"context"
	"errors"
	"net/http"
	"sync"
	"testing"
	"time"

	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf/ui"
)

type publisherPostDetailStub struct {
	*fakeSource
	mu           sync.Mutex
	post         network.Post
	getErr       error
	analytics    network.PostAnalytics
	analyticsErr error
	pinModes     []int
	unpins       int
	visibilities []int
	publishes    int
	unpublishes  int
	deleted      []string
	analyticsReq []int
}

type publisherPostDetailStubState struct {
	pinModes     []int
	unpins       int
	visibilities []int
	publishes    int
	unpublishes  int
	deleted      []string
	analyticsReq []int
}

func newPublisherPostDetailStub(post network.Post) *publisherPostDetailStub {
	return &publisherPostDetailStub{fakeSource: &fakeSource{}, post: post}
}

func (s *publisherPostDetailStub) state() publisherPostDetailStubState {
	s.mu.Lock()
	defer s.mu.Unlock()
	return publisherPostDetailStubState{
		pinModes:     append([]int(nil), s.pinModes...),
		unpins:       s.unpins,
		visibilities: append([]int(nil), s.visibilities...),
		publishes:    s.publishes,
		unpublishes:  s.unpublishes,
		deleted:      append([]string(nil), s.deleted...),
		analyticsReq: append([]int(nil), s.analyticsReq...),
	}
}

func (s *publisherPostDetailStub) setGetErr(err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.getErr = err
}

func (s *publisherPostDetailStub) GetPost(ctx context.Context, id string) (network.Post, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.getErr != nil {
		return network.Post{}, s.getErr
	}
	if s.post.ID != id {
		return network.Post{}, &network.APIError{Status: http.StatusNotFound, Message: "Post not found."}
	}
	return s.post, nil
}

func (s *publisherPostDetailStub) PinPost(ctx context.Context, id string, mode int) (network.Post, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pinModes = append(s.pinModes, mode)
	m := mode
	s.post.PinMode = &m
	return s.post, nil
}

func (s *publisherPostDetailStub) UnpinPost(ctx context.Context, id string) (network.Post, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.unpins++
	s.post.PinMode = nil
	return s.post, nil
}

func (s *publisherPostDetailStub) PublishPost(ctx context.Context, id string) (network.Post, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.publishes++
	published := testNow
	s.post.DraftedAt = nil
	s.post.PublishedAt = &published
	return s.post, nil
}

func (s *publisherPostDetailStub) UnpublishPost(ctx context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.unpublishes++
	return nil
}

func (s *publisherPostDetailStub) SetPostVisibility(ctx context.Context, id string, visibility int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.visibilities = append(s.visibilities, visibility)
	s.post.Visibility = visibility
	return nil
}

func (s *publisherPostDetailStub) GetPostAnalytics(ctx context.Context, id string, days int) (network.PostAnalytics, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.analyticsReq = append(s.analyticsReq, days)
	if s.analyticsErr != nil {
		return network.PostAnalytics{}, s.analyticsErr
	}
	return s.analytics, nil
}

func (s *publisherPostDetailStub) DeletePost(ctx context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.deleted = append(s.deleted, id)
	return nil
}

func (s *publisherPostDetailStub) UpdatePost(ctx context.Context, id string, req network.CreatePostRequest) (network.Post, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.post.Title = req.Title
	s.post.Description = req.Description
	s.post.Content = req.Content
	return s.post, nil
}

func detailTestPost() network.Post {
	p := makePost("p1", "Managed post", "Body of the managed post", 10*time.Minute)
	p.Visibility = network.PostVisibilityPrivate
	p.ViewsTotal = 154
	p.Upvotes = 61
	p.Downvotes = 62
	p.RepliesCount = 63
	p.BoostCount = 64
	p.AwardedScore = 987
	p.Tags = []network.Tag{{Slug: "go", Name: "Go"}}
	p.Categories = []network.Category{{Slug: "study", Name: "Study"}}
	p.Meta = map[string]any{"source": "api", "weight": float64(2)}
	return p
}

func newPublisherPostDetailTester(t *testing.T, src Source, pubName, postID string) (*App, *ui.Tester) {
	t.Helper()
	app := NewApp(src, network.DefaultServer)
	tt := ui.NewTesterWith(func() {
		app.publisherPostDetailPage(pubName, postID, func() bool { return false })
	}, 900, 1600, ui.TesterOptions{Now: testNow})
	return app, tt
}

func TestPublisherPostDetailPageShowsDetailsAndAnalytics(t *testing.T) {
	stub := newPublisherPostDetailStub(detailTestPost())
	stub.analytics = network.PostAnalytics{
		Kind: "post", ResourceID: "p1", WindowDays: 30,
		Events: []network.PostAnalyticsEventSummary{
			{Event: "view", Total: 12, Humans: 10, Bots: 2, UniqueVisitors: 7},
		},
	}
	_, tt := newPublisherPostDetailTester(t, stub, "icat", "p1")
	defer tt.Close()

	pumpUntil(t, tt, "post detail", func() bool {
		return tt.HasText("Managed post") && tt.HasText(locales.Details()) &&
			tt.HasText(locales.AnalyticsEventMeta(10, 2, 7))
	})
	for _, want := range []string{
		locales.PostType(), locales.PostTypePost(),
		locales.PostVisibilityPrivate(), "iCat · @icat",
		locales.PostMetricPublished(), locales.PostMetricCreated(),
		locales.PostMetricViews(), "154",
		locales.PostMetricUp(), "61", locales.PostMetricDown(), "62",
		locales.PostMetricScore(), "987",
		locales.Attachments(), locales.Tags(), locales.Categories(),
		"#Go", "Study", "source", "api",
		locales.Analytics(), locales.AnalyticsEventView(), "12",
		locales.AnalyticsLastDays(30),
	} {
		if !tt.HasText(want) {
			t.Fatalf("missing %q in detail page; texts = %q", want, tt.Texts())
		}
	}
	if got := stub.state().analyticsReq; len(got) != 1 || got[0] != 30 {
		t.Fatalf("analytics requests = %v, want [30]", got)
	}

	// Switching the analytics window refetches for the chosen range.
	if err := tt.Click(locales.AnalyticsLastDays(30)); err != nil {
		t.Fatalf("open analytics window menu: %v", err)
	}
	if err := tt.ChooseMenuItem(locales.AnalyticsLastDays(7)); err != nil {
		t.Fatalf("choose 7-day window: %v", err)
	}
	pumpUntil(t, tt, "7-day analytics", func() bool {
		got := stub.state().analyticsReq
		return len(got) == 2 && got[0] == 30 && got[1] == 7 && tt.HasText(locales.AnalyticsLastDays(7))
	})
}

func TestPublisherPostDetailPageRetriesAfterLoadError(t *testing.T) {
	stub := newPublisherPostDetailStub(detailTestPost())
	stub.setGetErr(errors.New("network down"))
	_, tt := newPublisherPostDetailTester(t, stub, "icat", "p1")
	defer tt.Close()

	pumpUntil(t, tt, "load error", func() bool {
		return tt.HasText(locales.FailedLoad()) && tt.HasText("network down")
	})
	stub.setGetErr(nil)
	if err := tt.Click(locales.Retry()); err != nil {
		t.Fatalf("retry load: %v", err)
	}
	pumpUntil(t, tt, "post after retry", func() bool {
		return tt.HasText("Managed post") && tt.HasText(locales.PostMetricViews())
	})
}

func TestPublisherPostDetailPageNotFound(t *testing.T) {
	stub := newPublisherPostDetailStub(detailTestPost())
	_, tt := newPublisherPostDetailTester(t, stub, "icat", "missing")
	defer tt.Close()

	pumpUntil(t, tt, "post not found", func() bool { return tt.HasText(locales.PostNotFound()) })
	if tt.HasText(locales.PostMetricViews()) {
		t.Fatalf("not-found page should not show post details; texts = %q", tt.Texts())
	}
}

func TestPublisherPostDetailPageSignInState(t *testing.T) {
	_, tt := newPublisherPostDetailTester(t, &fakeSource{}, "icat", "p1")
	defer tt.Close()

	pumpUntil(t, tt, "sign in state", func() bool {
		return tt.HasText(locales.SignIn()) && tt.HasText(locales.PublisherPostsSignInBody())
	})
}

func TestPublisherPostDetailPagePinModes(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*network.Post)
		pick   string
		want   int
	}{
		{
			name:   "publisher",
			mutate: func(p *network.Post) {},
			pick:   locales.PublisherPage(),
			want:   network.PostPinModePublisher,
		},
		{
			name:   "realm",
			mutate: func(p *network.Post) { p.Realm = &network.Realm{Slug: "go", Name: "Go"} },
			pick:   locales.RealmPage(),
			want:   network.PostPinModeRealm,
		},
		{
			name: "reply",
			mutate: func(p *network.Post) {
				parent := "parent-1"
				p.RepliedPostID = &parent
			},
			pick: locales.ReplyPage(),
			want: network.PostPinModeReply,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			post := detailTestPost()
			tc.mutate(&post)
			stub := newPublisherPostDetailStub(post)
			_, tt := newPublisherPostDetailTester(t, stub, "icat", "p1")
			defer tt.Close()

			pumpUntil(t, tt, "post detail", func() bool { return tt.HasText("Managed post") })
			if err := tt.Click(locales.PinPost()); err != nil {
				t.Fatalf("open pin menu: %v", err)
			}
			if tc.name == "publisher" {
				if err := tt.ChooseMenuItem(locales.RealmPage()); err == nil {
					t.Fatalf("realm pin option should be disabled without a realm")
				}
			}
			if tc.name == "reply" {
				if err := tt.ChooseMenuItem(locales.PublisherPage()); err == nil {
					t.Fatalf("reply posts should only offer reply-page pinning")
				}
			}
			if err := tt.ChooseMenuItem(tc.pick); err != nil {
				t.Fatalf("choose %s pin: %v", tc.pick, err)
			}
			pumpUntil(t, tt, "post pinned", func() bool {
				got := stub.state().pinModes
				return len(got) == 1 && got[0] == tc.want &&
					tt.HasText(locales.PinnedPost()) && tt.HasText(locales.UnpinPost()) && !tt.HasText(locales.PinPost())
			})

			if err := tt.Click(locales.UnpinPost()); err != nil {
				t.Fatalf("unpin post: %v", err)
			}
			pumpUntil(t, tt, "post unpinned", func() bool {
				return stub.state().unpins == 1 && tt.HasText(locales.PinPost()) && !tt.HasText(locales.PinnedPost())
			})
		})
	}
}

func TestPublisherPostDetailPageChangesVisibility(t *testing.T) {
	stub := newPublisherPostDetailStub(detailTestPost())
	_, tt := newPublisherPostDetailTester(t, stub, "icat", "p1")
	defer tt.Close()

	pumpUntil(t, tt, "post detail", func() bool { return tt.HasText("Managed post") })
	if err := tt.Click(locales.ChangeVisibility()); err != nil {
		t.Fatalf("open visibility menu: %v", err)
	}
	if err := tt.ChooseMenuItem(locales.PostVisibilityPublic()); err != nil {
		t.Fatalf("choose public visibility: %v", err)
	}
	pumpUntil(t, tt, "visibility updated", func() bool {
		got := stub.state().visibilities
		return len(got) == 1 && got[0] == network.PostVisibilityPublic &&
			tt.HasText(locales.PostVisibilityPublic()) && !tt.HasText(locales.PostVisibilityPrivate())
	})
}

func TestPublisherPostDetailPagePublishStateToggle(t *testing.T) {
	post := detailTestPost()
	drafted := testNow.Add(-time.Hour)
	post.DraftedAt = &drafted
	post.PublishedAt = nil
	stub := newPublisherPostDetailStub(post)
	_, tt := newPublisherPostDetailTester(t, stub, "icat", "p1")
	defer tt.Close()

	pumpUntil(t, tt, "draft post", func() bool {
		return tt.HasText("Managed post") && tt.HasText(locales.PostPublishNow()) && tt.HasText(locales.PostMetricDrafted())
	})
	if err := tt.Click(locales.PostPublishNow()); err != nil {
		t.Fatalf("publish draft: %v", err)
	}
	pumpUntil(t, tt, "post published", func() bool {
		return stub.state().publishes == 1 && tt.HasText(locales.DraftUnschedule()) &&
			!tt.HasText(locales.PostPublishNow()) && !tt.HasText(locales.PostMetricDrafted())
	})

	if err := tt.Click(locales.DraftUnschedule()); err != nil {
		t.Fatalf("move back to draft: %v", err)
	}
	pumpUntil(t, tt, "post moved back to draft", func() bool {
		return stub.state().unpublishes == 1 && tt.HasText(locales.PostPublishNow()) &&
			tt.HasText(locales.PostMetricDrafted()) && !tt.HasText(locales.DraftUnschedule())
	})
}

func TestPublisherPostDetailPageEditsAndDeletes(t *testing.T) {
	stub := newPublisherPostDetailStub(detailTestPost())
	app, tt := newPublisherPostDetailTester(t, stub, "icat", "p1")
	defer tt.Close()

	pumpUntil(t, tt, "post detail", func() bool { return tt.HasText("Managed post") })
	if err := tt.Click(locales.Edit()); err != nil {
		t.Fatalf("edit post: %v", err)
	}
	pumpUntil(t, tt, "compose edit route", func() bool {
		return app.nav.router.Path() == pathComposePost && app.compose.momentState != nil &&
			app.compose.momentState.editingID == "p1" && app.compose.momentState.title.Peek() == "Managed post"
	})

	if err := tt.Click(locales.Delete()); err != nil {
		t.Fatalf("delete post: %v", err)
	}
	pumpUntil(t, tt, "delete confirm", func() bool {
		return tt.HasText(locales.PublisherPostDeleteConfirm())
	})
	if err := tt.Click(locales.Delete()); err != nil {
		t.Fatalf("confirm delete: %v", err)
	}
	pumpUntil(t, tt, "post deleted and back to posts", func() bool {
		got := stub.state().deleted
		return len(got) == 1 && got[0] == "p1" && app.nav.router.Path() == publisherPostsPath("icat")
	})
}

// The analytics card reports an unavailable endpoint inline and retries it.
func TestPublisherPostDetailPageAnalyticsUnavailable(t *testing.T) {
	stub := newPublisherPostDetailStub(detailTestPost())
	stub.analyticsErr = errors.New("analytics offline")
	_, tt := newPublisherPostDetailTester(t, stub, "icat", "p1")
	defer tt.Close()

	pumpUntil(t, tt, "analytics unavailable", func() bool {
		return tt.HasText("Managed post") && tt.HasText(locales.AnalyticsUnavailable())
	})
	stub.mu.Lock()
	stub.analyticsErr = nil
	stub.analytics = network.PostAnalytics{
		Kind: "post", ResourceID: "p1", WindowDays: 30,
		Events: []network.PostAnalyticsEventSummary{
			{Event: "view", Total: 3, Humans: 3, Bots: 0, UniqueVisitors: 2},
		},
	}
	stub.mu.Unlock()
	if err := tt.Click(locales.Retry()); err != nil {
		t.Fatalf("retry analytics: %v", err)
	}
	pumpUntil(t, tt, "analytics loaded", func() bool {
		return tt.HasText(locales.AnalyticsEventView()) && tt.HasText(locales.AnalyticsEventMeta(3, 0, 2))
	})
}
