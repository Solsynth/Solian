package network

import (
	"context"
	"net/url"
	"strconv"
	"time"
)

// Post pin modes matching Sphere's PostPinMode enum. PublisherPage pins to the
// publisher's page, RealmPage to the realm's page and ReplyPage to the reply
// list of the post this one replies to.
const (
	PostPinModePublisher = 0
	PostPinModeRealm     = 1
	PostPinModeReply     = 2
)

// Post visibility levels matching Sphere's PostVisibility enum.
const (
	PostVisibilityPublic           = 0
	PostVisibilityFriends          = 1
	PostVisibilityUnlisted         = 2
	PostVisibilityPrivate          = 3
	PostVisibilityCloseFriendsOnly = 4
	PostVisibilityQuietPublic      = 5
)

// PinPost pins a post to a publisher, realm or reply page
// (POST /sphere/posts/:id/pin). Sphere answers with the updated post.
func (c *Client) PinPost(ctx context.Context, id string, mode int) (Post, error) {
	var post Post
	if err := c.postJSON(ctx, "/sphere/posts/"+url.PathEscape(id)+"/pin", map[string]any{"mode": mode}, &post); err != nil {
		return Post{}, err
	}
	return post, nil
}

// UnpinPost removes a post's pin (DELETE /sphere/posts/:id/pin). Sphere answers
// with the updated post.
func (c *Client) UnpinPost(ctx context.Context, id string) (Post, error) {
	var post Post
	if err := c.deleteJSON(ctx, "/sphere/posts/"+url.PathEscape(id)+"/pin", nil, &post); err != nil {
		return Post{}, err
	}
	return post, nil
}

// SetPostVisibility changes one post's visibility. Sphere exposes single-post
// visibility changes through the batch visibility endpoint.
func (c *Client) SetPostVisibility(ctx context.Context, id string, visibility int) error {
	return c.BatchUpdatePostVisibility(ctx, []string{id}, &visibility, nil, nil)
}

// PublishPost publishes a draft now (POST /sphere/posts/:id/publish). Sphere
// answers with the updated post.
func (c *Client) PublishPost(ctx context.Context, id string) (Post, error) {
	var post Post
	if err := c.postJSON(ctx, "/sphere/posts/"+url.PathEscape(id)+"/publish", nil, &post); err != nil {
		return Post{}, err
	}
	return post, nil
}

// UnpublishPost moves a published or scheduled post back to a draft. Sphere
// drafts a post by setting drafted_at through the batch visibility endpoint,
// which clears published_at.
func (c *Client) UnpublishPost(ctx context.Context, id string) error {
	now := time.Now().UTC()
	return c.BatchUpdatePostVisibility(ctx, []string{id}, nil, &now, nil)
}

// PostAnalyticsEventSummary aggregates one analytics event for a post over a
// window.
type PostAnalyticsEventSummary struct {
	Event          string `json:"event"`
	Total          int    `json:"total"`
	Humans         int    `json:"humans"`
	Bots           int    `json:"bots"`
	UniqueVisitors int    `json:"unique_visitors"`
}

// PostAnalytics is one post's analytics summary
// (GET /sphere/posts/:id/analytics), the publisher's view of its events.
type PostAnalytics struct {
	Kind       string                      `json:"kind"`
	ResourceID string                      `json:"resource_id"`
	WindowDays int                         `json:"window_days"`
	Events     []PostAnalyticsEventSummary `json:"events"`
}

// GetPostAnalytics fetches the analytics summary for the last days days
// (30 when days is not positive).
func (c *Client) GetPostAnalytics(ctx context.Context, id string, days int) (PostAnalytics, error) {
	if days <= 0 {
		days = 30
	}
	params := url.Values{}
	params.Set("days", strconv.Itoa(days))
	var summary PostAnalytics
	if _, err := c.getJSON(ctx, "/sphere/posts/"+url.PathEscape(id)+"/analytics", params, &summary); err != nil {
		return PostAnalytics{}, err
	}
	return summary, nil
}
