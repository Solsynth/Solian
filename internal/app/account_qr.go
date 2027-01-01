package app

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/skip2/go-qrcode"

	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf/blueprints/iui"
	"src.solsynth.dev/islandui/iuf/icons"
	s "src.solsynth.dev/islandui/iuf/style"
	"src.solsynth.dev/islandui/iuf/ui"
)

// pathAccountQR is Solian's account QR page (AccountQrScreen).
const pathAccountQR = "/account/me/qr"

// openAccountQR pushes the account QR page.
func (a *App) openAccountQR() { a.pushRoute(pathAccountQR) }

// AccountQRSource optionally supplies the account QR page's wallet, transfer
// request, QR login and device authorization calls. *network.Client
// implements it.
type AccountQRSource interface {
	GetCurrentWallet(ctx context.Context) (network.WalletDetail, error)
	EnableWalletPublicID(ctx context.Context, walletID string) (network.WalletDetail, error)
	CreateWalletTransferRequest(ctx context.Context, in network.WalletTransferRequestInput) (network.WalletTransferRequest, error)
	GetAuthQRStatus(ctx context.Context, id string) (network.AuthQRStatus, error)
	ScanAuthQR(ctx context.Context, id string) error
	ApproveAuthQR(ctx context.Context, id string) error
	DeclineAuthQR(ctx context.Context, id string) error
	GetDeviceAuthRequest(ctx context.Context, userCode string) (network.DeviceAuthRequest, error)
	ApproveDeviceAuth(ctx context.Context, userCode string) error
	DeclineDeviceAuth(ctx context.Context, userCode string) error
}

var _ AccountQRSource = (*network.Client)(nil)

const accountQRImageSize = 224

// accountQRBitmap encodes data as a QR bitmap for ui.Image. It returns nil
// when the payload cannot be encoded.
func accountQRBitmap(data string) *ui.Bitmap {
	q, err := qrcode.New(data, qrcode.High)
	if err != nil {
		return nil
	}
	return ui.NewBitmap(q.Image(accountQRImageSize))
}

// accountQRImageDir names the folder QR images are saved to. It is the user's
// Downloads folder by default; tests replace it with a temporary directory.
var accountQRImageDir = defaultAccountQRImageDir

func defaultAccountQRImageDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, "Downloads"), nil
}

// accountQRPNG encodes data as a 512px QR image in PNG form.
func accountQRPNG(data string) ([]byte, error) {
	return qrcode.Encode(data, qrcode.High, 512)
}

// saveAccountQRPNG writes data as <name>.png into accountQRImageDir and
// returns the file's path.
func saveAccountQRPNG(name, data string) (string, error) {
	raw, err := accountQRPNG(data)
	if err != nil {
		return "", err
	}
	dir, err := accountQRImageDir()
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	path := filepath.Join(dir, name+".png")
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		return "", err
	}
	return path, nil
}

// accountQRCurrencyShort names a wallet currency the way Solian's
// walletCurrencyShort does, falling back to the raw code.
func accountQRCurrencyShort(currency string) string {
	switch strings.ToLower(strings.TrimSpace(currency)) {
	case "points":
		return locales.WalletCurrencyShortPoints()
	case "golds":
		return locales.WalletCurrencyShortGolds()
	}
	return strings.ToUpper(strings.TrimSpace(currency))
}

// accountQRExpiryLabel is Solian's _formatExpiryLabel for the request sheet.
func accountQRExpiryLabel(hours int) string {
	if hours == 1 {
		return "1 hour"
	}
	return fmt.Sprintf("%d hours", hours)
}

// accountQRAuthQRStatusLabel names one QR login challenge status.
func accountQRAuthQRStatusLabel(status int) string {
	switch status {
	case network.QRLoginStatusScanned:
		return locales.LoginQrCodeStatusScanned()
	case network.QRLoginStatusApproved:
		return locales.LoginQrCodeStatusApproved()
	case network.QRLoginStatusDeclined:
		return locales.LoginQrCodeStatusDeclined()
	case network.QRLoginStatusExpired:
		return locales.Expired()
	default:
		return locales.LoginQrCodeStatusPending()
	}
}

// accountQRDeviceAuthError maps a device-code failure to the message Solian's
// _deviceAuthErrorMessage shows.
func accountQRDeviceAuthError(err error) string {
	var apiErr *network.APIError
	if errors.As(err, &apiErr) {
		switch apiErr.Status {
		case http.StatusNotFound:
			return locales.AccountQrDeviceAuthInvalidCode()
		case http.StatusBadRequest:
			return locales.AccountQrDeviceAuthNoLongerPending()
		}
	}
	if err != nil {
		if msg := strings.TrimSpace(err.Error()); msg != "" {
			return msg
		}
	}
	return locales.UnknownError()
}

// accountQRPanel renders the framed QR image with its caption underneath.
func accountQRPanel(bm *ui.Bitmap, caption string) ui.Element {
	wrap := ui.Box().Style(s.Of(s.Width(s.Fill), s.Align(s.Center)))
	wrap.Children(func() {
		panel := ui.Column().Style(s.Of(
			s.Align(s.Center), s.Justify(s.Center), s.Gap(8),
			s.Padding(16, 16, 16, 14), s.Radius(iui.RadiusCard),
			s.Background(iui.Raised),
		))
		panel.Children(func() {
			if bm != nil {
				ui.Image(bm).Fit(ui.Contain).Style(s.Of(
					s.Width(accountQRImageSize), s.Height(accountQRImageSize),
					s.Radius(iui.RadiusChip), s.NoShrink(true),
				))
			} else {
				ui.Text(locales.AccountQrScanUnsupported()).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.Dim),
					s.MaxWidth(accountQRImageSize),
				))
			}
			if caption != "" {
				ui.Text(caption).Style(s.Of(
					s.Font(iui.FontMono), s.FontSize(12), s.TextColor(iui.Dim),
					s.SingleLine(true), s.MaxWidth(accountQRImageSize+32),
				))
			}
		})
	})
	return wrap
}

