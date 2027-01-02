package ui

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"runtime"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"solian/assets"
	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf/ui"
)

func TestMain(m *testing.M) {
	assets.RegisterFonts()
	assets.RegisterLicenses()
	os.Exit(m.Run())
}

type fakeSource struct {
	mu           sync.Mutex
	list         func(network.Query) (network.Page, error)
	timeline     func(network.TimelineQuery) (network.TimelinePage, error)
	featured     []network.Post
	friends      []FriendEntry
	fetch        func(url string) ([]byte, error)
	replies      map[string][]network.Post
	categories   []network.Category
	tags         []network.Tag
	publishers   map[string]network.Publisher
	reqs         []network.Query
	timelineReqs []network.TimelineQuery
}

func (f *fakeSource) ListFriends(ctx context.Context) ([]FriendEntry, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]FriendEntry(nil), f.friends...), nil
}

func (f *fakeSource) FetchFile(ctx context.Context, url string, limit int64) ([]byte, error) {
	f.mu.Lock()
	fn := f.fetch
	f.mu.Unlock()
	if fn == nil {
		return nil, errors.New("no file fetch configured")
	}
	data, err := fn(url)
	if err != nil {
		return nil, err
	}
	if limit > 0 && int64(len(data)) > limit {
		return nil, errors.New("file too large")
	}
	return data, nil
}

func (f *fakeSource) setList(fn func(network.Query) (network.Page, error)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.list = fn
}

func (f *fakeSource) setTimeline(fn func(network.TimelineQuery) (network.TimelinePage, error)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.timeline = fn
}

func (f *fakeSource) ListFeaturedPosts(ctx context.Context) ([]network.Post, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]network.Post(nil), f.featured...), nil
}

func (f *fakeSource) GetPost(ctx context.Context, id string) (network.Post, error) {
	return network.Post{}, nil
}

func (f *fakeSource) ListPostReplies(ctx context.Context, postID string, offset, take int) (network.Page, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	reps := f.replies[postID]
	return network.Page{Posts: reps, Total: len(reps)}, nil
}

func (f *fakeSource) ListCategories(ctx context.Context, offset, take int) (network.CategoryPage, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return network.CategoryPage{Categories: f.categories, Total: len(f.categories)}, nil
}

func (f *fakeSource) ListTags(ctx context.Context, offset, take int) (network.TagPage, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return network.TagPage{Tags: f.tags, Total: len(f.tags)}, nil
}

func (f *fakeSource) GetPublisher(ctx context.Context, name string) (network.Publisher, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if pub, ok := f.publishers[name]; ok {
		return pub, nil
	}
	return network.Publisher{Name: name, Nick: name}, nil
}

func (f *fakeSource) ListPosts(ctx context.Context, q network.Query) (network.Page, error) {
	f.mu.Lock()
	f.reqs = append(f.reqs, q)
	fn := f.list
	f.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return network.Page{}, err
	}
	if fn == nil {
		return network.Page{}, nil
	}
	return fn(q)
}

func (f *fakeSource) requests() []network.Query {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]network.Query(nil), f.reqs...)
}

func (f *fakeSource) timelineRequests() []network.TimelineQuery {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]network.TimelineQuery(nil), f.timelineReqs...)
}

// ListTimeline serves the explicit timeline stub, or adapts a post-list stub
// for tests that only care about the post pages in the feed.
func (f *fakeSource) ListTimeline(ctx context.Context, q network.TimelineQuery) (network.TimelinePage, error) {
	f.mu.Lock()
	f.timelineReqs = append(f.timelineReqs, q)
	fn := f.timeline
	list := f.list
	f.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return network.TimelinePage{}, err
	}
	if fn != nil {
		return fn(q)
	}
	if list == nil || q.Cursor != "" {
		return network.TimelinePage{}, nil
	}
	page, err := list(network.Query{Order: network.OrderLatest, Offset: 0, Take: q.Take})
	if err != nil {
		return network.TimelinePage{}, err
	}
	items := make([]network.TimelineEvent, 0, len(page.Posts))
	for _, post := range page.Posts {
		raw, err := json.Marshal(post)
		if err != nil {
			continue
		}
		items = append(items, network.TimelineEvent{
			ID: "event-" + post.ID, Type: "posts.new", Data: raw, CreatedAt: post.When(),
		})
	}
	return network.TimelinePage{Items: items}, nil
}

