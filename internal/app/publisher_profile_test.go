package app

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf/ui"
)

// publisherProfileStub serves every publisher profile endpoint from memory so
// the profile page's widgets and actions can be exercised without a network.
type publisherProfileStub struct {
	*fakeSource
	mu sync.Mutex

	profile      network.PublisherProfile
	profileErr   error
	profileCalls int

	actorProfile network.PublisherProfile
	actorErr     error
	actorMissing map[string]bool
	actorCalls   []string

	stats            network.PublisherStats
	heatmap          network.Heatmap
	members          []network.PublisherMember
	membersTotal     int
	listMembersCalls int
	fediStatus       network.FediverseStatus

	subStatus         network.PublisherSubscriptionStatus
	subCalls          int
	subscribeCalls    int
	subscribeReturn   network.PublisherSubscriptionStatus
	unsubscribeCalls  int
	unsubscribeReturn network.PublisherSubscriptionStatus
	notifyCalls       []bool
	notifyReturn      network.PublisherSubscription

	relationship network.PublisherRelationship
	relCalls     []string

	actorRel         network.FediverseActorRelationship
	actorFollowCalls []string
	actorPosts       network.Page
	actorPostCalls   []int

	collections     []network.PostCollection
	collectionPosts network.Page
	collectionGets  []string

	surveys []network.Survey

	packs      []network.StickerPack
	packsTotal int
}

func newPublisherProfileStub() *publisherProfileStub {
	return &publisherProfileStub{fakeSource: &fakeSource{}}
}

func (s *publisherProfileStub) GetPublisherProfile(ctx context.Context, name string) (network.PublisherProfile, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.profileCalls++
	if s.profileErr != nil {
		return network.PublisherProfile{}, s.profileErr
	}
	return s.profile, nil
}

func (s *publisherProfileStub) GetFediverseActor(ctx context.Context, id string) (network.PublisherProfile, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.actorCalls = append(s.actorCalls, id)
	if s.actorErr != nil {
		return network.PublisherProfile{}, s.actorErr
	}
	if s.actorMissing[id] {
		return network.PublisherProfile{}, &network.APIError{Status: http.StatusNotFound, Code: "ACTOR_NOT_FOUND", Message: "Actor not found"}
	}
	return s.actorProfile, nil
}

func (s *publisherProfileStub) GetPublisherStats(ctx context.Context, name string) (network.PublisherStats, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.stats, nil
}

func (s *publisherProfileStub) GetPublisherHeatmap(ctx context.Context, name string) (network.Heatmap, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.heatmap, nil
}

func (s *publisherProfileStub) ListPublisherMembers(ctx context.Context, name string, offset, take int) ([]network.PublisherMember, int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.listMembersCalls++
	return append([]network.PublisherMember(nil), s.members...), s.membersTotal, nil
}

func (s *publisherProfileStub) GetPublisherFediverseStatus(ctx context.Context, name string) (network.FediverseStatus, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.fediStatus, nil
}

func (s *publisherProfileStub) GetPublisherSubscription(ctx context.Context, name string) (network.PublisherSubscriptionStatus, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.subCalls++
	return s.subStatus, nil
}

func (s *publisherProfileStub) SubscribePublisher(ctx context.Context, name string) (network.PublisherSubscriptionStatus, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.subscribeCalls++
	s.subStatus = s.subscribeReturn
	return s.subscribeReturn, nil
}

func (s *publisherProfileStub) UnsubscribePublisher(ctx context.Context, name string) (network.PublisherSubscriptionStatus, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.unsubscribeCalls++
	s.subStatus = s.unsubscribeReturn
	return s.unsubscribeReturn, nil
}

func (s *publisherProfileStub) SetPublisherSubscriptionNotify(ctx context.Context, name string, notify bool) (network.PublisherSubscription, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.notifyCalls = append(s.notifyCalls, notify)
	return s.notifyReturn, nil
}

func (s *publisherProfileStub) GetPublisherRelationship(ctx context.Context, name string) (network.PublisherRelationship, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.relationship, nil
}

func (s *publisherProfileStub) setRelationshipFlag(flag string) network.PublisherRelationship {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.relCalls = append(s.relCalls, flag)
	if strings.HasPrefix(flag, "un") {
		// Unblocking keeps a mute; unmuting keeps a block, as the server does.
		switch flag {
		case "unblock":
			s.relationship.IsBlocking = false
		case "unmute":
			s.relationship.IsMuting = false
		}
	} else {
		switch flag {
		case "block":
			s.relationship.IsBlocking = true
		case "mute":
			s.relationship.IsMuting = true
		}
	}
	return s.relationship
}

