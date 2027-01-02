package e2ee

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"solian/internal/network"
)

// memServer is a zero-knowledge in-memory relay implementing Transport for unit tests.
type memServer struct {
	mu           sync.Mutex
	deviceKeys   map[string]map[string]network.DeviceKeys
	otks         map[string][]network.OneTimeKey // key: user\x00device
	fallbacks    map[string]network.OneTimeKey
	mailboxes    map[string][]network.ToDeviceEnvelope
	nextEnvID    int
	autoReplTest bool
}

func newMemServer() *memServer {
	return &memServer{
		deviceKeys: map[string]map[string]network.DeviceKeys{},
		otks:       map[string][]network.OneTimeKey{},
		fallbacks:  map[string]network.OneTimeKey{},
		mailboxes:  map[string][]network.ToDeviceEnvelope{},
	}
}

type memTransport struct {
	srv      *memServer
	userID   string
	deviceID string
}

func (s *memServer) transportFor(userID, deviceID string) *memTransport {
	return &memTransport{srv: s, userID: userID, deviceID: deviceID}
}

func (t *memTransport) UploadE2EEKeys(_ context.Context, req network.KeysUploadRequest) (network.KeysUploadResponse, error) {
	t.srv.mu.Lock()
	defer t.srv.mu.Unlock()
	if req.DeviceKeys != nil {
		if t.srv.deviceKeys[t.userID] == nil {
			t.srv.deviceKeys[t.userID] = map[string]network.DeviceKeys{}
		}
		t.srv.deviceKeys[t.userID][t.deviceID] = *req.DeviceKeys
	}
	key := deviceMapKey(t.userID, t.deviceID)
	t.srv.otks[key] = append(t.srv.otks[key], req.OneTimeKeys...)
	if req.FallbackKey != nil {
		t.srv.fallbacks[key] = *req.FallbackKey
	}
	count := len(t.srv.otks[key])
	_, hasFK := t.srv.fallbacks[key]
	return network.KeysUploadResponse{
		DeviceID:        t.deviceID,
		OneTimeKeyCount: count,
		HasFallbackKey:  hasFK,
		NeedsMoreKeys:   count < network.E2EEOTKLowThreshold,
	}, nil
}

func (t *memTransport) QueryE2EEKeys(_ context.Context, userIDs []string) (network.KeysQueryResponse, error) {
	t.srv.mu.Lock()
	defer t.srv.mu.Unlock()
	out := network.KeysQueryResponse{DeviceKeys: map[string]map[string]network.DeviceKeys{}}
	for _, uid := range userIDs {
		if devs, ok := t.srv.deviceKeys[uid]; ok {
			cp := make(map[string]network.DeviceKeys, len(devs))
			for did, dk := range devs {
				cp[did] = dk
			}
			out.DeviceKeys[uid] = cp
		}
	}
	return out, nil
}

func (t *memTransport) ClaimE2EEKeys(_ context.Context, targets []network.KeyClaimTarget) (network.KeysClaimResponse, error) {
	t.srv.mu.Lock()
	defer t.srv.mu.Unlock()
	var resp network.KeysClaimResponse
	for _, target := range targets {
		dk, ok := t.srv.deviceKeys[target.UserID][target.DeviceID]
		if !ok {
			resp.Missing = append(resp.Missing, target)
			continue
		}
		key := deviceMapKey(target.UserID, target.DeviceID)
		if len(t.srv.otks[key]) > 0 {
			otk := t.srv.otks[key][0]
			t.srv.otks[key] = t.srv.otks[key][1:]
			resp.Claimed = append(resp.Claimed, network.ClaimedOneTimeKey{
				UserID:                target.UserID,
				DeviceID:              target.DeviceID,
				Curve25519IdentityKey: dk.Curve25519IdentityKey,
				Ed25519SigningKey:     dk.Ed25519SigningKey,
				OneTimeKey:            otk,
				IsFallback:            false,
			})
			continue
		}
		if fk, ok := t.srv.fallbacks[key]; ok {
			resp.Claimed = append(resp.Claimed, network.ClaimedOneTimeKey{
				UserID:                target.UserID,
				DeviceID:              target.DeviceID,
				Curve25519IdentityKey: dk.Curve25519IdentityKey,
				Ed25519SigningKey:     dk.Ed25519SigningKey,
				OneTimeKey:            fk,
				IsFallback:            true,
			})
			continue
		}
		resp.Missing = append(resp.Missing, target)
	}
	return resp, nil
}

