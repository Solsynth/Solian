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

// AffiliationSource supplies affiliation spells, their results, and the
// purchase/order flow for registration invites.
type AffiliationSource interface {
	PaymentSource
	ListAffiliationSpells(ctx context.Context, order string, desc bool, offset, take int) ([]network.AffiliationSpell, int, error)
	GetAffiliationSpell(ctx context.Context, id string) (network.AffiliationSpell, error)
	ListAffiliationResults(ctx context.Context, id string, desc bool, offset, take int) ([]network.AffiliationResult, int, error)
	CreateAffiliationSpell(ctx context.Context, spell string, maxUsages *int, skipTests bool) (network.AffiliationSpell, error)
	DeleteAffiliationSpell(ctx context.Context, id string) error
	PurchaseAffiliationSpell(ctx context.Context) (network.AffiliationPurchase, error)
	GetWalletOrder(ctx context.Context, id string) (network.WalletOrder, error)
}

// affiliationStatusLabel resolves a spell's status pill.
func affiliationStatusLabel(spell network.AffiliationSpell, now time.Time) (label string, ink, bg s.Color) {
	if spell.AffectedAt != nil {
		return locales.AffiliationStatusUsed(), iui.Dim, iui.Base300
	}
	if spell.ExpiresAt != nil && !spell.ExpiresAt.After(now) {
		return locales.AffiliationStatusExpired(), iui.Error, iui.Error.Alpha(0.14)
	}
	return locales.AffiliationStatusActive(), iui.Primary, iui.Primary.Alpha(0.14)
}

func affiliationUsageLabel(spell network.AffiliationSpell) string {
	max := spell.MaxUsages()
	switch {
	case max == nil:
		return locales.AffiliationUsageUnlimited()
	case *max == 1:
		return locales.AffiliationUsageSingle()
	default:
		return locales.AffiliationUsageLimit(strconv.Itoa(*max))
	}
}

func (a *App) affiliationCanManage() bool {
	me := a.session.me.Peek()
	return me != nil && me.IsSuperuser
}

func (a *App) affiliationStatusPill(label string, ink, bg s.Color) {
	ui.Text(label).Style(s.Of(
		s.Font(iui.FontSans), s.FontSize(10.5), s.FontWeight(s.Bold), s.TextColor(ink),
		s.Padding(2, 7), s.Radius(iui.RadiusCapsule), s.Background(bg), s.NoShrink(true),
	))
}

