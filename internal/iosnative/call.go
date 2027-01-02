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
