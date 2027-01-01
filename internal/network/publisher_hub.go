package network

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// PublisherQuota is the signed-in account's publisher slot quota
// (GET /sphere/publishers/quota).
type PublisherQuota struct {
	Total     int                    `json:"total"`
	Used      int                    `json:"used"`
	Remaining int                    `json:"remaining"`
	Level     int                    `json:"level"`
	PerkLevel int                    `json:"perk_level"`
	Records   []PublisherQuotaRecord `json:"records"`
}

// PublisherQuotaRecord is one publisher occupying a quota slot.
type PublisherQuotaRecord struct {
	ID      string  `json:"id"`
	Name    string  `json:"name"`
	Nick    string  `json:"nick"`
	Type    int     `json:"type"`
	RealmID *string `json:"realm_id"`
}

// GetPublisherQuota fetches the signed-in account's publisher quota
// (GET /sphere/publishers/quota).
func (c *Client) GetPublisherQuota(ctx context.Context) (PublisherQuota, error) {
	var quota PublisherQuota
	if _, err := c.getJSON(ctx, "/sphere/publishers/quota", nil, &quota); err != nil {
		return PublisherQuota{}, err
	}
	return quota, nil
}

// PublisherInvite is a pending collaborator invitation to a publisher
// (SnPublisherMember with its Publisher).
type PublisherInvite struct {
	PublisherID string     `json:"publisher_id"`
	AccountID   string     `json:"account_id"`
	Role        int        `json:"role"`
	JoinedAt    *time.Time `json:"joined_at"`
	Publisher   *Publisher `json:"publisher"`
}

// ListPublisherInvites fetches the signed-in account's pending collaborator
// invitations (GET /sphere/publishers/invites).
func (c *Client) ListPublisherInvites(ctx context.Context) ([]PublisherInvite, error) {
	var invites []PublisherInvite
	if _, err := c.getJSON(ctx, "/sphere/publishers/invites", nil, &invites); err != nil {
		return nil, err
	}
	return invites, nil
}

// AcceptPublisherInvite accepts an invitation to collaborate on name
// (POST /sphere/publishers/invites/:name/accept).
func (c *Client) AcceptPublisherInvite(ctx context.Context, name string) error {
	return c.postJSON(ctx, "/sphere/publishers/invites/"+url.PathEscape(strings.TrimSpace(name))+"/accept", nil, nil)
}

// DeclinePublisherInvite declines an invitation to collaborate on name
// (POST /sphere/publishers/invites/:name/decline).
func (c *Client) DeclinePublisherInvite(ctx context.Context, name string) error {
	return c.postJSON(ctx, "/sphere/publishers/invites/"+url.PathEscape(strings.TrimSpace(name))+"/decline", nil, nil)
}

// PublisherContentStats is a publisher's writing statistics
// (GET /sphere/publishers/:name/content-stats).
type PublisherContentStats struct {
	PostsCount        int        `json:"posts_count"`
	WordsCount        int        `json:"words_count"`
	AttachmentsCount  int        `json:"attachments_count"`
	DaysPostedCount   int        `json:"days_posted_count"`
	LongestStreakDays int        `json:"longest_streak_days"`
	FirstPostedAt     *time.Time `json:"first_posted_at"`
	LastPostedAt      *time.Time `json:"last_posted_at"`
}

// GetPublisherContentStats fetches a publisher's writing statistics
// (GET /sphere/publishers/:name/content-stats).
func (c *Client) GetPublisherContentStats(ctx context.Context, name string) (PublisherContentStats, error) {
	var stats PublisherContentStats
	if _, err := c.getJSON(ctx, publisherPath(name)+"/content-stats", nil, &stats); err != nil {
		return PublisherContentStats{}, err
	}
	return stats, nil
}

// PublisherRatingOverview is a publisher's leaderboard rating
// (GET /sphere/publishers/:name/rating/overview).
type PublisherRatingOverview struct {
	Rating          float64 `json:"rating"`
	Rank            int     `json:"rank"`
	TotalPublishers int     `json:"total_publishers"`
	Percentile      float64 `json:"percentile"`
	Grade           string  `json:"grade"`
}

