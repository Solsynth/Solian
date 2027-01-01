package app

import (
	"context"
	"strconv"
	"strings"
	"time"

	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf/blueprints/iui"
	"src.solsynth.dev/islandui/iuf/icons"
	s "src.solsynth.dev/islandui/iuf/style"
	"src.solsynth.dev/islandui/iuf/ui"
)

// SecuritySource supplies the account's authentication factors, password
// change and security preferences. Sudo-gated actions surface the server's
// AUTH_SUDO_REQUIRED error, which the shared runWithSudo prompt handles.
type SecuritySource interface {
	ListAccountFactors(ctx context.Context) ([]network.AuthFactorRecord, error)
	CreateAccountFactor(ctx context.Context, factorType int, secret *string) (network.AuthFactorRecord, error)
	EnableAccountFactor(ctx context.Context, id, code string) (network.AuthFactorRecord, error)
	DisableAccountFactor(ctx context.Context, id string) (network.AuthFactorRecord, error)
	DeleteAccountFactor(ctx context.Context, id string) error
	ChangeAccountPassword(ctx context.Context, current, next string) error
	GetSecurityPreferences(ctx context.Context) (network.SecurityPreferences, error)
	UpdateSecurityPreferences(ctx context.Context, mode string) (network.SecurityPreferences, error)
}

// SessionSource supplies the account's active sessions and their revocation.
type SessionSource interface {
	ListAuthSessions(ctx context.Context, offset, take int, sessionType *int) ([]network.AuthSession, int, error)
	ListAuthSessionChildren(ctx context.Context, parentID string, offset, take int) ([]network.AuthSession, int, error)
	RevokeAuthSession(ctx context.Context, id string) error
}

// DeviceSource supplies the account's authenticated devices.
type DeviceSource interface {
	ListAuthDevices(ctx context.Context, offset, take int) ([]network.AuthDevice, int, error)
	RevokeAuthDevice(ctx context.Context, deviceID string) error
	UpdateAuthDeviceLabel(ctx context.Context, deviceID, label string) error
}

// ContactSource supplies the account's contact methods.
type ContactSource interface {
	ListContactMethods(ctx context.Context) ([]network.ContactMethod, error)
	CreateContactMethod(ctx context.Context, contactType int, content string) (network.ContactMethod, error)
	VerifyContactMethod(ctx context.Context, id string) (network.ContactMethod, error)
	SetPrimaryContactMethod(ctx context.Context, id string) (network.ContactMethod, error)
	SetContactMethodPublic(ctx context.Context, id string, isPublic bool) (network.ContactMethod, error)
	DeleteContactMethod(ctx context.Context, id string) error
}

// ConnectionSource supplies the account's external service connections.
type ConnectionSource interface {
	ListAccountConnections(ctx context.Context) ([]network.AccountConnection, error)
	RemoveAccountConnection(ctx context.Context, id string) error
	SetAccountConnectionVisibility(ctx context.Context, id string, isPublic bool) (network.AccountConnection, error)
}

// AuthorizedAppSource supplies the third-party apps holding account access.
type AuthorizedAppSource interface {
	ListAuthorizedApps(ctx context.Context, offset, take int) ([]network.AuthorizedApp, int, error)
	RevokeAuthorizedApp(ctx context.Context, id string) error
}

// APIKeySource supplies the account's personal API keys.
type APIKeySource interface {
	ListAPIKeys(ctx context.Context) ([]network.APIKey, error)
	CreateAPIKey(ctx context.Context, label string, expiredAt *time.Time) (network.CreatedAPIKey, error)
	RevokeAPIKey(ctx context.Context, id string) error
	RotateAPIKey(ctx context.Context, id string) (string, error)
}

// Compile-time proof that the real client backs every security page.
var (
	_ SecuritySource      = (*network.Client)(nil)
	_ SessionSource       = (*network.Client)(nil)
	_ DeviceSource        = (*network.Client)(nil)
	_ ContactSource       = (*network.Client)(nil)
	_ ConnectionSource    = (*network.Client)(nil)
	_ AuthorizedAppSource = (*network.Client)(nil)
	_ APIKeySource        = (*network.Client)(nil)
)

// openAuthFactors pushes the authentication factors page.
func (a *App) openAuthFactors() { a.pushRoute(pathAuthFactors) }

// openAuthDevices pushes the authenticated devices page.
func (a *App) openAuthDevices() { a.pushRoute(pathAuthDevices) }

// openAuthSessions pushes the active sessions page.
func (a *App) openAuthSessions() { a.pushRoute(pathAuthSessions) }

// openContacts pushes the contact methods page.
func (a *App) openContacts() { a.pushRoute(pathContacts) }

// openConnections pushes the external account connections page.
func (a *App) openConnections() { a.pushRoute(pathConnections) }

// openSecurityPreferences pushes the security mode page.
func (a *App) openSecurityPreferences() { a.pushRoute(pathSecurityPreferences) }

// openAuthorizedApps pushes the authorized apps page.
func (a *App) openAuthorizedApps() { a.pushRoute(pathAuthorizedApps) }

// openAPIKeys pushes the API keys page.
func (a *App) openAPIKeys() { a.pushRoute(pathAPIKeys) }

// securityCanFetch reports whether the page has a signed-in source to load
// from, matching the other authenticated account pages.
func securityCanFetch(a *App, hasSource bool) bool {
	if !hasSource || a.session.source == nil {
		return false
	}
	return strings.TrimSpace(a.session.token) != "" || isStubSource(a.session.source)
}

// securityActionLabel names a row action for assistive tech and tests so
// repeated actions across cards stay distinct.
func securityActionLabel(action, subject string) string {
	return action + ": " + subject
}

// securityShell renders a security page: shared subpage header plus a centred
// scrolling feed column hosting body.
func (a *App) securityShell(title string, icon iui.Icon, trailing func(), body func()) {
	page := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Height(s.Fill), s.Background(iui.Base100),
	))
	page.Children(func() {
		a.subPageHeader(title, icon, trailing)
		host := ui.Box().Style(s.Of(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Align(s.Center)))
		host.Children(func() {
			feedColumn(body)
		})
	})
}

// securitySignIn renders the signed-out prompt shared by the security pages.
func (a *App) securitySignIn(icon iui.Icon, body string) {
	iui.EmptyState(iui.EmptyStateOptions{
		Icon:  icon,
		Title: locales.SignIn(),
		Body:  body,
		Action: func() {
			iui.ButtonPrimary(locales.SettingsTitle(), iui.ButtonOptions{
				Size:    iui.SizeSmall,
				OnClick: a.openSettings,
			})
		},
	})
}

// securityScroll wraps content in the shared page scroll view.
func securityScroll(content func()) {
	sv := iui.ScrollView(iui.ScrollOptions{Extent: 28, Color: iui.Base100}, func() {
		ui.Column().Style(s.Of(
			s.Width(s.Fill), s.Padding(4, 0, 28, 0), s.Gap(10),
		)).Children(content)
	})
	sv.Style(s.Of(s.Grow(1), s.MinHeight(0)))
}

// securityListBody renders the loading / failed / empty / content switch
// shared by the account-security lists.
func securityListBody(state func() (loading bool, errMsg string, empty bool, retry func()), emptyIcon iui.Icon, emptyTitle, emptyBody string, content func()) {
	ui.Dynamic(func() {
		loading, errMsg, empty, retry := state()
		switch {
		case loading:
			iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonFeed, Rows: 4})
		case errMsg != "":
			iui.EmptyState(iui.EmptyStateOptions{
				Icon:  iui.GlyphIcon(icons.MaterialWarning),
				Title: locales.FailedLoad(),
				Body:  errMsg,
				Action: func() {
					iui.ButtonPrimary(locales.Retry(), iui.ButtonOptions{
						Size:    iui.SizeSmall,
						OnClick: retry,
					})
				},
			})
		case empty:
			iui.EmptyState(iui.EmptyStateOptions{Icon: emptyIcon, Title: emptyTitle, Body: emptyBody})
		default:
			content()
		}
	})
}

// securityLoadMore renders the shared "load more" button when more pages
// exist.
func securityLoadMore(visible, loading bool, onClick func()) {
	if !visible {
		return
	}
	ui.Box().Style(s.Of(s.Width(s.Fill), s.Align(s.Center), s.PaddingTop(6))).Children(func() {
		iui.Button(locales.LoadMore(), iui.ButtonOptions{
			Size:     iui.SizeSmall,
			Disabled: loading,
			OnClick:  onClick,
		})
	})
}

// securityCard renders one rounded card container shared by the lists.
func securityCard(children func()) {
	ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
		s.Padding(14, 16), s.Gap(10),
	)).Children(children)
}

// securityRowHead renders the leading icon tile, title and subtitle shared by
// the security cards.
func securityRowHead(icon iui.Icon, ink s.Color, title, subtitle string, trailing func()) {
	ui.Row().Style(s.Of(
		s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Start), s.Gap(12),
	)).Children(func() {
		ui.Box().Style(s.Of(
			s.Width(40), s.Height(40), s.NoShrink(true), s.Radius(12),
			s.Background(ink.Alpha(0.14)), s.Align(s.Center), s.Justify(s.Center),
		)).Children(func() {
			icon.Element(20).Style(s.Of(s.Width(20), s.Height(20), s.TextColor(ink)))
		})
		ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(3))).Children(func() {
			ui.Text(title).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(14.5), s.FontWeight(s.Semibold),
				s.TextColor(iui.BaseContent), s.SingleLine(true),
			))
			if subtitle != "" {
				ui.Text(subtitle).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim), s.LineHeight(1.35),
				))
			}
		})
		if trailing != nil {
			ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), s.NoShrink(true),
			)).Children(trailing)
		}
	})
}

// securityBadges renders a wrapping row of status pills inside a card.
func securityBadges(children func()) {
	ui.Row().Style(s.Of(
		s.Direction(s.Horizontal), s.Wrap(true), s.GapX(6), s.GapY(6), s.Width(s.Fill),
	)).Children(children)
}

// securityBadge renders one small status pill.
func securityBadge(label string, ink, bg s.Color) {
	ui.Text(label).Style(s.Of(
		s.Font(iui.FontSans), s.FontSize(11), s.FontWeight(s.Semibold),
		s.TextColor(ink), s.Padding(3, 8), s.Radius(iui.RadiusCapsule),
		s.Background(bg), s.NoShrink(true),
	))
}

// securityActions renders the wrapping row of card actions.
func securityActions(children func()) {
	ui.Row().Style(s.Of(
		s.Direction(s.Horizontal), s.Wrap(true), s.GapX(8), s.GapY(8), s.Width(s.Fill),
	)).Children(children)
}

// securityActionButton renders a compact card action whose accessible name is
// label while the visible caption is text.
func securityActionButton(label, text string, icon iui.Icon, danger bool, onClick func()) ui.Element {
	ink := iui.BaseContent
	if danger {
		ink = iui.Error
	}
	btn := ui.ButtonBase().Label(label).Style(s.Of(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Center), s.Gap(5),
		s.MinHeight(32), s.Padding(5, 10), s.Radius(iui.RadiusCapsule),
		s.Background(iui.Base200.Alpha(0.72)), s.Hover(s.Background(iui.Base300)),
		s.NoShrink(true), navMotion,
	))
	btn.OnClick(onClick)
	btn.Children(func() {
		if icon != (iui.Icon{}) {
			icon.Element(14).Style(s.Of(s.Width(14), s.Height(14), s.NoShrink(true), s.TextColor(ink)))
		}
		ui.Text(text).Style(s.Of(
			s.Font(iui.FontSans), s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(ink),
		))
	})
	return btn
}

// securityFilterChip renders one selectable filter pill whose accessible name
// is its caption.
func securityFilterChip(active bool, label string, onClick func()) ui.Element {
	return securityFilterChipNamed(label, label, active, onClick)
}

