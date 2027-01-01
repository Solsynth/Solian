package ui

import (
	"context"
	"errors"
	"strconv"
	"sync"
	"testing"
	"time"

	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf/ui"
)

// profileTestSource stubs every optional account-profile source for one
// profile page test.
type profileTestSource struct {
	*fakeSource

	mu sync.Mutex

	publicAccount   network.PublicAccount
	publicErr       error
	profileCalls    int
	publishers      []network.Publisher
	status          network.AccountStatus
	badges          []network.AccountBadge
	board           []network.AccountBoardItem
	boardErr        error
	credits         float64
	accountItems    []network.AccountTimelineItem
	profileItems    []network.AccountProfileTimelineItem
	profileTotal    int
	profileFailLeft int
	timelineCalls   []int
	activities      []network.AccountPresenceActivity

	rel        *network.Relationship
	relActions []string

	nowPlaying       []network.PulsarActiveSession
	stats            *network.PulsarMediaStats
	statsFailLeft    int
	statsCalls       int
	history          []network.PulsarScrobble
	historyDomain    string
	historyDomainReq []string
	shelves          []network.PulsarCollection
	ownCollections   []network.PulsarCollection
	collectionDetail map[string]network.PulsarCollection
	favourites       []network.PulsarCollectionItem
	pulsarCalls      []string
}

func (s *profileTestSource) record(call string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pulsarCalls = append(s.pulsarCalls, call)
}

func (s *profileTestSource) hasPulsarCall(call string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, c := range s.pulsarCalls {
		if c == call {
			return true
		}
	}
	return false
}

func (s *profileTestSource) GetAccountStatus(ctx context.Context, name string) (network.AccountStatus, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.status, nil
}

func (s *profileTestSource) GetAccountBadges(ctx context.Context, name string) ([]network.AccountBadge, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.badges, nil
}

func (s *profileTestSource) GetAccountBoard(ctx context.Context, name string) ([]network.AccountBoardItem, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.board, s.boardErr
}

func (s *profileTestSource) GetAccountCredits(ctx context.Context, name string) (float64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.credits, nil
}

func (s *profileTestSource) ListAccountTimeline(ctx context.Context, name string, offset, take int) (network.AccountTimelinePage, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return network.AccountTimelinePage{Items: s.accountItems, Total: len(s.accountItems)}, nil
}

func (s *profileTestSource) GetAccountByUsername(ctx context.Context, name string) (network.PublicAccount, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.profileCalls++
	return s.publicAccount, s.publicErr
}

func (s *profileTestSource) GetAccountPublishers(ctx context.Context, accountID string) ([]network.Publisher, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.publishers, nil
}

func (s *profileTestSource) ListAccountProfileTimeline(ctx context.Context, name string, offset, take int) (network.AccountProfileTimelinePage, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.timelineCalls = append(s.timelineCalls, offset)
	if s.profileFailLeft > 0 {
		s.profileFailLeft--
		return network.AccountProfileTimelinePage{}, errors.New("timeline unavailable")
	}
	items := s.profileItems
	start := offset
	if start > len(items) {
		start = len(items)
	}
	end := start + take
	if end > len(items) {
		end = len(items)
	}
	page := append([]network.AccountProfileTimelineItem(nil), items[start:end]...)
	total := s.profileTotal
	if total == 0 {
		total = len(items)
	}
	return network.AccountProfileTimelinePage{Items: page, Total: total}, nil
}

func (s *profileTestSource) ListAccountPresenceActivities(ctx context.Context, identifier string) ([]network.AccountPresenceActivity, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.activities, nil
}

func (s *profileTestSource) ListPulsarUserNowPlaying(ctx context.Context, identifier string) ([]network.PulsarActiveSession, error) {
	s.record("now-playing")
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.nowPlaying, nil
}

func (s *profileTestSource) GetPulsarUserStats(ctx context.Context, identifier, domain string) (*network.PulsarMediaStats, error) {
	s.record("stats")
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.statsFailLeft > 0 {
		s.statsFailLeft--
		return nil, errors.New("stats unavailable")
	}
	return s.stats, nil
}

