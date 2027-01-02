package e2ee

import (
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"maunium.net/go/mautrix/crypto/goolm/account"
	"maunium.net/go/mautrix/crypto/goolm/session"
	"maunium.net/go/mautrix/id"

	"solian/internal/network"
)

const (
	// DefaultRotationMessageLimit rotates an outbound Megolm session after
	// 100 encrypted messages.
	DefaultRotationMessageLimit = 100
	// DefaultRotationAgeLimit rotates an outbound Megolm session after 7 days.
	DefaultRotationAgeLimit = 7 * 24 * time.Hour

	toDevicePayloadKindSessionShare   = "megolm_session_share"
	toDevicePayloadKindSessionExport  = "megolm_session_export"
	toDevicePayloadKindRoomKeyRequest = "room_key_request"
)

// Transport abstracts the server E2EE endpoints. *network.Client implements it.
type Transport interface {
	UploadE2EEKeys(ctx context.Context, req network.KeysUploadRequest) (network.KeysUploadResponse, error)
	QueryE2EEKeys(ctx context.Context, userIDs []string) (network.KeysQueryResponse, error)
	ClaimE2EEKeys(ctx context.Context, targets []network.KeyClaimTarget) (network.KeysClaimResponse, error)
	SendToDevice(ctx context.Context, envelopes []network.ToDeviceEnvelope) (network.ToDeviceSendResponse, error)
	PollPendingToDevice(ctx context.Context, deviceID string, take int) ([]network.ToDeviceEnvelope, error)
	AckToDevice(ctx context.Context, deviceID string, envelopeIDs []string) error
}

// Config configures an E2EE Engine instance.
type Config struct {
	UserID               string
	DeviceID             string
	DBPath               string
	PickleKey            []byte
	Transport            Transport
	RotationMessageLimit int
	RotationAgeLimit     time.Duration
	Now                  func() time.Time
	// OnKeyChange is invoked whenever a known device changes its Curve25519
	// identity key (TOFU violation).
	OnKeyChange func(userID, deviceID string)
	// AllowKeyShare optionally gates room_key_request responses; defaults to
	// allowing only sessions whose recipient already received the session.
	AllowKeyShare func(groupID, requesterUserID, requesterDeviceID string) bool
}

// Engine manages the device's Olm account, pairwise Olm sessions, outbound
// and inbound Megolm group sessions, TOFU device pinning, and pending
// ciphertext queues for missing sessions.
type Engine struct {
	cfg   Config
	store *store

	pendingMu sync.Mutex
	pending   map[sessionKey][]network.GroupMessageEnvelope
	// trackedKeyRequests deduplicates outgoing room_key_request messages.
	requestedMu sync.Mutex
	requested   map[sessionKey]bool
}

type sessionKey struct {
	groupID        string
	senderUserID   string
	senderDeviceID string
	sessionID      string
}

type olmPayload struct {
	Kind       string `json:"kind"`
	GroupID    string `json:"group_id"`
	SessionID  string `json:"session_id"`
	SessionKey string `json:"session_key,omitempty"` // base64 Megolm SessionSharingMessage
}

type roomKeyRequestPayload struct {
	GroupID            string `json:"group_id"`
	SessionID          string `json:"session_id"`
	SenderUserID       string `json:"sender_user_id"`
	SenderDeviceID     string `json:"sender_device_id"`
	RequestingUserID   string `json:"requesting_user_id"`
	RequestingDeviceID string `json:"requesting_device_id"`
}

// Open initializes (or reloads) the E2EE Engine backed by SQLite at cfg.DBPath.
func Open(cfg Config) (*Engine, error) {
	if strings.TrimSpace(cfg.UserID) == "" || strings.TrimSpace(cfg.DeviceID) == "" {
		return nil, errors.New("e2ee: user_id and device_id are required")
	}
	if cfg.RotationMessageLimit <= 0 {
		cfg.RotationMessageLimit = DefaultRotationMessageLimit
	}
	if cfg.RotationAgeLimit <= 0 {
		cfg.RotationAgeLimit = DefaultRotationAgeLimit
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	st, err := openStore(cfg.DBPath, cfg.PickleKey)
	if err != nil {
		return nil, err
	}
	e := &Engine{
		cfg:       cfg,
		store:     st,
		pending:   map[sessionKey][]network.GroupMessageEnvelope{},
		requested: map[sessionKey]bool{},
	}
	// Ensure a pickled account exists in SQLite on first boot.
	err = e.store.withTx(func(tx *sql.Tx) error {
		_, found, err := e.store.loadAccountTx(tx, cfg.UserID, cfg.DeviceID)
		if err != nil {
			return err
		}
		if found {
			return nil
		}
		acc, err := account.NewAccount()
		if err != nil {
			return err
		}
		if err := acc.GenOneTimeKeys(network.E2EEOTKInitialBatch); err != nil {
			return err
		}
		if err := acc.GenFallbackKey(); err != nil {
			return err
		}
		return e.persistAccountTx(tx, acc)
	})
	if err != nil {
		_ = st.close()
		return nil, err
	}
	return e, nil
}

// Close closes the underlying SQLite database cleanly.
func (e *Engine) Close() error {
	if e == nil || e.store == nil {
		return nil
	}
	return e.store.close()
}

// UserID returns this engine's owning user ID.
func (e *Engine) UserID() string { return e.cfg.UserID }

// DeviceID returns this engine's device ID.
func (e *Engine) DeviceID() string { return e.cfg.DeviceID }

func (e *Engine) persistAccountTx(tx *sql.Tx, acc *account.Account) error {
	edKey, curveKey, err := acc.IdentityKeys()
	if err != nil {
		return err
	}
	pickled, err := acc.Pickle(e.store.key)
	if err != nil {
		return err
	}
	return e.store.saveAccountTx(tx, accountRecord{
		userID:        e.cfg.UserID,
		deviceID:      e.cfg.DeviceID,
		pickled:       pickled,
		curve25519Key: string(curveKey),
		ed25519Key:    string(edKey),
	})
}

func (e *Engine) loadAccountTx(tx *sql.Tx) (*account.Account, error) {
	rec, found, err := e.store.loadAccountTx(tx, e.cfg.UserID, e.cfg.DeviceID)
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, errors.New("e2ee: crypto account missing")
	}
	return account.AccountFromPickled(rec.pickled, e.store.key)
}

