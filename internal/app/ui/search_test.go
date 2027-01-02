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

type universalSearchStub struct {
	fakeSource
	mu sync.Mutex

	posts       []network.Post
	postQueries []network.Query

	accounts   []network.Account
	publishers []network.PublisherProfile
	fediverse  []network.PublisherProfile
	fediCalls  int

	realms       []network.Realm
	realmQueries []string

	rooms      []network.ChatRoom
	msgGroups  []network.ChatSearchRoomGroup
	msgQueries []network.ChatSearchQuery
}

func (s *universalSearchStub) ListPosts(_ context.Context, q network.Query) (network.Page, error) {
	s.mu.Lock()
	s.postQueries = append(s.postQueries, q)
	var out []network.Post
	for _, p := range s.posts {
		if q.QueryString != "" && !strings.Contains(strings.ToLower(p.Title+" "+p.Content), strings.ToLower(q.QueryString)) {
			continue
		}
		if q.OnlyMedia && len(p.Attachments) == 0 {
			continue
		}
		out = append(out, p)
	}
	s.mu.Unlock()
	return network.Page{Posts: out, Total: len(out)}, nil
}

func (s *universalSearchStub) ListPublicRealms(_ context.Context, query string, offset, take int) (network.RealmPage, error) {
	s.mu.Lock()
	s.realmQueries = append(s.realmQueries, query)
	var out []network.Realm
	for _, r := range s.realms {
		if query != "" && !strings.Contains(strings.ToLower(r.Name+" "+r.Description), strings.ToLower(query)) {
			continue
		}
		out = append(out, r)
	}
	s.mu.Unlock()
	return network.RealmPage{Realms: out, Total: len(out)}, nil
}

func (s *universalSearchStub) GetRealm(context.Context, string) (network.Realm, error) {
	return network.Realm{}, nil
}

func (s *universalSearchStub) SearchAccounts(_ context.Context, query string, offset, take int) (network.AccountSearchPage, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []network.Account
	for _, a := range s.accounts {
		if strings.Contains(strings.ToLower(a.Name+" "+a.Nick), strings.ToLower(query)) {
			out = append(out, a)
		}
	}
	return network.AccountSearchPage{Accounts: out, Total: len(out)}, nil
}

func (s *universalSearchStub) SearchPublishers(_ context.Context, query string) ([]network.PublisherProfile, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []network.PublisherProfile
	for _, p := range s.publishers {
		if strings.Contains(strings.ToLower(p.Name+" "+p.Nick), strings.ToLower(query)) {
			out = append(out, p)
		}
	}
	return out, nil
}

func (s *universalSearchStub) SearchFediverseActors(_ context.Context, query string, limit int) ([]network.PublisherProfile, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.fediCalls++
	var out []network.PublisherProfile
	for _, a := range s.fediverse {
		if strings.Contains(strings.ToLower(a.Name+" "+a.Nick), strings.ToLower(query)) {
			out = append(out, a)
		}
	}
	return out, nil
}

func (s *universalSearchStub) ListChatRooms(context.Context) ([]network.ChatRoom, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]network.ChatRoom(nil), s.rooms...), nil
}

func (s *universalSearchStub) SearchChatMessages(_ context.Context, q network.ChatSearchQuery) (network.ChatSearchPage, error) {
	s.mu.Lock()
	s.msgQueries = append(s.msgQueries, q)
	groups := append([]network.ChatSearchRoomGroup(nil), s.msgGroups...)
	s.mu.Unlock()
	return network.ChatSearchPage{Groups: groups, Total: countChatSearchMessages(groups)}, nil
}

func (s *universalSearchStub) lastPostQuery() network.Query {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.postQueries) == 0 {
		return network.Query{}
	}
	return s.postQueries[len(s.postQueries)-1]
}

