package ui

import (
	"fmt"
	"testing"
	"time"

	"solian/internal/network"

	"src.solsynth.dev/islandui/iuf/ui"
)

// A sender run's avatar rests at its anchor, pins below the floating room
// header while the run scrolls past, rides up with the run's bottom, and hands
// off to the next sender's pinned avatar (Solian's StickyAvatarBox).
func TestChatStickyAvatarPinsAcrossSenderGroup(t *testing.T) {
	stub := sampleRichChatStub()
	alice := &network.ChatMember{ID: "mem-alice", AccountID: "u-alice", Account: &network.Account{ID: "u-alice", Name: "alice", Nick: "Alice"}}
	bob := &network.ChatMember{ID: "mem-bob", AccountID: "u-bob", Account: &network.Account{ID: "u-bob", Name: "bob", Nick: "Bob"}}
	base := time.Date(2026, 12, 31, 14, 0, 0, 0, time.UTC)
	var msgs []network.ChatMessage
	for i := 0; i < 20; i++ {
		msgs = append(msgs, network.ChatMessage{
			ID: fmt.Sprintf("a%d", i), ChatRoomID: "r-dm", RoomSequence: int64(i + 10),
			Type: "text", Content: fmt.Sprintf("Alice message %02d\nline two\nline three", i),
			SenderID: "mem-alice", Sender: alice, CreatedAt: base.Add(time.Duration(i) * time.Second),
		})
	}
	for i := 0; i < 20; i++ {
		msgs = append(msgs, network.ChatMessage{
			ID: fmt.Sprintf("b%d", i), ChatRoomID: "r-dm", RoomSequence: int64(i + 100),
			Type: "text", Content: fmt.Sprintf("Bob message %02d\nline two\nline three", i),
			SenderID: "mem-bob", Sender: bob, CreatedAt: base.Add(time.Duration(60+i) * time.Second),
		})
	}
	// Server returns newest first; the store reverses to chronological.
	for i, j := 0, len(msgs)-1; i < j; i, j = i+1, j-1 {
		msgs[i], msgs[j] = msgs[j], msgs[i]
	}
	stub.messages["r-dm"] = msgs

	a := NewApp(stub, "https://api.solian.app")
	a.session.Token = "tok"
	a.replaceRoute(chatRoomPath("r-dm"))
	tt := ui.NewTesterWith(a.View, 1200, 800, ui.TesterOptions{Now: base.Add(5 * time.Minute), Dark: true})
	defer tt.Close()
	st := a.shell.activeChat
	pumpUntil(t, tt, "room messages loaded", func() bool {
		return len(st.messagesByRoom.Peek()["r-dm"]) == len(msgs)
	})
	settleMotion(tt)

	avatarY := func(name string) (float32, bool) {
		for _, ai := range tt.AccessAll() {
			if ai.Role == ui.RoleImage && ai.Name == name && ai.UnclippedBounds.H == 36 {
				return ai.UnclippedBounds.Y, true
			}
		}
		return 0, false
	}
	scrollTo := func(y float32) {
		st.msgScroll.ScrollTo(0, y)
		tt.Frame()
		tt.Frame()
	}

	scrollTo(0)
	restY, ok := avatarY("Alice")
	if !ok {
		t.Fatal("Alice's group avatar missing at scroll top")
	}
	scrollTo(300)
	pinnedY, ok := avatarY("Alice")
	if !ok {
		t.Fatal("Alice's group avatar missing while pinned")
	}
	if restY <= pinnedY {
		t.Fatalf("avatar rest y=%v should sit below its pinned y=%v at scroll top", restY, pinnedY)
	}
	scrollTo(700)
	if y, _ := avatarY("Alice"); abs32(y-pinnedY) > 0.5 {
		t.Fatalf("Alice avatar y=%v at scroll 700, want pinned %v", y, pinnedY)
	}

	// Near the end of Alice's run the avatar rides its bottom edge up.
	scrollTo(1600)
	if y, ok := avatarY("Alice"); !ok || y >= pinnedY-0.5 {
		t.Fatalf("Alice avatar y=%v at scroll 1600, want riding above pinned %v", y, pinnedY)
	}

	// Scrolled into Bob's run, Bob's avatar pins at the same margin while
	// Alice's group avatar has left with Alice's run.
	scrollTo(1800)
	if y, ok := avatarY("Bob"); !ok || abs32(y-pinnedY) > 0.5 {
		t.Fatalf("Bob avatar y=%v at scroll 1800, want pinned %v", y, pinnedY)
	}
	if y, ok := avatarY("Alice"); ok && y > 0 {
		t.Fatalf("Alice avatar y=%v should have left with her group", y)
	}
}
