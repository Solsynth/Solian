package app

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"solian/internal/network"
)

type reactionFakeSource struct {
	*fakeSource
	rmu           sync.Mutex
	reactCalls    []reactCall
	reactRemoved  bool
	reactionsList map[string][]network.PostReaction
	boostCalls    []string
	bookmarkCalls []string
}

type reactCall struct {
	postID   string
	symbol   string
	attitude int
}

func (f *reactionFakeSource) ReactPost(ctx context.Context, postID, symbol string, attitude int) (bool, error) {
	f.rmu.Lock()
	defer f.rmu.Unlock()
	f.reactCalls = append(f.reactCalls, reactCall{postID: postID, symbol: symbol, attitude: attitude})
	return f.reactRemoved, nil
}

func (f *reactionFakeSource) ListPostReactions(ctx context.Context, postID, symbol string, offset, take int) (network.ReactionPage, error) {
	f.rmu.Lock()
	defer f.rmu.Unlock()
	all := f.reactionsList[postID]
	var filtered []network.PostReaction
	for _, r := range all {
		if symbol == "" || r.Symbol == symbol {
			filtered = append(filtered, r)
		}
	}
	return network.ReactionPage{Reactions: filtered, Total: len(filtered)}, nil
}

func (f *reactionFakeSource) BoostPost(ctx context.Context, postID string) error {
	f.rmu.Lock()
	defer f.rmu.Unlock()
	f.boostCalls = append(f.boostCalls, postID)
	return nil
}

func (f *reactionFakeSource) ToggleBookmark(ctx context.Context, postID string, currentlyBookmarked bool) error {
	f.rmu.Lock()
	defer f.rmu.Unlock()
	f.bookmarkCalls = append(f.bookmarkCalls, postID)
	return nil
}

func TestPostReactionListAndDialog(t *testing.T) {
	p := makePost("p1", "Reaction test", "Hello reactions", 5*time.Minute)
	p.ReactionsCount = map[string]int{"party": 6, "heart": 2}
	p.ReactionsMade = map[string]bool{"party": false}

	base := &fakeSource{}
	base.setTimeline(func(network.TimelineQuery) (network.TimelinePage, error) {
		return network.TimelinePage{Items: timelineEventsOf([]network.Post{p})}, nil
	})
	src := &reactionFakeSource{
		fakeSource: base,
		reactionsList: map[string][]network.PostReaction{
			"p1": {
				{
					ID:        "r1",
					Symbol:    "party",
					Attitude:  0,
					PostID:    "p1",
					CreatedAt: testNow.Add(-2 * time.Minute),
					Publisher: &network.Publisher{Name: "alice", Nick: "Alice"},
				},
			},
		},
	}

	_, tt := newTestApp(src, 1280, 900)
	defer tt.Close()

	pumpUntil(t, tt, "post with reactions", func() bool {
		return tt.HasText("Reaction test") && tt.HasText("Party") && tt.HasText("x6") && tt.HasText("Heart") && tt.HasText("x2")
	})

	// Clicking an existing reaction chip toggles it optimistically and calls ReactPost.
	if err := tt.Click("Party x6"); err != nil {
		t.Fatalf("click party reaction chip: %v", err)
	}
	pumpUntil(t, tt, "incremented party count", func() bool { return tt.HasText("x7") })

	src.rmu.Lock()
	calls := append([]reactCall(nil), src.reactCalls...)
	src.rmu.Unlock()
	if len(calls) != 1 || calls[0].postID != "p1" || calls[0].symbol != "party" || calls[0].attitude != 0 {
		t.Fatalf("reactCalls = %+v, want [{p1 party 0}]", calls)
	}

	// Clicking React opens the Reaction Dialog with Positive/Neutral/Negative sections.
	if err := tt.Click("React"); err != nil {
		t.Fatalf("click React button: %v", err)
	}
	pumpUntil(t, tt, "reaction dialog open", func() bool {
		return tt.HasText("Positive") && tt.HasText("Neutral") && tt.HasText("Negative") && tt.HasText("Who reacted")
	})

	// Switching to "Who reacted" loads the users who reacted.
	if err := tt.Click("Who reacted"); err != nil {
		t.Fatalf("click Who reacted tab: %v", err)
	}
	pumpUntil(t, tt, "who reacted list", func() bool { return tt.HasText("Alice") })

	// Switching back to Overview and clicking "Clap" adds a new reaction and closes the dialog.
	if err := tt.Click("Overview"); err != nil {
		t.Fatalf("click Overview tab: %v", err)
	}
	pumpUntil(t, tt, "overview stickers", func() bool { return tt.HasText("Clap") })
	if err := tt.Click("Clap"); err != nil {
		t.Fatalf("click Clap in dialog: %v", err)
	}
	pumpUntil(t, tt, "clap reaction chip on post", func() bool {
		return !tt.HasText("Negative") && tt.HasText("Clap") && tt.HasText("x1")
	})
}