// accountQRDataStrip shows the QR payload with a copy action, as Solian's
// _QrDataStrip does.
func accountQRDataStrip(label, value, detail string, onCopy func()) ui.Element {
	strip := ui.Row().Style(s.Of(
		s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(10),
		s.Padding(12, 12, 6, 12), s.Radius(iui.RadiusControl), s.Background(iui.Raised),
	))
	strip.Children(func() {
		ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(4))).Children(func() {
			ui.Text(label).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(11.5), s.TextColor(iui.Dim),
			))
			ui.Text(value).Style(s.Of(
				s.Font(iui.FontMono), s.FontSize(12.5), s.FontWeight(s.Bold),
				s.TextColor(iui.BaseContent), s.SingleLine(true),
			))
			if detail != "" {
				ui.Text(detail).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim),
					s.LineHeight(1.4),
				))
			}
		})
		iui.IconButton(locales.Copy(), iui.GlyphIcon(icons.MaterialContentCopy), iui.ButtonOptions{
			Size:    iui.SizeSmall,
			Tooltip: locales.Copy(),
			OnClick: onCopy,
		})
	})
	return strip
}

// accountQRUnavailableCard explains why the transfer section has no QR and
// offers the recovery actions, as Solian's _TransferUnavailableCard does.
func accountQRUnavailableCard(message, enableLabel string, onEnable, onOpenWallet func()) ui.Element {
	card := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Padding(14), s.Gap(10),
		s.Radius(iui.RadiusControl), s.Background(iui.Raised),
	))
	card.Children(func() {
		ui.Text(message).Style(s.Of(
			s.Font(iui.FontSans), s.FontSize(13), s.TextColor(iui.Dim), s.LineHeight(1.45),
		))
		ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Wrap(true), s.Align(s.Center), s.Gap(8),
		)).Children(func() {
			if onEnable != nil && enableLabel != "" {
				iui.ButtonPrimary(enableLabel, iui.ButtonOptions{
					Size:    iui.SizeSmall,
					OnClick: onEnable,
				})
			}
			iui.Button(locales.AccountQrOpenWallet(), iui.ButtonOptions{
				Size:    iui.SizeSmall,
				OnClick: onOpenWallet,
			})
		})
	})
	return card
}

// accountQRContentFrame is Solian's _QrContentFrame: title, hint and the
// selected section's content in one card.
func accountQRContentFrame(title, subtitle string, body func()) ui.Element {
	frame := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Padding(18), s.Gap(4),
		s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
	))
	frame.Children(func() {
		ui.Text(title).Style(s.Of(
			s.Font(iui.FontSans), s.FontSize(16), s.FontWeight(s.Bold), s.TextColor(iui.BaseContent),
		))
		ui.Text(subtitle).Style(s.Of(
			s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.Dim), s.LineHeight(1.45),
		))
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(12), s.PaddingTop(12))).Children(body)
	})
	return frame
}

// accountQRStep is one numbered step row in the device authorization section.
func accountQRStep(index int, text string) ui.Element {
	row := ui.Row().Style(s.Of(
		s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Start), s.Gap(10),
	))
	row.Children(func() {
		badge := ui.Box().Style(s.Of(
			s.Width(24), s.Height(24), s.NoShrink(true), s.Radius(12),
			s.Background(iui.RailActiveBg), s.Align(s.Center), s.Justify(s.Center),
		))
		badge.Children(func() {
			ui.Text(strconv.Itoa(index)).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(11), s.FontWeight(s.Bold),
				s.TextColor(iui.RailActiveInk),
			))
		})
		ui.Text(text).Style(s.Of(
			s.Font(iui.FontSans), s.FontSize(13), s.TextColor(iui.BaseContent),
			s.LineHeight(1.4), s.Grow(1), s.MinWidth(0),
		))
	})
	return row
}

// accountQRToggleRow is a checkbox row with title and subtitle, standing in
// for Solian's SwitchListTile in the transfer request sheet.
func accountQRToggleRow(title, subtitle string, on *ui.Signal[bool]) ui.Element {
	row := ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(6, 10), s.Gap(2)))
	row.Children(func() {
		head := ui.ButtonBase().Label(title).Role(ui.RoleCheckBox).Checked(on).Style(s.Of(
			s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8),
			s.Background(s.Transparent), s.Padding(0, 0),
		))
		head.OnClick(func() { on.Set(!on.Peek()) })
		head.Children(func() {
			ui.Dynamic(func() {
				checked := on.Get()
				boxBg := iui.Base300
				if checked {
					boxBg = iui.Primary
				}
				box := ui.Box().Style(s.Of(
					s.Width(16), s.Height(16), s.Radius(4), s.NoShrink(true),
					s.Background(boxBg), s.Align(s.Center), s.Justify(s.Center),
					cardMotion,
				))
				if checked {
					box.Children(func() {
						iui.GlyphIcon(icons.MaterialCheck).Element(12).Style(s.Of(
							s.Width(12), s.Height(12), s.TextColor(iui.PrimaryContent),
						))
					})
				}
			})
			ui.Text(title).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(13.5), s.TextColor(iui.BaseContent),
			))
		})
		if subtitle != "" {
			ui.Text(subtitle).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim),
				s.Padding(0, 24, 0, 0),
			))
		}
	})
	return row
}

