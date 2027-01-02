package ui

import (
	"context"
	"fmt"
	"strings"
	"time"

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

// Semantic wallet colors matching Solian's wallet.dart light/dark palette.
var (
	walletIncomeColor      = s.LightDark(s.Hex("#2E7D32"), s.Hex("#81C784"))
	walletExpenseColor     = s.LightDark(s.Hex("#C62828"), s.Hex("#E57373"))
	walletPendingColor     = s.LightDark(s.Hex("#EF6C00"), s.Hex("#FFB74D"))
	walletFrozenColor      = s.LightDark(s.Hex("#1565C0"), s.Hex("#64B5F6"))
	walletCancelledColor   = s.LightDark(s.Hex("#757575"), s.Hex("#BDBDBD"))
	walletExchangeBadgeBg  = s.LightDark(s.Hex("#ffd8e8"), s.Hex("#5c3248"))
	walletExchangeBadgeInk = s.LightDark(s.Hex("#6b2747"), s.Hex("#ffd8e8"))
)

// walletFormatSuffix formats an amount with k/m suffixes matching Solian's
// formatAmountWithSuffix.
func walletFormatSuffix(amount float64) string {
	abs := amount
	if abs < 0 {
		abs = -abs
	}
	switch {
	case abs >= 1_000_000:
		return fmt.Sprintf("%.2fm", amount/1_000_000)
	case abs >= 1_000:
		return fmt.Sprintf("%.2fk", amount/1_000)
	default:
		return fmt.Sprintf("%.2f", amount)
	}
}

// walletCurrencyShort returns the localized short currency name ("Bits",
// "Golds"), falling back to the raw code.
func walletCurrencyShort(currency string) string {
	return accountQRCurrencyShort(currency)
}

// walletCurrencyIcon returns the Material icon for a wallet currency.
func walletCurrencyIcon(currency string) iui.Icon {
	switch strings.ToLower(strings.TrimSpace(currency)) {
	case "points":
		return iui.GlyphIcon(icons.MaterialSave)
	case "golds":
		return iui.GlyphIcon(icons.MaterialAccountBalance)
	default:
		return iui.GlyphIcon(icons.MaterialMonetizationOn)
	}
}

func walletIsZh(locale string) bool {
	return strings.HasPrefix(strings.ToLower(strings.TrimSpace(locale)), "zh")
}

func walletFormatDateTime(locale string, t time.Time) string {
	if t.IsZero() {
		return "—"
	}
	lt := t.Local()
	if walletIsZh(locale) {
		return fmt.Sprintf("%d年%d月%d日 %02d:%02d", lt.Year(), int(lt.Month()), lt.Day(), lt.Hour(), lt.Minute())
	}
	return lt.Format("Jan 2, 2006 15:04")
}

func walletFormatDayHeading(locale string, t time.Time) string {
	lt := t.Local()
	if walletIsZh(locale) {
		return fmt.Sprintf("%d月%d日", int(lt.Month()), lt.Day())
	}
	return strings.ToUpper(lt.Format("Jan 2"))
}

func walletTxIsIncome(tx network.Transaction, walletID string) bool {
	if walletID != "" && tx.ToWallet != "" {
		return tx.ToWallet == walletID
	}
	if walletID != "" && tx.FromWallet != "" {
		return tx.FromWallet != walletID
	}
	return tx.Amount >= 0
}

func walletTxCounterparty(tx network.Transaction, isIncome bool) string {
	w := tx.PayeeWallet
	if isIncome {
		w = tx.PayerWallet
	}
	if w != nil {
		if w.Account != nil && strings.TrimSpace(w.Account.DisplayName()) != "" {
			return w.Account.DisplayName()
		}
		if strings.TrimSpace(w.Name) != "" {
			return w.Name
		}
	}
	return locales.SystemWallet()
}

func walletTxDescription(tx network.Transaction) string {
	if r := strings.TrimSpace(tx.Remarks); r != "" {
		return r
	}
	return walletTxTypeLabel(tx.Type)
}

func walletTxTypeLabel(typ int) string {
	switch typ {
	case 0:
		return locales.Transfer()
	case 1:
		return locales.Payment()
	default:
		return locales.FundStatusUnknown()
	}
}

func walletTxStatusColor(status int) s.Color {
	switch status {
	case 0:
		return walletPendingColor
	case 1:
		return walletFrozenColor
	case 2:
		return walletIncomeColor
	case 3:
		return walletExpenseColor
	default:
		return walletCancelledColor
	}
}

func walletOrderStatusColor(status int) s.Color {
	switch status {
	case 0:
		return walletPendingColor
	case 1:
		return walletIncomeColor
	case 2:
		return walletCancelledColor
	case 3:
		return walletFrozenColor
	case 4:
		return walletExpenseColor
	default:
		return iui.Dim
	}
}

func walletTxShortStatus(tx network.Transaction) (string, s.Color, bool) {
	switch tx.Status {
	case 0:
		return locales.PendingShort(), walletPendingColor, true
	case 1:
		return locales.FrozenShort(), walletFrozenColor, true
	case 3:
		return locales.RefundedShort(), walletExpenseColor, true
	case 4:
		return locales.CancelledShort(), walletCancelledColor, true
	default:
		if tx.RequireConfirmation {
			return locales.RequireConfirmation(), walletFrozenColor, true
		}
		return "", s.Color{}, false
	}
}

type walletCurrencyDaySum struct {
	currency  string
	inAmount  float64
	outAmount float64
}

type walletTxDayGroup struct {
	date   time.Time
	totals []walletCurrencyDaySum
	items  []network.Transaction
}

func groupWalletTransactionsByDay(items []network.Transaction, walletID string) []walletTxDayGroup {
	if len(items) == 0 {
		return nil
	}
	var groups []walletTxDayGroup
	indexByDay := map[string]int{}
	for _, tx := range items {
		lt := tx.CreatedAt.Local()
		key := lt.Format("2006-01-02")
		idx, ok := indexByDay[key]
		if !ok {
			idx = len(groups)
			indexByDay[key] = idx
			groups = append(groups, walletTxDayGroup{
				date: time.Date(lt.Year(), lt.Month(), lt.Day(), 0, 0, 0, 0, lt.Location()),
			})
		}
		g := &groups[idx]
		g.items = append(g.items, tx)
		isIncome := walletTxIsIncome(tx, walletID)
		cur := strings.ToLower(strings.TrimSpace(tx.Currency))
		found := -1
		for i := range g.totals {
			if g.totals[i].currency == cur {
				found = i
				break
			}
		}
		if found < 0 {
			found = len(g.totals)
			g.totals = append(g.totals, walletCurrencyDaySum{currency: cur})
		}
		if isIncome {
			g.totals[found].inAmount += tx.Amount
		} else {
			g.totals[found].outAmount += tx.Amount
		}
	}
	return groups
}

// walletPage renders Solian's WalletScreen: two-column master/detail layout on
// wide screens, Solar Core hero balance card with wallet switcher, visibility
// toggle, more menu and inline currency dropdown, income/expense stat cards,
// quick action tiles, segmented tabs, date-grouped transactions, and inline
// detail pane.
func (a *App) walletPage(wide func() bool) {
	c := ui.Current()
	_, hasSource := a.session.Source.(WalletSource)
	authed := strings.TrimSpace(a.session.Token) != "" || (hasSource && a.session.Source != nil && isStubSource(a.session.Source))

	selectedTab := ui.NewSignal("transactions")
	txFilter := ui.NewSignal("all")
	ordersMode := ui.NewSignal("orders")
	currency := ui.NewSignal("points")
	balanceVisible := ui.NewSignal(true)
	fullAmount := ui.NewSignal(false)
	selectedWalletID := ui.NewSignal("")
	selectedTx := ui.NewSignalFunc[*network.Transaction](nil, nil)
	selectedOrder := ui.NewSignalFunc[*network.WalletOrder](nil, nil)
	selectedInvoice := ui.NewSignalFunc[*network.WalletInvoice](nil, nil)

	extra, hasExtra := a.session.Source.(WalletExtraSource)
	we := newWalletExtra(a, c, extra, hasExtra, authed, selectedTab, ordersMode, currency)

	// Load full transaction details when a transaction is selected in the wide pane.
	var txFetchGen int
	selectTransaction := func(tx network.Transaction) {
		if !wide() {
			a.openTransaction(tx)
			return
		}
		cp := tx
		selectedOrder.Set(nil)
		selectedInvoice.Set(nil)
		selectedTx.Set(&cp)
		if ws, ok := a.session.Source.(WalletSource); ok && strings.TrimSpace(tx.ID) != "" {
			txFetchGen++
			gen := txFetchGen
			go func() {
				fresh, err := ws.GetTransaction(we.ctx, tx.ID)
				if err != nil || fresh.ID == "" {
					return
				}
				c.Post(func() {
					if gen != txFetchGen {
						return
					}
					fcp := fresh
					selectedTx.Set(&fcp)
				})
			}()
		}
	}

	selectOrder := func(o network.WalletOrder) {
		if !wide() {
			a.openOrderDetail(o.ID)
			return
		}
		cp := o
		selectedTx.Set(nil)
		selectedInvoice.Set(nil)
		selectedOrder.Set(&cp)
	}

	selectInvoice := func(inv network.WalletInvoice) {
		if !wide() {
			we.openInvoice(inv)
			return
		}
		cp := inv
		selectedTx.Set(nil)
		selectedOrder.Set(nil)
		selectedInvoice.Set(&cp)
		if hasExtra && strings.TrimSpace(inv.ID) != "" {
			go func() {
				fresh, err := extra.GetInvoice(we.ctx, inv.ID)
				if err != nil || fresh.ID == "" {
					return
				}
				c.Post(func() {
					cur := selectedInvoice.Peek()
					if cur != nil && cur.ID == inv.ID {
						fcp := fresh
						selectedInvoice.Set(&fcp)
					}
				})
			}()
		}
	}

	resolveActiveWallet := func(wallets []network.Wallet) network.Wallet {
		if id := selectedWalletID.Get(); id != "" {
			for _, w := range wallets {
				if w.ID == id {
					return w
				}
			}
		}
		for _, w := range wallets {
			if w.IsPrimary {
				return w
			}
		}
		if len(wallets) > 0 {
			return wallets[0]
		}
		return network.Wallet{}
	}

	page := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Height(s.Fill),
	))
	page.Children(func() {
		a.subPageHeader(locales.NavWallet(), iui.Icon{}, func() {
			if authed && hasExtra {
				headerIcon(locales.CreateTransfer(), iui.GlyphIcon(icons.MaterialAdd), we.openTransfer)
			}
		})

		if !authed || !hasSource {
			host := ui.Box().Style(s.Of(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Align(s.Center)))
			host.Children(func() {
				feedColumn(func() {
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
				})
			})
			return
		}

		data := a.queries.Wallet.Watch(struct{}{})

		body := ui.Box().Style(s.Of(s.Grow(1), s.Width(s.Fill), s.MinHeight(0)))
		body.Children(func() {
			ui.Errored(func(err error, reset func()) {
				ui.Box().Style(s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center))).Children(func() {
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
				})
			}, func() {
				ui.Loading(func() {
					ui.Box().Style(s.Of(s.Width(s.Fill), s.Align(s.Center))).Children(func() {
						feedColumn(func() {
							iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonFeed, Rows: 3})
						})
					})
				}, func() {
					ui.Dynamic(func() {
						d := data.Get()
						isWide := wide()
						activeWallet := resolveActiveWallet(d.Wallets)

						// Render the left/main wallet column.
						renderMainColumn := func() {
							sv := iui.ScrollView(iui.ScrollOptions{Extent: 28, Color: iui.Base100}, func() {
								padH := float32(16)
								if !isWide {
									padH = 0
								}
								ui.Column().Style(s.Of(
									s.Width(s.Fill), s.Gap(12),
									s.Padding(8, padH, 32+a.bottomNavClearance(c), padH),
								)).Children(func() {
									// Hero Balance Card.
									walletBalanceCard(
										c, d.Wallets, activeWallet, selectedWalletID,
										currency, balanceVisible, fullAmount, we, isWide,
									)

									// Income / Expense stats & Quick Actions.
									if hasExtra {
										we.statsRow()
										we.quickActions()
									}

									// Primary Segmented Tabs: Transactions / My Funds / Orders.
									tabs := []iui.Tab{
										{Key: "transactions", Label: locales.WalletTransactions()},
										{Key: "funds", Label: locales.WalletFunds()},
										{Key: "orders", Label: locales.WalletOrders()},
									}
									iui.SegmentedTabs(selectedTab, tabs, iui.TabBoxOptions{Label: locales.NavWallet()})

									// Active tab body.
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
											if hasExtra {
												iui.SegmentedTabs(ordersMode, []iui.Tab{
													{Key: "orders", Label: locales.WalletOrders()},
													{Key: "invoices", Label: locales.WalletInvoices()},
												}, iui.TabBoxOptions{Label: locales.WalletOrders()})
											}
											ui.Dynamic(func() {
												if hasExtra && ordersMode.Get() == "invoices" {
													we.invoicesTab(isWide, selectedInvoice, selectInvoice)
													return
												}
												list := d.Orders
												if len(list) == 0 {
													iui.EmptyState(iui.EmptyStateOptions{
														Icon:  iui.GlyphIcon(icons.MaterialShoppingBag),
														Title: locales.WalletEmptyOrders(),
													})
													return
												}
												locale := c.Locale()
												selOrd := selectedOrder.Get()
												ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(8))).Children(func() {
													for _, o := range list {
														ord := o
														isSel := isWide && selOrd != nil && selOrd.ID == ord.ID
														walletOrderRow(locale, ord, isSel, func() { selectOrder(ord) })
													}
												})
											})

										default:
											// Transaction direction sub-filter: All / Income / Expense.
											iui.SegmentedTabs(txFilter, []iui.Tab{
												{Key: "all", Label: locales.All()},
												{Key: "income", Label: locales.Income()},
												{Key: "expense", Label: locales.Expense()},
											}, iui.TabBoxOptions{Label: locales.WalletTransactions()})

											ui.Dynamic(func() {
												filter := txFilter.Get()
												var filtered []network.Transaction
												for _, tx := range d.Txs {
													isInc := walletTxIsIncome(tx, activeWallet.ID)
													if filter == "income" && !isInc {
														continue
													}
													if filter == "expense" && isInc {
														continue
													}
													filtered = append(filtered, tx)
												}
												if len(filtered) == 0 {
													iui.EmptyState(iui.EmptyStateOptions{
														Icon:  iui.GlyphIcon(icons.MaterialReceiptLong),
														Title: locales.WalletEmptyTransactions(),
													})
													return
												}
												locale := c.Locale()
												selTx := selectedTx.Get()
												groups := groupWalletTransactionsByDay(filtered, activeWallet.ID)
												ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(8))).Children(func() {
													for gi, grp := range groups {
														walletDayHeaderRow(locale, grp, gi == 0)
														for _, tx := range grp.items {
															item := tx
															isInc := walletTxIsIncome(item, activeWallet.ID)
															isSel := isWide && selTx != nil && selTx.ID == item.ID
															walletTransactionRow(item, isInc, isSel, func() { selectTransaction(item) })
														}
													}
												})
											})
										}
									})
								})
							})
							sv.Style(s.Of(s.Grow(1), s.MinHeight(0), s.Width(s.Fill)))
						}

						if !isWide {
							ui.Box().Style(s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center))).Children(func() {
								feedColumn(renderMainColumn)
							})
							return
						}

						// Wide master-detail split layout matching Solian desktop.
						ui.Row().Style(s.Of(
							s.Direction(s.Horizontal), s.Width(s.Fill), s.Height(s.Fill),
							s.MinHeight(0), s.Gap(12),
						)).Children(func() {
							// Left column (wallet summary + ledger).
							ui.Column().Style(s.Of(
								s.Width(s.Fill), s.MaxWidth(540), s.MinWidth(360),
								s.Height(s.Fill), s.MinHeight(0),
							)).Children(renderMainColumn)

							// Right detail surface card.
							ui.Box().Style(s.Of(
								s.Grow(1), s.MinWidth(0), s.Height(s.Fill), s.MinHeight(0),
								s.Padding(8, 12, 12, 0),
							)).Children(func() {
								detailCard := ui.Box().Style(s.Of(
									s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0),
									s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
									s.Overflow(s.Clip),
								))
								detailCard.Children(func() {
									ui.Dynamic(func() {
										if inv := selectedInvoice.Get(); inv != nil {
											we.invoiceDetailPane(inv, func(updated network.WalletInvoice) {
												cp := updated
												selectedInvoice.Set(&cp)
											})
											return
										}
										if ord := selectedOrder.Get(); ord != nil {
											a.walletOrderDetailPane(c.Locale(), *ord)
											return
										}
										if tx := selectedTx.Get(); tx != nil {
											a.transactionDetailContent(*tx, activeWallet.ID, true)
											return
										}
										walletEmptyDetailPlaceholder(selectedTab.Get(), ordersMode.Get())
									})
								})
							})
						})
					})
				})
			})
		})

		if hasExtra {
			we.dialogs()
		}
	})
}