// canonicalDeviceKeysMessage matches LightHouse's verification payload.
func canonicalDeviceKeysMessage(dk network.DeviceKeys) []byte {
	return []byte(strings.Join([]string{
		"device_keys",
		dk.UserID,
		dk.DeviceID,
		dk.Curve25519IdentityKey,
		dk.Ed25519SigningKey,
	}, "\n"))
}

// canonicalOTKMessage matches LightHouse's verification payload.
func canonicalOTKMessage(userID, deviceID string, otk network.OneTimeKey) []byte {
	return []byte(strings.Join([]string{
		"one_time_key",
		userID,
		deviceID,
		otk.KeyID,
		otk.Curve25519PublicKey,
	}, "\n"))
}

// Initialize uploads long-term DeviceKeys, any unpublished OTKs, and the
// unpublished fallback key. If the server reports fewer than 15 unconsumed
// OTKs, it automatically generates and uploads a fresh batch.
func (e *Engine) Initialize(ctx context.Context) error {
	if e.cfg.Transport == nil {
		return errors.New("e2ee: transport is nil")
	}
	var req network.KeysUploadRequest
	err := e.store.withTx(func(tx *sql.Tx) error {
		acc, err := e.loadAccountTx(tx)
		if err != nil {
			return err
		}
		dk, err := e.buildSignedDeviceKeys(acc)
		if err != nil {
			return err
		}
		req.DeviceKeys = &dk
		otks, err := e.buildSignedOTKs(acc)
		if err != nil {
			return err
		}
		req.OneTimeKeys = otks
		fk, err := e.buildSignedFallbackKey(acc)
		if err != nil {
			return err
		}
		req.FallbackKey = fk
		return nil
	})
	if err != nil {
		return err
	}

	resp, err := e.cfg.Transport.UploadE2EEKeys(ctx, req)
	if err != nil {
		return err
	}
	if err := e.store.withTx(func(tx *sql.Tx) error {
		acc, err := e.loadAccountTx(tx)
		if err != nil {
			return err
		}
		acc.MarkKeysAsPublished()
		return e.persistAccountTx(tx, acc)
	}); err != nil {
		return err
	}
	if resp.NeedsMoreKeys || resp.OneTimeKeyCount < network.E2EEOTKLowThreshold {
		return e.ReplenishOTKs(ctx)
	}
	return nil
}

// ReplenishOTKs generates a fresh batch of 50 OTKs, uploads them, and marks
// them published in a local DB transaction.
func (e *Engine) ReplenishOTKs(ctx context.Context) error {
	if e.cfg.Transport == nil {
		return errors.New("e2ee: transport is nil")
	}
	var otks []network.OneTimeKey
	if err := e.store.withTx(func(tx *sql.Tx) error {
		acc, err := e.loadAccountTx(tx)
		if err != nil {
			return err
		}
		if err := acc.GenOneTimeKeys(network.E2EEOTKInitialBatch); err != nil {
			return err
		}
		otks, err = e.buildSignedOTKs(acc)
		if err != nil {
			return err
		}
		return e.persistAccountTx(tx, acc)
	}); err != nil {
		return err
	}
	if _, err := e.cfg.Transport.UploadE2EEKeys(ctx, network.KeysUploadRequest{
		DeviceKeys:  nil,
		OneTimeKeys: otks,
	}); err != nil {
		return err
	}
	return e.store.withTx(func(tx *sql.Tx) error {
		acc, err := e.loadAccountTx(tx)
		if err != nil {
			return err
		}
		acc.MarkKeysAsPublished()
		return e.persistAccountTx(tx, acc)
	})
}

// PublicDeviceKeys returns this device's signed DeviceKeys payload.
func (e *Engine) PublicDeviceKeys() (network.DeviceKeys, error) {
	var dk network.DeviceKeys
	err := e.store.withTx(func(tx *sql.Tx) error {
		acc, err := e.loadAccountTx(tx)
		if err != nil {
			return err
		}
		dk, err = e.buildSignedDeviceKeys(acc)
		return err
	})
	return dk, err
}

