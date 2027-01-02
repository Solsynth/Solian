package network

import (
	"encoding/json"
	"strconv"
	"strings"
	"time"

	"solian/locales"
)

// Post is the subset of SnPost the timeline and post detail views show. The
// JSON field names match the server's snake_case payload.
type Post struct {
	ID              string               `json:"id"`
	Title           string               `json:"title"`
	Description     string               `json:"description"`
	Content         string               `json:"content"`
	ContentType     int                  `json:"content_type"`
	Type            int                  `json:"type"`
	Visibility      int                  `json:"visibility"`
	PinMode         *int                 `json:"pin_mode"`
	Sponsored       bool                 `json:"sponsored"`
	IsTruncated     bool                 `json:"is_truncated"`
	IsBookmarked    bool                 `json:"is_bookmarked"`
	AwardedScore    int                  `json:"awarded_score"`
	FediverseURI    *string              `json:"fediverse_uri"`
	IsCached        bool                 `json:"is_cached"`
	PublishedAt     *time.Time           `json:"published_at"`
	DraftedAt       *time.Time           `json:"drafted_at"`
	EditedAt        *time.Time           `json:"edited_at"`
	CreatedAt       time.Time            `json:"created_at"`
	UpdatedAt       time.Time            `json:"updated_at"`
	Publisher       *Publisher           `json:"publisher"`
	Realm           *Realm               `json:"realm"`
	BoostedBy       *Publisher           `json:"boosted_by"`
	Attachments     []Attachment         `json:"attachments"`
	ReactionsCount  map[string]int       `json:"reactions_count"`
	ReactionsMade   map[string]bool      `json:"reactions_made"`
	RepliesCount    int                  `json:"replies_count"`
	BoostCount      int                  `json:"boost_count"`
	Upvotes         int                  `json:"upvotes"`
	Downvotes       int                  `json:"downvotes"`
	ViewsTotal      int                  `json:"views_total"`
	Tags            []Tag                `json:"tags"`
	Categories      []Category           `json:"categories"`
	RepliedPostID   *string              `json:"replied_post_id"`
	RepliedPost     *Post                `json:"replied_post"`
	RepliedGone     bool                 `json:"replied_gone"`
	ForwardedPostID *string              `json:"forwarded_post_id"`
	ForwardedPost   *Post                `json:"forwarded_post"`
	ForwardedGone   bool                 `json:"forwarded_gone"`
	ChainedPostID   *string              `json:"chained_post_id"`
	ChainedPost     *Post                `json:"chained_post"`
	ChainedPosts    []Post               `json:"chained_posts"`
	ChainedCount    int                  `json:"chained_count"`
	EmbedView       *PostEmbedView       `json:"embed_view"`
	Meta            map[string]any       `json:"meta"`
	FeaturedRecords []PostFeaturedRecord `json:"featured_records"`
}

// PostEmbedView describes an embedded WebView attached to a post (SnPostEmbedView).
type PostEmbedView struct {
	URI         string   `json:"uri"`
	AspectRatio *float64 `json:"aspect_ratio"`
	Renderer    int      `json:"renderer"`
}

// PostFeaturedRecord records when a post was featured on Solar Network.
type PostFeaturedRecord struct {
	ID         string     `json:"id"`
	PostID     string     `json:"post_id"`
	FeaturedAt *time.Time `json:"featured_at"`
	CreatedAt  time.Time  `json:"created_at"`
}

// PostLinkEmbed is a scraped link card stored inside post.Meta["embeds"].
type PostLinkEmbed struct {
	Type        string `json:"type"`
	URL         string `json:"url"`
	Title       string `json:"title"`
	Description string `json:"description"`
	ImageURL    string `json:"image_url"`
	FaviconURL  string `json:"favicon_url"`
	SiteName    string `json:"site_name"`
}

// PostReaction is one user's reaction on a post (SnPostReaction).
type PostReaction struct {
	ID        string     `json:"id"`
	Symbol    string     `json:"symbol"`
	Attitude  int        `json:"attitude"`
	PostID    string     `json:"post_id"`
	CreatedAt time.Time  `json:"created_at"`
	Publisher *Publisher `json:"publisher"`
	Account   *Account   `json:"account"`
}

// ReactionPage is one response of ListPostReactions.
type ReactionPage struct {
	Reactions []PostReaction
	Total     int
}

// BlogURL returns the external blog URL for a type==2 blog post, checking
// Content first and then EmbedView.URI (matching Solian's _getBlogUrl).
func (p Post) BlogURL() string {
	candidates := []string{strings.TrimSpace(p.Content)}
	if p.EmbedView != nil {
		candidates = append(candidates, strings.TrimSpace(p.EmbedView.URI))
	}
	for _, raw := range candidates {
		if raw == "" {
			continue
		}
		if strings.HasPrefix(raw, "http://") || strings.HasPrefix(raw, "https://") {
			return raw
		}
	}
	return ""
}

// Thumbnail resolves an article's cover image from meta["thumbnail"], accepting
// either an attachment ID string or an embedded file object map.
func (p Post) Thumbnail() *Attachment {
	if p.Meta == nil {
		return nil
	}
	raw, ok := p.Meta["thumbnail"]
	if !ok || raw == nil {
		return nil
	}
	var thumbID string
	switch v := raw.(type) {
	case string:
		thumbID = strings.TrimSpace(v)
	case map[string]any:
		if id, ok := v["id"].(string); ok {
			thumbID = strings.TrimSpace(id)
		}
	}
	if thumbID == "" {
		return nil
	}
	for i := range p.Attachments {
		if p.Attachments[i].ID == thumbID {
			att := p.Attachments[i]
			return &att
		}
	}
	if m, ok := raw.(map[string]any); ok {
		if b, err := json.Marshal(m); err == nil {
			var att Attachment
			if err := json.Unmarshal(b, &att); err == nil && att.ID != "" {
				return &att
			}
		}
	}
	return nil
}

func extractLinkEmbeds(meta map[string]any) []PostLinkEmbed {
	if meta == nil {
		return nil
	}
	var items []map[string]any
	switch raw := meta["embeds"].(type) {
	case []any:
		for _, item := range raw {
			if m, ok := item.(map[string]any); ok {
				items = append(items, m)
			}
		}
	case []map[string]any:
		items = raw
	}
	if len(items) == 0 {
		return nil
	}
	out := make([]PostLinkEmbed, 0, len(items))
	for _, m := range items {
		if typ, _ := m["type"].(string); typ != "link" {
			continue
		}
		b, err := json.Marshal(m)
		if err != nil {
			continue
		}
		var emb PostLinkEmbed
		if err := json.Unmarshal(b, &emb); err == nil && strings.TrimSpace(emb.URL) != "" {
			out = append(out, emb)
		}
	}
	return out
}

