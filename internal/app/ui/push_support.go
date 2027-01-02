package ui

import (
	"context"
	"encoding/json"
	"os"
	"runtime"
	"strings"
	"time"

	"solian/internal/iosnative"

	"src.solsynth.dev/islandui/iuf/plugins/push"
)

// solianPushAppID is the Ring/wsgateway tenant Solian registers push
// subscriptions under, matching Solian's kNotificationTenantAppId.
const solianPushAppID = "dev.solsynth.solian"

// PushSubscriptionSource registers a device push endpoint. *network.Client
// implements it.
type PushSubscriptionSource interface {
	PutPushSubscription(ctx context.Context, provider int, deviceToken, deviceName, appID string) error
}

// EnableIOSPush registers for APNs notifications, uploads the device token to
// the Solar Network push subscription endpoint and routes tapped pushes'
// action_uri payloads into the app. It is a no-op outside iOS.
func (a *App) EnableIOSPush() {
	if runtime.GOOS != "ios" || a == nil {
		return
	}
	a.iosPushOnce.Do(func() {
		push.OnToken(a.SetIOSPushToken)
		push.OnOpened(a.handlePushOpened)
		go func() {
			token, err := push.Register(context.Background())
			if err == nil && strings.TrimSpace(token) != "" {
				a.SetIOSPushToken(token)
			}
		}()
	})
}

// SetIOSPushToken stores the APNs token and uploads it when signed in.
func (a *App) SetIOSPushToken(token string) {
	token = strings.TrimSpace(token)
	if token == "" {
		return
	}
	a.iosPushTokenMu.Lock()
	a.iosPushToken = token
	a.iosPushTokenMu.Unlock()
	a.uploadIOSPushToken()
}

func (a *App) uploadIOSPushToken() {
	if !a.iosPushActive() {
		return
	}
	a.iosPushTokenMu.Lock()
	token := a.iosPushToken
	a.iosPushTokenMu.Unlock()
	if token == "" || a.session == nil || strings.TrimSpace(a.session.Token) == "" {
		return
	}
	src, ok := a.session.QuerySource().(PushSubscriptionSource)
	if !ok {
		return
	}
	name, err := os.Hostname()
	if err != nil || strings.TrimSpace(name) == "" {
		name = "SolianNext iPhone"
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = src.PutPushSubscription(ctx, 0, token, name, solianPushAppID)
	}()
}

func (a *App) handlePushOpened(data []byte) {
	raw := pushActionURI(data)
	if raw != "" {
		a.OpenDeepLink(raw)
	}
}

// pushActionURI extracts action_uri from an APNs payload in either the flat
// notification keys or meta map.
func pushActionURI(data []byte) string {
	var payload map[string]any
	if err := json.Unmarshal(data, &payload); err != nil {
		return ""
	}
	if meta, ok := payload["meta"].(map[string]any); ok {
		if raw, ok := meta["action_uri"].(string); ok && strings.TrimSpace(raw) != "" {
			return strings.TrimSpace(raw)
		}
	}
	for _, key := range []string{"action_uri", "payload"} {
		if raw, ok := payload[key].(string); ok && strings.TrimSpace(raw) != "" {
			return strings.TrimSpace(raw)
		}
	}
	if nested, ok := payload["data"].(map[string]any); ok {
		if meta, ok := nested["meta"].(map[string]any); ok {
			if raw, ok := meta["action_uri"].(string); ok && strings.TrimSpace(raw) != "" {
				return strings.TrimSpace(raw)
			}
		}
		if raw, ok := nested["action_uri"].(string); ok && strings.TrimSpace(raw) != "" {
			return strings.TrimSpace(raw)
		}
	}
	return ""
}

// EnableIOSCallKit registers for PushKit VoIP pushes, uploads the VoIP token
// (provider 4) and wires CallKit accept/end events to the call manager.
func (a *App) EnableIOSCallKit() {
	if runtime.GOOS != "ios" || a == nil {
		return
	}
	a.iosCallOnce.Do(func() {
		iosnative.OnVoIPToken(a.SetIOSVoIPToken)
		iosnative.OnCallAccepted(a.ConsumePendingIOSCall)
		iosnative.OnCallEnded(a.endIOSCall)
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			if token, err := iosnative.VoIPToken(ctx); err == nil && strings.TrimSpace(token) != "" {
				a.SetIOSVoIPToken(token)
			}
		}()
	})
}

// SetIOSVoIPToken stores the PushKit token and registers it with the server.
func (a *App) SetIOSVoIPToken(token string) {
	token = strings.TrimSpace(token)
	if token == "" {
		return
	}
	a.iosPushTokenMu.Lock()
	a.iosVoIPToken = token
	a.iosPushTokenMu.Unlock()
	a.uploadIOSVoIPToken()
}

func (a *App) uploadIOSVoIPToken() {
	if !a.iosPushActive() || a.session == nil || strings.TrimSpace(a.session.Token) == "" {
		return
	}
	a.iosPushTokenMu.Lock()
	token := a.iosVoIPToken
	a.iosPushTokenMu.Unlock()
	if token == "" {
		return
	}
	src, ok := a.session.QuerySource().(PushSubscriptionSource)
	if !ok {
		return
	}
	name, err := os.Hostname()
	if err != nil || strings.TrimSpace(name) == "" {
		name = "SolianNext iPhone"
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = src.PutPushSubscription(ctx, 4, token, name, solianPushAppID)
	}()
}

// ConsumePendingIOSCall reads a CallKit-accepted call and joins it in-app.
func (a *App) ConsumePendingIOSCall() {
	if !iosnative.Supported() || a == nil {
		return
	}
	go func() {
		payload, err := iosnative.ConsumePendingAcceptedCall(context.Background())
		if err != nil || len(payload) == 0 {
			return
		}
		roomID := iosCallRoomID(payload)
		if roomID == "" {
			return
		}
		a.postUI(func() { a.acceptIOSCallRoom(roomID) })
	}()
}

func (a *App) acceptIOSCallRoom(roomID string) {
	roomID = strings.TrimSpace(roomID)
	if roomID == "" {
		return
	}
	if err := a.calls.Join(roomID, callJoinDefaults); err != nil {
		if a.realtime != nil && a.realtime.ctx != nil {
			showSnackbar(a.realtime.ctx, err.Error())
		}
		return
	}
	a.openChatCall(roomID)
}

func (a *App) endIOSCall(roomID string) {
	roomID = strings.TrimSpace(roomID)
	a.postUI(func() {
		if a.calls == nil {
			return
		}
		snap := a.calls.state.Peek()
		if snap != nil && (roomID == "" || snap.RoomID == roomID) {
			a.calls.Leave(false)
		}
	})
}

func iosCallRoomID(payload map[string]any) string {
	if id, ok := payload["room_id"].(string); ok && strings.TrimSpace(id) != "" {
		return strings.TrimSpace(id)
	}
	if extra, ok := payload["extra"].(map[string]any); ok {
		if id, ok := extra["room_id"].(string); ok && strings.TrimSpace(id) != "" {
			return strings.TrimSpace(id)
		}
	}
	return ""
}
