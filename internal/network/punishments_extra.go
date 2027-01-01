package network

import (
	"bytes"
	"context"
	"encoding/json"
	"net/url"
	"strconv"
	"time"
)

// CreatePunishmentRequest is the body of POST
// /stargate/admin/accounts/{username}/punishments (the Dart SDK's
// StargateApi.createPunishment). Username selects the target account and is
// not part of the JSON body.
type CreatePunishmentRequest struct {
	Username              string
	Reason                string
	Type                  int
	ExpiredAt             *time.Time
	BlockedPermissions    []string
	SocialCreditReduction *float64
}

// UpdatePunishmentRequest is the body of PATCH
// /stargate/admin/accounts/{username}/punishments/{punishmentID}. Only the
// non-nil fields are sent.
type UpdatePunishmentRequest struct {
	Username           string
	PunishmentID       string
	Reason             *string
	Type               *int
	ExpiredAt          *time.Time
	BlockedPermissions *[]string
}

// GetAccountPunishmentOverview fetches the most severe active punishment for
// an account, or nil when the account has no active punishment. The server
// answers `{}` in that case.
func (c *Client) GetAccountPunishmentOverview(ctx context.Context, username string) (*Punishment, error) {
	path := "/stargate/accounts/" + url.PathEscape(username) + "/punishments/overview"
	var raw json.RawMessage
	if _, err := c.getJSON(ctx, path, nil, &raw); err != nil {
		return nil, err
	}
	body := bytes.TrimSpace(raw)
	if len(body) == 0 || bytes.Equal(body, []byte("null")) || bytes.Equal(body, []byte("{}")) {
		return nil, nil
	}
	var p Punishment
	if err := json.Unmarshal(body, &p); err != nil {
		return nil, &DecodeError{Path: path, Err: err}
	}
	return &p, nil
}

// CreatePunishment creates a punishment for an account. The route lives
// under /stargate/admin/accounts, so the signed-in account needs the
// punishments.create permission (the server answers 403 otherwise).
func (c *Client) CreatePunishment(ctx context.Context, req CreatePunishmentRequest) (Punishment, error) {
	payload := map[string]any{
		"reason": req.Reason,
		"type":   req.Type,
	}
	if req.ExpiredAt != nil {
		payload["expired_at"] = req.ExpiredAt.UTC().Format(time.RFC3339)
	}
	if req.BlockedPermissions != nil {
		payload["blocked_permissions"] = req.BlockedPermissions
	}
	if req.SocialCreditReduction != nil {
		payload["social_credit_reduction"] = *req.SocialCreditReduction
	}
	var out Punishment
	path := "/stargate/admin/accounts/" + url.PathEscape(req.Username) + "/punishments"
	if err := c.postJSON(ctx, path, payload, &out); err != nil {
		return Punishment{}, err
	}
	return out, nil
}

// UpdatePunishment edits an existing punishment, sending only the fields the
// request sets.
func (c *Client) UpdatePunishment(ctx context.Context, req UpdatePunishmentRequest) (Punishment, error) {
	payload := map[string]any{}
	if req.Reason != nil {
		payload["reason"] = *req.Reason
	}
	if req.Type != nil {
		payload["type"] = *req.Type
	}
	if req.ExpiredAt != nil {
		payload["expired_at"] = req.ExpiredAt.UTC().Format(time.RFC3339)
	}
	if req.BlockedPermissions != nil {
		payload["blocked_permissions"] = *req.BlockedPermissions
	}
	var out Punishment
	path := "/stargate/admin/accounts/" + url.PathEscape(req.Username) +
		"/punishments/" + url.PathEscape(req.PunishmentID)
	if err := c.patchJSON(ctx, path, payload, &out); err != nil {
		return Punishment{}, err
	}
	return out, nil
}

// DeletePunishment lifts (deletes) a punishment for an account.
func (c *Client) DeletePunishment(ctx context.Context, username, punishmentID string) error {
	path := "/stargate/admin/accounts/" + url.PathEscape(username) +
		"/punishments/" + url.PathEscape(punishmentID)
	return c.deleteJSON(ctx, path, nil, nil)
}

// ListCreatedPunishments fetches the punishments the signed-in admin created
// (GET /stargate/admin/accounts/punishments/created).
func (c *Client) ListCreatedPunishments(ctx context.Context, offset, take int) ([]Punishment, int, error) {
	if take <= 0 {
		take = 20
	}
	params := url.Values{}
	params.Set("offset", strconv.Itoa(max(offset, 0)))
	params.Set("take", strconv.Itoa(take))
	var items []Punishment
	total, err := c.getJSON(ctx, "/stargate/admin/accounts/punishments/created", params, &items)
	if err != nil {
		return nil, 0, err
	}
	return items, total, nil
}