func extractRawEmbeds(meta map[string]any) []map[string]any {
	if meta == nil {
		return nil
	}
	var items []map[string]any
	switch raw := meta["embeds"].(type) {
	case []any:
		for _, item := range raw {
			if m, ok := item.(map[string]any); ok {
				items = append(items, m)
			}
		}
	case []map[string]any:
		items = raw
	}
	if len(items) == 0 {
		return nil
	}
	out := make([]map[string]any, 0, len(items))
	for _, m := range items {
		if typ, _ := m["type"].(string); typ == "" || typ == "link" {
			continue
		}
		out = append(out, m)
	}
	return out
}

// LinkEmbeds extracts all link-type embeds from meta["embeds"].
func (p Post) LinkEmbeds() []PostLinkEmbed {
	return extractLinkEmbeds(p.Meta)
}

// BlogLinkPreview returns the scraped link embed matching a blog post's URL.
func (p Post) BlogLinkPreview() *PostLinkEmbed {
	if p.Type != 2 {
		return nil
	}
	target := strings.TrimRight(strings.TrimSpace(p.Content), "/")
	for _, emb := range p.LinkEmbeds() {
		if strings.TrimRight(strings.TrimSpace(emb.URL), "/") == target {
			cp := emb
			return &cp
		}
	}
	return nil
}

// VisibleLinkEmbeds returns scraped link embeds excluding the blog post's own
// URL (which is already shown in the blog preview card).
func (p Post) VisibleLinkEmbeds() []PostLinkEmbed {
	all := p.LinkEmbeds()
	if p.Type != 2 || strings.TrimSpace(p.Content) == "" {
		return all
	}
	target := strings.TrimRight(strings.TrimSpace(p.Content), "/")
	out := make([]PostLinkEmbed, 0, len(all))
	for _, emb := range all {
		if strings.TrimRight(strings.TrimSpace(emb.URL), "/") == target {
			continue
		}
		out = append(out, emb)
	}
	return out
}

// RawEmbeds returns all non-link embed maps from post.Meta["embeds"]
// (survey, fund, location, calendar_event, notable_day, work_status, etc.).
func (p Post) RawEmbeds() []map[string]any {
	return extractRawEmbeds(p.Meta)
}

// HasAnyEmbeds reports whether the post carries any link or structured embeds.
func (p Post) HasAnyEmbeds() bool {
	return len(p.VisibleLinkEmbeds()) > 0 || len(p.RawEmbeds()) > 0
}

// SurveySummary is the subset of a Solar Network survey shown on a post embed.
type SurveySummary struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Questions   []any  `json:"questions"`
	UserAnswer  any    `json:"user_answer"`
}

// CalendarEventSummary is the subset of a calendar event shown on an embed.
type CalendarEventSummary struct {
	ID          string     `json:"id"`
	Title       string     `json:"title"`
	Description string     `json:"description"`
	StartTime   time.Time  `json:"start_time"`
	EndTime     *time.Time `json:"end_time"`
	Icon        *File      `json:"icon"`
	Background  *File      `json:"background"`
	AccountID   string     `json:"account_id"`
	Account     *Account   `json:"account"`
}

// When is the time the post was published, falling back to creation time.
func (p Post) When() time.Time {
	if p.PublishedAt != nil {
		return *p.PublishedAt
	}
	return p.CreatedAt
}

// Publisher is the author shown in a post header or publisher profile.
type Publisher struct {
	ID          string       `json:"id"`
	Name        string       `json:"name"`
	Nick        string       `json:"nick"`
	Description string       `json:"description"`
	Bio         string       `json:"bio"`
	Picture     *File        `json:"picture"`
	Background  *File        `json:"background"`
	Account     *Account     `json:"account"`
	ActivityPub *ActivityPub `json:"activitypub"`
}

// UsernameColor configures custom plain or gradient username styling from
// SnAccountProfile.username_color.
type UsernameColor struct {
	Type      string   `json:"type"`
	Value     string   `json:"value"`
	Direction string   `json:"direction"`
	Colors    []string `json:"colors"`
}

// PerkSubscription is the Stellar membership tier attached to an account.
type PerkSubscription struct {
	ID         string `json:"id"`
	Identifier string `json:"identifier"`
	IsActive   *bool  `json:"is_active"`
}

// Active reports whether the subscription is currently active. When is_active
// is omitted from a partial payload, a non-empty identifier is treated as active.
func (p *PerkSubscription) Active() bool {
	if p == nil || strings.TrimSpace(p.Identifier) == "" {
		return false
	}
	if p.IsActive != nil {
		return *p.IsActive
	}
	return true
}

// VerificationMark is the verified badge attached to an account profile.
type VerificationMark struct {
	Type        int    `json:"type"`
	Title       string `json:"title"`
	Description string `json:"description"`
	VerifiedBy  string `json:"verified_by"`
}

// IsNamedUsernameColor reports whether name is one of Solian's 16 built-in
// plain username colors (allowed on solian.stellar.primary).
func IsNamedUsernameColor(name string) bool {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "red", "blue", "green", "yellow", "purple", "orange", "pink", "cyan",
		"lime", "indigo", "teal", "amber", "brown", "grey", "black", "white":
		return true
	default:
		return false
	}
}

func effectiveUsernameColor(uc *UsernameColor, perk *PerkSubscription) *UsernameColor {
	if uc == nil || perk == nil {
		return nil
	}
	switch perk.Identifier {
	case "solian.stellar.primary":
		if uc.Type == "plain" && IsNamedUsernameColor(uc.Value) {
			return uc
		}
	case "solian.stellar.nova":
		if uc.Type == "plain" {
			return uc
		}
	case "solian.stellar.supernova":
		return uc
	}
	return nil
}

// Account is the account behind a publisher or chat member; its profile
// carries the presence, avatar, and custom username color used by the app.
type Account struct {
	ID               string            `json:"id"`
	Name             string            `json:"name"`
	Nick             string            `json:"nick"`
	AutomatedID      *string           `json:"automated_id"`
	Profile          *AccountProfile   `json:"profile"`
	PerkSubscription *PerkSubscription `json:"perk_subscription"`
}

// EffectiveUsernameColor returns the account's UsernameColor when its Stellar
// membership tier permits it, or nil otherwise.
func (a *Account) EffectiveUsernameColor() *UsernameColor {
	if a == nil || a.Profile == nil {
		return nil
	}
	return effectiveUsernameColor(a.Profile.UsernameColor, a.PerkSubscription)
}

// DisplayName returns the account's nick or username.
func (a *Account) DisplayName() string {
	if a == nil {
		return ""
	}
	if strings.TrimSpace(a.Nick) != "" {
		return strings.TrimSpace(a.Nick)
	}
	return strings.TrimSpace(a.Name)
}

