package ui

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"

	"solian/internal/network"
)

const (
	// chatCacheVersion guards the on-disk snapshot layout.
	chatCacheVersion = 1
	// chatCacheFresh bounds how long a cached room list or message page is
	// served without a background refresh. Fresh cache is served without any
	// request; stale cache stays on screen while a quiet refresh runs.
	chatCacheFresh = 30 * time.Second
	// chatCacheSaveDelay coalesces bursts of WS/message updates into one
	// snapshot write.
	chatCacheSaveDelay = 500 * time.Millisecond
)

// chatCacheFile is the chat snapshot kept beside the session so the room
// list, summaries and loaded timelines remain available offline and across
// tab switches/restarts.
type chatCacheFile struct {
	Version int    `json:"version"`
	SavedAt string `json:"saved_at,omitempty"`

	AccountID string `json:"account_id,omitempty"`
	Server    string `json:"server,omitempty"`

	RoomsFetchedAt     time.Time            `json:"rooms_fetched_at,omitempty"`
	SummariesFetchedAt time.Time            `json:"summaries_fetched_at,omitempty"`
	MessagesFetchedAt  map[string]time.Time `json:"messages_fetched_at,omitempty"`

	Rooms     []network.ChatRoom             `json:"rooms,omitempty"`
	Groups    []network.ChatGroup            `json:"groups,omitempty"`
	Summaries map[string]network.ChatSummary `json:"summaries,omitempty"`

	// Messages is only read to migrate snapshots written before messages
	// moved into the SQLite store; new snapshots never carry message bodies.
	Messages map[string][]network.ChatMessage `json:"messages,omitempty"`

	HasMoreOlder    map[string]bool                 `json:"has_more_older,omitempty"`
	ReadReceipts    map[string]map[string]time.Time `json:"read_receipts,omitempty"`
	MyMembers       map[string]network.ChatMember   `json:"my_members,omitempty"`
	PinnedRoomIDs   map[string]bool                 `json:"pinned_room_ids,omitempty"`
	CollapsedGroups map[string]bool                 `json:"collapsed_groups,omitempty"`
}

func (a *App) chatCachePath() string {
	if a == nil || a.session == nil || a.session.Path == "" {
		return ""
	}
	return filepath.Join(filepath.Dir(a.session.Path), "chat-cache.json")
}

// chatDBPath is the SQLite message store kept beside the session snapshot.
// Empty when persistence is disabled (tests, guest runs): the chat keeps its
// messages in memory unbounded then.
func (a *App) chatDBPath() string {
	if a == nil || a.session == nil || a.session.Path == "" {
		return ""
	}
	return filepath.Join(filepath.Dir(a.session.Path), "chat-messages.db")
}

// removeChatMessageStore deletes the SQLite message store and its WAL files.
func removeChatMessageStore(path string) {
	if path == "" {
		return
	}
	for _, suffix := range []string{"", "-wal", "-shm"} {
		_ = os.Remove(path + suffix)
	}
}

func loadChatCache(path string) (chatCacheFile, bool) {
	if path == "" {
		return chatCacheFile{}, false
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return chatCacheFile{}, false
	}
	var cache chatCacheFile
	if err := json.Unmarshal(raw, &cache); err != nil {
		return chatCacheFile{}, false
	}
	if cache.Version != chatCacheVersion {
		return chatCacheFile{}, false
	}
	return cache, true
}

func removeChatCacheFile(path string) {
	if path == "" {
		return
	}
	_ = os.Remove(path)
	_ = os.Remove(path + ".tmp")
}

