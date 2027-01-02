package network

import (
	"context"
	"net/url"
	"strconv"
	"time"
)

// E2EE encryption scheme identifiers shared with LightHouse.
const (
	ChatEncryptionNone       = 0
	ChatEncryptionE2eeMegolm = 4

	ChatEncryptionSchemeMegolm = "chat.megolm.v1"

	OlmMessageTypePreKey = 0
	OlmMessageTypeNormal = 1

	ToDeviceKindOlm            = "olm"
	ToDeviceKindRoomKeyRequest = "room_key_request"

	E2EEOTKLowThreshold = 15
	E2EEOTKInitialBatch = 50
)

// DeviceKeys publishes a device's long-term Curve25519 identity key and
// Ed25519 signing key signed by its own Ed25519 key.
type DeviceKeys struct {
	UserID                string `json:"user_id"`
	DeviceID              string `json:"device_id"`
	Curve25519IdentityKey string `json:"curve25519_identity_key"`
	Ed25519SigningKey     string `json:"ed25519_signing_key"`
	Signature             string `json:"signature"`
}

// OneTimeKey is a single-use Curve25519 pre-key signed by the device's
// Ed25519 signing key.
type OneTimeKey struct {
	KeyID               string `json:"key_id"`
	Curve25519PublicKey string `json:"curve25519_public_key"`
	Signature           string `json:"signature"`
}

// ToDeviceEnvelope relays a 1:1 Olm message (or metadata-only
// room_key_request) between two specific devices via the server mailbox.
type ToDeviceEnvelope struct {
	ID                string    `json:"id,omitempty"`
	SenderUserID      string    `json:"sender_user_id"`
	SenderDeviceID    string    `json:"sender_device_id"`
	RecipientUserID   string    `json:"recipient_user_id"`
	RecipientDeviceID string    `json:"recipient_device_id"`
	OlmMessageType    int       `json:"olm_message_type"`
	Ciphertext        string    `json:"ciphertext"`
	MessageKind       string    `json:"message_kind,omitempty"`
	CreatedAt         time.Time `json:"created_at,omitzero"`
}

// GroupMessageEnvelope is the O(1) Megolm ciphertext envelope broadcast to a
// group. Timestamp is Unix milliseconds.
type GroupMessageEnvelope struct {
	ID             string `json:"id,omitempty"`
	GroupID        string `json:"group_id"`
	SenderUserID   string `json:"sender_user_id"`
	SenderDeviceID string `json:"sender_device_id"`
	SessionID      string `json:"session_id"`
	Ciphertext     string `json:"ciphertext"`
	Timestamp      int64  `json:"timestamp"`
}

// KeysUploadRequest uploads device keys, optional OTKs, and an optional
// fallback key to POST /stargate/e2ee/keys/upload.
type KeysUploadRequest struct {
	DeviceKeys  *DeviceKeys  `json:"device_keys,omitempty"`
	OneTimeKeys []OneTimeKey `json:"one_time_keys,omitempty"`
	FallbackKey *OneTimeKey  `json:"fallback_key,omitempty"`
}

// KeysUploadResponse reports the server's remaining unconsumed OTK count for
// the device after an upload.
type KeysUploadResponse struct {
	DeviceID        string `json:"device_id"`
	OneTimeKeyCount int    `json:"one_time_key_count"`
	HasFallbackKey  bool   `json:"has_fallback_key"`
	NeedsMoreKeys   bool   `json:"needs_more_keys"`
}

// KeysQueryRequest queries active device keys for a set of users.
type KeysQueryRequest struct {
	UserIDs []string `json:"user_ids"`
}

// KeysQueryResponse returns active device keys grouped by user_id -> device_id.
type KeysQueryResponse struct {
	DeviceKeys map[string]map[string]DeviceKeys `json:"device_keys"`
}

// KeyClaimTarget identifies one remote device to claim an OTK (or fallback
// key) for.
type KeyClaimTarget struct {
	UserID   string `json:"user_id"`
	DeviceID string `json:"device_id"`
}

// KeysClaimRequest atomically claims one OTK per target device.
type KeysClaimRequest struct {
	Targets []KeyClaimTarget `json:"targets"`
}

// ClaimedOneTimeKey returns the claimed OTK (or fallback key when OTKs are
// temporarily exhausted) together with the target device's identity keys.
type ClaimedOneTimeKey struct {
	UserID                string     `json:"user_id"`
	DeviceID              string     `json:"device_id"`
	Curve25519IdentityKey string     `json:"curve25519_identity_key"`
	Ed25519SigningKey     string     `json:"ed25519_signing_key"`
	OneTimeKey            OneTimeKey `json:"one_time_key"`
	IsFallback            bool       `json:"is_fallback"`
}

// KeysClaimResponse returns claimed keys and any target devices that had none.
type KeysClaimResponse struct {
	Claimed []ClaimedOneTimeKey `json:"claimed"`
	Missing []KeyClaimTarget    `json:"missing,omitempty"`
}

// ToDeviceSendRequest delivers one or more to-device envelopes.
type ToDeviceSendRequest struct {
	Messages []ToDeviceEnvelope `json:"messages"`
}

// ToDeviceSendResponse returns the server-assigned IDs of persisted envelopes.
type ToDeviceSendResponse struct {
	Envelopes []ToDeviceEnvelope `json:"envelopes"`
}

