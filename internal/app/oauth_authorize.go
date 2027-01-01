package app

import (
	"context"
	"errors"
	"net/url"
	"strings"

	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf/blueprints/iui"
	"src.solsynth.dev/islandui/iuf/icons"
	s "src.solsynth.dev/islandui/iuf/style"
	"src.solsynth.dev/islandui/iuf/ui"
)

// oauthAuthorizePath is the OAuth/OIDC consent page: where a client's
// authorization request (or a device-flow verification link) lands in the app.
func oauthAuthorizePath() string { return "/auth/authorize" }

// openOAuthAuthorize pushes the consent page with query as its location query,
// so the request survives a back/forward or a reopened link.
func (a *App) openOAuthAuthorize(query url.Values) {
	target := oauthAuthorizePath()
	if len(query) > 0 {
		target += "?" + query.Encode()
	}
	a.pushRoute(target)
}

// OAuthAuthorizeSource supplies the consent page's authorization request, its
// decision, and the device-flow approval the device link shares with the
// account QR page. *network.Client implements it.
type OAuthAuthorizeSource interface {
	GetAuthorizeClientInfo(ctx context.Context, params network.OAuthAuthorizeRequest) (network.AuthorizeClientInfo, error)
	SubmitAuthorizeDecision(ctx context.Context, params network.OAuthAuthorizeRequest, approve bool) (network.OAuthAuthorizeResponse, error)
	GetDeviceAuthRequest(ctx context.Context, userCode string) (network.DeviceAuthRequest, error)
	ApproveDeviceAuth(ctx context.Context, userCode string) error
	DeclineDeviceAuth(ctx context.Context, userCode string) error
}

var _ OAuthAuthorizeSource = (*network.Client)(nil)

// How a consent request ended.
const (
	oauthAuthorizeApproved = "approved"
	oauthAuthorizeDeclined = "declined"
	oauthAuthorizeExpired  = "expired"
)

// oauthAuthorizeMotion brings the consent blocks and the resolved outcome in
// with a short fade and lift, as Solian's consent surfaces do.
var oauthAuthorizeMotion = ui.Animate(&ui.Transition{
	Animation:    ui.Animation{Duration: iui.DurationBase, Ease: iui.EaseOut},
	Opacity:      true,
	Pose:         true,
	Colors:       true,
	Radius:       true,
	ExitDuration: iui.DurationFast,
	ExitEase:     iui.EaseIn,
})

// oauthAuthorizeButtonStyle chooses the weight of a consent action.
type oauthAuthorizeButtonStyle uint8

const (
	oauthAuthorizeButtonPrimary oauthAuthorizeButtonStyle = iota
	oauthAuthorizeButtonOutline
	oauthAuthorizeButtonQuiet
)

// oauthAuthorizeScope returns the localized description of scope. Known scopes
// map to the authorizeScope* catalog; unknown ones report ok=false so the page
// shows the raw token instead of inventing a meaning for a permission it does
// not understand.
func oauthAuthorizeScope(scope string) (string, bool) {
	switch scope {
	case "account.connections":
		return locales.AuthorizeScopeAccountConnections(), true
	case "posts.create":
		return locales.AuthorizeScopePostsCreate(), true
	case "posts.react":
		return locales.AuthorizeScopePostsReact(), true
	case "posts.create.blog":
		return locales.AuthorizeScopePostsCreateBlog(), true
	case "notifications.push":
		return locales.AuthorizeScopeNotificationsPush(), true
	case "openid":
		return locales.AuthorizeScopeOpenId(), true
	case "profile":
		return locales.AuthorizeScopeProfile(), true
	case "email":
		return locales.AuthorizeScopeEmail(), true
	case "offline_access":
		return locales.AuthorizeScopeOfflineAccess(), true
	case "*":
		return locales.AuthorizeScopeAll(), true
	}
	return scope, false
}

// oauthAuthorizeError turns a failed request into the page's message: the
// server's own description when it sent one, otherwise the failure text or a
// generic error.
func oauthAuthorizeError(err error) string {
	var apiErr *network.APIError
	if errors.As(err, &apiErr) {
		if msg := strings.TrimSpace(apiErr.Message); msg != "" {
			return msg
		}
	}
	if err != nil {
		if msg := strings.TrimSpace(err.Error()); msg != "" {
			return msg
		}
	}
	return locales.UnknownError()
}

