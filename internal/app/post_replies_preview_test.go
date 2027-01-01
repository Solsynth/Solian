package app

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"solian/internal/network"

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
	pumpUntil(t, tt, "detail pane open", func() bool { return app.nav.panePost.Peek() != nil })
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
