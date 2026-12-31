package app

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
	src, ok := a.source.(CurrentAccountSource)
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
			a.me.Set(&cp)
			if !silent {
				showSnackbar(c, locales.SignInSucceeded(acc.DisplayName()))
			}
		})
	}()
}

func (a *App) signOut(c *ui.Context) {
	if rev, ok := a.source.(SessionRevokeSource); ok && strings.TrimSpace(a.token) != "" {
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			_ = rev.RevokeCurrentSession(ctx)
		}()
	}
	a.setToken("")
	a.me.Set(nil)
	a.notifUnread.Set(0)
	a.chatUnread.Set(0)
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
		a.subPageHeader(locales.LoginTitle(), iui.LoginIcon, nil)
		a.loginContent(ctx)
	})
}

// accountHubPage renders Solian's AccountScreen 1:1
// (lib/accounts/account_screen.dart): _UnauthorizedAccountScreen when signed
// out, and AccountFeatureWidget when signed in.
func (a *App) accountHubPage(wide func() bool) {
	c := ui.Current()
	scroll := ui.NewScrollState()
	a.observeBottomNavScroll(scroll)
	ctx, cancel := context.WithCancel(context.Background())
	ui.OnCleanup(cancel)

	levelSig := ui.NewSignalFunc[*network.AccountLeveling](nil, nil)
	statusSig := ui.NewSignalFunc[*network.AccountStatus](nil, nil)
	checkInSig := ui.NewSignalFunc[*network.CheckInResult](nil, nil)
	checkInErrSig := ui.NewSignal("")
	checkingInSig := ui.NewSignal(false)
	countdownsSig := ui.NewSignalFunc[[]network.EventCountdownItem](nil, nil)

	statusDialogOpen := ui.NewSignal(false)
	qrDialogOpen := ui.NewSignal(false)
	oracleDialogOpen := ui.NewSignal(false)

	signedIn := func() bool {
		return a.me.Peek() != nil || strings.TrimSpace(a.token) != ""
	}

	if signedIn() {
		if src, ok := a.source.(CurrentAccountSource); ok {
			go func() {
				if acc, err := src.GetCurrentAccount(ctx); err == nil && acc.Name != "" {
					c.Post(func() {
						cp := acc
						a.me.Set(&cp)
					})
					if as, ok := a.source.(AccountSource); ok {
						if st, err := as.GetAccountStatus(ctx, acc.Name); err == nil {
							c.Post(func() {
								cp := st
								statusSig.Set(&cp)
							})
						}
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
		} else if me := a.me.Peek(); me != nil && me.Name != "" {
			if as, ok := a.source.(AccountSource); ok {
				go func() {
					if st, err := as.GetAccountStatus(ctx, me.Name); err == nil {
						c.Post(func() {
							cp := st
							statusSig.Set(&cp)
						})
					}
				}()
			}
		}

		if ds, ok := a.source.(DashboardSource); ok {
			go func() {
				res, err := ds.GetCheckInResultToday(ctx)
				c.Post(func() {
					if err != nil {
						checkInErrSig.Set(err.Error())
						return
					}
					checkInSig.Set(res)
				})
			}()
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
							a.notifUnread.Set(n)
						}
					})
				}
			}()
		}
	}

	performCheckIn := func() {
		ds, ok := a.source.(DashboardSource)
		if !ok || checkingInSig.Peek() {
			return
		}
		checkingInSig.Set(true)
		checkInErrSig.Set("")
		go func() {
			res, err := ds.CheckIn(ctx)
			c.Post(func() {
				checkingInSig.Set(false)
				if err != nil {
					checkInErrSig.Set(err.Error())
					showSnackbar(c, err.Error())
					return
				}
				checkInSig.Set(res)
				oracleDialogOpen.Set(true)
			})
		}()
	}

	// Status Creation Dialog (matching AccountStatusCreationSheet).
	a.accountStatusDialog(ctx, statusDialogOpen, statusSig)

	// QR / Profile Link Dialog.
	iui.Dialog(qrDialogOpen, iui.DialogOptions{
		Title:      locales.AccountQrCode(),
		CloseLabel: locales.Close(),
		MaxWidth:   380,
		MaxHeight:  380,
	}, func() {
		me := a.me.Get()
		handle := ""
		displayName := locales.SampleAccountName()
		if me != nil {
			handle = me.Name
			displayName = me.DisplayName()
		}
		profileURL := network.AccountWebURL(handle)
		ui.Column().Style(s.Of(
			s.Width(s.Fill), s.Padding(24), s.Gap(16), s.Align(s.Center),
		)).Children(func() {
			dashCircleAvatar(displayName, network.CurrentAccountPictureURL(a.server, me), 64)
			ui.Column().Style(s.Of(s.Align(s.Center), s.Gap(2))).Children(func() {
				accountNameForCurrent(me, displayName, s.Of(
					s.Font(iui.FontSans), s.FontSize(18), s.FontWeight(s.Bold), s.TextColor(iui.BaseContent),
				))
				if handle != "" {
					ui.Text("@" + handle).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(13), s.TextColor(iui.Dim),
					))
				}
			})
			ui.Box().Style(s.Of(
				s.Width(s.Fill), s.Padding(10, 14), s.Radius(iui.RadiusControl),
				s.Background(iui.CardBg), s.Align(s.Center),
			)).Children(func() {
				ui.Text(profileURL).Style(s.Of(
					s.Font(iui.FontMono), s.FontSize(12), s.TextColor(iui.Dim), s.SingleLine(true),
				))
			})
			ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Gap(8))).Children(func() {
				iui.PillButton(locales.CopyLink(), iui.CopyIcon, iui.ButtonOptions{
					Size: iui.SizeSmall,
					OnClick: func() {
						c.WriteClipboard(profileURL)
						showSnackbar(c, locales.LinkCopied())
					},
				})
				iui.PillButton(locales.OpenInBrowser(), iui.ExternalIcon, iui.ButtonOptions{
					Size: iui.SizeSmall,
					OnClick: func() {
						c.OpenURL(profileURL)
					},
				})
			})
		})
	})

	// Check-In Oracle Dialog.
	iui.Dialog(oracleDialogOpen, iui.DialogOptions{
		Title:      locales.CheckIn(),
		CloseLabel: locales.Close(),
		MaxWidth:   440,
		MaxHeight:  520,
	}, func() {
		res := checkInSig.Get()
		if res == nil {
			return
		}
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(20), s.Gap(12), s.Align(s.Center))).Children(func() {
			if bm := assets.CheckInStamp(res.Level); bm != nil {
				ui.Image(bm).Fit(ui.Contain).Style(s.Of(s.Width(80), s.Height(80)))
			}
			ui.Text(checkInLevelTitle(res.Level)).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(20), s.FontWeight(s.Bold), s.TextColor(iui.BaseContent),
			))
			if res.FortuneReport != nil {
				if p := strings.TrimSpace(res.FortuneReport.Poem); p != "" {
					ui.Text(p).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(14), s.LineHeight(1.6),
						s.TextColor(iui.Primary), s.TextAlign(s.Center),
					))
				}
				if sum := strings.TrimSpace(res.FortuneReport.Summary); sum != "" {
					ui.Text(sum).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(13.5), s.LineHeight(1.5),
						s.TextColor(iui.Dim), s.TextAlign(s.Center),
					))
				}
			}
		})
	})

	page := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Height(s.Fill), s.Background(iui.Base100),
	))
	page.Children(func() {
		ui.Dynamic(func() {
			me := a.me.Get()
			if me == nil && strings.TrimSpace(a.token) == "" {
				a.unauthorizedAccountView(scroll)
				return
			}

			bgURL := network.CurrentAccountBackgroundURL(a.server, me)
			if bgURL == "" {
				a.subPageHeader(locales.NavAccount(), iui.UserIcon, nil)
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

						// 2. Cards and SegmentedListSections (horizontal padding 12).
						ui.Column().Style(s.Of(
							s.Width(s.Fill), s.Padding(8, 12, 0, 12), s.Gap(12),
						)).Children(func() {
							// Unactivated account alert card.
							if me != nil && me.ID != "" && me.ActivatedAt == nil {
								a.accountUnactivatedCard(c)
							}

							// Status & Activity card.
							a.accountStatusCard(statusSig, func() { statusDialogOpen.Set(true) })

							// Daily Check-In card.
							a.accountCheckInCard(c, checkInSig, checkInErrSig, checkingInSig, performCheckIn, func() {
								oracleDialogOpen.Set(true)
							})

							// Upcoming Event Countdown card.
							a.accountCountdownCard(countdownsSig)

							// Leveling Progress card.
							a.accountLevelingCard(me, levelSig)

							// Segmented List Section 1: Account features.
							ui.Dynamic(func() {
								unread := a.notifUnread.Get()
								iui.SegmentedList([]iui.SegmentedListItem{
									{
										Icon:    iui.NotificationsIcon,
										Title:   locales.NotificationsTitle(),
										Badge:   unread,
										OnClick: a.openNotifications,
									},
									{
										Icon:  iui.WorkspacePremiumIcon,
										Title: locales.AccountProgress(),
										OnClick: func() {
											showSnackbar(c, locales.ComingSoon(locales.AccountProgress()))
										},
									},
									{
										Icon:  iui.TrendingUpIcon,
										Title: locales.AccountLeveling(),
										OnClick: func() {
											showSnackbar(c, locales.ComingSoon(locales.AccountLeveling()))
										},
									},
									{
										Icon:  iui.StorefrontIcon,
										Title: locales.AccountStore(),
										OnClick: func() {
											showSnackbar(c, locales.ComingSoon(locales.AccountStore()))
										},
									},
									{
										Icon:  iui.QRCodeIcon,
										Title: locales.AccountQrCode(),
										OnClick: func() {
											qrDialogOpen.Set(true)
										},
									},
									{
										Icon:  iui.UsersIcon,
										Title: locales.AccountRelationships(),
										OnClick: func() {
											showSnackbar(c, locales.ComingSoon(locales.AccountRelationships()))
										},
									},
									{
										Icon:  iui.MoodIcon,
										Title: locales.AccountStickers(),
										OnClick: func() {
											showSnackbar(c, locales.ComingSoon(locales.AccountStickers()))
										},
									},
									{
										Icon:  iui.PodcastsIcon,
										Title: locales.AccountPulsar(),
										OnClick: func() {
											showSnackbar(c, locales.ComingSoon(locales.AccountPulsar()))
										},
									},
								})
							})

							// Segmented List Section 2: Settings & About.
							iui.SegmentedList([]iui.SegmentedListItem{
								{
									Icon:    iui.SettingsIcon,
									Title:   locales.AccountAppSettings(),
									OnClick: a.openSettings,
								},
								{
									Icon:  iui.ManageAccountsIcon,
									Title: locales.AccountSettings(),
									OnClick: func() {
										if me != nil && strings.TrimSpace(me.Name) != "" {
											a.openAccount(me.Name)
										} else {
											showSnackbar(c, locales.ComingSoon(locales.AccountSettings()))
										}
									},
								},
								{
									Icon:    iui.InfoIcon,
									Title:   locales.AboutTitle(),
									OnClick: a.openAbout,
								},
							})

							// Segmented List Section 3: Logout.
							iui.SegmentedList([]iui.SegmentedListItem{
								{
									Icon:    iui.LogoutIcon,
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
			me := a.me.Get()
			return network.CurrentAccountBackgroundURL(a.server, me) != "" &&
				c.Size().Get().Width < wideBreakpoint
		}, func() {
			canPop := func() bool { return len(a.routes.Get()) > 1 }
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
				navBtn(locales.Back(), iui.ArrowBackIcon, a.popRoute)
			})
			ui.Show(func() bool { return !canPop() }, func() {
				navBtn(locales.OpenNavigation(), iui.MenuIcon, a.toggleMenu)
			})
		})
	})
}

// unauthorizedAccountView is a 1:1 port of Solian's _UnauthorizedAccountScreen
// (lib/accounts/account_screen.dart).
func (a *App) unauthorizedAccountView(scroll *ui.ScrollState) {
	a.subPageHeader(locales.NavAccount(), iui.UserIcon, nil)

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
					iui.PersonAddIcon,
					locales.CreateAccount(),
					locales.CreateAccountDescription(),
					a.openCreateAccount,
				)

				// Login Card.
				unauthActionCard(
					iui.LoginIcon,
					locales.LoginTitle(),
					locales.LoginDescription(),
					a.openLogin,
				)

				// Footer icon buttons (About, App Settings).
				ui.Row().Style(s.Of(
					s.Direction(s.Horizontal), s.Width(s.Fill),
					s.Justify(s.Center), s.Align(s.Center), s.Gap(8), s.PaddingTop(4),
				)).Children(func() {
					unauthFooterIcon(locales.AboutTitle(), iui.InfoIcon, a.openAbout)
					unauthFooterIcon(locales.AccountAppSettings(), iui.SettingsIcon, a.openSettings)
				})
			})
		})
	})
	sv.Style(s.Of(s.Grow(1), s.MinHeight(0)))
}