// securityFilterChipNamed renders one selectable filter pill with a distinct
// accessible name so it never collides with a field or title sharing its text.
func securityFilterChipNamed(name, text string, active bool, onClick func()) ui.Element {
	ink := iui.Dim
	bg := iui.CardBg
	if active {
		ink = iui.Primary
		bg = iui.Primary.Alpha(0.16)
	}
	btn := ui.ButtonBase().Label(name).Style(s.Of(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Padding(6, 12),
		s.Radius(iui.RadiusCapsule), s.Background(bg),
		s.Hover(s.Background(iui.CardBgHover)), navMotion,
	))
	btn.OnClick(onClick)
	btn.Children(func() {
		ui.Text(text).Style(s.Of(
			s.Font(iui.FontSans), s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(ink),
		))
	})
	return btn
}

// securitySecretDialog shows one-time secret material (recovery code, TOTP
// provisioning URI or API token) with a copy action. The dialog binds to the
// title/body/value signals so callers can reuse it for every secret.
func securitySecretDialog(open *ui.Signal[bool], title, body, value *ui.Signal[string], confirmLabel string) {
	c := ui.Current()
	ui.Dynamic(func() {
		iui.Dialog(open, iui.DialogOptions{
			Title:      title.Get(),
			CloseLabel: locales.Close(),
			MaxWidth:   440,
		}, func() {
			ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(14, 16, 16, 16), s.Gap(12))).Children(func() {
				ui.Text(body.Get()).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(13), s.TextColor(iui.Dim), s.LineHeight(1.45),
				))
				ui.Box().Style(s.Of(
					s.Width(s.Fill), s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
					s.Padding(12, 14),
				)).Children(func() {
					ui.Text(value.Get()).Style(s.Of(
						s.Font(iui.FontMono), s.FontSize(13), s.TextColor(iui.BaseContent),
						s.LineHeight(1.45),
					))
				})
				ui.Row().Style(s.Of(
					s.Direction(s.Horizontal), s.Width(s.Fill), s.Justify(s.End), s.Gap(8),
				)).Children(func() {
					iui.ButtonQuiet(locales.Copy(), iui.ButtonOptions{
						Size: iui.SizeSmall,
						OnClick: func() {
							c.WriteClipboard(value.Peek())
							showSnackbar(c, locales.CopiedToClipboard())
						},
					})
					iui.ButtonPrimary(confirmLabel, iui.ButtonOptions{
						Size:    iui.SizeSmall,
						OnClick: func() { open.Set(false) },
					})
				})
			})
		})
	})
}

// securityCloneMap copies a signal-held map before mutation.
func securityCloneMap[K comparable, V any](in map[K]V) map[K]V {
	out := make(map[K]V, len(in)+1)
	for k, v := range in {
		out[k] = v
	}
	return out
}

// securityDialogButtons renders the Cancel + primary/danger foot row shared by
// the security form dialogs.
func securityDialogButtons(cancelLabel, submitLabel string, busy bool, onCancel, onSubmit func()) {
	ui.Row().Style(s.Of(
		s.Direction(s.Horizontal), s.Width(s.Fill), s.Justify(s.End), s.Gap(8),
	)).Children(func() {
		iui.Button(cancelLabel, iui.ButtonOptions{Size: iui.SizeSmall, OnClick: onCancel})
		iui.ButtonPrimary(submitLabel, iui.ButtonOptions{
			Size:     iui.SizeSmall,
			Disabled: busy,
			OnClick:  onSubmit,
		})
	})
}

// securityFormFoot renders a form dialog's reactive error note followed by its
// Cancel / Submit button row.
func securityFormFoot(errMsg *ui.Signal[string], busy *ui.Signal[bool], cancelLabel, submitLabel string, onCancel, onSubmit func()) {
	ui.Dynamic(func() {
		if msg := errMsg.Get(); msg != "" {
			iui.Note(iui.ToneDanger, msg)
		}
		securityDialogButtons(cancelLabel, submitLabel, busy.Get(), onCancel, onSubmit)
	})
}

// authFactorVisual returns the glyph and accent ink for one factor type.
func authFactorVisual(t int) (iui.Icon, s.Color) {
	switch t {
	case network.AuthFactorTypePassword:
		return iui.GlyphIcon(icons.MaterialPassword), iui.Primary
	case network.AuthFactorTypeEmail:
		return iui.GlyphIcon(icons.MaterialMail), iui.Info
	case network.AuthFactorTypeInApp:
		return iui.GlyphIcon(icons.MaterialNotifications), iui.Secondary
	case network.AuthFactorTypeTOTP:
		return iui.GlyphIcon(icons.MaterialTimer), iui.Primary
	case network.AuthFactorTypePin:
		return iui.GlyphIcon(icons.MaterialPassword), iui.Secondary
	case network.AuthFactorTypeRecovery:
		return iui.GlyphIcon(icons.MaterialKey), iui.Warning
	case network.AuthFactorTypeNFCTag:
		return iui.GlyphIcon(icons.MaterialBadge), iui.Info
	case network.AuthFactorTypePasskey:
		return iui.GlyphIcon(icons.MaterialFingerprint), iui.Success
	case network.AuthFactorTypeQRLogin:
		return iui.GlyphIcon(icons.MaterialQrCode2), iui.Secondary
	}
	return iui.GlyphIcon(icons.MaterialSecurity), iui.Dim
}

// authFactorTitle names one factor type in the account language.
func authFactorTitle(t int) string {
	switch t {
	case network.AuthFactorTypePassword:
		return locales.AuthFactorPassword()
	case network.AuthFactorTypeEmail:
		return locales.AuthFactorEmail()
	case network.AuthFactorTypeInApp:
		return locales.AuthFactorInAppNotify()
	case network.AuthFactorTypeTOTP:
		return locales.AuthFactorTOTP()
	case network.AuthFactorTypePin:
		return locales.AuthFactorPin()
	case network.AuthFactorTypeRecovery:
		return locales.AuthFactorRecoveryCode()
	case network.AuthFactorTypeNFCTag:
		return locales.AuthFactorPhysicalPassport()
	case network.AuthFactorTypePasskey:
		return locales.AuthFactorPasskey()
	case network.AuthFactorTypeQRLogin:
		return locales.AuthFactorQrLogin()
	}
	return locales.Unknown()
}

// authFactorDescription explains what one factor type is.
func authFactorDescription(t int) string {
	switch t {
	case network.AuthFactorTypePassword:
		return locales.AuthFactorPasswordDescription()
	case network.AuthFactorTypeEmail:
		return locales.AuthFactorEmailDescription()
	case network.AuthFactorTypeInApp:
		return locales.AuthFactorInAppNotifyDescription()
	case network.AuthFactorTypeTOTP:
		return locales.AuthFactorTOTPDescription()
	case network.AuthFactorTypePin:
		return locales.AuthFactorPinDescription()
	case network.AuthFactorTypeRecovery:
		return locales.AuthFactorRecoveryCodeDescription()
	case network.AuthFactorTypeNFCTag:
		return locales.AuthFactorPhysicalPassportDescription()
	case network.AuthFactorTypePasskey:
		return locales.AuthFactorPasskeyDescription()
	case network.AuthFactorTypeQRLogin:
		return locales.AuthFactorQrLoginDescription()
	}
	return ""
}

// factorNeedsEnableCode reports whether the server verifies a one-time code
// before enabling the factor (email, in-app, TOTP, PIN, NFC). Password,
// recovery code, passkey and QR login enable directly.
func factorNeedsEnableCode(t int) bool {
	switch t {
	case network.AuthFactorTypeEmail, network.AuthFactorTypeInApp,
		network.AuthFactorTypeTOTP, network.AuthFactorTypePin, network.AuthFactorTypeNFCTag:
		return true
	}
	return false
}

// factorNeedsSecret reports whether creating the factor requires a secret.
func factorNeedsSecret(t int) bool {
	return t == network.AuthFactorTypePassword || t == network.AuthFactorTypePin
}

// authFactorCard renders one factor row with its enable/disable/delete
// actions.
func authFactorCard(f network.AuthFactorRecord, onEnable, onDisable, onDelete func()) {
	icon, ink := authFactorVisual(f.Type)
	title := authFactorTitle(f.Type)
	securityCard(func() {
		securityRowHead(icon, ink, title, authFactorDescription(f.Type), func() {
			if f.IsEnabled() {
				securityBadge(locales.AuthFactorEnabled(), iui.Success, iui.Success.Alpha(0.14))
			} else {
				securityBadge(locales.AuthFactorDisabled(), iui.Dim, iui.Base200.Alpha(0.72))
			}
		})
		securityActions(func() {
			if f.IsEnabled() {
				securityActionButton(
					securityActionLabel(locales.AuthFactorDisable(), title),
					locales.AuthFactorDisable(), iui.GlyphIcon(icons.MaterialLock), false, onDisable,
				)
			} else {
				securityActionButton(
					securityActionLabel(locales.AuthFactorEnable(), title),
					locales.AuthFactorEnable(), iui.FilledGlyphIcon(icons.MaterialCheckCircle), false, onEnable,
				)
			}
			securityActionButton(
				securityActionLabel(locales.AuthFactorDelete(), title),
				locales.AuthFactorDelete(), iui.GlyphIcon(icons.MaterialDelete), true, onDelete,
			)
		})
	})
}

