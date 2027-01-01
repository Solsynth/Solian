package app

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image/png"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf/ui"
)

type accountQRStubSource struct {
	*fakeSource
	mu sync.Mutex

	me    network.CurrentAccount
	meErr error

	wallet      network.WalletDetail
	walletErr   error
	walletCalls int
	enableCalls []string
	enableErr   error
	enableOut   network.WalletDetail

	createCalls []network.WalletTransferRequestInput
	createErr   error
	created     network.WalletTransferRequest
	request     network.WalletTransferRequest
	getCalls    []string

	authQR          network.AuthQRChallenge
	authQRStatus    network.AuthQRStatus
	authQRStatusErr error
	scanErr         error
	scanCalls       []string
	approveQRCalls  []string
	declineQRCalls  []string

	deviceReq          network.DeviceAuthRequest
	deviceErr          error
	deviceActionErr    error
	deviceCheckCalls   []string
	deviceApproveCalls []string
	deviceDeclineCalls []string
}

func (s *accountQRStubSource) GetCurrentAccount(ctx context.Context) (network.CurrentAccount, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.me, s.meErr
}

func (s *accountQRStubSource) GetCurrentWallet(ctx context.Context) (network.WalletDetail, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.walletCalls++
	if s.walletErr != nil {
		return network.WalletDetail{}, s.walletErr
	}
	return s.wallet, nil
}

func (s *accountQRStubSource) EnableWalletPublicID(ctx context.Context, walletID string) (network.WalletDetail, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.enableCalls = append(s.enableCalls, walletID)
	if s.enableErr != nil {
		return network.WalletDetail{}, s.enableErr
	}
	s.wallet = s.enableOut
	return s.enableOut, nil
}

func (s *accountQRStubSource) CreateWalletTransferRequest(ctx context.Context, in network.WalletTransferRequestInput) (network.WalletTransferRequest, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.createCalls = append(s.createCalls, in)
	if s.createErr != nil {
		return network.WalletTransferRequest{}, s.createErr
	}
	return s.created, nil
}

func (s *accountQRStubSource) GetWalletTransferRequest(ctx context.Context, id string) (network.WalletTransferRequest, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.getCalls = append(s.getCalls, id)
	return s.request, nil
}

func (s *accountQRStubSource) GenerateAuthQR(ctx context.Context, deviceID, deviceName string) (network.AuthQRChallenge, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.authQR, nil
}

func (s *accountQRStubSource) GetAuthQRStatus(ctx context.Context, id string) (network.AuthQRStatus, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.authQRStatusErr != nil {
		return network.AuthQRStatus{}, s.authQRStatusErr
	}
	return s.authQRStatus, nil
}

func (s *accountQRStubSource) ScanAuthQR(ctx context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.scanCalls = append(s.scanCalls, id)
	return s.scanErr
}

func (s *accountQRStubSource) ApproveAuthQR(ctx context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.approveQRCalls = append(s.approveQRCalls, id)
	return nil
}

func (s *accountQRStubSource) DeclineAuthQR(ctx context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.declineQRCalls = append(s.declineQRCalls, id)
	return nil
}

func (s *accountQRStubSource) GetDeviceAuthRequest(ctx context.Context, userCode string) (network.DeviceAuthRequest, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.deviceCheckCalls = append(s.deviceCheckCalls, userCode)
	if s.deviceErr != nil {
		return network.DeviceAuthRequest{}, s.deviceErr
	}
	return s.deviceReq, nil
}

func (s *accountQRStubSource) ApproveDeviceAuth(ctx context.Context, userCode string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.deviceApproveCalls = append(s.deviceApproveCalls, userCode)
	return s.deviceActionErr
}

func (s *accountQRStubSource) DeclineDeviceAuth(ctx context.Context, userCode string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.deviceDeclineCalls = append(s.deviceDeclineCalls, userCode)
	return s.deviceActionErr
}

func accountQRTestApp(t *testing.T, src *accountQRStubSource) (*App, *ui.Tester) {
	t.Helper()
	app := NewApp(src, network.DefaultServer)
	app.applyToken("tok", "", false)
	if src.me.Name != "" {
		me := src.me
		app.session.me.Set(&me)
	}
	app.openAccountQR()
	tt := ui.NewTesterWith(func() { app.accountQRPage(func() bool { return true }) }, 1280, 900, ui.TesterOptions{Now: testNow})
	t.Cleanup(tt.Close)
	return app, tt
}

