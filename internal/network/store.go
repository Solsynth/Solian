package network

import (
	"context"
	"net/url"
	"strconv"
	"time"
)

// SubscriptionDisplayConfig is a catalog tier's badge styling.
type SubscriptionDisplayConfig struct {
	Color     string `json:"color"`
	BadgeText string `json:"badge_text"`
}

// SubscriptionCatalog is one sellable membership tier.
type SubscriptionCatalog struct {
	Identifier            string                     `json:"identifier"`
	GroupIdentifier       string                     `json:"group_identifier"`
	DisplayName           string                     `json:"display_name"`
	Currency              string                     `json:"currency"`
	BasePrice             int                        `json:"base_price"`
	PerkLevel             int                        `json:"perk_level"`
	MinimumAccountLevel   int                        `json:"minimum_account_level"`
	ExperienceMultiplier  float64                    `json:"experience_multiplier"`
	GoldenPointReward     int                        `json:"golden_point_reward"`
	DisplayConfig         *SubscriptionDisplayConfig `json:"display_config"`
	AllowedPaymentMethods []string                   `json:"allowed_payment_methods"`
}

// SubscriptionGroupCatalog is the catalog of a subscription group.
type SubscriptionGroupCatalog struct {
	GroupIdentifier string                     `json:"group_identifier"`
	DisplayName     string                     `json:"display_name"`
	MaxPerkLevel    int                        `json:"max_perk_level"`
	DisplayConfig   *SubscriptionDisplayConfig `json:"display_config"`
	Items           []SubscriptionCatalog      `json:"items"`
}

// WalletSubscription is one membership subscription.
type WalletSubscription struct {
	ID                  string         `json:"id"`
	Identifier          string         `json:"identifier"`
	GroupIdentifier     *string        `json:"group_identifier"`
	BegunAt             time.Time      `json:"begun_at"`
	EndedAt             *time.Time     `json:"ended_at"`
	RenewalAt           *time.Time     `json:"renewal_at"`
	IsActive            bool           `json:"is_active"`
	IsAvailable         bool           `json:"is_available"`
	IsPendingActivation bool           `json:"is_pending_activation"`
	IsFreeTrial         bool           `json:"is_free_trial"`
	Status              int            `json:"status"`
	PaymentMethod       *string        `json:"payment_method"`
	PaymentDetails      map[string]any `json:"payment_details"`
	BasePrice           *float64       `json:"base_price"`
	FinalPrice          *float64       `json:"final_price"`
	AccountID           string         `json:"account_id"`
	CreatedAt           time.Time      `json:"created_at"`
	UpdatedAt           time.Time      `json:"updated_at"`
}

// ActiveSubscription pairs a subscription with its catalog definition.
type ActiveSubscription struct {
	Subscription WalletSubscription  `json:"subscription"`
	Definition   SubscriptionCatalog `json:"definition"`
}

// SubscriptionGroup is the membership group with current and queued
// subscriptions.
type SubscriptionGroup struct {
	GroupIdentifier string                   `json:"group_identifier"`
	Catalog         SubscriptionGroupCatalog `json:"catalog"`
	Current         *ActiveSubscription      `json:"current"`
	Next            *ActiveSubscription      `json:"next"`
	Subscriptions   []ActiveSubscription     `json:"subscriptions"`
}

// WalletGift is one subscription gift.
type WalletGift struct {
	ID                     string              `json:"id"`
	GiftCode               string              `json:"gift_code"`
	SubscriptionIdentifier string              `json:"subscription_identifier"`
	RecipientID            *string             `json:"recipient_id"`
	Recipient              *Account            `json:"recipient"`
	GifterID               string              `json:"gifter_id"`
	Gifter                 *Account            `json:"gifter"`
	RedeemerID             *string             `json:"redeemer_id"`
	Redeemer               *Account            `json:"redeemer"`
	Message                *string             `json:"message"`
	Status                 int                 `json:"status"`
	RedeemedAt             *time.Time          `json:"redeemed_at"`
	ExpiredAt              *time.Time          `json:"expired_at"`
	SubscriptionID         *string             `json:"subscription_id"`
	Subscription           *WalletSubscription `json:"subscription"`
	CreatedAt              time.Time           `json:"created_at"`
	UpdatedAt              time.Time           `json:"updated_at"`
}

