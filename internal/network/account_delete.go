package network

import "context"

// RequestDeleteCurrentAccount asks Stargate to close the signed-in account.
// The endpoint is sudo-gated; callers elevate the session first.
func (c *Client) RequestDeleteCurrentAccount(ctx context.Context) error {
	return c.deleteJSON(ctx, "/stargate/accounts/me", nil, nil)
}
