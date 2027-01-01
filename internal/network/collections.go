package network

import (
	"context"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// PostCollection is a named, ordered group of a publisher's posts
// (SnPostCollection / PostCollection on the server).
type PostCollection struct {
	ID          string     `json:"id"`
	Slug        string     `json:"slug"`
	Name        string     `json:"name"`
	Description string     `json:"description"`
	PublisherID string     `json:"publisher_id"`
	Publisher   *Publisher `json:"publisher"`
	Background  *File      `json:"background"`
	Icon        *File      `json:"icon"`
	CreatedAt   *time.Time `json:"created_at"`
	UpdatedAt   *time.Time `json:"updated_at"`
	DeletedAt   *time.Time `json:"deleted_at"`
}

// DisplayName is the collection's visible title, falling back to its slug.
func (c PostCollection) DisplayName() string {
	if name := strings.TrimSpace(c.Name); name != "" {
		return name
	}
	return strings.TrimSpace(c.Slug)
}

// CollectionInput is the payload for creating a publisher collection.
type CollectionInput struct {
	Slug         string  `json:"slug,omitempty"`
	Name         string  `json:"name"`
	Description  string  `json:"description"`
	BackgroundID *string `json:"background_id,omitempty"`
	IconID       *string `json:"icon_id,omitempty"`
}

// CollectionUpdate describes a collection update. ClearBackground and
// ClearIcon send an explicit null so the server drops the existing artwork;
// leaving all artwork fields unset keeps the current artwork untouched.
type CollectionUpdate struct {
	Name            string
	Description     string
	BackgroundID    *string
	ClearBackground bool
	IconID          *string
	ClearIcon       bool
}

func (u CollectionUpdate) payload() map[string]any {
	payload := map[string]any{
		"name":        u.Name,
		"description": u.Description,
	}
	switch {
	case u.ClearBackground:
		payload["background_id"] = nil
	case u.BackgroundID != nil:
		payload["background_id"] = *u.BackgroundID
	}
	switch {
	case u.ClearIcon:
		payload["icon_id"] = nil
	case u.IconID != nil:
		payload["icon_id"] = *u.IconID
	}
	return payload
}

func collectionPath(publisher, slug string) string {
	base := "/sphere/publishers/" + url.PathEscape(publisher) + "/collections"
	if slug != "" {
		base += "/" + url.PathEscape(slug)
	}
	return base
}

// ListPublisherCollections lists every collection owned by a publisher.
func (c *Client) ListPublisherCollections(ctx context.Context, publisher string) ([]PostCollection, error) {
	var list []PostCollection
	if _, err := c.getJSON(ctx, collectionPath(publisher, ""), nil, &list); err != nil {
		return nil, err
	}
	return list, nil
}

// GetPublisherCollection fetches one collection by its slug.
func (c *Client) GetPublisherCollection(ctx context.Context, publisher, slug string) (PostCollection, error) {
	var collection PostCollection
	if _, err := c.getJSON(ctx, collectionPath(publisher, slug), nil, &collection); err != nil {
		return PostCollection{}, err
	}
	return collection, nil
}

// CreatePublisherCollection creates a collection under a publisher.
func (c *Client) CreatePublisherCollection(ctx context.Context, publisher string, in CollectionInput) (PostCollection, error) {
	in.Slug = strings.ToLower(strings.TrimSpace(in.Slug))
	var collection PostCollection
	if err := c.postJSON(ctx, collectionPath(publisher, ""), in, &collection); err != nil {
		return PostCollection{}, err
	}
	return collection, nil
}

// UpdatePublisherCollection renames a collection and changes its artwork.
func (c *Client) UpdatePublisherCollection(ctx context.Context, publisher, slug string, upd CollectionUpdate) (PostCollection, error) {
	var collection PostCollection
	if err := c.patchJSON(ctx, collectionPath(publisher, slug), upd.payload(), &collection); err != nil {
		return PostCollection{}, err
	}
	return collection, nil
}

// DeletePublisherCollection removes a collection; its posts stay published.
func (c *Client) DeletePublisherCollection(ctx context.Context, publisher, slug string) error {
	return c.deleteJSON(ctx, collectionPath(publisher, slug), nil, nil)
}

// ListCollectionPosts lists the visible posts of a collection, newest first.
func (c *Client) ListCollectionPosts(ctx context.Context, publisher, slug string, offset, take int) (Page, error) {
	if take <= 0 {
		take = 20
	}
	params := url.Values{}
	params.Set("offset", strconv.Itoa(max(offset, 0)))
	params.Set("take", strconv.Itoa(take))
	var posts []Post
	total, err := c.getJSON(ctx, collectionPath(publisher, slug)+"/posts", params, &posts)
	if err != nil {
		return Page{}, err
	}
	return Page{Posts: posts, Total: total}, nil
}

// AddPostToCollection appends a post to a collection. The server orders
// collection posts automatically by publish time, so no position is sent.
func (c *Client) AddPostToCollection(ctx context.Context, publisher, slug, postID string) error {
	return c.postJSON(ctx, collectionPath(publisher, slug)+"/posts",
		map[string]any{"post_id": postID}, nil)
}

// RemovePostFromCollection removes a post from a collection.
func (c *Client) RemovePostFromCollection(ctx context.Context, publisher, slug, postID string) error {
	return c.deleteJSON(ctx, collectionPath(publisher, slug)+"/posts/"+url.PathEscape(postID), nil, nil)
}

// BatchAddPostsToCollection appends several posts to a collection at once.
func (c *Client) BatchAddPostsToCollection(ctx context.Context, publisher, slug string, postIDs []string) error {
	return c.postJSON(ctx, collectionPath(publisher, slug)+"/posts/batch",
		map[string]any{"post_ids": postIDs}, nil)
}

// BatchRemovePostsFromCollection removes several posts from a collection.
func (c *Client) BatchRemovePostsFromCollection(ctx context.Context, publisher, slug string, postIDs []string) error {
	return c.postJSON(ctx, collectionPath(publisher, slug)+"/posts/batch/remove",
		map[string]any{"post_ids": postIDs}, nil)
}

// DeletePost deletes one post owned by the signed-in account's publisher. It
// is the single-post counterpart of BatchDeletePosts for publisher management.
func (c *Client) DeletePost(ctx context.Context, id string) error {
	return c.deleteJSON(ctx, "/sphere/posts/"+url.PathEscape(id), nil, nil)
}
