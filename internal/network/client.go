// package network is the Solar Network API client: the requests the app makes
// and the JSON shapes they answer with.
package network

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"solian/locales"
)

const (
	// DefaultServer is Solian's public API, the same default the Flutter client
	// ships with.
	DefaultServer = "https://api.solian.app"

	tokenRefreshSkew    = 30 * time.Second
	tokenRefreshTimeout = 15 * time.Second
)

// PostOrder names the timelines the first screen offers.
type PostOrder string

const (
	// OrderLatest is the public timeline, newest first.
	OrderLatest PostOrder = "latest"
	// OrderPopular ranks posts by votes and awards.
	OrderPopular PostOrder = "popular"
)

func (o PostOrder) apiValue() string {
	if o == OrderPopular {
		return "popularity"
	}
	return "date"
}

// ReplyFilter controls the replies query parameter on /sphere/posts.
// The zero value excludes replies (replies=false), matching Solian's default.
type ReplyFilter int

const (
	RepliesExclude ReplyFilter = iota // replies=false (root posts only)
	RepliesAny                        // omit replies (both root posts and replies)
	RepliesOnly                       // replies=true (include replies)
)

// Query selects one page of the public post list.
type Query struct {
	Order        PostOrder
	OrderAsc     bool
	Offset       int
	Take         int
	Category     string
	Tag          string
	Publisher    string
	Realm        string
	QueryString  string
	SearchEngine string
	Type         *int
	Replies      ReplyFilter
	OnlyMedia    bool
	Pinned       *bool
	Shuffle      bool
	PeriodStart  *int64
	PeriodEnd    *int64
}

// Page is one response of ListPosts or ListPostReplies: its posts and the
// server's total count from X-Total (0 when the server sends none).
type Page struct {
	Posts []Post
	Total int
}

// CategoryPage is one response of ListCategories.
type CategoryPage struct {
	Categories []Category
	Total      int
}

// TagPage is one response of ListTags.
type TagPage struct {
	Tags  []Tag
	Total int
}

// Client talks to a Solar Network server's Sphere, Passport, and Wallet endpoints.
// One client is shared by every page and fetch goroutine of the app: set
// the session token through SetToken or SetSession, which guard it for
// concurrent reads and coordinate singleflight token refreshes.
type Client struct {
	Server string
	Token  string
	HTTP   *http.Client

	mu               sync.RWMutex
	refreshToken     string
	tokenExpiresAt   time.Time
	refreshExpiresAt time.Time
	onTokenRefresh   func(token, refreshToken string, expiresAt, refreshExpiresAt time.Time)
	onAuthFailed     func()
	refreshGen       uint64

	refreshMu   sync.Mutex
	refreshWait chan struct{}
	refreshErr  error
}

// SetToken replaces the bearer token a request carries, safely while
// other goroutines are reading it. It clears any stored refresh token and
// expiry metadata.
func (c *Client) SetToken(token string) {
	c.mu.Lock()
	c.Token = strings.TrimSpace(token)
	c.refreshToken = ""
	c.tokenExpiresAt = time.Time{}
	c.refreshExpiresAt = time.Time{}
	c.refreshGen++
	c.mu.Unlock()
}

// SetSession replaces the full session token pair and expiry timestamps.
// Zero expiry times fall back to JWT exp claims when present.
func (c *Client) SetSession(token, refreshToken string, expiresAt, refreshExpiresAt time.Time) {
	token = strings.TrimSpace(token)
	refreshToken = strings.TrimSpace(refreshToken)
	if token != "" && expiresAt.IsZero() {
		if t, ok := DecodeJWTExpiry(token); ok {
			expiresAt = t
		}
	}
	if refreshToken != "" && refreshExpiresAt.IsZero() {
		if t, ok := DecodeJWTExpiry(refreshToken); ok {
			refreshExpiresAt = t
		}
	}
	if token == "" {
		refreshToken = ""
		expiresAt = time.Time{}
		refreshExpiresAt = time.Time{}
	}
	c.mu.Lock()
	c.Token = token
	c.refreshToken = refreshToken
	c.tokenExpiresAt = expiresAt
	c.refreshExpiresAt = refreshExpiresAt
	c.refreshGen++
	c.mu.Unlock()
}

// SetRefreshCallbacks installs callbacks invoked outside client locks when a
// background refresh rotates the session or when the refresh token is
// definitively rejected by the server.
func (c *Client) SetRefreshCallbacks(onRefresh func(token, refreshToken string, expiresAt, refreshExpiresAt time.Time), onFailed func()) {
	c.mu.Lock()
	c.onTokenRefresh = onRefresh
	c.onAuthFailed = onFailed
	c.mu.Unlock()
}

// TokenPair returns the current session credentials and expiry timestamps.
func (c *Client) TokenPair() (token, refreshToken string, expiresAt, refreshExpiresAt time.Time) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return strings.TrimSpace(c.Token), strings.TrimSpace(c.refreshToken), c.tokenExpiresAt, c.refreshExpiresAt
}

// authToken reads Token under the guard.
func (c *Client) authToken() string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return strings.TrimSpace(c.Token)
}

