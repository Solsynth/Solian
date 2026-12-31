package app

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"strings"
	"sync/atomic"
	"time"

	"solian/internal/network"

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
	ToggleChatReaction(ctx context.Context, roomID, messageID, symbol string) error
}

const (
	chatFilterAll    = 0
	chatFilterDirect = 1
	chatFilterGroup  = 2

	chatMessagePageSize = 40
)

type chatSendState uint8

const (
	chatStateSent chatSendState = iota
	chatStateSending
	chatStateFailed
)

// chatEntry is one message row in a room's chronological timeline, carrying
// local optimistic send status when freshly composed.
type chatEntry struct {
	msg     network.ChatMessage
	state   chatSendState
	errText string
}

func (e chatEntry) key() string {
	if e.msg.ID != "" {
		return e.msg.ID
	}
	if e.msg.ClientMessageID != "" {
		return "local:" + e.msg.ClientMessageID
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

	ctx       context.Context
	cancel    context.CancelFunc
	ws        *network.WSClient
	wsEnabled bool

	wsState         *ui.Signal[network.WSState]
	rooms           *ui.Signal[[]network.ChatRoom]
	groups          *ui.Signal[[]network.ChatGroup]
	summaries       *ui.Signal[map[string]network.ChatSummary]
	activeRoomID    *ui.Signal[string]
	messagesByRoom  *ui.Signal[map[string][]chatEntry]
	hasMoreOlder    *ui.Signal[map[string]bool]
	onlineByRoom    *ui.Signal[map[string]network.ChatOnlineStatus]
	myMemberByRoom  *ui.Signal[map[string]network.ChatMember]
	pinnedRoomIDs   *ui.Signal[map[string]bool]
	collapsedGroups *ui.Signal[map[string]bool]

	filterTab        *ui.Signal[int]
	filterMenuOpen   *ui.Signal[bool]
	infoOpen         *ui.Signal[bool]
	composerExpanded *ui.Signal[bool]
	composerTab      *ui.Signal[int]
	draft            *ui.Signal[string]
	replyingTo       *ui.Signal[*network.ChatMessage]
	editingMsg       *ui.Signal[*network.ChatMessage]

	loadingRooms    *ui.Signal[bool]
	loadingMessages *ui.Signal[bool]
	loadingOlder    *ui.Signal[bool]
	syncing         *ui.Signal[bool]
	markingAllRead  *ui.Signal[bool]
	errMsg          *ui.Signal[string]

	listScroll *ui.ScrollState
	msgScroll  *ui.ScrollState

	roomGen int
}

func newChatStore(a *App, c *ui.Context, cs ChatSource) *chatStore {
	ctx, cancel := context.WithCancel(context.Background())
	rich, _ := cs.(RichChatSource)
	st := &chatStore{
		app:              a,
		c:                c,
		cs:               cs,
		rich:             rich,
		ctx:              ctx,
		cancel:           cancel,
		wsState:          ui.NewSignal(network.WSStateDisconnected),
		rooms:            ui.NewSignalFunc[[]network.ChatRoom](nil, nil),
		groups:           ui.NewSignalFunc[[]network.ChatGroup](nil, nil),
		summaries:        ui.NewSignalFunc(map[string]network.ChatSummary{}, nil),
		activeRoomID:     ui.NewSignal(""),
		messagesByRoom:   ui.NewSignalFunc(map[string][]chatEntry{}, nil),
		hasMoreOlder:     ui.NewSignalFunc(map[string]bool{}, nil),
		onlineByRoom:     ui.NewSignalFunc(map[string]network.ChatOnlineStatus{}, nil),
		myMemberByRoom:   ui.NewSignalFunc(map[string]network.ChatMember{}, nil),
		pinnedRoomIDs:    ui.NewSignalFunc(map[string]bool{}, nil),
		collapsedGroups:  ui.NewSignalFunc(map[string]bool{}, nil),
		filterTab:        ui.NewSignal(chatFilterAll),
		filterMenuOpen:   ui.NewSignal(false),
		infoOpen:         ui.NewSignal(false),
		composerExpanded: ui.NewSignal(false),
		composerTab:      ui.NewSignal(0),
		draft:            ui.NewSignal(""),
		replyingTo:       ui.NewSignalFunc[*network.ChatMessage](nil, nil),
		editingMsg:       ui.NewSignalFunc[*network.ChatMessage](nil, nil),
		loadingRooms:     ui.NewSignal(cs != nil),
		loadingMessages:  ui.NewSignal(false),
		loadingOlder:     ui.NewSignal(false),
		syncing:          ui.NewSignal(false),
		markingAllRead:   ui.NewSignal(false),
		errMsg:           ui.NewSignal(""),
		listScroll:       ui.NewScrollState(),
		msgScroll:        ui.NewScrollState(),
	}
	return st
}

func (st *chatStore) close() {
	if st.ws != nil {
		if active := st.activeRoomID.Peek(); active != "" {
			_ = st.ws.UnsubscribeRoom(active)
		}
		st.ws.Close()
		st.ws = nil
	}
	st.cancel()
}

func (st *chatStore) myAccountID() string {
	if me := st.app.me.Get(); me != nil {
		return me.ID
	}
	return ""
}

func (st *chatStore) myAccountIDPeek() string {
	if me := st.app.me.Peek(); me != nil {
		return me.ID
	}
	return ""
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

// start loads rooms, summaries, current account (if missing), and kicks off
// gentle background sync when connected to a real network client.
func (st *chatStore) start(autoSelectFirst bool) {
	if st.cs == nil {
		return
	}
	// Ensure current account ID is known so DM titles and own-message bubbles
	// resolve immediately.
	if st.app.me.Peek() == nil {
		if as, ok := st.app.source.(CurrentAccountSource); ok {
			go func() {
				me, err := as.GetCurrentAccount(st.ctx)
				if err != nil || st.ctx.Err() != nil {
					return
				}
				st.c.Post(func() {
					cp := me
					st.app.me.Set(&cp)
				})
			}()
		}
	}

	st.loadRooms(autoSelectFirst)

	// Connect to Solar Network's WebSocket gateway for real-time pushes when
	// running against a real *network.Client; keep a gentle fallback sync only
	// when the socket is not connected.
	if !isStubSource(st.app.source) && strings.TrimSpace(st.app.token) != "" {
		st.wsEnabled = true
		st.startWebSocket()
		go st.fallbackPollLoop()
	}
}

func (st *chatStore) reconnectWS() {
	if !st.wsEnabled {
		return
	}
	if st.ws != nil {
		st.ws.Close()
		st.ws = nil
	}
	st.startWebSocket()
}

func (st *chatStore) startWebSocket() {
	var sawConnected atomic.Bool
	st.ws = network.NewWSClient(network.WSOptions{
		Server: st.app.server,
		Token:  st.app.token,
		OnState: func(state network.WSState) {
			if st.ctx.Err() != nil {
				return
			}
			isReconnect := state == network.WSStateConnected && sawConnected.Swap(true)
			st.c.Post(func() {
				st.wsState.Set(state)
				if state == network.WSStateConnected {
					if active := st.activeRoomID.Peek(); active != "" {
						_ = st.ws.SubscribeRoom(active)
						if isReconnect {
							st.syncLatestMessages(active)
						}
					}
					if isReconnect {
						st.fetchSummaries()
					}
				}
			})
		},
		OnPacket: func(pkt network.WSPacket) {
			if st.ctx.Err() != nil {
				return
			}
			st.c.Post(func() {
				st.handleWSPacket(pkt)
			})
		},
	})
	st.ws.Start()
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
			return
		}

		if !shouldDisplayChatMessage(msg) {
			return
		}

		active := st.activeRoomID.Peek()
		wasNearBottom := st.msgScroll.MaxY()-st.msgScroll.Y() < 120
		st.applyRoomMessages(roomID, []network.ChatMessage{msg}, 0, false)
		if active == roomID && wasNearBottom {
			st.scrollToBottom(true)
		}

		// Update unread badge for background rooms when a peer sends a message.
		if active != roomID && msg.SenderAccountID() != st.myAccountIDPeek() {
			sums := cloneMap(st.summaries.Peek())
			sm := sums[roomID]
			sm.UnreadCount++
			sm.HasUnread = true
			cp := msg
			sm.LastMessage = &cp
			sums[roomID] = sm
			st.summaries.Set(sums)
		}

	case "messages.read":
		var payload struct {
			ChatRoomID string `json:"chat_room_id"`
			AccountID  string `json:"account_id"`
		}
		if err := json.Unmarshal(pkt.Data, &payload); err != nil {
			return
		}
		if payload.ChatRoomID != "" && payload.AccountID == st.myAccountIDPeek() {
			st.clearRoomUnread(payload.ChatRoomID)
		}
	}
}