func TestAccountQRPageProfileCardCopyAndSave(t *testing.T) {
	src := &accountQRStubSource{
		fakeSource: &fakeSource{},
		me:         network.CurrentAccount{ID: "u1", Name: "alicen", Nick: "Alice"},
		wallet: network.WalletDetail{
			Wallet:   network.Wallet{ID: "w1", Name: "Main"},
			PublicID: "WALLET123",
		},
	}
	app, tt := accountQRTestApp(t, src)
	if app.nav.router.Path() != pathAccountQR {
		t.Fatalf("router path = %q, want %q", app.nav.router.Path(), pathAccountQR)
	}

	dir := t.TempDir()
	prevDir := accountQRImageDir
	accountQRImageDir = func() (string, error) { return dir, nil }
	t.Cleanup(func() { accountQRImageDir = prevDir })

	pumpUntil(t, tt, "profile QR card", func() bool {
		return tt.HasText(locales.AccountQrCodeTitle()) &&
			tt.HasText("SOLARPASS") &&
			tt.HasText("Alice") &&
			tt.HasText("@alicen") &&
			tt.HasText("https://solian.app/accounts/alicen") &&
			tt.HasText(locales.AccountQrProfileSectionTitle()) &&
			tt.HasText(locales.AccountQrTransferSectionTitle()) &&
			tt.HasText(locales.AccountQrDeviceAuthSectionTitle())
	})

	// The identity card's profile link strip copies the profile URL.
	if err := tt.Click("https://solian.app/accounts/alicen"); err != nil {
		t.Fatalf("copy profile link strip: %v", err)
	}
	if got := tt.Clipboard(); got != "https://solian.app/accounts/alicen" {
		t.Fatalf("profile link clipboard = %q", got)
	}
	if !tt.HasText(locales.LinkCopied()) {
		t.Fatalf("profile link copy toast missing; texts=%q", tt.Texts())
	}

	// Copy link pill also copies the profile URL.
	tt.SetClipboard("")
	if err := tt.Click(locales.CopyLink()); err != nil {
		t.Fatalf("copy link: %v", err)
	}
	if got := tt.Clipboard(); got != "https://solian.app/accounts/alicen" {
		t.Fatalf("copy link clipboard = %q", got)
	}

	// Save writes a real PNG of the profile QR into the save directory.
	if err := tt.Click(locales.Save()); err != nil {
		t.Fatalf("save QR: %v", err)
	}
	path := filepath.Join(dir, "profile-qr.png")
	pumpUntil(t, tt, "QR PNG saved", func() bool {
		_, err := os.Stat(path)
		return err == nil && tt.HasText(locales.AccountQrImageSaved())
	})
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read saved QR: %v", err)
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(raw))
	if err != nil || cfg.Width != 512 || cfg.Height != 512 {
		t.Fatalf("saved QR PNG = %dx%d, err=%v", cfg.Width, cfg.Height, err)
	}
	img, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("decode saved QR: %v", err)
	}
	dark := 0
	for y := 0; y < img.Bounds().Dy(); y += 4 {
		for x := 0; x < img.Bounds().Dx(); x += 4 {
			r, g, b, _ := img.At(x, y).RGBA()
			if r < 0x8000 && g < 0x8000 && b < 0x8000 {
				dark++
			}
		}
	}
	if dark == 0 {
		t.Fatal("saved QR PNG has no dark modules")
	}
}

