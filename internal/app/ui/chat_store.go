package ui

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"reflect"
	"slices"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"solian/internal/app/store/chatdb"
	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf"
	s "src.solsynth.dev/islandui/iuf/style"
	"src.solsynth.dev/islandui/iuf/ui"
)

// ChatSource optionally supplies chat rooms and message read/write operations.
type ChatSource interface {
	ListChatRooms(ctx context.Context) ([]network.ChatRoom, error)
	ListChatMessages(ctx context.Context, roomID string, offset, take int) ([]network.ChatMessage, error)
	SendChatMessage(ctx context.Context, roomID, content string) (network.ChatMessage, error)
}

// RichChatSource is the full Messager API surface implemented by *network.Client.
// Chat gracefully degrades when a stub only implements ChatSource.
type RichChatSource interface {
	ChatSource
	ListChatRoomsWithGroups(ctx context.Context) (network.ChatRoomList, error)
	GetChatSummary(ctx context.Context) (map[string]network.ChatSummary, error)
	MarkAllChatsRead(ctx context.Context) error
	GetChatOnlineStatus(ctx context.Context, roomID string) (network.ChatOnlineStatus, error)
	GetChatRoomIdentity(ctx context.Context, roomID string) (network.ChatMember, error)
	ListChatMessagesPage(ctx context.Context, roomID string, offset, take int) (network.ChatMessagePage, error)
	SendChatMessageWithOptions(ctx context.Context, roomID string, req network.SendChatMessageRequest) (network.ChatMessage, error)
	UpdateChatMessage(ctx context.Context, roomID, messageID, content string) (network.ChatMessage, error)
	DeleteChatMessage(ctx context.Context, roomID, messageID string) error
	ToggleChatReaction(ctx context.Context, roomID, messageID, symbol string, attitude int) error
	ListChatReactions(ctx context.Context, roomID, messageID, symbol string, offset, take int) (network.ChatReactionPage, error)
}

const (
	chatMessagePageSize         = 40
	chatAnimationBatchThreshold = 10

	// chatWindowSize is how many timeline messages one room keeps in memory
	// when the SQLite store is available: two pages, enough to scroll a
	// couple of screens before older or newer messages page back in from disk.
	chatWindowSize = 2 * chatMessagePageSize
	// chatWindowPage is how many stored messages one scroll-driven window
	// shift loads back from SQLite.
	chatWindowPage = chatMessagePageSize

	chatActivityTTL           = 6 * time.Second
	chatTypingCleanupInterval = 5 * time.Second
	chatTypingSendCooldown    = 850 * time.Millisecond
	chatUploadThrottle        = 1 * time.Second
	chatSubscribeRefresh      = 4 * time.Minute
	chatMessageFlashHold      = 900 * time.Millisecond
)

// chatFriendsOverviewSource optionally supplies online friends presence for
// the chat list quick-access strip and DM online badges (implemented by
// *network.Client via DashboardSource).
type chatFriendsOverviewSource interface {
	ListFriendsOverview(ctx context.Context, includeOffline bool) ([]network.FriendOverviewItem, error)
}

// chatActivityStatus is one active peer typing/speaking/uploading indicator,
// mirroring Solian's ChatActivityStatus in lib/chat/pods/chat_subscribe.dart.
type chatActivityStatus struct {
	roomID       string
	sender       network.ChatMember
	timestamp    time.Time
	activityType string
	progress     float64
}

func (a chatActivityStatus) senderName() string {
	return a.sender.DisplayName()
}

type chatSendState uint8

const (
	chatStateSent chatSendState = iota
	chatStateSending
	chatStateFailed
)

// chatWindowState records whether the SQLite store holds messages outside the
// in-memory window on either side, so scrolling can page them back in.
type chatWindowState struct {
	older bool
	newer bool
}

// chatEntry is one message row in a room's chronological timeline, carrying
// local optimistic send status when freshly composed.
type chatEntry struct {
	msg     network.ChatMessage
	state   chatSendState
	errText string
	// localAttachments are the composer attachments of a message still
	// uploading or failed to send, kept so a retry joins the same uploads.
	localAttachments []*composerAttachment
	localEmbeds      []map[string]any
	uploading        bool
	uploadProgress   float64
	// showSpinner turns on the outside circular spinner after a slow send
	// delay or when the send falls back to HTTP.
	showSpinner bool
	// httpFallback marks a send that fell back from realtime transport to HTTP.
	httpFallback bool
}

// chatSendingSpinnerDelay is how long an in-flight chat message stays subtly
// translucent before revealing the outside circular spinner.
var chatSendingSpinnerDelay = 1500 * time.Millisecond

func (e chatEntry) key() string {
	if e.msg.ID != "" {
		return e.msg.ID
	}
	if e.msg.ClientMessageID != "" {
		return "local:" + e.msg.ClientMessageID
	}
	return fmt.Sprintf("ts:%d", e.msg.CreatedAt.UnixNano())
}

// stableKey returns an identity key that stays constant across optimistic send
// and server confirmation (matching Solian's `message.clientMessageId ?? message.id`).
func (e chatEntry) stableKey() string {
	if e.msg.ClientMessageID != "" {
		return "c:" + e.msg.ClientMessageID
	}
	if e.msg.ID != "" {
		return "m:" + e.msg.ID
	}
	return fmt.Sprintf("ts:%d", e.msg.CreatedAt.UnixNano())
}

type customChatSection struct {
	group network.ChatGroup
	rooms []network.ChatRoom
}

type realmChatSection struct {
	realmID string
	realm   *network.Realm
	rooms   []network.ChatRoom
}

type groupedChatSections struct {
	customGroups   []customChatSection
	realmGroups    []realmChatSection
	ungroupedRooms []network.ChatRoom
}

var chatNonceSeq atomic.Uint64

func nextChatNonce() string {
	n := chatNonceSeq.Add(1)
	return fmt.Sprintf("solian-%d-%d", time.Now().UnixMilli(), n)
}

// chatStore owns all reactive state and async network coordination for the
// Messages view. All signal writes occur on the UI thread via c.Post or
// direct user event handlers.
type chatStore struct {
	app  *App
	c    *ui.Context
	cs   ChatSource
	rich RichChatSource // nil when source only implements ChatSource

	ctx          context.Context
	cancel       context.CancelFunc
	ws           *network.WSClient // optional override for standalone unit tests
	wsEnabled    bool
	unsubWS      func()
	unsubWSState func()

	wsState            *ui.Signal[network.WSState]
	rooms              *ui.Signal[[]network.ChatRoom]
	groups             *ui.Signal[[]network.ChatGroup]
	summaries          *ui.Signal[map[string]network.ChatSummary]
	activeRoomID       *ui.Signal[string]
	messagesByRoom     *ui.Signal[map[string][]chatEntry]
	hasMoreOlder       *ui.Signal[map[string]bool]
	onlineByRoom       *ui.Signal[map[string]network.ChatOnlineStatus]
	onlineFriends      *ui.Signal[map[string]network.FriendOverviewItem]
	myMemberByRoom     *ui.Signal[map[string]network.ChatMember]
	activitiesByRoom   *ui.Signal[map[string][]chatActivityStatus]
	readReceiptsByRoom *ui.Signal[map[string]map[string]time.Time]
	pinnedRoomIDs      *ui.Signal[map[string]bool]
	pinsByRoom         *ui.Signal[map[string][]network.ChatMessagePin]
	collapsedGroups    *ui.Signal[map[string]bool]

	activeScope      *ui.Signal[string]
	infoOpen         *ui.Signal[bool]
	infoTab          *ui.Signal[string]
	composerExpanded *ui.Signal[bool]

	// In-room search: the search bar below the split header searches loaded
	// messages locally and older history through the cloud endpoint.
	searchOpen         *ui.Signal[bool]
	searchQuery        *ui.Signal[string]
	searchRoomID       string
	searchFocusPending bool
	searchGroups       *ui.Signal[[]network.ChatSearchRoomGroup]
	searchSearching    *ui.Signal[bool]
	searchSearched     *ui.Signal[bool]
	searchLoadingMore  *ui.Signal[bool]
	searchHasMore      *ui.Signal[bool]
	searchTotal        *ui.Signal[int]
	searchOffset       *ui.Signal[int]
	searchErr          *ui.Signal[string]
	searchGen          int
	searchTimer        func()
	searchCancel       context.CancelFunc

	detailRoom          *ui.Signal[*network.ChatRoom]
	detailIdentity      *ui.Signal[*network.ChatMember]
	detailMembers       *ui.Signal[[]network.ChatMember]
	detailLoading       *ui.Signal[bool]
	detailErr           *ui.Signal[string]
	detailInviteOpen    *ui.Signal[bool]
	detailInviteQuery   *ui.Signal[string]
	detailInviteResults *ui.Signal[[]network.Account]
	detailInviting      *ui.Signal[bool]
	detailInviteErr     *ui.Signal[string]
	detailConfirmOpen   *ui.Signal[bool]
	detailConfirmKind   *ui.Signal[string]
	detailConfirmTarget *ui.Signal[*network.ChatMember]

	formOpen         *ui.Signal[bool]
	formEditID       *ui.Signal[string]
	formLoading      *ui.Signal[bool]
	formSaving       *ui.Signal[bool]
	formErr          *ui.Signal[string]
	formLoadErr      *ui.Signal[string]
	formName         *ui.Signal[string]
	formDesc         *ui.Signal[string]
	formSlug         *ui.Signal[string]
	formPublic       *ui.Signal[bool]
	formCommunity    *ui.Signal[bool]
	formReceipts     *ui.Signal[bool]
	formPictureID    *ui.Signal[string]
	formBackgroundID *ui.Signal[string]
	formUploading    *ui.Signal[string]
	formNick         *ui.Signal[string]

	createMenuOpen *ui.Signal[bool]
	directOpen     *ui.Signal[bool]
	directQuery    *ui.Signal[string]
	directResults  *ui.Signal[[]network.Account]
	directBusy     *ui.Signal[bool]
	directErr      *ui.Signal[string]
	composerTab    *ui.Signal[int]
	draft          *ui.Signal[string]
	attachments    *ui.Signal[[]*composerAttachment]
	embeds         *ui.Signal[[]map[string]any]
	replyingTo     *ui.Signal[*network.ChatMessage]
	editingMsg     *ui.Signal[*network.ChatMessage]

	reactionSheetOpen      *ui.Signal[bool]
	reactionSheetRoomID    *ui.Signal[string]
	reactionSheetMessageID *ui.Signal[string]
	reactionSheetTab       *ui.Signal[string]
	reactionSheetFilter    *ui.Signal[string]

	pendingJump    *ui.Signal[string]
	flashMsgID     *ui.Signal[string]
	flashCancel    func()
	flashSeq       uint64
	composerHeight *ui.Signal[float32]
	messageEls     map[string]ui.Element
	jumpLoading    bool
	// olderAnchorID, olderAnchorY and olderAnchorPending keep the message
	// the user was reading where it was as older messages are prepended
	// above it: the anchor's window Y before the prepend, and that the
	// next frame moves the scroll to hold it once the new rows laid out.
	olderAnchorID      string
	olderAnchorY       float32
	olderAnchorPending bool

	loadingRooms    *ui.Signal[bool]
	loadingMessages *ui.Signal[bool]
	loadingOlder    *ui.Signal[bool]
	syncing         *ui.Signal[bool]
	markingAllRead  *ui.Signal[bool]
	errMsg          *ui.Signal[string]

	railScroll *ui.ScrollState
	listScroll *ui.ScrollState
	msgScroll  *ui.ScrollState

	// New-message entrance animation tracking (mirrors Solian's
	// RoomMessageList + MessageItemWrapper: skip initial load, older history,
	// and large batches >= 10, and animate each newly arriving key once).
	roomLoaded         map[string]bool
	seenMsgKeys        map[string]map[string]struct{}
	animateMsgStagger  map[string]map[string]int
	sendMorphSeq       *ui.Signal[uint64]
	sendMorphTags      map[string]map[string]chatSendMorphTag
	stickToBottomUntil time.Time
	lastStickMaxY      float32
	// pendingBottomScroll blocks scroll-up paging while a scroll to the end
	// settles; bottomScrollHold counts the layout frames the guard outlives.
	pendingBottomScroll bool
	bottomScrollHold    int

	seenUnreadIDs    *boundedIDSet
	lastTypingSentAt time.Time
	lastUploadSentAt time.Time
	lastUploadPct    int
	hasLastUpload    bool
	nowFn            func() time.Time
	roomGen          int

	// SQLite-backed message store and the sliding window of messages held in
	// memory per room. db is nil when persistence is disabled; messages then
	// stay in memory unbounded. window holds rooms whose window is loaded.
	db        *chatdb.DB
	e2ee      *chatE2EEState
	window    map[string]chatWindowState
	windowRev *ui.Signal[map[string]int]

	// App-level cache support: the store outlives chat page mounts so tab
	// switches keep rooms, summaries and loaded timelines instantly; a quiet
	// on-disk snapshot beside the session keeps them available offline.
	cachePath          string
	roomsFetchedAt     time.Time
	summariesFetchedAt time.Time
	messagesFetchedAt  map[string]time.Time
	started            bool
	attachGen          uint64
	attached           atomic.Bool
	closed             atomic.Bool
	cacheDiscard       atomic.Bool
	cacheDirty         bool
	cacheTimer         *time.Timer
	cacheMu            sync.Mutex
	cacheSeq           uint64
	cacheWrittenSeq    uint64
}

// boundedIDSet tracks up to cap recently seen message IDs in insertion order,
// mirroring Solian's BoundedIdSet for at-least-once WebSocket delivery dedupe.
type boundedIDSet struct {
	cap   int
	order []string
	set   map[string]struct{}
}

func newBoundedIDSet(cap int) *boundedIDSet {
	if cap <= 0 {
		cap = 512
	}
	return &boundedIDSet{
		cap: cap,
		set: make(map[string]struct{}, cap),
	}
}

func (s *boundedIDSet) add(id string) bool {
	if s == nil || id == "" {
		return false
	}
	if _, exists := s.set[id]; exists {
		return false
	}
	if len(s.order) >= s.cap {
		oldest := s.order[0]
		s.order = s.order[1:]
		delete(s.set, oldest)
	}
	s.order = append(s.order, id)
	s.set[id] = struct{}{}
	return true
}

// chatAffectsUnreadState mirrors Solian's _affectsUnreadState in
// lib/chat/pods/chat_summary.dart: skips upload placeholders and messages.*
// mutation rows except messages.sync.finalize, which completes a placeholder.
func chatAffectsUnreadState(msg network.ChatMessage) bool {
	if msg.Type == "placeholder" {
		return false
	}
	if msg.Type == "messages.sync.finalize" {
		return true
	}
	return !strings.HasPrefix(msg.Type, "messages.")
}