// affiliationsPage renders Solian's AffiliationsScreen: the spell list with
// sort controls, copy/delete actions, and the create/purchase dialog.
func (a *App) affiliationsPage(wide func() bool) {
	c := ui.Current()
	src, hasSource := a.session.source.(AffiliationSource)
	authed := strings.TrimSpace(a.session.token) != "" || (hasSource && a.session.source != nil && isStubSource(a.session.source))
	canFetch := hasSource && authed

	order := ui.NewSignal("date")
	items := ui.NewSignalFunc[[]network.AffiliationSpell](nil, nil)
	loading := ui.NewSignal(canFetch)
	errMsg := ui.NewSignal("")
	offset := ui.NewSignal(0)
	hasMore := ui.NewSignal(false)
	loadingMore := ui.NewSignal(false)

	createOpen := ui.NewSignal(false)
	createTab := ui.NewSignal("tracking")
	customWord := ui.NewSignal("")
	maxUsagesText := ui.NewSignal("")
	skipTests := ui.NewSignal(true)
	creating := ui.NewSignal(false)
	createErr := ui.NewSignal("")
	confirmPurchaseOpen := ui.NewSignal(false)
	purchasing := ui.NewSignal(false)

	deleteOpen := ui.NewSignal(false)
	deleteTarget := ui.NewSignalFunc[*network.AffiliationSpell](nil, nil)
	deleting := ui.NewSignal(false)

	pay := newPayFlow()

	ctx, cancel := context.WithCancel(context.Background())
	ui.OnCleanup(cancel)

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
		o := order.Peek()
		go func() {
			list, total, err := src.ListAffiliationSpells(ctx, o, true, off, 20)
			c.Post(func() {
				loading.Set(false)
				loadingMore.Set(false)
				if err != nil {
					if !appendMode {
						errMsg.Set(err.Error())
					}
					return
				}
				if appendMode {
					next := append(append([]network.AffiliationSpell(nil), items.Peek()...), list...)
					items.Set(next)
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
	openCreate := func() {
		createErr.Set("")
		creating.Set(false)
		customWord.Set("")
		maxUsagesText.Set("")
		skipTests.Set(true)
		if a.affiliationCanManage() {
			createTab.Set("tracking")
		} else {
			createTab.Set("invite")
		}
		purchasing.Set(false)
		createOpen.Set(true)
	}

	startPurchase := func() {
		purchasing.Set(true)
		go func() {
			purchase, err := src.PurchaseAffiliationSpell(ctx)
			if err != nil {
				c.Post(func() {
					purchasing.Set(false)
					showSnackbar(c, locales.AffiliationPurchaseFailed())
				})
				return
			}
			orderDetail, err := src.GetWalletOrder(ctx, purchase.OrderID)
			if err != nil {
				orderDetail = network.WalletOrder{
					ID: purchase.OrderID, Amount: purchase.Amount,
					Currency: "points", Remarks: locales.AffiliationPurchase(),
				}
			}
			c.Post(func() {
				purchasing.Set(false)
				pay.successMsg = locales.AffiliationPurchaseSuccess(strconv.FormatFloat(purchase.Amount, 'f', -1, 64))
				payer := ""
				if orderDetail.PayerWalletID != nil {
					payer = *orderDetail.PayerWalletID
				}
				a.startPay(c, pay, orderDetail, payer, func(network.WalletOrder) {
					load(0, false)
				})
			})
		}()
	}

	submitCreate := func() {
		text := strings.TrimSpace(customWord.Peek())
		var maxUsages *int
		if raw := strings.TrimSpace(maxUsagesText.Peek()); raw != "" {
			n, err := strconv.Atoi(raw)
			if err != nil || n < 1 {
				createErr.Set(locales.AffiliationMaxUsagesHint())
				return
			}
			maxUsages = &n
		}
		creating.Set(true)
		createErr.Set("")
		go func() {
			_, err := src.CreateAffiliationSpell(ctx, text, maxUsages, skipTests.Peek())
			c.Post(func() {
				creating.Set(false)
				if err != nil {
					createErr.Set(err.Error())
					return
				}
				createOpen.Set(false)
				load(0, false)
			})
		}()
	}

	confirmDelete := func() {
		sp := deleteTarget.Peek()
		if sp == nil {
			deleteOpen.Set(false)
			return
		}
		deleting.Set(true)
		go func() {
			err := src.DeleteAffiliationSpell(ctx, sp.ID)
			c.Post(func() {
				deleting.Set(false)
				deleteOpen.Set(false)
				if err != nil {
					showSnackbar(c, err.Error())
					return
				}
				load(0, false)
			})
		}()
	}

	var page ui.Element
	page = ui.Box().Style(s.Of(
		s.Width(s.Fill), s.Height(s.Fill), s.Background(iui.Base100),
	))
	page.Children(func() {
		a.subPageHeader(locales.Affiliations(), iui.GlyphIcon(icons.MaterialAutoFixHigh), func() {
			headerIcon(locales.Refresh(), iui.GlyphIcon(icons.MaterialRefresh), func() { load(0, false) })
		})
		host := ui.Box().Style(s.Of(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Align(s.Center)))
		host.Children(func() {
			feedColumn(func() {
				if !canFetch {
					iui.EmptyState(iui.EmptyStateOptions{
						Icon:  iui.GlyphIcon(icons.MaterialAutoFixHigh),
						Title: locales.SignIn(),
						Body:  locales.AffiliationsSignInBody(),
						Action: func() {
							iui.ButtonPrimary(locales.SettingsTitle(), iui.ButtonOptions{
								Size:    iui.SizeSmall,
								OnClick: a.openSettings,
							})
						},
					})
					return
				}
				ui.Row().Style(s.Of(
					s.Direction(s.Horizontal), s.Width(s.Fill), s.Gap(8),
					s.Padding(4, 0, 4, 4), s.NoShrink(true),
				)).Children(func() {
					a.affiliationSortChip(order, "date", locales.AffiliationSortByDate())
					a.affiliationSortChip(order, "usage", locales.AffiliationSortByUsage())
				})
				sv := iui.ScrollView(iui.ScrollOptions{Extent: 28, Color: iui.Base100}, func() {
					ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(4, 0, 28, 96), s.Gap(8))).Children(func() {
						ui.Dynamic(func() {
							switch {
							case loading.Get():
								iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonFeed, Rows: 4})
							case errMsg.Get() != "":
								iui.EmptyState(iui.EmptyStateOptions{
									Icon:  iui.GlyphIcon(icons.MaterialWarning),
									Title: locales.FailedLoad(),
									Body:  errMsg.Get(),
									Action: func() {
										iui.ButtonPrimary(locales.Retry(), iui.ButtonOptions{
											Size:    iui.SizeSmall,
											OnClick: func() { load(0, false) },
										})
									},
								})
							case len(items.Get()) == 0:
								iui.EmptyState(iui.EmptyStateOptions{
									Icon:  iui.GlyphIcon(icons.MaterialAutoFixHigh),
									Title: locales.AffiliationEmpty(),
								})
							default:
								now := c.Now()
								for i := range items.Get() {
									a.affiliationRow(c, items.Get()[i], now, func(sp network.AffiliationSpell) {
										c.WriteClipboard(sp.Spell)
										showSnackbar(c, locales.AffiliationCopied())
									}, func(sp network.AffiliationSpell) {
										deleteTarget.Set(&sp)
										deleteOpen.Set(true)
									}, func(sp network.AffiliationSpell) {
										a.openAffiliationDetail(sp.ID)
									})
								}
								if hasMore.Get() {
									ui.Box().Style(s.Of(s.Width(s.Fill), s.Align(s.Center), s.PaddingTop(6))).Children(func() {
										iui.Button(locales.LoadMore(), iui.ButtonOptions{
											Size:     iui.SizeSmall,
											Disabled: loadingMore.Get(),
											OnClick:  func() { load(offset.Peek(), true) },
										})
									})
								}
							}
						})
					})
				})
				sv.Style(s.Of(s.Grow(1), s.MinHeight(0)))
			})
		})

		// Extended FAB bottom-right: create spell for managers, purchase
		// invite otherwise.
		ui.Show(func() bool { return canFetch }, func() {
			label := locales.AffiliationPurchase()
			icon := iui.GlyphIcon(icons.MaterialCardGiftcard)
			if a.affiliationCanManage() {
				label = locales.AffiliationCreate()
				icon = iui.GlyphIcon(icons.MaterialAdd)
			}
			fab := ui.ButtonBase().Label(label).Style(s.Of(
				s.Position(s.Absolute), s.Right(20),
				s.Bottom(func() float32 {
					if a.bottomNavClearance(c) > 0 && !a.bottomNavRetracted() {
						return 86
					}
					return 20
				}),
				s.ZIndex(35), s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8),
				s.Padding(14, 18), s.Radius(16), s.Background(iui.FabBg),
				s.Shadow(s.BoxShadow{Y: 6, Blur: 18, Spread: -4, Color: s.RGBA(0, 0, 0, 0.45)}),
				s.Hover(s.Opacity(0.92)), navMotion,
			))
			fab.OnClick(openCreate)
			fab.Children(func() {
				icon.Element(20).Style(s.Of(s.Width(20), s.Height(20), s.TextColor(iui.FabInk)))
				ui.Text(label).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(iui.FabInk),
				))
			})
		})
	})

	// The watch loads the first page too: apply runs once as it is made, with
	// order's initial value, and again when the sort changes.
	ui.Watch(order.Get, func(v, prev string) {
		if v != prev {
			load(0, false)
		}
	})

	// Create spell / purchase invite dialog.
	ui.Dynamic(func() {
		manage := a.affiliationCanManage()
		title := locales.AffiliationPurchase()
		if manage {
			title = locales.AffiliationCreate()
		}
		iui.Dialog(createOpen, iui.DialogOptions{
			Title:      title,
			CloseLabel: locales.Close(),
			MaxWidth:   480,
			MaxHeight:  600,
		}, func() {
			ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(14, 16, 16, 16), s.Gap(12))).Children(func() {
				if manage {
					iui.SegmentedTabs(createTab, []iui.Tab{
						{Key: "tracking", Label: locales.AffiliationKindTracking()},
						{Key: "invite", Label: locales.AffiliationTypeInvite()},
					}, iui.TabBoxOptions{Label: locales.Affiliations(), Flush: true})
				}
				ui.Dynamic(func() {
					if createTab.Get() == "tracking" && manage {
						ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(10))).Children(func() {
							word := iui.TextField(customWord, iui.FieldOptions{
								Label:       locales.AffiliationCustomWord(),
								Placeholder: locales.AffiliationCustomWordHint(),
								Size:        iui.FieldMedium,
							})
							word.Style(s.Of(s.Width(s.Fill)))
							ui.Text(locales.AffiliationCustomWordDescription()).Style(s.Of(
								s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim), s.LineHeight(1.35),
							))
							maxField := iui.TextField(maxUsagesText, iui.FieldOptions{
								Label:       locales.AffiliationMaxUsages(),
								Placeholder: locales.AffiliationMaxUsagesHint(),
								Size:        iui.FieldMedium,
							})
							maxField.Style(s.Of(s.Width(s.Fill)))
							skip := ui.ButtonBase().Label(locales.AffiliationSkipTests()).Style(s.Of(
								s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center),
								s.Gap(10), s.Padding(10, 12), s.Radius(iui.RadiusCard),
								s.Background(iui.CardBg), s.Hover(s.Background(iui.CardBgHover)), cardMotion,
							))
							skip.OnClick(func() { skipTests.Set(!skipTests.Peek()) })
							skip.Children(func() {
								ui.Dynamic(func() {
									box := ui.Box().Style(s.Of(
										s.Width(20), s.Height(20), s.Radius(5), s.NoShrink(true),
										s.Align(s.Center), s.Justify(s.Center),
									))
									if skipTests.Get() {
										box.Style(s.Of(s.Background(iui.Primary)))
										box.Children(func() {
											iui.GlyphIcon(icons.MaterialCheck).Element(15).Style(s.Of(s.Width(15), s.Height(15), s.TextColor(iui.PrimaryContent)))
										})
									} else {
										box.Style(s.Of(s.Background(s.Transparent), s.BorderWidth(1.5), s.BorderColor(iui.Base300)))
									}
								})
								ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
									ui.Text(locales.AffiliationSkipTests()).Style(s.Of(
										s.Font(iui.FontSans), s.FontSize(13.5), s.FontWeight(s.Semibold),
										s.TextColor(iui.BaseContent),
									))
									ui.Text(locales.AffiliationSkipTestsDescription()).Style(s.Of(
										s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim), s.LineHeight(1.35),
									))
								})
							})
							if msg := createErr.Get(); msg != "" {
								ui.Text(msg).Style(s.Of(
									s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.Error),
								))
							}
							label := locales.Create()
							if creating.Get() {
								label = locales.Processing()
							}
							ui.Box().Style(s.Of(s.Width(s.Fill), s.Align(s.End))).Children(func() {
								iui.ButtonPrimary(label, iui.ButtonOptions{
									Size:     iui.SizeMedium,
									Disabled: creating.Get(),
									OnClick:  submitCreate,
								})
							})
						})
						return
					}
					ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(10))).Children(func() {
						ui.Column().Style(s.Of(
							s.Width(s.Fill), s.Gap(4), s.Padding(12, 14), s.Radius(iui.RadiusCard),
							s.Background(iui.CardBg),
						)).Children(func() {
							ui.Text(locales.AffiliationPurchaseRequirementsTitle()).Style(s.Of(
								s.Font(iui.FontSans), s.FontSize(13), s.FontWeight(s.Bold),
								s.TextColor(iui.BaseContent),
							))
							a.affiliationInfoLine(locales.AffiliationPurchaseCost(), locales.AffiliationPurchaseCostValue())
							a.affiliationInfoLine(locales.AffiliationPurchaseLimit(), locales.AffiliationPurchaseLimitValue())
							a.affiliationInfoLine(locales.AffiliationPurchaseUsage(), locales.AffiliationPurchaseUsageValue())
						})
						ui.Text(locales.AffiliationInviteNoticeBody()).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim), s.LineHeight(1.45),
						))
						if msg := createErr.Get(); msg != "" {
							ui.Text(msg).Style(s.Of(
								s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.Error),
							))
						}
						ui.Box().Style(s.Of(s.Width(s.Fill), s.Align(s.End))).Children(func() {
							iui.ButtonPrimary(locales.AffiliationPurchase(), iui.ButtonOptions{
								Size:     iui.SizeMedium,
								Disabled: purchasing.Get(),
								OnClick: func() {
									createOpen.Set(false)
									confirmPurchaseOpen.Set(true)
								},
							})
						})
					})
				})
			})
		})
	})

	// Purchase confirmation.
	iui.Dialog(confirmPurchaseOpen, iui.DialogOptions{
		Title:      locales.AffiliationPurchase(),
		CloseLabel: locales.Close(),
		MaxWidth:   420,
	}, func() {
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(12, 14, 16, 16), s.Gap(14))).Children(func() {
			ui.Text(locales.AffiliationPurchaseConfirm()).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(13.5), s.TextColor(iui.BaseContent), s.LineHeight(1.45),
			))
			ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Width(s.Fill), s.Justify(s.End), s.Gap(8),
			)).Children(func() {
				iui.Button(locales.Cancel(), iui.ButtonOptions{
					Size:    iui.SizeSmall,
					OnClick: func() { confirmPurchaseOpen.Set(false) },
				})
				iui.ButtonPrimary(locales.AffiliationConfirmPurchase(), iui.ButtonOptions{
					Size:     iui.SizeSmall,
					Disabled: purchasing.Get(),
					OnClick: func() {
						confirmPurchaseOpen.Set(false)
						startPurchase()
					},
				})
			})
		})
	})

	// Delete confirmation.
	ui.Dynamic(func() {
		iui.Dialog(deleteOpen, iui.DialogOptions{
			Title:      locales.AffiliationDelete(),
			CloseLabel: locales.Close(),
			MaxWidth:   420,
		}, func() {
			ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(12, 14, 16, 16), s.Gap(14))).Children(func() {
				ui.Text(locales.AffiliationDeleteConfirm()).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(13.5), s.TextColor(iui.BaseContent), s.LineHeight(1.45),
				))
				ui.Row().Style(s.Of(
					s.Direction(s.Horizontal), s.Width(s.Fill), s.Justify(s.End), s.Gap(8),
				)).Children(func() {
					iui.Button(locales.Cancel(), iui.ButtonOptions{
						Size:    iui.SizeSmall,
						OnClick: func() { deleteOpen.Set(false) },
					})
					iui.ButtonDanger(locales.Delete(), iui.ButtonOptions{
						Size:     iui.SizeSmall,
						Disabled: deleting.Get(),
						OnClick:  confirmDelete,
					})
				})
			})
		})
	})

	a.registerPayDialog(pay)
}