func (s *profileTestSource) ListPulsarUserHistory(ctx context.Context, identifier, domain string, offset, take int) ([]network.PulsarScrobble, int, error) {
	s.record("history:" + domain)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.historyDomainReq = append(s.historyDomainReq, domain)
	items := make([]network.PulsarScrobble, 0, len(s.history))
	for _, item := range s.history {
		if domain == "" || item.Domain == domain {
			items = append(items, item)
		}
	}
	return items, len(items), nil
}

func (s *profileTestSource) ListPulsarUserShelves(ctx context.Context, identifier string) ([]network.PulsarCollection, error) {
	s.record("shelves")
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.shelves, nil
}

func (s *profileTestSource) ListPulsarUserFavourites(ctx context.Context, identifier, domain string) ([]network.PulsarCollectionItem, error) {
	s.record("favourites")
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.favourites, nil
}

func (s *profileTestSource) ListPulsarCollections(ctx context.Context, q network.PulsarCollectionQuery) ([]network.PulsarCollection, int, error) {
	s.record("my-collections")
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.ownCollections, len(s.ownCollections), nil
}

func (s *profileTestSource) GetPulsarCollection(ctx context.Context, id string) (network.PulsarCollection, error) {
	s.record("collection:" + id)
	s.mu.Lock()
	defer s.mu.Unlock()
	if detail, ok := s.collectionDetail[id]; ok {
		return detail, nil
	}
	return network.PulsarCollection{ID: id}, nil
}

func (s *profileTestSource) relFor() *network.Relationship {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.rel == nil {
		return nil
	}
	cp := *s.rel
	return &cp
}

func (s *profileTestSource) setRel(rel *network.Relationship) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.rel = rel
}

func (s *profileTestSource) recordRel(action string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.relActions = append(s.relActions, action)
}

func (s *profileTestSource) historyDomains() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.historyDomainReq...)
}

func (s *profileTestSource) lastRelActions() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.relActions...)
}

func (s *profileTestSource) ListRelationships(ctx context.Context, offset, take int) ([]network.Relationship, int, error) {
	return nil, 0, nil
}

func (s *profileTestSource) ListRelationshipRequests(ctx context.Context) ([]network.Relationship, error) {
	return nil, nil
}

func (s *profileTestSource) SearchAccounts(ctx context.Context, query string, offset, take int) (network.AccountSearchPage, error) {
	return network.AccountSearchPage{}, nil
}

func (s *profileTestSource) UpdateRelationship(ctx context.Context, accountID string, status int) error {
	return nil
}

func (s *profileTestSource) DeleteRelationship(ctx context.Context, accountID string) error {
	s.recordRel("delete:" + accountID)
	s.setRel(nil)
	return nil
}

func (s *profileTestSource) SendFriendRequest(ctx context.Context, accountID string) error {
	s.recordRel("send-friend:" + accountID)
	s.setRel(&network.Relationship{Status: network.RelationshipPending, AccountID: "me-1", RelatedID: accountID})
	return nil
}

func (s *profileTestSource) AcceptFriendRequest(ctx context.Context, accountID string) error {
	s.recordRel("accept:" + accountID)
	s.setRel(&network.Relationship{Status: network.RelationshipFriends, AccountID: "me-1", RelatedID: accountID})
	return nil
}

func (s *profileTestSource) DeclineFriendRequest(ctx context.Context, accountID string) error {
	s.recordRel("decline:" + accountID)
	s.setRel(nil)
	return nil
}

func (s *profileTestSource) CancelFriendRequest(ctx context.Context, accountID string) error {
	s.recordRel("cancel:" + accountID)
	s.setRel(nil)
	return nil
}

func (s *profileTestSource) BlockAccount(ctx context.Context, accountID, expiresIn string, degradeTo *int) error {
	s.recordRel("block:" + accountID)
	s.mu.Lock()
	if s.rel == nil {
		s.rel = &network.Relationship{}
	}
	s.rel.AccountID = "me-1"
	s.rel.RelatedID = accountID
	s.rel.Status = network.RelationshipBlocked
	s.mu.Unlock()
	return nil
}

func (s *profileTestSource) UnblockAccount(ctx context.Context, accountID string) error {
	s.recordRel("unblock:" + accountID)
	s.setRel(nil)
	return nil
}