// oauthAuthorizeFirstNonEmpty returns the first trimmed non-empty value.
func oauthAuthorizeFirstNonEmpty(values ...string) string {
	for _, v := range values {
		if s := strings.TrimSpace(v); s != "" {
			return s
		}
	}
	return ""
}

// oauthAuthorizeRequest reads the authorization request from the shown route's
// query.
func (a *App) oauthAuthorizeRequest() network.OAuthAuthorizeRequest {
	u, err := url.Parse(a.nav.router.Location())
	if err != nil {
		return network.OAuthAuthorizeRequest{}
	}
	return network.OAuthAuthorizeRequestFromQuery(u.Query())
}

// oauthAuthorizeButton is the consent page's full-width action, standing in for
// Solian's FilledButton (48 high) and TextButton, with a busy spinner in the
// label's place while a decision is in flight.
func oauthAuthorizeButton(label string, icon iui.Icon, style oauthAuthorizeButtonStyle, disabled, busy bool, onClick func()) ui.Element {
	minH := float32(48)
	bg, ink := iui.Primary, iui.PrimaryContent
	hover, pressed := iui.Primary.Alpha(0.88), iui.Primary.Alpha(0.76)
	spinner := iui.PrimaryContent
	switch style {
	case oauthAuthorizeButtonOutline:
		minH = 44
		bg, ink = iui.Base200.Alpha(0.78), iui.Dim
		hover, pressed = iui.Base300, iui.Base300
		spinner = iui.Dim
	case oauthAuthorizeButtonQuiet:
		minH = 44
		bg, ink = s.Transparent, iui.Primary
		hover, pressed = iui.PrimarySoft, iui.Primary.Alpha(0.16)
		spinner = iui.Primary
	}
	btn := ui.ButtonBase().Label(label).Disabled(disabled).Style(s.Of(
		s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Justify(s.Center),
		s.Gap(8), s.MinHeight(minH), s.Padding(10, 18),
		s.Radius(iui.RadiusCapsule), s.Background(bg), s.TextColor(ink),
		s.Font(iui.FontSans), s.FontSize(13.5), s.FontWeight(s.Semibold),
		s.Hover(s.Background(hover)), s.Pressed(s.Background(pressed), s.Y(1)),
		s.Disabled(s.Opacity(0.5)),
		oauthAuthorizeMotion,
	))
	if onClick != nil && !disabled {
		btn.OnClick(onClick)
	}
	btn.Children(func() {
		if busy {
			iui.ProgressRing(iui.ProgressRingOptions{
				Size: 18, Stroke: 2,
				Color: spinner, Track: spinner.Alpha(0.28),
				Value: func() float32 { return -1 },
				Label: label,
			})
			return
		}
		if icon != (iui.Icon{}) {
			icon.Element(16).Style(s.Of(s.Width(16), s.Height(16), s.NoShrink(true)))
		}
		ui.Text(label)
	})
	return btn
}

// oauthAuthorizeScopeList renders the requested permissions the way Solian's
// AuthScopeList does: a quiet check per permission, and the warning color for
// wildcard access.
func oauthAuthorizeScopeList(scopes []string) {
	if len(scopes) == 0 {
		ui.Text(locales.AuthorizeAppNoScopes()).Style(s.Of(
			s.Font(iui.FontSans), s.FontSize(13), s.LineHeight(1.45), s.TextColor(iui.Dim),
		))
		return
	}
	ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(12))).Children(func() {
		for _, raw := range scopes {
			scope := strings.TrimSpace(raw)
			if scope == "" {
				continue
			}
			full := scope == "*"
			label, known := oauthAuthorizeScope(scope)
			row := ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Start), s.Gap(10),
			))
			row.Children(func() {
				icon, ink := iui.FilledGlyphIcon(icons.MaterialCheckCircle), iui.Dim
				if full {
					icon, ink = iui.GlyphIcon(icons.MaterialWarning), iui.Error
				}
				ui.Box().Style(s.Of(s.PaddingTop(2), s.NoShrink(true))).Children(func() {
					icon.Element(16).Style(s.Of(s.Width(16), s.Height(16), s.TextColor(ink)))
				})
				if known {
					ink = iui.BaseContent
					if full {
						ink = iui.Error
					}
					ui.Text(label).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(13.5), s.LineHeight(1.35),
						s.TextColor(ink), s.Grow(1), s.MinWidth(0),
					))
					return
				}
				ui.Text(scope).Style(s.Of(
					s.Font(iui.FontMono), s.FontSize(12), s.TextColor(iui.Dim),
					s.Grow(1), s.MinWidth(0),
				))
			})
		}
	})
}

