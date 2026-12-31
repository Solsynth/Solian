package network

import (
	"encoding/json"
	"strconv"
	"strings"
	"time"

	"solian/locales"
)

// Post is the subset of SnPost the timeline shows. The JSON field names match
// the server's snake_case payload.
type Post struct {
	ID             string         `json:"id"`
	Title          string         `json:"title"`
	Content        string         `json:"content"`
	Type           int            `json:"type"`
	PublishedAt    *time.Time     `json:"published_at"`
	EditedAt       *time.Time     `json:"edited_at"`
	CreatedAt      time.Time      `json:"created_at"`
	Publisher      *Publisher     `json:"publisher"`
	Attachments    []Attachment   `json:"attachments"`
	ReactionsCount map[string]int `json:"reactions_count"`
	RepliesCount   int            `json:"replies_count"`
	BoostCount     int            `json:"boost_count"`
	Upvotes        int            `json:"upvotes"`
	Downvotes      int            `json:"downvotes"`
	ViewsTotal     int            `json:"views_total"`
	Tags           []Tag          `json:"tags"`
	Categories     []Category     `json:"categories"`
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

// Account is the account behind a publisher or chat member; its profile
// carries the presence and avatar used by the feed and chat.
type Account struct {
	ID          string          `json:"id"`
	Name        string          `json:"name"`
	Nick        string          `json:"nick"`
	AutomatedID *string         `json:"automated_id"`
	Profile     *AccountProfile `json:"profile"`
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
	Picture    *File      `json:"picture"`
	Background *File      `json:"background"`
	LastSeenAt *time.Time `json:"last_seen_at"`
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
	if p.Account != nil && strings.TrimSpace(p.Account.Name) != "" {
		return "@" + strings.TrimSpace(p.Account.Name)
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
	ID   string `json:"id"`
	Name string `json:"name"`
	URL  string `json:"url"`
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

// AccountStatus is an account's public presence and custom status. Type is
// StatusType (0 default, 1 busy, 2 do not disturb, 3 invisible); the older
// wire shapes may spell it out as a string, which UnmarshalJSON accepts.
type AccountStatus struct {
	ID            string     `json:"id"`
	Attitude      int        `json:"attitude"`
	IsOnline      bool       `json:"is_online"`
	IsIdle        bool       `json:"is_idle"`
	IdleSince     *time.Time `json:"idle_since"`
	IsCustomized  bool       `json:"is_customized"`
	Type          int        `json:"type"`
	IsInvisible   bool       `json:"is_invisible"`
	IsNotDisturb  bool       `json:"is_not_disturb"`
	Label         string     `json:"label"`
	Symbol        string     `json:"symbol"`
	Icon          *File      `json:"icon"`
	Background    *File      `json:"background"`
	AppIdentifier string     `json:"app_identifier"`
	IsAutomated   bool       `json:"is_automated"`
	AccountID     string     `json:"account_id"`
	Account       *Account   `json:"account"`
	ClearedAt     *time.Time `json:"cleared_at"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"`
}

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
		AppIdentifier string          `json:"app_identifier"`
		IsAutomated   bool            `json:"is_automated"`
		AccountID     string          `json:"account_id"`
		Account       *Account        `json:"account"`
		ClearedAt     *time.Time      `json:"cleared_at"`
		CreatedAt     time.Time       `json:"created_at"`
		UpdatedAt     time.Time       `json:"updated_at"`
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
		AppIdentifier: raw.AppIdentifier,
		IsAutomated:   raw.IsAutomated,
		AccountID:     raw.AccountID,
		Account:       raw.Account,
		ClearedAt:     raw.ClearedAt,
		CreatedAt:     raw.CreatedAt,
		UpdatedAt:     raw.UpdatedAt,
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
	ID          string     `json:"id"`
	Type        string     `json:"type"`
	Label       string     `json:"label"`
	Caption     string     `json:"caption"`
	ActivatedAt *time.Time `json:"activated_at"`
	ExpiredAt   *time.Time `json:"expired_at"`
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
	ID        string         `json:"id"`
	Order     int            `json:"order"`
	Kind      int            `json:"kind"`
	WidgetKey string         `json:"widget_key"`
	IsEnabled bool           `json:"is_enabled"`
	Payload   map[string]any `json:"payload"`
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

// RealmMember is one member row returned by /passport/realms/{slug}/members.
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
	ID       string  `json:"id"`
	Currency string  `json:"currency"`
	Amount   float64 `json:"amount"`
	WalletID string  `json:"wallet_id"`
}

// Wallet is a Solar Network wallet with currency pockets.
type Wallet struct {
	ID        string         `json:"id"`
	Name      string         `json:"name"`
	IsPrimary bool           `json:"is_primary"`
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

// Transaction is a wallet ledger entry.
type Transaction struct {
	ID          string    `json:"id"`
	Amount      float64   `json:"amount"`
	Currency    string    `json:"currency"`
	Status      string    `json:"status"`
	Description string    `json:"description"`
	FromWallet  string    `json:"from_wallet_id"`
	ToWallet    string    `json:"to_wallet_id"`
	CreatedAt   time.Time `json:"created_at"`
}

// WalletFund is a crowdfunding envelope / pool linked to a wallet.
type WalletFund struct {
	ID          string    `json:"id"`
	Title       string    `json:"title"`
	Description string    `json:"description"`
	Currency    string    `json:"currency"`
	Goal        float64   `json:"goal"`
	Current     float64   `json:"current"`
	CreatedAt   time.Time `json:"created_at"`
}

// WalletOrder is a wallet payment order.
type WalletOrder struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	Currency  string    `json:"currency"`
	Amount    float64   `json:"amount"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"created_at"`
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
	JoinedAt     *time.Time     `json:"joined_at"`
	LeaveAt      *time.Time     `json:"leave_at"`
	ConfirmedAt  *time.Time     `json:"confirmed_at"`
	TimeoutUntil *time.Time     `json:"timeout_until"`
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
	ID             string       `json:"id"`
	Name           string       `json:"name"`
	Slug           string       `json:"slug"`
	Description    string       `json:"description"`
	Type           int          `json:"type"`
	IsCommunity    bool         `json:"is_community"`
	IsPublic       bool         `json:"is_public"`
	EncryptionMode int          `json:"encryption_mode"`
	Picture        *File        `json:"picture"`
	Background     *File        `json:"background"`
	AccountID      *string      `json:"account_id"`
	RealmID        *string      `json:"realm_id"`
	Realm          *Realm       `json:"realm"`
	Members        []ChatMember `json:"members"`
	UnreadCount    int          `json:"unread_count"`
	CreatedAt      time.Time    `json:"created_at"`
	UpdatedAt      time.Time    `json:"updated_at"`
}

// IsDirect reports whether this room is a direct message conversation.
func (r ChatRoom) IsDirect() bool {
	return r.Type == ChatRoomTypeDirect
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
	ID                 string          `json:"id"`
	RoomID             string          `json:"room_id"`
	ChatRoomID         string          `json:"chat_room_id"`
	RoomSequence       int64           `json:"room_sequence"`
	Type               string          `json:"type"`
	Content            string          `json:"content"`
	ClientMessageID    string          `json:"client_message_id"`
	Nonce              string          `json:"nonce"`
	Meta               map[string]any  `json:"meta"`
	MembersMentioned   []string        `json:"members_mentioned"`
	Attachments        []Attachment    `json:"attachments"`
	ReactionsCount     map[string]int  `json:"reactions_count"`
	ReactionsMade      map[string]bool `json:"reactions_made"`
	RepliedMessageID   *string         `json:"replied_message_id"`
	RepliedMessage     *ChatMessage    `json:"replied_message"`
	ForwardedMessageID *string         `json:"forwarded_message_id"`
	ForwardedMessage   *ChatMessage    `json:"forwarded_message"`
	ThreadID           *string         `json:"thread_id"`
	ThreadRepliesCount int             `json:"thread_replies_count"`
	SenderID           string          `json:"sender_id"`
	Sender             *ChatMember     `json:"sender"`
	IsEncrypted        bool            `json:"is_encrypted"`
	EditedAt           *time.Time      `json:"edited_at"`
	DeletedAt          *time.Time      `json:"deleted_at"`
	CreatedAt          time.Time       `json:"created_at"`
	UpdatedAt          time.Time       `json:"updated_at"`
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

// SendChatMessageRequest is the JSON payload for POST /messager/chat/{roomID}/messages.
type SendChatMessageRequest struct {
	Content            string  `json:"content,omitempty"`
	ClientMessageID    string  `json:"client_message_id,omitempty"`
	Nonce              string  `json:"nonce,omitempty"`
	RepliedMessageID   *string `json:"replied_message_id,omitempty"`
	ForwardedMessageID *string `json:"forwarded_message_id,omitempty"`
}

// Notification is a user notification.
type Notification struct {
	ID        string     `json:"id"`
	Topic     string     `json:"topic"`
	Title     string     `json:"title"`
	Body      string     `json:"body"`
	ViewedAt  *time.Time `json:"viewed_at"`
	CreatedAt time.Time  `json:"created_at"`
}

// CreatePostRequest is the JSON payload for creating a new post.
type CreatePostRequest struct {
	Title       string   `json:"title,omitempty"`
	Description string   `json:"description,omitempty"`
	Content     string   `json:"content"`
	Type        int      `json:"type"`
	Tags        []string `json:"tags,omitempty"`
	Categories  []string `json:"categories,omitempty"`
	Realm       string   `json:"realm,omitempty"`
}

// CurrentAccount is the signed-in user profile returned by /stargate/accounts/me.
type CurrentAccount struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Nick    string `json:"nick"`
	Email   string `json:"email"`
	Profile *struct {
		Picture    *File  `json:"picture"`
		Background *File  `json:"background"`
		Bio        string `json:"bio"`
	} `json:"profile"`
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