func (t *memTransport) SendToDevice(_ context.Context, envelopes []network.ToDeviceEnvelope) (network.ToDeviceSendResponse, error) {
	t.srv.mu.Lock()
	defer t.srv.mu.Unlock()
	out := make([]network.ToDeviceEnvelope, 0, len(envelopes))
	for _, env := range envelopes {
		t.srv.nextEnvID++
		env.ID = fmt.Sprintf("env-%d", t.srv.nextEnvID)
		env.SenderUserID = t.userID
		key := deviceMapKey(env.RecipientUserID, env.RecipientDeviceID)
		t.srv.mailboxes[key] = append(t.srv.mailboxes[key], env)
		out = append(out, env)
	}
	return network.ToDeviceSendResponse{Envelopes: out}, nil
}

func (t *memTransport) PollPendingToDevice(_ context.Context, deviceID string, take int) ([]network.ToDeviceEnvelope, error) {
	t.srv.mu.Lock()
	defer t.srv.mu.Unlock()
	key := deviceMapKey(t.userID, deviceID)
	mb := t.srv.mailboxes[key]
	if take > 0 && len(mb) > take {
		mb = mb[:take]
	}
	cp := make([]network.ToDeviceEnvelope, len(mb))
	copy(cp, mb)
	return cp, nil
}

func (t *memTransport) AckToDevice(_ context.Context, deviceID string, envelopeIDs []string) error {
	t.srv.mu.Lock()
	defer t.srv.mu.Unlock()
	ack := make(map[string]bool, len(envelopeIDs))
	for _, id := range envelopeIDs {
		ack[id] = true
	}
	key := deviceMapKey(t.userID, deviceID)
	var kept []network.ToDeviceEnvelope
	for _, env := range t.srv.mailboxes[key] {
		if !ack[env.ID] {
			kept = append(kept, env)
		}
	}
	t.srv.mailboxes[key] = kept
	return nil
}

func openTestClient(t *testing.T, srv *memServer, userID, deviceID, dbPath string) *Engine {
	t.Helper()
	e, err := Open(Config{
		UserID:    userID,
		DeviceID:  deviceID,
		DBPath:    dbPath,
		Transport: srv.transportFor(userID, deviceID),
	})
	if err != nil {
		t.Fatalf("open %s/%s: %v", userID, deviceID, err)
	}
	if err := e.Initialize(context.Background()); err != nil {
		t.Fatalf("init %s/%s: %v", userID, deviceID, err)
	}
	return e
}

// Milestone 1: Two Go clients exchange OTKs, establish an Olm session, share a
// Megolm key, and decrypt 50 group messages (including out-of-order delivery).
func TestTwoClientsFiftyMessagesOutOfOrder(t *testing.T) {
	ctx := context.Background()
	srv := newMemServer()
	alice := openTestClient(t, srv, "alice", "alice-1", ":memory:")
	defer alice.Close()
	bob := openTestClient(t, srv, "bob", "bob-1", ":memory:")
	defer bob.Close()

	const n = 50
	envs := make([]network.GroupMessageEnvelope, n)
	for i := 0; i < n; i++ {
		msg := fmt.Sprintf("secret message #%02d", i)
		env, err := alice.EncryptGroupMessage(ctx, "room:alpha", []string{"alice", "bob"}, []byte(msg))
		if err != nil {
			t.Fatalf("encrypt #%d: %v", i, err)
		}
		envs[i] = env
	}

	// Deliver Olm session share to Bob.
	if _, err := bob.SyncPendingToDevice(ctx); err != nil {
		t.Fatalf("bob sync to-device: %v", err)
	}

	// Shuffle delivery order deterministically to verify out-of-order Megolm decryption.
	order := rand.Perm(n)
	for _, idx := range order {
		pt, err := bob.DecryptGroupMessage(ctx, envs[idx])
		if err != nil {
			t.Fatalf("bob decrypt #%d: %v", idx, err)
		}
		want := fmt.Sprintf("secret message #%02d", idx)
		if string(pt) != want {
			t.Fatalf("msg #%d = %q, want %q", idx, pt, want)
		}
	}
}