func (s *publisherProfileStub) BlockPublisher(ctx context.Context, name string) (network.PublisherRelationship, error) {
	return s.setRelationshipFlag("block"), nil
}

func (s *publisherProfileStub) UnblockPublisher(ctx context.Context, name string) (network.PublisherRelationship, error) {
	return s.setRelationshipFlag("unblock"), nil
}

func (s *publisherProfileStub) MutePublisher(ctx context.Context, name string) (network.PublisherRelationship, error) {
	return s.setRelationshipFlag("mute"), nil
}

func (s *publisherProfileStub) UnmutePublisher(ctx context.Context, name string) (network.PublisherRelationship, error) {
	return s.setRelationshipFlag("unmute"), nil
}

func (s *publisherProfileStub) GetFediverseActorRelationship(ctx context.Context, id string) (network.FediverseActorRelationship, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.actorRel, nil
}

func (s *publisherProfileStub) FollowFediverseActor(ctx context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.actorFollowCalls = append(s.actorFollowCalls, "follow:"+id)
	s.actorRel = network.FediverseActorRelationship{ActorID: id, IsFollowing: false, IsPending: true}
	return nil
}

func (s *publisherProfileStub) UnfollowFediverseActor(ctx context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.actorFollowCalls = append(s.actorFollowCalls, "unfollow:"+id)
	s.actorRel = network.FediverseActorRelationship{ActorID: id}
	return nil
}

func (s *publisherProfileStub) ListFediverseActorPosts(ctx context.Context, id string, offset, take int) (network.Page, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.actorPostCalls = append(s.actorPostCalls, offset)
	return s.actorPosts, nil
}

func (s *publisherProfileStub) ListPublisherCollections(ctx context.Context, publisher string) ([]network.PostCollection, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]network.PostCollection(nil), s.collections...), nil
}

func (s *publisherProfileStub) ListCollectionPosts(ctx context.Context, publisher, slug string, offset, take int) (network.Page, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.collectionGets = append(s.collectionGets, publisher+"/"+slug)
	return s.collectionPosts, nil
}

func (s *publisherProfileStub) ListMySurveys(ctx context.Context, publisher string, offset, take int) (network.SurveyPage, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return network.SurveyPage{Surveys: append([]network.Survey(nil), s.surveys...), Total: len(s.surveys)}, nil
}

func (s *publisherProfileStub) ListPublisherStickerPacks(ctx context.Context, pubName string, q network.StickerPackQuery) (network.StickerPackPage, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	start := q.Offset
	if start > len(s.packs) {
		start = len(s.packs)
	}
	end := start + q.Take
	if q.Take <= 0 || end > len(s.packs) {
		end = len(s.packs)
	}
	return network.StickerPackPage{Packs: append([]network.StickerPack(nil), s.packs[start:end]...), Total: max(s.packsTotal, len(s.packs))}, nil
}

func (s *publisherProfileStub) calls(fn func(*publisherProfileStub)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	fn(s)
}

// localPublisherProfile is the publisher payload the header, heatmap, and
// collections tests draw.
func localPublisherProfile() network.PublisherProfile {
	return network.PublisherProfile{
		Publisher: network.Publisher{
			ID:          "p1",
			Name:        "icat",
			Nick:        "iCat",
			Bio:         "Cat on the internet",
			Description: "Local publisher",
			Account:     &network.Account{ID: "a1", Name: "icat", Nick: "iCat"},
		},
		Type:         network.PublisherTypeIndividual,
		Verification: &network.VerificationMark{Type: 1, Title: "Verified"},
		Realm:        &network.Realm{ID: "r1", Slug: "solar", Name: "Solar Realm"},
	}
}

func renderPublisherProfileByName(app *App, name string, wide bool) *ui.Tester {
	return ui.NewTesterWith(func() {
		app.publisherProfilePageByName(name, func() bool { return wide })
	}, 1280, 1000, ui.TesterOptions{Now: testNow})
}

func renderPublisherProfileInitial(app *App, initial *network.Publisher, wide bool) *ui.Tester {
	return ui.NewTesterWith(func() {
		app.publisherProfilePage(initial, func() bool { return wide })
	}, 1280, 1000, ui.TesterOptions{Now: testNow})
}

