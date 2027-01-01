package network

import (
	"context"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Account factor type codes match Stargate's AuthFactorType
// (DysonNetwork.Padlock / LightHouse securityctl).
const (
	AuthFactorTypePassword = 0
	AuthFactorTypeEmail    = 1
	AuthFactorTypeInApp    = 2
	AuthFactorTypeTOTP     = 3
	AuthFactorTypePin      = 4
	AuthFactorTypeRecovery = 5
	AuthFactorTypeNFCTag   = 6
	AuthFactorTypePasskey  = 7
	AuthFactorTypeQRLogin  = 8
)

// AuthFactorRecord is one account authentication factor from
// GET /stargate/factors. CreatedResponse carries one-time material such as a
// recovery code or TOTP provisioning URI returned only at creation/enable.
type AuthFactorRecord struct {
	ID              string         `json:"id"`
	Type            int            `json:"type"`
	Trustworthy     int            `json:"trustworthy"`
	EnabledAt       *time.Time     `json:"enabled_at,omitempty"`
	ExpiredAt       *time.Time     `json:"expired_at,omitempty"`
	AccountID       string         `json:"account_id"`
	CreatedAt       time.Time      `json:"created_at"`
	UpdatedAt       time.Time      `json:"updated_at"`
	DeletedAt       *time.Time     `json:"deleted_at"`
	CreatedResponse map[string]any `json:"created_response,omitempty"`
}

// IsEnabled reports whether the factor has been verified and enabled.
func (f AuthFactorRecord) IsEnabled() bool { return f.EnabledAt != nil }

// SecretText returns the one-time secret material the server attached to a
// create/enable answer, preferring "recovery_code" then "secret".
func (f AuthFactorRecord) SecretText() string {
	for _, key := range []string{"recovery_code", "secret"} {
		if v, ok := f.CreatedResponse[key].(string); ok && strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

// ProvisioningURI returns the otpauth:// URI of a TOTP factor at creation.
func (f AuthFactorRecord) ProvisioningURI() string {
	if v, ok := f.CreatedResponse["uri"].(string); ok {
		return v
	}
	return ""
}

// ListAccountFactors fetches the signed-in account's authentication factors.
func (c *Client) ListAccountFactors(ctx context.Context) ([]AuthFactorRecord, error) {
	var items []AuthFactorRecord
	if _, err := c.getJSON(ctx, "/stargate/factors", nil, &items); err != nil {
		return nil, err
	}
	return items, nil
}

// CreateAccountFactor adds an authentication factor. secret is required for
// password and PIN factors and optional for TOTP.
func (c *Client) CreateAccountFactor(ctx context.Context, factorType int, secret *string) (AuthFactorRecord, error) {
	body := map[string]any{"type": factorType}
	if secret != nil {
		body["secret"] = *secret
	}
	var out AuthFactorRecord
	err := c.postJSON(ctx, "/stargate/factors", body, &out)
	return out, err
}

// EnableAccountFactor enables a factor. Code-verified factors (email, in-app,
// TOTP, PIN, NFC) require code, sent as a bare JSON string.
func (c *Client) EnableAccountFactor(ctx context.Context, id, code string) (AuthFactorRecord, error) {
	var payload any
	if code = strings.TrimSpace(code); code != "" {
		payload = code
	}
	var out AuthFactorRecord
	err := c.postJSON(ctx, "/stargate/factors/"+url.PathEscape(id)+"/enable", payload, &out)
	return out, err
}

// DisableAccountFactor disables an enabled factor.
func (c *Client) DisableAccountFactor(ctx context.Context, id string) (AuthFactorRecord, error) {
	var out AuthFactorRecord
	err := c.postJSON(ctx, "/stargate/factors/"+url.PathEscape(id)+"/disable", nil, &out)
	return out, err
}

// DeleteAccountFactor removes a factor permanently.
func (c *Client) DeleteAccountFactor(ctx context.Context, id string) error {
	return c.deleteJSON(ctx, "/stargate/factors/"+url.PathEscape(id), nil, nil)
}

// ChangeAccountPassword replaces the account password after proving the
// current one. It deliberately does not require sudo elevation.
func (c *Client) ChangeAccountPassword(ctx context.Context, current, next string) error {
	return c.postJSON(ctx, "/stargate/factors/password", map[string]string{
		"current_password": current,
		"new_password":     next,
	}, nil)
}

// Session type codes matching Stargate's SessionType.
const (
	SessionTypeLogin  = 0
	SessionTypeOAuth  = 1
	SessionTypeOidc   = 2
	SessionTypeAPIKey = 3
)

// AuthSession is one login/OAuth/OIDC/API-key credential of the account
// (GET /stargate/sessions).
type AuthSession struct {
	ID            string     `json:"id"`
	Label         *string    `json:"label,omitempty"`
	LastGrantedAt *time.Time `json:"last_granted_at,omitempty"`
	ExpiredAt     *time.Time `json:"expired_at,omitempty"`
	Audiences     []string   `json:"audiences"`
	Scopes        []string   `json:"scopes"`
	IPAddress     *string    `json:"ip_address,omitempty"`
	UserAgent     *string    `json:"user_agent,omitempty"`
	Location      *GeoPoint  `json:"location,omitempty"`
	Type          int        `json:"type"`
	AccountID     string     `json:"account_id"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"`
	DeletedAt     *time.Time `json:"deleted_at"`
	IsCurrent     bool       `json:"is_current,omitempty"`
	ChildrenCount *int       `json:"children_count,omitempty"`
	ClientID      *string    `json:"client_id,omitempty"`
	AppID         *string    `json:"app_id,omitempty"`
	Category      string     `json:"category,omitempty"`
	Trusted       bool       `json:"trusted,omitempty"`
	IsOnline      bool       `json:"is_online"`
	IsTemporary   bool       `json:"is_temporary,omitempty"`
	AutoRenewable bool       `json:"auto_renewable,omitempty"`
}

// ListAuthSessions fetches one page of the account's active sessions.
// sessionType filters by SessionType* when non-nil. The total comes from the
// server's X-Total header.
func (c *Client) ListAuthSessions(ctx context.Context, offset, take int, sessionType *int) ([]AuthSession, int, error) {
	if take <= 0 {
		take = 20
	}
	params := url.Values{}
	params.Set("offset", strconv.Itoa(max(offset, 0)))
	params.Set("take", strconv.Itoa(take))
	if sessionType != nil {
		params.Set("type", strconv.Itoa(*sessionType))
	}
	var items []AuthSession
	total, err := c.getJSON(ctx, "/stargate/sessions", params, &items)
	if err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

// ListAuthSessionChildren fetches the child sessions spawned by parentID.
func (c *Client) ListAuthSessionChildren(ctx context.Context, parentID string, offset, take int) ([]AuthSession, int, error) {
	if take <= 0 {
		take = 20
	}
	params := url.Values{}
	params.Set("offset", strconv.Itoa(max(offset, 0)))
	params.Set("take", strconv.Itoa(take))
	var items []AuthSession
	total, err := c.getJSON(ctx, "/stargate/sessions/"+url.PathEscape(parentID)+"/children", params, &items)
	if err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

// RevokeAuthSession revokes one session by ID.
func (c *Client) RevokeAuthSession(ctx context.Context, id string) error {
	return c.deleteJSON(ctx, "/stargate/sessions/"+url.PathEscape(id), nil, nil)
}

// AuthDevice is an authenticated client device with its live sessions
// (GET /stargate/devices).
type AuthDevice struct {
	ID          string        `json:"id"`
	Platform    int           `json:"platform"`
	DeviceName  string        `json:"device_name"`
	DeviceLabel *string       `json:"device_label,omitempty"`
	DeviceID    string        `json:"device_id"`
	AccountID   string        `json:"account_id"`
	Category    string        `json:"category,omitempty"`
	Trusted     bool          `json:"trusted,omitempty"`
	IsOnline    bool          `json:"is_online"`
	Sessions    []AuthSession `json:"sessions"`
}

// IsCurrent reports whether any session bound to the device is the current
// one; the server does not annotate devices with is_current.
func (d AuthDevice) IsCurrent() bool {
	for _, s := range d.Sessions {
		if s.IsCurrent {
			return true
		}
	}
	return false
}

// DisplayName returns the owner's label when set, else the reported name.
func (d AuthDevice) DisplayName() string {
	if d.DeviceLabel != nil && strings.TrimSpace(*d.DeviceLabel) != "" {
		return strings.TrimSpace(*d.DeviceLabel)
	}
	if strings.TrimSpace(d.DeviceName) != "" {
		return strings.TrimSpace(d.DeviceName)
	}
	return d.DeviceID
}

// ListAuthDevices fetches one page of the account's authenticated devices.
func (c *Client) ListAuthDevices(ctx context.Context, offset, take int) ([]AuthDevice, int, error) {
	if take <= 0 {
		take = 20
	}
	params := url.Values{}
	params.Set("offset", strconv.Itoa(max(offset, 0)))
	params.Set("take", strconv.Itoa(take))
	var items []AuthDevice
	total, err := c.getJSON(ctx, "/stargate/devices", params, &items)
	if err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

// RevokeAuthDevice removes a device and ends every session bound to it.
// deviceID is the device's DeviceID (the path parameter the server accepts).
func (c *Client) RevokeAuthDevice(ctx context.Context, deviceID string) error {
	return c.deleteJSON(ctx, "/stargate/devices/"+url.PathEscape(deviceID), nil, nil)
}

// UpdateAuthDeviceLabel renames a device; the server binds a bare JSON string.
func (c *Client) UpdateAuthDeviceLabel(ctx context.Context, deviceID, label string) error {
	return c.patchJSON(ctx, "/stargate/devices/"+url.PathEscape(deviceID)+"/label", label, nil)
}

// Contact type codes matching Stargate's ContactType.
const (
	ContactTypeEmail   = 0
	ContactTypePhone   = 1
	ContactTypeAddress = 2
)

// ContactMethod is one account contact method (GET /stargate/contacts).
type ContactMethod struct {
	ID         string     `json:"id"`
	Type       int        `json:"type"`
	VerifiedAt *time.Time `json:"verified_at,omitempty"`
	IsPrimary  bool       `json:"is_primary"`
	IsPublic   bool       `json:"is_public"`
	Content    string     `json:"content"`
	AccountID  string     `json:"account_id"`
	CreatedAt  time.Time  `json:"created_at"`
	UpdatedAt  time.Time  `json:"updated_at"`
	DeletedAt  *time.Time `json:"deleted_at"`
}

// ListContactMethods fetches the account's contact methods.
func (c *Client) ListContactMethods(ctx context.Context) ([]ContactMethod, error) {
	var items []ContactMethod
	if _, err := c.getJSON(ctx, "/stargate/contacts", nil, &items); err != nil {
		return nil, err
	}
	return items, nil
}

// CreateContactMethod adds a contact method; it starts unverified.
func (c *Client) CreateContactMethod(ctx context.Context, contactType int, content string) (ContactMethod, error) {
	var out ContactMethod
	err := c.postJSON(ctx, "/stargate/contacts", map[string]any{
		"type":    contactType,
		"content": content,
	}, &out)
	return out, err
}

// VerifyContactMethod asks the server to send a verification message (email
// only in Stargate today).
func (c *Client) VerifyContactMethod(ctx context.Context, id string) (ContactMethod, error) {
	var out ContactMethod
	err := c.postJSON(ctx, "/stargate/contacts/"+url.PathEscape(id)+"/verify", nil, &out)
	return out, err
}

// SetPrimaryContactMethod promotes a verified contact method to primary.
func (c *Client) SetPrimaryContactMethod(ctx context.Context, id string) (ContactMethod, error) {
	var out ContactMethod
	err := c.postJSON(ctx, "/stargate/contacts/"+url.PathEscape(id)+"/primary", nil, &out)
	return out, err
}

// SetContactMethodPublic toggles whether a verified contact method is shown
// publicly.
func (c *Client) SetContactMethodPublic(ctx context.Context, id string, isPublic bool) (ContactMethod, error) {
	path := "/stargate/contacts/" + url.PathEscape(id) + "/public"
	var out ContactMethod
	var err error
	if isPublic {
		err = c.postJSON(ctx, path, nil, &out)
	} else {
		err = c.deleteJSON(ctx, path, nil, &out)
	}
	return out, err
}

// DeleteContactMethod removes a contact method.
func (c *Client) DeleteContactMethod(ctx context.Context, id string) error {
	return c.deleteJSON(ctx, "/stargate/contacts/"+url.PathEscape(id), nil, nil)
}

// AccountConnection is one linked external provider (GET /stargate/connections).
type AccountConnection struct {
	ID                 string         `json:"id"`
	Provider           string         `json:"provider"`
	ProvidedIdentifier string         `json:"provided_identifier"`
	Meta               map[string]any `json:"meta"`
	LastUsedAt         *time.Time     `json:"last_used_at,omitempty"`
	IsPublic           bool           `json:"is_public"`
	AccountID          string         `json:"account_id"`
	CreatedAt          time.Time      `json:"created_at"`
	UpdatedAt          time.Time      `json:"updated_at"`
	DeletedAt          *time.Time     `json:"deleted_at"`
	// RegisteredAt marks the connection that created the account (OIDC
	// registration); it is immutable for the owner.
	RegisteredAt *time.Time `json:"registered_at,omitempty"`
}

// ListAccountConnections fetches the account's external connections.
func (c *Client) ListAccountConnections(ctx context.Context) ([]AccountConnection, error) {
	var items []AccountConnection
	if _, err := c.getJSON(ctx, "/stargate/connections", nil, &items); err != nil {
		return nil, err
	}
	return items, nil
}

// RemoveAccountConnection disconnects an external provider. Registration
// connections are rejected by the server with CONNECTION_REGISTRATION_IMMUTABLE.
func (c *Client) RemoveAccountConnection(ctx context.Context, id string) error {
	return c.deleteJSON(ctx, "/stargate/connections/"+url.PathEscape(id), nil, nil)
}

// SetAccountConnectionVisibility makes a connection public or private.
func (c *Client) SetAccountConnectionVisibility(ctx context.Context, id string, isPublic bool) (AccountConnection, error) {
	var out AccountConnection
	err := c.postJSON(ctx, "/stargate/connections/"+url.PathEscape(id)+"/visibility", map[string]bool{
		"is_public": isPublic,
	}, &out)
	return out, err
}

// Security mode values accepted by PATCH /stargate/security/preferences.
const (
	SecurityModeDefault  = "default"
	SecurityModeLockdown = "lockdown"
	SecurityModeLockoff  = "lockoff"
)

// SecurityPreferences is the account's security mode (GET/PATCH
// /stargate/security/preferences).
type SecurityPreferences struct {
	Mode string `json:"mode"`
}

// GetSecurityPreferences fetches the account security mode.
func (c *Client) GetSecurityPreferences(ctx context.Context) (SecurityPreferences, error) {
	var out SecurityPreferences
	_, err := c.getJSON(ctx, "/stargate/security/preferences", nil, &out)
	return out, err
}

// UpdateSecurityPreferences sets the account security mode; requires sudo.
func (c *Client) UpdateSecurityPreferences(ctx context.Context, mode string) (SecurityPreferences, error) {
	var out SecurityPreferences
	err := c.patchJSON(ctx, "/stargate/security/preferences", map[string]string{"mode": mode}, &out)
	return out, err
}

// Authorized app type codes matching Stargate's AuthorizedAppType.
const (
	AuthorizedAppTypeOidc   = 0
	AuthorizedAppTypeAPIKey = 1
)

// AuthorizedApp is one third-party app holding access to the account
// (GET /stargate/authorized-apps).
type AuthorizedApp struct {
	ID               string     `json:"id"`
	AppID            string     `json:"app_id"`
	Type             int        `json:"type"`
	AppSlug          *string    `json:"app_slug,omitempty"`
	AppName          *string    `json:"app_name,omitempty"`
	AppDescription   *string    `json:"app_description,omitempty"`
	Scopes           []string   `json:"scopes"`
	LastAuthorizedAt *time.Time `json:"last_authorized_at,omitempty"`
	LastUsedAt       *time.Time `json:"last_used_at,omitempty"`
}

// ListAuthorizedApps fetches one page of the account's authorized apps.
func (c *Client) ListAuthorizedApps(ctx context.Context, offset, take int) ([]AuthorizedApp, int, error) {
	if take <= 0 {
		take = 20
	}
	params := url.Values{}
	params.Set("offset", strconv.Itoa(max(offset, 0)))
	params.Set("take", strconv.Itoa(take))
	var items []AuthorizedApp
	total, err := c.getJSON(ctx, "/stargate/authorized-apps", params, &items)
	if err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

// RevokeAuthorizedApp revokes one authorized app's access.
func (c *Client) RevokeAuthorizedApp(ctx context.Context, id string) error {
	return c.deleteJSON(ctx, "/stargate/authorized-apps/"+url.PathEscape(id), nil, nil)
}

// APIKey is one personal API key entry (GET /stargate/api-keys). The token is
// only ever returned once, at creation or rotation.
type APIKey struct {
	ID        string     `json:"id"`
	Label     string     `json:"label"`
	AppID     *string    `json:"app_id,omitempty"`
	CreatedAt *time.Time `json:"created_at"`
	ExpiredAt *time.Time `json:"expired_at,omitempty"`
}

// CreatedAPIKey is the creation answer of POST /stargate/api-keys carrying
// the secret token itself.
type CreatedAPIKey struct {
	ID        string     `json:"id"`
	Label     string     `json:"label"`
	AppID     *string    `json:"app_id,omitempty"`
	Token     string     `json:"token"`
	CreatedAt *time.Time `json:"created_at"`
	ExpiredAt *time.Time `json:"expired_at,omitempty"`
}

// ListAPIKeys fetches the account's API keys (the server returns them all).
func (c *Client) ListAPIKeys(ctx context.Context) ([]APIKey, error) {
	var items []APIKey
	if _, err := c.getJSON(ctx, "/stargate/api-keys", nil, &items); err != nil {
		return nil, err
	}
	return items, nil
}

// CreateAPIKey mints an API key. The returned Token is the only copy of the
// secret; the server never shows it again.
func (c *Client) CreateAPIKey(ctx context.Context, label string, expiredAt *time.Time) (CreatedAPIKey, error) {
	body := map[string]any{"label": label}
	if expiredAt != nil {
		body["expired_at"] = expiredAt.UTC().Format(time.RFC3339)
	}
	var out CreatedAPIKey
	err := c.postJSON(ctx, "/stargate/api-keys", body, &out)
	return out, err
}

// RevokeAPIKey deletes an API key and its token.
func (c *Client) RevokeAPIKey(ctx context.Context, id string) error {
	return c.deleteJSON(ctx, "/stargate/api-keys/"+url.PathEscape(id), nil, nil)
}

// RotateAPIKey rotates an API key's token and returns the new secret once.
func (c *Client) RotateAPIKey(ctx context.Context, id string) (string, error) {
	var out struct {
		Token string `json:"token"`
	}
	err := c.postJSON(ctx, "/stargate/api-keys/"+url.PathEscape(id)+"/rotate", nil, &out)
	return out.Token, err
}