// walletBalanceCard draws Solian's lavender/indigo Solar Core balance card:
// top row (wallet switcher pill + visibility toggle + more menu),
// big abbreviated balance + inline currency dropdown pill,
// bottom row (copyable public ID pill + optional held balance pill).
func walletBalanceCard(
	c *ui.Context,
	wallets []network.Wallet,
	wallet network.Wallet,
	selectedWalletID *ui.Signal[string],
	currency *ui.Signal[string],
	balanceVisible *ui.Signal[bool],
	fullAmount *ui.Signal[bool],
	we *walletExtra,
	isWide bool,
) {
	walletMenuOpen := ui.NewSignal(false)
	moreMenuOpen := ui.NewSignal(false)
	currencyMenuOpen := ui.NewSignal(false)

	// Build available currency list (always include points & golds plus any extra pockets).
	currencies := []string{"points", "golds"}
	seen := map[string]bool{"points": true, "golds": true}
	for _, p := range wallet.Pockets {
		k := strings.ToLower(strings.TrimSpace(p.Currency))
		if k != "" && !seen[k] {
			seen[k] = true
			currencies = append(currencies, k)
		}
	}

	fg := iui.PrimaryContainerContent
	chipBg := fg.Alpha(0.12)
	chipHover := fg.Alpha(0.18)

	padV := float32(20)
	padH := float32(22)
	if isWide {
		padV = 22
		padH = 24
	}

	card := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Padding(padV, padH), s.Gap(16),
		s.Radius(iui.RadiusCard), s.Background(iui.PrimaryContainer),
	))
	card.Children(func() {
		// Top row: wallet switcher pill + visibility eye + more menu.
		ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Width(s.Fill),
			s.Align(s.Center), s.Gap(6),
		)).Children(func() {
			// Wallet switcher pill.
			walletLabel := strings.TrimSpace(wallet.Name)
			if walletLabel == "" {
				walletLabel = locales.WalletBalance()
			}
			walletIcon := icons.MaterialAccountBalanceWallet
			if wallet.RealmID != "" {
				walletIcon = icons.MaterialWorkspaces
			} else if wallet.IsPrimary {
				walletIcon = icons.MaterialStar
			}
			wMenu := ui.MenuBase(walletMenuOpen)
			wMenu.Trigger.Label(walletLabel).Style(s.Of(
				s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6),
				s.Padding(6, 10, 6, 12), s.Radius(iui.RadiusCapsule),
				s.Background(chipBg), s.Hover(s.Background(chipHover)),
				cardMotion,
			))
			wMenu.Trigger.Children(func() {
				iui.GlyphIcon(walletIcon).Element(15).Style(s.Of(s.Width(15), s.Height(15), s.TextColor(fg)))
				ui.Text(walletLabel).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(13.5), s.FontWeight(s.Bold),
					s.TextColor(fg), s.SingleLine(true),
				))
				iui.GlyphIcon(icons.MaterialUnfoldMore).Element(15).Style(s.Of(s.Width(15), s.Height(15), s.TextColor(fg.Alpha(0.72))))
			})
			wMenu.Popup(func(panel ui.Element) {
				walletMenuPanelStyle(panel, 220)
				for _, w := range wallets {
					item := w
					name := strings.TrimSpace(item.Name)
					if name == "" {
						name = locales.PersonalWallet()
					}
					row := wMenu.Item().Label(name).Style(walletMenuItemStyle(item.ID == wallet.ID))
					row.OnClick(func() {
						selectedWalletID.Set(item.ID)
						walletMenuOpen.Set(false)
					})
					row.Children(func() {
						ic := icons.MaterialAccountBalanceWallet
						if item.RealmID != "" {
							ic = icons.MaterialWorkspaces
						} else if item.IsPrimary {
							ic = icons.MaterialStar
						}
						iui.GlyphIcon(ic).Element(16).Style(s.Of(s.Width(16), s.Height(16), s.TextColor(iui.Dim)))
						ui.Text(name).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(13.5), s.FontWeight(s.Semibold),
							s.TextColor(iui.BaseContent), s.SingleLine(true),
						))
					})
				}
			})

			// Visibility toggle button.
			ui.Dynamic(func() {
				vis := balanceVisible.Get()
				label := locales.WalletHideBalance()
				ic := icons.MaterialVisibility
				if !vis {
					label = locales.WalletShowBalance()
					ic = icons.MaterialVisibilityOff
				}
				btn := ui.ButtonBase().Label(label).Tooltip(label).Style(s.Of(
					s.Width(32), s.Height(32), s.Radius(iui.RadiusCapsule),
					s.Align(s.Center), s.Justify(s.Center),
					s.Background(s.Transparent), s.Hover(s.Background(chipBg)),
					cardMotion,
				))
				btn.OnClick(func() { balanceVisible.Set(!balanceVisible.Peek()) })
				btn.Children(func() {
					iui.GlyphIcon(ic).Element(19).Style(s.Of(s.Width(19), s.Height(19), s.TextColor(fg)))
				})
			})

			// More options menu (...).
			mMenu := ui.MenuBase(moreMenuOpen)
			mMenu.Trigger.Label(locales.More()).Style(s.Of(
				s.Width(32), s.Height(32), s.Radius(iui.RadiusCapsule),
				s.Align(s.Center), s.Justify(s.Center),
				s.Background(s.Transparent), s.Hover(s.Background(chipBg)),
				cardMotion,
			))
			mMenu.Trigger.Children(func() {
				iui.GlyphIcon(icons.MaterialMoreHoriz).Element(19).Style(s.Of(s.Width(19), s.Height(19), s.TextColor(fg)))
			})
			mMenu.Popup(func(panel ui.Element) {
				walletMenuPanelStyle(panel, 210)
				if balanceVisible.Get() {
					exp := fullAmount.Get()
					lbl := locales.ExpandAmount()
					if exp {
						lbl = locales.CollapseAmount()
					}
					row := mMenu.Item().Label(lbl).Style(walletMenuItemStyle(false))
					row.OnClick(func() {
						fullAmount.Set(!fullAmount.Peek())
						moreMenuOpen.Set(false)
					})
					row.Children(func() {
						iui.GlyphIcon(icons.MaterialUnfoldMore).Element(16).Style(s.Of(s.Width(16), s.Height(16), s.TextColor(iui.Dim)))
						ui.Text(lbl).Style(s.Of(s.Font(iui.FontSans), s.FontSize(13.5), s.TextColor(iui.BaseContent)))
					})
				}
				if wallet.ID != "" {
					row := mMenu.Item().Label(locales.WalletCopyId()).Style(walletMenuItemStyle(false))
					row.OnClick(func() {
						c.WriteClipboard(wallet.ID)
						showSnackbar(c, locales.WalletIdCopied())
						moreMenuOpen.Set(false)
					})
					row.Children(func() {
						iui.GlyphIcon(icons.MaterialKey).Element(16).Style(s.Of(s.Width(16), s.Height(16), s.TextColor(iui.Dim)))
						ui.Text(locales.WalletCopyId()).Style(s.Of(s.Font(iui.FontSans), s.FontSize(13.5), s.TextColor(iui.BaseContent)))
					})
				}
				pubID := strings.TrimSpace(wallet.PublicID)
				if pubID == "" && we != nil {
					if cw := we.current.Get(); cw != nil {
						pubID = strings.TrimSpace(cw.PublicID)
					}
				}
				if pubID != "" {
					row := mMenu.Item().Label(locales.WalletCopyPublicId()).Style(walletMenuItemStyle(false))
					row.OnClick(func() {
						c.WriteClipboard(pubID)
						showSnackbar(c, locales.WalletPublicIdCopied())
						moreMenuOpen.Set(false)
					})
					row.Children(func() {
						iui.GlyphIcon(icons.MaterialContentCopy).Element(16).Style(s.Of(s.Width(16), s.Height(16), s.TextColor(iui.Dim)))
						ui.Text(locales.WalletCopyPublicId()).Style(s.Of(s.Font(iui.FontSans), s.FontSize(13.5), s.TextColor(iui.BaseContent)))
					})
				}
			})
		})

		// Middle row: big bold abbreviated amount + inline currency dropdown pill.
		ui.Dynamic(func() {
			cur := currency.Get()
			amount := wallet.PocketAmount(cur)
			amountText := "••••••"
			if balanceVisible.Get() {
				if fullAmount.Get() {
					amountText = fmt.Sprintf("%.2f", amount)
				} else {
					amountText = walletFormatSuffix(amount)
				}
			}
			amountSize := float32(38)
			if isWide {
				amountSize = 42
			}
			ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Width(s.Fill), s.Wrap(true),
				s.Align(s.Center), s.GapX(12), s.GapY(8),
			)).Children(func() {
				ui.Text(amountText).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(amountSize), s.FontWeight(s.Bold),
					s.LetterSpacing(-1.2), s.LineHeight(1.05), s.TextColor(fg),
				))

				// Inline currency dropdown pill ([icon] Bits ⌄).
				cMenu := ui.MenuBase(currencyMenuOpen)
				shortName := walletCurrencyShort(cur)
				cMenu.Trigger.Label(shortName).Style(s.Of(
					s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6),
					s.Padding(6, 10, 6, 12), s.Radius(iui.RadiusCapsule),
					s.Background(chipBg), s.Hover(s.Background(chipHover)),
					cardMotion,
				))
				cMenu.Trigger.Children(func() {
					walletCurrencyIcon(cur).Element(15).Style(s.Of(s.Width(15), s.Height(15), s.TextColor(fg)))
					ui.Text(shortName).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(13.5), s.FontWeight(s.Bold),
						s.TextColor(fg), s.SingleLine(true),
					))
					iui.GlyphIcon(icons.MaterialKeyboardArrowDown).Element(16).Style(s.Of(s.Width(16), s.Height(16), s.TextColor(fg)))
				})
				cMenu.Popup(func(panel ui.Element) {
					walletMenuPanelStyle(panel, 160)
					for _, code := range currencies {
						cc := code
						label := walletCurrencyShort(cc)
						row := cMenu.Item().Label(label).Style(walletMenuItemStyle(strings.EqualFold(cur, cc)))
						row.OnClick(func() {
							currency.Set(cc)
							currencyMenuOpen.Set(false)
						})
						row.Children(func() {
							walletCurrencyIcon(cc).Element(16).Style(s.Of(s.Width(16), s.Height(16), s.TextColor(iui.Dim)))
							ui.Text(label).Style(s.Of(
								s.Font(iui.FontSans), s.FontSize(13.5), s.FontWeight(s.Semibold),
								s.TextColor(iui.BaseContent), s.SingleLine(true),
							))
						})
					}
				})
			})
		})

		// Bottom row: public ID pill + optional held amount pill.
		ui.Dynamic(func() {
			pubID := strings.TrimSpace(wallet.PublicID)
			if pubID == "" && we != nil {
				if cw := we.current.Get(); cw != nil {
					pubID = strings.TrimSpace(cw.PublicID)
				}
			}
			cur := currency.Get()
			held := wallet.PocketHeldAmount(cur)
			showHeld := held > 0 && balanceVisible.Get()
			if pubID == "" && !showHeld {
				return
			}
			ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Width(s.Fill), s.Wrap(true),
				s.Align(s.Center), s.GapX(8), s.GapY(6),
			)).Children(func() {
				if pubID != "" {
					btn := ui.ButtonBase().Label(pubID).Style(s.Of(
						s.Direction(s.Horizontal), s.Padding(5, 12), s.Gap(6), s.Align(s.Center),
						s.Radius(iui.RadiusCapsule), s.Background(fg.Alpha(0.10)),
						s.Hover(s.Background(fg.Alpha(0.18))), cardMotion,
					))
					btn.OnClick(func() {
						c.WriteClipboard(pubID)
						showSnackbar(c, locales.WalletPublicIdCopied())
					})
					btn.Children(func() {
						iui.GlyphIcon(icons.MaterialTag).Element(13).Style(s.Of(s.Width(13), s.Height(13), s.TextColor(fg.Alpha(0.78))))
						ui.Text(pubID).Style(s.Of(
							s.Font(iui.FontMono), s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(fg.Alpha(0.85)),
						))
						iui.GlyphIcon(icons.MaterialContentCopy).Element(12).Style(s.Of(s.Width(12), s.Height(12), s.TextColor(fg.Alpha(0.65))))
					})
				}
				if showHeld {
					ui.Row().Style(s.Of(
						s.Direction(s.Horizontal), s.Padding(5, 12), s.Gap(5), s.Align(s.Center),
						s.Radius(iui.RadiusCapsule), s.Background(iui.Error.Alpha(0.16)),
					)).Children(func() {
						iui.GlyphIcon(icons.MaterialLock).Element(13).Style(s.Of(s.Width(13), s.Height(13), s.TextColor(iui.Error)))
						ui.Text(fmt.Sprintf("%s: %s %s", locales.Held(), walletFormatSuffix(held), walletCurrencyShort(cur))).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(iui.Error),
						))
					})
				}
			})
		})
	})
}