// chatArrivalMessageID returns the logical message ID used for unread dedupe
// (meta["message_id"] for messages.sync.finalize, else msg.ID).
func chatArrivalMessageID(msg network.ChatMessage) string {
	if msg.Type == "messages.sync.finalize" {
		if target, ok := msg.Meta["message_id"].(string); ok && target != "" {
			return target
		}
	}
	return msg.ID
}

// chatCountsForNotification mirrors Solian's _countsForNotification:
// notify 0 counts every message, notify 1 counts mentions only, others are muted.
func chatCountsForNotification(accountID string, member *network.ChatMember, msg network.ChatMessage) bool {
	if accountID == "" {
		return true
	}
	if member == nil {
		return false
	}
	switch member.Notify {
	case 0:
		return true
	case 1:
		return slices.Contains(msg.MembersMentioned, accountID)
	default:
		return false
	}
}

// chatUnreadEffect mirrors Solian's _unreadEffect for an arriving message.
func chatUnreadEffect(msg network.ChatMessage, accountID string, member *network.ChatMember) (count, unread bool) {
	if !chatAffectsUnreadState(msg) {
		return false, false
	}
	if (accountID != "" && msg.SenderAccountID() == accountID) ||
		(member != nil && member.ID != "" && msg.SenderID == member.ID) {
		return false, false
	}
	return chatCountsForNotification(accountID, member, msg), true
}

func sameChatSource(a, b ChatSource) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	av, bv := reflect.ValueOf(a), reflect.ValueOf(b)
	if av.Type() != bv.Type() || !av.Type().Comparable() {
		return false
	}
	return a == b
}

func newChatStore(a *App, c *ui.Context, cs ChatSource) *chatStore {
	ctx, cancel := context.WithCancel(context.Background())
	rich, _ := cs.(RichChatSource)

	cachePath := ""
	dbPath := ""
	if a != nil {
		cachePath = a.chatCachePath()
		dbPath = a.chatDBPath()
	}
	var msgDB *chatdb.DB
	if dbPath != "" {
		if opened, err := chatdb.Open(dbPath); err == nil {
			msgDB = opened
		}
	}
	var cache chatCacheFile
	hasCache := false
	if cachePath != "" {
		if loaded, ok := loadChatCache(cachePath); ok {
			mismatch := false
			if loaded.Server != "" && a != nil && a.session != nil && loaded.Server != a.session.Server {
				mismatch = true
			}
			if loaded.AccountID != "" && a != nil && a.session != nil {
				if me := a.session.Me.Peek(); me != nil && me.ID != "" && me.ID != loaded.AccountID {
					mismatch = true
				}
			}
			if !mismatch {
				cache = loaded
				hasCache = true
			}
		}
	}
	legacyMessages := map[string][]network.ChatMessage(nil)
	if hasCache && len(cache.Messages) > 0 {
		legacyMessages = cache.Messages
	}
	rooms := []network.ChatRoom(nil)
	groups := []network.ChatGroup(nil)
	summaries := map[string]network.ChatSummary{}
	hasMoreOlder := map[string]bool{}
	readReceipts := map[string]map[string]time.Time{}
	myMembers := map[string]network.ChatMember{}
	pinnedRoomIDs := map[string]bool{}
	collapsedGroups := map[string]bool{}
	var roomsFetchedAt, summariesFetchedAt time.Time
	messagesFetchedAt := map[string]time.Time{}
	if hasCache {
		rooms = cache.Rooms
		groups = cache.Groups
		if cache.Summaries != nil {
			summaries = cache.Summaries
		}
		if cache.HasMoreOlder != nil {
			hasMoreOlder = cache.HasMoreOlder
		}
		if cache.ReadReceipts != nil {
			readReceipts = cache.ReadReceipts
		}
		if cache.MyMembers != nil {
			myMembers = cache.MyMembers
		}
		if cache.PinnedRoomIDs != nil {
			pinnedRoomIDs = cache.PinnedRoomIDs
		}
		if cache.CollapsedGroups != nil {
			collapsedGroups = cache.CollapsedGroups
		}
		roomsFetchedAt = cache.RoomsFetchedAt
		summariesFetchedAt = cache.SummariesFetchedAt
		if cache.MessagesFetchedAt != nil {
			messagesFetchedAt = cache.MessagesFetchedAt
		}
	}
	cachedRooms := hasCache && (!roomsFetchedAt.IsZero() || len(rooms) > 0)

	st := &chatStore{
		app:                    a,
		c:                      c,
		cs:                     cs,
		rich:                   rich,
		ctx:                    ctx,
		cancel:                 cancel,
		wsState:                ui.NewSignal(network.WSStateDisconnected),
		rooms:                  ui.NewSignalFunc[[]network.ChatRoom](rooms, nil),
		groups:                 ui.NewSignalFunc[[]network.ChatGroup](groups, nil),
		summaries:              ui.NewSignalFunc(summaries, nil),
		activeRoomID:           ui.NewSignal(""),
		messagesByRoom:         ui.NewSignalFunc(map[string][]chatEntry{}, nil),
		hasMoreOlder:           ui.NewSignalFunc(hasMoreOlder, nil),
		onlineByRoom:           ui.NewSignalFunc(map[string]network.ChatOnlineStatus{}, nil),
		onlineFriends:          ui.NewSignalFunc(map[string]network.FriendOverviewItem{}, nil),
		myMemberByRoom:         ui.NewSignalFunc(myMembers, nil),
		activitiesByRoom:       ui.NewSignalFunc(map[string][]chatActivityStatus{}, nil),
		readReceiptsByRoom:     ui.NewSignalFunc(readReceipts, nil),
		pinnedRoomIDs:          ui.NewSignalFunc(pinnedRoomIDs, nil),
		pinsByRoom:             ui.NewSignalFunc(map[string][]network.ChatMessagePin{}, nil),
		collapsedGroups:        ui.NewSignalFunc(collapsedGroups, nil),
		activeScope:            ui.NewSignal(""),
		infoOpen:               ui.NewSignal(false),
		infoTab:                ui.NewSignal("overview"),
		composerExpanded:       ui.NewSignal(false),
		searchOpen:             ui.NewSignal(false),
		searchQuery:            ui.NewSignal(""),
		searchGroups:           ui.NewSignalFunc[[]network.ChatSearchRoomGroup](nil, nil),
		searchSearching:        ui.NewSignal(false),
		searchSearched:         ui.NewSignal(false),
		searchLoadingMore:      ui.NewSignal(false),
		searchHasMore:          ui.NewSignal(false),
		searchTotal:            ui.NewSignal(0),
		searchOffset:           ui.NewSignal(0),
		searchErr:              ui.NewSignal(""),
		detailRoom:             ui.NewSignalFunc[*network.ChatRoom](nil, nil),
		detailIdentity:         ui.NewSignalFunc[*network.ChatMember](nil, nil),
		detailMembers:          ui.NewSignalFunc[[]network.ChatMember](nil, nil),
		detailLoading:          ui.NewSignal(false),
		detailErr:              ui.NewSignal(""),
		formOpen:               ui.NewSignal(false),
		formEditID:             ui.NewSignal(""),
		formLoading:            ui.NewSignal(false),
		formSaving:             ui.NewSignal(false),
		formErr:                ui.NewSignal(""),
		formLoadErr:            ui.NewSignal(""),
		formName:               ui.NewSignal(""),
		formDesc:               ui.NewSignal(""),
		formSlug:               ui.NewSignal(""),
		formPublic:             ui.NewSignal(true),
		formCommunity:          ui.NewSignal(false),
		formReceipts:           ui.NewSignal(true),
		formPictureID:          ui.NewSignal(""),
		formBackgroundID:       ui.NewSignal(""),
		formUploading:          ui.NewSignal(""),
		formNick:               ui.NewSignal(""),
		detailInviteOpen:       ui.NewSignal(false),
		detailInviteQuery:      ui.NewSignal(""),
		detailInviteResults:    ui.NewSignalFunc[[]network.Account](nil, nil),
		detailInviting:         ui.NewSignal(false),
		detailInviteErr:        ui.NewSignal(""),
		detailConfirmOpen:      ui.NewSignal(false),
		detailConfirmKind:      ui.NewSignal(""),
		detailConfirmTarget:    ui.NewSignalFunc[*network.ChatMember](nil, nil),
		createMenuOpen:         ui.NewSignal(false),
		directOpen:             ui.NewSignal(false),
		directQuery:            ui.NewSignal(""),
		directResults:          ui.NewSignalFunc[[]network.Account](nil, nil),
		directBusy:             ui.NewSignal(false),
		directErr:              ui.NewSignal(""),
		composerTab:            ui.NewSignal(0),
		draft:                  ui.NewSignal(""),
		attachments:            ui.NewSignalFunc[[]*composerAttachment](nil, nil),
		embeds:                 ui.NewSignalFunc[[]map[string]any](nil, nil),
		replyingTo:             ui.NewSignalFunc[*network.ChatMessage](nil, nil),
		editingMsg:             ui.NewSignalFunc[*network.ChatMessage](nil, nil),
		reactionSheetOpen:      ui.NewSignal(false),
		reactionSheetRoomID:    ui.NewSignal(""),
		reactionSheetMessageID: ui.NewSignal(""),
		reactionSheetTab:       ui.NewSignal("overview"),
		reactionSheetFilter:    ui.NewSignal(""),
		pendingJump:            ui.NewSignal(""),
		flashMsgID:             ui.NewSignal(""),
		composerHeight:         ui.NewSignal(float32(48)),
		messageEls:             map[string]ui.Element{},
		loadingRooms:           ui.NewSignal(cs != nil && !cachedRooms),
		loadingMessages:        ui.NewSignal(false),
		loadingOlder:           ui.NewSignal(false),
		syncing:                ui.NewSignal(false),
		markingAllRead:         ui.NewSignal(false),
		errMsg:                 ui.NewSignal(""),
		railScroll:             ui.NewScrollState(),
		listScroll:             ui.NewScrollState(),
		msgScroll:              ui.NewScrollState(),
		roomLoaded:             map[string]bool{},
		seenMsgKeys:            map[string]map[string]struct{}{},
		animateMsgStagger:      map[string]map[string]int{},
		sendMorphSeq:           ui.NewSignal(uint64(0)),
		sendMorphTags:          map[string]map[string]chatSendMorphTag{},
		windowRev:              ui.NewSignalFunc(map[string]int{}, nil),
		seenUnreadIDs:          newBoundedIDSet(512),
		nowFn:                  time.Now,
		db:                     msgDB,
		e2ee:                   newChatE2EEState(),
		window:                 map[string]chatWindowState{},
		cachePath:              cachePath,
		roomsFetchedAt:         roomsFetchedAt,
		summariesFetchedAt:     summariesFetchedAt,
		messagesFetchedAt:      messagesFetchedAt,
	}
	if msgDB != nil && len(legacyMessages) > 0 {
		// Migrate snapshots from before messages moved into SQLite.
		for roomID, msgs := range legacyMessages {
			st.persistMessages(roomID, msgs)
		}
		st.markCacheDirty()
	}
	return st
}

func (st *chatStore) wsClient() *network.WSClient {
	if st.ws != nil {
		return st.ws
	}
	if st.app != nil {
		return st.app.realtime.ws
	}
	return nil
}

func (st *chatStore) attach(c *ui.Context) uint64 {
	st.attachGen++
	st.c = c
	st.attached.Store(true)
	return st.attachGen
}

func (st *chatStore) detach(gen uint64) {
	if st.attachGen != gen {
		return
	}
	st.attached.Store(false)
	st.clearMessageFlash()
	st.closeRoomSearch()
	st.messageEls = map[string]ui.Element{}
	st.unloadAllWindows()
}

func (st *chatStore) isAttached(gen uint64) bool {
	return st.attached.Load() && st.attachGen == gen
}

func (st *chatStore) isViewingRoom(roomID string) bool {
	return roomID != "" && st.attached.Load() && st.activeRoomID.Peek() == roomID
}

// resume refreshes stale data in the background when the chat page mounts
// again; fresh cache is served without any request.
func (st *chatStore) resume(routeRoomID string) {
	if st.cs == nil || st.ctx.Err() != nil {
		return
	}
	if !st.roomsCacheFresh() || st.roomsFetchedAt.IsZero() {
		st.refreshRoomsQuiet()
	}
	if active := st.activeRoomID.Peek(); active != "" && active == routeRoomID {
		st.clearRoomUnread(active)
		st.sendReadReceipt(active)
		// The page unloads its message window when it closes; put the active
		// room's window back from SQLite before deciding to refresh.
		st.ensureRoomWindow(active)
		if !st.roomMessagesFresh(active) && !st.loadingMessages.Peek() && !st.syncing.Peek() {
			st.syncLatestMessages(active)
		}
	}
}

func (st *chatStore) close() {
	st.closed.Store(true)
	st.closeRoomSearch()
	if st.cacheTimer != nil {
		st.cacheTimer.Stop()
		st.cacheTimer = nil
	}
	st.flushCacheSync()
	st.attached.Store(false)
	st.clearAttachments()
	if ws := st.wsClient(); ws != nil {
		if active := st.activeRoomID.Peek(); active != "" {
			_ = ws.UnsubscribeRoom(active)
		}
	}
	if st.unsubWS != nil {
		st.unsubWS()
		st.unsubWS = nil
	}
	if st.unsubWSState != nil {
		st.unsubWSState()
		st.unsubWSState = nil
	}
	if st.ws != nil {
		st.ws.Close()
		st.ws = nil
	}
	st.cancel()
	st.closeE2EE()
	if st.db != nil {
		_ = st.db.Close()
		st.db = nil
	}
}

func (st *chatStore) myAccountID() string {
	if me := st.app.session.Me.Get(); me != nil {
		return me.ID
	}
	return ""
}

func (st *chatStore) myAccountIDPeek() string {
	if me := st.app.session.Me.Peek(); me != nil {
		return me.ID
	}
	return ""
}

func (st *chatStore) myMemberInRoomPeek(roomID string) *network.ChatMember {
	if mem, ok := st.myMemberByRoom.Peek()[roomID]; ok && mem.ID != "" {
		cp := mem
		return &cp
	}
	myID := st.myAccountIDPeek()
	if myID == "" {
		return nil
	}
	for _, r := range st.rooms.Peek() {
		if r.ID != roomID {
			continue
		}
		for i := range r.Members {
			if r.Members[i].AccountID == myID {
				cp := r.Members[i]
				return &cp
			}
		}
	}
	return nil
}

func (st *chatStore) syncAppChatUnread(sums map[string]network.ChatSummary) {
	if st.app == nil || st.app.realtime.chatUnread == nil {
		return
	}
	total := 0
	for _, sm := range sums {
		total += sm.UnreadCount
	}
	if total < 0 {
		total = 0
	}
	st.app.realtime.chatUnread.Set(total)
}

