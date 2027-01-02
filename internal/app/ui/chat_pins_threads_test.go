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

type chatPinsThreadsStub struct {
	*fakeSource

	mu          sync.Mutex
	pins        []network.ChatMessagePin
	listErr     error
	listCalls   []bool
	detailCalls []string
	messages    map[string]network.ChatMessage
	unpinErr    error
	unpinCalls  []string
	pinCalls    []string
	thread      network.ChatThreadPage
	threadErr   error
	threadCalls []chatThreadCall
	sendErr     error
	sent        []chatThreadSendCall
	me          *network.ChatMember
}

type chatThreadCall struct {
	roomID, messageID string
	offset, take      int
}

type chatThreadSendCall struct {
	roomID, threadID, content string
}

func newChatPinsThreadsStub() *chatPinsThreadsStub {
	return &chatPinsThreadsStub{
		fakeSource: &fakeSource{},
		messages:   map[string]network.ChatMessage{},
		me: &network.ChatMember{
			ID: "mem-me", AccountID: "u-me",
			Account: &network.Account{ID: "u-me", Name: "me", Nick: "Sheep"},
		},
	}
}

func (s *chatPinsThreadsStub) ListChatPins(ctx context.Context, roomID string, includeExpired bool) ([]network.ChatMessagePin, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.listCalls = append(s.listCalls, includeExpired)
	if s.listErr != nil {
		return nil, s.listErr
	}
	return append([]network.ChatMessagePin(nil), s.pins...), nil
}

func (s *chatPinsThreadsStub) PinChatMessage(ctx context.Context, roomID, messageID string, expiresAt *time.Time) (network.ChatMessagePin, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pinCalls = append(s.pinCalls, messageID)
	return network.ChatMessagePin{
		ID: "pin-" + messageID, MessageID: messageID, ChatRoomID: roomID,
	}, nil
}

func (s *chatPinsThreadsStub) UnpinChatMessage(ctx context.Context, roomID, pinID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.unpinCalls = append(s.unpinCalls, pinID)
	if s.unpinErr != nil {
		return s.unpinErr
	}
	kept := make([]network.ChatMessagePin, 0, len(s.pins))
	for _, p := range s.pins {
		if p.ID != pinID {
			kept = append(kept, p)
		}
	}
	s.pins = kept
	return nil
}

func (s *chatPinsThreadsStub) GetChatMessage(ctx context.Context, roomID, messageID string) (network.ChatMessage, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.detailCalls = append(s.detailCalls, messageID)
	msg, ok := s.messages[messageID]
	if !ok {
		return network.ChatMessage{}, errors.New("message not found")
	}
	return msg, nil
}

func (s *chatPinsThreadsStub) GetChatMessageThread(ctx context.Context, roomID, messageID string, offset, take int) (network.ChatThreadPage, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.threadCalls = append(s.threadCalls, chatThreadCall{roomID: roomID, messageID: messageID, offset: offset, take: take})
	if s.threadErr != nil {
		return network.ChatThreadPage{}, s.threadErr
	}
	return s.thread, nil
}

func (s *chatPinsThreadsStub) SendChatThreadReply(ctx context.Context, roomID, threadID, content string) (network.ChatMessage, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sent = append(s.sent, chatThreadSendCall{roomID: roomID, threadID: threadID, content: content})
	if s.sendErr != nil {
		return network.ChatMessage{}, s.sendErr
	}
	created := time.Date(2027, 1, 1, 10, 30, 0, 0, time.UTC).Add(time.Duration(len(s.sent)) * time.Minute)
	tid := threadID
	return network.ChatMessage{
		ID:         fmt.Sprintf("sent-%d", len(s.sent)),
		ChatRoomID: roomID,
		Content:    content,
		ThreadID:   &tid,
		SenderID:   s.me.ID,
		Sender:     s.me,
		CreatedAt:  created,
	}, nil
}

