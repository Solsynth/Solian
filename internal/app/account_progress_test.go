package app

import (
	"context"
	"sync"
	"testing"
	"time"

	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf/ui"
)

type progressStubSource struct {
	*fakeSource
	mu sync.Mutex

	me             network.CurrentAccount
	credits        float64
	achievements   []network.AchievementState
	stats          network.AchievementStats
	quests         []network.QuestState
	grants         []network.ProgressRewardGrant
	badges         []network.AccountBadge
	manifest       []network.BadgeManifestEntry
	expRecords     []network.ExperienceRecord
	creditRecords  []network.SocialCreditRecord
	achQueries     []string
	activatedBadge string
	creditsErr     error
}

func (s *progressStubSource) GetCurrentAccount(ctx context.Context) (network.CurrentAccount, error) {
	return s.me, nil
}
func (s *progressStubSource) GetMyCredits(ctx context.Context) (float64, error) {
	if s.creditsErr != nil {
		return 0, s.creditsErr
	}
	return s.credits, nil
}
func (s *progressStubSource) GetMyLeveling(ctx context.Context) (network.AccountLeveling, error) {
	return network.AccountLeveling{}, nil
}
func (s *progressStubSource) GetMyBadges(ctx context.Context) ([]network.AccountBadge, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]network.AccountBadge(nil), s.badges...), nil
}

func (s *progressStubSource) ListAchievements(ctx context.Context, query string) ([]network.AchievementState, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.achQueries = append(s.achQueries, query)
	if query == "zzz" {
		return nil, nil
	}
	return append([]network.AchievementState(nil), s.achievements...), nil
}
func (s *progressStubSource) GetAchievementStats(ctx context.Context) (network.AchievementStats, error) {
	return s.stats, nil
}
func (s *progressStubSource) ListQuests(ctx context.Context) ([]network.QuestState, error) {
	return append([]network.QuestState(nil), s.quests...), nil
}
func (s *progressStubSource) ListProgressRewardGrants(ctx context.Context, offset, take int) ([]network.ProgressRewardGrant, int, error) {
	return append([]network.ProgressRewardGrant(nil), s.grants...), len(s.grants), nil
}
func (s *progressStubSource) ActivateBadge(ctx context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.activatedBadge = id
	for i := range s.badges {
		if s.badges[i].ID == id {
			now := testNow
			s.badges[i].ActivatedAt = &now
		} else {
			s.badges[i].ActivatedAt = nil
		}
	}
	return nil
}
func (s *progressStubSource) GetBadgesManifest(ctx context.Context) ([]network.BadgeManifestEntry, error) {
	return append([]network.BadgeManifestEntry(nil), s.manifest...), nil
}
func (s *progressStubSource) ListExperienceRecords(ctx context.Context, offset, take int) ([]network.ExperienceRecord, int, error) {
	return append([]network.ExperienceRecord(nil), s.expRecords...), len(s.expRecords), nil
}
func (s *progressStubSource) ListSocialCreditHistory(ctx context.Context, offset, take int) ([]network.SocialCreditRecord, int, error) {
	return append([]network.SocialCreditRecord(nil), s.creditRecords...), len(s.creditRecords), nil
}

