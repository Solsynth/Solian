package ui

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf/ui"
)

func TestAppWebSocketStartsAtStartupAndTracksUnread(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/metoer/notifications/count":
			w.Write([]byte(`2`))
		case "/messager/chat/unread":
			w.Write([]byte(`1`))
		case "/stargate/accounts/me":
			w.Write([]byte(`{"id":"u-me","name":"me","nick":"Me"}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	// Note: TestAppWebSocketStartsAtStartupAndTracksUnread verifies handleAppWSPacket
	// listener forwarding and background unread increments/dedupe directly.
	a := NewApp(network.NewClient(srv.URL), srv.URL)
	a.session.Me.Set(&network.CurrentAccount{ID: "u-me", Name: "me", Nick: "Me"})
	a.realtime.notifUnread.Set(2)
	a.realtime.chatUnread.Set(1)

	// Without chatStore listener: notifications.new increments notifUnread (skipping messages.new topic).
	notifRaw, _ := json.Marshal(map[string]any{"id": "n-1", "topic": "posts.replies"})
	a.realtime.handlePacket(nil, network.WSPacket{Type: "notifications.new", Data: notifRaw})
	a.realtime.handlePacket(nil, network.WSPacket{Type: "notifications.new", Data: notifRaw}) // duplicate
	chatTopicRaw, _ := json.Marshal(map[string]any{"id": "n-2", "topic": "messages.new"})
	a.realtime.handlePacket(nil, network.WSPacket{Type: "notifications.new", Data: chatTopicRaw})
	if got := a.realtime.notifUnread.Peek(); got != 3 {
		t.Fatalf("notifUnread = %d, want 3", got)
	}

	// Without chatStore listener: peer messages.new increments chatUnread once; own message ignored.
	peerRaw, _ := json.Marshal(map[string]any{
		"id":           "m-1",
		"chat_room_id": "r-1",
		"type":         "text",
		"sender":       map[string]any{"id": "mm-peer", "account_id": "u-peer"},
	})
	ownRaw, _ := json.Marshal(map[string]any{
		"id":           "m-2",
		"chat_room_id": "r-1",
		"type":         "text",
		"sender":       map[string]any{"id": "mm-me", "account_id": "u-me"},
	})
	a.realtime.handlePacket(nil, network.WSPacket{Type: "messages.new", Data: peerRaw})
	a.realtime.handlePacket(nil, network.WSPacket{Type: "messages.new", Data: peerRaw}) // duplicate
	a.realtime.handlePacket(nil, network.WSPacket{Type: "messages.new", Data: ownRaw})
	if got := a.realtime.chatUnread.Peek(); got != 2 {
		t.Fatalf("chatUnread = %d, want 2", got)
	}

	// With a registered listener (e.g. chatStore open): packet is forwarded and app skips blind increment.
	var received int
	unsub := a.realtime.addListener(func(pkt network.WSPacket) {
		received++
	})
	peerRaw2, _ := json.Marshal(map[string]any{
		"id":           "m-3",
		"chat_room_id": "r-1",
		"type":         "text",
		"sender":       map[string]any{"id": "mm-peer", "account_id": "u-peer"},
	})
	a.realtime.handlePacket(nil, network.WSPacket{Type: "messages.new", Data: peerRaw2})
	if received != 1 {
		t.Fatalf("listener received %d packets, want 1", received)
	}
	if got := a.realtime.chatUnread.Peek(); got != 2 {
		t.Fatalf("chatUnread changed to %d while listener active, want 2", got)
	}
	unsub()

	// Ensure View starts without panicking when stopWebSocket runs on cleanup.
	a2 := NewApp(&fakeSource{}, network.DefaultServer)
	tt := ui.NewTesterWith(a2.View, 1024, 768, ui.TesterOptions{Now: time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)})
	tt.Frame()
	if a2.realtime.ws != nil {
		t.Fatal("stub source must not open a real WebSocket")
	}

	// App-wide WS status pill appears on Explore for every non-connected state
	// (connecting, reconnecting, disconnected, unauthorized) and hides only when connected.
	a2.realtime.enabled.Set(true)
	for _, tc := range []struct {
		state network.WSState
		label string
	}{
		{network.WSStateConnecting, locales.ChatCallConnecting()},
		{network.WSStateReconnecting, locales.WsReconnecting()},
		{network.WSStateDisconnected, locales.WsDisconnected()},
		{network.WSStateUnauthorized, locales.WsUnauthorized()},
	} {
		a2.realtime.state.Set(tc.state)
		pumpUntil(t, tt, "app-wide ws pill "+tc.state.String(), func() bool {
			return tt.HasText(tc.label)
		})
	}
	a2.realtime.state.Set(network.WSStateConnected)
	pumpUntil(t, tt, "app-wide ws pill hides when connected", func() bool {
		return !tt.HasText(locales.ChatCallConnecting()) &&
			!tt.HasText(locales.WsReconnecting()) &&
			!tt.HasText(locales.WsDisconnected()) &&
			!tt.HasText(locales.WsUnauthorized())
	})
}
