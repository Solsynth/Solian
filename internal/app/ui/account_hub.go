package ui

import (
	"context"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"solian/assets"
	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf/blueprints/iui"
	"src.solsynth.dev/islandui/iuf/icons"
	s "src.solsynth.dev/islandui/iuf/style"
	"src.solsynth.dev/islandui/iuf/ui"
	"src.solsynth.dev/islandui/iuf/ui/netimage"
)

// CurrentAccountSource optionally fetches the signed-in user's account,
// credits, leveling, and badges.
type CurrentAccountSource interface {
	GetCurrentAccount(ctx context.Context) (network.CurrentAccount, error)
	GetMyCredits(ctx context.Context) (float64, error)
	GetMyLeveling(ctx context.Context) (network.AccountLeveling, error)
	GetMyBadges(ctx context.Context) ([]network.AccountBadge, error)
}

// AuthSource optionally implements Stargate's multi-step staged sign-in.
type AuthSource interface {
	CreateAuthChallenge(ctx context.Context, account, deviceID, deviceName string) (network.AuthChallenge, error)
	ListAuthFactors(ctx context.Context, challengeID string) ([]network.AuthFactor, error)
	RequestAuthFactorCode(ctx context.Context, challengeID, factorID string) error
	VerifyAuthFactor(ctx context.Context, challengeID, factorID, secret string) (network.AuthChallenge, error)
	RedeemAuthChallenge(ctx context.Context, challengeID string) (network.AuthToken, error)
}

// SessionRevokeSource optionally revokes the current bearer session on logout.
type SessionRevokeSource interface {
	RevokeCurrentSession(ctx context.Context) error
}

// AccountStatusMutationSource optionally creates, updates, or clears the
// signed-in user's custom status.
type AccountStatusMutationSource interface {
	SetAccountStatus(ctx context.Context, req network.SetAccountStatusRequest, isUpdate bool) (network.AccountStatus, error)
	DeleteAccountStatus(ctx context.Context) error
}

type loginStage uint8

const (
	loginStageAccount loginStage = iota
	loginStagePickFactor
	loginStageVerify
)

const (
	accountBannerHeight float32 = 220
	accountAvatarSize   float32 = 64
	accountAvatarRadius float32 = 32
)

// levelingStageColors matches LevelingProgressCard._stageColors in Solian.
var levelingStageColors = []s.Color{
	s.LightDark(s.Hex("#2e7d32"), s.Hex("#66bb6a")), // 1: green
	s.LightDark(s.Hex("#1976d2"), s.Hex("#42a5f5")), // 2: blue
	s.LightDark(s.Hex("#00796b"), s.Hex("#26a69a")), // 3: teal
	s.LightDark(s.Hex("#0097a7"), s.Hex("#26c6da")), // 4: cyan
	s.LightDark(s.Hex("#303f9f"), s.Hex("#5c6bc0")), // 5: indigo
	s.LightDark(s.Hex("#9e9d24"), s.Hex("#d4e157")), // 6: lime
	s.LightDark(s.Hex("#f9a825"), s.Hex("#ffee58")), // 7: yellow
	s.LightDark(s.Hex("#ff8f00"), s.Hex("#ffca28")), // 8: amber
	s.LightDark(s.Hex("#ef6c00"), s.Hex("#ffa726")), // 9: orange
	s.LightDark(s.Hex("#d84315"), s.Hex("#ff7043")), // 10: deepOrange
	s.LightDark(s.Hex("#c2185b"), s.Hex("#ec407a")), // 11: pink
	s.LightDark(s.Hex("#c62828"), s.Hex("#ef5350")), // 12: red
}

func levelingStage(level int) int {
	if level < 1 {
		return 1
	}
	stage := (level-1)/10 + 1
	if stage < 1 {
		return 1
	}
	if stage > 12 {
		return 12
	}
	return stage
}

func levelingStageColor(level int) s.Color {
	return levelingStageColors[levelingStage(level)-1]
}

func levelingStageName(stage int) string {
	switch stage {
	case 1:
		return locales.LevelingStage1()
	case 2:
		return locales.LevelingStage2()
	case 3:
		return locales.LevelingStage3()
	case 4:
		return locales.LevelingStage4()
	case 5:
		return locales.LevelingStage5()
	case 6:
		return locales.LevelingStage6()
	case 7:
		return locales.LevelingStage7()
	case 8:
		return locales.LevelingStage8()
	case 9:
		return locales.LevelingStage9()
	case 10:
		return locales.LevelingStage10()
	case 11:
		return locales.LevelingStage11()
	default:
		return locales.LevelingStage12()
	}
}