// oauthAuthorizeUserCodeCard shows the device-flow user code large and
// monospaced so it can be compared character by character, copying it on tap
// as Solian's AuthUserCodeCard does.
func oauthAuthorizeUserCodeCard(c *ui.Context, userCode string) {
	card := ui.ButtonBase().Label(userCode).Tooltip(locales.Copy()).Style(s.Of(
		s.Direction(s.Vertical), s.Width(s.Fill), s.Align(s.Center), s.Gap(6),
		s.Padding(14, 16), s.Radius(iui.RadiusControl),
		s.Background(iui.Raised), s.BorderWidth(1), s.BorderColor(iui.Line),
		s.Hover(s.Background(iui.RaisedHover)), cardMotion,
	))
	card.OnClick(func() {
		c.WriteClipboard(userCode)
		showSnackbar(c, locales.Copied())
	})
	card.Children(func() {
		ui.Text(locales.AccountQrDeviceAuthUserCode()).Style(s.Of(
			s.Font(iui.FontSans), s.FontSize(11), s.FontWeight(s.Semibold),
			s.LetterSpacing(1.2), s.TextColor(iui.Dim), s.TextAlign(s.Center),
		))
		ui.Text(userCode).Style(s.Of(
			s.Font(iui.FontMono), s.FontSize(24), s.FontWeight(s.Bold),
			s.LetterSpacing(4), s.TextColor(iui.BaseContent), s.TextAlign(s.Center),
		))
	})
}

// oauthAuthorizeLoadingView is the quiet spinner while the request details
// load.
func oauthAuthorizeLoadingView() {
	ui.Box().Style(s.Of(
		s.Width(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Padding(24),
	)).Children(func() {
		iui.ProgressRing(iui.ProgressRingOptions{
			Size:   32,
			Stroke: 3,
			Value:  func() float32 { return -1 },
			Label:  locales.AuthorizeAppTitle(),
		})
	})
}

// oauthAuthorizeFailedView is Solian's _AuthorizeLoadFailedState: what went
// wrong with the request and a way to try again.
func oauthAuthorizeFailedView(message string, onRetry func()) {
	if strings.TrimSpace(message) == "" {
		message = locales.AuthorizeAppFailedDescription()
	}
	ui.Column().Style(s.Of(
		s.Width(s.Fill), s.MaxWidth(420), s.Align(s.Center), s.Gap(8),
		oauthAuthorizeMotion, s.Enter(s.Opacity(0), s.Y(6)),
	)).Children(func() {
		ui.Box().Style(s.Of(s.PaddingBottom(8))).Children(func() {
			iui.GlyphIcon(icons.MaterialError).Element(40).Style(s.Of(
				s.Width(40), s.Height(40), s.TextColor(iui.Faint),
			))
		})
		ui.Text(locales.AuthorizeAppFailedTitle()).Style(s.Of(
			s.Font(iui.FontSans), s.FontSize(18), s.FontWeight(s.Semibold),
			s.TextColor(iui.BaseContent), s.TextAlign(s.Center),
		))
		ui.Text(message).Style(s.Of(
			s.Font(iui.FontSans), s.FontSize(13.5), s.LineHeight(1.45),
			s.TextColor(iui.Dim), s.TextAlign(s.Center),
		))
		ui.Box().Style(s.Of(s.Width(s.Fill), s.PaddingTop(16))).Children(func() {
			oauthAuthorizeButton(locales.Retry(), iui.GlyphIcon(icons.MaterialRefresh), oauthAuthorizeButtonOutline, false, false, onRetry)
		})
	})
}

// oauthAuthorizeSignedOutView asks the visitor to sign in before reviewing the
// request, matching Solian's auth form header.
func oauthAuthorizeSignedOutView(onSignIn func()) {
	ui.Box().Style(s.Of(
		s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center),
		s.Padding(24),
	)).Children(func() {
		ui.Column().Style(s.Of(
			s.Width(s.Fill), s.MaxWidth(380), s.Align(s.Stretch), s.Gap(16),
			oauthAuthorizeMotion, s.Enter(s.Opacity(0), s.Y(6)),
		)).Children(func() {
			authFormHeader(iui.GlyphIcon(icons.MaterialLock), locales.AuthorizeAppSignInTitle(), locales.AuthorizeAppSignInHint())
			oauthAuthorizeButton(locales.SignIn(), iui.GlyphIcon(icons.MaterialLogin), oauthAuthorizeButtonPrimary, false, false, onSignIn)
		})
	})
}

