package network

import (
	"context"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// realmAPIPath is Stargate's realm surface. Blade rewrites the public
// /stargate/realms/... prefix onto Stargate's /api/realms/... routes, the same
// paths RealmsApi uses in the Dart SDK.
const realmAPIPath = "/stargate/realms"

// realmPath returns the realm base path with the slug escaped.
func realmPath(slug string) string {
	return realmAPIPath + "/" + url.PathEscape(slug)
}

// RealmUpdateRequest is the PATCH /stargate/realms/{slug} payload. Nil fields
// are left untouched by the server; pointers to empty strings clear text
// fields, and picture_id/background_id replace the artwork file reference.
type RealmUpdateRequest struct {
	Slug         *string `json:"slug,omitempty"`
	Name         *string `json:"name,omitempty"`
	Description  *string `json:"description,omitempty"`
	PictureID    *string `json:"picture_id,omitempty"`
	BackgroundID *string `json:"background_id,omitempty"`
	IsCommunity  *bool   `json:"is_community,omitempty"`
	IsPublic     *bool   `json:"is_public,omitempty"`
}

// RealmMemberDetail is one member row as the management views read it: the
// base SnRealmMember fields plus the label assignment and progression fields
// the server includes on every member payload.
type RealmMemberDetail struct {
	RealmMember
	RealmID    string     `json:"realm_id"`
	LabelID    *string    `json:"label_id"`
	Experience int        `json:"experience"`
	Level      int        `json:"level"`
	JoinedAt   *time.Time `json:"joined_at"`
}

// RealmMemberQuery selects one page of realm members. AccountName fuzzily
// matches account names and LabelID filters by label assignment; WithStatus
// orders online members first.
type RealmMemberQuery struct {
	Offset      int
	Take        int
	AccountName string
	LabelID     string
	WithStatus  bool
}

// RealmMemberPage is one response of QueryRealmMembers.
type RealmMemberPage struct {
	Members []RealmMemberDetail
	Total   int
}

// RealmLabelRequest is the create/update label payload. Name is required by
// the server on both create and update (PATCH replaces the label text).
type RealmLabelRequest struct {
	Name        string  `json:"name"`
	Description *string `json:"description,omitempty"`
	Color       *string `json:"color,omitempty"`
	Icon        *string `json:"icon,omitempty"`
}

// RealmMemberLabelRequest is the PATCH /members/{accountId}/label payload. A
// nil LabelID removes the member's label.
type RealmMemberLabelRequest struct {
	LabelID *string `json:"label_id"`
}

// RealmBoostOrder is the POST /{slug}/boosts response: the wallet order that
// pays for the boost shares.
type RealmBoostOrder struct {
	OrderID  string  `json:"order_id"`
	Shares   int     `json:"shares"`
	Currency string  `json:"currency"`
	Amount   float64 `json:"amount"`
}

// RealmBoostLeader is one row of GET /{slug}/boosts/leaderboard.
type RealmBoostLeader struct {
	AccountID     string     `json:"account_id"`
	Account       *Account   `json:"account"`
	AmountGolds   float64    `json:"amount_golds"`
	AmountPoints  float64    `json:"amount_points"`
	Shares        float64    `json:"shares"`
	Boosts        int64      `json:"boosts"`
	LastBoostedAt *time.Time `json:"last_boosted_at"`
}

// UpdateRealm updates a realm's metadata (name, description, slug, visibility
// and artwork file ids). It returns the saved realm.
func (c *Client) UpdateRealm(ctx context.Context, slug string, req RealmUpdateRequest) (Realm, error) {
	var realm Realm
	if err := c.patchJSON(ctx, realmPath(slug), req, &realm); err != nil {
		return Realm{}, err
	}
	return realm, nil
}

// DeleteRealm deletes a realm. Only the realm owner may call it.
func (c *Client) DeleteRealm(ctx context.Context, slug string) error {
	return c.deleteJSON(ctx, realmPath(slug), nil, nil)
}

// QueryRealmMembers lists a page of realm members with the management
// filters (account name search, label, live-status ordering).
func (c *Client) QueryRealmMembers(ctx context.Context, slug string, q RealmMemberQuery) (RealmMemberPage, error) {
	take := q.Take
	if take <= 0 {
		take = 50
	}
	params := url.Values{}
	params.Set("offset", strconv.Itoa(max(q.Offset, 0)))
	params.Set("take", strconv.Itoa(take))
	params.Set("withStatus", strconv.FormatBool(q.WithStatus))
	if name := strings.TrimSpace(q.AccountName); name != "" {
		params.Set("accountName", name)
	}
	if labelID := strings.TrimSpace(q.LabelID); labelID != "" {
		params.Set("labelId", labelID)
	}
	var members []RealmMemberDetail
	total, err := c.getJSON(ctx, realmPath(slug)+"/members", params, &members)
	if err != nil {
		return RealmMemberPage{}, err
	}
	return RealmMemberPage{Members: members, Total: total}, nil
}

// UpdateRealmMemberRole sets a member's role. The server binds the body as a
// bare integer (0 member, 50 moderator; 100 owner cannot be assigned).
func (c *Client) UpdateRealmMemberRole(ctx context.Context, slug, accountID string, role int) (RealmMember, error) {
	var member RealmMember
	path := realmPath(slug) + "/members/" + url.PathEscape(accountID) + "/role"
	if err := c.patchJSON(ctx, path, role, &member); err != nil {
		return RealmMember{}, err
	}
	return member, nil
}

// RemoveRealmMember kicks a member out of a realm. The route's :memberId is
// the member's account id.
func (c *Client) RemoveRealmMember(ctx context.Context, slug, accountID string) error {
	return c.deleteJSON(ctx, realmPath(slug)+"/members/"+url.PathEscape(accountID), nil, nil)
}

// UpdateRealmMemberLabel assigns a label to a member, or clears it when
// labelID is nil. It returns the member with its realm attached.
func (c *Client) UpdateRealmMemberLabel(ctx context.Context, slug, accountID string, labelID *string) (RealmMemberDetail, error) {
	var member RealmMemberDetail
	path := realmPath(slug) + "/members/" + url.PathEscape(accountID) + "/label"
	if err := c.patchJSON(ctx, path, RealmMemberLabelRequest{LabelID: labelID}, &member); err != nil {
		return RealmMemberDetail{}, err
	}
	return member, nil
}

// CreateRealmLabel creates a label inside a realm.
func (c *Client) CreateRealmLabel(ctx context.Context, slug string, req RealmLabelRequest) (RealmLabel, error) {
	var label RealmLabel
	if err := c.postJSON(ctx, realmPath(slug)+"/labels", req, &label); err != nil {
		return RealmLabel{}, err
	}
	return label, nil
}

// UpdateRealmLabel replaces a label's name, description, color and icon.
func (c *Client) UpdateRealmLabel(ctx context.Context, slug, labelID string, req RealmLabelRequest) (RealmLabel, error) {
	var label RealmLabel
	path := realmPath(slug) + "/labels/" + url.PathEscape(labelID)
	if err := c.patchJSON(ctx, path, req, &label); err != nil {
		return RealmLabel{}, err
	}
	return label, nil
}

// DeleteRealmLabel removes a label from a realm.
func (c *Client) DeleteRealmLabel(ctx context.Context, slug, labelID string) error {
	return c.deleteJSON(ctx, realmPath(slug)+"/labels/"+url.PathEscape(labelID), nil, nil)
}

// BoostRealm opens a wallet order that boosts a realm by shares in currency
// ("golds" or "points"; empty uses the realm's default currency).
func (c *Client) BoostRealm(ctx context.Context, slug string, shares int, currency string) (RealmBoostOrder, error) {
	payload := struct {
		Shares   int    `json:"shares"`
		Currency string `json:"currency,omitempty"`
	}{Shares: shares, Currency: strings.TrimSpace(currency)}
	var order RealmBoostOrder
	if err := c.postJSON(ctx, realmPath(slug)+"/boosts", payload, &order); err != nil {
		return RealmBoostOrder{}, err
	}
	return order, nil
}

// ListRealmBoostLeaderboard fetches the top boosters of a realm.
func (c *Client) ListRealmBoostLeaderboard(ctx context.Context, slug string, take int) ([]RealmBoostLeader, error) {
	if take <= 0 {
		take = 20
	}
	params := url.Values{}
	params.Set("take", strconv.Itoa(take))
	var rows []RealmBoostLeader
	if _, err := c.getJSON(ctx, realmPath(slug)+"/boosts/leaderboard", params, &rows); err != nil {
		return nil, err
	}
	return rows, nil
}

// ListRealmChatRooms lists the chat rooms attached to a realm.
func (c *Client) ListRealmChatRooms(ctx context.Context, slug string) ([]ChatRoom, error) {
	var rooms []ChatRoom
	path := "/messager/realms/" + url.PathEscape(slug) + "/chat"
	if _, err := c.getJSON(ctx, path, nil, &rooms); err != nil {
		return nil, err
	}
	return rooms, nil
}