func (st *chatStore) applyUnreadForArrival(roomID string, msg network.ChatMessage) {
	if !chatAffectsUnreadState(msg) {
		return
	}
	// Claim the arrival ID before checking foreground state so at-least-once
	// replays never double-count.
	if !st.seenUnreadIDs.add(chatArrivalMessageID(msg)) {
		return
	}
	if st.isViewingRoom(roomID) {
		return
	}
	count, unread := chatUnreadEffect(msg, st.myAccountIDPeek(), st.myMemberInRoomPeek(roomID))
	if !unread {
		return
	}
	sums := cloneMap(st.summaries.Peek())
	sm := sums[roomID]
	if count {
		sm.UnreadCount++
	}
	sm.HasUnread = true
	preview := msg
	if msg.Type == "messages.sync.finalize" {
		preview.ID = chatArrivalMessageID(msg)
		preview.Type = "text"
	}
	if sm.LastMessage == nil || !preview.CreatedAt.Before(sm.LastMessage.CreatedAt) {
		sm.LastMessage = &preview
	}
	sums[roomID] = sm
	st.summaries.Set(sums)
	st.markCacheDirty()
	if count && st.app != nil && st.app.realtime.chatUnread != nil {
		st.app.realtime.chatUnread.Set(st.app.realtime.chatUnread.Peek() + 1)
	}
}

func (st *chatStore) activeRoom() *network.ChatRoom {
	id := st.activeRoomID.Get()
	if id == "" {
		return nil
	}
	for _, r := range st.rooms.Get() {
		if r.ID == id {
			cp := r
			return &cp
		}
	}
	return nil
}

func (st *chatStore) roomByID(id string) *network.ChatRoom {
	id = strings.TrimSpace(id)
	if id == "" {
		return nil
	}
	for _, r := range st.rooms.Peek() {
		if r.ID == id {
			cp := r
			return &cp
		}
	}
	return nil
}

func (st *chatStore) roomByIDReactive(id string) *network.ChatRoom {
	id = strings.TrimSpace(id)
	if id == "" {
		return nil
	}
	for _, r := range st.rooms.Get() {
		if r.ID == id {
			cp := r
			return &cp
		}
	}
	return nil
}

func (st *chatStore) activeRoomPeek() *network.ChatRoom {
	id := st.activeRoomID.Peek()
	if id == "" {
		return nil
	}
	for _, r := range st.rooms.Peek() {
		if r.ID == id {
			cp := r
			return &cp
		}
	}
	return nil
}

func (st *chatStore) isOwnMessage(m network.ChatMessage) bool {
	if myID := st.myAccountIDPeek(); myID != "" {
		if m.SenderAccountID() == myID {
			return true
		}
	}
	if roomID := m.EffectiveRoomID(); roomID != "" {
		if mem, ok := st.myMemberByRoom.Peek()[roomID]; ok && mem.ID != "" && m.SenderID == mem.ID {
			return true
		}
	}
	return false
}

func (st *chatStore) totalUnread() int {
	summaries := st.summaries.Get()
	if len(summaries) > 0 {
		total := 0
		for _, sm := range summaries {
			total += sm.UnreadCount
		}
		return total
	}
	total := 0
	for _, r := range st.rooms.Get() {
		total += r.UnreadCount
	}
	return total
}

func (st *chatStore) now() time.Time {
	if st.nowFn != nil {
		return st.nowFn().UTC()
	}
	return time.Now().UTC()
}

func (st *chatStore) seedReadReceiptsFromRooms(rooms []network.ChatRoom) {
	if len(rooms) == 0 {
		return
	}
	cur := st.readReceiptsByRoom.Peek()
	var next map[string]map[string]time.Time
	for _, r := range rooms {
		for _, m := range r.Members {
			if m.AccountID == "" || m.LastReadAt == nil || m.LastReadAt.IsZero() {
				continue
			}
			ts := m.LastReadAt.UTC()
			existing := cur[r.ID][m.AccountID]
			if !existing.IsZero() && !ts.After(existing) {
				continue
			}
			if next == nil {
				next = cloneMap(cur)
			}
			roomMap := cloneMap(next[r.ID])
			roomMap[m.AccountID] = ts
			next[r.ID] = roomMap
		}
	}
	if next != nil {
		st.readReceiptsByRoom.Set(next)
		st.markCacheDirty()
	}
}

func (st *chatStore) recordMemberLastRead(roomID, accountID, memberID string, ts time.Time) {
	if roomID == "" || accountID == "" || ts.IsZero() {
		return
	}
	ts = ts.UTC()
	cur := st.readReceiptsByRoom.Peek()
	existing := cur[roomID][accountID]
	if !existing.IsZero() && !ts.After(existing) {
		return
	}
	next := cloneMap(cur)
	roomMap := cloneMap(next[roomID])
	roomMap[accountID] = ts
	next[roomID] = roomMap
	st.readReceiptsByRoom.Set(next)
	st.markCacheDirty()

	// Keep cached myMemberByRoom in sync without triggering a room/identity refetch.
	if mem, ok := st.myMemberByRoom.Peek()[roomID]; ok && mem.AccountID == accountID {
		if memberID == "" || mem.ID == "" || mem.ID == memberID {
			if mem.LastReadAt == nil || ts.After(*mem.LastReadAt) {
				cp := ts
				mem.LastReadAt = &cp
				nextMem := cloneMap(st.myMemberByRoom.Peek())
				nextMem[roomID] = mem
				st.myMemberByRoom.Set(nextMem)
				st.markCacheDirty()
			}
		}
	}
}

func (st *chatStore) sendReadReceipt(roomID string) {
	if roomID == "" {
		return
	}
	if ws := st.wsClient(); ws != nil {
		_ = ws.SendReadReceipt(roomID)
	}
	// Optimistically advance own read marker to the newest message in roomID (or now).
	if myID := st.myAccountIDPeek(); myID != "" {
		markAt := st.now()
		if entries := st.messagesByRoom.Peek()[roomID]; len(entries) > 0 {
			for i := len(entries) - 1; i >= 0; i-- {
				if entries[i].state == chatStateSent && !entries[i].msg.CreatedAt.IsZero() {
					if entries[i].msg.CreatedAt.After(markAt) {
						markAt = entries[i].msg.CreatedAt
					}
					break
				}
			}
		}
		st.recordMemberLastRead(roomID, myID, "", markAt)
	}
}

func (st *chatStore) sendTypingStatus(roomID string) {
	ws := st.wsClient()
	if roomID == "" || ws == nil {
		return
	}
	now := st.now()
	if !st.lastTypingSentAt.IsZero() && now.Sub(st.lastTypingSentAt) < chatTypingSendCooldown {
		return
	}
	st.lastTypingSentAt = now
	_ = ws.SendActivity(roomID, "typing", nil)
}

func (st *chatStore) sendUploadingStatus(roomID string, progress float64, force bool) {
	ws := st.wsClient()
	if roomID == "" || ws == nil {
		return
	}
	clamped := progress
	if clamped < 0 {
		clamped = 0
	} else if clamped > 1 {
		clamped = 1
	}
	pct := int(clamped*100 + 0.5)
	now := st.now()
	isComplete := clamped >= 1
	if !force && st.hasLastUpload && pct == st.lastUploadPct {
		return
	}
	if !force && !isComplete && !st.lastUploadSentAt.IsZero() && now.Sub(st.lastUploadSentAt) < chatUploadThrottle {
		return
	}
	if !force && st.hasLastUpload && pct < st.lastUploadPct {
		return
	}
	_ = ws.SendActivity(roomID, "uploading", &clamped)
	if isComplete {
		st.lastUploadSentAt = time.Time{}
		st.lastUploadPct = 0
		st.hasLastUpload = false
		return
	}
	st.lastUploadSentAt = now
	st.lastUploadPct = pct
	st.hasLastUpload = true
}

func (st *chatStore) handleReadReceiptPacket(data json.RawMessage) {
	var payload struct {
		ChatRoomID string          `json:"chat_room_id"`
		RoomID     string          `json:"room_id"`
		AccountID  string          `json:"account_id"`
		MemberID   string          `json:"member_id"`
		LastReadAt json.RawMessage `json:"last_read_at"`
	}
	if err := json.Unmarshal(data, &payload); err != nil {
		return
	}
	roomID := strings.TrimSpace(payload.ChatRoomID)
	if roomID == "" {
		roomID = strings.TrimSpace(payload.RoomID)
	}
	accountID := strings.TrimSpace(payload.AccountID)
	if roomID == "" || accountID == "" {
		return
	}
	if accountID == st.myAccountIDPeek() {
		st.clearRoomUnread(roomID)
	}
	if ts, ok := network.ParseChatTimestamp(payload.LastReadAt); ok {
		st.recordMemberLastRead(roomID, accountID, strings.TrimSpace(payload.MemberID), ts)
	}
}

func (st *chatStore) lookupMember(roomID, memberID string) *network.ChatMember {
	if roomID == "" || memberID == "" {
		return nil
	}
	for _, r := range st.rooms.Peek() {
		if r.ID != roomID {
			continue
		}
		for i := range r.Members {
			if r.Members[i].ID == memberID {
				cp := r.Members[i]
				return &cp
			}
		}
	}
	return nil
}

func (st *chatStore) handleTypingPacket(data json.RawMessage) {
	var payload struct {
		RoomID     string              `json:"room_id"`
		ChatRoomID string              `json:"chat_room_id"`
		SenderID   string              `json:"sender_id"`
		Sender     *network.ChatMember `json:"sender"`
		Timestamp  json.RawMessage     `json:"timestamp"`
		TS         json.RawMessage     `json:"ts"`
		Type       string              `json:"type"`
		Progress   float64             `json:"progress"`
	}
	if err := json.Unmarshal(data, &payload); err != nil {
		return
	}
	roomID := strings.TrimSpace(payload.RoomID)
	if roomID == "" {
		roomID = strings.TrimSpace(payload.ChatRoomID)
	}
	if roomID == "" {
		return
	}
	sender := payload.Sender
	if sender == nil && payload.SenderID != "" {
		sender = st.lookupMember(roomID, payload.SenderID)
	}
	if sender == nil || sender.ID == "" {
		return
	}
	if myID := st.myAccountIDPeek(); myID != "" && sender.AccountID == myID {
		return
	}
	if myMem := st.myMemberInRoomPeek(roomID); myMem != nil && myMem.ID != "" && sender.ID == myMem.ID {
		return
	}
	activityType := strings.ToLower(strings.TrimSpace(payload.Type))
	if activityType == "" {
		activityType = "typing"
	}
	switch activityType {
	case "typing", "speaking", "uploading":
	default:
		return
	}
	now := st.now()
	ts := now
	if parsed, ok := network.ParseChatTimestamp(payload.Timestamp); ok {
		ts = parsed
	} else if parsed, ok := network.ParseChatTimestamp(payload.TS); ok {
		ts = parsed
	}
	diff := now.Sub(ts)
	if diff < 0 {
		diff = -diff
	}
	if diff > chatActivityTTL {
		return
	}

	curMap := st.activitiesByRoom.Peek()
	list := slices.Clone(curMap[roomID])
	found := false
	for i := range list {
		if list[i].sender.ID != sender.ID {
			continue
		}
		if ts.Before(list[i].timestamp) {
			return
		}
		list[i] = chatActivityStatus{
			roomID:       roomID,
			sender:       *sender,
			timestamp:    ts,
			activityType: activityType,
			progress:     payload.Progress,
		}
		found = true
		break
	}
	if !found {
		list = append(list, chatActivityStatus{
			roomID:       roomID,
			sender:       *sender,
			timestamp:    ts,
			activityType: activityType,
			progress:     payload.Progress,
		})
	}
	sort.Slice(list, func(i, j int) bool {
		return list[i].timestamp.After(list[j].timestamp)
	})
	nextMap := cloneMap(curMap)
	nextMap[roomID] = list
	st.activitiesByRoom.Set(nextMap)
}

func (st *chatStore) pruneExpiredActivities() {
	curMap := st.activitiesByRoom.Peek()
	if len(curMap) == 0 {
		return
	}
	now := st.now()
	changed := false
	var nextMap map[string][]chatActivityStatus
	for roomID, list := range curMap {
		var kept []chatActivityStatus
		for _, a := range list {
			if now.Sub(a.timestamp) < chatActivityTTL {
				kept = append(kept, a)
			}
		}
		if len(kept) != len(list) {
			if !changed {
				nextMap = cloneMap(curMap)
				changed = true
			}
			if len(kept) == 0 {
				delete(nextMap, roomID)
			} else {
				nextMap[roomID] = kept
			}
		}
	}
	if changed {
		st.activitiesByRoom.Set(nextMap)
	}
}

func (st *chatStore) activityAndSubscribeLoop() {
	cleanupTicker := time.NewTicker(chatTypingCleanupInterval)
	refreshTicker := time.NewTicker(chatSubscribeRefresh)
	defer cleanupTicker.Stop()
	defer refreshTicker.Stop()

	for {
		select {
		case <-st.ctx.Done():
			return
		case <-cleanupTicker.C:
			if len(st.activitiesByRoom.Peek()) == 0 {
				continue
			}
			st.c.Post(func() {
				if st.ctx.Err() == nil {
					st.pruneExpiredActivities()
				}
			})
		case <-refreshTicker.C:
			if !st.attached.Load() {
				continue
			}
			ws := st.wsClient()
			if ws == nil || ws.State() != network.WSStateConnected {
				continue
			}
			st.c.Post(func() {
				ws := st.wsClient()
				if st.ctx.Err() != nil || ws == nil {
					return
				}
				if active := st.activeRoomID.Peek(); active != "" && st.attached.Load() {
					_ = ws.SubscribeRoom(active)
				}
			})
		}
	}
}

// start loads rooms, summaries, current account (if missing), and kicks off
// gentle background sync when connected to a real network client.
func (st *chatStore) start() {
	if st.cs == nil || st.started {
		return
	}
	st.started = true
	// Ensure current account ID is known so DM titles and own-message bubbles
	// resolve immediately.
	if st.app.session.Me.Peek() == nil {
		if as, ok := st.app.session.Source.(CurrentAccountSource); ok {
			go func() {
				me, err := as.GetCurrentAccount(st.ctx)
				if err != nil || st.ctx.Err() != nil {
					return
				}
				st.c.Post(func() {
					cp := me
					st.app.session.Me.Set(&cp)
				})
			}()
		}
	}

	st.loadRooms(false)

	// Share the app-level WebSocket connection (established at startup); keep a
	// gentle fallback sync only when the socket is not connected.
	if !isStubSource(st.app.session.Source) && strings.TrimSpace(st.app.session.Token) != "" {
		st.wsEnabled = true
		st.app.realtime.start(st.c)
		st.wsState.Set(st.app.realtime.state.Peek())
		st.unsubWS = st.app.realtime.addListener(st.handleWSPacket)
		st.unsubWSState = st.app.realtime.addStateListener(func(state network.WSState, isReconnect bool) {
			if st.ctx.Err() != nil {
				return
			}
			st.wsState.Set(state)
			if state == network.WSStateConnected {
				if active := st.activeRoomID.Peek(); active != "" {
					if ws := st.wsClient(); ws != nil {
						_ = ws.SubscribeRoom(active)
					}
					st.sendReadReceipt(active)
					if isReconnect {
						st.syncLatestMessages(active)
					}
				}
				if isReconnect {
					st.fetchSummaries()
				}
			}
		})
		go st.fallbackPollLoop()
		go st.activityAndSubscribeLoop()
	}
}

