package network

import (
	"context"
	"net/url"
	"strings"
	"time"
)

// QR login status values match Stargate's QrLoginStatus
// (DysonNetwork.Padlock / LightHouse authctl/qrlogin.go).
const (
	QRLoginStatusPending  = 0
	QRLoginStatusScanned  = 1
	QRLoginStatusApproved = 2
	QRLoginStatusDeclined = 3
	QRLoginStatusExpired  = 4
)

// AuthQRChallenge is the answer from POST /stargate/auth/qr/generate: a
// pending QR login challenge another signed-in device scans and approves.
type AuthQRChallenge struct {
	QRChallengeID    string     `json:"qr_challenge_id"`
	AuthChallengeID  string     `json:"auth_challenge_id"`
	QRData           string     `json:"qr_data"`
	ExpiresAt        *time.Time `json:"expires_at"`
	ExpiresInSeconds int        `json:"expires_in_seconds"`
}

// AuthQRStatus is one snapshot of a QR login challenge from
// GET /stargate/auth/qr/{id}. Status is one of the QRLoginStatus values.
type AuthQRStatus struct {
	QRChallengeID    string     `json:"qr_challenge_id"`
	AuthChallengeID  string     `json:"auth_challenge_id"`
	Status           int        `json:"status"`
	ExpiresAt        *time.Time `json:"expires_at"`
	ApprovedAt       *time.Time `json:"approved_at,omitempty"`
	ApprovedDeviceID *string    `json:"approved_device_id,omitempty"`
	DeviceName       *string    `json:"device_name,omitempty"`
	Platform         int        `json:"platform"`
}

// GenerateAuthQR starts a QR login challenge for this device. qr_data is the
// payload to show as a QR code.
func (c *Client) GenerateAuthQR(ctx context.Context, deviceID, deviceName string) (AuthQRChallenge, error) {
	var out AuthQRChallenge
	err := c.postJSON(ctx, "/stargate/auth/qr/generate", map[string]any{
		"device_id":   strings.TrimSpace(deviceID),
		"device_name": strings.TrimSpace(deviceName),
		"platform":    currentPlatformCode(),
		"audiences":   []string{},
		"scopes":      []string{},
	}, &out)
	return out, err
}

// GetAuthQRStatus fetches the current state of a QR login challenge.
func (c *Client) GetAuthQRStatus(ctx context.Context, id string) (AuthQRStatus, error) {
	var out AuthQRStatus
	_, err := c.getJSON(ctx, "/stargate/auth/qr/"+url.PathEscape(strings.TrimSpace(id)), nil, &out)
	return out, err
}

// ScanAuthQR marks a QR login challenge as scanned by this signed-in device.
func (c *Client) ScanAuthQR(ctx context.Context, id string) error {
	return c.postJSON(ctx, "/stargate/auth/qr/"+url.PathEscape(strings.TrimSpace(id))+"/scan", nil, nil)
}

// ApproveAuthQR approves a scanned QR login challenge. Stargate requires a
// sudo-elevated, trusted session (AUTH_SUDO_REQUIRED otherwise).
func (c *Client) ApproveAuthQR(ctx context.Context, id string) error {
	return c.postJSON(ctx, "/stargate/auth/qr/"+url.PathEscape(strings.TrimSpace(id))+"/approve", nil, nil)
}

// DeclineAuthQR declines a scanned QR login challenge.
func (c *Client) DeclineAuthQR(ctx context.Context, id string) error {
	return c.postJSON(ctx, "/stargate/auth/qr/"+url.PathEscape(strings.TrimSpace(id))+"/decline", nil, nil)
}

// DeviceAuthRequest is an OIDC device-code authorization request awaiting
// review on another device (GET /stargate/auth/open/device/code/{userCode}).
type DeviceAuthRequest struct {
	UserCode        string     `json:"user_code"`
	ClientID        string     `json:"client_id"`
	ClientName      string     `json:"client_name"`
	ClientSlug      string     `json:"client_slug"`
	Scopes          []string   `json:"scopes"`
	Status          string     `json:"status"`
	ExpiresAt       *time.Time `json:"expires_at"`
	ExpiresIn       int        `json:"expires_in"`
	Interval        int        `json:"interval"`
	VerificationURI string     `json:"verification_uri"`
}

// DisplayName is the requesting application's name for review.
func (r DeviceAuthRequest) DisplayName() string {
	for _, v := range []string{r.ClientName, r.ClientSlug, r.ClientID} {
		if s := strings.TrimSpace(v); s != "" {
			return s
		}
	}
	return r.UserCode
}

// NormalizeDeviceUserCode formats a device user code on the wire: uppercase
// XXXX-XXXX, whether the user typed the dash or not.
func NormalizeDeviceUserCode(raw string) string {
	clean := strings.ToUpper(strings.Join(strings.Fields(strings.TrimSpace(raw)), ""))
	clean = strings.ReplaceAll(clean, "-", "")
	if len(clean) == 8 {
		return clean[:4] + "-" + clean[4:]
	}
	return strings.ToUpper(strings.TrimSpace(raw))
}

// GetDeviceAuthRequest fetches a pending device-code authorization request.
func (c *Client) GetDeviceAuthRequest(ctx context.Context, userCode string) (DeviceAuthRequest, error) {
	var out DeviceAuthRequest
	code := NormalizeDeviceUserCode(userCode)
	_, err := c.getJSON(ctx, "/stargate/auth/open/device/code/"+url.PathEscape(code), nil, &out)
	return out, err
}

// ApproveDeviceAuth approves a device-code request. Stargate requires a
// sudo-elevated session (AUTH_SUDO_REQUIRED otherwise).
func (c *Client) ApproveDeviceAuth(ctx context.Context, userCode string) error {
	code := NormalizeDeviceUserCode(userCode)
	return c.postJSON(ctx, "/stargate/auth/open/device/code/"+url.PathEscape(code)+"/approve", nil, nil)
}

