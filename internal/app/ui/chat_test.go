package ui

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf/ui"
)

type richChatStub struct {
	mu                 sync.Mutex
	rooms              []network.ChatRoom
	groups             []network.ChatGroup
	sums               map[string]network.ChatSummary
	messages           map[string][]network.ChatMessage
	online             map[string]network.ChatOnlineStatus
	identity           map[string]network.ChatMember
	failSend           bool
	marked             bool
	reacted            []string
	reactedAttitudes   []int
	reactionListCalls  int
	lastReactionSymbol string
	messagePageCalls   int
	lastMessageOffset  int
	sent               []network.SendChatMessageRequest
	chatReactions      map[string][]network.ChatReaction
	friendsOverview    []network.FriendOverviewItem
	sendGate           chan struct{}
}

func (s *richChatStub) ListFriendsOverview(ctx context.Context, includeOffline bool) ([]network.FriendOverviewItem, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.friendsOverview, nil
}

func (s *richChatStub) ListPosts(ctx context.Context, q network.Query) (network.Page, error) {
	return network.Page{}, nil
}

func (s *richChatStub) ListTimeline(ctx context.Context, q network.TimelineQuery) (network.TimelinePage, error) {
	return network.TimelinePage{}, nil
}

func (s *richChatStub) GetCurrentAccount(ctx context.Context) (network.CurrentAccount, error) {
	return network.CurrentAccount{ID: "u-me", Name: "me", Nick: "Sheep"}, nil
}
func (s *richChatStub) GetMyCredits(ctx context.Context) (float64, error) { return 0, nil }
func (s *richChatStub) GetMyBadges(ctx context.Context) ([]network.AccountBadge, error) {
	return nil, nil
}
func (s *richChatStub) GetMyLeveling(ctx context.Context) (network.AccountLeveling, error) {
	return network.AccountLeveling{}, nil
}

func (s *richChatStub) ListChatRooms(ctx context.Context) ([]network.ChatRoom, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.rooms, nil
}

func (s *richChatStub) ListChatRoomsWithGroups(ctx context.Context) (network.ChatRoomList, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return network.ChatRoomList{Rooms: s.rooms, Groups: s.groups}, nil
}

func (s *richChatStub) GetChatSummary(ctx context.Context) (map[string]network.ChatSummary, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return cloneMap(s.sums), nil
}

func (s *richChatStub) MarkAllChatsRead(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.marked = true
	return nil
}

func (s *richChatStub) GetChatOnlineStatus(ctx context.Context, roomID string) (network.ChatOnlineStatus, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.online[roomID], nil
}

func (s *richChatStub) GetChatRoomIdentity(ctx context.Context, roomID string) (network.ChatMember, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.identity[roomID], nil
}

func (s *richChatStub) ListChatMessages(ctx context.Context, roomID string, offset, take int) ([]network.ChatMessage, error) {
	p, err := s.ListChatMessagesPage(ctx, roomID, offset, take)
	return p.Messages, err
}

func (s *richChatStub) ListChatMessagesPage(ctx context.Context, roomID string, offset, take int) (network.ChatMessagePage, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.messagePageCalls++
	s.lastMessageOffset = offset
	all := s.messages[roomID]
	if offset >= len(all) {
		return network.ChatMessagePage{Total: len(all)}, nil
	}
	end := min(offset+take, len(all))
	return network.ChatMessagePage{Messages: all[offset:end], Total: len(all)}, nil
}

func (s *richChatStub) SendChatMessage(ctx context.Context, roomID, content string) (network.ChatMessage, error) {
	return s.SendChatMessageWithOptions(ctx, roomID, network.SendChatMessageRequest{Content: content})
}

