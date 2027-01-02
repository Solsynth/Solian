package network

import (
	"context"
	"encoding/json"
	"errors"
	"math/rand/v2"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"
)

// DefaultWSNamespace matches Solian's kWebsocketNamespace (dev.solsynth.solian)
// for multi-tenant isolation on the Solar Network wsgateway.
const DefaultWSNamespace = "dev.solsynth.solian"

// WSState describes the lifecycle state of a WSClient connection.
type WSState uint8

const (
	WSStateDisconnected WSState = iota
	WSStateConnecting
	WSStateConnected
	WSStateReconnecting
	WSStateUnauthorized
)

func (s WSState) String() string {
	switch s {
	case WSStateConnecting:
		return "connecting"
	case WSStateConnected:
		return "connected"
	case WSStateReconnecting:
		return "reconnecting"
	case WSStateUnauthorized:
		return "unauthorized"
	default:
		return "disconnected"
	}
}

// WSPacket is one frame of the Solar Network WebSocket gateway protocol.
// `_ack_id` is a sibling of `data` on server-pushed tracked frames.
type WSPacket struct {
	Type         string          `json:"type"`
	Data         json.RawMessage `json:"data"`
	Endpoint     string          `json:"endpoint,omitempty"`
	ErrorMessage string          `json:"error_message,omitempty"`
	AckID        string          `json:"_ack_id,omitempty"`
}

// WSOptions configures a WSClient.
type WSOptions struct {
	Server            string
	Token             string
	TokenProvider     func() string
	RefreshToken      func(ctx context.Context, failedToken string) (string, error)
	Namespace         string
	HeartbeatInterval time.Duration
	InitialBackoff    time.Duration
	MaxBackoff        time.Duration
	HTTPClient        *http.Client
	OnPacket          func(WSPacket)
	OnState           func(WSState)
}

// WSClient manages a persistent, auto-reconnecting WebSocket connection to
// Solar Network's /ws gateway with at-least-once session.ack / session.resume
// delivery and 60s ping/pong heartbeats.
type WSClient struct {
	opts WSOptions

	ctx    context.Context
	cancel context.CancelFunc

	mu    sync.RWMutex
	state WSState
	outCh chan []byte
	done  chan struct{}
}

// NewWSClient creates a WebSocket client. Call Start to begin connecting and
// Close to shut it down cleanly.
func NewWSClient(opts WSOptions) *WSClient {
	if strings.TrimSpace(opts.Server) == "" {
		opts.Server = DefaultServer
	}
	if strings.TrimSpace(opts.Namespace) == "" {
		opts.Namespace = DefaultWSNamespace
	}
	if opts.HeartbeatInterval <= 0 {
		opts.HeartbeatInterval = 60 * time.Second
	}
	if opts.InitialBackoff <= 0 {
		opts.InitialBackoff = 500 * time.Millisecond
	}
	if opts.MaxBackoff <= 0 {
		opts.MaxBackoff = 30 * time.Second
	}
	ctx, cancel := context.WithCancel(context.Background())
	return &WSClient{
		opts:   opts,
		ctx:    ctx,
		cancel: cancel,
		state:  WSStateDisconnected,
		outCh:  make(chan []byte, 64),
		done:   make(chan struct{}),
	}
}

// GatewayURL builds wss://<server>/ws?namespace=<ns> (or ws:// for http).
func (w *WSClient) GatewayURL() (string, error) {
	u, err := url.Parse(strings.TrimRight(strings.TrimSpace(w.opts.Server), "/"))
	if err != nil {
		return "", err
	}
	switch strings.ToLower(u.Scheme) {
	case "https":
		u.Scheme = "wss"
	case "http":
		u.Scheme = "ws"
	case "ws", "wss":
		// keep as-is
	default:
		u.Scheme = "wss"
	}
	u.Path = strings.TrimRight(u.Path, "/") + "/ws"
	q := u.Query()
	q.Set("namespace", w.opts.Namespace)
	u.RawQuery = q.Encode()
	return u.String(), nil
}

// State returns the current connection state.
func (w *WSClient) State() WSState {
	w.mu.RLock()
	defer w.mu.RUnlock()
	return w.state
}

func (w *WSClient) setState(st WSState) {
	w.mu.Lock()
	changed := w.state != st
	w.state = st
	w.mu.Unlock()
	if changed && w.opts.OnState != nil {
		w.opts.OnState(st)
	}
}

// Start launches the connection & reconnect loop in the background.
func (w *WSClient) Start() {
	go w.runLoop()
}

// Close terminates the connection and stops all background goroutines.
func (w *WSClient) Close() {
	w.cancel()
	<-w.done
}