func (s *profileTestSource) MuteAccount(ctx context.Context, accountID, expiresIn string) error {
	s.recordRel("mute:" + accountID)
	s.mu.Lock()
	if s.rel == nil {
		s.rel = &network.Relationship{}
	}
	s.rel.AccountID = "me-1"
	s.rel.RelatedID = accountID
	s.rel.Status = network.RelationshipMuted
	s.mu.Unlock()
	return nil
}

func (s *profileTestSource) UnmuteAccount(ctx context.Context, accountID string) error {
	s.recordRel("unmute:" + accountID)
	s.mu.Lock()
	if s.rel != nil {
		s.rel.Status = network.RelationshipFriends
	}
	s.mu.Unlock()
	return nil
}

func (s *profileTestSource) AddCloseFriend(ctx context.Context, accountID string) error {
	s.recordRel("close:" + accountID)
	s.mu.Lock()
	if s.rel != nil {
		s.rel.Status = network.RelationshipCloseFriend
	}
	s.mu.Unlock()
	return nil
}

func (s *profileTestSource) RemoveCloseFriend(ctx context.Context, accountID string) error {
	s.recordRel("unclose:" + accountID)
	s.mu.Lock()
	if s.rel != nil {
		s.rel.Status = network.RelationshipFriends
	}
	s.mu.Unlock()
	return nil
}

func (s *profileTestSource) UpdateRelationshipAlias(ctx context.Context, accountID string, alias *string) error {
	return nil
}

func (s *profileTestSource) GetRelationship(ctx context.Context, accountID string) (network.Relationship, error) {
	rel := s.relFor()
	if rel == nil {
		return network.Relationship{}, errors.New("not found")
	}
	return *rel, nil
}

func newProfileTestSource() *profileTestSource {
	return &profileTestSource{fakeSource: &fakeSource{}}
}

func mountProfilePage(t *testing.T, src *profileTestSource, viewer *network.CurrentAccount) (*App, *ui.Tester) {
	t.Helper()
	return mountProfilePageAt(t, src, viewer, 1040, 900)
}

func mountProfilePageAt(t *testing.T, src *profileTestSource, viewer *network.CurrentAccount, width, height float32) (*App, *ui.Tester) {
	t.Helper()
	app := NewApp(src, network.DefaultServer)
	app.session.Me.Set(viewer)
	tt := ui.NewTesterWith(func() {
		app.accountPage("icat", func() bool { return true })
	}, width, height, ui.TesterOptions{Now: testNow, Dark: true})
	return app, tt
}

func profileTestViewer() *network.CurrentAccount {
	return &network.CurrentAccount{ID: "me-1", Name: "viewer", Nick: "Viewer"}
}