// ensureValidToken refreshes the access token proactively when it is within
// tokenRefreshSkew of expiring and a usable refresh token is available.
// Transient refresh failures fall back to returning the current token so a
// request can still succeed if the server accepts it.
func (c *Client) ensureValidToken(ctx context.Context) string {
	now := time.Now()
	c.mu.RLock()
	tok := strings.TrimSpace(c.Token)
	ref := strings.TrimSpace(c.refreshToken)
	exp := c.tokenExpiresAt
	refExp := c.refreshExpiresAt
	c.mu.RUnlock()

	if tok == "" || ref == "" || exp.IsZero() {
		return tok
	}
	if now.Add(tokenRefreshSkew).Before(exp) {
		return tok
	}
	if !refExp.IsZero() && !now.Before(refExp) {
		return tok
	}
	nextTok, err := c.RefreshTokenIfNeeded(ctx, tok)
	if err != nil || nextTok == "" {
		return c.authToken()
	}
	return nextTok
}

// RefreshTokenIfNeeded refreshes the session token if it still matches
// failedToken. Concurrent callers share one in-flight /stargate/auth/token
// request while still honoring their own context cancellation when waiting.
func (c *Client) RefreshTokenIfNeeded(ctx context.Context, failedToken string) (string, error) {
	failedToken = strings.TrimSpace(failedToken)
	c.refreshMu.Lock()
	for {
		c.mu.RLock()
		curTok := strings.TrimSpace(c.Token)
		curRef := strings.TrimSpace(c.refreshToken)
		curRefExp := c.refreshExpiresAt
		startGen := c.refreshGen
		c.mu.RUnlock()

		if curTok != "" && failedToken != "" && curTok != failedToken {
			c.refreshMu.Unlock()
			return curTok, nil
		}
		if curRef == "" {
			c.refreshMu.Unlock()
			return curTok, errors.New("network: no refresh token")
		}
		if !curRefExp.IsZero() && !time.Now().Before(curRefExp) {
			c.refreshMu.Unlock()
			return curTok, ErrAuthRejected
		}
		if wait := c.refreshWait; wait != nil {
			c.refreshMu.Unlock()
			select {
			case <-wait:
				c.refreshMu.Lock()
				lastErr := c.refreshErr
				c.mu.RLock()
				nextTok := strings.TrimSpace(c.Token)
				c.mu.RUnlock()
				if lastErr == nil && nextTok != "" && (failedToken == "" || nextTok != failedToken) {
					c.refreshMu.Unlock()
					return nextTok, nil
				}
				if lastErr != nil {
					c.refreshMu.Unlock()
					return nextTok, lastErr
				}
				continue
			case <-ctx.Done():
				return curTok, ctx.Err()
			}
		}

		wait := make(chan struct{})
		c.refreshWait = wait
		c.refreshErr = nil
		c.refreshMu.Unlock()

		// Run the token exchange without caller cancellation so a canceled
		// page fetch cannot abort a rotating refresh token exchange mid-flight.
		refreshCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), tokenRefreshTimeout)
		tok, err := c.RefreshAuthToken(refreshCtx, curRef)
		cancel()

		var (
			nextTok   string
			nextRef   string
			nextExp   time.Time
			nextRExp  time.Time
			onRefresh func(token, refreshToken string, expiresAt, refreshExpiresAt time.Time)
			onFailed  func()
		)

		c.mu.Lock()
		if c.refreshGen == startGen {
			if err == nil {
				nextTok = strings.TrimSpace(tok.Token)
				nextRef = strings.TrimSpace(tok.RefreshToken)
				if nextRef == "" {
					nextRef = curRef
				}
				nextExp, nextRExp = ResolveTokenExpiry(AuthToken{
					Token:            nextTok,
					RefreshToken:     nextRef,
					ExpiresIn:        tok.ExpiresIn,
					RefreshExpiresIn: tok.RefreshExpiresIn,
				}, time.Now())
				c.Token = nextTok
				c.refreshToken = nextRef
				c.tokenExpiresAt = nextExp
				c.refreshExpiresAt = nextRExp
				onRefresh = c.onTokenRefresh
			} else if errors.Is(err, ErrAuthRejected) {
				c.refreshToken = ""
				c.refreshExpiresAt = time.Time{}
				onFailed = c.onAuthFailed
			}
		} else {
			nextTok = strings.TrimSpace(c.Token)
		}
		c.mu.Unlock()

		c.refreshMu.Lock()
		c.refreshErr = err
		c.refreshWait = nil
		close(wait)
		c.refreshMu.Unlock()

		if err == nil && onRefresh != nil {
			onRefresh(nextTok, nextRef, nextExp, nextRExp)
		} else if errors.Is(err, ErrAuthRejected) && onFailed != nil {
			onFailed()
		}
		if err != nil {
			return nextTok, err
		}
		return nextTok, nil
	}
}