func (e *Engine) buildSignedDeviceKeys(acc *account.Account) (network.DeviceKeys, error) {
	edKey, curveKey, err := acc.IdentityKeys()
	if err != nil {
		return network.DeviceKeys{}, err
	}
	dk := network.DeviceKeys{
		UserID:                e.cfg.UserID,
		DeviceID:              e.cfg.DeviceID,
		Curve25519IdentityKey: string(curveKey),
		Ed25519SigningKey:     string(edKey),
	}
	sig, err := acc.Sign(canonicalDeviceKeysMessage(dk))
	if err != nil {
		return network.DeviceKeys{}, err
	}
	dk.Signature = base64.RawStdEncoding.EncodeToString(sig)
	return dk, nil
}

func (e *Engine) buildSignedOTKs(acc *account.Account) ([]network.OneTimeKey, error) {
	raw, err := acc.OneTimeKeys()
	if err != nil {
		return nil, err
	}
	out := make([]network.OneTimeKey, 0, len(raw))
	for keyID, pub := range raw {
		otk := network.OneTimeKey{
			KeyID:               keyID,
			Curve25519PublicKey: string(pub),
		}
		sig, err := acc.Sign(canonicalOTKMessage(e.cfg.UserID, e.cfg.DeviceID, otk))
		if err != nil {
			return nil, err
		}
		otk.Signature = base64.RawStdEncoding.EncodeToString(sig)
		out = append(out, otk)
	}
	return out, nil
}

func (e *Engine) buildSignedFallbackKey(acc *account.Account) (*network.OneTimeKey, error) {
	raw := acc.FallbackKeyUnpublished()
	for keyID, pub := range raw {
		fk := network.OneTimeKey{
			KeyID:               keyID,
			Curve25519PublicKey: string(pub),
		}
		sig, err := acc.Sign(canonicalOTKMessage(e.cfg.UserID, e.cfg.DeviceID, fk))
		if err != nil {
			return nil, err
		}
		fk.Signature = base64.RawStdEncoding.EncodeToString(sig)
		return &fk, nil
	}
	return nil, nil
}

// VerifyAndPinDevice enforces Trust-On-First-Use (TOFU) device key pinning.
// If a known (user_id, device_id) changes its Curve25519 identity key, it marks
// the device as key_changed, notifies OnKeyChange, and returns ErrDeviceKeyChanged.
func (e *Engine) VerifyAndPinDevice(userID, deviceID, curve25519Key, ed25519Key string) error {
	var changed bool
	err := e.store.withTx(func(tx *sql.Tx) error {
		known, found, err := e.store.getKnownDeviceTx(tx, userID, deviceID)
		if err != nil {
			return err
		}
		if !found {
			return e.store.upsertKnownDeviceTx(tx, KnownDevice{
				UserID:        userID,
				DeviceID:      deviceID,
				Curve25519Key: curve25519Key,
				Ed25519Key:    ed25519Key,
				TrustStatus:   TrustStatusTOFU,
				UpdatedAt:     e.cfg.Now().UTC().UnixMilli(),
			})
		}
		if known.Curve25519Key == curve25519Key {
			if known.TrustStatus == TrustStatusKeyChanged {
				changed = true
				return ErrDeviceKeyChanged
			}
			return nil
		}
		changed = true
		if err := e.store.upsertKnownDeviceTx(tx, KnownDevice{
			UserID:        userID,
			DeviceID:      deviceID,
			Curve25519Key: known.Curve25519Key,
			Ed25519Key:    known.Ed25519Key,
			TrustStatus:   TrustStatusKeyChanged,
			UpdatedAt:     e.cfg.Now().UTC().UnixMilli(),
		}); err != nil {
			return err
		}
		return ErrDeviceKeyChanged
	})
	if changed && e.cfg.OnKeyChange != nil {
		e.cfg.OnKeyChange(userID, deviceID)
	}
	return err
}

// TrustDevice explicitly accepts a device's current identity key after user
// verification, clearing any TOFU violation state.
func (e *Engine) TrustDevice(userID, deviceID, curve25519Key, ed25519Key string) error {
	return e.store.withTx(func(tx *sql.Tx) error {
		return e.store.upsertKnownDeviceTx(tx, KnownDevice{
			UserID:        userID,
			DeviceID:      deviceID,
			Curve25519Key: curve25519Key,
			Ed25519Key:    ed25519Key,
			TrustStatus:   TrustStatusVerified,
			UpdatedAt:     e.cfg.Now().UTC().UnixMilli(),
		})
	})
}