func TestAccountProfileHeaderTimelineBoardAndPulsar(t *testing.T) {
	src := newProfileTestSource()
	birthday := time.Date(2000, 5, 1, 0, 0, 0, 0, time.UTC)
	src.publicAccount = network.PublicAccount{
		ID:        "acc-1",
		Name:      "icat",
		Nick:      "iCat",
		CreatedAt: time.Date(2024, 1, 2, 0, 0, 0, 0, time.UTC),
		Profile: &network.PublicAccountProfile{
			Bio:                "First line\nSecondword **bold**",
			Pronouns:           "they/them",
			Location:           "Earth",
			TimeZone:           "UTC+8",
			Birthday:           &birthday,
			SocialCredits:      120.5,
			SocialCreditsLevel: 1,
			Level:              7,
			Experience:         1234,
			LevelingProgress:   0.5,
			Links:              []network.ProfileLink{{Name: "Blog", URL: "https://example.com"}},
		},
	}
	src.badges = []network.AccountBadge{{ID: "b1", Type: "founder", Label: "Founder", Caption: "Early member"}}
	src.status = network.AccountStatus{IsOnline: true, Label: "Building SolianNext", Symbol: "💻"}
	src.credits = 120.5
	src.publishers = []network.Publisher{{ID: "p1", Name: "icat-pub", Nick: "iCat Studio"}}
	src.activities = []network.AccountPresenceActivity{{ID: "a1", Type: "gaming", ManualID: "steam", Title: "Portal 2", Subtitle: "Co-op"}}
	src.board = []network.AccountBoardItem{
		{ID: "w1", Order: 1, Kind: 0, WidgetKey: "badges", IsEnabled: true},
		{ID: "w2", Order: 2, Kind: 0, WidgetKey: "bio", IsEnabled: true},
		{ID: "w3", Order: 3, Kind: 0, WidgetKey: "links", IsEnabled: true},
		{ID: "w4", Order: 4, Kind: 0, WidgetKey: "leveling", IsEnabled: true},
		{ID: "w5", Order: 5, Kind: 0, WidgetKey: "publishers", IsEnabled: true},
		{ID: "w6", Order: 6, Kind: 0, WidgetKey: "activity", IsEnabled: true},
		{ID: "w7", Order: 7, Kind: 0, WidgetKey: "notable_days", IsEnabled: true},
		{ID: "w8", Order: 8, Kind: 0, WidgetKey: "social_credits", IsEnabled: true},
		{ID: "w9", Order: 9, Kind: 0, WidgetKey: "pinned_note", IsEnabled: true},
		{ID: "w10", Order: 10, Kind: 0, WidgetKey: "badges", IsEnabled: false},
	}
	src.profileItems = []network.AccountProfileTimelineItem{
		{ID: "t1", CreatedAt: testNow.Add(-5 * time.Minute), EventType: 0, Status: &network.AccountStatus{Label: "Online now", Symbol: "✨"}},
		{ID: "t2", CreatedAt: testNow.Add(-10 * time.Minute), EventType: 1, Activity: &network.AccountPresenceActivity{Type: "gaming", ManualID: "steam", Title: "Portal 2", Meta: map[string]any{"game_id": float64(620)}}},
		{ID: "t3", CreatedAt: testNow.Add(-20 * time.Minute), EventType: 1, Activity: &network.AccountPresenceActivity{Type: "gaming", ManualID: "steam", Title: "Portal 2", Meta: map[string]any{"game_id": float64(620)}}},
		{ID: "t4", CreatedAt: testNow.Add(-30 * time.Minute), EventType: 1, Activity: &network.AccountPresenceActivity{Type: "music", ManualID: "spotify", Title: "Track A", Subtitle: "Artist"}},
		{ID: "t5", CreatedAt: testNow.Add(-40 * time.Minute), EventType: 2, Event: &network.AccountTimelineServiceEvent{ID: "e1", EventType: "work.status_updated", Source: "pulsar", Payload: map[string]any{"status": "watching"}}},
	}
	src.nowPlaying = []network.PulsarActiveSession{{
		ID: "s1", Domain: "music", Title: "Now Playing Song", Subtitle: "Artist",
		ProgressSeconds: 60, DurationSeconds: 180,
	}}
	src.stats = &network.PulsarMediaStats{
		TotalScrobbles:  42,
		TotalSeconds:    3720,
		DaysActive:      9,
		DomainBreakdown: map[string]int{"music": 30, "gaming": 12},
		TopItems:        []network.PulsarTopEntity{{Name: "Top Song", Subtitle: "Top Artist", Count: 7}},
		TopCreators:     []network.PulsarTopEntity{{Name: "Top Creator", Count: 3}},
	}
	src.history = []network.PulsarScrobble{
		{ID: "h1", Domain: "music", Title: "History Song", Subtitle: "Singer", PlayedAt: testNow.Add(-time.Hour), ListenedSeconds: 180},
	}

	app, tt := mountProfilePageAt(t, src, profileTestViewer(), 1040, 2800)
	_ = app
	pumpUntil(t, tt, "profile header", func() bool {
		return tt.HasText("iCat") && tt.HasText("@icat") &&
			tt.HasText("they/them") && tt.HasText("Building SolianNext") &&
			tt.HasText("Earth") && tt.HasText("UTC+8") &&
			tt.HasText(locales.SocialCredits("120.5")) && tt.HasText("Founder")
	})
	// Collapsible bio: first line while collapsed, Markdown once expanded.
	if !tt.HasText("First line") || tt.HasText("Secondword") {
		t.Fatalf("bio should start collapsed; texts=%v", tt.Texts())
	}
	if err := tt.Click(locales.Expand()); err != nil {
		t.Fatalf("expand bio: %v", err)
	}
	pumpUntil(t, tt, "expanded bio", func() bool { return tt.HasText("Secondword") })
	if err := tt.Click(locales.Collapse()); err != nil {
		t.Fatalf("collapse bio: %v", err)
	}
	pumpUntil(t, tt, "collapsed bio", func() bool { return !tt.HasText("Secondword") })

	// Timeline default tab: status, grouped activity, music, and service event.
	pumpUntil(t, tt, "profile timeline", func() bool {
		return tt.HasText("Online now") && tt.HasText("Portal 2") && tt.HasText("x2") &&
			tt.HasText("Track A") && tt.HasText(locales.WorkStatusWatching())
	})
	if err := tt.Click(locales.PresenceTypeMusic()); err != nil {
		t.Fatalf("filter music: %v", err)
	}
	pumpUntil(t, tt, "music filter", func() bool {
		return tt.HasText("Track A") && !tt.HasText("Portal 2") && !tt.HasText("Online now")
	})
	if err := tt.Click(locales.All()); err != nil {
		t.Fatalf("filter all: %v", err)
	}
	pumpUntil(t, tt, "all filter restored", func() bool { return tt.HasText("Online now") && tt.HasText("Portal 2") })

	// Badges tab keeps the full list with captions.
	if err := tt.Click(locales.TabBadges()); err != nil {
		t.Fatalf("open badges tab: %v", err)
	}
	pumpUntil(t, tt, "badges tab", func() bool { return tt.HasText("Early member") })

	// Board tab renders the enabled prebuilt widgets and the unknown widget key.
	if err := tt.Click(locales.TabBoard()); err != nil {
		t.Fatalf("open board tab: %v", err)
	}
	pumpUntil(t, tt, "board widgets", func() bool {
		return tt.HasText("pinned_note") && tt.HasText("iCat Studio") &&
			tt.HasText("example.com") && tt.HasText(locales.LevelingProgressLevel(7)) &&
			tt.HasText("1.2K XP") && tt.HasText("Co-op") && tt.HasText("Solar Network")
	})

	// Pulsar tab: now playing, stats, history and domain filter.
	if err := tt.Click(locales.AccountPulsar()); err != nil {
		t.Fatalf("open pulsar tab: %v", err)
	}
	pumpUntil(t, tt, "pulsar tab", func() bool {
		return tt.HasText("Now Playing Song") && tt.HasText("Top Song") &&
			tt.HasText("Top Creator") && tt.HasText("History Song")
	})
	if !src.hasPulsarCall("stats") || !src.hasPulsarCall("history:") {
		t.Fatalf("pulsar loads missing: %v", src.pulsarCalls)
	}
	if domains := src.historyDomains(); len(domains) == 0 || domains[0] != "" {
		t.Fatalf("initial history domain = %v, want empty", domains)
	}
	if err := tt.Click(locales.PulsarDomainGaming()); err != nil {
		t.Fatalf("filter history gaming: %v", err)
	}
	pumpUntil(t, tt, "gaming history filter", func() bool {
		return tt.HasText(locales.PulsarHistoryEmpty()) && !tt.HasText("History Song")
	})
	if !src.hasPulsarCall("history:gaming") {
		t.Fatalf("history domain filter request missing: %v", src.pulsarCalls)
	}
}

