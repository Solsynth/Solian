package network

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"
)

func TestWSClientProtocolResumeAckAndSubscribe(t *testing.T) {
	var (
		mu         sync.Mutex
		gotAuth    string
		gotNS      string
		clientPkts []WSPacket
		ackCh      = make(chan string, 4)
		subCh      = make(chan string, 4)
		recvCh     = make(chan WSPacket, 4)
	)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		gotAuth = r.Header.Get("Authorization")
		gotNS = r.URL.Query().Get("namespace")
		mu.Unlock()

		c, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer c.Close(websocket.StatusNormalClosure, "")

		// Push a tracked message frame with _ack_id.
		push := `{"type":"messages.new","data":{"id":"m-live","chat_room_id":"r1","content":"hello live"},"_ack_id":"ack-42"}`
		_ = c.Write(r.Context(), websocket.MessageText, []byte(push))

		for {
			_, raw, err := c.Read(r.Context())
			if err != nil {
				return
			}
			var pkt WSPacket
			if err := json.Unmarshal(raw, &pkt); err != nil {
				continue
			}
			mu.Lock()
			clientPkts = append(clientPkts, pkt)
			mu.Unlock()

			if pkt.Type == "session.ack" {
				var d struct {
					AckID string `json:"ack_id"`
				}
				_ = json.Unmarshal(pkt.Data, &d)
				ackCh <- d.AckID
			}
			if pkt.Type == "messages.subscribe" {
				var d struct {
					RoomID string `json:"chat_room_id"`
				}
				_ = json.Unmarshal(pkt.Data, &d)
				subCh <- d.RoomID
			}
		}
	}))
	defer srv.Close()

	connectedCh := make(chan struct{}, 2)
	ws := NewWSClient(WSOptions{
		Server:            srv.URL,
		Token:             "secret-tok",
		HeartbeatInterval: time.Hour,
		InitialBackoff:    50 * time.Millisecond,
		OnState: func(st WSState) {
			if st == WSStateConnected {
				select {
				case connectedCh <- struct{}{}:
				default:
				}
			}
		},
		OnPacket: func(pkt WSPacket) {
			recvCh <- pkt
		},
	})
	ws.Start()
	defer ws.Close()

	select {
	case <-connectedCh:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for WSStateConnected")
	}

	if err := ws.SubscribeRoom("r1"); err != nil {
		t.Fatalf("SubscribeRoom: %v", err)
	}

	select {
	case pkt := <-recvCh:
		if pkt.Type != "messages.new" || pkt.AckID != "ack-42" {
			t.Fatalf("unexpected packet: %+v", pkt)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for messages.new")
	}

	select {
	case ackID := <-ackCh:
		if ackID != "ack-42" {
			t.Fatalf("ack_id = %q, want ack-42", ackID)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for session.ack")
	}

	select {
	case roomID := <-subCh:
		if roomID != "r1" {
			t.Fatalf("subscribed room = %q, want r1", roomID)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for messages.subscribe")
	}

	mu.Lock()
	defer mu.Unlock()
	if gotAuth != "Bearer secret-tok" {
		t.Errorf("Authorization = %q, want Bearer secret-tok", gotAuth)
	}
	if gotNS != DefaultWSNamespace {
		t.Errorf("namespace = %q, want %q", gotNS, DefaultWSNamespace)
	}
	sawResume := false
	for _, p := range clientPkts {
		if p.Type == "session.resume" {
			sawResume = true
			break
		}
	}
	if !sawResume {
		t.Errorf("expected session.resume frame on connect; got %+v", clientPkts)
	}
}

func TestWSClientUnauthorizedStopsRetrying(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer srv.Close()

	unauthCh := make(chan struct{}, 1)
	ws := NewWSClient(WSOptions{
		Server:         srv.URL,
		Token:          "bad",
		InitialBackoff: 20 * time.Millisecond,
		OnState: func(st WSState) {
			if st == WSStateUnauthorized {
				select {
				case unauthCh <- struct{}{}:
				default:
				}
			}
		},
	})
	ws.Start()
	defer ws.Close()

	select {
	case <-unauthCh:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for WSStateUnauthorized")
	}
}

func TestWSClientGatewayURL(t *testing.T) {
	ws := NewWSClient(WSOptions{Server: "https://api.solian.app/"})
	u, err := ws.GatewayURL()
	if err != nil {
		t.Fatalf("GatewayURL: %v", err)
	}
	want := "wss://api.solian.app/ws?namespace=dev.solsynth.solian"
	if u != want {
		t.Errorf("GatewayURL = %q, want %q", u, want)
	}
	_ = context.Background()
}

func TestWSClientReadReceiptAndActivityFrames(t *testing.T) {
	readCh := make(chan string, 1)
	actCh := make(chan map[string]any, 2)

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
			var pkt WSPacket
			if err := json.Unmarshal(raw, &pkt); err != nil {
				continue
			}
			switch pkt.Type {
			case "messages.read":
				var d struct {
					RoomID string `json:"chat_room_id"`
				}
				_ = json.Unmarshal(pkt.Data, &d)
				if pkt.Endpoint == "messager" {
					readCh <- d.RoomID
				}
			case "messages.typing":
				var d map[string]any
				_ = json.Unmarshal(pkt.Data, &d)
				if pkt.Endpoint == "messager" {
					actCh <- d
				}
			}
		}
	}))
	defer srv.Close()

	connectedCh := make(chan struct{}, 1)
	ws := NewWSClient(WSOptions{
		Server:            srv.URL,
		Token:             "tok",
		HeartbeatInterval: time.Hour,
		OnState: func(st WSState) {
			if st == WSStateConnected {
				select {
				case connectedCh <- struct{}{}:
				default:
				}
			}
		},
	})
	ws.Start()
	defer ws.Close()

	select {
	case <-connectedCh:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for WSStateConnected")
	}

	if err := ws.SendReadReceipt("r-42"); err != nil {
		t.Fatalf("SendReadReceipt: %v", err)
	}
	if err := ws.SendTyping("r-42"); err != nil {
		t.Fatalf("SendTyping: %v", err)
	}
	progress := 1.4 // should be clamped to 1
	if err := ws.SendActivity("r-42", "uploading", &progress); err != nil {
		t.Fatalf("SendActivity uploading: %v", err)
	}
	if err := ws.SendActivity("r-42", "invalid", nil); err == nil {
		t.Fatal("expected error for invalid activity type")
	}

	select {
	case roomID := <-readCh:
		if roomID != "r-42" {
			t.Fatalf("messages.read room = %q, want r-42", roomID)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for messages.read")
	}

	var gotTyping, gotUpload bool
	for i := 0; i < 2; i++ {
		select {
		case d := <-actCh:
			if d["chat_room_id"] != "r-42" {
				t.Fatalf("chat_room_id = %v, want r-42", d["chat_room_id"])
			}
			switch d["type"] {
			case "typing":
				gotTyping = true
			case "uploading":
				if p, ok := d["progress"].(float64); !ok || p != 1 {
					t.Fatalf("clamped progress = %v, want 1", d["progress"])
				}
				gotUpload = true
			}
		case <-time.After(3 * time.Second):
			t.Fatal("timed out waiting for messages.typing")
		}
	}
	if !gotTyping || !gotUpload {
		t.Fatalf("gotTyping=%v gotUpload=%v, want true, true", gotTyping, gotUpload)
	}
}

