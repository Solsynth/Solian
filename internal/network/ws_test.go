package network

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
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