func (st *chatStore) reconnectWS() {
	if !st.wsEnabled {
		return
	}
	st.app.realtime.restart(st.c)
}

func (st *chatStore) handleWSPacket(pkt network.WSPacket) {
	switch pkt.Type {
	case "messages.new", "messages.update", "messages.sync.file":
		var msg network.ChatMessage
		if err := json.Unmarshal(pkt.Data, &msg); err != nil {
			return
		}
		roomID := msg.EffectiveRoomID()
		if roomID == "" {
			return
		}

		switch msg.Type {
		case "messages.delete":
			targetID := msg.ID
			if raw, ok := msg.Meta["message_id"].(string); ok && raw != "" {
				targetID = raw
			}
			st.markMessageDeletedLocal(roomID, targetID)
			return
		case "messages.reaction.added", "messages.reaction.removed":
			if st.activeRoomID.Peek() == roomID {
				st.syncLatestMessages(roomID)
			}
			return
		case "messages.update", "messages.sync.file", "messages.sync.finalize", "messages.sync.links":
			targetID := msg.ID
			if raw, ok := msg.Meta["message_id"].(string); ok && raw != "" {
				targetID = raw
			}
			st.mergeMessageUpdateLocal(roomID, targetID, msg)
			if msg.Type == "messages.sync.finalize" {
				st.applyUnreadForArrival(roomID, msg)
			}
			return
		}

		if !shouldDisplayChatMessage(msg) {
			return
		}
		if strings.HasPrefix(msg.Type, "system.") {
			st.handleE2EEMembershipEvent(roomID, msg.Type)
		}

		active := st.isViewingRoom(roomID)
		wasNearBottom := st.msgScroll.MaxY()-st.msgScroll.Y() < 120
		st.applyLiveMessages(roomID, []network.ChatMessage{msg}, st.attached.Load())
		if active {
			if wasNearBottom && !st.windowHasNewer(roomID) {
				st.scrollToBottom(true)
			}
			st.sendReadReceipt(roomID)
		}

		// Update room and global unread counts following Solian's chat_summary rules.
		st.applyUnreadForArrival(roomID, msg)

	case "messages.read":
		st.handleReadReceiptPacket(pkt.Data)

	case "messages.typing":
		st.handleTypingPacket(pkt.Data)

	case "e2ee.to_device":
		st.handleE2EEToDevicePacket(pkt)
	}
}

func (st *chatStore) markMessageDeletedLocal(roomID, msgID string) {
	if msgID == "" {
		return
	}
	markDeleted := func(m *network.ChatMessage) {
		now := time.Now()
		m.DeletedAt = &now
		m.Content = ""
		m.Attachments = nil
	}
	st.modifyStoredMessage(roomID, msgID, markDeleted)
	curMap := st.messagesByRoom.Peek()
	entries, ok := curMap[roomID]
	if !ok {
		return
	}
	nextEntries := slices.Clone(entries)
	changed := false
	for i := range nextEntries {
		if nextEntries[i].msg.ID == msgID {
			markDeleted(&nextEntries[i].msg)
			changed = true
			break
		}
	}
	if changed {
		nextMap := cloneMap(curMap)
		nextMap[roomID] = nextEntries
		st.messagesByRoom.Set(nextMap)
		st.markCacheDirty()
	}
}

func (st *chatStore) mergeMessageUpdateLocal(roomID, targetID string, upd network.ChatMessage) {
	if targetID == "" {
		return
	}
	applyUpdate := func(m *network.ChatMessage) {
		if upd.Type != "messages.sync.links" && upd.Content != "" {
			m.Content = upd.Content
		}
		if upd.Type != "messages.sync.links" && len(upd.Attachments) > 0 {
			m.Attachments = upd.Attachments
		}
		if len(upd.Meta) > 0 {
			merged := map[string]any{}
			for k, v := range m.Meta {
				merged[k] = v
			}
			for k, v := range upd.Meta {
				if k == "message_id" {
					continue
				}
				merged[k] = v
			}
			m.Meta = merged
		}
		if upd.Type == "messages.update" {
			now := upd.UpdatedAt
			if now.IsZero() {
				now = time.Now()
			}
			m.EditedAt = &now
		}
	}
	st.modifyStoredMessage(roomID, targetID, applyUpdate)
	curMap := st.messagesByRoom.Peek()
	entries, ok := curMap[roomID]
	if !ok {
		return
	}
	nextEntries := slices.Clone(entries)
	changed := false
	for i := range nextEntries {
		if nextEntries[i].msg.ID != targetID {
			continue
		}
		applyUpdate(&nextEntries[i].msg)
		changed = true
		break
	}
	if changed {
		nextMap := cloneMap(curMap)
		nextMap[roomID] = nextEntries
		st.messagesByRoom.Set(nextMap)
		st.markCacheDirty()
	}
}

func (st *chatStore) fallbackPollLoop() {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-st.ctx.Done():
			return
		case <-ticker.C:
			if ws := st.wsClient(); ws != nil && ws.State() == network.WSStateConnected {
				continue
			}
			if st.attached.Load() {
				if roomID := st.activeRoomID.Peek(); roomID != "" {
					st.syncLatestMessages(roomID)
				}
			}
			st.fetchSummaries()
		}
	}
}

func (st *chatStore) refreshRooms() {
	if st.cs == nil {
		return
	}
	if len(st.rooms.Peek()) == 0 {
		st.loadingRooms.Set(true)
	} else {
		st.syncing.Set(true)
	}
	st.errMsg.Set("")
	st.loadRooms(true)
}

// refreshRoomsQuiet revalidates a cached room list without surfacing an error
// toast on failure, keeping the cached list usable offline.
func (st *chatStore) refreshRoomsQuiet() {
	if st.cs == nil {
		return
	}
	if len(st.rooms.Peek()) == 0 && st.roomsFetchedAt.IsZero() {
		st.loadingRooms.Set(true)
	} else {
		st.syncing.Set(true)
	}
	st.errMsg.Set("")
	st.loadRooms(false)
}

// loadRooms fetches the room list without touching signals up front, so the
// initial call from a view body stays read-only. It never selects a room:
// the conversation stays empty until the reader picks one. When cached rooms
// exist, a failed refresh keeps them and stays silent unless announce is set.
func (st *chatStore) loadRooms(announce bool) {
	go func() {
		var (
			rooms  []network.ChatRoom
			groups []network.ChatGroup
			err    error
		)
		if st.rich != nil {
			var list network.ChatRoomList
			list, err = st.rich.ListChatRoomsWithGroups(st.ctx)
			rooms = list.Rooms
			groups = list.Groups
		} else {
			rooms, err = st.cs.ListChatRooms(st.ctx)
		}
		if st.ctx.Err() != nil {
			return
		}
		st.c.Post(func() {
			st.loadingRooms.Set(false)
			st.syncing.Set(false)
			if err != nil {
				if len(st.rooms.Peek()) == 0 && st.roomsFetchedAt.IsZero() {
					st.errMsg.Set(err.Error())
				} else if announce {
					showSnackbar(st.c, err.Error())
				}
				return
			}
			st.errMsg.Set("")
			st.roomsFetchedAt = st.now()
			st.rooms.Set(rooms)
			st.seedReadReceiptsFromRooms(rooms)
			st.groups.Set(groups)
			st.markCacheDirty()
		})
	}()

	st.fetchSummaries()
	st.fetchOnlineFriends()
}

func (st *chatStore) fetchOnlineFriends() {
	if st.app == nil || st.app.session.Source == nil {
		return
	}
	if fs, ok := st.app.session.Source.(chatFriendsOverviewSource); ok {
		go func() {
			items, err := fs.ListFriendsOverview(st.ctx, false)
			if err != nil || st.ctx.Err() != nil {
				return
			}
			online := make(map[string]network.FriendOverviewItem, len(items))
			for _, f := range items {
				if f.Account.ID != "" && f.ShowsOnlinePresence() {
					online[f.Account.ID] = f
				}
			}
			st.c.Post(func() {
				st.onlineFriends.Set(online)
			})
		}()
		return
	}
	if fs, ok := st.app.session.Source.(FriendsSource); ok {
		go func() {
			items, err := fs.ListFriends(st.ctx)
			if err != nil || st.ctx.Err() != nil {
				return
			}
			online := make(map[string]network.FriendOverviewItem, len(items))
			for _, f := range items {
				if !f.Online || f.Publisher == nil || f.Publisher.ID == "" {
					continue
				}
				id := f.Publisher.ID
				online[id] = network.FriendOverviewItem{
					Account: network.Account{
						ID:   id,
						Name: f.Publisher.Name,
						Nick: f.Publisher.Nick,
					},
					Status: network.AccountStatus{IsOnline: true},
				}
			}
			st.c.Post(func() {
				st.onlineFriends.Set(online)
			})
		}()
	}
}

func (st *chatStore) fetchSummaries() {
	if st.rich == nil {
		return
	}
	go func() {
		sums, err := st.rich.GetChatSummary(st.ctx)
		if err != nil || st.ctx.Err() != nil {
			return
		}
		st.c.Post(func() {
			active := st.activeRoomID.Peek()
			if active != "" && st.isViewingRoom(active) {
				if cur, ok := sums[active]; ok && (cur.HasUnread || cur.UnreadCount > 0) {
					cur.UnreadCount = 0
					cur.HasUnread = false
					sums[active] = cur
				}
			}
			st.summariesFetchedAt = st.now()
			st.summaries.Set(sums)
			st.syncAppChatUnread(sums)
			st.markCacheDirty()
		})
	}()
}

func (st *chatStore) selectRoom(roomID string) {
	st.clearMessageFlash()
	if st.searchOpen.Peek() && (roomID == "" || roomID != st.searchRoomID) {
		st.closeRoomSearch()
	}
	prev := st.activeRoomID.Peek()
	ws := st.wsClient()
	if ws != nil && prev != "" && prev != roomID {
		_ = ws.UnsubscribeRoom(prev)
	}
	if roomID == "" {
		st.activeRoomID.Set("")
		st.replyingTo.Set(nil)
		st.editingMsg.Set(nil)
		st.infoOpen.Set(false)
		st.pendingJump.Set("")
		st.messageEls = map[string]ui.Element{}
		st.unloadAllWindows()
		return
	}
	st.activeRoomID.Set(roomID)
	st.lastTypingSentAt = time.Time{}
	if ws != nil && prev != roomID {
		_ = ws.SubscribeRoom(roomID)
	}
	st.sendReadReceipt(roomID)
	if prev != roomID {
		st.replyingTo.Set(nil)
		st.editingMsg.Set(nil)
		st.infoOpen.Set(false)
		st.pendingJump.Set("")
		st.messageEls = map[string]ui.Element{}
		st.composerExpanded.Set(false)
		st.clearAttachments()
		// Only the open room keeps its message window in memory; the rest
		// stays in SQLite and pages back in when selected again.
		if prev != "" {
			st.unloadRoomWindow(prev)
		}
		// Returning to a previously visited room should not replay past enter animations.
		delete(st.animateMsgStagger, roomID)
		delete(st.sendMorphTags, roomID)
		st.stickToBottomUntil = time.Time{}
	}
	st.clearRoomUnread(roomID)

	st.roomGen++
	gen := st.roomGen

	// Restore the room's sliding window from SQLite before deciding whether a
	// network fetch is needed.
	st.ensureRoomWindow(roomID)

	cached := st.messagesByRoom.Peek()[roomID]
	fresh := st.roomMessagesFresh(roomID)
	if len(cached) == 0 {
		st.loadingMessages.Set(true)
		st.syncing.Set(false)
	} else if !fresh {
		st.loadingMessages.Set(false)
		st.syncing.Set(true)
	} else {
		st.loadingMessages.Set(false)
		st.syncing.Set(false)
	}

	if prev != roomID {
		st.scrollToBottom(false)
	}

	if !fresh {
		go func() {
			var (
				msgs  []network.ChatMessage
				total int
				err   error
			)
			if st.rich != nil {
				var page network.ChatMessagePage
				page, err = st.rich.ListChatMessagesPage(st.ctx, roomID, 0, chatMessagePageSize)
				msgs = page.Messages
				total = page.Total
			} else {
				msgs, err = st.cs.ListChatMessages(st.ctx, roomID, 0, chatMessagePageSize)
			}
			if st.ctx.Err() != nil {
				return
			}
			st.c.Post(func() {
				if st.roomGen != gen {
					return
				}
				st.loadingMessages.Set(false)
				st.syncing.Set(false)
				if err != nil {
					// Keep cached messages silently when offline; only an
					// empty room announces the failed first load.
					if len(st.messagesByRoom.Peek()[roomID]) == 0 {
						showSnackbar(st.c, err.Error())
					}
					return
				}
				st.messagesFetchedAt[roomID] = st.now()
				st.applyLatestMessages(roomID, msgs, total, false)
				st.scrollToBottom(false)
				if target := st.pendingJump.Peek(); target != "" {
					found := false
					for _, e := range st.messagesByRoom.Peek()[roomID] {
						if e.msg.ID == target {
							found = true
							break
						}
					}
					if !found {
						st.pendingJump.Set("")
						st.jumpToMessage(roomID, target)
					}
				}
			})
		}()
	}

	if st.rich != nil {
		go func() {
			online, err := st.rich.GetChatOnlineStatus(st.ctx, roomID)
			if err != nil || st.ctx.Err() != nil {
				return
			}
			st.c.Post(func() {
				next := cloneMap(st.onlineByRoom.Peek())
				next[roomID] = online
				st.onlineByRoom.Set(next)
			})
		}()
		if _, known := st.myMemberByRoom.Peek()[roomID]; !known {
			go func() {
				mem, err := st.rich.GetChatRoomIdentity(st.ctx, roomID)
				if err != nil || st.ctx.Err() != nil {
					return
				}
				st.c.Post(func() {
					next := cloneMap(st.myMemberByRoom.Peek())
					next[roomID] = mem
					st.myMemberByRoom.Set(next)
					st.markCacheDirty()
				})
			}()
		}
	}
}