// KnownDevices returns all TOFU-tracked devices for a user (or all users if
// userID is empty).
func (e *Engine) KnownDevices(userID string) ([]KnownDevice, error) {
	var out []KnownDevice
	err := e.store.withTx(func(tx *sql.Tx) error {
		var (
			rows *sql.Rows
			err  error
		)
		if userID == "" {
			rows, err = tx.Query(`SELECT user_id, device_id, curve25519_key, ed25519_key, trust_status, updated_at FROM known_devices ORDER BY user_id, device_id`)
		} else {
			rows, err = tx.Query(`SELECT user_id, device_id, curve25519_key, ed25519_key, trust_status, updated_at FROM known_devices WHERE user_id = ? ORDER BY device_id`, userID)
		}
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var d KnownDevice
			if err := rows.Scan(&d.UserID, &d.DeviceID, &d.Curve25519Key, &d.Ed25519Key, &d.TrustStatus, &d.UpdatedAt); err != nil {
				return err
			}
			out = append(out, d)
		}
		return rows.Err()
	})
	return out, err
}

// RotateOutboundSession invalidates the current outbound Megolm session for
// groupID so the next send creates a fresh ratchet.
func (e *Engine) RotateOutboundSession(groupID string) error {
	return e.store.withTx(func(tx *sql.Tx) error {
		return e.store.invalidateOutboundTx(tx, groupID)
	})
}

// HandleMemberRemoved mandates outbound Megolm session rotation so removed
// members or devices cannot decrypt future messages.
func (e *Engine) HandleMemberRemoved(groupID string) error {
	return e.RotateOutboundSession(groupID)
}

// HandleMemberAdded rotates the outbound Megolm session by default so newly
// added members cannot decrypt prior history.
func (e *Engine) HandleMemberAdded(groupID string) error {
	return e.RotateOutboundSession(groupID)
}

// ensureOutboundTx loads the active outbound Megolm session or rotates/creates
// a fresh one when missing, invalidated, or past message/age rotation limits.
func (e *Engine) ensureOutboundTx(tx *sql.Tx, groupID string) (*session.MegolmOutboundSession, megolmOutboundRecord, error) {
	now := e.cfg.Now().UTC()
	rec, found, err := e.store.loadActiveOutboundTx(tx, groupID)
	if err != nil {
		return nil, megolmOutboundRecord{}, err
	}
	if found {
		age := now.Sub(time.UnixMilli(rec.createdAt))
		if rec.msgCount < e.cfg.RotationMessageLimit && age < e.cfg.RotationAgeLimit {
			outSess, err := session.MegolmOutboundSessionFromPickled(rec.pickled, e.store.key)
			if err != nil {
				return nil, megolmOutboundRecord{}, err
			}
			return outSess, *rec, nil
		}
		if err := e.store.invalidateOutboundTx(tx, groupID); err != nil {
			return nil, megolmOutboundRecord{}, err
		}
	}

	outSess, err := session.NewMegolmOutboundSession()
	if err != nil {
		return nil, megolmOutboundRecord{}, err
	}
	pickled, err := outSess.Pickle(e.store.key)
	if err != nil {
		return nil, megolmOutboundRecord{}, err
	}
	newRec := megolmOutboundRecord{
		groupID:    groupID,
		sessionID:  string(outSess.ID()),
		pickled:    pickled,
		msgCount:   0,
		createdAt:  now.UnixMilli(),
		sharedWith: map[string]bool{},
	}
	if err := e.store.saveOutboundTx(tx, newRec); err != nil {
		return nil, megolmOutboundRecord{}, err
	}
	// Also store our own inbound copy so restarted sender devices can decrypt
	// their own sent history identically to other group members.
	sharingBytes, err := outSess.SessionSharingMessage()
	if err != nil {
		return nil, megolmOutboundRecord{}, err
	}
	inSess, err := session.NewMegolmInboundSession(sharingBytes)
	if err != nil {
		return nil, megolmOutboundRecord{}, err
	}
	inPickled, err := inSess.Pickle(e.store.key)
	if err != nil {
		return nil, megolmOutboundRecord{}, err
	}
	if err := e.store.saveInboundTx(tx, megolmInboundRecord{
		groupID:         groupID,
		senderUserID:    e.cfg.UserID,
		senderDeviceID:  e.cfg.DeviceID,
		sessionID:       newRec.sessionID,
		pickled:         inPickled,
		firstKnownIndex: inSess.FirstKnownIndex(),
	}); err != nil {
		return nil, megolmOutboundRecord{}, err
	}
	return outSess, newRec, nil
}

