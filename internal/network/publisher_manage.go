package network

import (
	"context"
	"net/url"
	"strings"
	"time"
)

// PublisherInput is the editable profile of a publisher for create and
// update. PictureID and BackgroundID are Drive file IDs; an empty value
// leaves the existing artwork untouched.
type PublisherInput struct {
	Name         string
	Nick         string
	Bio          string
	PictureID    string
	BackgroundID string
}

type publisherCreateRequest struct {
	Name         string `json:"name"`
	Nick         string `json:"nick"`
	Bio          string `json:"bio"`
	PictureID    string `json:"picture_id,omitempty"`
	BackgroundID string `json:"background_id,omitempty"`
}

type publisherUpdateRequest struct {
	Nick         string `json:"nick"`
	Bio          string `json:"bio"`
	PictureID    string `json:"picture_id,omitempty"`
	BackgroundID string `json:"background_id,omitempty"`
}

func publisherCreatePayload(in PublisherInput) publisherCreateRequest {
	return publisherCreateRequest{
		Name:         strings.TrimSpace(in.Name),
		Nick:         strings.TrimSpace(in.Nick),
		Bio:          strings.TrimSpace(in.Bio),
		PictureID:    strings.TrimSpace(in.PictureID),
		BackgroundID: strings.TrimSpace(in.BackgroundID),
	}
}

func publisherUpdatePayload(in PublisherInput) publisherUpdateRequest {
	return publisherUpdateRequest{
		Nick:         strings.TrimSpace(in.Nick),
		Bio:          strings.TrimSpace(in.Bio),
		PictureID:    strings.TrimSpace(in.PictureID),
		BackgroundID: strings.TrimSpace(in.BackgroundID),
	}
}

func publisherPath(name string) string {
	return "/sphere/publishers/" + url.PathEscape(strings.TrimSpace(name))
}

// CreatePublisher creates an individual publisher owned by the signed-in
// account (POST /sphere/publishers/individual).
func (c *Client) CreatePublisher(ctx context.Context, in PublisherInput) (Publisher, error) {
	var pub Publisher
	if err := c.postJSON(ctx, "/sphere/publishers/individual", publisherCreatePayload(in), &pub); err != nil {
		return Publisher{}, err
	}
	return pub, nil
}

// CreateOrganizationPublisher creates an organization publisher under a
// realm the signed-in account moderates
// (POST /sphere/publishers/organization/:realmSlug).
func (c *Client) CreateOrganizationPublisher(ctx context.Context, realmSlug string, in PublisherInput) (Publisher, error) {
	path := "/sphere/publishers/organization/" + url.PathEscape(strings.TrimSpace(realmSlug))
	var pub Publisher
	if err := c.postJSON(ctx, path, publisherCreatePayload(in), &pub); err != nil {
		return Publisher{}, err
	}
	return pub, nil
}

// UpdatePublisher updates a publisher's nickname, bio, and artwork
// (PATCH /sphere/publishers/:name). The publisher name itself cannot change.
func (c *Client) UpdatePublisher(ctx context.Context, name string, in PublisherInput) (Publisher, error) {
	var pub Publisher
	if err := c.patchJSON(ctx, publisherPath(name), publisherUpdatePayload(in), &pub); err != nil {
		return Publisher{}, err
	}
	return pub, nil
}

// DeletePublisher deletes a publisher owned by the signed-in account
// (DELETE /sphere/publishers/:name).
func (c *Client) DeletePublisher(ctx context.Context, name string) error {
	return c.deleteJSON(ctx, publisherPath(name), nil, nil)
}

// PublisherDomain verification states, matching LightHouse's
// DomainVerificationStatus.
const (
	PublisherDomainPending  = 0
	PublisherDomainVerified = 1
	PublisherDomainFailed   = 2
	PublisherDomainRevoked  = 3
)

