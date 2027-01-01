package app

import (
	"context"
	"fmt"
	"strings"

	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf/blueprints/iui"
	"src.solsynth.dev/islandui/iuf/icons"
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
	_, hasSource := a.session.source.(WalletSource)
	authed := strings.TrimSpace(a.session.token) != "" || (hasSource && a.session.source != nil && isStubSource(a.session.source))

	selectedTab := ui.NewSignal("transactions")
	currency := ui.NewSignal("points")
	balanceVisible := ui.NewSignal(true)
	extra, hasExtra := a.session.source.(WalletExtraSource)
	we := newWalletExtra(a, c, extra, hasExtra, authed, selectedTab, currency)

	page := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Height(s.Fill), s.Background(iui.Base100),
	))
	page.Children(func() {
		a.subPageHeader(locales.NavWallet(), iui.GlyphIcon(icons.MaterialAccountBalanceWallet), func() {
			if authed {
				ui.Dynamic(func() {
					label := locales.WalletHideBalance()
					if !balanceVisible.Get() {
						label = locales.WalletShowBalance()
					}
					headerIcon(label, iui.GlyphIcon(icons.MaterialVisibility), func() {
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
						Icon:  iui.GlyphIcon(icons.MaterialAccountBalanceWallet),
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

				data := a.session.queries.wallet.Watch(struct{}{})
				sv := iui.ScrollView(iui.ScrollOptions{Extent: 28, Color: iui.Base100}, func() {
					ui.Errored(func(err error, reset func()) {
						iui.EmptyState(iui.EmptyStateOptions{
							Icon:  iui.GlyphIcon(icons.MaterialWarning),
							Title: locales.NavWallet(),
							Body:  err.Error(),
							Action: func() {
								iui.ButtonPrimary(locales.Retry(), iui.ButtonOptions{
									Size:    iui.SizeSmall,
									OnClick: reset,
								})
							},
						})
					}, func() {
						ui.Loading(func() {
							iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonFeed, Rows: 3})
						}, func() {
							ui.Dynamic(func() {
								d := data.Get()
								ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(14), s.Padding(8, 0, 32+a.bottomNavClearance(c), 0))).Children(func() {
									// Hero balance card: brand-tinted IslandUI card with responsive header wrapping.
									ui.Dynamic(func() {
										wallets := d.Wallets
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
											s.Width(s.Fill), s.Padding(22, 24), s.Gap(14),
											s.Radius(iui.RadiusCard), s.Background(iui.Tint),
											s.BorderWidth(1), s.BorderColor(iui.Primary.Alpha(0.18)),
										))
										card.Children(func() {
											ui.Row().Style(s.Of(
												s.Direction(s.Horizontal), s.Width(s.Fill), s.Wrap(true),
												s.Align(s.Center), s.Justify(s.SpaceBetween), s.GapX(10), s.GapY(8),
											)).Children(func() {
												label := locales.WalletBalance()
												if strings.TrimSpace(primary.Name) != "" {
													label = primary.Name
												}
												ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8))).Children(func() {
													ui.Box().Style(s.Of(
														s.Width(28), s.Height(28), s.Radius(9),
														s.Background(iui.PrimarySoft), s.Align(s.Center), s.Justify(s.Center),
													)).Children(func() {
														iui.GlyphIcon(icons.MaterialAccountBalanceWallet).Element(16).Style(s.Of(s.Width(16), s.Height(16), s.TextColor(iui.Primary)))
													})
													ui.Text(label).Style(s.Of(
														s.Font(iui.FontSans), s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(iui.Dim),
													))
												})
												ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Gap(6))).Children(func() {
													filterChip("POINTS", func() bool { return currency.Get() == "points" }, func() { currency.Set("points") })
													filterChip("GOLDS", func() bool { return currency.Get() == "golds" }, func() { currency.Set("golds") })
												})
											})
											ui.Text(amountText).Style(s.Of(
												s.Font(iui.FontSans), s.FontSize(36), s.FontWeight(s.Bold),
												s.LetterSpacing(-0.8), s.TextColor(iui.BaseContent),
											))
											we.publicIDPill()
										})
									})

									if hasExtra {
										we.statsRow()
										we.quickActions()
									}

									// Segmented tab bar using the new animated IUI widget.
									tabs := []iui.Tab{
										{Key: "transactions", Label: locales.WalletTransactions()},
										{Key: "funds", Label: locales.WalletFunds()},
										{Key: "orders", Label: locales.WalletOrders()},
									}
									if hasExtra {
										tabs = append(tabs, iui.Tab{Key: "invoices", Label: locales.WalletInvoices()})
									}
									iui.SegmentedTabs(selectedTab, tabs, iui.TabBoxOptions{Label: locales.NavWallet()})

									// Active tab list.
									ui.Dynamic(func() {
										switch selectedTab.Get() {
										case "funds":
											list := d.Funds
											if len(list) == 0 {
												iui.EmptyState(iui.EmptyStateOptions{
													Icon:  iui.GlyphIcon(icons.MaterialAccountBalanceWallet),
													Title: locales.WalletEmptyFunds(),
												})
												return
											}
											ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(8))).Children(func() {
												for _, f := range list {
													we.fundCard(f)
												}
											})
										case "orders":
											list := d.Orders
											if len(list) == 0 {
												iui.EmptyState(iui.EmptyStateOptions{
													Icon:  iui.GlyphIcon(icons.MaterialAccountBalanceWallet),
													Title: locales.WalletEmptyOrders(),
												})
												return
											}
											ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(8))).Children(func() {
												for _, o := range list {
													title := strings.TrimSpace(o.Remarks)
													if title == "" {
														title = o.ID
													}
													orderRow := ui.ButtonBase().Label(title).Style(s.Of(
														s.Direction(s.Horizontal), s.Width(s.Fill), s.Padding(14, 16),
														s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(12),
														s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
														s.BorderWidth(1), s.BorderColor(chatCanvasBorder),
														s.Hover(s.Background(iui.CardBgHover)), cardMotion,
													))
													orderRow.OnClick(func() { a.openOrderDetail(o.ID) })
													orderRow.Children(func() {
														ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
															ui.Text(title).Style(s.Of(
																s.Font(iui.FontSans), s.FontSize(14.5), s.FontWeight(s.Semibold), s.TextColor(iui.BaseContent),
															))
															ui.Text(orderStatusLabel(o.Status)).Style(s.Of(
																s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Faint),
															))
														})
														ui.Text(fmt.Sprintf("%.2f %s", o.Amount, strings.ToUpper(o.Currency))).Style(s.Of(
															s.Font(iui.FontSans), s.FontSize(14), s.FontWeight(s.Bold), s.TextColor(iui.BaseContent),
														))
													})
												}
											})
										case "invoices":
											we.invoicesTab()
										default:
											list := d.Txs
											if len(list) == 0 {
												iui.EmptyState(iui.EmptyStateOptions{
													Icon:  iui.GlyphIcon(icons.MaterialAccountBalanceWallet),
													Title: locales.WalletEmptyTransactions(),
												})
												return
											}
											now := c.Now()
											locale := c.Locale()
											ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(8))).Children(func() {
												for _, tx := range list {
													item := tx
													title := strings.TrimSpace(item.Remarks)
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
						})
					})
				})
				sv.Style(s.Of(s.Grow(1), s.MinHeight(0)))
			})
		})
		if hasExtra {
			we.dialogs()
		}
	})
}