// AccountProfile is the part of an account's profile the timeline and chat read.
type AccountProfile struct {
	Bio           string            `json:"bio"`
	Picture       *File             `json:"picture"`
	Background    *File             `json:"background"`
	LastSeenAt    *time.Time        `json:"last_seen_at"`
	UsernameColor *UsernameColor    `json:"username_color"`
	Verification  *VerificationMark `json:"verification"`
	ActiveBadge   *AccountBadge     `json:"active_badge"`
}

// Online reports whether the publisher's account was seen in the last five
// minutes.
func (p *Publisher) Online(now time.Time) bool {
	if p == nil || p.Account == nil || p.Account.Profile == nil || p.Account.Profile.LastSeenAt == nil {
		return false
	}
	return now.Sub(*p.Account.Profile.LastSeenAt) <= 5*time.Minute
}

// DisplayName is the name a publisher is shown by.
func (p *Publisher) DisplayName() string {
	if p == nil {
		return locales.UnknownPublisher()
	}
	if strings.TrimSpace(p.Nick) != "" {
		return p.Nick
	}
	if strings.TrimSpace(p.Name) != "" {
		return p.Name
	}
	return locales.UnknownPublisher()
}

// Handle is the publisher's local Solian handle: their account's username,
// or the first name of their fediverse handle, as @name.
func (p *Publisher) Handle() string {
	if p == nil {
		return ""
	}
	if p.ActivityPub != nil {
		if h := strings.TrimSpace(p.ActivityPub.FullHandle); h != "" {
			if at := strings.IndexByte(h, '@'); at > 0 {
				h = h[:at]
			}
			return "@" + strings.TrimPrefix(h, "@")
		}
	}
	if strings.TrimSpace(p.Name) != "" {
		return "@" + strings.TrimSpace(p.Name)
	}
	return ""
}

// ActivityPub carries the federated handle of a publisher.
type ActivityPub struct {
	FullHandle string `json:"full_handle"`
}

// File is a drive file reference as posts and publishers carry it.
type File struct {
	ID       string         `json:"id"`
	Name     string         `json:"name"`
	URL      string         `json:"url"`
	Blurhash string         `json:"blurhash"`
	FileMeta map[string]any `json:"file_meta"`
}

// BlurHash is the file's BlurHash placeholder, from the server's field or
// from file_meta.
func (f *File) BlurHash() string {
	if f == nil {
		return ""
	}
	if h := strings.TrimSpace(f.Blurhash); h != "" {
		return h
	}
	for _, key := range []string{"blurhash", "blur"} {
		if h, ok := f.FileMeta[key].(string); ok && strings.TrimSpace(h) != "" {
			return strings.TrimSpace(h)
		}
	}
	return ""
}

// Attachment is a file attached to a post.
type Attachment struct {
	ID       string         `json:"id"`
	Name     string         `json:"name"`
	MimeType string         `json:"mime_type"`
	URL      string         `json:"url"`
	Width    float64        `json:"width"`
	Height   float64        `json:"height"`
	Size     int64          `json:"size"`
	Blurhash string         `json:"blurhash"`
	FileMeta map[string]any `json:"file_meta"`
}

// BlurHash is the attachment's BlurHash placeholder, from the server's field
// or from the file metadata it was copied into.
func (a Attachment) BlurHash() string {
	if h := strings.TrimSpace(a.Blurhash); h != "" {
		return h
	}
	for _, key := range []string{"blurhash", "blur"} {
		if h, ok := a.FileMeta[key].(string); ok && strings.TrimSpace(h) != "" {
			return strings.TrimSpace(h)
		}
	}
	return ""
}

// IsImage reports whether the attachment is an image the feed can show.
func (a Attachment) IsImage() bool {
	return strings.HasPrefix(strings.ToLower(a.MimeType), "image/")
}

// IsVideo reports whether the attachment is a video the feed can preview.
func (a Attachment) IsVideo() bool {
	return strings.HasPrefix(strings.ToLower(strings.TrimSpace(a.MimeType)), "video/")
}

// IsAudio reports whether the attachment is an audio file the feed plays.
func (a Attachment) IsAudio() bool {
	return strings.HasPrefix(strings.ToLower(strings.TrimSpace(a.MimeType)), "audio/")
}

// IsLightboxMedia reports whether the attachment opens in the media viewer:
// pictures and videos.
func (a Attachment) IsLightboxMedia() bool { return a.IsImage() || a.IsVideo() }

// Tag is a post tag.
type Tag struct {
	Slug        string `json:"slug"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Usage       int    `json:"usage"`
}

// Category is a post category.
type Category struct {
	Slug        string `json:"slug"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Usage       int    `json:"usage"`
}

// Realm is a Solar Network community realm (SnRealm).
type Realm struct {
	ID          string `json:"id"`
	Slug        string `json:"slug"`
	Name        string `json:"name"`
	Description string `json:"description"`
	IsCommunity bool   `json:"is_community"`
	IsPublic    bool   `json:"is_public"`
	Picture     *File  `json:"picture"`
	Background  *File  `json:"background"`
	AccountID   string `json:"account_id"`
	BoostPoints any    `json:"boost_points"`
	BoostLevel  int    `json:"boost_level"`
}

// DisplayName is the realm's visible name, falling back to its slug.
func (r Realm) DisplayName() string {
	if strings.TrimSpace(r.Name) != "" {
		return strings.TrimSpace(r.Name)
	}
	return strings.TrimSpace(r.Slug)
}

// RealmPage is one response of ListPublicRealms.
type RealmPage struct {
	Realms []Realm
	Total  int
}

// Account status types, matching SnAccountStatusType on the server.
const (
	StatusTypeDefault      = 0
	StatusTypeBusy         = 1
	StatusTypeDoNotDisturb = 2
	StatusTypeInvisible    = 3
)

// Account status attitudes, matching SnStatusAttitude.
const (
	StatusAttitudePositive = 0
	StatusAttitudeNeutral  = 1
	StatusAttitudeNegative = 2
)

// OnlineDevice is one device the account is currently connected from, as
// the status carries while the account is online and the viewer may see it.
type OnlineDevice struct {
	ID            string     `json:"id"`
	DeviceID      string     `json:"device_id"`
	DeviceName    string     `json:"device_name"`
	DeviceLabel   *string    `json:"device_label"`
	Platform      int        `json:"platform"`
	LastGrantedAt *time.Time `json:"last_granted_at"`
}

// DisplayName is the device's human-readable name: its label when set, else
// its name.
func (d OnlineDevice) DisplayName() string {
	if d.DeviceLabel != nil {
		if label := strings.TrimSpace(*d.DeviceLabel); label != "" {
			return label
		}
	}
	return strings.TrimSpace(d.DeviceName)
}