func TestAccountQRPageTransferRequestFlow(t *testing.T) {
	expires := testNow.Add(6 * time.Hour)
	src := &accountQRStubSource{
		fakeSource: &fakeSource{},
		me:         network.CurrentAccount{ID: "u1", Name: "alicen", Nick: "Alice"},
		wallet: network.WalletDetail{
			Wallet:   network.Wallet{ID: "w1", Name: "Main"},
			PublicID: "WALLET123",
		},
		created: network.WalletTransferRequest{
			ID: "req-9", Currency: "golds", Amount: 12.5,
			ExpiresAt: &expires, PayeeWalletID: "w1", PayeePublicID: "WALLET123",
		},
	}
	_, tt := accountQRTestApp(t, src)
	pumpUntil(t, tt, "profile QR card", func() bool {
		return tt.HasText(locales.AccountQrTransferSectionTitle())
	})

	if err := tt.Click(locales.AccountQrTransferSectionTitle()); err != nil {
		t.Fatalf("open transfer tab: %v", err)
	}
	transferPayload := network.BuildWalletTransferQRData("WALLET123", "Alice")
	pumpUntil(t, tt, "transfer QR section", func() bool {
		src.mu.Lock()
		calls := src.walletCalls
		src.mu.Unlock()
		return calls == 1 &&
			tt.HasText(locales.AccountQrTransferHint()) &&
			tt.HasText(locales.WalletPublicId()) &&
			tt.HasText("WALLET123")
	})

	// Copy the Wallet ID from the data strip.
	if err := tt.Click(locales.Copy()); err != nil {
		t.Fatalf("copy wallet ID: %v", err)
	}
	if got := tt.Clipboard(); got != "WALLET123" {
		t.Fatalf("wallet ID clipboard = %q", got)
	}
	pumpUntil(t, tt, "wallet ID copied toast", func() bool {
		return tt.HasText(locales.WalletPublicIdCopied())
	})

	// Copy link copies the full transfer payload.
	tt.SetClipboard("")
	if err := tt.Click(locales.CopyLink()); err != nil {
		t.Fatalf("copy transfer link: %v", err)
	}
	if got := tt.Clipboard(); got != transferPayload {
		t.Fatalf("transfer link clipboard = %q, want %q", got, transferPayload)
	}

	// Create a fixed-amount transfer request.
	if err := tt.Click(locales.AccountQrRequestCreate()); err != nil {
		t.Fatalf("open request sheet: %v", err)
	}
	pumpUntil(t, tt, "request sheet", func() bool {
		return tt.HasText(locales.AccountQrRequestSheetHint()) && tt.HasText(locales.TransferAmount())
	})
	if err := tt.Focus(locales.TransferAmount()); err != nil {
		t.Fatalf("focus amount: %v", err)
	}
	tt.Type("12.5")
	if err := tt.Focus(locales.TransferRemark()); err != nil {
		t.Fatalf("focus remark: %v", err)
	}
	tt.Type("Coffee")
	if err := tt.Click("6 hours"); err != nil {
		t.Fatalf("pick expiry: %v", err)
	}
	if err := tt.Click(locales.FreezeTransfer()); err != nil {
		t.Fatalf("toggle freeze: %v", err)
	}
	tt.Frame()
	if !tt.Checked(locales.FreezeTransfer()) {
		t.Fatalf("freeze checkbox did not turn on; texts=%q", tt.Texts())
	}
	if err := tt.Click(locales.AccountQrRequestCreate()); err != nil {
		t.Fatalf("submit request: %v", err)
	}

	shareURL := network.BuildWalletTransferRequestShareURL("req-9")
	caption := fmt.Sprintf("%.2f %s", 12.5, accountQRCurrencyShort("golds"))
	pumpUntil(t, tt, "request QR created", func() bool {
		src.mu.Lock()
		n := len(src.createCalls)
		src.mu.Unlock()
		return n == 1 && tt.HasText(shareURL)
	})
	src.mu.Lock()
	gotInput := src.createCalls[0]
	src.mu.Unlock()
	wantInput := network.WalletTransferRequestInput{
		WalletID: "w1", Amount: 12.5, Currency: "golds", Remark: "Coffee",
		ExpirationHours: 6, Freeze: true, RequireConfirmation: false,
	}
	if gotInput != wantInput {
		t.Fatalf("create request input = %+v, want %+v", gotInput, wantInput)
	}
	for _, want := range []string{
		locales.AccountQrTransferRequestSectionTitle(),
		locales.AccountQrTransferRequestHint(),
		locales.AccountQrTransferRequestLabel(),
		caption, shareURL,
		locales.AccountQrRequestRefresh(),
		locales.AccountQrRequestClear(),
	} {
		if !tt.HasText(want) {
			t.Fatalf("request QR missing %q; texts=%q", want, tt.Texts())
		}
	}

	// Clear the request restores the wallet transfer QR.
	if err := tt.Click(locales.AccountQrRequestClear()); err != nil {
		t.Fatalf("clear request: %v", err)
	}
	pumpUntil(t, tt, "wallet transfer QR restored", func() bool {
		return tt.HasText(locales.AccountQrTransferSectionTitle()) &&
			tt.HasText(locales.AccountQrTransferHint()) &&
			tt.HasText(locales.WalletPublicId()) &&
			tt.HasText("WALLET123") &&
			!tt.HasText(shareURL)
	})
}

