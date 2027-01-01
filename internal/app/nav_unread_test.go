package app

import (
	"context"
	"testing"

	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf/ui"
)

type unreadStubSource struct {
	*fakeSource
	me          network.CurrentAccount
	notifUnread int
	chatUnread  int
	summaries   map[string]network.ChatSummary
	hasChatAPI  bool
}

func (s *unreadStubSource) GetCurrentAccount(ctx context.Context) (network.CurrentAccount, error) {
	return s.me, nil
}
func (s *unreadStubSource) GetMyCredits(ctx context.Context) (float64, error) {
	return 0, nil
}
func (s *unreadStubSource) GetMyLeveling(ctx context.Context) (network.AccountLeveling, error) {
	return network.AccountLeveling{}, nil
}
func (s *unreadStubSource) GetMyBadges(ctx context.Context) ([]network.AccountBadge, error) {
	return nil, nil
}
func (s *unreadStubSource) GetNotificationUnreadCount(ctx context.Context) (int, error) {
	return s.notifUnread, nil
}
func (s *unreadStubSource) GetChatUnreadCount(ctx context.Context) (int, error) {
	return s.chatUnread, nil
}
func (s *unreadStubSource) GetChatSummary(ctx context.Context) (map[string]network.ChatSummary, error) {
	return s.summaries, nil
}

func TestNavRailAccountAndChatBadges(t *testing.T) {
	// Signed out: account uses AccountCircleIcon (no avatar, no unread badges).
	signedOutSrc := &unreadStubSource{
		fakeSource:  &fakeSource{},
		notifUnread: 5,
		chatUnread:  9,
	}
	a, tt := newTestApp(signedOutSrc, 1280, 900)
	tt.Frame()
	if item := a.accountNavItem(false); item.Custom != nil || item.Badge != 0 {
		t.Fatalf("signed-out account item: custom=%v badge=%d, want nil, 0", item.Custom != nil, item.Badge)
	}
	if tt.HasText("5") || tt.HasText("9") {
		t.Fatalf("signed-out rail should not render unread badges; texts=%q", tt.Texts())
	}

	// Signed in with token: fetches account + notification & chat unread counts.
	signedInSrc := &unreadStubSource{
		fakeSource: &fakeSource{},
		me: network.CurrentAccount{
			ID:   "u-1",
			Name: "alice",
			Nick: "Alice",
		},
		notifUnread: 4,
		chatUnread:  7,
	}
	a2 := NewApp(signedInSrc, network.DefaultServer)
	a2.applyToken("tok-123", "", false)
	tt2 := ui.NewTesterWith(a2.View, 1280, 900, ui.TesterOptions{Now: testNow})
	pumpUntil(t, tt2, "signed-in account and unread badges", func() bool {
		return a2.session.me.Peek() != nil &&
			a2.realtime.notifUnread.Peek() == 4 &&
			a2.realtime.chatUnread.Peek() == 7 &&
			tt2.HasText("4") &&
			tt2.HasText("7")
	})
	if item := a2.accountNavItem(false); item.Custom == nil || item.Badge != 4 {
		t.Fatalf("signed-in account item: custom=%v badge=%d, want non-nil, 4", item.Custom != nil, item.Badge)
	}

	// Sign out through the account hub resets both unread signals and restores icon.
	if err := tt2.Click(locales.NavAccount()); err != nil {
		t.Fatalf("open account hub: %v", err)
	}
	pumpUntil(t, tt2, "sign out button", func() bool {
		return tt2.HasText(locales.SignOut())
	})
	tt2.Scroll(ui.Point{X: 640, Y: 450}, 0, 800)
	tt2.Frame()
	if err := tt2.Click(locales.SignOut()); err != nil {
		t.Fatalf("click sign out: %v", err)
	}
	pumpUntil(t, tt2, "signed out state", func() bool {
		return a2.session.me.Peek() == nil && a2.realtime.notifUnread.Peek() == 0 && a2.realtime.chatUnread.Peek() == 0
	})
	if item := a2.accountNavItem(false); item.Custom != nil || item.Badge != 0 {
		t.Fatalf("after signOut account item: custom=%v badge=%d, want nil, 0", item.Custom != nil, item.Badge)
	}
	if _, ok := tt2.AccessNamed(locales.NavAccount()); !ok {
		t.Fatalf("expected account nav item to remain present")
	}
}