func newChatPinsThreadsTester(t *testing.T, src *chatPinsThreadsStub, width, height float32, view func(*App)) (*App, *ui.Tester) {
	t.Helper()
	app := NewApp(src, network.DefaultServer)
	app.session.Token = "tok"
	app.session.Me.Set(&network.CurrentAccount{ID: "u-me", Name: "me", Nick: "Sheep"})
	tt := ui.NewTesterWith(func() { view(app) }, width, height, ui.TesterOptions{
		Now:  time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC),
		Dark: true,
	})
	return app, tt
}

func pinsThreadsAlice() *network.ChatMember {
	return &network.ChatMember{
		ID: "mem-alice", AccountID: "u-alice",
		Account: &network.Account{ID: "u-alice", Name: "alice", Nick: "Alice"},
	}
}

func pinsThreadsBob() *network.ChatMember {
	return &network.ChatMember{
		ID: "mem-bob", AccountID: "u-bob",
		Account: &network.Account{ID: "u-bob", Name: "bob", Nick: "Bob"},
	}
}

func TestChatPinsThreadsOpenRoutes(t *testing.T) {
	app := NewApp(newChatPinsThreadsStub(), network.DefaultServer)
	app.openChatPins(" r-dev ")
	if got := app.nav.Router.Path(); got != "/spaces/rooms/r-dev/pins" {
		t.Fatalf("pins route = %q", got)
	}
	app.openChatThread(" r-dev ", " m-root ")
	if got := app.nav.Router.Path(); got != "/spaces/rooms/r-dev/threads/m-root" {
		t.Fatalf("thread route = %q", got)
	}
}

func TestChatPinsPageListFallbackUnpinAndEmpty(t *testing.T) {
	src := newChatPinsThreadsStub()
	base := time.Date(2027, 1, 1, 10, 0, 0, 0, time.UTC)
	alice := pinsThreadsAlice()
	src.pins = []network.ChatMessagePin{
		{
			ID: "p1", MessageID: "m1", ChatRoomID: "r-dev",
			CreatedAt: base,
			Message: &network.ChatMessage{
				ID: "m1", ChatRoomID: "r-dev", Content: "Pinned launch note",
				SenderID: alice.ID, Sender: alice, CreatedAt: base,
			},
		},
		{
			ID: "p2", MessageID: "m2", ChatRoomID: "r-dev",
			CreatedAt: base.Add(time.Minute),
		},
	}
	src.messages["m2"] = network.ChatMessage{
		ID: "m2", ChatRoomID: "r-dev", Content: "Recovered pin text",
		SenderID: alice.ID, Sender: alice, CreatedAt: base.Add(time.Minute),
	}

	_, tt := newChatPinsThreadsTester(t, src, 1000, 900, func(app *App) {
		app.chatPinsPage("r-dev", func() bool { return false })
	})
	defer tt.Close()

	pumpUntil(t, tt, "pinned messages loaded", func() bool {
		return tt.HasText(locales.ChatPinnedMessages()) &&
			tt.HasText("Pinned launch note") && tt.HasText("Recovered pin text") &&
			tt.HasText("Alice") && tt.HasText(locales.ChatUnpinMessage())
	})
	src.mu.Lock()
	if len(src.listCalls) != 1 || src.listCalls[0] {
		t.Fatalf("list calls = %v, want one without includeExpired", src.listCalls)
	}
	if len(src.detailCalls) != 1 || src.detailCalls[0] != "m2" {
		t.Fatalf("detail calls = %v, want m2 fallback fetch only", src.detailCalls)
	}
	src.mu.Unlock()

	// Unpin the first row: it disappears while the second stays.
	if err := tt.Click(locales.ChatUnpinMessage()); err != nil {
		t.Fatalf("unpin first pin: %v", err)
	}
	pumpUntil(t, tt, "first pin removed", func() bool {
		src.mu.Lock()
		defer src.mu.Unlock()
		return len(src.unpinCalls) == 1 && src.unpinCalls[0] == "p1" &&
			!tt.HasText("Pinned launch note") && tt.HasText("Recovered pin text")
	})

	// Unpin the remaining pin: the empty state replaces the list.
	if err := tt.Click(locales.ChatUnpinMessage()); err != nil {
		t.Fatalf("unpin second pin: %v", err)
	}
	pumpUntil(t, tt, "pins empty state", func() bool {
		src.mu.Lock()
		defer src.mu.Unlock()
		return len(src.unpinCalls) == 2 && src.unpinCalls[1] == "p2" &&
			tt.HasText(locales.ChatNoPinnedMessages()) && !tt.HasText("Recovered pin text")
	})
}