// authFactorsPage renders Solian's auth-factor settings: the factor list with
// enable / disable / delete, factor creation (recovery code, password, email,
// in-app, TOTP, PIN, QR login) and the self-service password change.
func (a *App) authFactorsPage(wide func() bool) {
	c := ui.Current()
	src, hasSource := a.session.source.(SecuritySource)
	canFetch := securityCanFetch(a, hasSource)
	sp := newSudoPrompt()

	factors := ui.NewSignalFunc[[]network.AuthFactorRecord](nil, nil)
	loading := ui.NewSignal(canFetch)
	errMsg := ui.NewSignal("")

	newOpen := ui.NewSignal(false)
	newType := ui.NewSignal(network.AuthFactorTypeRecovery)
	newSecret := ui.NewSignal("")
	newErr := ui.NewSignal("")
	newBusy := ui.NewSignal(false)

	enableOpen := ui.NewSignal(false)
	enableTarget := ui.NewSignalFunc[*network.AuthFactorRecord](nil, nil)
	enableCode := ui.NewSignal("")
	enableErr := ui.NewSignal("")
	enableBusy := ui.NewSignal(false)

	pwOpen := ui.NewSignal(false)
	pwCurrent := ui.NewSignal("")
	pwNext := ui.NewSignal("")
	pwErr := ui.NewSignal("")
	pwBusy := ui.NewSignal(false)

	secretOpen := ui.NewSignal(false)
	secretTitle := ui.NewSignal("")
	secretBody := ui.NewSignal("")
	secretValue := ui.NewSignal("")

	deleteOpen := ui.NewSignal(false)
	deleteTarget := ui.NewSignalFunc[*network.AuthFactorRecord](nil, nil)

	ctx, cancel := context.WithCancel(context.Background())
	ui.OnCleanup(cancel)

	load := func() {
		if !canFetch {
			return
		}
		loading.Set(true)
		errMsg.Set("")
		go func() {
			list, err := src.ListAccountFactors(ctx)
			c.Post(func() {
				loading.Set(false)
				if err != nil {
					errMsg.Set(err.Error())
					return
				}
				factors.Set(list)
			})
		}()
	}

	showSecret := func(title, body, value string) {
		if strings.TrimSpace(value) == "" {
			showSnackbar(c, locales.SettingsSaved())
			return
		}
		secretTitle.Set(title)
		secretBody.Set(body)
		secretValue.Set(value)
		secretOpen.Set(true)
	}

	openNew := func() {
		newType.Set(network.AuthFactorTypeRecovery)
		newSecret.Set("")
		newErr.Set("")
		newBusy.Set(false)
		newOpen.Set(true)
	}

	var runEnable func(f network.AuthFactorRecord, code string, fromDialog bool)
	runEnable = func(f network.AuthFactorRecord, code string, fromDialog bool) {
		var updated network.AuthFactorRecord
		a.runWithSudo(c, sp,
			func(ctx context.Context) error {
				out, err := src.EnableAccountFactor(ctx, f.ID, code)
				updated = out
				return err
			},
			func() {
				enableBusy.Set(false)
				enableOpen.Set(false)
				load()
				if f.Type == network.AuthFactorTypeRecovery {
					showSecret(locales.RecoveryCodeCreated(), locales.RecoveryCodeSaveWarning(), updated.SecretText())
					return
				}
				showSnackbar(c, locales.SettingsSaved())
			},
			func(err error) {
				enableBusy.Set(false)
				if fromDialog {
					enableErr.Set(err.Error())
					return
				}
				showSnackbar(c, err.Error())
			},
		)
	}

	startEnable := func(f network.AuthFactorRecord) {
		if factorNeedsEnableCode(f.Type) {
			enableTarget.Set(&f)
			enableCode.Set("")
			enableErr.Set("")
			enableBusy.Set(false)
			enableOpen.Set(true)
			return
		}
		runEnable(f, "", false)
	}

	submitEnable := func() {
		f := enableTarget.Peek()
		if f == nil {
			enableOpen.Set(false)
			return
		}
		if enableBusy.Peek() {
			return
		}
		enableBusy.Set(true)
		enableErr.Set("")
		runEnable(*f, strings.TrimSpace(enableCode.Peek()), true)
	}

	doDisable := func(f network.AuthFactorRecord) {
		a.runWithSudo(c, sp,
			func(ctx context.Context) error {
				_, err := src.DisableAccountFactor(ctx, f.ID)
				return err
			},
			func() {
				load()
				showSnackbar(c, locales.SettingsSaved())
			},
			func(err error) { showSnackbar(c, err.Error()) },
		)
	}

	doDelete := func(f network.AuthFactorRecord) {
		a.runWithSudo(c, sp,
			func(ctx context.Context) error {
				return src.DeleteAccountFactor(ctx, f.ID)
			},
			func() { load() },
			func(err error) { showSnackbar(c, err.Error()) },
		)
	}

	submitNew := func() {
		if newBusy.Peek() {
			return
		}
		typ := newType.Peek()
		secret := strings.TrimSpace(newSecret.Peek())
		if factorNeedsSecret(typ) && secret == "" {
			newErr.Set(locales.AuthFactorSecretHint())
			return
		}
		var secretPtr *string
		if secret != "" {
			secretPtr = &secret
		}
		newBusy.Set(true)
		newErr.Set("")
		var created network.AuthFactorRecord
		a.runWithSudo(c, sp,
			func(ctx context.Context) error {
				out, err := src.CreateAccountFactor(ctx, typ, secretPtr)
				created = out
				return err
			},
			func() {
				newBusy.Set(false)
				newOpen.Set(false)
				load()
				switch typ {
				case network.AuthFactorTypeRecovery:
					showSecret(locales.RecoveryCodeCreated(), locales.RecoveryCodeSaveWarning(), created.SecretText())
				case network.AuthFactorTypeTOTP:
					value := created.ProvisioningURI()
					if value == "" {
						value = created.SecretText()
					}
					if value != "" {
						showSecret(locales.AuthFactorAdditional(), locales.AuthFactorQrCodeScan(), value)
					} else {
						showSnackbar(c, locales.AuthFactorVerificationNeeded())
					}
				default:
					if created.IsEnabled() {
						showSnackbar(c, locales.SettingsSaved())
					} else {
						showSnackbar(c, locales.AuthFactorVerificationNeeded())
					}
				}
			},
			func(err error) {
				newBusy.Set(false)
				newErr.Set(err.Error())
			},
		)
	}

	submitPassword := func() {
		if pwBusy.Peek() {
			return
		}
		currentPassword := pwCurrent.Peek()
		nextPassword := pwNext.Peek()
		switch {
		case strings.TrimSpace(currentPassword) == "":
			pwErr.Set(locales.AccountPasswordCurrent())
			return
		case len(nextPassword) < 4:
			pwErr.Set(locales.CreateAccountPasswordTooShort())
			return
		case len(nextPassword) > 128:
			pwErr.Set(locales.CreateAccountPasswordTooLong())
			return
		}
		pwBusy.Set(true)
		pwErr.Set("")
		a.runWithSudo(c, sp,
			func(ctx context.Context) error {
				return src.ChangeAccountPassword(ctx, currentPassword, nextPassword)
			},
			func() {
				pwBusy.Set(false)
				pwOpen.Set(false)
				pwCurrent.Set("")
				pwNext.Set("")
				showSnackbar(c, locales.SettingsSaved())
			},
			func(err error) {
				pwBusy.Set(false)
				pwErr.Set(err.Error())
			},
		)
	}

	if canFetch {
		load()
	}

	a.securityShell(locales.AccountAuthFactor(), iui.GlyphIcon(icons.MaterialSecurity), func() {
		headerIcon(locales.Refresh(), iui.GlyphIcon(icons.MaterialRefresh), load)
		if canFetch {
			headerIcon(locales.Create(), iui.GlyphIcon(icons.MaterialAdd), openNew)
		}
	}, func() {
		if !canFetch {
			a.securitySignIn(iui.GlyphIcon(icons.MaterialSecurity), locales.AccountAuthFactorDescription())
			return
		}
		securityScroll(func() {
			securityListBody(func() (bool, string, bool, func()) {
				return loading.Get(), errMsg.Get(), len(factors.Get()) == 0, load
			}, iui.GlyphIcon(icons.MaterialSecurity), locales.AuthFactorsEmpty(), locales.AccountAuthFactorDescription(), func() {
				for _, f := range factors.Get() {
					factor := f
					authFactorCard(factor,
						func() { startEnable(factor) },
						func() { doDisable(factor) },
						func() {
							deleteTarget.Set(&factor)
							deleteOpen.Set(true)
						},
					)
				}
			})
			ui.Dynamic(func() {
				if len(factors.Get()) == 0 {
					return
				}
				iui.SegmentedList([]iui.SegmentedListItem{{
					Icon:     iui.GlyphIcon(icons.MaterialPassword),
					Title:    locales.AccountPasswordChange(),
					Subtitle: locales.AccountPasswordChangeDescription(),
					OnClick: func() {
						pwCurrent.Set("")
						pwNext.Set("")
						pwErr.Set("")
						pwBusy.Set(false)
						pwOpen.Set(true)
					},
				}})
			})
		})
	})

	// Create factor dialog.
	iui.Dialog(newOpen, iui.DialogOptions{
		Title:      locales.AuthFactorNew(),
		CloseLabel: locales.Close(),
		MaxWidth:   480,
	}, func() {
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(14, 16, 16, 16), s.Gap(12))).Children(func() {
			ui.Dynamic(func() {
				hasRecovery := false
				exists := false
				selected := newType.Get()
				for _, f := range factors.Get() {
					if f.Type == network.AuthFactorTypeRecovery {
						hasRecovery = true
					}
					if f.Type == selected {
						exists = true
					}
				}
				if !hasRecovery && selected != network.AuthFactorTypeRecovery {
					iui.Note(iui.ToneWarning, locales.AuthFactorRecoveryCodeRequired())
				}
				if exists {
					iui.Note(iui.ToneWarning, locales.AuthFactorExisted())
				}
				ui.Row().Style(s.Of(
					s.Direction(s.Horizontal), s.Wrap(true), s.GapX(6), s.GapY(6), s.Width(s.Fill),
				)).Children(func() {
					for _, option := range []int{
						network.AuthFactorTypeRecovery, network.AuthFactorTypePassword,
						network.AuthFactorTypeEmail, network.AuthFactorTypeInApp,
						network.AuthFactorTypeTOTP, network.AuthFactorTypePin,
						network.AuthFactorTypeQRLogin,
					} {
						opt := option
						securityFilterChip(selected == opt, authFactorTitle(opt), func() {
							newType.Set(opt)
							newErr.Set("")
						})
					}
				})
				ui.Text(authFactorDescription(selected)).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim), s.LineHeight(1.4),
				))
				switch {
				case selected == network.AuthFactorTypePassword:
					field := iui.TextField(newSecret, iui.FieldOptions{
						Label:       locales.AuthFactorSecret(),
						Placeholder: locales.AuthFactorSecretHint(),
						Size:        iui.FieldMedium,
						Password:    true,
					})
					field.Style(s.Of(s.Width(s.Fill)))
				case selected == network.AuthFactorTypePin:
					field := iui.TextField(newSecret, iui.FieldOptions{
						Label: locales.AuthFactorPin(),
						Size:  iui.FieldMedium,
					})
					field.Style(s.Of(s.Width(s.Fill)))
				}
			})
			securityFormFoot(newErr, newBusy, locales.Cancel(), locales.Create(),
				func() { newOpen.Set(false) },
				submitNew,
			)
		})
	})

	// Enable verification code dialog.
	ui.Dynamic(func() {
		title := locales.AuthFactorEnable()
		if f := enableTarget.Get(); f != nil {
			title = securityActionLabel(locales.AuthFactorEnable(), authFactorTitle(f.Type))
		}
		iui.Dialog(enableOpen, iui.DialogOptions{
			Title:      title,
			CloseLabel: locales.Close(),
			MaxWidth:   420,
		}, func() {
			ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(14, 16, 16, 16), s.Gap(12))).Children(func() {
				ui.Text(locales.AuthFactorEnableHint()).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(13), s.TextColor(iui.Dim), s.LineHeight(1.45),
				))
				label := locales.AuthCodeLabel()
				if f := enableTarget.Get(); f != nil && f.Type == network.AuthFactorTypePin {
					label = locales.AuthFactorPin()
				}
				field := iui.TextField(enableCode, iui.FieldOptions{
					Label: label,
					Size:  iui.FieldMedium,
				})
				field.Style(s.Of(s.Width(s.Fill)))
				securityFormFoot(enableErr, enableBusy, locales.Cancel(), locales.Confirm(),
					func() { enableOpen.Set(false) },
					submitEnable,
				)
			})
		})
	})

	// Password change dialog.
	iui.Dialog(pwOpen, iui.DialogOptions{
		Title:      locales.AccountPasswordChange(),
		CloseLabel: locales.Close(),
		MaxWidth:   440,
	}, func() {
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(14, 16, 16, 16), s.Gap(12))).Children(func() {
			currentField := iui.TextField(pwCurrent, iui.FieldOptions{
				Label:    locales.AccountPasswordCurrent(),
				Size:     iui.FieldMedium,
				Password: true,
			})
			currentField.Style(s.Of(s.Width(s.Fill)))
			nextField := iui.TextField(pwNext, iui.FieldOptions{
				Label:    locales.AccountPasswordNew(),
				Size:     iui.FieldMedium,
				Password: true,
			})
			nextField.Style(s.Of(s.Width(s.Fill)))
			securityFormFoot(pwErr, pwBusy, locales.Cancel(), locales.Save(),
				func() { pwOpen.Set(false) },
				submitPassword,
			)
		})
	})

	// Delete confirmation.
	ui.Dynamic(func() {
		iui.ConfirmAction(deleteOpen, iui.ConfirmOptions{
			Title:       locales.AuthFactorDelete(),
			Body:        locales.AuthFactorDeleteHint(),
			Action:      locales.Delete(),
			CancelLabel: locales.Cancel(),
			Tone:        iui.ToneDanger,
			OnConfirm: func() {
				deleteOpen.Set(false)
				if f := deleteTarget.Peek(); f != nil {
					doDelete(*f)
				}
			},
			OnCancel: func() { deleteOpen.Set(false) },
		})
	})

	a.sudoPromptDialog(sp)
	securitySecretDialog(secretOpen, secretTitle, secretBody, secretValue, locales.IHaveSavedIt())
}

