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

// Publisher kinds matching LightHouse's PublisherType.
const (
	PublisherTypeIndividual   = 0
	PublisherTypeOrganization = 1
	PublisherTypeFediverse    = 2
)

// PublisherActor is a publisher's ActivityPub identity, nested under
// `activitypub` for remote mirrored actors and for local publishers with
// federation enabled.
type PublisherActor struct {
	URI             string     `json:"uri"`
	ActorType       string     `json:"actor_type"`
	Username        string     `json:"username"`
	InstanceDomain  string     `json:"instance_domain"`
	IsBot           bool       `json:"is_bot"`
	IsLocked        bool       `json:"is_locked"`
	IsDiscoverable  bool       `json:"is_discoverable"`
	IsCommunity     bool       `json:"is_community"`
	LastActivityAt  *time.Time `json:"last_activity_at"`
	FollowersCount  int        `json:"followers_count"`
	FollowingCount  int        `json:"following_count"`
	PostCount       int        `json:"post_count"`
	TotalPostCount  *int       `json:"total_post_count"`
	FullHandle      string     `json:"full_handle"`
	WebURL          string     `json:"web_url"`
	InstanceIconURL string     `json:"-"`
}

// PublisherProfile is the full publisher payload behind the profile page: the
// Publisher a post carries plus the kind, verification, realm, and actor
// identity only GET /sphere/publishers/{name} answers with.
type PublisherProfile struct {
	Publisher
	Type                   int               `json:"type"`
	AccountID              *string           `json:"account_id"`
	RealmID                *string           `json:"realm_id"`
	Realm                  *Realm            `json:"realm"`
	Verification           *VerificationMark `json:"verification"`
	Metadata               map[string]any    `json:"metadata"`
	Meta                   map[string]any    `json:"meta"`
	Rating                 float64           `json:"rating"`
	IsGatekept             bool              `json:"is_gatekept"`
	IsModerateSubscription bool              `json:"is_moderate_subscription"`
	GatekeptFollows        *bool             `json:"gatekept_follows"`
	ModerateSubscription   *bool             `json:"moderate_subscription"`
	Actor                  *PublisherActor   `json:"activitypub"`
}

// IsFediverse reports whether the publisher is a mirrored remote actor.
func (p *PublisherProfile) IsFediverse() bool {
	return p != nil && p.Type == PublisherTypeFediverse
}

// IsOrganization reports whether the publisher is an organization.
func (p *PublisherProfile) IsOrganization() bool {
	return p != nil && p.Type == PublisherTypeOrganization
}

// Username is the publisher's local handle name without the leading @: the
// actor's username when it has one, else the publisher name.
func (p *PublisherProfile) Username() string {
	if p == nil {
		return ""
	}
	if p.Actor != nil {
		if u := strings.TrimSpace(p.Actor.Username); u != "" {
			if at := strings.IndexByte(u, '@'); at > 0 {
				u = u[:at]
			}
			return strings.TrimPrefix(u, "@")
		}
	}
	if p.ActivityPub != nil {
		if h := strings.TrimSpace(p.ActivityPub.FullHandle); h != "" {
			if at := strings.IndexByte(h, '@'); at > 0 {
				h = h[:at]
			}
			return strings.TrimPrefix(h, "@")
		}
	}
	return strings.TrimPrefix(strings.TrimSpace(p.Name), "@")
}

// Domain is the actor's home instance domain, or "" for a local publisher.
func (p *PublisherProfile) Domain() string {
	if p == nil || p.Actor == nil {
		return ""
	}
	return strings.TrimSpace(p.Actor.InstanceDomain)
}

// Handle is @username locally and @username@instance for a mirrored remote
// actor.
func (p *PublisherProfile) Handle() string {
	name := p.Username()
	if name == "" {
		return ""
	}
	if p.IsFediverse() {
		if domain := p.Domain(); domain != "" {
			return "@" + name + "@" + domain
		}
	}
	return "@" + name
}

// AccountName is the username of the account owning the publisher, or "" for
// organization publishers and mirrored remote actors.
func (p *PublisherProfile) AccountName() string {
	if p == nil || p.Account == nil {
		return ""
	}
	return strings.TrimSpace(p.Account.Name)
}