// AccountStatus is an account's public presence and custom status. Type is
// StatusType (0 default, 1 busy, 2 do not disturb, 3 invisible); the older
// wire shapes may spell it out as a string, which UnmarshalJSON accepts.
type AccountStatus struct {
	ID            string         `json:"id"`
	Attitude      int            `json:"attitude"`
	IsOnline      bool           `json:"is_online"`
	IsIdle        bool           `json:"is_idle"`
	IdleSince     *time.Time     `json:"idle_since"`
	IsCustomized  bool           `json:"is_customized"`
	Type          int            `json:"type"`
	IsInvisible   bool           `json:"is_invisible"`
	IsNotDisturb  bool           `json:"is_not_disturb"`
	Label         string         `json:"label"`
	Symbol        string         `json:"symbol"`
	Icon          *File          `json:"icon"`
	Background    *File          `json:"background"`
	Meta          map[string]any `json:"meta"`
	ClearedAt     *time.Time     `json:"cleared_at"`
	AppIdentifier string         `json:"app_identifier"`
	IsAutomated   bool           `json:"is_automated"`
	AccountID     string         `json:"account_id"`
	Account       *Account       `json:"account"`
	OnlineDevices []OnlineDevice `json:"online_devices"`
	CreatedAt     time.Time      `json:"created_at"`
	UpdatedAt     time.Time      `json:"updated_at"`
	DeletedAt     *time.Time     `json:"deleted_at"`
}

// IsIdleOrOnline mirrors Solian's isIdleOrOnline: the account is away while
// still connected.
func (s AccountStatus) IsIdleOrOnline() bool { return s.IsOnline && s.IsIdle }