func TestPublisherProfileOpenersPushRoutes(t *testing.T) {
	app := NewApp(&fakeSource{}, "")
	app.openPublisherProfile("icat")
	if got := app.nav.router.Path(); got != "/publishers/icat" {
		t.Fatalf("openPublisherProfile route = %q, want /publishers/icat", got)
	}
	app.openPublisherProfile("  ")
	if got := app.nav.router.Path(); got != "/publishers/icat" {
		t.Fatalf("blank openPublisherProfile pushed %q", got)
	}
	app.openFediverseActor("actor-uuid")
	if got := app.nav.router.Path(); got != "/fediverse/actors/actor-uuid" {
		t.Fatalf("openFediverseActor route = %q, want /fediverse/actors/actor-uuid", got)
	}
	app.openFediverseActor("")
	if got := app.nav.router.Path(); got != "/fediverse/actors/actor-uuid" {
		t.Fatalf("blank openFediverseActor pushed %q", got)
	}
}

func TestPublisherProfileHeaderHeatmapCollectionsAndPinned(t *testing.T) {
	src := newPublisherProfileStub()
	src.profile = localPublisherProfile()
	src.stats = network.PublisherStats{PostsCreated: 4, SubscribersCount: 7}
	src.membersTotal = 3
	src.heatmap = network.Heatmap{
		Unit:  "posts",
		Items: []network.HeatmapItem{{Date: testNow.AddDate(0, 0, -1), Count: 3}},
	}
	src.fediStatus = network.FediverseStatus{
		Enabled:       true,
		FollowerCount: 5,
		Actor: &network.PublisherProfile{
			Type:      network.PublisherTypeIndividual,
			Publisher: network.Publisher{Name: "icat"},
			Actor:     &network.PublisherActor{Username: "icat", InstanceDomain: "api.solian.app"},
		},
	}
	src.subStatus = network.PublisherSubscriptionStatus{
		Status:       "subscribed",
		IsActive:     true,
		Subscription: &network.PublisherSubscription{ID: "s1", Notify: true, IsActive: true},
	}
	src.collections = []network.PostCollection{
		{ID: "c1", Slug: "go", Name: "Go Notes", Description: "Server side", PublisherID: "p1"},
	}
	src.collectionPosts = network.Page{
		Posts: []network.Post{makePost("cp1", "Collection post", "In collection", 2*time.Minute)},
		Total: 1,
	}
	pinned := makePost("pin-1", "Pinned announcement", "Pinned body", time.Hour)
	plain := makePost("pub-1", "Publisher post", "Body of publisher post", time.Minute)
	src.setList(func(q network.Query) (network.Page, error) {
		if q.Publisher != "icat" {
			t.Errorf("ListPosts publisher = %q, want icat", q.Publisher)
		}
		if q.Pinned != nil && *q.Pinned {
			return network.Page{Posts: []network.Post{pinned}, Total: 1}, nil
		}
		return network.Page{Posts: []network.Post{plain}, Total: 1}, nil
	})

	app := NewApp(src, network.DefaultServer)
	app.session.token = "tok"
	tt := renderPublisherProfileByName(app, "icat", false)
	defer tt.Close()

	pumpUntil(t, tt, "profile header", func() bool {
		return tt.HasText("iCat") && tt.HasText("Cat on the internet") &&
			tt.HasText("7 subscribers") && tt.HasText("3 members") && tt.HasText("4 posts")
	})
	if !tt.HasText("@icat") {
		t.Fatalf("handle chip missing; texts = %q", tt.Texts())
	}
	if !tt.HasText(locales.PublisherBelongsTo("iCat")) && !tt.HasText(locales.PublisherBelongsTo("@icat")) {
		t.Fatalf("account chip missing; texts = %q", tt.Texts())
	}
	if !tt.HasText(locales.PublisherBelongsToRealm("Solar Realm")) {
		t.Fatalf("realm chip missing; texts = %q", tt.Texts())
	}
	pumpUntil(t, tt, "heatmap legend and posts", func() bool {
		return tt.HasText(locales.ActivityHeatmapLess()) && tt.HasText(locales.ActivityHeatmapMore()) &&
			tt.HasText(locales.EventHubWeekdayMon()) &&
			tt.HasText("Pinned announcement") && tt.HasText("Publisher post")
	})

	// Collections tab lists the publisher's collections and opens one.
	if err := tt.Click(locales.Collections()); err != nil {
		t.Fatalf("open collections tab: %v", err)
	}
	pumpUntil(t, tt, "collection card", func() bool {
		return tt.HasText("Go Notes") && tt.HasText("Server side")
	})
	if err := tt.Click("Go Notes"); err != nil {
		t.Fatalf("open collection: %v", err)
	}
	pumpUntil(t, tt, "collection posts", func() bool {
		return tt.HasText("Collection post") && tt.HasText("In collection")
	})
	src.mu.Lock()
	gets := append([]string(nil), src.collectionGets...)
	src.mu.Unlock()
	if len(gets) != 1 || gets[0] != "icat/go" {
		t.Fatalf("ListCollectionPosts calls = %v, want [icat/go]", gets)
	}

	// About tab shows the counters and the publisher's federation state.
	if err := tt.Click(locales.Close()); err != nil {
		t.Fatalf("close collection dialog: %v", err)
	}
	pumpUntil(t, tt, "dialog closed", func() bool { return !tt.HasText("Collection post") })
	if err := tt.Click(locales.PublisherAbout()); err != nil {
		t.Fatalf("open about tab: %v", err)
	}
	pumpUntil(t, tt, "about tab", func() bool {
		return tt.HasText(locales.PublisherFediverseTitle()) && tt.HasText("5 fediverse followers")
	})
}