// PublisherDomain is one verified-domain record of a publisher
// (SnPublisherVerifiedDomain).
type PublisherDomain struct {
	ID             string     `json:"id"`
	PublisherID    string     `json:"publisher_id"`
	Domain         string     `json:"domain"`
	Status         int        `json:"status"`
	VerifiedAt     *time.Time `json:"verified_at"`
	LastCheckedAt  *time.Time `json:"last_checked_at"`
	FailedAttempts int        `json:"failed_attempts"`
	LastError      *string    `json:"last_error"`
	FeedURL        *string    `json:"feed_url"`
	FeedSyncedAt   *time.Time `json:"feed_synced_at"`
	FeedLastError  *string    `json:"feed_last_error"`
	CreatedAt      *time.Time `json:"created_at"`
	UpdatedAt      *time.Time `json:"updated_at"`
	DeletedAt      *time.Time `json:"deleted_at"`
}

func publisherDomainsPath(name string) string {
	return publisherPath(name) + "/domains"
}

func publisherDomainPath(name, domainID string) string {
	return publisherDomainsPath(name) + "/" + url.PathEscape(strings.TrimSpace(domainID))
}

type addPublisherDomainRequest struct {
	Domain string `json:"domain"`
}

// ListPublisherDomains lists a publisher's verified domain records
// (GET /sphere/publishers/:name/domains).
func (c *Client) ListPublisherDomains(ctx context.Context, name string) ([]PublisherDomain, error) {
	var list []PublisherDomain
	if _, err := c.getJSON(ctx, publisherDomainsPath(name), nil, &list); err != nil {
		return nil, err
	}
	return list, nil
}

// AddPublisherDomain registers a domain for verification
// (POST /sphere/publishers/:name/domains).
func (c *Client) AddPublisherDomain(ctx context.Context, name, domain string) (PublisherDomain, error) {
	payload := addPublisherDomainRequest{Domain: strings.ToLower(strings.TrimSpace(domain))}
	var record PublisherDomain
	if err := c.postJSON(ctx, publisherDomainsPath(name), payload, &record); err != nil {
		return PublisherDomain{}, err
	}
	return record, nil
}

// DeletePublisherDomain removes a publisher's domain record
// (DELETE /sphere/publishers/:name/domains/:domainId).
func (c *Client) DeletePublisherDomain(ctx context.Context, name, domainID string) error {
	return c.deleteJSON(ctx, publisherDomainPath(name, domainID), nil, nil)
}

// RecheckPublisherDomain re-runs ownership verification for a domain and
// returns the updated record
// (POST /sphere/publishers/:name/domains/:domainId/recheck).
func (c *Client) RecheckPublisherDomain(ctx context.Context, name, domainID string) (PublisherDomain, error) {
	var record PublisherDomain
	if err := c.postJSON(ctx, publisherDomainPath(name, domainID)+"/recheck", nil, &record); err != nil {
		return PublisherDomain{}, err
	}
	return record, nil
}

// PublisherTagRecord is one tag owned by a publisher in the protected-tag
// quota payload.
type PublisherTagRecord struct {
	ID          string     `json:"id"`
	Slug        string     `json:"slug"`
	Name        *string    `json:"name"`
	Description *string    `json:"description"`
	IsProtected bool       `json:"is_protected"`
	IsEvent     bool       `json:"is_event"`
	EventEndsAt *time.Time `json:"event_ends_at"`
}

// PublisherTagQuota is a publisher's protected-tag quota and owned tags
// (SnTagQuota).
type PublisherTagQuota struct {
	Total     int                  `json:"total"`
	Used      int                  `json:"used"`
	Remaining int                  `json:"remaining"`
	Level     int                  `json:"level"`
	PerkLevel int                  `json:"perk_level"`
	Records   []PublisherTagRecord `json:"records"`
}