func formatCompactExp(exp int) string {
	switch {
	case exp >= 1_000_000:
		return fmt.Sprintf("%.1fM", float64(exp)/1_000_000)
	case exp >= 1_000:
		return fmt.Sprintf("%.1fK", float64(exp)/1_000)
	default:
		return strconv.Itoa(exp)
	}
}

func (a *App) fetchCurrentAccount(c *ui.Context, silent bool) {
	src, ok := a.session.Source.(CurrentAccountSource)
	if !ok {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		acc, err := src.GetCurrentAccount(ctx)
		if err != nil {
			return
		}
		c.Post(func() {
			cp := acc
			a.session.Me.Set(&cp)
			if !silent {
				showSnackbar(c, locales.SignInSucceeded(acc.DisplayName()))
			}
		})
	}()
}

func (a *App) signOut(c *ui.Context) {
	if rev, ok := a.session.Source.(SessionRevokeSource); ok && strings.TrimSpace(a.session.Token) != "" {
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			_ = rev.RevokeCurrentSession(ctx)
		}()
	}
	a.setToken("")
	a.session.Me.Set(nil)
	a.realtime.notifUnread.Set(0)
	a.realtime.chatUnread.Set(0)
	showSnackbar(c, locales.SignedOut())
}

func selectableFactors(factors []network.AuthFactor, blacklist []string) []network.AuthFactor {
	out := make([]network.AuthFactor, 0, len(factors))
	for _, f := range factors {
		if slices.Contains(blacklist, f.ID) {
			continue
		}
		out = append(out, f)
	}
	return out
}

func deviceInfo() (id, name string) {
	host, err := os.Hostname()
	if err != nil || strings.TrimSpace(host) == "" {
		host = "SolianNext Desktop"
	}
	return "soliannext-" + strings.ToLower(strings.ReplaceAll(host, " ", "-")), host
}

// loginPage renders Solian's standalone LoginScreen (pushed from the
// unauthorized Account page or after account creation).
func (a *App) loginPage(wide func() bool) {
	ctx, cancel := context.WithCancel(context.Background())
	ui.OnCleanup(cancel)

	page := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Height(s.Fill), s.Background(iui.Base100),
	))
	page.Children(func() {
		a.subPageHeader(locales.LoginTitle(), iui.GlyphIcon(icons.MaterialLogin), nil)
		a.loginContent(ctx)
	})
}