// doWithAuthRetry sends a request built with the current valid access token.
// On a same-host 401 answer, when allowRetry is true and a refresh token is
// present, it performs a singleflight refresh and replays the request once.
func (c *Client) doWithAuthRetry(ctx context.Context, hc *http.Client, allowRetry bool, buildReq func(tok string) (*http.Request, error)) (*http.Response, error) {
	if hc == nil {
		hc = c.HTTP
	}
	if hc == nil {
		hc = http.DefaultClient
	}
	sentTok := c.ensureValidToken(ctx)
	req, err := buildReq(sentTok)
	if err != nil {
		return nil, err
	}
	resp, err := hc.Do(req)
	if err != nil {
		return nil, err
	}
	if !allowRetry || resp.StatusCode != http.StatusUnauthorized || sentTok == "" {
		return resp, nil
	}
	if resp.Request != nil && resp.Request.URL != nil && !sameHost(resp.Request.URL, c.Server) {
		return resp, nil
	}
	nextTok, refreshErr := c.RefreshTokenIfNeeded(ctx, sentTok)
	if refreshErr != nil || nextTok == "" || nextTok == sentTok {
		return resp, nil
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))
	_ = resp.Body.Close()

	retryReq, err := buildReq(nextTok)
	if err != nil {
		return nil, err
	}
	return hc.Do(retryReq)
}

// NewClient returns a client for server, DefaultServer when server is empty.
func NewClient(server string) *Client {
	if strings.TrimSpace(server) == "" {
		server = DefaultServer
	}
	return &Client{
		Server: strings.TrimRight(server, "/"),
		HTTP:   &http.Client{Timeout: 20 * time.Second},
	}
}

func (c *Client) getJSON(ctx context.Context, path string, params url.Values, dst any) (int, error) {
	endpoint := c.Server + path
	if len(params) > 0 {
		endpoint += "?" + params.Encode()
	}
	resp, err := c.doWithAuthRetry(ctx, c.HTTP, true, func(tok string) (*http.Request, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Accept", "application/json")
		req.Header.Set("User-Agent", "SolianNext/0.1 (IUF)")
		if tok != "" {
			req.Header.Set("Authorization", "Bearer "+tok)
		}
		return req, nil
	})
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return 0, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return 0, newAPIError(resp, body, path)
	}
	if err := json.Unmarshal(body, dst); err != nil {
		return 0, &DecodeError{Path: path, Err: err}
	}
	total := 0
	if raw := resp.Header.Get("X-Total"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil {
			total = n
		}
	}
	return total, nil
}

func (c *Client) postJSON(ctx context.Context, path string, payload any, dst any) error {
	return c.doJSON(ctx, http.MethodPost, path, payload, dst)
}

func (c *Client) patchJSON(ctx context.Context, path string, payload any, dst any) error {
	return c.doJSON(ctx, http.MethodPatch, path, payload, dst)
}

func (c *Client) putJSON(ctx context.Context, path string, payload any, dst any) error {
	return c.doJSON(ctx, http.MethodPut, path, payload, dst)
}

func (c *Client) deleteJSON(ctx context.Context, path string, payload any, dst any) error {
	return c.doJSON(ctx, http.MethodDelete, path, payload, dst)
}

func (c *Client) doJSON(ctx context.Context, method, path string, payload any, dst any) error {
	var raw []byte
	if payload != nil {
		var err error
		raw, err = json.Marshal(payload)
		if err != nil {
			return err
		}
	}
	resp, err := c.doWithAuthRetry(ctx, c.HTTP, true, func(tok string) (*http.Request, error) {
		var bodyReader io.Reader
		if raw != nil {
			bodyReader = bytes.NewReader(raw)
		}
		req, err := http.NewRequestWithContext(ctx, method, c.Server+path, bodyReader)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Accept", "application/json")
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("User-Agent", "SolianNext/0.1 (IUF)")
		if tok != "" {
			req.Header.Set("Authorization", "Bearer "+tok)
		}
		return req, nil
	})
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return newAPIError(resp, body, path)
	}
	if dst != nil && len(bytes.TrimSpace(body)) > 0 {
		if err := json.Unmarshal(body, dst); err != nil {
			return &DecodeError{Path: path, Err: err}
		}
	}
	return nil
}

// doJSONNoAuth sends a JSON request without attaching a bearer token or
// triggering token refresh (used by token exchange and refresh endpoints).
func (c *Client) doJSONNoAuth(ctx context.Context, method, path string, payload any, dst any) error {
	var bodyReader io.Reader
	if payload != nil {
		raw, err := json.Marshal(payload)
		if err != nil {
			return err
		}
		bodyReader = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.Server+path, bodyReader)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "SolianNext/0.1 (IUF)")
	hc := c.HTTP
	if hc == nil {
		hc = http.DefaultClient
	}
	resp, err := hc.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return oauthAPIError(resp, body, path)
	}
	if dst != nil && len(bytes.TrimSpace(body)) > 0 {
		if err := json.Unmarshal(body, dst); err != nil {
			return &DecodeError{Path: path, Err: err}
		}
	}
	return nil
}