func unauthActionCard(icon iui.Icon, title, description string, onClick func()) {
	btn := ui.ButtonBase().Label(title).Style(s.Of(
		s.Direction(s.Vertical), s.Width(s.Fill),
		s.Padding(16), s.Gap(6), s.Align(s.Center),
		s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
		s.Hover(s.Background(iui.CardBgHover)),
		s.Pressed(s.Background(iui.Base300)),
		cardMotion,
	))
	if onClick != nil {
		btn.OnClick(onClick)
	}
	btn.Children(func() {
		icon.Element(48).Style(s.Of(s.Width(48), s.Height(48), s.TextColor(iui.BaseContent)))
		ui.Text(title).Style(s.Of(
			s.PaddingTop(2),
			s.Font(iui.FontSans), s.FontSize(15), s.FontWeight(s.Bold),
			s.TextColor(iui.BaseContent), s.TextAlign(s.Center),
		))
		ui.Text(description).Style(s.Of(
			s.Font(iui.FontSans), s.FontSize(13), s.LineHeight(1.4),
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
	avatarURL := network.CurrentAccountPictureURL(a.server, me)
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
		iui.WarningIcon.Element(40).Style(s.Of(s.Width(40), s.Height(40), s.TextColor(iui.Warning)))
		ui.Text(locales.AccountActivationAlert()).Style(s.Of(
			s.Font(iui.FontSans), s.FontSize(16), s.FontWeight(s.Bold), s.TextColor(iui.BaseContent),
		))
		ui.Text(locales.AccountActivationAlertHint()).Style(s.Of(
			s.Font(iui.FontSans), s.FontSize(13.5), s.LineHeight(1.45), s.TextColor(iui.Dim),
		))
		btn := ui.ButtonBase().Label(locales.AccountActivationRequirements()).Style(s.Of(
			s.MarginTop(10), s.Width(s.Fill), s.MinHeight(40),
			s.Align(s.Center), s.Justify(s.Center),
			s.Radius(iui.RadiusCapsule), s.BorderWidth(1), s.BorderColor(iui.Line),
			s.Background(s.Transparent), s.TextColor(iui.Primary),
			s.Font(iui.FontSans), s.FontSize(13.5), s.FontWeight(s.Semibold),
			s.Hover(s.Background(iui.PrimarySoft)),
			cardMotion,
		))
		btn.OnClick(func() {
			c.OpenURL("https://solian.app/accounts/me/activation")
		})
		btn.Children(func() {
			ui.Text(locales.AccountActivationRequirements())
		})
	})
}

func (a *App) accountStatusCard(statusSig *ui.Signal[*network.AccountStatus], onOpen func()) {
	btn := ui.ButtonBase().Label(locales.StatusCreate()).Style(s.Of(
		s.Direction(s.Vertical), s.Width(s.Fill), s.Align(s.Stretch),
		s.Padding(12, 16), s.Gap(4),
		s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
		s.Hover(s.Background(iui.CardBgHover)),
		cardMotion,
	))
	btn.OnClick(onOpen)
	btn.Children(func() {
		ui.Dynamic(func() {
			st := statusSig.Get()
			if st != nil && st.IsCustomized && strings.TrimSpace(st.Label) != "" {
				dotColor := iui.Online
				switch st.Type {
				case 1:
					dotColor = iui.Warning
				case 2:
					dotColor = iui.Error
				case 3:
					dotColor = iui.Line
				}
				label := strings.TrimSpace(st.Label)
				if sym := strings.TrimSpace(st.Symbol); sym != "" {
					label = sym + " " + label
				}
				ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(10))).Children(func() {
					ui.Box().Style(s.Of(s.Width(10), s.Height(10), s.Radius(5), s.Background(dotColor), s.NoShrink(true)))
					ui.Text(label).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(14), s.FontWeight(s.Semibold),
						s.TextColor(iui.BaseContent), s.Grow(1), s.MinWidth(0), s.SingleLine(true),
					))
				})
				return
			}
			ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4))).Children(func() {
				iui.KeyboardArrowUpIcon.Element(20).Style(s.Of(s.Width(20), s.Height(20), s.TextColor(iui.BaseContent)))
				ui.Text(locales.StatusCreate()).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(14), s.FontWeight(s.Medium), s.TextColor(iui.BaseContent),
				))
			})
			ui.Text(locales.StatusCreateHint()).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim),
			))
		})
	})
}