// PublisherTag is one post tag (SnPostTag), as returned by tag create,
// update, and release.
type PublisherTag struct {
	ID               string     `json:"id"`
	Slug             string     `json:"slug"`
	Name             *string    `json:"name"`
	Description      *string    `json:"description"`
	OwnerPublisherID *string    `json:"owner_publisher_id"`
	IsProtected      bool       `json:"is_protected"`
	IsEvent          bool       `json:"is_event"`
	EventEndsAt      *time.Time `json:"event_ends_at"`
	Usage            *int       `json:"usage"`
	CreatedAt        *time.Time `json:"created_at"`
	UpdatedAt        *time.Time `json:"updated_at"`
	DeletedAt        *time.Time `json:"deleted_at"`
}

type publisherTagCreateRequest struct {
	Slug        string  `json:"slug"`
	Name        *string `json:"name"`
	Description *string `json:"description"`
}

type publisherTagUpdateRequest struct {
	Name        *string `json:"name,omitempty"`
	Description *string `json:"description"`
}

func publisherTagPath(base, pubName string) string {
	params := url.Values{}
	if pub := strings.TrimSpace(pubName); pub != "" {
		params.Set("pub", pub)
	}
	if q := params.Encode(); q != "" {
		return base + "?" + q
	}
	return base
}

// ListPublisherTags fetches a publisher's protected-tag quota and the tags
// it owns (GET /sphere/posts/tags/quota?pub=:name).
func (c *Client) ListPublisherTags(ctx context.Context, pubName string) (PublisherTagQuota, error) {
	params := url.Values{}
	if pub := strings.TrimSpace(pubName); pub != "" {
		params.Set("pub", pub)
	}
	var quota PublisherTagQuota
	if _, err := c.getJSON(ctx, "/sphere/posts/tags/quota", params, &quota); err != nil {
		return PublisherTagQuota{}, err
	}
	return quota, nil
}

// CreatePublisherTag creates a tag owned by the publisher
// (POST /sphere/posts/tags?pub=:name).
func (c *Client) CreatePublisherTag(ctx context.Context, pubName, slug, displayName, description string) (PublisherTag, error) {
	payload := publisherTagCreateRequest{
		Slug:        strings.ToLower(strings.TrimSpace(slug)),
		Name:        new(strings.TrimSpace(displayName)),
		Description: new(strings.TrimSpace(description)),
	}
	var tag PublisherTag
	if err := c.postJSON(ctx, publisherTagPath("/sphere/posts/tags", pubName), payload, &tag); err != nil {
		return PublisherTag{}, err
	}
	return tag, nil
}

// UpdatePublisherTag updates an owned tag's display name and description
// (PATCH /sphere/posts/tags/:slug?pub=:name). An empty display name keeps
// the existing name, matching Solian's edit dialog.
func (c *Client) UpdatePublisherTag(ctx context.Context, pubName, slug, displayName, description string) (PublisherTag, error) {
	payload := publisherTagUpdateRequest{Description: new(strings.TrimSpace(description))}
	if name := strings.TrimSpace(displayName); name != "" {
		payload.Name = new(name)
	}
	var tag PublisherTag
	path := publisherTagPath("/sphere/posts/tags/"+url.PathEscape(strings.TrimSpace(slug)), pubName)
	if err := c.patchJSON(ctx, path, payload, &tag); err != nil {
		return PublisherTag{}, err
	}
	return tag, nil
}

// ReleasePublisherTag releases the publisher's ownership of a tag
// (POST /sphere/posts/tags/:slug/release?pub=:name). LightHouse has no
// DELETE tag route; releasing ownership is how an owned tag is removed.
func (c *Client) ReleasePublisherTag(ctx context.Context, pubName, slug string) (PublisherTag, error) {
	var tag PublisherTag
	path := publisherTagPath("/sphere/posts/tags/"+url.PathEscape(strings.TrimSpace(slug))+"/release", pubName)
	if err := c.postJSON(ctx, path, nil, &tag); err != nil {
		return PublisherTag{}, err
	}
	return tag, nil
}