func (s *richChatStub) SendChatMessageWithOptions(ctx context.Context, roomID string, req network.SendChatMessageRequest) (network.ChatMessage, error) {
	if gate := s.sendGate; gate != nil {
		select {
		case <-gate:
		case <-ctx.Done():
			return network.ChatMessage{}, ctx.Err()
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.failSend {
		return network.ChatMessage{}, errors.New("network timeout")
	}
	s.sent = append(s.sent, req)
	msg := network.ChatMessage{
		ID:               "m-sent-" + req.ClientMessageID,
		ChatRoomID:       roomID,
		Type:             "text",
		Content:          req.Content,
		ClientMessageID:  req.ClientMessageID,
		RepliedMessageID: req.RepliedMessageID,
		SenderID:         "mem-me",
		Sender:           &network.ChatMember{ID: "mem-me", AccountID: "u-me", Account: &network.Account{ID: "u-me", Name: "me", Nick: "Sheep"}},
		CreatedAt:        time.Date(2026, 12, 31, 14, 30, 0, 0, time.UTC),
	}
	s.messages[roomID] = append([]network.ChatMessage{msg}, s.messages[roomID]...)
	return msg, nil
}

func (s *richChatStub) UpdateChatMessage(ctx context.Context, roomID, messageID, content string) (network.ChatMessage, error) {
	return network.ChatMessage{ID: messageID, ChatRoomID: roomID, Content: content}, nil
}

func (s *richChatStub) DeleteChatMessage(ctx context.Context, roomID, messageID string) error {
	return nil
}

func (s *richChatStub) ToggleChatReaction(ctx context.Context, roomID, messageID, symbol string, attitude int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reacted = append(s.reacted, messageID+":"+symbol)
	s.reactedAttitudes = append(s.reactedAttitudes, attitude)
	return nil
}

func (s *richChatStub) ListChatReactions(ctx context.Context, roomID, messageID, symbol string, offset, take int) (network.ChatReactionPage, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reactionListCalls++
	s.lastReactionSymbol = symbol
	if s.chatReactions == nil {
		return network.ChatReactionPage{}, nil
	}
	list := s.chatReactions[messageID]
	out := make([]network.ChatReaction, 0, len(list))
	for _, r := range list {
		if symbol == "" || r.Symbol == symbol {
			out = append(out, r)
		}
	}
	total := len(out)
	if offset >= len(out) {
		return network.ChatReactionPage{Total: total}, nil
	}
	end := min(offset+take, len(out))
	return network.ChatReactionPage{Reactions: out[offset:end], Total: total}, nil
}

func sampleRichChatStub() *richChatStub {
	t0 := time.Date(2026, 12, 31, 14, 0, 0, 0, time.UTC)
	alice := &network.ChatMember{
		ID:        "mem-alice",
		AccountID: "u-alice",
		Account:   &network.Account{ID: "u-alice", Name: "alice", Nick: "Alice"},
	}
	me := &network.ChatMember{
		ID:        "mem-me",
		AccountID: "u-me",
		Account:   &network.Account{ID: "u-me", Name: "me", Nick: "Sheep"},
	}
	realmID := "realm-solar"
	replyToID := "m1"
	return &richChatStub{
		rooms: []network.ChatRoom{
			{
				ID:   "r-dm",
				Type: network.ChatRoomTypeDirect,
				Members: []network.ChatMember{
					*me,
					*alice,
				},
				UpdatedAt: t0.Add(10 * time.Minute),
			},
			{
				ID:          "r-dev",
				Name:        "Solar Dev",
				Slug:        "solar-dev",
				Description: "Core engineering discussion",
				Type:        network.ChatRoomTypeGroup,
				IsPublic:    true,
				RealmID:     &realmID,
				Realm:       &network.Realm{ID: realmID, Slug: "solar", Name: "Solar Network"},
				UpdatedAt:   t0.Add(5 * time.Minute),
			},
		},
		groups: []network.ChatGroup{
			{ID: "g-fav", Name: "Pinned Work", Order: 0, RoomIDs: []string{"r-dev"}},
		},
		sums: map[string]network.ChatSummary{
			"r-dm": {
				UnreadCount: 2,
				HasUnread:   true,
				LastMessage: &network.ChatMessage{
					ID:        "m3",
					Content:   "See you in the release channel!",
					Sender:    alice,
					CreatedAt: t0.Add(10 * time.Minute),
				},
			},
			"r-dev": {
				UnreadCount: 0,
				LastMessage: &network.ChatMessage{
					ID:        "d1",
					Content:   "Chat port is ready for review.",
					Sender:    alice,
					CreatedAt: t0.Add(5 * time.Minute),
				},
			},
		},
		messages: map[string][]network.ChatMessage{
			"r-dm": {
				// Server returns newest-first; store must sort chronologically.
				{
					ID:               "m3",
					ChatRoomID:       "r-dm",
					RoomSequence:     3,
					Content:          "See you in the release channel!",
					SenderID:         "mem-alice",
					Sender:           alice,
					RepliedMessageID: &replyToID,
					ReactionsCount:   map[string]int{"heart": 2},
					ReactionsMade:    map[string]bool{"heart": true},
					CreatedAt:        t0.Add(10 * time.Minute),
				},
				{
					ID:           "m2",
					ChatRoomID:   "r-dm",
					RoomSequence: 2,
					Content:      "Working on the 1:1 Solian chat port now.",
					SenderID:     "mem-me",
					Sender:       me,
					CreatedAt:    t0.Add(2 * time.Minute),
				},
				{
					ID:           "m1",
					ChatRoomID:   "r-dm",
					RoomSequence: 1,
					Content:      "Hey! How is SolianNext coming along?",
					SenderID:     "mem-alice",
					Sender:       alice,
					CreatedAt:    t0,
				},
			},
			"r-dev": {
				{
					ID:           "d1",
					ChatRoomID:   "r-dev",
					RoomSequence: 1,
					Content:      "Chat port is ready for review.",
					SenderID:     "mem-alice",
					Sender:       alice,
					CreatedAt:    t0.Add(5 * time.Minute),
				},
			},
		},
		online: map[string]network.ChatOnlineStatus{
			"r-dm":  {OnlineCount: 2, DirectMessageStatus: &network.AccountStatus{IsOnline: true, Label: "Coding"}},
			"r-dev": {OnlineCount: 4, OnlineAccounts: []network.Account{{ID: "u-alice", Name: "alice", Nick: "Alice"}}},
		},
		identity: map[string]network.ChatMember{
			"r-dm":  *me,
			"r-dev": *me,
		},
	}
}

func TestChatRichUIAndInteractions(t *testing.T) {
	now := time.Date(2026, 12, 31, 14, 20, 0, 0, time.UTC)
	stub := sampleRichChatStub()
	a := NewApp(stub, "https://api.solian.app")
	a.session.Token = "test-tok"
	a.openChat()

	tt := ui.NewTesterWith(a.View, 1200, 800, ui.TesterOptions{Now: now, Dark: true})
	defer tt.Close()

	// Wait for rooms, DM title resolution ("Alice") and overview room list
	// ("Solar Dev"). No room is selected on its own.
	pumpUntil(t, tt, "chat rooms", func() bool {
		return tt.HasText("Alice") &&
			tt.HasText("Solar Dev") &&
			tt.HasText("See you in the release channel!")
	})
	if tt.HasText("Hey! How is SolianNext coming along?") {
		t.Fatal("the chat page auto-selected a room")
	}
	// Realm and custom group icons live on the left rail with accessible labels.
	if _, ok := tt.Find("Solar Network"); !ok {
		t.Fatal("realm icon 'Solar Network' should appear on the workspace rail")
	}
	if _, ok := tt.Find("Pinned Work"); !ok {
		t.Fatal("custom group folder 'Pinned Work' should appear on the workspace rail")
	}

	// While the list syncs, the filter pill's outline laps as a spinner and
	// dissolves again once the sync lands.
	a.shell.activeChat.syncing.Set(true)
	tt.Frame()
	if _, ok := tt.Find(locales.ChatSyncing()); !ok {
		t.Fatal("syncing the chat list should show the header pill spinner")
	}
	if !tt.Animating() {
		t.Fatal("the header pill spinner should animate in")
	}
	a.shell.activeChat.syncing.Set(false)
	settleMotion(tt)
	if _, ok := tt.Find(locales.ChatSyncing()); ok {
		t.Fatal("the header pill spinner should clear once syncing stops")
	}
	if err := tt.Click("Alice"); err != nil {
		t.Fatalf("open Alice room: %v", err)
	}
	pumpUntil(t, tt, "DM messages", func() bool {
		return a.nav.Router.Path() == chatRoomPath("r-dm") &&
			tt.HasText("Hey! How is SolianNext coming along?")
	})

	// Switch to Solar Dev room (shell route updates in place).
	if err := tt.Click("Solar Dev"); err != nil {
		t.Fatalf("click Solar Dev: %v", err)
	}
	pumpUntil(t, tt, "Solar Dev messages", func() bool {
		return a.nav.Router.Path() == chatRoomPath("r-dev") &&
			tt.HasText("Chat port is ready for review.") &&
			tt.HasText(locales.ChatOnlineUsers("Alice", 4))
	})

	// Selecting the Realm icon on the left rail animates the indicator/icon
	// morph and scopes the channel list to that realm's Posts entry + rooms.
	settleMotion(tt)
	if err := tt.Click("Solar Network"); err != nil {
		t.Fatalf("select Solar Network realm: %v", err)
	}
	if !tt.Animating() {
		t.Fatal("switching workspace rail scope to a realm should animate")
	}
	pumpUntil(t, tt, "realm scoped list", func() bool {
		return tt.HasText("Solar Network") &&
			tt.HasText(locales.RealmPosts()) &&
			tt.HasText("Solar Dev") &&
			!tt.HasText("See you in the release channel!")
	})
	settleMotion(tt)

	// Clicking the Realm's Posts entry opens /spaces/realms/solar inside the
	// unified shell without unmounting the sidebar.
	if err := tt.Click(locales.RealmPosts()); err != nil {
		t.Fatalf("click Realm Posts entry: %v", err)
	}
	pumpUntil(t, tt, "realm posts route", func() bool {
		return a.nav.Router.Path() == realmPath("solar") && tt.HasText("Solar Dev")
	})

	// Selecting the custom group 2x2 folder tile animates and scopes to Pinned Work.
	settleMotion(tt)
	if err := tt.Click("Pinned Work"); err != nil {
		t.Fatalf("select Pinned Work group: %v", err)
	}
	if !tt.Animating() {
		t.Fatal("switching workspace rail scope to a custom group should animate")
	}
	pumpUntil(t, tt, "group scoped list", func() bool {
		return tt.HasText("Pinned Work") &&
			tt.HasText("Solar Dev") &&
			!tt.HasText("See you in the release channel!")
	})

	// Returning to the top DM & Overview icon brings back all messages and filters.
	a.shell.activeChat.activeScope.Set("")
	pumpUntil(t, tt, "overview scope restored", func() bool {
		return tt.HasText("Alice") && tt.HasText("See you in the release channel!")
	})

	// Filter dropdown: open and select Direct only -> Solar Dev hides, Alice stays.
	if err := tt.Click(locales.ChatTabAll()); err != nil {
		t.Fatalf("open filter menu: %v", err)
	}
	pumpUntil(t, tt, "filter menu open", func() bool {
		return tt.HasText(locales.ChatTabDirect()) && tt.HasText(locales.ChatTabGroup())
	})
	if err := tt.Click(locales.ChatTabDirect()); err != nil {
		t.Fatalf("select Direct filter: %v", err)
	}
	pumpUntil(t, tt, "filtered to Direct", func() bool {
		return tt.HasText("Alice") && !tt.HasText("Alice: Chat port is ready for review.")
	})

	// Re-open Alice's DM room so the composer is visible, then test the '+' drawer.
	if err := tt.Click("Alice"); err != nil {
		t.Fatalf("re-open Alice DM: %v", err)
	}
	pumpUntil(t, tt, "Alice DM reopened", func() bool {
		return a.nav.Router.Path() == chatRoomPath("r-dm") && tt.HasText("Hey! How is SolianNext coming along?")
	})
	settleMotion(tt)

	// Clicking '+' expands the composer drawer inside the floating pill:
	// Features / Attachments / Stickers tabs over a tile grid.
	if err := tt.Click(locales.MoreOptions()); err != nil {
		t.Fatalf("click composer '+': %v", err)
	}
	pumpUntil(t, tt, "composer drawer expanded", func() bool {
		return tt.HasText(locales.ChatComposerFeatures()) &&
			tt.HasText(locales.ChatComposerAttachments()) &&
			tt.HasText(locales.Stickers()) &&
			tt.HasText(locales.EmbedSurvey()) &&
			tt.HasText(locales.Fund()) &&
			tt.HasText(locales.Location()) &&
			tt.HasText(locales.CalendarEvent()) &&
			tt.HasText(locales.PulsarWorkStatuses())
	})
	settleMotion(tt)
	if err := tt.Click(locales.ChatComposerAttachments()); err != nil {
		t.Fatalf("open attachments tab: %v", err)
	}
	pumpUntil(t, tt, "attachments tab", func() bool {
		return tt.HasText(locales.ChatAttachImage()) && tt.HasText(locales.ChatAttachFile())
	})
	if err := tt.Click(locales.MoreOptions()); err != nil {
		t.Fatalf("collapse composer '+': %v", err)
	}
	pumpUntil(t, tt, "composer drawer collapsed", func() bool {
		return !tt.HasText(locales.EmbedSurvey())
	})
}

func TestChatMergeAndSortHelpers(t *testing.T) {
	t0 := time.Date(2026, 12, 31, 10, 0, 0, 0, time.UTC)
	existing := []chatEntry{
		{
			msg:   network.ChatMessage{ClientMessageID: "n1", Content: "optimistic", CreatedAt: t0.Add(3 * time.Minute)},
			state: chatStateSending,
		},
	}
	threadID := "t-root"
	incoming := []network.ChatMessage{
		{ID: "m2", Type: "text", RoomSequence: 2, ClientMessageID: "n1", Content: "optimistic", CreatedAt: t0.Add(3 * time.Minute)},
		{ID: "m1", Type: "text", RoomSequence: 1, Content: "first", CreatedAt: t0},
		{ID: "m-thread", Type: "text", RoomSequence: 3, ThreadID: &threadID, Content: "in-thread"},
		{ID: "m-sys", Type: "system.member.joined", RoomSequence: 4, Content: "joined"},
		{ID: "m-sync", Type: "messages.sync.links", RoomSequence: 5, Content: ""},
		{ID: "m-react", Type: "messages.reaction.added", RoomSequence: 6, Content: ""},
		{ID: "m-upd", Type: "messages.update", RoomSequence: 7, Content: "edit log"},
		{ID: "m-empty", Type: "text", RoomSequence: 8, Content: "   "},
	}
	merged := mergeChatEntries(existing, incoming)
	if len(merged) != 2 {
		t.Fatalf("len(merged) = %d, want 2 (deduped nonce + filtered thread/system/mutation/empty)", len(merged))
	}
	if merged[0].msg.ID != "m1" || merged[1].msg.ID != "m2" || merged[1].state != chatStateSent {
		t.Fatalf("unexpected merged order/state: %+v", merged)
	}
}

func TestChatNewMessageAnimationsAndOnlineFriendsStrip(t *testing.T) {
	now := time.Date(2026, 12, 31, 14, 20, 0, 0, time.UTC)
	stub := sampleRichChatStub()
	stub.friendsOverview = []network.FriendOverviewItem{
		{
			Account: network.Account{ID: "u-alice", Name: "alice", Nick: "Alice"},
			Status:  network.AccountStatus{IsOnline: true, Label: "Coding"},
		},
	}
	a := NewApp(stub, "https://api.solian.app")
	a.session.Token = "test-tok"
	a.openChat()

	tt := ui.NewTesterWith(a.View, 1200, 800, ui.TesterOptions{Now: now, Dark: true})
	defer tt.Close()

	// The main list shows direct messages only: realm chat rooms stay under
	// their realm tab, and an online friend gets no separate quick-access row
	// (Alice appears once, as a normal list row).
	pumpUntil(t, tt, "DM-only main list", func() bool {
		return tt.HasText("Alice")
	})
	count := 0
	for _, ai := range tt.AccessAll() {
		if ai.Name == "Alice" && ai.Role == ui.RoleButton {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("Alice rows in main list = %d, want 1 (no separate online-friends row)", count)
	}
	if tt.HasText("Solar Dev") {
		t.Fatal("realm chat room should not appear in the DM-only main list")
	}

	// Open Alice's DM and settle initial load (initial messages do not animate).
	if err := tt.Click("Alice"); err != nil {
		t.Fatalf("open Alice DM: %v", err)
	}
	pumpUntil(t, tt, "initial messages loaded", func() bool {
		return tt.HasText("See you in the release channel!")
	})
	settleMotion(tt)
	if tt.Animating() {
		t.Fatal("initial room load should be settled, not animating")
	}

	// Sending a new message triggers the composer-to-timeline morph animation.
	prevSeq := a.shell.activeChat.sendMorphSeq.Peek()
	a.shell.activeChat.draft.Set("Animated hello!")
	tt.Frame()
	a.shell.activeChat.submitComposer()
	tt.Frame()
	if !tt.HasText("Animated hello!") {
		t.Fatal("optimistic message should appear immediately")
	}
	if a.shell.activeChat.sendMorphSeq.Peek() != prevSeq+1 {
		t.Fatalf("sendMorphSeq = %d, want %d", a.shell.activeChat.sendMorphSeq.Peek(), prevSeq+1)
	}
	if !tt.Animating() {
		t.Fatal("newly sent message should animate in")
	}
	settleMotion(tt)

	// Consecutive user send advances the morph tag and animates independently.
	a.shell.activeChat.draft.Set("Follow-up connected bubble!")
	tt.Frame()
	a.shell.activeChat.submitComposer()
	tt.Frame()
	if !tt.HasText("Follow-up connected bubble!") {
		t.Fatal("second optimistic message should appear immediately")
	}
	if !tt.Animating() {
		t.Fatal("second consecutive sent message should morph in")
	}
	settleMotion(tt)

	// Incoming real-time WS message triggers the enter animation.
	a.shell.activeChat.applyRoomMessagesWithOptions("r-dm", []network.ChatMessage{
		{
			ID:           "m-ws-1",
			ChatRoomID:   "r-dm",
			RoomSequence: 99,
			Type:         "text",
			Content:      "Fresh WS arrival!",
			SenderID:     "mem-alice",
			Sender: &network.ChatMember{
				ID:        "mem-alice",
				AccountID: "u-alice",
				Account:   &network.Account{ID: "u-alice", Name: "alice", Nick: "Alice"},
			},
			CreatedAt: now.Add(time.Minute),
		},
	}, 0, false, true)
	tt.Frame()
	if !tt.HasText("Fresh WS arrival!") {
		t.Fatal("WS message should render")
	}
	if !tt.Animating() {
		t.Fatal("newly arriving WS message should animate in")
	}
	settleMotion(tt)

	// A large batch (>= 10 messages) skips entrance animations (matching Flutter).
	batch := make([]network.ChatMessage, 12)
	for i := range batch {
		batch[i] = network.ChatMessage{
			ID:           "m-batch-" + string(rune('a'+i)),
			ChatRoomID:   "r-dm",
			RoomSequence: int64(200 + i),
			Type:         "text",
			Content:      "Batch message",
			SenderID:     "mem-alice",
			CreatedAt:    now.Add(time.Duration(i+2) * time.Minute),
		}
	}
	a.shell.activeChat.applyRoomMessagesWithOptions("r-dm", batch, 0, false, true)
	tt.Frame()
	if _, ok := a.shell.activeChat.messageEnterStagger("r-dm", "m:m-batch-a"); ok {
		t.Fatal("batch >= 10 messages should skip enter animation")
	}
}

func TestChatFabOpensCreateSheet(t *testing.T) {
	now := time.Date(2026, 12, 31, 14, 20, 0, 0, time.UTC)
	a := NewApp(sampleRichChatStub(), "https://api.solian.app")
	a.session.Token = "test-token"
	a.openChat()

	tt := ui.NewTesterWith(a.View, 1200, 800, ui.TesterOptions{Now: now})
	defer tt.Close()

	pumpUntil(t, tt, "chat rooms", func() bool { return tt.HasText("Alice") })
	if tt.HasText(locales.CreateDirectMessage()) {
		t.Fatal("create sheet should start closed")
	}
	if err := tt.Click(locales.CreateChatRoom()); err != nil {
		t.Fatalf("click create FAB: %v", err)
	}
	pumpUntil(t, tt, "create sheet", func() bool {
		return tt.HasText(locales.CreateDirectMessage()) &&
			tt.HasText(locales.Invites()) &&
			tt.HasText(locales.ChatGroups())
	})
	if !tt.Animating() {
		t.Error("create sheet should enter with motion")
	}
	settleMotion(tt)

	// Escape dismisses the sheet without changing the page.
	tt.Key(0, ui.KeyEscape)
	pumpUntil(t, tt, "sheet dismissed", func() bool { return !tt.HasText(locales.CreateDirectMessage()) })

	// Choosing Send new DM closes the sheet and opens the DM picker.
	if err := tt.Click(locales.CreateChatRoom()); err != nil {
		t.Fatalf("reopen create sheet: %v", err)
	}
	pumpUntil(t, tt, "create sheet reopened", func() bool { return tt.HasText(locales.CreateDirectMessage()) })
	if err := tt.Click(locales.CreateDirectMessage()); err != nil {
		t.Fatalf("choose direct message: %v", err)
	}
	pumpUntil(t, tt, "direct message picker", func() bool { return tt.HasText(locales.SearchAccounts()) })
	settleMotion(tt)
	if tt.HasText(locales.Invites()) {
		t.Fatal("create sheet stayed open after choosing an action")
	}
	if err := tt.Click(locales.Close()); err != nil {
		t.Fatalf("close direct message picker: %v", err)
	}
	pumpUntil(t, tt, "direct message picker closed", func() bool { return !tt.HasText(locales.SearchAccounts()) })

	// Choosing Chat Groups opens the groups manager page inside the chat shell.
	if err := tt.Click(locales.CreateChatRoom()); err != nil {
		t.Fatalf("reopen create sheet: %v", err)
	}
	pumpUntil(t, tt, "create sheet reopened", func() bool { return tt.HasText(locales.ChatGroups()) })
	if err := tt.Click(locales.ChatGroups()); err != nil {
		t.Fatalf("choose chat groups: %v", err)
	}
	pumpUntil(t, tt, "chat groups page", func() bool { return a.nav.Router.Path() == pathChatGroups })
}

func TestChatShellRouteAndNarrowNavigation(t *testing.T) {
	now := time.Date(2026, 12, 31, 14, 20, 0, 0, time.UTC)

	// 1. Wide desktop shell keeps the sidebar and chatStore mounted across
	//    nested room and subpage navigations.
	a := NewApp(sampleRichChatStub(), "https://api.solian.app")
	a.session.Token = "test-tok"
	a.openChat()

	tt := ui.NewTesterWith(a.View, 1200, 800, ui.TesterOptions{Now: now, Dark: true})
	defer tt.Close()

	pumpUntil(t, tt, "rooms loaded", func() bool { return tt.HasText("Alice") && a.shell.activeChat != nil })
	initialStore := a.shell.activeChat

	if err := tt.Click("Alice"); err != nil {
		t.Fatalf("open Alice: %v", err)
	}
	pumpUntil(t, tt, "room route active", func() bool {
		return a.nav.Router.Path() == chatRoomPath("r-dm") && tt.HasText("Hey! How is SolianNext coming along?")
	})
	if a.shell.activeChat != initialStore {
		t.Fatal("navigating to a room unmounted the chat shell store")
	}

	// Pushing /chat/groups keeps the sidebar mounted on wide windows.
	a.openChatGroups()
	pumpUntil(t, tt, "groups inside shell", func() bool {
		return a.nav.Router.Path() == pathChatGroups && tt.HasText("Alice")
	})
	if a.shell.activeChat != initialStore {
		t.Fatal("navigating to /chat/groups unmounted the chat shell store")
	}
	if !a.navActive("chat") {
		t.Fatal("nav rail should keep Messages active on nested /chat/... routes")
	}

	// Back returns to the room without remounting the shell.
	a.popRoute()
	pumpUntil(t, tt, "back to room", func() bool {
		return a.nav.Router.Path() == chatRoomPath("r-dm") && tt.HasText("Hey! How is SolianNext coming along?")
	})
	if a.shell.activeChat != initialStore {
		t.Fatal("popping back to room remounted the chat shell store")
	}

	// 2. Narrow layout: /chat shows the sidebar; tapping a room pushes
	//    /chat/rooms/{id} full-screen; Back returns to /chat.
	narrowApp := NewApp(sampleRichChatStub(), "https://api.solian.app")
	narrowApp.session.Token = "test-tok"
	narrowApp.replaceRoute(pathChat)

	nt := ui.NewTesterWith(narrowApp.View, 390, 844, ui.TesterOptions{Now: now, Dark: true})
	defer nt.Close()

	pumpUntil(t, nt, "narrow chat list", func() bool { return nt.HasText("Alice") })
	if err := nt.Click("Alice"); err != nil {
		t.Fatalf("open Alice on narrow: %v", err)
	}
	pumpUntil(t, nt, "narrow room open", func() bool {
		return narrowApp.nav.Router.Path() == chatRoomPath("r-dm") &&
			nt.HasText("Hey! How is SolianNext coming along?")
	})
	if err := nt.Click(locales.Back()); err != nil {
		t.Fatalf("back from narrow room: %v", err)
	}
	pumpUntil(t, nt, "back to narrow list", func() bool {
		return narrowApp.nav.Router.Path() == pathChat && nt.HasText("See you in the release channel!")
	})
}

func TestChatRouteAndRailHelpers(t *testing.T) {
	cases := []struct {
		loc  string
		want string
	}{
		{"/spaces", ""},
		{"/spaces?room=r-legacy", "r-legacy"},
		{"/spaces/rooms/r-dm", "r-dm"},
		{"/spaces/rooms/r-dm/pins", "r-dm"},
		{"/spaces/rooms/r-dm/threads/m1", "r-dm"},
		{"/spaces/rooms/new", ""},
		{"/spaces/groups", ""},
		{"/spaces/invites", ""},
		{"/spaces/discover", ""},
		{"/spaces/realms/solar", ""},
		{"/chat", ""},
		{"/chat?room=r-legacy", "r-legacy"},
		{"/chat/rooms/r-dm", "r-dm"},
	}
	for _, tc := range cases {
		if got := chatRouteRoomID(tc.loc); got != tc.want {
			t.Errorf("chatRouteRoomID(%q) = %q, want %q", tc.loc, got, tc.want)
		}
	}
	realmCases := []struct {
		loc  string
		want string
	}{
		{"/spaces/realms/solar", "solar"},
		{"/spaces/realms/solar/manage", "solar"},
		{"/realms/solar", "solar"},
		{"/spaces/discover", ""},
		{"/spaces/rooms/r-dm", ""},
	}
	for _, tc := range realmCases {
		if got := chatRouteRealmSlug(tc.loc); got != tc.want {
			t.Errorf("chatRouteRealmSlug(%q) = %q, want %q", tc.loc, got, tc.want)
		}
	}

	// Unread dot (HasUnread) vs important badge (UnreadCount).
	realmID := "realm-1"
	rooms := []network.ChatRoom{
		{ID: "r-muted", RealmID: &realmID, Realm: &network.Realm{ID: realmID, Name: "Solar"}},
		{ID: "r-ping", RealmID: &realmID, Realm: &network.Realm{ID: realmID, Name: "Solar"}},
		{ID: "r-dm", Type: network.ChatRoomTypeDirect},
	}
	sums := map[string]network.ChatSummary{
		"r-muted": {HasUnread: true, UnreadCount: 0},
		"r-ping":  {HasUnread: true, UnreadCount: 3},
		"r-dm":    {HasUnread: false, UnreadCount: 0},
	}
	imp, dot := chatRoomUnreadInfo(rooms[0], sums)
	if imp != 0 || !dot {
		t.Fatalf("muted room unread = (%d, %v), want (0, true)", imp, dot)
	}
	realmImp, realmDot := chatRoomsUnreadStats(rooms[:2], sums)
	if realmImp != 3 || !realmDot {
		t.Fatalf("realm unread stats = (%d, %v), want (3, true)", realmImp, realmDot)
	}

	// A room belonging to both a realm and a custom group appears in both rail scopes.
	groups := []network.ChatGroup{{ID: "g1", Name: "Ops", RoomIDs: []string{"r-ping"}}}
	realms := chatRealmRailSections(rooms, sums)
	if len(realms) != 1 || len(realms[0].rooms) != 2 {
		t.Fatalf("chatRealmRailSections = %+v, want 1 realm with 2 rooms", realms)
	}
	cgroups := chatCustomGroupRailSections(rooms, groups, sums)
	if len(cgroups) != 1 || len(cgroups[0].rooms) != 1 || cgroups[0].rooms[0].ID != "r-ping" {
		t.Fatalf("chatCustomGroupRailSections = %+v, want 1 group with r-ping", cgroups)
	}
}

func TestChatRoomInfoSidePanelTabsAndNarrowDrawer(t *testing.T) {
	now := time.Date(2026, 12, 31, 14, 20, 0, 0, time.UTC)

	// 1. Wide desktop: opens docked right sidebar with Overview + Members tabs.
	a := NewApp(sampleRichChatStub(), "https://api.solian.app")
	a.session.Token = "test-tok"
	a.replaceRoute(chatRoomPath("r-dev"))

	tt := ui.NewTesterWith(a.View, 1280, 800, ui.TesterOptions{Now: now, Dark: true})
	defer tt.Close()

	pumpUntil(t, tt, "Solar Dev loaded", func() bool {
		return tt.HasText("Chat port is ready for review.")
	})
	settleMotion(tt)

	if err := tt.Click(locales.ChatRoomInfo()); err != nil {
		t.Fatalf("open room info sidebar: %v", err)
	}
	if !tt.Animating() {
		t.Fatal("opening docked room info sidebar should animate")
	}
	pumpUntil(t, tt, "overview tab visible", func() bool {
		return tt.HasText(locales.ChatRoomDetails()) && tt.HasText(locales.ChatMembers())
	})
	settleMotion(tt)
	if tt.HasText(locales.ReadReceiptsPublic()) {
		t.Fatal("room info sidebar should not display read receipts status")
	}

	// Switch to Members tab -> online accounts appear.
	if err := tt.Click(locales.ChatMembers()); err != nil {
		t.Fatalf("switch to Members tab: %v", err)
	}
	pumpUntil(t, tt, "members tab content", func() bool {
		return tt.HasText("@alice")
	})

	// 2. Narrow mobile: opens as a modal right drawer dismissed by Escape.
	narrowApp := NewApp(sampleRichChatStub(), "https://api.solian.app")
	narrowApp.session.Token = "test-tok"
	narrowApp.replaceRoute(chatRoomPath("r-dev"))

	nt := ui.NewTesterWith(narrowApp.View, 420, 844, ui.TesterOptions{Now: now, Dark: true})
	defer nt.Close()

	pumpUntil(t, nt, "narrow room loaded", func() bool {
		return nt.HasText("Chat port is ready for review.")
	})
	settleMotion(nt)

	if err := nt.Click(locales.ChatRoomInfo()); err != nil {
		t.Fatalf("open narrow room info drawer: %v", err)
	}
	pumpUntil(t, nt, "narrow drawer open", func() bool {
		return nt.HasText(locales.ChatRoomDetails())
	})
	settleMotion(nt)

	nt.Key(0, ui.KeyEscape)
	pumpUntil(t, nt, "narrow drawer dismissed", func() bool {
		return !narrowApp.shell.activeChat.infoOpen.Peek()
	})
}

func TestChatMessageEnterAnimationAndOutsideSendingIndicator(t *testing.T) {
	now := time.Date(2026, 12, 31, 14, 20, 0, 0, time.UTC)
	stub := sampleRichChatStub()
	gate := make(chan struct{})
	stub.sendGate = gate

	a := NewApp(stub, "https://api.solian.app")
	a.session.Token = "test-tok"
	a.replaceRoute(chatRoomPath("r-dm"))

	tt := ui.NewTesterWith(a.View, 1200, 800, ui.TesterOptions{Now: now, Dark: true})
	defer tt.Close()

	pumpUntil(t, tt, "DM messages loaded", func() bool {
		return tt.HasText("See you in the release channel!")
	})
	settleMotion(tt)
	if tt.Animating() {
		t.Fatal("initial room load should be settled")
	}

	// 1. Incoming message starting a NEW sender group animates into the list
	// (no scrollToBottom call here, so Animating() proves the group itself enters).
	a.shell.activeChat.applyRoomMessagesWithOptions("r-dm", []network.ChatMessage{
		{
			ID:           "m-new-group",
			ChatRoomID:   "r-dm",
			RoomSequence: 50,
			Type:         "text",
			Content:      "New sender group arrival",
			SenderID:     "mem-me",
			Sender: &network.ChatMember{
				ID:        "mem-me",
				AccountID: "u-me",
				Account:   &network.Account{ID: "u-me", Name: "me", Nick: "Sheep"},
			},
			CreatedAt: now.Add(time.Minute),
		},
	}, 0, false, true)
	tt.Frame()
	if !tt.HasText("New sender group arrival") {
		t.Fatal("new group message should appear")
	}
	if !tt.Animating() {
		t.Fatal("new sender group message should animate on enter")
	}
	settleMotion(tt)

	// 2. Follow-up message in the SAME sender group also animates on enter.
	a.shell.activeChat.applyRoomMessagesWithOptions("r-dm", []network.ChatMessage{
		{
			ID:           "m-same-group",
			ChatRoomID:   "r-dm",
			RoomSequence: 51,
			Type:         "text",
			Content:      "Follow-up in same group",
			SenderID:     "mem-me",
			Sender: &network.ChatMember{
				ID:        "mem-me",
				AccountID: "u-me",
				Account:   &network.Account{ID: "u-me", Name: "me", Nick: "Sheep"},
			},
			CreatedAt: now.Add(2 * time.Minute),
		},
	}, 0, false, true)
	tt.Frame()
	if !tt.HasText("Follow-up in same group") {
		t.Fatal("follow-up message should appear")
	}
	if !tt.Animating() {
		t.Fatal("follow-up bubble in same sender group should animate on enter")
	}
	settleMotion(tt)

	// 3. Sending a message initially keeps the bubble semi-transparent with no
	// circular spinner; the spinner appears outside to the right only after
	// chatSendingSpinnerDelay (or immediately on HTTP fallback).
	prevDelay := chatSendingSpinnerDelay
	chatSendingSpinnerDelay = 40 * time.Millisecond
	defer func() { chatSendingSpinnerDelay = prevDelay }()

	a.shell.activeChat.draft.Set("Pending bubble text")
	a.shell.activeChat.submitComposer()
	tt.Frame()
	if !tt.HasText("Pending bubble text") {
		t.Fatal("optimistic message should appear immediately")
	}
	if _, found := tt.Find(locales.ChatSending()); found {
		t.Fatal("circular sending indicator should stay hidden immediately after sending")
	}
	// Wait for the slow-send delay timer to reveal the outside circular spinner.
	pumpUntil(t, tt, "delayed sending indicator shown", func() bool {
		_, found := tt.Find(locales.ChatSending())
		return found
	})
	// Advance past the enter collapse so both bubble and indicator have final boxes.
	tt.Advance(400 * time.Millisecond)
	textRect, ok := tt.Find("Pending bubble text")
	if !ok {
		t.Fatal("pending bubble text not found")
	}
	ringRect, ok := tt.Find(locales.ChatSending())
	if !ok {
		t.Fatal("outside circular sending indicator not found")
	}
	if ringRect.W > 16 || ringRect.H > 16 || ringRect.W != ringRect.H {
		t.Fatalf("sending indicator bounds = %.1fx%.1f, want small circular ring", ringRect.W, ringRect.H)
	}
	if ringRect.X < textRect.X+textRect.W {
		t.Fatalf("sending indicator (x=%.1f) should sit outside to the right of bubble text (right=%.1f)", ringRect.X, textRect.X+textRect.W)
	}

	// Release the in-flight send; once sent, the circular indicator disappears.
	close(gate)
	pumpUntil(t, tt, "sending indicator cleared", func() bool {
		_, found := tt.Find(locales.ChatSending())
		return !found
	})
}

func TestChatSendingSpinnerOnHTTPFallback(t *testing.T) {
	now := time.Date(2026, 12, 31, 14, 20, 0, 0, time.UTC)
	prevDelay := chatSendingSpinnerDelay
	chatSendingSpinnerDelay = 10 * time.Second
	defer func() { chatSendingSpinnerDelay = prevDelay }()

	stub := sampleRichChatStub()
	gate := make(chan struct{})
	stub.sendGate = gate

	a := NewApp(stub, "https://api.solian.app")
	a.session.Token = "test-tok"
	a.replaceRoute(chatRoomPath("r-dm"))

	tt := ui.NewTesterWith(a.View, 1200, 800, ui.TesterOptions{Now: now, Dark: true})
	defer tt.Close()

	pumpUntil(t, tt, "DM messages loaded", func() bool {
		return tt.HasText("See you in the release channel!")
	})
	settleMotion(tt)

	a.shell.activeChat.draft.Set("Fallback bubble text")
	a.shell.activeChat.submitComposer()
	tt.Frame()

	var nonce string
	for _, e := range a.shell.activeChat.messagesByRoom.Peek()["r-dm"] {
		if e.msg.Content == "Fallback bubble text" {
			nonce = e.msg.ClientMessageID
			break
		}
	}
	if nonce == "" {
		t.Fatal("optimistic fallback message not found")
	}
	if _, found := tt.Find(locales.ChatSending()); found {
		t.Fatal("spinner should stay hidden before delay or HTTP fallback")
	}

	a.shell.activeChat.markSendingSpinner("r-dm", nonce, true)
	tt.Advance(400 * time.Millisecond)
	if _, found := tt.Find(locales.ChatSending()); !found {
		t.Fatal("spinner should appear immediately when falling back to HTTP")
	}

	close(gate)
	pumpUntil(t, tt, "fallback spinner cleared", func() bool {
		_, found := tt.Find(locales.ChatSending())
		return !found
	})
}

// Scrolling to the top loads older messages without a button, keeping the
// message that was at the top in place as the older rows come above it, and
// stops once the view moved away from the top.
func TestChatOlderMessagesLoadOnScrollUp(t *testing.T) {
	stub := sampleRichChatStub()
	alice := &network.ChatMember{ID: "mem-alice", AccountID: "u-alice", Account: &network.Account{ID: "u-alice", Name: "alice", Nick: "Alice"}}
	me := &network.ChatMember{ID: "mem-me", AccountID: "u-me", Account: &network.Account{ID: "u-me", Name: "me", Nick: "Sheep"}}
	base := time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)
	const total = 100
	var msgs []network.ChatMessage
	for i := total; i >= 1; i-- {
		sender := alice
		if i%2 == 0 {
			sender = me
		}
		msgs = append(msgs, network.ChatMessage{
			ID: fmt.Sprintf("h%d", i), ChatRoomID: "r-dm", RoomSequence: int64(i),
			Type: "text", Content: fmt.Sprintf("history %d", i),
			SenderID: sender.ID, Sender: sender, CreatedAt: base.Add(time.Duration(i) * time.Minute),
		})
	}
	stub.messages["r-dm"] = msgs

	a := NewApp(stub, "https://api.solian.app")
	a.session.Token = "tok"
	a.replaceRoute(chatRoomPath("r-dm"))
	tt := ui.NewTesterWith(a.View, 1200, 800, ui.TesterOptions{Now: base.Add(2 * time.Hour), Dark: true})
	defer tt.Close()
	st := a.shell.activeChat
	pumpUntil(t, tt, "latest page loaded", func() bool {
		return len(st.messagesByRoom.Peek()["r-dm"]) == chatMessagePageSize && tt.HasText("history 100")
	})
	settleMotion(tt)
	if tt.HasText("history 61") && len(st.messagesByRoom.Peek()["r-dm"]) != chatMessagePageSize {
		t.Fatalf("loaded %d messages at once, want one page", len(st.messagesByRoom.Peek()["r-dm"]))
	}
	if tt.HasText(locales.ChatLoadOlder()) {
		t.Fatal("older messages should load on scrolling, not a button")
	}

	// Scroll to the top: the next older page loads, and the message that was
	// at the top stays where it was instead of jumping to the new top.
	st.msgScroll.ScrollTo(0, 0)
	tt.Frame()
	tt.Frame()
	anchor := st.messageEls["h61"]
	pumpUntil(t, tt, "older page loaded", func() bool {
		return len(st.messagesByRoom.Peek()["r-dm"]) == 2*chatMessagePageSize && tt.HasText("history 60")
	})
	tt.Frame()
	tt.Frame()
	tt.Frame()
	if y := st.msgScroll.Y(); y <= 0 {
		t.Fatalf("scroll y = %v after prepending older messages, want the view held down the page", y)
	}
	if anchor.Valid() {
		if old := anchor.Bounds().Y; old < 0 || old > 800 {
			t.Fatalf("anchored message moved off screen to y=%v after older messages loaded", old)
		}
	}
	// One page came and the view moved past the top: no more loads until the
	// user scrolls up again.
	if n := len(st.messagesByRoom.Peek()["r-dm"]); n != 2*chatMessagePageSize {
		t.Fatalf("loaded %d messages after one scroll to the top, want %d", n, 2*chatMessagePageSize)
	}

	// Back to the top: the last page loads and paging stops.
	st.msgScroll.ScrollTo(0, 0)
	tt.Frame()
	tt.Frame()
	pumpUntil(t, tt, "oldest page loaded", func() bool {
		return len(st.messagesByRoom.Peek()["r-dm"]) == total && tt.HasText("history 1")
	})
	if tt.HasText(locales.ChatLoadOlder()) {
		t.Fatal("older-message button should be gone once all history is loaded")
	}
}

func TestChatRoomUpdateDoesNotRebuildPaneOrFlash(t *testing.T) {
	now := time.Date(2026, 12, 31, 14, 20, 0, 0, time.UTC)
	a := NewApp(sampleRichChatStub(), "https://api.solian.app")
	a.session.Token = "test-tok"
	a.replaceRoute(chatRoomPath("r-dev"))

	tt := ui.NewTesterWith(a.View, 1200, 800, ui.TesterOptions{Now: now, Dark: true})
	defer tt.Close()

	pumpUntil(t, tt, "room loaded", func() bool {
		return tt.HasText("Chat port is ready for review.")
	})
	settleMotion(tt)
	st := a.shell.activeChat

	// Capture a message row element identity before updating room metadata.
	elBefore := st.messageEls["m-1"]
	if !elBefore.Valid() {
		// Fall back to any cached message element.
		for _, el := range st.messageEls {
			if el.Valid() {
				elBefore = el
				break
			}
		}
	}
	if !elBefore.Valid() {
		t.Fatal("expected at least one valid message element")
	}

	// Open the room info sidebar and settle.
	st.infoOpen.Set(true)
	settleMotion(tt)

	// Simulate loadChatDetail / refreshRoomsQuiet calling replaceRoom.
	cur := st.roomByID("r-dev")
	if cur == nil {
		t.Fatal("room r-dev missing")
	}
	updated := *cur
	updated.Description = "Updated room description"
	st.replaceRoom(updated)
	tt.Frame()

	// The room pane must NOT have been torn down and rebuilt.
	if !elBefore.Valid() {
		t.Fatal("message element was destroyed after st.replaceRoom")
	}
	// The room info sidebar itself should still show the updated metadata.
	pumpUntil(t, tt, "updated description shown in sidebar", func() bool {
		return tt.HasText("Updated room description")
	})
}
