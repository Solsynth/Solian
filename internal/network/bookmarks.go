package network

import (
	"context"
	"net/url"
	"strconv"
)

// UserReactionListItem is one post the account reacted to, paired with that
// reaction (UserReactionListingItem).
type UserReactionListItem struct {
	Reaction PostReaction `json:"reaction"`
	Post     Post         `json:"post"`
}

// UserReactionPage is one response of ListUserReactions.
type UserReactionPage struct {
	Items []UserReactionListItem
	Total int
}

// ListBookmarks fetches the signed-in account's bookmarked posts.
func (c *Client) ListBookmarks(ctx context.Context, offset, take int) (Page, error) {
	if take <= 0 {
		take = 20
	}
	params := url.Values{}
	params.Set("offset", strconv.Itoa(max(offset, 0)))
	params.Set("take", strconv.Itoa(take))
	params.Set("order", "created")
	var posts []Post
	total, err := c.getJSON(ctx, "/sphere/posts/bookmarks", params, &posts)
	if err != nil {
		return Page{}, err
	}
	return Page{Posts: posts, Total: total}, nil
}

// ListUserReactions fetches the posts account name reacted to, newest first.
func (c *Client) ListUserReactions(ctx context.Context, name string, offset, take int) (UserReactionPage, error) {
	if take <= 0 {
		take = 20
	}
	params := url.Values{}
	params.Set("offset", strconv.Itoa(max(offset, 0)))
	params.Set("take", strconv.Itoa(take))
	params.Set("order", "created")
	var items []UserReactionListItem
	total, err := c.getJSON(ctx, "/sphere/posts/reactions/users/"+url.PathEscape(name), params, &items)
	if err != nil {
		return UserReactionPage{}, err
	}
	return UserReactionPage{Items: items, Total: total}, nil
}