func walletMenuPanelStyle(panel ui.Element, width float32) {
	panel.Style(s.Of(
		s.Width(width), s.Padding(6), s.Radius(iui.RadiusCard),
		s.Background(iui.Base200), s.Font(iui.FontSans), s.FontSize(13),
		s.Shadow(s.BoxShadow{Y: 16, Blur: 36, Spread: -18, Color: s.RGBA(0, 0, 0, 0.35)}),
		cardMotion,
		s.Enter(s.Opacity(0), s.Y(-4), s.Scale(0.95)),
		s.Exit(s.Opacity(0), s.Y(-2), s.Scale(0.97)),
	))
}

func walletMenuItemStyle(active bool) s.Attr {
	bg := s.Transparent
	if active {
		bg = iui.PrimaryContainer.Alpha(0.55)
	}
	return s.Of(
		s.Direction(s.Horizontal), s.Width(s.Fill), s.Padding(8, 10), s.Gap(8),
		s.Align(s.Center), s.Radius(iui.RadiusControl),
		s.Background(bg), s.Hover(s.Background(iui.CardBgHover)), cardMotion,
	)
}

// walletDayHeaderRow draws the date heading and per-currency net +/- badges
// above each day's transactions, matching Solian's _buildDayHeader.
func walletDayHeaderRow(locale string, grp walletTxDayGroup, isFirst bool) {
	padTop := float32(12)
	if isFirst {
		padTop = 2
	}
	ui.Row().Style(s.Of(
		s.Direction(s.Horizontal), s.Width(s.Fill),
		s.Padding(padTop, 4, 2, 4),
		s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8),
	)).Children(func() {
		ui.Text(walletFormatDayHeading(locale, grp.date)).Style(s.Of(
			s.Font(iui.FontSans), s.FontSize(12), s.FontWeight(s.Bold),
			s.TextColor(iui.Dim), s.NoWrap(true),
		))
		ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), s.Wrap(true), s.Justify(s.End),
		)).Children(func() {
			for _, tot := range grp.totals {
				if tot.inAmount > 0 {
					walletDayNetPill("+", tot.inAmount, tot.currency, walletIncomeColor)
				}
				if tot.outAmount > 0 {
					walletDayNetPill("-", tot.outAmount, tot.currency, walletExpenseColor)
				}
			}
		})
	})
}

