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

// Pulsar lives behind the Blade gateway at /pulsar, which prefixes requests to
// the Pulsar service's /api group. The paths below are the external ones the
// Flutter client uses (PulsarClient in lib/activity/pulsar_pod.dart) and match
// LightHouse's internal/pulsar modules.

// Pulsar media domain names, matching LightHouse model.Domain*.
const (
	PulsarDomainMusic      = "music"
	PulsarDomainGaming     = "gaming"
	PulsarDomainVideo      = "video"
	PulsarDomainAnime      = "anime"
	PulsarDomainBook       = "book"
	PulsarDomainLiterature = "literature"
	PulsarDomainCustom     = "custom"
)

// PulsarMediaDomains are the domains a shelf or favourite filter offers;
// custom is left to explicit payloads.
var PulsarMediaDomains = []string{
	PulsarDomainMusic, PulsarDomainGaming, PulsarDomainVideo,
	PulsarDomainAnime, PulsarDomainBook, PulsarDomainLiterature,
}

// Pulsar collection item statuses, matching LightHouse model.Status*.
const (
	PulsarStatusPlanToWatch = "plan_to_watch"
	PulsarStatusWatching    = "watching"
	PulsarStatusCompleted   = "completed"
	PulsarStatusOnHold      = "on_hold"
	PulsarStatusDropped     = "dropped"
)

// PulsarWorkStatuses are the statuses a tracked work may carry, in the order
// the quick-status picker shows them.
var PulsarWorkStatuses = []string{
	PulsarStatusWatching, PulsarStatusPlanToWatch, PulsarStatusCompleted,
	PulsarStatusOnHold, PulsarStatusDropped,
}

// Pulsar collection kinds, matching LightHouse model.Kind*.
const (
	PulsarKindPlaylist  = "playlist"
	PulsarKindWatchlist = "watchlist"
	PulsarKindBacklog   = "backlog"
	PulsarKindReading   = "reading"
	PulsarKindFavorites = "favorites"
	PulsarKindCustom    = "custom"
)

// PulsarCollectionKinds are the kinds a user may pick when creating a shelf.
// Favourites are created by the server on first use and never picked by hand.
var PulsarCollectionKinds = []string{
	PulsarKindPlaylist, PulsarKindWatchlist, PulsarKindBacklog, PulsarKindReading, PulsarKindCustom,
}

// Pulsar favourite entry kinds, matching LightHouse model.Favourite*.
const (
	PulsarFavouriteTrack    = "track"
	PulsarFavouriteAlbum    = "album"
	PulsarFavouritePlaylist = "playlist"
)

// PulsarFavouriteKinds are the kinds a favourite entry may carry.
var PulsarFavouriteKinds = []string{
	PulsarFavouriteTrack, PulsarFavouriteAlbum, PulsarFavouritePlaylist,
}

// PulsarCollectionKindForDomain returns the shelf kind a domain tracks works
// in. Literature reads, so it belongs in a reading list; other domains keep
// a watchlist, matching LightHouse's DefaultCollectionKind and Solian's
// trackingForDomain.
func PulsarCollectionKindForDomain(domain string) string {
	if domain == PulsarDomainLiterature {
		return PulsarKindReading
	}
	if domain == PulsarDomainMusic {
		return PulsarKindPlaylist
	}
	return PulsarKindWatchlist
}

// PulsarCatalogItem is one media record from /pulsar/catalog (LightHouse
// model.CatalogItem).
type PulsarCatalogItem struct {
	ID              string     `json:"id"`
	Domain          string     `json:"domain"`
	Slug            string     `json:"slug,omitempty"`
	URN             string     `json:"urn,omitempty"`
	Provider        string     `json:"provider"`
	ProviderKey     string     `json:"provider_key,omitempty"`
	Title           string     `json:"title"`
	Subtitle        string     `json:"subtitle,omitempty"`
	Caption         string     `json:"caption,omitempty"`
	Description     string     `json:"description,omitempty"`
	ArtworkURL      string     `json:"artwork_url,omitempty"`
	BannerURL       string     `json:"banner_url,omitempty"`
	DurationSeconds int        `json:"duration_seconds"`
	ReleaseDate     string     `json:"release_date,omitempty"`
	CreatedAt       *time.Time `json:"created_at,omitempty"`
	UpdatedAt       *time.Time `json:"updated_at,omitempty"`
}

// PulsarScrobble is one playback record from /pulsar/history (LightHouse
// model.Scrobble).
type PulsarScrobble struct {
	ID              string             `json:"id"`
	AccountID       string             `json:"account_id"`
	CatalogID       string             `json:"catalog_id,omitempty"`
	Domain          string             `json:"domain"`
	ClientName      string             `json:"client_name"`
	Title           string             `json:"title"`
	Subtitle        string             `json:"subtitle,omitempty"`
	Caption         string             `json:"caption,omitempty"`
	ArtworkURL      string             `json:"artwork_url,omitempty"`
	ListenedSeconds int                `json:"listened_seconds"`
	DurationSeconds int                `json:"duration_seconds"`
	PlayedAt        time.Time          `json:"played_at"`
	IsImported      bool               `json:"is_imported"`
	CreatedAt       *time.Time         `json:"created_at,omitempty"`
	CatalogItem     *PulsarCatalogItem `json:"catalog_item,omitempty"`
}