func (a *App) accountStatusDialog(ctx context.Context, open *ui.Signal[bool], statusSig *ui.Signal[*network.AccountStatus]) {
	c := ui.Current()
	labelDraft := ui.NewSignal("")
	symbolDraft := ui.NewSignal("")
	typeDraft := ui.NewSignal(0)
	saving := ui.NewSignal(false)

	ui.Effect(func() {
		if open.Get() {
			if st := statusSig.Peek(); st != nil && st.IsCustomized {
				labelDraft.Set(st.Label)
				symbolDraft.Set(st.Symbol)
				typeDraft.Set(st.Type)
			} else {
				labelDraft.Set("")
				symbolDraft.Set("")
				typeDraft.Set(0)
			}
		}
	})

	saveStatus := func() {
		mut, ok := a.source.(AccountStatusMutationSource)
		if !ok || saving.Peek() {
			return
		}
		isEdit := statusSig.Peek() != nil && statusSig.Peek().IsCustomized
		req := network.SetAccountStatusRequest{
			Attitude: 1,
			Type:     typeDraft.Peek(),
			Label:    strings.TrimSpace(labelDraft.Peek()),
			Symbol:   strings.TrimSpace(symbolDraft.Peek()),
		}
		saving.Set(true)
		go func() {
			updated, err := mut.SetAccountStatus(ctx, req, isEdit)
			c.Post(func() {
				saving.Set(false)
				if err != nil {
					showSnackbar(c, err.Error())
					return
				}
				cp := updated
				cp.IsCustomized = true
				statusSig.Set(&cp)
				open.Set(false)
				showSnackbar(c, locales.StatusSaved())
			})
		}()
	}

	clearStatus := func() {
		mut, ok := a.source.(AccountStatusMutationSource)
		if !ok || saving.Peek() {
			return
		}
		saving.Set(true)
		go func() {
			err := mut.DeleteAccountStatus(ctx)
			c.Post(func() {
				saving.Set(false)
				if err != nil {
					showSnackbar(c, err.Error())
					return
				}
				statusSig.Set(nil)
				open.Set(false)
				showSnackbar(c, locales.StatusCleared())
			})
		}()
	}

	iui.Dialog(open, iui.DialogOptions{
		Title:      locales.StatusCreate(),
		CloseLabel: locales.Close(),
		MaxWidth:   420,
		MaxHeight:  420,
	}, func() {
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(20), s.Gap(12))).Children(func() {
			iui.TextField(labelDraft, iui.FieldOptions{
				Label: locales.StatusLabelField(),
			})
			iui.TextField(symbolDraft, iui.FieldOptions{
				Label: locales.StatusSymbolField(),
			})
			ui.Dynamic(func() {
				cur := typeDraft.Get()
				opts := []struct {
					val   int
					label string
				}{
					{0, locales.StatusOnline()},
					{1, locales.StatusBusy()},
					{2, locales.StatusNotDisturb()},
					{3, locales.StatusInvisible()},
				}
				ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Wrap(true), s.Gap(6))).Children(func() {
					for _, opt := range opts {
						o := opt
						bg := iui.CardBg
						ink := iui.Dim
						if cur == o.val {
							bg = iui.RailActiveBg
							ink = iui.RailActiveInk
						}
						chip := ui.ButtonBase().Label(o.label).Style(s.Of(
							s.Padding(6, 12), s.Radius(iui.RadiusCapsule),
							s.Background(bg), s.TextColor(ink),
							s.Font(iui.FontSans), s.FontSize(12.5), s.FontWeight(s.Medium),
							cardMotion,
						))
						chip.OnClick(func() { typeDraft.Set(o.val) })
						chip.Children(func() { ui.Text(o.label) })
					}
				})
			})
			ui.Dynamic(func() {
				isBusy := saving.Get()
				hasCustom := statusSig.Get() != nil && statusSig.Get().IsCustomized
				ui.Row().Style(s.Of(
					s.Direction(s.Horizontal), s.Width(s.Fill),
					s.Justify(s.SpaceBetween), s.Align(s.Center), s.PaddingTop(4),
				)).Children(func() {
					if hasCustom {
						iui.Button(locales.StatusClear(), iui.ButtonOptions{
							Size:     iui.SizeSmall,
							Disabled: isBusy,
							OnClick:  clearStatus,
						})
					} else {
						ui.Box().Style(s.Of(s.Grow(1)))
					}
					iui.ButtonPrimary(locales.StatusSave(), iui.ButtonOptions{
						Size:     iui.SizeSmall,
						Disabled: isBusy,
						OnClick:  saveStatus,
					})
				})
			})
		})
	})
}