func TestPublisherProfileSubscribeNotifyAndUnsubscribe(t *testing.T) {
	src := newPublisherProfileStub()
	src.profile = localPublisherProfile()
	src.subStatus = network.PublisherSubscriptionStatus{Status: "none"}
	src.subscribeReturn = network.PublisherSubscriptionStatus{
		Status:       "subscribed",
		IsActive:     true,
		Subscription: &network.PublisherSubscription{ID: "s1", State: network.PublisherSubscriptionAccepted, Notify: true, IsActive: true},
	}
	src.notifyReturn = network.PublisherSubscription{ID: "s1", State: network.PublisherSubscriptionAccepted, Notify: false, IsActive: true}
	src.unsubscribeReturn = network.PublisherSubscriptionStatus{Status: "none"}
	src.setList(func(q network.Query) (network.Page, error) { return network.Page{}, nil })

	app := NewApp(src, network.DefaultServer)
	app.session.token = "tok"
	tt := renderPublisherProfileByName(app, "icat", false)
	defer tt.Close()

	pumpUntil(t, tt, "subscribe button", func() bool {
		return tt.HasText(locales.PublisherSubscribe()) && tt.HasText("iCat")
	})
	if err := tt.Click(locales.PublisherSubscribe()); err != nil {
		t.Fatalf("click subscribe: %v", err)
	}
	pumpUntil(t, tt, "subscribed state", func() bool {
		return tt.HasText(locales.PublisherUnsubscribe()) && tt.HasText(locales.NotificationsEnabled())
	})
	src.calls(func(s *publisherProfileStub) {
		if s.subscribeCalls != 1 {
			t.Fatalf("SubscribePublisher calls = %d, want 1", s.subscribeCalls)
		}
	})

	if err := tt.Click(locales.NotificationsEnabled()); err != nil {
		t.Fatalf("toggle notifications: %v", err)
	}
	pumpUntil(t, tt, "notifications off", func() bool {
		return tt.HasText(locales.NotificationsDisabled())
	})
	src.calls(func(s *publisherProfileStub) {
		if len(s.notifyCalls) != 1 || s.notifyCalls[0] != false {
			t.Fatalf("SetPublisherSubscriptionNotify calls = %v, want [false]", s.notifyCalls)
		}
	})

	// Unsubscribe asks for confirmation first.
	if err := tt.Click(locales.PublisherUnsubscribe()); err != nil {
		t.Fatalf("click unsubscribe: %v", err)
	}
	pumpUntil(t, tt, "unsubscribe confirmation", func() bool {
		return tt.HasText(locales.PublisherUnsubscribeConfirmTitle()) && tt.HasText(locales.PublisherUnsubscribeConfirmHint())
	})
	if err := tt.Click(locales.PublisherUnsubscribe()); err != nil {
		t.Fatalf("confirm unsubscribe: %v", err)
	}
	pumpUntil(t, tt, "unsubscribed state", func() bool {
		return tt.HasText(locales.PublisherSubscribe()) && !tt.HasText(locales.PublisherUnsubscribe())
	})
	src.calls(func(s *publisherProfileStub) {
		if s.unsubscribeCalls != 1 {
			t.Fatalf("UnsubscribePublisher calls = %d, want 1", s.unsubscribeCalls)
		}
	})
}