func TestAccountProfileRelationshipActions(t *testing.T) {
	src := newProfileTestSource()
	src.publicAccount = network.PublicAccount{ID: "acc-1", Name: "icat", Nick: "iCat"}
	src.status = network.AccountStatus{IsOnline: true}
	_, tt := mountProfilePage(t, src, profileTestViewer())

	pumpUntil(t, tt, "add friend action", func() bool {
		return tt.HasText(locales.AddFriend()) && tt.HasText(locales.BlockUser())
	})
	if err := tt.Click(locales.AddFriend()); err != nil {
		t.Fatalf("send friend request: %v", err)
	}
	pumpUntil(t, tt, "pending outgoing state", func() bool {
		return tt.HasText(locales.WaitingRequest()) && tt.HasText(locales.CancelRequest())
	})
	if got := src.lastRelActions(); len(got) != 1 || got[0] != "send-friend:acc-1" {
		t.Fatalf("relationship actions = %v, want send-friend:acc-1", got)
	}

	if err := tt.Click(locales.CancelRequest()); err != nil {
		t.Fatalf("cancel friend request: %v", err)
	}
	pumpUntil(t, tt, "back to add friend", func() bool { return tt.HasText(locales.AddFriend()) })

	if err := tt.Click(locales.BlockUser()); err != nil {
		t.Fatalf("block user: %v", err)
	}
	pumpUntil(t, tt, "blocked state", func() bool { return tt.HasText(locales.UnblockUser()) })
	if got := src.lastRelActions(); got[len(got)-1] != "block:acc-1" {
		t.Fatalf("relationship actions = %v, want block:acc-1 last", got)
	}

	if err := tt.Click(locales.UnblockUser()); err != nil {
		t.Fatalf("unblock user: %v", err)
	}
	pumpUntil(t, tt, "unblocked state", func() bool { return tt.HasText(locales.AddFriend()) })
}