func (st *chatStore) markMessageDeletedLocal(roomID, msgID string) {
	if msgID == "" {
		return
	}
	curMap := st.messagesByRoom.Peek()
	entries, ok := curMap[roomID]
	if !ok {
		return
	}
	nextEntries := slices.Clone(entries)
	changed := false
	now := time.Now()
	for i := range nextEntries {
		if nextEntries[i].msg.ID == msgID {
			nextEntries[i].msg.DeletedAt = &now
			nextEntries[i].msg.Content = ""
			nextEntries[i].msg.Attachments = nil
			changed = true
			break
		}
	}
	if changed {
		nextMap := cloneMap(curMap)
		nextMap[roomID] = nextEntries
		st.messagesByRoom.Set(nextMap)
	}
}

func (st *chatStore) mergeMessageUpdateLocal(roomID, targetID string, upd network.ChatMessage) {
	if targetID == "" {
		return
	}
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
		if upd.Type != "messages.sync.links" && upd.Content != "" {
			nextEntries[i].msg.Content = upd.Content
		}
		if upd.Type != "messages.sync.links" && len(upd.Attachments) > 0 {
			nextEntries[i].msg.Attachments = upd.Attachments
		}
		if upd.Type == "messages.update" {
			now := upd.UpdatedAt
			if now.IsZero() {
				now = time.Now()
			}
			nextEntries[i].msg.EditedAt = &now
		}
		changed = true
		break
	}
	if changed {
		nextMap := cloneMap(curMap)
		nextMap[roomID] = nextEntries
		st.messagesByRoom.Set(nextMap)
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
			if st.ws != nil && st.ws.State() == network.WSStateConnected {
				continue
			}
			if roomID := st.activeRoomID.Peek(); roomID != "" {
				st.syncLatestMessages(roomID)
			}
			st.fetchSummaries()
		}
	}
}

