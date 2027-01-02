package ui

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"solian/internal/e2ee"
	"solian/internal/network"

	"src.solsynth.dev/islandui/iuf/ui"
)

// ChatE2EESource is the optional interface for opting a chat room into
// Olm/Megolm end-to-end encryption. *network.Client implements it.
type ChatE2EESource interface {
	EnableChatRoomE2EE(ctx context.Context, roomID string) (network.ChatRoom, error)
}

type chatE2EEState struct {
	mu          sync.Mutex
	engine      *e2ee.Engine
	deviceID    string
	initialized bool
	initStarted bool
	keyWarning  *ui.Signal[string]
}

func newChatE2EEState() *chatE2EEState {
	return &chatE2EEState{
		keyWarning: ui.NewSignal(""),
	}
}

func (a *App) chatE2EEDBPath() string {
	if a == nil || a.session == nil || a.session.Path == "" {
		return ""
	}
	return filepath.Join(filepath.Dir(a.session.Path), "e2ee.db")
}

func (a *App) chatE2EEDeviceIDPath() string {
	if a == nil || a.session == nil || a.session.Path == "" {
		return ""
	}
	return filepath.Join(filepath.Dir(a.session.Path), "e2ee-device-id")
}

func loadOrCreateDeviceID(path string) string {
	if path != "" {
		if raw, err := os.ReadFile(path); err == nil {
			if id := strings.TrimSpace(string(raw)); id != "" {
				return id
			}
		}
	}
	buf := make([]byte, 8)
	_, _ = rand.Read(buf)
	id := "solian-" + hex.EncodeToString(buf)
	if path != "" {
		_ = os.MkdirAll(filepath.Dir(path), 0o700)
		_ = os.WriteFile(path, []byte(id), 0o600)
	}
	return id
}

func (st *chatStore) e2eeTransport() e2ee.Transport {
	if st.app != nil && st.app.session != nil {
		if t, ok := st.app.session.Source.(e2ee.Transport); ok {
			return t
		}
	}
	if t, ok := st.cs.(e2ee.Transport); ok {
		return t
	}
	return nil
}

// ensureE2EE lazily opens the local SQLite E2EE engine and kicks off key
// generation + upload in the background. Safe to call repeatedly.
func (st *chatStore) ensureE2EE() *e2ee.Engine {
	if st == nil || st.e2ee == nil {
		return nil
	}
	st.e2ee.mu.Lock()
	if st.e2ee.engine != nil {
		eng := st.e2ee.engine
		st.e2ee.mu.Unlock()
		return eng
	}
	st.e2ee.mu.Unlock()

	transport := st.e2eeTransport()
	myID := st.myAccountID()
	if transport == nil || myID == "" {
		return nil
	}
	st.e2ee.mu.Lock()
	if st.e2ee.engine != nil {
		eng := st.e2ee.engine
		st.e2ee.mu.Unlock()
		return eng
	}
	dbPath := ":memory:"
	devPath := ""
	if st.app != nil {
		if p := st.app.chatE2EEDBPath(); p != "" {
			dbPath = p
		}
		devPath = st.app.chatE2EEDeviceIDPath()
	}
	if st.e2ee.deviceID == "" {
		st.e2ee.deviceID = loadOrCreateDeviceID(devPath)
	}
	eng, err := e2ee.Open(e2ee.Config{
		UserID:    myID,
		DeviceID:  st.e2ee.deviceID,
		DBPath:    dbPath,
		Transport: transport,
		OnKeyChange: func(userID, deviceID string) {
			if st.ctx.Err() != nil {
				return
			}
			msg := fmt.Sprintf("Device key changed for %s (%s). Encryption paused until verified.", userID, deviceID)
			st.c.Post(func() {
				st.e2ee.keyWarning.Set(msg)
				showSnackbar(st.c, msg)
			})
		},
	})
	if err != nil {
		st.e2ee.mu.Unlock()
		return nil
	}
	st.e2ee.engine = eng
	startInit := !st.e2ee.initStarted
	st.e2ee.initStarted = true
	st.e2ee.mu.Unlock()

	if startInit {
		go func() {
			if err := eng.Initialize(st.ctx); err != nil {
				return
			}
			st.e2ee.mu.Lock()
			st.e2ee.initialized = true
			st.e2ee.mu.Unlock()
			st.syncPendingToDevice(eng)
		}()
	}
	return eng
}