// PulsarCollectionItem is one entry of a shelf or the favourites list
// (LightHouse model.CollectionItem).
type PulsarCollectionItem struct {
	ID             string             `json:"id"`
	CollectionID   string             `json:"collection_id"`
	CatalogID      string             `json:"catalog_id,omitempty"`
	Position       int                `json:"position"`
	Note           string             `json:"note,omitempty"`
	Rating         *int               `json:"rating,omitempty"`
	Status         string             `json:"status,omitempty"`
	Progress       *int               `json:"progress,omitempty"`
	VolumeProgress *int               `json:"volume_progress,omitempty"`
	Kind           string             `json:"kind,omitempty"`
	CatalogItem    *PulsarCatalogItem `json:"catalog_item,omitempty"`
	CreatedAt      *time.Time         `json:"created_at,omitempty"`
	UpdatedAt      *time.Time         `json:"updated_at,omitempty"`
}

// DisplayTitle is the item's visible title: its catalog record's title, or
// the trimmed title when the record was created inline.
func (i PulsarCollectionItem) DisplayTitle() string {
	if i.CatalogItem != nil {
		return strings.TrimSpace(i.CatalogItem.Title)
	}
	return ""
}

// DisplaySubtitle is the item's secondary line, empty when unset.
func (i PulsarCollectionItem) DisplaySubtitle() string {
	if i.CatalogItem == nil {
		return ""
	}
	return strings.TrimSpace(i.CatalogItem.Subtitle)
}

// DisplayArtwork is the item's cover URL, empty when unset.
func (i PulsarCollectionItem) DisplayArtwork() string {
	if i.CatalogItem == nil {
		return ""
	}
	return strings.TrimSpace(i.CatalogItem.ArtworkURL)
}

// DisplayDomain is the item's media domain, falling back to custom when the
// linked catalog record is missing.
func (i PulsarCollectionItem) DisplayDomain() string {
	if i.CatalogItem != nil && strings.TrimSpace(i.CatalogItem.Domain) != "" {
		return strings.TrimSpace(i.CatalogItem.Domain)
	}
	return PulsarDomainCustom
}

// PulsarCollection is a shelf: a named, ordered list of collection items
// (LightHouse model.Collection).
type PulsarCollection struct {
	ID          string                 `json:"id"`
	AccountID   string                 `json:"account_id"`
	Domain      string                 `json:"domain"`
	Kind        string                 `json:"kind"`
	Name        string                 `json:"name"`
	Description string                 `json:"description,omitempty"`
	IsPublic    bool                   `json:"is_public"`
	ArtworkURL  string                 `json:"artwork_url,omitempty"`
	Items       []PulsarCollectionItem `json:"items,omitempty"`
	CreatedAt   *time.Time             `json:"created_at,omitempty"`
	UpdatedAt   *time.Time             `json:"updated_at,omitempty"`
}

// PulsarCollectionQuery selects a page of the signed-in account's shelves.
type PulsarCollectionQuery struct {
	Domain string
	Kind   string
	Offset int
	Take   int
}

// PulsarCollectionInput is the payload for creating a shelf.
type PulsarCollectionInput struct {
	Name        string
	Domain      string
	Kind        string
	Description string
	IsPublic    *bool
	ArtworkURL  string
}

// PulsarCollectionUpdate describes a shelf update. Nil fields are left
// untouched by the server; a pointer to an empty string clears description
// or artwork.
type PulsarCollectionUpdate struct {
	Name        string
	Description *string
	IsPublic    *bool
	ArtworkURL  *string
}

// PulsarCollectionItemInput is the payload for adding an item to a shelf.
// Either CatalogID selects an existing catalog record, or Title (with the
// optional metadata) asks the server to create one inline.
type PulsarCollectionItemInput struct {
	CatalogID       string
	Title           string
	Subtitle        string
	Caption         string
	ArtworkURL      string
	Provider        string
	ProviderKey     string
	DurationSeconds int
	Position        int
	Note            string
	Rating          *int
	Status          string
	Progress        *int
	VolumeProgress  *int
}

// PulsarCollectionItemUpdate describes a progress/status/rating/note change
// on one shelf item. Nil fields are left untouched.
type PulsarCollectionItemUpdate struct {
	Note           *string
	Rating         *int
	Status         *string
	Progress       *int
	VolumeProgress *int
}

// PulsarFavouriteInput puts one thing into the account's favourites for a
// domain: either an existing catalog record by ID, or an inline title.
type PulsarFavouriteInput struct {
	Domain          string
	CatalogID       string
	Title           string
	Subtitle        string
	Caption         string
	ArtworkURL      string
	Provider        string
	ProviderKey     string
	DurationSeconds int
	Kind            string
}

// PulsarScrobbleInput is one manual playback record submitted through
// POST /pulsar/scrobbles.
type PulsarScrobbleInput struct {
	Domain          string
	Title           string
	Subtitle        string
	Caption         string
	ArtworkURL      string
	CatalogID       string
	URN             string
	ListenedSeconds int
	DurationSeconds int
	ClientName      string
}

