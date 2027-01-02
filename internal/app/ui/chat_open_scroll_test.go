package ui

import (
	"fmt"
	"testing"
	"time"

	"solian/internal/network"

	"src.solsynth.dev/islandui/iuf/ui"
)

// Opening a room must land on its newest message, even when the room's
// content is still being laid out or the previous room had a shorter timeline.
func TestChatOpensRoomAtBottom(t *testing.T) {
	stub := sampleRichChatStub()
	sender := stub.rooms[0].Members[0]
	base := time.Date(2026, 12, 31, 14, 0, 0, 0, time.UTC)
	stub.messages["r-dm"] = nil
	for i := 30; i >= 1; i-- {
		stub.messages["r-dm"] = append(stub.messages["r-dm"], network.ChatMessage{
			ID: fmt.Sprintf("dm-%d", i), ChatRoomID: "r-dm", RoomSequence: int64(i),
			Type: "text", Content: fmt.Sprintf("dm message %d with enough words to wrap across the bubble width in the timeline", i),
			SenderID: sender.ID, Sender: &sender, CreatedAt: base.Add(time.Duration(i) * time.Minute),
		})
	}
	stub.messages["r-dev"] = nil
	for i := 60; i >= 1; i-- {
		stub.messages["r-dev"] = append(stub.messages["r-dev"], network.ChatMessage{
			ID: fmt.Sprintf("dev-%d", i), ChatRoomID: "r-dev", RoomSequence: int64(i),
			Type: "text", Content: fmt.Sprintf("dev message %d with a longer body that wraps over a line or two in the timeline", i),
			SenderID: sender.ID, Sender: &sender, CreatedAt: base.Add(time.Duration(i) * time.Minute),
		})
	}

	a := NewApp(stub, "https://api.solian.app")
	a.session.Token = "tok"
	a.replaceRoute(chatRoomPath("r-dm"))
	tt := ui.NewTesterWith(a.View, 1200, 800, ui.TesterOptions{Now: base.Add(2 * time.Hour), Dark: true})
	defer tt.Close()
	st := a.shell.activeChat

	waitForRoom := func(roomID string) {
		t.Helper()
		pumpUntil(t, tt, roomID+" loaded", func() bool {
			return st.activeRoomID.Peek() == roomID &&
				len(st.messagesByRoom.Peek()[roomID]) > 0 &&
				!st.loadingMessages.Peek() && !st.syncing.Peek()
		})
		settleMotion(tt)
		for range 2 {
			tt.Frame()
		}
	}
	checkBottom := func(label string) {
		t.Helper()
		if gap := st.msgScroll.MaxY() - st.msgScroll.Y(); gap > 1 {
			t.Fatalf("%s opened %v DIP above bottom (y=%v maxY=%v)", label, gap, st.msgScroll.Y(), st.msgScroll.MaxY())
		}
	}

	waitForRoom("r-dm")
	checkBottom("initial DM")

	for _, step := range []struct {
		label, path, roomID string
	}{
		{"first group room", chatRoomPath("r-dev"), "r-dev"},
		{"cached DM", chatRoomPath("r-dm"), "r-dm"},
		{"cached group room", chatRoomPath("r-dev"), "r-dev"},
	} {
		a.replaceRoute(step.path)
		pumpUntil(t, tt, step.label+" route", func() bool { return a.nav.Router.Path() == step.path })
		waitForRoom(step.roomID)
		// Older history must not be auto-loaded while the room opens at the bottom.
		if n := len(st.messagesByRoom.Peek()[step.roomID]); n > chatMessagePageSize {
			t.Fatalf("%s loaded %d messages on open, want at most the initial page", step.label, n)
		}
		checkBottom(step.label)
	}
}