// oauthAuthorizeResolvedView is the terminal consent screen once the request
// can no longer be decided, matching Solian's AuthResolvedPanel: a tonal
// outcome mark, what happened, and how to leave.
func oauthAuthorizeResolvedView(c *ui.Context, name string, device bool, outcome, redirect string, onDone func()) {
	approved := outcome == oauthAuthorizeApproved
	expired := outcome == oauthAuthorizeExpired
	circleBg, ink, icon := iui.PrimarySoft, iui.Primary, iui.FilledGlyphIcon(icons.MaterialCheckCircle)
	switch {
	case expired:
		circleBg, ink, icon = iui.NeutralTint, iui.Dim, iui.GlyphIcon(icons.MaterialTimerOff)
	case !approved:
		circleBg, ink, icon = iui.ErrorTint, iui.Error, iui.GlyphIcon(icons.MaterialCancel)
	}
	var title, hint string
	switch {
	case device && approved:
		title, hint = locales.AuthConsentDeviceAuthorized(), locales.AuthConsentDeviceAuthorizedHint()
	case device && expired:
		title, hint = locales.AuthConsentCodeExpired(), locales.AuthConsentCodeExpiredHint()
	case device:
		title, hint = locales.AuthConsentRequestDenied(), locales.AuthConsentRequestDeniedHint()
	case approved:
		title, hint = locales.AuthorizeAppApproved(), locales.AuthorizeAppApprovedHint(name)
	default:
		title, hint = locales.AuthorizeAppDeclined(), locales.AuthorizeAppDeclinedHint(name)
	}
	ui.Column().Style(s.Of(
		s.Width(s.Fill), s.MaxWidth(420), s.Align(s.Center), s.Gap(8),
		oauthAuthorizeMotion, s.Enter(s.Opacity(0), s.Y(6)),
	)).Children(func() {
		ui.Box().Style(s.Of(
			s.Width(72), s.Height(72), s.Radius(36), s.Background(circleBg),
			s.Align(s.Center), s.Justify(s.Center),
		)).Children(func() {
			icon.Element(36).Style(s.Of(s.Width(36), s.Height(36), s.TextColor(ink)))
		})
		ui.Box().Style(s.Of(s.PaddingTop(12))).Children(func() {
			ui.Text(title).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(18), s.FontWeight(s.Bold),
				s.TextColor(iui.BaseContent), s.TextAlign(s.Center),
			))
		})
		ui.Text(hint).Style(s.Of(
			s.Font(iui.FontSans), s.FontSize(13.5), s.LineHeight(1.45),
			s.TextColor(iui.Dim), s.TextAlign(s.Center),
		))
		if redirect != "" {
			ui.Text(locales.AuthorizeAppRedirectHint()).Style(s.Of(
				s.PaddingTop(8),
				s.Font(iui.FontSans), s.FontSize(12.5), s.LineHeight(1.45),
				s.TextColor(iui.Faint), s.TextAlign(s.Center),
			))
			ui.Box().Style(s.Of(s.Width(s.Fill), s.PaddingTop(8))).Children(func() {
				oauthAuthorizeButton(locales.OpenInBrowser(), iui.GlyphIcon(icons.MaterialOpenInNew), oauthAuthorizeButtonOutline, false, false, func() {
					c.OpenURL(redirect)
				})
			})
		}
		ui.Box().Style(s.Of(s.Width(s.Fill), s.PaddingTop(16))).Children(func() {
			oauthAuthorizeButton(locales.Done(), iui.Icon{}, oauthAuthorizeButtonPrimary, false, false, onDone)
		})
	})
}

