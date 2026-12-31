package app

import (
	"context"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"

	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf/blueprints/iui"
	s "src.solsynth.dev/islandui/iuf/style"
	"src.solsynth.dev/islandui/iuf/ui"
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

type loginStage uint8

const (
	loginStageAccount loginStage = iota
	loginStagePickFactor
	loginStageVerify
)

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
	a.setToken("")
	a.me.Set(nil)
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

// accountHubPage renders Solian's Account tab: the full 1:1 Solian LoginScreen
// content directly on the screen when signed out, or the account hub with
// leveling, credits, quick links, and sign-out when signed in.
func (a *App) accountHubPage(wide func() bool) {
	c := ui.Current()
	creditsSig := ui.NewSignalFunc[*float64](nil, nil)
	levelSig := ui.NewSignalFunc[*network.AccountLeveling](nil, nil)

	ctx, cancel := context.WithCancel(context.Background())
	ui.OnCleanup(cancel)

	if src, ok := a.source.(CurrentAccountSource); ok && (strings.TrimSpace(a.token) != "" || a.me.Peek() != nil) {
		go func() {
			if acc, err := src.GetCurrentAccount(ctx); err == nil && acc.Name != "" {
				c.Post(func() {
					cp := acc
					a.me.Set(&cp)
				})
			}
		}()
		go func() {
			if cr, err := src.GetMyCredits(ctx); err == nil {
				c.Post(func() { creditsSig.Set(&cr) })
			}
		}()
		go func() {
			if lv, err := src.GetMyLeveling(ctx); err == nil {
				c.Post(func() { levelSig.Set(&lv) })
			}
		}()
	}

	page := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Height(s.Fill), s.Background(iui.Base100),
	))
	page.Children(func() {
		ui.Dynamic(func() {
			me := a.me.Get()
			if me == nil && strings.TrimSpace(a.token) == "" {
				a.subPageHeader(locales.LoginTitle(), iui.LoginIcon, func() {
					headerIcon(locales.SettingsTitle(), iui.SlidersIcon, a.openSettings)
				})
				a.loginContent(ctx)
				return
			}

			a.subPageHeader(locales.NavAccount(), iui.UserIcon, func() {
				headerIcon(locales.SettingsTitle(), iui.SlidersIcon, a.openSettings)
			})

			sv := iui.ScrollView(iui.ScrollOptions{Extent: 28, Color: iui.Base100}, func() {
				outer := ui.Box().Style(s.Of(
					s.Width(s.Fill), s.Align(s.Center), s.Padding(8, 16, 36, 16),
				))
				outer.Children(func() {
					// Signed-in account hub matching Solian's AccountFeatureWidget.
					displayName := locales.SampleAccountName()
					handle := ""
					if me != nil {
						displayName = me.DisplayName()
						handle = "@" + me.Name
					}
					col := ui.Column().Style(s.Of(
						s.Width(s.Fill), s.MaxWidth(640), s.Gap(14),
					))
					col.Children(func() {
						ui.Column().Style(s.Of(
							s.Width(s.Fill), s.Padding(20), s.Gap(12),
							s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
						)).Children(func() {
							ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(14))).Children(func() {
								iui.UserAvatar(displayName, nil, iui.AvatarOptions{Size: iui.AvatarLg})
								ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(3))).Children(func() {
									ui.Text(displayName).Style(s.Of(
										s.Font(iui.FontSans), s.FontSize(19), s.FontWeight(s.Bold),
										s.TextColor(iui.BaseContent), s.SingleLine(true),
									))
									if handle != "" {
										ui.Text(handle).Style(s.Of(
											s.Font(iui.FontSans), s.FontSize(13), s.TextColor(iui.Dim),
										))
									}
									ui.Dynamic(func() {
										lv := levelSig.Get()
										cr := creditsSig.Get()
										if lv == nil && cr == nil {
											return
										}
										ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Gap(6), s.PaddingTop(2))).Children(func() {
											if lv != nil {
												ui.Box().Style(s.Of(
													s.Padding(2, 8), s.Radius(iui.RadiusCapsule), s.Background(iui.RailActiveBg),
												)).Children(func() {
													ui.Text(locales.AccountLevel(lv.Level)).Style(s.Of(
														s.Font(iui.FontSans), s.FontSize(11.5), s.FontWeight(s.Semibold), s.TextColor(iui.RailActiveInk),
													))
												})
											}
											if cr != nil {
												ui.Box().Style(s.Of(
													s.Padding(2, 8), s.Radius(iui.RadiusCapsule), s.Background(iui.PillBg),
												)).Children(func() {
													ui.Text(locales.SocialCredits(fmt.Sprintf("%.1f", *cr))).Style(s.Of(
														s.Font(iui.FontSans), s.FontSize(11.5), s.TextColor(iui.Dim),
													))
												})
											}
										})
									})
								})
							})
						})

						settingsSection(locales.AccountQuickLinks(), func() {
							if me != nil && strings.TrimSpace(me.Name) != "" {
								settingsLinkRow(locales.AccountViewPublicProfile(), iui.UserIcon, func() {
									a.openAccount(me.Name)
							a.accountCountdownCard(countdownsSig)
								})
							}
							settingsLinkRow(locales.NotificationsTitle(), iui.PartyIcon, a.openNotifications)
							settingsLinkRow(locales.NavWallet(), iui.WalletIcon, a.openWallet)
							settingsLinkRow(locales.CommunityRealms(), iui.UsersIcon, a.openRealms)
							settingsLinkRow(locales.CategoriesAndTags(), iui.CategoryIcon, a.openCategories)
							settingsLinkRow(locales.SettingsTitle(), iui.SlidersIcon, a.openSettings)
							settingsLinkRow(locales.AboutTitle(), iui.ExternalIcon, a.openAbout)
						})

						ui.Box().Style(s.Of(s.Width(s.Fill), s.Align(s.Center), s.PaddingTop(4))).Children(func() {
							iui.Button(locales.SignOut(), iui.ButtonOptions{
								Size:    iui.SizeSmall,
								OnClick: func() { a.signOut(c) },
							})
						})
					})
				})
			})
			sv.Style(s.Of(s.Grow(1), s.MinHeight(0)))
		})
	})
}

func unauthActionCard(icon iui.Icon, title, description string, onClick func()) {
		icon.Element(48).Style(s.Of(s.Width(48), s.Height(48), s.TextColor(iui.BaseContent)))
func unauthFooterIcon(tooltip string, icon iui.Icon, onClick func()) {
		icon.Element(18).Style(s.Of(s.Width(18), s.Height(18)))
		iui.WarningIcon.Element(40).Style(s.Of(s.Width(40), s.Height(40), s.TextColor(iui.Warning)))
				iui.KeyboardArrowUpIcon.Element(20).Style(s.Of(s.Width(20), s.Height(20), s.TextColor(iui.BaseContent)))
		var actionIcon iui.Icon
						actionIcon.Element(20).Style(s.Of(s.Width(20), s.Height(20), s.TextColor(iui.RailActiveInk)))
						a.openCalendar("me")
						iui.EventIcon.Element(20).Style(s.Of(s.Width(20), s.Height(20), s.TextColor(iui.BaseContent)))
func (a *App) accountCountdownCard(countdownsSig *ui.Signal[[]network.EventCountdownItem]) {
			a.openCalendar("me")
					icon.Element(18).Style(s.Of(s.Width(18), s.Height(18), s.TextColor(iui.Primary)))
				iui.ChevronRightIcon.Element(18).Style(s.Of(s.Width(18), s.Height(18), s.TextColor(iui.Faint), s.NoShrink(true)))