package network

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestAccountQRWalletAndTransferRequestEndpoints(t *testing.T) {
	type hit struct {
		method, path, auth, body string
	}
	var hits []hit
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		hits = append(hits, hit{r.Method, r.URL.Path, r.Header.Get("Authorization"), string(raw)})
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/stargate/wallets" && r.Method == http.MethodGet:
			_, _ = io.WriteString(w, `{"id":"w1","name":"Main","is_primary":true,"public_id":"WALLET123","pockets":[{"id":"p1","currency":"golds","amount":12.5,"wallet_id":"w1"}]}`)
		case r.URL.Path == "/stargate/wallets/w1/public-id/enable" && r.Method == http.MethodPost:
			_, _ = io.WriteString(w, `{"id":"w1","name":"Main","is_primary":true,"public_id":"WALLET123","pockets":[]}`)
		case r.URL.Path == "/stargate/wallets/transfer/requests" && r.Method == http.MethodPost:
			_, _ = io.WriteString(w, `{"id":"req-1","status":0,"currency":"golds","amount":12.5,"remark":"Coffee","freeze":true,"require_confirmation":true,"expires_at":"2027-01-01T12:00:00Z","payee_wallet_id":"w1","payee_public_id":"WALLET123"}`)
		case r.URL.Path == "/stargate/wallets/transfer/requests/req-1" && r.Method == http.MethodGet:
			_, _ = io.WriteString(w, `{"id":"req-1","status":1,"currency":"golds","amount":12.5,"expires_at":"2027-01-01T12:00:00Z","payee_wallet_id":"w1"}`)
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	c := NewClient(srv.URL)
	c.SetToken("tok")
	ctx := context.Background()

	wallet, err := c.GetCurrentWallet(ctx)
	if err != nil || wallet.ID != "w1" || wallet.PublicID != "WALLET123" || !wallet.HasPublicID() || wallet.PocketAmount("golds") != 12.5 {
		t.Fatalf("GetCurrentWallet = %+v, %v", wallet, err)
	}

	enabled, err := c.EnableWalletPublicID(ctx, "w1")
	if err != nil || !enabled.HasPublicID() || enabled.PublicID != "WALLET123" {
		t.Fatalf("EnableWalletPublicID = %+v, %v", enabled, err)
	}

	created, err := c.CreateWalletTransferRequest(ctx, WalletTransferRequestInput{
		WalletID:            "w1",
		Amount:              12.5,
		Currency:            "golds",
		Remark:              "Coffee",
		ExpirationHours:     6,
		Freeze:              true,
		RequireConfirmation: true,
	})
	if err != nil || created.ID != "req-1" || created.Amount != 12.5 || created.Currency != "golds" || created.PayeePublicID != "WALLET123" || created.ExpiresAt == nil {
		t.Fatalf("CreateWalletTransferRequest = %+v, %v", created, err)
	}
	var sent map[string]any
	if err := json.Unmarshal([]byte(hits[2].body), &sent); err != nil {
		t.Fatalf("create body %q: %v", hits[2].body, err)
	}
	if sent["wallet_id"] != "w1" || sent["currency"] != "golds" || sent["amount"] != 12.5 ||
		sent["expiration_hours"] != 6.0 || sent["freeze"] != true || sent["require_confirmation"] != true || sent["remark"] != "Coffee" {
		t.Fatalf("create request body = %v", sent)
	}

	fetched, err := c.GetWalletTransferRequest(ctx, "req-1")
	if err != nil || fetched.ID != "req-1" || fetched.Status != 1 {
		t.Fatalf("GetWalletTransferRequest = %+v, %v", fetched, err)
	}

	want := []struct{ method, path string }{
		{http.MethodGet, "/stargate/wallets"},
		{http.MethodPost, "/stargate/wallets/w1/public-id/enable"},
		{http.MethodPost, "/stargate/wallets/transfer/requests"},
		{http.MethodGet, "/stargate/wallets/transfer/requests/req-1"},
	}
	for i, w := range want {
		if hits[i].method != w.method || hits[i].path != w.path || hits[i].auth != "Bearer tok" {
			t.Fatalf("hit %d = %+v, want %s %s with bearer", i, hits[i], w.method, w.path)
		}
	}
}