func TestPublisherProfileOverflowMenuCopiesLinkAndBlocks(t *testing.T) {
	src := newPublisherProfileStub()
	src.profile = localPublisherProfile()
	src.setList(func(q network.Query) (network.Page, error) { return network.Page{}, nil })

	app := NewApp(src, network.DefaultServer)
	app.session.token = "tok"
	tt := renderPublisherProfileByName(app, "icat", false)
	defer tt.Close()

	pumpUntil(t, tt, "header loaded", func() bool { return tt.HasText("iCat") })
	if err := tt.Click(locales.MoreOptions()); err != nil {
		t.Fatalf("open overflow menu: %v", err)
	}
	if err := tt.ChooseMenuItem(locales.CopyLink()); err != nil {
		t.Fatalf("choose copy link: %v", err)
	}
	pumpUntil(t, tt, "copied snackbar", func() bool { return tt.HasText(locales.Copied()) })

	if err := tt.Click(locales.MoreOptions()); err != nil {
		t.Fatalf("reopen overflow menu: %v", err)
	}
	if err := tt.ChooseMenuItem(locales.BlockUser()); err != nil {
		t.Fatalf("choose block: %v", err)
	}
	pumpUntil(t, tt, "blocked relation", func() bool {
		src.mu.Lock()
		defer src.mu.Unlock()
		return len(src.relCalls) == 1 && src.relCalls[0] == "block" && src.relationship.IsBlocking
	})

	if err := tt.Click(locales.MoreOptions()); err != nil {
		t.Fatalf("reopen overflow menu after block: %v", err)
	}
	if err := tt.ChooseMenuItem(locales.MuteUser()); err != nil {
		t.Fatalf("choose mute: %v", err)
	}
	pumpUntil(t, tt, "muted relation", func() bool {
		src.mu.Lock()
		defer src.mu.Unlock()
		return len(src.relCalls) == 2 && src.relCalls[1] == "mute" && src.relationship.IsMuting
	})

	if err := tt.Click(locales.MoreOptions()); err != nil {
		t.Fatalf("reopen overflow menu after mute: %v", err)
	}
	if err := tt.ChooseMenuItem(locales.UnblockUser()); err != nil {
		t.Fatalf("choose unblock: %v", err)
	}
	pumpUntil(t, tt, "unblocked relation", func() bool {
		src.mu.Lock()
		defer src.mu.Unlock()
		return len(src.relCalls) == 3 && src.relCalls[2] == "unblock" && !src.relationship.IsBlocking
	})
}

func TestPublisherProfileSurveysAndStickersTabs(t *testing.T) {
	src := newPublisherProfileStub()
	src.profile = localPublisherProfile()
	src.setList(func(q network.Query) (network.Page, error) { return network.Page{}, nil })
	src.surveys = []network.Survey{
		{ID: "s1", Title: "Reader survey", Description: "Tell us what to write", Status: network.SurveyStatusPublished, Questions: make([]network.SurveyQuestion, 3)},
	}
	src.packs = []network.StickerPack{
		{ID: "pack-1", Name: "Cat Packs", Description: "Cute cats", Prefix: "cat"},
	}
	src.packsTotal = 1

	app := NewApp(src, network.DefaultServer)
	app.session.token = "tok"
	tt := renderPublisherProfileByName(app, "icat", false)
	defer tt.Close()

	pumpUntil(t, tt, "profile loaded", func() bool { return tt.HasText("iCat") })
	if err := tt.Click(locales.Surveys()); err != nil {
		t.Fatalf("open surveys tab: %v", err)
	}
	pumpUntil(t, tt, "survey row", func() bool {
		return tt.HasText("Reader survey") && tt.HasText("Tell us what to write") && tt.HasText("3 "+locales.SurveyQuestionsUnit())
	})
	if err := tt.Click(locales.Stickers()); err != nil {
		t.Fatalf("open stickers tab: %v", err)
	}
	pumpUntil(t, tt, "sticker pack", func() bool {
		return tt.HasText("Cat Packs") && tt.HasText("Cute cats")
	})
	if err := tt.Click(locales.Surveys()); err != nil {
		t.Fatalf("back to surveys tab: %v", err)
	}
	pumpUntil(t, tt, "survey row again", func() bool { return tt.HasText("Reader survey") })
	if err := tt.Click("Reader survey"); err != nil {
		t.Fatalf("open survey: %v", err)
	}
	pumpUntil(t, tt, "survey route", func() bool {
		return app.nav.router.Path() == "/surveys/s1"
	})
}