// ListPosts fetches one page of public posts. It sends replies=false, so the
// timeline holds root posts, as Solian's PostListQuery does by default.
func (c *Client) ListPosts(ctx context.Context, q Query) (Page, error) {
	take := q.Take
	if take <= 0 {
		take = 20
	}
	params := url.Values{}
	params.Set("offset", strconv.Itoa(max(q.Offset, 0)))
	params.Set("take", strconv.Itoa(take))
	switch q.Replies {
	case RepliesExclude:
		params.Set("replies", "false")
	case RepliesOnly:
		params.Set("replies", "true")
	case RepliesAny:
		// omit replies parameter to include both root posts and replies
	}
	params.Set("order", q.Order.apiValue())
	params.Set("orderDesc", strconv.FormatBool(!q.OrderAsc))
	if q.Category != "" {
		params.Set("categories", q.Category)
	}
	if q.Tag != "" {
		params.Set("tags", q.Tag)
	}
	if q.Publisher != "" {
		params.Set("pub", q.Publisher)
	}
	if q.Realm != "" {
		params.Set("realm", q.Realm)
	}
	if strings.TrimSpace(q.QueryString) != "" {
		params.Set("query", strings.TrimSpace(q.QueryString))
	}
	if eng := strings.TrimSpace(q.SearchEngine); eng != "" {
		params.Set("searchEngine", eng)
	}
	if q.Type != nil {
		params.Set("type", strconv.Itoa(*q.Type))
	}
	if q.OnlyMedia {
		params.Set("media", "true")
	}
	if q.Pinned != nil {
		params.Set("pinned", strconv.FormatBool(*q.Pinned))
	}
	if q.Shuffle {
		params.Set("shuffle", "true")
	}
	if q.PeriodStart != nil {
		params.Set("periodStart", strconv.FormatInt(*q.PeriodStart, 10))
	}
	if q.PeriodEnd != nil {
		params.Set("periodEnd", strconv.FormatInt(*q.PeriodEnd, 10))
	}

	var posts []Post
	total, err := c.getJSON(ctx, "/sphere/posts", params, &posts)
	if err != nil {
		return Page{}, err
	}
	return Page{Posts: posts, Total: total}, nil
}

// ListFeaturedPosts fetches the curated featured posts carousel for Explore.
func (c *Client) ListFeaturedPosts(ctx context.Context) ([]Post, error) {
	var posts []Post
	if _, err := c.getJSON(ctx, "/sphere/posts/featured", nil, &posts); err != nil {
		return nil, err
	}
	return posts, nil
}

// GetPost fetches a single post by ID.
func (c *Client) GetPost(ctx context.Context, id string) (Post, error) {
	var post Post
	if _, err := c.getJSON(ctx, "/sphere/posts/"+url.PathEscape(id), nil, &post); err != nil {
		return Post{}, err
	}
	return post, nil
}

// ListPostReplies fetches replies to a post.
func (c *Client) ListPostReplies(ctx context.Context, postID string, offset, take int) (Page, error) {
	if take <= 0 {
		take = 20
	}
	params := url.Values{}
	params.Set("offset", strconv.Itoa(max(offset, 0)))
	params.Set("take", strconv.Itoa(take))
	params.Set("orderDesc", "true")
	var posts []Post
	total, err := c.getJSON(ctx, "/sphere/posts/"+url.PathEscape(postID)+"/replies", params, &posts)
	if err != nil {
		return Page{}, err
	}
	return Page{Posts: posts, Total: total}, nil
}

// ListCategories fetches post categories ordered by usage.
func (c *Client) ListCategories(ctx context.Context, offset, take int) (CategoryPage, error) {
	if take <= 0 {
		take = 20
	}
	params := url.Values{}
	params.Set("offset", strconv.Itoa(max(offset, 0)))
	params.Set("take", strconv.Itoa(take))
	params.Set("order", "usage")
	var cats []Category
	total, err := c.getJSON(ctx, "/sphere/posts/categories", params, &cats)
	if err != nil {
		return CategoryPage{}, err
	}
	return CategoryPage{Categories: cats, Total: total}, nil
}

// ListTags fetches post tags ordered by usage.
func (c *Client) ListTags(ctx context.Context, offset, take int) (TagPage, error) {
	if take <= 0 {
		take = 20
	}
	params := url.Values{}
	params.Set("offset", strconv.Itoa(max(offset, 0)))
	params.Set("take", strconv.Itoa(take))
	params.Set("order", "usage")
	var tags []Tag
	total, err := c.getJSON(ctx, "/sphere/posts/tags", params, &tags)
	if err != nil {
		return TagPage{}, err
	}
	return TagPage{Tags: tags, Total: total}, nil
}

// GetPublisher fetches a publisher profile by name.
func (c *Client) GetPublisher(ctx context.Context, name string) (Publisher, error) {
	var pub Publisher
	if _, err := c.getJSON(ctx, "/sphere/publishers/"+url.PathEscape(name), nil, &pub); err != nil {
		return Publisher{}, err
	}
	return pub, nil
}

