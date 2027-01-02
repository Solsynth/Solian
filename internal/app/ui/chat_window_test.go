package ui

import (
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"solian/internal/network"

	"src.solsynth.dev/islandui/iuf/ui"
)

// chatWindowTestMessages builds total messages in server newest-first order,
// content "history N" with N from total down to 1.
func chatWindowTestMessages(total int, base time.Time) []network.ChatMessage {
	alice := &network.ChatMember{ID: "mem-alice", AccountID: "u-alice", Account: &network.Account{ID: "u-alice", Name: "alice", Nick: "Alice"}}
	me := &network.ChatMember{ID: "mem-me", AccountID: "u-me", Account: &network.Account{ID: "u-me", Name: "me", Nick: "Sheep"}}
	msgs := make([]network.ChatMessage, 0, total)
	for i := total; i >= 1; i-- {
		sender := alice
		if i%2 == 0 {
			sender = me
		}
		msgs = append(msgs, network.ChatMessage{
			ID: fmt.Sprintf("h%d", i), ChatRoomID: "r-dm", RoomSequence: int64(i),
			Type: "text", Content: fmt.Sprintf("history %d", i),
			SenderID: sender.ID, Sender: sender,
			CreatedAt: base.Add(time.Duration(i) * time.Minute),
		})
	}
	return msgs
}

func chatWindowIDs(st *chatStore, roomID string) (oldest, newest string, count int) {
	entries := st.messagesByRoom.Peek()[roomID]
	if len(entries) > 0 {
		oldest = entries[0].msg.ID
		newest = entries[len(entries)-1].msg.ID
	}
	return oldest, newest, len(entries)
}

func scrollChatTop(tt *ui.Tester, st *chatStore) {
	st.msgScroll.ScrollTo(0, 0)
	tt.Frame()
	tt.Frame()
}

func scrollChatBottom(tt *ui.Tester, st *chatStore) {
	st.msgScroll.ScrollTo(0, st.msgScroll.MaxY()+1e6)
	tt.Frame()
	tt.Frame()
}

// With SQLite persistence the room keeps only a sliding window of messages in
// memory: older pages fetched from the server stay in the store, the newest
// tail is evicted to it as the reader scrolls up, and scrolling back down
// pages the newer messages in from disk without touching the network.
func TestChatWindowPagesStoredHistory(t *testing.T) {
	base := time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)
	const total = 200
	stub := &cachedChatStub{richChatStub: sampleRichChatStub()}
	stub.messages["r-dm"] = chatWindowTestMessages(total, base)

	a := NewApp(stub, "https://api.solian.app")
	a.EnableSessionPersistence(filepath.Join(t.TempDir(), "session.json"))
	a.setToken("tok")
	a.replaceRoute(chatRoomPath("r-dm"))
	tt := ui.NewTesterWith(a.View, 1200, 800, ui.TesterOptions{Now: base.Add(3 * time.Hour), Dark: true})
	defer tt.Close()
	st := a.shell.activeChat
	pumpUntil(t, tt, "latest page loaded", func() bool {
		return len(st.messagesByRoom.Peek()["r-dm"]) == chatMessagePageSize && tt.HasText("history 200")
	})
	settleMotion(tt)
	if n, err := st.db.Count("r-dm"); err != nil || n != chatMessagePageSize {
		t.Fatalf("stored messages = %d (err %v), want %d", n, err, chatMessagePageSize)
	}

	// One older page fills the window to its cap without evicting anything.
	scrollChatTop(tt, st)
	pumpUntil(t, tt, "second page loaded", func() bool {
		oldest, _, count := chatWindowIDs(st, "r-dm")
		return count == chatWindowSize && oldest == "h121"
	})
	settleMotion(tt)

	// The next page slides the window up; the newest tail is evicted to SQLite.
	scrollChatTop(tt, st)
	pumpUntil(t, tt, "window slid up", func() bool {
		oldest, newest, count := chatWindowIDs(st, "r-dm")
		return count == chatWindowSize && oldest == "h81" && newest == "h160"
	})
	if n, _ := st.db.Count("r-dm"); n != 3*chatMessagePageSize {
		t.Fatalf("stored messages = %d, want %d", n, 3*chatMessagePageSize)
	}
	_, callsBefore, _ := stub.counts()

	// Scrolling back down pages the newer stored messages in from SQLite.
	for range 6 {
		if _, newest, _ := chatWindowIDs(st, "r-dm"); newest == "h200" {
			break
		}
		scrollChatBottom(tt, st)
		tt.Frame()
	}
	pumpUntil(t, tt, "newer window restored", func() bool {
		oldest, newest, count := chatWindowIDs(st, "r-dm")
		return count == chatWindowSize && oldest == "h121" && newest == "h200"
	})
	_, callsAfter, _ := stub.counts()
	if callsAfter != callsBefore {
		t.Fatalf("scrolling down through stored history hit the network: %d→%d page calls", callsBefore, callsAfter)
	}

	// Scrolling back up pages older stored history in from SQLite without the
	// network...
	scrollChatTop(tt, st)
	pumpUntil(t, tt, "older stored window restored", func() bool {
		oldest, newest, count := chatWindowIDs(st, "r-dm")
		return count == chatWindowSize && oldest == "h81" && newest == "h160"
	})
	_, callsUp, _ := stub.counts()
	if callsUp != callsBefore {
		t.Fatalf("scrolling up through stored history hit the network: %d→%d page calls", callsBefore, callsUp)
	}

	// ...and once the stored history runs out, the next older page comes from
	// the server at the right offset.
	scrollChatTop(tt, st)
	pumpUntil(t, tt, "older network page loaded", func() bool {
		oldest, newest, count := chatWindowIDs(st, "r-dm")
		return count == chatWindowSize && oldest == "h41" && newest == "h120"
	})
	_, callsUp, _ = stub.counts()
	if callsUp != callsBefore+1 {
		t.Fatalf("paging past stored history made %d→%d page calls, want one more", callsBefore, callsUp)
	}

	// Jumping to a message outside the window pages it in from SQLite alone.
	st.jumpToMessage("r-dm", "h180")
	pumpUntil(t, tt, "stored message revealed", func() bool {
		el, ok := st.messageEls["h180"]
		return ok && el.Valid() && st.pendingJump.Peek() == ""
	})
	settleMotion(tt)
	if !tt.HasText("history 180") {
		t.Fatal("jumped message is not on screen")
	}
	_, callsJump, _ := stub.counts()
	if callsJump != callsUp {
		t.Fatalf("jumping to a stored message hit the network: %d→%d page calls", callsUp, callsJump)
	}
}

