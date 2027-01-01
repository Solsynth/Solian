package network

import (
	"context"
	"net/url"
	"strconv"
	"time"
)

// AffiliationSpell is a tracking code or registration invitation
// (SnAffiliationSpell). Type 0 is a registration invite.
type AffiliationSpell struct {
	ID         string         `json:"id"`
	Spell      string         `json:"spell"`
	Type       int            `json:"type"`
	ExpiresAt  *time.Time     `json:"expires_at"`
	AffectedAt *time.Time     `json:"affected_at"`
	Meta       map[string]any `json:"meta"`
	AccountID  *string        `json:"account_id"`
	CreatedAt  time.Time      `json:"created_at"`
	UpdatedAt  time.Time      `json:"updated_at"`
	DeletedAt  *time.Time     `json:"deleted_at"`
}

// MaxUsages returns meta.max_usages, or nil for unlimited.
func (s AffiliationSpell) MaxUsages() *int {
	v, ok := s.Meta["max_usages"]
	if !ok {
		return nil
	}
	switch n := v.(type) {
	case float64:
		i := int(n)
		return &i
	case int:
		i := n
		return &i
	}
	return nil
}

// SkipTests reports whether activating with this spell skips onboarding
// tests; defaults to true.
func (s AffiliationSpell) SkipTests() bool {
	if v, ok := s.Meta["skip_tests"].(bool); ok {
		return v
	}
	return true
}

// IsRegistrationInvite reports whether the spell is a registration invite.
func (s AffiliationSpell) IsRegistrationInvite() bool { return s.Type == 0 }

// AffiliationResult is one recorded conversion of a tracking spell.
type AffiliationResult struct {
	ID                 string     `json:"id"`
	ResourceIdentifier string     `json:"resource_identifier"`
	SpellID            string     `json:"spell_id"`
	CreatedAt          time.Time  `json:"created_at"`
	UpdatedAt          time.Time  `json:"updated_at"`
	DeletedAt          *time.Time `json:"deleted_at"`
}

// AffiliationPurchase is the order created by purchasing an invite.
type AffiliationPurchase struct {
	PurchaseID string  `json:"purchase_id"`
	OrderID    string  `json:"order_id"`
	Amount     float64 `json:"amount"`
}

// ListAffiliationSpells lists the signed-in account's spells.
func (c *Client) ListAffiliationSpells(ctx context.Context, order string, desc bool, offset, take int) ([]AffiliationSpell, int, error) {
	if order == "" {
		order = "date"
	}
	if take <= 0 {
		take = 20
	}
	params := url.Values{}
	params.Set("order", order)
	params.Set("desc", strconv.FormatBool(desc))
	params.Set("offset", strconv.Itoa(max(offset, 0)))
	params.Set("take", strconv.Itoa(take))
	var items []AffiliationSpell
	total, err := c.getJSON(ctx, "/stargate/affiliations", params, &items)
	if err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

// GetAffiliationSpell fetches one spell by ID.
func (c *Client) GetAffiliationSpell(ctx context.Context, id string) (AffiliationSpell, error) {
	var spell AffiliationSpell
	if _, err := c.getJSON(ctx, "/stargate/affiliations/"+url.PathEscape(id), nil, &spell); err != nil {
		return AffiliationSpell{}, err
	}
	return spell, nil
}

// ListAffiliationResults lists the conversions recorded for a spell.
func (c *Client) ListAffiliationResults(ctx context.Context, id string, desc bool, offset, take int) ([]AffiliationResult, int, error) {
	if take <= 0 {
		take = 20
	}
	params := url.Values{}
	params.Set("desc", strconv.FormatBool(desc))
	params.Set("offset", strconv.Itoa(max(offset, 0)))
	params.Set("take", strconv.Itoa(take))
	var items []AffiliationResult
	total, err := c.getJSON(ctx, "/stargate/affiliations/"+url.PathEscape(id)+"/results", params, &items)
	if err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

// CreateAffiliationSpell creates a tracking spell (requires
// affiliations.manage).
func (c *Client) CreateAffiliationSpell(ctx context.Context, spell string, maxUsages *int, skipTests bool) (AffiliationSpell, error) {
	body := map[string]any{"skip_tests": skipTests}
	if spell != "" {
		body["spell"] = spell
	}
	if maxUsages != nil {
		body["max_usages"] = *maxUsages
	}
	var out AffiliationSpell
	if err := c.postJSON(ctx, "/stargate/affiliations", body, &out); err != nil {
		return AffiliationSpell{}, err
	}
	return out, nil
}

// DeleteAffiliationSpell deletes a spell.
func (c *Client) DeleteAffiliationSpell(ctx context.Context, id string) error {
	return c.deleteJSON(ctx, "/stargate/affiliations/"+url.PathEscape(id), nil, nil)
}

// PurchaseAffiliationSpell creates the wallet order for a registration
// invite.
func (c *Client) PurchaseAffiliationSpell(ctx context.Context) (AffiliationPurchase, error) {
	var out AffiliationPurchase
	if err := c.postJSON(ctx, "/stargate/affiliations/purchase", nil, &out); err != nil {
		return AffiliationPurchase{}, err
	}
	return out, nil
}

// GetWalletOrder fetches one wallet order.
func (c *Client) GetWalletOrder(ctx context.Context, id string) (WalletOrder, error) {
	var order WalletOrder
	if _, err := c.getJSON(ctx, "/stargate/orders/"+url.PathEscape(id), nil, &order); err != nil {
		return WalletOrder{}, err
	}
	return order, nil
}
