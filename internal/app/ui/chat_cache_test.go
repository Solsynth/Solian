package ui

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"solian/internal/network"

	"src.solsynth.dev/islandui/iuf/ui"
)

// cachedChatStub wraps the rich chat stub with call counters and an offline
// switch so tests can prove cache hits and offline rendering.
type cachedChatStub struct {
	*richChatStub

	mu          sync.Mutex
	offline     bool
	roomCalls   int
	msgCalls    int
	summaryCall int
}

func (s *cachedChatStub) setOffline(v bool) {
	s.mu.Lock()
	s.offline = v
	s.mu.Unlock()
}

func (s *cachedChatStub) isOffline() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.offline
}

func (s *cachedChatStub) counts() (rooms, messages, summaries int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.roomCalls, s.msgCalls, s.summaryCall
}

func (s *cachedChatStub) ListChatRooms(ctx context.Context) ([]network.ChatRoom, error) {
	s.mu.Lock()
	s.roomCalls++
	offline := s.offline
	s.mu.Unlock()
	if offline {
		return nil, errors.New("offline")
	}
	return s.richChatStub.ListChatRooms(ctx)
}

func (s *cachedChatStub) ListChatRoomsWithGroups(ctx context.Context) (network.ChatRoomList, error) {
	s.mu.Lock()
	s.roomCalls++
	offline := s.offline
	s.mu.Unlock()
	if offline {
		return network.ChatRoomList{}, errors.New("offline")
	}
	return s.richChatStub.ListChatRoomsWithGroups(ctx)
}

func (s *cachedChatStub) ListChatMessages(ctx context.Context, roomID string, offset, take int) ([]network.ChatMessage, error) {
	s.mu.Lock()
	s.msgCalls++
	offline := s.offline
	s.mu.Unlock()
	if offline {
		return nil, errors.New("offline")
	}
	return s.richChatStub.ListChatMessages(ctx, roomID, offset, take)
}

func (s *cachedChatStub) ListChatMessagesPage(ctx context.Context, roomID string, offset, take int) (network.ChatMessagePage, error) {
	s.mu.Lock()
	s.msgCalls++
	offline := s.offline
	s.mu.Unlock()
	if offline {
		return network.ChatMessagePage{}, errors.New("offline")
	}
	return s.richChatStub.ListChatMessagesPage(ctx, roomID, offset, take)
}

func (s *cachedChatStub) GetChatSummary(ctx context.Context) (map[string]network.ChatSummary, error) {
	s.mu.Lock()
	s.summaryCall++
	offline := s.offline
	s.mu.Unlock()
	if offline {
		return nil, errors.New("offline")
	}
	return s.richChatStub.GetChatSummary(ctx)
}

func (s *cachedChatStub) GetChatOnlineStatus(ctx context.Context, roomID string) (network.ChatOnlineStatus, error) {
	if s.isOffline() {
		return network.ChatOnlineStatus{}, errors.New("offline")
	}
	return s.richChatStub.GetChatOnlineStatus(ctx, roomID)
}

func (s *cachedChatStub) GetChatRoomIdentity(ctx context.Context, roomID string) (network.ChatMember, error) {
	if s.isOffline() {
		return network.ChatMember{}, errors.New("offline")
	}
	return s.richChatStub.GetChatRoomIdentity(ctx, roomID)
}

func (s *cachedChatStub) ListFriendsOverview(ctx context.Context, includeOffline bool) ([]network.FriendOverviewItem, error) {
	if s.isOffline() {
		return nil, errors.New("offline")
	}
	return s.richChatStub.ListFriendsOverview(ctx, includeOffline)
}

