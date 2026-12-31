//go:build js

package network

import (
	"context"
	"net/http"

	"github.com/coder/websocket"
)

// Browsers own the WebSocket handshake: neither custom headers nor an
// http.Client apply. Auth rides on cookies, matching Solian's web build.
func dialWS(ctx context.Context, endpoint string, headers http.Header, client *http.Client) (*websocket.Conn, *http.Response, error) {
	return websocket.Dial(ctx, endpoint, &websocket.DialOptions{})
}