func TestRailAvatarCenteredInRail(t *testing.T) {
	src := narrowSource(2)
	app, tt := newTestApp(src, 1280, 900)
	defer tt.Close()
	app.session.me.Set(&network.CurrentAccount{ID: "u1", Name: "alice", Nick: "Alice"})
	pumpUntil(t, tt, "account avatar in rail", func() bool {
		_, ok := tt.Find("Alice")
		return ok
	})
	avatar, _ := tt.Find("Alice")
	item, ok := tt.Find(locales.NavAccount())
	if !ok {
		t.Fatalf("rail account item missing: %q", tt.Texts())
	}
	if d := avatar.Center().X - item.Center().X; d < -0.5 || d > 0.5 {
		t.Fatalf("rail avatar center x = %.1f, rail item center x = %.1f (offset %.1f), want centered",
			avatar.Center().X, item.Center().X, d)
	}
	if d := avatar.Center().Y - item.Center().Y; d < -0.5 || d > 0.5 {
		t.Fatalf("rail avatar center y = %.1f, rail item center y = %.1f (offset %.1f), want centered",
			avatar.Center().Y, item.Center().Y, d)
	}
}

func TestChatUnreadRulesMatchSolian(t *testing.T) {
	if chatAffectsUnreadState(network.ChatMessage{Type: "placeholder"}) {
		t.Fatal("placeholder must not affect unread state")
	}
	if chatAffectsUnreadState(network.ChatMessage{Type: "messages.update"}) {
		t.Fatal("messages.update must not affect unread state")
	}
	if !chatAffectsUnreadState(network.ChatMessage{Type: "messages.sync.finalize"}) {
		t.Fatal("messages.sync.finalize must affect unread state")
	}
	if !chatAffectsUnreadState(network.ChatMessage{Type: "text"}) {
		t.Fatal("regular text message must affect unread state")
	}

	fin := network.ChatMessage{
		ID:   "shadow-1",
		Type: "messages.sync.finalize",
		Meta: map[string]any{"message_id": "real-1"},
	}
	if got := chatArrivalMessageID(fin); got != "real-1" {
		t.Fatalf("chatArrivalMessageID(finalize) = %q, want real-1", got)
	}

	me := &network.ChatMember{ID: "m-me", AccountID: "u-me", Notify: 0}
	peerMsg := network.ChatMessage{
		ID:       "msg-1",
		Type:     "text",
		SenderID: "m-peer",
		Sender:   &network.ChatMember{ID: "m-peer", AccountID: "u-peer"},
	}
	// notify = 0 counts all peer messages.
	if c, u := chatUnreadEffect(peerMsg, "u-me", me); !c || !u {
		t.Fatalf("notify=0: got count=%v unread=%v, want true, true", c, u)
	}
	// Own message never counts or marks unread.
	ownMsg := network.ChatMessage{ID: "msg-own", Type: "text", SenderID: "m-me"}
	if c, u := chatUnreadEffect(ownMsg, "u-me", me); c || u {
		t.Fatalf("own message: got count=%v unread=%v, want false, false", c, u)
	}
	// Unknown member row marks unread without bumping count when account is known.
	if c, u := chatUnreadEffect(peerMsg, "u-me", nil); c || !u {
		t.Fatalf("unknown member: got count=%v unread=%v, want false, true", c, u)
	}
	// Mentions-only room counts only mentions.
	mentionsOnly := &network.ChatMember{ID: "m-me", AccountID: "u-me", Notify: 1}
	if c, u := chatUnreadEffect(peerMsg, "u-me", mentionsOnly); c || !u {
		t.Fatalf("notify=1 no mention: got count=%v unread=%v, want false, true", c, u)
	}
	mentionMsg := peerMsg
	mentionMsg.MembersMentioned = []string{"u-me"}
	if c, u := chatUnreadEffect(mentionMsg, "u-me", mentionsOnly); !c || !u {
		t.Fatalf("notify=1 with mention: got count=%v unread=%v, want true, true", c, u)
	}
	// Muted room marks unread without counting.
	muted := &network.ChatMember{ID: "m-me", AccountID: "u-me", Notify: 2}
	if c, u := chatUnreadEffect(peerMsg, "u-me", muted); c || !u {
		t.Fatalf("notify=2 muted: got count=%v unread=%v, want false, true", c, u)
	}

	// boundedIDSet dedupes and evicts oldest entries.
	seen := newBoundedIDSet(2)
	if !seen.add("a") || !seen.add("b") || seen.add("a") {
		t.Fatal("boundedIDSet failed basic dedupe")
	}
	if !seen.add("c") || !seen.add("a") {
		t.Fatal("boundedIDSet failed oldest eviction")
	}
}