// accountHubPageMode renders the account hub; embedded is true when the hub
// is the left sidebar of the wide nested account shell.
func (a *App) accountHubPageMode(wide func() bool, embedded bool) {
	c := ui.Current()
	scroll := ui.NewScrollState()
	a.observeBottomNavScroll(scroll)
	ctx, cancel := context.WithCancel(context.Background())
	ui.OnCleanup(cancel)

	signedIn := func() bool {
		return a.session.Me.Peek() != nil || strings.TrimSpace(a.session.Token) != ""
	}

	_, hasAccountSrc := a.session.Source.(AccountSource)
	levelSig := ui.NewSignalFunc[*network.AccountLeveling](nil, nil)
	statusSig := ui.NewSignalFunc[*network.AccountStatus](nil, nil)
	statusLoading := ui.NewSignal(signedIn() && hasAccountSrc)
	statusErr := ui.NewSignal("")
	activitiesSig := ui.NewSignalFunc([]network.AccountPresenceActivity(nil), nil)
	checkInSig := ui.NewSignalFunc[*network.CheckInResult](nil, nil)
	checkInErrSig := ui.NewSignal("")
	countdownsSig := ui.NewSignalFunc[[]network.EventCountdownItem](nil, nil)

	statusDialogOpen := ui.NewSignal(false)
	statusDetailOpen := ui.NewSignalFunc[*network.AccountStatus](nil, nil)
	checkInDialogOpen := ui.NewSignal(false)
	clock := ui.NewSignal(c.Now())
	if _, hasPresence := a.session.Source.(AccountPresenceSource); hasPresence {
		clock = startPresenceClock(c, ctx)
	}

	loadPresence := func(identifier string) {
		src, ok := a.session.Source.(AccountPresenceSource)
		if !ok || strings.TrimSpace(identifier) == "" {
			return
		}
		go func() {
			list, err := src.ListAccountPresenceActivities(ctx, identifier)
			if err != nil {
				return
			}
			if list == nil {
				list = []network.AccountPresenceActivity{}
			}
			c.Post(func() { activitiesSig.Set(list) })
		}()
	}

	loadStatus := func(name string) {
		src, ok := a.session.Source.(AccountSource)
		if !ok {
			c.Post(func() { statusLoading.Set(false) })
			return
		}
		go func() {
			st, err := src.GetAccountStatus(ctx, name)
			c.Post(func() {
				statusLoading.Set(false)
				if err != nil {
					statusErr.Set(err.Error())
					return
				}
				statusErr.Set("")
				cp := st
				statusSig.Set(&cp)
			})
		}()
	}

	loadCheckInCard := func() {
		ds, ok := a.session.Source.(DashboardSource)
		if !ok {
			return
		}
		go func() {
			res, err := ds.GetCheckInResultToday(ctx)
			c.Post(func() {
				if err != nil {
					checkInErrSig.Set(err.Error())
					return
				}
				checkInErrSig.Set("")
				checkInSig.Set(res)
			})
		}()
	}

	if signedIn() {
		if src, ok := a.session.Source.(CurrentAccountSource); ok {
			go func() {
				acc, err := src.GetCurrentAccount(ctx)
				if err == nil && acc.Name != "" {
					c.Post(func() {
						cp := acc
						a.session.Me.Set(&cp)
					})
					loadStatus(acc.Name)
					loadPresence(acc.Name)
				} else {
					if me := a.session.Me.Peek(); me != nil && me.Name != "" {
						loadStatus(me.Name)
						loadPresence(me.Name)
					} else {
						c.Post(func() { statusLoading.Set(false) })
					}
				}
			}()
			go func() {
				if lv, err := src.GetMyLeveling(ctx); err == nil {
					c.Post(func() {
						cp := lv
						levelSig.Set(&cp)
					})
				}
			}()
		} else if me := a.session.Me.Peek(); me != nil && me.Name != "" {
			loadStatus(me.Name)
			loadPresence(me.Name)
		}

		if ds, ok := a.session.Source.(DashboardSource); ok {
			loadCheckInCard()
			go func() {
				if items, err := ds.ListEventCountdowns(ctx, true); err == nil {
					c.Post(func() { countdownsSig.Set(items) })
				}
			}()
			go func() {
				if n, err := ds.GetNotificationUnreadCount(ctx); err == nil {
					if n < 0 {
						n = 0
					}
					c.Post(func() {
						if signedIn() {
							a.realtime.notifUnread.Set(n)
						}
					})
				}
			}()
		}
	}

	// Status Creation Sheet (matching AccountStatusCreationSheet).
	a.accountStatusSheet(c, ctx, statusDialogOpen, statusSig)
	statusActivityDetailsDialog(statusDetailOpen)
	a.checkInDialog(c, checkInDialogOpen, loadCheckInCard)

	page := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Height(s.Fill), s.Background(iui.Base100),
	))
	page.Children(func() {
		ui.Dynamic(func() {
			me := a.session.Me.Get()
			if me == nil && strings.TrimSpace(a.session.Token) == "" {
				a.unauthorizedAccountView(scroll)
				return
			}

			bgURL := network.CurrentAccountBackgroundURL(a.session.Server, me)
			if bgURL == "" {
				a.subPageHeaderMode(locales.NavAccount(), iui.GlyphIcon(icons.MaterialPerson), nil, !embedded)
			}

			sv := iui.ScrollView(iui.ScrollOptions{State: scroll, Extent: 28, Color: iui.Base100}, func() {
				ui.Box().Style(s.Of(
					s.Width(s.Fill), s.Align(s.Center),
				)).Children(func() {
					ui.Column().Style(s.Of(
						s.Width(s.Fill), s.MaxWidth(640), s.Gap(12),
						s.PaddingBottom(36+a.bottomNavClearance(c)),
					)).Children(func() {
						// 1. _AccountHeader (artwork banner + overlapping avatar, or inline identity).
						a.accountHeaderSection(me, bgURL)

						// 2. Cards and GroupedList sections (horizontal padding 12).
						ui.Column().Style(s.Of(
							s.Width(s.Fill), s.Padding(8, 12, 0, 12), s.Gap(12),
						)).Children(func() {
							// Unactivated account alert card.
							if me != nil && me.ID != "" && me.ActivatedAt == nil {
								a.accountUnactivatedCard(c)
							}

							// Status & Activity card.
							ui.Column().Style(s.Of(
								s.Width(s.Fill), s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
								s.Overflow(s.Clip),
							)).Children(func() {
								ui.Dynamic(func() {
									st := statusSig.Get()
									a.accountStatusCreationView(
										st, statusLoading.Get(), statusErr.Get(), c.Now(), c.Locale(),
										func() { statusDialogOpen.Set(true) },
										func(sc *network.AccountStatus) {
											if sc != nil {
												cp := *sc
												statusDetailOpen.Set(&cp)
											}
										},
									)
								})
								presenceCompactView(a.session.Server, activitiesSig, clock, 4, 16, 8, 16, nil)
							})

							// Daily Check-In card.
							a.accountCheckInCard(c, checkInSig, checkInErrSig, func() { checkInDialogOpen.Set(true) })

							// Upcoming Event Countdown card.
							a.accountCountdownCard(countdownsSig)

							// Leveling Progress card.
							a.accountLevelingCard(me, levelSig)

							// Grouped List Section 1: Account features.
							ui.Dynamic(func() {
								unread := a.realtime.notifUnread.Get()
								iui.GroupedList([]iui.GroupedListItem{
									{
										Icon:    iui.GlyphIcon(icons.MaterialNotifications),
										Title:   locales.NotificationsTitle(),
										Badge:   unread,
										OnClick: a.openNotifications,
									},
									{
										Icon:    iui.GlyphIcon(icons.MaterialWorkspacePremium),
										Title:   locales.AccountProgress(),
										OnClick: a.openProgress,
									},
									{
										Icon:    iui.GlyphIcon(icons.MaterialTrendingUp),
										Title:   locales.AccountLeveling(),
										OnClick: a.openLeveling,
									},
									{
										Icon:    iui.FilledGlyphIcon(icons.MaterialStar),
										Title:   locales.SocialCreditsTitle(),
										OnClick: a.openCredits,
									},
									{
										Icon:    iui.GlyphIcon(icons.MaterialStorefront),
										Title:   locales.AccountStore(),
										OnClick: a.openStore,
									},
									{
										Icon:    iui.GlyphIcon(icons.MaterialCloud),
										Title:   locales.Drive(),
										OnClick: a.openDrive,
									},
									{
										Icon:    iui.GlyphIcon(icons.MaterialQrCode2),
										Title:   locales.AccountQrCodeTitle(),
										OnClick: a.openAccountQR,
									},
									{
										Icon:    iui.GlyphIcon(icons.MaterialGroup),
										Title:   locales.AccountRelationships(),
										OnClick: a.openRelationships,
									},
									{
										Icon:    iui.GlyphIcon(icons.MaterialStickyNote2),
										Title:   locales.AccountStickers(),
										OnClick: a.openStickerMarketplace,
									},
									{
										Icon:    iui.GlyphIcon(icons.MaterialPodcasts),
										Title:   locales.AccountPulsar(),
										OnClick: a.openPulsarManage,
									},
								})
							})

							// Grouped List Section 2: Settings & About.
							iui.GroupedList([]iui.GroupedListItem{
								{
									Icon:    iui.GlyphIcon(icons.MaterialSettings),
									Title:   locales.AccountAppSettings(),
									OnClick: a.openSettings,
								},
								{
									Icon:    iui.GlyphIcon(icons.MaterialManageAccounts),
									Title:   locales.AccountSettings(),
									OnClick: a.openAccountSettings,
								},
								{
									Icon:    iui.GlyphIcon(icons.MaterialInfo),
									Title:   locales.AboutTitle(),
									OnClick: a.openAbout,
								},
							})

							// Grouped List Section 3: Logout.
							iui.GroupedList([]iui.GroupedListItem{
								{
									Icon:    iui.GlyphIcon(icons.MaterialLogout),
									Title:   locales.SignOut(),
									Danger:  true,
									OnClick: func() { a.signOut(c) },
								},
							})
						})
					})
				})
			})
			sv.Style(s.Of(s.Grow(1), s.MinHeight(0)))
		})

		// The artwork header replaces the top bar; narrow screens still need
		// the page's leading back/drawer control floating over it.
		ui.Show(func() bool {
			me := a.session.Me.Get()
			return network.CurrentAccountBackgroundURL(a.session.Server, me) != "" &&
				c.Size().Get().Width < wideBreakpoint
		}, func() {
			canPop := func() bool { return a.nav.Router.CanGoBack() }
			navBtn := func(label string, icon iui.Icon, onClick func()) {
				btn := ui.ButtonBase().Label(label).Tooltip(label).
					TooltipPlacement(ui.Placement{Side: ui.SideBottom, Align: s.Center, Offset: 6}).
					Style(s.Of(
						s.Position(s.Absolute), s.Left(12), s.Top(12), s.ZIndex(50),
						s.Width(48), s.Height(48), s.Radius(24),
						s.Align(s.Center), s.Justify(s.Center),
						s.Background(iui.FrameBg), s.TextColor(iui.BaseContent),
						s.Shadow(pillShadow),
						s.Hover(s.Background(iui.PillBg)),
						headerMotion,
					))
				btn.OnClick(onClick)
				btn.Children(func() {
					icon.Element(22).Style(s.Of(s.Width(22), s.Height(22), s.TextColor(iui.BaseContent)))
				})
			}
			ui.Show(canPop, func() {
				navBtn(locales.Back(), iui.GlyphIcon(icons.MaterialArrowBack), a.popRoute)
			})
			ui.Show(func() bool { return !canPop() }, func() {
				navBtn(locales.OpenNavigation(), iui.GlyphIcon(icons.MaterialMenu), a.toggleMenu)
			})
		})
	})
}