func TestPublisherProfileFediverseActorDeepLink(t *testing.T) {
	lastActive := testNow.Add(-30 * time.Minute)
	src := newPublisherProfileStub()
	src.profileErr = &network.APIError{Status: http.StatusNotFound, Code: "PUBLISHER_NOT_FOUND", Message: "Publisher not found"}
	src.actorProfile = network.PublisherProfile{
		Publisher: network.Publisher{
			ID:   "actor-uuid",
			Name: "alice",
			Nick: "Alice",
			Bio:  "<p>Hello <b>fediverse</b></p>",
		},
		Type: network.PublisherTypeFediverse,
		Actor: &network.PublisherActor{
			Username:       "alice",
			InstanceDomain: "pleroma.example",
			FullHandle:     "alice@pleroma.example",
			WebURL:         "https://pleroma.example/@alice",
			IsBot:          true,
			FollowersCount: 42,
			PostCount:      7,
			LastActivityAt: &lastActive,
		},
		Metadata: map[string]any{
			"_misskey_followedMessage": "Read the rules",
			"tag": []any{
				map[string]any{"type": "Hashtag", "name": "#news", "href": "https://pleroma.example/tags/news"},
				map[string]any{"type": "Emoji", "name": "cat", "icon": map[string]any{"url": "https://cdn.example/cat.png"}},
			},
			"attachment": []any{
				map[string]any{"type": "PropertyValue", "name": "Website", "value": `<a href="https://blog.example">blog.example</a>`},
			},
		},
	}
	src.actorPosts = network.Page{
		Posts: []network.Post{makePost("rp1", "Remote post", "From the fediverse", 3*time.Minute)},
		Total: 1,
	}
	src.setList(func(q network.Query) (network.Page, error) {
		t.Errorf("ListPosts should not be called for a fediverse actor: %+v", q)
		return network.Page{}, nil
	})

	app := NewApp(src, network.DefaultServer)
	app.session.token = "tok"
	tt := renderPublisherProfileByName(app, "actor-uuid", false)
	defer tt.Close()

	pumpUntil(t, tt, "actor profile", func() bool {
		return tt.HasText("Alice") && tt.HasText("Hello fediverse") && tt.HasText("@alice@pleroma.example")
	})
	src.calls(func(s *publisherProfileStub) {
		if len(s.actorCalls) != 1 || s.actorCalls[0] != "actor-uuid" {
			t.Fatalf("GetFediverseActor calls = %v, want [actor-uuid]", s.actorCalls)
		}
	})
	for _, want := range []string{
		"BOT",
		locales.PublisherBelongsToInstance("pleroma.example"),
		"42 fediverse followers",
		locales.FediverseProfileHint(),
		locales.ViewOnOriginalSite(),
		"Read the rules",
		"#news",
		locales.ProfileFields(),
		"Website",
		"blog.example",
		"Last active",
		"Remote post",
	} {
		if !tt.HasText(want) {
			t.Fatalf("fediverse profile missing %q; texts = %q", want, tt.Texts())
		}
	}
	if tt.HasText(locales.PublisherAbout()) {
		t.Fatalf("fediverse profile should not show local publishing tabs")
	}

	// Follow from the actor header, then unfollow through the confirmation.
	if err := tt.Click(locales.PublisherFollow()); err != nil {
		t.Fatalf("click follow: %v", err)
	}
	pumpUntil(t, tt, "follow pending state", func() bool {
		return tt.HasText(locales.PublisherFollowPending())
	})
	src.calls(func(s *publisherProfileStub) {
		if len(s.actorFollowCalls) != 1 || s.actorFollowCalls[0] != "follow:actor-uuid" {
			t.Fatalf("FollowFediverseActor calls = %v", s.actorFollowCalls)
		}
	})

	if err := tt.Click(locales.PublisherFollowPending()); err != nil {
		t.Fatalf("click pending follow: %v", err)
	}
	pumpUntil(t, tt, "unfollow confirmation", func() bool {
		return tt.HasText(locales.PublisherUnsubscribeConfirmTitle())
	})
	if err := tt.Click(locales.PublisherUnsubscribe()); err != nil {
		t.Fatalf("confirm unfollow: %v", err)
	}
	pumpUntil(t, tt, "follow state after unfollow", func() bool {
		return tt.HasText(locales.PublisherFollow())
	})
	src.calls(func(s *publisherProfileStub) {
		if len(s.actorFollowCalls) != 2 || s.actorFollowCalls[1] != "unfollow:actor-uuid" {
			t.Fatalf("UnfollowFediverseActor calls = %v", s.actorFollowCalls)
		}
	})
}

