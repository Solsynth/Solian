package app

import (
	"strconv"
	"strings"
	"testing"
	"time"

	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf/ui"
)

func TestChatQuoteClickScrollsToTargetMessage(t *testing.T) {
	base := sampleRichChatStub()
	t0 := time.Date(2026, 12, 31, 14, 0, 0, 0, time.UTC)
	alice := &network.ChatMember{ID: "mem-alice", AccountID: "u-alice", Account: &network.Account{ID: "u-alice", Name: "alice", Nick: "Alice"}}
	msgs := make([]network.ChatMessage, 0, 60)
	for i := 60; i >= 1; i-- {
		msg := network.ChatMessage{
			ID:           "old-" + strconv.Itoa(i),
			ChatRoomID:   "r-dm",
			RoomSequence: int64(i),
			Content:      "Message number " + strconv.Itoa(i),
			SenderID:     "mem-alice",
			Sender:       alice,
			CreatedAt:    t0.Add(time.Duration(i) * time.Minute),
		}
		if i == 60 {
			targetID := "old-1"
			msg.Content = "Latest reply"
			msg.RepliedMessageID = &targetID
			msg.RepliedMessage = &network.ChatMessage{
				ID: "old-1", ChatRoomID: "r-dm", Content: "Ancient message one",
				SenderID: "mem-alice", Sender: alice, CreatedAt: t0.Add(time.Minute),
			}
		}
		if i == 1 {
			msg.Content = "Ancient message one"
		}
		msgs = append(msgs, msg)
	}
	base.messages["r-dm"] = msgs
	src := &stickerChatSource{richChatStub: base, stickerAPI: newStickerAPI()}
	a := NewApp(src, "https://api.solian.app")
	a.session.token = "tok"
	a.openChat()
	tt := ui.NewTesterWith(a.View, 1200, 800, ui.TesterOptions{
		Now:  time.Date(2026, 12, 31, 15, 0, 0, 0, time.UTC),
		Dark: true,
	})
	defer tt.Close()

	pumpUntil(t, tt, "chat room", func() bool { return tt.HasText("Alice") })
	if err := tt.Click("Alice"); err != nil {
		t.Fatalf("open Alice room: %v", err)
	}
	pumpUntil(t, tt, "latest reply loaded", func() bool { return tt.HasText("Latest reply") })
	settleMotion(tt)
	base.mu.Lock()
	pageCallsBefore := base.messagePageCalls
	base.mu.Unlock()
	quoteLabel := locales.ChatReplyingTo("Alice")
	if err := tt.Click(quoteLabel); err != nil {
		t.Fatalf("click reply quote %q: %v", quoteLabel, err)
	}
	pumpUntil(t, tt, "older page loaded for jump", func() bool {
		base.mu.Lock()
		defer base.mu.Unlock()
		return base.messagePageCalls > pageCallsBefore && base.lastMessageOffset > 0
	})
	pumpUntil(t, tt, "target message rendered twice (quote + target)", func() bool {
		n := 0
		for _, txt := range tt.Texts() {
			if strings.Contains(txt, "Ancient message one") {
				n++
			}
		}
		return n >= 2
	})
	// Target is scrolled into the viewport.
	pumpUntil(t, tt, "target scrolled into view", func() bool {
		for _, ai := range tt.AccessAll() {
			if strings.Contains(ai.Name, "Ancient message one") && ai.Bounds.Y >= 0 && ai.Bounds.Y+ai.Bounds.H <= 800 {
				// The quote snippet near the bottom also matches; wait until
				// there is an entry high in the viewport (target jumped to center).
				if ai.Bounds.Y > 40 && ai.Bounds.Y < 400 {
					return true
				}
			}
		}
		return false
	})
}

