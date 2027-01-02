package ui

import (
	"context"
	"fmt"
	"sync"
	"testing"

	"solian/internal/e2ee"
	"solian/internal/network"

	"src.solsynth.dev/islandui/iuf/ui"
)

// inMemE2EEHub implements e2ee.Transport and ChatE2EESource for end-to-end
// chat encryption tests without hitting the network.
type inMemE2EEHub struct {
	mu         sync.Mutex
	deviceKeys map[string]map[string]network.DeviceKeys
	otks       map[string][]network.OneTimeKey
	mailboxes  map[string][]network.ToDeviceEnvelope
	nextID     int
	enabled    map[string]bool
	lastSent   network.SendChatMessageRequest
}

func newInMemE2EEHub() *inMemE2EEHub {
	return &inMemE2EEHub{
		deviceKeys: map[string]map[string]network.DeviceKeys{},
		otks:       map[string][]network.OneTimeKey{},
		mailboxes:  map[string][]network.ToDeviceEnvelope{},
		enabled:    map[string]bool{},
	}
}

type hubClient struct {
	hub      *inMemE2EEHub
	userID   string
	deviceID string
}

func (h *inMemE2EEHub) client(userID, deviceID string) *hubClient {
	return &hubClient{hub: h, userID: userID, deviceID: deviceID}
}

func (c *hubClient) UploadE2EEKeys(_ context.Context, req network.KeysUploadRequest) (network.KeysUploadResponse, error) {
	c.hub.mu.Lock()
	defer c.hub.mu.Unlock()
	if req.DeviceKeys != nil {
		if c.hub.deviceKeys[c.userID] == nil {
			c.hub.deviceKeys[c.userID] = map[string]network.DeviceKeys{}
		}
		c.hub.deviceKeys[c.userID][c.deviceID] = *req.DeviceKeys
	}
	k := c.userID + "\x00" + c.deviceID
	c.hub.otks[k] = append(c.hub.otks[k], req.OneTimeKeys...)
	n := len(c.hub.otks[k])
	return network.KeysUploadResponse{DeviceID: c.deviceID, OneTimeKeyCount: n, NeedsMoreKeys: n < network.E2EEOTKLowThreshold}, nil
}

func (c *hubClient) QueryE2EEKeys(_ context.Context, userIDs []string) (network.KeysQueryResponse, error) {
	c.hub.mu.Lock()
	defer c.hub.mu.Unlock()
	out := network.KeysQueryResponse{DeviceKeys: map[string]map[string]network.DeviceKeys{}}
	for _, uid := range userIDs {
		if devs, ok := c.hub.deviceKeys[uid]; ok {
			cp := make(map[string]network.DeviceKeys, len(devs))
			for did, dk := range devs {
				cp[did] = dk
			}
			out.DeviceKeys[uid] = cp
		}
	}
	return out, nil
}

func (c *hubClient) ClaimE2EEKeys(_ context.Context, targets []network.KeyClaimTarget) (network.KeysClaimResponse, error) {
	c.hub.mu.Lock()
	defer c.hub.mu.Unlock()
	var resp network.KeysClaimResponse
	for _, target := range targets {
		dk, ok := c.hub.deviceKeys[target.UserID][target.DeviceID]
		if !ok {
			resp.Missing = append(resp.Missing, target)
			continue
		}
		k := target.UserID + "\x00" + target.DeviceID
		if len(c.hub.otks[k]) == 0 {
			resp.Missing = append(resp.Missing, target)
			continue
		}
		otk := c.hub.otks[k][0]
		c.hub.otks[k] = c.hub.otks[k][1:]
		resp.Claimed = append(resp.Claimed, network.ClaimedOneTimeKey{
			UserID:                target.UserID,
			DeviceID:              target.DeviceID,
			Curve25519IdentityKey: dk.Curve25519IdentityKey,
			Ed25519SigningKey:     dk.Ed25519SigningKey,
			OneTimeKey:            otk,
		})
	}
	return resp, nil
}

func (c *hubClient) SendToDevice(_ context.Context, envelopes []network.ToDeviceEnvelope) (network.ToDeviceSendResponse, error) {
	c.hub.mu.Lock()
	defer c.hub.mu.Unlock()
	out := make([]network.ToDeviceEnvelope, 0, len(envelopes))
	for _, env := range envelopes {
		c.hub.nextID++
		env.ID = fmt.Sprintf("td-%d", c.hub.nextID)
		env.SenderUserID = c.userID
		k := env.RecipientUserID + "\x00" + env.RecipientDeviceID
		c.hub.mailboxes[k] = append(c.hub.mailboxes[k], env)
		out = append(out, env)
	}
	return network.ToDeviceSendResponse{Envelopes: out}, nil
}