// Closing the chat page unloads every room's message window from memory while
// SQLite keeps them; reopening restores the room without another fetch.
func TestChatUnloadsMessagesWhenPageCloses(t *testing.T) {
	now := time.Date(2026, 12, 31, 14, 20, 0, 0, time.UTC)
	stub := &cachedChatStub{richChatStub: sampleRichChatStub()}
	a := NewApp(stub, "https://api.solian.app")
	a.EnableSessionPersistence(filepath.Join(t.TempDir(), "session.json"))
	a.setToken("tok")
	a.replaceRoute(chatRoomPath("r-dm"))
	tt := ui.NewTesterWith(a.View, 1200, 800, ui.TesterOptions{Now: now, Dark: true})
	defer tt.Close()
	pumpUntil(t, tt, "room loaded", func() bool {
		return a.shell.activeChat != nil && tt.HasText("Hey! How is SolianNext coming along?")
	})
	st := a.shell.activeChat
	if len(st.messagesByRoom.Peek()["r-dm"]) == 0 {
		t.Fatal("room messages not loaded")
	}
	_, msgCallsBefore, _ := stub.counts()

	// Leaving the chat page unloads the messages; they stay in SQLite.
	a.replaceRoute(pathExplore)
	pumpUntil(t, tt, "chat page closed", func() bool { return a.shell.activeChat == nil })
	if got := len(st.messagesByRoom.Peek()["r-dm"]); got != 0 {
		t.Fatalf("messages still in memory after the chat page closed: %d", got)
	}
	if n, err := st.db.Count("r-dm"); err != nil || n == 0 {
		t.Fatalf("stored messages after close = %d (err %v), want > 0", n, err)
	}

	// Reopening restores the room from SQLite without another network fetch.
	a.replaceRoute(chatRoomPath("r-dm"))
	pumpUntil(t, tt, "room restored from store", func() bool {
		return a.shell.activeChat != nil && tt.HasText("Hey! How is SolianNext coming along?")
	})
	_, msgCallsAfter, _ := stub.counts()
	if msgCallsAfter != msgCallsBefore {
		t.Fatalf("reopening chat refetched messages: %d→%d page calls", msgCallsBefore, msgCallsAfter)
	}
}