// sessionTitle picks the most specific name a session offers.
func sessionTitle(s network.AuthSession) string {
	if s.Label != nil && strings.TrimSpace(*s.Label) != "" {
		return strings.TrimSpace(*s.Label)
	}
	if s.UserAgent != nil && strings.TrimSpace(*s.UserAgent) != "" {
		return strings.TrimSpace(*s.UserAgent)
	}
	return locales.Unknown()
}

// authSessionVisual returns the glyph and accent ink for one session type.
func authSessionVisual(t int) (iui.Icon, s.Color) {
	switch t {
	case network.SessionTypeOAuth:
		return iui.GlyphIcon(icons.MaterialExtension), iui.Info
	case network.SessionTypeOidc:
		return iui.GlyphIcon(icons.MaterialAccountCircle), iui.Secondary
	case network.SessionTypeAPIKey:
		return iui.GlyphIcon(icons.MaterialKey), iui.Warning
	}
	return iui.GlyphIcon(icons.MaterialLogin), iui.Primary
}

// authSessionTypeLabel names one session type.
func authSessionTypeLabel(t int) string {
	switch t {
	case network.SessionTypeOAuth:
		return locales.SessionTypeOAuth()
	case network.SessionTypeOidc:
		return locales.SessionTypeOidc()
	case network.SessionTypeAPIKey:
		return locales.SessionTypeApiKey()
	}
	return locales.SessionTypeLogin()
}

// authSessionMeta builds the one-line meta summary of a session.
func authSessionMeta(c *ui.Context, s network.AuthSession) string {
	parts := make([]string, 0, 5)
	if s.IsCurrent {
		parts = append(parts, locales.AuthCurrentSession())
	}
	parts = append(parts, authSessionTypeLabel(s.Type))
	if s.Location != nil && strings.TrimSpace(s.Location.City) != "" {
		parts = append(parts, strings.TrimSpace(s.Location.City))
	}
	if s.LastGrantedAt != nil {
		parts = append(parts, relativeTime(c.Locale(), c.Now(), *s.LastGrantedAt))
	}
	if s.IPAddress != nil && strings.TrimSpace(*s.IPAddress) != "" {
		parts = append(parts, strings.TrimSpace(*s.IPAddress))
	}
	return strings.Join(parts, " · ")
}

// authSessionCard renders one session with its nested child sessions and
// revoke action.
func authSessionCard(
	c *ui.Context,
	sess network.AuthSession,
	childState func() (open, loading bool, errMsg string, items []network.AuthSession),
	onToggleChildren, onRevoke func(),
) {
	icon, ink := authSessionVisual(sess.Type)
	title := sessionTitle(sess)
	securityCard(func() {
		securityRowHead(icon, ink, title, authSessionMeta(c, sess), func() {
			if sess.Trusted {
				securityBadge(locales.AuthTrusted(), iui.Success, iui.Success.Alpha(0.14))
			}
			if sess.IsOnline {
				securityBadge(locales.StatusOnline(), iui.Primary, iui.Primary.Alpha(0.14))
			}
		})
		securityActions(func() {
			if sess.ChildrenCount != nil && *sess.ChildrenCount > 0 {
				securityActionButton(
					securityActionLabel(locales.AuthSessionChildren(), title),
					"+"+strconv.Itoa(*sess.ChildrenCount), iui.GlyphIcon(icons.MaterialChevronRight), false, onToggleChildren,
				)
			}
			if !sess.IsCurrent {
				securityActionButton(
					securityActionLabel(locales.AuthSessionLogout(), title),
					locales.AuthSessionLogout(), iui.GlyphIcon(icons.MaterialLogout), true, onRevoke,
				)
			}
		})
		ui.Dynamic(func() {
			open, loading, errMsg, items := childState()
			if !open {
				return
			}
			ui.Column().Style(s.Of(
				s.Width(s.Fill), s.Gap(8), s.Padding(10, 12),
				s.Radius(iui.RadiusCard), s.Background(iui.Base100.Alpha(0.62)),
			)).Children(func() {
				switch {
				case loading:
					iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonRows, Rows: 2})
				case errMsg != "":
					ui.Text(errMsg).Style(s.Of(s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Error)))
				case len(items) == 0:
					ui.Text(locales.AuthSessionsEmpty()).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim),
					))
				default:
					for _, child := range items {
						childIcon, childInk := authSessionVisual(child.Type)
						ui.Row().Style(s.Of(
							s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(8),
						)).Children(func() {
							childIcon.Element(15).Style(s.Of(
								s.Width(15), s.Height(15), s.NoShrink(true), s.TextColor(childInk),
							))
							ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0))).Children(func() {
								ui.Text(sessionTitle(child)).Style(s.Of(
									s.Font(iui.FontSans), s.FontSize(12.5), s.FontWeight(s.Semibold),
									s.TextColor(iui.BaseContent), s.SingleLine(true),
								))
								ui.Text(authSessionMeta(c, child)).Style(s.Of(
									s.Font(iui.FontSans), s.FontSize(11), s.TextColor(iui.Dim), s.SingleLine(true),
								))
							})
						})
					}
				}
			})
		})
	})
}

// authSessionsPage renders the account's active sessions with type filters,
// expandable child sessions and per-session revocation.
func (a *App) authSessionsPage(wide func() bool) {
	c := ui.Current()
	src, hasSource := a.session.source.(SessionSource)
	canFetch := securityCanFetch(a, hasSource)
	sp := newSudoPrompt()

	filter := ui.NewSignal(-1)
	items := ui.NewSignalFunc[[]network.AuthSession](nil, nil)
	loading := ui.NewSignal(canFetch)
	loadingMore := ui.NewSignal(false)
	hasMore := ui.NewSignal(false)
	errMsg := ui.NewSignal("")
	offset := ui.NewSignal(0)
	expanded := ui.NewSignalFunc[map[string]bool](nil, nil)
	childItems := ui.NewSignalFunc[map[string][]network.AuthSession](nil, nil)
	childLoading := ui.NewSignalFunc[map[string]bool](nil, nil)
	childErr := ui.NewSignalFunc[map[string]string](nil, nil)

	revokeOpen := ui.NewSignal(false)
	revokeTarget := ui.NewSignalFunc[*network.AuthSession](nil, nil)

	ctx, cancel := context.WithCancel(context.Background())
	ui.OnCleanup(cancel)

	gen := 0
	load := func(off int, appendMode bool) {
		if !canFetch {
			return
		}
		if appendMode {
			if loadingMore.Peek() || !hasMore.Peek() {
				return
			}
			loadingMore.Set(true)
		} else {
			loading.Set(true)
			errMsg.Set("")
		}
		f := filter.Peek()
		var typ *int
		if f >= 0 {
			t := f
			typ = &t
		}
		gen++
		cur := gen
		go func() {
			list, total, err := src.ListAuthSessions(ctx, off, 20, typ)
			c.Post(func() {
				if cur != gen {
					return
				}
				loading.Set(false)
				loadingMore.Set(false)
				if err != nil {
					if !appendMode {
						errMsg.Set(err.Error())
					}
					return
				}
				if appendMode {
					items.Set(append(append([]network.AuthSession(nil), items.Peek()...), list...))
				} else {
					items.Set(list)
					expanded.Set(map[string]bool{})
					childItems.Set(map[string][]network.AuthSession{})
					childErr.Set(map[string]string{})
				}
				offset.Set(off + len(list))
				more := len(list) == 20
				if total > 0 {
					more = off+len(list) < total
				}
				hasMore.Set(more)
			})
		}()
	}
	if canFetch {
		load(0, false)
	}
	ui.Watch(filter.Get, func(v, prev int) {
		if v != prev {
			load(0, false)
		}
	})

	toggleChildren := func(s network.AuthSession) {
		open := securityCloneMap(expanded.Peek())
		if open[s.ID] {
			delete(open, s.ID)
			expanded.Set(open)
			return
		}
		open[s.ID] = true
		expanded.Set(open)
		if _, ok := childItems.Peek()[s.ID]; ok {
			return
		}
		loadingMap := securityCloneMap(childLoading.Peek())
		loadingMap[s.ID] = true
		childLoading.Set(loadingMap)
		go func() {
			list, _, err := src.ListAuthSessionChildren(ctx, s.ID, 0, 20)
			c.Post(func() {
				lm := securityCloneMap(childLoading.Peek())
				delete(lm, s.ID)
				childLoading.Set(lm)
				if err != nil {
					em := securityCloneMap(childErr.Peek())
					em[s.ID] = err.Error()
					childErr.Set(em)
					return
				}
				cm := securityCloneMap(childItems.Peek())
				cm[s.ID] = list
				childItems.Set(cm)
			})
		}()
	}

	doRevoke := func(s network.AuthSession) {
		a.runWithSudo(c, sp,
			func(ctx context.Context) error { return src.RevokeAuthSession(ctx, s.ID) },
			func() { load(0, false) },
			func(err error) { showSnackbar(c, err.Error()) },
		)
	}

	a.securityShell(locales.AuthSessions(), iui.GlyphIcon(icons.MaterialKey), func() {
		headerIcon(locales.Refresh(), iui.GlyphIcon(icons.MaterialRefresh), func() { load(0, false) })
	}, func() {
		if !canFetch {
			a.securitySignIn(iui.GlyphIcon(icons.MaterialKey), locales.AuthSessionsDescription())
			return
		}
		ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Wrap(true), s.GapX(6), s.GapY(6),
			s.Padding(4, 0, 6, 4), s.NoShrink(true),
		)).Children(func() {
			ui.Dynamic(func() {
				cur := filter.Get()
				securityFilterChip(cur == -1, locales.All(), func() { filter.Set(-1) })
				securityFilterChip(cur == network.SessionTypeLogin, locales.SessionTypeLogin(), func() { filter.Set(network.SessionTypeLogin) })
				securityFilterChip(cur == network.SessionTypeOAuth, locales.SessionTypeOAuth(), func() { filter.Set(network.SessionTypeOAuth) })
				securityFilterChip(cur == network.SessionTypeOidc, locales.SessionTypeOidc(), func() { filter.Set(network.SessionTypeOidc) })
				securityFilterChip(cur == network.SessionTypeAPIKey, locales.SessionTypeApiKey(), func() { filter.Set(network.SessionTypeAPIKey) })
			})
		})
		securityScroll(func() {
			ui.Dynamic(func() {
				if count := len(items.Get()); count > 0 && !loading.Get() && errMsg.Get() == "" {
					ui.Text(locales.AuthSessionsCount(count)).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(iui.Dim),
					))
				}
			})
			securityListBody(func() (bool, string, bool, func()) {
				return loading.Get(), errMsg.Get(), len(items.Get()) == 0, func() { load(0, false) }
			}, iui.GlyphIcon(icons.MaterialKey), locales.AuthSessionsEmpty(), locales.AuthSessionsDescription(), func() {
				for _, s := range items.Get() {
					sess := s
					authSessionCard(c, sess,
						func() (bool, bool, string, []network.AuthSession) {
							return expanded.Get()[sess.ID], childLoading.Get()[sess.ID],
								childErr.Get()[sess.ID], childItems.Get()[sess.ID]
						},
						func() { toggleChildren(sess) },
						func() {
							revokeTarget.Set(&sess)
							revokeOpen.Set(true)
						},
					)
				}
				securityLoadMore(hasMore.Get(), loadingMore.Get(), func() { load(offset.Peek(), true) })
			})
		})
	})

	ui.Dynamic(func() {
		subject := locales.AuthSessions()
		if s := revokeTarget.Get(); s != nil {
			subject = sessionTitle(*s)
		}
		iui.ConfirmAction(revokeOpen, iui.ConfirmOptions{
			Title:       securityActionLabel(locales.AuthSessionLogout(), subject),
			Body:        locales.AuthSessionLogoutHint(),
			Action:      locales.AuthSessionLogout(),
			CancelLabel: locales.Cancel(),
			Tone:        iui.ToneDanger,
			OnConfirm: func() {
				revokeOpen.Set(false)
				if s := revokeTarget.Peek(); s != nil {
					doRevoke(*s)
				}
			},
			OnCancel: func() { revokeOpen.Set(false) },
		})
	})

	a.sudoPromptDialog(sp)
}