// Milestone 3: Removed 3rd client can decrypt messages sent prior to removal,
// and fails to decrypt messages sent after removal.
func TestMembershipRemovalRotation(t *testing.T) {
	ctx := context.Background()
	srv := newMemServer()
	alice := openTestClient(t, srv, "alice", "alice-1", ":memory:")
	defer alice.Close()
	bob := openTestClient(t, srv, "bob", "bob-1", ":memory:")
	defer bob.Close()
	carol := openTestClient(t, srv, "carol", "carol-1", ":memory:")
	defer carol.Close()

	beforeEnv, err := alice.EncryptGroupMessage(ctx, "room:team", []string{"alice", "bob", "carol"}, []byte("before removal"))
	if err != nil {
		t.Fatalf("encrypt before: %v", err)
	}
	if _, err := bob.SyncPendingToDevice(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := carol.SyncPendingToDevice(ctx); err != nil {
		t.Fatal(err)
	}

	// Both Bob and Carol decrypt pre-removal message.
	if pt, err := bob.DecryptGroupMessage(ctx, beforeEnv); err != nil || string(pt) != "before removal" {
		t.Fatalf("bob before = %q, err=%v", pt, err)
	}
	if pt, err := carol.DecryptGroupMessage(ctx, beforeEnv); err != nil || string(pt) != "before removal" {
		t.Fatalf("carol before = %q, err=%v", pt, err)
	}

	// Remove Carol -> mandatory rotation.
	if err := alice.HandleMemberRemoved("room:team"); err != nil {
		t.Fatalf("handle member removed: %v", err)
	}
	afterEnv, err := alice.EncryptGroupMessage(ctx, "room:team", []string{"alice", "bob"}, []byte("after removal"))
	if err != nil {
		t.Fatalf("encrypt after: %v", err)
	}
	if afterEnv.SessionID == beforeEnv.SessionID {
		t.Fatal("expected new Megolm session ID after member removal")
	}
	if _, err := bob.SyncPendingToDevice(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := carol.SyncPendingToDevice(ctx); err != nil {
		t.Fatal(err)
	}

	// Bob decrypts post-removal message.
	if pt, err := bob.DecryptGroupMessage(ctx, afterEnv); err != nil || string(pt) != "after removal" {
		t.Fatalf("bob after = %q, err=%v", pt, err)
	}
	// Carol MUST fail to decrypt post-removal message.
	if _, err := carol.DecryptGroupMessage(ctx, afterEnv); !errors.Is(err, ErrSessionMissing) {
		t.Fatalf("carol should fail to decrypt post-removal message, got err=%v", err)
	}
}

// Milestone 4: Restart a client mid-conversation, reload pickled SQLite state,
// and verify seamless send/receive continuity without ratchet desync.
func TestRestartPersistenceMidConversation(t *testing.T) {
	ctx := context.Background()
	srv := newMemServer()
	dir := t.TempDir()
	aliceDB := filepath.Join(dir, "alice.db")
	bobDB := filepath.Join(dir, "bob.db")

	alice := openTestClient(t, srv, "alice", "alice-1", aliceDB)
	bob := openTestClient(t, srv, "bob", "bob-1", bobDB)

	env1, err := alice.EncryptGroupMessage(ctx, "room:persist", []string{"alice", "bob"}, []byte("msg before restart"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := bob.SyncPendingToDevice(ctx); err != nil {
		t.Fatal(err)
	}
	if pt, err := bob.DecryptGroupMessage(ctx, env1); err != nil || string(pt) != "msg before restart" {
		t.Fatalf("bob msg1 = %q, err=%v", pt, err)
	}

	// Restart BOTH clients from disk.
	_ = alice.Close()
	_ = bob.Close()
	alice = openTestClient(t, srv, "alice", "alice-1", aliceDB)
	defer alice.Close()
	bob = openTestClient(t, srv, "bob", "bob-1", bobDB)
	defer bob.Close()

	// Continue sending on the same session without ratchet desync.
	env2, err := alice.EncryptGroupMessage(ctx, "room:persist", []string{"alice", "bob"}, []byte("msg after restart"))
	if err != nil {
		t.Fatalf("encrypt after restart: %v", err)
	}
	if env2.SessionID != env1.SessionID {
		t.Fatalf("expected session continuity, got %s -> %s", env1.SessionID, env2.SessionID)
	}
	if pt, err := bob.DecryptGroupMessage(ctx, env2); err != nil || string(pt) != "msg after restart" {
		t.Fatalf("bob msg2 after restart = %q, err=%v", pt, err)
	}
	// Sender also decrypts its own pre- and post-restart messages from SQLite.
	if pt, err := alice.DecryptGroupMessage(ctx, env1); err != nil || string(pt) != "msg before restart" {
		t.Fatalf("alice self-decrypt msg1 = %q, err=%v", pt, err)
	}
	if pt, err := alice.DecryptGroupMessage(ctx, env2); err != nil || string(pt) != "msg after restart" {
		t.Fatalf("alice self-decrypt msg2 = %q, err=%v", pt, err)
	}
}

func TestPeriodicRotationAndTOFUPinning(t *testing.T) {
	ctx := context.Background()
	srv := newMemServer()
	now := time.Now()
	var changedMu sync.Mutex
	var changedTarget string

	alice, err := Open(Config{
		UserID:               "alice",
		DeviceID:             "alice-1",
		DBPath:               ":memory:",
		Transport:            srv.transportFor("alice", "alice-1"),
		RotationMessageLimit: 100,
		RotationAgeLimit:     7 * 24 * time.Hour,
		Now:                  func() time.Time { return now },
		OnKeyChange: func(userID, deviceID string) {
			changedMu.Lock()
			changedTarget = userID + "/" + deviceID
			changedMu.Unlock()
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer alice.Close()
	if err := alice.Initialize(ctx); err != nil {
		t.Fatal(err)
	}
	bob := openTestClient(t, srv, "bob", "bob-1", ":memory:")
	defer bob.Close()

	// 100 messages share one session; message 101 rotates automatically.
	first, err := alice.EncryptGroupMessage(ctx, "room:rot", []string{"alice", "bob"}, []byte("m0"))
	if err != nil {
		t.Fatal(err)
	}
	for i := 1; i < 100; i++ {
		e, err := alice.EncryptGroupMessage(ctx, "room:rot", []string{"alice", "bob"}, []byte("m"))
		if err != nil {
			t.Fatal(err)
		}
		if e.SessionID != first.SessionID {
			t.Fatalf("rotated too early at msg %d", i)
		}
	}
	rotated, err := alice.EncryptGroupMessage(ctx, "room:rot", []string{"alice", "bob"}, []byte("m100"))
	if err != nil {
		t.Fatal(err)
	}
	if rotated.SessionID == first.SessionID {
		t.Fatal("expected automatic rotation after 100 messages")
	}

	// Age rotation after 7 days.
	now = now.Add(7*24*time.Hour + time.Minute)
	ageRotated, err := alice.EncryptGroupMessage(ctx, "room:rot", []string{"alice", "bob"}, []byte("after7d"))
	if err != nil {
		t.Fatal(err)
	}
	if ageRotated.SessionID == rotated.SessionID {
		t.Fatal("expected automatic rotation after 7 days")
	}

	// TOFU violation: Bob's device suddenly uploads a different identity key.
	bobSpoof := openTestClient(t, srv, "bob", "bob-1", ":memory:")
	defer bobSpoof.Close()
	if _, err := alice.EncryptGroupMessage(ctx, "room:rot", []string{"alice", "bob"}, []byte("should block")); !errors.Is(err, ErrDeviceKeyChanged) {
		t.Fatalf("expected ErrDeviceKeyChanged on TOFU violation, got %v", err)
	}
	changedMu.Lock()
	gotTarget := changedTarget
	changedMu.Unlock()
	if gotTarget != "bob/bob-1" {
		t.Fatalf("OnKeyChange target = %q, want bob/bob-1", gotTarget)
	}

	// Explicit TrustDevice clears the violation.
	dk, err := bobSpoof.PublicDeviceKeys()
	if err != nil {
		t.Fatal(err)
	}
	if err := alice.TrustDevice(dk.UserID, dk.DeviceID, dk.Curve25519IdentityKey, dk.Ed25519SigningKey); err != nil {
		t.Fatal(err)
	}
	if _, err := alice.EncryptGroupMessage(ctx, "room:rot", []string{"alice", "bob"}, []byte("allowed again")); err != nil {
		t.Fatalf("expected send after TrustDevice to succeed, got %v", err)
	}
}

func TestMissingSessionQueueAndRoomKeyRequest(t *testing.T) {
	ctx := context.Background()
	srv := newMemServer()
	alice := openTestClient(t, srv, "alice", "alice-1", ":memory:")
	defer alice.Close()
	bob := openTestClient(t, srv, "bob", "bob-1", ":memory:")
	defer bob.Close()

	env, err := alice.EncryptGroupMessage(ctx, "room:req", []string{"alice", "bob"}, []byte("delayed key"))
	if err != nil {
		t.Fatal(err)
	}
	// Receive the initial Olm session share first so Bob has an Olm session,
	// then simulate a brand new rotated ciphertext arriving before the key share.
	if _, err := bob.SyncPendingToDevice(ctx); err != nil {
		t.Fatal(err)
	}
	// Rotate Alice's session and clear Bob's mailbox so the message arrives before the key.
	if err := alice.RotateOutboundSession("room:req"); err != nil {
		t.Fatal(err)
	}
	env2, err := alice.EncryptGroupMessage(ctx, "room:req", []string{"alice", "bob"}, []byte("needs key request"))
	if err != nil {
		t.Fatal(err)
	}
	// Drop the proactive share to simulate packet loss.
	srv.mu.Lock()
	delete(srv.mailboxes, deviceMapKey("bob", "bob-1"))
	srv.mu.Unlock()

	// Bob receives env2 without session key -> queued + room_key_request sent.
	if _, err := bob.DecryptGroupMessage(ctx, env2); !errors.Is(err, ErrSessionMissing) {
		t.Fatalf("expected ErrSessionMissing, got %v", err)
	}
	_ = env
	// Alice processes room_key_request and re-shares over Olm.
	if _, err := alice.SyncPendingToDevice(ctx); err != nil {
		t.Fatalf("alice sync key request: %v", err)
	}
	// Bob receives re-shared key -> queued env2 is returned and decrypts!
	flushed, err := bob.SyncPendingToDevice(ctx)
	if err != nil {
		t.Fatalf("bob sync reshared key: %v", err)
	}
	if len(flushed) != 1 {
		t.Fatalf("expected 1 flushed pending message, got %d", len(flushed))
	}
	pt, err := bob.DecryptGroupMessage(ctx, flushed[0])
	if err != nil || string(pt) != "needs key request" {
		t.Fatalf("decrypted flushed = %q, err=%v", pt, err)
	}
}