func TestAccountQRPageTransferUnavailableStates(t *testing.T) {
	t.Run("no wallet opens wallet page", func(t *testing.T) {
		src := &accountQRStubSource{
			fakeSource: &fakeSource{},
			me:         network.CurrentAccount{ID: "u1", Name: "alicen", Nick: "Alice"},
			walletErr:  &network.APIError{Status: http.StatusNotFound, Code: "WALLET_NOT_FOUND", Message: "not found"},
		}
		app, tt := accountQRTestApp(t, src)
		pumpUntil(t, tt, "profile QR card", func() bool {
			return tt.HasText(locales.AccountQrTransferSectionTitle())
		})
		if err := tt.Click(locales.AccountQrTransferSectionTitle()); err != nil {
			t.Fatalf("open transfer tab: %v", err)
		}
		pumpUntil(t, tt, "wallet unavailable", func() bool {
			return tt.HasText(locales.AccountQrWalletUnavailable()) && tt.HasText(locales.AccountQrOpenWallet())
		})
		if err := tt.Click(locales.AccountQrOpenWallet()); err != nil {
			t.Fatalf("open wallet: %v", err)
		}
		pumpUntil(t, tt, "wallet route", func() bool { return app.nav.router.Path() == pathWallet })
	})

	t.Run("wallet without public id enables it", func(t *testing.T) {
		src := &accountQRStubSource{
			fakeSource: &fakeSource{},
			me:         network.CurrentAccount{ID: "u1", Name: "alicen", Nick: "Alice"},
			wallet:     network.WalletDetail{Wallet: network.Wallet{ID: "w1", Name: "Main"}},
			enableOut: network.WalletDetail{
				Wallet:   network.Wallet{ID: "w1", Name: "Main"},
				PublicID: "WALLET123",
			},
		}
		_, tt := accountQRTestApp(t, src)
		pumpUntil(t, tt, "profile QR card", func() bool {
			return tt.HasText(locales.AccountQrTransferSectionTitle())
		})
		if err := tt.Click(locales.AccountQrTransferSectionTitle()); err != nil {
			t.Fatalf("open transfer tab: %v", err)
		}
		pumpUntil(t, tt, "transfer unavailable", func() bool {
			return tt.HasText(locales.AccountQrTransferUnavailable()) && tt.HasText(locales.AccountQrEnableWalletId())
		})
		if err := tt.Click(locales.AccountQrEnableWalletId()); err != nil {
			t.Fatalf("enable wallet ID: %v", err)
		}
		pumpUntil(t, tt, "public ID enabled and QR shown", func() bool {
			src.mu.Lock()
			calls := append([]string(nil), src.enableCalls...)
			src.mu.Unlock()
			return len(calls) == 1 && calls[0] == "w1" &&
				tt.HasText(locales.WalletPublicIdEnabled()) &&
				tt.HasText(locales.WalletPublicId()) &&
				tt.HasText("WALLET123") &&
				!tt.HasText(locales.AccountQrEnableWalletId())
		})
	})

	t.Run("wallet error shows transfer unavailable", func(t *testing.T) {
		src := &accountQRStubSource{
			fakeSource: &fakeSource{},
			me:         network.CurrentAccount{ID: "u1", Name: "alicen", Nick: "Alice"},
			walletErr:  errors.New("wallet service down"),
		}
		_, tt := accountQRTestApp(t, src)
		pumpUntil(t, tt, "profile QR card", func() bool {
			return tt.HasText(locales.AccountQrTransferSectionTitle())
		})
		if err := tt.Click(locales.AccountQrTransferSectionTitle()); err != nil {
			t.Fatalf("open transfer tab: %v", err)
		}
		pumpUntil(t, tt, "transfer unavailable on error", func() bool {
			return tt.HasText(locales.AccountQrTransferUnavailable()) && tt.HasText(locales.AccountQrOpenWallet())
		})
	})
}

