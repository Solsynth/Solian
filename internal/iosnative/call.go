package iosnative

import (
	"context"
	"encoding/json"

	"src.solsynth.dev/islandui/iuf"
)

func pluginCall(ctx context.Context, method string, args any, out any) error {
	return iuf.Native(pluginID).Call(ctx, method, args, out)
}

// OnDeepLink calls fn on the main thread for a Solian URL queued by the watch
// app or another native event source.
func OnDeepLink(fn func(raw string)) (off func()) {
	if !Supported() {
		return func() {}
	}
	return iuf.Native(pluginID).On("deepLink", func(data []byte) {
		var payload struct {
			URL string `json:"url"`
		}
		if json.Unmarshal(data, &payload) == nil && payload.URL != "" {
			fn(payload.URL)
		}
	})
}

// OnVoIPToken calls fn on the main thread when the PushKit VoIP token changes.
func OnVoIPToken(fn func(token string)) (off func()) {
	if !Supported() {
		return func() {}
	}
	return iuf.Native(pluginID).On("voipToken", func(data []byte) {
		var payload struct {
			Token string `json:"token"`
		}
		if json.Unmarshal(data, &payload) == nil {
			fn(payload.Token)
		}
	})
}

// OnCallAccepted calls fn on the main thread when a CallKit call is answered.
func OnCallAccepted(fn func()) (off func()) {
	if !Supported() {
		return func() {}
	}
	return iuf.Native(pluginID).On("callAccepted", func([]byte) { fn() })
}

// OnCallEnded calls fn on the main thread when a CallKit call ends.
func OnCallEnded(fn func(roomID string)) (off func()) {
	if !Supported() {
		return func() {}
	}
	return iuf.Native(pluginID).On("callEnded", func(data []byte) {
		var payload struct {
			RoomID string `json:"room_id"`
		}
		if json.Unmarshal(data, &payload) == nil {
			fn(payload.RoomID)
		}
	})
}