// UnmarshalJSON accepts the numeric and string spellings of the status enums
// the fleet emits across its services.
func (s *AccountStatus) UnmarshalJSON(data []byte) error {
	var raw struct {
		ID            string          `json:"id"`
		Attitude      json.RawMessage `json:"attitude"`
		IsOnline      bool            `json:"is_online"`
		IsIdle        bool            `json:"is_idle"`
		IdleSince     *time.Time      `json:"idle_since"`
		IsCustomized  bool            `json:"is_customized"`
		Type          json.RawMessage `json:"type"`
		IsInvisible   bool            `json:"is_invisible"`
		IsNotDisturb  bool            `json:"is_not_disturb"`
		Label         string          `json:"label"`
		Symbol        string          `json:"symbol"`
		Icon          *File           `json:"icon"`
		Background    *File           `json:"background"`
		Meta          map[string]any  `json:"meta"`
		AppIdentifier string          `json:"app_identifier"`
		IsAutomated   bool            `json:"is_automated"`
		AccountID     string          `json:"account_id"`
		Account       *Account        `json:"account"`
		OnlineDevices []OnlineDevice  `json:"online_devices"`
		ClearedAt     *time.Time      `json:"cleared_at"`
		CreatedAt     time.Time       `json:"created_at"`
		UpdatedAt     time.Time       `json:"updated_at"`
		DeletedAt     *time.Time      `json:"deleted_at"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	*s = AccountStatus{
		ID:            raw.ID,
		Attitude:      flexibleEnum(raw.Attitude, map[string]int{"positive": 0, "neutral": 1, "negative": 2}),
		IsOnline:      raw.IsOnline,
		IsIdle:        raw.IsIdle,
		IdleSince:     raw.IdleSince,
		IsCustomized:  raw.IsCustomized,
		IsInvisible:   raw.IsInvisible,
		IsNotDisturb:  raw.IsNotDisturb,
		Label:         raw.Label,
		Symbol:        raw.Symbol,
		Icon:          raw.Icon,
		Background:    raw.Background,
		Meta:          raw.Meta,
		AppIdentifier: raw.AppIdentifier,
		IsAutomated:   raw.IsAutomated,
		AccountID:     raw.AccountID,
		Account:       raw.Account,
		OnlineDevices: raw.OnlineDevices,
		ClearedAt:     raw.ClearedAt,
		CreatedAt:     raw.CreatedAt,
		UpdatedAt:     raw.UpdatedAt,
		DeletedAt:     raw.DeletedAt,
	}
	typeName := strings.ToLower(strings.TrimSpace(stringValue(raw.Type)))
	if typeName == "" {
		switch {
		case raw.IsInvisible:
			s.Type = 3
		case raw.IsNotDisturb:
			s.Type = 2
		default:
			s.Type = flexibleEnum(raw.Type, nil)
		}
	} else {
		s.Type = map[string]int{"default": 0, "busy": 1, "donotdisturb": 2, "invisible": 3}[typeName]
	}
	return nil
}

func flexibleEnum(raw json.RawMessage, names map[string]int) int {
	if len(raw) == 0 || string(raw) == "null" {
		return 0
	}
	if n, err := strconv.Atoi(strings.TrimSpace(string(raw))); err == nil {
		return n
	}
	if names != nil {
		return names[strings.ToLower(stringValue(raw))]
	}
	return 0
}

func stringValue(raw json.RawMessage) string {
	if len(raw) == 0 || string(raw) == "null" {
		return ""
	}
	var value string
	if err := json.Unmarshal(raw, &value); err != nil {
		return ""
	}
	return value
}

// AccountBadge is a badge awarded to an account.
type AccountBadge struct {
	ID          string         `json:"id"`
	Type        string         `json:"type"`
	Label       string         `json:"label"`
	Caption     string         `json:"caption"`
	Meta        map[string]any `json:"meta"`
	ActivatedAt *time.Time     `json:"activated_at"`
	ExpiredAt   *time.Time     `json:"expired_at"`
}

// DisplayLabel returns the badge's human label or its type slug.
func (b AccountBadge) DisplayLabel() string {
	if strings.TrimSpace(b.Label) != "" {
		return strings.TrimSpace(b.Label)
	}
	return strings.TrimSpace(b.Type)
}

// AccountBoardItem is a widget entry on an account's profile board.
type AccountBoardItem struct {
	ID                 string         `json:"id"`
	Order              int            `json:"order"`
	Kind               int            `json:"kind"`
	WidgetKey          string         `json:"widget_key"`
	CustomAppID        *string        `json:"custom_app_id"`
	CustomAppWidgetKey *string        `json:"custom_app_widget_key"`
	IsEnabled          bool           `json:"is_enabled"`
	Payload            map[string]any `json:"payload"`
}

// AccountTimelineItem is one entry of an account's public status/activity timeline.
type AccountTimelineItem struct {
	ID        string         `json:"id"`
	CreatedAt time.Time      `json:"created_at"`
	EventType int            `json:"event_type"`
	Status    *AccountStatus `json:"status"`
}

// AccountTimelinePage is one response of ListAccountTimeline.
type AccountTimelinePage struct {
	Items []AccountTimelineItem
	Total int
}

// RealmLabel is a label defined inside a realm.
type RealmLabel struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Color       string `json:"color"`
	Icon        string `json:"icon"`
}

// RealmBoostStatus summarizes a realm's boost level and points.
type RealmBoostStatus struct {
	BoostPoints      any      `json:"boost_points"`
	BoostLevel       int      `json:"boost_level"`
	LabelCap         int      `json:"label_cap"`
	ExpiresAfterDays int      `json:"expires_after_days"`
	Currencies       []string `json:"supported_currencies"`
	DefaultCurrency  string   `json:"default_currency"`
}

// RealmMember is one member row returned by /stargate/realms/{slug}/members.
type RealmMember struct {
	ID        string   `json:"id"`
	AccountID string   `json:"account_id"`
	Role      int      `json:"role"`
	Nick      string   `json:"nick"`
	Bio       string   `json:"bio"`
	Account   *Account `json:"account"`
}

// DisplayName returns the member's realm nick, account name, or fallback.
func (m RealmMember) DisplayName() string {
	if strings.TrimSpace(m.Nick) != "" {
		return strings.TrimSpace(m.Nick)
	}
	if m.Account != nil && strings.TrimSpace(m.Account.Name) != "" {
		return strings.TrimSpace(m.Account.Name)
	}
	return locales.UnknownPublisher()
}

// WalletPocket is one currency balance inside a Wallet.
type WalletPocket struct {
	ID         string  `json:"id"`
	Currency   string  `json:"currency"`
	Amount     float64 `json:"amount"`
	HeldAmount float64 `json:"held_amount,omitempty"`
	WalletID   string  `json:"wallet_id"`
}

// Wallet is a Solar Network wallet with currency pockets.
type Wallet struct {
	ID        string         `json:"id"`
	Name      string         `json:"name"`
	IsPrimary bool           `json:"is_primary"`
	PublicID  string         `json:"public_id,omitempty"`
	RealmID   string         `json:"realm_id,omitempty"`
	Account   *Account       `json:"account,omitempty"`
	Pockets   []WalletPocket `json:"pockets"`
}

// PocketAmount returns the balance for the given currency code.
func (w Wallet) PocketAmount(currency string) float64 {
	for _, p := range w.Pockets {
		if strings.EqualFold(p.Currency, currency) {
			return p.Amount
		}
	}
	return 0
}

// PocketHeldAmount returns the held balance for the given currency code.
func (w Wallet) PocketHeldAmount(currency string) float64 {
	for _, p := range w.Pockets {
		if strings.EqualFold(p.Currency, currency) {
			return p.HeldAmount
		}
	}
	return 0
}

// Transaction is a wallet ledger entry (SnWalletTransaction). Status is the
// server's TransactionStatus enum: 0 pending, 1 frozen, 2 confirmed,
// 3 refunded, 4 cancelled.
type Transaction struct {
	ID                  string     `json:"id"`
	Amount              float64    `json:"amount"`
	Currency            string     `json:"currency"`
	Status              int        `json:"status"`
	Type                int        `json:"type"`
	Remarks             string     `json:"remarks"`
	IsFrozen            bool       `json:"is_frozen,omitempty"`
	RequireConfirmation bool       `json:"require_confirmation,omitempty"`
	FrozenAt            *time.Time `json:"frozen_at,omitempty"`
	ExpiresAt           *time.Time `json:"expires_at,omitempty"`
	ConfirmedAt         *time.Time `json:"confirmed_at,omitempty"`
	FromWallet          string     `json:"payer_wallet_id"`
	PayerWallet         *Wallet    `json:"payer_wallet,omitempty"`
	ToWallet            string     `json:"payee_wallet_id"`
	PayeeWallet         *Wallet    `json:"payee_wallet,omitempty"`
	CreatedAt           time.Time  `json:"created_at"`
}

// WalletFund is a crowdfunding envelope / pool (SnWalletFund). Raising mode
// collects toward TargetAmount (RaisedAmount so far); distribute mode holds
// TotalAmount split among recipients. Status is the server's FundStatus enum.
type WalletFund struct {
	ID              string    `json:"id"`
	Message         string    `json:"message"`
	Currency        string    `json:"currency"`
	TotalAmount     float64   `json:"total_amount"`
	RemainingAmount float64   `json:"remaining_amount"`
	IsRaising       bool      `json:"is_raising"`
	TargetAmount    float64   `json:"target_amount"`
	RaisedAmount    float64   `json:"raised_amount"`
	Status          int       `json:"status"`
	CreatedAt       time.Time `json:"created_at"`
}

// WalletOrder is a wallet payment order (SnWalletOrder). Status is the
// server's OrderStatus enum: 0 unpaid, 1 paid, 2 cancelled, 3 finished,
// 4 expired.
type WalletOrder struct {
	ID            string         `json:"id"`
	Status        int            `json:"status"`
	Currency      string         `json:"currency"`
	Remarks       string         `json:"remarks"`
	AppIdentifier string         `json:"app_identifier"`
	Meta          map[string]any `json:"meta"`
	Amount        float64        `json:"amount"`
	ExpiredAt     *time.Time     `json:"expired_at"`
	PayerWalletID *string        `json:"payer_wallet_id"`
	PayeeWalletID *string        `json:"payee_wallet_id"`
	TransactionID *string        `json:"transaction_id"`
	CreatedAt     time.Time      `json:"created_at"`
	UpdatedAt     *time.Time     `json:"updated_at"`
}

// ChatRoomType constants match DysonNetwork.Shared.Models.ChatRoomType.
const (
	ChatRoomTypeGroup  = 0
	ChatRoomTypeDirect = 1
)

// ChatMember is one participant in a ChatRoom (SnChatMember).
type ChatMember struct {
	ID           string         `json:"id"`
	ChatRoomID   string         `json:"chat_room_id"`
	AccountID    string         `json:"account_id"`
	Username     string         `json:"username"`
	Nick         string         `json:"nick"`
	RealmNick    string         `json:"realm_nick"`
	Account      *Account       `json:"account"`
	Status       *AccountStatus `json:"status"`
	Notify       int            `json:"notify"`
	ChatGroupID  *string        `json:"chat_group_id"`
	LastReadAt   *time.Time     `json:"last_read_at"`
	JoinedAt     *time.Time     `json:"joined_at"`
	LeaveAt      *time.Time     `json:"leave_at"`
	ConfirmedAt  *time.Time     `json:"confirmed_at"`
	TimeoutUntil *time.Time     `json:"timeout_until"`
	BreakUntil   *time.Time     `json:"break_until"`
	ChatRoom     *ChatRoom      `json:"chat_room"`
}

// DisplayName resolves the member's visible name with Solian's priority:
// chat nick > realm nick > account nick > account username > member username.
func (m *ChatMember) DisplayName() string {
	if m == nil {
		return locales.UnknownPublisher()
	}
	if s := strings.TrimSpace(m.Nick); s != "" {
		return s
	}
	if s := strings.TrimSpace(m.RealmNick); s != "" {
		return s
	}
	if m.Account != nil {
		if s := m.Account.DisplayName(); s != "" {
			return s
		}
	}
	if s := strings.TrimSpace(m.Username); s != "" {
		return s
	}
	return locales.UnknownPublisher()
}

// Handle returns the member's @username handle if known.
func (m *ChatMember) Handle() string {
	if m == nil {
		return ""
	}
	if m.Account != nil && strings.TrimSpace(m.Account.Name) != "" {
		return "@" + strings.TrimSpace(m.Account.Name)
	}
	if strings.TrimSpace(m.Username) != "" {
		return "@" + strings.TrimSpace(m.Username)
	}
	return ""
}

// AvatarFile returns the member's profile picture if available.
func (m *ChatMember) AvatarFile() *File {
	if m == nil || m.Account == nil || m.Account.Profile == nil {
		return nil
	}
	return m.Account.Profile.Picture
}

// ChatGroup is a user-defined folder of chat rooms (SnChatGroup).
type ChatGroup struct {
	ID        string   `json:"id"`
	AccountID string   `json:"account_id"`
	Name      string   `json:"name"`
	Color     string   `json:"color"`
	Icon      string   `json:"icon"`
	Order     int      `json:"order"`
	RoomIDs   []string `json:"room_ids"`
}

// ChatRoomList is the payload returned by GET /messager/chat.
type ChatRoomList struct {
	Rooms  []ChatRoom  `json:"rooms"`
	Groups []ChatGroup `json:"groups"`
}

// ChatRoom is a conversation returned by /messager/chat (SnChatRoom).
type ChatRoom struct {
	ID                   string       `json:"id"`
	Name                 string       `json:"name"`
	Slug                 string       `json:"slug"`
	Description          string       `json:"description"`
	Type                 int          `json:"type"`
	IsCommunity          bool         `json:"is_community"`
	IsPublic             bool         `json:"is_public"`
	IsReadReceiptsPublic *bool        `json:"is_read_receipts_public"`
	EncryptionMode       int          `json:"encryption_mode"`
	MLSGroupID           *string      `json:"mls_group_id,omitempty"`
	Picture              *File        `json:"picture"`
	Background           *File        `json:"background"`
	AccountID            *string      `json:"account_id"`
	RealmID              *string      `json:"realm_id"`
	Realm                *Realm       `json:"realm"`
	Members              []ChatMember `json:"members"`
	UnreadCount          int          `json:"unread_count"`
	CreatedAt            time.Time    `json:"created_at"`
	UpdatedAt            time.Time    `json:"updated_at"`
}

// IsE2EE reports whether this room has end-to-end encryption enabled.
func (r ChatRoom) IsE2EE() bool {
	return r.EncryptionMode != ChatEncryptionNone
}

// E2EEGroupID returns the stable encryption group identifier for this room.
func (r ChatRoom) E2EEGroupID() string {
	if r.MLSGroupID != nil && strings.TrimSpace(*r.MLSGroupID) != "" {
		return strings.TrimSpace(*r.MLSGroupID)
	}
	return "room:" + r.ID
}

// IsDirect reports whether this room is a direct message conversation.
func (r ChatRoom) IsDirect() bool {
	return r.Type == ChatRoomTypeDirect
}

// ReadReceiptsPublic reports whether this room shares peer read receipts
// (defaults to true when omitted by the server, matching Solian).
func (r ChatRoom) ReadReceiptsPublic() bool {
	return r.IsReadReceiptsPublic == nil || *r.IsReadReceiptsPublic
}

// OtherMembers returns the room's members excluding myAccountID.
func (r ChatRoom) OtherMembers(myAccountID string) []ChatMember {
	if len(r.Members) == 0 {
		return nil
	}
	if myAccountID == "" {
		return r.Members
	}
	out := make([]ChatMember, 0, len(r.Members))
	for _, m := range r.Members {
		if m.AccountID != myAccountID {
			out = append(out, m)
		}
	}
	if len(out) == 0 {
		return r.Members
	}
	return out
}

// TitleFor returns the room's display title for the signed-in account,
// resolving unnamed direct messages from their peer members.
func (r ChatRoom) TitleFor(myAccountID string) string {
	if strings.TrimSpace(r.Name) != "" {
		return strings.TrimSpace(r.Name)
	}
	if r.IsDirect() {
		others := r.OtherMembers(myAccountID)
		if len(others) > 0 {
			names := make([]string, 0, len(others))
			for i := range others {
				names = append(names, others[i].DisplayName())
			}
			return strings.Join(names, ", ")
		}
		return "Direct Message"
	}
	if strings.TrimSpace(r.Slug) != "" {
		return strings.TrimSpace(r.Slug)
	}
	return r.ID
}

// DisplayName returns the room's name or slug.
func (r ChatRoom) DisplayName() string {
	return r.TitleFor("")
}

// AvatarFile returns the room's picture, or for unnamed DMs the peer's avatar.
func (r ChatRoom) AvatarFile(myAccountID string) *File {
	if r.Picture != nil {
		return r.Picture
	}
	if r.IsDirect() {
		others := r.OtherMembers(myAccountID)
		for i := range others {
			if f := others[i].AvatarFile(); f != nil {
				return f
			}
		}
	}
	return nil
}

// ChatMessage is a message inside a ChatRoom (SnChatMessage).
type ChatMessage struct {
	ID                 string              `json:"id"`
	RoomID             string              `json:"room_id"`
	ChatRoomID         string              `json:"chat_room_id"`
	RoomSequence       int64               `json:"room_sequence"`
	Type               string              `json:"type"`
	Content            string              `json:"content"`
	ClientMessageID    string              `json:"client_message_id"`
	Nonce              string              `json:"nonce"`
	Meta               map[string]any      `json:"meta"`
	MembersMentioned   []string            `json:"members_mentioned"`
	Attachments        []Attachment        `json:"attachments"`
	ReactionsCount     map[string]int      `json:"reactions_count"`
	ReactionsMade      map[string]bool     `json:"reactions_made"`
	RepliedMessageID   *string             `json:"replied_message_id"`
	RepliedMessage     *ChatMessage        `json:"replied_message"`
	ForwardedMessageID *string             `json:"forwarded_message_id"`
	ForwardedMessage   *ChatMessage        `json:"forwarded_message"`
	ThreadID           *string             `json:"thread_id"`
	ThreadRepliesCount int                 `json:"thread_replies_count"`
	SenderID           string              `json:"sender_id"`
	Sender             *ChatMember         `json:"sender"`
	IsEncrypted        bool                `json:"is_encrypted"`
	EncryptionMeta     *ChatEncryptionMeta `json:"encryption_meta,omitempty"`
	EditedAt           *time.Time          `json:"edited_at"`
	DeletedAt          *time.Time          `json:"deleted_at"`
	CreatedAt          time.Time           `json:"created_at"`
	UpdatedAt          time.Time           `json:"updated_at"`
}

// ChatReaction is one member's reaction on a chat message (SnChatReaction).
type ChatReaction struct {
	ID        string      `json:"id"`
	MessageID string      `json:"message_id"`
	SenderID  string      `json:"sender_id"`
	Sender    *ChatMember `json:"sender"`
	Symbol    string      `json:"symbol"`
	Attitude  int         `json:"attitude"`
	CreatedAt time.Time   `json:"created_at"`
	UpdatedAt time.Time   `json:"updated_at"`
}

// ChatReactionPage is one response of ListChatReactions.
type ChatReactionPage struct {
	Reactions []ChatReaction
	Total     int
}

// EffectiveRoomID returns chat_room_id, falling back to room_id.
func (m ChatMessage) EffectiveRoomID() string {
	if m.ChatRoomID != "" {
		return m.ChatRoomID
	}
	return m.RoomID
}

// IsDeleted reports whether the message has been deleted.
func (m ChatMessage) IsDeleted() bool {
	return m.DeletedAt != nil
}

// SenderAccountID returns the sender's account ID if known.
func (m ChatMessage) SenderAccountID() string {
	if m.Sender != nil && m.Sender.AccountID != "" {
		return m.Sender.AccountID
	}
	return ""
}

// SenderName returns the sender's display name.
func (m ChatMessage) SenderName() string {
	if m.Sender != nil {
		return m.Sender.DisplayName()
	}
	return locales.UnknownPublisher()
}

// ChatMessagePage is one page returned by GET /messager/chat/{roomID}/messages.
type ChatMessagePage struct {
	Messages []ChatMessage
	Total    int
}

// ChatSummary is one room's entry in GET /messager/chat/summary.
type ChatSummary struct {
	UnreadCount int          `json:"unread_count"`
	HasUnread   bool         `json:"has_unread"`
	LastMessage *ChatMessage `json:"last_message"`
}

// ChatOnlineStatus is returned by GET /messager/chat/{roomID}/members/online.
type ChatOnlineStatus struct {
	OnlineCount         int            `json:"online_count"`
	OnlineAccounts      []Account      `json:"online_accounts"`
	DirectMessageStatus *AccountStatus `json:"direct_message_status"`
}

// LinkEmbeds extracts all link-type embeds from meta["embeds"].
func (m ChatMessage) LinkEmbeds() []PostLinkEmbed {
	return extractLinkEmbeds(m.Meta)
}

// RawEmbeds returns all non-link embed maps from meta["embeds"].
func (m ChatMessage) RawEmbeds() []map[string]any {
	return extractRawEmbeds(m.Meta)
}

// HasAnyEmbeds reports whether the message carries any link or structured embeds.
func (m ChatMessage) HasAnyEmbeds() bool {
	return len(m.LinkEmbeds()) > 0 || len(m.RawEmbeds()) > 0
}

// SendChatMessageRequest is the JSON payload for POST /messager/chat/{roomID}/messages.
type SendChatMessageRequest struct {
	Content            string              `json:"content,omitempty"`
	ClientMessageID    string              `json:"client_message_id,omitempty"`
	Nonce              string              `json:"nonce,omitempty"`
	RepliedMessageID   *string             `json:"replied_message_id,omitempty"`
	ForwardedMessageID *string             `json:"forwarded_message_id,omitempty"`
	AttachmentsID      []string            `json:"attachments_id,omitempty"`
	Embeds             []map[string]any    `json:"embeds,omitempty"`
	EncryptionMeta     *ChatEncryptionMeta `json:"encryption_meta,omitempty"`
}

// Notification is a user notification.
type Notification struct {
	ID        string         `json:"id"`
	Topic     string         `json:"topic"`
	Title     string         `json:"title"`
	Subtitle  string         `json:"subtitle"`
	Body      string         `json:"content"`
	Meta      map[string]any `json:"meta"`
	ViewedAt  *time.Time     `json:"viewed_at"`
	CreatedAt time.Time      `json:"created_at"`
}

// CreatePostRequest is the JSON payload for creating a new post.
type CreatePostRequest struct {
	Title           string           `json:"title,omitempty"`
	Description     string           `json:"description,omitempty"`
	Content         string           `json:"content"`
	Type            int              `json:"type"`
	Attachments     []string         `json:"attachments,omitempty"`
	Embeds          []map[string]any `json:"embeds,omitempty"`
	Tags            []string         `json:"tags,omitempty"`
	Categories      []string         `json:"categories,omitempty"`
	Realm           string           `json:"realm,omitempty"`
	DraftedAt       *time.Time       `json:"drafted_at,omitempty"`
	PublishedAt     *time.Time       `json:"published_at,omitempty"`
	RepliedPostID   string           `json:"replied_post_id,omitempty"`
	ForwardedPostID string           `json:"forwarded_post_id,omitempty"`
	ChainedPostID   string           `json:"chained_post_id,omitempty"`
	// Publisher is the publisher name to act as, sent as ?pub= on create and
	// update rather than in the JSON body.
	Publisher string `json:"-"`
}

// CurrentAccountProfile is the profile block nested inside CurrentAccount.
type CurrentAccountProfile struct {
	Picture          *File             `json:"picture"`
	Background       *File             `json:"background"`
	Bio              string            `json:"bio"`
	FirstName        string            `json:"first_name"`
	MiddleName       string            `json:"middle_name"`
	LastName         string            `json:"last_name"`
	Gender           string            `json:"gender"`
	Pronouns         string            `json:"pronouns"`
	Location         string            `json:"location"`
	TimeZone         string            `json:"time_zone"`
	Birthday         *time.Time        `json:"birthday"`
	Links            []ProfileLink     `json:"links"`
	Level            int               `json:"level"`
	Experience       int               `json:"experience"`
	LevelingProgress float64           `json:"leveling_progress"`
	UsernameColor    *UsernameColor    `json:"username_color"`
	Verification     *VerificationMark `json:"verification"`
	ActiveBadge      *AccountBadge     `json:"active_badge"`
}

// CurrentAccount is the signed-in user profile returned by /stargate/accounts/me.
type CurrentAccount struct {
	ID               string                 `json:"id"`
	Name             string                 `json:"name"`
	Nick             string                 `json:"nick"`
	Email            string                 `json:"email"`
	Language         string                 `json:"language"`
	Region           string                 `json:"region"`
	IsSuperuser      bool                   `json:"is_superuser"`
	AutomatedID      *string                `json:"automated_id"`
	ActivatedAt      *time.Time             `json:"activated_at"`
	Profile          *CurrentAccountProfile `json:"profile"`
	PerkSubscription *PerkSubscription      `json:"perk_subscription"`
	Badges           []AccountBadge         `json:"badges"`
}

// EffectiveUsernameColor returns the signed-in account's UsernameColor when
// its Stellar membership tier permits it, or nil otherwise.
func (a *CurrentAccount) EffectiveUsernameColor() *UsernameColor {
	if a == nil || a.Profile == nil {
		return nil
	}
	return effectiveUsernameColor(a.Profile.UsernameColor, a.PerkSubscription)
}

// DisplayName returns the account's nick or username.
func (a CurrentAccount) DisplayName() string {
	if strings.TrimSpace(a.Nick) != "" {
		return strings.TrimSpace(a.Nick)
	}
	return strings.TrimSpace(a.Name)
}

// AccountLeveling is the signed-in user's XP / level summary.
type AccountLeveling struct {
	Level int     `json:"level"`
	XP    float64 `json:"xp"`
}

// ValidateAccountRequest is the payload for POST /stargate/accounts/validate.
type ValidateAccountRequest struct {
	Email            string `json:"email,omitempty"`
	AffiliationSpell string `json:"affiliation_spell,omitempty"`
	Name             string `json:"name,omitempty"`
}

// CreateAccountRequest is the payload for POST /stargate/accounts.
type CreateAccountRequest struct {
	Name             string `json:"name"`
	Nick             string `json:"nick"`
	Email            string `json:"email,omitempty"`
	Password         string `json:"password"`
	AffiliationSpell string `json:"affiliation_spell,omitempty"`
	Language         string `json:"language,omitempty"`
	CaptchaToken     string `json:"captcha_token,omitempty"`
}

// SetAccountStatusRequest is the payload for POST/PATCH /stargate/accounts/me/statuses.
type SetAccountStatusRequest struct {
	Attitude     int        `json:"attitude"`
	Type         int        `json:"type"`
	Label        string     `json:"label"`
	Symbol       string     `json:"symbol,omitempty"`
	IconID       *string    `json:"icon_id,omitempty"`
	BackgroundID *string    `json:"background_id,omitempty"`
	ClearedAt    *time.Time `json:"cleared_at,omitempty"`
}

// StickerSize is a sticker's rendering size hint (SnSticker.Size).
type StickerSize int

const (
	StickerSizeAuto StickerSize = iota
	StickerSizeSmall
	StickerSizeMedium
	StickerSizeLarge
)

// UnmarshalJSON accepts the server's integer enum as well as its string
// names, as Solian's model does.
func (s *StickerSize) UnmarshalJSON(raw []byte) error {
	n, err := decodeStickerEnum(raw, 0)
	if err != nil {
		return err
	}
	switch n {
	case 1, 2, 3:
		*s = StickerSize(n)
	default:
		*s = StickerSizeAuto
	}
	return nil
}

// StickerMode is whether a sticker shows as a sticker or an emote.
type StickerMode int

const (
	StickerModeSticker StickerMode = iota
	StickerModeEmote
)

// UnmarshalJSON accepts the server's integer enum as well as its string
// names, as Solian's model does.
func (m *StickerMode) UnmarshalJSON(raw []byte) error {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "null" {
		*m = StickerModeSticker
		return nil
	}
	var n int
	if err := json.Unmarshal(raw, &n); err == nil {
		if n == 1 {
			*m = StickerModeEmote
		} else {
			*m = StickerModeSticker
		}
		return nil
	}
	var name string
	if err := json.Unmarshal(raw, &name); err != nil {
		return err
	}
	if strings.EqualFold(strings.TrimSpace(name), "emote") {
		*m = StickerModeEmote
	} else {
		*m = StickerModeSticker
	}
	return nil
}

func decodeStickerEnum(raw []byte, fallback int) (int, error) {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "null" {
		return fallback, nil
	}
	var n int
	if err := json.Unmarshal(raw, &n); err == nil {
		return n, nil
	}
	var name string
	if err := json.Unmarshal(raw, &name); err != nil {
		return fallback, err
	}
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "auto", "sticker":
		return 0, nil
	case "small":
		return 1, nil
	case "medium":
		return 2, nil
	case "large":
		return 3, nil
	}
	return fallback, nil
}

// Sticker is one sticker in a pack (SnSticker).
type Sticker struct {
	ID        string       `json:"id"`
	Slug      string       `json:"slug"`
	Name      string       `json:"name"`
	Image     *File        `json:"image"`
	Order     int          `json:"order"`
	Size      StickerSize  `json:"size"`
	Mode      StickerMode  `json:"mode"`
	PackID    string       `json:"pack_id"`
	Pack      *StickerPack `json:"pack"`
	CreatedAt time.Time    `json:"created_at"`
	UpdatedAt time.Time    `json:"updated_at"`
}

// DisplayName returns the sticker's name, falling back to its slug.
func (s Sticker) DisplayName() string {
	if name := strings.TrimSpace(s.Name); name != "" {
		return name
	}
	return s.Slug
}

// Placeholder is the sticker's Markdown placeholder, :prefix+slug:, using
// packPrefix when the sticker's pack is absent.
func (s Sticker) Placeholder(packPrefix string) string {
	prefix := packPrefix
	if prefix == "" && s.Pack != nil {
		prefix = s.Pack.Prefix
	}
	return ":" + prefix + "+" + s.Slug + ":"
}

// StickerPack is a pack of stickers (StickerPack).
type StickerPack struct {
	ID          string     `json:"id"`
	Name        string     `json:"name"`
	Description string     `json:"description"`
	Prefix      string     `json:"prefix"`
	PublisherID string     `json:"publisher_id"`
	Icon        *File      `json:"icon"`
	Publisher   *Publisher `json:"publisher"`
	Order       int        `json:"order"`
	Stickers    []Sticker  `json:"stickers"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
}

// IconURL resolves the pack's icon, or its first sticker's image, to the
// URL that serves it.
func (p StickerPack) IconURL(server string) string {
	if p.Icon != nil {
		if u := FileURL(server, p.Icon.ID, p.Icon.URL); u != "" {
			return u
		}
	}
	for _, st := range p.Stickers {
		if st.Image != nil {
			if u := FileURL(server, st.Image.ID, st.Image.URL); u != "" {
				return u
			}
		}
	}
	return ""
}

// StickerOwnership is a user's ownership of a sticker pack
// (StickerPackOwnership).
type StickerOwnership struct {
	ID        string       `json:"id"`
	PackID    string       `json:"pack_id"`
	Pack      *StickerPack `json:"pack"`
	AccountID string       `json:"account_id"`
	Order     int          `json:"order"`
	CreatedAt time.Time    `json:"created_at"`
	UpdatedAt time.Time    `json:"updated_at"`
}

// StickerPackQuery selects one page of the sticker marketplace.
type StickerPackQuery struct {
	Offset    int
	Take      int
	Publisher string
	Order     string // "usage" for popularity, else newest
	Query     string
}

// StickerPackPage is one response of ListStickerPacks.
type StickerPackPage struct {
	Packs []StickerPack
	Total int
}

// StickerOrderItem is one owned pack's new order in ReorderOwnedStickerPacks.
type StickerOrderItem struct {
	ID    string `json:"id"`
	Order int    `json:"order"`
}

// StickerImageURL resolves a sticker's image to the URL that serves it.
func StickerImageURL(server string, s Sticker) string {
	if s.Image == nil {
		return ""
	}
	return FileURL(server, s.Image.ID, s.Image.URL)
}
