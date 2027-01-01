package network

import (
	"context"
	"net/url"
	"strings"
	"time"
)

// OrderStatus values mirror the Stargate OrderStatus enum (serialized as
// integers): 0 unpaid, 1 paid, 2 cancelled, 3 finished, 4 expired.
const (
	OrderStatusUnpaid    = 0
	OrderStatusPaid      = 1
	OrderStatusCancelled = 2
	OrderStatusFinished  = 3
	OrderStatusExpired   = 4
)

// OrderItem is one line item of a wallet order (SnWalletOrderItem).
type OrderItem struct {
	ID                string     `json:"id"`
	OrderID           string     `json:"order_id"`
	ProductIdentifier string     `json:"product_identifier"`
	Quantity          int        `json:"quantity"`
	UnitPrice         float64    `json:"unit_price"`
	Currency          string     `json:"currency"`
	CreatedAt         time.Time  `json:"created_at"`
	UpdatedAt         *time.Time `json:"updated_at"`
	DeletedAt         *time.Time `json:"deleted_at"`
}

// OrderApp is the Develop app embedded in an order response.
type OrderApp struct {
	ID          string `json:"id"`
	Slug        string `json:"slug"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Picture     *File  `json:"picture"`
}

// OrderDeveloper is the developer (publisher) embedded in an order response.
type OrderDeveloper struct {
	ID            string `json:"id"`
	PublisherID   string `json:"publisher_id"`
	PublisherName string `json:"publisher_name"`
}

// OrderTransaction is the wallet ledger entry linked to an order. The order
// detail page shows its confirmed_at as the paid time; the full transaction
// shape lives in Transaction.
type OrderTransaction struct {
	ID          string     `json:"id"`
	Status      int        `json:"status"`
	Currency    string     `json:"currency"`
	Amount      float64    `json:"amount"`
	FrozenAt    *time.Time `json:"frozen_at"`
	ConfirmedAt *time.Time `json:"confirmed_at"`
	CreatedAt   time.Time  `json:"created_at"`
}

// OrderDetail is one wallet order from GET /stargate/orders/mine/{id}:
// WalletOrder plus the line items, product, app/developer and linked
// transaction the server includes on the order wire shape.
type OrderDetail struct {
	WalletOrder
	ProductIdentifier string            `json:"product_identifier"`
	Items             []OrderItem       `json:"items"`
	App               *OrderApp         `json:"app"`
	Developer         *OrderDeveloper   `json:"developer"`
	IsSystemApp       bool              `json:"is_system_app"`
	Transaction       *OrderTransaction `json:"transaction"`
	DeletedAt         *time.Time        `json:"deleted_at"`
	GiftCode          string            `json:"gift_code"`
	RedeemCode        string            `json:"redeem_code"`
}

// GetMyOrder fetches one order belonging to the signed-in account's wallets.
func (c *Client) GetMyOrder(ctx context.Context, id string) (OrderDetail, error) {
	var order OrderDetail
	if _, err := c.getJSON(ctx, "/stargate/orders/mine/"+url.PathEscape(id), nil, &order); err != nil {
		return OrderDetail{}, err
	}
	return order, nil
}

// IsPayable reports whether the order can be paid now: it is unpaid and has
// not passed its expiry.
func (o OrderDetail) IsPayable(now time.Time) bool {
	if o.Status != OrderStatusUnpaid {
		return false
	}
	return o.ExpiredAt == nil || o.ExpiredAt.After(now)
}

// PaidAt returns the payment confirmation time from the linked transaction,
// falling back to updated_at once the order is paid or finished.
func (o OrderDetail) PaidAt() *time.Time {
	if o.Transaction != nil && o.Transaction.ConfirmedAt != nil {
		return o.Transaction.ConfirmedAt
	}
	if o.Status == OrderStatusPaid || o.Status == OrderStatusFinished {
		return o.UpdatedAt
	}
	return nil
}

// GiftCodeValue returns the gift code carried by the payload, either as the
// top-level gift_code field or in order metadata.
func (o OrderDetail) GiftCodeValue() string {
	if code := strings.TrimSpace(o.GiftCode); code != "" {
		return code
	}
	return orderMetaCode(o.Meta, "gift_code", "giftCode")
}

// RedeemCodeValue returns a redemption/voucher code carried by the order
// metadata, if any.
func (o OrderDetail) RedeemCodeValue() string {
	if code := strings.TrimSpace(o.RedeemCode); code != "" {
		return code
	}
	return orderMetaCode(o.Meta,
		"redeem_code", "redeemCode", "redemption_code",
		"voucher_code", "coupon_code", "promo_code",
	)
}

// PaymentMethods lists the payment method identifiers the order payload
// names, from meta.allowed_payment_methods, meta.payment_method, or the
// app_subscription / payment_details tables.
func (o OrderDetail) PaymentMethods() []string {
	if len(o.Meta) == 0 {
		return nil
	}
	seen := map[string]bool{}
	out := make([]string, 0, 2)
	add := func(method string) {
		method = strings.TrimSpace(method)
		if method == "" || seen[method] {
			return
		}
		seen[method] = true
		out = append(out, method)
	}
	switch v := o.Meta["allowed_payment_methods"].(type) {
	case []any:
		for _, item := range v {
			if s, ok := item.(string); ok {
				add(s)
			}
		}
	case []string:
		for _, item := range v {
			add(item)
		}
	}
	if s, ok := o.Meta["payment_method"].(string); ok {
		add(s)
	}
	for _, key := range []string{"app_subscription", "payment_details"} {
		if table, ok := o.Meta[key].(map[string]any); ok {
			if s, ok := table["payment_method"].(string); ok {
				add(s)
			}
			if s, ok := table["method"].(string); ok {
				add(s)
			}
		}
	}
	return out
}

// orderMetaCode looks a code up in order metadata, including the nested
// gift/fulfillment/payment_details tables some orders carry.
func orderMetaCode(meta map[string]any, keys ...string) string {
	if len(meta) == 0 {
		return ""
	}
	for _, key := range keys {
		if s, ok := meta[key].(string); ok {
			if code := strings.TrimSpace(s); code != "" {
				return code
			}
		}
	}
	for _, tableKey := range []string{"gift", "fulfillment", "payment_details"} {
		table, ok := meta[tableKey].(map[string]any)
		if !ok {
			continue
		}
		for _, key := range keys {
			if s, ok := table[key].(string); ok {
				if code := strings.TrimSpace(s); code != "" {
					return code
				}
			}
		}
	}
	return ""
}
