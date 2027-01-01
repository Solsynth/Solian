package network

import (
	"context"
	"net/url"
)

// WalletPinStatus reports whether the account has a payment PIN and whether
// a payment needs it validated.
type WalletPinStatus struct {
	HasPin             bool `json:"has_pin"`
	ValidationRequired bool `json:"validation_required"`
}

// GetWalletPinStatus fetches the account's payment PIN requirement.
func (c *Client) GetWalletPinStatus(ctx context.Context) (WalletPinStatus, error) {
	var st WalletPinStatus
	if _, err := c.getJSON(ctx, "/stargate/accounts/me/pin-status", nil, &st); err != nil {
		return WalletPinStatus{}, err
	}
	return st, nil
}

// PayOrder pays a wallet order with the payment PIN (when required) and an
// optional payer wallet.
func (c *Client) PayOrder(ctx context.Context, orderID, pin, payerWalletID string) (WalletOrder, error) {
	body := map[string]any{}
	if pin != "" {
		body["pin_code"] = pin
	}
	if payerWalletID != "" {
		body["payer_wallet_id"] = payerWalletID
	}
	var order WalletOrder
	if err := c.postJSON(ctx, "/stargate/orders/"+url.PathEscape(orderID)+"/pay", body, &order); err != nil {
		return WalletOrder{}, err
	}
	return order, nil
}
