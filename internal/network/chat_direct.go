package network

import "context"

// CreateDirectChat opens (or returns) a direct message room with an account.
func (c *Client) CreateDirectChat(ctx context.Context, accountID string) (ChatRoom, error) {
	var room ChatRoom
	if err := c.postJSON(ctx, "/messager/chat/direct", map[string]any{
		"related_user_id": accountID,
	}, &room); err != nil {
		return ChatRoom{}, err
	}
	return room, nil
}