func (st *chatStore) syncLatestMessages(roomID string) {
	if st.cs == nil || roomID == "" {
		return
	}
	go func() {
		var (
			msgs  []network.ChatMessage
			total int
			err   error
		)
		if st.rich != nil {
			var page network.ChatMessagePage
			page, err = st.rich.ListChatMessagesPage(st.ctx, roomID, 0, chatMessagePageSize)
			msgs = page.Messages
			total = page.Total
		} else {
			msgs, err = st.cs.ListChatMessages(st.ctx, roomID, 0, chatMessagePageSize)
		}
		if err != nil || st.ctx.Err() != nil {
			return
		}
		st.c.Post(func() {
			if st.activeRoomID.Peek() != roomID {
				return
			}
			wasNearBottom := st.msgScroll.MaxY()-st.msgScroll.Y() < 120
			prevNewest := newestChatMessageID(st.messagesByRoom.Peek()[roomID])
			st.messagesFetchedAt[roomID] = st.now()
			st.applyLatestMessages(roomID, msgs, total, st.attached.Load())
			if wasNearBottom && !st.windowHasNewer(roomID) &&
				newestChatMessageID(st.messagesByRoom.Peek()[roomID]) != prevNewest {
				st.scrollToBottom(true)
			}
		})
	}()
}

func newestChatMessageID(entries []chatEntry) string {
	for i := len(entries) - 1; i >= 0; i-- {
		if e := entries[i]; e.state == chatStateSent && e.msg.ID != "" {
			return e.msg.ID
		}
	}
	return ""
}

// captureOlderAnchor returns a laid-out message row near the viewport, with
// where it showed, so a window shift keeps it in place on screen.
func (st *chatStore) captureOlderAnchor(roomID string) (string, float32, bool) {
	var fallbackID string
	var fallbackY float32
	height := float32(0)
	if st.c != nil {
		height = st.c.Size().Peek().Height
	}
	for _, e := range st.messagesByRoom.Peek()[roomID] {
		if e.msg.ID == "" || e.state != chatStateSent {
			continue
		}
		el, ok := st.messageEls[e.msg.ID]
		if !ok || !el.Valid() {
			continue
		}
		y := el.Bounds().Y
		if fallbackID == "" {
			fallbackID, fallbackY = e.msg.ID, y
		}
		if y >= 0 && (height <= 0 || y <= height) {
			return e.msg.ID, y, true
		}
	}
	if fallbackID != "" {
		return fallbackID, fallbackY, true
	}
	return "", 0, false
}

// holdScrollAnchor remembers the visible anchor row before a window mutation
// so the next frame keeps it at the same screen position.
func (st *chatStore) holdScrollAnchor(roomID string) {
	if id, y, ok := st.captureOlderAnchor(roomID); ok {
		st.olderAnchorID, st.olderAnchorY, st.olderAnchorPending = id, y, true
	}
}

// loadOlderMessages pages the history above the room's window in: from SQLite
// when it is stored there, otherwise from the server.
func (st *chatStore) loadOlderMessages(roomID string) {
	if st == nil || roomID == "" || st.loadingOlder.Peek() {
		return
	}
	if st.db != nil && st.window[roomID].older {
		// AutoLoad fires inside AfterFrame; run the window shift in the next
		// frame's post queue so layout and the scroll anchor follow the new rows.
		if st.c == nil {
			if !st.loadStoredOlder(roomID) {
				st.loadOlderFromServer(roomID)
			}
			return
		}
		st.c.Post(func() {
			if st.closed.Load() || st.activeRoomID.Peek() != roomID {
				return
			}
			if !st.loadStoredOlder(roomID) {
				st.loadOlderFromServer(roomID)
			}
		})
		return
	}
	st.loadOlderFromServer(roomID)
}

func (st *chatStore) loadOlderFromServer(roomID string) {
	if st.cs == nil || !st.hasMoreOlder.Peek()[roomID] || st.loadingOlder.Peek() {
		return
	}
	offset := st.serverMessageCount(roomID)
	st.loadingOlder.Set(true)
	go func() {
		var (
			msgs  []network.ChatMessage
			total int
			err   error
		)
		if st.rich != nil {
			var page network.ChatMessagePage
			page, err = st.rich.ListChatMessagesPage(st.ctx, roomID, offset, chatMessagePageSize)
			msgs = page.Messages
			total = page.Total
		} else {
			msgs, err = st.cs.ListChatMessages(st.ctx, roomID, offset, chatMessagePageSize)
		}
		if st.ctx.Err() != nil {
			return
		}
		st.c.Post(func() {
			st.loadingOlder.Set(false)
			if err != nil {
				showSnackbar(st.c, err.Error())
				return
			}
			st.applyOlderPage(roomID, msgs, total)
			if len(msgs) < chatMessagePageSize {
				hm := cloneMap(st.hasMoreOlder.Peek())
				hm[roomID] = false
				st.hasMoreOlder.Set(hm)
			}
		})
	}()
}

// loadNewerMessages pages the messages right below the room's window back in
// from SQLite as the reader scrolls down.
func (st *chatStore) loadNewerMessages(roomID string) {
	if st == nil || st.db == nil || roomID == "" || !st.window[roomID].newer {
		return
	}
	if st.c == nil {
		st.loadStoredNewer(roomID)
		return
	}
	st.c.Post(func() {
		if st.closed.Load() || st.activeRoomID.Peek() != roomID {
			return
		}
		st.loadStoredNewer(roomID)
	})
}

func (st *chatStore) loadStoredNewer(roomID string) {
	if !st.window[roomID].newer {
		return
	}
	entries := st.messagesByRoom.Peek()[roomID]
	newest, ok := newestServerMessage(entries)
	if !ok {
		return
	}
	newer, err := st.db.Newer(roomID, newest, chatWindowPage)
	if err != nil {
		return
	}
	if len(newer) == 0 {
		st.refreshWindowState(roomID, entries)
		st.bumpWindowRev(roomID)
		return
	}
	st.holdScrollAnchor(roomID)
	merged := mergeChatEntries(entries, newer)
	merged, _ = trimChatWindow(merged, true)
	st.setRoomWindow(roomID, merged, false)
}

// loadStoredOlder slides the window up by one stored page. It reports whether
// the window changed.
func (st *chatStore) loadStoredOlder(roomID string) bool {
	if st.db == nil {
		return false
	}
	entries := st.messagesByRoom.Peek()[roomID]
	oldest, ok := oldestServerMessage(entries)
	if !ok {
		return false
	}
	older, err := st.db.Older(roomID, oldest, chatWindowPage)
	if err != nil {
		return false
	}
	if len(older) == 0 || !containsNewChatMessages(entries, older) {
		st.refreshWindowState(roomID, entries)
		st.bumpWindowRev(roomID)
		return false
	}
	st.holdScrollAnchor(roomID)
	merged := mergeChatEntries(entries, older)
	merged, _ = trimChatWindow(merged, false)
	st.setRoomWindow(roomID, merged, false)
	return true
}

// applyLatestMessages stores a newest-page fetch and folds it into the room's
// window. When the reader is scrolled into an older stored window the page
// stays on disk and only the summary follows it.
func (st *chatStore) applyLatestMessages(roomID string, incoming []network.ChatMessage, total int, animateNew bool) {
	incoming = st.decryptChatMessages(roomID, incoming)
	st.persistMessages(roomID, incoming)
	if st.db != nil {
		if _, loaded := st.window[roomID]; !loaded || st.window[roomID].newer {
			st.updateRoomHasOlder(roomID, total, len(incoming), true)
			st.noteRoomLatestFromIncoming(roomID, incoming)
			st.markCacheDirty()
			return
		}
		st.holdScrollAnchor(roomID)
	}
	entries := st.messagesByRoom.Peek()[roomID]
	merged := mergeChatEntries(entries, incoming)
	if st.db != nil {
		merged, _ = trimChatWindow(merged, true)
	}
	st.setRoomWindow(roomID, merged, animateNew)
	st.updateRoomHasOlder(roomID, total, len(incoming), true)
	st.noteRoomLatestFromEntries(roomID, merged)
	st.markCacheDirty()
}

// applyLiveMessages folds a single arriving or confirmed message into the
// room. Unloaded rooms and older stored windows keep it on disk only.
func (st *chatStore) applyLiveMessages(roomID string, incoming []network.ChatMessage, animateNew bool) {
	incoming = st.decryptChatMessages(roomID, incoming)
	st.persistMessages(roomID, incoming)
	if st.db != nil {
		if _, loaded := st.window[roomID]; !loaded || st.window[roomID].newer {
			st.reconcilePendingSends(roomID, incoming)
			st.noteRoomLatestFromIncoming(roomID, incoming)
			st.markCacheDirty()
			return
		}
		st.holdScrollAnchor(roomID)
	}
	entries := st.messagesByRoom.Peek()[roomID]
	merged := mergeChatEntries(entries, incoming)
	if st.db != nil {
		merged, _ = trimChatWindow(merged, true)
	}
	st.setRoomWindow(roomID, merged, animateNew)
	st.noteRoomLatestFromEntries(roomID, merged)
	st.markCacheDirty()
}

// applyOlderPage stores a fetched older page and folds it into the window,
// sliding the newest tail back out to SQLite when the window grows past its
// cap.
func (st *chatStore) applyOlderPage(roomID string, older []network.ChatMessage, total int) {
	older = st.decryptChatMessages(roomID, older)
	st.persistMessages(roomID, older)
	entries := st.messagesByRoom.Peek()[roomID]
	if st.db != nil {
		if _, loaded := st.window[roomID]; !loaded {
			st.updateRoomHasOlder(roomID, total, len(older), false)
			return
		}
	}
	if !containsNewChatMessages(entries, older) {
		st.updateRoomHasOlder(roomID, total, len(older), false)
		return
	}
	st.holdScrollAnchor(roomID)
	merged := mergeChatEntries(entries, older)
	if st.db != nil {
		merged, _ = trimChatWindow(merged, false)
	}
	st.setRoomWindow(roomID, merged, false)
	st.updateRoomHasOlder(roomID, total, len(older), false)
}

// applyMessageUpdate folds an edit/update response into the window when the
// message is in it, and into the stored copy otherwise without injecting an
// out-of-window row.
func (st *chatStore) applyMessageUpdate(roomID string, updated network.ChatMessage) {
	if updated.ID == "" {
		return
	}
	entries := st.messagesByRoom.Peek()[roomID]
	found := false
	for _, e := range entries {
		if e.msg.ID == updated.ID {
			found = true
			break
		}
	}
	if !found {
		st.modifyStoredMessage(roomID, updated.ID, func(m *network.ChatMessage) {
			if updated.Sender == nil {
				updated.Sender = m.Sender
			}
			*m = updated
		})
		return
	}
	st.persistMessages(roomID, []network.ChatMessage{updated})
	merged := mergeChatEntries(entries, []network.ChatMessage{updated})
	st.setRoomWindow(roomID, merged, false)
	st.noteRoomLatestFromEntries(roomID, merged)
	st.markCacheDirty()
}

// setRoomWindow publishes entries as the room's in-memory window, records
// enter-animation eligibility, bumps the window revision and refreshes which
// sides still have stored messages.
func (st *chatStore) setRoomWindow(roomID string, entries []chatEntry, animateNew bool) {
	st.recordAnimationEligibility(roomID, entries, animateNew)
	curMap := cloneMap(st.messagesByRoom.Peek())
	curMap[roomID] = entries
	st.roomLoaded[roomID] = true
	st.messagesByRoom.Set(curMap)
	st.refreshWindowState(roomID, entries)
	st.bumpWindowRev(roomID)
}

func (st *chatStore) bumpWindowRev(roomID string) {
	next := cloneMap(st.windowRev.Peek())
	next[roomID]++
	st.windowRev.Set(next)
}

// refreshWindowState recomputes which sides of the window have more stored
// messages.
func (st *chatStore) refreshWindowState(roomID string, entries []chatEntry) {
	if st.db == nil {
		return
	}
	var state chatWindowState
	if oldest, ok := oldestServerMessage(entries); ok {
		if older, err := st.db.HasOlder(roomID, oldest); err == nil {
			state.older = older
		}
	}
	if newest, ok := newestServerMessage(entries); ok {
		if newer, err := st.db.HasNewer(roomID, newest); err == nil {
			state.newer = newer
		}
	}
	st.window[roomID] = state
}

func oldestServerMessage(entries []chatEntry) (network.ChatMessage, bool) {
	for _, e := range entries {
		if e.state == chatStateSent && e.msg.ID != "" {
			return e.msg, true
		}
	}
	return network.ChatMessage{}, false
}

func newestServerMessage(entries []chatEntry) (network.ChatMessage, bool) {
	for i := len(entries) - 1; i >= 0; i-- {
		if e := entries[i]; e.state == chatStateSent && e.msg.ID != "" {
			return e.msg, true
		}
	}
	return network.ChatMessage{}, false
}

// trimChatWindow caps entries to chatWindowSize server messages, dropping
// from the head or the tail. Local unsent entries are never dropped.
func trimChatWindow(entries []chatEntry, fromHead bool) ([]chatEntry, int) {
	sent := 0
	for _, e := range entries {
		if e.state == chatStateSent && e.msg.ID != "" {
			sent++
		}
	}
	drop := sent - chatWindowSize
	if drop <= 0 {
		return entries, 0
	}
	kept := make([]chatEntry, 0, len(entries)-drop)
	dropped := 0
	if fromHead {
		for _, e := range entries {
			if drop > 0 && e.state == chatStateSent && e.msg.ID != "" {
				drop--
				dropped++
				continue
			}
			kept = append(kept, e)
		}
		return kept, dropped
	}
	for i := len(entries) - 1; i >= 0; i-- {
		e := entries[i]
		if drop > 0 && e.state == chatStateSent && e.msg.ID != "" {
			drop--
			dropped++
			continue
		}
		kept = append(kept, e)
	}
	slices.Reverse(kept)
	return kept, dropped
}

// containsNewChatMessages reports whether incoming carries a displayable
// server message not already in entries.
func containsNewChatMessages(entries []chatEntry, incoming []network.ChatMessage) bool {
	seen := make(map[string]struct{}, len(entries))
	for _, e := range entries {
		if e.msg.ID != "" {
			seen[e.msg.ID] = struct{}{}
		}
	}
	for _, m := range incoming {
		if m.ID == "" || !shouldDisplayChatMessage(m) {
			continue
		}
		if _, ok := seen[m.ID]; !ok {
			return true
		}
	}
	return false
}

// persistMessages upserts displayable server messages into the SQLite store.
func (st *chatStore) persistMessages(roomID string, incoming []network.ChatMessage) {
	if st.db == nil || roomID == "" || len(incoming) == 0 {
		return
	}
	msgs := make([]network.ChatMessage, 0, len(incoming))
	for _, m := range incoming {
		if m.ID == "" || !shouldDisplayChatMessage(m) {
			continue
		}
		msgs = append(msgs, m)
	}
	if len(msgs) == 0 {
		return
	}
	_ = st.db.Upsert(roomID, msgs)
}

