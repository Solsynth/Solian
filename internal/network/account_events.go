package network

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

// Check-in report contract versions accepted by GET/POST
// /stargate/accounts/me/check-in as the version query parameter.
const (
	// CheckInVersionFallback is the randomized omikuji report without AI.
	CheckInVersionFallback = 1
	// CheckInVersionAI asks Stargate for the AI-personalized fortune report.
	CheckInVersionAI = 2
)

// CheckInRequest is the payload for POST /stargate/accounts/me/check-in.
// An empty Version uses CheckInVersionAI. Backdated runs are sent as the UTC
// midnight of that calendar day; CaptchaToken is serialized as a bare JSON
// string, matching the server's body contract.
type CheckInRequest struct {
	Version      int
	Backdated    *time.Time
	CaptchaToken *string
}

func checkInVersion(version int) int {
	if version <= 0 {
		return CheckInVersionAI
	}
	return version
}

// GetCheckInStatus fetches today's check-in result. It returns (nil, nil) when
// the server answers 404, meaning today has not been drawn yet.
func (c *Client) GetCheckInStatus(ctx context.Context, version int) (*CheckInResult, error) {
	params := url.Values{}
	params.Set("version", strconv.Itoa(checkInVersion(version)))
	var out CheckInResult
	if _, err := c.getJSON(ctx, "/stargate/accounts/me/check-in", params, &out); err != nil {
		var apiErr *APIError
		if errors.As(err, &apiErr) && apiErr.Status == http.StatusNotFound {
			return nil, nil
		}
		return nil, err
	}
	return &out, nil
}

// PerformCheckIn draws today's check-in, or a past day when Backdated is set.
// The server requires a perk subscription for backdated draws and answers 423
// when it wants a captcha token.
func (c *Client) PerformCheckIn(ctx context.Context, req CheckInRequest) (*CheckInResult, error) {
	params := url.Values{}
	params.Set("version", strconv.Itoa(checkInVersion(req.Version)))
	if req.Backdated != nil && !req.Backdated.IsZero() {
		t := *req.Backdated
		day := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
		params.Set("backdated", day.Format(time.RFC3339))
	}
	var payload any
	if req.CaptchaToken != nil {
		payload = *req.CaptchaToken
	}
	var out CheckInResult
	if err := c.postJSON(ctx, "/stargate/accounts/me/check-in?"+params.Encode(), payload, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// GetSocialCredits fetches the signed-in account's effective social-credit
// score from GET /stargate/accounts/me/credits.
func (c *Client) GetSocialCredits(ctx context.Context) (float64, error) {
	var credits float64
	if _, err := c.getJSON(ctx, "/stargate/accounts/me/credits", nil, &credits); err != nil {
		return 0, err
	}
	return credits, nil
}

// ListCreditHistory fetches one page of the signed-in account's social-credit
// history. total is the server's X-Total count, 0 when the header is absent.
func (c *Client) ListCreditHistory(ctx context.Context, offset, take int) ([]SocialCreditRecord, int, error) {
	return c.ListSocialCreditHistory(ctx, offset, take)
}