// PulsarActiveSession is a live now-playing record from /pulsar/sessions
// (LightHouse model.ActiveSession). The Dart client bridges the same shape
// into SnPresenceActivity through pulsarActivityFromJson.
type PulsarActiveSession struct {
	ID              string             `json:"id"`
	AccountID       string             `json:"account_id"`
	CatalogID       string             `json:"catalog_id,omitempty"`
	Domain          string             `json:"domain"`
	Provider        string             `json:"provider,omitempty"`
	ManualID        string             `json:"manual_id"`
	Title           string             `json:"title"`
	Subtitle        string             `json:"subtitle,omitempty"`
	Caption         string             `json:"caption,omitempty"`
	ArtworkURL      string             `json:"artwork_url,omitempty"`
	LargeImage      string             `json:"large_image,omitempty"`
	SmallImage      string             `json:"small_image,omitempty"`
	TitleURL        string             `json:"title_url,omitempty"`
	SubtitleURL     string             `json:"subtitle_url,omitempty"`
	ProgressSeconds int                `json:"progress_seconds"`
	DurationSeconds int                `json:"duration_seconds"`
	IsPaused        bool               `json:"is_paused"`
	LeaseMinutes    int                `json:"lease_minutes"`
	LeaseExpiresAt  *time.Time         `json:"lease_expires_at,omitempty"`
	StartedAt       *time.Time         `json:"started_at,omitempty"`
	EndedAt         *time.Time         `json:"ended_at,omitempty"`
	Meta            map[string]any     `json:"meta,omitempty"`
	CreatedAt       *time.Time         `json:"created_at,omitempty"`
	UpdatedAt       *time.Time         `json:"updated_at,omitempty"`
	CatalogItem     *PulsarCatalogItem `json:"catalog_item,omitempty"`
}

// PulsarTopEntity is one aggregated leader row of media stats (LightHouse
// store.TopEntity).
type PulsarTopEntity struct {
	Name       string `json:"name"`
	Subtitle   string `json:"subtitle,omitempty"`
	Count      int    `json:"count"`
	Seconds    int    `json:"seconds"`
	ArtworkURL string `json:"artwork_url,omitempty"`
}

// PulsarMediaStats aggregates an account's playback history (LightHouse
// store.MediaStats). GetPulsarMyStats and GetPulsarUserStats answer it.
type PulsarMediaStats struct {
	AccountID       string            `json:"account_id"`
	Domain          string            `json:"domain,omitempty"`
	TotalScrobbles  int               `json:"total_scrobbles"`
	TotalSeconds    int               `json:"total_seconds"`
	TopItems        []PulsarTopEntity `json:"top_items"`
	TopCreators     []PulsarTopEntity `json:"top_creators"`
	DomainBreakdown map[string]int    `json:"domain_breakdown"`
	DaysActive      int               `json:"days_active"`
	MostProductive  *PulsarTopEntity  `json:"most_active_day,omitempty"`
}

// PulsarReview is one account's rating and note on a catalog item
// (LightHouse model.Review).
type PulsarReview struct {
	ID        string     `json:"id"`
	AccountID string     `json:"account_id"`
	CatalogID string     `json:"catalog_id"`
	Rating    *int       `json:"rating,omitempty"`
	Body      string     `json:"body,omitempty"`
	CreatedAt *time.Time `json:"created_at,omitempty"`
	UpdatedAt *time.Time `json:"updated_at,omitempty"`
}

// PulsarReviewStats aggregates ratings, tracking statuses, and plays of one
// catalog item (LightHouse store.ReviewStats).
type PulsarReviewStats struct {
	Average       float64        `json:"average"`
	Count         int            `json:"count"`
	ReviewCount   int            `json:"review_count"`
	Distribution  map[int]int    `json:"distribution"`
	StatusCounts  map[string]int `json:"status_counts"`
	TrackerCount  int            `json:"tracker_count"`
	ScrobbleCount int            `json:"scrobble_count"`
}

// PulsarReviewQuery selects a page of reviews of one catalog item.
type PulsarReviewQuery struct {
	CatalogID   string
	FriendsOnly bool
	Offset      int
	Take        int
}

// PulsarReviewInput writes the signed-in account's review of a catalog item.
// The server rejects an empty Body, so callers omit it instead of sending "".
type PulsarReviewInput struct {
	CatalogID string
	Rating    *int
	Body      *string
}

// PulsarCatalogQuery selects a page of the Pulsar catalog search.
type PulsarCatalogQuery struct {
	Query  string
	Domain string
	Offset int
	Take   int
}

// PulsarBangumiCollection is one shelf mirrored from Bangumi.
type PulsarBangumiCollection struct {
	Domain       string `json:"domain"`
	CollectionID string `json:"collection_id"`
	Name         string `json:"name"`
	Scope        string `json:"scope,omitempty"`
	Items        int    `json:"items"`
}

// PulsarBangumiConnection is the account's Bangumi link and sync preference
// state from /pulsar/bangumi/connection. Token values never reach the client.
type PulsarBangumiConnection struct {
	Linked         bool                      `json:"linked"`
	Configured     bool                      `json:"configured"`
	Provider       string                    `json:"provider"`
	RemoteUserID   string                    `json:"remote_user_id,omitempty"`
	RemoteUsername string                    `json:"remote_username,omitempty"`
	Nickname       string                    `json:"nickname,omitempty"`
	AvatarURL      string                    `json:"avatar_url,omitempty"`
	SyncEnabled    bool                      `json:"sync_enabled"`
	ConflictPolicy string                    `json:"conflict_policy"`
	LastSyncedAt   *time.Time                `json:"last_synced_at,omitempty"`
	LastError      string                    `json:"last_error,omitempty"`
	LinkedAt       *time.Time                `json:"linked_at,omitempty"`
	Collections    []PulsarBangumiCollection `json:"collections"`
}

