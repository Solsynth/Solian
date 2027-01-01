package network

import (
	"context"
	"errors"
)

// GetMyAccountBoard fetches the signed-in account's editable profile board.
func (c *Client) GetMyAccountBoard(ctx context.Context) ([]AccountBoardItem, error) {
	var items []AccountBoardItem
	if _, err := c.getJSON(ctx, "/stargate/accounts/me/board", nil, &items); err != nil {
		return nil, err
	}
	return items, nil
}

// UpdateMyAccountBoard replaces the signed-in account's profile board.
func (c *Client) UpdateMyAccountBoard(ctx context.Context, items []AccountBoardItem) error {
	if items == nil {
		return errors.New("board items are required")
	}
	payload := make([]map[string]any, 0, len(items))
	for i, item := range items {
		entry := map[string]any{
			"order":      i,
			"kind":       item.Kind,
			"is_enabled": item.IsEnabled,
			"payload":    item.Payload,
		}
		if item.ID != "" {
			entry["id"] = item.ID
		}
		if item.WidgetKey != "" {
			entry["widget_key"] = item.WidgetKey
		}
		if item.CustomAppID != nil && *item.CustomAppID != "" {
			entry["custom_app_id"] = *item.CustomAppID
		}
		if item.CustomAppWidgetKey != nil && *item.CustomAppWidgetKey != "" {
			entry["custom_app_widget_key"] = *item.CustomAppWidgetKey
		}
		payload = append(payload, entry)
	}
	return c.putJSON(ctx, "/stargate/accounts/me/board", payload, nil)
}