// modifyStoredMessage rewrites a stored message in place when it exists.
func (st *chatStore) modifyStoredMessage(roomID, msgID string, fn func(*network.ChatMessage)) {
	if st.db == nil || msgID == "" {
		return
	}
	_, _ = st.db.Modify(roomID, msgID, fn)
}

// serverMessageCount returns how many server messages of the room are known
// locally, which is the offset of the next older page on the server.
func (st *chatStore) serverMessageCount(roomID string) int {
	if st.db != nil {
		if n, err := st.db.Count(roomID); err == nil {
			return n
		}
	}
	n := 0
	for _, e := range st.messagesByRoom.Peek()[roomID] {
		if e.state == chatStateSent && e.msg.ID != "" {
			n++
		}
	}
	return n
}

// updateRoomHasOlder recomputes the server-paging flag from the known server
// message count and the server total.
func (st *chatStore) updateRoomHasOlder(roomID string, total, pageLen int, reset bool) {
	if total <= 0 && !reset {
		return
	}
	hm := cloneMap(st.hasMoreOlder.Peek())
	if total > 0 {
		hm[roomID] = st.serverMessageCount(roomID) < total
	} else {
		hm[roomID] = pageLen >= chatMessagePageSize
	}
	st.hasMoreOlder.Set(hm)
}

// noteRoomLatestFromIncoming refreshes the room summary from the newest
// displayable message of a fetched page.
func (st *chatStore) noteRoomLatestFromIncoming(roomID string, incoming []network.ChatMessage) {
	var latest network.ChatMessage
	found := false
	for _, m := range incoming {
		if m.ID == "" || !shouldDisplayChatMessage(m) {
			continue
		}
		if !found || !m.CreatedAt.Before(latest.CreatedAt) {
			latest, found = m, true
		}
	}
	if found {
		st.noteRoomLatestMessage(roomID, latest)
	}
}

func (st *chatStore) noteRoomLatestFromEntries(roomID string, entries []chatEntry) {
	if len(entries) > 0 {
		st.noteRoomLatestMessage(roomID, entries[len(entries)-1].msg)
	}
}

func (st *chatStore) noteRoomLatestMessage(roomID string, last network.ChatMessage) {
	if roomID == "" {
		return
	}
	sums := cloneMap(st.summaries.Peek())
	sm := sums[roomID]
	if sm.LastMessage == nil || !last.CreatedAt.Before(sm.LastMessage.CreatedAt) {
		cp := last
		sm.LastMessage = &cp
		sums[roomID] = sm
		st.summaries.Set(sums)
	}
}

// ensureRoomWindow marks a room's window loaded and, when no server messages
// are in memory yet, fills it from SQLite. It reports whether server messages
// are in memory afterwards.
func (st *chatStore) ensureRoomWindow(roomID string) bool {
	if st == nil || st.db == nil || roomID == "" {
		return false
	}
	if _, loaded := st.window[roomID]; loaded {
		_, hasSent := newestServerMessage(st.messagesByRoom.Peek()[roomID])
		return hasSent
	}
	loaded := st.loadWindowFromStore(roomID)
	if _, ok := st.window[roomID]; !ok {
		st.window[roomID] = chatWindowState{}
	}
	return loaded
}

// loadWindowFromStore fills a room's in-memory window with its newest stored
// messages, keeping any local unsent entries. It runs on the UI thread.
func (st *chatStore) loadWindowFromStore(roomID string) bool {
	if st == nil || st.db == nil || roomID == "" {
		return false
	}
	msgs, err := st.db.Latest(roomID, chatWindowSize)
	if err != nil || len(msgs) == 0 {
		return false
	}
	local := localChatEntries(st.messagesByRoom.Peek()[roomID])
	merged := mergeChatEntries(local, msgs)
	st.setRoomWindow(roomID, merged, false)
	return true
}

// loadWindowAroundMessage replaces the room's window with stored messages
// around msg so a jump lands with context on both sides.
func (st *chatStore) loadWindowAroundMessage(roomID string, msg network.ChatMessage) {
	if st == nil || st.db == nil || msg.ID == "" {
		return
	}
	older, _ := st.db.Older(roomID, msg, chatWindowSize/2)
	newer, _ := st.db.Newer(roomID, msg, chatWindowSize-len(older)-1)
	msgs := make([]network.ChatMessage, 0, len(older)+1+len(newer))
	msgs = append(msgs, older...)
	msgs = append(msgs, msg)
	msgs = append(msgs, newer...)
	local := localChatEntries(st.messagesByRoom.Peek()[roomID])
	merged := mergeChatEntries(local, msgs)
	st.setRoomWindow(roomID, merged, false)
}

// localChatEntries keeps a room's unsent optimistic rows: they live only in
// memory and are not part of the stored window.
func localChatEntries(entries []chatEntry) []chatEntry {
	var out []chatEntry
	for _, e := range entries {
		if e.msg.ID == "" || e.state != chatStateSent {
			out = append(out, e)
		}
	}
	return out
}

// reconcilePendingSends drops optimistic rows whose confirmation arrived while
// the room's window was unloaded.
func (st *chatStore) reconcilePendingSends(roomID string, incoming []network.ChatMessage) {
	cur := st.messagesByRoom.Peek()
	entries := cur[roomID]
	if len(entries) == 0 {
		return
	}
	next := slices.DeleteFunc(slices.Clone(entries), func(e chatEntry) bool {
		if e.state == chatStateSent && e.msg.ID != "" {
			return false
		}
		for _, m := range incoming {
			if (m.ClientMessageID != "" && m.ClientMessageID == e.msg.ClientMessageID) ||
				(m.Nonce != "" && m.Nonce == e.msg.Nonce) ||
				(m.ID != "" && m.ID == e.msg.ID) {
				return true
			}
		}
		return false
	})
	if len(next) == len(entries) {
		return
	}
	nm := cloneMap(cur)
	if len(next) == 0 {
		delete(nm, roomID)
	} else {
		nm[roomID] = next
	}
	st.messagesByRoom.Set(nm)
}

// unloadRoomWindow drops a room's stored messages from memory. They are
// already persisted to SQLite and page back in when the room is selected again.
func (st *chatStore) unloadRoomWindow(roomID string) {
	if st == nil || st.db == nil || roomID == "" {
		return
	}
	cur := st.messagesByRoom.Peek()
	entries, ok := cur[roomID]
	delete(st.window, roomID)
	delete(st.roomLoaded, roomID)
	delete(st.seenMsgKeys, roomID)
	delete(st.animateMsgStagger, roomID)
	delete(st.sendMorphTags, roomID)
	if !ok {
		return
	}
	next := cloneMap(cur)
	if keep := localChatEntries(entries); len(keep) > 0 {
		next[roomID] = keep
	} else {
		delete(next, roomID)
	}
	st.messagesByRoom.Set(next)
	st.bumpWindowRev(roomID)
}

// unloadAllWindows drops every room's stored messages from memory; used when
// the chat page closes or the room selection clears. Unsent optimistic rows
// stay so in-flight sends keep their state.
func (st *chatStore) unloadAllWindows() {
	if st == nil || st.db == nil {
		return
	}
	cur := st.messagesByRoom.Peek()
	next := make(map[string][]chatEntry)
	for roomID, entries := range cur {
		if keep := localChatEntries(entries); len(keep) > 0 {
			next[roomID] = keep
		}
	}
	st.window = map[string]chatWindowState{}
	st.roomLoaded = map[string]bool{}
	st.seenMsgKeys = map[string]map[string]struct{}{}
	st.animateMsgStagger = map[string]map[string]int{}
	st.sendMorphTags = map[string]map[string]chatSendMorphTag{}
	if len(cur) > 0 {
		st.messagesByRoom.Set(next)
	}
	st.windowRev.Set(map[string]int{})
}

// windowHasNewer reports whether newer stored messages sit below the window.
func (st *chatStore) windowHasNewer(roomID string) bool {
	return st != nil && st.db != nil && st.window[roomID].newer
}

func (st *chatStore) clearRoomUnread(roomID string) {
	sums := st.summaries.Peek()
	if cur, ok := sums[roomID]; ok && (cur.UnreadCount > 0 || cur.HasUnread) {
		decrement := cur.UnreadCount
		next := cloneMap(sums)
		cur.UnreadCount = 0
		cur.HasUnread = false
		next[roomID] = cur
		st.summaries.Set(next)
		st.markCacheDirty()
		if decrement > 0 && st.app != nil && st.app.realtime.chatUnread != nil {
			st.app.realtime.chatUnread.Set(max(st.app.realtime.chatUnread.Peek()-decrement, 0))
		}
	}
}

func (st *chatStore) markAllRead() {
	if st.rich == nil || st.markingAllRead.Peek() {
		return
	}
	st.markingAllRead.Set(true)
	go func() {
		err := st.rich.MarkAllChatsRead(st.ctx)
		if st.ctx.Err() != nil {
			return
		}
		st.c.Post(func() {
			st.markingAllRead.Set(false)
			if err != nil {
				showSnackbar(st.c, err.Error())
				return
			}
			sums := cloneMap(st.summaries.Peek())
			for k, v := range sums {
				v.UnreadCount = 0
				v.HasUnread = false
				sums[k] = v
			}
			st.summaries.Set(sums)
			st.markCacheDirty()
			if st.app != nil && st.app.realtime.chatUnread != nil {
				st.app.realtime.chatUnread.Set(0)
			}
		})
	}()
}

func (st *chatStore) startReply(m network.ChatMessage) {
	cp := m
	st.editingMsg.Set(nil)
	st.replyingTo.Set(&cp)
}

func (st *chatStore) startEdit(m network.ChatMessage) {
	cp := m
	st.replyingTo.Set(nil)
	st.editingMsg.Set(&cp)
	st.draft.Set(m.Content)
}

func (st *chatStore) setComposerEmbed(embed map[string]any) {
	setEmbedInSignal(st.embeds, embed)
}

func (st *chatStore) removeComposerEmbed(typ string) {
	removeEmbedInSignal(st.embeds, typ)
}

func (st *chatStore) cancelComposerAction() {
	wasEditing := st.editingMsg.Peek() != nil
	st.replyingTo.Set(nil)
	st.editingMsg.Set(nil)
	if wasEditing {
		st.draft.Set("")
	}
}

func (st *chatStore) submitComposer() {
	roomID := st.activeRoomID.Peek()
	text := strings.TrimSpace(st.draft.Peek())
	atts := st.attachments.Peek()
	embeds := slices.Clone(st.embeds.Peek())
	if roomID == "" || (text == "" && len(atts) == 0 && len(embeds) == 0) || st.cs == nil {
		return
	}

	if editing := st.editingMsg.Peek(); editing != nil {
		if text == "" {
			return
		}
		msgID := editing.ID
		st.editingMsg.Set(nil)
		st.draft.Set("")
		if st.rich == nil {
			return
		}
		go func() {
			updated, err := st.rich.UpdateChatMessage(st.ctx, roomID, msgID, text)
			if st.ctx.Err() != nil {
				return
			}
			st.c.Post(func() {
				if err != nil {
					showSnackbar(st.c, err.Error())
					return
				}
				if updated.ID == "" {
					updated = *editing
					updated.Content = text
					now := time.Now()
					updated.EditedAt = &now
				}
				st.applyMessageUpdate(roomID, updated)
			})
		}()
		return
	}

	reply := st.replyingTo.Peek()
	var replyID *string
	if reply != nil && reply.ID != "" {
		id := reply.ID
		replyID = &id
	}
	st.replyingTo.Set(nil)
	st.composerExpanded.Set(false)
	st.draft.Set("")
	st.attachments.Set(nil)
	st.embeds.Set(nil)
	st.lastTypingSentAt = time.Time{}

	nonce := nextChatNonce()
	now := st.c.Now()
	if now.IsZero() {
		now = time.Now()
	}
	var optMeta map[string]any
	if len(embeds) > 0 {
		optMeta = map[string]any{"embeds": embeds}
	}
	optimistic := network.ChatMessage{
		ChatRoomID:       roomID,
		RoomID:           roomID,
		Type:             "text",
		Content:          text,
		ClientMessageID:  nonce,
		Nonce:            nonce,
		RepliedMessageID: replyID,
		RepliedMessage:   reply,
		Meta:             optMeta,
		CreatedAt:        now,
	}
	if mem, ok := st.myMemberByRoom.Peek()[roomID]; ok {
		cp := mem
		optimistic.SenderID = mem.ID
		optimistic.Sender = &cp
	} else if me := st.app.session.Me.Peek(); me != nil {
		optimistic.Sender = &network.ChatMember{
			AccountID: me.ID,
			Account: &network.Account{
				ID:   me.ID,
				Name: me.Name,
				Nick: me.Nick,
			},
		}
	}

	if st.db != nil && st.window[roomID].newer {
		// Sending returns to the newest end of the history: slide the window
		// back to the latest stored messages before appending the draft.
		if msgs, err := st.db.Latest(roomID, chatWindowSize); err == nil && len(msgs) > 0 {
			merged := mergeChatEntries(localChatEntries(st.messagesByRoom.Peek()[roomID]), msgs)
			st.setRoomWindow(roomID, merged, false)
		}
	}
	curMap := cloneMap(st.messagesByRoom.Peek())
	entry := chatEntry{
		msg:              optimistic,
		state:            chatStateSending,
		localAttachments: atts,
		localEmbeds:      embeds,
		uploading:        len(atts) > 0,
	}
	curMap[roomID] = append(slices.Clone(curMap[roomID]), entry)
	st.roomLoaded[roomID] = true
	st.recordAnimationEligibility(roomID, curMap[roomID], true)
	seq := st.sendMorphSeq.Peek()
	st.sendMorphSeq.Set(seq + 1)
	if st.sendMorphTags[roomID] == nil {
		st.sendMorphTags[roomID] = map[string]chatSendMorphTag{}
	}
	st.sendMorphTags[roomID][entry.stableKey()] = chatSendMorphTag{roomID: roomID, seq: seq}
	st.messagesByRoom.Set(curMap)
	st.scrollToBottom(true)

	st.dispatchSend(roomID, nonce, text, replyID, atts, embeds)
}

func (st *chatStore) retrySend(roomID, nonce string) {
	entries := st.messagesByRoom.Peek()[roomID]
	var text string
	var replyID *string
	var atts []*composerAttachment
	var embeds []map[string]any
	found := false
	nextEntries := slices.Clone(entries)
	for i := range nextEntries {
		if nextEntries[i].msg.ClientMessageID == nonce {
			nextEntries[i].state = chatStateSending
			nextEntries[i].errText = ""
			nextEntries[i].uploading = len(nextEntries[i].localAttachments) > 0
			nextEntries[i].uploadProgress = 0
			nextEntries[i].showSpinner = false
			nextEntries[i].httpFallback = false
			text = nextEntries[i].msg.Content
			replyID = nextEntries[i].msg.RepliedMessageID
			atts = nextEntries[i].localAttachments
			embeds = nextEntries[i].localEmbeds
			found = true
			break
		}
	}
	if !found {
		return
	}
	curMap := cloneMap(st.messagesByRoom.Peek())
	curMap[roomID] = nextEntries
	st.messagesByRoom.Set(curMap)
	st.dispatchSend(roomID, nonce, text, replyID, atts, embeds)
}