func walletDayNetPill(sign string, amount float64, currency string, color s.Color) {
	ui.Row().Style(s.Of(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(3),
		s.Padding(3, 8), s.Radius(iui.RadiusCapsule),
		s.Background(color.Alpha(0.12)),
	)).Children(func() {
		ui.Text(sign + walletFormatSuffix(amount)).Style(s.Of(
			s.Font(iui.FontSans), s.FontSize(11.5), s.FontWeight(s.Bold), s.TextColor(color), s.NoWrap(true),
		))
		ui.Text(walletCurrencyShort(currency)).Style(s.Of(
			s.Font(iui.FontSans), s.FontSize(10.5), s.FontWeight(s.Semibold), s.TextColor(iui.Dim), s.NoWrap(true),
		))
	})
}

// walletTransactionRow draws one Solian transaction card: 40x40 colored
// direction circle, counterparty + description·time, and signed amount + unit.
func walletTransactionRow(tx network.Transaction, isIncome, isSelected bool, onClick func()) {
	amountColor := walletExpenseColor
	dirIcon := icons.MaterialArrowUpwardAlt
	sign := "-"
	if isIncome {
		amountColor = walletIncomeColor
		dirIcon = icons.MaterialArrowDownwardAlt
		sign = "+"
	}
	bg := iui.CardBg
	hoverBg := iui.CardBgHover
	if isSelected {
		bg = iui.PrimaryContainer.Alpha(0.78)
		hoverBg = iui.PrimaryContainer.Alpha(0.88)
	}
	counterparty := walletTxCounterparty(tx, isIncome)
	desc := walletTxDescription(tx)
	sub := desc
	if !tx.CreatedAt.IsZero() {
		sub = fmt.Sprintf("%s · %s", desc, tx.CreatedAt.Local().Format("15:04"))
	}

	row := ui.ButtonBase().Label(desc).Style(s.Of(
		s.Direction(s.Horizontal), s.Width(s.Fill), s.Padding(12, 16),
		s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(12),
		s.Radius(iui.RadiusCard), s.Background(bg),
		s.Hover(s.Background(hoverBg)),
		s.Pressed(s.Background(iui.PillBg)),
		cardMotion,
	))
	row.OnClick(onClick)
	row.Children(func() {
		// Directional icon circle.
		ui.Box().Style(s.Of(
			s.Width(40), s.Height(40), s.Radius(iui.RadiusCapsule),
			s.Background(amountColor.Alpha(0.14)), s.NoShrink(true),
			s.Align(s.Center), s.Justify(s.Center),
		)).Children(func() {
			iui.GlyphIcon(dirIcon).Element(20).Style(s.Of(s.Width(20), s.Height(20), s.TextColor(amountColor)))
		})

		// Counterparty + description·time.
		ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
			ui.Text(counterparty).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(14.5), s.FontWeight(s.Semibold),
				s.TextColor(iui.BaseContent), s.SingleLine(true),
			))
			ui.Text(sub).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.Dim), s.SingleLine(true),
			))
		})

		// Amount + currency unit + optional non-confirmed status dot.
		ui.Column().Style(s.Of(s.Align(s.End), s.Gap(3), s.NoShrink(true))).Children(func() {
			ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4))).Children(func() {
				ui.Text(sign + walletFormatSuffix(tx.Amount)).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(14.5), s.FontWeight(s.Bold),
					s.TextColor(amountColor), s.NoWrap(true),
				))
				ui.Text(walletCurrencyShort(tx.Currency)).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(12), s.FontWeight(s.Semibold),
					s.TextColor(iui.Dim), s.NoWrap(true),
				))
			})
			if stText, stColor, ok := walletTxShortStatus(tx); ok {
				walletStatusDot(stText, stColor)
			}
		})
	})
}

