package ui

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"solian/internal/network"
	"solian/locales"

	"github.com/coder/websocket"
	"src.solsynth.dev/islandui/iuf/ui"
)

func TestChatReadReceiptPacketAndMonotonicUpdates(t *testing.T) {
	base := time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)
	app := NewApp(&fakeSource{}, network.DefaultServer)
	app.session.Me.Set(&network.CurrentAccount{ID: "u-me", Name: "me", Nick: "Me"})
	app.realtime.chatUnread.Set(3)

	st := newChatStore(app, nil, nil)
	st.nowFn = func() time.Time { return base }
	st.rooms.Set([]network.ChatRoom{
		{
			ID: "r1",
			Members: []network.ChatMember{
				{ID: "m-me", ChatRoomID: "r1", AccountID: "u-me", Nick: "Me"},
				{ID: "m-alice", ChatRoomID: "r1", AccountID: "u-alice", Nick: "Alice"},
			},
		},
	})
	st.summaries.Set(map[string]network.ChatSummary{
		"r1": {UnreadCount: 2, HasUnread: true},
	})

	// Own read receipt clears room unread and decrements app.realtime.chatUnread.
	ownPayload, _ := json.Marshal(map[string]any{
		"chat_room_id": "r1",
		"account_id":   "u-me",
		"member_id":    "m-me",
		"last_read_at": base.Add(10 * time.Second).Format(time.RFC3339),
	})
	st.handleReadReceiptPacket(ownPayload)
	if sm := st.summaries.Peek()["r1"]; sm.UnreadCount != 0 || sm.HasUnread {
		t.Fatalf("expected room r1 unread cleared, got %+v", sm)
	}
	if got := app.realtime.chatUnread.Peek(); got != 1 {
		t.Fatalf("app.realtime.chatUnread = %d, want 1", got)
	}

	// Peer read receipt advances last_read_at and rejects older timestamps.
	peerNewer, _ := json.Marshal(map[string]any{
		"chat_room_id": "r1",
		"account_id":   "u-alice",
		"member_id":    "m-alice",
		"last_read_at": base.Add(30 * time.Second).UnixMilli(),
	})
	st.handleReadReceiptPacket(peerNewer)
	gotTS := st.readReceiptsByRoom.Peek()["r1"]["u-alice"]
	if !gotTS.Equal(base.Add(30 * time.Second)) {
		t.Fatalf("alice lastReadAt = %v, want %v", gotTS, base.Add(30*time.Second))
	}

	peerOlder, _ := json.Marshal(map[string]any{
		"chat_room_id": "r1",
		"account_id":   "u-alice",
		"member_id":    "m-alice",
		"last_read_at": base.Add(5 * time.Second).Format(time.RFC3339),
	})
	st.handleReadReceiptPacket(peerOlder)
	if gotTS = st.readReceiptsByRoom.Peek()["r1"]["u-alice"]; !gotTS.Equal(base.Add(30 * time.Second)) {
		t.Fatalf("lastReadAt regressed to %v", gotTS)
	}
}