// devicePlatformLabel names a Stargate platform code (matching Solian's
// hardcoded platform labels).
func devicePlatformLabel(platform int) string {
	switch platform {
	case 1:
		return "Web"
	case 2:
		return "iOS"
	case 3:
		return "Android"
	case 4:
		return "macOS"
	case 5:
		return "Windows"
	case 6:
		return "Linux"
	}
	return locales.Unknown()
}

// devicePlatformIcon picks the glyph and accent ink for a platform code.
func devicePlatformIcon(platform int) (iui.Icon, s.Color) {
	switch platform {
	case 1:
		return iui.GlyphIcon(icons.MaterialTravelExplore), iui.Primary
	case 2, 3:
		return iui.GlyphIcon(icons.MaterialDns), iui.Secondary
	case 4, 5, 6:
		return iui.GlyphIcon(icons.MaterialDns), iui.Info
	}
	return iui.GlyphIcon(icons.MaterialDns), iui.Dim
}

// authDeviceMeta builds the one-line summary of a device.
func authDeviceMeta(d network.AuthDevice) string {
	parts := make([]string, 0, 4)
	if d.IsCurrent() {
		parts = append(parts, locales.AuthDeviceCurrent())
	}
	parts = append(parts, devicePlatformLabel(d.Platform))
	if d.Trusted {
		parts = append(parts, locales.AuthTrusted())
	}
	if d.IsOnline {
		parts = append(parts, locales.StatusOnline())
	}
	return strings.Join(parts, " · ")
}

// authDeviceCard renders one device with collapsible bound sessions, rename
// and revoke actions.
func authDeviceCard(
	c *ui.Context,
	d network.AuthDevice,
	sessionsOpen bool,
	onToggleSessions, onRename, onRevoke func(),
) {
	icon, ink := devicePlatformIcon(d.Platform)
	name := d.DisplayName()
	securityCard(func() {
		securityRowHead(icon, ink, name, authDeviceMeta(d), func() {
			if d.Trusted {
				securityBadge(locales.AuthTrusted(), iui.Success, iui.Success.Alpha(0.14))
			}
			if d.IsOnline {
				securityBadge(locales.StatusOnline(), iui.Primary, iui.Primary.Alpha(0.14))
			}
		})
		securityActions(func() {
			if len(d.Sessions) > 0 {
				text := "+" + strconv.Itoa(len(d.Sessions))
				if sessionsOpen {
					text = "-" + strconv.Itoa(len(d.Sessions))
				}
				securityActionButton(
					securityActionLabel(locales.AuthSessions(), name),
					text, iui.GlyphIcon(icons.MaterialChevronRight), false, onToggleSessions,
				)
			}
			securityActionButton(
				securityActionLabel(locales.AuthDeviceEditLabel(), name),
				locales.AuthDeviceEditLabel(), iui.GlyphIcon(icons.MaterialEdit), false, onRename,
			)
			securityActionButton(
				securityActionLabel(locales.AuthDeviceLogout(), name),
				locales.AuthDeviceLogout(), iui.GlyphIcon(icons.MaterialLogout), true, onRevoke,
			)
		})
		if sessionsOpen && len(d.Sessions) > 0 {
			ui.Column().Style(s.Of(
				s.Width(s.Fill), s.Gap(8), s.Padding(10, 12),
				s.Radius(iui.RadiusCard), s.Background(iui.Base100.Alpha(0.62)),
			)).Children(func() {
				for _, sess := range d.Sessions {
					sub := sess
					sIcon, sInk := authSessionVisual(sub.Type)
					ui.Row().Style(s.Of(
						s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(8),
					)).Children(func() {
						sIcon.Element(15).Style(s.Of(
							s.Width(15), s.Height(15), s.NoShrink(true), s.TextColor(sInk),
						))
						ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0))).Children(func() {
							ui.Text(sessionTitle(sub)).Style(s.Of(
								s.Font(iui.FontSans), s.FontSize(12.5), s.FontWeight(s.Semibold),
								s.TextColor(iui.BaseContent), s.SingleLine(true),
							))
							ui.Text(authSessionMeta(c, sub)).Style(s.Of(
								s.Font(iui.FontSans), s.FontSize(11), s.TextColor(iui.Dim), s.SingleLine(true),
							))
						})
					})
				}
			})
		}
	})
}

// authDevicesPage renders the account's authenticated devices with label
// rename and per-device revocation.
func (a *App) authDevicesPage(wide func() bool) {
	c := ui.Current()
	src, hasSource := a.session.source.(DeviceSource)
	canFetch := securityCanFetch(a, hasSource)
	sp := newSudoPrompt()

	items := ui.NewSignalFunc[[]network.AuthDevice](nil, nil)
	loading := ui.NewSignal(canFetch)
	loadingMore := ui.NewSignal(false)
	hasMore := ui.NewSignal(false)
	errMsg := ui.NewSignal("")
	offset := ui.NewSignal(0)
	expanded := ui.NewSignalFunc[map[string]bool](nil, nil)

	renameOpen := ui.NewSignal(false)
	renameTarget := ui.NewSignalFunc[*network.AuthDevice](nil, nil)
	renameDraft := ui.NewSignal("")
	renameErr := ui.NewSignal("")
	renameBusy := ui.NewSignal(false)

	revokeOpen := ui.NewSignal(false)
	revokeTarget := ui.NewSignalFunc[*network.AuthDevice](nil, nil)

	ctx, cancel := context.WithCancel(context.Background())
	ui.OnCleanup(cancel)

	gen := 0
	load := func(off int, appendMode bool) {
		if !canFetch {
			return
		}
		if appendMode {
			if loadingMore.Peek() || !hasMore.Peek() {
				return
			}
			loadingMore.Set(true)
		} else {
			loading.Set(true)
			errMsg.Set("")
		}
		gen++
		cur := gen
		go func() {
			list, total, err := src.ListAuthDevices(ctx, off, 20)
			c.Post(func() {
				if cur != gen {
					return
				}
				loading.Set(false)
				loadingMore.Set(false)
				if err != nil {
					if !appendMode {
						errMsg.Set(err.Error())
					}
					return
				}
				if appendMode {
					items.Set(append(append([]network.AuthDevice(nil), items.Peek()...), list...))
				} else {
					items.Set(list)
					expanded.Set(map[string]bool{})
				}
				offset.Set(off + len(list))
				more := len(list) == 20
				if total > 0 {
					more = off+len(list) < total
				}
				hasMore.Set(more)
			})
		}()
	}
	if canFetch {
		load(0, false)
	}

	toggleSessions := func(d network.AuthDevice) {
		next := securityCloneMap(expanded.Peek())
		next[d.ID] = !next[d.ID]
		expanded.Set(next)
	}

	openRename := func(d network.AuthDevice) {
		renameTarget.Set(&d)
		draft := ""
		if d.DeviceLabel != nil {
			draft = strings.TrimSpace(*d.DeviceLabel)
		}
		renameDraft.Set(draft)
		renameErr.Set("")
		renameBusy.Set(false)
		renameOpen.Set(true)
	}

	submitRename := func() {
		d := renameTarget.Peek()
		if d == nil {
			renameOpen.Set(false)
			return
		}
		if renameBusy.Peek() {
			return
		}
		label := strings.TrimSpace(renameDraft.Peek())
		if label == "" {
			renameErr.Set(locales.AuthDeviceLabelHint())
			return
		}
		renameBusy.Set(true)
		renameErr.Set("")
		a.runWithSudo(c, sp,
			func(ctx context.Context) error {
				return src.UpdateAuthDeviceLabel(ctx, d.DeviceID, label)
			},
			func() {
				renameBusy.Set(false)
				renameOpen.Set(false)
				load(0, false)
			},
			func(err error) {
				renameBusy.Set(false)
				renameErr.Set(err.Error())
			},
		)
	}

	doRevoke := func(d network.AuthDevice) {
		a.runWithSudo(c, sp,
			func(ctx context.Context) error {
				return src.RevokeAuthDevice(ctx, d.DeviceID)
			},
			func() { load(0, false) },
			func(err error) { showSnackbar(c, err.Error()) },
		)
	}

	a.securityShell(locales.AuthDevicesTab(), iui.GlyphIcon(icons.MaterialDns), func() {
		headerIcon(locales.Refresh(), iui.GlyphIcon(icons.MaterialRefresh), func() { load(0, false) })
	}, func() {
		if !canFetch {
			a.securitySignIn(iui.GlyphIcon(icons.MaterialDns), locales.AuthSessionsDescription())
			return
		}
		securityScroll(func() {
			securityListBody(func() (bool, string, bool, func()) {
				return loading.Get(), errMsg.Get(), len(items.Get()) == 0, func() { load(0, false) }
			}, iui.GlyphIcon(icons.MaterialDns), locales.DataEmpty(), locales.AuthSessionsDescription(), func() {
				for _, d := range items.Get() {
					device := d
					authDeviceCard(c, device, expanded.Get()[device.ID],
						func() { toggleSessions(device) },
						func() { openRename(device) },
						func() {
							revokeTarget.Set(&device)
							revokeOpen.Set(true)
						},
					)
				}
				securityLoadMore(hasMore.Get(), loadingMore.Get(), func() { load(offset.Peek(), true) })
			})
		})
	})

	// Rename dialog.
	ui.Dynamic(func() {
		subject := locales.AuthDevicesTab()
		if d := renameTarget.Get(); d != nil {
			subject = d.DisplayName()
		}
		iui.Dialog(renameOpen, iui.DialogOptions{
			Title:      securityActionLabel(locales.AuthDeviceLabelTitle(), subject),
			CloseLabel: locales.Close(),
			MaxWidth:   420,
		}, func() {
			ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(14, 16, 16, 16), s.Gap(12))).Children(func() {
				field := iui.TextField(renameDraft, iui.FieldOptions{
					Label:       locales.Name(),
					Placeholder: locales.AuthDeviceLabelHint(),
					Size:        iui.FieldMedium,
				})
				field.Style(s.Of(s.Width(s.Fill)))
				securityFormFoot(renameErr, renameBusy, locales.Cancel(), locales.Save(),
					func() { renameOpen.Set(false) },
					submitRename,
				)
			})
		})
	})

	// Revoke device confirmation.
	ui.Dynamic(func() {
		subject := locales.AuthDevicesTab()
		if d := revokeTarget.Get(); d != nil {
			subject = d.DisplayName()
		}
		iui.ConfirmAction(revokeOpen, iui.ConfirmOptions{
			Title:       securityActionLabel(locales.AuthDeviceLogout(), subject),
			Body:        locales.AuthDeviceLogoutHint(),
			Action:      locales.AuthDeviceLogout(),
			CancelLabel: locales.Cancel(),
			Tone:        iui.ToneDanger,
			OnConfirm: func() {
				revokeOpen.Set(false)
				if d := revokeTarget.Peek(); d != nil {
					doRevoke(*d)
				}
			},
			OnCancel: func() { revokeOpen.Set(false) },
		})
	})

	a.sudoPromptDialog(sp)
}

// contactTypeIcon picks the glyph and ink for one contact method type.
func contactTypeIcon(t int) (iui.Icon, s.Color) {
	switch t {
	case network.ContactTypeEmail:
		return iui.GlyphIcon(icons.MaterialMail), iui.Primary
	case network.ContactTypePhone:
		return iui.GlyphIcon(icons.MaterialContactMail), iui.Info
	}
	return iui.GlyphIcon(icons.MaterialLocationOn), iui.Secondary
}

