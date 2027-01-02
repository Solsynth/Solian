package network

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

// oauthAuthorizeEndpoint is Stargate's OIDC authorization endpoint under the
// app's /stargate API prefix.
const oauthAuthorizeEndpoint = "/stargate/auth/open/authorize"

// OAuthAuthorizeRequest is one OAuth/OIDC authorization request as the consent
// page receives it: the fields GET /stargate/auth/open/authorize validates and
// POST /stargate/auth/open/authorize decides. UserCode carries the device-flow
// code when the page was opened from a device verification link instead of an
// OAuth client redirect.
type OAuthAuthorizeRequest struct {
	ClientID            string
	RedirectURI         string
	Scope               string
	State               string
	ResponseType        string
	Nonce               string
	CodeChallenge       string
	CodeChallengeMethod string
	UserCode            string
}

// OAuthAuthorizeRequestFromQuery reads the authorization request from a route's
// query, accepting the snake_case wire fields and the camelCase aliases the
// Flutter client reads. A device verification link may carry the code as
// user_code, userCode or code (Stargate's verification_uri_complete uses code).
func OAuthAuthorizeRequestFromQuery(q url.Values) OAuthAuthorizeRequest {
	first := func(names ...string) string {
		for _, name := range names {
			if v := strings.TrimSpace(q.Get(name)); v != "" {
				return v
			}
		}
		return ""
	}
	return OAuthAuthorizeRequest{
		ClientID:            first("client_id", "clientId"),
		RedirectURI:         first("redirect_uri", "redirectUri"),
		Scope:               first("scope"),
		State:               first("state"),
		ResponseType:        first("response_type", "responseType"),
		Nonce:               first("nonce"),
		CodeChallenge:       first("code_challenge", "codeChallenge"),
		CodeChallengeMethod: first("code_challenge_method", "codeChallengeMethod"),
		UserCode:            first("user_code", "userCode", "code"),
	}
}

// Query returns the request as the GET query of the authorize endpoint. Empty
// fields are left out so the server sees the same request Solian sends.
func (r OAuthAuthorizeRequest) Query() url.Values {
	q := url.Values{}
	add := func(name, value string) {
		if v := strings.TrimSpace(value); v != "" {
			q.Set(name, v)
		}
	}
	add("client_id", r.ClientID)
	add("redirect_uri", r.RedirectURI)
	add("scope", r.Scope)
	add("state", r.State)
	add("response_type", r.ResponseType)
	add("nonce", r.Nonce)
	add("code_challenge", r.CodeChallenge)
	add("code_challenge_method", r.CodeChallengeMethod)
	return q
}

// Form returns the POST form of the authorize endpoint: the request fields plus
// authorize=true when approved and authorize=false when denied. The device code
// is never sent here; it is decided through the device endpoints.
func (r OAuthAuthorizeRequest) Form(approve bool) url.Values {
	f := r.Query()
	f.Set("authorize", strconv.FormatBool(approve))
	return f
}

// AuthorizeClientInfo is GET /stargate/auth/open/authorize's answer: who is
// asking, where to learn more, and the permissions the request would grant.
type AuthorizeClientInfo struct {
	ClientID            string   `json:"client_id"`
	ClientName          string   `json:"client_name"`
	Name                string   `json:"name"`
	ClientSlug          string   `json:"client_slug"`
	Slug                string   `json:"slug"`
	HomeURI             string   `json:"home_uri"`
	PolicyURI           string   `json:"policy_uri"`
	TermsOfServiceURI   string   `json:"terms_of_service_uri"`
	Description         string   `json:"description"`
	Picture             *File    `json:"picture"`
	Background          *File    `json:"background"`
	Scopes              []string `json:"scopes"`
	Scope               string   `json:"scope"`
	State               string   `json:"state"`
	Nonce               string   `json:"nonce"`
	ResponseTypes       string   `json:"response_types"`
	CodeChallenge       string   `json:"code_challenge"`
	CodeChallengeMethod string   `json:"code_challenge_method"`
}

// DisplayName returns the requesting application's name, falling back through
// the server's other name fields; "" when none of them are set.
func (i AuthorizeClientInfo) DisplayName() string {
	for _, v := range []string{i.ClientName, i.Name, i.ClientSlug, i.Slug, i.ClientID} {
		if s := strings.TrimSpace(v); s != "" {
			return s
		}
	}
	return ""
}

// ScopeList returns the requested scopes, falling back to the space-separated
// scope field when a server answers that shape instead of a list.
func (i AuthorizeClientInfo) ScopeList() []string {
	if len(i.Scopes) > 0 {
		out := make([]string, 0, len(i.Scopes))
		for _, scope := range i.Scopes {
			if s := strings.TrimSpace(scope); s != "" {
				out = append(out, s)
			}
		}
		return out
	}
	return strings.Fields(i.Scope)
}

// OAuthAuthorizeResponse is POST /stargate/auth/open/authorize's answer: the
// redirect URL that carries the authorization code (or the access_denied
// error) and state back to the client. Deployments that answer camelCase
// redirectUri or a bare code are normalized on decode.
type OAuthAuthorizeResponse struct {
	RedirectURI string `json:"redirect_uri"`
	Code        string `json:"code"`
	State       string `json:"state"`
}