func TestChatPinsPageErrorRetry(t *testing.T) {
	src := newChatPinsThreadsStub()
	src.listErr = errors.New("pins offline")
	_, tt := newChatPinsThreadsTester(t, src, 1000, 900, func(app *App) {
		app.chatPinsPage("r-dev", func() bool { return false })
	})
	defer tt.Close()

	pumpUntil(t, tt, "pins error state", func() bool {
		return tt.HasText(locales.FailedLoad()) && tt.HasText("pins offline") && tt.HasText(locales.Retry())
	})
	src.mu.Lock()
	src.listErr = nil
	src.mu.Unlock()
	if err := tt.Click(locales.Retry()); err != nil {
		t.Fatalf("retry pins: %v", err)
	}
	pumpUntil(t, tt, "pins empty after retry", func() bool {
		return tt.HasText(locales.ChatNoPinnedMessages()) && !tt.HasText("pins offline")
	})
}

type chatBannerPinsStub struct {
	*richChatStub
	pins []network.ChatMessagePin
}

func (s *chatBannerPinsStub) ListChatPins(ctx context.Context, roomID string, includeExpired bool) ([]network.ChatMessagePin, error) {
	if roomID != "r-dev" {
		return nil, nil
	}
	return append([]network.ChatMessagePin(nil), s.pins...), nil
}
func (s *chatBannerPinsStub) PinChatMessage(ctx context.Context, roomID, messageID string, expiresAt *time.Time) (network.ChatMessagePin, error) {
	return network.ChatMessagePin{ID: "pin-new", MessageID: messageID, ChatRoomID: roomID}, nil
}
func (s *chatBannerPinsStub) UnpinChatMessage(ctx context.Context, roomID, pinID string) error {
	return nil
}
func (s *chatBannerPinsStub) GetChatMessage(ctx context.Context, roomID, messageID string) (network.ChatMessage, error) {
	return network.ChatMessage{}, nil
}

func TestChatRoomPinnedBannerShowsBelowHeaderAndCycles(t *testing.T) {
	now := time.Date(2026, 12, 31, 14, 20, 0, 0, time.UTC)
	alice := &network.ChatMember{
		ID: "mem-alice", AccountID: "u-alice", Nick: "Alice",
		Account: &network.Account{ID: "u-alice", Name: "alice", Nick: "Alice"},
	}
	stub := &chatBannerPinsStub{
		richChatStub: sampleRichChatStub(),
		pins: []network.ChatMessagePin{
			{
				ID: "pin-1", MessageID: "m-1", ChatRoomID: "r-dev",
				Message: &network.ChatMessage{
					ID: "m-1", ChatRoomID: "r-dev", Content: "Release checklist",
					SenderID: alice.ID, Sender: alice, CreatedAt: now.Add(-10 * time.Minute),
				},
			},
			{
				ID: "pin-2", MessageID: "m-2", ChatRoomID: "r-dev",
				Message: &network.ChatMessage{
					ID: "m-2", ChatRoomID: "r-dev", Content: "Second pinned note",
					SenderID: alice.ID, Sender: alice, CreatedAt: now.Add(-5 * time.Minute),
				},
			},
		},
	}
	a := NewApp(stub, "https://api.solian.app")
	a.session.Token = "test-tok"
	a.replaceRoute(chatRoomPath("r-dev"))

	tt := ui.NewTesterWith(a.View, 1280, 800, ui.TesterOptions{Now: now, Dark: true})
	defer tt.Close()

	pumpUntil(t, tt, "pinned banner visible", func() bool {
		return tt.HasText("Release checklist") && tt.HasText("1/2")
	})

	header, okHeader := tt.Find("Solar Dev")
	banner, okBanner := tt.Find("Release checklist")
	if !okHeader || !okBanner {
		t.Fatalf("expected header (%v) and pinned banner (%v) bounds", okHeader, okBanner)
	}
	if banner.Y <= header.Y {
		t.Fatalf("pinned banner (y=%v) should sit below header (y=%v)", banner.Y, header.Y)
	}

	if err := tt.Click("Alice: Release checklist"); err != nil {
		t.Fatalf("click pinned banner: %v", err)
	}
	pumpUntil(t, tt, "banner cycles to second pin", func() bool {
		return tt.HasText("Second pinned note") && tt.HasText("2/2")
	})
}

