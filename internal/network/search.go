package network

import (
	"context"
	"net/url"
	"strconv"
	"strings"
)

// SearchPublishers searches local publishers via GET /sphere/publishers/search.
func (c *Client) SearchPublishers(ctx context.Context, query string) ([]PublisherProfile, error) {
	q := strings.TrimSpace(query)
	if q == "" {
		return nil, nil
	}
	params := url.Values{}
	params.Set("query", q)
	var pubs []PublisherProfile
	if _, err := c.getJSON(ctx, "/sphere/publishers/search", params, &pubs); err != nil {
		return nil, err
	}
	return pubs, nil
}

// SearchFediverseActors searches remote ActivityPub actors via
// GET /sphere/fediverse/actors/search.
func (c *Client) SearchFediverseActors(ctx context.Context, query string, limit int) ([]PublisherProfile, error) {
	q := strings.TrimSpace(query)
	if q == "" {
		return nil, nil
	}
	if limit <= 0 {
		limit = 20
	}
	params := url.Values{}
	params.Set("query", q)
	params.Set("limit", strconv.Itoa(limit))
	var actors []PublisherProfile
	if _, err := c.getJSON(ctx, "/sphere/fediverse/actors/search", params, &actors); err != nil {
		return nil, err
	}
	return actors, nil
}