// unauthorizedAccountView is a 1:1 port of Solian's _UnauthorizedAccountScreen
// (lib/accounts/account_screen.dart).
func (a *App) unauthorizedAccountView(scroll *ui.ScrollState) {
	a.subPageHeader(locales.NavAccount(), iui.GlyphIcon(icons.MaterialPerson), nil)

	c := ui.Current()
	sv := iui.ScrollView(iui.ScrollOptions{State: scroll, Extent: 28, Color: iui.Base100}, func() {
		ui.Box().Style(s.Of(
			s.Width(s.Fill), s.MinHeight(s.Percent(100)),
			s.Align(s.Center), s.Justify(s.Center),
			s.Padding(24, 24, 24+a.bottomNavClearance(c), 24),
		)).Children(func() {
			ui.Column().Style(s.Of(
				s.Width(s.Fill), s.MaxWidth(360), s.Gap(8), s.Align(s.Stretch),
			)).Children(func() {
				// Create Account Card.
				unauthActionCard(
					iui.GlyphIcon(icons.MaterialPersonAdd),
					locales.CreateAccount(),
					locales.CreateAccountDescription(),
					a.openCreateAccount,
				)

				// Login Card.
				unauthActionCard(
					iui.GlyphIcon(icons.MaterialLogin),
					locales.LoginTitle(),
					locales.LoginDescription(),
					a.openLogin,
				)

				// Footer icon buttons (About, App Settings).
				ui.Row().Style(s.Of(
					s.Direction(s.Horizontal), s.Width(s.Fill),
					s.Justify(s.Center), s.Align(s.Center), s.Gap(8), s.PaddingTop(4),
				)).Children(func() {
					unauthFooterIcon(locales.AboutTitle(), iui.GlyphIcon(icons.MaterialInfo), a.openAbout)
					unauthFooterIcon(locales.AccountAppSettings(), iui.GlyphIcon(icons.MaterialSettings), a.openSettings)
				})
			})
		})
	})
	sv.Style(s.Of(s.Grow(1), s.MinHeight(0)))
}