// contactTypeLabel names one contact method type.
func contactTypeLabel(t int) string {
	switch t {
	case network.ContactTypeEmail:
		return locales.ContactMethodTypeEmail()
	case network.ContactTypePhone:
		return locales.ContactMethodTypePhone()
	}
	return locales.ContactMethodTypeAddress()
}

// contactTypeHint gives the input hint for one contact method type.
func contactTypeHint(t int) string {
	switch t {
	case network.ContactTypeEmail:
		return locales.ContactMethodEmailHint()
	case network.ContactTypePhone:
		return locales.ContactMethodPhoneHint()
	}
	return locales.ContactMethodAddressHint()
}

// contactTypeDescription explains one contact method type.
func contactTypeDescription(t int) string {
	switch t {
	case network.ContactTypeEmail:
		return locales.ContactMethodEmailDescription()
	case network.ContactTypePhone:
		return locales.ContactMethodPhoneDescription()
	}
	return locales.ContactMethodAddressDescription()
}

// contactCard renders one contact method with its badges and actions.
func contactCard(cm network.ContactMethod, onVerify, onPrimary, onVisibility, onDelete func()) {
	icon, ink := contactTypeIcon(cm.Type)
	securityCard(func() {
		securityRowHead(icon, ink, cm.Content, contactTypeLabel(cm.Type), nil)
		securityBadges(func() {
			if cm.VerifiedAt != nil {
				securityBadge(locales.ContactMethodVerified(), iui.Success, iui.Success.Alpha(0.14))
			} else {
				securityBadge(locales.ContactMethodUnverified(), iui.Warning, iui.Warning.Alpha(0.16))
			}
			if cm.IsPrimary {
				securityBadge(locales.ContactMethodPrimary(), iui.Primary, iui.Primary.Alpha(0.14))
			}
			if cm.IsPublic {
				securityBadge(locales.ContactMethodPublic(), iui.Primary, iui.Primary.Alpha(0.14))
			} else {
				securityBadge(locales.ContactMethodPrivate(), iui.Dim, iui.Base200.Alpha(0.72))
			}
		})
		securityActions(func() {
			if cm.VerifiedAt == nil {
				securityActionButton(
					securityActionLabel(locales.ContactMethodVerify(), cm.Content),
					locales.ContactMethodVerify(), iui.FilledGlyphIcon(icons.MaterialVerified), false, onVerify,
				)
			}
			if cm.VerifiedAt != nil && !cm.IsPrimary {
				securityActionButton(
					securityActionLabel(locales.ContactMethodSetPrimary(), cm.Content),
					locales.ContactMethodSetPrimary(), iui.FilledGlyphIcon(icons.MaterialStar), false, onPrimary,
				)
			}
			switch {
			case cm.VerifiedAt != nil && !cm.IsPublic:
				securityActionButton(
					securityActionLabel(locales.ContactMethodMakePublic(), cm.Content),
					locales.ContactMethodMakePublic(), iui.GlyphIcon(icons.MaterialPublic), false, onVisibility,
				)
			case cm.VerifiedAt != nil && cm.IsPublic:
				securityActionButton(
					securityActionLabel(locales.ContactMethodMakePrivate(), cm.Content),
					locales.ContactMethodMakePrivate(), iui.GlyphIcon(icons.MaterialVisibilityOff), false, onVisibility,
				)
			}
			securityActionButton(
				securityActionLabel(locales.ContactMethodDelete(), cm.Content),
				locales.ContactMethodDelete(), iui.GlyphIcon(icons.MaterialDelete), true, onDelete,
			)
		})
	})
}

// contactsPage renders the account's contact methods with verification,
// primary/public toggles, creation and deletion.
func (a *App) contactsPage(wide func() bool) {
	c := ui.Current()
	src, hasSource := a.session.source.(ContactSource)
	canFetch := securityCanFetch(a, hasSource)
	sp := newSudoPrompt()

	items := ui.NewSignalFunc[[]network.ContactMethod](nil, nil)
	loading := ui.NewSignal(canFetch)
	errMsg := ui.NewSignal("")

	newOpen := ui.NewSignal(false)
	newType := ui.NewSignal(network.ContactTypeEmail)
	newContent := ui.NewSignal("")
	newErr := ui.NewSignal("")
	newBusy := ui.NewSignal(false)

	deleteOpen := ui.NewSignal(false)
	deleteTarget := ui.NewSignalFunc[*network.ContactMethod](nil, nil)

	ctx, cancel := context.WithCancel(context.Background())
	ui.OnCleanup(cancel)

	load := func() {
		if !canFetch {
			return
		}
		loading.Set(true)
		errMsg.Set("")
		go func() {
			list, err := src.ListContactMethods(ctx)
			c.Post(func() {
				loading.Set(false)
				if err != nil {
					errMsg.Set(err.Error())
					return
				}
				items.Set(list)
			})
		}()
	}
	if canFetch {
		load()
	}

	runAction := func(action func(context.Context) error, onOK func()) {
		a.runWithSudo(c, sp, action, onOK, func(err error) { showSnackbar(c, err.Error()) })
	}

	openNew := func() {
		newType.Set(network.ContactTypeEmail)
		newContent.Set("")
		newErr.Set("")
		newBusy.Set(false)
		newOpen.Set(true)
	}

	submitNew := func() {
		if newBusy.Peek() {
			return
		}
		content := strings.TrimSpace(newContent.Peek())
		if content == "" {
			newErr.Set(locales.ContactMethodContentEmpty())
			return
		}
		typ := newType.Peek()
		newBusy.Set(true)
		newErr.Set("")
		a.runWithSudo(c, sp,
			func(ctx context.Context) error {
				_, err := src.CreateContactMethod(ctx, typ, content)
				return err
			},
			func() {
				newBusy.Set(false)
				newOpen.Set(false)
				load()
				showSnackbar(c, locales.ContactMethodVerificationNeeded())
			},
			func(err error) {
				newBusy.Set(false)
				newErr.Set(err.Error())
			},
		)
	}

	a.securityShell(locales.AccountContactMethod(), iui.GlyphIcon(icons.MaterialContactMail), func() {
		headerIcon(locales.Refresh(), iui.GlyphIcon(icons.MaterialRefresh), load)
		if canFetch {
			headerIcon(locales.Create(), iui.GlyphIcon(icons.MaterialAdd), openNew)
		}
	}, func() {
		if !canFetch {
			a.securitySignIn(iui.GlyphIcon(icons.MaterialContactMail), locales.AccountContactMethodDescription())
			return
		}
		securityScroll(func() {
			securityListBody(func() (bool, string, bool, func()) {
				return loading.Get(), errMsg.Get(), len(items.Get()) == 0, load
			}, iui.GlyphIcon(icons.MaterialContactMail), locales.ContactsEmpty(), locales.AccountContactMethodDescription(), func() {
				for _, cm := range items.Get() {
					contact := cm
					contactCard(contact,
						func() {
							runAction(
								func(ctx context.Context) error {
									_, err := src.VerifyContactMethod(ctx, contact.ID)
									return err
								},
								func() {
									load()
									showSnackbar(c, locales.ContactMethodVerificationSent())
								},
							)
						},
						func() {
							runAction(
								func(ctx context.Context) error {
									_, err := src.SetPrimaryContactMethod(ctx, contact.ID)
									return err
								},
								load,
							)
						},
						func() {
							want := !contact.IsPublic
							runAction(
								func(ctx context.Context) error {
									_, err := src.SetContactMethodPublic(ctx, contact.ID, want)
									return err
								},
								load,
							)
						},
						func() {
							deleteTarget.Set(&contact)
							deleteOpen.Set(true)
						},
					)
				}
			})
		})
	})

	// New contact method dialog.
	ui.Dynamic(func() {
		typ := newType.Get()
		iui.Dialog(newOpen, iui.DialogOptions{
			Title:      locales.ContactMethodNew(),
			CloseLabel: locales.Close(),
			MaxWidth:   440,
		}, func() {
			ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(14, 16, 16, 16), s.Gap(12))).Children(func() {
				ui.Row().Style(s.Of(
					s.Direction(s.Horizontal), s.Wrap(true), s.GapX(6), s.GapY(6), s.Width(s.Fill),
				)).Children(func() {
					for _, option := range []int{network.ContactTypeEmail, network.ContactTypePhone, network.ContactTypeAddress} {
						opt := option
						securityFilterChipNamed(
							securityActionLabel(locales.ContactMethodType(), contactTypeLabel(opt)),
							contactTypeLabel(opt), typ == opt,
							func() {
								newType.Set(opt)
								newErr.Set("")
							},
						)
					}
				})
				field := iui.TextField(newContent, iui.FieldOptions{
					Label:       locales.ContactMethod(),
					Placeholder: contactTypeHint(typ),
					Size:        iui.FieldMedium,
				})
				field.Style(s.Of(s.Width(s.Fill)))
				ui.Text(contactTypeDescription(typ)).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim), s.LineHeight(1.4),
				))
				securityFormFoot(newErr, newBusy, locales.Cancel(), locales.Create(),
					func() { newOpen.Set(false) },
					submitNew,
				)
			})
		})
	})

	// Delete confirmation.
	ui.Dynamic(func() {
		subject := locales.ContactMethod()
		if cm := deleteTarget.Get(); cm != nil {
			subject = cm.Content
		}
		iui.ConfirmAction(deleteOpen, iui.ConfirmOptions{
			Title:       securityActionLabel(locales.ContactMethodDelete(), subject),
			Body:        locales.ContactMethodDeleteHint(),
			Action:      locales.ContactMethodDelete(),
			CancelLabel: locales.Cancel(),
			Tone:        iui.ToneDanger,
			OnConfirm: func() {
				deleteOpen.Set(false)
				if cm := deleteTarget.Peek(); cm != nil {
					target := *cm
					runAction(
						func(ctx context.Context) error {
							return src.DeleteContactMethod(ctx, target.ID)
						},
						load,
					)
				}
			},
			OnCancel: func() { deleteOpen.Set(false) },
		})
	})

	a.sudoPromptDialog(sp)
}

// connectionProviderLabel names a linked external provider.
func connectionProviderLabel(provider string) string {
	switch strings.ToLower(strings.TrimSpace(provider)) {
	case "apple":
		return locales.AccountConnectionProviderApple()
	case "microsoft":
		return locales.AccountConnectionProviderMicrosoft()
	case "google":
		return locales.AccountConnectionProviderGoogle()
	case "github":
		return locales.AccountConnectionProviderGithub()
	case "discord":
		return locales.AccountConnectionProviderDiscord()
	case "afdian":
		return locales.AccountConnectionProviderAfdian()
	case "steam":
		return locales.AccountConnectionProviderSteam()
	case "lastfm":
		return locales.AccountConnectionProviderLastfm()
	case "bangumi":
		return locales.AccountConnectionProviderBangumi()
	case "spotify":
		return locales.AccountConnectionProviderSpotify()
	}
	if label := strings.TrimSpace(provider); label != "" {
		return label
	}
	return locales.Unknown()
}

// connectionIdentifier picks the display identifier of a connection,
// preferring the indexed email metadata like Solian does.
func connectionIdentifier(cn network.AccountConnection) string {
	if email, ok := cn.Meta["email"].(string); ok && strings.TrimSpace(email) != "" {
		return strings.TrimSpace(email)
	}
	return strings.TrimSpace(cn.ProvidedIdentifier)
}

