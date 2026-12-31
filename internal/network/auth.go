package network

import (
	"context"
	"net/url"
	"runtime"
	"strings"
)

// AuthChallenge is a Stargate staged sign-in challenge returned by
// /stargate/auth/challenge.
type AuthChallenge struct {
	ID               string   `json:"id"`
	StepTotal        int      `json:"step_total"`
	StepRemain       int      `json:"step_remain"`
	BlacklistFactors []string `json:"blacklist_factors"`
}

// AuthFactor is one verification factor offered for an AuthChallenge.
type AuthFactor struct {
	ID    string `json:"id"`
	Type  int    `json:"type"`
	Name  string `json:"name"`
	Label string `json:"label"`
}

// Factor type constants matching Solian/Stargate.
const (
	FactorPassword = 0
	FactorEmail    = 1
	FactorInApp    = 2
	FactorTOTP     = 3
	FactorSMS      = 4
	FactorRecovery = 5
	FactorNFC      = 6
	FactorPasskey  = 7
)

// NeedsCodeRequest reports whether the server must issue a one-time code before
// the user can verify this factor.
func (f AuthFactor) NeedsCodeRequest() bool {
	return f.Type == FactorEmail
}

// DisplayLabel returns the factor's label or name.
func (f AuthFactor) DisplayLabel() string {
	if strings.TrimSpace(f.Label) != "" {
		return strings.TrimSpace(f.Label)
	}
	if strings.TrimSpace(f.Name) != "" {
		return strings.TrimSpace(f.Name)
	}
	switch f.Type {
	case FactorPassword:
		return "Password"
	case FactorEmail:
		return "Email code"
	case FactorTOTP:
		return "Authenticator code"
	case FactorSMS:
		return "SMS code"
	case FactorRecovery:
		return "Recovery code"
	default:
		return "Verification"
	}
}

// AuthToken is the JSON answer from POST /stargate/auth/token.
type AuthToken struct {
	Token            string `json:"token"`
	RefreshToken     string `json:"refresh_token"`
	ExpiresIn        int    `json:"expires_in"`
	RefreshExpiresIn int    `json:"refresh_expires_in"`
}

func currentPlatformCode() int {
	switch runtime.GOOS {
	case "darwin":
		return 4
	case "windows":
		return 5
	case "linux":
		return 6
	default:
		return 0
	}
}

// CreateAuthChallenge starts a staged sign-in challenge for account.
func (c *Client) CreateAuthChallenge(ctx context.Context, account, deviceID, deviceName string) (AuthChallenge, error) {
	var ch AuthChallenge
	err := c.postJSON(ctx, "/stargate/auth/challenge", map[string]any{
		"account":     strings.TrimSpace(account),
		"device_id":   deviceID,
		"device_name": deviceName,
		"platform":    currentPlatformCode(),
	}, &ch)
	return ch, err
}

// GetAuthChallenge fetches the latest state of an active challenge.
func (c *Client) GetAuthChallenge(ctx context.Context, challengeID string) (AuthChallenge, error) {
	var ch AuthChallenge
	_, err := c.getJSON(ctx, "/stargate/auth/challenge/"+url.PathEscape(challengeID), nil, &ch)
	return ch, err
}

// ListAuthFactors fetches the desktop-supported factors for a challenge.
// In-app approval (2), NFC (6), and passkey (7) are filtered out to match
// Solian's desktop _filterLoginFactors.
func (c *Client) ListAuthFactors(ctx context.Context, challengeID string) ([]AuthFactor, error) {
	var raw []AuthFactor
	if _, err := c.getJSON(ctx, "/stargate/auth/challenge/"+url.PathEscape(challengeID)+"/factors", nil, &raw); err != nil {
		return nil, err
	}
	out := make([]AuthFactor, 0, len(raw))
	for _, f := range raw {
		if f.Type == FactorInApp || f.Type == FactorNFC || f.Type == FactorPasskey {
			continue
		}
		out = append(out, f)
	}
	return out, nil
}

// RequestAuthFactorCode asks Stargate to send a verification code (e.g. email).
func (c *Client) RequestAuthFactorCode(ctx context.Context, challengeID, factorID string) error {
	return c.postJSON(ctx, "/stargate/auth/challenge/"+url.PathEscape(challengeID)+"/factors/"+url.PathEscape(factorID), nil, nil)
}

// VerifyAuthFactor submits a password or code for the active challenge step.
func (c *Client) VerifyAuthFactor(ctx context.Context, challengeID, factorID, secret string) (AuthChallenge, error) {
	var ch AuthChallenge
	err := c.patchJSON(ctx, "/stargate/auth/challenge/"+url.PathEscape(challengeID), map[string]string{
		"factor_id": factorID,
		"password":  secret,
	}, &ch)
	return ch, err
}

// RedeemAuthChallenge exchanges a completed challenge (step_remain == 0) for a
// session token.
func (c *Client) RedeemAuthChallenge(ctx context.Context, challengeID string) (AuthToken, error) {
	var tok AuthToken
	err := c.postJSON(ctx, "/stargate/auth/token", map[string]string{
		"grant_type": "authorization_code",
		"code":       challengeID,
	}, &tok)
	return tok, err
}