func TestAccountProfileFriendActionsAndIncomingRequest(t *testing.T) {
	src := newProfileTestSource()
	src.publicAccount = network.PublicAccount{ID: "acc-1", Name: "icat", Nick: "iCat"}
	src.status = network.AccountStatus{IsOnline: true}
	src.rel = &network.Relationship{Status: network.RelationshipFriends, AccountID: "me-1", RelatedID: "acc-1"}
	_, tt := mountProfilePage(t, src, profileTestViewer())

	pumpUntil(t, tt, "friend actions", func() bool {
		return tt.HasText(locales.RelationshipFriend()) && tt.HasText(locales.AddCloseFriend()) &&
			tt.HasText(locales.MuteUser()) && tt.HasText(locales.ForgotRelationship())
	})
	if err := tt.Click(locales.AddCloseFriend()); err != nil {
		t.Fatalf("add close friend: %v", err)
	}
	pumpUntil(t, tt, "close friend state", func() bool { return tt.HasText(locales.RemoveCloseFriend()) })
	if err := tt.Click(locales.MuteUser()); err != nil {
		t.Fatalf("mute user: %v", err)
	}
	pumpUntil(t, tt, "muted state", func() bool { return tt.HasText(locales.UnmuteUser()) })
	if err := tt.Click(locales.UnmuteUser()); err != nil {
		t.Fatalf("unmute user: %v", err)
	}
	pumpUntil(t, tt, "unmuted state", func() bool {
		return tt.HasText(locales.MuteUser()) && tt.HasText(locales.AddCloseFriend())
	})
	if err := tt.Click(locales.ForgotRelationship()); err != nil {
		t.Fatalf("forget relationship: %v", err)
	}
	pumpUntil(t, tt, "relationship removed", func() bool { return tt.HasText(locales.AddFriend()) })
	if got := src.lastRelActions(); got[len(got)-1] != "delete:acc-1" {
		t.Fatalf("relationship actions = %v, want delete:acc-1 last", got)
	}

	// Incoming pending request offers accept/decline.
	src2 := newProfileTestSource()
	src2.publicAccount = network.PublicAccount{ID: "acc-1", Name: "icat", Nick: "iCat"}
	src2.status = network.AccountStatus{IsOnline: true}
	src2.rel = &network.Relationship{Status: network.RelationshipPending, AccountID: "acc-1", RelatedID: "me-1"}
	_, tt2 := mountProfilePage(t, src2, profileTestViewer())
	pumpUntil(t, tt2, "incoming request", func() bool {
		return tt2.HasText(locales.AcceptRequest()) && tt2.HasText(locales.DeclineRequest())
	})
	if err := tt2.Click(locales.AcceptRequest()); err != nil {
		t.Fatalf("accept request: %v", err)
	}
	pumpUntil(t, tt2, "accepted friend", func() bool { return tt2.HasText(locales.RelationshipFriend()) })
	if got := src2.lastRelActions(); len(got) != 1 || got[0] != "accept:acc-1" {
		t.Fatalf("relationship actions = %v, want accept:acc-1", got)
	}
}

