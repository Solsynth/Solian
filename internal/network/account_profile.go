package network

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// PublicAccountProfile is the public profile block of an account record
// (GET /stargate/accounts/{name}, SnAccountProfile on the server).
type PublicAccountProfile struct {
	ID                 string            `json:"id"`
	FirstName          string            `json:"first_name"`
	MiddleName         string            `json:"middle_name"`
	LastName           string            `json:"last_name"`
	Bio                string            `json:"bio"`
	Gender             string            `json:"gender"`
	Pronouns           string            `json:"pronouns"`
	Location           string            `json:"location"`
	TimeZone           string            `json:"time_zone"`
	Birthday           *time.Time        `json:"birthday"`
	Links              []ProfileLink     `json:"links"`
	LastSeenAt         *time.Time        `json:"last_seen_at"`
	Picture            *File             `json:"picture"`
	Background         *File             `json:"background"`
	Verification       *VerificationMark `json:"verification"`
	ActiveBadge        *AccountBadge     `json:"active_badge"`
	UsernameColor      *UsernameColor    `json:"username_color"`
	Experience         int               `json:"experience"`
	Level              int               `json:"level"`
	LevelingProgress   float64           `json:"leveling_progress"`
	SocialCredits      float64           `json:"social_credits"`
	SocialCreditsLevel int               `json:"social_credits_level"`
}

// AccountContact is one contact method carried by a public account record.
type AccountContact struct {
	ID         string     `json:"id"`
	Type       int        `json:"type"`
	Content    string     `json:"content"`
	IsPrimary  bool       `json:"is_primary"`
	IsPublic   bool       `json:"is_public"`
	VerifiedAt *time.Time `json:"verified_at"`
}

// PublicAccount is an account's public record as GET /stargate/accounts/{name}
// answers it. It carries the profile fields the account page renders and the
// optional public counters a server may include.
type PublicAccount struct {
	ID               string                `json:"id"`
	Name             string                `json:"name"`
	Nick             string                `json:"nick"`
	Language         string                `json:"language"`
	Region           string                `json:"region"`
	IsSuperuser      bool                  `json:"is_superuser"`
	AutomatedID      *string               `json:"automated_id"`
	Profile          *PublicAccountProfile `json:"profile"`
	PerkSubscription *PerkSubscription     `json:"perk_subscription"`
	Badges           []AccountBadge        `json:"badges"`
	Contacts         []AccountContact      `json:"contacts"`
	ActivatedAt      *time.Time            `json:"activated_at"`
	CreatedAt        time.Time             `json:"created_at"`
	UpdatedAt        time.Time             `json:"updated_at"`

	// Optional public counters. The server does not always send them; the
	// profile page only shows the ones it receives.
	FriendCount    int `json:"friend_count,omitempty"`
	FollowerCount  int `json:"follower_count,omitempty"`
	FollowingCount int `json:"following_count,omitempty"`
	PostCount      int `json:"post_count,omitempty"`
}

// DisplayName returns the account's nick or username.
func (a *PublicAccount) DisplayName() string {
	if a == nil {
		return ""
	}
	if strings.TrimSpace(a.Nick) != "" {
		return strings.TrimSpace(a.Nick)
	}
	return strings.TrimSpace(a.Name)
}

// EffectiveUsernameColor returns the account's UsernameColor when its Stellar
// membership tier permits it, or nil otherwise.
func (a *PublicAccount) EffectiveUsernameColor() *UsernameColor {
	if a == nil || a.Profile == nil {
		return nil
	}
	return effectiveUsernameColor(a.Profile.UsernameColor, a.PerkSubscription)
}