// PulsarBangumiUpdate changes Bangumi background sync and conflict handling.
// Nil fields are left untouched.
type PulsarBangumiUpdate struct {
	SyncEnabled    *bool
	ConflictPolicy *string
}

// PulsarBangumiSyncResult summarises one POST /pulsar/bangumi/sync run.
type PulsarBangumiSyncResult struct {
	Pulled    int `json:"pulled"`
	Pushed    int `json:"pushed"`
	Removed   int `json:"removed"`
	Conflicts int `json:"conflicts"`
	Skipped   int `json:"skipped"`
	Failed    int `json:"failed"`
}

// pulsarIsNotFound reports whether err is a 404 from the Pulsar API, which
// several endpoints use to mean "nothing recorded yet" rather than failure.
func pulsarIsNotFound(err error) bool {
	var apiErr *APIError
	return errors.As(err, &apiErr) && apiErr.Status == http.StatusNotFound
}

func pulsarPath(parts ...string) string {
	var b strings.Builder
	b.WriteString("/pulsar")
	for _, part := range parts {
		b.WriteString("/")
		b.WriteString(url.PathEscape(part))
	}
	return b.String()
}

func pulsarTake(take, def int) int {
	if take <= 0 {
		return def
	}
	return take
}

func pulsarPageParams(offset, take int) url.Values {
	params := url.Values{}
	params.Set("offset", strconv.Itoa(max(offset, 0)))
	params.Set("take", strconv.Itoa(take))
	return params
}

func pulsarJSONString(raw string) (string, bool) {
	raw = strings.TrimSpace(raw)
	return raw, raw != ""
}

func pulsarWithQuery(path string, params url.Values) string {
	if len(params) == 0 {
		return path
	}
	return path + "?" + params.Encode()
}

// ── Shelves (collections) ────────────────────────────────────────────────

// ListPulsarCollections lists the signed-in account's shelves
// (GET /pulsar/collections). The server answers collection summaries without
// their items; call GetPulsarCollection for one with its items.
func (c *Client) ListPulsarCollections(ctx context.Context, q PulsarCollectionQuery) ([]PulsarCollection, int, error) {
	params := pulsarPageParams(q.Offset, pulsarTake(q.Take, 50))
	if domain := strings.TrimSpace(q.Domain); domain != "" {
		params.Set("domain", domain)
	}
	if kind := strings.TrimSpace(q.Kind); kind != "" {
		params.Set("kind", kind)
	}
	var list []PulsarCollection
	total, err := c.getJSON(ctx, pulsarPath("collections"), params, &list)
	if err != nil {
		return nil, 0, err
	}
	return list, total, nil
}

// GetPulsarCollection fetches one shelf with its items
// (GET /pulsar/collections/{id}).
func (c *Client) GetPulsarCollection(ctx context.Context, id string) (PulsarCollection, error) {
	var coll PulsarCollection
	if _, err := c.getJSON(ctx, pulsarPath("collections", strings.TrimSpace(id)), nil, &coll); err != nil {
		return PulsarCollection{}, err
	}
	return coll, nil
}

// ListPulsarDefaultCollections materialises and returns the shelves a domain
// starts with (GET /pulsar/collections/defaults). Literature gets a reading
// list; other domains answer an empty list. A 404 from an older server reads
// as "no defaults".
func (c *Client) ListPulsarDefaultCollections(ctx context.Context, domain string) ([]PulsarCollection, error) {
	if strings.TrimSpace(domain) == "" {
		domain = PulsarDomainMusic
	}
	params := url.Values{}
	params.Set("domain", domain)
	var list []PulsarCollection
	if _, err := c.getJSON(ctx, pulsarPath("collections", "defaults"), params, &list); err != nil {
		if pulsarIsNotFound(err) {
			return nil, nil
		}
		return nil, err
	}
	return list, nil
}

// CreatePulsarCollection creates a shelf (POST /pulsar/collections).
func (c *Client) CreatePulsarCollection(ctx context.Context, in PulsarCollectionInput) (PulsarCollection, error) {
	payload := map[string]any{}
	if name := strings.TrimSpace(in.Name); name != "" {
		payload["name"] = name
	}
	if domain := strings.TrimSpace(in.Domain); domain != "" {
		payload["domain"] = domain
	}
	if kind := strings.TrimSpace(in.Kind); kind != "" {
		payload["kind"] = kind
	}
	if desc := strings.TrimSpace(in.Description); desc != "" {
		payload["description"] = desc
	}
	if in.IsPublic != nil {
		payload["is_public"] = *in.IsPublic
	}
	if artwork := strings.TrimSpace(in.ArtworkURL); artwork != "" {
		payload["artwork_url"] = artwork
	}
	var coll PulsarCollection
	if err := c.postJSON(ctx, pulsarPath("collections"), payload, &coll); err != nil {
		return PulsarCollection{}, err
	}
	return coll, nil
}

// UpdatePulsarCollection updates a shelf (PUT /pulsar/collections/{id}).
func (c *Client) UpdatePulsarCollection(ctx context.Context, id string, upd PulsarCollectionUpdate) (PulsarCollection, error) {
	payload := map[string]any{}
	if name := strings.TrimSpace(upd.Name); name != "" {
		payload["name"] = name
	}
	if upd.Description != nil {
		payload["description"] = *upd.Description
	}
	if upd.IsPublic != nil {
		payload["is_public"] = *upd.IsPublic
	}
	if upd.ArtworkURL != nil {
		payload["artwork_url"] = *upd.ArtworkURL
	}
	var coll PulsarCollection
	if err := c.putJSON(ctx, pulsarPath("collections", strings.TrimSpace(id)), payload, &coll); err != nil {
		return PulsarCollection{}, err
	}
	return coll, nil
}