func (f *fakeSource) requestCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.reqs) + len(f.timelineReqs)
}

// pumpUntil runs frames until cond holds, turning a hang into a failure
// rather than tuning a timeout.
func pumpUntil(t *testing.T, tt *ui.Tester, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for {
		tt.Frame()
		if cond() {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("%s never happened; texts = %q", what, tt.Texts())
		}
		runtime.Gosched()
		time.Sleep(time.Millisecond)
	}
}

var testNow = time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)

func makePost(id, title, content string, age time.Duration) network.Post {
	when := testNow.Add(-age)
	seen := testNow.Add(-time.Minute)
	return network.Post{
		ID:          id,
		Title:       title,
		Content:     content,
		CreatedAt:   when,
		PublishedAt: &when,
		Publisher: &network.Publisher{
			ID:   "pub-" + id,
			Name: "iCat",
			Nick: "iCat",
			Account: &network.Account{
				ID:      "acc-" + id,
				Name:    "icat",
				Profile: &network.AccountProfile{LastSeenAt: &seen},
			},
			ActivityPub: &network.ActivityPub{FullHandle: "iCat@solian.app"},
		},
		RepliesCount:   2,
		BoostCount:     1,
		Upvotes:        6,
		ViewsTotal:     154,
		ReactionsCount: map[string]int{"party": 6},
		Categories:     []network.Category{{Slug: "study", Name: "学习"}},
		Tags:           []network.Tag{{Slug: "go", Name: "Go"}},
	}
}

func newTestApp(src Source, width, height float32) (*App, *ui.Tester) {
	app := NewApp(src, network.DefaultServer)
	tt := ui.NewTesterWith(app.View, width, height, ui.TesterOptions{Now: testNow})
	return app, tt
}

func timelineEventsOf(posts []network.Post) []network.TimelineEvent {
	items := make([]network.TimelineEvent, 0, len(posts))
	for _, post := range posts {
		raw, err := json.Marshal(post)
		if err != nil {
			continue
		}
		items = append(items, network.TimelineEvent{
			ID: "event-" + post.ID, Type: "posts.new", Data: raw, CreatedAt: post.When(),
		})
	}
	return items
}

// settleMotion runs frames until no transition is still moving, leaving
// the next click on resting controls.
func settleMotion(tt *ui.Tester) {
	for tt.Animating() {
		tt.Frame()
	}
}

