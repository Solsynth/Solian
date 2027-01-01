package network

import (
	"context"
	"encoding/json"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// GeoPoint is an approximate location attached to an action log.
type GeoPoint struct {
	Latitude  *float64 `json:"latitude"`
	Longitude *float64 `json:"longitude"`
	Country   string   `json:"country"`
	City      string   `json:"city"`
}

// ActionLog is one account action record (SnActionLog).
type ActionLog struct {
	ID        string         `json:"id"`
	Action    string         `json:"action"`
	Meta      map[string]any `json:"meta"`
	UserAgent *string        `json:"user_agent"`
	IPAddress *string        `json:"ip_address"`
	Location  *GeoPoint      `json:"location"`
	AccountID string         `json:"account_id"`
	SessionID *string        `json:"session_id"`
	CreatedAt time.Time      `json:"created_at"`
	UpdatedAt time.Time      `json:"updated_at"`
	DeletedAt *time.Time     `json:"deleted_at"`
}

// Punishment types match DysonNetwork.Shared.Models.PunishmentType.
const (
	PunishmentTypePermissionModification = 0
	PunishmentTypeBlockLogin             = 1
	PunishmentTypeDisableAccount         = 2
	PunishmentTypeStrike                 = 3
)

// Punishment is one account punishment (SnAccountPunishment).
type Punishment struct {
	ID                 string     `json:"id"`
	Reason             string     `json:"reason"`
	ExpiredAt          *time.Time `json:"expired_at"`
	Type               int        `json:"type"`
	BlockedPermissions []string   `json:"blocked_permissions"`
	AccountID          string     `json:"account_id"`
	Account            *Account   `json:"account"`
	CreatorID          *string    `json:"creator_id"`
	Creator            *Account   `json:"creator"`
	CreatedAt          time.Time  `json:"created_at"`
	UpdatedAt          time.Time  `json:"updated_at"`
	DeletedAt          *time.Time `json:"deleted_at"`
}

// ListActionLogs fetches the signed-in account's action log, optionally
// filtered by action.
func (c *Client) ListActionLogs(ctx context.Context, offset, take int, action string) ([]ActionLog, int, error) {
	if take <= 0 {
		take = 20
	}
	params := url.Values{}
	params.Set("offset", strconv.Itoa(max(offset, 0)))
	params.Set("take", strconv.Itoa(take))
	if action != "" {
		params.Set("action", action)
	}
	var items []ActionLog
	total, err := c.getJSON(ctx, "/stargate/actions", params, &items)
	if err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

// ListMyPunishments fetches the signed-in account's punishments.
func (c *Client) ListMyPunishments(ctx context.Context, offset, take int) ([]Punishment, int, error) {
	if take <= 0 {
		take = 20
	}
	params := url.Values{}
	params.Set("offset", strconv.Itoa(max(offset, 0)))
	params.Set("take", strconv.Itoa(take))
	var raw struct {
		Punishments []Punishment `json:"punishments"`
	}
	total, err := c.getJSON(ctx, "/stargate/accounts/me/punishments", params, &raw)
	if err != nil {
		return nil, 0, err
	}
	return raw.Punishments, total, nil
}

// ListAccountPunishments fetches one account's punishments by username.
func (c *Client) ListAccountPunishments(ctx context.Context, name string, offset, take int) ([]Punishment, int, error) {
	if take <= 0 {
		take = 20
	}
	params := url.Values{}
	params.Set("offset", strconv.Itoa(max(offset, 0)))
	params.Set("take", strconv.Itoa(take))
	var raw json.RawMessage
	total, err := c.getJSON(ctx, "/stargate/accounts/"+url.PathEscape(name)+"/punishments", params, &raw)
	if err != nil {
		return nil, 0, err
	}
	trimmed := strings.TrimSpace(string(raw))
	if strings.HasPrefix(trimmed, "[") {
		var list []Punishment
		if err := json.Unmarshal(raw, &list); err != nil {
			return nil, 0, err
		}
		return list, total, nil
	}
	var wrapped struct {
		Punishments []Punishment `json:"punishments"`
	}
	if err := json.Unmarshal(raw, &wrapped); err != nil {
		return nil, 0, err
	}
	return wrapped.Punishments, total, nil
}