func TestUniversalSearchPostsFiltersAndSections(t *testing.T) {
	now := time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)
	mediaPost := makePost("p-media", "Sunset Photo", "Taken at the beach", 5*time.Minute)
	mediaPost.Attachments = []network.Attachment{{ID: "att1", Name: "sunset.webp", MimeType: "image/webp"}}
	textPost := makePost("p-text", "Solar Update", "Weekly changelog", 10*time.Minute)

	src := &universalSearchStub{
		posts: []network.Post{mediaPost, textPost},
		accounts: []network.Account{{
			ID:      "acc-1",
			Name:    "alice",
			Nick:    "Alice Local",
			Profile: &network.AccountProfile{Bio: "Local builder"},
		}},
		publishers: []network.PublisherProfile{{
			Publisher: network.Publisher{ID: "pub-1", Name: "alicepub", Nick: "Alice Pub", Bio: "Publisher bio"},
			Type:      network.PublisherTypeOrganization,
		}},
		fediverse: []network.PublisherProfile{{
			Publisher: network.Publisher{ID: "fedi-1", Name: "alice", Nick: "Alice Remote", Bio: "<p>Hello <b>Fediverse</b></p>"},
			Type:      network.PublisherTypeFediverse,
			Actor:     &network.PublisherActor{Username: "alice", InstanceDomain: "mastodon.social", FullHandle: "@alice@mastodon.social"},
		}},
		realms: []network.Realm{{
			ID:          "r1",
			Slug:        "solar",
			Name:        "Solar Hub",
			Description: "Main community realm",
		}},
		rooms: []network.ChatRoom{{
			ID:   "room-1",
			Name: "General Chat",
		}},
		msgGroups: []network.ChatSearchRoomGroup{{
			Room: network.ChatRoom{ID: "room-1", Name: "General Chat"},
			Messages: []network.ChatMessage{{
				ID:        "m1",
				RoomID:    "room-1",
				Content:   "Hello from Alice",
				CreatedAt: now.Add(-2 * time.Minute),
			}},
		}},
	}

	app := NewApp(src, "https://api.solian.app")
	tt := ui.NewTesterWith(app.View, 1280, 800, ui.TesterOptions{Now: now, Dark: true})
	pumpUntil(t, tt, "app ready", func() bool { return tt.HasText(locales.NavSearch()) })

	// 1. Open Search -> Posts tab auto-loads posts.
	if err := tt.Click(locales.NavSearch()); err != nil {
		t.Fatalf("open search: %v", err)
	}
	pumpUntil(t, tt, "search posts loaded", func() bool {
		return !tt.Animating() && tt.HasText("Sunset Photo") && tt.HasText("Solar Update")
	})

	// 2. Open the docked filter sidebar on wide screens and toggle Media Only + Replies.
	if err := tt.Click(locales.SearchShowFilters()); err != nil {
		t.Fatalf("open filters: %v; texts=%q", err, tt.Texts())
	}
	pumpUntil(t, tt, "filter panel visible", func() bool {
		return !tt.Animating() && tt.HasText(locales.SearchTypeArticle()) && tt.HasText(locales.OnlyMedia())
	})
	if err := tt.Click(locales.OnlyMedia()); err != nil {
		t.Fatalf("toggle media only: %v", err)
	}
	pumpUntil(t, tt, "media only filtered", func() bool {
		return tt.HasText("Sunset Photo") && !tt.HasText("Solar Update")
	})
	if q := src.lastPostQuery(); !q.OnlyMedia {
		t.Errorf("lastPostQuery.OnlyMedia = false, want true")
	}

	// Cycle replies filter (Excluded -> Any -> Only).
	if err := tt.Click(locales.SearchRepliesExclude()); err != nil {
		t.Fatalf("cycle replies filter: %v", err)
	}
	pumpUntil(t, tt, "replies any", func() bool { return tt.HasText(locales.SearchRepliesAny()) })
	if q := src.lastPostQuery(); q.Replies != network.RepliesAny {
		t.Errorf("lastPostQuery.Replies = %v, want RepliesAny", q.Replies)
	}

	// Reset filters restores both posts.
	if err := tt.Click(locales.SearchResetFilters()); err != nil {
		t.Fatalf("reset filters: %v", err)
	}
	pumpUntil(t, tt, "reset restored posts", func() bool {
		return tt.HasText("Sunset Photo") && tt.HasText("Solar Update")
	})

	// 3. Switch to Accounts tab via section picker and search "alice".
	if err := tt.Click(locales.SearchSectionPicker()); err != nil {
		t.Fatalf("open section picker: %v", err)
	}
	pumpUntil(t, tt, "section menu", func() bool { return tt.HasText(locales.SearchTabAccounts()) })
	if err := tt.Click(locales.SearchTabAccounts()); err != nil {
		t.Fatalf("pick accounts: %v", err)
	}
	pumpUntil(t, tt, "accounts empty prompt", func() bool { return tt.HasText(locales.SearchAccountsEmpty()) })

	if err := tt.Focus(locales.SearchPlaceholder()); err != nil {
		t.Fatalf("focus search input: %v", err)
	}
	tt.Type("alice")
	tt.Key(0, ui.KeyEnter)
	pumpUntil(t, tt, "local accounts + publishers", func() bool {
		return tt.HasText("Alice Local") && tt.HasText("Alice Pub")
	})
	if tt.HasText("Alice Remote") {
		t.Error("local-only scope should not show Fediverse actors")
	}

	// Toggle Include Fediverse scope -> remote actor appears with domain & plain-text bio.
	if err := tt.Click(locales.SearchIncludeFediverse()); err != nil {
		t.Fatalf("toggle fediverse scope: %v", err)
	}
	pumpUntil(t, tt, "fediverse actor visible", func() bool {
		return tt.HasText("Alice Remote") && tt.HasText("mastodon.social") && tt.HasText("Hello Fediverse")
	})

	// 4. Switch to Realms tab -> realm matches or lists.
	if err := tt.Click(locales.ClearSearch()); err != nil {
		t.Fatalf("clear search: %v", err)
	}
	if err := tt.Click(locales.SearchSectionPicker()); err != nil {
		t.Fatalf("open section picker for realms: %v", err)
	}
	pumpUntil(t, tt, "realms option", func() bool { return tt.HasText(locales.TabRealms()) })
	if err := tt.Click(locales.TabRealms()); err != nil {
		t.Fatalf("pick realms: %v", err)
	}
	pumpUntil(t, tt, "realms listed", func() bool { return tt.HasText("Solar Hub") })

	// 5. Switch to Messages tab and search "alice".
	if err := tt.Click(locales.SearchSectionPicker()); err != nil {
		t.Fatalf("open section picker for messages: %v", err)
	}
	pumpUntil(t, tt, "messages option", func() bool { return tt.HasText(locales.SearchTabMessages()) })
	if err := tt.Click(locales.SearchTabMessages()); err != nil {
		t.Fatalf("pick messages: %v", err)
	}
	pumpUntil(t, tt, "messages idle state", func() bool { return tt.HasText(locales.ChatSearchIdleTitle()) })

	if err := tt.Focus(locales.SearchPlaceholder()); err != nil {
		t.Fatalf("focus search input for messages: %v", err)
	}
	tt.Type("alice")
	tt.Key(0, ui.KeyEnter)
	pumpUntil(t, tt, "message search hit", func() bool {
		return tt.HasText("Hello from Alice") && tt.HasText("General Chat")
	})
}