func TestChatThreadPageRootRepliesOrderAndComposer(t *testing.T) {
	src := newChatPinsThreadsStub()
	base := time.Date(2027, 1, 1, 10, 0, 0, 0, time.UTC)
	alice := pinsThreadsAlice()
	bob := pinsThreadsBob()
	src.thread = network.ChatThreadPage{
		Root: network.ChatMessage{
			ID: "m-root", ChatRoomID: "r-dev", Content: "Root question",
			SenderID: alice.ID, Sender: alice, CreatedAt: base,
		},
		Total: 3,
		Replies: []network.ChatThreadReply{
			{Message: network.ChatMessage{
				ID: "m-second", ChatRoomID: "r-dev", Content: "Second reply",
				SenderID: bob.ID, Sender: bob, CreatedAt: base.Add(2 * time.Minute),
			}, Depth: 0},
			{Message: network.ChatMessage{
				ID: "m-nested", ChatRoomID: "r-dev", Content: "Nested reply",
				SenderID: bob.ID, Sender: bob, CreatedAt: base.Add(3 * time.Minute),
			}, Depth: 1},
			{Message: network.ChatMessage{
				ID: "m-first", ChatRoomID: "r-dev", Content: "First reply",
				SenderID: alice.ID, Sender: alice, CreatedAt: base.Add(time.Minute),
			}, Depth: 0},
		},
	}

	_, tt := newChatPinsThreadsTester(t, src, 1000, 1100, func(app *App) {
		app.chatThreadPage("r-dev", "m-root", func() bool { return false })
	})
	defer tt.Close()

	pumpUntil(t, tt, "thread loaded", func() bool {
		return tt.HasText(locales.ChatThread()) && tt.HasText("Root question") &&
			tt.HasText("First reply") && tt.HasText("Second reply") &&
			tt.HasText("Nested reply") && tt.HasText(locales.ChatThreadRepliesCount(3)) &&
			tt.HasText(locales.ChatThreadReplyPlaceholder()) && tt.HasText(locales.ChatSend())
	})
	src.mu.Lock()
	if len(src.threadCalls) != 1 {
		src.mu.Unlock()
		t.Fatalf("thread calls = %+v", src.threadCalls)
	}
	call := src.threadCalls[0]
	src.mu.Unlock()
	if call.roomID != "r-dev" || call.messageID != "m-root" || call.offset != 0 || call.take != chatThreadPageSize {
		t.Fatalf("thread call = %+v", call)
	}

	first, okFirst := tt.Find("First reply")
	second, okSecond := tt.Find("Second reply")
	nested, okNested := tt.Find("Nested reply")
	if !okFirst || !okSecond || !okNested {
		t.Fatalf("reply bounds missing: %v %v %v", okFirst, okSecond, okNested)
	}
	if !(first.Y < second.Y && second.Y < nested.Y) {
		t.Fatalf("replies not chronological: first=%v second=%v nested=%v", first, second, nested)
	}
	if nested.X <= second.X+8 {
		t.Fatalf("nested reply not indented: second=%v nested=%v", second, nested)
	}

	// Send a reply into the thread: posts thread_id and appends the reply.
	if err := tt.Focus(locales.ChatThreadReplyPlaceholder()); err != nil {
		t.Fatalf("focus reply field: %v", err)
	}
	tt.Type("Follow up")
	tt.Frame()
	if err := tt.Click(locales.ChatSend()); err != nil {
		t.Fatalf("send thread reply: %v", err)
	}
	pumpUntil(t, tt, "thread reply sent", func() bool {
		src.mu.Lock()
		defer src.mu.Unlock()
		return len(src.sent) == 1 && src.sent[0].roomID == "r-dev" &&
			src.sent[0].threadID == "m-root" && src.sent[0].content == "Follow up" &&
			tt.HasText("Follow up")
	})

	// A failed send keeps the draft and shows the error; resending succeeds.
	src.mu.Lock()
	src.sendErr = errors.New("send offline")
	src.mu.Unlock()
	if err := tt.Focus(locales.ChatThreadReplyPlaceholder()); err != nil {
		t.Fatalf("refocus reply field: %v", err)
	}
	tt.Type("Retry me")
	tt.Frame()
	if err := tt.Click(locales.ChatSend()); err != nil {
		t.Fatalf("send failing reply: %v", err)
	}
	pumpUntil(t, tt, "thread send error", func() bool {
		src.mu.Lock()
		defer src.mu.Unlock()
		return len(src.sent) == 2 && tt.HasText("send offline")
	})
	src.mu.Lock()
	src.sendErr = nil
	src.mu.Unlock()
	if err := tt.Click(locales.ChatSend()); err != nil {
		t.Fatalf("resend thread reply: %v", err)
	}
	pumpUntil(t, tt, "thread reply resent", func() bool {
		src.mu.Lock()
		defer src.mu.Unlock()
		return len(src.sent) == 3 && src.sent[2].content == "Retry me" &&
			tt.HasText("Retry me") && !tt.HasText("send offline")
	})
}