func TestParseChatTimestamp(t *testing.T) {
	ts, ok := ParseChatTimestamp(json.RawMessage(`"2026-12-31T10:20:30Z"`))
	if !ok || ts.Year() != 2026 || ts.Second() != 30 {
		t.Fatalf("RFC3339 parse failed: %v, %v", ts, ok)
	}
	ms := time.Date(2026, 12, 31, 10, 20, 30, 0, time.UTC).UnixMilli()
	ts2, ok := ParseChatTimestamp(json.RawMessage(`1798712430000`))
	if !ok || ts2.UnixMilli() != ms {
		t.Fatalf("UnixMilli parse failed: %v (want %d), %v", ts2.UnixMilli(), ms, ok)
	}
	if _, ok := ParseChatTimestamp(json.RawMessage(`null`)); ok {
		t.Fatal("null should not parse")
	}
}

func TestWSClientRefreshesTokenOnUnauthorized(t *testing.T) {
	var refreshed atomic.Int32
	connectedCh := make(chan string, 1)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth := r.Header.Get("Authorization")
		if auth != "Bearer fresh-ws-tok" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		c, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer c.Close(websocket.StatusNormalClosure, "")
		connectedCh <- auth
		for {
			if _, _, err := c.Read(r.Context()); err != nil {
				return
			}
		}
	}))
	defer srv.Close()

	ws := NewWSClient(WSOptions{
		Server:         srv.URL,
		Token:          "expired-ws-tok",
		InitialBackoff: 10 * time.Millisecond,
		RefreshToken: func(ctx context.Context, failedToken string) (string, error) {
			refreshed.Add(1)
			if failedToken != "expired-ws-tok" {
				t.Errorf("failedToken = %q, want expired-ws-tok", failedToken)
			}
			return "fresh-ws-tok", nil
		},
	})
	ws.Start()
	defer ws.Close()

	select {
	case auth := <-connectedCh:
		if auth != "Bearer fresh-ws-tok" {
			t.Fatalf("connected with %q, want Bearer fresh-ws-tok", auth)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for refreshed WS connection")
	}
	if refreshed.Load() != 1 {
		t.Fatalf("refreshed = %d, want 1", refreshed.Load())
	}
}