func walletStatusDot(text string, color s.Color) {
	ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4))).Children(func() {
		ui.Box().Style(s.Of(s.Width(6), s.Height(6), s.Radius(iui.RadiusCapsule), s.Background(color)))
		ui.Text(text).Style(s.Of(
			s.Font(iui.FontSans), s.FontSize(10.5), s.FontWeight(s.Bold), s.TextColor(color), s.NoWrap(true),
		))
	})
}

func walletStatusPill(text string, color s.Color) {
	ui.Row().Style(s.Of(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(5),
		s.Padding(3, 8), s.Radius(iui.RadiusCapsule), s.Background(color.Alpha(0.14)),
	)).Children(func() {
		ui.Box().Style(s.Of(s.Width(6), s.Height(6), s.Radius(iui.RadiusCapsule), s.Background(color)))
		ui.Text(text).Style(s.Of(
			s.Font(iui.FontSans), s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(color), s.NoWrap(true),
		))
	})
}

// walletOrderRow draws one order tile matching Solian's _buildPurchaseOrdersList.
func walletOrderRow(locale string, o network.WalletOrder, isSelected bool, onClick func()) {
	title := strings.TrimSpace(o.Remarks)
	if title == "" {
		if h := orderHumanizeIdentifier(o.AppIdentifier); h != "" {
			title = h
		} else {
			title = o.ID
		}
	}
	sub := walletFormatDateTime(locale, o.CreatedAt)
	if m := orderHumanizeIdentifier(o.AppIdentifier); m != "" && m != title {
		sub = m + " · " + sub
	}
	bg := iui.CardBg
	hoverBg := iui.CardBgHover
	if isSelected {
		bg = iui.PrimaryContainer.Alpha(0.78)
		hoverBg = iui.PrimaryContainer.Alpha(0.88)
	}
	stColor := walletOrderStatusColor(o.Status)

	row := ui.ButtonBase().Label(title).Style(s.Of(
		s.Direction(s.Horizontal), s.Width(s.Fill), s.Padding(12, 16),
		s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(12),
		s.Radius(iui.RadiusCard), s.Background(bg),
		s.Hover(s.Background(hoverBg)), s.Pressed(s.Background(iui.PillBg)),
		cardMotion,
	))
	row.OnClick(onClick)
	row.Children(func() {
		ui.Box().Style(s.Of(
			s.Width(40), s.Height(40), s.Radius(iui.RadiusCapsule),
			s.Background(iui.PrimaryContainer), s.NoShrink(true),
			s.Align(s.Center), s.Justify(s.Center),
		)).Children(func() {
			iui.GlyphIcon(icons.MaterialShoppingBag).Element(20).Style(s.Of(
				s.Width(20), s.Height(20), s.TextColor(iui.PrimaryContainerContent),
			))
		})
		ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
			ui.Text(title).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(14.5), s.FontWeight(s.Semibold),
				s.TextColor(iui.BaseContent), s.SingleLine(true),
			))
			ui.Text(sub).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim), s.SingleLine(true),
			))
		})
		ui.Column().Style(s.Of(s.Align(s.End), s.Gap(4), s.NoShrink(true))).Children(func() {
			ui.Text(fmt.Sprintf("%s %s", walletFormatSuffix(o.Amount), walletCurrencyShort(o.Currency))).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(14), s.FontWeight(s.Bold),
				s.TextColor(iui.BaseContent), s.NoWrap(true),
			))
			walletStatusPill(orderStatusLabel(o.Status), stColor)
		})
	})
}