func TestPublisherProfileSeededRemoteActorResolvesByActorID(t *testing.T) {
	src := newPublisherProfileStub()
	src.profileErr = &network.APIError{Status: http.StatusNotFound, Code: "PUBLISHER_NOT_FOUND", Message: "Publisher not found"}
	src.actorMissing = map[string]bool{"alice": true}
	src.actorProfile = network.PublisherProfile{
		Publisher: network.Publisher{ID: "actor-uuid", Name: "alice", Nick: "Alice"},
		Type:      network.PublisherTypeFediverse,
		Actor:     &network.PublisherActor{Username: "alice", InstanceDomain: "pleroma.example", FullHandle: "alice@pleroma.example", WebURL: "https://pleroma.example/@alice"},
	}
	src.actorPosts = network.Page{
		Posts: []network.Post{makePost("rp1", "Remote post", "From the fediverse", 3*time.Minute)},
		Total: 1,
	}

	app := NewApp(src, network.DefaultServer)
	app.session.token = "tok"
	seed := &network.Publisher{ID: "actor-uuid", Name: "alice", Nick: "Alice"}
	tt := renderPublisherProfileInitial(app, seed, true)
	defer tt.Close()

	pumpUntil(t, tt, "seeded actor resolved by id", func() bool {
		return tt.HasText("Alice") && tt.HasText("@alice@pleroma.example") && tt.HasText("Remote post")
	})
	src.calls(func(s *publisherProfileStub) {
		if len(s.actorCalls) != 2 || s.actorCalls[0] != "alice" || s.actorCalls[1] != "actor-uuid" {
			t.Fatalf("GetFediverseActor calls = %v, want [alice actor-uuid]", s.actorCalls)
		}
	})
}

func TestPublisherProfileSignedOutActionsOfferSignIn(t *testing.T) {
	src := newPublisherProfileStub()
	src.profile = localPublisherProfile()
	src.setList(func(q network.Query) (network.Page, error) { return network.Page{}, nil })

	app := NewApp(src, network.DefaultServer)
	tt := renderPublisherProfileByName(app, "icat", false)
	defer tt.Close()

	pumpUntil(t, tt, "signed out header", func() bool {
		return tt.HasText("iCat") && tt.HasText(locales.PublisherSignInToSubscribe()) &&
			tt.HasText(locales.SignIn()) && !tt.HasText(locales.PublisherSubscribe())
	})
	src.calls(func(s *publisherProfileStub) {
		if s.subCalls != 0 {
			t.Fatalf("subscription must not be fetched when signed out, got %d calls", s.subCalls)
		}
	})

	// The surveys tab is account-owned, so it invites the visitor to sign in.
	if err := tt.Click(locales.Surveys()); err != nil {
		t.Fatalf("open surveys tab signed out: %v", err)
	}
	pumpUntil(t, tt, "surveys sign in state", func() bool {
		return tt.HasText(locales.SurveysSignInBody())
	})
	if err := tt.Click(locales.SignIn()); err != nil {
		t.Fatalf("click sign in: %v", err)
	}
	pumpUntil(t, tt, "login route", func() bool { return app.nav.router.Path() == pathLogin })
}

func TestPublisherProfileFetchErrorRetry(t *testing.T) {
	src := newPublisherProfileStub()
	src.profile = localPublisherProfile()
	src.profileErr = errors.New("publisher service is down")
	src.setList(func(q network.Query) (network.Page, error) { return network.Page{}, nil })

	app := NewApp(src, network.DefaultServer)
	tt := renderPublisherProfileByName(app, "icat", false)
	defer tt.Close()

	pumpUntil(t, tt, "profile error", func() bool {
		return tt.HasText(locales.PublisherLoadFailed()) && tt.HasText("publisher service is down") &&
			tt.HasText(locales.Retry())
	})
	src.mu.Lock()
	src.profileErr = nil
	src.mu.Unlock()
	if err := tt.Click(locales.Retry()); err != nil {
		t.Fatalf("retry profile: %v", err)
	}
	pumpUntil(t, tt, "profile after retry", func() bool {
		return tt.HasText("iCat") && tt.HasText("Cat on the internet")
	})
	src.calls(func(s *publisherProfileStub) {
		if s.profileCalls != 2 {
			t.Fatalf("GetPublisherProfile calls = %d, want 2", s.profileCalls)
		}
	})
}