// oauthAuthorizeRequestBody lays the request out as one quiet column on narrow
// windows or splits it by concern on wide ones: who is asking on the left,
// what they get on the right, as Solian's _AuthorizeBody does.
func (a *App) oauthAuthorizeRequestBody(
	c *ui.Context,
	info *network.AuthorizeClientInfo,
	userCode string,
	busy *ui.Signal[bool],
	actionErr *ui.Signal[string],
	wide func() bool,
	onApprove, onDeny func(),
) {
	clientName := strings.TrimSpace(info.DisplayName())
	if clientName == "" {
		clientName = locales.AuthorizeAppUnknownName()
	}
	description := strings.TrimSpace(info.Description)
	homeURI := strings.TrimSpace(info.HomeURI)
	scopes := info.ScopeList()
	clientPicture := ""
	if info.Picture != nil {
		clientPicture = network.FileURL(a.session.server, info.Picture.ID, info.Picture.URL)
	}
	var me *network.CurrentAccount
	userName, userPicture := "", ""
	if cur := a.session.me.Get(); cur != nil {
		me = cur
		userName = cur.DisplayName()
		userPicture = network.CurrentAccountPictureURL(a.session.server, cur)
	}

	intro := func() {
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(18))).Children(func() {
			if userCode != "" {
				oauthAuthorizeUserCodeCard(c, userCode)
			}
			ui.Text(locales.AuthorizeAppGrantAccess()).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(26), s.FontWeight(s.Semibold),
				s.LetterSpacing(-0.5), s.LineHeight(1.2), s.TextColor(iui.BaseContent),
			))
			// The signature of the screen: your account and the requesting app,
			// joined by a bare hairline, as Solian's _GrantHeader draws it.
			ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Width(s.Fill), s.Height(52), s.Align(s.Center),
			)).Children(func() {
				ui.Box().Style(s.Of(s.Padding(0, 12, 0, 0), s.NoShrink(true))).Children(func() {
					dashCircleAvatar(userName, userPicture, 44)
				})
				ui.Box().Style(s.Of(s.Grow(1), s.Height(1), s.Background(iui.Line)))
				ui.Box().Style(s.Of(s.Padding(0, 0, 0, 12), s.NoShrink(true))).Children(func() {
					dashCircleAvatar(clientName, clientPicture, 52)
				})
			})
			ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(4))).Children(func() {
				ui.Text(clientName).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(18), s.FontWeight(s.Bold),
					s.LineHeight(1.25), s.TextColor(iui.BaseContent),
				))
				ui.Text(locales.AuthorizeAppWantsAccess()).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(14), s.LineHeight(1.4), s.TextColor(iui.Dim),
				))
			})
			if homeURI != "" {
				home := ui.ButtonBase().Label(homeURI).Tooltip(homeURI).Style(s.Of(
					s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6),
					s.Width(s.Fit), s.Padding(4, 0), s.Background(s.Transparent),
					s.TextColor(iui.Primary), s.Font(iui.FontSans), s.FontSize(12.5),
					s.FontWeight(s.Semibold),
					s.Hover(s.TextColor(iui.Primary.Alpha(0.75))),
					cardMotion,
				))
				home.OnClick(func() { c.OpenURL(homeURI) })
				home.Children(func() {
					iui.GlyphIcon(icons.MaterialOpenInNew).Element(15).Style(s.Of(s.Width(15), s.Height(15), s.NoShrink(true)))
					ui.Text(homeURI)
				})
			}
			if description != "" {
				ui.Text(description).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(13.5), s.LineHeight(1.5),
					s.TextColor(iui.Dim), s.MaxWidth(520),
				))
			}
			if me != nil {
				ui.Row().Style(s.Of(
					s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(8),
				)).Children(func() {
					dashCircleAvatar(userName, userPicture, 20)
					label := userName
					if handle := strings.TrimSpace(me.Name); handle != "" {
						if label != "" && label != handle {
							label += " · @" + handle
						} else {
							label = "@" + handle
						}
					}
					ui.Text(label).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim),
						s.SingleLine(true), s.MaxWidth(420),
					))
				})
			}
		})
	}

	decision := func() {
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(8))).Children(func() {
			ui.Text(locales.AuthorizeAppRequestedPermissions()).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(13), s.FontWeight(s.Bold),
				s.LetterSpacing(0.2), s.TextColor(iui.Dim),
			))
			ui.Text(locales.AuthorizeAppReviewHint(clientName)).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(12.5), s.LineHeight(1.45), s.TextColor(iui.Dim),
			))
			ui.Box().Style(s.Of(s.PaddingTop(8))).Children(func() {
				oauthAuthorizeScopeList(scopes)
			})
			ui.Box().Style(s.Of(s.PaddingTop(8))).Children(func() {
				authErrorBanner(actionErr)
			})
			ui.Box().Style(s.Of(s.PaddingTop(16))).Children(func() {
				ui.Dynamic(func() {
					b := busy.Get()
					ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(6))).Children(func() {
						oauthAuthorizeButton(locales.AuthorizeAppApprove(), iui.Icon{}, oauthAuthorizeButtonPrimary, b, b, onApprove)
						oauthAuthorizeButton(locales.AuthorizeAppDeny(), iui.Icon{}, oauthAuthorizeButtonQuiet, b, false, onDeny)
					})
				})
			})
		})
	}

	if wide() {
		ui.Box().Style(s.Of(s.Width(s.Fill), s.MaxWidth(1040))).Children(func() {
			ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Start), s.Gap(24),
			)).Children(func() {
				ui.Box().Style(s.Of(s.Grow(11), s.MinWidth(0))).Children(intro)
				ui.Box().Style(s.Of(s.Grow(10), s.MinWidth(0))).Children(decision)
			})
		})
		return
	}
	ui.Column().Style(s.Of(s.Width(s.Fill), s.MaxWidth(520), s.Gap(24))).Children(func() {
		intro()
		decision()
	})
}