// Gatekept reports whether new follows need the publisher's approval.
func (p *PublisherProfile) Gatekept() bool {
	if p == nil {
		return false
	}
	if p.IsGatekept {
		return true
	}
	return p.GatekeptFollows != nil && *p.GatekeptFollows
}

// Verified reports whether the publisher carries a verification mark.
func (p *PublisherProfile) Verified() bool {
	return p != nil && p.Verification != nil
}

// WebURL is the publisher's or remote actor's page address to open in a
// browser.
func (p *PublisherProfile) WebURL() string {
	if p == nil {
		return ""
	}
	if p.IsFediverse() && p.Actor != nil {
		if u := strings.TrimSpace(p.Actor.WebURL); u != "" {
			return u
		}
	}
	if strings.TrimSpace(p.Name) == "" {
		return ""
	}
	return PublisherWebURL(p.Name)
}

// PublisherWebURL is a publisher's address on the Solian web app.
func PublisherWebURL(name string) string {
	return "https://solian.app/publishers/" + url.PathEscape(strings.TrimSpace(name))
}

// GetPublisherProfile fetches a publisher's full profile, including its kind,
// verification, realm, and ActivityPub identity
// (GET /sphere/publishers/:name).
func (c *Client) GetPublisherProfile(ctx context.Context, name string) (PublisherProfile, error) {
	var profile PublisherProfile
	if _, err := c.getJSON(ctx, publisherPath(name), nil, &profile); err != nil {
		return PublisherProfile{}, err
	}
	return profile, nil
}

func fediverseActorPath(id string) string {
	return "/sphere/fediverse/actors/" + url.PathEscape(strings.TrimSpace(id))
}

// GetFediverseActor resolves a remote actor (or local federated publisher) by
// actor id or username@instance handle (GET /sphere/fediverse/actors/:id).
func (c *Client) GetFediverseActor(ctx context.Context, id string) (PublisherProfile, error) {
	var profile PublisherProfile
	if _, err := c.getJSON(ctx, fediverseActorPath(id), nil, &profile); err != nil {
		return PublisherProfile{}, err
	}
	return profile, nil
}

// PublisherStats is a publisher's public counters (PublisherStats on the
// server).
type PublisherStats struct {
	PostsCreated        int `json:"posts_created"`
	StickerPacksCreated int `json:"sticker_packs_created"`
	StickersCreated     int `json:"stickers_created"`
	UpvoteReceived      int `json:"upvote_received"`
	DownvoteReceived    int `json:"downvote_received"`
	SubscribersCount    int `json:"subscribers_count"`
}

// GetPublisherStats fetches a publisher's counters
// (GET /sphere/publishers/:name/stats).
func (c *Client) GetPublisherStats(ctx context.Context, name string) (PublisherStats, error) {
	var stats PublisherStats
	if _, err := c.getJSON(ctx, publisherPath(name)+"/stats", nil, &stats); err != nil {
		return PublisherStats{}, err
	}
	return stats, nil
}

// HeatmapItem is one day of a Heatmap.
type HeatmapItem struct {
	Date  time.Time `json:"date"`
	Count int       `json:"count"`
}

// Heatmap is a publisher's activity grid (ActivityHeatmap on the server).
type Heatmap struct {
	Unit        string        `json:"unit"`
	PeriodStart *time.Time    `json:"period_start"`
	PeriodEnd   *time.Time    `json:"period_end"`
	Items       []HeatmapItem `json:"items"`
}

// GetPublisherHeatmap fetches a publisher's daily publishing activity for the
// past year (GET /sphere/publishers/:name/heatmap).
func (c *Client) GetPublisherHeatmap(ctx context.Context, name string) (Heatmap, error) {
	var heatmap Heatmap
	if _, err := c.getJSON(ctx, publisherPath(name)+"/heatmap", nil, &heatmap); err != nil {
		return Heatmap{}, err
	}
	return heatmap, nil
}

// Publisher member roles matching LightHouse's PublisherRole.
const (
	PublisherRoleViewer  = 25
	PublisherRoleEditor  = 50
	PublisherRoleManager = 75
	PublisherRoleOwner   = 100
)