func TestBlogPostPreviewAndBuiltInWebViewDetail(t *testing.T) {
	blog := network.Post{
		ID:          "blog-1",
		Type:        2,
		Title:       "Building IslandUI",
		Description: "Native Go desktop UI architecture notes.",
		Content:     "https://blog.solsynth.dev/islandui",
		CreatedAt:   testNow.Add(-10 * time.Minute),
		Publisher:   &network.Publisher{Name: "littlesheep", Nick: "LittleSheep"},
		Meta: map[string]any{
			"embeds": []any{
				map[string]any{
					"type":        "link",
					"url":         "https://blog.solsynth.dev/islandui",
					"title":       "Building IslandUI",
					"description": "Native Go desktop UI architecture notes.",
				},
			},
		},
	}

	src := &fakeSource{}
	src.setTimeline(func(network.TimelineQuery) (network.TimelinePage, error) {
		return network.TimelinePage{Items: timelineEventsOf([]network.Post{blog})}, nil
	})

	_, tt := newTestApp(src, 1280, 900)
	defer tt.Close()

	// Feed shows the Blog preview card with BLOG badge, title, description, and host.
	pumpUntil(t, tt, "blog preview card", func() bool {
		return tt.HasText("BLOG") && tt.HasText("Building IslandUI") && tt.HasText("blog.solsynth.dev")
	})

	// Opening the blog post renders the built-in WebView section in the detail pane.
	if err := tt.Click("Building IslandUI"); err != nil {
		t.Fatalf("open blog post: %v", err)
	}
	pumpUntil(t, tt, "blog detail webview fallback", func() bool {
		return tt.HasText("Post details") && tt.HasText("Embedded web view is unavailable — open in browser.")
	})
}