func TestAccountProfileOwnPulsarWorkStatuses(t *testing.T) {
	src := newProfileTestSource()
	src.publicAccount = network.PublicAccount{ID: "me-1", Name: "icat", Nick: "iCat"}
	src.status = network.AccountStatus{IsOnline: true}
	rating := 9
	src.ownCollections = []network.PulsarCollection{{
		ID:     "c1",
		Name:   "Anime",
		Domain: "anime",
		Kind:   "watchlist",
		Items: []network.PulsarCollectionItem{{
			CatalogID: "w1",
			Status:    "watching",
			Rating:    &rating,
			Note:      "Loving it",
			CatalogItem: &network.PulsarCatalogItem{
				Title: "Frieren", Subtitle: "Sousou no Frieren", Domain: "anime",
			},
		}},
	}}
	_, tt := mountProfilePage(t, src, &network.CurrentAccount{ID: "me-1", Name: "icat", Nick: "iCat"})

	pumpUntil(t, tt, "own profile hides actions", func() bool { return tt.HasText("iCat") })
	if tt.HasText(locales.AddFriend()) {
		t.Fatalf("own profile must not offer relationship actions")
	}
	if err := tt.Click(locales.AccountPulsar()); err != nil {
		t.Fatalf("open pulsar tab: %v", err)
	}
	pumpUntil(t, tt, "own work statuses", func() bool {
		return tt.HasText("Anime") && tt.HasText("Frieren") &&
			tt.HasText(locales.WorkStatusWatching()) && tt.HasText("Loving it") && tt.HasText("★ 9")
	})
	if !src.hasPulsarCall("my-collections") {
		t.Fatalf("own shelves were not fetched: %v", src.pulsarCalls)
	}
	if src.hasPulsarCall("shelves") {
		t.Fatalf("own profile must load owned collections, not public shelves: %v", src.pulsarCalls)
	}
}

func TestAccountProfileTimelineErrorAndRetry(t *testing.T) {
	src := newProfileTestSource()
	src.publicAccount = network.PublicAccount{ID: "acc-1", Name: "icat", Nick: "iCat"}
	src.status = network.AccountStatus{IsOnline: true}
	src.profileFailLeft = 1
	src.profileItems = []network.AccountProfileTimelineItem{
		{ID: "t1", CreatedAt: testNow.Add(-5 * time.Minute), EventType: 0, Status: &network.AccountStatus{Label: "Recovered"}},
	}
	_, tt := mountProfilePage(t, src, profileTestViewer())

	pumpUntil(t, tt, "timeline error", func() bool {
		return tt.HasText(locales.FailedLoad()) && tt.HasText("timeline unavailable")
	})
	if err := tt.Click(locales.Retry()); err != nil {
		t.Fatalf("retry timeline: %v", err)
	}
	pumpUntil(t, tt, "timeline recovered", func() bool { return tt.HasText("Recovered") })
}

func TestAccountProfilePulsarStatsRetry(t *testing.T) {
	src := newProfileTestSource()
	src.publicAccount = network.PublicAccount{ID: "acc-1", Name: "icat", Nick: "iCat"}
	src.status = network.AccountStatus{IsOnline: true}
	src.statsFailLeft = 1
	src.stats = &network.PulsarMediaStats{TotalScrobbles: 5, TotalSeconds: 120, DaysActive: 2}
	_, tt := mountProfilePage(t, src, profileTestViewer())
	// The two-column profile layout settles on the frame after layout.
	tt.Frame()
	tt.Frame()

	if err := tt.Click(locales.AccountPulsar()); err != nil {
		t.Fatalf("open pulsar tab: %v", err)
	}
	pumpUntil(t, tt, "stats error", func() bool { return tt.HasText("stats unavailable") })
	if err := tt.Click(locales.Retry()); err != nil {
		t.Fatalf("retry stats: %v", err)
	}
	pumpUntil(t, tt, "stats recovered", func() bool {
		return tt.HasText(locales.PulsarTotalScrobbles()) && tt.HasText("2m")
	})
}