func TestProgressPageTabsSearchAndActivation(t *testing.T) {
	completed := testNow.Add(-40 * time.Minute)
	nextReset := testNow.Add(3 * time.Hour)
	src := &progressStubSource{
		fakeSource: &fakeSource{},
		me:         network.CurrentAccount{ID: "u1", Name: "me", Nick: "Me"},
		credits:    160.5,
		achievements: []network.AchievementState{{
			ProgressStateBase: network.ProgressStateBase{
				Identifier: "first-post", Title: "First Post", Summary: "Post once", Icon: "ink",
				ProgressCount: 1, TargetCount: 1, IsCompleted: true, CompletedAt: &completed,
				Reward: network.ProgressRewardDefinition{Experience: 50},
			},
		}},
		stats: network.AchievementStats{
			TotalCount: 10, CompletedCount: 4, CompletionPercentage: 40,
		},
		quests: []network.QuestState{{
			ProgressStateBase: network.ProgressStateBase{
				Identifier: "daily-checkin", Title: "Daily check-in", Summary: "Check in today", Icon: "calendar",
				ProgressCount: 1, TargetCount: 3,
				Reward: network.ProgressRewardDefinition{Experience: 10},
			},
			PeriodKey:   "2027-01-01",
			NextResetAt: &nextReset,
			Schedule:    &network.QuestScheduleConfig{Repeatability: "daily"},
		}},
		grants: []network.ProgressRewardGrant{{
			ID: "g1", DefinitionType: "achievement", DefinitionTitle: "First Post",
			Reward:    &network.ProgressRewardDefinition{Experience: 50},
			CreatedAt: testNow.Add(-10 * time.Minute),
		}},
		badges: []network.AccountBadge{{ID: "b1", Type: "progression.post.expert", Label: "Expert"}},
		manifest: []network.BadgeManifestEntry{{
			Identifier: "progression.post.expert", Label: "Better than 陆游",
			Caption: "Created many posts", Icon: "draw", Color: "#6366f1",
		}},
	}
	app, tt := newTestApp(src, 1280, 900)
	tt.Frame()
	app.openProgress()

	pumpUntil(t, tt, "achievements tab", func() bool {
		return tt.HasText("First Post") && tt.HasText("4 / 10") && tt.HasText("40%")
	})
	if !tt.HasText("+50 EXP") {
		t.Fatalf("achievement reward chip missing; texts=%q", tt.Texts())
	}

	// Achievement detail dialog.
	if err := tt.Click("First Post"); err != nil {
		t.Fatalf("open achievement detail: %v", err)
	}
	pumpUntil(t, tt, "achievement detail", func() bool {
		return tt.HasText(locales.RewardsTitle()) && tt.HasText("Post once")
	})
	if err := tt.Click(locales.Close()); err != nil {
		t.Fatalf("close achievement detail: %v", err)
	}

	// Search filters through the server.
	if err := tt.Focus(locales.SearchAchievements()); err != nil {
		t.Fatalf("focus achievements search: %v", err)
	}
	tt.Type("zzz")
	pumpUntil(t, tt, "empty search results", func() bool { return tt.HasText(locales.NoSearchResults()) })
	src.mu.Lock()
	queries := append([]string(nil), src.achQueries...)
	src.mu.Unlock()
	if len(queries) == 0 || queries[len(queries)-1] != "zzz" {
		t.Fatalf("achievement search queries = %q, want trailing zzz", queries)
	}
	// Clear the search.
	tt.Focus(locales.SearchAchievements())
	for range "zzz" {
		tt.Key(0, ui.KeyBackspace)
	}

	// Quests tab.
	if err := tt.Click(locales.TabQuests()); err != nil {
		t.Fatalf("open quests tab: %v", err)
	}
	pumpUntil(t, tt, "quests tab", func() bool {
		return tt.HasText("Daily check-in") && tt.HasText("1/3") && tt.HasText(locales.QuestDaily())
	})
	if err := tt.Click("Daily check-in"); err != nil {
		t.Fatalf("open quest detail: %v", err)
	}
	pumpUntil(t, tt, "quest detail", func() bool { return tt.HasText("Check in today") && tt.HasText(locales.TaskProgress()) })
	if err := tt.Click(locales.Close()); err != nil {
		t.Fatalf("close quest detail: %v", err)
	}

	// Rewards tab.
	if err := tt.Click(locales.TabRewards()); err != nil {
		t.Fatalf("open rewards tab: %v", err)
	}
	pumpUntil(t, tt, "rewards tab", func() bool {
		return tt.HasText("First Post") && tt.HasText(locales.TabAchievements())
	})

	// Badges tab and activation.
	if err := tt.Click(locales.TabBadges()); err != nil {
		t.Fatalf("open badges tab: %v", err)
	}
	pumpUntil(t, tt, "badges tab", func() bool {
		return tt.HasText("Better than 陆游") && tt.HasText("Created many posts") && tt.HasText(locales.Activate())
	})
	if err := tt.Click(locales.Activate()); err != nil {
		t.Fatalf("activate badge: %v", err)
	}
	pumpUntil(t, tt, "badge activated", func() bool {
		src.mu.Lock()
		got := src.activatedBadge
		src.mu.Unlock()
		return got == "b1" && !tt.HasText(locales.Activate())
	})
}