func TestPostRichElementsAndMetadata(t *testing.T) {
	pin := 1
	fedi := "https://mastodon.social/@icat/123"
	aspect := 1.77
	featuredAt := testNow.Add(-24 * time.Hour)

	replied := makePost("parent-1", "Original thread", "Parent body", 30*time.Minute)
	forwarded := makePost("quoted-1", "Quoted insight", "Quoted body text", 20*time.Minute)
	chained := makePost("chain-1", "", "Second part of the chain", 4*time.Minute)
	longBody := strings.Repeat("Long paragraph line.\n", 12)

	article := network.Post{
		ID:          "art-1",
		Type:        1,
		Title:       "Deep Dive Article",
		Description: "Article summary text",
		Content:     "# Full article body",
		CreatedAt:   testNow.Add(-15 * time.Minute),
		Publisher:   &network.Publisher{Name: "icat", Nick: "iCat"},
	}

	rich := network.Post{
		ID:            "rich-1",
		Type:          0,
		Title:         "Rich post title",
		Description:   "Subtitle description",
		Content:       longBody,
		Visibility:    1,
		PinMode:       &pin,
		Sponsored:     true,
		AwardedScore:  42,
		FediverseURI:  &fedi,
		RepliesCount:  5,
		CreatedAt:     testNow.Add(-5 * time.Minute),
		Publisher:     &network.Publisher{Name: "icat", Nick: "iCat"},
		Realm:         &network.Realm{Slug: "solsynth", Name: "Solsynth Lab"},
		BoostedBy:     &network.Publisher{Name: "booster", Nick: "Booster"},
		RepliedPost:   &replied,
		ForwardedPost: &forwarded,
		ChainedPosts:  []network.Post{chained},
		EmbedView: &network.PostEmbedView{
			URI:         "https://embed.example.com/widget",
			AspectRatio: &aspect,
		},
		FeaturedRecords: []network.PostFeaturedRecord{
			{ID: "f1", PostID: "rich-1", FeaturedAt: &featuredAt, CreatedAt: featuredAt},
		},
	}

	src := &fakeSource{}
	src.setTimeline(func(network.TimelineQuery) (network.TimelinePage, error) {
		return network.TimelinePage{
			Items: timelineEventsOf([]network.Post{rich, article}),
		}, nil
	})

	_, tt := newTestApp(src, 1280, 1400)
	defer tt.Close()

	pumpUntil(t, tt, "rich post elements", func() bool {
		return tt.HasText("Rich post title") && tt.HasText("Deep Dive Article")
	})

	for _, want := range []string{
		"Sponsored",
		"Boosted by @booster",
		"Solsynth Lab",
		"Replied to",
		"Original thread",
		"Forwarded",
		"Quoted insight",
		"embed.example.com",
		"Tap to load embedded content",
		"Pinned post",
		"Friends only",
		"42 award points",
		"Federated post",
		"Second part of the chain",
		"Replies (5)",
		"Article",
		"Deep Dive Article",
		"Article summary text",
	} {
		if !tt.HasText(want) {
			t.Errorf("missing %q in rendered post cards; texts = %q", want, tt.Texts())
		}
	}

	// Clicking the embed lazy-load button activates the embed view.
	if err := tt.Click("Tap to load embedded content"); err != nil {
		t.Fatalf("click embed load button: %v", err)
	}
	pumpUntil(t, tt, "embed loaded", func() bool {
		return !tt.HasText("Tap to load embedded content")
	})
}

type embedFakeSource struct {
	*fakeSource
	posts   map[string]network.Post
	surveys map[string]network.SurveySummary
	funds   map[string]network.WalletFund
	events  map[string]network.CalendarEventSummary
}

func (f *embedFakeSource) GetPost(ctx context.Context, id string) (network.Post, error) {
	if p, ok := f.posts[id]; ok {
		return p, nil
	}
	return network.Post{}, nil
}

func (f *embedFakeSource) GetSurvey(ctx context.Context, id string) (network.SurveySummary, error) {
	return f.surveys[id], nil
}

func (f *embedFakeSource) GetFund(ctx context.Context, id string) (network.WalletFund, error) {
	return f.funds[id], nil
}

func (f *embedFakeSource) GetCalendarEvent(ctx context.Context, id string) (network.CalendarEventSummary, error) {
	return f.events[id], nil
}