func walletEmptyDetailPlaceholder(tab, ordersMode string) {
	icon := iui.GlyphIcon(icons.MaterialReceiptLong)
	title := locales.SelectTransaction()
	body := locales.SelectTransactionHint()
	if tab == "orders" {
		if ordersMode == "invoices" {
			icon = iui.GlyphIcon(icons.MaterialRequestQuote)
			title = locales.WalletSelectInvoice()
			body = locales.WalletSelectInvoiceHint()
		} else {
			icon = iui.GlyphIcon(icons.MaterialShoppingBag)
			title = locales.WalletSelectOrder()
			body = locales.WalletSelectOrderHint()
		}
	}
	ui.Box().Style(s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center))).Children(func() {
		iui.EmptyState(iui.EmptyStateOptions{
			Icon:  icon,
			Title: title,
			Body:  body,
		})
	})
}

// walletOrderDetailPane shows a summary of a selected order in the wide right
// pane with a button to open the full order payment page.
func (a *App) walletOrderDetailPane(locale string, o network.WalletOrder) {
	sv := iui.ScrollView(iui.ScrollOptions{Extent: 28, Color: iui.CardBg}, func() {
		ui.Box().Style(s.Of(s.Width(s.Fill), s.Align(s.Center))).Children(func() {
			ui.Column().Style(s.Of(s.Width(s.Fill), s.MaxWidth(640), s.Padding(32, 32), s.Gap(20))).Children(func() {
				ui.Column().Style(s.Of(s.Width(s.Fill), s.Align(s.Center), s.Gap(10))).Children(func() {
					ui.Box().Style(s.Of(
						s.Width(56), s.Height(56), s.Radius(iui.RadiusCapsule),
						s.Background(iui.PrimaryContainer), s.Align(s.Center), s.Justify(s.Center),
					)).Children(func() {
						iui.GlyphIcon(icons.MaterialShoppingBag).Element(26).Style(s.Of(
							s.Width(26), s.Height(26), s.TextColor(iui.PrimaryContainerContent),
						))
					})
					ui.Text(fmt.Sprintf("%s %s", walletFormatSuffix(o.Amount), walletCurrencyShort(o.Currency))).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(30), s.FontWeight(s.Bold), s.TextColor(iui.BaseContent),
					))
					walletStatusPill(orderStatusLabel(o.Status), walletOrderStatusColor(o.Status))
				})
				walletDetailSection(locales.Details(), func() {
					if m := orderHumanizeIdentifier(o.AppIdentifier); m != "" {
						walletDetailKVRow(locales.WalletMerchant(), m)
					}
					walletDetailKVRow(locales.Date(), walletFormatDateTime(locale, o.CreatedAt))
					walletDetailKVRow(locales.TransactionCurrency(), walletCurrencyShort(o.Currency))
					if strings.TrimSpace(o.Remarks) != "" {
						walletDetailKVRow(locales.Remarks(), o.Remarks)
					}
				})
				ui.Box().Style(s.Of(s.Width(s.Fill), s.Align(s.Center))).Children(func() {
					iui.ButtonPrimary(locales.OpenInNewPage(), iui.ButtonOptions{
						Size:    iui.SizeSmall,
						OnClick: func() { a.openOrderDetail(o.ID) },
					})
				})
			})
		})
	})
	sv.Style(s.Of(s.Width(s.Fill), s.Height(s.Fill)))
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
		if ws, ok := a.session.Source.(WalletSource); ok {
			go func() {
				if tx, err := ws.GetTransaction(ctx, id); err == nil && tx.ID != "" {
					c.Post(func() { txSig.Set(tx) })
				}
			}()
		}
	}

	page := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Height(s.Fill),
	))
	page.Children(func() {
		a.subPageHeader(locales.TransactionDetails(), iui.GlyphIcon(icons.MaterialAccountBalanceWallet), nil)
		host := ui.Box().Style(s.Of(s.Grow(1), s.Width(s.Fill), s.MinHeight(0)))
		host.Children(func() {
			ui.Dynamic(func() {
				a.transactionDetailContent(txSig.Get(), "", false)
			})
		})
	})
}