func TestChatComposerHeightTracksStatusAndActivityIsInsideCard(t *testing.T) {
	src := &stickerChatSource{richChatStub: sampleRichChatStub(), stickerAPI: newStickerAPI()}
	a := NewApp(src, "https://api.solian.app")
	a.session.token = "tok"
	var st *chatStore
	view := func() {
		c := ui.Current()
		if st == nil {
			st = newChatStore(a, c, nil)
		}
		a.chatComposerPill(st, "r-dm", "Alice", false)
	}
	tt := ui.NewTesterWith(view, 800, 620, ui.TesterOptions{
		Now:  time.Date(2026, 12, 31, 14, 20, 0, 0, time.UTC),
		Dark: true,
	})
	defer tt.Close()
	pumpUntil(t, tt, "initial composer height", func() bool {
		return st != nil && st.composerHeight.Peek() > 30
	})
	baseH := st.composerHeight.Peek()

	// Typing status appears inside the composer card and grows its measured height.
	st.activitiesByRoom.Set(map[string][]chatActivityStatus{
		"r-dm": {{roomID: "r-dm", sender: network.ChatMember{ID: "m-alice", Nick: "Alice"}, timestamp: time.Date(2026, 12, 31, 14, 20, 0, 0, time.UTC), activityType: "typing"}},
	})
	pumpUntil(t, tt, "typing indicator shown", func() bool {
		return tt.HasText(locales.ChatTypingOne("Alice"))
	})
	pumpUntil(t, tt, "composer grew for typing indicator", func() bool {
		return st.composerHeight.Peek() > baseH+8
	})
	cardTop := float32(620) - 12 - st.composerHeight.Peek()
	typingY := float32(-1)
	for _, ai := range tt.AccessAll() {
		if strings.Contains(ai.Name, locales.ChatTypingOne("Alice")) {
			typingY = ai.Bounds.Y
			break
		}
	}
	if typingY < cardTop {
		t.Fatalf("typing indicator y=%v is above composer card top %v (indicator should be inside the card)", typingY, cardTop)
	}

	// Reply banner also grows the card dynamically.
	reply := network.ChatMessage{ID: "m1", Content: "Hey!", Sender: &network.ChatMember{ID: "m-alice", Nick: "Alice"}}
	st.replyingTo.Set(&reply)
	pumpUntil(t, tt, "composer grew for reply banner", func() bool {
		return st.composerHeight.Peek() > baseH+40
	})
}

func TestChatHeaderPillControlSizes(t *testing.T) {
	src := &stickerChatSource{richChatStub: sampleRichChatStub(), stickerAPI: newStickerAPI()}
	a := NewApp(src, "https://api.solian.app")
	a.session.token = "tok"
	a.openChat()
	tt := ui.NewTesterWith(a.View, 1200, 800, ui.TesterOptions{
		Now:  time.Date(2026, 12, 31, 14, 20, 0, 0, time.UTC),
		Dark: true,
	})
	defer tt.Close()
	pumpUntil(t, tt, "chat list header", func() bool { return tt.HasText(locales.ChatTabAll()) })
	foundFilter := false
	for _, ai := range tt.AccessAll() {
		if ai.Name == locales.ChatTabAll() && ai.Role == ui.RoleButton {
			foundFilter = true
			if abs32(ai.Bounds.H-48) > 0.5 {
				t.Fatalf("chat list filter pill height = %v, want 48", ai.Bounds.H)
			}
		}
	}
	if !foundFilter {
		t.Fatal("chat list filter pill not found")
	}
	if err := tt.Click("Alice"); err != nil {
		t.Fatalf("open Alice room: %v", err)
	}
	pumpUntil(t, tt, "room header actions", func() bool {
		for _, ai := range tt.AccessAll() {
			if ai.Name == locales.ChatRoomInfo() && ai.Role == ui.RoleButton {
				return true
			}
		}
		return false
	})
	settleMotion(tt)
	for _, ai := range tt.AccessAll() {
		if ai.Name == locales.ChatRoomInfo() && ai.Role == ui.RoleButton {
			if abs32(ai.Bounds.W-34) > 0.5 || abs32(ai.Bounds.H-34) > 0.5 {
				t.Fatalf("room header action button bounds = %v, want 34x34", ai.Bounds)
			}
			return
		}
	}
}