func TestChatTypingPacketFilteringAndExpiry(t *testing.T) {
	now := time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)
	app := NewApp(&fakeSource{}, network.DefaultServer)
	app.session.Me.Set(&network.CurrentAccount{ID: "u-me", Name: "me", Nick: "Me"})

	st := newChatStore(app, nil, nil)
	st.nowFn = func() time.Time { return now }
	st.rooms.Set([]network.ChatRoom{
		{
			ID: "r1",
			Members: []network.ChatMember{
				{ID: "m-me", ChatRoomID: "r1", AccountID: "u-me", Nick: "Me"},
				{ID: "m-alice", ChatRoomID: "r1", AccountID: "u-alice", Nick: "Alice"},
				{ID: "m-bob", ChatRoomID: "r1", AccountID: "u-bob", Nick: "Bob"},
			},
		},
	})

	// Own typing event is ignored.
	ownTyping, _ := json.Marshal(map[string]any{
		"room_id":   "r1",
		"sender_id": "m-me",
		"sender":    map[string]any{"id": "m-me", "account_id": "u-me", "nick": "Me"},
		"timestamp": now.Format(time.RFC3339),
		"type":      "typing",
	})
	st.handleTypingPacket(ownTyping)
	if len(st.activitiesByRoom.Peek()["r1"]) != 0 {
		t.Fatal("own typing event must be ignored")
	}

	// Stale event (> 6s old) is ignored.
	staleTyping, _ := json.Marshal(map[string]any{
		"room_id":   "r1",
		"sender_id": "m-alice",
		"sender":    map[string]any{"id": "m-alice", "account_id": "u-alice", "nick": "Alice"},
		"timestamp": now.Add(-7 * time.Second).Format(time.RFC3339),
		"type":      "typing",
	})
	st.handleTypingPacket(staleTyping)
	if len(st.activitiesByRoom.Peek()["r1"]) != 0 {
		t.Fatal("stale typing event must be ignored")
	}

	// Valid DysonNetwork broadcast ("room_id", "timestamp", "type").
	aliceTyping, _ := json.Marshal(map[string]any{
		"room_id":   "r1",
		"sender_id": "m-alice",
		"sender":    map[string]any{"id": "m-alice", "account_id": "u-alice", "nick": "Alice"},
		"timestamp": now.Format(time.RFC3339),
		"type":      "typing",
	})
	st.handleTypingPacket(aliceTyping)

	// Valid Solian-style frame ("chat_room_id", "ts", lookup by sender_id).
	bobSpeaking, _ := json.Marshal(map[string]any{
		"chat_room_id": "r1",
		"sender_id":    "m-bob",
		"ts":           now.Add(1 * time.Second).UnixMilli(),
		"type":         "speaking",
	})
	st.handleTypingPacket(bobSpeaking)

	acts := st.activitiesByRoom.Peek()["r1"]
	if len(acts) != 2 {
		t.Fatalf("got %d activities, want 2", len(acts))
	}
	groups := groupChatActivities(acts)
	if len(groups) != 2 || groups[0].activityType != "typing" || groups[1].activityType != "speaking" {
		t.Fatalf("unexpected activity grouping: %+v", groups)
	}
	if got := formatChatActivityLine("typing", groups[0].items); got != locales.ChatTypingOne("Alice") {
		t.Fatalf("typing line = %q, want %q", got, locales.ChatTypingOne("Alice"))
	}
	if got := formatChatActivityLine("speaking", groups[1].items); got != locales.ChatSpeakingOne("Bob") {
		t.Fatalf("speaking line = %q, want %q", got, locales.ChatSpeakingOne("Bob"))
	}

	// Upload activity is excluded from composer indicator line.
	uploadAct, _ := json.Marshal(map[string]any{
		"room_id":   "r1",
		"sender_id": "m-alice",
		"timestamp": now.Add(2 * time.Second).Format(time.RFC3339),
		"type":      "uploading",
		"progress":  0.5,
	})
	st.handleTypingPacket(uploadAct)
	if hasVisibleChatActivity(st.activitiesByRoom.Peek()["r1"]) == false {
		t.Fatal("Bob is still speaking, expected visible activity")
	}

	// Prune removes activities older than 6s.
	now = now.Add(7 * time.Second)
	st.pruneExpiredActivities()
	if acts := st.activitiesByRoom.Peek()["r1"]; len(acts) != 1 || acts[0].sender.ID != "m-alice" {
		t.Fatalf("after 7s prune: got %+v, want only Alice uploading (1s left)", acts)
	}
	now = now.Add(2 * time.Second)
	st.pruneExpiredActivities()
	if len(st.activitiesByRoom.Peek()) != 0 {
		t.Fatalf("expected all activities pruned, got %+v", st.activitiesByRoom.Peek())
	}
}

