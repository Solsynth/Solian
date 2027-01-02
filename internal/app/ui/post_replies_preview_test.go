package ui

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf/ui"
)

type lazyRepliesSource struct {
	*fakeSource
	mu      sync.Mutex
	calls   map[string][]int
	replies map[string][]network.Post
}

func (s *lazyRepliesSource) ListPostReplies(ctx context.Context, postID string, offset, take int) (network.Page, error) {
	s.mu.Lock()
	s.calls[postID] = append(s.calls[postID], take)
	reps := append([]network.Post(nil), s.replies[postID]...)
	s.mu.Unlock()
	return network.Page{Posts: reps, Total: len(reps)}, nil
}

func (s *lazyRepliesSource) callsWithTake(postID string, take int) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := 0
	for _, got := range s.calls[postID] {
		if got == take {
			n++
		}
	}
	return n
}

func TestPostRepliesPreviewLoadsOnlyWhenVisible(t *testing.T) {
	target := makePost("target", "Target post", "Target body", 10*time.Minute)
	target.RepliesCount = 2
	target.Attachments = nil

	var posts []network.Post
	tall := strings.Repeat("A long line of filler content that keeps the card tall.\n\n", 12)
	for i := range 4 {
		p := makePost("filler-"+string(rune('a'+i)), "Filler post", tall, time.Duration(i+1)*time.Hour)
		p.Attachments = nil
		posts = append(posts, p)
	}
	posts = append(posts, target)

	first := makePost("reply-1", "", "First previewed reply", 5*time.Minute)
	src := &lazyRepliesSource{
		fakeSource: &fakeSource{},
		calls:      map[string][]int{},
		replies:    map[string][]network.Post{"target": {first}},
	}
	src.setTimeline(func(network.TimelineQuery) (network.TimelinePage, error) {
		return network.TimelinePage{Items: timelineEventsOf(posts)}, nil
	})
	_, tt := newTestApp(src, 1280, 700)
	defer tt.Close()

	pumpUntil(t, tt, "feed loaded", func() bool { return tt.HasText("Filler post") })
	// Even if the target row sits in the list's overscan, its preview is not
	// in view yet and must not request replies.
	for range 5 {
		tt.Frame()
	}
	if n := src.callsWithTake("target", postReplyPreviewCount); n != 0 {
		t.Fatalf("preview fetched %d times before visible", n)
	}

	tt.Scroll(ui.Point{X: 640, Y: 350}, 0, 4000)
	pumpUntil(t, tt, "target preview visible", func() bool {
		return tt.HasText("Target post") && tt.HasText("First previewed reply") &&
			src.callsWithTake("target", postReplyPreviewCount) > 0
	})
	if n := src.callsWithTake("target", postReplyPreviewCount); n != 1 {
		t.Fatalf("preview fetched %d times, want once", n)
	}
}

func TestPostDetailRepliesLoadOnlyWhenSectionVisible(t *testing.T) {
	post := makePost("long", "Long detail", strings.Repeat("A long paragraph in the detail body.\n\n", 60), 5*time.Minute)
	post.Attachments = nil
	post.RepliesCount = 4
	replies := []network.Post{
		makePost("r1", "", "First detail reply", 4*time.Minute),
		makePost("r2", "", "Second detail reply", 3*time.Minute),
		makePost("r3", "", "Third detail reply", 2*time.Minute),
		makePost("r4", "", "Fourth detail reply", time.Minute),
	}
	for _, r := range replies {
		r.Attachments = nil
	}
	base := &fakeSource{}
	base.setTimeline(func(network.TimelineQuery) (network.TimelinePage, error) {
		return network.TimelinePage{Items: timelineEventsOf([]network.Post{post})}, nil
	})
	src := &lazyRepliesSource{
		fakeSource: base,
		calls:      map[string][]int{},
		replies:    map[string][]network.Post{"long": replies},
	}
	app, tt := newTestApp(src, 1510, 800)
	defer tt.Close()

	pumpUntil(t, tt, "detail post loaded", func() bool { return tt.HasText("Long detail") })
	if err := tt.Click("Long detail"); err != nil {
		t.Fatalf("open long detail: %v", err)
	}
	pumpUntil(t, tt, "detail pane open", func() bool { return app.nav.PanePost.Peek() != nil })
	for range 4 {
		tt.Frame()
	}
	if n := src.callsWithTake("long", pageSize); n != 0 {
		t.Fatalf("detail replies fetched %d times before section visible", n)
	}

	tt.Scroll(ui.Point{X: 1130, Y: 400}, 0, 3000)
	pumpUntil(t, tt, "detail replies visible", func() bool {
		return src.callsWithTake("long", pageSize) > 0 && tt.HasText("Fourth detail reply")
	})
	if n := src.callsWithTake("long", pageSize); n != 1 {
		t.Fatalf("detail replies fetched %d times, want once", n)
	}
}