// UnmarshalJSON reads snake_case or camelCase redirectUri and a bare code.
func (r *OAuthAuthorizeResponse) UnmarshalJSON(data []byte) error {
	var raw struct {
		RedirectURI      string `json:"redirect_uri"`
		RedirectURICamel string `json:"redirectUri"`
		Code             string `json:"code"`
		State            string `json:"state"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	r.RedirectURI = strings.TrimSpace(raw.RedirectURI)
	if r.RedirectURI == "" {
		r.RedirectURI = strings.TrimSpace(raw.RedirectURICamel)
	}
	r.Code = strings.TrimSpace(raw.Code)
	r.State = strings.TrimSpace(raw.State)
	return nil
}

// RedirectURL resolves where the client must return after the decision. The
// server normally answers a complete redirect_uri; when it answers only the
// authorization code (or error) the request's redirect_uri is completed with
// the code and state, as RFC 6749 specifies.
func (r OAuthAuthorizeResponse) RedirectURL(req OAuthAuthorizeRequest) string {
	if r.RedirectURI != "" {
		return r.RedirectURI
	}
	base := strings.TrimSpace(req.RedirectURI)
	if base == "" || (r.Code == "" && r.State == "") {
		return ""
	}
	parsed, err := url.Parse(base)
	if err != nil {
		return ""
	}
	q := parsed.Query()
	if r.Code != "" {
		q.Set("code", r.Code)
	}
	if r.State != "" {
		q.Set("state", r.State)
	}
	parsed.RawQuery = q.Encode()
	return parsed.String()
}

// GetAuthorizeClientInfo fetches the requesting application's details and the
// normalized permissions for an authorization request
// (GET /stargate/auth/open/authorize).
func (c *Client) GetAuthorizeClientInfo(ctx context.Context, params OAuthAuthorizeRequest) (AuthorizeClientInfo, error) {
	endpoint := c.Server + oauthAuthorizeEndpoint
	if q := params.Query(); len(q) > 0 {
		endpoint += "?" + q.Encode()
	}
	var out AuthorizeClientInfo
	if err := c.oauthDo(ctx, http.MethodGet, endpoint, nil, &out); err != nil {
		return AuthorizeClientInfo{}, err
	}
	return out, nil
}

// SubmitAuthorizeDecision approves or denies an authorization request
// (POST /stargate/auth/open/authorize, form-urlencoded, authenticated) and
// returns the redirect the client must be sent back to. Stargate gates this
// endpoint on a session token only; the device-flow approve and decline
// endpoints (ApproveDeviceAuth, DeclineDeviceAuth) are the sudo-gated ones.
func (c *Client) SubmitAuthorizeDecision(ctx context.Context, params OAuthAuthorizeRequest, approve bool) (OAuthAuthorizeResponse, error) {
	var out OAuthAuthorizeResponse
	if err := c.oauthDo(ctx, http.MethodPost, c.Server+oauthAuthorizeEndpoint, params.Form(approve), &out); err != nil {
		return OAuthAuthorizeResponse{}, err
	}
	return out, nil
}

// oauthDo sends one authorize-endpoint request. A nil form is a GET; otherwise
// the form is sent as application/x-www-form-urlencoded, the shape Stargate
// reads with PostForm. Failed answers surface OIDC error payloads as APIError
// Code and Message so the consent page can show the server's description.
func (c *Client) oauthDo(ctx context.Context, method, endpoint string, form url.Values, dst any) error {
	var encoded string
	hasForm := form != nil
	if hasForm {
		encoded = form.Encode()
	}
	resp, err := c.doWithAuthRetry(ctx, c.HTTP, true, func(tok string) (*http.Request, error) {
		var body io.Reader
		if hasForm {
			body = strings.NewReader(encoded)
		}
		req, err := http.NewRequestWithContext(ctx, method, endpoint, body)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Accept", "application/json")
		req.Header.Set("User-Agent", "SolianNext/0.1 (IUF)")
		if hasForm {
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		}
		if tok != "" {
			req.Header.Set("Authorization", "Bearer "+tok)
		}
		return req, nil
	})
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return oauthAPIError(resp, raw, oauthAuthorizeEndpoint)
	}
	if dst != nil && len(bytes.TrimSpace(raw)) > 0 {
		if err := json.Unmarshal(raw, dst); err != nil {
			return &DecodeError{Path: oauthAuthorizeEndpoint, Err: err}
		}
	}
	return nil
}

// oauthAPIError reads Stargate's ApiError payload and the OIDC error payload
// (`error` / `error_description`) into one APIError.
func oauthAPIError(resp *http.Response, body []byte, path string) *APIError {
	apiErr := newAPIError(resp, body, path)
	var oidc struct {
		Error            string `json:"error"`
		ErrorDescription string `json:"error_description"`
	}
	if json.Unmarshal(body, &oidc) == nil {
		if apiErr.Message == "" {
			apiErr.Message = strings.TrimSpace(oidc.ErrorDescription)
		}
		if apiErr.Code == "" {
			apiErr.Code = strings.TrimSpace(oidc.Error)
		}
	}
	return apiErr
}