func (st *chatStore) refreshRooms(autoSelectFirst bool) {
	if st.cs == nil {
		return
	}
	if len(st.rooms.Peek()) == 0 {
		st.loadingRooms.Set(true)
	} else {
		st.syncing.Set(true)
	}
	st.errMsg.Set("")
	st.loadRooms(autoSelectFirst)
}

// loadRooms fetches the room list without touching signals up front, so the
// initial call from a view body stays read-only.
func (st *chatStore) loadRooms(autoSelectFirst bool) {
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
				if len(st.rooms.Peek()) == 0 {
					st.errMsg.Set(err.Error())
				} else {
					showSnackbar(st.c, err.Error())
				}
				return
			}
			st.rooms.Set(rooms)
			st.groups.Set(groups)
			if autoSelectFirst && len(rooms) > 0 && st.activeRoomID.Peek() == "" {
				sorted := sortChatRooms(rooms, st.summaries.Peek())
				st.selectRoom(sorted[0].ID)
			}
		})
	}()

	st.fetchSummaries()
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
			if active != "" {
				if cur, ok := sums[active]; ok && (cur.HasUnread || cur.UnreadCount > 0) {
					cur.UnreadCount = 0
					cur.HasUnread = false
					sums[active] = cur
				}
			}
			st.summaries.Set(sums)
		})
	}()
}

func (st *chatStore) selectRoom(roomID string) {
	prev := st.activeRoomID.Peek()
	if st.ws != nil && prev != "" && prev != roomID {
		_ = st.ws.UnsubscribeRoom(prev)
	}
	if roomID == "" {
		st.activeRoomID.Set("")
		st.replyingTo.Set(nil)
		st.editingMsg.Set(nil)
		st.infoOpen.Set(false)
		return
	}
	st.activeRoomID.Set(roomID)
	if st.ws != nil && prev != roomID {
		_ = st.ws.SubscribeRoom(roomID)
	}
	if prev != roomID {
		st.replyingTo.Set(nil)
		st.editingMsg.Set(nil)
		st.infoOpen.Set(false)
		st.composerExpanded.Set(false)
	}
	st.clearRoomUnread(roomID)

	st.roomGen++
	gen := st.roomGen

	cached := st.messagesByRoom.Peek()[roomID]
	if len(cached) == 0 {
		st.loadingMessages.Set(true)
	} else {
		st.syncing.Set(true)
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
				showSnackbar(st.c, err.Error())
				return
			}
			st.applyRoomMessages(roomID, msgs, total, true)
			st.scrollToBottom(false)
		})
	}()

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
			prevCount := len(st.messagesByRoom.Peek()[roomID])
			st.applyRoomMessages(roomID, msgs, total, false)
			if wasNearBottom && len(st.messagesByRoom.Peek()[roomID]) > prevCount {
				st.scrollToBottom(true)
			}
		})
	}()
}

