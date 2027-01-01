package network

import (
	"context"
	"net/url"
	"strconv"
	"time"
)

// Relationship statuses match DysonNetwork.Shared.Models.RelationshipStatus.
const (
	RelationshipPending     = 0
	RelationshipFriends     = 100
	RelationshipMuted       = -50
	RelationshipBlocked     = -100
	RelationshipCloseFriend = 200
)

// Relationship is one directional social-graph edge (SnRelationship).
type Relationship struct {
	CreatedAt       *time.Time `json:"created_at"`
	UpdatedAt       *time.Time `json:"updated_at"`
	DeletedAt       *time.Time `json:"deleted_at"`
	AccountID       string     `json:"account_id"`
	Account         *Account   `json:"account"`
	RelatedID       string     `json:"related_id"`
	Related         *Account   `json:"related"`
	ExpiredAt       *time.Time `json:"expired_at"`
	Status          int        `json:"status"`
	Alias           *string    `json:"alias"`
	DegradeToStatus *int       `json:"degrade_to_status"`
}

// ListRelationships fetches the signed-in account's relationships.
func (c *Client) ListRelationships(ctx context.Context, offset, take int) ([]Relationship, int, error) {
	if take <= 0 {
		take = 20
	}
	params := url.Values{}
	params.Set("offset", strconv.Itoa(max(offset, 0)))
	params.Set("take", strconv.Itoa(take))
	var items []Relationship
	total, err := c.getJSON(ctx, "/stargate/relationships", params, &items)
	if err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

// ListRelationshipRequests fetches pending incoming and outgoing friend
// requests.
func (c *Client) ListRelationshipRequests(ctx context.Context) ([]Relationship, error) {
	var items []Relationship
	if _, err := c.getJSON(ctx, "/stargate/relationships/requests", nil, &items); err != nil {
		return nil, err
	}
	return items, nil
}

// GetRelationship fetches the relationship with one account.
func (c *Client) GetRelationship(ctx context.Context, accountID string) (Relationship, error) {
	var rel Relationship
	if _, err := c.getJSON(ctx, "/stargate/relationships/"+url.PathEscape(accountID), nil, &rel); err != nil {
		return Relationship{}, err
	}
	return rel, nil
}

// UpdateRelationship changes a relationship's status.
func (c *Client) UpdateRelationship(ctx context.Context, accountID string, status int) error {
	return c.patchJSON(ctx, "/stargate/relationships/"+url.PathEscape(accountID), map[string]any{"status": status}, nil)
}

// DeleteRelationship forgets a relationship.
func (c *Client) DeleteRelationship(ctx context.Context, accountID string) error {
	return c.deleteJSON(ctx, "/stargate/relationships/"+url.PathEscape(accountID), nil, nil)
}

// SendFriendRequest sends a friend request to accountID.
func (c *Client) SendFriendRequest(ctx context.Context, accountID string) error {
	return c.postJSON(ctx, "/stargate/relationships/"+url.PathEscape(accountID)+"/friends", nil, nil)
}

// AcceptFriendRequest accepts a pending friend request from accountID.
func (c *Client) AcceptFriendRequest(ctx context.Context, accountID string) error {
	return c.postJSON(ctx, "/stargate/relationships/"+url.PathEscape(accountID)+"/friends/accept", nil, nil)
}

// DeclineFriendRequest declines a pending friend request from accountID.
func (c *Client) DeclineFriendRequest(ctx context.Context, accountID string) error {
	return c.postJSON(ctx, "/stargate/relationships/"+url.PathEscape(accountID)+"/friends/decline", nil, nil)
}

// CancelFriendRequest withdraws an outgoing friend request to accountID.
func (c *Client) CancelFriendRequest(ctx context.Context, accountID string) error {
	return c.deleteJSON(ctx, "/stargate/relationships/"+url.PathEscape(accountID)+"/friends", nil, nil)
}

// BlockAccount blocks accountID, optionally for a duration ("30m", "1h",
// "24h", "7d", "30d") that degrades to degradeTo (0 keeps the block; pass
// RelationshipMuted for -50).
func (c *Client) BlockAccount(ctx context.Context, accountID, expiresIn string, degradeTo *int) error {
	body := map[string]any{}
	if expiresIn != "" {
		body["expires_in"] = expiresIn
	}
	if degradeTo != nil {
		body["degrade_to"] = *degradeTo
	}
	var payload any
	if len(body) > 0 {
		payload = body
	}
	return c.postJSON(ctx, "/stargate/relationships/"+url.PathEscape(accountID)+"/block", payload, nil)
}

// UnblockAccount removes a block on accountID.
func (c *Client) UnblockAccount(ctx context.Context, accountID string) error {
	return c.deleteJSON(ctx, "/stargate/relationships/"+url.PathEscape(accountID)+"/block", nil, nil)
}

// MuteAccount mutes accountID, optionally for a duration.
func (c *Client) MuteAccount(ctx context.Context, accountID, expiresIn string) error {
	var payload any
	if expiresIn != "" {
		payload = map[string]any{"expires_in": expiresIn}
	}
	return c.postJSON(ctx, "/stargate/relationships/"+url.PathEscape(accountID)+"/mute", payload, nil)
}

// UnmuteAccount removes a mute on accountID.
func (c *Client) UnmuteAccount(ctx context.Context, accountID string) error {
	return c.deleteJSON(ctx, "/stargate/relationships/"+url.PathEscape(accountID)+"/mute", nil, nil)
}

// AddCloseFriend marks accountID as a close friend.
func (c *Client) AddCloseFriend(ctx context.Context, accountID string) error {
	return c.postJSON(ctx, "/stargate/relationships/"+url.PathEscape(accountID)+"/close-friend", nil, nil)
}

// RemoveCloseFriend removes accountID from close friends.
func (c *Client) RemoveCloseFriend(ctx context.Context, accountID string) error {
	return c.deleteJSON(ctx, "/stargate/relationships/"+url.PathEscape(accountID)+"/close-friend", nil, nil)
}

// UpdateRelationshipAlias sets or clears the alias of a relationship.
func (c *Client) UpdateRelationshipAlias(ctx context.Context, accountID string, alias *string) error {
	payload := map[string]any{"alias": nil}
	if alias != nil {
		payload["alias"] = *alias
	}
	return c.patchJSON(ctx, "/stargate/relationships/"+url.PathEscape(accountID)+"/alias", payload, nil)
}

// AccountSearchPage is one page of account search results.
type AccountSearchPage struct {
	Accounts []Account
	Total    int
}

// SearchAccounts searches public accounts by name or nick.
func (c *Client) SearchAccounts(ctx context.Context, query string, offset, take int) (AccountSearchPage, error) {
	if take <= 0 {
		take = 20
	}
	params := url.Values{}
	params.Set("query", query)
	params.Set("offset", strconv.Itoa(max(offset, 0)))
	params.Set("take", strconv.Itoa(take))
	var accounts []Account
	total, err := c.getJSON(ctx, "/stargate/accounts/search", params, &accounts)
	if err != nil {
		return AccountSearchPage{}, err
	}
	return AccountSearchPage{Accounts: accounts, Total: total}, nil
}
