package ui

import (
	"strconv"
	"strings"
	"testing"
	"time"

	"solian/internal/network"

	"src.solsynth.dev/islandui/iuf/ui"
)

// TestChatLightboxWalksRoomMediaAndJumpsToMessage proves a chat lightbox
// pages through every loaded message's media, and closing it after moving to
// another message's media smoothly scrolls there and flashes its background.
func TestChatLightboxWalksRoomMediaAndJumpsToMessage(t *testing.T) {
	stub := sampleRichChatStub()
	t0 := time.Date(2026, 12, 31, 14, 0, 0, 0, time.UTC)
	alice := &network.ChatMember{
		ID: "mem-alice", AccountID: "u-alice",
		Account: &network.Account{ID: "u-alice", Name: "alice", Nick: "Alice"},
	}
	msgs := make([]network.ChatMessage, 0, 40)
	for i := 1; i <= 40; i++ {
		msg := network.ChatMessage{
			ID:           "old-" + strconv.Itoa(i),
			ChatRoomID:   "r-dm",
			RoomSequence: int64(i),
			Content:      "Message number " + strconv.Itoa(i),
			SenderID:     "mem-alice",
			Sender:       alice,
			CreatedAt:    t0.Add(time.Duration(i) * time.Minute),
		}
		switch i {
		case 5:
			msg.Attachments = []network.Attachment{{
				ID: "early", Name: "early.jpg", MimeType: "image/jpeg",
				URL: "http://127.0.0.1:1/early.jpg", Width: 800, Height: 600,
			}}
		case 40:
			msg.Attachments = []network.Attachment{
				{
					ID: "latest", Name: "latest.jpg", MimeType: "image/jpeg",
					URL: "http://127.0.0.1:1/latest.jpg", Width: 800, Height: 600,
				},
				{
					ID: "more", Name: "more.jpg", MimeType: "image/jpeg",
					URL: "http://127.0.0.1:1/more.jpg", Width: 800, Height: 600,
				},
			}
		}
		msgs = append(msgs, msg)
	}
	stub.messages["r-dm"] = msgs
	src := &stickerChatSource{richChatStub: stub, stickerAPI: newStickerAPI()}
	a := NewApp(src, "https://api.solian.app")
	a.session.Token = "tok"
	a.openChat()
	tt := ui.NewTesterWith(a.View, 1200, 800, ui.TesterOptions{
		Now:  time.Date(2026, 12, 31, 15, 0, 0, 0, time.UTC),
		Dark: true,
	})
	defer tt.Close()

	pumpUntil(t, tt, "chat room list", func() bool { return tt.HasText("Alice") })
	if err := tt.Click("Alice"); err != nil {
		t.Fatalf("open Alice room: %v", err)
	}
	pumpUntil(t, tt, "latest message rendered", func() bool { return tt.HasText("Message number 40") })
	settleMotion(tt)

	st := a.shell.activeChat
	if st == nil {
		t.Fatal("chat store missing")
	}
	if err := tt.Click("View image latest.jpg"); err != nil {
		t.Fatalf("open latest image: %v", err)
	}
	pumpUntil(t, tt, "lightbox spanning the room's media", func() bool {
		return tt.HasText("2 / 3 · Image") && tt.HasText("latest.jpg")
	})
	if got := a.shell.lightbox.Peek(); got == nil || got.Items != nil || got.Count != 3 || got.Load == nil {
		t.Fatalf("chat lightbox state = %+v, want a lazy 3-item gallery", got)
	}

	// Next walks the same message's second picture, and Left carries on to
	// the earlier message's picture.
	tt.Key(0, ui.KeyRight)
	pumpUntil(t, tt, "next picture in the same message", func() bool {
		return tt.HasText("3 / 3 · Image") && tt.HasText("more.jpg")
	})
	tt.Key(0, ui.KeyLeft)
	pumpUntil(t, tt, "back to latest.jpg", func() bool { return tt.HasText("2 / 3 · Image") })
	tt.Key(0, ui.KeyLeft)
	pumpUntil(t, tt, "earlier message's picture", func() bool {
		return tt.HasText("1 / 3 · Image") && tt.HasText("early.jpg")
	})

	beforeY := st.msgScroll.Y()
	tt.Key(0, ui.KeyEscape)
	pumpUntil(t, tt, "lightbox closed and jump started", func() bool {
		return !tt.HasText("1 / 3 · Image") && st.flashMsgID.Peek() == "old-5"
	})
	if !tt.Animating() {
		t.Fatal("jumping to the message of the lightbox item did not animate")
	}
	// The lightbox exit fades in under 180ms; a scroll still moving at 250ms
	// proves the jump is the smooth scroll rather than an instant snap.
	tt.Advance(250 * time.Millisecond)
	if !tt.Animating() {
		t.Fatal("timeline scroll jumped instantly instead of animating")
	}
	pumpUntil(t, tt, "jumped message scrolled into view", func() bool {
		for _, ai := range tt.AccessAll() {
			if strings.Contains(ai.Name, "Message number 5") && ai.Bounds.Y > 40 && ai.Bounds.Y < 400 {
				return true
			}
		}
		return false
	})
	if st.msgScroll.Y() == beforeY {
		t.Fatal("timeline did not scroll to the message owning the lightbox item")
	}
	tt.Advance(1200 * time.Millisecond)
	pumpUntil(t, tt, "message background flash cleared", func() bool {
		return st.flashMsgID.Peek() == ""
	})
}
