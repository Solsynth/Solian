package ui

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf/ui"
)

func chatSearchLocalTestMessages(roomID string, alice *network.ChatMember) []network.ChatMessage {
	base := time.Date(2027, 1, 2, 10, 0, 0, 0, time.UTC)
	msgs := make([]network.ChatMessage, 0, 45)
	for i := range 45 {
		msg := network.ChatMessage{
			ID:           fmt.Sprintf("search-%02d", i),
			ChatRoomID:   roomID,
			RoomSequence: int64(45 - i),
			Content:      fmt.Sprintf("filler message %d", i),
			SenderID:     "mem-alice",
			Sender:       alice,
			CreatedAt:    base.Add(time.Duration(45-i) * time.Minute),
		}
		switch i {
		case 5:
			msg.Content = "needle local alpha"
		case 42:
			msg.Content = "needle cloud older"
		}
		msgs = append(msgs, msg)
	}
	return msgs
}

func TestChatRoomSearchMergesLocalAndCloudAndJumps(t *testing.T) {
	src := newChatExtrasStub()
	alice := &network.ChatMember{ID: "mem-alice", AccountID: "u-alice", Account: &network.Account{ID: "u-alice", Name: "alice", Nick: "Alice"}}
	src.messages["r-dm"] = chatSearchLocalTestMessages("r-dm", alice)
	app := NewApp(src, network.DefaultServer)
	app.session.Token = "tok"
	app.session.Me.Set(&network.CurrentAccount{ID: "u-me", Name: "me", Nick: "Sheep"})
	app.openChat()
	tt := ui.NewTesterWith(app.View, 1200, 800, ui.TesterOptions{
		Now:  time.Date(2027, 1, 2, 11, 0, 0, 0, time.UTC),
		Dark: true,
	})
	defer tt.Close()

	pumpUntil(t, tt, "chat room list", func() bool { return tt.HasText("Alice") })
	if err := tt.Click("Alice"); err != nil {
		t.Fatalf("open room: %v", err)
	}
	pumpUntil(t, tt, "room messages loaded", func() bool {
		st := app.shell.activeChat
		return st != nil && len(st.messagesByRoom.Peek()["r-dm"]) == chatMessagePageSize
	})
	if err := tt.Click(locales.ChatSearchTitle()); err != nil {
		t.Fatalf("open in-room search: %v", err)
	}
	pumpUntil(t, tt, "in-room search bar", func() bool {
		return tt.HasText(locales.ChatSearchPlaceholder())
	})
	if app.nav.Router.Path() != chatRoomPath("r-dm") {
		t.Fatalf("in-room search navigated away to %q", app.nav.Router.Path())
	}
	searchRect, ok := tt.Find(locales.ChatSearchPlaceholder())
	if !ok {
		t.Fatal("search field bounds missing")
	}
	infoRect, ok := tt.Find(locales.ChatRoomInfo())
	if !ok {
		t.Fatal("room header action bounds missing")
	}
	if searchRect.Y < infoRect.Y+infoRect.H {
		t.Fatalf("search bar y=%v is not below the header pill ending at y=%v", searchRect.Y, infoRect.Y+infoRect.H)
	}
	if err := tt.Focus(locales.ChatSearchPlaceholder()); err != nil {
		t.Fatalf("focus search: %v", err)
	}
	tt.Type("needle")

	// The loaded message appears immediately from the local timeline, before
	// the debounced cloud request has been sent.
	pumpUntil(t, tt, "local match shown", func() bool {
		return tt.HasText("needle local alpha")
	})
	src.mu.Lock()
	queriesBeforeCloud := len(src.searchQueries)
	src.mu.Unlock()
	if queriesBeforeCloud != 0 {
		t.Fatalf("cloud search ran before local results settled: %d queries", queriesBeforeCloud)
	}
	if tt.HasText("needle cloud older") {
		t.Fatal("older cloud-only match appeared before the cloud search ran")
	}

	// The debounced cloud request brings in the older message and the list
	// keeps the local hit only once.
	tt.Advance(chatSearchDebounce + 50*time.Millisecond)
	pumpUntil(t, tt, "cloud history merged", func() bool {
		src.mu.Lock()
		defer src.mu.Unlock()
		return len(src.searchQueries) == 1 &&
			src.searchQueries[0].Query == "needle" &&
			len(src.searchQueries[0].RoomIDs) == 1 &&
			src.searchQueries[0].RoomIDs[0] == "r-dm" &&
			tt.HasText("needle cloud older") &&
			tt.HasText(locales.ChatSearchMatches(2))
	})
	// One result card contributes its button label and its visible body text,
	// and the timeline still mounted behind the results panel keeps its copy.
	if n := chatTestTextCount(tt, "needle local alpha"); n != 3 {
		t.Fatalf("local match shown %d texts, want one result card plus background timeline copy", n)
	}

	// Clicking the cloud-only hit returns to the room, loads the older page
	// and flashes the target message.
	if err := tt.Click("needle cloud older"); err != nil {
		t.Fatalf("click cloud result: %v", err)
	}
	pumpUntil(t, tt, "jump to older search hit", func() bool {
		st := app.shell.activeChat
		if st == nil || app.nav.Router.Path() != chatRoomPath("r-dm") {
			return false
		}
		if st.flashMsgID.Peek() != "search-42" {
			return false
		}
		for _, txt := range tt.Texts() {
			if strings.Contains(txt, "needle cloud older") {
				return true
			}
		}
		return false
	})
}

func TestChatRoomSearchWorksWithoutCloudSource(t *testing.T) {
	src := sampleRichChatStub()
	app := NewApp(src, network.DefaultServer)
	app.session.Token = "tok"
	app.session.Me.Set(&network.CurrentAccount{ID: "u-me", Name: "me", Nick: "Sheep"})
	app.openChat()
	tt := ui.NewTesterWith(app.View, 1200, 800, ui.TesterOptions{
		Now:  time.Date(2027, 1, 2, 11, 0, 0, 0, time.UTC),
		Dark: true,
	})
	defer tt.Close()

	pumpUntil(t, tt, "chat room list", func() bool { return tt.HasText("Alice") })
	if err := tt.Click("Alice"); err != nil {
		t.Fatalf("open room: %v", err)
	}
	pumpUntil(t, tt, "room messages loaded", func() bool {
		st := app.shell.activeChat
		return st != nil && len(st.messagesByRoom.Peek()["r-dm"]) == 3
	})
	if err := tt.Click(locales.ChatSearchTitle()); err != nil {
		t.Fatalf("open in-room search: %v", err)
	}
	pumpUntil(t, tt, "in-room search bar", func() bool { return tt.HasText(locales.ChatSearchPlaceholder()) })
	if err := tt.Focus(locales.ChatSearchPlaceholder()); err != nil {
		t.Fatalf("focus search: %v", err)
	}
	tt.Type("port")
	pumpUntil(t, tt, "local-only match", func() bool {
		return tt.HasText("Working on the 1:1 Solian chat port now.") && tt.HasText(locales.ChatSearchLocalOnly())
	})
	if !tt.HasText(locales.ChatSearchMatches(1)) {
		t.Fatalf("local-only search count missing: %q", tt.Texts())
	}
	if err := tt.Click("Working on the 1:1 Solian chat port now."); err != nil {
		t.Fatalf("click local result: %v", err)
	}
	pumpUntil(t, tt, "jump to local search hit", func() bool {
		st := app.shell.activeChat
		return app.nav.Router.Path() == chatRoomPath("r-dm") &&
			st != nil && st.flashMsgID.Peek() == "m2" &&
			!tt.HasText(locales.ChatSearchPlaceholder())
	})
}