func TestAccountProfileTimelineLoadMoreAndEmptyStates(t *testing.T) {
	src := newProfileTestSource()
	src.publicAccount = network.PublicAccount{ID: "acc-1", Name: "icat", Nick: "iCat"}
	src.status = network.AccountStatus{IsOnline: true}
	src.profileTotal = 25
	for i := 1; i <= 25; i++ {
		src.profileItems = append(src.profileItems, network.AccountProfileTimelineItem{
			ID:        "item-" + strconv.Itoa(i),
			CreatedAt: testNow.Add(-time.Duration(i) * time.Minute),
			EventType: 0,
			Status:    &network.AccountStatus{Label: "Item " + strconv.Itoa(i)},
		})
	}
	_, tt := mountProfilePageAt(t, src, profileTestViewer(), 1040, 5000)
	pumpUntil(t, tt, "timeline pages filled the view", func() bool {
		return tt.HasText("Item 1") && tt.HasText("Item 25")
	})
	if tt.HasText(locales.LoadMore()) {
		t.Fatalf("load more should follow the scroll, not a button; texts=%q", tt.Texts())
	}
	src.mu.Lock()
	offsets := append([]int(nil), src.timelineCalls...)
	src.mu.Unlock()
	if len(offsets) < 2 || offsets[0] != 0 || offsets[1] != 20 {
		t.Fatalf("timeline offsets = %v, want [0 20]", offsets)
	}

	// Empty profile: empty timeline and badge tabs explain themselves.
	empty := newProfileTestSource()
	empty.publicAccount = network.PublicAccount{ID: "acc-2", Name: "icat", Nick: "iCat"}
	empty.status = network.AccountStatus{IsOnline: true}
	_, emptyTT := mountProfilePage(t, empty, profileTestViewer())
	pumpUntil(t, emptyTT, "empty timeline", func() bool { return emptyTT.HasText(locales.NoTimelineItems()) })
	if err := emptyTT.Click(locales.TabBadges()); err != nil {
		t.Fatalf("open empty badges tab: %v", err)
	}
	pumpUntil(t, emptyTT, "empty badges", func() bool { return emptyTT.HasText(locales.NoBadges()) })
}

func TestAccountProfileWideTwoColumnLayout(t *testing.T) {
	src := newProfileTestSource()
	src.publicAccount = network.PublicAccount{
		ID: "acc-1", Name: "icat", Nick: "iCat",
		Profile: &network.PublicAccountProfile{Location: "Earth"},
	}
	src.status = network.AccountStatus{IsOnline: true, Label: "Building SolianNext"}
	src.badges = []network.AccountBadge{{ID: "b1", Type: "founder", Label: "Founder"}}

	app := NewApp(src, network.DefaultServer)
	app.session.Me.Set(profileTestViewer())
	wide := ui.NewTesterWith(func() {
		app.accountPage("icat", func() bool { return true })
	}, 1180, 900, ui.TesterOptions{Now: testNow, Dark: true})
	defer wide.Close()
	pumpUntil(t, wide, "wide profile columns", func() bool {
		return wide.HasText("Founder") && wide.HasText(locales.TabBoard())
	})
	wide.Frame()
	tabRect, ok := wide.Find(locales.TabBoard())
	if !ok {
		t.Fatalf("tab not found")
	}
	founderRect, ok := wide.Find("Founder")
	if !ok {
		t.Fatalf("summary not found")
	}
	if founderRect.X <= tabRect.X+tabRect.W/2 {
		t.Fatalf("wide profile should place summary right of tabs: tab=%+v summary=%+v", tabRect, founderRect)
	}
	if founderRect.Y > tabRect.Y+200 {
		t.Fatalf("wide profile summary should share the top row: tab=%+v summary=%+v", tabRect, founderRect)
	}

	app2 := NewApp(src, network.DefaultServer)
	app2.session.Me.Set(profileTestViewer())
	narrow := ui.NewTesterWith(func() {
		app2.accountPage("icat", func() bool { return true })
	}, 700, 1600, ui.TesterOptions{Now: testNow, Dark: true})
	defer narrow.Close()
	pumpUntil(t, narrow, "narrow profile", func() bool {
		return narrow.HasText("Founder") && narrow.HasText(locales.TabBoard())
	})
	tabRect, ok = narrow.Find(locales.TabBoard())
	if !ok {
		t.Fatalf("narrow tab not found")
	}
	founderRect, ok = narrow.Find("Founder")
	if !ok {
		t.Fatalf("narrow summary not found")
	}
	if founderRect.Y >= tabRect.Y {
		t.Fatalf("narrow profile should stack summary above tabs: tab=%+v summary=%+v", tabRect, founderRect)
	}
}