func (st *chatStore) closeE2EE() {
	if st == nil || st.e2ee == nil {
		return
	}
	st.e2ee.mu.Lock()
	eng := st.e2ee.engine
	st.e2ee.engine = nil
	st.e2ee.mu.Unlock()
	if eng != nil {
		_ = eng.Close()
	}
}

func (st *chatStore) syncPendingToDevice(eng *e2ee.Engine) {
	if eng == nil || st.ctx.Err() != nil {
		return
	}
	flushed, err := eng.SyncPendingToDevice(st.ctx)
	if err != nil || len(flushed) == 0 {
		return
	}
	st.c.Post(func() {
		st.redecryptQueuedMessages(eng, flushed)
	})
}

func (st *chatStore) handleE2EEToDevicePacket(pkt network.WSPacket) {
	eng := st.ensureE2EE()
	if eng == nil {
		return
	}
	var env network.ToDeviceEnvelope
	if err := json.Unmarshal(pkt.Data, &env); err != nil {
		return
	}
	go func() {
		flushed, err := eng.HandleToDevice(st.ctx, env)
		if err != nil {
			return
		}
		if env.ID != "" {
			if t := st.e2eeTransport(); t != nil {
				_ = t.AckToDevice(st.ctx, eng.DeviceID(), []string{env.ID})
			}
		}
		if len(flushed) > 0 && st.ctx.Err() == nil {
			st.c.Post(func() {
				st.redecryptQueuedMessages(eng, flushed)
			})
		}
	}()
}

func (st *chatStore) handleE2EEMembershipEvent(roomID, eventType string) {
	room := st.roomByIDPeek(roomID)
	if room == nil || !room.IsE2EE() {
		return
	}
	eng := st.ensureE2EE()
	if eng == nil {
		return
	}
	groupID := room.E2EEGroupID()
	switch eventType {
	case "system.e2ee.membership_changed", "system.member.left", "system.member.kicked":
		_ = eng.HandleMemberRemoved(groupID)
	case "system.member.joined":
		_ = eng.HandleMemberAdded(groupID)
	}
}

func (st *chatStore) roomByIDPeek(id string) *network.ChatRoom {
	return st.roomByID(id)
}

func (st *chatStore) roomMemberAccountIDs(room *network.ChatRoom) []string {
	if room == nil {
		return nil
	}
	out := make([]string, 0, len(room.Members))
	for _, m := range room.Members {
		if strings.TrimSpace(m.AccountID) != "" {
			out = append(out, m.AccountID)
		}
	}
	return out
}

// encryptOutgoingChat encrypts plaintext with Megolm when room has E2EE
// enabled. Returns (nil, nil) for plaintext rooms.
func (st *chatStore) encryptOutgoingChat(ctx context.Context, roomID, plaintext string) (*network.ChatEncryptionMeta, error) {
	room := st.roomByIDPeek(roomID)
	if room == nil || !room.IsE2EE() {
		return nil, nil
	}
	eng := st.ensureE2EE()
	if eng == nil {
		return nil, errors.New("E2EE engine is not ready yet")
	}
	// Ensure our keys are uploaded before trying to send.
	st.e2ee.mu.Lock()
	inited := st.e2ee.initialized
	st.e2ee.mu.Unlock()
	if !inited {
		if err := eng.Initialize(ctx); err != nil {
			return nil, fmt.Errorf("E2EE key upload failed: %w", err)
		}
		st.e2ee.mu.Lock()
		st.e2ee.initialized = true
		st.e2ee.mu.Unlock()
	}

	env, err := eng.EncryptGroupMessage(ctx, room.E2EEGroupID(), st.roomMemberAccountIDs(room), []byte(plaintext))
	if err != nil {
		return nil, err
	}
	ctRaw, err := base64.RawStdEncoding.DecodeString(env.Ciphertext)
	if err != nil {
		return nil, err
	}
	return &network.ChatEncryptionMeta{
		Ciphertext:     ctRaw,
		Scheme:         network.ChatEncryptionSchemeMegolm,
		GroupID:        env.GroupID,
		SenderUserID:   env.SenderUserID,
		SenderDeviceID: env.SenderDeviceID,
		SessionID:      env.SessionID,
		Timestamp:      env.Timestamp,
	}, nil
}

