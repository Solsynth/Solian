package network

import (
	"context"
	"net/url"
	"strings"
)

// Publisher sticker endpoints share /sphere/stickers with the marketplace.
// Creating a pack names its publisher with ?pub=<name>; updating and deleting
// packs and stickers needs at least the editor role on that publisher. A
// publisher's packs are listed and read through the public marketplace
// routes.

// StickerPackInput is a publisher-owned sticker pack's editable metadata.
// IconID is a Drive file ID: empty creates a pack without a cover and keeps
// the existing cover on update. An empty Name or Prefix is omitted on update,
// so the stored value stays.
type StickerPackInput struct {
	IconID      string
	Name        string
	Description string
	Prefix      string
}

// StickerInput is one sticker's editable content. ImageID is a Drive file ID
// returned by UploadFile with usage "sticker": empty keeps the existing
// picture on update and is rejected on create. Name is optional and falls
// back to Slug when blank.
type StickerInput struct {
	Slug    string
	Name    string
	ImageID string
	Size    StickerSize
	Mode    StickerMode
}

// CreatorStickerPack is a publisher-owned pack with its full sticker list, as
// returned by GetPublisherStickerPack.
type CreatorStickerPack struct {
	Pack     StickerPack
	Stickers []Sticker
}

func stickerPackPath(packID string) string {
	return "/sphere/stickers/" + url.PathEscape(strings.TrimSpace(packID))
}

func stickerContentPath(packID string) string {
	return stickerPackPath(packID) + "/content"
}

func stickerContentItemPath(packID, stickerID string) string {
	return stickerContentPath(packID) + "/" + url.PathEscape(strings.TrimSpace(stickerID))
}

// ListPublisherStickerPacks fetches one page of a publisher's sticker packs:
// GET /sphere/stickers?pub=<name>. Each pack's stickers may be truncated to
// the first eight; GetPublisherStickerPack loads a full pack.
func (c *Client) ListPublisherStickerPacks(ctx context.Context, pubName string, q StickerPackQuery) (StickerPackPage, error) {
	q.Publisher = strings.TrimSpace(pubName)
	return c.ListStickerPacks(ctx, q)
}

// GetPublisherStickerPack loads a pack and its full sticker list through
// GET /sphere/stickers/{packId} and GET /sphere/stickers/{packId}/content.
func (c *Client) GetPublisherStickerPack(ctx context.Context, packID string) (CreatorStickerPack, error) {
	pack, err := c.GetStickerPack(ctx, packID)
	if err != nil {
		return CreatorStickerPack{}, err
	}
	stickers, err := c.ListStickerContent(ctx, packID)
	if err != nil {
		return CreatorStickerPack{}, err
	}
	pack.Stickers = stickers
	return CreatorStickerPack{Pack: pack, Stickers: stickers}, nil
}