func unauthActionCard(icon iui.Icon, title, description string, onClick func()) {
	btn := ui.ButtonBase().Label(title).Style(s.Of(
		s.Direction(s.Vertical), s.Width(s.Fill),
		s.Padding(20, 18), s.Gap(8), s.Align(s.Center),
		s.Radius(iui.RadiusCard), s.Background(iui.CardBg),

		s.Hover(s.Background(iui.CardBgHover)),
		s.Pressed(s.Background(iui.Base300)),
		cardMotion,
	))
	if onClick != nil {
		btn.OnClick(onClick)
	}
	btn.Children(func() {
		ui.Box().Style(s.Of(
			s.Width(56), s.Height(56), s.Radius(28),
			s.Background(iui.PrimarySoft),
			s.Align(s.Center), s.Justify(s.Center),
		)).Children(func() {
			icon.Element(28).Style(s.Of(s.Width(28), s.Height(28), s.TextColor(iui.Primary)))
		})
		ui.Text(title).Style(s.Of(
			s.PaddingTop(2),
			s.Font(iui.FontSans), s.FontSize(15.5), s.FontWeight(s.Bold),
			s.TextColor(iui.BaseContent), s.TextAlign(s.Center),
		))
		ui.Text(description).Style(s.Of(
			s.Font(iui.FontSans), s.FontSize(13), s.LineHeight(1.45),
			s.TextColor(iui.Dim), s.TextAlign(s.Center),
		))
	})
}