func TestChatUploadingPlaceholderInTimeline(t *testing.T) {
	now := time.Date(2026, 12, 31, 14, 20, 0, 0, time.UTC)
	stub := sampleRichChatStub()
	a := NewApp(stub, "https://api.solian.app")
	a.session.Token = "test-tok"
	a.replaceRoute(chatRoomPath("r-dm"))

	tt := ui.NewTesterWith(a.View, 1200, 800, ui.TesterOptions{Now: now, Dark: true})
	defer tt.Close()

	pumpUntil(t, tt, "DM messages loaded", func() bool {
		return tt.HasText("See you in the release channel!")
	})
	st := a.shell.activeChat

	// Inject a peer uploading activity into the room timeline.
	st.activitiesByRoom.Set(map[string][]chatActivityStatus{
		"r-dm": {
			{
				roomID: "r-dm",
				sender: network.ChatMember{
					ID:        "mem-alice",
					AccountID: "u-alice",
					Account:   &network.Account{ID: "u-alice", Name: "alice", Nick: "Alice"},
				},
				timestamp:    now,
				activityType: "uploading",
				progress:     0.5,
			},
		},
	})
	tt.Advance(300 * time.Millisecond)

	if !tt.HasText(locales.UploadingPercent("50")) {
		t.Fatalf("expected uploading placeholder %q in timeline", locales.UploadingPercent("50"))
	}
	if hasVisibleChatActivity(st.activitiesByRoom.Peek()["r-dm"]) {
		t.Fatal("uploading activity should remain excluded from composer typing line")
	}

	// Progress update refreshes the placeholder in place.
	st.activitiesByRoom.Set(map[string][]chatActivityStatus{
		"r-dm": {
			{
				roomID: "r-dm",
				sender: network.ChatMember{
					ID:        "mem-alice",
					AccountID: "u-alice",
					Account:   &network.Account{ID: "u-alice", Name: "alice", Nick: "Alice"},
				},
				timestamp:    now.Add(time.Second),
				activityType: "uploading",
				progress:     0.85,
			},
		},
	})
	tt.Frame()
	if !tt.HasText(locales.UploadingPercent("85")) {
		t.Fatalf("expected updated uploading placeholder %q in timeline", locales.UploadingPercent("85"))
	}

	// Clearing the activity removes the placeholder bubble.
	st.activitiesByRoom.Set(map[string][]chatActivityStatus{})
	tt.Advance(300 * time.Millisecond)
	if tt.HasText(locales.UploadingPercent("85")) {
		t.Fatal("uploading placeholder should disappear once activity clears")
	}
}

func TestChatStoreSendTypingCooldownAndUploadThrottle(t *testing.T) {
	sentCh := make(chan map[string]any, 8)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer c.Close(websocket.StatusNormalClosure, "")
		for {
			_, raw, err := c.Read(r.Context())
			if err != nil {
				return
			}
			var pkt network.WSPacket
			if json.Unmarshal(raw, &pkt) == nil && pkt.Type == "messages.typing" {
				var d map[string]any
				_ = json.Unmarshal(pkt.Data, &d)
				sentCh <- d
			}
		}
	}))
	defer srv.Close()

	connectedCh := make(chan struct{}, 1)
	ws := network.NewWSClient(network.WSOptions{
		Server:            srv.URL,
		Token:             "tok",
		HeartbeatInterval: time.Hour,
		OnState: func(s network.WSState) {
			if s == network.WSStateConnected {
				select {
				case connectedCh <- struct{}{}:
				default:
				}
			}
		},
	})
	ws.Start()
	defer ws.Close()
	<-connectedCh

	now := time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)
	app := NewApp(&fakeSource{}, network.DefaultServer)
	st := newChatStore(app, nil, nil)
	st.ws = ws
	st.nowFn = func() time.Time { return now }

	// First typing sends immediately; second within 850ms is suppressed; third after 900ms sends.
	st.sendTypingStatus("r1")
	now = now.Add(400 * time.Millisecond)
	st.sendTypingStatus("r1")
	now = now.Add(500 * time.Millisecond)
	st.sendTypingStatus("r1")

	// Upload progress: sends 0.1, skips 0.101 (same pct), skips 0.5 within 1s, sends 1.0 immediately.
	st.sendUploadingStatus("r1", 0.1, false)
	st.sendUploadingStatus("r1", 0.101, false)
	now = now.Add(500 * time.Millisecond)
	st.sendUploadingStatus("r1", 0.5, false)
	st.sendUploadingStatus("r1", 1.0, false)

	var typingCount, uploadCount int
	timeout := time.After(2 * time.Second)
	for typingCount+uploadCount < 4 {
		select {
		case d := <-sentCh:
			switch d["type"] {
			case "typing":
				typingCount++
			case "uploading":
				uploadCount++
			}
		case <-timeout:
			t.Fatalf("timed out: got typing=%d upload=%d, want 2, 2", typingCount, uploadCount)
		}
	}
	if typingCount != 2 || uploadCount != 2 {
		t.Fatalf("got typing=%d upload=%d, want 2, 2", typingCount, uploadCount)
	}
}