func TestWSClientRetriesOnTransientRefreshError(t *testing.T) {
	var attempts atomic.Int32
	connectedCh := make(chan struct{}, 1)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer recovered-tok" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		c, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer c.Close(websocket.StatusNormalClosure, "")
		connectedCh <- struct{}{}
		for {
			if _, _, err := c.Read(r.Context()); err != nil {
				return
			}
		}
	}))
	defer srv.Close()

	ws := NewWSClient(WSOptions{
		Server:         srv.URL,
		Token:          "stale-tok",
		InitialBackoff: 15 * time.Millisecond,
		MaxBackoff:     50 * time.Millisecond,
		RefreshToken: func(ctx context.Context, failedToken string) (string, error) {
			if attempts.Add(1) == 1 {
				return "", errors.New("temporary offline")
			}
			return "recovered-tok", nil
		},
	})
	ws.Start()
	defer ws.Close()

	select {
	case <-connectedCh:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for WS recovery after transient refresh error")
	}
}

func TestWSClientEntersReconnectingImmediatelyAndRecoversFromDupe(t *testing.T) {
	var connCount atomic.Int32
	var mu sync.Mutex
	var states []WSState
	reconnCh := make(chan struct{}, 1)
	secondConnCh := make(chan struct{}, 1)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer c.Close(websocket.StatusNormalClosure, "")
		if connCount.Add(1) == 1 {
			_ = c.Write(r.Context(), websocket.MessageText, mustJSON(WSPacket{Type: "error.dupe"}))
			return
		}
		select {
		case secondConnCh <- struct{}{}:
		default:
		}
		for {
			if _, _, err := c.Read(r.Context()); err != nil {
				return
			}
		}
	}))
	defer srv.Close()

	ws := NewWSClient(WSOptions{
		Server:            srv.URL,
		Token:             "tok",
		InitialBackoff:    20 * time.Millisecond,
		MaxBackoff:        100 * time.Millisecond,
		HeartbeatInterval: time.Hour,
		OnState: func(st WSState) {
			mu.Lock()
			states = append(states, st)
			mu.Unlock()
			if st == WSStateReconnecting {
				select {
				case reconnCh <- struct{}{}:
				default:
				}
			}
		},
	})
	ws.Start()
	defer ws.Close()

	select {
	case <-reconnCh:
	case <-time.After(3 * time.Second):
		t.Fatal("expected WSStateReconnecting immediately after error.dupe")
	}
	select {
	case <-secondConnCh:
	case <-time.After(3 * time.Second):
		t.Fatal("expected auto-reconnect after error.dupe")
	}
}