func writeChatCacheFile(path string, raw []byte) error {
	if path == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func (st *chatStore) cacheServer() string {
	if st.app == nil || st.app.session == nil {
		return ""
	}
	return st.app.session.Server
}

// snapshotCache gathers the persistable chat state. It runs on the main
// thread so maps/slices are cloned for the writer goroutine.
func (st *chatStore) snapshotCache() *chatCacheFile {
	cache := &chatCacheFile{
		Version:            chatCacheVersion,
		SavedAt:            st.now().Format(time.RFC3339Nano),
		AccountID:          st.myAccountIDPeek(),
		Server:             st.cacheServer(),
		RoomsFetchedAt:     st.roomsFetchedAt,
		SummariesFetchedAt: st.summariesFetchedAt,
		Rooms:              append([]network.ChatRoom(nil), st.rooms.Peek()...),
		Groups:             append([]network.ChatGroup(nil), st.groups.Peek()...),
		Summaries:          cloneMap(st.summaries.Peek()),
		HasMoreOlder:       cloneMap(st.hasMoreOlder.Peek()),
		PinnedRoomIDs:      cloneMap(st.pinnedRoomIDs.Peek()),
		CollapsedGroups:    cloneMap(st.collapsedGroups.Peek()),
	}
	if len(st.messagesFetchedAt) > 0 {
		cache.MessagesFetchedAt = cloneMap(st.messagesFetchedAt)
	}
	if reads := st.readReceiptsByRoom.Peek(); len(reads) > 0 {
		cache.ReadReceipts = make(map[string]map[string]time.Time, len(reads))
		for roomID, members := range reads {
			cache.ReadReceipts[roomID] = cloneMap(members)
		}
	}
	if members := st.myMemberByRoom.Peek(); len(members) > 0 {
		cache.MyMembers = cloneMap(members)
	}
	return cache
}

// markCacheDirty schedules a debounced snapshot write. It is a no-op when
// persistence is disabled (no session path, e.g. tests).
func (st *chatStore) markCacheDirty() {
	if st == nil || st.cachePath == "" || st.closed.Load() {
		return
	}
	st.cacheDirty = true
	if st.cacheTimer != nil {
		return
	}
	c := st.c
	if c == nil {
		return
	}
	st.cacheTimer = time.AfterFunc(chatCacheSaveDelay, func() {
		if st.closed.Load() {
			return
		}
		c.Post(func() {
			if st.closed.Load() {
				return
			}
			st.cacheTimer = nil
			if !st.cacheDirty {
				return
			}
			st.cacheDirty = false
			st.persistSnapshot(st.snapshotCache(), false)
		})
	})
}

func (st *chatStore) flushCacheSync() {
	if st == nil || st.cachePath == "" || !st.cacheDirty {
		return
	}
	if st.cacheTimer != nil {
		st.cacheTimer.Stop()
		st.cacheTimer = nil
	}
	st.cacheDirty = false
	st.persistSnapshot(st.snapshotCache(), true)
}

// persistSnapshot writes cache asynchronously (or synchronously on close),
// dropping stale snapshots when a newer write has already landed.
func (st *chatStore) persistSnapshot(cache *chatCacheFile, syncWrite bool) {
	if st.cachePath == "" || cache == nil {
		return
	}
	path := st.cachePath
	st.cacheMu.Lock()
	st.cacheSeq++
	seq := st.cacheSeq
	st.cacheMu.Unlock()

	write := func() {
		raw, err := json.Marshal(cache)
		if err != nil {
			return
		}
		st.cacheMu.Lock()
		defer st.cacheMu.Unlock()
		if st.cacheDiscard.Load() || seq < st.cacheWrittenSeq {
			return
		}
		if err := writeChatCacheFile(path, raw); err != nil {
			return
		}
		st.cacheWrittenSeq = seq
	}
	if syncWrite {
		write()
		return
	}
	go write()
}

// cacheFresh reports whether a fetch timestamp is still inside chatCacheFresh.
func cacheFresh(at, now time.Time) bool {
	if at.IsZero() {
		return false
	}
	return now.Sub(at) < chatCacheFresh
}

func (st *chatStore) roomsCacheFresh() bool {
	return cacheFresh(st.roomsFetchedAt, st.now())
}

func (st *chatStore) roomMessagesFresh(roomID string) bool {
	if len(st.messagesByRoom.Peek()[roomID]) == 0 {
		return false
	}
	return cacheFresh(st.messagesFetchedAt[roomID], st.now())
}