func TestChatThreadPageLoadErrorRetryAndNoReplies(t *testing.T) {
	src := newChatPinsThreadsStub()
	src.threadErr = errors.New("thread down")
	alice := pinsThreadsAlice()
	src.thread = network.ChatThreadPage{
		Root: network.ChatMessage{
			ID: "m-root", ChatRoomID: "r-dev", Content: "Root only",
			SenderID: alice.ID, Sender: alice,
			CreatedAt: time.Date(2027, 1, 1, 10, 0, 0, 0, time.UTC),
		},
	}

	_, tt := newChatPinsThreadsTester(t, src, 1000, 900, func(app *App) {
		app.chatThreadPage("r-dev", "m-root", func() bool { return false })
	})
	defer tt.Close()

	pumpUntil(t, tt, "thread error state", func() bool {
		return tt.HasText(locales.ChatThreadLoadFailed()) && tt.HasText("thread down") &&
			tt.HasText(locales.Retry())
	})
	// Composer stays hidden until the thread loads.
	if tt.HasText(locales.ChatSend()) {
		t.Fatal("composer rendered before the thread loaded")
	}

	src.mu.Lock()
	src.threadErr = nil
	src.mu.Unlock()
	if err := tt.Click(locales.Retry()); err != nil {
		t.Fatalf("retry thread: %v", err)
	}
	pumpUntil(t, tt, "thread retried empty", func() bool {
		return tt.HasText("Root only") && tt.HasText(locales.ChatThreadNoReplies()) &&
			tt.HasText(locales.ChatSend()) && !tt.HasText(locales.ChatThreadLoadFailed())
	})
	src.mu.Lock()
	calls := len(src.threadCalls)
	src.mu.Unlock()
	if calls != 2 {
		t.Fatalf("thread calls = %d, want 2", calls)
	}
}
