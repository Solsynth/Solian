package network

import (
	"context"
	"time"
)

// NameChangeCardOrder is returned when buying a name change card.
type NameChangeCardOrder struct {
	PurchaseID string  `json:"purchase_id"`
	OrderID    string  `json:"order_id"`
	Amount     float64 `json:"amount"`
}

// NameChangeCardPurchase is one name change card acquisition.
type NameChangeCardPurchase struct {
	ID          string     `json:"id"`
	AccountID   string     `json:"account_id"`
	OrderID     string     `json:"order_id"`
	Amount      float64    `json:"amount"`
	FulfilledAt *time.Time `json:"fulfilled_at"`
	ConsumedAt  *time.Time `json:"consumed_at"`
	TargetType  *string    `json:"target_type"`
	TargetID    *string    `json:"target_id"`
	OldName     *string    `json:"old_name"`
	NewName     *string    `json:"new_name"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
}

func (p NameChangeCardPurchase) Fulfilled() bool { return p.FulfilledAt != nil }
func (p NameChangeCardPurchase) Consumed() bool  { return p.ConsumedAt != nil }

// ListNameChangeCards lists the signed-in account's name change cards.
func (c *Client) ListNameChangeCards(ctx context.Context) ([]NameChangeCardPurchase, error) {
	var out []NameChangeCardPurchase
	if _, err := c.getJSON(ctx, "/stargate/accounts/me/name-change-card", nil, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// OrderNameChangeCard creates the wallet order for a name change card.
func (c *Client) OrderNameChangeCard(ctx context.Context) (NameChangeCardOrder, error) {
	var out NameChangeCardOrder
	if err := c.postJSON(ctx, "/stargate/accounts/me/name-change-card/order", nil, &out); err != nil {
		return NameChangeCardOrder{}, err
	}
	return out, nil
}

// UseNameChangeCard spends a fulfilled card to rename an account, realm, or
// publisher.
func (c *Client) UseNameChangeCard(ctx context.Context, target, targetID, newName string) (NameChangeCardPurchase, error) {
	body := map[string]any{"target": target, "new_name": newName}
	if targetID != "" {
		body["target_id"] = targetID
	}
	var out NameChangeCardPurchase
	if err := c.postJSON(ctx, "/stargate/accounts/me/name-change-card/use", body, &out); err != nil {
		return NameChangeCardPurchase{}, err
	}
	return out, nil
}