// PublisherMember is one membership row of a publisher.
type PublisherMember struct {
	PublisherID string     `json:"publisher_id"`
	AccountID   string     `json:"account_id"`
	JoinedAt    *time.Time `json:"joined_at"`
	Role        int        `json:"role"`
	Account     *Account   `json:"account"`
}

// ListPublisherMembers fetches one page of a publisher's members and the total
// member count (GET /sphere/publishers/:name/members).
func (c *Client) ListPublisherMembers(ctx context.Context, name string, offset, take int) ([]PublisherMember, int, error) {
	if take <= 0 {
		take = 20
	}
	params := url.Values{}
	params.Set("offset", strconv.Itoa(max(offset, 0)))
	params.Set("take", strconv.Itoa(take))
	var members []PublisherMember
	total, err := c.getJSON(ctx, publisherPath(name)+"/members", params, &members)
	if err != nil {
		return nil, 0, err
	}
	return members, total, nil
}

// Publisher subscription states matching LightHouse's subscription states.
const (
	PublisherSubscriptionPending  = 0
	PublisherSubscriptionAccepted = 1
	PublisherSubscriptionRejected = 2
)

// PublisherSubscription is one subscription row of the signed-in account
// (SnPublisherSubscription).
type PublisherSubscription struct {
	ID                  string     `json:"id"`
	AccountID           *string    `json:"account_id"`
	FollowerPublisherID *string    `json:"follower_publisher_id"`
	FollowerPublisher   *Publisher `json:"follower_publisher"`
	PublisherID         string     `json:"publisher_id"`
	State               int        `json:"state"`
	FollowedAt          *time.Time `json:"followed_at"`
	ReviewedAt          *time.Time `json:"reviewed_at"`
	ReviewedByAccountID *string    `json:"reviewed_by_account_id"`
	RejectReason        *string    `json:"reject_reason"`
	IsMuting            bool       `json:"is_muting"`
	IsBlocking          bool       `json:"is_blocking"`
	Notify              bool       `json:"notify"`
	LastReadAt          *time.Time `json:"last_read_at"`
	EndedAt             *time.Time `json:"ended_at"`
	EndReason           *int       `json:"end_reason"`
	EndedByAccountID    *string    `json:"ended_by_account_id"`
	IsActive            bool       `json:"is_active"`
	IsPending           bool       `json:"is_pending"`
	Account             *Account   `json:"account"`
	CreatedAt           *time.Time `json:"created_at"`
	UpdatedAt           *time.Time `json:"updated_at"`
}

// PublisherSubscriptionStatus is the signed-in account's subscription state
// for a publisher, including a pending follow request of a gatekept publisher
// (PublisherSubscriptionController.SubscriptionStatusResponse).
type PublisherSubscriptionStatus struct {
	Subscription     *PublisherSubscription `json:"subscription"`
	FollowRequest    *PublisherSubscription `json:"follow_request"`
	RequiresApproval bool                   `json:"requires_approval"`
	Status           string                 `json:"status"`
	Message          string                 `json:"message"`
	IsPending        bool                   `json:"is_pending"`
	IsActive         bool                   `json:"is_active"`
	Notify           bool                   `json:"notify"`
}

// Following reports whether the signed-in account follows the publisher.
func (s PublisherSubscriptionStatus) Following() bool {
	if s.IsActive {
		return true
	}
	switch strings.ToLower(strings.TrimSpace(s.Status)) {
	case "following", "subscribed":
		return true
	}
	if s.Subscription != nil {
		if s.Subscription.IsActive {
			return true
		}
		return s.Subscription.State == PublisherSubscriptionAccepted &&
			s.Subscription.EndedAt == nil && !s.Subscription.IsBlocking
	}
	return false
}

// Pending reports whether the signed-in account's follow request awaits the
// publisher's approval.
func (s PublisherSubscriptionStatus) Pending() bool {
	if s.IsPending || strings.EqualFold(strings.TrimSpace(s.Status), "pending") {
		return true
	}
	if s.FollowRequest != nil {
		return s.FollowRequest.IsPending || s.FollowRequest.State == PublisherSubscriptionPending
	}
	return s.Subscription != nil && s.Subscription.IsPending
}