func TestPostEmbedsAndChainedCollapse(t *testing.T) {
	linkedID := "11111111-2222-3333-4444-555555555555"
	linkedPost := makePost(linkedID, "Linked Post Title", "Body of the linked post", 12*time.Minute)
	linkedPost.RepliesCount = 3

	p := network.Post{
		ID:        "embeds-1",
		Type:      0,
		Title:     "Embeds showcase",
		Content:   "Check out this post:\nhttps://solian.app/posts/" + linkedID,
		CreatedAt: testNow.Add(-5 * time.Minute),
		Publisher: &network.Publisher{Name: "icat", Nick: "iCat"},
		Meta: map[string]any{
			"embeds": []any{
				map[string]any{
					"type":        "link",
					"url":         "https://example.com/a",
					"title":       "First Link",
					"description": "First link description",
				},
				map[string]any{
					"type":        "link",
					"url":         "https://example.org/b",
					"title":       "Second Link",
					"description": "Second link description",
				},
				map[string]any{
					"type":            "work_status",
					"domain":          "game",
					"title":           "Hollow Knight",
					"collection_name": "Team Cherry",
					"status":          "playing",
					"rating":          10,
					"progress":        42,
					"note":            "Masterpiece exploration.",
				},
				map[string]any{
					"type":    "location",
					"name":    "Tokyo Tower",
					"address": "Minato City, Tokyo",
					"wkt":     "POINT(139.7454 35.6586)",
				},
				map[string]any{
					"type": "survey",
					"id":   "s1",
				},
				map[string]any{
					"type": "fund",
					"id":   "f1",
				},
				map[string]any{
					"type": "calendar_event",
					"id":   "e1",
				},
				map[string]any{
					"type":  "notable_day",
					"id":    "n1",
					"title": "Solian Launch Day",
				},
			},
		},
		ChainedPosts: []network.Post{
			makePost("c1", "", "Chain item one", 4*time.Minute),
			makePost("c2", "", "Chain item two", 3*time.Minute),
			makePost("c3", "", "Chain item three", 2*time.Minute),
			makePost("c4", "", "Chain item four hidden initially", 1*time.Minute),
		},
	}

	base := &fakeSource{}
	base.setTimeline(func(network.TimelineQuery) (network.TimelinePage, error) {
		return network.TimelinePage{Items: timelineEventsOf([]network.Post{p})}, nil
	})
	src := &embedFakeSource{
		fakeSource: base,
		posts:      map[string]network.Post{linkedID: linkedPost},
		surveys: map[string]network.SurveySummary{
			"s1": {ID: "s1", Title: "Community Poll", Description: "Vote now", Questions: []any{1, 2}},
		},
		funds: map[string]network.WalletFund{
			"f1": {ID: "f1", Message: "Server Fund", Currency: "cny", IsRaising: true, RaisedAmount: 50, TargetAmount: 100},
		},
		events: map[string]network.CalendarEventSummary{
			"e1": {ID: "e1", Title: "Release Party", Description: "Live stream", StartTime: testNow.Add(48 * time.Hour)},
		},
	}

	_, tt := newTestApp(src, 1280, 1800)
	defer tt.Close()

	pumpUntil(t, tt, "embeds and chained posts", func() bool {
		return tt.HasText("Embeds showcase") && tt.HasText("Community Poll") &&
			tt.HasText("Server Fund") && tt.HasText("Release Party") && tt.HasText("Linked Post Title")
	})

	for _, want := range []string{
		"2 links",
		"First Link",
		"Work status",
		"Hollow Knight",
		"10/10",
		"Masterpiece exploration.",
		"Tokyo Tower",
		"35.6586, 139.7454",
		"Community Poll",
		"2 questions",
		"Server Fund",
		"50.00 / 100.00 CNY",
		"Release Party",
		"Solian Launch Day",
		"Linked Post Title",
		"Chain item one",
		"Chain item two",
		"Chain item three",
		"Show 1 more chained post",
	} {
		if !tt.HasText(want) {
			t.Errorf("missing %q; texts = %q", want, tt.Texts())
		}
	}
	if tt.HasText("Chain item four hidden initially") {
		t.Error("4th chained post should be collapsed initially")
	}

	// The default expand mode shows both links; the header collapses and
	// expands the section.
	if !tt.HasText("Second Link") {
		t.Fatalf("expanded link preview should show the second link")
	}
	if err := tt.Click("2 links"); err != nil {
		t.Fatalf("collapse links: %v", err)
	}
	pumpUntil(t, tt, "collapsed second link", func() bool { return !tt.HasText("Second Link") })
	if err := tt.Click("2 links"); err != nil {
		t.Fatalf("expand links: %v", err)
	}
	pumpUntil(t, tt, "expanded second link", func() bool { return tt.HasText("Second Link") })

	// Expanding the collapsed chain reveals the 4th chained post.
	if err := tt.Click("Show 1 more chained post"); err != nil {
		t.Fatalf("expand chained posts: %v", err)
	}
	pumpUntil(t, tt, "expanded 4th chained post", func() bool {
		return tt.HasText("Chain item four hidden initially")
	})
}
