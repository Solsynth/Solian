package app

import (
	"context"
	"fmt"
	"strings"

	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf/blueprints/iui"
	s "src.solsynth.dev/islandui/iuf/style"
	"src.solsynth.dev/islandui/iuf/ui"
)

// AccountSource optionally supplies public account status, badges, board
// widgets, social credits, and timeline items.
type AccountSource interface {
	GetAccountStatus(ctx context.Context, name string) (network.AccountStatus, error)
	GetAccountBadges(ctx context.Context, name string) ([]network.AccountBadge, error)
	GetAccountBoard(ctx context.Context, name string) ([]network.AccountBoardItem, error)
	GetAccountCredits(ctx context.Context, name string) (float64, error)
	ListAccountTimeline(ctx context.Context, name string, offset, take int) (network.AccountTimelinePage, error)
}

// accountPage renders an account's public profile: status, social credits,
// activity timeline, badges, and board widgets.
func (a *App) accountPage(name string, wide func() bool) {
	c := ui.Current()
	cleanName := strings.TrimPrefix(strings.TrimSpace(name), "@")
	activeTab := ui.NewSignal("timeline")
	statusSig := ui.NewSignalFunc[*network.AccountStatus](nil, nil)
	creditsSig := ui.NewSignalFunc[*float64](nil, nil)
	timelineSig := ui.NewSignalFunc[[]network.AccountTimelineItem](nil, nil)
	badgesSig := ui.NewSignalFunc[[]network.AccountBadge](nil, nil)
	boardSig := ui.NewSignalFunc[[]network.AccountBoardItem](nil, nil)
	as, hasAccountSource := a.source.(AccountSource)
	canFetch := hasAccountSource && cleanName != ""
	loading := ui.NewSignal(canFetch)

	ctx, cancel := context.WithCancel(context.Background())
	ui.OnCleanup(cancel)

	if canFetch {
		go func() {
			if st, err := as.GetAccountStatus(ctx, cleanName); err == nil {
				c.Post(func() { statusSig.Set(&st) })
			}
		}()
		go func() {
			if cr, err := as.GetAccountCredits(ctx, cleanName); err == nil {
				c.Post(func() { creditsSig.Set(&cr) })
			}
		}()
		go func() {
			if bd, err := as.GetAccountBadges(ctx, cleanName); err == nil {
				c.Post(func() { badgesSig.Set(bd) })
			}
		}()
		go func() {
			if items, err := as.GetAccountBoard(ctx, cleanName); err == nil {
				c.Post(func() { boardSig.Set(items) })
			}
		}()
		go func() {
			page, err := as.ListAccountTimeline(ctx, cleanName, 0, pageSize)
			c.Post(func() {
				loading.Set(false)
				if err == nil {
					timelineSig.Set(page.Items)
				}
			})
		}()
	}

	page := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Height(s.Fill), s.Background(iui.Base100),
	))
	page.Children(func() {
		link := network.AccountWebURL(cleanName)
		a.subPageHeader("@"+cleanName, iui.UserIcon, func() {
			headerIcon(locales.CopyLink(), iui.CopyIcon, func() {
				ui.Current().WriteClipboard(link)
				showSnackbar(ui.Current(), locales.LinkCopied())
			})
			headerIcon(locales.OpenInBrowser(), iui.ExternalIcon, func() {
				ui.Current().OpenURL(link)
			})
		})

		host := ui.Box().Style(s.Of(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Align(s.Center)))
		host.Children(func() {
			feedColumn(func() {
				sv := iui.ScrollView(iui.ScrollOptions{Extent: 28, Color: iui.Base100}, func() {
					ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(12), s.Padding(4, 0, 32, 0))).Children(func() {
						// Account summary card.
						ui.Column().Style(s.Of(
							s.Width(s.Fill), s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
							s.Padding(16), s.Gap(12),
						)).Children(func() {
							ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(12))).Children(func() {
								iui.UserAvatar(cleanName, nil, iui.AvatarOptions{Size: iui.AvatarLg})
								ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(4))).Children(func() {
									ui.Text("@" + cleanName).Style(s.Of(
										s.Font(iui.FontSans), s.FontSize(18), s.FontWeight(s.Bold),
										s.TextColor(iui.BaseContent), s.SingleLine(true),
									))
									ui.Dynamic(func() {
										st := statusSig.Get()
										cr := creditsSig.Get()
										ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8))).Children(func() {
											label := locales.StatusOffline()
											dotColor := iui.Line
											if st != nil {
												if st.IsOnline && st.IsIdle {
													label = locales.StatusIdle()
													dotColor = iui.Warning
												} else if st.IsOnline {
													label = locales.StatusOnline()
													dotColor = iui.Online
												}
											}
											ui.Row().Style(s.Of(
												s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(5),
												s.Padding(2, 8), s.Radius(iui.RadiusCapsule), s.Background(iui.PillBg),
											)).Children(func() {
												ui.Box().Style(s.Of(s.Width(8), s.Height(8), s.Radius(4), s.Background(dotColor)))
												ui.Text(label).Style(s.Of(
													s.Font(iui.FontSans), s.FontSize(11.5), s.TextColor(iui.Dim),
												))
											})
											if cr != nil {
												ui.Box().Style(s.Of(
													s.Padding(2, 8), s.Radius(iui.RadiusCapsule), s.Background(iui.RailActiveBg),
												)).Children(func() {
													ui.Text(locales.SocialCredits(fmt.Sprintf("%.1f", *cr))).Style(s.Of(
														s.Font(iui.FontSans), s.FontSize(11.5), s.FontWeight(s.Semibold), s.TextColor(iui.RailActiveInk),
													))
												})
											}
										})
									})
								})
							})
							ui.Dynamic(func() {
								st := statusSig.Get()
								if st == nil || strings.TrimSpace(st.Label) == "" {
									return
								}
								text := strings.TrimSpace(st.Label)
								if sym := strings.TrimSpace(st.Symbol); sym != "" {
									text = sym + " " + text
								}
								ui.Box().Style(s.Of(
									s.Width(s.Fill), s.Padding(8, 12), s.Radius(iui.RadiusControl), s.Background(iui.Base100),
								)).Children(func() {
									ui.Text(text).Style(s.Of(
										s.Font(iui.FontSans), s.FontSize(13.5), s.TextColor(iui.BaseContent),
									))
								})
							})
						})

						iui.SegmentedTabs(activeTab, []iui.Tab{
							{Key: "timeline", Label: locales.TabTimeline()},
							{Key: "badges", Label: locales.TabBadges()},
							{Key: "board", Label: locales.TabBoard()},
						}, iui.TabBoxOptions{Label: locales.AccountProfile()})

						// Active tab content.
						ui.Dynamic(func() {
							switch activeTab.Get() {
							case "badges":
								list := badgesSig.Get()
								if len(list) == 0 {
									iui.EmptyState(iui.EmptyStateOptions{
										Icon:  iui.PartyIcon,
										Title: locales.NoBadges(),
									})
									return
								}
								ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(8))).Children(func() {
									for _, b := range list {
										bIcon, bCol := badgeVisual(b)
										ui.Row().Style(s.Of(
											s.Direction(s.Horizontal), s.Width(s.Fill), s.Padding(12, 16), s.Gap(12),
											s.Align(s.Center), s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
										)).Children(func() {
											bIcon.Element(20).Style(s.Of(s.Width(20), s.Height(20), s.TextColor(bCol), s.NoShrink(true)))
											ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
												ui.Text(b.DisplayLabel()).Style(s.Of(
													s.Font(iui.FontSans), s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(iui.BaseContent),
												))
												if capText := strings.TrimSpace(b.Caption); capText != "" {
													ui.Text(capText).Style(s.Of(
														s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.Dim),
													))
												}
											})
										})
									}
								})
							case "board":
								list := boardSig.Get()
								if len(list) == 0 {
									iui.EmptyState(iui.EmptyStateOptions{
										Icon:  iui.GridIcon,
										Title: locales.NoBoardItems(),
									})
									return
								}
								ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(8))).Children(func() {
									for _, item := range list {
										if !item.IsEnabled {
											continue
										}
										title := strings.TrimSpace(item.WidgetKey)
										if title == "" {
											title = "Widget"
										}
										ui.Column().Style(s.Of(
											s.Width(s.Fill), s.Padding(12, 16), s.Gap(4),
											s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
										)).Children(func() {
											ui.Text(title).Style(s.Of(
												s.Font(iui.FontSans), s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(iui.BaseContent),
											))
										})
									}
								})
							default:
								if loading.Get() {
									iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonFeed, Rows: 3})
									return
								}
								list := timelineSig.Get()
								if len(list) == 0 {
									iui.EmptyState(iui.EmptyStateOptions{
										Icon:  iui.SunIcon,
										Title: locales.NoTimelineItems(),
									})
									return
								}
								now := c.Now()
								locale := c.Locale()
								ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(8))).Children(func() {
									for _, item := range list {
										label := locales.StatusUpdated()
										if item.Status != nil && strings.TrimSpace(item.Status.Label) != "" {
											label = strings.TrimSpace(item.Status.Label)
											if sym := strings.TrimSpace(item.Status.Symbol); sym != "" {
												label = sym + " " + label
											}
										}
										ui.Row().Style(s.Of(
											s.Direction(s.Horizontal), s.Width(s.Fill), s.Padding(12, 16), s.Gap(12),
											s.Align(s.Center), s.Justify(s.SpaceBetween),
											s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
										)).Children(func() {
											ui.Text(label).Style(s.Of(
												s.Font(iui.FontSans), s.FontSize(14), s.TextColor(iui.BaseContent), s.Grow(1), s.MinWidth(0),
											))
											ui.Text(relativeTime(locale, now, item.CreatedAt)).Style(s.Of(
												s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Faint), s.NoShrink(true),
											))
										})
									}
								})
							}
						})
					})
				})
				sv.Style(s.Of(s.Grow(1), s.MinHeight(0)))
			})
		})
	})
}