func TestAccountQRWalletMissingIsNotFound(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusNotFound)
		_, _ = io.WriteString(w, `{"code":"WALLET_NOT_FOUND","message":"Wallet was not found, please create one first."}`)
	}))
	defer srv.Close()
	c := NewClient(srv.URL)
	c.SetToken("tok")
	_, err := c.GetCurrentWallet(context.Background())
	apiErr, ok := err.(*APIError)
	if !ok || apiErr.Status != http.StatusNotFound || apiErr.Code != "WALLET_NOT_FOUND" {
		t.Fatalf("GetCurrentWallet 404 err = %#v", err)
	}
}

func TestAccountQRAuthAndDeviceEndpoints(t *testing.T) {
	type hit struct {
		method, path, auth, body string
	}
	var hits []hit
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		hits = append(hits, hit{r.Method, r.URL.Path, r.Header.Get("Authorization"), string(raw)})
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/stargate/auth/qr/generate" && r.Method == http.MethodPost:
			_, _ = io.WriteString(w, `{"qr_challenge_id":"qr-1","auth_challenge_id":"ch-1","qr_data":"solian://auth/qr/qr-1","expires_at":"2027-01-01T12:05:00Z","expires_in_seconds":300}`)
		case r.URL.Path == "/stargate/auth/qr/qr-1" && r.Method == http.MethodGet:
			_, _ = io.WriteString(w, `{"qr_challenge_id":"qr-1","auth_challenge_id":"ch-1","status":1,"expires_at":"2027-01-01T12:05:00Z","device_name":"Pixel","platform":3}`)
		case (r.URL.Path == "/stargate/auth/qr/qr-1/scan" || r.URL.Path == "/stargate/auth/qr/qr-1/approve" || r.URL.Path == "/stargate/auth/qr/qr-1/decline") && r.Method == http.MethodPost:
			w.WriteHeader(http.StatusOK)
		case r.URL.Path == "/stargate/auth/open/device/code/ABCD-EFGH" && r.Method == http.MethodGet:
			_, _ = io.WriteString(w, `{"user_code":"ABCD-EFGH","client_id":"app-1","client_name":"Solian CLI","client_slug":"cli","scopes":["openid","profile"],"status":"pending","expires_in":600,"interval":3,"verification_uri":"https://solian.app/auth/device"}`)
		case (r.URL.Path == "/stargate/auth/open/device/code/ABCD-EFGH/approve" || r.URL.Path == "/stargate/auth/open/device/code/ABCD-EFGH/decline") && r.Method == http.MethodPost:
			w.WriteHeader(http.StatusOK)
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	c := NewClient(srv.URL)
	c.SetToken("tok")
	ctx := context.Background()

	challenge, err := c.GenerateAuthQR(ctx, "dev-1", "Studio Mac")
	if err != nil || challenge.QRChallengeID != "qr-1" || challenge.AuthChallengeID != "ch-1" || challenge.QRData != "solian://auth/qr/qr-1" || challenge.ExpiresAt == nil {
		t.Fatalf("GenerateAuthQR = %+v, %v", challenge, err)
	}
	var gen map[string]any
	if err := json.Unmarshal([]byte(hits[0].body), &gen); err != nil {
		t.Fatalf("generate body %q: %v", hits[0].body, err)
	}
	if gen["device_id"] != "dev-1" || gen["device_name"] != "Studio Mac" || gen["platform"] == nil {
		t.Fatalf("generate body = %v", gen)
	}
	if _, ok := gen["audiences"].([]any); !ok {
		t.Fatalf("generate audiences = %#v, want []", gen["audiences"])
	}
	if _, ok := gen["scopes"].([]any); !ok {
		t.Fatalf("generate scopes = %#v, want []", gen["scopes"])
	}

	status, err := c.GetAuthQRStatus(ctx, "qr-1")
	if err != nil || status.Status != QRLoginStatusScanned || status.DeviceName == nil || *status.DeviceName != "Pixel" || status.Platform != 3 {
		t.Fatalf("GetAuthQRStatus = %+v, %v", status, err)
	}
	if err := c.ScanAuthQR(ctx, "qr-1"); err != nil {
		t.Fatalf("ScanAuthQR: %v", err)
	}
	if err := c.ApproveAuthQR(ctx, "qr-1"); err != nil {
		t.Fatalf("ApproveAuthQR: %v", err)
	}
	if err := c.DeclineAuthQR(ctx, "qr-1"); err != nil {
		t.Fatalf("DeclineAuthQR: %v", err)
	}

	req, err := c.GetDeviceAuthRequest(ctx, "abcd efgh")
	if err != nil || req.UserCode != "ABCD-EFGH" || req.DisplayName() != "Solian CLI" || req.Status != "pending" || len(req.Scopes) != 2 {
		t.Fatalf("GetDeviceAuthRequest = %+v, %v", req, err)
	}
	if err := c.ApproveDeviceAuth(ctx, "abcdefgh"); err != nil {
		t.Fatalf("ApproveDeviceAuth: %v", err)
	}
	if err := c.DeclineDeviceAuth(ctx, "ABCD-EFGH"); err != nil {
		t.Fatalf("DeclineDeviceAuth: %v", err)
	}

	want := []string{
		"POST /stargate/auth/qr/generate",
		"GET /stargate/auth/qr/qr-1",
		"POST /stargate/auth/qr/qr-1/scan",
		"POST /stargate/auth/qr/qr-1/approve",
		"POST /stargate/auth/qr/qr-1/decline",
		"GET /stargate/auth/open/device/code/ABCD-EFGH",
		"POST /stargate/auth/open/device/code/ABCD-EFGH/approve",
		"POST /stargate/auth/open/device/code/ABCD-EFGH/decline",
	}
	if len(hits) != len(want) {
		t.Fatalf("hits = %+v", hits)
	}
	for i, w := range want {
		if got := hits[i].method + " " + hits[i].path; got != w || hits[i].auth != "Bearer tok" {
			t.Fatalf("hit %d = %s auth=%q, want %s", i, got, hits[i].auth, w)
		}
	}
	for i := 2; i <= 4; i++ {
		if hits[i].body != "" {
			t.Fatalf("hit %d body = %q, want empty", i, hits[i].body)
		}
	}
}