func TestLevelingPageTabsAndHistory(t *testing.T) {
	src := &progressStubSource{
		fakeSource: &fakeSource{},
		me: network.CurrentAccount{
			ID: "u1", Name: "me",
			Profile: &network.CurrentAccountProfile{Level: 12, Experience: 2500, LevelingProgress: 0.4},
		},
		credits: 160.5,
		expRecords: []network.ExperienceRecord{{
			ID: "e1", Reason: "Posted a post", Delta: 50, BonusMultiplier: 1.5,
			CreatedAt: testNow.Add(-5 * time.Minute),
		}},
		creditRecords: []network.SocialCreditRecord{{
			ID: "c1", Reason: "Helpful reply", Delta: 2.5,
			CreatedAt: testNow.Add(-15 * time.Minute),
		}},
	}
	app, tt := newTestApp(src, 1280, 900)
	tt.Frame()
	app.session.me.Set(&src.me)
	app.openLeveling()

	pumpUntil(t, tt, "leveling tab", func() bool {
		return tt.HasText("12") && tt.HasText("/ 120") &&
			tt.HasText("2.5K EXP") && tt.HasText("40.0%") &&
			tt.HasText("Posted a post") && tt.HasText("+50") && tt.HasText("×1.5")
	})
	settleMotion(tt)
	if !tt.HasText(locales.LevelingStage2()) {
		t.Fatalf("stage label missing; texts=%q", tt.Texts())
	}

	if err := tt.Click(locales.SocialCreditsTitle()); err != nil {
		t.Fatalf("open social credits tab: %v", err)
	}
	pumpUntil(t, tt, "social credits tab", func() bool {
		return tt.HasText("160.5") && tt.HasText("160.50 pts") &&
			tt.HasText(locales.SocialCreditsGood()) && tt.HasText("Helpful reply") && tt.HasText("+2.5")
	})
	if err := tt.Click(locales.SocialCreditsInfo()); err != nil {
		t.Fatalf("open credits info: %v", err)
	}
	pumpUntil(t, tt, "credits info dialog", func() bool { return tt.HasText(locales.SocialCreditsDescription()) })
}

func TestRelationshipsPageActions(t *testing.T) {
	me := network.Account{ID: "u1", Name: "me", Nick: "Me"}
	src := &relationshipStubSource{
		progressStubSource: &progressStubSource{fakeSource: &fakeSource{}, me: network.CurrentAccount{ID: "u1", Name: "me", Nick: "Me"}},
		relationships: []network.Relationship{
			{AccountID: "u1", Account: &me, RelatedID: "u2", Related: &network.Account{ID: "u2", Name: "bob", Nick: "Bob"}, Status: network.RelationshipFriends},
			{AccountID: "u1", Account: &me, RelatedID: "u3", Related: &network.Account{ID: "u3", Name: "carol", Nick: "Carol"}, Status: network.RelationshipCloseFriend, Alias: new("Bestie")},
			{AccountID: "u4", Account: &network.Account{ID: "u4", Name: "dave", Nick: "Dave"}, RelatedID: "u1", Related: &me, Status: network.RelationshipPending},
		},
		requests: []network.Relationship{
			{AccountID: "u4", Account: &network.Account{ID: "u4", Name: "dave", Nick: "Dave"}, RelatedID: "u1", Related: &me, Status: network.RelationshipPending},
			{AccountID: "u1", Account: &me, RelatedID: "u5", Related: &network.Account{ID: "u5", Name: "erin", Nick: "Erin"}, Status: network.RelationshipPending},
		},
		search: []network.Account{{ID: "u6", Name: "alice", Nick: "Alice"}},
	}
	app, tt := newTestApp(src, 1280, 900)
	tt.Frame()
	app.session.me.Set(&network.CurrentAccount{ID: "u1", Name: "me", Nick: "Me"})
	app.openRelationships()

	pumpUntil(t, tt, "relationships list", func() bool {
		return tt.HasText("Bob") && tt.HasText("Carol") && tt.HasText("Dave") &&
			tt.HasText(locales.AddFriend())
	})

	// Alias row subtitle.
	if !tt.HasText("Bestie (@carol)") {
		t.Fatalf("alias subtitle missing; texts=%q", tt.Texts())
	}

	// Accept the pending incoming request from Dave.
	if err := tt.Click(locales.AcceptRequest()); err != nil {
		t.Fatalf("accept request: %v", err)
	}
	pumpUntil(t, tt, "friend request accepted", func() bool {
		src.mu.Lock()
		defer src.mu.Unlock()
		return src.accepted == "u4"
	})

	// Friend requests dialog: cancel the outgoing request to Erin.
	if err := tt.Click(locales.FriendRequests()); err != nil {
		t.Fatalf("open friend requests: %v", err)
	}
	pumpUntil(t, tt, "friend requests dialog", func() bool { return tt.HasText("Erin") && tt.HasText(locales.CancelRequest()) })
	if err := tt.Click(locales.CancelRequest()); err != nil {
		t.Fatalf("cancel request: %v", err)
	}
	pumpUntil(t, tt, "request cancelled", func() bool {
		src.mu.Lock()
		defer src.mu.Unlock()
		return src.cancelled == "u5"
	})
	if err := tt.Click(locales.Close()); err != nil {
		t.Fatalf("close requests dialog: %v", err)
	}

	// Add friend dialog searches and sends a request.
	if err := tt.Click(locales.AddFriend()); err != nil {
		t.Fatalf("open add friend: %v", err)
	}
	pumpUntil(t, tt, "add friend dialog", func() bool { return tt.HasText(locales.SearchAccounts()) })
	if err := tt.Focus(locales.SearchAccounts()); err != nil {
		t.Fatalf("focus account search: %v", err)
	}
	tt.Type("ali")
	pumpUntil(t, tt, "account search results", func() bool { return tt.HasText("Alice") })
	if err := tt.Click("Alice"); err != nil {
		t.Fatalf("send friend request: %v", err)
	}
	pumpUntil(t, tt, "friend request sent", func() bool {
		src.mu.Lock()
		defer src.mu.Unlock()
		return src.sent == "u6"
	})

	// Block Bob permanently through the row menu.
	if err := tt.Click(locales.MoreActions()); err != nil {
		t.Fatalf("open relationship menu: %v", err)
	}
	if err := tt.ChooseMenuItem(locales.BlockUser()); err != nil {
		t.Fatalf("choose block: %v", err)
	}
	pumpUntil(t, tt, "block duration dialog", func() bool { return tt.HasText(locales.Permanent()) })
	if err := tt.Click(locales.Permanent()); err != nil {
		t.Fatalf("choose permanent block: %v", err)
	}
	pumpUntil(t, tt, "user blocked", func() bool {
		src.mu.Lock()
		defer src.mu.Unlock()
		return src.blocked == "u2" && src.blockExpires == "" && src.blockDegrade == nil
	})
}

