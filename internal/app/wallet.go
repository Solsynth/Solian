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

// WalletSource optionally supplies authenticated wallet balances,
// transactions, funds, and orders.
type WalletSource interface {
	ListWallets(ctx context.Context) ([]network.Wallet, error)
	ListTransactions(ctx context.Context, offset, take int) ([]network.Transaction, error)
	GetTransaction(ctx context.Context, id string) (network.Transaction, error)
	ListWalletFunds(ctx context.Context, offset, take int) ([]network.WalletFund, error)
	ListWalletOrders(ctx context.Context, offset, take int) ([]network.WalletOrder, error)
}

// walletPage renders Solian's WalletScreen: hero balance card with hide/show
// toggle and currency pills, animated SegmentedTabs (Transactions / My funds /
// Orders), and a clean sign-in prompt when no session token is configured.
func (a *App) walletPage(wide func() bool) {
	c := ui.Current()
	ws, hasSource := a.source.(WalletSource)
	authed := strings.TrimSpace(a.token) != "" || (hasSource && a.source != nil && isStubWallet(a.source))

	walletsSig := ui.NewSignalFunc[[]network.Wallet](nil, nil)
	txsSig := ui.NewSignalFunc[[]network.Transaction](nil, nil)
	fundsSig := ui.NewSignalFunc[[]network.WalletFund](nil, nil)
	ordersSig := ui.NewSignalFunc[[]network.WalletOrder](nil, nil)
	selectedTab := ui.NewSignal("transactions")
	currency := ui.NewSignal("points")
	balanceVisible := ui.NewSignal(true)
	loading := ui.NewSignal(authed && hasSource)
	errMsg := ui.NewSignal("")

	ctx, cancel := context.WithCancel(context.Background())
	ui.OnCleanup(cancel)

	if authed && hasSource {
		go func() {
			wsList, err := ws.ListWallets(ctx)
			c.Post(func() {
				loading.Set(false)
				if err != nil {
					errMsg.Set(err.Error())
					return
				}
				walletsSig.Set(wsList)
			})
		}()
		go func() {
			if txs, err := ws.ListTransactions(ctx, 0, 30); err == nil {
				c.Post(func() { txsSig.Set(txs) })
			}
		}()
		go func() {
			if funds, err := ws.ListWalletFunds(ctx, 0, 20); err == nil {
				c.Post(func() { fundsSig.Set(funds) })
			}
		}()
		go func() {
			if orders, err := ws.ListWalletOrders(ctx, 0, 20); err == nil {
				c.Post(func() { ordersSig.Set(orders) })
			}
		}()
	}

	page := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Height(s.Fill), s.Background(iui.Base100),
	))
	page.Children(func() {
		a.subPageHeader(locales.NavWallet(), iui.WalletIcon, func() {
			if authed {
				ui.Dynamic(func() {
					label := locales.WalletHideBalance()
					if !balanceVisible.Get() {
						label = locales.WalletShowBalance()
					}
					headerIcon(label, iui.ViewIcon, func() {
						balanceVisible.Set(!balanceVisible.Peek())
					})
				})
			}
		})

		host := ui.Box().Style(s.Of(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Align(s.Center)))
		host.Children(func() {
			feedColumn(func() {
				if !authed || !hasSource {
					iui.EmptyState(iui.EmptyStateOptions{
						Icon:  iui.WalletIcon,
						Title: locales.WalletSignInTitle(),
						Body:  locales.WalletSignInBody(),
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
					ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(12), s.Padding(4, 0, 32, 0))).Children(func() {
						// Hero balance card.
						ui.Dynamic(func() {
							wallets := walletsSig.Get()
							var primary network.Wallet
							for _, w := range wallets {
								if w.IsPrimary {
									primary = w
									break
								}
							}
							if primary.ID == "" && len(wallets) > 0 {
								primary = wallets[0]
							}
							cur := currency.Get()
							amountText := "••••••"
							if balanceVisible.Get() {
								amountText = fmt.Sprintf("%.2f %s", primary.PocketAmount(cur), strings.ToUpper(cur))
							}
							card := ui.Column().Style(s.Of(
								s.Width(s.Fill), s.Padding(20, 22), s.Gap(12),
								s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
							))
							card.Children(func() {
								ui.Row().Style(s.Of(
									s.Direction(s.Horizontal), s.Width(s.Fill),
									s.Align(s.Center), s.Justify(s.SpaceBetween),
								)).Children(func() {
									label := locales.WalletBalance()
									if strings.TrimSpace(primary.Name) != "" {
										label = primary.Name
									}
									ui.Text(label).Style(s.Of(
										s.Font(iui.FontSans), s.FontSize(13.5), s.FontWeight(s.Semibold), s.TextColor(iui.Dim),
									))
									ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Gap(6))).Children(func() {
										filterChip("POINTS", func() bool { return currency.Get() == "points" }, func() { currency.Set("points") })
										filterChip("GOLDS", func() bool { return currency.Get() == "golds" }, func() { currency.Set("golds") })
									})
								})
								ui.Text(amountText).Style(s.Of(
									s.Font(iui.FontSans), s.FontSize(34), s.FontWeight(s.Bold),
									s.LetterSpacing(-0.6), s.TextColor(iui.BaseContent),
								))
							})
						})

						// Segmented tab bar using the new animated IUI widget.
						iui.SegmentedTabs(selectedTab, []iui.Tab{
							{Key: "transactions", Label: locales.WalletTransactions()},
							{Key: "funds", Label: locales.WalletFunds()},
							{Key: "orders", Label: locales.WalletOrders()},
						}, iui.TabBoxOptions{Label: locales.NavWallet()})

						// Active tab list.
						ui.Dynamic(func() {
							if loading.Get() {
								iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonFeed, Rows: 3})
								return
							}
							if msg := errMsg.Get(); msg != "" {
								iui.EmptyState(iui.EmptyStateOptions{
									Icon:  iui.WarningIcon,
									Title: locales.NavWallet(),
									Body:  msg,
								})
								return
							}
							switch selectedTab.Get() {
							case "funds":
								list := fundsSig.Get()
								if len(list) == 0 {
									iui.EmptyState(iui.EmptyStateOptions{
										Icon:  iui.WalletIcon,
										Title: locales.WalletEmptyFunds(),
									})
									return
								}
								ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(8))).Children(func() {
									for _, f := range list {
										ui.Column().Style(s.Of(
											s.Width(s.Fill), s.Padding(14, 16), s.Gap(4),
											s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
										)).Children(func() {
											ui.Text(f.Title).Style(s.Of(
												s.Font(iui.FontSans), s.FontSize(14.5), s.FontWeight(s.Semibold), s.TextColor(iui.BaseContent),
											))
											ui.Text(fmt.Sprintf("%.2f / %.2f %s", f.Current, f.Goal, strings.ToUpper(f.Currency))).Style(s.Of(
												s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.Dim),
											))
										})
									}
								})
							case "orders":
								list := ordersSig.Get()
								if len(list) == 0 {
									iui.EmptyState(iui.EmptyStateOptions{
										Icon:  iui.WalletIcon,
										Title: locales.WalletEmptyOrders(),
									})
									return
								}
								ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(8))).Children(func() {
									for _, o := range list {
										ui.Row().Style(s.Of(
											s.Direction(s.Horizontal), s.Width(s.Fill), s.Padding(14, 16),
											s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(12),
											s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
										)).Children(func() {
											ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
												ui.Text(o.Title).Style(s.Of(
													s.Font(iui.FontSans), s.FontSize(14.5), s.FontWeight(s.Semibold), s.TextColor(iui.BaseContent),
												))
												ui.Text(o.Status).Style(s.Of(
													s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Faint),
												))
											})
											ui.Text(fmt.Sprintf("%.2f %s", o.Amount, strings.ToUpper(o.Currency))).Style(s.Of(
												s.Font(iui.FontSans), s.FontSize(14), s.FontWeight(s.Bold), s.TextColor(iui.BaseContent),
											))
										})
									}
								})
							default:
								list := txsSig.Get()
								if len(list) == 0 {
									iui.EmptyState(iui.EmptyStateOptions{
										Icon:  iui.WalletIcon,
										Title: locales.WalletEmptyTransactions(),
									})
									return
								}
								now := c.Now()
								locale := c.Locale()
								ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(8))).Children(func() {
									for _, tx := range list {
										item := tx
										title := strings.TrimSpace(item.Description)
										if title == "" {
											title = item.ID
										}
										row := ui.ButtonBase().Label(title).Style(s.Of(
											s.Direction(s.Horizontal), s.Width(s.Fill), s.Padding(14, 16),
											s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(12),
											s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
											s.Hover(s.Background(iui.CardBgHover)),
											s.Pressed(s.Background(iui.PillBg)),
											cardMotion,
										))
										row.OnClick(func() { a.openTransaction(item) })
										row.Children(func() {
											ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
												ui.Text(title).Style(s.Of(
													s.Font(iui.FontSans), s.FontSize(14.5), s.FontWeight(s.Semibold),
													s.TextColor(iui.BaseContent), s.SingleLine(true),
												))
												ui.Text(relativeTime(locale, now, item.CreatedAt)).Style(s.Of(
													s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Faint),
												))
											})
											ui.Text(fmt.Sprintf("%.2f %s", item.Amount, strings.ToUpper(item.Currency))).Style(s.Of(
												s.Font(iui.FontSans), s.FontSize(14), s.FontWeight(s.Bold), s.TextColor(iui.BaseContent),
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

// transactionDetailPage renders Solian's TransactionDetailScreen.
func (a *App) transactionDetailPage(tx network.Transaction, wide func() bool) {
	page := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Height(s.Fill), s.Background(iui.Base100),
	))
	page.Children(func() {
		a.subPageHeader(locales.TransactionDetails(), iui.WalletIcon, nil)

		host := ui.Box().Style(s.Of(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Align(s.Center)))
		host.Children(func() {
			col := ui.Column().Style(s.Of(
				s.Width(s.Fill), s.MaxWidth(640), s.Padding(12, 12, 32, 12), s.Gap(14),
			))
			col.Children(func() {
				ui.Column().Style(s.Of(
					s.Width(s.Fill), s.Padding(24), s.Gap(6), s.Align(s.Center),
					s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
				)).Children(func() {
					ui.Text(fmt.Sprintf("%.2f %s", tx.Amount, strings.ToUpper(tx.Currency))).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(32), s.FontWeight(s.Bold), s.TextColor(iui.BaseContent),
					))
					if strings.TrimSpace(tx.Description) != "" {
						ui.Text(tx.Description).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(14), s.TextColor(iui.Dim),
						))
					}
				})
				settingsSection(locales.TransactionDetails(), func() {
					infoRow(locales.TransactionStatus(), tx.Status)
					infoRow(locales.TransactionCurrency(), strings.ToUpper(tx.Currency))
					infoRow(locales.TransactionId(), tx.ID)
				})
			})
		})
	})
}

func isStubWallet(src PostSource) bool {
	_, isClient := src.(*network.Client)
	return !isClient
}
