package network

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

// FetchFile reads the file at rawURL for an attachment preview, up to limit
// bytes: a text document's body or an audio file to decode. The session's
// bearer token is sent only when rawURL is on the client's own server; the
// HTTP client drops it again when a redirect leaves that host for a signed
// storage URL.
func (c *Client) FetchFile(ctx context.Context, rawURL string, limit int64) ([]byte, error) {
	rawURL = strings.TrimSpace(rawURL)
	if rawURL == "" {
		return nil, errors.New("network: no file URL")
	}
	u, err := url.Parse(rawURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return nil, fmt.Errorf("network: unsupported file URL %q", rawURL)
	}
	var resp *http.Response
	if sameHost(u, c.Server) {
		resp, err = c.doWithAuthRetry(ctx, c.HTTP, true, func(tok string) (*http.Request, error) {
			req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
			if err != nil {
				return nil, err
			}
			req.Header.Set("User-Agent", "SolianNext/0.1 (IUF)")
			if tok != "" {
				req.Header.Set("Authorization", "Bearer "+tok)
			}
			return req, nil
		})
	} else {
		req, reqErr := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
		if reqErr != nil {
			return nil, reqErr
		}
		req.Header.Set("User-Agent", "SolianNext/0.1 (IUF)")
		client := c.HTTP
		if client == nil {
			client = http.DefaultClient
		}
		resp, err = client.Do(req)
	}
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("network: server answered %s", resp.Status)
	}
	if limit <= 0 {
		limit = 64 << 20
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("network: file is larger than %d bytes", limit)
	}
	return data, nil
}

// sameHost reports whether u is on the server's host, as the API server's
// own file routes are.
func sameHost(u *url.URL, server string) bool {
	s, err := url.Parse(strings.TrimRight(strings.TrimSpace(server), "/"))
	if err != nil || s.Host == "" {
		return false
	}
	return strings.EqualFold(u.Host, s.Host)
}