// decryptChatMessages decrypts any Megolm-encrypted messages in-place before
// storing/rendering them. Safe to call on plaintext rooms or mixed lists.
func (st *chatStore) decryptChatMessages(roomID string, msgs []network.ChatMessage) []network.ChatMessage {
	if len(msgs) == 0 {
		return msgs
	}
	needsDecrypt := false
	for _, m := range msgs {
		if m.IsEncrypted && m.EncryptionMeta != nil && m.EncryptionMeta.Scheme == network.ChatEncryptionSchemeMegolm {
			needsDecrypt = true
			break
		}
	}
	if !needsDecrypt {
		return msgs
	}
	eng := st.ensureE2EE()
	if eng == nil {
		return msgs
	}
	room := st.roomByIDPeek(roomID)
	groupID := "room:" + roomID
	if room != nil {
		groupID = room.E2EEGroupID()
	}
	out := make([]network.ChatMessage, len(msgs))
	copy(out, msgs)
	for i := range out {
		m := &out[i]
		if !m.IsEncrypted || m.EncryptionMeta == nil || m.EncryptionMeta.Scheme != network.ChatEncryptionSchemeMegolm {
			continue
		}
		if strings.TrimSpace(m.Content) != "" {
			continue
		}
		env := network.GroupMessageEnvelope{
			GroupID:        m.EncryptionMeta.GroupID,
			SenderUserID:   m.EncryptionMeta.SenderUserID,
			SenderDeviceID: m.EncryptionMeta.SenderDeviceID,
			SessionID:      m.EncryptionMeta.SessionID,
			Ciphertext:     base64.RawStdEncoding.EncodeToString(m.EncryptionMeta.Ciphertext),
			Timestamp:      m.EncryptionMeta.Timestamp,
		}
		if env.GroupID == "" {
			env.GroupID = groupID
		}
		if pt, err := eng.DecryptGroupMessage(st.ctx, env); err == nil {
			m.Content = string(pt)
		}
	}
	return out
}

func (st *chatStore) redecryptQueuedMessages(eng *e2ee.Engine, flushed []network.GroupMessageEnvelope) {
	if len(flushed) == 0 || eng == nil {
		return
	}
	// Map sessionID+ciphertext -> room update across currently loaded windows.
	curMap := cloneMap(st.messagesByRoom.Peek())
	changed := false
	for roomID, entries := range curMap {
		roomChanged := false
		nextEntries := make([]chatEntry, len(entries))
		copy(nextEntries, entries)
		for i := range nextEntries {
			m := &nextEntries[i].msg
			if !m.IsEncrypted || m.EncryptionMeta == nil || strings.TrimSpace(m.Content) != "" {
				continue
			}
			ctB64 := base64.RawStdEncoding.EncodeToString(m.EncryptionMeta.Ciphertext)
			for _, env := range flushed {
				if env.SessionID == m.EncryptionMeta.SessionID && env.Ciphertext == ctB64 {
					if pt, err := eng.DecryptGroupMessage(st.ctx, env); err == nil {
						m.Content = string(pt)
						roomChanged = true
						changed = true
					}
					break
				}
			}
		}
		if roomChanged {
			curMap[roomID] = nextEntries
		}
	}
	if changed {
		st.messagesByRoom.Set(curMap)
		st.markCacheDirty()
	}
}

// enableRoomE2EE opts a chat room into Olm/Megolm end-to-end encryption.
func (a *App) enableRoomE2EE(st *chatStore, room network.ChatRoom) {
	c := ui.Current()
	src, ok := a.session.Source.(ChatE2EESource)
	if !ok {
		showSnackbar(c, "End-to-end encryption is unavailable on this connection.")
		return
	}
	go func() {
		updated, err := src.EnableChatRoomE2EE(context.Background(), room.ID)
		c.Post(func() {
			if err != nil {
				showSnackbar(c, err.Error())
				return
			}
			st.replaceRoom(updated)
			st.detailRoom.Set(&updated)
			st.ensureE2EE()
			showSnackbar(c, "End-to-end encryption enabled (Olm/Megolm).")
		})
	}()
}