type stickerPackCreateRequest struct {
	IconID      string `json:"icon_id,omitempty"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Prefix      string `json:"prefix"`
}

type stickerPackUpdateRequest struct {
	IconID      *string `json:"icon_id,omitempty"`
	Name        *string `json:"name,omitempty"`
	Description *string `json:"description,omitempty"`
	Prefix      *string `json:"prefix,omitempty"`
}

// CreateStickerPack creates a pack under a publisher the signed-in account
// owns: POST /sphere/stickers?pub=<name>.
func (c *Client) CreateStickerPack(ctx context.Context, pubName string, in StickerPackInput) (StickerPack, error) {
	payload := stickerPackCreateRequest{
		IconID:      strings.TrimSpace(in.IconID),
		Name:        strings.TrimSpace(in.Name),
		Description: strings.TrimSpace(in.Description),
		Prefix:      strings.TrimSpace(in.Prefix),
	}
	path := "/sphere/stickers?pub=" + url.QueryEscape(strings.TrimSpace(pubName))
	var pack StickerPack
	if err := c.postJSON(ctx, path, payload, &pack); err != nil {
		return StickerPack{}, err
	}
	return pack, nil
}

// UpdateStickerPack updates a pack's cover, name, description, and prefix:
// PATCH /sphere/stickers/{packId}.
func (c *Client) UpdateStickerPack(ctx context.Context, packID string, in StickerPackInput) (StickerPack, error) {
	description := strings.TrimSpace(in.Description)
	payload := stickerPackUpdateRequest{Description: &description}
	if name := strings.TrimSpace(in.Name); name != "" {
		payload.Name = &name
	}
	if prefix := strings.TrimSpace(in.Prefix); prefix != "" {
		payload.Prefix = &prefix
	}
	if icon := strings.TrimSpace(in.IconID); icon != "" {
		payload.IconID = &icon
	}
	var pack StickerPack
	if err := c.patchJSON(ctx, stickerPackPath(packID), payload, &pack); err != nil {
		return StickerPack{}, err
	}
	return pack, nil
}

// DeleteStickerPack deletes a pack together with its stickers:
// DELETE /sphere/stickers/{packId}.
func (c *Client) DeleteStickerPack(ctx context.Context, packID string) error {
	return c.deleteJSON(ctx, stickerPackPath(packID), nil, nil)
}

type stickerCreateRequest struct {
	Slug    string `json:"slug"`
	Name    string `json:"name,omitempty"`
	ImageID string `json:"image_id"`
	Size    int    `json:"size"`
	Mode    int    `json:"mode"`
}

type stickerUpdateRequest struct {
	Slug    *string `json:"slug,omitempty"`
	Name    *string `json:"name,omitempty"`
	ImageID *string `json:"image_id,omitempty"`
	Size    *int    `json:"size,omitempty"`
	Mode    *int    `json:"mode,omitempty"`
}

// CreateSticker adds a sticker to a pack from an uploaded Drive image:
// POST /sphere/stickers/{packId}/content.
func (c *Client) CreateSticker(ctx context.Context, packID string, in StickerInput) (Sticker, error) {
	payload := stickerCreateRequest{
		Slug:    strings.TrimSpace(in.Slug),
		Name:    strings.TrimSpace(in.Name),
		ImageID: strings.TrimSpace(in.ImageID),
		Size:    int(in.Size),
		Mode:    int(in.Mode),
	}
	var sticker Sticker
	if err := c.postJSON(ctx, stickerContentPath(packID), payload, &sticker); err != nil {
		return Sticker{}, err
	}
	return sticker, nil
}

// UpdateSticker updates a sticker's slug, name, picture, size, and mode:
// PATCH /sphere/stickers/{packId}/content/{id}. A blank Name clears the
// sticker's name so it shows its slug.
func (c *Client) UpdateSticker(ctx context.Context, packID, stickerID string, in StickerInput) (Sticker, error) {
	slug := strings.TrimSpace(in.Slug)
	name := strings.TrimSpace(in.Name)
	size := int(in.Size)
	mode := int(in.Mode)
	payload := stickerUpdateRequest{Slug: &slug, Name: &name, Size: &size, Mode: &mode}
	if image := strings.TrimSpace(in.ImageID); image != "" {
		payload.ImageID = &image
	}
	var sticker Sticker
	if err := c.patchJSON(ctx, stickerContentItemPath(packID, stickerID), payload, &sticker); err != nil {
		return Sticker{}, err
	}
	return sticker, nil
}

// DeleteSticker removes a sticker from a pack:
// DELETE /sphere/stickers/{packId}/content/{id}.
func (c *Client) DeleteSticker(ctx context.Context, packID, stickerID string) error {
	return c.deleteJSON(ctx, stickerContentItemPath(packID, stickerID), nil, nil)
}

// ReorderStickers saves a pack's sticker order:
// PATCH /sphere/stickers/{packId}/content/order. Packs have no publisher-side
// reorder route; only a pack's stickers can be reordered.
func (c *Client) ReorderStickers(ctx context.Context, packID string, items []StickerOrderItem) error {
	payload := struct {
		Items []StickerOrderItem `json:"items"`
	}{Items: items}
	return c.patchJSON(ctx, stickerContentPath(packID)+"/order", payload, nil)
}