func (st *chatStore) dispatchSend(roomID, nonce, text string, replyID *string, atts []*composerAttachment, embeds []map[string]any) {
	spinnerTimer := time.AfterFunc(chatSendingSpinnerDelay, func() {
		if st.ctx.Err() != nil {
			return
		}
		st.c.Post(func() {
			st.markSendingSpinner(roomID, nonce, false)
		})
	})
	go func() {
		defer spinnerTimer.Stop()
		var (
			sent network.ChatMessage
			err  error
		)
		ids, uploadErr := st.app.uploadedAttachmentIDs(atts, func(i, total int, fraction float64) {
			progress := (float64(i) + fraction) / float64(total)
			st.c.Post(func() {
				st.setUploadProgress(roomID, nonce, progress)
				st.sendUploadingStatus(roomID, progress, false)
			})
		})
		if uploadErr != nil {
			err = uploadErr
		} else if len(atts) > 0 {
			st.c.Post(func() { st.sendUploadingStatus(roomID, 1, true) })
		}
		if err == nil {
			if st.rich != nil {
				req := network.SendChatMessageRequest{
					Content:          text,
					ClientMessageID:  nonce,
					Nonce:            nonce,
					RepliedMessageID: replyID,
					AttachmentsID:    ids,
					Embeds:           embeds,
				}
				if encMeta, encErr := st.encryptOutgoingChat(st.ctx, roomID, text); encErr != nil {
					err = encErr
				} else if encMeta != nil {
					req.Content = ""
					req.Embeds = nil
					req.EncryptionMeta = encMeta
				}
				if err == nil {
					sent, err = st.rich.SendChatMessageWithOptions(st.ctx, roomID, req)
					if err == nil && req.EncryptionMeta != nil && strings.TrimSpace(sent.Content) == "" {
						sent.Content = text
					}
				}
			} else if len(ids) > 0 || len(embeds) > 0 {
				err = errors.New("this connection cannot attach files or embeds")
			} else {
				sent, err = st.cs.SendChatMessage(st.ctx, roomID, text)
			}
		}
		if st.ctx.Err() != nil {
			return
		}
		st.c.Post(func() {
			if err != nil {
				curMap := cloneMap(st.messagesByRoom.Peek())
				entries := slices.Clone(curMap[roomID])
				for i := range entries {
					if entries[i].msg.ClientMessageID == nonce {
						entries[i].state = chatStateFailed
						entries[i].errText = err.Error()
						entries[i].uploading = false
						entries[i].showSpinner = false
						entries[i].httpFallback = false
						break
					}
				}
				curMap[roomID] = entries
				st.messagesByRoom.Set(curMap)
				showSnackbar(st.c, err.Error())
				return
			}
			for _, att := range atts {
				st.app.uploads.forget(att.ID)
			}
			curMap := cloneMap(st.messagesByRoom.Peek())
			entries := slices.Clone(curMap[roomID])
			for i := range entries {
				if entries[i].msg.ClientMessageID == nonce {
					entries[i].localAttachments = nil
					entries[i].uploading = false
					entries[i].showSpinner = false
					entries[i].httpFallback = false
					break
				}
			}
			curMap[roomID] = entries
			st.messagesByRoom.Set(curMap)
			if sent.ClientMessageID == "" {
				sent.ClientMessageID = nonce
			}
			if sent.ChatRoomID == "" && sent.RoomID == "" {
				sent.ChatRoomID = roomID
			}
			st.applyLiveMessages(roomID, []network.ChatMessage{sent}, false)
			st.scrollToBottom(true)
		})
	}()
}

// markSendingSpinner reveals the outside circular spinner for a message that
// is still sending after chatSendingSpinnerDelay or that fell back to HTTP.
func (st *chatStore) markSendingSpinner(roomID, nonce string, httpFallback bool) {
	curMap := cloneMap(st.messagesByRoom.Peek())
	entries := slices.Clone(curMap[roomID])
	changed := false
	for i := range entries {
		if entries[i].msg.ClientMessageID != nonce {
			continue
		}
		if entries[i].state != chatStateSending {
			return
		}
		if !entries[i].showSpinner {
			entries[i].showSpinner = true
			changed = true
		}
		if httpFallback && !entries[i].httpFallback {
			entries[i].httpFallback = true
			changed = true
		}
		break
	}
	if !changed {
		return
	}
	curMap[roomID] = entries
	st.messagesByRoom.Set(curMap)
}

// setUploadProgress updates the pending message's upload bar as its
// attachments upload.
func (st *chatStore) setUploadProgress(roomID, nonce string, progress float64) {
	if progress < 0 {
		progress = 0
	}
	if progress > 1 {
		progress = 1
	}
	curMap := cloneMap(st.messagesByRoom.Peek())
	entries := slices.Clone(curMap[roomID])
	changed := false
	for i := range entries {
		if entries[i].msg.ClientMessageID != nonce {
			continue
		}
		if progress > entries[i].uploadProgress {
			entries[i].uploadProgress = progress
			changed = true
		}
		if entries[i].uploading && progress >= 1 {
			entries[i].uploading = false
			changed = true
		}
		break
	}
	if !changed {
		return
	}
	curMap[roomID] = entries
	st.messagesByRoom.Set(curMap)
}

// pickAttachments opens the file picker for the chat composer, limited to
// the given filters when any are set.
func (st *chatStore) pickAttachments(filters []iuf.FileFilter) {
	st.app.pickAndAttach(st.c, st.attachments, "chat_message", filters)
}

// pasteAttachments attaches clipboard pictures and files to the chat
// composer; it reports whether the paste was consumed.
func (st *chatStore) pasteAttachments(text string) bool {
	return st.app.attachPasted(st.c, st.attachments, "chat_message", text)
}

// clearAttachments drops the composer's attachments and cancels their uploads.
func (st *chatStore) clearAttachments() {
	st.app.clearAttachments(st.attachments)
}

// pendingEntry returns the live row of a pending message by client nonce, so
// its upload bar follows progress without rebuilding the whole list.
func (st *chatStore) pendingEntry(roomID, nonce string) (chatEntry, bool) {
	if nonce == "" {
		return chatEntry{}, false
	}
	for _, e := range st.messagesByRoom.Get()[roomID] {
		if e.msg.ClientMessageID == nonce {
			return e, true
		}
	}
	return chatEntry{}, false
}

func (st *chatStore) deleteMessage(roomID string, entry chatEntry) {
	if entry.state != chatStateSent || entry.msg.ID == "" {
		curMap := cloneMap(st.messagesByRoom.Peek())
		entries := slices.Clone(curMap[roomID])
		entries = slices.DeleteFunc(entries, func(e chatEntry) bool {
			return e.msg.ClientMessageID == entry.msg.ClientMessageID && e.msg.ID == ""
		})
		curMap[roomID] = entries
		st.messagesByRoom.Set(curMap)
		return
	}
	if st.rich == nil {
		return
	}
	msgID := entry.msg.ID
	now := time.Now()
	prevMap := st.messagesByRoom.Peek()
	curMap := cloneMap(prevMap)
	entries := slices.Clone(curMap[roomID])
	for i := range entries {
		if entries[i].msg.ID == msgID {
			entries[i].msg.DeletedAt = &now
			entries[i].msg.Content = ""
			entries[i].msg.Attachments = nil
			break
		}
	}
	curMap[roomID] = entries
	st.messagesByRoom.Set(curMap)
	st.modifyStoredMessage(roomID, msgID, func(m *network.ChatMessage) {
		m.DeletedAt = &now
		m.Content = ""
		m.Attachments = nil
	})
	st.markCacheDirty()

	go func() {
		err := st.rich.DeleteChatMessage(st.ctx, roomID, msgID)
		if st.ctx.Err() != nil {
			return
		}
		if err != nil {
			st.c.Post(func() {
				st.messagesByRoom.Set(prevMap)
				for _, e := range prevMap[roomID] {
					if e.msg.ID == msgID {
						orig := e.msg
						st.modifyStoredMessage(roomID, msgID, func(m *network.ChatMessage) { *m = orig })
						break
					}
				}
				st.markCacheDirty()
				showSnackbar(st.c, err.Error())
			})
		}
	}()
}

// openReactionSheet opens the chat message reaction sheet on tab (overview,
// history or custom), optionally filtered to one symbol in history.
func (st *chatStore) openReactionSheet(roomID, msgID, tab, filter string) {
	if st.reactionSheetOpen == nil || roomID == "" || msgID == "" {
		return
	}
	if tab == "" {
		tab = "overview"
	}
	st.reactionSheetRoomID.Set(roomID)
	st.reactionSheetMessageID.Set(msgID)
	st.reactionSheetFilter.Set(filter)
	st.reactionSheetTab.Set(tab)
	st.reactionSheetOpen.Set(true)
}

func (st *chatStore) toggleReaction(roomID, msgID, symbol string, attitude int) {
	if st.rich == nil || msgID == "" || symbol == "" {
		return
	}
	toggle := func(m *network.ChatMessage) {
		counts := cloneMap(m.ReactionsCount)
		made := cloneMap(m.ReactionsMade)
		if made[symbol] {
			delete(made, symbol)
			if counts[symbol] <= 1 {
				delete(counts, symbol)
			} else {
				counts[symbol]--
			}
		} else {
			made[symbol] = true
			counts[symbol]++
		}
		m.ReactionsCount = counts
		m.ReactionsMade = made
	}
	var storedPrev network.ChatMessage
	haveStoredPrev := false
	if st.db != nil {
		if stored, ok, err := st.db.Find(roomID, msgID); err == nil && ok {
			storedPrev, haveStoredPrev = stored, true
		}
	}
	prevMap := st.messagesByRoom.Peek()
	curMap := cloneMap(prevMap)
	entries := slices.Clone(curMap[roomID])
	for i := range entries {
		if entries[i].msg.ID != msgID {
			continue
		}
		toggle(&entries[i].msg)
		break
	}
	curMap[roomID] = entries
	st.messagesByRoom.Set(curMap)
	st.modifyStoredMessage(roomID, msgID, toggle)
	st.markCacheDirty()

	go func() {
		err := st.rich.ToggleChatReaction(st.ctx, roomID, msgID, symbol, attitude)
		if st.ctx.Err() != nil {
			return
		}
		if err != nil {
			st.c.Post(func() {
				st.messagesByRoom.Set(prevMap)
				if haveStoredPrev {
					orig := storedPrev
					st.modifyStoredMessage(roomID, msgID, func(m *network.ChatMessage) { *m = orig })
				}
				st.markCacheDirty()
				showSnackbar(st.c, err.Error())
			})
		}
	}()
}

func (st *chatStore) togglePin(roomID string) {
	next := cloneMap(st.pinnedRoomIDs.Peek())
	if next[roomID] {
		delete(next, roomID)
	} else {
		next[roomID] = true
	}
	st.pinnedRoomIDs.Set(next)
	st.markCacheDirty()
}

func (st *chatStore) toggleGroupCollapsed(key string) {
	next := cloneMap(st.collapsedGroups.Peek())
	if next[key] {
		delete(next, key)
	} else {
		next[key] = true
	}
	st.collapsedGroups.Set(next)
	st.markCacheDirty()
}

func (st *chatStore) recordAnimationEligibility(roomID string, entries []chatEntry, animateNew bool) {
	seen := st.seenMsgKeys[roomID]
	if seen == nil {
		seen = make(map[string]struct{}, len(entries))
		st.seenMsgKeys[roomID] = seen
	}
	var unseen []string
	for _, e := range entries {
		k := e.stableKey()
		if _, ok := seen[k]; !ok {
			unseen = append(unseen, k)
		}
	}
	if animateNew && st.roomLoaded[roomID] && len(unseen) > 0 && len(unseen) < chatAnimationBatchThreshold {
		staggers := st.animateMsgStagger[roomID]
		if staggers == nil {
			staggers = make(map[string]int, len(unseen))
			st.animateMsgStagger[roomID] = staggers
		}
		for i, k := range unseen {
			staggers[k] = i % 5
		}
	}
	for _, k := range unseen {
		seen[k] = struct{}{}
	}
}

type chatSendMorphTag struct {
	roomID string
	seq    uint64
}

func (st *chatStore) messageEnterStagger(roomID, stableKey string) (int, bool) {
	staggers := st.animateMsgStagger[roomID]
	if staggers == nil {
		return 0, false
	}
	idx, ok := staggers[stableKey]
	return idx, ok
}

func (st *chatStore) messageSendMorphTag(roomID, stableKey string) (chatSendMorphTag, bool) {
	tags := st.sendMorphTags[roomID]
	if tags == nil {
		return chatSendMorphTag{}, false
	}
	tag, ok := tags[stableKey]
	return tag, ok
}

func (st *chatStore) scrollToBottom(animated bool) {
	// Ask for the end rather than today's MaxY: the content that is about to
	// show (new room, fresh messages, a taller composer spacer) lays out after
	// this call, and ScrollTo clamps to that layout's end.
	st.pendingBottomScroll = true
	st.bottomScrollHold = 2
	if animated {
		// Track expanding new-message rows for the duration of their enter
		// collapse and bouncy spring settle (~720ms).
		now := st.c.Now()
		if now.IsZero() {
			now = time.Now()
		}
		st.stickToBottomUntil = now.Add(720 * time.Millisecond)
		st.lastStickMaxY = st.msgScroll.MaxY()
		st.msgScroll.ScrollTo(0, math.MaxFloat32, ui.Animation{Duration: 260 * time.Millisecond, Ease: ui.CubicBezier(0.25, 1, 0.5, 1)})
	} else {
		st.stickToBottomUntil = time.Time{}
		st.msgScroll.ScrollTo(0, math.MaxFloat32)
	}
}

// revealMessage scrolls the loaded timeline smoothly to msgID and flashes
// its bubble background. Messages outside the loaded history, not rendered
// now, are left to jumpToMessage to fetch.
func (st *chatStore) revealMessage(roomID, msgID string) bool {
	if st == nil || msgID == "" || st.activeRoomID.Peek() != roomID {
		return false
	}
	el, ok := st.messageEls[msgID]
	if !ok || !el.Valid() {
		return false
	}
	st.pendingJump.Set("")
	el.ScrollIntoView(ui.ScrollIntoViewOptions{Align: s.Center, Animation: &ui.Smooth})
	st.flashMessage(msgID)
	return true
}