func TestPostDetailReplyCardsHideReferencedParent(t *testing.T) {
	detail := makePost("detail", "Detail post", "Detail body", 10*time.Minute)
	detail.Attachments = nil
	detail.RepliesCount = 1
	reply := makePost("reply-child", "", "Reply pointing back", 5*time.Minute)
	reply.Attachments = nil
	parent := detail
	reply.RepliedPost = &parent

	base := &fakeSource{}
	base.setTimeline(func(network.TimelineQuery) (network.TimelinePage, error) {
		return network.TimelinePage{Items: timelineEventsOf([]network.Post{detail})}, nil
	})
	src := &lazyRepliesSource{
		fakeSource: base,
		calls:      map[string][]int{},
		replies:    map[string][]network.Post{"detail": {reply}},
	}
	app, tt := newTestApp(src, 1510, 800)
	defer tt.Close()

	pumpUntil(t, tt, "detail post loaded", func() bool { return tt.HasText("Detail post") })
	if err := tt.Click("Detail post"); err != nil {
		t.Fatalf("open detail: %v", err)
	}
	pumpUntil(t, tt, "detail reply loaded", func() bool {
		return app.nav.PanePost.Peek() != nil && tt.HasText("Reply pointing back")
	})
	if tt.HasText(locales.RepliedTo()) {
		t.Fatalf("detail reply card shows the referenced parent; texts = %q", tt.Texts())
	}
}

func TestPostRepliesPreviewCachedAcrossListRecycle(t *testing.T) {
	target := makePost("target", "Target post", "Target body", 10*time.Minute)
	target.RepliesCount = 2
	target.Attachments = nil

	posts := []network.Post{target}
	tall := strings.Repeat("A long line of filler content that keeps the card tall.\n\n", 14)
	for i := range 8 {
		p := makePost("filler-"+string(rune('a'+i)), "Filler post", tall, time.Duration(i+1)*time.Hour)
		p.Attachments = nil
		posts = append(posts, p)
	}

	first := makePost("reply-1", "", "Cached previewed reply", 5*time.Minute)
	src := &lazyRepliesSource{
		fakeSource: &fakeSource{},
		calls:      map[string][]int{},
		replies:    map[string][]network.Post{"target": {first}},
	}
	src.setTimeline(func(network.TimelineQuery) (network.TimelinePage, error) {
		return network.TimelinePage{Items: timelineEventsOf(posts)}, nil
	})
	_, tt := newTestApp(src, 1280, 700)
	defer tt.Close()

	// Visible at the top: loads once.
	pumpUntil(t, tt, "target preview loaded", func() bool {
		return tt.HasText("Target post") && tt.HasText("Cached previewed reply") &&
			src.callsWithTake("target", postReplyPreviewCount) == 1
	})

	// Scroll far enough down that ui.List drops the target row past overscan.
	for range 8 {
		tt.Scroll(ui.Point{X: 640, Y: 350}, 0, 1200)
		tt.Frame()
	}
	pumpUntil(t, tt, "target row recycled", func() bool {
		return !tt.HasText("Target post")
	})

	// Scroll back up to remount target: cached reply renders with no refetch.
	for range 12 {
		tt.Scroll(ui.Point{X: 640, Y: 350}, 0, -1200)
		tt.Frame()
	}
	pumpUntil(t, tt, "target row remounted", func() bool {
		return tt.HasText("Target post") && tt.HasText("Cached previewed reply")
	})
	for range 4 {
		tt.Frame()
	}
	if n := src.callsWithTake("target", postReplyPreviewCount); n != 1 {
		t.Fatalf("preview fetched %d times after scrolling away and back, want once", n)
	}
}

type blockingRepliesSource struct {
	*fakeSource
	mu       sync.Mutex
	calls    int
	started  chan struct{}
	release  chan struct{}
	canceled chan bool
	replies  []network.Post
}