func TestAccountQRPageSignedOutEmptyState(t *testing.T) {
	app := NewApp(&fakeSource{}, network.DefaultServer)
	app.openAccountQR()
	tt := ui.NewTesterWith(func() { app.accountQRPage(func() bool { return true }) }, 1280, 900, ui.TesterOptions{Now: testNow})
	defer tt.Close()

	pumpUntil(t, tt, "signed-out empty state", func() bool {
		return tt.HasText(locales.AccountQrCodeTitle()) &&
			tt.HasText(locales.AccountQrCodeSubtitle()) &&
			tt.HasText(locales.SettingsTitle())
	})
	if err := tt.Click(locales.SettingsTitle()); err != nil {
		t.Fatalf("open settings from empty state: %v", err)
	}
	pumpUntil(t, tt, "settings route", func() bool { return app.nav.router.Path() == pathSettings })
}

func TestAccountQRPageDeviceAuthSection(t *testing.T) {
	src := &accountQRStubSource{
		fakeSource: &fakeSource{},
		me:         network.CurrentAccount{ID: "u1", Name: "alicen", Nick: "Alice"},
		wallet:     network.WalletDetail{Wallet: network.Wallet{ID: "w1"}, PublicID: "WALLET123"},
		deviceReq: network.DeviceAuthRequest{
			UserCode: "ABCD-EFGH", ClientID: "app-1", ClientName: "Solian CLI",
			Scopes: []string{"openid", "profile"}, Status: "pending",
		},
	}
	_, tt := accountQRTestApp(t, src)
	pumpUntil(t, tt, "profile QR card", func() bool {
		return tt.HasText(locales.AccountQrDeviceAuthSectionTitle())
	})

	if err := tt.Click(locales.AccountQrDeviceAuthSectionTitle()); err != nil {
		t.Fatalf("open device auth tab: %v", err)
	}
	pumpUntil(t, tt, "device auth section", func() bool {
		return tt.HasText(locales.AccountQrDeviceAuthDescription()) &&
			tt.HasText(locales.AccountQrDeviceAuthStepOpen()) &&
			tt.HasText(locales.AccountQrDeviceAuthStepEnter()) &&
			tt.HasText(locales.AccountQrDeviceAuthHint())
	})

	if err := tt.Focus(locales.AccountQrDeviceAuthUserCode()); err != nil {
		t.Fatalf("focus user code: %v", err)
	}
	tt.Type("abcd efgh")
	if err := tt.Click(locales.AccountQrDeviceAuthCheck()); err != nil {
		t.Fatalf("check device code: %v", err)
	}
	pumpUntil(t, tt, "device request reviewed", func() bool {
		src.mu.Lock()
		calls := append([]string(nil), src.deviceCheckCalls...)
		src.mu.Unlock()
		return len(calls) == 1 && calls[0] == "ABCD-EFGH" &&
			tt.HasText("Solian CLI") &&
			tt.HasText("openid") &&
			tt.HasText("profile") &&
			tt.HasText(locales.AccountQrDeviceAuthScopes()) &&
			tt.HasText(locales.AccountQrDeviceAuthApprovalHint()) &&
			tt.HasText(locales.Approve()) &&
			tt.HasText(locales.Decline())
	})

	if err := tt.Click(locales.Approve()); err != nil {
		t.Fatalf("approve device request: %v", err)
	}
	pumpUntil(t, tt, "device approved", func() bool {
		src.mu.Lock()
		calls := append([]string(nil), src.deviceApproveCalls...)
		src.mu.Unlock()
		return len(calls) == 1 && tt.HasText(locales.AccountQrDeviceAuthApproved())
	})
	if tt.HasText(locales.AccountQrDeviceAuthApprovalHint()) || tt.HasText(locales.Decline()) {
		t.Fatalf("pending controls still shown after approval; texts=%q", tt.Texts())
	}
}