func TestExploreRendersSolianFrameAndCards(t *testing.T) {
	first := makePost("p1", "First light", "Hello **Solian**", 5*time.Minute+10*time.Second)
	first.Attachments = []network.Attachment{
		{ID: "att-p1", Name: "demo.mp4", MimeType: "video/mp4", URL: "http://127.0.0.1:1/demo.mp4"},
	}
	edited := testNow.Add(-16*time.Minute - 10*time.Second)
	first.EditedAt = &edited
	second := makePost("p2", "", "A quiet second post", 3*time.Hour)
	second.Attachments = nil
	second.Categories = nil
	second.Tags = nil
	latest := []network.Post{first, second}
	for i := 3; i <= 6; i++ {
		p := makePost("extra-"+strconv.Itoa(i), "Extra post "+strconv.Itoa(i), "More content\nwith a second line\nand a third line", time.Duration(i)*time.Hour)
		latest = append(latest, p)
	}

	src := &fakeSource{
		featured: []network.Post{makePost("feat-1", "Featured spotlight", "Curated highlight body", 20*time.Minute)},
	}
	src.setList(func(q network.Query) (network.Page, error) {
		if q.Offset > 0 {
			return network.Page{}, nil
		}
		return network.Page{Posts: latest, Total: len(latest)}, nil
	})
	app, tt := newTestApp(src, 1510, 949)
	defer tt.Close()

	pumpUntil(t, tt, "the latest posts", func() bool { return tt.HasText("First light") && tt.HasText("Featured spotlight") })
	reqs := src.timelineRequests()
	if len(reqs) != 1 || reqs[0].Cursor != "" || reqs[0].Take != pageSize || reqs[0].Mode != network.TimelinePersonalized {
		t.Fatalf("timeline requests = %+v, want one personalized first page", reqs)
	}
	for _, want := range []string{
		// Frame: title bar, icon rail and page header.
		"Solar Network", "Explore",
		"Dashboard", "Search", "Realms", "Messages", "Account", "Wallet", "Settings", "Menu",
		"Featured posts", "Featured spotlight", "Post",
		// Full post card.
		"First light", "Hello Solian", "iCat", "@icat", "5 minutes ago",
		"学习", "#Go", "Edited 16 minutes ago", "Play video demo.mp4", "React", "Party", "x6",
		"Post by iCat: First light",
		// Compact status card.
		"A quiet second post", "3 hours ago",
	} {
		if !tt.HasText(want) {
			t.Errorf("missing %q; texts = %q", want, tt.Texts())
		}
	}
	if tt.HasText("Online friends") {
		t.Error("online friends strip appeared without any friends (must not fabricate friends from post publishers)")
	}
	if tt.HasText("Open navigation") {
		t.Error("the mobile hamburger appeared on a wide window")
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked reads at %v", u)
	}

	// Collapsing "Featured posts" hides ONLY the featured posts carousel, never the
	// main timeline posts below it.
	if err := tt.Click("Featured posts"); err != nil {
		t.Fatalf("collapse featured: %v", err)
	}
	pumpUntil(t, tt, "the collapsed featured strip", func() bool { return !tt.HasText("Featured spotlight") })
	if !tt.HasText("First light") {
		t.Error("collapsing featured posts hid the main timeline posts")
	}
	if err := tt.Click("Featured posts"); err != nil {
		t.Fatalf("expand featured: %v", err)
	}
	pumpUntil(t, tt, "the expanded featured strip", func() bool { return tt.HasText("Featured spotlight") })

	// The card's context menu copies and opens its web link.
	if err := tt.RightClick("First light"); err != nil {
		t.Fatalf("right click card: %v", err)
	}
	if err := tt.ChooseMenuItem("Copy link"); err != nil {
		t.Fatalf("copy link: %v", err)
	}
	if got := tt.Clipboard(); got != "https://solian.app/posts/p1" {
		t.Errorf("clipboard = %q", got)
	}
	if err := tt.RightClick("First light"); err != nil {
		t.Fatalf("right click card again: %v", err)
	}
	if err := tt.ChooseMenuItem("Open in Solian"); err != nil {
		t.Fatalf("open in Solian: %v", err)
	}
	if urls := tt.OpenedURLs(); len(urls) != 1 || urls[0] != "https://solian.app/posts/p1" {
		t.Errorf("opened URLs = %v", urls)
	}

	// Dark theme shortcut.
	tt.Key(ui.Cmd|ui.Shift, ui.KeyD)
	tt.Frame()
	if app.shell.dark == nil || !app.shell.dark.Peek() {
		t.Error("theme shortcut did not switch to dark")
	}
	tt.Key(ui.Cmd|ui.Shift, ui.KeyD)
	tt.Frame()
	if app.shell.dark.Peek() {
		t.Error("theme shortcut did not switch back")
	}

	// Cmd+R refreshes.
	before := src.requestCount()
	tt.Key(ui.Cmd, ui.KeyR)
	pumpUntil(t, tt, "the shortcut refresh", func() bool {
		return src.requestCount() > before && !app.timeline.refreshing.Peek()
	})

	// Hovering the feed's top edge shows the refresh pill, and clicking it
	// asks again.
	tt.MoveTo(ui.Point{X: 755, Y: 50})
	tt.Frame()
	if !tt.Animating() {
		t.Error("the hover refresh pill did not animate in")
	}
	tt.Advance(200 * time.Millisecond)
	if !tt.HasText("Refresh") {
		t.Fatalf("hover refresh pill missing: %q", tt.Texts())
	}
	before = src.requestCount()
	if err := tt.Click("Refresh"); err != nil {
		t.Fatalf("refresh pill: %v", err)
	}
	pumpUntil(t, tt, "the hover refresh", func() bool {
		return src.requestCount() > before && !app.timeline.refreshing.Peek()
	})

	// Moving down into the feed hides the pill; scrolling moves the feed
	// under the header so the header's pills appear.
	tt.MoveTo(ui.Point{X: 755, Y: 500})
	pumpUntil(t, tt, "the refresh pill to hide", func() bool { return !tt.HasText("Refresh") })
	tt.Scroll(ui.Point{X: 755, Y: 500}, 0, 300)
	pumpUntil(t, tt, "the feed to scroll", func() bool { return app.timeline.scroll.Y() > 12 })
	// Crossing the threshold morphs the header from flat to pills with an
	// animation, not in a single frame.
	if !tt.Animating() {
		t.Error("the header's flat-to-pill change did not animate")
	}

	// Check the snackbar toast helper directly (all rail items are wired now).
	showSnackbar(app.timeline.c, "Legacy is coming soon")
	pumpUntil(t, tt, "the placeholder toast", func() bool { return tt.HasText("Legacy is coming soon") })
}