type relationshipStubSource struct {
	*progressStubSource
	relationships []network.Relationship
	requests      []network.Relationship
	search        []network.Account

	accepted     string
	cancelled    string
	sent         string
	blocked      string
	blockExpires string
	blockDegrade *int
	aliasTarget  string
	aliasValue   *string
	unmuted      string
	closedTarget string
	deleted      string
}

func (s *relationshipStubSource) ListRelationships(ctx context.Context, offset, take int) ([]network.Relationship, int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]network.Relationship(nil), s.relationships...), len(s.relationships), nil
}
func (s *relationshipStubSource) ListRelationshipRequests(ctx context.Context) ([]network.Relationship, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]network.Relationship(nil), s.requests...), nil
}
func (s *relationshipStubSource) SearchAccounts(ctx context.Context, query string, offset, take int) (network.AccountSearchPage, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return network.AccountSearchPage{Accounts: append([]network.Account(nil), s.search...), Total: len(s.search)}, nil
}
func (s *relationshipStubSource) UpdateRelationship(ctx context.Context, accountID string, status int) error {
	return nil
}
func (s *relationshipStubSource) DeleteRelationship(ctx context.Context, accountID string) error {
	s.mu.Lock()
	s.deleted = accountID
	s.mu.Unlock()
	return nil
}
func (s *relationshipStubSource) SendFriendRequest(ctx context.Context, accountID string) error {
	s.mu.Lock()
	s.sent = accountID
	s.mu.Unlock()
	return nil
}
func (s *relationshipStubSource) AcceptFriendRequest(ctx context.Context, accountID string) error {
	s.mu.Lock()
	s.accepted = accountID
	for i := range s.relationships {
		if s.relationships[i].AccountID == accountID {
			s.relationships[i].Status = network.RelationshipFriends
		}
	}
	s.mu.Unlock()
	return nil
}
func (s *relationshipStubSource) DeclineFriendRequest(ctx context.Context, accountID string) error {
	return nil
}
func (s *relationshipStubSource) CancelFriendRequest(ctx context.Context, accountID string) error {
	s.mu.Lock()
	s.cancelled = accountID
	s.mu.Unlock()
	return nil
}
func (s *relationshipStubSource) BlockAccount(ctx context.Context, accountID, expiresIn string, degradeTo *int) error {
	s.mu.Lock()
	s.blocked = accountID
	s.blockExpires = expiresIn
	if degradeTo != nil {
		v := *degradeTo
		s.blockDegrade = &v
	}
	s.mu.Unlock()
	return nil
}
func (s *relationshipStubSource) UnblockAccount(ctx context.Context, accountID string) error {
	return nil
}
func (s *relationshipStubSource) MuteAccount(ctx context.Context, accountID, expiresIn string) error {
	return nil
}
func (s *relationshipStubSource) UnmuteAccount(ctx context.Context, accountID string) error {
	s.mu.Lock()
	s.unmuted = accountID
	s.mu.Unlock()
	return nil
}
func (s *relationshipStubSource) AddCloseFriend(ctx context.Context, accountID string) error {
	return nil
}
func (s *relationshipStubSource) RemoveCloseFriend(ctx context.Context, accountID string) error {
	s.mu.Lock()
	s.closedTarget = accountID
	s.mu.Unlock()
	return nil
}
func (s *relationshipStubSource) UpdateRelationshipAlias(ctx context.Context, accountID string, alias *string) error {
	s.mu.Lock()
	s.aliasTarget = accountID
	s.aliasValue = alias
	s.mu.Unlock()
	return nil
}