// EncryptGroupMessage ensures an active outbound Megolm session exists, shares
// its session key via 1:1 Olm to-device envelopes with any recipient device
// that does not yet have it, encrypts plaintext in O(1), and commits the
// updated ratchet state inside a local SQLite transaction.
func (e *Engine) EncryptGroupMessage(ctx context.Context, groupID string, memberUserIDs []string, plaintext []byte) (network.GroupMessageEnvelope, error) {
	if e.cfg.Transport == nil {
		return network.GroupMessageEnvelope{}, errors.New("e2ee: transport is nil")
	}

	var (
		sessionID    string
		sharingBytes []byte
		sharedWith   map[string]bool
	)
	if err := e.store.withTx(func(tx *sql.Tx) error {
		outSess, rec, err := e.ensureOutboundTx(tx, groupID)
		if err != nil {
			return err
		}
		sessionID = rec.sessionID
		sharedWith = rec.sharedWith
		sharingBytes, err = outSess.SessionSharingMessage()
		return err
	}); err != nil {
		return network.GroupMessageEnvelope{}, err
	}

	// Query active devices for all group members.
	queryUsers := uniqueStrings(append(append([]string(nil), memberUserIDs...), e.cfg.UserID))
	qResp, err := e.cfg.Transport.QueryE2EEKeys(ctx, queryUsers)
	if err != nil {
		return network.GroupMessageEnvelope{}, err
	}

	var (
		needClaim []network.KeyClaimTarget
		toShare   []network.DeviceKeys
	)
	for _, uid := range queryUsers {
		for did, dk := range qResp.DeviceKeys[uid] {
			if uid == e.cfg.UserID && did == e.cfg.DeviceID {
				continue
			}
			// TOFU check blocks automatic encryption if a known device key changed.
			if err := e.VerifyAndPinDevice(uid, did, dk.Curve25519IdentityKey, dk.Ed25519SigningKey); err != nil {
				return network.GroupMessageEnvelope{}, fmt.Errorf("%w: %s/%s", err, uid, did)
			}
			if sharedWith[deviceMapKey(uid, did)] {
				continue
			}
			toShare = append(toShare, dk)
			hasOlm := false
			_ = e.store.withTx(func(tx *sql.Tx) error {
				sessions, err := e.store.listOlmSessionsTx(tx, uid, did)
				if err == nil && len(sessions) > 0 {
					hasOlm = true
				}
				return nil
			})
			if !hasOlm {
				needClaim = append(needClaim, network.KeyClaimTarget{UserID: uid, DeviceID: did})
			}
		}
	}

	claimedByDev := map[string]network.ClaimedOneTimeKey{}
	if len(needClaim) > 0 {
		claimResp, err := e.cfg.Transport.ClaimE2EEKeys(ctx, needClaim)
		if err != nil {
			return network.GroupMessageEnvelope{}, err
		}
		for _, ck := range claimResp.Claimed {
			claimedByDev[deviceMapKey(ck.UserID, ck.DeviceID)] = ck
		}
	}

	sharePayload, err := json.Marshal(olmPayload{
		Kind:       toDevicePayloadKindSessionShare,
		GroupID:    groupID,
		SessionID:  sessionID,
		SessionKey: base64.RawStdEncoding.EncodeToString(sharingBytes),
	})
	if err != nil {
		return network.GroupMessageEnvelope{}, err
	}

	var toDeviceBatch []network.ToDeviceEnvelope
	var newlyShared []string
	for _, dk := range toShare {
		key := deviceMapKey(dk.UserID, dk.DeviceID)
		var env network.ToDeviceEnvelope
		var prepared bool
		if err := e.store.withTx(func(tx *sql.Tx) error {
			sessions, err := e.store.listOlmSessionsTx(tx, dk.UserID, dk.DeviceID)
			if err != nil {
				return err
			}
			var olmSess *session.OlmSession
			if len(sessions) > 0 {
				olmSess, err = session.OlmSessionFromPickled(sessions[0].pickled, e.store.key)
				if err != nil {
					return err
				}
			} else {
				ck, ok := claimedByDev[key]
				if !ok {
					// Remote device has no OTK or fallback key uploaded yet; skip until available.
					return nil
				}
				acc, err := e.loadAccountTx(tx)
				if err != nil {
					return err
				}
				rawSess, err := acc.NewOutboundSession(
					id.Curve25519(ck.Curve25519IdentityKey),
					id.Curve25519(ck.OneTimeKey.Curve25519PublicKey),
				)
				if err != nil {
					return err
				}
				var castOK bool
				olmSess, castOK = rawSess.(*session.OlmSession)
				if !castOK {
					return errors.New("e2ee: unexpected olm session implementation")
				}
			}
			msgType, ciphertext, err := olmSess.Encrypt(sharePayload)
			if err != nil {
				return err
			}
			pickled, err := olmSess.Pickle(e.store.key)
			if err != nil {
				return err
			}
			if err := e.store.saveOlmSessionTx(tx, olmSessionRecord{
				remoteUserID:   dk.UserID,
				remoteDeviceID: dk.DeviceID,
				sessionID:      string(olmSess.ID()),
				pickled:        pickled,
				lastUsedAt:     e.cfg.Now().UTC().UnixMilli(),
			}); err != nil {
				return err
			}
			env = network.ToDeviceEnvelope{
				SenderUserID:      e.cfg.UserID,
				SenderDeviceID:    e.cfg.DeviceID,
				RecipientUserID:   dk.UserID,
				RecipientDeviceID: dk.DeviceID,
				OlmMessageType:    int(msgType),
				Ciphertext:        string(ciphertext),
				MessageKind:       network.ToDeviceKindOlm,
			}
			prepared = true
			return nil
		}); err != nil {
			return network.GroupMessageEnvelope{}, err
		}
		if prepared {
			toDeviceBatch = append(toDeviceBatch, env)
			newlyShared = append(newlyShared, key)
		}
	}

	if len(toDeviceBatch) > 0 {
		if _, err := e.cfg.Transport.SendToDevice(ctx, toDeviceBatch); err != nil {
			return network.GroupMessageEnvelope{}, err
		}
		if err := e.store.withTx(func(tx *sql.Tx) error {
			rec, found, err := e.store.loadOutboundByIDTx(tx, groupID, sessionID)
			if err != nil || !found {
				return err
			}
			for _, k := range newlyShared {
				rec.sharedWith[k] = true
			}
			return e.store.saveOutboundTx(tx, *rec)
		}); err != nil {
			return network.GroupMessageEnvelope{}, err
		}
	}

	// Encrypt the group message payload inside a single DB transaction so the
	// incremented Megolm ratchet counter is persisted immediately.
	var outEnv network.GroupMessageEnvelope
	if err := e.store.withTx(func(tx *sql.Tx) error {
		rec, found, err := e.store.loadOutboundByIDTx(tx, groupID, sessionID)
		if err != nil {
			return err
		}
		if !found {
			return errors.New("e2ee: outbound megolm session vanished")
		}
		outSess, err := session.MegolmOutboundSessionFromPickled(rec.pickled, e.store.key)
		if err != nil {
			return err
		}
		ct, err := outSess.Encrypt(plaintext)
		if err != nil {
			return err
		}
		pickled, err := outSess.Pickle(e.store.key)
		if err != nil {
			return err
		}
		rec.pickled = pickled
		rec.msgCount++
		if err := e.store.saveOutboundTx(tx, *rec); err != nil {
			return err
		}
		outEnv = network.GroupMessageEnvelope{
			GroupID:        groupID,
			SenderUserID:   e.cfg.UserID,
			SenderDeviceID: e.cfg.DeviceID,
			SessionID:      sessionID,
			Ciphertext:     base64.RawStdEncoding.EncodeToString(ct),
			Timestamp:      e.cfg.Now().UTC().UnixMilli(),
		}
		return nil
	}); err != nil {
		return network.GroupMessageEnvelope{}, err
	}
	return outEnv, nil
}