func TestExploreRefreshGestureAndSpinner(t *testing.T) {
	gate := make(chan struct{})
	src := &fakeSource{}
	var call atomic.Int32
	src.setTimeline(func(q network.TimelineQuery) (network.TimelinePage, error) {
		if call.Add(1) > 1 {
			<-gate
		}
		return network.TimelinePage{
			Items: timelineEventsOf([]network.Post{
				makePost("p1", "Top post", "Hello Solar Network", time.Minute),
			}),
		}, nil
	})
	app, tt := newTestApp(src, 1510, 949)
	defer func() {
		select {
		case <-gate:
		default:
			close(gate)
		}
		tt.Close()
	}()

	pumpUntil(t, tt, "initial post", func() bool { return tt.HasText("Top post") })

	// Trackpad pull gesture at the top triggers refresh and shows the spinner.
	before := src.requestCount()
	pt := ui.Point{X: 755, Y: 300}
	tt.SendScroll(pt, ui.ScrollEvent{Precise: true, Phase: ui.ScrollBegan})
	for range 4 {
		tt.SendScroll(pt, ui.ScrollEvent{DY: -45, Precise: true, Phase: ui.ScrollMoved})
	}
	tt.SendScroll(pt, ui.ScrollEvent{Precise: true, Phase: ui.ScrollEnded})
	pumpUntil(t, tt, "gesture refresh started", func() bool {
		return src.requestCount() > before && app.timeline.refreshing.Peek()
	})
	tt.Advance(220 * time.Millisecond)
	if _, ok := tt.AccessByRole(ui.RoleProgress, "Refresh"); !ok {
		t.Errorf("refresh spinner did not appear during pull refresh")
	}

	close(gate)
	pumpUntil(t, tt, "gesture refresh finished", func() bool {
		return !app.timeline.refreshing.Peek()
	})
	tt.Advance(220 * time.Millisecond)
	if _, ok := tt.AccessByRole(ui.RoleProgress, "Refresh"); ok {
		t.Errorf("refresh spinner stayed visible after refresh finished")
	}
}

func TestExploreLoadsMoreWhenNearEnd(t *testing.T) {
	var page1, page2 []network.Post
	for i := range 20 {
		id := strconv.Itoa(i)
		page1 = append(page1, makePost("post-"+id, "Post "+id, "Body of post "+id, time.Duration(i)*time.Minute))
	}
	for i := 20; i < 25; i++ {
		id := strconv.Itoa(i)
		page2 = append(page2, makePost("post-"+id, "Post "+id, "Body of post "+id, time.Duration(i)*time.Minute))
	}
	// The server repeats the last post of page one; it must not show twice.
	page2 = append([]network.Post{page1[19]}, page2...)

	src := &fakeSource{}
	src.setTimeline(func(q network.TimelineQuery) (network.TimelinePage, error) {
		switch q.Cursor {
		case "":
			items := timelineEventsOf(page1)
			return network.TimelinePage{Items: items, NextCursor: "cursor-2"}, nil
		case "cursor-2":
			return network.TimelinePage{Items: timelineEventsOf(page2), NextCursor: ""}, nil
		}
		return network.TimelinePage{}, nil
	})
	app, tt := newTestApp(src, 1510, 949)
	defer tt.Close()

	pumpUntil(t, tt, "the first page", func() bool { return tt.HasText("Post 0") })
	point := ui.Point{X: 755, Y: 500}
	pumpUntil(t, tt, "the second page request", func() bool {
		if src.requestCount() < 2 {
			tt.Scroll(point, 0, 700)
		}
		return src.requestCount() >= 2
	})
	pumpUntil(t, tt, "the second page", func() bool { return len(app.timeline.eventListPeek()) == 25 })
	reqs := src.timelineRequests()
	if len(reqs) < 2 || reqs[1].Cursor != "cursor-2" || reqs[1].Take != pageSize || reqs[1].Mode != network.TimelinePersonalized {
		t.Errorf("timeline requests = %+v", reqs)
	}
	if app.timeline.hasMorePeek() {
		t.Error("hasMore stayed true after the last page")
	}
}