func (st *chatStore) loadOlderMessages(roomID string) {
	if st.cs == nil || roomID == "" || st.loadingOlder.Peek() {
		return
	}
	cur := st.messagesByRoom.Peek()[roomID]
	serverCount := 0
	for _, e := range cur {
		if e.state == chatStateSent && e.msg.ID != "" {
			serverCount++
		}
	}
	st.loadingOlder.Set(true)
	go func() {
		var (
			msgs  []network.ChatMessage
			total int
			err   error
		)
		if st.rich != nil {
			var page network.ChatMessagePage
			page, err = st.rich.ListChatMessagesPage(st.ctx, roomID, serverCount, chatMessagePageSize)
			msgs = page.Messages
			total = page.Total
		} else {
			msgs, err = st.cs.ListChatMessages(st.ctx, roomID, serverCount, chatMessagePageSize)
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
			st.applyRoomMessages(roomID, msgs, total, false)
			if len(msgs) < chatMessagePageSize {
				hm := cloneMap(st.hasMoreOlder.Peek())
				hm[roomID] = false
				st.hasMoreOlder.Set(hm)
			}
		})
	}()
}

func (st *chatStore) applyRoomMessages(roomID string, incoming []network.ChatMessage, total int, resetHasMore bool) {
	curMap := cloneMap(st.messagesByRoom.Peek())
	merged := mergeChatEntries(curMap[roomID], incoming)
	curMap[roomID] = merged
	st.messagesByRoom.Set(curMap)

	if resetHasMore || total > 0 {
		hm := cloneMap(st.hasMoreOlder.Peek())
		serverCount := 0
		for _, e := range merged {
			if e.state == chatStateSent {
				serverCount++
			}
		}
		if total > 0 {
			hm[roomID] = serverCount < total
		} else if resetHasMore {
			hm[roomID] = len(incoming) >= chatMessagePageSize
		}
		st.hasMoreOlder.Set(hm)
	}

	// Keep the room's summary preview in sync with the newest message.
	if len(merged) > 0 {
		last := merged[len(merged)-1].msg
		sums := cloneMap(st.summaries.Peek())
		sm := sums[roomID]
		if sm.LastMessage == nil || !last.CreatedAt.Before(sm.LastMessage.CreatedAt) {
			cp := last
			sm.LastMessage = &cp
			sums[roomID] = sm
			st.summaries.Set(sums)
		}
	}
}