// HandleToDevice processes an incoming to-device envelope (Olm PreKey/Normal
// or a room_key_request), persists updated Olm/account/Megolm state inside a
// SQLite transaction, and returns any previously queued group messages whose
// session just arrived.
func (e *Engine) HandleToDevice(ctx context.Context, env network.ToDeviceEnvelope) ([]network.GroupMessageEnvelope, error) {
	if env.MessageKind == network.ToDeviceKindRoomKeyRequest {
		var req roomKeyRequestPayload
		if err := json.Unmarshal([]byte(env.Ciphertext), &req); err != nil {
			return nil, err
		}
		return nil, e.handleRoomKeyRequest(ctx, req)
	}

	var decrypted []byte
	if err := e.store.withTx(func(tx *sql.Tx) error {
		sessions, err := e.store.listOlmSessionsTx(tx, env.SenderUserID, env.SenderDeviceID)
		if err != nil {
			return err
		}
		nowMs := e.cfg.Now().UTC().UnixMilli()

		// For both PreKey (0) and Normal (1), try existing Olm sessions first.
		for _, rec := range sessions {
			s, err := session.OlmSessionFromPickled(rec.pickled, e.store.key)
			if err != nil {
				continue
			}
			pt, err := s.Decrypt(env.Ciphertext, id.OlmMsgType(env.OlmMessageType))
			if err != nil {
				continue
			}
			pickled, err := s.Pickle(e.store.key)
			if err != nil {
				return err
			}
			if err := e.store.saveOlmSessionTx(tx, olmSessionRecord{
				remoteUserID:   env.SenderUserID,
				remoteDeviceID: env.SenderDeviceID,
				sessionID:      string(s.ID()),
				pickled:        pickled,
				lastUsedAt:     nowMs,
			}); err != nil {
				return err
			}
			decrypted = pt
			return nil
		}

		if env.OlmMessageType != network.OlmMessageTypePreKey {
			return errors.New("e2ee: no matching olm session for normal message")
		}

		// Create a new inbound Olm session from the PreKey message.
		acc, err := e.loadAccountTx(tx)
		if err != nil {
			return err
		}
		var theirCurve *id.Curve25519
		if known, found, err := e.store.getKnownDeviceTx(tx, env.SenderUserID, env.SenderDeviceID); err == nil && found {
			c := id.Curve25519(known.Curve25519Key)
			theirCurve = &c
		}
		var rawSess any
		if theirCurve != nil {
			rawSess, err = acc.NewInboundSessionFrom(theirCurve, env.Ciphertext)
		} else {
			rawSess, err = acc.NewInboundSession(env.Ciphertext)
		}
		if err != nil {
			return err
		}
		olmSess, ok := rawSess.(*session.OlmSession)
		if !ok {
			return errors.New("e2ee: unexpected inbound olm session type")
		}
		pt, err := olmSess.Decrypt(env.Ciphertext, id.OlmMsgType(env.OlmMessageType))
		if err != nil {
			return err
		}
		_ = acc.RemoveOneTimeKeys(olmSess)
		if err := e.persistAccountTx(tx, acc); err != nil {
			return err
		}
		pickled, err := olmSess.Pickle(e.store.key)
		if err != nil {
			return err
		}
		if err := e.store.saveOlmSessionTx(tx, olmSessionRecord{
			remoteUserID:   env.SenderUserID,
			remoteDeviceID: env.SenderDeviceID,
			sessionID:      string(olmSess.ID()),
			pickled:        pickled,
			lastUsedAt:     nowMs,
		}); err != nil {
			return err
		}
		decrypted = pt
		return nil
	}); err != nil {
		return nil, err
	}

	var payload olmPayload
	if err := json.Unmarshal(decrypted, &payload); err != nil {
		return nil, err
	}
	switch payload.Kind {
	case toDevicePayloadKindSessionShare, toDevicePayloadKindSessionExport:
		sharingBytes, err := decodeBase64Any(payload.SessionKey)
		if err != nil {
			return nil, err
		}
		var inSess *session.MegolmInboundSession
		if payload.Kind == toDevicePayloadKindSessionExport {
			inSess, err = session.NewMegolmInboundSessionFromExport(sharingBytes)
		} else {
			inSess, err = session.NewMegolmInboundSession(sharingBytes)
		}
		if err != nil {
			return nil, err
		}
		sid := string(inSess.ID())
		if err := e.store.withTx(func(tx *sql.Tx) error {
			pickled, err := inSess.Pickle(e.store.key)
			if err != nil {
				return err
			}
			return e.store.saveInboundTx(tx, megolmInboundRecord{
				groupID:         payload.GroupID,
				senderUserID:    env.SenderUserID,
				senderDeviceID:  env.SenderDeviceID,
				sessionID:       sid,
				pickled:         pickled,
				firstKnownIndex: inSess.FirstKnownIndex(),
			})
		}); err != nil {
			return nil, err
		}
		sk := sessionKey{
			groupID:        payload.GroupID,
			senderUserID:   env.SenderUserID,
			senderDeviceID: env.SenderDeviceID,
			sessionID:      sid,
		}
		e.pendingMu.Lock()
		queued := e.pending[sk]
		delete(e.pending, sk)
		e.pendingMu.Unlock()
		e.requestedMu.Lock()
		delete(e.requested, sk)
		e.requestedMu.Unlock()
		return queued, nil
	default:
		return nil, nil
	}
}