// transactionDetailContent renders Solian's TransactionDetail receipt, shared
// by the wide right-hand pane and the standalone transaction detail page.
func (a *App) transactionDetailContent(tx network.Transaction, currentWalletID string, embedded bool) {
	c := ui.Current()
	locale := c.Locale()
	isIncome := walletTxIsIncome(tx, currentWalletID)
	amountColor := walletExpenseColor
	dirIcon := icons.MaterialArrowUpwardAlt
	typeHeading := locales.Expense()
	sign := "-"
	if isIncome {
		amountColor = walletIncomeColor
		dirIcon = icons.MaterialArrowDownwardAlt
		typeHeading = locales.Income()
		sign = "+"
	}
	statusColor := walletTxStatusColor(tx.Status)
	refsOpen := ui.NewSignal(false)

	scrollBg := iui.Base100
	if embedded {
		scrollBg = iui.CardBg
	}
	sv := iui.ScrollView(iui.ScrollOptions{Extent: 28, Color: scrollBg}, func() {
		ui.Box().Style(s.Of(s.Width(s.Fill), s.Align(s.Center))).Children(func() {
			ui.Column().Style(s.Of(
				s.Width(s.Fill), s.MaxWidth(640), s.Padding(28, 32, 40, 32), s.Gap(24),
			)).Children(func() {
				// Centered amount hero header.
				ui.Column().Style(s.Of(s.Width(s.Fill), s.Align(s.Center), s.Gap(8))).Children(func() {
					ui.Box().Style(s.Of(
						s.Width(56), s.Height(56), s.Radius(iui.RadiusCapsule),
						s.Background(iui.PillBg), s.Align(s.Center), s.Justify(s.Center),
					)).Children(func() {
						iui.GlyphIcon(dirIcon).Element(26).Style(s.Of(s.Width(26), s.Height(26), s.TextColor(iui.Dim)))
					})
					ui.Text(typeHeading).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(12.5), s.FontWeight(s.Bold),
						s.TextColor(iui.Dim), s.MarginTop(6),
					))
					ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Baseline), s.Gap(6))).Children(func() {
						ui.Text(sign + walletFormatSuffix(tx.Amount)).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(34), s.FontWeight(s.Bold),
							s.LetterSpacing(-0.6), s.TextColor(amountColor),
						))
						ui.Text(walletCurrencyShort(tx.Currency)).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(16), s.FontWeight(s.Semibold),
							s.TextColor(iui.Dim),
						))
					})
					ui.Text(walletFormatDateTime(locale, tx.CreatedAt)).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(iui.Dim),
					))
					// Status indicator dot + label.
					ui.Row().Style(s.Of(
						s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), s.MarginTop(10),
					)).Children(func() {
						ui.Box().Style(s.Of(s.Width(8), s.Height(8), s.Radius(iui.RadiusCapsule), s.Background(statusColor)))
						ui.Text(transactionStatusLabel(tx.Status)).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(12.5), s.FontWeight(s.Bold), s.TextColor(statusColor),
						))
					})
				})

				// Transaction info section.
				walletDetailSection(locales.TransactionInfo(), func() {
					walletDetailKVRow(locales.Date(), walletFormatDateTime(locale, tx.CreatedAt))
					walletDetailKVRow(locales.TransactionType(), walletTxTypeLabel(tx.Type))
					walletDetailKVRow(locales.TransactionCurrency(), walletCurrencyShort(tx.Currency))
				})

				// Lifecycle details section (shown when any lifecycle metadata is present).
				if tx.IsFrozen || tx.RequireConfirmation || tx.FrozenAt != nil || tx.ExpiresAt != nil || tx.ConfirmedAt != nil {
					walletDetailSection(locales.LifecycleDetails(), func() {
						if tx.IsFrozen {
							walletDetailKVRow(locales.FreezeTransfer(), locales.Yes())
						}
						if tx.RequireConfirmation {
							walletDetailKVRow(locales.RequireConfirmation(), locales.Yes())
						}
						if tx.FrozenAt != nil {
							walletDetailKVRow(locales.FrozenAt(), walletFormatDateTime(locale, *tx.FrozenAt))
						}
						if tx.ExpiresAt != nil {
							walletDetailKVRow(locales.ExpiresAt(), walletFormatDateTime(locale, *tx.ExpiresAt))
						}
						if tx.ConfirmedAt != nil {
							walletDetailKVRow(locales.ConfirmedAt(), walletFormatDateTime(locale, *tx.ConfirmedAt))
						}
					})
				}

				// Participants section.
				walletDetailSection(locales.Participants(), func() {
					walletParticipantRow(icons.MaterialArrowOutward, locales.FromLabel(), tx.PayerWallet)
					walletParticipantRow(icons.MaterialCallReceived, locales.ToLabel(), tx.PayeeWallet)
				})

				// Remarks section.
				if strings.TrimSpace(tx.Remarks) != "" {
					walletDetailSection(locales.Remarks(), func() {
						ui.Text(tx.Remarks).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(14), s.LineHeight(1.5), s.TextColor(iui.BaseContent),
						))
					})
				}

				// Collapsible References & IDs section.
				type refEntry struct {
					label string
					value string
				}
				var refs []refEntry
				if strings.TrimSpace(tx.ID) != "" {
					refs = append(refs, refEntry{locales.TransactionId(), tx.ID})
				}
				if strings.TrimSpace(tx.FromWallet) != "" {
					refs = append(refs, refEntry{locales.PayerWalletId(), tx.FromWallet})
				}
				if strings.TrimSpace(tx.ToWallet) != "" {
					refs = append(refs, refEntry{locales.PayeeWalletId(), tx.ToWallet})
				}
				if len(refs) > 0 {
					ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(8))).Children(func() {
						hdr := ui.ButtonBase().Label(locales.WalletReferenceIds()).Style(s.Of(
							s.Direction(s.Horizontal), s.Width(s.Fill), s.Padding(10, 4),
							s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8),
							s.Radius(iui.RadiusControl), s.Hover(s.Background(iui.CardBgHover)), cardMotion,
						))
						hdr.OnClick(func() { refsOpen.Set(!refsOpen.Peek()) })
						hdr.Children(func() {
							ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8))).Children(func() {
								iui.GlyphIcon(icons.MaterialTag).Element(16).Style(s.Of(s.Width(16), s.Height(16), s.TextColor(iui.Dim)))
								ui.Text(locales.WalletReferenceIds()).Style(s.Of(
									s.Font(iui.FontSans), s.FontSize(13.5), s.FontWeight(s.Semibold), s.TextColor(iui.Dim),
								))
							})
							ui.Dynamic(func() {
								ic := icons.MaterialKeyboardArrowDown
								if refsOpen.Get() {
									ic = icons.MaterialKeyboardArrowUp
								}
								iui.GlyphIcon(ic).Element(18).Style(s.Of(s.Width(18), s.Height(18), s.TextColor(iui.Dim)))
							})
						})
						ui.Show(refsOpen.Get, func() {
							ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(4, 4, 4, 4), s.Gap(8))).Children(func() {
								for _, r := range refs {
									entry := r
									btn := ui.ButtonBase().Label(entry.value).Style(s.Of(
										s.Direction(s.Horizontal), s.Width(s.Fill), s.Padding(6, 4),
										s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(12),
										s.Radius(iui.RadiusControl), s.Hover(s.Background(iui.CardBgHover)), cardMotion,
									))
									btn.OnClick(func() {
										c.WriteClipboard(entry.value)
										showSnackbar(c, locales.CopiedToClipboard())
									})
									btn.Children(func() {
										ui.Text(entry.label).Style(s.Of(
											s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.Dim), s.NoWrap(true),
										))
										ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), s.MinWidth(0))).Children(func() {
											ui.Text(entry.value).Style(s.Of(
												s.Font(iui.FontMono), s.FontSize(12), s.TextColor(iui.Primary), s.SingleLine(true),
											))
											iui.GlyphIcon(icons.MaterialContentCopy).Element(13).Style(s.Of(s.Width(13), s.Height(13), s.TextColor(iui.Dim)))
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
	sv.Style(s.Of(s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0)))
}

func walletDetailSection(title string, body func()) {
	ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(12))).Children(func() {
		ui.Text(title).Style(s.Of(
			s.Font(iui.FontSans), s.FontSize(13.5), s.FontWeight(s.Bold), s.TextColor(iui.Dim),
		))
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(10))).Children(body)
	})
}