// ToDeviceAckRequest acknowledges receipt of delivered to-device envelopes.
type ToDeviceAckRequest struct {
	DeviceID    string   `json:"device_id"`
	EnvelopeIDs []string `json:"envelope_ids"`
}

// ChatEncryptionMeta is the wire shape stored inside a ChatMessage's
// encryption_meta JSON column on LightHouse.
type ChatEncryptionMeta struct {
	Ciphertext     []byte `json:"ciphertext"`
	Header         []byte `json:"header,omitempty"`
	Signature      []byte `json:"signature,omitempty"`
	Scheme         string `json:"scheme"`
	Epoch          *int64 `json:"epoch,omitempty"`
	GroupID        string `json:"group_id,omitempty"`
	SenderUserID   string `json:"sender_user_id,omitempty"`
	SenderDeviceID string `json:"sender_device_id,omitempty"`
	SessionID      string `json:"session_id,omitempty"`
	Timestamp      int64  `json:"timestamp,omitempty"`
}

// UploadE2EEKeys uploads device identity keys, OTKs, and optional fallback key.
func (c *Client) UploadE2EEKeys(ctx context.Context, req KeysUploadRequest) (KeysUploadResponse, error) {
	var resp KeysUploadResponse
	if err := c.postJSON(ctx, "/stargate/e2ee/keys/upload", req, &resp); err != nil {
		return KeysUploadResponse{}, err
	}
	return resp, nil
}

// QueryE2EEKeys fetches active device keys for the given user IDs.
func (c *Client) QueryE2EEKeys(ctx context.Context, userIDs []string) (KeysQueryResponse, error) {
	var resp KeysQueryResponse
	if err := c.postJSON(ctx, "/stargate/e2ee/keys/query", KeysQueryRequest{UserIDs: userIDs}, &resp); err != nil {
		return KeysQueryResponse{}, err
	}
	return resp, nil
}

// ClaimE2EEKeys atomically pops one unconsumed OTK (or fallback key) per
// target (user_id, device_id) pair.
func (c *Client) ClaimE2EEKeys(ctx context.Context, targets []KeyClaimTarget) (KeysClaimResponse, error) {
	var resp KeysClaimResponse
	if err := c.postJSON(ctx, "/stargate/e2ee/keys/claim", KeysClaimRequest{Targets: targets}, &resp); err != nil {
		return KeysClaimResponse{}, err
	}
	return resp, nil
}

// SendToDevice posts one or more 1:1 to-device envelopes to the relay mailbox.
func (c *Client) SendToDevice(ctx context.Context, envelopes []ToDeviceEnvelope) (ToDeviceSendResponse, error) {
	var resp ToDeviceSendResponse
	if err := c.postJSON(ctx, "/stargate/e2ee/to-device/send", ToDeviceSendRequest{Messages: envelopes}, &resp); err != nil {
		return ToDeviceSendResponse{}, err
	}
	return resp, nil
}

// PollPendingToDevice fetches unacknowledged to-device envelopes for deviceID.
func (c *Client) PollPendingToDevice(ctx context.Context, deviceID string, take int) ([]ToDeviceEnvelope, error) {
	if take <= 0 {
		take = 100
	}
	params := url.Values{}
	params.Set("device_id", deviceID)
	params.Set("take", strconv.Itoa(take))
	var out []ToDeviceEnvelope
	if _, err := c.getJSON(ctx, "/stargate/e2ee/to-device/pending", params, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// AckToDevice acknowledges receipt of to-device envelope IDs for deviceID.
func (c *Client) AckToDevice(ctx context.Context, deviceID string, envelopeIDs []string) error {
	return c.postJSON(ctx, "/stargate/e2ee/to-device/ack", ToDeviceAckRequest{
		DeviceID:    deviceID,
		EnvelopeIDs: envelopeIDs,
	}, nil)
}

// SendE2EEGroupMessage broadcasts a Megolm GroupMessageEnvelope to a group.
func (c *Client) SendE2EEGroupMessage(ctx context.Context, env GroupMessageEnvelope) (GroupMessageEnvelope, error) {
	var out GroupMessageEnvelope
	path := "/stargate/e2ee/groups/" + url.PathEscape(env.GroupID) + "/messages"
	if err := c.postJSON(ctx, path, env, &out); err != nil {
		return GroupMessageEnvelope{}, err
	}
	return out, nil
}

// ListE2EEGroupMessages fetches persisted ciphertext envelopes for a group.
func (c *Client) ListE2EEGroupMessages(ctx context.Context, groupID string, offset, take int) ([]GroupMessageEnvelope, int, error) {
	if take <= 0 {
		take = 50
	}
	params := url.Values{}
	params.Set("offset", strconv.Itoa(max(offset, 0)))
	params.Set("take", strconv.Itoa(take))
	var out []GroupMessageEnvelope
	path := "/stargate/e2ee/groups/" + url.PathEscape(groupID) + "/messages"
	total, err := c.getJSON(ctx, path, params, &out)
	if err != nil {
		return nil, 0, err
	}
	return out, total, nil
}

// EnableChatRoomE2EE opts a chat room into Olm/Megolm end-to-end encryption.
func (c *Client) EnableChatRoomE2EE(ctx context.Context, roomID string) (ChatRoom, error) {
	var room ChatRoom
	if err := c.postJSON(ctx, "/messager/chat/"+url.PathEscape(roomID)+"/e2ee/enable", map[string]any{}, &room); err != nil {
		return ChatRoom{}, err
	}
	return room, nil
}