func (s *blockingRepliesSource) ListPostReplies(ctx context.Context, postID string, offset, take int) (network.Page, error) {
	if postID != "target" || take != postReplyPreviewCount {
		return network.Page{}, nil
	}
	s.mu.Lock()
	s.calls++
	first := s.calls == 1
	s.mu.Unlock()
	if first {
		close(s.started)
	}
	select {
	case <-s.release:
		s.canceled <- ctx.Err() != nil
		return network.Page{Posts: s.replies, Total: len(s.replies)}, nil
	case <-ctx.Done():
		s.canceled <- true
		return network.Page{}, ctx.Err()
	}
}

func TestPostRepliesPreviewInFlightSurvivesListRecycle(t *testing.T) {
	target := makePost("target", "Target post", "Target body", 10*time.Minute)
	target.RepliesCount = 1
	target.Attachments = nil

	posts := []network.Post{target}
	tall := strings.Repeat("A long line of filler content that keeps the card tall.\n\n", 14)
	for i := range 8 {
		p := makePost("filler-"+string(rune('a'+i)), "Filler post", tall, time.Duration(i+1)*time.Hour)
		p.Attachments = nil
		posts = append(posts, p)
	}

	first := makePost("reply-1", "", "In-flight reply", 5*time.Minute)
	src := &blockingRepliesSource{
		fakeSource: &fakeSource{},
		started:    make(chan struct{}),
		release:    make(chan struct{}),
		canceled:   make(chan bool, 4),
		replies:    []network.Post{first},
	}
	src.setTimeline(func(network.TimelineQuery) (network.TimelinePage, error) {
		return network.TimelinePage{Items: timelineEventsOf(posts)}, nil
	})
	_, tt := newTestApp(src, 1280, 700)
	defer tt.Close()

	// Wait until the first request is in flight.
	pumpUntil(t, tt, "request started", func() bool {
		select {
		case <-src.started:
			return true
		default:
			return false
		}
	})

	// Scroll target out past overscan while the fetch is still in flight.
	for range 8 {
		tt.Scroll(ui.Point{X: 640, Y: 350}, 0, 1200)
		tt.Frame()
	}
	pumpUntil(t, tt, "target recycled while loading", func() bool {
		return !tt.HasText("Target post")
	})

	// Finish the request and verify it was NOT canceled by row recycling.
	close(src.release)
	if wasCanceled := <-src.canceled; wasCanceled {
		t.Fatal("in-flight preview fetch was canceled when row left visible area")
	}

	// Scroll back up: cached result appears without starting a second request.
	for range 12 {
		tt.Scroll(ui.Point{X: 640, Y: 350}, 0, -1200)
		tt.Frame()
	}
	pumpUntil(t, tt, "target shows finished reply", func() bool {
		return tt.HasText("Target post") && tt.HasText("In-flight reply")
	})
	src.mu.Lock()
	calls := src.calls
	src.mu.Unlock()
	if calls != 1 {
		t.Fatalf("preview fetched %d times, want once", calls)
	}
}

func TestPostRepliesPreviewClearedWhenViewUnmounts(t *testing.T) {
	target := makePost("target", "Category target", "Target body", 10*time.Minute)
	target.RepliesCount = 1
	target.Attachments = nil
	first := makePost("reply-1", "", "Category reply", 5*time.Minute)

	base := &fakeSource{}
	base.setTimeline(func(network.TimelineQuery) (network.TimelinePage, error) {
		return network.TimelinePage{}, nil
	})
	base.setList(func(q network.Query) (network.Page, error) {
		if q.Category == "tech" {
			return network.Page{Posts: []network.Post{target}, Total: 1}, nil
		}
		return network.Page{}, nil
	})
	src := &lazyRepliesSource{
		fakeSource: base,
		calls:      map[string][]int{},
		replies:    map[string][]network.Post{"target": {first}},
	}
	app, tt := newTestApp(src, 1280, 700)
	defer tt.Close()

	// Mount category view and load preview once.
	app.openCategory(network.Category{Slug: "tech", Name: "Tech"})
	pumpUntil(t, tt, "category preview loaded", func() bool {
		return tt.HasText("Category target") && tt.HasText("Category reply") &&
			src.callsWithTake("target", postReplyPreviewCount) == 1
	})

	// Unmount the category view by navigating back.
	app.popRoute()
	pumpUntil(t, tt, "category unmounted", func() bool {
		return !tt.HasText("Category target")
	})

	// Mount the category view again: cache was cleared on unmount, so it fetches fresh.
	app.openCategory(network.Category{Slug: "tech", Name: "Tech"})
	pumpUntil(t, tt, "category preview reloaded", func() bool {
		return tt.HasText("Category target") && tt.HasText("Category reply") &&
			src.callsWithTake("target", postReplyPreviewCount) == 2
	})
}