func TestExploreErrorsRetryAndEmpty(t *testing.T) {
	src := &fakeSource{}
	src.setList(func(network.Query) (network.Page, error) { return network.Page{}, errors.New("offline") })
	_, tt := newTestApp(src, 1510, 949)
	defer tt.Close()

	pumpUntil(t, tt, "the initial error", func() bool {
		return tt.HasText("Couldn't load Explore")
	})
	if !tt.HasText("offline") {
		t.Errorf("error message missing; texts = %q", tt.Texts())
	}

	// Retry succeeds.
	src.setList(func(network.Query) (network.Page, error) {
		return network.Page{Posts: []network.Post{makePost("ok1", "Back online", "It loaded", time.Minute)}, Total: 1}, nil
	})
	if err := tt.Click("Retry"); err != nil {
		t.Fatalf("retry: %v", err)
	}
	pumpUntil(t, tt, "the retried timeline", func() bool { return tt.HasText("Back online") })

	// A failed refresh keeps the posts and raises a toast; refreshing again
	// recovers.
	src.setList(func(network.Query) (network.Page, error) { return network.Page{}, errors.New("offline") })
	tt.Key(ui.Cmd, ui.KeyR)
	pumpUntil(t, tt, "the refresh failure toast", func() bool {
		return tt.HasText("Refresh failed: offline")
	})
	if !tt.HasText("Back online") {
		t.Errorf("posts vanished on a failed refresh; texts = %q", tt.Texts())
	}
	src.setList(func(network.Query) (network.Page, error) {
		return network.Page{Posts: []network.Post{makePost("ok2", "Freshly loaded", "New page", time.Second)}, Total: 1}, nil
	})
	tt.Key(ui.Cmd, ui.KeyR)
	pumpUntil(t, tt, "the recovered refresh", func() bool { return tt.HasText("Freshly loaded") })
	if tt.HasText("Back online") {
		t.Error("stale post remained after a successful refresh")
	}

	// An empty first page shows the empty state, whose Refresh asks again.
	src.setList(func(network.Query) (network.Page, error) { return network.Page{}, nil })
	tt.Key(ui.Cmd, ui.KeyR)
	pumpUntil(t, tt, "the empty state", func() bool { return tt.HasText("Nothing here yet") })
	before := src.requestCount()
	if err := tt.Click("Refresh"); err != nil {
		t.Fatalf("empty-state refresh: %v", err)
	}
	pumpUntil(t, tt, "the empty refresh", func() bool { return src.requestCount() > before })
}

func TestExploreNarrowFrameUsesBottomNav(t *testing.T) {
	src := &fakeSource{}
	src.setList(func(network.Query) (network.Page, error) {
		return network.Page{Posts: []network.Post{makePost("m1", "Narrow post", "A post on a phone-sized window", time.Minute)}, Total: 1}, nil
	})
	app, tt := newTestApp(src, 430, 780)
	_ = app
	defer tt.Close()

	pumpUntil(t, tt, "the narrow post", func() bool { return tt.HasText("Narrow post") })
	if !tt.HasText("Open navigation") {
		t.Fatalf("hamburger missing in narrow frame: %q", tt.Texts())
	}
	nav, ok := tt.Find("Main navigation")
	if !ok || nav.W < 100 {
		t.Fatalf("bottom navigation missing: ok=%v box=%+v", ok, nav)
	}
	for _, want := range []string{"Dashboard", "Explore", "Messages", "Account", "Post"} {
		if !tt.HasText(want) {
			t.Errorf("missing %q in narrow frame; texts = %q", want, tt.Texts())
		}
	}
	if err := tt.Click("Open navigation"); err != nil {
		t.Fatalf("open navigation: %v", err)
	}
	tt.Frame()
	if !tt.Animating() {
		t.Error("expected navigation drawer enter animation to be running")
	}
	tt.Advance(300 * time.Millisecond)
	if !tt.HasText("Not logged in") || !tt.HasText("Tap to sign in") {
		t.Errorf("drawer account header missing: %q", tt.Texts())
	}
	if err := tt.Click("Realms"); err != nil {
		t.Fatalf("drawer realms: %v", err)
	}
	pumpUntil(t, tt, "the realms page", func() bool { return tt.HasText("Community realms") })
}