func TestChatStateSurvivesTabSwitchAndReopen(t *testing.T) {
	now := time.Date(2026, 12, 31, 14, 20, 0, 0, time.UTC)
	stub := &cachedChatStub{richChatStub: sampleRichChatStub()}
	a := NewApp(stub, "https://api.solian.app")
	a.session.Token = "tok"
	a.replaceRoute(chatRoomPath("r-dm"))

	tt := ui.NewTesterWith(a.View, 1200, 800, ui.TesterOptions{Now: now, Dark: true})
	defer tt.Close()

	pumpUntil(t, tt, "initial chat room loaded", func() bool {
		return a.shell.activeChat != nil &&
			tt.HasText("Alice") &&
			tt.HasText("Hey! How is SolianNext coming along?")
	})
	st := a.shell.activeChat
	st.draft.Set("unfinished reply")
	roomsBefore, msgsBefore, _ := stub.counts()
	if roomsBefore == 0 || msgsBefore == 0 {
		t.Fatalf("initial load counts = %d rooms, %d messages, want both > 0", roomsBefore, msgsBefore)
	}

	// Switch to another tab and back to the same room: the shell store is
	// retained, cached content renders immediately, and no requests replay.
	a.replaceRoute(pathExplore)
	pumpUntil(t, tt, "left chat tab", func() bool { return a.shell.activeChat == nil })
	a.replaceRoute(chatRoomPath("r-dm"))
	pumpUntil(t, tt, "chat restored from cache", func() bool {
		return a.shell.activeChat == st &&
			tt.HasText("Alice") &&
			tt.HasText("Hey! How is SolianNext coming along?")
	})
	tt.Frame()
	tt.Frame()
	roomsAfter, msgsAfter, _ := stub.counts()
	if roomsAfter != roomsBefore || msgsAfter != msgsBefore {
		t.Fatalf("tab switch reloaded chat: rooms %d→%d, messages %d→%d", roomsBefore, roomsAfter, msgsBefore, msgsAfter)
	}
	if got := st.draft.Peek(); got != "unfinished reply" {
		t.Fatalf("draft after tab switch = %q, want preserved", got)
	}

	// Going to the Messages tab root clears the selection; reopening the room
	// still uses the fresh cached timeline instead of refetching it.
	a.replaceRoute(pathChat)
	pumpUntil(t, tt, "chat tab root", func() bool {
		return a.nav.Router.Path() == pathChat && tt.HasText("Alice")
	})
	if err := tt.Click("Alice"); err != nil {
		t.Fatalf("reopen Alice: %v", err)
	}
	pumpUntil(t, tt, "cached room reopened", func() bool {
		return a.nav.Router.Path() == chatRoomPath("r-dm") &&
			tt.HasText("Hey! How is SolianNext coming along?")
	})
	tt.Frame()
	tt.Frame()
	roomsReopen, msgsReopen, _ := stub.counts()
	if roomsReopen != roomsBefore || msgsReopen != msgsBefore {
		t.Fatalf("reopening cached room reloaded: rooms %d→%d, messages %d→%d", roomsBefore, roomsReopen, msgsBefore, msgsReopen)
	}
}

func TestChatCachePersistsOfflineAcrossLaunch(t *testing.T) {
	now := time.Date(2026, 12, 31, 14, 20, 0, 0, time.UTC)
	dir := t.TempDir()
	sessionPath := filepath.Join(dir, "session.json")
	cachePath := filepath.Join(dir, "chat-cache.json")
	stub := &cachedChatStub{richChatStub: sampleRichChatStub()}

	first := NewApp(stub, "https://api.solian.app")
	first.EnableSessionPersistence(sessionPath)
	first.setToken("tok")
	first.replaceRoute(chatRoomPath("r-dm"))
	tt := ui.NewTesterWith(first.View, 1200, 800, ui.TesterOptions{Now: now, Dark: true})
	pumpUntil(t, tt, "first launch chat loaded", func() bool {
		return tt.HasText("Alice") &&
			tt.HasText("Hey! How is SolianNext coming along?")
	})
	tt.Close()

	if _, err := os.Stat(cachePath); err != nil {
		t.Fatalf("chat cache file missing after close: %v", err)
	}

	// Next launch is offline: the cached rooms/summaries/timeline still render.
	stub.setOffline(true)
	second := NewApp(stub, "https://api.solian.app")
	second.EnableSessionPersistence(sessionPath)
	if second.session.Token != "tok" {
		t.Fatalf("restored token = %q, want tok", second.session.Token)
	}
	second.replaceRoute(chatRoomPath("r-dm"))
	tt2 := ui.NewTesterWith(second.View, 1200, 800, ui.TesterOptions{Now: now, Dark: true})
	pumpUntil(t, tt2, "offline cached chat visible", func() bool {
		return tt2.HasText("Alice") &&
			tt2.HasText("Solar Network") &&
			tt2.HasText("Hey! How is SolianNext coming along?")
	})
	// Let any background refresh settle; cached content stays on screen.
	tt2.Advance(50 * time.Millisecond)
	tt2.Frame()
	if !tt2.HasText("Hey! How is SolianNext coming along?") {
		t.Fatal("offline refresh dropped cached messages")
	}
	tt2.Close()

	// Changing accounts removes the cached snapshot so another account cannot
	// read the previous one's chats.
	second.setToken("other-token")
	if _, err := os.Stat(cachePath); !os.IsNotExist(err) {
		t.Fatalf("chat cache file still exists after account change: %v", err)
	}
}