// accountQRIdentityHero renders the SOLARPASS identity card: badge row,
// avatar with name and handle, and the copyable profile link.
func (a *App) accountQRIdentityHero(me *network.CurrentAccount, profileURL string) ui.Element {
	c := ui.Current()
	displayName := locales.SampleAccountName()
	handle := ""
	pictureURL := ""
	if me != nil {
		handle = strings.TrimSpace(me.Name)
		if n := strings.TrimSpace(me.DisplayName()); n != "" {
			displayName = n
		}
		pictureURL = network.CurrentAccountPictureURL(a.session.server, me)
	}
	card := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Padding(16), s.Gap(14),
		s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
	))
	card.Children(func() {
		ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Width(s.Fill),
			s.Align(s.Center), s.Justify(s.SpaceBetween),
		)).Children(func() {
			badge := ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6),
				s.Padding(5, 10), s.Radius(iui.RadiusCapsule), s.Background(iui.Raised),
			))
			badge.Children(func() {
				iui.GlyphIcon(icons.MaterialQrCode2).Element(15).Style(s.Of(s.Width(15), s.Height(15), s.TextColor(iui.BaseContent)))
				ui.Text("SOLARPASS").Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(10.5), s.FontWeight(s.Bold),
					s.LetterSpacing(1.2), s.TextColor(iui.BaseContent),
				))
			})
			iui.FilledGlyphIcon(icons.MaterialVerified).Element(18).Style(s.Of(s.Width(18), s.Height(18), s.TextColor(iui.Primary)))
		})
		ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(12),
		)).Children(func() {
			dashCircleAvatar(displayName, pictureURL, 48)
			ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
				accountNameForCurrent(me, displayName, s.Of(
					s.Font(iui.FontSans), s.FontSize(18), s.FontWeight(s.Bold), s.TextColor(iui.BaseContent),
				))
				if handle != "" {
					ui.Text("@" + handle).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(13), s.TextColor(iui.Dim), s.SingleLine(true),
					))
				}
			})
		})
		link := ui.ButtonBase().Label(profileURL).Tooltip(profileURL).Style(s.Of(
			s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(8),
			s.Padding(9, 12), s.Radius(iui.RadiusControl), s.Background(iui.Raised),
			s.Hover(s.Background(iui.CardBgHover)), cardMotion,
		))
		link.OnClick(func() {
			c.WriteClipboard(profileURL)
			showSnackbar(c, locales.LinkCopied())
		})
		link.Children(func() {
			iui.GlyphIcon(icons.MaterialLink).Element(16).Style(s.Of(s.Width(16), s.Height(16), s.TextColor(iui.Dim), s.NoShrink(true)))
			ui.Text(profileURL).Style(s.Of(
				s.Font(iui.FontMono), s.FontSize(11.5), s.TextColor(iui.BaseContent),
				s.Grow(1), s.MinWidth(0), s.SingleLine(true),
			))
			iui.GlyphIcon(icons.MaterialContentCopy).Element(15).Style(s.Of(s.Width(15), s.Height(15), s.TextColor(iui.Dim), s.NoShrink(true)))
		})
	})
	return card
}