// connectionCard renders one external account connection.
func connectionCard(cn network.AccountConnection, onVisibility, onDelete func()) {
	title := connectionProviderLabel(cn.Provider)
	subtitle := connectionIdentifier(cn)
	if cn.RegisteredAt != nil {
		if subtitle != "" {
			subtitle += " · "
		}
		subtitle += locales.AccountConnectionRegisteredImmutable()
	}
	securityCard(func() {
		securityRowHead(iui.GlyphIcon(icons.MaterialTravelExplore), iui.Primary, title, subtitle, nil)
		securityBadges(func() {
			if cn.IsPublic {
				securityBadge(locales.AccountConnectionPublic(), iui.Primary, iui.Primary.Alpha(0.14))
			} else {
				securityBadge(locales.AccountConnectionPrivate(), iui.Dim, iui.Base200.Alpha(0.72))
			}
		})
		securityActions(func() {
			if cn.IsPublic {
				securityActionButton(
					securityActionLabel(locales.AccountConnectionMakePrivate(), title),
					locales.AccountConnectionMakePrivate(), iui.GlyphIcon(icons.MaterialVisibilityOff), false, onVisibility,
				)
			} else {
				securityActionButton(
					securityActionLabel(locales.AccountConnectionMakePublic(), title),
					locales.AccountConnectionMakePublic(), iui.GlyphIcon(icons.MaterialPublic), false, onVisibility,
				)
			}
			if cn.RegisteredAt == nil {
				securityActionButton(
					securityActionLabel(locales.AccountConnectionDelete(), title),
					locales.AccountConnectionDelete(), iui.GlyphIcon(icons.MaterialDelete), true, onDelete,
				)
			}
		})
	})
}

// connectionsPage renders the linked external providers with visibility
// toggles and removal.
func (a *App) connectionsPage(wide func() bool) {
	c := ui.Current()
	src, hasSource := a.session.source.(ConnectionSource)
	canFetch := securityCanFetch(a, hasSource)
	sp := newSudoPrompt()

	items := ui.NewSignalFunc[[]network.AccountConnection](nil, nil)
	loading := ui.NewSignal(canFetch)
	errMsg := ui.NewSignal("")

	deleteOpen := ui.NewSignal(false)
	deleteTarget := ui.NewSignalFunc[*network.AccountConnection](nil, nil)

	ctx, cancel := context.WithCancel(context.Background())
	ui.OnCleanup(cancel)

	load := func() {
		if !canFetch {
			return
		}
		loading.Set(true)
		errMsg.Set("")
		go func() {
			list, err := src.ListAccountConnections(ctx)
			c.Post(func() {
				loading.Set(false)
				if err != nil {
					errMsg.Set(err.Error())
					return
				}
				items.Set(list)
			})
		}()
	}
	if canFetch {
		load()
	}

	runAction := func(action func(context.Context) error, onOK func()) {
		a.runWithSudo(c, sp, action, onOK, func(err error) { showSnackbar(c, err.Error()) })
	}

	a.securityShell(locales.AccountConnections(), iui.GlyphIcon(icons.MaterialTravelExplore), func() {
		headerIcon(locales.Refresh(), iui.GlyphIcon(icons.MaterialRefresh), load)
	}, func() {
		if !canFetch {
			a.securitySignIn(iui.GlyphIcon(icons.MaterialTravelExplore), locales.AccountConnectionsDescription())
			return
		}
		securityScroll(func() {
			securityListBody(func() (bool, string, bool, func()) {
				return loading.Get(), errMsg.Get(), len(items.Get()) == 0, load
			}, iui.GlyphIcon(icons.MaterialTravelExplore), locales.AccountConnectionsEmpty(), locales.AccountConnectionsDescription(), func() {
				for _, cn := range items.Get() {
					conn := cn
					connectionCard(conn,
						func() {
							want := !conn.IsPublic
							runAction(
								func(ctx context.Context) error {
									_, err := src.SetAccountConnectionVisibility(ctx, conn.ID, want)
									return err
								},
								load,
							)
						},
						func() {
							deleteTarget.Set(&conn)
							deleteOpen.Set(true)
						},
					)
				}
			})
		})
	})

	// Remove confirmation.
	ui.Dynamic(func() {
		subject := locales.AccountConnections()
		if cn := deleteTarget.Get(); cn != nil {
			subject = connectionProviderLabel(cn.Provider)
		}
		iui.ConfirmAction(deleteOpen, iui.ConfirmOptions{
			Title:       securityActionLabel(locales.AccountConnectionDelete(), subject),
			Body:        locales.AccountConnectionDeleteHint(),
			Action:      locales.AccountConnectionDelete(),
			CancelLabel: locales.Cancel(),
			Tone:        iui.ToneDanger,
			OnConfirm: func() {
				deleteOpen.Set(false)
				if cn := deleteTarget.Peek(); cn != nil {
					target := *cn
					runAction(
						func(ctx context.Context) error {
							return src.RemoveAccountConnection(ctx, target.ID)
						},
						load,
					)
				}
			},
			OnCancel: func() { deleteOpen.Set(false) },
		})
	})

	a.sudoPromptDialog(sp)
}

// securityModeOption describes one selectable security mode.
type securityModeOption struct {
	key   string
	icon  iui.Icon
	title string
	desc  string
}

// securityModeOptions lists the three security modes with their copy.
func securityModeOptions() []securityModeOption {
	return []securityModeOption{
		{network.SecurityModeDefault, iui.GlyphIcon(icons.MaterialSecurity), locales.SecurityModeDefault(), locales.SecurityModeDefaultDescription()},
		{network.SecurityModeLockdown, iui.GlyphIcon(icons.MaterialLock), locales.SecurityModeLockdown(), locales.SecurityModeLockdownDescription()},
		{network.SecurityModeLockoff, iui.GlyphIcon(icons.MaterialKeyOff), locales.SecurityModeLockoff(), locales.SecurityModeLockoffDescription()},
	}
}

// securityPreferencesPage renders the account security mode selector.
func (a *App) securityPreferencesPage(wide func() bool) {
	c := ui.Current()
	src, hasSource := a.session.source.(SecuritySource)
	canFetch := securityCanFetch(a, hasSource)
	sp := newSudoPrompt()

	mode := ui.NewSignal("")
	loading := ui.NewSignal(canFetch)
	errMsg := ui.NewSignal("")
	saving := ui.NewSignal(false)

	ctx, cancel := context.WithCancel(context.Background())
	ui.OnCleanup(cancel)

	load := func() {
		if !canFetch {
			return
		}
		loading.Set(true)
		errMsg.Set("")
		go func() {
			prefs, err := src.GetSecurityPreferences(ctx)
			c.Post(func() {
				loading.Set(false)
				if err != nil {
					errMsg.Set(err.Error())
					return
				}
				mode.Set(prefs.Mode)
			})
		}()
	}
	if canFetch {
		load()
	}

	selectMode := func(next string) {
		if saving.Peek() || mode.Peek() == next {
			return
		}
		saving.Set(true)
		a.runWithSudo(c, sp,
			func(ctx context.Context) error {
				_, err := src.UpdateSecurityPreferences(ctx, next)
				return err
			},
			func() {
				saving.Set(false)
				mode.Set(next)
				showSnackbar(c, locales.SettingsSaved())
			},
			func(err error) {
				saving.Set(false)
				showSnackbar(c, err.Error())
			},
		)
	}

	a.securityShell(locales.SecurityMode(), iui.GlyphIcon(icons.MaterialSecurity), func() {
		headerIcon(locales.Refresh(), iui.GlyphIcon(icons.MaterialRefresh), load)
	}, func() {
		if !canFetch {
			a.securitySignIn(iui.GlyphIcon(icons.MaterialSecurity), locales.SecurityModeDescription())
			return
		}
		securityScroll(func() {
			ui.Text(locales.SecurityModeDescription()).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.Dim), s.LineHeight(1.45),
			))
			securityListBody(func() (bool, string, bool, func()) {
				return loading.Get(), errMsg.Get(), false, load
			}, iui.GlyphIcon(icons.MaterialSecurity), locales.SecurityMode(), locales.SecurityModeDescription(), func() {
				ui.Dynamic(func() {
					cur := mode.Get()
					busy := saving.Get()
					items := make([]iui.SegmentedListItem, 0, 3)
					for _, opt := range securityModeOptions() {
						o := opt
						items = append(items, iui.SegmentedListItem{
							Icon:     o.icon,
							Title:    o.title,
							Subtitle: o.desc,
							Disabled: busy,
							OnClick:  func() { selectMode(o.key) },
							Trailing: func() {
								if cur != o.key {
									return
								}
								iui.FilledGlyphIcon(icons.MaterialCheckCircle).Element(20).Style(s.Of(
									s.Width(20), s.Height(20), s.TextColor(iui.Primary),
								))
							},
						})
					}
					iui.SegmentedList(items)
				})
			})
		})
	})

	a.sudoPromptDialog(sp)
}

// authorizedAppTitle picks the display name of an authorized app.
func authorizedAppTitle(app network.AuthorizedApp) string {
	if app.AppName != nil && strings.TrimSpace(*app.AppName) != "" {
		return strings.TrimSpace(*app.AppName)
	}
	if app.AppSlug != nil && strings.TrimSpace(*app.AppSlug) != "" {
		return strings.TrimSpace(*app.AppSlug)
	}
	return locales.UnknownApp()
}

// authorizedAppVisual picks the glyph and ink for one authorized app type.
func authorizedAppVisual(t int) (iui.Icon, s.Color) {
	if t == network.AuthorizedAppTypeOidc {
		return iui.FilledGlyphIcon(icons.MaterialVerified), iui.Primary
	}
	return iui.GlyphIcon(icons.MaterialKey), iui.Info
}

// authorizedAppMeta describes the app's last activity.
func authorizedAppMeta(c *ui.Context, app network.AuthorizedApp) string {
	if app.LastUsedAt != nil {
		return relativeTime(c.Locale(), c.Now(), *app.LastUsedAt)
	}
	if app.LastAuthorizedAt != nil {
		return relativeTime(c.Locale(), c.Now(), *app.LastAuthorizedAt)
	}
	return locales.NeverUsed()
}

// authorizedAppCard renders one third-party app grant.
func authorizedAppCard(c *ui.Context, app network.AuthorizedApp, onRevoke func()) {
	icon, ink := authorizedAppVisual(app.Type)
	title := authorizedAppTitle(app)
	desc := ""
	if app.AppDescription != nil {
		desc = strings.TrimSpace(*app.AppDescription)
	}
	subtitle := desc
	if subtitle == "" {
		subtitle = authorizedAppMeta(c, app)
	}
	securityCard(func() {
		securityRowHead(icon, ink, title, subtitle, nil)
		if desc != "" {
			ui.Text(authorizedAppMeta(c, app)).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(11.5), s.TextColor(iui.Dim), s.SingleLine(true),
			))
		}
		if len(app.Scopes) > 0 {
			securityBadges(func() {
				for _, scope := range app.Scopes {
					iui.Chip(scope)
				}
			})
		}
		securityActions(func() {
			securityActionButton(
				securityActionLabel(locales.Deauthorize(), title),
				locales.Deauthorize(), iui.GlyphIcon(icons.MaterialLogout), true, onRevoke,
			)
		})
	})
}