// DeletePulsarCollection deletes a shelf and its items
// (DELETE /pulsar/collections/{id}).
func (c *Client) DeletePulsarCollection(ctx context.Context, id string) error {
	return c.deleteJSON(ctx, pulsarPath("collections", strings.TrimSpace(id)), nil, nil)
}

// AddPulsarCollectionItem adds an item to a shelf
// (POST /pulsar/collections/{id}/items).
func (c *Client) AddPulsarCollectionItem(ctx context.Context, collectionID string, in PulsarCollectionItemInput) (PulsarCollectionItem, error) {
	payload := map[string]any{}
	if id, ok := pulsarJSONString(in.CatalogID); ok {
		payload["catalog_id"] = id
	}
	if title, ok := pulsarJSONString(in.Title); ok {
		payload["title"] = title
	}
	if v, ok := pulsarJSONString(in.Subtitle); ok {
		payload["subtitle"] = v
	}
	if v, ok := pulsarJSONString(in.Caption); ok {
		payload["caption"] = v
	}
	if v, ok := pulsarJSONString(in.ArtworkURL); ok {
		payload["artwork_url"] = v
	}
	if v, ok := pulsarJSONString(in.Provider); ok {
		payload["provider"] = v
	}
	if v, ok := pulsarJSONString(in.ProviderKey); ok {
		payload["provider_key"] = v
	}
	if in.DurationSeconds > 0 {
		payload["duration_seconds"] = in.DurationSeconds
	}
	if in.Position > 0 {
		payload["position"] = in.Position
	}
	if note, ok := pulsarJSONString(in.Note); ok {
		payload["note"] = note
	}
	if in.Rating != nil {
		payload["rating"] = *in.Rating
	}
	if status, ok := pulsarJSONString(in.Status); ok {
		payload["status"] = status
	}
	if in.Progress != nil {
		payload["progress"] = *in.Progress
	}
	if in.VolumeProgress != nil {
		payload["volume_progress"] = *in.VolumeProgress
	}
	var item PulsarCollectionItem
	if err := c.postJSON(ctx, pulsarPath("collections", strings.TrimSpace(collectionID), "items"), payload, &item); err != nil {
		return PulsarCollectionItem{}, err
	}
	return item, nil
}

// UpdatePulsarCollectionItem updates one item's status, rating, note, or
// reading progress (PATCH /pulsar/collections/{id}/items/{itemId}).
func (c *Client) UpdatePulsarCollectionItem(ctx context.Context, collectionID, itemID string, upd PulsarCollectionItemUpdate) (PulsarCollectionItem, error) {
	payload := map[string]any{}
	if upd.Note != nil {
		payload["note"] = *upd.Note
	}
	if upd.Rating != nil {
		payload["rating"] = *upd.Rating
	}
	if upd.Status != nil {
		payload["status"] = *upd.Status
	}
	if upd.Progress != nil {
		payload["progress"] = *upd.Progress
	}
	if upd.VolumeProgress != nil {
		payload["volume_progress"] = *upd.VolumeProgress
	}
	var item PulsarCollectionItem
	path := pulsarPath("collections", strings.TrimSpace(collectionID), "items", strings.TrimSpace(itemID))
	if err := c.patchJSON(ctx, path, payload, &item); err != nil {
		return PulsarCollectionItem{}, err
	}
	return item, nil
}

// RemovePulsarCollectionItem removes one item from a shelf
// (DELETE /pulsar/collections/{id}/items/{itemId}).
func (c *Client) RemovePulsarCollectionItem(ctx context.Context, collectionID, itemID string) error {
	path := pulsarPath("collections", strings.TrimSpace(collectionID), "items", strings.TrimSpace(itemID))
	return c.deleteJSON(ctx, path, nil, nil)
}

// ── Favourites ───────────────────────────────────────────────────────────

type pulsarFavouritesEnvelope struct {
	ID    string                 `json:"id"`
	Kind  string                 `json:"kind"`
	Items []PulsarCollectionItem `json:"items"`
	Total int                    `json:"total"`
}

// ListPulsarFavourites lists the account's favourites for one domain, newest
// first (GET /pulsar/collections/favourites?domain=). A 404 from an older
// server reads as an empty list.
func (c *Client) ListPulsarFavourites(ctx context.Context, domain string) ([]PulsarCollectionItem, error) {
	if strings.TrimSpace(domain) == "" {
		domain = PulsarDomainMusic
	}
	params := url.Values{}
	params.Set("domain", domain)
	var envelope pulsarFavouritesEnvelope
	if _, err := c.getJSON(ctx, pulsarPath("collections", "favourites"), params, &envelope); err != nil {
		if pulsarIsNotFound(err) {
			return nil, nil
		}
		return nil, err
	}
	return envelope.Items, nil
}