func unauthFooterIcon(tooltip string, icon iui.Icon, onClick func()) {
	btn := ui.ButtonBase().Label(tooltip).Tooltip(tooltip).Style(s.Of(
		s.Width(36), s.Height(36), s.Radius(18),
		s.Align(s.Center), s.Justify(s.Center),
		s.Background(s.Transparent), s.TextColor(iui.Dim),
		s.Hover(s.Background(iui.PillBg), s.TextColor(iui.BaseContent)),
		cardMotion,
	))
	if onClick != nil {
		btn.OnClick(onClick)
	}
	btn.Children(func() {
		icon.Element(18).Style(s.Of(s.Width(18), s.Height(18)))
	})
}

func (a *App) accountHeaderSection(me *network.CurrentAccount, bgURL string) {
	displayName := locales.SampleAccountName()
	handle := ""
	bio := ""
	avatarURL := network.CurrentAccountPictureURL(a.session.Server, me)
	if me != nil {
		displayName = me.DisplayName()
		handle = me.Name
		if me.Profile != nil {
			bio = strings.TrimSpace(me.Profile.Bio)
		}
	}
	if bio == "" {
		bio = locales.AccountDescriptionNone()
	}

	onAvatarTap := func() {
		if handle != "" {
			a.openAccount(handle)
		}
	}

	renderAvatar := func() {
		btn := ui.ButtonBase().Label(displayName).Style(s.Of(
			s.Width(accountAvatarSize), s.Height(accountAvatarSize), s.Radius(accountAvatarRadius),
			s.Shadow(s.BoxShadow{Y: 4, Blur: 14, Color: s.RGBA(0, 0, 0, 0.18)}),
			s.NoShrink(true),
		))
		btn.OnClick(onAvatarTap)
		btn.Children(func() {
			dashCircleAvatar(displayName, avatarURL, accountAvatarSize)
		})
	}

	renderIdentity := func() {
		ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
			accountNameForCurrent(me, displayName, s.Of(
				s.Font(iui.FontSans), s.FontSize(22), s.FontWeight(s.Bold),
				s.LineHeight(1.15), s.TextColor(iui.BaseContent), s.SingleLine(true),
			))
			if handle != "" {
				ui.Text("@" + handle).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(13), s.TextColor(iui.Dim), s.SingleLine(true),
				))
			}
			ui.Text(bio).Style(s.Of(
				s.PaddingTop(4),
				s.Font(iui.FontSans), s.FontSize(13.5), s.LineHeight(1.4),
				s.TextColor(iui.Dim), s.MaxLines(2),
			))
		})
	}

	// No artwork: inline avatar + identity block, matching _AccountHeader.
	if bgURL == "" {
		ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Width(s.Fill),
			s.Padding(12, 24, 12, 24), s.Align(s.Start), s.Gap(16),
		)).Children(func() {
			renderAvatar()
			renderIdentity()
		})
		return
	}

	// With artwork: 220px banner with straddling 64px avatar.
	ui.Column().Style(s.Of(s.Width(s.Fill))).Children(func() {
		ui.Box().Style(s.Of(
			s.Position(s.Relative), s.Width(s.Fill), s.Height(accountBannerHeight),
		)).Children(func() {
			src := netimage.Load(bgURL, netimage.Options{MaxSide: 1200})
			ui.Box().Style(s.Of(
				s.Width(s.Fill), s.Height(accountBannerHeight),
				s.Background(iui.CardBg), s.Overflow(s.Clip),
				s.Radius(0, 0, iui.RadiusCard, iui.RadiusCard),
			)).Children(func() {
				ui.Dynamic(func() {
					if v := src.Get(); v != nil {
						if bm, ok := v.(*ui.Bitmap); ok && bm != nil {
							ui.Image(bm).Fit(ui.Cover).Style(s.Of(s.Width(s.Fill), s.Height(accountBannerHeight)))
						}
					}
				})
			})
			ui.Box().Style(s.Of(
				s.Position(s.Absolute), s.Left(24), s.Bottom(-accountAvatarRadius), s.ZIndex(2),
			)).Children(renderAvatar)
		})
		ui.Box().Style(s.Of(
			s.Width(s.Fill), s.Padding(accountAvatarRadius+12, 24, 0, 24),
		)).Children(renderIdentity)
	})
}