// AccountPresenceActivity is one live or historical presence activity as the
// account timeline and the presence endpoint carry it (SnPresenceActivity).
type AccountPresenceActivity struct {
	ID             string         `json:"id"`
	Type           string         `json:"type"`
	Provider       string         `json:"provider"`
	ManualID       string         `json:"manual_id"`
	Title          string         `json:"title"`
	Subtitle       string         `json:"subtitle"`
	Caption        string         `json:"caption"`
	TitleURL       string         `json:"title_url"`
	SubtitleURL    string         `json:"subtitle_url"`
	SmallImage     string         `json:"small_image"`
	LargeImage     string         `json:"large_image"`
	Meta           map[string]any `json:"meta"`
	LeaseMinutes   int            `json:"lease_minutes"`
	LeaseExpiresAt *time.Time     `json:"lease_expires_at"`
	StartedAt      *time.Time     `json:"started_at"`
	EndedAt        *time.Time     `json:"ended_at"`
	AccountID      string         `json:"account_id"`
	CreatedAt      time.Time      `json:"created_at"`
	UpdatedAt      time.Time      `json:"updated_at"`
}

// UnmarshalJSON accepts the string slugs as well as the numeric and enum-name
// spellings of the activity type, normalising it to a lower-case slug.
func (a *AccountPresenceActivity) UnmarshalJSON(data []byte) error {
	var raw struct {
		ID             string          `json:"id"`
		Type           json.RawMessage `json:"type"`
		Provider       string          `json:"provider"`
		ManualID       string          `json:"manual_id"`
		Title          string          `json:"title"`
		Subtitle       string          `json:"subtitle"`
		Caption        string          `json:"caption"`
		TitleURL       string          `json:"title_url"`
		SubtitleURL    string          `json:"subtitle_url"`
		SmallImage     string          `json:"small_image"`
		LargeImage     string          `json:"large_image"`
		Meta           map[string]any  `json:"meta"`
		LeaseMinutes   int             `json:"lease_minutes"`
		LeaseExpiresAt *time.Time      `json:"lease_expires_at"`
		StartedAt      *time.Time      `json:"started_at"`
		EndedAt        *time.Time      `json:"ended_at"`
		AccountID      string          `json:"account_id"`
		CreatedAt      time.Time       `json:"created_at"`
		UpdatedAt      time.Time       `json:"updated_at"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	*a = AccountPresenceActivity{
		ID:             raw.ID,
		Type:           presenceActivityKind(raw.Type),
		Provider:       raw.Provider,
		ManualID:       raw.ManualID,
		Title:          raw.Title,
		Subtitle:       raw.Subtitle,
		Caption:        raw.Caption,
		TitleURL:       raw.TitleURL,
		SubtitleURL:    raw.SubtitleURL,
		SmallImage:     raw.SmallImage,
		LargeImage:     raw.LargeImage,
		Meta:           raw.Meta,
		LeaseMinutes:   raw.LeaseMinutes,
		LeaseExpiresAt: raw.LeaseExpiresAt,
		StartedAt:      raw.StartedAt,
		EndedAt:        raw.EndedAt,
		AccountID:      raw.AccountID,
		CreatedAt:      raw.CreatedAt,
		UpdatedAt:      raw.UpdatedAt,
	}
	return nil
}

// presenceActivityKind normalises the wire spellings of an activity type to
// the free-form slug the client uses ("gaming", "music", "workout", ...).
func presenceActivityKind(raw json.RawMessage) string {
	text := strings.TrimSpace(stringValue(raw))
	if text != "" {
		switch strings.ToLower(text) {
		case "gaming":
			return "gaming"
		case "music":
			return "music"
		case "workout":
			return "workout"
		}
		return strings.ToLower(text)
	}
	switch flexibleEnum(raw, nil) {
	case 1:
		return "gaming"
	case 2:
		return "music"
	case 3:
		return "workout"
	default:
		return ""
	}
}

// Kind is the activity's type slug, lower-cased.
func (a AccountPresenceActivity) Kind() string {
	return strings.ToLower(strings.TrimSpace(a.Type))
}

// AccountTimelineServiceEvent is one persisted service event on an account's
// timeline (Stargate account_timeline_events), present when the client asked
// for the timeline.service-events capability.
type AccountTimelineServiceEvent struct {
	ID        string         `json:"id"`
	CreatedAt time.Time      `json:"created_at"`
	EventType string         `json:"event_type"`
	Source    string         `json:"source"`
	Payload   map[string]any `json:"payload"`
}

// AccountProfileTimelineItem is one entry of an account's public activity
// timeline with every event kind decoded: a status change (0), a presence
// activity (1), or a service event (2).
type AccountProfileTimelineItem struct {
	ID        string                       `json:"id"`
	CreatedAt time.Time                    `json:"created_at"`
	EventType int                          `json:"event_type"`
	Status    *AccountStatus               `json:"status"`
	Activity  *AccountPresenceActivity     `json:"activity"`
	Event     *AccountTimelineServiceEvent `json:"event"`
}

// AccountProfileTimelinePage is one response of ListAccountProfileTimeline.
type AccountProfileTimelinePage struct {
	Items []AccountProfileTimelineItem
	Total int
}

// GetAccountByUsername fetches an account's public record by username
// (GET /stargate/accounts/{name}).
func (c *Client) GetAccountByUsername(ctx context.Context, name string) (PublicAccount, error) {
	var acc PublicAccount
	path := "/stargate/accounts/" + url.PathEscape(strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(name), "@")))
	if _, err := c.getJSON(ctx, path, nil, &acc); err != nil {
		return PublicAccount{}, err
	}
	return acc, nil
}

// GetAccountByID fetches an account's public record by id
// (GET /stargate/accounts/id/{id}).
func (c *Client) GetAccountByID(ctx context.Context, id string) (PublicAccount, error) {
	var acc PublicAccount
	path := "/stargate/accounts/id/" + url.PathEscape(strings.TrimSpace(id))
	if _, err := c.getJSON(ctx, path, nil, &acc); err != nil {
		return PublicAccount{}, err
	}
	return acc, nil
}

// GetAccountPublishers lists the publishers owned by an account
// (GET /sphere/publishers/of/{accountId}).
func (c *Client) GetAccountPublishers(ctx context.Context, accountID string) ([]Publisher, error) {
	var list []Publisher
	path := "/sphere/publishers/of/" + url.PathEscape(strings.TrimSpace(accountID))
	if _, err := c.getJSON(ctx, path, nil, &list); err != nil {
		return nil, err
	}
	return list, nil
}

// ListAccountProfileTimeline fetches an account's public activity timeline
// with presence activities and service events decoded
// (GET /stargate/accounts/{name}/timeline). It declares the
// timeline.service-events capability so the server includes service events.
func (c *Client) ListAccountProfileTimeline(ctx context.Context, name string, offset, take int) (AccountProfileTimelinePage, error) {
	if take <= 0 {
		take = 20
	}
	params := url.Values{}
	params.Set("offset", strconv.Itoa(max(offset, 0)))
	params.Set("take", strconv.Itoa(take))
	path := "/stargate/accounts/" + url.PathEscape(strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(name), "@"))) + "/timeline"
	var items []AccountProfileTimelineItem
	total, err := c.getJSONWithHeaders(ctx, path, params, map[string]string{
		"X-Client-Capabilities": "timeline.service-events",
	}, &items)
	if err != nil {
		return AccountProfileTimelinePage{}, err
	}
	return AccountProfileTimelinePage{Items: items, Total: total}, nil
}

// pulsarDomainToPresenceType maps Pulsar media domains onto the presence
// activity taxonomy Solian's UI renders, as pulsarDomainToType does.
func pulsarDomainToPresenceType(domain string) string {
	switch strings.ToLower(strings.TrimSpace(domain)) {
	case "", "custom":
		return "other"
	case "video", "anime":
		return "entertainment"
	case "book", "literature":
		return "reading"
	default:
		return strings.ToLower(strings.TrimSpace(domain))
	}
}

// pulsarSessionPresenceActivity bridges a Pulsar live session to the SnPresenceActivity
// shape the presence UI renders, matching pulsarActivityFromJson in Solian.
func pulsarSessionPresenceActivity(session PulsarActiveSession) AccountPresenceActivity {
	meta := map[string]any{}
	for k, v := range session.Meta {
		meta[k] = v
	}
	if session.ProgressSeconds > 0 {
		if _, ok := meta["progress_ms"]; !ok {
			meta["progress_ms"] = float64(session.ProgressSeconds * 1000)
		}
	}
	if session.DurationSeconds > 0 {
		if _, ok := meta["track_duration_ms"]; !ok {
			meta["track_duration_ms"] = float64(session.DurationSeconds * 1000)
		}
	}
	if len(meta) == 0 {
		meta = nil
	}
	titleURL := strings.TrimSpace(session.TitleURL)
	if titleURL == "" {
		titleURL = activityMetaString(meta, "title_url")
	}
	subtitleURL := strings.TrimSpace(session.SubtitleURL)
	if subtitleURL == "" {
		subtitleURL = activityMetaString(meta, "subtitle_url")
	}
	largeImage := strings.TrimSpace(session.LargeImage)
	if largeImage == "" {
		largeImage = strings.TrimSpace(session.ArtworkURL)
	}
	created := time.Time{}
	if session.CreatedAt != nil {
		created = *session.CreatedAt
	} else if session.StartedAt != nil {
		created = *session.StartedAt
	} else {
		created = time.Now().UTC()
	}
	updated := created
	if session.UpdatedAt != nil {
		updated = *session.UpdatedAt
	}
	return AccountPresenceActivity{
		ID:             session.ID,
		Type:           pulsarDomainToPresenceType(session.Domain),
		Provider:       session.Provider,
		ManualID:       session.ManualID,
		Title:          session.Title,
		Subtitle:       session.Subtitle,
		Caption:        session.Caption,
		TitleURL:       titleURL,
		SubtitleURL:    subtitleURL,
		SmallImage:     session.SmallImage,
		LargeImage:     largeImage,
		Meta:           meta,
		LeaseMinutes:   session.LeaseMinutes,
		LeaseExpiresAt: session.LeaseExpiresAt,
		StartedAt:      session.StartedAt,
		EndedAt:        session.EndedAt,
		AccountID:      session.AccountID,
		CreatedAt:      created,
		UpdatedAt:      updated,
	}
}

func activityMetaString(meta map[string]any, key string) string {
	if meta == nil {
		return ""
	}
	if v, ok := meta[key].(string); ok {
		return strings.TrimSpace(v)
	}
	return ""
}

// ListAccountPresenceActivities fetches an account's current presence
// activities from Pulsar's now-playing endpoint
// (GET /pulsar/users/{identifier}/now-playing), bridging each live session
// into the presence activity shape, as Solian's presenceActivitiesProvider
// does. The identifier may be an account ID or username.
func (c *Client) ListAccountPresenceActivities(ctx context.Context, identifier string) ([]AccountPresenceActivity, error) {
	sessions, err := c.ListPulsarUserNowPlaying(ctx, identifier)
	if err != nil {
		return nil, err
	}
	list := make([]AccountPresenceActivity, 0, len(sessions))
	for _, session := range sessions {
		list = append(list, pulsarSessionPresenceActivity(session))
	}
	return list, nil
}

// getJSONWithHeaders is getJSON with extra request headers, for endpoints that
// negotiate optional payloads through a client-capability header.
func (c *Client) getJSONWithHeaders(ctx context.Context, path string, params url.Values, headers map[string]string, dst any) (int, error) {
	endpoint := c.Server + path
	if len(params) > 0 {
		endpoint += "?" + params.Encode()
	}
	resp, err := c.doWithAuthRetry(ctx, c.HTTP, true, func(tok string) (*http.Request, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Accept", "application/json")
		req.Header.Set("User-Agent", "SolianNext/0.1 (IUF)")
		for key, value := range headers {
			req.Header.Set(key, value)
		}
		if tok != "" {
			req.Header.Set("Authorization", "Bearer "+tok)
		}
		return req, nil
	})
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return 0, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return 0, newAPIError(resp, body, path)
	}
	if err := json.Unmarshal(body, dst); err != nil {
		return 0, &DecodeError{Path: path, Err: err}
	}
	total := 0
	if raw := resp.Header.Get("X-Total"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil {
			total = n
		}
	}
	return total, nil
}
