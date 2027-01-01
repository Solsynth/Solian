package network

import "context"

// CreateSudoChallenge starts a step-up elevation challenge for the current
// session. Completing it via ListAuthFactors / VerifyAuthFactor elevates the
// session, so sudo-gated endpoints can run without a separate token.
func (c *Client) CreateSudoChallenge(ctx context.Context) (AuthChallenge, error) {
	var ch AuthChallenge
	if err := c.postJSON(ctx, "/stargate/auth/sudo", map[string]any{}, &ch); err != nil {
		return AuthChallenge{}, err
	}
	return ch, nil
}
