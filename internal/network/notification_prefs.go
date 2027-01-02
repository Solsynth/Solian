package network

import (
	"context"
	"net/url"
	"time"
)

// NotificationPreference is one topic's delivery preference (0 normal,
// 1 silent, 2 reject).
type NotificationPreference struct {
	ID         string    `json:"id"`
	AccountID  string    `json:"account_id"`
	Topic      string    `json:"topic"`
	Preference int       `json:"preference"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}

// PushSubscription is one registered push endpoint for the account.
type PushSubscription struct {
	ID          string     `json:"id"`
	AccountID   string     `json:"account_id"`
	AppID       *string    `json:"app_id"`
	DeviceID    string     `json:"device_id"`
	DeviceToken string     `json:"device_token"`
	DeviceName  *string    `json:"device_name"`
	Provider    int        `json:"provider"`
	IsActivated bool       `json:"is_activated"`
	LastUsedAt  *time.Time `json:"last_used_at"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
}

// DefaultNotificationTopics matches Solian's hardcoded notification topics.
func DefaultNotificationTopics() []NotificationTopic {
	return []NotificationTopic{
		{Topic: "posts.mentions.new", Description: "Post mentions"},
		{Topic: "post.replies", Description: "Post replies"},
		{Topic: "posts.reactions.new", Description: "New reactions"},
		{Topic: "posts.awards.new", Description: "Post awards"},
		{Topic: "subscriptions.discontinued_in_app", Description: "Subscription discontinued"},
		{Topic: "subscriptions.begun", Description: "Subscription started"},
		{Topic: "subscriptions.orders", Description: "Provider orders"},
		{Topic: "gifts.claimed", Description: "Gift claimed"},
		{Topic: "wallets.transactions", Description: "Wallet transactions"},
		{Topic: "auth.verification", Description: "Auth verification"},
		{Topic: "invites.realms", Description: "Realm invites"},
	}
}

// NotificationTopic describes a notification topic.
type NotificationTopic struct {
	Topic       string
	Description string
	IsCustom    bool
}

// ListNotificationPreferences fetches the account's topic preferences.
func (c *Client) ListNotificationPreferences(ctx context.Context) ([]NotificationPreference, error) {
	var out []NotificationPreference
	if _, err := c.getJSON(ctx, "/metoer/notifications/preferences", nil, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// SetNotificationPreference sets a topic's delivery preference.
func (c *Client) SetNotificationPreference(ctx context.Context, topic string, pref int) error {
	return c.putJSON(ctx, "/metoer/notifications/preferences/"+url.PathEscape(topic), map[string]any{
		"preference": pref,
	}, nil)
}

// DeleteNotificationPreference resets a topic to the default preference.
func (c *Client) DeleteNotificationPreference(ctx context.Context, topic string) error {
	return c.deleteJSON(ctx, "/metoer/notifications/preferences/"+url.PathEscape(topic), nil, nil)
}

// AddNotificationTopic registers a custom notification topic.
func (c *Client) AddNotificationTopic(ctx context.Context, topic, description string) error {
	return c.postJSON(ctx, "/metoer/notifications/topics", map[string]any{
		"topic": topic, "description": description,
	}, nil)
}

// PutPushSubscription registers or updates the device's push endpoint for a
// provider (0 APNs, 1 FCM, 4 PushKit VoIP), matching Solian's
// PUT /metoer/notifications/subscription call.
func (c *Client) PutPushSubscription(ctx context.Context, provider int, deviceToken, deviceName, appID string) error {
	body := map[string]any{
		"provider":     provider,
		"device_token": deviceToken,
		"app_id":       appID,
	}
	if deviceName != "" {
		body["device_name"] = deviceName
	}
	return c.putJSON(ctx, "/metoer/notifications/subscription", body, nil)
}

// ListPushSubscriptions lists the account's push subscriptions.
func (c *Client) ListPushSubscriptions(ctx context.Context) ([]PushSubscription, error) {
	var out []PushSubscription
	if _, err := c.getJSON(ctx, "/metoer/notifications/subscription", nil, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// DeletePushSubscription removes one push subscription.
func (c *Client) DeletePushSubscription(ctx context.Context, id string) error {
	return c.deleteJSON(ctx, "/metoer/notifications/subscription/"+url.PathEscape(id), nil, nil)
}