// ListPublicRealms fetches community realms, optionally filtered by query.
func (c *Client) ListPublicRealms(ctx context.Context, query string, offset, take int) (RealmPage, error) {
	if take <= 0 {
		take = 20
	}
	params := url.Values{}
	params.Set("offset", strconv.Itoa(max(offset, 0)))
	params.Set("take", strconv.Itoa(take))
	if strings.TrimSpace(query) != "" {
		params.Set("query", strings.TrimSpace(query))
	}
	var realms []Realm
	total, err := c.getJSON(ctx, "/stargate/realms/public", params, &realms)
	if err != nil {
		return RealmPage{}, err
	}
	return RealmPage{Realms: realms, Total: total}, nil
}

// GetRealm fetches a single realm by slug.
func (c *Client) GetRealm(ctx context.Context, slug string) (Realm, error) {
	var realm Realm
	if _, err := c.getJSON(ctx, "/stargate/realms/"+url.PathEscape(slug), nil, &realm); err != nil {
		return Realm{}, err
	}
	return realm, nil
}

// GetAccountStatus fetches an account's public status.
func (c *Client) GetAccountStatus(ctx context.Context, name string) (AccountStatus, error) {
	var status AccountStatus
	if _, err := c.getJSON(ctx, "/stargate/accounts/"+url.PathEscape(name)+"/statuses", nil, &status); err != nil {
		return AccountStatus{}, err
	}
	return status, nil
}

// GetAccountBadges fetches an account's public badges.
func (c *Client) GetAccountBadges(ctx context.Context, name string) ([]AccountBadge, error) {
	var badges []AccountBadge
	if _, err := c.getJSON(ctx, "/stargate/accounts/"+url.PathEscape(name)+"/badges", nil, &badges); err != nil {
		return nil, err
	}
	return badges, nil
}

// GetAccountBoard fetches an account's public profile board widgets.
func (c *Client) GetAccountBoard(ctx context.Context, name string) ([]AccountBoardItem, error) {
	var items []AccountBoardItem
	if _, err := c.getJSON(ctx, "/stargate/accounts/"+url.PathEscape(name)+"/board", nil, &items); err != nil {
		return nil, err
	}
	return items, nil
}

// GetAccountCredits fetches an account's public social credits score.
func (c *Client) GetAccountCredits(ctx context.Context, name string) (float64, error) {
	var credits float64
	if _, err := c.getJSON(ctx, "/stargate/accounts/"+url.PathEscape(name)+"/credits", nil, &credits); err != nil {
		return 0, err
	}
	return credits, nil
}

// ListAccountTimeline fetches an account's public status/activity timeline.
func (c *Client) ListAccountTimeline(ctx context.Context, name string, offset, take int) (AccountTimelinePage, error) {
	if take <= 0 {
		take = 20
	}
	params := url.Values{}
	params.Set("offset", strconv.Itoa(max(offset, 0)))
	params.Set("take", strconv.Itoa(take))
	var items []AccountTimelineItem
	total, err := c.getJSON(ctx, "/stargate/accounts/"+url.PathEscape(name)+"/timeline", params, &items)
	if err != nil {
		return AccountTimelinePage{}, err
	}
	return AccountTimelinePage{Items: items, Total: total}, nil
}

// GetRealmBoostStatus fetches boost details for a realm.
func (c *Client) GetRealmBoostStatus(ctx context.Context, slug string) (RealmBoostStatus, error) {
	var st RealmBoostStatus
	if _, err := c.getJSON(ctx, "/stargate/realms/"+url.PathEscape(slug)+"/boosts", nil, &st); err != nil {
		return RealmBoostStatus{}, err
	}
	return st, nil
}

// ListRealmLabels fetches labels defined in a realm.
func (c *Client) ListRealmLabels(ctx context.Context, slug string) ([]RealmLabel, error) {
	var labels []RealmLabel
	if _, err := c.getJSON(ctx, "/stargate/realms/"+url.PathEscape(slug)+"/labels", nil, &labels); err != nil {
		return nil, err
	}
	return labels, nil
}

// ListRealmMembers fetches members of a realm.
func (c *Client) ListRealmMembers(ctx context.Context, slug string, offset, take int) ([]RealmMember, error) {
	if take <= 0 {
		take = 20
	}
	params := url.Values{}
	params.Set("offset", strconv.Itoa(max(offset, 0)))
	params.Set("take", strconv.Itoa(take))
	var members []RealmMember
	if _, err := c.getJSON(ctx, "/stargate/realms/"+url.PathEscape(slug)+"/members", params, &members); err != nil {
		return nil, err
	}
	return members, nil
}

// ListWallets fetches the authenticated user's wallets.
func (c *Client) ListWallets(ctx context.Context) ([]Wallet, error) {
	var wallets []Wallet
	if _, err := c.getJSON(ctx, "/stargate/wallets/all", nil, &wallets); err != nil {
		return nil, err
	}
	return wallets, nil
}

// ListTransactions fetches wallet transactions.
func (c *Client) ListTransactions(ctx context.Context, offset, take int) ([]Transaction, error) {
	if take <= 0 {
		take = 20
	}
	params := url.Values{}
	params.Set("offset", strconv.Itoa(max(offset, 0)))
	params.Set("take", strconv.Itoa(take))
	var txs []Transaction
	if _, err := c.getJSON(ctx, "/stargate/wallets/transactions", params, &txs); err != nil {
		return nil, err
	}
	return txs, nil
}