func TestSnackbarMatchesSolian(t *testing.T) {
	src := &fakeSource{}
	src.setList(func(network.Query) (network.Page, error) {
		return network.Page{
			Posts: []network.Post{makePost("p1", "First light", "Hello world", time.Minute)},
			Total: 1,
		}, nil
	})
	app, tt := newTestApp(src, 1510, 949)
	defer tt.Close()

	pumpUntil(t, tt, "the feed", func() bool { return tt.HasText("First light") })
	showSnackbar(app.timeline.c, "Account is coming soon")
	pumpUntil(t, tt, "the snackbar", func() bool { return tt.HasText("Account is coming soon") })
	if !tt.Animating() {
		t.Error("expected snackbar enter animation to be running")
	}
	tt.Advance(350 * time.Millisecond)
	r, ok := tt.Find("Account is coming soon")
	if !ok {
		t.Fatalf("snackbar missing: %q", tt.Texts())
	}
	if r.W > 400 {
		t.Errorf("snackbar width = %v, want at most 400", r.W)
	}
	if r.Y+r.H < 880 {
		t.Errorf("snackbar at %v, want it floating at the bottom", r)
	}
	if center := r.X + r.W/2; center < 740 || center > 770 {
		t.Errorf("snackbar center x = %v, want centered at 755", center)
	}
	// Advance past the 1.5 s timeout to verify exit motion, then settle.
	tt.Advance(1200 * time.Millisecond)
	if !tt.Animating() {
		t.Error("expected snackbar exit animation to be running")
	}
	tt.Advance(300 * time.Millisecond)
	if tt.HasText("Account is coming soon") {
		t.Errorf("snackbar stayed past its 1.5 s and exit: %q", tt.Texts())
	}
}

func TestExploreFollowsLocale(t *testing.T) {
	src := &fakeSource{}
	src.setList(func(network.Query) (network.Page, error) {
		return network.Page{
			Posts: []network.Post{makePost("p1", "First light", "Hello world", 5*time.Minute)},
			Total: 1,
		}, nil
	})
	_, tt := newTestApp(src, 1510, 949)
	defer tt.Close()

	pumpUntil(t, tt, "the English feed", func() bool {
		return tt.HasText("Explore") && tt.HasText("5 minutes ago")
	})
	tt.SetLocale("zh-Hans")
	pumpUntil(t, tt, "the Chinese feed", func() bool {
		return tt.HasText("探索") && tt.HasText("5分钟前") && tt.HasText("仪表盘")
	})
	if tt.HasText("Explore") || tt.HasText("5 minutes ago") || tt.HasText("Dashboard") {
		t.Errorf("English text remained after switching to zh-Hans: %q", tt.Texts())
	}
}