// Send queues a frame to be written to the active connection. Non-blocking;
// drops silently if the client is closed or buffer is full.
func (w *WSClient) Send(pkt WSPacket) error {
	raw, err := json.Marshal(pkt)
	if err != nil {
		return err
	}
	select {
	case <-w.ctx.Done():
		return context.Canceled
	case w.outCh <- raw:
		return nil
	default:
		return errors.New("websocket send queue full")
	}
}

// SubscribeRoom tells the messager endpoint to stream events for roomID.
func (w *WSClient) SubscribeRoom(roomID string) error {
	if roomID == "" {
		return nil
	}
	data, _ := json.Marshal(map[string]string{"chat_room_id": roomID})
	return w.Send(WSPacket{
		Type:     "messages.subscribe",
		Data:     data,
		Endpoint: "messager",
	})
}

// UnsubscribeRoom stops streaming active room presence/typing for roomID.
func (w *WSClient) UnsubscribeRoom(roomID string) error {
	if roomID == "" {
		return nil
	}
	data, _ := json.Marshal(map[string]string{"chat_room_id": roomID})
	return w.Send(WSPacket{
		Type:     "messages.unsubscribe",
		Data:     data,
		Endpoint: "messager",
	})
}

// SendReadReceipt tells the messager endpoint that the signed-in account has
// read roomID up to now.
func (w *WSClient) SendReadReceipt(roomID string) error {
	if roomID == "" {
		return nil
	}
	data, _ := json.Marshal(map[string]string{"chat_room_id": roomID})
	return w.Send(WSPacket{
		Type:     "messages.read",
		Data:     data,
		Endpoint: "messager",
	})
}

// SendActivity emits a room activity indicator ("typing", "speaking", or
// "uploading") for roomID. When progress is non-nil it is clamped to [0, 1].
func (w *WSClient) SendActivity(roomID, activityType string, progress *float64) error {
	if roomID == "" {
		return nil
	}
	kind := strings.ToLower(strings.TrimSpace(activityType))
	if kind == "" {
		kind = "typing"
	}
	switch kind {
	case "typing", "speaking", "uploading":
	default:
		return errors.New("activity type must be typing, speaking, or uploading")
	}
	payload := map[string]any{
		"chat_room_id": roomID,
		"ts":           time.Now().UTC().UnixMilli(),
		"type":         kind,
	}
	if progress != nil {
		p := *progress
		if p < 0 {
			p = 0
		} else if p > 1 {
			p = 1
		}
		payload["progress"] = p
	}
	data, _ := json.Marshal(payload)
	return w.Send(WSPacket{
		Type:     "messages.typing",
		Data:     data,
		Endpoint: "messager",
	})
}

// SendTyping emits a typing indicator for roomID.
func (w *WSClient) SendTyping(roomID string) error {
	return w.SendActivity(roomID, "typing", nil)
}

// ParseChatTimestamp parses a timestamp sent inside chat WebSocket payloads:
// RFC3339/RFC3339Nano strings or Unix millisecond numbers.
func ParseChatTimestamp(raw json.RawMessage) (time.Time, bool) {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "null" {
		return time.Time{}, false
	}
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		s = strings.TrimSpace(s)
		if s == "" {
			return time.Time{}, false
		}
		for _, layout := range []string{time.RFC3339Nano, time.RFC3339, "2006-01-02T15:04:05.999999999", "2006-01-02T15:04:05"} {
			if t, err := time.Parse(layout, s); err == nil {
				return t.UTC(), true
			}
		}
		return time.Time{}, false
	}
	var ms int64
	if err := json.Unmarshal(raw, &ms); err == nil {
		return time.UnixMilli(ms).UTC(), true
	}
	var fms float64
	if err := json.Unmarshal(raw, &fms); err == nil {
		return time.UnixMilli(int64(fms)).UTC(), true
	}
	return time.Time{}, false
}

func (w *WSClient) runLoop() {
	defer func() {
		w.setState(WSStateDisconnected)
		close(w.done)
	}()

	backoff := w.opts.InitialBackoff
	hasConnectedBefore := false
	authRetriedFor := ""
	overrideTok := ""

	for {
		if w.ctx.Err() != nil {
			return
		}
		if hasConnectedBefore {
			w.setState(WSStateReconnecting)
		} else {
			w.setState(WSStateConnecting)
		}

		res := w.runSession(overrideTok, authRetriedFor)
		overrideTok = ""
		if res.connected {
			hasConnectedBefore = true
			if !res.keepBackoff {
				backoff = w.opts.InitialBackoff
			}
			authRetriedFor = ""
		}
		if res.terminal || w.ctx.Err() != nil {
			return
		}
		if res.retryNow {
			authRetriedFor = res.refreshedToken
			overrideTok = res.refreshedToken
			continue
		}
		authRetriedFor = ""

		// Transition out of Connected immediately so the status indicator stays
		// visible throughout the backoff delay instead of waiting for the next dial.
		if hasConnectedBefore {
			w.setState(WSStateReconnecting)
		} else {
			w.setState(WSStateDisconnected)
		}

		// Exponential backoff with +/-20% jitter.
		jitter := 0.8 + rand.Float64()*0.4
		wait := time.Duration(float64(backoff) * jitter)
		select {
		case <-w.ctx.Done():
			return
		case <-time.After(wait):
		}
		backoff *= 2
		if backoff > w.opts.MaxBackoff {
			backoff = w.opts.MaxBackoff
		}
	}
}