// GetTransaction fetches a single transaction by ID.
func (c *Client) GetTransaction(ctx context.Context, id string) (Transaction, error) {
	var tx Transaction
	if _, err := c.getJSON(ctx, "/stargate/wallets/transactions/"+url.PathEscape(id), nil, &tx); err != nil {
		return Transaction{}, err
	}
	return tx, nil
}

// ListWalletFunds fetches wallet crowdfunding pools.
func (c *Client) ListWalletFunds(ctx context.Context, offset, take int) ([]WalletFund, error) {
	if take <= 0 {
		take = 20
	}
	params := url.Values{}
	params.Set("offset", strconv.Itoa(max(offset, 0)))
	params.Set("take", strconv.Itoa(take))
	var funds []WalletFund
	if _, err := c.getJSON(ctx, "/stargate/wallets/funds", params, &funds); err != nil {
		return nil, err
	}
	return funds, nil
}

// ListWalletOrders fetches wallet orders.
func (c *Client) ListWalletOrders(ctx context.Context, offset, take int) ([]WalletOrder, error) {
	if take <= 0 {
		take = 20
	}
	params := url.Values{}
	params.Set("offset", strconv.Itoa(max(offset, 0)))
	params.Set("take", strconv.Itoa(take))
	var orders []WalletOrder
	if _, err := c.getJSON(ctx, "/stargate/wallets/orders", params, &orders); err != nil {
		return nil, err
	}
	return orders, nil
}

// ListChatRoomsWithGroups fetches the authenticated user's joined chat rooms
// and custom chat groups from GET /messager/chat. It accepts both the current
// object envelope (`{"rooms":[...],"groups":[...]}`) and a legacy bare array.
func (c *Client) ListChatRoomsWithGroups(ctx context.Context) (ChatRoomList, error) {
	var raw json.RawMessage
	if _, err := c.getJSON(ctx, "/messager/chat", nil, &raw); err != nil {
		return ChatRoomList{}, err
	}
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return ChatRoomList{}, nil
	}
	if trimmed[0] == '[' {
		var rooms []ChatRoom
		if err := json.Unmarshal(trimmed, &rooms); err != nil {
			return ChatRoomList{}, errors.New(locales.ReadFailed("/messager/chat", err.Error()))
		}
		return ChatRoomList{Rooms: rooms}, nil
	}
	var list ChatRoomList
	if err := json.Unmarshal(trimmed, &list); err != nil {
		return ChatRoomList{}, errors.New(locales.ReadFailed("/messager/chat", err.Error()))
	}
	return list, nil
}

// ListChatRooms fetches the authenticated user's chat rooms.
func (c *Client) ListChatRooms(ctx context.Context) ([]ChatRoom, error) {
	list, err := c.ListChatRoomsWithGroups(ctx)
	if err != nil {
		return nil, err
	}
	return list.Rooms, nil
}

// GetChatUnreadCount returns the total unread chat message count across all
// rooms from GET /messager/chat/unread.
func (c *Client) GetChatUnreadCount(ctx context.Context) (int, error) {
	var count int
	if _, err := c.getJSON(ctx, "/messager/chat/unread", nil, &count); err != nil {
		return 0, err
	}
	if count < 0 {
		return 0, nil
	}
	return count, nil
}

// GetChatSummary fetches per-room unread counts and last messages.
func (c *Client) GetChatSummary(ctx context.Context) (map[string]ChatSummary, error) {
	var summary map[string]ChatSummary
	if _, err := c.getJSON(ctx, "/messager/chat/summary", nil, &summary); err != nil {
		return nil, err
	}
	if summary == nil {
		summary = map[string]ChatSummary{}
	}
	return summary, nil
}

// MarkAllChatsRead marks all joined chat rooms as read.
func (c *Client) MarkAllChatsRead(ctx context.Context) error {
	return c.postJSON(ctx, "/messager/chat/read-all", nil, nil)
}

// GetChatOnlineStatus fetches the online member count and peer presence for a room.
func (c *Client) GetChatOnlineStatus(ctx context.Context, roomID string) (ChatOnlineStatus, error) {
	var status ChatOnlineStatus
	if _, err := c.getJSON(ctx, "/messager/chat/"+url.PathEscape(roomID)+"/members/online", nil, &status); err != nil {
		return ChatOnlineStatus{}, err
	}
	return status, nil
}

// GetChatRoomIdentity fetches the signed-in user's ChatMember record in roomID.
func (c *Client) GetChatRoomIdentity(ctx context.Context, roomID string) (ChatMember, error) {
	var member ChatMember
	if _, err := c.getJSON(ctx, "/messager/chat/"+url.PathEscape(roomID)+"/members/me", nil, &member); err != nil {
		return ChatMember{}, err
	}
	return member, nil
}