func (a *App) accountUnactivatedCard(c *ui.Context) {
	ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Padding(16, 24), s.Gap(6),
		s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
	)).Children(func() {
		iui.GlyphIcon(icons.MaterialWarning).Element(40).Style(s.Of(s.Width(40), s.Height(40), s.TextColor(iui.Warning)))
		ui.Text(locales.AccountActivationAlert()).Style(s.Of(
			s.Font(iui.FontSans), s.FontSize(16), s.FontWeight(s.Bold), s.TextColor(iui.BaseContent),
		))
		ui.Text(locales.AccountActivationAlertHint()).Style(s.Of(
			s.Font(iui.FontSans), s.FontSize(13.5), s.LineHeight(1.45), s.TextColor(iui.Dim),
		))
		btn := ui.ButtonBase().Label(locales.AccountActivationRequirements()).Style(s.Of(
			s.MarginTop(10), s.Width(s.Fill), s.MinHeight(40),
			s.Align(s.Center), s.Justify(s.Center),
			s.Radius(iui.RadiusCapsule),
			s.Background(s.Transparent), s.TextColor(iui.Primary),
			s.Font(iui.FontSans), s.FontSize(13.5), s.FontWeight(s.Semibold),
			s.Hover(s.Background(iui.PrimarySoft)),
			cardMotion,
		))
		btn.OnClick(a.openActivation)
		btn.Children(func() {
			ui.Text(locales.AccountActivationRequirements())
		})
	})
}

func (a *App) accountCheckInCard(
	c *ui.Context,
	checkInSig *ui.Signal[*network.CheckInResult],
	errSig *ui.Signal[string],
	onOpen func(),
) {
	ui.Dynamic(func() {
		result := checkInSig.Get()
		errMsg := errSig.Get()

		var bm *ui.Bitmap
		var title, body string

		switch {
		case result != nil:
			bm = assets.CheckInStamp(result.Level)
			title = checkInLevelTitle(result.Level)
			if result.FortuneReport != nil && strings.TrimSpace(result.FortuneReport.Summary) != "" {
				body = result.FortuneReport.Summary
			} else if result.FortuneReport != nil && strings.TrimSpace(result.FortuneReport.Poem) != "" {
				body = result.FortuneReport.Poem
			} else {
				body = locales.CheckInReportPending()
			}
		case errMsg != "":
			bm = assets.ConfuseSticker()
			title = locales.SomethingWentWrong()
			body = errMsg
		default:
			bm = assets.ConfuseSticker()
			title = locales.CheckInNone()
			body = locales.CheckInNoneHint()
		}

		dashCard(nil, func() {
			ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Width(s.Fill),
				s.Padding(12), s.Align(s.Center), s.Gap(12),
			)).Children(func() {
				if bm != nil {
					ui.Image(bm).Fit(ui.Contain).Style(s.Of(s.Width(60), s.Height(60), s.NoShrink(true)))
				}
				ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
					ui.Text(title).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(14.5), s.FontWeight(s.Bold),
						s.TextColor(iui.BaseContent), s.SingleLine(true),
					))
					ui.Text(body).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(12.5), s.LineHeight(1.35),
						s.TextColor(iui.Dim), s.MaxLines(2),
					))
				})
				ui.Row().Style(s.Of(
					s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4), s.NoShrink(true),
				)).Children(func() {
					checkBtn := ui.ButtonBase().Label(locales.CheckIn()).Tooltip(locales.CheckIn()).Style(s.Of(
						s.Width(40), s.Height(40), s.Radius(20),
						s.Align(s.Center), s.Justify(s.Center),
						s.Background(iui.RailActiveBg), s.TextColor(iui.RailActiveInk),
						s.Hover(s.Background(iui.PillBg)),
						cardMotion,
					))
					checkBtn.OnClick(onOpen)
					checkBtn.Children(func() {
						iui.GlyphIcon(icons.MaterialTempleBuddhist).Element(20).Style(s.Of(
							s.Width(20), s.Height(20), s.TextColor(iui.RailActiveInk),
						))
					})

					calBtn := ui.ButtonBase().Label(locales.EventCalendar()).Tooltip(locales.EventCalendar()).Style(s.Of(
						s.Width(36), s.Height(36), s.Radius(18),
						s.Align(s.Center), s.Justify(s.Center),
						s.Hover(s.Background(iui.PillBg)),
						cardMotion,
					))
					calBtn.OnClick(func() {
						a.openCalendar("me")
					})
					calBtn.Children(func() {
						iui.GlyphIcon(icons.MaterialEvent).Element(20).Style(s.Of(s.Width(20), s.Height(20), s.TextColor(iui.BaseContent)))
					})
				})
			})
		})
	})
}