// accountQRPage renders Solian's AccountQrScreen (account_qr.dart): the
// SOLARPASS identity card with the profile QR, the wallet transfer QR section
// (receive transfers and fixed-amount requests), and the device
// authorization section. Desktop has no camera, so the mobile scanner is
// replaced by a manual QR auth payload dialog in the header.
func (a *App) accountQRPage(wide func() bool) {
	c := ui.Current()
	src, hasSource := a.session.source.(AccountQRSource)
	authed := strings.TrimSpace(a.session.token) != "" || (hasSource && a.session.source != nil && isStubSource(a.session.source))
	canFetch := hasSource && authed && src != nil

	ctx, cancel := context.WithCancel(context.Background())
	ui.OnCleanup(cancel)

	// The identity card needs the signed-in account snapshot; a deep link
	// may arrive before the account hub fetched it.
	if a.session.me.Peek() == nil && authed {
		if cs, ok := a.session.source.(CurrentAccountSource); ok {
			go func() {
				if acc, err := cs.GetCurrentAccount(ctx); err == nil && acc.Name != "" {
					c.Post(func() {
						cp := acc
						a.session.me.Set(&cp)
					})
				}
			}()
		}
	}

	selectedSection := ui.NewSignal("profile")
	qrCache := map[string]*ui.Bitmap{}
	qrFor := func(data string) *ui.Bitmap {
		if data == "" {
			return nil
		}
		if bm, ok := qrCache[data]; ok {
			return bm
		}
		bm := accountQRBitmap(data)
		qrCache[data] = bm
		return bm
	}

	copyText := func(value, message string) {
		c.WriteClipboard(value)
		showSnackbar(c, message)
	}
	saveQR := func(name, data string) {
		if strings.TrimSpace(data) == "" {
			return
		}
		go func() {
			_, err := saveAccountQRPNG(name, data)
			c.Post(func() {
				if err != nil {
					showSnackbar(c, err.Error())
					return
				}
				showSnackbar(c, locales.AccountQrImageSaved())
			})
		}()
	}

	sp := newSudoPrompt()

	// ── transfer section state ───────────────────────────────────────────
	wallet := ui.NewSignalFunc[*network.WalletDetail](nil, nil)
	walletLoading := ui.NewSignal(false)
	walletErr := ui.NewSignal("")
	walletReload := ui.NewSignal(0)
	activeRequest := ui.NewSignalFunc[*network.WalletTransferRequest](nil, nil)

	loadWallet := func() {
		if !canFetch {
			return
		}
		if wallet.Peek() == nil {
			walletLoading.Set(true)
		}
		walletErr.Set("")
		go func() {
			w, err := src.GetCurrentWallet(ctx)
			c.Post(func() {
				walletLoading.Set(false)
				if err != nil {
					wallet.Set(nil)
					var apiErr *network.APIError
					if errors.As(err, &apiErr) && apiErr.Status == http.StatusNotFound {
						walletErr.Set("")
						return
					}
					walletErr.Set(err.Error())
					return
				}
				cp := w
				wallet.Set(&cp)
			})
		}()
	}
	ui.Effect(func() {
		_ = walletReload.Get()
		loadWallet()
	})

	doEnable := func() {
		if !canFetch {
			return
		}
		w := wallet.Peek()
		if w == nil {
			return
		}
		id := w.ID
		go func() {
			updated, err := src.EnableWalletPublicID(ctx, id)
			c.Post(func() {
				if err != nil {
					showSnackbar(c, err.Error())
					return
				}
				if updated.ID != "" {
					cp := updated
					wallet.Set(&cp)
				}
				showSnackbar(c, locales.WalletPublicIdEnabled())
			})
		}()
	}

	// Transfer request sheet state.
	reqOpen := ui.NewSignal(false)
	reqAmount := ui.NewSignal("")
	reqCurrency := ui.NewSignal("golds")
	reqRemark := ui.NewSignal("")
	reqExpiry := ui.NewSignal(24)
	reqFreeze := ui.NewSignal(false)
	reqConfirm := ui.NewSignal(false)
	reqBusy := ui.NewSignal(false)
	reqErr := ui.NewSignal("")

	openRequestSheet := func() {
		reqAmount.Set("")
		reqCurrency.Set("golds")
		reqRemark.Set("")
		reqExpiry.Set(24)
		reqFreeze.Set(false)
		reqConfirm.Set(false)
		reqErr.Set("")
		reqOpen.Set(true)
	}
	submitRequest := func() {
		if !canFetch || reqBusy.Peek() {
			return
		}
		w := wallet.Peek()
		if w == nil {
			return
		}
		amount, err := strconv.ParseFloat(strings.TrimSpace(reqAmount.Peek()), 64)
		if err != nil || amount <= 0 {
			reqErr.Set(locales.InvalidAmount())
			return
		}
		reqBusy.Set(true)
		reqErr.Set("")
		input := network.WalletTransferRequestInput{
			WalletID:            w.ID,
			Amount:              amount,
			Currency:            reqCurrency.Peek(),
			Remark:              strings.TrimSpace(reqRemark.Peek()),
			ExpirationHours:     reqExpiry.Peek(),
			Freeze:              reqFreeze.Peek(),
			RequireConfirmation: reqConfirm.Peek(),
		}
		go func() {
			created, err := src.CreateWalletTransferRequest(ctx, input)
			c.Post(func() {
				reqBusy.Set(false)
				if err != nil {
					reqErr.Set(err.Error())
					return
				}
				cp := created
				activeRequest.Set(&cp)
				reqOpen.Set(false)
				showSnackbar(c, locales.AccountQrRequestCreated())
			})
		}()
	}

	// ── device authorization state ───────────────────────────────────────
	deviceCode := ui.NewSignal("")
	deviceReq := ui.NewSignalFunc[*network.DeviceAuthRequest](nil, nil)
	deviceLoading := ui.NewSignal(false)
	deviceErr := ui.NewSignal("")
	deviceBusy := ui.NewSignal(false)

	checkDevice := func() {
		if !canFetch || deviceLoading.Peek() {
			return
		}
		code := network.NormalizeDeviceUserCode(deviceCode.Peek())
		deviceLoading.Set(true)
		deviceErr.Set("")
		go func() {
			req, err := src.GetDeviceAuthRequest(ctx, code)
			c.Post(func() {
				deviceLoading.Set(false)
				if err != nil {
					deviceReq.Set(nil)
					deviceErr.Set(accountQRDeviceAuthError(err))
					return
				}
				cp := req
				deviceReq.Set(&cp)
			})
		}()
	}
	resolveDevice := func(approve bool) {
		if !canFetch || deviceBusy.Peek() {
			return
		}
		req := deviceReq.Peek()
		if req == nil {
			return
		}
		code := network.NormalizeDeviceUserCode(req.UserCode)
		if code == "" {
			code = network.NormalizeDeviceUserCode(deviceCode.Peek())
		}
		deviceBusy.Set(true)
		deviceErr.Set("")
		a.runWithSudo(c, sp, func(actionCtx context.Context) error {
			if approve {
				return src.ApproveDeviceAuth(actionCtx, code)
			}
			return src.DeclineDeviceAuth(actionCtx, code)
		}, func() {
			deviceBusy.Set(false)
			if cur := deviceReq.Peek(); cur != nil {
				cp := *cur
				if approve {
					cp.Status = "approved"
				} else {
					cp.Status = "declined"
				}
				deviceReq.Set(&cp)
			}
			if approve {
				showSnackbar(c, locales.AccountQrDeviceAuthApproved())
			} else {
				showSnackbar(c, locales.AccountQrDeviceAuthDeclined())
			}
		}, func(err error) {
			deviceBusy.Set(false)
			deviceErr.Set(accountQRDeviceAuthError(err))
		})
	}

	// ── manual QR login scan state ───────────────────────────────────────
	scanOpen := ui.NewSignal(false)
	scanPayload := ui.NewSignal("")
	scanBusy := ui.NewSignal(false)
	scanErr := ui.NewSignal("")
	scanStatus := ui.NewSignalFunc[*network.AuthQRStatus](nil, nil)
	scanID := ui.NewSignal("")

	openScanner := func() {
		scanPayload.Set("")
		scanErr.Set("")
		scanStatus.Set(nil)
		scanID.Set("")
		scanBusy.Set(false)
		scanOpen.Set(true)
	}
	checkScan := func() {
		if !canFetch || scanBusy.Peek() {
			return
		}
		id := network.ParseAuthQRChallengeID(scanPayload.Peek())
		if id == "" {
			scanErr.Set(locales.AccountQrScanUnsupported())
			scanStatus.Set(nil)
			return
		}
		scanBusy.Set(true)
		scanErr.Set("")
		go func() {
			scanErrNow := src.ScanAuthQR(ctx, id)
			var apiErr *network.APIError
			if scanErrNow != nil && !(errors.As(scanErrNow, &apiErr) && (apiErr.Status == http.StatusBadRequest || apiErr.Status == http.StatusConflict)) {
				c.Post(func() {
					scanBusy.Set(false)
					scanErr.Set(scanErrNow.Error())
				})
				return
			}
			st, err := src.GetAuthQRStatus(ctx, id)
			c.Post(func() {
				scanBusy.Set(false)
				if err != nil {
					scanStatus.Set(nil)
					scanErr.Set(err.Error())
					return
				}
				cp := st
				scanStatus.Set(&cp)
				scanID.Set(id)
			})
		}()
	}
	resolveScan := func(approve bool) {
		if !canFetch || scanBusy.Peek() {
			return
		}
		id := scanID.Peek()
		if id == "" {
			return
		}
		scanBusy.Set(true)
		scanErr.Set("")
		a.runWithSudo(c, sp, func(actionCtx context.Context) error {
			if approve {
				return src.ApproveAuthQR(actionCtx, id)
			}
			return src.DeclineAuthQR(actionCtx, id)
		}, func() {
			scanBusy.Set(false)
			if cur := scanStatus.Peek(); cur != nil {
				cp := *cur
				if approve {
					cp.Status = network.QRLoginStatusApproved
				} else {
					cp.Status = network.QRLoginStatusDeclined
				}
				scanStatus.Set(&cp)
			}
		}, func(err error) {
			scanBusy.Set(false)
			scanErr.Set(err.Error())
		})
	}

	// ── page ─────────────────────────────────────────────────────────────
	page := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Height(s.Fill), s.Background(iui.Base100),
	))
	page.Children(func() {
		a.subPageHeader(locales.AccountQrCodeTitle(), iui.GlyphIcon(icons.MaterialQrCode2), func() {
			if canFetch {
				headerIcon(locales.AccountQrScannerTitle(), iui.GlyphIcon(icons.MaterialQrCode2), openScanner)
			}
		})

		host := ui.Box().Style(s.Of(
			s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Align(s.Center),
		))
		host.Children(func() {
			if !authed && !canFetch {
				iui.EmptyState(iui.EmptyStateOptions{
					Icon:  iui.GlyphIcon(icons.MaterialQrCode2),
					Title: locales.AccountQrCodeTitle(),
					Body:  locales.AccountQrCodeSubtitle(),
					Action: func() {
						iui.ButtonPrimary(locales.SettingsTitle(), iui.ButtonOptions{
							Size:    iui.SizeSmall,
							OnClick: a.openSettings,
						})
					},
				})
				return
			}

			sv := iui.ScrollView(iui.ScrollOptions{Extent: 28, Color: iui.Base100}, func() {
				ui.Box().Style(s.Of(
					s.Width(s.Fill), s.Align(s.Center), s.Padding(8, 12, 36, 12),
				)).Children(func() {
					ui.Column().Style(s.Of(
						s.Width(s.Fill), s.MaxWidth(560), s.Gap(14),
					)).Children(func() {
						// Identity hero (loads with the account snapshot).
						ui.Dynamic(func() {
							me := a.session.me.Get()
							if me == nil {
								card := ui.Column().Style(s.Of(
									s.Width(s.Fill), s.Padding(16),
									s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
								))
								card.Children(func() {
									iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonRows, Rows: 2})
								})
								return
							}
							a.accountQRIdentityHero(me, network.AccountWebURL(me.Name))
						})

						// Section tabs.
						iui.SegmentedTabs(selectedSection, []iui.Tab{
							{Key: "profile", Label: locales.AccountQrProfileSectionTitle()},
							{Key: "transfer", Label: locales.AccountQrTransferSectionTitle()},
							{Key: "deviceAuth", Label: locales.AccountQrDeviceAuthSectionTitle()},
						}, iui.TabBoxOptions{Label: locales.AccountQrCodeTitle()})

						// Active section.
						ui.Dynamic(func() {
							section := selectedSection.Get()
							hasRequest := activeRequest.Get() != nil
							title := locales.AccountQrProfileSectionTitle()
							subtitle := locales.AccountQrCodeHint()
							switch section {
							case "transfer":
								title = locales.AccountQrTransferSectionTitle()
								subtitle = locales.AccountQrTransferHint()
								if hasRequest {
									title = locales.AccountQrTransferRequestSectionTitle()
									subtitle = locales.AccountQrTransferRequestHint()
								}
							case "deviceAuth":
								title = locales.AccountQrDeviceAuthSectionTitle()
								subtitle = locales.AccountQrDeviceAuthHint()
							}

							accountQRContentFrame(title, subtitle, func() {
								switch section {
								case "profile":
									ui.Dynamic(func() {
										me := a.session.me.Get()
										if me == nil {
											iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonRows, Rows: 3})
											return
										}
										handle := strings.TrimSpace(me.Name)
										if handle == "" {
											iui.EmptyState(iui.EmptyStateOptions{
												Icon:  iui.GlyphIcon(icons.MaterialQrCode2),
												Title: locales.AccountQrCodeTitle(),
												Body:  locales.AccountQrCodeSubtitle(),
											})
											return
										}
										profileURL := network.AccountWebURL(handle)
										ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(14))).Children(func() {
											accountQRPanel(qrFor(profileURL), "@"+handle)
											ui.Row().Style(s.Of(
												s.Direction(s.Horizontal), s.Width(s.Fill), s.Gap(8),
											)).Children(func() {
												iui.PillButton(locales.CopyLink(), iui.GlyphIcon(icons.MaterialContentCopy), iui.ButtonOptions{
													OnClick: func() {
														copyText(profileURL, locales.LinkCopied())
													},
												})
												iui.PillButton(locales.Save(), iui.GlyphIcon(icons.MaterialDownload), iui.ButtonOptions{
													OnClick: func() {
														saveQR("profile-qr", profileURL)
													},
												})
											})
										})
									})

								case "transfer":
									ui.Dynamic(func() {
										if !canFetch {
											accountQRUnavailableCard(
												locales.AccountQrWalletUnavailable(), "", nil,
												func() { a.openWallet() },
											)
											return
										}
										if walletLoading.Get() && wallet.Peek() == nil {
											iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonRows, Rows: 3})
											return
										}
										w := wallet.Get()
										if w == nil || w.ID == "" {
											msg := locales.AccountQrWalletUnavailable()
											if walletErr.Get() != "" {
												msg = locales.AccountQrTransferUnavailable()
											}
											accountQRUnavailableCard(msg, "", nil, func() { a.openWallet() })
											return
										}
										if !w.HasPublicID() {
											accountQRUnavailableCard(
												locales.AccountQrTransferUnavailable(),
												locales.AccountQrEnableWalletId(),
												doEnable,
												func() { a.openWallet() },
											)
											return
										}

										req := activeRequest.Get()
										data := ""
										caption := ""
										label := locales.WalletPublicId()
										value := w.PublicID
										detail := ""
										copyMsg := locales.WalletPublicIdCopied()
										saveName := "transfer-qr"
										if req != nil {
											data = network.BuildWalletTransferRequestShareURL(req.ID)
											shareURL := data
											caption = fmt.Sprintf("%.2f %s", req.Amount, accountQRCurrencyShort(req.Currency))
											label = locales.AccountQrTransferRequestLabel()
											value = shareURL
											expiry := ""
											if req.ExpiresAt != nil {
												expiry = req.ExpiresAt.Local().Format("2006-01-02 15:04")
											}
											detail = locales.AccountQrTransferRequestSummary(
												fmt.Sprintf("%.2f", req.Amount),
												accountQRCurrencyShort(req.Currency),
												expiry,
											)
											copyMsg = locales.Copied()
											saveName = "transfer-request-qr"
										} else {
											nick := ""
											if me := a.session.me.Peek(); me != nil {
												nick = strings.TrimSpace(me.Nick)
												if nick == "" {
													nick = strings.TrimSpace(me.Name)
												}
											}
											data = network.BuildWalletTransferQRData(w.PublicID, nick)
											caption = w.PublicID
										}

										ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(12))).Children(func() {
											accountQRPanel(qrFor(data), caption)
											accountQRDataStrip(label, value, detail, func() {
												copyText(value, copyMsg)
											})
											ui.Row().Style(s.Of(
												s.Direction(s.Horizontal), s.Width(s.Fill), s.Gap(8),
											)).Children(func() {
												iui.PillButton(locales.CopyLink(), iui.GlyphIcon(icons.MaterialContentCopy), iui.ButtonOptions{
													OnClick: func() {
														copyText(data, locales.LinkCopied())
													},
												})
												iui.PillButton(locales.Save(), iui.GlyphIcon(icons.MaterialDownload), iui.ButtonOptions{
													OnClick: func() {
														saveQR(saveName, data)
													},
												})
											})
											createLabel := locales.AccountQrRequestCreate()
											if req != nil {
												createLabel = locales.AccountQrRequestRefresh()
											}
											iui.ButtonPrimary(createLabel, iui.ButtonOptions{
												Size:    iui.SizeMedium,
												OnClick: openRequestSheet,
											})
											if req != nil {
												iui.ButtonQuiet(locales.AccountQrRequestClear(), iui.ButtonOptions{
													Size: iui.SizeSmall,
													OnClick: func() {
														activeRequest.Set(nil)
													},
												})
											}
										})
									})

								default: // deviceAuth
									ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(12))).Children(func() {
										ui.Text(locales.AccountQrDeviceAuthDescription()).Style(s.Of(
											s.Font(iui.FontSans), s.FontSize(13), s.TextColor(iui.Dim), s.LineHeight(1.45),
										))
										steps := ui.Column().Style(s.Of(
											s.Width(s.Fill), s.Padding(12), s.Gap(10),
											s.Radius(iui.RadiusControl), s.Background(iui.Raised),
										))
										steps.Children(func() {
											accountQRStep(1, locales.AccountQrDeviceAuthStepOpen())
											accountQRStep(2, locales.AccountQrDeviceAuthStepEnter())
										})
										field := iui.TextField(deviceCode, iui.FieldOptions{
											Label:       locales.AccountQrDeviceAuthUserCode(),
											Placeholder: "XXXX-XXXX",
											Size:        iui.FieldMedium,
										})
										field.Style(s.Of(s.Width(s.Fill)))
										ui.Dynamic(func() {
											busy := deviceLoading.Get()
											clean := strings.ReplaceAll(network.NormalizeDeviceUserCode(deviceCode.Get()), "-", "")
											ui.Row().Style(s.Of(
												s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(8),
											)).Children(func() {
												iui.ButtonPrimary(locales.AccountQrDeviceAuthCheck(), iui.ButtonOptions{
													Disabled: busy || len(clean) != 8,
													OnClick:  checkDevice,
												})
											})
										})
										ui.Dynamic(func() {
											if msg := deviceErr.Get(); msg != "" {
												iui.Note(iui.ToneDanger, msg)
											}
										})
										ui.Dynamic(func() {
											req := deviceReq.Get()
											if req == nil {
												return
											}
											status := strings.ToLower(strings.TrimSpace(req.Status))
											card := ui.Column().Style(s.Of(
												s.Width(s.Fill), s.Padding(14), s.Gap(8),
												s.Radius(iui.RadiusControl), s.Background(iui.Raised),
											))
											card.Children(func() {
												ui.Row().Style(s.Of(
													s.Direction(s.Horizontal), s.Width(s.Fill),
													s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8),
												)).Children(func() {
													ui.Text(req.DisplayName()).Style(s.Of(
														s.Font(iui.FontSans), s.FontSize(14), s.FontWeight(s.Bold),
														s.TextColor(iui.BaseContent), s.Grow(1), s.MinWidth(0),
														s.SingleLine(true),
													))
													if code := strings.TrimSpace(req.UserCode); code != "" {
														ui.Text(code).Style(s.Of(
															s.Font(iui.FontMono), s.FontSize(12.5), s.TextColor(iui.Dim),
															s.NoShrink(true),
														))
													}
												})
												if len(req.Scopes) > 0 {
													ui.Text(locales.AccountQrDeviceAuthScopes()).Style(s.Of(
														s.Font(iui.FontSans), s.FontSize(11.5), s.TextColor(iui.Dim),
													))
													ui.Row().Style(s.Of(
														s.Direction(s.Horizontal), s.Wrap(true), s.GapX(6), s.GapY(6),
													)).Children(func() {
														for _, scope := range req.Scopes {
															iui.Chip(scope)
														}
													})
												}
												switch status {
												case "approved":
													ui.Text(locales.AccountQrDeviceAuthApproved()).Style(s.Of(
														s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.Success),
													))
												case "declined":
													ui.Text(locales.AccountQrDeviceAuthDeclined()).Style(s.Of(
														s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.Dim),
													))
												case "expired":
													ui.Text(locales.Expired()).Style(s.Of(
														s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.Dim),
													))
												default:
													ui.Text(locales.AccountQrDeviceAuthApprovalHint()).Style(s.Of(
														s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.Dim),
														s.LineHeight(1.45),
													))
													ui.Dynamic(func() {
														busy := deviceBusy.Get()
														ui.Row().Style(s.Of(
															s.Direction(s.Horizontal), s.Width(s.Fill), s.Gap(8),
														)).Children(func() {
															iui.Button(locales.Decline(), iui.ButtonOptions{
																Size:     iui.SizeSmall,
																Disabled: busy,
																OnClick:  func() { resolveDevice(false) },
															})
															iui.ButtonPrimary(locales.Approve(), iui.ButtonOptions{
																Size:     iui.SizeSmall,
																Disabled: busy,
																OnClick:  func() { resolveDevice(true) },
															})
														})
													})
												}
											})
										})
									})
								}
							})
						})
					})
				})
			})
			sv.Style(s.Of(s.Grow(1), s.MinHeight(0)))
		})
	})

	// ── transfer request dialog ──────────────────────────────────────────
	iui.Dialog(reqOpen, iui.DialogOptions{
		Title:      locales.AccountQrRequestCreate(),
		CloseLabel: locales.Close(),
		MaxWidth:   460,
		MaxHeight:  640,
	}, func() {
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(16), s.Gap(12))).Children(func() {
			ui.Text(locales.AccountQrRequestSheetHint()).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(13), s.TextColor(iui.Dim), s.LineHeight(1.45),
			))
			amount := iui.TextField(reqAmount, iui.FieldOptions{
				Label:       locales.TransferAmount(),
				Placeholder: "0.00",
				Size:        iui.FieldMedium,
			})
			amount.Style(s.Of(s.Width(s.Fill)))
			ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Width(s.Fill), s.Gap(8), s.Wrap(true),
			)).Children(func() {
				filterChip(locales.WalletCurrencyShortPoints(),
					func() bool { return reqCurrency.Get() == "points" },
					func() { reqCurrency.Set("points") })
				filterChip(locales.WalletCurrencyShortGolds(),
					func() bool { return reqCurrency.Get() == "golds" },
					func() { reqCurrency.Set("golds") })
			})
			remark := iui.TextArea(reqRemark, iui.FieldOptions{
				Label:       locales.TransferRemark(),
				Placeholder: locales.AddRemarkForTransfer(),
				Size:        iui.FieldMedium,
			})
			remark.Style(s.Of(s.Width(s.Fill)))
			ui.Text(locales.AccountQrRequestExpiry()).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(12.5), s.FontWeight(s.Semibold), s.TextColor(iui.Dim),
			))
			ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Width(s.Fill), s.Wrap(true), s.GapX(6), s.GapY(6),
			)).Children(func() {
				for _, hours := range []int{1, 6, 24, 72, 168} {
					h := hours
					filterChip(accountQRExpiryLabel(h),
						func() bool { return reqExpiry.Get() == h },
						func() { reqExpiry.Set(h) })
				}
			})
			opts := ui.Column().Style(s.Of(
				s.Width(s.Fill), s.Padding(4), s.Radius(iui.RadiusControl), s.Background(iui.Raised),
			))
			opts.Children(func() {
				accountQRToggleRow(locales.FreezeTransfer(), locales.FreezeTransferHint(), reqFreeze)
				accountQRToggleRow(locales.RequireConfirmation(), locales.RequireConfirmationHint(), reqConfirm)
			})
			ui.Dynamic(func() {
				if msg := reqErr.Get(); msg != "" {
					iui.Note(iui.ToneDanger, msg)
				}
				ui.Row().Style(s.Of(
					s.Direction(s.Horizontal), s.Width(s.Fill), s.Justify(s.End), s.Align(s.Center), s.Gap(8),
				)).Children(func() {
					iui.Button(locales.Cancel(), iui.ButtonOptions{
						Size:    iui.SizeSmall,
						OnClick: func() { reqOpen.Set(false) },
					})
					iui.ButtonPrimary(locales.AccountQrRequestCreate(), iui.ButtonOptions{
						Size:     iui.SizeSmall,
						Disabled: reqBusy.Get(),
						OnClick:  submitRequest,
					})
				})
			})
		})
	})

	// ── manual QR login scan dialog (desktop has no camera) ──────────────
	iui.Dialog(scanOpen, iui.DialogOptions{
		Title:      locales.AccountQrScannerTitle(),
		CloseLabel: locales.Close(),
		MaxWidth:   440,
	}, func() {
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(16), s.Gap(12))).Children(func() {
			ui.Text(locales.AccountQrScannerHint()).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(13), s.TextColor(iui.Dim), s.LineHeight(1.45),
			))
			payload := iui.TextField(scanPayload, iui.FieldOptions{
				Label:       locales.AccountQrScannerPayloadLabel(),
				Placeholder: "solian://auth/qr/…",
				Size:        iui.FieldMedium,
			})
			payload.Style(s.Of(s.Width(s.Fill)))
			ui.Dynamic(func() {
				if msg := scanErr.Get(); msg != "" {
					iui.Note(iui.ToneDanger, msg)
				}
			})
			ui.Dynamic(func() {
				st := scanStatus.Get()
				if st == nil {
					return
				}
				card := ui.Column().Style(s.Of(
					s.Width(s.Fill), s.Padding(12), s.Gap(8),
					s.Radius(iui.RadiusControl), s.Background(iui.Raised),
				))
				card.Children(func() {
					if st.DeviceName != nil && strings.TrimSpace(*st.DeviceName) != "" {
						ui.Text(strings.TrimSpace(*st.DeviceName)).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(13.5), s.FontWeight(s.Bold), s.TextColor(iui.BaseContent),
						))
					}
					ui.Text(accountQRAuthQRStatusLabel(st.Status)).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.Dim),
					))
					switch st.Status {
					case network.QRLoginStatusPending, network.QRLoginStatusScanned:
						ui.Dynamic(func() {
							busy := scanBusy.Get()
							ui.Row().Style(s.Of(
								s.Direction(s.Horizontal), s.Width(s.Fill), s.Gap(8),
							)).Children(func() {
								iui.Button(locales.Decline(), iui.ButtonOptions{
									Size:     iui.SizeSmall,
									Disabled: busy,
									OnClick:  func() { resolveScan(false) },
								})
								iui.ButtonPrimary(locales.Approve(), iui.ButtonOptions{
									Size:     iui.SizeSmall,
									Disabled: busy,
									OnClick:  func() { resolveScan(true) },
								})
							})
						})
					}
				})
			})
			ui.Dynamic(func() {
				busy := scanBusy.Get()
				ui.Row().Style(s.Of(
					s.Direction(s.Horizontal), s.Width(s.Fill), s.Justify(s.End), s.Align(s.Center), s.Gap(8),
				)).Children(func() {
					iui.Button(locales.Cancel(), iui.ButtonOptions{
						Size:    iui.SizeSmall,
						OnClick: func() { scanOpen.Set(false) },
					})
					iui.ButtonPrimary(locales.Confirm(), iui.ButtonOptions{
						Size:     iui.SizeSmall,
						Disabled: busy,
						OnClick:  checkScan,
					})
				})
			})
		})
	})

	a.sudoPromptDialog(sp)
}