func TestComputeReadReceiptsForMessage(t *testing.T) {
	base := time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)
	pubTrue := true
	pubFalse := false
	alice := network.ChatMember{ID: "m-alice", AccountID: "u-alice", Nick: "Alice"}
	me := network.ChatMember{ID: "m-me", AccountID: "u-me", Nick: "Me"}

	room := network.ChatRoom{
		ID:                   "r1",
		IsReadReceiptsPublic: &pubTrue,
		Members:              []network.ChatMember{me, alice},
	}
	entries := []chatEntry{
		{msg: network.ChatMessage{ID: "msg-1", CreatedAt: base}, state: chatStateSent},
		{msg: network.ChatMessage{ID: "msg-2", CreatedAt: base.Add(10 * time.Second)}, state: chatStateSent},
		{msg: network.ChatMessage{ID: "msg-3", CreatedAt: base.Add(20 * time.Second)}, state: chatStateSent},
	}
	reads := map[string]time.Time{
		"u-me":    base.Add(30 * time.Second),
		"u-alice": base.Add(15 * time.Second),
	}

	if got := computeReadReceiptsForMessage(room, entries, "msg-2", "u-me", reads); len(got) != 1 || got[0].AccountID != "u-alice" {
		t.Fatalf("msg-2 readers = %+v, want [Alice]", got)
	}
	if got := computeReadReceiptsForMessage(room, entries, "msg-3", "u-me", reads); len(got) != 0 {
		t.Fatalf("msg-3 readers = %+v, want empty (never own avatar)", got)
	}

	// Private read receipts suppress peer avatars.
	room.IsReadReceiptsPublic = &pubFalse
	if got := computeReadReceiptsForMessage(room, entries, "msg-2", "u-me", reads); len(got) != 0 {
		t.Fatalf("private room readers = %+v, want empty", got)
	}

	// Omitted IsReadReceiptsPublic defaults to true (matching Solian).
	room.IsReadReceiptsPublic = nil
	if !room.ReadReceiptsPublic() {
		t.Fatal("nil IsReadReceiptsPublic should default to true")
	}
}

func TestChatReadReceiptAnchorAnimatesBetweenMessages(t *testing.T) {
	now := time.Date(2026, 12, 31, 14, 20, 0, 0, time.UTC)
	a := NewApp(sampleRichChatStub(), "https://api.solian.app")
	a.session.Token = "test-token"
	a.openChat()

	tt := ui.NewTesterWith(a.View, 1100, 760, ui.TesterOptions{Now: now})
	defer tt.Close()

	pumpUntil(t, tt, "Alice DM", func() bool { return tt.HasText("Alice") })
	if err := tt.Click("Alice"); err != nil {
		t.Fatalf("open Alice DM: %v", err)
	}
	pumpUntil(t, tt, "messages loaded", func() bool { return tt.HasText("See you in the release channel!") })
	settleMotion(tt)

	// Place Alice's read receipt on an earlier message.
	st := a.shell.activeChat
	st.readReceiptsByRoom.Set(map[string]map[string]time.Time{
		"r-dm": {"u-alice": now.Add(-18 * time.Minute)},
	})
	tt.Frame()
	if !tt.Animating() {
		t.Fatal("read receipt anchor should animate when first appearing")
	}
	settleMotion(tt)

	// Advance Alice's read receipt to the latest message so the anchor flies down.
	st.readReceiptsByRoom.Set(map[string]map[string]time.Time{
		"r-dm": {"u-alice": now},
	})
	tt.Frame()
	if !tt.Animating() {
		t.Fatal("read receipt anchor should animate when moving to a newer message")
	}
}