func TestAccountQRPageDeviceAuthInvalidCode(t *testing.T) {
	src := &accountQRStubSource{
		fakeSource: &fakeSource{},
		me:         network.CurrentAccount{ID: "u1", Name: "alicen", Nick: "Alice"},
		wallet:     network.WalletDetail{Wallet: network.Wallet{ID: "w1"}, PublicID: "WALLET123"},
		deviceErr:  &network.APIError{Status: http.StatusNotFound, Code: "not_found", Message: "Device code not found or expired."},
	}
	_, tt := accountQRTestApp(t, src)
	pumpUntil(t, tt, "profile QR card", func() bool {
		return tt.HasText(locales.AccountQrDeviceAuthSectionTitle())
	})
	if err := tt.Click(locales.AccountQrDeviceAuthSectionTitle()); err != nil {
		t.Fatalf("open device auth tab: %v", err)
	}
	pumpUntil(t, tt, "device auth section", func() bool {
		return tt.HasText(locales.AccountQrDeviceAuthCheck())
	})
	if err := tt.Focus(locales.AccountQrDeviceAuthUserCode()); err != nil {
		t.Fatalf("focus user code: %v", err)
	}
	tt.Type("zzzz-zzzz")
	if err := tt.Click(locales.AccountQrDeviceAuthCheck()); err != nil {
		t.Fatalf("check device code: %v", err)
	}
	pumpUntil(t, tt, "invalid device code message", func() bool {
		return tt.HasText(locales.AccountQrDeviceAuthInvalidCode()) &&
			!tt.HasText(locales.AccountQrDeviceAuthApprovalHint())
	})
}

func TestAccountQRPageManualAuthQRScan(t *testing.T) {
	deviceName := "Pixel"
	src := &accountQRStubSource{
		fakeSource: &fakeSource{},
		me:         network.CurrentAccount{ID: "u1", Name: "alicen", Nick: "Alice"},
		wallet:     network.WalletDetail{Wallet: network.Wallet{ID: "w1"}, PublicID: "WALLET123"},
		authQRStatus: network.AuthQRStatus{
			QRChallengeID: "qr-1", AuthChallengeID: "ch-1",
			Status: network.QRLoginStatusPending, DeviceName: &deviceName, Platform: 3,
		},
	}
	_, tt := accountQRTestApp(t, src)
	pumpUntil(t, tt, "profile QR card", func() bool {
		return tt.HasText(locales.AccountQrScannerTitle())
	})

	if err := tt.Click(locales.AccountQrScannerTitle()); err != nil {
		t.Fatalf("open scanner dialog: %v", err)
	}
	pumpUntil(t, tt, "scanner dialog", func() bool {
		return tt.HasText(locales.AccountQrScannerHint()) && tt.HasText(locales.AccountQrScannerPayloadLabel())
	})

	// Unsupported payloads are refused without calling the API.
	if err := tt.Focus(locales.AccountQrScannerPayloadLabel()); err != nil {
		t.Fatalf("focus payload: %v", err)
	}
	tt.Type("not a qr payload")
	if err := tt.Click(locales.Confirm()); err != nil {
		t.Fatalf("check unsupported payload: %v", err)
	}
	pumpUntil(t, tt, "unsupported payload note", func() bool {
		src.mu.Lock()
		calls := len(src.scanCalls)
		src.mu.Unlock()
		return calls == 0 && tt.HasText(locales.AccountQrScanUnsupported())
	})

	// Replace the payload with an auth QR link and check it.
	if err := tt.Focus(locales.AccountQrScannerPayloadLabel()); err != nil {
		t.Fatalf("refocus payload: %v", err)
	}
	for range "not a qr payload" {
		tt.Key(0, ui.KeyBackspace)
	}
	tt.Type("solian://auth/qr/qr-1")
	if err := tt.Click(locales.Confirm()); err != nil {
		t.Fatalf("scan auth QR: %v", err)
	}
	pumpUntil(t, tt, "auth QR challenge reviewed", func() bool {
		src.mu.Lock()
		calls := append([]string(nil), src.scanCalls...)
		src.mu.Unlock()
		return len(calls) == 1 && calls[0] == "qr-1" &&
			tt.HasText("Pixel") &&
			tt.HasText(locales.LoginQrCodeStatusPending()) &&
			tt.HasText(locales.Approve()) &&
			tt.HasText(locales.Decline())
	})

	if err := tt.Click(locales.Approve()); err != nil {
		t.Fatalf("approve auth QR: %v", err)
	}
	pumpUntil(t, tt, "auth QR approved", func() bool {
		src.mu.Lock()
		calls := append([]string(nil), src.approveQRCalls...)
		src.mu.Unlock()
		return len(calls) == 1 && calls[0] == "qr-1" &&
			tt.HasText(locales.LoginQrCodeStatusApproved()) &&
			!tt.HasText(locales.LoginQrCodeStatusPending()) &&
			!tt.HasText(locales.Decline())
	})
	if !strings.Contains(strings.Join(tt.Texts(), "|"), "Pixel") {
		t.Fatalf("challenge device name missing after approval; texts=%q", tt.Texts())
	}
}