// BillingOrder is one order in a billing record.
type BillingOrder struct {
	ID                string  `json:"id"`
	Status            int     `json:"status"`
	Currency          string  `json:"currency"`
	Amount            float64 `json:"amount"`
	ProductIdentifier *string `json:"product_identifier"`
}

// BillingSubscription is one subscription in a billing record.
type BillingSubscription struct {
	ID              string   `json:"id"`
	Identifier      string   `json:"identifier"`
	GroupIdentifier *string  `json:"group_identifier"`
	IsActive        bool     `json:"is_active"`
	IsFreeTrial     bool     `json:"is_free_trial"`
	Status          int      `json:"status"`
	PaymentMethod   *string  `json:"payment_method"`
	BasePrice       *float64 `json:"base_price"`
}

// BillingRecord is one purchase record under the store's Billing view.
type BillingRecord struct {
	ID                string                `json:"id"`
	Provider          string                `json:"provider"`
	ExternalID        string                `json:"external_id"`
	ProductIdentifier *string               `json:"product_identifier"`
	BegunAt           time.Time             `json:"begun_at"`
	IsTesting         bool                  `json:"is_testing"`
	Orders            []BillingOrder        `json:"orders"`
	Subscriptions     []BillingSubscription `json:"subscriptions"`
	CreatedAt         time.Time             `json:"created_at"`
}

// GiftCheckResult is the pre-redeem check for a gift code.
type GiftCheckResult struct {
	CanRedeem bool `json:"can_redeem"`
	Error     any  `json:"error"`
}

// PurchaseGiftRequest buys a gift for a recipient or as a shareable code.
type PurchaseGiftRequest struct {
	SubscriptionIdentifier string
	RecipientID            string
	Message                string
}

// GetSubscriptionGroup fetches one subscription group catalog and the
// signed-in account's subscriptions.
func (c *Client) GetSubscriptionGroup(ctx context.Context, group string) (SubscriptionGroup, error) {
	var out SubscriptionGroup
	if _, err := c.getJSON(ctx, "/stargate/subscriptions/groups/"+url.PathEscape(group), nil, &out); err != nil {
		return SubscriptionGroup{}, err
	}
	return out, nil
}

// CreateSubscription starts a subscription purchase for a tier.
func (c *Client) CreateSubscription(ctx context.Context, identifier string, days int) (WalletSubscription, error) {
	if days <= 0 {
		days = 30
	}
	body := map[string]any{
		"identifier":          identifier,
		"cycle_duration_days": days,
		"payment_details":     map[string]any{"currency": "points"},
	}
	var out WalletSubscription
	if err := c.postJSON(ctx, "/stargate/subscriptions", body, &out); err != nil {
		return WalletSubscription{}, err
	}
	return out, nil
}

// CreateSubscriptionOrder creates the wallet order for a pending
// subscription.
func (c *Client) CreateSubscriptionOrder(ctx context.Context, subscriptionID string) (WalletOrder, error) {
	var out WalletOrder
	if err := c.postJSON(ctx, "/stargate/subscriptions/"+url.PathEscape(subscriptionID)+"/order", nil, &out); err != nil {
		return WalletOrder{}, err
	}
	return out, nil
}

// CancelSubscription cancels a membership subscription.
func (c *Client) CancelSubscription(ctx context.Context, id string) error {
	return c.postJSON(ctx, "/stargate/subscriptions/"+url.PathEscape(id)+"/cancel", nil, nil)
}

// ActivateSubscription switches the group's active subscription to one of
// the queued subscriptions.
func (c *Client) ActivateSubscription(ctx context.Context, group, subscriptionID string) error {
	return c.postJSON(ctx, "/stargate/subscriptions/groups/"+url.PathEscape(group)+"/activate", map[string]any{
		"subscription_id": subscriptionID,
	}, nil)
}