// flashMessage lights msgID's bubble background for chatMessageFlashHold and
// lets it fade back afterwards.
func (st *chatStore) flashMessage(msgID string) {
	if st == nil || msgID == "" || st.flashMsgID == nil {
		return
	}
	st.clearMessageFlash()
	st.flashMsgID.Set(msgID)
	seq := st.flashSeq
	st.flashCancel = st.c.After(chatMessageFlashHold, func() {
		st.flashCancel = nil
		if st.flashSeq != seq {
			return
		}
		st.flashMsgID.Set("")
	})
}

// clearMessageFlash stops any running message flash and clears its highlight.
func (st *chatStore) clearMessageFlash() {
	if st == nil || st.flashMsgID == nil {
		return
	}
	if st.flashCancel != nil {
		st.flashCancel()
		st.flashCancel = nil
	}
	st.flashSeq++
	if st.flashMsgID.Peek() != "" {
		st.flashMsgID.Set("")
	}
}

// jumpToSearchMessage opens msgID from a search result: it switches to the
// room, waits for its first page when it is not loaded yet, and then uses
// jumpToMessage to reveal the hit.
func (st *chatStore) jumpToSearchMessage(roomID, msgID string) {
	if st == nil {
		return
	}
	roomID = strings.TrimSpace(roomID)
	msgID = strings.TrimSpace(msgID)
	if roomID == "" || msgID == "" {
		return
	}
	if st.activeRoomID.Peek() != roomID {
		st.selectRoom(roomID)
	}
	if st.revealMessage(roomID, msgID) {
		return
	}
	entries := st.messagesByRoom.Peek()[roomID]
	if len(entries) > 0 || st.roomLoaded[roomID] {
		st.jumpToMessage(roomID, msgID)
		return
	}
	st.pendingJump.Set(msgID)
}

// jumpToMessage scrolls the timeline to msgID, loading older pages until it
// is in memory when it is not loaded yet, as Solian's MessageQuoteWidget's
// onJump does.
func (st *chatStore) jumpToMessage(roomID, msgID string) {
	if st == nil || msgID == "" || st.activeRoomID.Peek() != roomID {
		return
	}
	if st.revealMessage(roomID, msgID) {
		return
	}
	for _, e := range st.messagesByRoom.Peek()[roomID] {
		if e.msg.ID == msgID {
			st.pendingJump.Set(msgID)
			return
		}
	}
	// A message stored outside the in-memory window jumps straight from SQLite
	// without touching the network.
	if st.db != nil {
		if msg, ok, err := st.db.Find(roomID, msgID); err == nil && ok {
			st.loadWindowAroundMessage(roomID, msg)
			st.pendingJump.Set(msgID)
			return
		}
	}
	if st.cs == nil || st.jumpLoading {
		return
	}
	if !st.hasMoreOlder.Peek()[roomID] {
		showSnackbar(st.c, locales.ChatMessageNotFound())
		return
	}
	st.jumpLoading = true
	offset := st.serverMessageCount(roomID)
	go func() {
		var (
			fetched    []network.ChatMessage
			total      int
			found      bool
			foundMsg   network.ChatMessage
			reachedEnd bool
		)
		for pageIdx := 0; pageIdx < 25; pageIdx++ {
			var (
				msgs   []network.ChatMessage
				ptotal int
				err    error
			)
			if st.rich != nil {
				var page network.ChatMessagePage
				page, err = st.rich.ListChatMessagesPage(st.ctx, roomID, offset, chatMessagePageSize)
				msgs = page.Messages
				ptotal = page.Total
			} else {
				msgs, err = st.cs.ListChatMessages(st.ctx, roomID, offset, chatMessagePageSize)
				ptotal = offset + len(msgs)
			}
			if st.ctx.Err() != nil {
				return
			}
			if err != nil {
				st.c.Post(func() {
					st.jumpLoading = false
					showSnackbar(st.c, err.Error())
				})
				return
			}
			if ptotal > 0 {
				total = ptotal
			}
			fetched = append(fetched, msgs...)
			for _, m := range msgs {
				if m.ID == msgID {
					foundMsg, found = m, true
				}
			}
			offset += len(msgs)
			if len(msgs) < chatMessagePageSize || (total > 0 && offset >= total) {
				reachedEnd = true
			}
			if found || reachedEnd {
				break
			}
		}
		st.c.Post(func() {
			st.jumpLoading = false
			if st.activeRoomID.Peek() != roomID {
				return
			}
			if len(fetched) > 0 {
				st.persistMessages(roomID, fetched)
				if total > 0 {
					st.updateRoomHasOlder(roomID, total, len(fetched), false)
				}
				if st.db == nil {
					merged := mergeChatEntries(st.messagesByRoom.Peek()[roomID], fetched)
					st.setRoomWindow(roomID, merged, false)
				}
			}
			if found {
				if st.db != nil {
					st.loadWindowAroundMessage(roomID, foundMsg)
				}
				st.pendingJump.Set(msgID)
				return
			}
			if reachedEnd {
				hm := cloneMap(st.hasMoreOlder.Peek())
				hm[roomID] = false
				st.hasMoreOlder.Set(hm)
			}
			showSnackbar(st.c, locales.ChatMessageNotFound())
		})
	}()
}

// shouldDisplayChatMessage reports whether m is a user-visible timeline message
// rather than an internal sync/mutation/system event row.
func shouldDisplayChatMessage(m network.ChatMessage) bool {
	if m.ThreadID != nil && *m.ThreadID != "" {
		return false
	}
	if m.SenderAccountID() == "system" {
		return false
	}
	t := strings.TrimSpace(m.Type)
	if strings.HasPrefix(t, "system.") || strings.HasPrefix(t, "messages.") || strings.HasPrefix(t, "call.") {
		return false
	}
	if t == "placeholder" {
		return false
	}
	// Never render a blank empty bubble for unknown/contentless event rows.
	if !m.IsDeleted() && !m.IsEncrypted && strings.TrimSpace(m.Content) == "" && len(m.Attachments) == 0 {
		return false
	}
	return true
}

// mergeChatEntries merges incoming server messages with existing chronological
// entries, deduplicating by ID and ClientMessageID/Nonce, filtering out
// in-thread replies and non-displayable system/mutation rows, and sorting
// chronologically.
func mergeChatEntries(existing []chatEntry, incoming []network.ChatMessage) []chatEntry {
	byID := make(map[string]chatEntry, len(existing)+len(incoming))
	byNonce := make(map[string]string, len(incoming))
	var localOnly []chatEntry

	for _, e := range existing {
		if e.msg.ID != "" {
			byID[e.msg.ID] = e
			if e.msg.ClientMessageID != "" {
				byNonce[e.msg.ClientMessageID] = e.msg.ID
			}
		} else {
			localOnly = append(localOnly, e)
		}
	}

	incomingNonces := make(map[string]bool, len(incoming))
	for _, m := range incoming {
		if !shouldDisplayChatMessage(m) {
			continue
		}
		if m.ID != "" {
			// Preserve existing sender info if an update response omitted it.
			if prev, ok := byID[m.ID]; ok && m.Sender == nil && prev.msg.Sender != nil {
				m.Sender = prev.msg.Sender
			}
			byID[m.ID] = chatEntry{msg: m, state: chatStateSent}
			if m.ClientMessageID != "" {
				incomingNonces[m.ClientMessageID] = true
			}
			if m.Nonce != "" {
				incomingNonces[m.Nonce] = true
			}
		}
	}

	out := make([]chatEntry, 0, len(byID)+len(localOnly))
	for _, e := range byID {
		out = append(out, e)
	}
	for _, e := range localOnly {
		if e.msg.ClientMessageID != "" && (incomingNonces[e.msg.ClientMessageID] || byNonce[e.msg.ClientMessageID] != "") {
			continue
		}
		out = append(out, e)
	}

	sort.SliceStable(out, func(i, j int) bool {
		ai, aj := out[i].msg, out[j].msg
		if ai.RoomSequence > 0 && aj.RoomSequence > 0 && ai.RoomSequence != aj.RoomSequence {
			return ai.RoomSequence < aj.RoomSequence
		}
		if !ai.CreatedAt.Equal(aj.CreatedAt) {
			return ai.CreatedAt.Before(aj.CreatedAt)
		}
		return ai.ID < aj.ID
	})
	return out
}

// sortChatRooms orders rooms by most recent activity (matching Solian's
// sortChatRoomsByActivity): summary lastMessage timestamp, falling back to
// room UpdatedAt / CreatedAt.
func sortChatRooms(rooms []network.ChatRoom, summaries map[string]network.ChatSummary) []network.ChatRoom {
	sorted := slices.Clone(rooms)
	activityTime := func(r network.ChatRoom) time.Time {
		if sm, ok := summaries[r.ID]; ok && sm.LastMessage != nil && !sm.LastMessage.CreatedAt.IsZero() {
			return sm.LastMessage.CreatedAt
		}
		if !r.UpdatedAt.IsZero() {
			return r.UpdatedAt
		}
		return r.CreatedAt
	}
	sort.SliceStable(sorted, func(i, j int) bool {
		ti, tj := activityTime(sorted[i]), activityTime(sorted[j])
		if !ti.Equal(tj) {
			return ti.After(tj)
		}
		return sorted[i].ID < sorted[j].ID
	})
	return sorted
}

func buildGroupedChatSections(
	rooms []network.ChatRoom,
	groups []network.ChatGroup,
	summaries map[string]network.ChatSummary,
) groupedChatSections {
	sortedGroups := slices.Clone(groups)
	sort.SliceStable(sortedGroups, func(i, j int) bool {
		return sortedGroups[i].Order < sortedGroups[j].Order
	})

	roomByID := make(map[string]network.ChatRoom, len(rooms))
	for _, r := range rooms {
		roomByID[r.ID] = r
	}
	assigned := make(map[string]bool, len(rooms))

	var custom []customChatSection
	for _, g := range sortedGroups {
		var groupRooms []network.ChatRoom
		for _, rid := range g.RoomIDs {
			r, ok := roomByID[rid]
			if !ok || assigned[rid] {
				continue
			}
			assigned[rid] = true
			groupRooms = append(groupRooms, r)
		}
		if len(groupRooms) > 0 {
			custom = append(custom, customChatSection{
				group: g,
				rooms: sortChatRooms(groupRooms, summaries),
			})
		}
	}

	realmOrder := []string{}
	realmRooms := map[string][]network.ChatRoom{}
	realmLookup := map[string]*network.Realm{}
	var ungrouped []network.ChatRoom

	for _, r := range rooms {
		if assigned[r.ID] {
			continue
		}
		if r.RealmID != nil && *r.RealmID != "" {
			rid := *r.RealmID
			if _, exists := realmRooms[rid]; !exists {
				realmOrder = append(realmOrder, rid)
			}
			realmRooms[rid] = append(realmRooms[rid], r)
			if r.Realm != nil {
				realmLookup[rid] = r.Realm
			}
		} else {
			ungrouped = append(ungrouped, r)
		}
	}

	var realms []realmChatSection
	for _, rid := range realmOrder {
		realms = append(realms, realmChatSection{
			realmID: rid,
			realm:   realmLookup[rid],
			rooms:   realmRooms[rid],
		})
	}

	return groupedChatSections{
		customGroups:   custom,
		realmGroups:    realms,
		ungroupedRooms: ungrouped,
	}
}

// chatRoomUnreadInfo returns a room's important unread count (notification-worthy
// messages) and whether it has any unread activity at all (including muted or
// mentions-only rooms that still show an unread dot).
func chatRoomUnreadInfo(room network.ChatRoom, summaries map[string]network.ChatSummary) (int, bool) {
	sm, ok := summaries[room.ID]
	important := sm.UnreadCount
	if !ok || (important == 0 && sm.LastMessage == nil) {
		important = room.UnreadCount
	}
	return important, sm.HasUnread || important > 0
}

// chatRoomsUnreadStats aggregates important unread counts and unread-dot state
// across a slice of rooms.
func chatRoomsUnreadStats(rooms []network.ChatRoom, summaries map[string]network.ChatSummary) (important int, hasUnread bool) {
	for _, r := range rooms {
		n, u := chatRoomUnreadInfo(r, summaries)
		important += n
		if u {
			hasUnread = true
		}
	}
	return important, hasUnread
}

// chatRealmRailSections groups all realm-backed rooms by RealmID, ordered by
// most recent activity across each realm's rooms.
func chatRealmRailSections(rooms []network.ChatRoom, summaries map[string]network.ChatSummary) []realmChatSection {
	sorted := sortChatRooms(rooms, summaries)
	order := make([]string, 0)
	byRealm := make(map[string][]network.ChatRoom)
	lookup := make(map[string]*network.Realm)
	for _, r := range sorted {
		if r.RealmID == nil || *r.RealmID == "" {
			continue
		}
		rid := *r.RealmID
		if _, ok := byRealm[rid]; !ok {
			order = append(order, rid)
		}
		byRealm[rid] = append(byRealm[rid], r)
		if r.Realm != nil {
			lookup[rid] = r.Realm
		}
	}
	out := make([]realmChatSection, 0, len(order))
	for _, rid := range order {
		out = append(out, realmChatSection{
			realmID: rid,
			realm:   lookup[rid],
			rooms:   byRealm[rid],
		})
	}
	return out
}

// chatCustomGroupRailSections returns custom chat groups ordered by Order,
// resolving their member rooms sorted by activity.
func chatCustomGroupRailSections(rooms []network.ChatRoom, groups []network.ChatGroup, summaries map[string]network.ChatSummary) []customChatSection {
	if len(groups) == 0 {
		return nil
	}
	sortedGroups := slices.Clone(groups)
	sort.SliceStable(sortedGroups, func(i, j int) bool {
		if sortedGroups[i].Order != sortedGroups[j].Order {
			return sortedGroups[i].Order < sortedGroups[j].Order
		}
		return sortedGroups[i].Name < sortedGroups[j].Name
	})
	roomByID := make(map[string]network.ChatRoom, len(rooms))
	for _, r := range rooms {
		roomByID[r.ID] = r
	}
	out := make([]customChatSection, 0, len(sortedGroups))
	for _, g := range sortedGroups {
		var groupRooms []network.ChatRoom
		for _, rid := range g.RoomIDs {
			if r, ok := roomByID[rid]; ok {
				groupRooms = append(groupRooms, r)
			}
		}
		out = append(out, customChatSection{
			group: g,
			rooms: sortChatRooms(groupRooms, summaries),
		})
	}
	return out
}

// chatOverviewBadgeRooms returns the rooms whose unread state badges the top
// Direct Messages rail icon; the first tab lists direct messages only.
func chatOverviewBadgeRooms(rooms []network.ChatRoom) []network.ChatRoom {
	out := make([]network.ChatRoom, 0, len(rooms))
	for _, r := range rooms {
		if r.IsDirect() {
			out = append(out, r)
		}
	}
	return out
}

func cloneMap[K comparable, V any](src map[K]V) map[K]V {
	dst := make(map[K]V, len(src))
	for k, v := range src {
		dst[k] = v
	}
	return dst
}