func (e *Engine) handleRoomKeyRequest(ctx context.Context, req roomKeyRequestPayload) error {
	if e.cfg.Transport == nil {
		return nil
	}
	if req.SenderUserID != e.cfg.UserID || req.SenderDeviceID != e.cfg.DeviceID {
		return nil
	}
	if e.cfg.AllowKeyShare != nil && !e.cfg.AllowKeyShare(req.GroupID, req.RequestingUserID, req.RequestingDeviceID) {
		return nil
	}
	var exportBytes []byte
	var canShare bool
	if err := e.store.withTx(func(tx *sql.Tx) error {
		rec, found, err := e.store.loadOutboundByIDTx(tx, req.GroupID, req.SessionID)
		if err != nil || !found || rec.invalidated {
			return err
		}
		// Only re-share to devices that already received this session key.
		if !rec.sharedWith[deviceMapKey(req.RequestingUserID, req.RequestingDeviceID)] {
			return nil
		}
		// Export from our own inbound session copy so its InitialRatchet at
		// index 0 allows decrypting messages sent before the key request.
		inRec, inFound, err := e.store.loadInboundTx(tx, req.GroupID, e.cfg.UserID, e.cfg.DeviceID, req.SessionID)
		if err != nil || !inFound {
			return err
		}
		inSess, err := session.MegolmInboundSessionFromPickled(inRec.pickled, e.store.key)
		if err != nil {
			return err
		}
		exportBytes, err = inSess.Export(inSess.FirstKnownIndex())
		if err != nil {
			return err
		}
		canShare = true
		return nil
	}); err != nil || !canShare {
		return err
	}
	sharePayload, err := json.Marshal(olmPayload{
		Kind:       toDevicePayloadKindSessionExport,
		GroupID:    req.GroupID,
		SessionID:  req.SessionID,
		SessionKey: base64.RawStdEncoding.EncodeToString(exportBytes),
	})
	if err != nil {
		return err
	}
	var env network.ToDeviceEnvelope
	if err := e.store.withTx(func(tx *sql.Tx) error {
		sessions, err := e.store.listOlmSessionsTx(tx, req.RequestingUserID, req.RequestingDeviceID)
		if err != nil || len(sessions) == 0 {
			return err
		}
		olmSess, err := session.OlmSessionFromPickled(sessions[0].pickled, e.store.key)
		if err != nil {
			return err
		}
		msgType, ct, err := olmSess.Encrypt(sharePayload)
		if err != nil {
			return err
		}
		pickled, err := olmSess.Pickle(e.store.key)
		if err != nil {
			return err
		}
		if err := e.store.saveOlmSessionTx(tx, olmSessionRecord{
			remoteUserID:   req.RequestingUserID,
			remoteDeviceID: req.RequestingDeviceID,
			sessionID:      string(olmSess.ID()),
			pickled:        pickled,
			lastUsedAt:     e.cfg.Now().UTC().UnixMilli(),
		}); err != nil {
			return err
		}
		env = network.ToDeviceEnvelope{
			SenderUserID:      e.cfg.UserID,
			SenderDeviceID:    e.cfg.DeviceID,
			RecipientUserID:   req.RequestingUserID,
			RecipientDeviceID: req.RequestingDeviceID,
			OlmMessageType:    int(msgType),
			Ciphertext:        string(ct),
			MessageKind:       network.ToDeviceKindOlm,
		}
		return nil
	}); err != nil || env.Ciphertext == "" {
		return err
	}
	_, err = e.cfg.Transport.SendToDevice(ctx, []network.ToDeviceEnvelope{env})
	return err
}