func walletDetailKVRow(label, value string) {
	ui.Row().Style(s.Of(
		s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Start), s.Gap(12),
	)).Children(func() {
		ui.Box().Style(s.Of(s.Width(120), s.NoShrink(true))).Children(func() {
			ui.Text(label).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(13), s.TextColor(iui.Dim),
			))
		})
		ui.Text(value).Style(s.Of(
			s.Grow(1), s.MinWidth(0),
			s.Font(iui.FontSans), s.FontSize(14), s.TextColor(iui.BaseContent),
		))
	})
}

func walletParticipantRow(icon rune, label string, w *network.Wallet) {
	name := locales.SystemWallet()
	isSystem := true
	if w != nil {
		if w.Account != nil && strings.TrimSpace(w.Account.DisplayName()) != "" {
			name = w.Account.DisplayName()
			isSystem = false
		} else if strings.TrimSpace(w.Name) != "" {
			name = w.Name
			isSystem = false
		}
	}
	ui.Row().Style(s.Of(
		s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(10),
	)).Children(func() {
		iui.GlyphIcon(icon).Element(18).Style(s.Of(s.Width(18), s.Height(18), s.TextColor(iui.Dim), s.NoShrink(true)))
		ui.Text(strings.TrimSpace(label)).Style(s.Of(
			s.Font(iui.FontSans), s.FontSize(13.5), s.TextColor(iui.Dim), s.NoWrap(true),
		))
		nameStyle := s.Of(s.Font(iui.FontSans), s.FontSize(14), s.FontWeight(s.Medium), s.TextColor(iui.BaseContent), s.SingleLine(true))
		if isSystem {
			nameStyle = s.Of(s.Font(iui.FontSans), s.FontSize(14), s.Italic(true), s.TextColor(iui.BaseContent), s.SingleLine(true))
		}
		ui.Text(name).Style(nameStyle)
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