// ListChatMessagesPage fetches one page of messages in a chat room along with X-Total.
func (c *Client) ListChatMessagesPage(ctx context.Context, roomID string, offset, take int) (ChatMessagePage, error) {
	if take <= 0 {
		take = 40
	}
	params := url.Values{}
	params.Set("offset", strconv.Itoa(max(offset, 0)))
	params.Set("take", strconv.Itoa(take))
	var msgs []ChatMessage
	total, err := c.getJSON(ctx, "/messager/chat/"+url.PathEscape(roomID)+"/messages", params, &msgs)
	if err != nil {
		return ChatMessagePage{}, err
	}
	return ChatMessagePage{Messages: msgs, Total: total}, nil
}

// ListChatMessages fetches messages in a chat room.
func (c *Client) ListChatMessages(ctx context.Context, roomID string, offset, take int) ([]ChatMessage, error) {
	page, err := c.ListChatMessagesPage(ctx, roomID, offset, take)
	if err != nil {
		return nil, err
	}
	return page.Messages, nil
}

// SendChatMessageWithOptions sends a message with optional client nonce and reply reference.
func (c *Client) SendChatMessageWithOptions(ctx context.Context, roomID string, req SendChatMessageRequest) (ChatMessage, error) {
	var msg ChatMessage
	err := c.postJSON(ctx, "/messager/chat/"+url.PathEscape(roomID)+"/messages", req, &msg)
	return msg, err
}

// SendChatMessage sends a text message to a chat room.
func (c *Client) SendChatMessage(ctx context.Context, roomID, content string) (ChatMessage, error) {
	return c.SendChatMessageWithOptions(ctx, roomID, SendChatMessageRequest{
		Content: content,
	})
}

// UpdateChatMessage edits an existing chat message's content.
func (c *Client) UpdateChatMessage(ctx context.Context, roomID, messageID, content string) (ChatMessage, error) {
	var msg ChatMessage
	err := c.patchJSON(ctx, "/messager/chat/"+url.PathEscape(roomID)+"/messages/"+url.PathEscape(messageID), map[string]string{
		"content": content,
	}, &msg)
	return msg, err
}

// DeleteChatMessage deletes a chat message.
func (c *Client) DeleteChatMessage(ctx context.Context, roomID, messageID string) error {
	return c.deleteJSON(ctx, "/messager/chat/"+url.PathEscape(roomID)+"/messages/"+url.PathEscape(messageID), nil, nil)
}

// ToggleChatReaction adds or removes a reaction symbol on a chat message.
func (c *Client) ToggleChatReaction(ctx context.Context, roomID, messageID, symbol string, attitude int) error {
	return c.postJSON(ctx, "/messager/chat/"+url.PathEscape(roomID)+"/messages/"+url.PathEscape(messageID)+"/reactions", map[string]any{
		"symbol":   symbol,
		"attitude": attitude,
	}, nil)
}

// ListChatReactions lists the reactions on a chat message, optionally only
// those with symbol, newest first per the server's default ordering.
func (c *Client) ListChatReactions(ctx context.Context, roomID, messageID, symbol string, offset, take int) (ChatReactionPage, error) {
	if take <= 0 {
		take = 40
	}
	params := url.Values{}
	if symbol != "" {
		params.Set("symbol", symbol)
	}
	params.Set("offset", strconv.Itoa(max(offset, 0)))
	params.Set("take", strconv.Itoa(take))
	var list []ChatReaction
	total, err := c.getJSON(ctx, "/messager/chat/"+url.PathEscape(roomID)+"/messages/"+url.PathEscape(messageID)+"/reactions", params, &list)
	if err != nil {
		return ChatReactionPage{}, err
	}
	return ChatReactionPage{Reactions: list, Total: total}, nil
}

// ListNotifications fetches the authenticated user's notifications.
func (c *Client) ListNotifications(ctx context.Context, offset, take int) ([]Notification, error) {
	if take <= 0 {
		take = 30
	}
	params := url.Values{}
	params.Set("offset", strconv.Itoa(max(offset, 0)))
	params.Set("take", strconv.Itoa(take))
	var list []Notification
	if _, err := c.getJSON(ctx, "/metoer/notifications", params, &list); err != nil {
		return nil, err
	}
	return list, nil
}

// MarkAllNotificationsRead marks every notification as read.
func (c *Client) MarkAllNotificationsRead(ctx context.Context) error {
	return c.postJSON(ctx, "/metoer/notifications/all/read", nil, nil)
}

// CreatePost publishes a new post to Solar Network.
func (c *Client) CreatePost(ctx context.Context, req CreatePostRequest) (Post, error) {
	var post Post
	err := c.postJSON(ctx, postPublisherPath("/sphere/posts", req.Publisher), req, &post)
	return post, err
}

// postPublisherPath appends the ?pub= publisher selector Solian's API takes
// on post create and update when a publisher name is given.
func postPublisherPath(path, publisher string) string {
	if publisher = strings.TrimSpace(publisher); publisher == "" {
		return path
	}
	return path + "?pub=" + url.QueryEscape(publisher)
}