// DeclineDeviceAuth declines a device-code request.
func (c *Client) DeclineDeviceAuth(ctx context.Context, userCode string) error {
	code := NormalizeDeviceUserCode(userCode)
	return c.postJSON(ctx, "/stargate/auth/open/device/code/"+url.PathEscape(code)+"/decline", nil, nil)
}

// WalletDetail is the signed-in account's current wallet as the QR page needs
// it: the Wallet fields plus its public_id, which Wallet itself omits.
type WalletDetail struct {
	Wallet
	PublicID string `json:"public_id"`
}

// HasPublicID reports whether the wallet has a public ID enabled, which a
// transfer QR code needs.
func (w WalletDetail) HasPublicID() bool { return strings.TrimSpace(w.PublicID) != "" }

// GetCurrentWallet fetches the signed-in account's current wallet.
func (c *Client) GetCurrentWallet(ctx context.Context) (WalletDetail, error) {
	var out WalletDetail
	_, err := c.getJSON(ctx, "/stargate/wallets", nil, &out)
	return out, err
}

// EnableWalletPublicID turns on a wallet's public ID and returns the updated
// wallet.
func (c *Client) EnableWalletPublicID(ctx context.Context, walletID string) (WalletDetail, error) {
	var out WalletDetail
	err := c.postJSON(ctx, "/stargate/wallets/"+url.PathEscape(strings.TrimSpace(walletID))+"/public-id/enable", nil, &out)
	return out, err
}

// WalletTransferRequestInput is the body of POST
// /stargate/wallets/transfer/requests.
type WalletTransferRequestInput struct {
	WalletID            string
	Amount              float64
	Currency            string
	Remark              string
	ExpirationHours     int
	Freeze              bool
	RequireConfirmation bool
}

// WalletTransferRequest is a payment request QR created for a wallet.
type WalletTransferRequest struct {
	ID                  string     `json:"id"`
	Status              int        `json:"status"`
	Currency            string     `json:"currency"`
	Amount              float64    `json:"amount"`
	Remark              string     `json:"remark"`
	Freeze              bool       `json:"freeze"`
	RequireConfirmation bool       `json:"require_confirmation"`
	ExpiresAt           *time.Time `json:"expires_at"`
	FulfilledAt         *time.Time `json:"fulfilled_at"`
	PayeeWalletID       string     `json:"payee_wallet_id"`
	PayeePublicID       string     `json:"payee_public_id"`
	TransactionID       string     `json:"transaction_id"`
}

// CreateWalletTransferRequest creates a fixed-amount payment request QR.
func (c *Client) CreateWalletTransferRequest(ctx context.Context, in WalletTransferRequestInput) (WalletTransferRequest, error) {
	body := map[string]any{
		"amount":               in.Amount,
		"currency":             strings.TrimSpace(in.Currency),
		"wallet_id":            strings.TrimSpace(in.WalletID),
		"expiration_hours":     in.ExpirationHours,
		"freeze":               in.Freeze,
		"require_confirmation": in.RequireConfirmation,
	}
	if remark := strings.TrimSpace(in.Remark); remark != "" {
		body["remark"] = remark
	}
	var out WalletTransferRequest
	err := c.postJSON(ctx, "/stargate/wallets/transfer/requests", body, &out)
	return out, err
}

// GetWalletTransferRequest fetches an active payment request by ID.
func (c *Client) GetWalletTransferRequest(ctx context.Context, id string) (WalletTransferRequest, error) {
	var out WalletTransferRequest
	_, err := c.getJSON(ctx, "/stargate/wallets/transfer/requests/"+url.PathEscape(strings.TrimSpace(id)), nil, &out)
	return out, err
}

// BuildWalletTransferQRData builds the payload a receiving wallet's transfer
// QR encodes, matching Solian's buildWalletTransferQrData:
// solian://stargate/transfer?publicId=...&name=...
func BuildWalletTransferQRData(publicID, displayName string) string {
	u := url.URL{Scheme: "solian", Host: "wallet", Path: "/transfer"}
	q := url.Values{}
	q.Set("publicId", strings.TrimSpace(publicID))
	if name := strings.TrimSpace(displayName); name != "" {
		q.Set("name", name)
	}
	u.RawQuery = q.Encode()
	return u.String()
}

// BuildWalletTransferRequestShareURL builds the shareable web URL of a
// wallet transfer request, matching Solian's
// buildWalletTransferRequestShareUrl.
func BuildWalletTransferRequestShareURL(id string) string {
	return "https://solian.app/stargate/transfer/requests/" + url.PathEscape(strings.TrimSpace(id))
}

// ParseAuthQRChallengeID extracts a QR login challenge ID from a scanned or
// pasted payload: solian://auth/qr/{id} or https://solian.app/auth/qr/{id}.
func ParseAuthQRChallengeID(raw string) string {
	value := strings.TrimSpace(raw)
	if value == "" {
		return ""
	}
	u, err := url.Parse(value)
	if err != nil {
		return ""
	}
	segments := strings.Split(strings.Trim(u.Path, "/"), "/")
	isApp := u.Scheme == "solian" && u.Host == "auth" && len(segments) == 2 && segments[0] == "qr"
	host := strings.ToLower(u.Hostname())
	isWeb := (host == "solian.app" || strings.HasSuffix(host, ".solian.app")) &&
		len(segments) >= 3 && segments[0] == "auth" && segments[1] == "qr"
	switch {
	case isApp:
		return strings.TrimSpace(segments[1])
	case isWeb:
		return strings.TrimSpace(segments[2])
	}
	return ""
}
