package network

import (
	"context"
	"net/url"
	"strconv"
)

// ChatRoomUpdate patches chat room settings; nil fields stay untouched.
type ChatRoomUpdate struct {
	Name                 *string
	Description          *string
	Slug                 *string
	IsCommunity          *bool
	IsPublic             *bool
	IsReadReceiptsPublic *bool
}

// GetChatRoom fetches a chat room by ID.
func (c *Client) GetChatRoom(ctx context.Context, id string) (ChatRoom, error) {
	var room ChatRoom
	if _, err := c.getJSON(ctx, "/messager/chat/"+url.PathEscape(id), nil, &room); err != nil {
		return ChatRoom{}, err
	}
	return room, nil
}

// GetChatRoomBySlug resolves a public chat room from a share link's
// (scope, slug) pair via GET /messager/chat/public/{scope}/{slug}, matching
// Solian's ChatApi.getRoomBySlug.
func (c *Client) GetChatRoomBySlug(ctx context.Context, scope, slug string) (ChatRoom, error) {
	var room ChatRoom
	if _, err := c.getJSON(ctx, "/messager/chat/public/"+url.PathEscape(scope)+"/"+url.PathEscape(slug), nil, &room); err != nil {
		return ChatRoom{}, err
	}
	return room, nil
}

// CreateChatRoom creates a group chat room.
func (c *Client) CreateChatRoom(ctx context.Context, name, description string) (ChatRoom, error) {
	body := map[string]any{"name": name}
	if description != "" {
		body["description"] = description
	}
	var room ChatRoom
	if err := c.postJSON(ctx, "/messager/chat", body, &room); err != nil {
		return ChatRoom{}, err
	}
	return room, nil
}

// UpdateChatRoom patches chat room settings.
func (c *Client) UpdateChatRoom(ctx context.Context, id string, update ChatRoomUpdate) (ChatRoom, error) {
	body := map[string]any{}
	if update.Name != nil {
		body["name"] = *update.Name
	}
	if update.Description != nil {
		body["description"] = *update.Description
	}
	if update.Slug != nil {
		body["slug"] = *update.Slug
	}
	if update.IsCommunity != nil {
		body["is_community"] = *update.IsCommunity
	}
	if update.IsPublic != nil {
		body["is_public"] = *update.IsPublic
	}
	if update.IsReadReceiptsPublic != nil {
		body["is_read_receipts_public"] = *update.IsReadReceiptsPublic
	}
	var room ChatRoom
	if err := c.patchJSON(ctx, "/messager/chat/"+url.PathEscape(id), body, &room); err != nil {
		return ChatRoom{}, err
	}
	return room, nil
}

// DeleteChatRoom deletes a chat room.
func (c *Client) DeleteChatRoom(ctx context.Context, id string) error {
	return c.deleteJSON(ctx, "/messager/chat/"+url.PathEscape(id), nil, nil)
}

// LeaveChatRoom leaves a chat room as the signed-in account.
func (c *Client) LeaveChatRoom(ctx context.Context, id string) error {
	return c.deleteJSON(ctx, "/messager/chat/"+url.PathEscape(id)+"/members/me", nil, nil)
}

// ListChatRoomMembers fetches a chat room's members.
func (c *Client) ListChatRoomMembers(ctx context.Context, id string, offset, take int) ([]ChatMember, int, error) {
	if take <= 0 {
		take = 100
	}
	params := url.Values{}
	params.Set("offset", strconv.Itoa(max(offset, 0)))
	params.Set("take", strconv.Itoa(take))
	var items []ChatMember
	total, err := c.getJSON(ctx, "/messager/chat/"+url.PathEscape(id)+"/members", params, &items)
	if err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

// RemoveChatRoomMember removes a member from a chat room by account ID.
func (c *Client) RemoveChatRoomMember(ctx context.Context, roomID, accountID string) error {
	return c.deleteJSON(ctx, "/messager/chat/"+url.PathEscape(roomID)+"/members/"+url.PathEscape(accountID), nil, nil)
}

// UpdateChatMemberNotify updates the signed-in member's notification level.
func (c *Client) UpdateChatMemberNotify(ctx context.Context, roomID string, level int) (ChatMember, error) {
	var member ChatMember
	if err := c.patchJSON(ctx, "/messager/chat/"+url.PathEscape(roomID)+"/members/me/notify", map[string]any{
		"notify_level": level,
	}, &member); err != nil {
		return ChatMember{}, err
	}
	return member, nil
}

// UpdateChatMemberProfile updates the signed-in member's chat nickname; an
// empty nick clears it.
func (c *Client) UpdateChatMemberProfile(ctx context.Context, roomID, nick string) (ChatMember, error) {
	var payload any = nick
	if nick == "" {
		payload = nil
	}
	var member ChatMember
	if err := c.patchJSON(ctx, "/messager/chat/"+url.PathEscape(roomID)+"/members/me/profile", map[string]any{
		"nick": payload,
	}, &member); err != nil {
		return ChatMember{}, err
	}
	return member, nil
}

// InviteChatMember invites an account to a chat room.
func (c *Client) InviteChatMember(ctx context.Context, roomID, accountID string) (ChatMember, error) {
	var member ChatMember
	if err := c.postJSON(ctx, "/messager/chat/invites/"+url.PathEscape(roomID), map[string]any{
		"related_user_id": accountID,
	}, &member); err != nil {
		return ChatMember{}, err
	}
	return member, nil
}

// ListChatInvites lists pending chat invitations for the signed-in account.
func (c *Client) ListChatInvites(ctx context.Context) ([]ChatMember, error) {
	var items []ChatMember
	if _, err := c.getJSON(ctx, "/messager/chat/invites", nil, &items); err != nil {
		return nil, err
	}
	return items, nil
}

// AcceptChatInvite accepts a chat invitation.
func (c *Client) AcceptChatInvite(ctx context.Context, roomID string) error {
	return c.postJSON(ctx, "/messager/chat/invites/"+url.PathEscape(roomID)+"/accept", nil, nil)
}

// DeclineChatInvite declines a chat invitation.
func (c *Client) DeclineChatInvite(ctx context.Context, roomID string) error {
	return c.postJSON(ctx, "/messager/chat/invites/"+url.PathEscape(roomID)+"/decline", nil, nil)
}
