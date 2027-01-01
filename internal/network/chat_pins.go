package network

import (
	"context"
	"net/url"
	"strconv"
	"time"
)

// ChatMessagePin is one pinned message in a chat room (SnChatMessagePin).
// LightHouse hydrates Message and PinnedBy on the list endpoint; a freshly
// created pin from POST /messager/chat/{id}/pins carries only the pin fields.
type ChatMessagePin struct {
	ID               string       `json:"id"`
	MessageID        string       `json:"message_id"`
	ChatRoomID       string       `json:"chat_room_id"`
	PinnedByMemberID string       `json:"pinned_by_member_id"`
	ExpiresAt        *time.Time   `json:"expires_at"`
	Message          *ChatMessage `json:"message"`
	PinnedBy         *ChatMember  `json:"pinned_by"`
	CreatedAt        time.Time    `json:"created_at"`
	UpdatedAt        time.Time    `json:"updated_at"`
	DeletedAt        *time.Time   `json:"deleted_at"`
}

// ChatThreadReply is one flattened thread reply with its tree depth
// (LightHouse's ThreadReplyNode).
type ChatThreadReply struct {
	Message ChatMessage `json:"message"`
	Depth   int         `json:"depth"`
}

// ChatThreadPage is one response of GetChatMessageThread
// (ThreadReplyListResponse): the thread root and its flattened replies in
// server order, plus the X-Total count of root replies.
type ChatThreadPage struct {
	Root    ChatMessage       `json:"root"`
	Replies []ChatThreadReply `json:"replies"`
	Total   int               `json:"-"`
}

// ListChatPins lists the pinned messages of roomID, newest pin first.
// LightHouse reads includeExpired=true to include pins past their expiry.
func (c *Client) ListChatPins(ctx context.Context, roomID string, includeExpired bool) ([]ChatMessagePin, error) {
	params := url.Values{}
	if includeExpired {
		params.Set("includeExpired", "true")
	}
	var pins []ChatMessagePin
	if _, err := c.getJSON(ctx, "/messager/chat/"+url.PathEscape(roomID)+"/pins", params, &pins); err != nil {
		return nil, err
	}
	return pins, nil
}

// PinChatMessage pins messageID in roomID. expiresAt is optional; LightHouse
// expects an RFC3339 timestamp and omits the field when nothing expires.
func (c *Client) PinChatMessage(ctx context.Context, roomID, messageID string, expiresAt *time.Time) (ChatMessagePin, error) {
	body := map[string]any{"message_id": messageID}
	if expiresAt != nil {
		body["expires_at"] = expiresAt.UTC().Format(time.RFC3339)
	}
	var pin ChatMessagePin
	if err := c.postJSON(ctx, "/messager/chat/"+url.PathEscape(roomID)+"/pins", body, &pin); err != nil {
		return ChatMessagePin{}, err
	}
	return pin, nil
}

// UnpinChatMessage removes pinID from roomID (soft delete on the server).
func (c *Client) UnpinChatMessage(ctx context.Context, roomID, pinID string) error {
	return c.deleteJSON(ctx, "/messager/chat/"+url.PathEscape(roomID)+"/pins/"+url.PathEscape(pinID), nil, nil)
}

// GetChatMessage fetches one hydrated message in a chat room, including a
// tombstone's deleted_at when it was removed.
func (c *Client) GetChatMessage(ctx context.Context, roomID, messageID string) (ChatMessage, error) {
	var msg ChatMessage
	if _, err := c.getJSON(ctx, "/messager/chat/"+url.PathEscape(roomID)+"/messages/"+url.PathEscape(messageID), nil, &msg); err != nil {
		return ChatMessage{}, err
	}
	return msg, nil
}

// GetChatMessageThread fetches the thread root and its replies for
// messageID. LightHouse accepts take up to 100 (defaulting to 100 in Solian's
// panel) and reports the root-reply count in X-Total.
func (c *Client) GetChatMessageThread(ctx context.Context, roomID, messageID string, offset, take int) (ChatThreadPage, error) {
	if take <= 0 {
		take = 100
	}
	if take > 100 {
		take = 100
	}
	params := url.Values{}
	params.Set("offset", strconv.Itoa(max(offset, 0)))
	params.Set("take", strconv.Itoa(take))
	var page ChatThreadPage
	total, err := c.getJSON(ctx, "/messager/chat/"+url.PathEscape(roomID)+"/messages/"+url.PathEscape(messageID)+"/thread", params, &page)
	if err != nil {
		return ChatThreadPage{}, err
	}
	page.Total = total
	return page, nil
}

// SendChatThreadReply posts a text reply into the thread rooted at threadID.
// LightHouse places a message inside a thread when the send request carries
// thread_id; a plain replied_message_id would stay in the room timeline.
func (c *Client) SendChatThreadReply(ctx context.Context, roomID, threadID, content string) (ChatMessage, error) {
	var msg ChatMessage
	err := c.postJSON(ctx, "/messager/chat/"+url.PathEscape(roomID)+"/messages", map[string]any{
		"content":   content,
		"thread_id": threadID,
	}, &msg)
	return msg, err
}