func (a *App) accountCheckInCard(
	c *ui.Context,
	checkInSig *ui.Signal[*network.CheckInResult],
	errSig *ui.Signal[string],
	checkingIn *ui.Signal[bool],
	onCheckIn func(),
	onOpenOracle func(),
) {
	ui.Dynamic(func() {
		result := checkInSig.Get()
		errMsg := errSig.Get()
		isChecking := checkingIn.Get()

		var bm *ui.Bitmap
		var title, body string
		var actionIcon iui.Icon

		switch {
		case result != nil:
			bm = assets.CheckInStamp(result.Level)
			title = checkInLevelTitle(result.Level)
			actionIcon = iui.TempleIcon
			if result.FortuneReport != nil && strings.TrimSpace(result.FortuneReport.Summary) != "" {
				body = result.FortuneReport.Summary
			} else if result.FortuneReport != nil && strings.TrimSpace(result.FortuneReport.Poem) != "" {
				body = result.FortuneReport.Poem
			} else {
				body = locales.CheckInReportPending()
			}
		case errMsg != "":
			bm = assets.ConfuseSticker()
			title = locales.CheckIn()
			body = errMsg
			actionIcon = iui.ErrorIcon
		default:
			bm = assets.ConfuseSticker()
			title = locales.CheckInNone()
			body = locales.CheckInNoneHint()
			actionIcon = iui.FireIcon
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
					checkBtn := ui.ButtonBase().Label(locales.CheckIn()).Tooltip(locales.CheckIn()).Disabled(isChecking).Style(s.Of(
						s.Width(40), s.Height(40), s.Radius(20),
						s.Align(s.Center), s.Justify(s.Center),
						s.Background(iui.RailActiveBg), s.TextColor(iui.RailActiveInk),
						s.Hover(s.Background(iui.PillBg)),
						cardMotion,
					))
					checkBtn.OnClick(func() {
						if result != nil {
							onOpenOracle()
						} else {
							onCheckIn()
						}
					})
					checkBtn.Children(func() {
						actionIcon.Element(20).Style(s.Of(s.Width(20), s.Height(20), s.TextColor(iui.RailActiveInk)))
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
						iui.EventIcon.Element(20).Style(s.Of(s.Width(20), s.Height(20), s.TextColor(iui.BaseContent)))
					})
				})
			})
		})
	})
}

func (a *App) accountCountdownCard(countdownsSig *ui.Signal[[]network.EventCountdownItem]) {
	ui.Dynamic(func() {
		items := countdownsSig.Get()
		icon := iui.CalendarTodayIcon
		title := locales.EventCalendar()
		subtitle := locales.CountdownEmpty()
		trailingText := ""
		ongoing := false

		if len(items) > 0 {
			it := items[0]
			if it.EventType == network.EventCountdownUserEvent {
				icon = iui.EventIcon
			} else {
				icon = iui.PartyIcon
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
				iui.ChevronRightIcon.Element(18).Style(s.Of(s.Width(18), s.Height(18), s.TextColor(iui.Faint), s.NoShrink(true)))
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
