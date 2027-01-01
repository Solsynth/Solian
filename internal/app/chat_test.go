package app

import (
	"context"
	"errors"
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
	a.session.token = "test-tok"
	a.openChat()

	tt := ui.NewTesterWith(a.View, 1200, 800, ui.TesterOptions{Now: now, Dark: true})
	defer tt.Close()

	// Wait for rooms, DM title resolution ("Alice") and the custom group
	// ("Pinned Work"). No room is selected on its own.
	pumpUntil(t, tt, "chat rooms", func() bool {
		return tt.HasText("Alice") &&
			tt.HasText("Pinned Work") &&
			tt.HasText("Solar Dev") &&
			tt.HasText("See you in the release channel!")
	})
	if tt.HasText("Hey! How is SolianNext coming along?") {
		t.Fatal("the chat page auto-selected a room")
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
		return tt.HasText("Hey! How is SolianNext coming along?")
	})

	// Switch to Solar Dev room.
	if err := tt.Click("Solar Dev"); err != nil {
		t.Fatalf("click Solar Dev: %v", err)
	}
	pumpUntil(t, tt, "Solar Dev messages", func() bool {
		return tt.HasText("Chat port is ready for review.") && tt.HasText(locales.ChatOnlineCount(4))
	})

	// Collapsing a group animates its room list closed and back open.
	if err := tt.Click("Pinned Work"); err != nil {
		t.Fatalf("collapse group: %v", err)
	}
	if !tt.Animating() {
		t.Fatal("collapsing a chat group should animate")
	}
	pumpUntil(t, tt, "group collapsed", func() bool {
		return !tt.HasText("Alice: Chat port is ready for review.")
	})
	if err := tt.Click("Pinned Work"); err != nil {
		t.Fatalf("expand group: %v", err)
	}
	if !tt.Animating() {
		t.Fatal("expanding a chat group should animate")
	}
	pumpUntil(t, tt, "group expanded", func() bool {
		return tt.HasText("Alice: Chat port is ready for review.")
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
		return tt.HasText("Alice") && !tt.HasText("Pinned Work")
	})

	// Clicking '+' expands the composer drawer inside the floating pill:
	// Features / Attachments / Stickers tabs over a tile grid.
	if err := tt.Click(locales.MoreOptions()); err != nil {
		t.Fatalf("click composer '+': %v", err)
	}
	pumpUntil(t, tt, "composer drawer expanded", func() bool {
		return tt.HasText(locales.ChatComposerFeatures()) &&
			tt.HasText(locales.ChatComposerAttachments()) &&
			tt.HasText(locales.Stickers()) &&
			tt.HasText(locales.ChatComposerCode())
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
		return !tt.HasText(locales.ChatComposerCode())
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
	a.session.token = "test-tok"
	a.openChat()

	tt := ui.NewTesterWith(a.View, 1200, 800, ui.TesterOptions{Now: now, Dark: true})
	defer tt.Close()

	// Online friend Alice's DM should appear in the quick-access strip at the top
	// even though it is not pinned, so Alice's label appears twice (strip + list).
	pumpUntil(t, tt, "online friend DM in quick-access strip", func() bool {
		count := 0
		for _, ai := range tt.AccessAll() {
			if ai.Name == "Alice" && ai.Role == ui.RoleButton {
				count++
			}
		}
		return count >= 2
	})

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

	// Sending a new message triggers the Flutter-matched enter animation.
	a.shell.activeChat.draft.Set("Animated hello!")
	a.shell.activeChat.submitComposer()
	tt.Frame()
	if !tt.HasText("Animated hello!") {
		t.Fatal("optimistic message should appear immediately")
	}
	if !tt.Animating() {
		t.Fatal("newly sent message should animate in")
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
	a.session.token = "test-token"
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

	// Choosing Chat Groups opens the groups manager page.
	if err := tt.Click(locales.CreateChatRoom()); err != nil {
		t.Fatalf("reopen create sheet: %v", err)
	}
	pumpUntil(t, tt, "create sheet reopened", func() bool { return tt.HasText(locales.ChatGroups()) })
	if err := tt.Click(locales.ChatGroups()); err != nil {
		t.Fatalf("choose chat groups: %v", err)
	}
	pumpUntil(t, tt, "chat groups page", func() bool { return a.nav.router.Path() == pathChatGroups })
}