func (a *App) accountCountdownCard(countdownsSig *ui.Signal[[]network.EventCountdownItem]) {
	ui.Dynamic(func() {
		items := countdownsSig.Get()
		icon := iui.GlyphIcon(icons.MaterialCalendarToday)
		title := locales.EventCalendar()
		subtitle := locales.CountdownEmpty()
		trailingText := ""
		ongoing := false

		if len(items) > 0 {
			it := items[0]
			if it.EventType == network.EventCountdownUserEvent {
				icon = iui.GlyphIcon(icons.MaterialEvent)
			} else {
				icon = iui.GlyphIcon(icons.MaterialCelebration)
			}
			title = it.Title
			subtitle = it.StartTime.Local().Format("Jan 2")
			if it.IsOngoing {
				ongoing = true
				trailingText = locales.CountdownOngoing()
			} else {
				rem := time.Until(it.StartTime)
				if rem < 0 {
					rem = 0
				}
				days := int(rem.Hours()) / 24
				hours := int(rem.Hours()) % 24
				if days > 0 {
					trailingText = fmt.Sprintf("%dd %dh", days, hours)
				} else {
					trailingText = fmt.Sprintf("%dh %dm", hours, int(rem.Minutes())%60)
				}
			}
		}

		dashCard(func() {
			a.openCalendar("me")
		}, func() {
			ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Width(s.Fill),
				s.Padding(12, 16), s.Align(s.Center), s.Gap(12),
			)).Children(func() {
				ui.Box().Style(s.Of(
					s.Width(36), s.Height(36), s.Radius(10), s.NoShrink(true),
					s.Background(iui.PrimarySoft), s.Align(s.Center), s.Justify(s.Center),
				)).Children(func() {
					icon.Element(18).Style(s.Of(s.Width(18), s.Height(18), s.TextColor(iui.Primary)))
				})
				ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
					ui.Text(title).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(14), s.FontWeight(s.Semibold),
						s.TextColor(iui.BaseContent), s.SingleLine(true),
					))
					ui.Text(subtitle).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim), s.SingleLine(true),
					))
				})
				if trailingText != "" {
					pillBg := iui.PillBg
					pillInk := iui.Primary
					if ongoing {
						pillBg = iui.RailActiveBg
						pillInk = iui.RailActiveInk
					}
					ui.Box().Style(s.Of(
						s.Padding(3, 8), s.Radius(iui.RadiusCapsule), s.Background(pillBg), s.NoShrink(true),
					)).Children(func() {
						ui.Text(trailingText).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(11.5), s.FontWeight(s.Bold), s.TextColor(pillInk),
						))
					})
				}
				iui.GlyphIcon(icons.MaterialChevronRight).Element(18).Style(s.Of(s.Width(18), s.Height(18), s.TextColor(iui.Faint), s.NoShrink(true)))
			})
		})
	})
}

func (a *App) accountLevelingCard(me *network.CurrentAccount, levelSig *ui.Signal[*network.AccountLeveling]) {
	ui.Dynamic(func() {
		level := 1
		exp := 0
		progress := 0.0
		if me != nil && me.Profile != nil && (me.Profile.Level > 0 || me.Profile.Experience > 0) {
			level = me.Profile.Level
			exp = me.Profile.Experience
			progress = me.Profile.LevelingProgress
		} else if lv := levelSig.Get(); lv != nil {
			if lv.Level > 0 {
				level = lv.Level
			}
			exp = int(lv.XP)
		}
		if progress < 0 {
			progress = 0
		}
		if progress > 1 {
			progress = 1
		}
		stage := levelingStage(level)
		stageColor := levelingStageColor(level)

		ui.Column().Style(s.Of(
			s.Width(s.Fill), s.Padding(12, 16), s.Gap(8),
			s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
		)).Children(func() {
			ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Width(s.Fill),
				s.Align(s.Center), s.Justify(s.SpaceBetween),
			)).Children(func() {
				ui.Text(locales.LevelingProgressLevel(level)).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(14), s.FontWeight(s.Bold), s.TextColor(stageColor),
				))
				ui.Text(levelingStageName(stage)).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(stageColor.Alpha(0.75)),
				))
			})
			ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(12),
			)).Children(func() {
				ui.Box().Style(s.Of(
					s.Grow(1), s.Height(6), s.Radius(3), s.Background(iui.Base300), s.Overflow(s.Clip),
				)).Children(func() {
					ui.Box().Style(s.Of(
						s.Height(6), s.Radius(3), s.Background(stageColor),
						s.Width(s.Percent(float32(progress*100))),
						authProgressMotion,
					))
				})
				ui.Text(formatCompactExp(exp)).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim), s.NoShrink(true),
				))
			})
		})
	})
}
