package network

import (
	"context"
	"errors"
	"net/url"
	"strings"
	"time"
)

// WebDAVToken is one WebDAV access token. Secret carries the raw token only in
// the create answer: the list endpoint never returns it again.
type WebDAVToken struct {
	ID        string    `json:"id"`
	Label     string    `json:"label"`
	Secret    string    `json:"secret,omitempty"`
	CreatedAt time.Time `json:"created_at"`
}

// S3Token is one S3-compatible access key pair. AccessKey and SecretKey are
// only populated in the create answer; the list endpoint omits them.
type S3Token struct {
	ID        string    `json:"id"`
	Label     string    `json:"label"`
	PoolID    *string   `json:"pool_id,omitempty"`
	AccessKey string    `json:"access_key,omitempty"`
	SecretKey string    `json:"secret_key,omitempty"`
	CreatedAt time.Time `json:"created_at"`
}

// ListWebDAVTokens fetches the signed-in account's WebDAV tokens
// (GET /drive/webdav/tokens).
func (c *Client) ListWebDAVTokens(ctx context.Context) ([]WebDAVToken, error) {
	var tokens []WebDAVToken
	if _, err := c.getJSON(ctx, "/drive/webdav/tokens", nil, &tokens); err != nil {
		return nil, err
	}
	return tokens, nil
}

// CreateWebDAVToken mints a WebDAV token. The returned Secret is the only copy
// of the token; the server never shows it again.
func (c *Client) CreateWebDAVToken(ctx context.Context, label string) (WebDAVToken, error) {
	label = strings.TrimSpace(label)
	if label == "" {
		return WebDAVToken{}, errors.New("webdav: label is required")
	}
	var token WebDAVToken
	if err := c.postJSON(ctx, "/drive/webdav/tokens", map[string]any{"label": label}, &token); err != nil {
		return WebDAVToken{}, err
	}
	return token, nil
}

// DeleteWebDAVToken revokes one WebDAV token by ID.
func (c *Client) DeleteWebDAVToken(ctx context.Context, id string) error {
	id = strings.TrimSpace(id)
	if id == "" {
		return errors.New("webdav: token id is required")
	}
	return c.deleteJSON(ctx, "/drive/webdav/tokens/"+url.PathEscape(id), nil, nil)
}

// ListS3Tokens fetches the signed-in account's S3 token metadata
// (GET /drive/s3/tokens).
func (c *Client) ListS3Tokens(ctx context.Context) ([]S3Token, error) {
	var tokens []S3Token
	if _, err := c.getJSON(ctx, "/drive/s3/tokens", nil, &tokens); err != nil {
		return nil, err
	}
	return tokens, nil
}

// CreateS3Token mints an S3 access key pair. poolID optionally restricts the
// key to one storage pool; empty leaves it usable on every pool. The returned
// AccessKey and SecretKey are the only copies of the credentials.
func (c *Client) CreateS3Token(ctx context.Context, label, poolID string) (S3Token, error) {
	label = strings.TrimSpace(label)
	if label == "" {
		return S3Token{}, errors.New("s3: label is required")
	}
	payload := map[string]any{"label": label}
	if pool := strings.TrimSpace(poolID); pool != "" {
		payload["pool_id"] = pool
	}
	var token S3Token
	if err := c.postJSON(ctx, "/drive/s3/tokens", payload, &token); err != nil {
		return S3Token{}, err
	}
	return token, nil
}

// DeleteS3Token deletes one S3 token by ID, immediately revoking its keys.
func (c *Client) DeleteS3Token(ctx context.Context, id string) error {
	id = strings.TrimSpace(id)
	if id == "" {
		return errors.New("s3: token id is required")
	}
	return c.deleteJSON(ctx, "/drive/s3/tokens/"+url.PathEscape(id), nil, nil)
}