func (a *App) affiliationSortChip(order *ui.Signal[string], key, label string) {
	btn := ui.ButtonBase().Label(label).Style(s.Of(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4),
		s.Padding(6, 11), s.Radius(iui.RadiusCapsule),
		s.Hover(s.Background(iui.CardBgHover)), navMotion,
	))
	btn.OnClick(func() { order.Set(key) })
	btn.Children(func() {
		ui.Dynamic(func() {
			active := order.Get() == key
			if active {
				btn.Style(s.Of(s.Background(iui.Primary.Alpha(0.16))))
			} else {
				btn.Style(s.Of(s.Background(iui.CardBg)))
			}
			ui.Text(label).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(12), s.FontWeight(s.Semibold),
				s.TextColor(inkFor(active)), s.SingleLine(true),
			))
		})
	})
}

func inkFor(active bool) s.Color {
	if active {
		return iui.Primary
	}
	return iui.Dim
}

func (a *App) affiliationInfoLine(label, value string) {
	ui.Row().Style(s.Of(
		s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Start),
		s.Justify(s.SpaceBetween), s.Gap(12),
	)).Children(func() {
		ui.Text(label).Style(s.Of(
			s.Font(iui.FontSans), s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(iui.Dim),
		))
		ui.Text(value).Style(s.Of(
			s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.BaseContent),
			s.MaxWidth(240), s.TextAlign(s.End),
		))
	})
}