// SetPulsarFavourite puts one record into the account's favourites for a
// domain (PUT /pulsar/collections/favourites?domain=). It is idempotent.
func (c *Client) SetPulsarFavourite(ctx context.Context, in PulsarFavouriteInput) (PulsarCollectionItem, error) {
	domain := strings.TrimSpace(in.Domain)
	if domain == "" {
		domain = PulsarDomainMusic
	}
	params := url.Values{}
	params.Set("domain", domain)
	payload := map[string]any{}
	if id, ok := pulsarJSONString(in.CatalogID); ok {
		payload["catalog_id"] = id
	}
	if title, ok := pulsarJSONString(in.Title); ok {
		payload["title"] = title
	}
	if v, ok := pulsarJSONString(in.Subtitle); ok {
		payload["subtitle"] = v
	}
	if v, ok := pulsarJSONString(in.Caption); ok {
		payload["caption"] = v
	}
	if v, ok := pulsarJSONString(in.ArtworkURL); ok {
		payload["artwork_url"] = v
	}
	if v, ok := pulsarJSONString(in.Provider); ok {
		payload["provider"] = v
	}
	if v, ok := pulsarJSONString(in.ProviderKey); ok {
		payload["provider_key"] = v
	}
	if in.DurationSeconds > 0 {
		payload["duration_seconds"] = in.DurationSeconds
	}
	if kind, ok := pulsarJSONString(in.Kind); ok {
		payload["kind"] = kind
	}
	var item PulsarCollectionItem
	path := pulsarWithQuery(pulsarPath("collections", "favourites"), params)
	if err := c.putJSON(ctx, path, payload, &item); err != nil {
		return PulsarCollectionItem{}, err
	}
	return item, nil
}

// UnsetPulsarFavourite removes a catalog record from the account's
// favourites for a domain
// (DELETE /pulsar/collections/favourites/{catalogId}?domain=).
func (c *Client) UnsetPulsarFavourite(ctx context.Context, domain, catalogID string) error {
	if strings.TrimSpace(domain) == "" {
		domain = PulsarDomainMusic
	}
	path := pulsarWithQuery(pulsarPath("collections", "favourites", strings.TrimSpace(catalogID)), url.Values{"domain": {domain}})
	return c.deleteJSON(ctx, path, nil, nil)
}

// ── Another account's public shelves and favourites (profile tab) ────────

// ListPulsarUserShelves lists another account's public non-favourite shelves
// with their items (GET /pulsar/users/{identifier}/shelves).
func (c *Client) ListPulsarUserShelves(ctx context.Context, identifier string) ([]PulsarCollection, error) {
	var list []PulsarCollection
	if _, err := c.getJSON(ctx, pulsarPath("users", strings.TrimSpace(identifier), "shelves"), nil, &list); err != nil {
		if pulsarIsNotFound(err) {
			return nil, nil
		}
		return nil, err
	}
	return list, nil
}

// ListPulsarUserCollections lists another account's public shelves without
// their items (GET /pulsar/users/{identifier}/collections).
func (c *Client) ListPulsarUserCollections(ctx context.Context, identifier, domain, kind string, offset, take int) ([]PulsarCollection, int, error) {
	params := pulsarPageParams(offset, pulsarTake(take, 20))
	if v := strings.TrimSpace(domain); v != "" {
		params.Set("domain", v)
	}
	if v := strings.TrimSpace(kind); v != "" {
		params.Set("kind", v)
	}
	var list []PulsarCollection
	total, err := c.getJSON(ctx, pulsarPath("users", strings.TrimSpace(identifier), "collections"), params, &list)
	if err != nil {
		if pulsarIsNotFound(err) {
			return nil, 0, nil
		}
		return nil, 0, err
	}
	return list, total, nil
}

// ListPulsarUserFavourites lists another account's favourites for a domain
// when the collection is public or the caller may read it
// (GET /pulsar/users/{identifier}/favourites?domain=).
func (c *Client) ListPulsarUserFavourites(ctx context.Context, identifier, domain string) ([]PulsarCollectionItem, error) {
	if strings.TrimSpace(domain) == "" {
		domain = PulsarDomainMusic
	}
	params := url.Values{}
	params.Set("domain", domain)
	var envelope pulsarFavouritesEnvelope
	if _, err := c.getJSON(ctx, pulsarPath("users", strings.TrimSpace(identifier), "favourites"), params, &envelope); err != nil {
		if pulsarIsNotFound(err) {
			return nil, nil
		}
		return nil, err
	}
	return envelope.Items, nil
}

// ── History, stats, now playing ──────────────────────────────────────────

// ListPulsarMyHistory lists the signed-in account's playback records
// (GET /pulsar/history), newest first, optionally filtered by domain.
func (c *Client) ListPulsarMyHistory(ctx context.Context, domain string, offset, take int) ([]PulsarScrobble, int, error) {
	params := pulsarPageParams(offset, pulsarTake(take, 20))
	if v := strings.TrimSpace(domain); v != "" {
		params.Set("domain", v)
	}
	var list []PulsarScrobble
	total, err := c.getJSON(ctx, pulsarPath("history"), params, &list)
	if err != nil {
		return nil, 0, err
	}
	return list, total, nil
}

// ListPulsarUserHistory lists any account's public playback records
// (GET /pulsar/users/{identifier}/history). A 404 (unknown account) reads as
// an empty history, matching Solian's PulsarClient.
func (c *Client) ListPulsarUserHistory(ctx context.Context, identifier, domain string, offset, take int) ([]PulsarScrobble, int, error) {
	params := pulsarPageParams(offset, pulsarTake(take, 20))
	if v := strings.TrimSpace(domain); v != "" {
		params.Set("domain", v)
	}
	var list []PulsarScrobble
	total, err := c.getJSON(ctx, pulsarPath("users", strings.TrimSpace(identifier), "history"), params, &list)
	if err != nil {
		if pulsarIsNotFound(err) {
			return nil, 0, nil
		}
		return nil, 0, err
	}
	return list, total, nil
}