// NotifyEnabled reports whether new posts notify the signed-in account. A
// subscription notifies by default.
func (s PublisherSubscriptionStatus) NotifyEnabled() bool {
	if s.Subscription != nil {
		return s.Subscription.Notify
	}
	return s.Notify
}

func publisherSubscriptionPath(name string) string {
	return publisherPath(name) + "/subscription"
}

// GetPublisherSubscription fetches the signed-in account's subscription state
// for a publisher (GET /sphere/publishers/:name/subscription).
func (c *Client) GetPublisherSubscription(ctx context.Context, name string) (PublisherSubscriptionStatus, error) {
	var status PublisherSubscriptionStatus
	if _, err := c.getJSON(ctx, publisherSubscriptionPath(name), nil, &status); err != nil {
		return PublisherSubscriptionStatus{}, err
	}
	return status, nil
}

// SubscribePublisher subscribes the signed-in account, or submits a follow
// request when the publisher gatekeeps follows
// (POST /sphere/publishers/:name/subscribe). An already-subscribed answer
// (409) resolves to the current subscription status.
func (c *Client) SubscribePublisher(ctx context.Context, name string) (PublisherSubscriptionStatus, error) {
	var status PublisherSubscriptionStatus
	err := c.postJSON(ctx, publisherPath(name)+"/subscribe", nil, &status)
	if err == nil {
		return status, nil
	}
	var apiErr *APIError
	if errors.As(err, &apiErr) && apiErr.Status == http.StatusConflict {
		return c.GetPublisherSubscription(ctx, name)
	}
	return PublisherSubscriptionStatus{}, err
}

// UnsubscribePublisher cancels the subscription or a pending follow request
// (POST /sphere/publishers/:name/unsubscribe).
func (c *Client) UnsubscribePublisher(ctx context.Context, name string) (PublisherSubscriptionStatus, error) {
	var status PublisherSubscriptionStatus
	if err := c.postJSON(ctx, publisherPath(name)+"/unsubscribe", nil, &status); err != nil {
		return PublisherSubscriptionStatus{}, err
	}
	return status, nil
}

// SetPublisherSubscriptionNotify toggles new-post notifications for the
// subscription (PATCH /sphere/publishers/:name/subscription/me/notify).
func (c *Client) SetPublisherSubscriptionNotify(ctx context.Context, name string, notify bool) (PublisherSubscription, error) {
	var sub PublisherSubscription
	if err := c.patchJSON(ctx, publisherSubscriptionPath(name)+"/me/notify", map[string]any{"notify": notify}, &sub); err != nil {
		return PublisherSubscription{}, err
	}
	return sub, nil
}

// PublisherRelationship is the signed-in account's relationship with a
// publisher, including mutes and blocks that keep the subscription row.
type PublisherRelationship struct {
	Subscription *PublisherSubscription `json:"subscription"`
	IsBlocking   bool                   `json:"is_blocking"`
	IsMuting     bool                   `json:"is_muting"`
	IsSubscribed bool                   `json:"is_subscribed"`
}

func publisherRelationshipPath(name string) string {
	return publisherPath(name) + "/relationship"
}

// GetPublisherRelationship fetches the signed-in account's relationship with a
// publisher (GET /sphere/publishers/:name/relationship).
func (c *Client) GetPublisherRelationship(ctx context.Context, name string) (PublisherRelationship, error) {
	var relationship PublisherRelationship
	if _, err := c.getJSON(ctx, publisherRelationshipPath(name), nil, &relationship); err != nil {
		return PublisherRelationship{}, err
	}
	return relationship, nil
}

func (c *Client) changePublisherRelationship(ctx context.Context, name, flag string, enable bool) (PublisherRelationship, error) {
	path := publisherPath(name) + "/" + flag
	var relationship PublisherRelationship
	var err error
	if enable {
		err = c.postJSON(ctx, path, nil, &relationship)
	} else {
		err = c.deleteJSON(ctx, path, nil, &relationship)
	}
	if err != nil {
		return PublisherRelationship{}, err
	}
	return relationship, nil
}