func TestPostRelatedPages(t *testing.T) {
	mainPost := makePost("p1", "Main timeline post", "Body of main post", 5*time.Minute)
	replyPost := makePost("r1", "", "Great reply content!", 2*time.Minute)
	catPost := makePost("c1", "Study notes", "Filtered by study category", 10*time.Minute)
	shufflePost := makePost("s1", "Shuffled gem", "Randomly picked post", 15*time.Minute)
	pubPost := makePost("u1", "Author showcase", "Post from publisher profile", 30*time.Minute)

	src := &fakeSource{
		replies: map[string][]network.Post{"p1": {replyPost}},
		categories: []network.Category{
			{Slug: "study", Name: "学习", Usage: 42},
		},
		tags: []network.Tag{
			{Slug: "go", Name: "Go", Usage: 18},
		},
		publishers: map[string]network.Publisher{
			"iCat": {ID: "pub-p1", Name: "iCat", Nick: "iCat", Description: "Building Solar Network"},
		},
	}
	src.setList(func(q network.Query) (network.Page, error) {
		switch {
		case q.Category == "study":
			return network.Page{Posts: []network.Post{catPost}, Total: 1}, nil
		case q.Shuffle:
			return network.Page{Posts: []network.Post{shufflePost}, Total: 1}, nil
		case q.Publisher == "iCat":
			return network.Page{Posts: []network.Post{pubPost}, Total: 1}, nil
		default:
			if q.Offset > 0 {
				return network.Page{}, nil
			}
			return network.Page{Posts: []network.Post{mainPost}, Total: 1}, nil
		}
	})

	_, tt := newTestApp(src, 1510, 949)
	defer tt.Close()

	pumpUntil(t, tt, "explore loaded", func() bool { return tt.HasText("Main timeline post") })

	// 1. Clicking a post on wide Explore opens the floating Post Detail side pane.
	if err := tt.Click("Post by iCat: Main timeline post"); err != nil {
		t.Fatalf("open post detail pane: %v", err)
	}
	pumpUntil(t, tt, "detail pane with replies", func() bool {
		return tt.HasText("Post details") && tt.HasText("Great reply content!")
	})
	settleMotion(tt)
	// Promote side pane to full-page Post Detail, then return via back button.
	if err := tt.Click("Open in new page"); err != nil {
		t.Fatalf("open full post detail: %v", err)
	}
	pumpUntil(t, tt, "full post detail", func() bool { return tt.HasText("Back") && tt.HasText("Great reply content!") })
	if err := tt.Click("Back"); err != nil {
		t.Fatalf("back from post detail: %v", err)
	}
	pumpUntil(t, tt, "back on explore", func() bool { return !tt.HasText("Back") && tt.HasText("Main timeline post") })

	// 2. Clicking a category chip on a post opens Category Detail.
	if err := tt.Click("学习"); err != nil {
		t.Fatalf("open category detail: %v", err)
	}
	pumpUntil(t, tt, "category detail posts", func() bool { return tt.HasText("Study notes") })
	if err := tt.Click("Back"); err != nil {
		t.Fatalf("back from category detail: %v", err)
	}
	pumpUntil(t, tt, "back on explore after category", func() bool { return !tt.HasText("Study notes") })

	// 3. Opening Categories & Tags from the filter icon shows both tabs.
	if err := tt.Click("Filter"); err != nil {
		t.Fatalf("open categories page: %v", err)
	}
	pumpUntil(t, tt, "categories page", func() bool { return tt.HasText("Categories & tags") && tt.HasText("42 posts") })
	if err := tt.Click("Tags"); err != nil {
		t.Fatalf("switch to tags tab: %v", err)
	}
	pumpUntil(t, tt, "tags tab", func() bool { return tt.HasText("18 posts") })
	if err := tt.Click("Back"); err != nil {
		t.Fatalf("back from categories: %v", err)
	}
	pumpUntil(t, tt, "back on explore after categories", func() bool { return !tt.HasText("Categories & tags") })

	// 4. Opening Post Shuffle from the ⋮ menu.
	if err := tt.Click("More options"); err != nil {
		t.Fatalf("open entrances menu: %v", err)
	}
	pumpUntil(t, tt, "entrances menu", func() bool { return tt.HasText("Random walk") })
	if err := tt.Click("Random walk"); err != nil {
		t.Fatalf("open shuffle page: %v", err)
	}
	pumpUntil(t, tt, "shuffle posts", func() bool { return tt.HasText("Shuffled gem") && tt.HasText("Shuffle again") })
	if err := tt.Click("Back"); err != nil {
		t.Fatalf("back from shuffle: %v", err)
	}
	pumpUntil(t, tt, "back on explore after shuffle", func() bool { return !tt.HasText("Shuffled gem") })

	// 5. Clicking the publisher opens Publisher Profile.
	if err := tt.Click("iCat"); err != nil {
		t.Fatalf("open publisher profile: %v", err)
	}
	pumpUntil(t, tt, "publisher profile", func() bool {
		return tt.HasText("Building Solar Network") && tt.HasText("Author showcase")
	})
}

