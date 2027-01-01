package network

import "context"

// PublishingSettings is the account's default publisher selection.
type PublishingSettings struct {
	ID                          string     `json:"id"`
	AccountID                   string     `json:"account_id"`
	DefaultPostingPublisherID   *string    `json:"default_posting_publisher_id"`
	DefaultReplyPublisherID     *string    `json:"default_reply_publisher_id"`
	DefaultFediversePublisherID *string    `json:"default_fediverse_publisher_id"`
	DefaultPostingPublisher     *Publisher `json:"default_posting_publisher"`
	DefaultReplyPublisher       *Publisher `json:"default_reply_publisher"`
	DefaultFediversePublisher   *Publisher `json:"default_fediverse_publisher"`
}

// GetPublishingSettings fetches the account's default publishing settings.
func (c *Client) GetPublishingSettings(ctx context.Context) (PublishingSettings, error) {
	var out PublishingSettings
	if _, err := c.getJSON(ctx, "/sphere/account/publishing", nil, &out); err != nil {
		return PublishingSettings{}, err
	}
	return out, nil
}

// UpdatePublishingSettings updates the provided default publisher selections;
// nil fields stay untouched on the server.
func (c *Client) UpdatePublishingSettings(ctx context.Context, postingID, replyID, fediverseID *string) (PublishingSettings, error) {
	body := map[string]any{}
	if postingID != nil {
		body["default_posting_publisher_id"] = *postingID
	}
	if replyID != nil {
		body["default_reply_publisher_id"] = *replyID
	}
	if fediverseID != nil {
		body["default_fediverse_publisher_id"] = *fediverseID
	}
	var out PublishingSettings
	if err := c.patchJSON(ctx, "/sphere/account/publishing", body, &out); err != nil {
		return PublishingSettings{}, err
	}
	return out, nil
}
