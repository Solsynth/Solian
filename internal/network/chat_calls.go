package network

import (
	"context"
	"net/url"
	"time"
)

// The call management endpoints live in LightHouse's messager realtime
// module under /messager/chat/realtime. They manage call records,
// participants, invites and moderation (mute/kick); a LiveKit WebRTC client
// is still required to actually stream audio or video.
const chatRealtimeBase = "/messager/chat/realtime"

func chatRealtimeRoomPath(roomID string) string {
	return chatRealtimeBase + "/" + url.PathEscape(roomID)
}

// ChatCall is one room call record (LightHouse RealtimeCall). LightHouse
// keeps a single open call per room: GET and POST return that row with its
// provider session ensured, so EndedAt stays nil until the last participant
// leaves.
type ChatCall struct {
	ID           string      `json:"id"`
	EndedAt      *time.Time  `json:"ended_at"`
	SenderID     string      `json:"sender_id"`
	Sender       *ChatMember `json:"sender"`
	RoomID       string      `json:"room_id"`
	Room         *ChatRoom   `json:"room"`
	ProviderName *string     `json:"provider_name"`
	SessionID    *string     `json:"session_id"`
	Upstream     any         `json:"upstream_config"`
	CreatedAt    *time.Time  `json:"created_at"`
	UpdatedAt    *time.Time  `json:"updated_at"`
	DeletedAt    *time.Time  `json:"deleted_at"`
}

// ChatCallParticipant is one participant of a room call (LightHouse
// CallParticipant). LightHouse reports no per-participant mute flag and no
// camera state, so moderating clients track those locally.
type ChatCallParticipant struct {
	Identity  string      `json:"identity"`
	Name      string      `json:"name"`
	AccountID *string     `json:"account_id"`
	Profile   *ChatMember `json:"profile"`
	JoinedAt  *time.Time  `json:"joined_at"`
	TrackSid  *string     `json:"track_sid"`
}

// ChatCallActiveParticipant is the lightweight participant entry carried by
// an active-call summary (LightHouse ActiveCallParticipant).
type ChatCallActiveParticipant struct {
	Identity  string  `json:"identity"`
	Name      string  `json:"name"`
	AccountID *string `json:"account_id"`
}

// ChatCallSummary is one room's live call snapshot (LightHouse
// ActiveCallSummary), returned by ListActiveChatCalls and pushed as the
// call.participants.updated WebSocket event.
type ChatCallSummary struct {
	RoomID           string                      `json:"room_id"`
	CallID           string                      `json:"call_id"`
	ParticipantCount int                         `json:"participant_count"`
	Participants     []ChatCallActiveParticipant `json:"participants"`
}

// ChatCallJoin is the answer of JoinChatCall (LightHouse
// JoinCallResponse): the provider's endpoint and media token plus the call's
// participant snapshot. SolianNext has no WebRTC client, so it never opens a
// media connection with the token.
type ChatCallJoin struct {
	Provider     string                `json:"provider"`
	Endpoint     string                `json:"endpoint"`
	Token        string                `json:"token"`
	CallID       string                `json:"call_id"`
	RoomName     string                `json:"room_name"`
	RoomTitle    *string               `json:"room_title"`
	IsAdmin      bool                  `json:"is_admin"`
	Participants []ChatCallParticipant `json:"participants"`
}

// ChatCallKickRequest is the optional body of KickFromChatCall
// (LightHouse KickParticipantRequest). A positive BanDurationMinutes also
// times the target out of the room for that many minutes and Reason becomes
// the timeout's cause.
type ChatCallKickRequest struct {
	BanDurationMinutes *int    `json:"ban_duration_minutes,omitempty"`
	Reason             *string `json:"reason,omitempty"`
}

// ListActiveChatCalls returns the live call summary of every room the
// signed-in account belongs to that currently has call participants. Rooms
// without a live call are absent from the map.
func (c *Client) ListActiveChatCalls(ctx context.Context) (map[string]ChatCallSummary, error) {
	var active map[string]ChatCallSummary
	if _, err := c.getJSON(ctx, chatRealtimeBase+"/active", nil, &active); err != nil {
		return nil, err
	}
	if active == nil {
		active = map[string]ChatCallSummary{}
	}
	return active, nil
}

// GetChatCall fetches the room's open call record. LightHouse ensures the
// record and its provider session exist on every call read, so no prior
// StartChatCall is required.
func (c *Client) GetChatCall(ctx context.Context, roomID string) (ChatCall, error) {
	var call ChatCall
	if _, err := c.getJSON(ctx, chatRealtimeRoomPath(roomID), nil, &call); err != nil {
		return ChatCall{}, err
	}
	return call, nil
}

// StartChatCall ensures the room's call record and provider session exist
// (POST). It does not add the caller to the call; JoinChatCall does that.
func (c *Client) StartChatCall(ctx context.Context, roomID string) (ChatCall, error) {
	var call ChatCall
	if err := c.postJSON(ctx, chatRealtimeRoomPath(roomID), nil, &call); err != nil {
		return ChatCall{}, err
	}
	return call, nil
}

// JoinChatCall registers the signed-in account with the room's call and
// returns the provider join credentials. LightHouse broadcasts the updated
// participant list and posts a system.call.member.joined message.
func (c *Client) JoinChatCall(ctx context.Context, roomID string) (ChatCallJoin, error) {
	var join ChatCallJoin
	if _, err := c.getJSON(ctx, chatRealtimeRoomPath(roomID)+"/join", nil, &join); err != nil {
		return ChatCallJoin{}, err
	}
	return join, nil
}

// LeaveChatCall removes the signed-in account from the room's call. The last
// participant leaving makes LightHouse end the call session.
func (c *Client) LeaveChatCall(ctx context.Context, roomID string) error {
	return c.deleteJSON(ctx, chatRealtimeRoomPath(roomID), nil, nil)
}

// ListChatCallParticipants lists the room's current call participants.
func (c *Client) ListChatCallParticipants(ctx context.Context, roomID string) ([]ChatCallParticipant, error) {
	var items []ChatCallParticipant
	if _, err := c.getJSON(ctx, chatRealtimeRoomPath(roomID)+"/participants", nil, &items); err != nil {
		return nil, err
	}
	return items, nil
}

// InviteToChatCall sends a call invite to accountID, which must be a member
// of the room.
func (c *Client) InviteToChatCall(ctx context.Context, roomID, accountID string) error {
	return c.postJSON(ctx, chatRealtimeRoomPath(roomID)+"/invite/"+url.PathEscape(accountID), nil, nil)
}

// KickFromChatCall removes accountID from the room's call. req may be nil to
// kick without a room timeout.
func (c *Client) KickFromChatCall(ctx context.Context, roomID, accountID string, req *ChatCallKickRequest) error {
	var body any
	if req != nil {
		body = req
	}
	return c.postJSON(ctx, chatRealtimeRoomPath(roomID)+"/kick/"+url.PathEscape(accountID), body, nil)
}

// MuteChatCallParticipant mutes accountID's media track in the room's call.
func (c *Client) MuteChatCallParticipant(ctx context.Context, roomID, accountID string) error {
	return c.postJSON(ctx, chatRealtimeRoomPath(roomID)+"/mute/"+url.PathEscape(accountID), nil, nil)
}

// UnmuteChatCallParticipant lifts the server-side mute on accountID.
func (c *Client) UnmuteChatCallParticipant(ctx context.Context, roomID, accountID string) error {
	return c.postJSON(ctx, chatRealtimeRoomPath(roomID)+"/unmute/"+url.PathEscape(accountID), nil, nil)
}