func TestPublisherProfilePostsErrorRetry(t *testing.T) {
	src := newPublisherProfileStub()
	src.profile = localPublisherProfile()
	fail := true
	src.setList(func(q network.Query) (network.Page, error) {
		if fail {
			return network.Page{}, errors.New("posts failed")
		}
		return network.Page{Posts: []network.Post{makePost("pub-1", "Publisher post", "Body of publisher post", time.Minute)}, Total: 1}, nil
	})

	app := NewApp(src, network.DefaultServer)
	tt := renderPublisherProfileByName(app, "icat", false)
	defer tt.Close()

	pumpUntil(t, tt, "posts error", func() bool {
		return tt.HasText(locales.FailedPublisherPosts()) && tt.HasText("posts failed")
	})
	fail = false
	if err := tt.Click(locales.Retry()); err != nil {
		t.Fatalf("retry posts: %v", err)
	}
	pumpUntil(t, tt, "posts after retry", func() bool {
		return tt.HasText("Publisher post") && tt.HasText("Body of publisher post")
	})
}

func TestPublisherProfileSeedAndWideLayout(t *testing.T) {
	src := newPublisherProfileStub()
	src.profile = localPublisherProfile()
	src.stats = network.PublisherStats{PostsCreated: 2, SubscribersCount: 1}
	src.heatmap = network.Heatmap{
		Unit:  "posts",
		Items: []network.HeatmapItem{{Date: testNow.AddDate(0, 0, -2), Count: 1}},
	}
	src.collections = []network.PostCollection{{ID: "c1", Slug: "go", Name: "Go Notes", PublisherID: "p1"}}
	src.setList(func(q network.Query) (network.Page, error) {
		if q.Pinned != nil && *q.Pinned {
			return network.Page{}, nil
		}
		return network.Page{Posts: []network.Post{makePost("pub-1", "Publisher post", "Body of publisher post", time.Minute)}, Total: 1}, nil
	})

	app := NewApp(src, network.DefaultServer)
	seed := &network.Publisher{ID: "p1", Name: "icat", Nick: "iCat"}
	tt := renderPublisherProfileInitial(app, seed, true)
	defer tt.Close()

	pumpUntil(t, tt, "seed header immediately", func() bool { return tt.HasText("iCat") })
	pumpUntil(t, tt, "wide layout content", func() bool {
		return tt.HasText("Publisher post") && tt.HasText(locales.ActivityHeatmapLess()) &&
			tt.HasText(locales.PublisherPosts()) && tt.HasText(locales.Collections())
	})
	src.calls(func(s *publisherProfileStub) {
		if s.profileCalls != 1 {
			t.Fatalf("GetPublisherProfile calls = %d, want 1", s.profileCalls)
		}
	})
	if err := tt.Click(locales.Collections()); err != nil {
		t.Fatalf("wide collections tab: %v", err)
	}
	pumpUntil(t, tt, "wide collections tab content", func() bool { return tt.HasText("Go Notes") })
}

func TestPublisherProfileSeedKeepsPageOnRefetchError(t *testing.T) {
	src := newPublisherProfileStub()
	src.profileErr = errors.New("profile refetch failed")
	src.setList(func(q network.Query) (network.Page, error) {
		if q.Pinned != nil && *q.Pinned {
			return network.Page{}, nil
		}
		return network.Page{Posts: []network.Post{makePost("pub-1", "Publisher post", "Body of publisher post", time.Minute)}, Total: 1}, nil
	})

	app := NewApp(src, network.DefaultServer)
	seed := &network.Publisher{ID: "p1", Name: "icat", Nick: "iCat"}
	tt := renderPublisherProfileInitial(app, seed, false)
	defer tt.Close()

	pumpUntil(t, tt, "seeded profile with error notice", func() bool {
		return tt.HasText("iCat") && tt.HasText("profile refetch failed") && tt.HasText("Publisher post")
	})
	src.mu.Lock()
	src.profile = localPublisherProfile()
	src.profileErr = nil
	src.mu.Unlock()
	if err := tt.Click(locales.Retry()); err != nil {
		t.Fatalf("retry profile from notice: %v", err)
	}
	pumpUntil(t, tt, "recovered profile", func() bool {
		return tt.HasText("Cat on the internet") && !tt.HasText("profile refetch failed")
	})
}