func (st *chatStore) clearRoomUnread(roomID string) {
	sums := st.summaries.Peek()
	if cur, ok := sums[roomID]; ok && (cur.UnreadCount > 0 || cur.HasUnread) {
		next := cloneMap(sums)
		cur.UnreadCount = 0
		cur.HasUnread = false
		next[roomID] = cur
		st.summaries.Set(next)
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
	if roomID == "" || text == "" || st.cs == nil {
		return
	}

	if editing := st.editingMsg.Peek(); editing != nil {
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
				st.applyRoomMessages(roomID, []network.ChatMessage{updated}, 0, false)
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

	nonce := nextChatNonce()
	now := st.c.Now()
	if now.IsZero() {
		now = time.Now()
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
		CreatedAt:        now,
	}
	if mem, ok := st.myMemberByRoom.Peek()[roomID]; ok {
		cp := mem
		optimistic.SenderID = mem.ID
		optimistic.Sender = &cp
	} else if me := st.app.me.Peek(); me != nil {
		optimistic.Sender = &network.ChatMember{
			AccountID: me.ID,
			Account: &network.Account{
				ID:   me.ID,
				Name: me.Name,
				Nick: me.Nick,
			},
		}
	}

	curMap := cloneMap(st.messagesByRoom.Peek())
	curMap[roomID] = append(slices.Clone(curMap[roomID]), chatEntry{
		msg:   optimistic,
		state: chatStateSending,
	})
	st.messagesByRoom.Set(curMap)
	st.scrollToBottom(true)

	st.dispatchSend(roomID, nonce, text, replyID)
}

func (st *chatStore) retrySend(roomID, nonce string) {
	entries := st.messagesByRoom.Peek()[roomID]
	var text string
	var replyID *string
	found := false
	nextEntries := slices.Clone(entries)
	for i := range nextEntries {
		if nextEntries[i].msg.ClientMessageID == nonce {
			nextEntries[i].state = chatStateSending
			nextEntries[i].errText = ""
			text = nextEntries[i].msg.Content
			replyID = nextEntries[i].msg.RepliedMessageID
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
	st.dispatchSend(roomID, nonce, text, replyID)
}

func (st *chatStore) dispatchSend(roomID, nonce, text string, replyID *string) {
	go func() {
		var (
			sent network.ChatMessage
			err  error
		)
		if st.rich != nil {
			sent, err = st.rich.SendChatMessageWithOptions(st.ctx, roomID, network.SendChatMessageRequest{
				Content:          text,
				ClientMessageID:  nonce,
				Nonce:            nonce,
				RepliedMessageID: replyID,
			})
		} else {
			sent, err = st.cs.SendChatMessage(st.ctx, roomID, text)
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
						break
					}
				}
				curMap[roomID] = entries
				st.messagesByRoom.Set(curMap)
				showSnackbar(st.c, err.Error())
				return
			}
			if sent.ClientMessageID == "" {
				sent.ClientMessageID = nonce
			}
			if sent.ChatRoomID == "" && sent.RoomID == "" {
				sent.ChatRoomID = roomID
			}
			st.applyRoomMessages(roomID, []network.ChatMessage{sent}, 0, false)
			st.scrollToBottom(true)
		})
	}()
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

	go func() {
		err := st.rich.DeleteChatMessage(st.ctx, roomID, msgID)
		if st.ctx.Err() != nil {
			return
		}
		if err != nil {
			st.c.Post(func() {
				st.messagesByRoom.Set(prevMap)
				showSnackbar(st.c, err.Error())
			})
		}
	}()
}

func (st *chatStore) toggleReaction(roomID, msgID, symbol string) {
	if st.rich == nil || msgID == "" || symbol == "" {
		return
	}
	prevMap := st.messagesByRoom.Peek()
	curMap := cloneMap(prevMap)
	entries := slices.Clone(curMap[roomID])
	for i := range entries {
		if entries[i].msg.ID != msgID {
			continue
		}
		counts := cloneMap(entries[i].msg.ReactionsCount)
		made := cloneMap(entries[i].msg.ReactionsMade)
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
		entries[i].msg.ReactionsCount = counts
		entries[i].msg.ReactionsMade = made
		break
	}
	curMap[roomID] = entries
	st.messagesByRoom.Set(curMap)

	go func() {
		err := st.rich.ToggleChatReaction(st.ctx, roomID, msgID, symbol)
		if st.ctx.Err() != nil {
			return
		}
		if err != nil {
			st.c.Post(func() {
				st.messagesByRoom.Set(prevMap)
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
}

func (st *chatStore) toggleGroupCollapsed(key string) {
	next := cloneMap(st.collapsedGroups.Peek())
	if next[key] {
		delete(next, key)
	} else {
		next[key] = true
	}
	st.collapsedGroups.Set(next)
}

func (st *chatStore) scrollToBottom(animated bool) {
	maxY := st.msgScroll.MaxY()
	if maxY <= 0 {
		maxY = 1e6
	}
	if animated {
		st.msgScroll.ScrollTo(0, maxY, ui.Animation{Duration: 220 * time.Millisecond, Ease: ui.EaseOutCubic})
	} else {
		st.msgScroll.ScrollTo(0, maxY)
	}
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

func filterChatRooms(rooms []network.ChatRoom, tab int) []network.ChatRoom {
	if tab == chatFilterAll {
		return rooms
	}
	out := make([]network.ChatRoom, 0, len(rooms))
	for _, r := range rooms {
		if tab == chatFilterDirect && r.IsDirect() {
			out = append(out, r)
		} else if tab == chatFilterGroup && !r.IsDirect() {
			out = append(out, r)
		}
	}
	return out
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

func cloneMap[K comparable, V any](src map[K]V) map[K]V {
	dst := make(map[K]V, len(src))
	for k, v := range src {
		dst[k] = v
	}
	return dst
}