// SubmitPulsarScrobble records one manual playback
// (POST /pulsar/scrobbles). The batch envelope the endpoint accepts is filled
// with a single entry; empty optional fields are omitted.
func (c *Client) SubmitPulsarScrobble(ctx context.Context, in PulsarScrobbleInput) error {
	entry := map[string]any{
		"title":            strings.TrimSpace(in.Title),
		"listened_seconds": in.ListenedSeconds,
		"duration_seconds": in.DurationSeconds,
	}
	domain := strings.TrimSpace(in.Domain)
	if domain == "" {
		domain = PulsarDomainMusic
	}
	entry["domain"] = domain
	client := strings.TrimSpace(in.ClientName)
	if client == "" {
		client = "Solian"
	}
	entry["client_name"] = client
	if v, ok := pulsarJSONString(in.Subtitle); ok {
		entry["subtitle"] = v
	}
	if v, ok := pulsarJSONString(in.Caption); ok {
		entry["caption"] = v
	}
	if v, ok := pulsarJSONString(in.ArtworkURL); ok {
		entry["artwork_url"] = v
	}
	if v, ok := pulsarJSONString(in.CatalogID); ok {
		entry["catalog_id"] = v
	}
	if v, ok := pulsarJSONString(in.URN); ok {
		entry["urn"] = v
	}
	payload := map[string]any{"scrobbles": []map[string]any{entry}}
	return c.postJSON(ctx, pulsarPath("scrobbles"), payload, nil)
}

// DeletePulsarScrobble removes one of the account's playback records
// (DELETE /pulsar/scrobbles/{id}).
func (c *Client) DeletePulsarScrobble(ctx context.Context, id string) error {
	return c.deleteJSON(ctx, pulsarPath("scrobbles", strings.TrimSpace(id)), nil, nil)
}

// GetPulsarMyStats aggregates the signed-in account's playback history
// (GET /pulsar/stats). It answers nil when the server has no stats to give.
func (c *Client) GetPulsarMyStats(ctx context.Context, domain string) (*PulsarMediaStats, error) {
	params := url.Values{}
	if v := strings.TrimSpace(domain); v != "" {
		params.Set("domain", v)
	}
	var stats PulsarMediaStats
	if _, err := c.getJSON(ctx, pulsarWithQuery(pulsarPath("stats"), params), nil, &stats); err != nil {
		if pulsarIsNotFound(err) {
			return nil, nil
		}
		return nil, err
	}
	return &stats, nil
}

// GetPulsarUserStats aggregates any account's public playback history
// (GET /pulsar/users/{identifier}/stats). A 404 (unknown account) reads as
// nil, matching Solian's PulsarClient.
func (c *Client) GetPulsarUserStats(ctx context.Context, identifier, domain string) (*PulsarMediaStats, error) {
	params := url.Values{}
	if v := strings.TrimSpace(domain); v != "" {
		params.Set("domain", v)
	}
	var stats PulsarMediaStats
	path := pulsarWithQuery(pulsarPath("users", strings.TrimSpace(identifier), "stats"), params)
	if _, err := c.getJSON(ctx, path, nil, &stats); err != nil {
		if pulsarIsNotFound(err) {
			return nil, nil
		}
		return nil, err
	}
	return &stats, nil
}

// ListPulsarActiveSessions lists the signed-in account's live playback
// sessions (GET /pulsar/sessions/active).
func (c *Client) ListPulsarActiveSessions(ctx context.Context) ([]PulsarActiveSession, error) {
	var list []PulsarActiveSession
	if _, err := c.getJSON(ctx, pulsarPath("sessions", "active"), nil, &list); err != nil {
		return nil, err
	}
	return list, nil
}

// ListPulsarUserNowPlaying lists any account's live playback sessions
// (GET /pulsar/users/{identifier}/now-playing). A 404 (unknown account) reads
// as an empty list, matching Solian's PulsarClient.
func (c *Client) ListPulsarUserNowPlaying(ctx context.Context, identifier string) ([]PulsarActiveSession, error) {
	var list []PulsarActiveSession
	if _, err := c.getJSON(ctx, pulsarPath("users", strings.TrimSpace(identifier), "now-playing"), nil, &list); err != nil {
		if pulsarIsNotFound(err) {
			return nil, nil
		}
		return nil, err
	}
	return list, nil
}

// ── Catalog and reviews ──────────────────────────────────────────────────

// GetPulsarCatalogItem fetches one catalog record
// (GET /pulsar/catalog/{id}).
func (c *Client) GetPulsarCatalogItem(ctx context.Context, id string) (PulsarCatalogItem, error) {
	var item PulsarCatalogItem
	if _, err := c.getJSON(ctx, pulsarPath("catalog", strings.TrimSpace(id)), nil, &item); err != nil {
		return PulsarCatalogItem{}, err
	}
	return item, nil
}

// SearchPulsarCatalog searches catalog records by title, optionally inside
// one domain (GET /pulsar/catalog?q=&domain=&offset=&take=).
func (c *Client) SearchPulsarCatalog(ctx context.Context, q PulsarCatalogQuery) ([]PulsarCatalogItem, int, error) {
	params := pulsarPageParams(q.Offset, pulsarTake(q.Take, 20))
	if query := strings.TrimSpace(q.Query); query != "" {
		params.Set("q", query)
	}
	if domain := strings.TrimSpace(q.Domain); domain != "" && domain != PulsarDomainCustom {
		params.Set("domain", domain)
	}
	var list []PulsarCatalogItem
	total, err := c.getJSON(ctx, pulsarPath("catalog"), params, &list)
	if err != nil {
		return nil, 0, err
	}
	return list, total, nil
}