func (a *App) affiliationRow(c *ui.Context, sp network.AffiliationSpell, now time.Time, onCopy, onDelete, onOpen func(network.AffiliationSpell)) {
	statusLabel, statusInk, statusBg := affiliationStatusLabel(sp, now)
	isInvite := sp.IsRegistrationInvite()
	icon := iui.GlyphIcon(icons.MaterialAutoFixHigh)
	typeLabel := locales.AffiliationKindTracking()
	if isInvite {
		icon = iui.GlyphIcon(icons.MaterialCardGiftcard)
		typeLabel = locales.AffiliationTypeInvite()
	}
	active := statusLabel == locales.AffiliationStatusActive()

	row := ui.Row().Style(s.Of(
		s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center),
		s.Background(iui.CardBg), s.Radius(iui.RadiusCard), s.Padding(4, 6), s.Gap(4),
	))
	row.Children(func() {
		main := ui.ButtonBase().Label(sp.Spell).Style(s.Of(
			s.Direction(s.Horizontal), s.Grow(1), s.MinWidth(0), s.Align(s.Center),
			s.Gap(12), s.Padding(10, 10), s.Radius(iui.RadiusControl),
			s.Background(s.Transparent), s.Hover(s.Background(iui.CardBgHover)), cardMotion,
		))
		main.OnClick(func() { onOpen(sp) })
		main.Children(func() {
			box := ui.Box().Style(s.Of(
				s.Width(44), s.Height(44), s.NoShrink(true), s.Radius(iui.RadiusControl),
				s.Align(s.Center), s.Justify(s.Center),
			))
			if active {
				box.Style(s.Of(s.Background(iui.Primary.Alpha(0.16))))
			} else {
				box.Style(s.Of(s.Background(iui.Base300)))
			}
			box.Children(func() {
				ink := iui.Dim
				if active {
					ink = iui.Primary
				}
				icon.Element(22).Style(s.Of(s.Width(22), s.Height(22), s.TextColor(ink)))
			})
			ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(3))).Children(func() {
				ui.Row().Style(s.Of(
					s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), s.MinWidth(0),
				)).Children(func() {
					ui.Text(sp.Spell).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(14.5), s.FontWeight(s.Bold),
						s.TextColor(iui.BaseContent), s.SingleLine(true),
					))
					a.affiliationStatusPill(statusLabel, statusInk, statusBg)
				})
				ui.Text(typeLabel).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim), s.SingleLine(true),
				))
				a.actionLogMeta(iui.GlyphIcon(icons.MaterialSchedule), absoluteTime(c.Locale(), sp.CreatedAt))
			})
		})
		copyBtn := ui.ButtonBase().Label(locales.AffiliationCopy()).Tooltip(locales.AffiliationCopy()).Style(s.Of(
			s.Width(38), s.Height(38), s.NoShrink(true), s.Radius(19), s.Align(s.Center),
			s.Justify(s.Center), s.Background(s.Transparent), s.Hover(s.Background(iui.CardBgHover)), cardMotion,
		))
		copyBtn.OnClick(func() { onCopy(sp) })
		copyBtn.Children(func() {
			iui.GlyphIcon(icons.MaterialContentCopy).Element(19).Style(s.Of(s.Width(19), s.Height(19), s.TextColor(iui.Dim)))
		})
		if a.affiliationCanManage() {
			more := ui.ButtonBase().Label(locales.MoreActions()).Tooltip(locales.MoreActions()).Style(s.Of(
				s.Width(38), s.Height(38), s.NoShrink(true), s.Radius(19), s.Align(s.Center),
				s.Justify(s.Center), s.Background(s.Transparent), s.Hover(s.Background(iui.CardBgHover)), cardMotion,
			))
			more.Menu(func(m *ui.Menu) {
				m.Item(locales.AffiliationDelete()).OnClick(func() { onDelete(sp) })
			})
			more.Children(func() {
				iui.GlyphIcon(icons.MaterialMoreVert).Element(20).Style(s.Of(s.Width(20), s.Height(20), s.TextColor(iui.Dim)))
			})
		}
	})
}

