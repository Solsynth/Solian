//go:build !js

package network

import (
	"context"
	"net/http"

	"github.com/coder/websocket"
)

func dialWS(ctx context.Context, endpoint string, headers http.Header, client *http.Client) (*websocket.Conn, *http.Response, error) {
	return websocket.Dial(ctx, endpoint, &websocket.DialOptions{
		HTTPHeader: headers,
		HTTPClient: client,
	})
}