func (c *hubClient) PollPendingToDevice(_ context.Context, deviceID string, take int) ([]network.ToDeviceEnvelope, error) {
	c.hub.mu.Lock()
	defer c.hub.mu.Unlock()
	k := c.userID + "\x00" + deviceID
	mb := c.hub.mailboxes[k]
	if take > 0 && len(mb) > take {
		mb = mb[:take]
	}
	cp := make([]network.ToDeviceEnvelope, len(mb))
	copy(cp, mb)
	return cp, nil
}

func (c *hubClient) AckToDevice(_ context.Context, deviceID string, envelopeIDs []string) error {
	c.hub.mu.Lock()
	defer c.hub.mu.Unlock()
	ack := map[string]bool{}
	for _, id := range envelopeIDs {
		ack[id] = true
	}
	k := c.userID + "\x00" + deviceID
	var kept []network.ToDeviceEnvelope
	for _, env := range c.hub.mailboxes[k] {
		if !ack[env.ID] {
			kept = append(kept, env)
		}
	}
	c.hub.mailboxes[k] = kept
	return nil
}

func TestChatE2EEWireEncryptionAndDecryption(t *testing.T) {
	ctx := context.Background()
	hub := newInMemE2EEHub()

	aliceEng, err := e2ee.Open(e2ee.Config{
		UserID:    "alice",
		DeviceID:  "alice-dev",
		DBPath:    ":memory:",
		Transport: hub.client("alice", "alice-dev"),
	})
	if err != nil {
		t.Fatal(err)
	}
	defer aliceEng.Close()
	if err := aliceEng.Initialize(ctx); err != nil {
		t.Fatal(err)
	}

	bobEng, err := e2ee.Open(e2ee.Config{
		UserID:    "bob",
		DeviceID:  "bob-dev",
		DBPath:    ":memory:",
		Transport: hub.client("bob", "bob-dev"),
	})
	if err != nil {
		t.Fatal(err)
	}
	defer bobEng.Close()
	if err := bobEng.Initialize(ctx); err != nil {
		t.Fatal(err)
	}

	room := network.ChatRoom{
		ID:             "r1",
		Name:           "Private",
		EncryptionMode: network.ChatEncryptionE2eeMegolm,
		Members: []network.ChatMember{
			{AccountID: "alice"},
			{AccountID: "bob"},
		},
	}

	aliceStore := &chatStore{
		ctx:   ctx,
		e2ee:  &chatE2EEState{engine: aliceEng, deviceID: "alice-dev", initialized: true},
		rooms: ui.NewSignalFunc([]network.ChatRoom{room}, nil),
	}
	bobStore := &chatStore{
		ctx:   ctx,
		e2ee:  &chatE2EEState{engine: bobEng, deviceID: "bob-dev", initialized: true},
		rooms: ui.NewSignalFunc([]network.ChatRoom{room}, nil),
	}

	meta, err := aliceStore.encryptOutgoingChat(ctx, "r1", "hello secret chat")
	if err != nil {
		t.Fatalf("encryptOutgoingChat: %v", err)
	}
	if meta == nil || meta.Scheme != network.ChatEncryptionSchemeMegolm || meta.SessionID == "" || len(meta.Ciphertext) == 0 {
		t.Fatalf("unexpected encryption_meta: %+v", meta)
	}

	// Simulate server storing ciphertext only (empty Content) and delivering to Bob.
	wireMsg := network.ChatMessage{
		ID:             "m1",
		ChatRoomID:     "r1",
		Content:        "",
		IsEncrypted:    true,
		EncryptionMeta: meta,
	}
	if _, err := bobEng.SyncPendingToDevice(ctx); err != nil {
		t.Fatalf("bob sync to-device: %v", err)
	}
	decrypted := bobStore.decryptChatMessages("r1", []network.ChatMessage{wireMsg})
	if decrypted[0].Content != "hello secret chat" {
		t.Fatalf("bob decrypted = %q, want %q", decrypted[0].Content, "hello secret chat")
	}
	// Alice can also decrypt her own wire message from her local inbound copy.
	aliceDecrypted := aliceStore.decryptChatMessages("r1", []network.ChatMessage{wireMsg})
	if aliceDecrypted[0].Content != "hello secret chat" {
		t.Fatalf("alice self-decrypted = %q, want %q", aliceDecrypted[0].Content, "hello secret chat")
	}
}