// openAffiliationDetail pushes the detail route for a spell.
func (a *App) openAffiliationDetail(id string) {
	if strings.TrimSpace(id) == "" {
		return
	}
	a.pushRoute(affiliationDetailPath(id))
}

// affiliationDetailPage renders Solian's AffiliationDetailScreen with the
// spell details and conversion results.
func (a *App) affiliationDetailPage(id string, wide func() bool) {
	c := ui.Current()
	src, hasSource := a.session.source.(AffiliationSource)
	authed := strings.TrimSpace(a.session.token) != "" || (hasSource && a.session.source != nil && isStubSource(a.session.source))
	canFetch := hasSource && authed

	spell := ui.NewSignalFunc[*network.AffiliationSpell](nil, nil)
	loading := ui.NewSignal(canFetch)
	loadErr := ui.NewSignal("")
	results := ui.NewSignalFunc[[]network.AffiliationResult](nil, nil)
	resultsErr := ui.NewSignal("")
	resultsLoading := ui.NewSignal(false)
	resultsOffset := ui.NewSignal(0)
	resultsMore := ui.NewSignal(false)
	deleteOpen := ui.NewSignal(false)
	deleting := ui.NewSignal(false)

	ctx, cancel := context.WithCancel(context.Background())
	ui.OnCleanup(cancel)

	var loadResults func(off int, appendMode bool)
	loadSpell := func() {
		if !canFetch {
			return
		}
		loading.Set(true)
		loadErr.Set("")
		go func() {
			sp, err := src.GetAffiliationSpell(ctx, id)
			c.Post(func() {
				loading.Set(false)
				if err != nil {
					loadErr.Set(err.Error())
					return
				}
				spell.Set(&sp)
				if !sp.IsRegistrationInvite() {
					loadResults(0, false)
				}
			})
		}()
	}
	loadResults = func(off int, appendMode bool) {
		if !canFetch || resultsLoading.Peek() {
			return
		}
		if appendMode && !resultsMore.Peek() {
			return
		}
		resultsLoading.Set(true)
		if !appendMode {
			resultsErr.Set("")
		}
		go func() {
			list, total, err := src.ListAffiliationResults(ctx, id, true, off, 20)
			c.Post(func() {
				resultsLoading.Set(false)
				if err != nil {
					resultsErr.Set(err.Error())
					return
				}
				if appendMode {
					results.Set(append(append([]network.AffiliationResult(nil), results.Peek()...), list...))
				} else {
					results.Set(list)
				}
				resultsOffset.Set(off + len(list))
				resultsMore.Set(off+len(list) < total)
			})
		}()
	}
	if canFetch {
		loadSpell()
	}

	page := ui.Box().Style(s.Of(
		s.Width(s.Fill), s.Height(s.Fill), s.Background(iui.Base100),
	))
	page.Children(func() {
		a.subPageHeader(locales.AffiliationDetail(), iui.GlyphIcon(icons.MaterialAutoFixHigh), func() {
			ui.Dynamic(func() {
				sp := spell.Get()
				if sp == nil {
					return
				}
				ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(2))).Children(func() {
					headerIcon(locales.AffiliationCopyWord(), iui.GlyphIcon(icons.MaterialContentCopy), func() {
						c.WriteClipboard(sp.Spell)
						showSnackbar(c, locales.AffiliationCopied())
					})
					if a.affiliationCanManage() {
						more := ui.ButtonBase().Label(locales.MoreActions()).Style(s.Of(
							s.Width(40), s.Height(40), s.Radius(20), s.Align(s.Center),
							s.Justify(s.Center), s.Hover(s.Background(iui.PillBg)), headerMotion,
						))
						more.Menu(func(m *ui.Menu) {
							m.Item(locales.AffiliationDelete()).OnClick(func() { deleteOpen.Set(true) })
						})
						more.Children(func() {
							iui.GlyphIcon(icons.MaterialMoreVert).Element(20).Style(s.Of(s.Width(20), s.Height(20), s.TextColor(iui.BaseContent)))
						})
					}
				})
			})
		})
		host := ui.Box().Style(s.Of(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Align(s.Center)))
		host.Children(func() {
			feedColumn(func() {
				if !canFetch {
					iui.EmptyState(iui.EmptyStateOptions{
						Icon:  iui.GlyphIcon(icons.MaterialAutoFixHigh),
						Title: locales.SignIn(),
						Body:  locales.AffiliationsSignInBody(),
					})
					return
				}
				sv := iui.ScrollView(iui.ScrollOptions{Extent: 28, Color: iui.Base100}, func() {
					ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(4, 0, 28, 28), s.Gap(16))).Children(func() {
						ui.Dynamic(func() {
							switch {
							case loading.Get():
								iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonFeed, Rows: 3})
							case loadErr.Get() != "":
								iui.EmptyState(iui.EmptyStateOptions{
									Icon:  iui.GlyphIcon(icons.MaterialWarning),
									Title: locales.FailedLoad(),
									Body:  loadErr.Get(),
									Action: func() {
										iui.ButtonPrimary(locales.Retry(), iui.ButtonOptions{
											Size:    iui.SizeSmall,
											OnClick: loadSpell,
										})
									},
								})
							case spell.Get() != nil:
								sp := *spell.Get()
								now := c.Now()
								statusLabel, statusInk, statusBg := affiliationStatusLabel(sp, now)
								isInvite := sp.IsRegistrationInvite()
								icon := iui.GlyphIcon(icons.MaterialAutoFixHigh)
								typeLabel := locales.AffiliationKindTracking()
								if isInvite {
									icon = iui.GlyphIcon(icons.MaterialCardGiftcard)
									typeLabel = locales.AffiliationTypeInvite()
								}
								hero := ui.Column().Style(s.Of(
									s.Width(s.Fill), s.Gap(12), s.Padding(16, 18),
									s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
								))
								hero.Children(func() {
									ui.Row().Style(s.Of(
										s.Direction(s.Horizontal), s.Wrap(true), s.Gap(8), s.Align(s.Center),
									)).Children(func() {
										// Type badge.
										badge := ui.Row().Style(s.Of(
											s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(5),
											s.Padding(4, 9), s.Radius(iui.RadiusCapsule),
											s.Background(iui.Secondary.Alpha(0.16)),
										))
										badge.Children(func() {
											icon.Element(14).Style(s.Of(s.Width(14), s.Height(14), s.TextColor(iui.Secondary)))
											ui.Text(typeLabel).Style(s.Of(
												s.Font(iui.FontSans), s.FontSize(10.5), s.FontWeight(s.Bold),
												s.TextColor(iui.Secondary),
											))
										})
										a.affiliationStatusPill(statusLabel, statusInk, statusBg)
									})
									codeBtn := ui.ButtonBase().Label(sp.Spell).Style(s.Of(
										s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center),
										s.Gap(10), s.Padding(12, 14), s.Radius(iui.RadiusControl),
										s.Background(iui.Base200), s.Hover(s.Background(iui.Base300)), cardMotion,
									))
									codeBtn.OnClick(func() {
										c.WriteClipboard(sp.Spell)
										showSnackbar(c, locales.AffiliationCopied())
									})
									codeBtn.Children(func() {
										ui.Text(sp.Spell).Style(s.Of(
											s.Font(iui.FontSans), s.FontSize(22), s.FontWeight(s.Bold),
											s.TextColor(iui.BaseContent), s.Grow(1), s.SingleLine(true),
										))
										iui.GlyphIcon(icons.MaterialContentCopy).Element(20).Style(s.Of(s.Width(20), s.Height(20), s.TextColor(iui.Dim)))
									})
									ui.Text(locales.AffiliationTapToCopy()).Style(s.Of(
										s.Font(iui.FontSans), s.FontSize(11), s.TextColor(iui.Dim),
									))
								})

								ui.Text(locales.AffiliationDetails()).Style(s.Of(
									s.Font(iui.FontSans), s.FontSize(13), s.FontWeight(s.Bold),
									s.TextColor(iui.Dim), s.Padding(4, 0),
								))
								rows := []iui.GroupedListItem{
									{Icon: iui.GlyphIcon(icons.MaterialSchedule), Title: locales.AffiliationCreatedAt(), Subtitle: absoluteTime(c.Locale(), sp.CreatedAt)},
								}
								if sp.AffectedAt != nil {
									rows = append(rows, iui.GroupedListItem{
										Icon: iui.FilledGlyphIcon(icons.MaterialCheckCircle), Title: locales.AffiliationUsedAt(),
										Subtitle: absoluteTime(c.Locale(), *sp.AffectedAt),
									})
								}
								if sp.ExpiresAt != nil {
									rows = append(rows, iui.GroupedListItem{
										Icon: iui.GlyphIcon(icons.MaterialTimerOff), Title: locales.AffiliationExpiresAt(),
										Subtitle: absoluteTime(c.Locale(), *sp.ExpiresAt),
									})
								}
								rows = append(rows,
									iui.GroupedListItem{Icon: iui.FilledGlyphIcon(icons.MaterialPushPin), Title: locales.AffiliationMaxUsages(), Subtitle: affiliationUsageLabel(sp)},
									iui.GroupedListItem{
										Icon: iui.GlyphIcon(icons.MaterialQuiz), Title: locales.AffiliationOnboardingTests(),
										Subtitle: func() string {
											if sp.SkipTests() {
												return locales.AffiliationOnboardingTestsSkipped()
											}
											return locales.AffiliationOnboardingTestsRequired()
										}(),
									},
								)
								iui.GroupedList(rows)

								if isInvite {
									notice := ui.Column().Style(s.Of(
										s.Width(s.Fill), s.Gap(8), s.Padding(14, 16),
										s.Radius(iui.RadiusCard), s.Background(iui.Error.Alpha(0.08)),
										s.BorderWidth(1), s.BorderColor(iui.Error.Alpha(0.22)),
									))
									notice.Children(func() {
										ui.Row().Style(s.Of(
											s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8),
										)).Children(func() {
											iui.GlyphIcon(icons.MaterialWarning).Element(18).Style(s.Of(s.Width(18), s.Height(18), s.TextColor(iui.Error)))
											ui.Text(locales.AffiliationInviteNoticeTitle()).Style(s.Of(
												s.Font(iui.FontSans), s.FontSize(13.5), s.FontWeight(s.Bold),
												s.TextColor(iui.Error), s.Grow(1),
											))
										})
										ui.Text(locales.AffiliationInviteNoticeBody()).Style(s.Of(
											s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.BaseContent),
											s.LineHeight(1.45),
										))
									})
									return
								}

								ui.Text(locales.AffiliationResults()).Style(s.Of(
									s.Font(iui.FontSans), s.FontSize(13), s.FontWeight(s.Bold),
									s.TextColor(iui.Dim), s.Padding(4, 0),
								))
								switch {
								case resultsLoading.Get() && len(results.Get()) == 0:
									iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonRows, Rows: 3})
								case resultsErr.Get() != "":
									iui.EmptyState(iui.EmptyStateOptions{
										Icon:  iui.GlyphIcon(icons.MaterialWarning),
										Title: locales.FailedLoad(),
										Body:  resultsErr.Get(),
										Action: func() {
											iui.ButtonPrimary(locales.Retry(), iui.ButtonOptions{
												Size:    iui.SizeSmall,
												OnClick: func() { loadResults(0, false) },
											})
										},
									})
								case len(results.Get()) == 0:
									iui.EmptyState(iui.EmptyStateOptions{
										Icon:  iui.GlyphIcon(icons.MaterialCardGiftcard),
										Title: locales.AffiliationNoResults(),
									})
								default:
									for _, res := range results.Get() {
										item := ui.Row().Style(s.Of(
											s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center),
											s.Gap(12), s.Padding(10, 12), s.Radius(iui.RadiusCard),
											s.Background(iui.CardBg),
										))
										item.Children(func() {
											box := ui.Box().Style(s.Of(
												s.Width(38), s.Height(38), s.NoShrink(true), s.Radius(iui.RadiusControl),
												s.Background(iui.Secondary.Alpha(0.16)), s.Align(s.Center), s.Justify(s.Center),
											))
											box.Children(func() {
												iui.GlyphIcon(icons.MaterialAccountCircle).Element(19).Style(s.Of(s.Width(19), s.Height(19), s.TextColor(iui.Secondary)))
											})
											ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
												ui.Text(res.ResourceIdentifier).Style(s.Of(
													s.Font(iui.FontSans), s.FontSize(13.5), s.FontWeight(s.Semibold),
													s.TextColor(iui.BaseContent), s.SingleLine(true),
												))
												ui.Text(absoluteTime(c.Locale(), res.CreatedAt)).Style(s.Of(
													s.Font(iui.FontSans), s.FontSize(11.5), s.TextColor(iui.Dim),
												))
											})
										})
									}
									if resultsMore.Get() {
										ui.Box().Style(s.Of(s.Width(s.Fill), s.Align(s.Center))).Children(func() {
											iui.Button(locales.LoadMore(), iui.ButtonOptions{
												Size:     iui.SizeSmall,
												Disabled: resultsLoading.Get(),
												OnClick:  func() { loadResults(resultsOffset.Peek(), true) },
											})
										})
									}
								}
							}
						})
					})
				})
				sv.Style(s.Of(s.Grow(1), s.MinHeight(0)))
			})
		})
	})

	iui.Dialog(deleteOpen, iui.DialogOptions{
		Title:      locales.AffiliationDelete(),
		CloseLabel: locales.Close(),
		MaxWidth:   420,
	}, func() {
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(12, 14, 16, 16), s.Gap(14))).Children(func() {
			ui.Text(locales.AffiliationDeleteConfirm()).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(13.5), s.TextColor(iui.BaseContent), s.LineHeight(1.45),
			))
			ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Width(s.Fill), s.Justify(s.End), s.Gap(8),
			)).Children(func() {
				iui.Button(locales.Cancel(), iui.ButtonOptions{
					Size:    iui.SizeSmall,
					OnClick: func() { deleteOpen.Set(false) },
				})
				iui.ButtonDanger(locales.Delete(), iui.ButtonOptions{
					Size:     iui.SizeSmall,
					Disabled: deleting.Get(),
					OnClick: func() {
						sp := spell.Peek()
						if sp == nil {
							deleteOpen.Set(false)
							return
						}
						deleting.Set(true)
						go func() {
							err := src.DeleteAffiliationSpell(ctx, sp.ID)
							c.Post(func() {
								deleting.Set(false)
								deleteOpen.Set(false)
								if err != nil {
									showSnackbar(c, err.Error())
									return
								}
								a.popRoute()
							})
						}()
					},
				})
			})
		})
	})
}