// authorizedAppsPage renders third-party apps holding access to the account.
func (a *App) authorizedAppsPage(wide func() bool) {
	c := ui.Current()
	src, hasSource := a.session.source.(AuthorizedAppSource)
	canFetch := securityCanFetch(a, hasSource)
	sp := newSudoPrompt()

	items := ui.NewSignalFunc[[]network.AuthorizedApp](nil, nil)
	loading := ui.NewSignal(canFetch)
	loadingMore := ui.NewSignal(false)
	hasMore := ui.NewSignal(false)
	errMsg := ui.NewSignal("")
	offset := ui.NewSignal(0)

	revokeOpen := ui.NewSignal(false)
	revokeTarget := ui.NewSignalFunc[*network.AuthorizedApp](nil, nil)

	ctx, cancel := context.WithCancel(context.Background())
	ui.OnCleanup(cancel)

	gen := 0
	load := func(off int, appendMode bool) {
		if !canFetch {
			return
		}
		if appendMode {
			if loadingMore.Peek() || !hasMore.Peek() {
				return
			}
			loadingMore.Set(true)
		} else {
			loading.Set(true)
			errMsg.Set("")
		}
		gen++
		cur := gen
		go func() {
			list, total, err := src.ListAuthorizedApps(ctx, off, 20)
			c.Post(func() {
				if cur != gen {
					return
				}
				loading.Set(false)
				loadingMore.Set(false)
				if err != nil {
					if !appendMode {
						errMsg.Set(err.Error())
					}
					return
				}
				if appendMode {
					items.Set(append(append([]network.AuthorizedApp(nil), items.Peek()...), list...))
				} else {
					items.Set(list)
				}
				offset.Set(off + len(list))
				more := len(list) == 20
				if total > 0 {
					more = off+len(list) < total
				}
				hasMore.Set(more)
			})
		}()
	}
	if canFetch {
		load(0, false)
	}

	doRevoke := func(app network.AuthorizedApp) {
		a.runWithSudo(c, sp,
			func(ctx context.Context) error { return src.RevokeAuthorizedApp(ctx, app.ID) },
			func() { load(0, false) },
			func(err error) { showSnackbar(c, err.Error()) },
		)
	}

	a.securityShell(locales.AuthorizedApps(), iui.FilledGlyphIcon(icons.MaterialVerified), func() {
		headerIcon(locales.Refresh(), iui.GlyphIcon(icons.MaterialRefresh), func() { load(0, false) })
	}, func() {
		if !canFetch {
			a.securitySignIn(iui.FilledGlyphIcon(icons.MaterialVerified), locales.AuthorizedAppsDescription())
			return
		}
		securityScroll(func() {
			ui.Dynamic(func() {
				if len(items.Get()) > 0 && !loading.Get() && errMsg.Get() == "" {
					ui.Text(locales.AuthorizedAppsCount(len(items.Get()))).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(iui.Dim),
					))
				}
			})
			securityListBody(func() (bool, string, bool, func()) {
				return loading.Get(), errMsg.Get(), len(items.Get()) == 0, func() { load(0, false) }
			}, iui.FilledGlyphIcon(icons.MaterialVerified), locales.AuthorizedAppsEmpty(), locales.AuthorizedAppsDescription(), func() {
				for _, app := range items.Get() {
					grant := app
					authorizedAppCard(c, grant, func() {
						revokeTarget.Set(&grant)
						revokeOpen.Set(true)
					})
				}
				securityLoadMore(hasMore.Get(), loadingMore.Get(), func() { load(offset.Peek(), true) })
			})
		})
	})

	ui.Dynamic(func() {
		subject := locales.AuthorizedApps()
		if app := revokeTarget.Get(); app != nil {
			subject = authorizedAppTitle(*app)
		}
		iui.ConfirmAction(revokeOpen, iui.ConfirmOptions{
			Title:       securityActionLabel(locales.Deauthorize(), subject),
			Body:        locales.AuthorizedAppDeauthorizeHint(),
			Action:      locales.Deauthorize(),
			CancelLabel: locales.Cancel(),
			Tone:        iui.ToneDanger,
			OnConfirm: func() {
				revokeOpen.Set(false)
				if app := revokeTarget.Peek(); app != nil {
					doRevoke(*app)
				}
			},
			OnCancel: func() { revokeOpen.Set(false) },
		})
	})

	a.sudoPromptDialog(sp)
}

// apiKeyTitle picks the display name of an API key.
func apiKeyTitle(k network.APIKey) string {
	if label := strings.TrimSpace(k.Label); label != "" {
		return label
	}
	return k.ID
}

// apiKeyMeta describes when a key was created and when it expires.
func apiKeyMeta(c *ui.Context, k network.APIKey) string {
	parts := make([]string, 0, 2)
	if k.CreatedAt != nil {
		parts = append(parts, locales.ApiKeyCreatedAt()+" "+absoluteTime(c.Locale(), *k.CreatedAt))
	}
	if k.ExpiredAt != nil {
		parts = append(parts, locales.ApiKeyExpiresAt()+" "+absoluteTime(c.Locale(), *k.ExpiredAt))
	}
	return strings.Join(parts, " · ")
}

// apiKeyCard renders one personal API key with rotate and revoke actions.
func apiKeyCard(c *ui.Context, k network.APIKey, onRotate, onRevoke func()) {
	title := apiKeyTitle(k)
	securityCard(func() {
		securityRowHead(iui.GlyphIcon(icons.MaterialKey), iui.Secondary, title, apiKeyMeta(c, k), nil)
		securityActions(func() {
			securityActionButton(
				securityActionLabel(locales.ApiKeyRotate(), title),
				locales.ApiKeyRotate(), iui.GlyphIcon(icons.MaterialSyncAlt), false, onRotate,
			)
			securityActionButton(
				securityActionLabel(locales.ApiKeyRevoke(), title),
				locales.ApiKeyRevoke(), iui.GlyphIcon(icons.MaterialKeyOff), true, onRevoke,
			)
		})
	})
}

// apiKeysPage renders the account's personal API keys: list, create (the
// token is shown once), rotate (new token shown once) and revoke.
func (a *App) apiKeysPage(wide func() bool) {
	c := ui.Current()
	src, hasSource := a.session.source.(APIKeySource)
	canFetch := securityCanFetch(a, hasSource)
	sp := newSudoPrompt()

	items := ui.NewSignalFunc[[]network.APIKey](nil, nil)
	loading := ui.NewSignal(canFetch)
	errMsg := ui.NewSignal("")

	newOpen := ui.NewSignal(false)
	newLabel := ui.NewSignal("")
	newErr := ui.NewSignal("")
	newBusy := ui.NewSignal(false)

	secretOpen := ui.NewSignal(false)
	secretTitle := ui.NewSignal("")
	secretBody := ui.NewSignal("")
	secretValue := ui.NewSignal("")

	rotateOpen := ui.NewSignal(false)
	rotateTarget := ui.NewSignalFunc[*network.APIKey](nil, nil)

	revokeOpen := ui.NewSignal(false)
	revokeTarget := ui.NewSignalFunc[*network.APIKey](nil, nil)

	ctx, cancel := context.WithCancel(context.Background())
	ui.OnCleanup(cancel)

	load := func() {
		if !canFetch {
			return
		}
		loading.Set(true)
		errMsg.Set("")
		go func() {
			list, err := src.ListAPIKeys(ctx)
			c.Post(func() {
				loading.Set(false)
				if err != nil {
					errMsg.Set(err.Error())
					return
				}
				items.Set(list)
			})
		}()
	}
	if canFetch {
		load()
	}

	showToken := func(title, token string) {
		if strings.TrimSpace(token) == "" {
			return
		}
		secretTitle.Set(title)
		secretBody.Set(locales.ApiKeyCreatedHint())
		secretValue.Set(token)
		secretOpen.Set(true)
	}

	openNew := func() {
		newLabel.Set("")
		newErr.Set("")
		newBusy.Set(false)
		newOpen.Set(true)
	}

	submitNew := func() {
		if newBusy.Peek() {
			return
		}
		label := strings.TrimSpace(newLabel.Peek())
		if label == "" {
			newErr.Set(locales.ApiKeyLabel())
			return
		}
		newBusy.Set(true)
		newErr.Set("")
		var created network.CreatedAPIKey
		a.runWithSudo(c, sp,
			func(ctx context.Context) error {
				out, err := src.CreateAPIKey(ctx, label, nil)
				created = out
				return err
			},
			func() {
				newBusy.Set(false)
				newOpen.Set(false)
				load()
				showToken(locales.ApiKeyCreated(), created.Token)
			},
			func(err error) {
				newBusy.Set(false)
				newErr.Set(err.Error())
			},
		)
	}

	doRotate := func(k network.APIKey) {
		var token string
		a.runWithSudo(c, sp,
			func(ctx context.Context) error {
				out, err := src.RotateAPIKey(ctx, k.ID)
				token = out
				return err
			},
			func() {
				load()
				showToken(locales.ApiKeyRotated(), token)
			},
			func(err error) { showSnackbar(c, err.Error()) },
		)
	}

	doRevoke := func(k network.APIKey) {
		a.runWithSudo(c, sp,
			func(ctx context.Context) error { return src.RevokeAPIKey(ctx, k.ID) },
			func() { load() },
			func(err error) { showSnackbar(c, err.Error()) },
		)
	}

	a.securityShell(locales.ApiKeys(), iui.GlyphIcon(icons.MaterialKey), func() {
		headerIcon(locales.Refresh(), iui.GlyphIcon(icons.MaterialRefresh), load)
		if canFetch {
			headerIcon(locales.Create(), iui.GlyphIcon(icons.MaterialAdd), openNew)
		}
	}, func() {
		if !canFetch {
			a.securitySignIn(iui.GlyphIcon(icons.MaterialKey), locales.ApiKeysDescription())
			return
		}
		securityScroll(func() {
			securityListBody(func() (bool, string, bool, func()) {
				return loading.Get(), errMsg.Get(), len(items.Get()) == 0, load
			}, iui.GlyphIcon(icons.MaterialKey), locales.ApiKeysEmpty(), locales.ApiKeysDescription(), func() {
				for _, key := range items.Get() {
					k := key
					apiKeyCard(c, k,
						func() {
							rotateTarget.Set(&k)
							rotateOpen.Set(true)
						},
						func() {
							revokeTarget.Set(&k)
							revokeOpen.Set(true)
						},
					)
				}
			})
		})
	})

	// Create key dialog.
	iui.Dialog(newOpen, iui.DialogOptions{
		Title:      locales.ApiKeyNew(),
		CloseLabel: locales.Close(),
		MaxWidth:   440,
	}, func() {
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(14, 16, 16, 16), s.Gap(12))).Children(func() {
			field := iui.TextField(newLabel, iui.FieldOptions{
				Label:       locales.ApiKeyLabel(),
				Placeholder: locales.ApiKeyLabelHint(),
				Size:        iui.FieldMedium,
			})
			field.Style(s.Of(s.Width(s.Fill)))
			securityFormFoot(newErr, newBusy, locales.Cancel(), locales.Create(),
				func() { newOpen.Set(false) },
				submitNew,
			)
		})
	})

	// Rotate confirmation.
	ui.Dynamic(func() {
		subject := locales.ApiKeys()
		if k := rotateTarget.Get(); k != nil {
			subject = apiKeyTitle(*k)
		}
		iui.ConfirmAction(rotateOpen, iui.ConfirmOptions{
			Title:       securityActionLabel(locales.ApiKeyRotate(), subject),
			Body:        locales.ApiKeyRotateHint(),
			Action:      locales.ApiKeyRotate(),
			CancelLabel: locales.Cancel(),
			OnConfirm: func() {
				rotateOpen.Set(false)
				if k := rotateTarget.Peek(); k != nil {
					doRotate(*k)
				}
			},
			OnCancel: func() { rotateOpen.Set(false) },
		})
	})

	// Revoke confirmation.
	ui.Dynamic(func() {
		subject := locales.ApiKeys()
		if k := revokeTarget.Get(); k != nil {
			subject = apiKeyTitle(*k)
		}
		iui.ConfirmAction(revokeOpen, iui.ConfirmOptions{
			Title:       securityActionLabel(locales.ApiKeyRevoke(), subject),
			Body:        locales.ApiKeyRevokeHint(),
			Action:      locales.ApiKeyRevoke(),
			CancelLabel: locales.Cancel(),
			Tone:        iui.ToneDanger,
			OnConfirm: func() {
				revokeOpen.Set(false)
				if k := revokeTarget.Peek(); k != nil {
					doRevoke(*k)
				}
			},
			OnCancel: func() { revokeOpen.Set(false) },
		})
	})

	a.sudoPromptDialog(sp)
	securitySecretDialog(secretOpen, secretTitle, secretBody, secretValue, locales.Confirm())
}