// ListSentGifts lists gifts purchased by the account.
func (c *Client) ListSentGifts(ctx context.Context, offset, take int) ([]WalletGift, error) {
	params := url.Values{}
	params.Set("offset", strconv.Itoa(max(offset, 0)))
	params.Set("take", strconv.Itoa(max(take, 1)))
	var out []WalletGift
	if _, err := c.getJSON(ctx, "/stargate/subscriptions/gifts/sent", params, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// ListReceivedGifts lists gifts received by the account.
func (c *Client) ListReceivedGifts(ctx context.Context, offset, take int) ([]WalletGift, error) {
	params := url.Values{}
	params.Set("offset", strconv.Itoa(max(offset, 0)))
	params.Set("take", strconv.Itoa(max(take, 1)))
	var out []WalletGift
	if _, err := c.getJSON(ctx, "/stargate/subscriptions/gifts/received", params, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// GetGift fetches one gift by ID.
func (c *Client) GetGift(ctx context.Context, id string) (WalletGift, error) {
	var out WalletGift
	if _, err := c.getJSON(ctx, "/stargate/subscriptions/gifts/"+url.PathEscape(id), nil, &out); err != nil {
		return WalletGift{}, err
	}
	return out, nil
}

// PurchaseGift creates a gift (paid through the returned order).
func (c *Client) PurchaseGift(ctx context.Context, req PurchaseGiftRequest) (WalletGift, error) {
	body := map[string]any{
		"subscription_identifier":    req.SubscriptionIdentifier,
		"payment_method":             "solian.wallet",
		"payment_details":            map[string]any{"currency": "golds"},
		"gift_duration_days":         30,
		"subscription_duration_days": 30,
	}
	if req.RecipientID != "" {
		body["recipient_id"] = req.RecipientID
	}
	if req.Message != "" {
		body["message"] = req.Message
	}
	var out WalletGift
	if err := c.postJSON(ctx, "/stargate/subscriptions/gifts/purchase", body, &out); err != nil {
		return WalletGift{}, err
	}
	return out, nil
}

// CreateGiftOrder creates the wallet order for a pending gift.
func (c *Client) CreateGiftOrder(ctx context.Context, giftID string) (WalletOrder, error) {
	var out WalletOrder
	if err := c.postJSON(ctx, "/stargate/subscriptions/gifts/"+url.PathEscape(giftID)+"/order", nil, &out); err != nil {
		return WalletOrder{}, err
	}
	return out, nil
}

// CancelGift cancels a sent gift.
func (c *Client) CancelGift(ctx context.Context, id string) error {
	return c.postJSON(ctx, "/stargate/subscriptions/gifts/"+url.PathEscape(id)+"/cancel", nil, nil)
}

// CheckGift checks whether a gift code can be redeemed.
func (c *Client) CheckGift(ctx context.Context, code string) (GiftCheckResult, error) {
	var out GiftCheckResult
	if _, err := c.getJSON(ctx, "/stargate/subscriptions/gifts/check/"+url.PathEscape(code), nil, &out); err != nil {
		return GiftCheckResult{}, err
	}
	return out, nil
}

// RedeemGift redeems a gift code.
func (c *Client) RedeemGift(ctx context.Context, code string) error {
	return c.postJSON(ctx, "/stargate/subscriptions/gifts/redeem", map[string]any{"gift_code": code}, nil)
}

// ListBillingRecords lists the store's billing records.
func (c *Client) ListBillingRecords(ctx context.Context, offset, take int) ([]BillingRecord, int, error) {
	params := url.Values{}
	params.Set("offset", strconv.Itoa(max(offset, 0)))
	params.Set("take", strconv.Itoa(max(take, 1)))
	var out []BillingRecord
	total, err := c.getJSON(ctx, "/stargate/subscriptions/billing", params, &out)
	if err != nil {
		return nil, 0, err
	}
	return out, total, nil
}