// GetCurrentAccount fetches the signed-in user profile.
func (c *Client) GetCurrentAccount(ctx context.Context) (CurrentAccount, error) {
	var acc CurrentAccount
	if _, err := c.getJSON(ctx, "/stargate/accounts/me", nil, &acc); err != nil {
		return CurrentAccount{}, err
	}
	return acc, nil
}

// GetMyCredits fetches the signed-in user's social credits score.
func (c *Client) GetMyCredits(ctx context.Context) (float64, error) {
	var credits float64
	if _, err := c.getJSON(ctx, "/stargate/accounts/me/credits", nil, &credits); err != nil {
		return 0, err
	}
	return credits, nil
}

// GetMyBadges fetches the signed-in user's badges.
func (c *Client) GetMyBadges(ctx context.Context) ([]AccountBadge, error) {
	var badges []AccountBadge
	if _, err := c.getJSON(ctx, "/stargate/accounts/me/badges", nil, &badges); err != nil {
		return nil, err
	}
	return badges, nil
}

// GetMyLeveling fetches the signed-in user's leveling summary.
func (c *Client) GetMyLeveling(ctx context.Context) (AccountLeveling, error) {
	var lv AccountLeveling
	if _, err := c.getJSON(ctx, "/stargate/accounts/me/leveling", nil, &lv); err != nil {
		return AccountLeveling{}, err
	}
	return lv, nil
}

// ReactPost toggles a reaction on a post. The server responds 204 No Content
// when the reaction was removed and 200/201 when added.
func (c *Client) ReactPost(ctx context.Context, postID, symbol string, attitude int) (bool, error) {
	payload := map[string]any{
		"symbol":   symbol,
		"attitude": attitude,
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return false, err
	}
	path := "/sphere/posts/" + url.PathEscape(postID) + "/reactions"
	resp, err := c.doWithAuthRetry(ctx, c.HTTP, true, func(tok string) (*http.Request, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost,
			c.Server+path,
			bytes.NewReader(raw))
		if err != nil {
			return nil, err
		}
		req.Header.Set("Accept", "application/json")
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("User-Agent", "SolianNext/0.1 (IUF)")
		if tok != "" {
			req.Header.Set("Authorization", "Bearer "+tok)
		}
		return req, nil
	})
	if err != nil {
		return false, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode == http.StatusNoContent {
		return true, nil
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return false, newAPIError(resp, body, path)
	}
	return false, nil
}

// ListPostReactions fetches users who reacted to a post, optionally filtered
// by reaction symbol.
func (c *Client) ListPostReactions(ctx context.Context, postID, symbol string, offset, take int) (ReactionPage, error) {
	if take <= 0 {
		take = 20
	}
	params := url.Values{}
	params.Set("offset", strconv.Itoa(max(offset, 0)))
	params.Set("take", strconv.Itoa(take))
	if strings.TrimSpace(symbol) != "" {
		params.Set("symbol", strings.TrimSpace(symbol))
	}
	var items []PostReaction
	total, err := c.getJSON(ctx, "/sphere/posts/"+url.PathEscape(postID)+"/reactions", params, &items)
	if err != nil {
		return ReactionPage{}, err
	}
	return ReactionPage{Reactions: items, Total: total}, nil
}

// BoostPost boosts a post on the Solar Network.
func (c *Client) BoostPost(ctx context.Context, postID string) error {
	return c.postJSON(ctx, "/sphere/posts/"+url.PathEscape(postID)+"/boost", nil, nil)
}

// ToggleBookmark adds or removes a post bookmark for the signed-in user.
func (c *Client) ToggleBookmark(ctx context.Context, postID string, currentlyBookmarked bool) error {
	path := "/sphere/posts/" + url.PathEscape(postID) + "/bookmark"
	if currentlyBookmarked {
		return c.deleteJSON(ctx, path, nil, nil)
	}
	return c.postJSON(ctx, path, nil, nil)
}

// GetSurvey fetches a survey summary for a post survey embed.
func (c *Client) GetSurvey(ctx context.Context, id string) (SurveySummary, error) {
	var s SurveySummary
	if _, err := c.getJSON(ctx, "/sphere/surveys/"+url.PathEscape(id), nil, &s); err != nil {
		return SurveySummary{}, err
	}
	return s, nil
}

// GetFund fetches a crowdfunding envelope for a post fund embed.
func (c *Client) GetFund(ctx context.Context, id string) (WalletFund, error) {
	var f WalletFund
	if _, err := c.getJSON(ctx, "/stargate/wallets/funds/"+url.PathEscape(id), nil, &f); err != nil {
		return WalletFund{}, err
	}
	return f, nil
}

// GetCalendarEvent fetches a calendar event for a post calendar_event embed.
func (c *Client) GetCalendarEvent(ctx context.Context, id string) (CalendarEventSummary, error) {
	var ev CalendarEventSummary
	if _, err := c.getJSON(ctx, "/stargate/accounts/unknown/calendar/events/"+url.PathEscape(id), nil, &ev); err != nil {
		return CalendarEventSummary{}, err
	}
	return ev, nil
}