type wsSessionResult struct {
	terminal       bool
	connected      bool
	keepBackoff    bool
	retryNow       bool
	refreshedToken string
}

func (w *WSClient) currentToken() string {
	if w.opts.TokenProvider != nil {
		return strings.TrimSpace(w.opts.TokenProvider())
	}
	return strings.TrimSpace(w.opts.Token)
}

func (w *WSClient) runSession(overrideTok, authRetriedFor string) wsSessionResult {
	endpoint, err := w.GatewayURL()
	if err != nil {
		return wsSessionResult{terminal: true}
	}

	tok := strings.TrimSpace(overrideTok)
	if tok == "" {
		tok = w.currentToken()
	}
	headers := http.Header{}
	headers.Set("User-Agent", "SolianNext/0.1 (IUF)")
	if tok != "" {
		headers.Set("Authorization", "Bearer "+tok)
	}

	dialCtx, dialCancel := context.WithTimeout(w.ctx, 15*time.Second)
	conn, resp, err := dialWS(dialCtx, endpoint, headers, w.opts.HTTPClient)
	dialCancel()
	if err != nil {
		if resp != nil && resp.StatusCode == http.StatusUnauthorized {
			if w.opts.RefreshToken != nil && tok != "" && tok != authRetriedFor {
				nextTok, refreshErr := w.opts.RefreshToken(w.ctx, tok)
				nextTok = strings.TrimSpace(nextTok)
				if refreshErr == nil && nextTok != "" && nextTok != tok {
					return wsSessionResult{retryNow: true, refreshedToken: nextTok}
				}
				if refreshErr != nil && !errors.Is(refreshErr, ErrAuthRejected) {
					// Transient refresh failure (offline, 5xx, timeout): keep retrying.
					return wsSessionResult{}
				}
			}
			w.setState(WSStateUnauthorized)
			return wsSessionResult{terminal: true}
		}
		return wsSessionResult{}
	}
	defer conn.Close(websocket.StatusNormalClosure, "")
	conn.SetReadLimit(4 << 20)

	sessionCtx, sessionCancel := context.WithCancel(w.ctx)
	defer sessionCancel()

	w.setState(WSStateConnected)

	// Per protocol: send session.resume and initial ping on every connection.
	_ = w.writeRaw(sessionCtx, conn, mustJSON(WSPacket{Type: "session.resume", Data: json.RawMessage("null")}))
	_ = w.writeRaw(sessionCtx, conn, mustJSON(WSPacket{Type: "ping", Data: json.RawMessage("null")}))

	// Writer + heartbeat goroutine.
	go func() {
		ticker := time.NewTicker(w.opts.HeartbeatInterval)
		defer ticker.Stop()
		for {
			select {
			case <-sessionCtx.Done():
				return
			case raw := <-w.outCh:
				if err := w.writeRaw(sessionCtx, conn, raw); err != nil {
					sessionCancel()
					return
				}
			case <-ticker.C:
				if err := w.writeRaw(sessionCtx, conn, mustJSON(WSPacket{Type: "ping", Data: json.RawMessage("null")})); err != nil {
					sessionCancel()
					return
				}
			}
		}
	}()

	// Reader loop.
	for {
		_, data, err := conn.Read(sessionCtx)
		if err != nil {
			return wsSessionResult{connected: true}
		}
		var pkt WSPacket
		if err := json.Unmarshal(data, &pkt); err != nil {
			continue
		}

		// Protocol rule #1: ack every frame carrying _ack_id immediately, even repeats.
		if pkt.AckID != "" {
			ackData, _ := json.Marshal(map[string]string{"ack_id": pkt.AckID})
			_ = w.Send(WSPacket{Type: "session.ack", Data: ackData})
		}

		switch pkt.Type {
		case "pong":
			continue
		case "error":
			return wsSessionResult{connected: true}
		case "error.dupe":
			// Reconnect with exponential backoff rather than giving up permanently,
			// so transient duplicate connections recover automatically.
			return wsSessionResult{connected: true, keepBackoff: true}
		default:
			if w.opts.OnPacket != nil {
				w.opts.OnPacket(pkt)
			}
		}
	}
}

func (w *WSClient) writeRaw(ctx context.Context, conn *websocket.Conn, raw []byte) error {
	writeCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	return conn.Write(writeCtx, websocket.MessageText, raw)
}

func mustJSON(v any) []byte {
	b, _ := json.Marshal(v)
	return b
}