func TestUniversalSearchNarrowAndAdvancedFilters(t *testing.T) {
	now := time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)
	src := &universalSearchStub{
		posts: []network.Post{
			makePost("p1", "Narrow Post", "Body copy", 5*time.Minute),
		},
	}

	app := NewApp(src, "https://api.solian.app")
	tt := ui.NewTesterWith(app.View, 430, 800, ui.TesterOptions{Now: now, Dark: false})
	pumpUntil(t, tt, "app ready", func() bool { return tt.HasText(locales.NavSearch()) })

	// On narrow windows Search lives in the navigation drawer.
	if err := tt.Click("Open navigation"); err != nil {
		t.Fatalf("open navigation drawer: %v", err)
	}
	tt.Frame()
	if err := tt.Click(locales.NavSearch()); err != nil {
		t.Fatalf("open search: %v", err)
	}
	pumpUntil(t, tt, "narrow posts loaded", func() bool {
		return !tt.Animating() && tt.HasText("Narrow Post")
	})

	// Open inline collapsible filter card on narrow viewport.
	if err := tt.Click(locales.SearchShowFilters()); err != nil {
		t.Fatalf("open narrow filters: %v", err)
	}
	pumpUntil(t, tt, "narrow filter card open", func() bool {
		return !tt.Animating() && tt.HasText(locales.SearchAdvancedFilters())
	})

	// Expand advanced filters -> Search engine, Sort by, Order, From/To dates appear.
	if err := tt.Click(locales.SearchAdvancedFilters()); err != nil {
		t.Fatalf("expand advanced filters: %v", err)
	}
	pumpUntil(t, tt, "advanced fields visible", func() bool {
		return !tt.Animating() &&
			tt.HasText(locales.SearchEngine()) &&
			tt.HasText(locales.SearchSortBy()) &&
			tt.HasText(locales.SearchOrder()) &&
			tt.HasText(locales.SearchFromDate()) &&
			tt.HasText(locales.SearchToDate())
	})
}