// transactionDetailPage renders Solian's TransactionDetailScreen. initial
// carries the transaction the list opened; a page opened from a path alone
// fetches it by id.
func (a *App) transactionDetailPage(id string, initial network.Transaction, wide func() bool) {
	c := ui.Current()
	txSig := ui.NewSignalFunc(initial, nil)
	ctx, cancel := context.WithCancel(context.Background())
	ui.OnCleanup(cancel)
	if id != "" {
		if ws, ok := a.session.source.(WalletSource); ok {
			go func() {
				if tx, err := ws.GetTransaction(ctx, id); err == nil && tx.ID != "" {
					c.Post(func() { txSig.Set(tx) })
				}
			}()
		}
	}

	page := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Height(s.Fill), s.Background(iui.Base100),
	))
	page.Children(func() {
		a.subPageHeader(locales.TransactionDetails(), iui.GlyphIcon(icons.MaterialAccountBalanceWallet), nil)

		host := ui.Box().Style(s.Of(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Align(s.Center)))
		host.Children(func() {
			col := ui.Column().Style(s.Of(
				s.Width(s.Fill), s.MaxWidth(640), s.Padding(12, 12, 32, 12), s.Gap(14),
			))
			col.Children(func() {
				ui.Dynamic(func() {
					tx := txSig.Get()
					ui.Column().Style(s.Of(
						s.Width(s.Fill), s.Padding(24), s.Gap(6), s.Align(s.Center),
						s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
					)).Children(func() {
						ui.Text(fmt.Sprintf("%.2f %s", tx.Amount, strings.ToUpper(tx.Currency))).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(32), s.FontWeight(s.Bold), s.TextColor(iui.BaseContent),
						))
						if strings.TrimSpace(tx.Remarks) != "" {
							ui.Text(tx.Remarks).Style(s.Of(
								s.Font(iui.FontSans), s.FontSize(14), s.TextColor(iui.Dim),
							))
						}
					})
					settingsSection(locales.TransactionDetails(), func() {
						infoRow(locales.TransactionStatus(), transactionStatusLabel(tx.Status))
						infoRow(locales.TransactionCurrency(), strings.ToUpper(tx.Currency))
						infoRow(locales.TransactionId(), tx.ID)
					})
				})
			})
		})
	})
}

// transactionStatusLabel names the server's TransactionStatus enum.
func transactionStatusLabel(status int) string {
	switch status {
	case 0:
		return locales.TransactionStatusPending()
	case 1:
		return locales.TransactionStatusFrozen()
	case 2:
		return locales.TransactionStatusConfirmed()
	case 3:
		return locales.TransactionStatusRefunded()
	case 4:
		return locales.TransactionStatusCancelled()
	default:
		return fmt.Sprintf("%d", status)
	}
}

// orderStatusLabel names the server's OrderStatus enum.
func orderStatusLabel(status int) string {
	switch status {
	case 0:
		return locales.OrderStatusUnpaid()
	case 1:
		return locales.OrderStatusPaid()
	case 2:
		return locales.OrderStatusCancelled()
	case 3:
		return locales.OrderStatusFinished()
	case 4:
		return locales.OrderStatusExpired()
	default:
		return fmt.Sprintf("%d", status)
	}
}
