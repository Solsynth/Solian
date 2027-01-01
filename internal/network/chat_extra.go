package network

import (
	"context"
	"net/url"
	"strconv"
	"time"
)

// ChatRoomDraft is the create-room payload for POST /messager/chat: every
// field the room form edits, including the shareable slug and the uploaded
// picture/background file IDs. Empty optional file/realm IDs are omitted so
// the server keeps its defaults.
type ChatRoomDraft struct {
	Name                 string
	Description          string
	Slug                 string
	PictureID            string
	BackgroundID         string
	RealmID              string
	IsPublic             bool
	IsCommunity          bool
	IsReadReceiptsPublic bool
}

// ChatRoomFullUpdate patches a room's settings, including the file IDs the
// base ChatRoomUpdate cannot express. Nil fields stay untouched; a non-nil
// empty Slug clears the room's slug.
type ChatRoomFullUpdate struct {
	Name                 *string
	Description          *string
	Slug                 *string
	PictureID            *string
	BackgroundID         *string
	IsPublic             *bool
	IsCommunity          *bool
	IsReadReceiptsPublic *bool
}

// ChatGroupInput creates a custom chat room group (POST /messager/chat/groups).
type ChatGroupInput struct {
	Name  string
	Color string
	Icon  string
	Order *int
}

// ChatGroupUpdate patches a chat room group; nil fields stay untouched.
type ChatGroupUpdate struct {
	Name  *string
	Color *string
	Icon  *string
	Order *int
}

// ChatSearchQuery is the cloud message search query
// (GET /messager/chat/messages/search). RoomIDs restricts results to those
// rooms; After/Before bound CreatedAt.
type ChatSearchQuery struct {
	Query   string
	RoomIDs []string
	Sender  string
	After   *time.Time
	Before  *time.Time
	Offset  int
	Take    int
}

// ChatSearchRoomGroup is one room's matches from cloud search: the room
// snapshot and its matching messages, newest first.
type ChatSearchRoomGroup struct {
	Room     ChatRoom      `json:"room"`
	Messages []ChatMessage `json:"messages"`
}

// ChatSearchPage is one page of cloud message search results.
type ChatSearchPage struct {
	Groups []ChatSearchRoomGroup
	Total  int
}

// CreateChatRoomFull creates a group chat room with the full room-form
// payload (slug, visibility flags, picture/background file IDs, realm).
func (c *Client) CreateChatRoomFull(ctx context.Context, draft ChatRoomDraft) (ChatRoom, error) {
	body := map[string]any{
		"name":                    draft.Name,
		"description":             draft.Description,
		"slug":                    draft.Slug,
		"is_public":               draft.IsPublic,
		"is_community":            draft.IsCommunity,
		"is_read_receipts_public": draft.IsReadReceiptsPublic,
	}
	if draft.PictureID != "" {
		body["picture_id"] = draft.PictureID
	}
	if draft.BackgroundID != "" {
		body["background_id"] = draft.BackgroundID
	}
	if draft.RealmID != "" {
		body["realm_id"] = draft.RealmID
	}
	var room ChatRoom
	if err := c.postJSON(ctx, "/messager/chat", body, &room); err != nil {
		return ChatRoom{}, err
	}
	return room, nil
}

// UpdateChatRoomFull patches a chat room with the full room-form payload.
func (c *Client) UpdateChatRoomFull(ctx context.Context, id string, update ChatRoomFullUpdate) (ChatRoom, error) {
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
	if update.PictureID != nil {
		body["picture_id"] = *update.PictureID
	}
	if update.BackgroundID != nil {
		body["background_id"] = *update.BackgroundID
	}
	if update.IsPublic != nil {
		body["is_public"] = *update.IsPublic
	}
	if update.IsCommunity != nil {
		body["is_community"] = *update.IsCommunity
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

// ListChatGroups lists the signed-in account's custom chat room groups.
func (c *Client) ListChatGroups(ctx context.Context) ([]ChatGroup, error) {
	var items []ChatGroup
	if _, err := c.getJSON(ctx, "/messager/chat/groups", nil, &items); err != nil {
		return nil, err
	}
	return items, nil
}

// CreateChatGroup creates a custom chat room group.
func (c *Client) CreateChatGroup(ctx context.Context, input ChatGroupInput) (ChatGroup, error) {
	body := map[string]any{"name": input.Name}
	if input.Color != "" {
		body["color"] = input.Color
	}
	if input.Icon != "" {
		body["icon"] = input.Icon
	}
	if input.Order != nil {
		body["order"] = *input.Order
	}
	var group ChatGroup
	if err := c.postJSON(ctx, "/messager/chat/groups", body, &group); err != nil {
		return ChatGroup{}, err
	}
	return group, nil
}

// UpdateChatGroup patches a custom chat room group.
func (c *Client) UpdateChatGroup(ctx context.Context, groupID string, update ChatGroupUpdate) (ChatGroup, error) {
	body := map[string]any{}
	if update.Name != nil {
		body["name"] = *update.Name
	}
	if update.Color != nil {
		body["color"] = *update.Color
	}
	if update.Icon != nil {
		body["icon"] = *update.Icon
	}
	if update.Order != nil {
		body["order"] = *update.Order
	}
	var group ChatGroup
	if err := c.patchJSON(ctx, "/messager/chat/groups/"+url.PathEscape(groupID), body, &group); err != nil {
		return ChatGroup{}, err
	}
	return group, nil
}

// DeleteChatGroup deletes a custom chat room group.
func (c *Client) DeleteChatGroup(ctx context.Context, groupID string) error {
	return c.deleteJSON(ctx, "/messager/chat/groups/"+url.PathEscape(groupID), nil, nil)
}

// MoveChatRoomToGroup assigns the signed-in account's membership of roomID to
// a group; a nil groupID moves it back to ungrouped.
func (c *Client) MoveChatRoomToGroup(ctx context.Context, roomID string, groupID *string) error {
	return c.patchJSON(ctx, "/messager/chat/rooms/"+url.PathEscape(roomID)+"/group", map[string]any{
		"group_id": groupID,
	}, nil)
}

// SearchChatMessages searches plaintext messages across the rooms the
// signed-in account has joined. Results are grouped by room, newest first,
// with the pre-pagination match count in ChatSearchPage.Total (X-Total).
func (c *Client) SearchChatMessages(ctx context.Context, q ChatSearchQuery) (ChatSearchPage, error) {
	take := q.Take
	if take <= 0 {
		take = 20
	}
	if take > 100 {
		take = 100
	}
	params := url.Values{}
	params.Set("query", q.Query)
	params.Set("offset", strconv.Itoa(max(q.Offset, 0)))
	params.Set("take", strconv.Itoa(take))
	for _, id := range q.RoomIDs {
		if id != "" {
			params.Add("room_ids", id)
		}
	}
	if q.Sender != "" {
		params.Set("sender", q.Sender)
	}
	if q.After != nil {
		params.Set("after", q.After.UTC().Format(time.RFC3339))
	}
	if q.Before != nil {
		params.Set("before", q.Before.UTC().Format(time.RFC3339))
	}
	var groups []ChatSearchRoomGroup
	total, err := c.getJSON(ctx, "/messager/chat/messages/search", params, &groups)
	if err != nil {
		return ChatSearchPage{}, err
	}
	return ChatSearchPage{Groups: groups, Total: total}, nil
}