// BlockPublisher blocks a publisher (POST /sphere/publishers/:name/block).
func (c *Client) BlockPublisher(ctx context.Context, name string) (PublisherRelationship, error) {
	return c.changePublisherRelationship(ctx, name, "block", true)
}

// UnblockPublisher removes a block (DELETE /sphere/publishers/:name/block).
func (c *Client) UnblockPublisher(ctx context.Context, name string) (PublisherRelationship, error) {
	return c.changePublisherRelationship(ctx, name, "block", false)
}

// MutePublisher mutes a publisher without unsubscribing
// (POST /sphere/publishers/:name/mute).
func (c *Client) MutePublisher(ctx context.Context, name string) (PublisherRelationship, error) {
	return c.changePublisherRelationship(ctx, name, "mute", true)
}

// UnmutePublisher removes a mute (DELETE /sphere/publishers/:name/mute).
func (c *Client) UnmutePublisher(ctx context.Context, name string) (PublisherRelationship, error) {
	return c.changePublisherRelationship(ctx, name, "mute", false)
}

// FediverseStatus is a local publisher's ActivityPub actor state
// (GET /sphere/publishers/:name/fediverse).
type FediverseStatus struct {
	Enabled       bool              `json:"enabled"`
	Actor         *PublisherProfile `json:"actor"`
	FollowerCount int               `json:"follower_count"`
	ActorURI      *string           `json:"actor_uri"`
}

// GetPublisherFediverseStatus fetches a publisher's ActivityPub actor state
// (GET /sphere/publishers/:name/fediverse). It requires a session.
func (c *Client) GetPublisherFediverseStatus(ctx context.Context, name string) (FediverseStatus, error) {
	var status FediverseStatus
	if _, err := c.getJSON(ctx, publisherPath(name)+"/fediverse", nil, &status); err != nil {
		return FediverseStatus{}, err
	}
	return status, nil
}

// FediverseActorRelationship is the signed-in account's relationship with a
// remote actor, at the ActivityPub level.
type FediverseActorRelationship struct {
	ActorID       string `json:"actor_id"`
	ActorUsername string `json:"actor_username"`
	ActorInstance string `json:"actor_instance"`
	ActorHandle   string `json:"actor_handle"`
	IsFollowing   bool   `json:"is_following"`
	IsPending     bool   `json:"is_pending"`
	IsFollowedBy  bool   `json:"is_followed_by"`
}

// GetFediverseActorRelationship fetches the signed-in account's follow state
// with a remote actor (GET /sphere/fediverse/actors/:id/relationship).
func (c *Client) GetFediverseActorRelationship(ctx context.Context, id string) (FediverseActorRelationship, error) {
	var relationship FediverseActorRelationship
	if _, err := c.getJSON(ctx, fediverseActorPath(id)+"/relationship", nil, &relationship); err != nil {
		return FediverseActorRelationship{}, err
	}
	return relationship, nil
}

// FollowFediverseActor sends a follow request to a remote actor
// (POST /sphere/fediverse/actors/:id/follow).
func (c *Client) FollowFediverseActor(ctx context.Context, id string) error {
	return c.postJSON(ctx, fediverseActorPath(id)+"/follow", nil, nil)
}

// UnfollowFediverseActor sends an undo-follow to a remote actor
// (POST /sphere/fediverse/actors/:id/unfollow).
func (c *Client) UnfollowFediverseActor(ctx context.Context, id string) error {
	return c.postJSON(ctx, fediverseActorPath(id)+"/unfollow", nil, nil)
}

// ListFediverseActorPosts fetches one page of a remote actor's timeline,
// including its boosts and cached remote posts
// (GET /sphere/fediverse/actors/:id/posts).
func (c *Client) ListFediverseActorPosts(ctx context.Context, id string, offset, take int) (Page, error) {
	if take <= 0 {
		take = 20
	}
	params := url.Values{}
	params.Set("offset", strconv.Itoa(max(offset, 0)))
	params.Set("take", strconv.Itoa(take))
	var posts []Post
	total, err := c.getJSON(ctx, fediverseActorPath(id)+"/posts", params, &posts)
	if err != nil {
		return Page{}, err
	}
	return Page{Posts: posts, Total: total}, nil
}