// GetPublisherRatingOverview fetches a publisher's rating overview; a
// publisher that is not on the leaderboard answers 404 and yields nil.
func (c *Client) GetPublisherRatingOverview(ctx context.Context, name string) (*PublisherRatingOverview, error) {
	var overview PublisherRatingOverview
	if _, err := c.getJSON(ctx, publisherPath(name)+"/rating/overview", nil, &overview); err != nil {
		var apiErr *APIError
		if errors.As(err, &apiErr) && apiErr.Status == http.StatusNotFound {
			return nil, nil
		}
		return nil, err
	}
	return &overview, nil
}

// Publisher feature flags (PublisherFeatureFlag on the server).
const (
	PublisherFeatureFollowRequiresApproval = "followRequiresApproval"
	PublisherFeaturePostsRequireFollow     = "postsRequireFollow"
)

// GetPublisherFeatures fetches a publisher's feature flags
// (GET /sphere/publishers/:name/features).
func (c *Client) GetPublisherFeatures(ctx context.Context, name string) (map[string]bool, error) {
	flags := map[string]bool{}
	if _, err := c.getJSON(ctx, publisherPath(name)+"/features", nil, &flags); err != nil {
		return nil, err
	}
	return flags, nil
}

// EnablePublisherFeature enables one feature flag
// (POST /sphere/publishers/:name/features).
func (c *Client) EnablePublisherFeature(ctx context.Context, name, flag string) error {
	return c.postJSON(ctx, publisherPath(name)+"/features", map[string]any{"flag": flag}, nil)
}

// DisablePublisherFeature disables one feature flag
// (DELETE /sphere/publishers/:name/features?flag=).
func (c *Client) DisablePublisherFeature(ctx context.Context, name, flag string) error {
	params := url.Values{}
	params.Set("flag", flag)
	return c.deleteJSON(ctx, publisherPath(name)+"/features?"+params.Encode(), nil, nil)
}

// PublisherSubscriber is one accepted subscriber row of a publisher
// (SubscriberResponse on the server).
type PublisherSubscriber struct {
	Subscription PublisherSubscription `json:"subscription"`
	Account      *Account              `json:"account"`
}

// ListPublisherSubscribers fetches one page of a publisher's subscribers and
// the total count (GET /sphere/publishers/:name/subscribers).
func (c *Client) ListPublisherSubscribers(ctx context.Context, name string, offset, take int) ([]PublisherSubscriber, int, error) {
	if take <= 0 {
		take = 20
	}
	params := url.Values{}
	params.Set("offset", strconv.Itoa(max(offset, 0)))
	params.Set("take", strconv.Itoa(take))
	var rows []PublisherSubscriber
	total, err := c.getJSON(ctx, publisherPath(name)+"/subscribers", params, &rows)
	if err != nil {
		return nil, 0, err
	}
	return rows, total, nil
}

// RemovePublisherSubscriber removes one subscriber from a publisher
// (DELETE /sphere/publishers/:name/subscribers/:accountId).
func (c *Client) RemovePublisherSubscriber(ctx context.Context, name, accountID string) error {
	return c.deleteJSON(ctx, publisherPath(name)+"/subscribers/"+url.PathEscape(strings.TrimSpace(accountID)), nil, nil)
}

// UpdatePublisherFediverseSettings patches a publisher's ActivityPub actor
// settings (PATCH /sphere/publishers/:name/fediverse). Nil fields are left
// unchanged.
type PublisherFediverseSettings struct {
	ActorType      *string
	IsLocked       *bool
	IsDiscoverable *bool
}

// UpdatePublisherFediverseSettings updates a publisher's ActivityPub actor
// settings (PATCH /sphere/publishers/:name/fediverse).
func (c *Client) UpdatePublisherFediverseSettings(ctx context.Context, name string, in PublisherFediverseSettings) (FediverseStatus, error) {
	payload := map[string]any{}
	if in.ActorType != nil {
		payload["actor_type"] = *in.ActorType
	}
	if in.IsLocked != nil {
		payload["is_locked"] = *in.IsLocked
	}
	if in.IsDiscoverable != nil {
		payload["is_discoverable"] = *in.IsDiscoverable
	}
	var status FediverseStatus
	if err := c.patchJSON(ctx, publisherPath(name)+"/fediverse", payload, &status); err != nil {
		return FediverseStatus{}, err
	}
	return status, nil
}
