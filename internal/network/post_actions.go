package network

import (
	"context"
	"net/url"
	"strconv"
	"time"
)

// ListDrafts fetches the signed-in account's cloud drafts and scheduled
// posts, newest first.
func (c *Client) ListDrafts(ctx context.Context, offset, take int) (Page, error) {
	if take <= 0 {
		take = 20
	}
	params := url.Values{}
	params.Set("offset", strconv.Itoa(max(offset, 0)))
	params.Set("take", strconv.Itoa(take))
	params.Set("include_scheduled", "true")
	var posts []Post
	total, err := c.getJSON(ctx, "/sphere/posts/drafts", params, &posts)
	if err != nil {
		return Page{}, err
	}
	return Page{Posts: posts, Total: total}, nil
}

// UpdatePost edits an existing post (including a draft).
func (c *Client) UpdatePost(ctx context.Context, id string, req CreatePostRequest) (Post, error) {
	var post Post
	path := postPublisherPath("/sphere/posts/"+url.PathEscape(id), req.Publisher)
	if err := c.patchJSON(ctx, path, req, &post); err != nil {
		return Post{}, err
	}
	return post, nil
}

// BatchDeletePosts removes several posts (drafts, scheduled or published) at
// once.
func (c *Client) BatchDeletePosts(ctx context.Context, ids []string) error {
	return c.postJSON(ctx, "/sphere/posts/batch/delete", map[string]any{"post_ids": ids}, nil)
}

// BatchUpdatePostVisibility updates publish/draft timestamps on several posts
// at once. Any nil field is left unchanged (for example, publishing now sets
// PublishedAt and clears the schedule via DraftedAt omitted).
func (c *Client) BatchUpdatePostVisibility(ctx context.Context, ids []string, visibility *int, draftedAt, publishedAt *time.Time) error {
	payload := map[string]any{"post_ids": ids}
	if visibility != nil {
		payload["visibility"] = *visibility
	}
	if draftedAt != nil {
		payload["drafted_at"] = draftedAt.UTC().Format(time.RFC3339)
	}
	if publishedAt != nil {
		payload["published_at"] = publishedAt.UTC().Format(time.RFC3339)
	}
	return c.postJSON(ctx, "/sphere/posts/batch/visibility", payload, nil)
}