// TestDetailPaneAndSubpageAnimate checks the detail pane expands beside the
// feed with motion, and a subpage slides in over Explore rather than
// snapping in place.
func TestDetailPaneAndSubpageAnimate(t *testing.T) {
	post := makePost("p1", "Main timeline post", "Body of main post", 5*time.Minute)
	src := &fakeSource{replies: map[string][]network.Post{}}
	src.setList(func(q network.Query) (network.Page, error) {
		if q.Offset > 0 {
			return network.Page{}, nil
		}
		return network.Page{Posts: []network.Post{post}, Total: 1}, nil
	})
	_, tt := newTestApp(src, 1510, 949)
	defer tt.Close()

	pumpUntil(t, tt, "explore loaded", func() bool { return tt.HasText("Main timeline post") })
	before, ok := tt.Find("Main timeline post")
	if !ok {
		t.Fatal("feed post not found")
	}
	if err := tt.Click("Post by iCat: Main timeline post"); err != nil {
		t.Fatalf("open post detail pane: %v", err)
	}
	tt.Advance(50 * time.Millisecond)
	midPane, ok := tt.Find("Post details")
	if !ok {
		t.Fatal("detail pane not opening")
	}
	midFeed, ok := tt.Find("Main timeline post")
	if !ok {
		t.Fatal("feed post missing while pane opens")
	}
	settleMotion(tt)
	endPane, ok := tt.Find("Post details")
	if !ok {
		t.Fatal("detail pane not open")
	}
	endFeed, ok := tt.Find("Main timeline post")
	if !ok {
		t.Fatal("feed post missing once open")
	}
	if midPane.X <= endPane.X {
		t.Errorf("detail pane did not slide open: mid x=%.1f, end x=%.1f", midPane.X, endPane.X)
	}
	if !(midFeed.X > endFeed.X && endFeed.X < before.X) {
		t.Errorf("feed did not give room as the pane opened: before x=%.1f, mid x=%.1f, end x=%.1f",
			before.X, midFeed.X, endFeed.X)
	}

	// Promoting the pane to the full page slides the subpage in from the right.
	if err := tt.Click("Open in new page"); err != nil {
		t.Fatalf("open full post detail: %v", err)
	}
	tt.Advance(50 * time.Millisecond)
	midBack, ok := tt.Find("Back")
	if !ok {
		t.Fatal("subpage header not entering")
	}
	settleMotion(tt)
	endBack, ok := tt.Find("Back")
	if !ok {
		t.Fatal("subpage header not shown")
	}
	if midBack.X <= endBack.X {
		t.Errorf("subpage did not slide in: mid x=%.1f, end x=%.1f", midBack.X, endBack.X)
	}

	if err := tt.Click("Back"); err != nil {
		t.Fatalf("back from post detail: %v", err)
	}
	settleMotion(tt)

	// Reopening and closing the pane hands the room back with motion too.
	if err := tt.Click("Post by iCat: Main timeline post"); err != nil {
		t.Fatalf("reopen post detail pane: %v", err)
	}
	settleMotion(tt)
	if err := tt.Click("Close"); err != nil {
		t.Fatalf("close post detail pane: %v", err)
	}
	tt.Advance(50 * time.Millisecond)
	midClosed, ok := tt.Find("Main timeline post")
	if !ok {
		t.Fatal("feed post missing while pane closes")
	}
	settleMotion(tt)
	endClosed, ok := tt.Find("Main timeline post")
	if !ok {
		t.Fatal("feed post missing once pane closed")
	}
	if midClosed.X >= endClosed.X {
		t.Errorf("pane did not close with motion: mid feed x=%.1f, end feed x=%.1f", midClosed.X, endClosed.X)
	}
	if endClosed.X < before.X-1 {
		t.Errorf("feed did not regain its full width: before x=%.1f, end x=%.1f", before.X, endClosed.X)
	}
}

func TestTimelineOverflowOpensSheet(t *testing.T) {
	src := &fakeSource{}
	src.setList(func(q network.Query) (network.Page, error) {
		return network.Page{Posts: []network.Post{makePost("p1", "First light", "Overflow body", time.Minute)}, Total: 1}, nil
	})
	app, tt := newTestApp(src, 1280, 820)
	defer tt.Close()

	pumpUntil(t, tt, "the feed", func() bool { return tt.HasText("Overflow body") })
	if tt.HasText(locales.CategoriesAndTags()) {
		t.Fatal("overflow sheet should start closed")
	}
	if err := tt.Click(locales.MoreOptions()); err != nil {
		t.Fatalf("open overflow sheet: %v", err)
	}
	pumpUntil(t, tt, "overflow sheet", func() bool {
		return tt.HasText(locales.CategoriesAndTags()) &&
			tt.HasText(locales.RandomWalk()) &&
			tt.HasText(locales.DraftBox()) &&
			tt.HasText(locales.SettingsTitle())
	})
	if !tt.Animating() {
		t.Error("overflow sheet should enter with motion")
	}
	if err := tt.Click(locales.CategoriesAndTags()); err != nil {
		t.Fatalf("choose categories: %v", err)
	}
	pumpUntil(t, tt, "categories page", func() bool { return app.nav.Router.Path() == pathCategories })
	if tt.HasText(locales.RandomWalk()) {
		t.Fatal("overflow sheet stayed open after choosing an action")
	}
}