func TestAccountQRPayloadHelpers(t *testing.T) {
	payload := BuildWalletTransferQRData("WALLET123", "Alice")
	u, err := url.Parse(payload)
	if err != nil || u.Scheme != "solian" || u.Host != "wallet" || u.Path != "/transfer" {
		t.Fatalf("transfer payload = %q (%v)", payload, err)
	}
	if u.Query().Get("publicId") != "WALLET123" || u.Query().Get("name") != "Alice" {
		t.Fatalf("transfer payload query = %v", u.Query())
	}
	if bare := BuildWalletTransferQRData("WALLET123", "  "); strings.Contains(bare, "name=") || !strings.Contains(bare, "publicId=WALLET123") {
		t.Fatalf("transfer payload without name = %q", bare)
	}
	if got := BuildWalletTransferRequestShareURL("req-1"); got != "https://solian.app/stargate/transfer/requests/req-1" {
		t.Fatalf("request share url = %q", got)
	}

	for raw, want := range map[string]string{
		"solian://auth/qr/qr-1":                   "qr-1",
		"https://solian.app/auth/qr/qr-2":         "qr-2",
		"https://cdn.solian.app/auth/qr/qr-3?x=1": "qr-3",
		"https://solian.app/accounts/alice":       "",
		"solian://stargate/transfer?publicId=ABCD":  "",
		"":                                        "",
	} {
		if got := ParseAuthQRChallengeID(raw); got != want {
			t.Fatalf("ParseAuthQRChallengeID(%q) = %q, want %q", raw, got, want)
		}
	}

	for raw, want := range map[string]string{
		"abcd-efgh":   "ABCD-EFGH",
		"abcdefgh":    "ABCD-EFGH",
		" abcd efgh ": "ABCD-EFGH",
		"short":       "SHORT",
	} {
		if got := NormalizeDeviceUserCode(raw); got != want {
			t.Fatalf("NormalizeDeviceUserCode(%q) = %q, want %q", raw, got, want)
		}
	}
}