// oauthAuthorizePage renders Solian's AuthorizeScreen
// (lib/auth/authorize_screen.dart): the consent card naming the app and the
// permissions it requests, the device-code approval when a device link carries
// a user code, and the resolved state once the request is decided.
func (a *App) oauthAuthorizePage(wide func() bool) {
	c := ui.Current()
	ctx, cancel := context.WithCancel(context.Background())
	ui.OnCleanup(cancel)

	req := a.oauthAuthorizeRequest()
	userCode := network.NormalizeDeviceUserCode(req.UserCode)
	isDevice := userCode != ""

	src, hasSource := a.session.source.(OAuthAuthorizeSource)
	authed := strings.TrimSpace(a.session.token) != "" || (hasSource && a.session.source != nil && isStubSource(a.session.source))
	canFetch := hasSource && authed && src != nil

	loading := ui.NewSignal(true)
	info := ui.NewSignalFunc[*network.AuthorizeClientInfo](nil, nil)
	infoErr := ui.NewSignal("")
	busy := ui.NewSignal(false)
	actionErr := ui.NewSignal("")
	outcome := ui.NewSignal("")
	redirectURL := ui.NewSignal("")
	reload := ui.NewSignal(0)

	sp := newSudoPrompt()

	load := func() {
		loading.Set(true)
		infoErr.Set("")
		actionErr.Set("")
		if !canFetch {
			loading.Set(false)
			return
		}
		go func() {
			if isDevice {
				dev, err := src.GetDeviceAuthRequest(ctx, userCode)
				if err != nil {
					c.Post(func() {
						loading.Set(false)
						infoErr.Set(accountQRDeviceAuthError(err))
					})
					return
				}
				// The device status names the app but carries no description or
				// icon; the authorize lookup fills those in when it can.
				client := network.AuthorizeClientInfo{
					ClientID:   oauthAuthorizeFirstNonEmpty(dev.ClientSlug, dev.ClientID),
					ClientName: strings.TrimSpace(dev.ClientName),
					Scopes:     dev.Scopes,
				}
				full, ferr := src.GetAuthorizeClientInfo(ctx, network.OAuthAuthorizeRequest{
					ClientID:     oauthAuthorizeFirstNonEmpty(dev.ClientID, dev.ClientSlug),
					ResponseType: "code",
					Scope:        strings.Join(dev.Scopes, " "),
				})
				if ferr == nil && (full.DisplayName() != "" || len(full.ScopeList()) > 0) {
					if strings.TrimSpace(full.ClientID) == "" {
						full.ClientID = client.ClientID
					}
					if strings.TrimSpace(full.ClientName) == "" {
						full.ClientName = client.ClientName
					}
					if len(full.ScopeList()) == 0 {
						full.Scopes = dev.Scopes
					}
					client = full
				}
				c.Post(func() {
					loading.Set(false)
					cp := client
					info.Set(&cp)
					switch strings.ToLower(strings.TrimSpace(dev.Status)) {
					case "approved":
						outcome.Set(oauthAuthorizeApproved)
					case "declined":
						outcome.Set(oauthAuthorizeDeclined)
					case "expired":
						outcome.Set(oauthAuthorizeExpired)
					}
				})
				return
			}
			client, err := src.GetAuthorizeClientInfo(ctx, req)
			c.Post(func() {
				loading.Set(false)
				if err != nil {
					info.Set(nil)
					infoErr.Set(oauthAuthorizeError(err))
					return
				}
				cp := client
				info.Set(&cp)
			})
		}()
	}
	ui.Effect(func() {
		_ = reload.Get()
		load()
	})

	// The consent card names the account approving the request; a deep link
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

	submit := func(approve bool) {
		if !canFetch || busy.Peek() {
			return
		}
		busy.Set(true)
		actionErr.Set("")
		if isDevice {
			code := userCode
			a.runWithSudo(c, sp, func(actionCtx context.Context) error {
				if approve {
					return src.ApproveDeviceAuth(actionCtx, code)
				}
				return src.DeclineDeviceAuth(actionCtx, code)
			}, func() {
				busy.Set(false)
				if approve {
					outcome.Set(oauthAuthorizeApproved)
				} else {
					outcome.Set(oauthAuthorizeDeclined)
				}
			}, func(err error) {
				busy.Set(false)
				if isSudoRequired(err) {
					actionErr.Set(locales.SudoNotCompleted())
					return
				}
				actionErr.Set(accountQRDeviceAuthError(err))
			})
			return
		}
		go func() {
			resp, err := src.SubmitAuthorizeDecision(ctx, req, approve)
			c.Post(func() {
				busy.Set(false)
				if err != nil {
					actionErr.Set(oauthAuthorizeError(err))
					return
				}
				if target := resp.RedirectURL(req); target != "" {
					redirectURL.Set(target)
					c.OpenURL(target)
				}
				if approve {
					outcome.Set(oauthAuthorizeApproved)
				} else {
					outcome.Set(oauthAuthorizeDeclined)
				}
			})
		}()
	}

	closePage := func() {
		if a.nav.router.CanGoBack() {
			a.popRoute()
			return
		}
		a.replaceRoute(pathExplore)
	}

	page := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Height(s.Fill), s.Background(iui.Base100),
	))
	page.Children(func() {
		title := locales.AuthorizeAppTitle()
		if isDevice {
			title = locales.AccountQrDeviceAuthApprovalTitle()
		}
		a.subPageHeader(title, iui.Icon{}, nil)

		host := ui.Box().Style(s.Of(s.Grow(1), s.Width(s.Fill), s.MinHeight(0)))
		host.Children(func() {
			if !authed {
				oauthAuthorizeSignedOutView(a.openLogin)
				return
			}
			sv := iui.ScrollView(iui.ScrollOptions{Extent: 28, Color: iui.Base100}, func() {
				ui.Box().Style(s.Of(
					s.Width(s.Fill), s.MinHeight(s.Percent(100)),
					s.Align(s.Center), s.Justify(s.Center),
					s.Padding(24, 20, 36, 20),
				)).Children(func() {
					ui.Dynamic(func() {
						cur := info.Get()
						switch {
						case loading.Get() && cur == nil:
							oauthAuthorizeLoadingView()
						case cur == nil:
							oauthAuthorizeFailedView(infoErr.Get(), func() {
								reload.Set(reload.Peek() + 1)
							})
						case outcome.Get() != "":
							name := strings.TrimSpace(cur.DisplayName())
							if name == "" {
								name = locales.AuthorizeAppUnknownName()
							}
							oauthAuthorizeResolvedView(c, name, isDevice, outcome.Get(), redirectURL.Get(), closePage)
						default:
							a.oauthAuthorizeRequestBody(c, cur, userCode, busy, actionErr, wide, func() { submit(true) }, func() { submit(false) })
						}
					})
				})
			})
			sv.Style(s.Of(s.Grow(1), s.MinHeight(0)))
		})
	})
	if isDevice {
		a.sudoPromptDialog(sp)
	}
}
