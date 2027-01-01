package network

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strconv"
)

// Sticker endpoints live under /sphere/stickers. Packs list publicly;
// ownership, acquire and release require a bearer token.

// ListOwnedStickerPacks fetches the signed-in user's owned sticker packs,
// each with its stickers: GET /sphere/stickers/me.
func (c *Client) ListOwnedStickerPacks(ctx context.Context) ([]StickerOwnership, error) {
	var list []StickerOwnership
	if _, err := c.getJSON(ctx, "/sphere/stickers/me", nil, &list); err != nil {
		return nil, err
	}
	return list, nil
}

// ListStickerPacks fetches a page of the sticker marketplace:
// GET /sphere/stickers.
func (c *Client) ListStickerPacks(ctx context.Context, q StickerPackQuery) (StickerPackPage, error) {
	if q.Take <= 0 {
		q.Take = 20
	}
	params := url.Values{}
	params.Set("offset", strconv.Itoa(max(q.Offset, 0)))
	params.Set("take", strconv.Itoa(q.Take))
	if q.Publisher != "" {
		params.Set("pub", q.Publisher)
	}
	if q.Order != "" {
		params.Set("order", q.Order)
	}
	if q.Query != "" {
		params.Set("query", q.Query)
	}
	var packs []StickerPack
	total, err := c.getJSON(ctx, "/sphere/stickers", params, &packs)
	if err != nil {
		return StickerPackPage{}, err
	}
	return StickerPackPage{Packs: packs, Total: total}, nil
}

// GetStickerPack fetches one sticker pack by ID.
func (c *Client) GetStickerPack(ctx context.Context, packID string) (StickerPack, error) {
	var pack StickerPack
	if _, err := c.getJSON(ctx, "/sphere/stickers/"+url.PathEscape(packID), nil, &pack); err != nil {
		return StickerPack{}, err
	}
	return pack, nil
}

// GetStickerPackByPrefix fetches one sticker pack by its prefix.
func (c *Client) GetStickerPackByPrefix(ctx context.Context, prefix string) (StickerPack, error) {
	var pack StickerPack
	if _, err := c.getJSON(ctx, "/sphere/stickers/by-prefix/"+url.PathEscape(prefix), nil, &pack); err != nil {
		return StickerPack{}, err
	}
	return pack, nil
}

// ListStickerContent fetches every sticker in a pack:
// GET /sphere/stickers/{packId}/content.
func (c *Client) ListStickerContent(ctx context.Context, packID string) ([]Sticker, error) {
	var stickers []Sticker
	if _, err := c.getJSON(ctx, "/sphere/stickers/"+url.PathEscape(packID)+"/content", nil, &stickers); err != nil {
		return nil, err
	}
	return stickers, nil
}

// GetStickerByIdentifier resolves a sticker by ID or pack+slug placeholder:
// GET /sphere/stickers/lookup/{identifier}.
func (c *Client) GetStickerByIdentifier(ctx context.Context, identifier string) (Sticker, error) {
	var sticker Sticker
	if _, err := c.getJSON(ctx, "/sphere/stickers/lookup/"+url.PathEscape(identifier), nil, &sticker); err != nil {
		return Sticker{}, err
	}
	return sticker, nil
}

// AcquireStickerPack adds a pack to the signed-in user's collection.
func (c *Client) AcquireStickerPack(ctx context.Context, packID string) error {
	return c.postJSON(ctx, "/sphere/stickers/"+url.PathEscape(packID)+"/own", nil, nil)
}

// ReleaseStickerPack removes a pack from the signed-in user's collection.
func (c *Client) ReleaseStickerPack(ctx context.Context, packID string) error {
	return c.deleteJSON(ctx, "/sphere/stickers/"+url.PathEscape(packID)+"/own", nil, nil)
}

// IsStickerPackOwned reports whether the signed-in user owns a pack. A 404
// from the ownership endpoint means not owned, not an error.
func (c *Client) IsStickerPackOwned(ctx context.Context, packID string) (bool, error) {
	var raw any
	_, err := c.getJSON(ctx, "/sphere/stickers/"+url.PathEscape(packID)+"/own", nil, &raw)
	if err == nil {
		return true, nil
	}
	var apiErr *APIError
	if errors.As(err, &apiErr) && apiErr.Status == http.StatusNotFound {
		return false, nil
	}
	return false, err
}

// ReorderOwnedStickerPacks saves the order of the signed-in user's owned
// packs: PATCH /sphere/stickers/me/order.
func (c *Client) ReorderOwnedStickerPacks(ctx context.Context, items []StickerOrderItem) error {
	payload := struct {
		Items []StickerOrderItem `json:"items"`
	}{Items: items}
	return c.patchJSON(ctx, "/sphere/stickers/me/order", payload, nil)
}