// DecryptGroupMessage decrypts a Megolm GroupMessageEnvelope inside a SQLite
// transaction. If the inbound session is missing, it queues the ciphertext and
// sends a room_key_request to-device message to the sender device.
func (e *Engine) DecryptGroupMessage(ctx context.Context, env network.GroupMessageEnvelope) ([]byte, error) {
	var (
		plaintext []byte
		missing   bool
	)
	if err := e.store.withTx(func(tx *sql.Tx) error {
		rec, found, err := e.store.loadInboundTx(tx, env.GroupID, env.SenderUserID, env.SenderDeviceID, env.SessionID)
		if err != nil {
			return err
		}
		if !found {
			missing = true
			return nil
		}
		inSess, err := session.MegolmInboundSessionFromPickled(rec.pickled, e.store.key)
		if err != nil {
			return err
		}
		ctBytes, err := decodeBase64Any(env.Ciphertext)
		if err != nil {
			return err
		}
		pt, _, err := inSess.Decrypt(ctBytes)
		if err != nil {
			return err
		}
		pickled, err := inSess.Pickle(e.store.key)
		if err != nil {
			return err
		}
		rec.pickled = pickled
		if err := e.store.saveInboundTx(tx, *rec); err != nil {
			return err
		}
		plaintext = pt
		return nil
	}); err != nil {
		return nil, err
	}
	if missing {
		e.queueMissingSession(ctx, env)
		return nil, ErrSessionMissing
	}
	return plaintext, nil
}

func (e *Engine) queueMissingSession(ctx context.Context, env network.GroupMessageEnvelope) {
	sk := sessionKey{
		groupID:        env.GroupID,
		senderUserID:   env.SenderUserID,
		senderDeviceID: env.SenderDeviceID,
		sessionID:      env.SessionID,
	}
	e.pendingMu.Lock()
	e.pending[sk] = append(e.pending[sk], env)
	e.pendingMu.Unlock()

	if e.cfg.Transport == nil {
		return
	}
	e.requestedMu.Lock()
	already := e.requested[sk]
	e.requested[sk] = true
	e.requestedMu.Unlock()
	if already {
		return
	}
	reqBytes, err := json.Marshal(roomKeyRequestPayload{
		GroupID:            env.GroupID,
		SessionID:          env.SessionID,
		SenderUserID:       env.SenderUserID,
		SenderDeviceID:     env.SenderDeviceID,
		RequestingUserID:   e.cfg.UserID,
		RequestingDeviceID: e.cfg.DeviceID,
	})
	if err != nil {
		return
	}
	_, _ = e.cfg.Transport.SendToDevice(ctx, []network.ToDeviceEnvelope{{
		SenderUserID:      e.cfg.UserID,
		SenderDeviceID:    e.cfg.DeviceID,
		RecipientUserID:   env.SenderUserID,
		RecipientDeviceID: env.SenderDeviceID,
		OlmMessageType:    -1,
		Ciphertext:        string(reqBytes),
		MessageKind:       network.ToDeviceKindRoomKeyRequest,
	}})
}

// SyncPendingToDevice polls the server mailbox, processes all pending
// to-device envelopes, and acknowledges them once committed locally.
func (e *Engine) SyncPendingToDevice(ctx context.Context) ([]network.GroupMessageEnvelope, error) {
	if e.cfg.Transport == nil {
		return nil, nil
	}
	envs, err := e.cfg.Transport.PollPendingToDevice(ctx, e.cfg.DeviceID, 100)
	if err != nil || len(envs) == 0 {
		return nil, err
	}
	var (
		acked   []string
		flushed []network.GroupMessageEnvelope
	)
	for _, env := range envs {
		queued, err := e.HandleToDevice(ctx, env)
		if err != nil {
			continue
		}
		if env.ID != "" {
			acked = append(acked, env.ID)
		}
		flushed = append(flushed, queued...)
	}
	if len(acked) > 0 {
		_ = e.cfg.Transport.AckToDevice(ctx, e.cfg.DeviceID, acked)
	}
	return flushed, nil
}

func decodeBase64Any(s string) ([]byte, error) {
	s = strings.TrimSpace(s)
	if b, err := base64.RawStdEncoding.DecodeString(s); err == nil {
		return b, nil
	}
	return base64.StdEncoding.DecodeString(s)
}

func uniqueStrings(in []string) []string {
	seen := make(map[string]bool, len(in))
	out := make([]string, 0, len(in))
	for _, s := range in {
		s = strings.TrimSpace(s)
		if s == "" || seen[s] {
			continue
		}
		seen[s] = true
		out = append(out, s)
	}
	return out
}