// GetPulsarReviewStats fetches a catalog item's aggregate ratings, status
// counts, and play counts (GET /pulsar/reviews/stats?catalog_id=).
func (c *Client) GetPulsarReviewStats(ctx context.Context, catalogID string) (PulsarReviewStats, error) {
	params := url.Values{}
	params.Set("catalog_id", strings.TrimSpace(catalogID))
	var stats PulsarReviewStats
	if _, err := c.getJSON(ctx, pulsarPath("reviews", "stats"), params, &stats); err != nil {
		if pulsarIsNotFound(err) {
			return PulsarReviewStats{}, nil
		}
		return PulsarReviewStats{}, err
	}
	return stats, nil
}

// ListPulsarReviews lists reviews of one catalog item
// (GET /pulsar/reviews?catalog_id=&friends_only=&offset=&take=).
func (c *Client) ListPulsarReviews(ctx context.Context, q PulsarReviewQuery) ([]PulsarReview, int, error) {
	params := pulsarPageParams(q.Offset, pulsarTake(q.Take, 30))
	params.Set("catalog_id", strings.TrimSpace(q.CatalogID))
	if q.FriendsOnly {
		params.Set("friends_only", "true")
	}
	var list []PulsarReview
	total, err := c.getJSON(ctx, pulsarPath("reviews"), params, &list)
	if err != nil {
		if pulsarIsNotFound(err) {
			return nil, 0, nil
		}
		return nil, 0, err
	}
	return list, total, nil
}

// GetPulsarMyReview fetches the signed-in account's review of one catalog
// item (GET /pulsar/reviews/me?catalog_id=). A 404 means the account has not
// reviewed the work and answers nil.
func (c *Client) GetPulsarMyReview(ctx context.Context, catalogID string) (*PulsarReview, error) {
	params := url.Values{}
	params.Set("catalog_id", strings.TrimSpace(catalogID))
	var review PulsarReview
	if _, err := c.getJSON(ctx, pulsarPath("reviews", "me"), params, &review); err != nil {
		if pulsarIsNotFound(err) {
			return nil, nil
		}
		return nil, err
	}
	return &review, nil
}

// SetPulsarReview writes the signed-in account's rating and/or note for a
// catalog item (PUT /pulsar/reviews). A re-send updates in place.
func (c *Client) SetPulsarReview(ctx context.Context, in PulsarReviewInput) (PulsarReview, error) {
	payload := map[string]any{"catalog_id": strings.TrimSpace(in.CatalogID)}
	if in.Rating != nil {
		payload["rating"] = *in.Rating
	}
	if in.Body != nil {
		if body := strings.TrimSpace(*in.Body); body != "" {
			payload["body"] = body
		}
	}
	var review PulsarReview
	if err := c.putJSON(ctx, pulsarPath("reviews"), payload, &review); err != nil {
		return PulsarReview{}, err
	}
	return review, nil
}

// DeletePulsarReview removes one of the account's reviews
// (DELETE /pulsar/reviews/{id}).
func (c *Client) DeletePulsarReview(ctx context.Context, id string) error {
	return c.deleteJSON(ctx, pulsarPath("reviews", strings.TrimSpace(id)), nil, nil)
}

// ── Bangumi sync settings ────────────────────────────────────────────────

// GetPulsarBangumiConnection reads the account's Bangumi link state and sync
// preferences (GET /pulsar/bangumi/connection).
func (c *Client) GetPulsarBangumiConnection(ctx context.Context) (PulsarBangumiConnection, error) {
	var conn PulsarBangumiConnection
	if _, err := c.getJSON(ctx, pulsarPath("bangumi", "connection"), nil, &conn); err != nil {
		return PulsarBangumiConnection{}, err
	}
	return conn, nil
}

// UpdatePulsarBangumiConnection changes background sync and the conflict
// policy (PATCH /pulsar/bangumi/connection). Nil fields are left untouched.
func (c *Client) UpdatePulsarBangumiConnection(ctx context.Context, upd PulsarBangumiUpdate) (PulsarBangumiConnection, error) {
	payload := map[string]any{}
	if upd.SyncEnabled != nil {
		payload["sync_enabled"] = *upd.SyncEnabled
	}
	if upd.ConflictPolicy != nil {
		payload["conflict_policy"] = strings.ToLower(strings.TrimSpace(*upd.ConflictPolicy))
	}
	var conn PulsarBangumiConnection
	if err := c.patchJSON(ctx, pulsarPath("bangumi", "connection"), payload, &conn); err != nil {
		return PulsarBangumiConnection{}, err
	}
	return conn, nil
}

// SyncPulsarBangumi runs a Bangumi sync now (POST /pulsar/bangumi/sync). The
// request may take up to two minutes on the server.
func (c *Client) SyncPulsarBangumi(ctx context.Context) (PulsarBangumiSyncResult, error) {
	var result PulsarBangumiSyncResult
	if err := c.postJSON(ctx, pulsarPath("bangumi", "sync"), nil, &result); err != nil {
		return PulsarBangumiSyncResult{}, err
	}
	return result, nil
}
