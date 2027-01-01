package app

import (
	"context"
	"fmt"
	"sort"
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

// StoreSource supplies the Stellar subscription store, gifts, and billing
// records.
type StoreSource interface {
	PaymentSource
	GetSubscriptionGroup(ctx context.Context, group string) (network.SubscriptionGroup, error)
	CreateSubscription(ctx context.Context, identifier string, days int) (network.WalletSubscription, error)
	CreateSubscriptionOrder(ctx context.Context, subscriptionID string) (network.WalletOrder, error)
	CancelSubscription(ctx context.Context, id string) error
	ActivateSubscription(ctx context.Context, group, subscriptionID string) error
	ListSentGifts(ctx context.Context, offset, take int) ([]network.WalletGift, error)
	ListReceivedGifts(ctx context.Context, offset, take int) ([]network.WalletGift, error)
	GetGift(ctx context.Context, id string) (network.WalletGift, error)
	PurchaseGift(ctx context.Context, req network.PurchaseGiftRequest) (network.WalletGift, error)
	CreateGiftOrder(ctx context.Context, giftID string) (network.WalletOrder, error)
	CancelGift(ctx context.Context, id string) error
	CheckGift(ctx context.Context, code string) (network.GiftCheckResult, error)
	RedeemGift(ctx context.Context, code string) error
	ListBillingRecords(ctx context.Context, offset, take int) ([]network.BillingRecord, int, error)
}

type storeAccountSearchSource interface {
	SearchAccounts(ctx context.Context, query string, offset, take int) (network.AccountSearchPage, error)
}

const stellarGroupID = "solian.stellar"

func storeTierName(identifier, displayName string) string {
	if strings.TrimSpace(displayName) != "" {
		return displayName
	}
	switch identifier {
	case "solian.stellar.primary":
		return locales.MembershipTierStellar()
	case "solian.stellar.nova":
		return locales.MembershipTierNova()
	case "solian.stellar.supernova":
		return locales.MembershipTierSupernova()
	}
	return locales.MembershipTierUnknown()
}

func storeGiftStatus(status int) (label string, ink s.Color) {
	switch status {
	case 0:
		return locales.GiftStatusCreated(), iui.Dim
	case 1:
		return locales.GiftStatusSent(), iui.Primary
	case 2:
		return locales.GiftStatusRedeemed(), iui.Success
	case 3:
		return locales.GiftStatusCancelled(), iui.Dim
	case 4:
		return locales.GiftStatusExpired(), iui.Error
	}
	return locales.GiftStatusUnknown(), iui.Dim
}

func storeWalletTiers(group network.SubscriptionGroup, requireGift bool) []network.SubscriptionCatalog {
	out := make([]network.SubscriptionCatalog, 0, len(group.Catalog.Items))
	for _, it := range group.Catalog.Items {
		ok := false
		for _, m := range it.AllowedPaymentMethods {
			if m == "solian.wallet" {
				ok = true
				break
			}
		}
		if ok && requireGift {
			// Gifts are usable when the tier allows wallet or gift payments;
			// if the server grants no gift method anywhere, fall back below.
			giftOK := false
			for _, m := range it.AllowedPaymentMethods {
				if m == "gift" {
					giftOK = true
					break
				}
			}
			if !giftOK {
				continue
			}
		}
		if ok {
			out = append(out, it)
		}
	}
	if requireGift && len(out) == 0 {
		for _, it := range group.Catalog.Items {
			for _, m := range it.AllowedPaymentMethods {
				if m == "solian.wallet" {
					out = append(out, it)
					break
				}
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].PerkLevel < out[j].PerkLevel })
	return out
}

// storePage renders Solian's StoreScreen (Stellar Program): current
// membership, plans, gifts, and billing.
func (a *App) storePage(wide func() bool) {
	c := ui.Current()
	src, hasSource := a.session.source.(StoreSource)
	authed := strings.TrimSpace(a.session.token) != "" || (a.session.source != nil && isStubSource(a.session.source))
	canFetch := hasSource && authed

	group := ui.NewSignalFunc[*network.SubscriptionGroup](nil, nil)
	loading := ui.NewSignal(canFetch)
	errMsg := ui.NewSignal("")
	canceling := ui.NewSignal(false)
	cancelOpen := ui.NewSignal(false)
	activating := ui.NewSignal(false)

	pay := newPayFlow()

	// Purchase dialog.
	purchaseOpen := ui.NewSignal(false)
	purchaseTier := ui.NewSignalFunc[*network.SubscriptionCatalog](nil, nil)
	purchaseMonths := ui.NewSignal(1)
	purchasing := ui.NewSignal(false)
	purchaseErr := ui.NewSignal("")

	// Gift dialog.
	giftOpen := ui.NewSignal(false)
	giftTier := ui.NewSignal("")
	giftRecipient := ui.NewSignalFunc[*network.Account](nil, nil)
	giftRecipientQuery := ui.NewSignal("")
	giftRecipientResults := ui.NewSignalFunc[[]network.Account](nil, nil)
	giftRecipientLoading := ui.NewSignal(false)
	giftMessage := ui.NewSignal("")
	giftBuying := ui.NewSignal(false)
	giftErr := ui.NewSignal("")
	giftCode := ui.NewSignal("")
	giftCodeOpen := ui.NewSignal(false)
	giftRedeemCode := ui.NewSignal("")
	redeeming := ui.NewSignal(false)

	// Gift history dialog.
	giftHistoryOpen := ui.NewSignal(false)
	giftHistorySent := ui.NewSignal(true)
	giftHistoryItems := ui.NewSignalFunc[[]network.WalletGift](nil, nil)
	giftHistoryLoading := ui.NewSignal(false)
	giftHistoryErr := ui.NewSignal("")

	// Billing dialog.
	billingOpen := ui.NewSignal(false)
	billing := ui.NewSignalFunc[[]network.BillingRecord](nil, nil)
	billingLoading := ui.NewSignal(false)
	billingErr := ui.NewSignal("")

	ctx, cancel := context.WithCancel(context.Background())
	ui.OnCleanup(cancel)

	var load func()
	load = func() {
		if !canFetch {
			return
		}
		loading.Set(true)
		errMsg.Set("")
		go func() {
			g, err := src.GetSubscriptionGroup(ctx, stellarGroupID)
			c.Post(func() {
				loading.Set(false)
				if err != nil {
					errMsg.Set(err.Error())
					return
				}
				group.Set(&g)
			})
		}()
	}
	if canFetch {
		load()
	}

	openPurchase := func(tier network.SubscriptionCatalog) {
		t := tier
		purchaseTier.Set(&t)
		purchaseMonths.Set(1)
		purchaseErr.Set("")
		purchaseOpen.Set(true)
	}

	startPurchase := func() {
		tier := purchaseTier.Peek()
		if tier == nil || purchasing.Peek() {
			return
		}
		purchasing.Set(true)
		purchaseErr.Set("")
		months := purchaseMonths.Peek()
		t := *tier
		go func() {
			sub, err := src.CreateSubscription(ctx, t.Identifier, 30*months)
			if err != nil {
				c.Post(func() {
					purchasing.Set(false)
					purchaseErr.Set(err.Error())
				})
				return
			}
			if sub.Status == 1 {
				c.Post(func() {
					purchasing.Set(false)
					purchaseOpen.Set(false)
					showSnackbar(c, locales.StorePurchaseSuccess())
					load()
				})
				return
			}
			order, err := src.CreateSubscriptionOrder(ctx, sub.Identifier)
			c.Post(func() {
				purchasing.Set(false)
				if err != nil {
					purchaseErr.Set(err.Error())
					return
				}
				purchaseOpen.Set(false)
				payer := ""
				if order.PayerWalletID != nil {
					payer = *order.PayerWalletID
				}
				pay.successMsg = locales.StorePurchaseSuccess()
				a.startPay(c, pay, order, payer, func(network.WalletOrder) { load() })
			})
		}()
	}

	redeemGift := func() {
		code := strings.TrimSpace(giftRedeemCode.Peek())
		if code == "" {
			giftErr.Set(locales.StoreGiftCodeRequired())
			return
		}
		redeeming.Set(true)
		giftErr.Set("")
		go func() {
			check, err := src.CheckGift(ctx, code)
			if err != nil {
				c.Post(func() {
					redeeming.Set(false)
					giftErr.Set(err.Error())
				})
				return
			}
			if !check.CanRedeem {
				msg := fmt.Sprint(check.Error)
				c.Post(func() {
					redeeming.Set(false)
					giftErr.Set(msg)
				})
				return
			}
			err = src.RedeemGift(ctx, code)
			c.Post(func() {
				redeeming.Set(false)
				if err != nil {
					giftErr.Set(err.Error())
					return
				}
				giftRedeemCode.Set("")
				showSnackbar(c, locales.GiftRedeemedSuccessfully())
				load()
			})
		}()
	}

	openGiftHistory := func(sent bool) {
		giftHistorySent.Set(sent)
		giftHistoryErr.Set("")
		giftHistoryLoading.Set(true)
		giftHistoryOpen.Set(true)
		go func() {
			var items []network.WalletGift
			var err error
			if sent {
				items, err = src.ListSentGifts(ctx, 0, 50)
			} else {
				items, err = src.ListReceivedGifts(ctx, 0, 50)
			}
			c.Post(func() {
				giftHistoryLoading.Set(false)
				if err != nil {
					giftHistoryErr.Set(err.Error())
					return
				}
				giftHistoryItems.Set(items)
			})
		}()
	}

	openBilling := func() {
		billingErr.Set("")
		billingLoading.Set(true)
		billingOpen.Set(true)
		go func() {
			items, _, err := src.ListBillingRecords(ctx, 0, 50)
			c.Post(func() {
				billingLoading.Set(false)
				if err != nil {
					billingErr.Set(err.Error())
					return
				}
				billing.Set(items)
			})
		}()
	}

	// Recipient search for gifts.
	var searchSeq int
	ui.Watch(giftRecipientQuery.Get, func(q, _ string) {
		q = strings.TrimSpace(q)
		if q == "" {
			giftRecipientResults.Set(nil)
			return
		}
		search, ok := a.session.source.(storeAccountSearchSource)
		if !ok {
			return
		}
		searchSeq++
		seq := searchSeq
		giftRecipientLoading.Set(true)
		go func() {
			res, err := search.SearchAccounts(ctx, q, 0, 10)
			c.Post(func() {
				if seq != searchSeq {
					return
				}
				giftRecipientLoading.Set(false)
				if err != nil {
					return
				}
				giftRecipientResults.Set(res.Accounts)
			})
		}()
	})

	startGiftPurchase := func() {
		if giftBuying.Peek() {
			return
		}
		tier := giftTier.Peek()
		if tier == "" {
			giftErr.Set(locales.NoTiersAvailable())
			return
		}
		giftBuying.Set(true)
		giftErr.Set("")
		req := network.PurchaseGiftRequest{
			SubscriptionIdentifier: tier,
			Message:                strings.TrimSpace(giftMessage.Peek()),
		}
		if rec := giftRecipient.Peek(); rec != nil {
			req.RecipientID = rec.ID
		}
		go func() {
			gift, err := src.PurchaseGift(ctx, req)
			if err != nil {
				c.Post(func() {
					giftBuying.Set(false)
					giftErr.Set(err.Error())
				})
				return
			}
			if gift.Status == 1 {
				c.Post(func() {
					giftBuying.Set(false)
					giftOpen.Set(false)
					giftCode.Set(gift.GiftCode)
					giftCodeOpen.Set(true)
					showSnackbar(c, locales.StoreGiftPurchaseSuccess())
					openGiftHistory(true)
				})
				return
			}
			order, err := src.CreateGiftOrder(ctx, gift.ID)
			c.Post(func() {
				giftBuying.Set(false)
				if err != nil {
					giftErr.Set(err.Error())
					return
				}
				giftOpen.Set(false)
				payer := ""
				if order.PayerWalletID != nil {
					payer = *order.PayerWalletID
				}
				pay.successMsg = locales.StoreGiftPurchaseSuccess()
				a.startPay(c, pay, order, payer, func(network.WalletOrder) {
					go func() {
						updated, err := src.GetGift(ctx, gift.ID)
						c.Post(func() {
							if err == nil {
								giftCode.Set(updated.GiftCode)
								giftCodeOpen.Set(true)
							}
							load()
							openGiftHistory(true)
						})
					}()
				})
			})
		}()
	}

	page := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Height(s.Fill), s.Background(iui.Base100),
	))
	page.Children(func() {
		a.subPageHeader(locales.StoreTitle(), iui.GlyphIcon(icons.MaterialStorefront), func() {
			ui.Show(func() bool { return canFetch }, func() {
				ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(2))).Children(func() {
					headerIcon(locales.GiftSubscriptions(), iui.GlyphIcon(icons.MaterialCardGiftcard), func() {
						if g := group.Peek(); g != nil {
							tiers := storeWalletTiers(*g, true)
							if len(tiers) > 0 {
								giftTier.Set(tiers[0].Identifier)
							}
						}
						giftErr.Set("")
						giftRecipient.Set(nil)
						giftRecipientQuery.Set("")
						giftRecipientResults.Set(nil)
						giftMessage.Set("")
						giftOpen.Set(true)
					})
					headerIcon(locales.StoreBilling(), iui.GlyphIcon(icons.MaterialDescription), openBilling)
					headerIcon(locales.Refresh(), iui.GlyphIcon(icons.MaterialRefresh), load)
				})
			})
		})
		host := ui.Box().Style(s.Of(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Align(s.Center)))
		host.Children(func() {
			col := ui.Column().Style(s.Of(s.Width(s.Fill), s.MaxWidth(760), s.Height(s.Fill), s.MinHeight(0), s.PaddingX(12)))
			col.Children(func() {
				sv := iui.ScrollView(iui.ScrollOptions{Extent: 24, Color: iui.Base100}, func() {
					ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(4, 0, 32, 24), s.Gap(14))).Children(func() {
						if !canFetch {
							iui.EmptyState(iui.EmptyStateOptions{
								Icon:  iui.GlyphIcon(icons.MaterialStorefront),
								Title: locales.SignIn(),
								Body:  locales.StellarProgramAbout(),
								Action: func() {
									iui.ButtonPrimary(locales.SettingsTitle(), iui.ButtonOptions{
										Size:    iui.SizeSmall,
										OnClick: a.openSettings,
									})
								},
							})
							return
						}
						ui.Dynamic(func() {
							switch {
							case loading.Get() && group.Get() == nil:
								iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonFeed, Rows: 4})
							case errMsg.Get() != "" && group.Get() == nil:
								iui.EmptyState(iui.EmptyStateOptions{
									Icon:  iui.GlyphIcon(icons.MaterialWarning),
									Title: locales.FailedLoad(),
									Body:  errMsg.Get(),
									Action: func() {
										iui.ButtonPrimary(locales.Retry(), iui.ButtonOptions{
											Size:    iui.SizeSmall,
											OnClick: load,
										})
									},
								})
							case group.Get() != nil:
								g := *group.Get()
								now := c.Now()
								// Hero: current membership.
								a.storeMembershipCard(g, now, cancelOpen, load)
								// Next queued plan.
								if g.Next != nil {
									ui.Column().Style(s.Of(
										s.Width(s.Fill), s.Gap(8), s.Padding(14, 16),
										s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
									)).Children(func() {
										ui.Text(locales.StoreNextPlan()).Style(s.Of(
											s.Font(iui.FontSans), s.FontSize(13), s.FontWeight(s.Bold),
											s.TextColor(iui.Dim),
										))
										ui.Row().Style(s.Of(
											s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(10),
										)).Children(func() {
											ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
												ui.Text(storeTierName(g.Next.Definition.Identifier, g.Next.Definition.DisplayName)).Style(s.Of(
													s.Font(iui.FontSans), s.FontSize(14), s.FontWeight(s.Semibold),
													s.TextColor(iui.BaseContent),
												))
												ui.Text(absoluteTime(c.Locale(), g.Next.Subscription.BegunAt)).Style(s.Of(
													s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim),
												))
											})
											iui.Button(locales.StoreSwitchPlan(), iui.ButtonOptions{
												Size:     iui.SizeSmall,
												Disabled: activating.Get(),
												OnClick: func() {
													if activating.Peek() {
														return
													}
													activating.Set(true)
													id := g.Next.Subscription.ID
													go func() {
														err := src.ActivateSubscription(ctx, g.GroupIdentifier, id)
														c.Post(func() {
															activating.Set(false)
															if err != nil {
																showSnackbar(c, err.Error())
																return
															}
															showSnackbar(c, locales.StorePurchaseSuccess())
															load()
														})
													}()
												},
											})
										})
									})
								}

								// Plan tiers.
								ui.Text(locales.StoreTiersTitle()).Style(s.Of(
									s.Font(iui.FontSans), s.FontSize(14), s.FontWeight(s.Bold),
									s.TextColor(iui.BaseContent), s.PaddingTop(4),
								))
								tiers := storeWalletTiers(g, false)
								if len(tiers) == 0 {
									ui.Text(locales.NoTiersAvailable()).Style(s.Of(
										s.Font(iui.FontSans), s.FontSize(13), s.TextColor(iui.Dim),
									))
								}
								for i := range tiers {
									tier := tiers[i]
									isCurrent := g.Current != nil && g.Current.Definition.Identifier == tier.Identifier
									a.storeTierCard(tier, isCurrent, func() { openPurchase(tier) })
								}
								// Utility tiles.
								ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(8))).Children(func() {
									a.storeUtilityRow(iui.GlyphIcon(icons.MaterialCardGiftcard), locales.GiftSubscriptions(), locales.PurchaseAGift(), func() {
										tiers := storeWalletTiers(g, true)
										if len(tiers) > 0 {
											giftTier.Set(tiers[0].Identifier)
										}
										giftErr.Set("")
										giftRecipient.Set(nil)
										giftRecipientQuery.Set("")
										giftRecipientResults.Set(nil)
										giftMessage.Set("")
										giftOpen.Set(true)
									})
									a.storeUtilityRow(iui.GlyphIcon(icons.MaterialDescription), locales.StoreBilling(), locales.StoreBillingDescription(), openBilling)
								})
							}
						})
					})
				})
				sv.Style(s.Of(s.Grow(1), s.MinHeight(0)))
			})
		})
	})

	// Cancel membership confirmation.
	iui.Dialog(cancelOpen, iui.DialogOptions{
		Title:      locales.MembershipCancelConfirm(),
		CloseLabel: locales.Close(),
		MaxWidth:   420,
	}, func() {
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(12, 14, 16, 16), s.Gap(14))).Children(func() {
			ui.Text(locales.StoreCancelConfirm()).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(13.5), s.TextColor(iui.BaseContent), s.LineHeight(1.45),
			))
			ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Width(s.Fill), s.Justify(s.End), s.Gap(8),
			)).Children(func() {
				iui.Button(locales.Cancel(), iui.ButtonOptions{
					Size:    iui.SizeSmall,
					OnClick: func() { cancelOpen.Set(false) },
				})
				iui.ButtonDanger(locales.MembershipCancel(), iui.ButtonOptions{
					Size:     iui.SizeSmall,
					Disabled: canceling.Get(),
					OnClick: func() {
						g := group.Peek()
						if g == nil || g.Current == nil {
							cancelOpen.Set(false)
							return
						}
						canceling.Set(true)
						id := g.Current.Subscription.ID
						go func() {
							err := src.CancelSubscription(ctx, id)
							c.Post(func() {
								canceling.Set(false)
								cancelOpen.Set(false)
								if err != nil {
									showSnackbar(c, err.Error())
									return
								}
								showSnackbar(c, locales.MembershipCancelSuccess())
								load()
							})
						}()
					},
				})
			})
		})
	})

	// Subscription purchase dialog.
	ui.Dynamic(func() {
		tier := purchaseTier.Get()
		if tier == nil {
			return
		}
		iui.Dialog(purchaseOpen, iui.DialogOptions{
			Title:      locales.SubscribeNow(),
			CloseLabel: locales.Close(),
			MaxWidth:   440,
		}, func() {
			ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(14, 16, 16, 16), s.Gap(12))).Children(func() {
				ui.Column().Style(s.Of(
					s.Width(s.Fill), s.Gap(4), s.Padding(12, 14), s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
				)).Children(func() {
					ui.Text(storeTierName(tier.Identifier, tier.DisplayName)).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(17), s.FontWeight(s.Bold), s.TextColor(iui.BaseContent),
					))
					ui.Text(strconv.Itoa(tier.BasePrice) + " " + tier.Currency).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(13), s.TextColor(iui.Dim),
					))
				})
				ui.Text(locales.StellarDurationNote()).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.Dim), s.LineHeight(1.4),
				))
				ui.Text(locales.StorePlanMonths(purchaseMonths.Get())).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(12.5), s.FontWeight(s.Semibold), s.TextColor(iui.BaseContent),
				))
				ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Wrap(true), s.Gap(8))).Children(func() {
					for _, months := range []int{1, 3, 6, 12} {
						m := months
						btn := ui.ButtonBase().Label(locales.StorePlanMonths(m)).Style(s.Of(
							s.Direction(s.Horizontal), s.Align(s.Center), s.Padding(5, 11),
							s.Radius(iui.RadiusCapsule), s.Hover(s.Background(iui.CardBgHover)), navMotion,
						))
						btn.OnClick(func() { purchaseMonths.Set(m) })
						btn.Children(func() {
							ui.Dynamic(func() {
								active := purchaseMonths.Get() == m
								if active {
									btn.Style(s.Of(s.Background(iui.Primary.Alpha(0.16))))
								} else {
									btn.Style(s.Of(s.Background(iui.Base200)))
								}
								ui.Text(locales.StorePlanMonths(m)).Style(s.Of(
									s.Font(iui.FontSans), s.FontSize(12), s.FontWeight(s.Semibold),
									s.TextColor(inkFor(active)),
								))
							})
						})
					}
				})
				ui.Text(strconv.Itoa(tier.BasePrice*purchaseMonths.Get()) + " " + tier.Currency).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(15), s.FontWeight(s.Bold), s.TextColor(iui.Primary),
				))
				if msg := purchaseErr.Get(); msg != "" {
					ui.Text(msg).Style(s.Of(s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.Error)))
				}
				ui.Row().Style(s.Of(
					s.Direction(s.Horizontal), s.Width(s.Fill), s.Justify(s.End), s.Gap(8),
				)).Children(func() {
					iui.Button(locales.Cancel(), iui.ButtonOptions{
						Size:    iui.SizeSmall,
						OnClick: func() { purchaseOpen.Set(false) },
					})
					label := locales.SubscribeNow()
					if purchasing.Get() {
						label = locales.Processing()
					}
					iui.ButtonPrimary(label, iui.ButtonOptions{
						Size:     iui.SizeSmall,
						Disabled: purchasing.Get(),
						OnClick:  startPurchase,
					})
				})
			})
		})
	})

	// Gift purchase / redeem dialog.
	ui.Dynamic(func() {
		g := group.Get()
		var tiers []network.SubscriptionCatalog
		if g != nil {
			tiers = storeWalletTiers(*g, true)
		}
		iui.Dialog(giftOpen, iui.DialogOptions{
			Title:      locales.GiftSubscriptions(),
			CloseLabel: locales.Close(),
			MaxWidth:   480,
			MaxHeight:  660,
		}, func() {
			ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(14, 16, 16, 16), s.Gap(12))).Children(func() {
				ui.Text(locales.StoreGiftPlan()).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(12.5), s.FontWeight(s.Semibold), s.TextColor(iui.Dim),
				))
				if len(tiers) == 0 {
					ui.Text(locales.NoTiersAvailable()).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(13), s.TextColor(iui.Dim),
					))
				} else {
					ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Wrap(true), s.Gap(8))).Children(func() {
						for _, t := range tiers {
							id := t.Identifier
							label := storeTierName(t.Identifier, t.DisplayName)
							btn := ui.ButtonBase().Label(label).Style(s.Of(
								s.Direction(s.Horizontal), s.Align(s.Center), s.Padding(5, 11),
								s.Radius(iui.RadiusCapsule), s.Hover(s.Background(iui.CardBgHover)), navMotion,
							))
							btn.OnClick(func() { giftTier.Set(id) })
							btn.Children(func() {
								ui.Dynamic(func() {
									active := giftTier.Get() == id
									if active {
										btn.Style(s.Of(s.Background(iui.Primary.Alpha(0.16))))
									} else {
										btn.Style(s.Of(s.Background(iui.Base200)))
									}
									ui.Text(label).Style(s.Of(
										s.Font(iui.FontSans), s.FontSize(12), s.FontWeight(s.Semibold),
										s.TextColor(inkFor(active)),
									))
								})
							})
						}
					})
				}
				ui.Dynamic(func() {
					rec := giftRecipient.Get()
					if rec != nil {
						row := ui.Row().Style(s.Of(
							s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(8),
							s.Padding(8, 10), s.Radius(iui.RadiusControl), s.Background(iui.Base200),
						))
						row.Children(func() {
							ui.Text(rec.DisplayName()).Style(s.Of(
								s.Font(iui.FontSans), s.FontSize(13), s.FontWeight(s.Semibold),
								s.TextColor(iui.BaseContent), s.Grow(1),
							))
							iui.Button(locales.ClearSearch(), iui.ButtonOptions{
								Size: iui.SizeXSmall,
								OnClick: func() {
									giftRecipient.Set(nil)
									giftRecipientQuery.Set("")
								},
							})
						})
						return
					}
					fe := iui.SearchField(giftRecipientQuery, iui.SearchOptions{
						Placeholder: locales.StoreGiftRecipientSearch(),
						Label:       locales.StoreGiftRecipientSearch(),
						ClearLabel:  locales.ClearSearch(),
					})
					fe.Style(s.Of(s.Width(s.Fill)))
					if giftRecipientLoading.Get() {
						iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonRows, Rows: 1})
					}
					results := giftRecipientResults.Get()
					if len(results) > 0 {
						ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(2))).Children(func() {
							for i := range results {
								acc := results[i]
								btn := ui.ButtonBase().Label(acc.DisplayName()).Style(s.Of(
									s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center),
									s.Gap(8), s.Padding(6, 8), s.Radius(iui.RadiusControl),
									s.Background(s.Transparent), s.Hover(s.Background(iui.CardBgHover)), cardMotion,
								))
								btn.OnClick(func() {
									cp := acc
									giftRecipient.Set(&cp)
									giftRecipientQuery.Set("")
									giftRecipientResults.Set(nil)
								})
								btn.Children(func() {
									ui.Text(acc.DisplayName() + " @" + acc.Name).Style(s.Of(
										s.Font(iui.FontSans), s.FontSize(13), s.TextColor(iui.BaseContent),
									))
								})
							}
						})
					}
				})
				msgFe := iui.TextField(giftMessage, iui.FieldOptions{
					Label: locales.StoreGiftMessage(), Size: iui.FieldMedium,
				})
				msgFe.Style(s.Of(s.Width(s.Fill)))
				if msg := giftErr.Get(); msg != "" {
					ui.Text(msg).Style(s.Of(s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.Error)))
				}
				ui.Box().Style(s.Of(s.Width(s.Fill), s.Align(s.End))).Children(func() {
					label := locales.StoreBuyGift()
					if giftBuying.Get() {
						label = locales.Processing()
					}
					iui.ButtonPrimary(label, iui.ButtonOptions{
						Size:     iui.SizeSmall,
						Disabled: giftBuying.Get(),
						OnClick:  startGiftPurchase,
					})
				})
				// Redeem section.
				ui.Box().Style(s.Of(s.Width(s.Fill), s.Height(1), s.Background(iui.LineSoft), s.MarginY(2)))
				ui.Text(locales.EnterGiftCodeToRedeem()).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(12.5), s.FontWeight(s.Semibold), s.TextColor(iui.Dim),
				))
				ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(8))).Children(func() {
					codeFe := iui.TextField(giftRedeemCode, iui.FieldOptions{
						Label: locales.EnterGiftCode(), Size: iui.FieldMedium,
					})
					codeFe.Style(s.Of(s.Grow(1), s.MinWidth(0)))
					iui.Button(locales.StoreRedeem(), iui.ButtonOptions{
						Size:     iui.SizeSmall,
						Disabled: redeeming.Get(),
						OnClick:  redeemGift,
					})
				})
				// History shortcuts.
				ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Width(s.Fill), s.Gap(8))).Children(func() {
					iui.Button(locales.SentGifts(), iui.ButtonOptions{
						Size:    iui.SizeSmall,
						OnClick: func() { openGiftHistory(true) },
					})
					iui.Button(locales.ReceivedGifts(), iui.ButtonOptions{
						Size:    iui.SizeSmall,
						OnClick: func() { openGiftHistory(false) },
					})
				})
			})
		})
	})

	// Gift code dialog after purchase.
	iui.Dialog(giftCodeOpen, iui.DialogOptions{
		Title:      locales.GiftPurchased(),
		CloseLabel: locales.Close(),
		MaxWidth:   420,
	}, func() {
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(14, 16, 16, 16), s.Gap(12), s.Align(s.Center))).Children(func() {
			ui.Text(locales.StoreGiftCode()).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(12.5), s.FontWeight(s.Semibold), s.TextColor(iui.Dim),
			))
			code := giftCode.Get()
			box := ui.Box().Style(s.Of(
				s.Width(s.Fill), s.Padding(12, 14), s.Radius(iui.RadiusControl),
				s.Background(iui.CardBg), s.Align(s.Center),
			))
			box.Children(func() {
				ui.Text(code).Style(s.Of(
					s.Font(iui.FontMono), s.FontSize(17), s.FontWeight(s.Bold), s.TextColor(iui.BaseContent),
				))
			})
			iui.ButtonPrimary(locales.Copy(), iui.ButtonOptions{
				Size: iui.SizeSmall,
				OnClick: func() {
					c.WriteClipboard(code)
					showSnackbar(c, locales.StoreGiftCodeCopied())
				},
			})
		})
	})

	// Gift history dialog.
	ui.Dynamic(func() {
		title := locales.ReceivedGifts()
		if giftHistorySent.Get() {
			title = locales.SentGifts()
		}
		iui.Dialog(giftHistoryOpen, iui.DialogOptions{
			Title:      title,
			CloseLabel: locales.Close(),
			MaxWidth:   500,
			MaxHeight:  620,
		}, func() {
			ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(10, 10, 16, 12), s.Gap(8))).Children(func() {
				ui.Dynamic(func() {
					switch {
					case giftHistoryLoading.Get():
						iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonRows, Rows: 3})
					case giftHistoryErr.Get() != "":
						ui.Text(giftHistoryErr.Get()).Style(s.Of(s.Font(iui.FontSans), s.FontSize(13), s.TextColor(iui.Error)))
					case len(giftHistoryItems.Get()) == 0:
						text := locales.NoReceivedGifts()
						if giftHistorySent.Get() {
							text = locales.NoSentGifts()
						}
						ui.Text(text).Style(s.Of(s.Font(iui.FontSans), s.FontSize(13), s.TextColor(iui.Dim), s.Padding(12)))
					default:
						for i := range giftHistoryItems.Get() {
							g := giftHistoryItems.Get()[i]
							a.storeGiftRow(c, g, giftHistorySent.Get(), func() {
								openGiftHistory(giftHistorySent.Peek())
							}, func() {
								c.WriteClipboard(g.GiftCode)
								showSnackbar(c, locales.StoreGiftCodeCopied())
							})
						}
					}
				})
			})
		})
	})

	// Billing records dialog.
	iui.Dialog(billingOpen, iui.DialogOptions{
		Title:      locales.StoreBillingTitle(),
		CloseLabel: locales.Close(),
		MaxWidth:   500,
		MaxHeight:  620,
	}, func() {
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(10, 10, 16, 12), s.Gap(8))).Children(func() {
			ui.Dynamic(func() {
				switch {
				case billingLoading.Get():
					iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonRows, Rows: 3})
				case billingErr.Get() != "":
					ui.Text(billingErr.Get()).Style(s.Of(s.Font(iui.FontSans), s.FontSize(13), s.TextColor(iui.Error)))
				case len(billing.Get()) == 0:
					ui.Text(locales.StoreBillingEmpty()).Style(s.Of(s.Font(iui.FontSans), s.FontSize(13), s.TextColor(iui.Dim), s.Padding(12)))
				default:
					for i := range billing.Get() {
						rec := billing.Get()[i]
						a.storeBillingRow(c, rec)
					}
				}
			})
		})
	})

	a.registerPayDialog(pay)
}

func (a *App) storeMembershipCard(g network.SubscriptionGroup, now time.Time, cancelOpen *ui.Signal[bool], refresh func()) {
	cur := g.Current
	card := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Gap(10), s.Padding(16, 18), s.Radius(iui.RadiusCard),
		s.Background(iui.CardBg),
	))
	card.Children(func() {
		row := ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(12),
		))
		row.Children(func() {
			box := ui.Box().Style(s.Of(
				s.Width(46), s.Height(46), s.NoShrink(true), s.Radius(23),
				s.Background(iui.Primary.Alpha(0.16)), s.Align(s.Center), s.Justify(s.Center),
			))
			box.Children(func() {
				iui.GlyphIcon(icons.MaterialWorkspacePremium).Element(24).Style(s.Of(s.Width(24), s.Height(24), s.TextColor(iui.Primary)))
			})
			ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
				ui.Text(locales.StellarProgram()).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(18), s.FontWeight(s.Bold), s.TextColor(iui.BaseContent),
				))
				if cur != nil {
					ui.Text(storeTierName(cur.Definition.Identifier, cur.Definition.DisplayName)).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(iui.Primary),
					))
				} else {
					ui.Text(locales.StellarDurationNote()).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.Dim),
					))
				}
			})
		})
		if cur != nil {
			ui.Text(locales.StellarProgramAbout()).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.Dim), s.LineHeight(1.45),
			))
			meta := ""
			if cur.Subscription.RenewalAt != nil {
				meta = locales.StoreRenewsAt(absoluteTime(ui.Current().Locale(), *cur.Subscription.RenewalAt))
			} else if cur.Subscription.EndedAt != nil {
				meta = locales.StoreExpiresAt(absoluteTime(ui.Current().Locale(), *cur.Subscription.EndedAt))
			}
			if meta != "" {
				a.actionLogMeta(iui.GlyphIcon(icons.MaterialSchedule), meta)
			}
			wallet := cur.Subscription.PaymentMethod == nil || *cur.Subscription.PaymentMethod == "solian.wallet"
			if wallet {
				ui.Box().Style(s.Of(s.Width(s.Fill), s.Align(s.Start))).Children(func() {
					iui.ButtonDanger(locales.MembershipCancel(), iui.ButtonOptions{
						Size:    iui.SizeSmall,
						OnClick: func() { cancelOpen.Set(true) },
					})
				})
			}
		} else {
			ui.Text(locales.StellarProgramAbout()).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.Dim), s.LineHeight(1.45),
			))
		}
		_ = now
		_ = refresh
	})
}

func (a *App) storeTierCard(tier network.SubscriptionCatalog, current bool, onPurchase func()) {
	card := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Gap(8), s.Padding(14, 16), s.Radius(iui.RadiusCard),
		s.Background(iui.CardBg),
	))
	card.Children(func() {
		ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(8),
		)).Children(func() {
			ui.Text(storeTierName(tier.Identifier, tier.DisplayName)).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(15), s.FontWeight(s.Bold), s.TextColor(iui.BaseContent),
				s.Grow(1),
			))
			if tier.DisplayConfig != nil && strings.TrimSpace(tier.DisplayConfig.BadgeText) != "" {
				ui.Text(tier.DisplayConfig.BadgeText).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(10.5), s.FontWeight(s.Bold), s.TextColor(iui.Primary),
					s.Padding(2, 7), s.Radius(iui.RadiusCapsule), s.Background(iui.Primary.Alpha(0.14)),
				))
			}
			if current {
				ui.Text(locales.StoreCurrentPlan()).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(10.5), s.FontWeight(s.Bold), s.TextColor(iui.Success),
					s.Padding(2, 7), s.Radius(iui.RadiusCapsule), s.Background(iui.Success.Alpha(0.14)),
				))
			}
		})
		ui.Text(strconv.Itoa(tier.BasePrice) + " " + tier.Currency).Style(s.Of(
			s.Font(iui.FontSans), s.FontSize(20), s.FontWeight(s.Bold), s.TextColor(iui.Primary),
		))
		ui.Text(fmt.Sprintf("XP ×%.2f · +%d golds", tier.ExperienceMultiplier, tier.GoldenPointReward)).Style(s.Of(
			s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim),
		))
		if tier.MinimumAccountLevel > 0 {
			ui.Text(fmt.Sprintf("Requires level %d", tier.MinimumAccountLevel)).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim),
			))
		}
		ui.Box().Style(s.Of(s.Width(s.Fill), s.Align(s.End))).Children(func() {
			label := locales.SubscribeNow()
			if current {
				label = locales.ChooseYourPlan()
			}
			iui.ButtonPrimary(label, iui.ButtonOptions{
				Size:    iui.SizeSmall,
				OnClick: onPurchase,
			})
		})
	})
}

func (a *App) storeUtilityRow(icon iui.Icon, title, subtitle string, onClick func()) {
	btn := ui.ButtonBase().Label(title).Style(s.Of(
		s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(12),
		s.Padding(10, 12), s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
		s.Hover(s.Background(iui.CardBgHover)), cardMotion,
	))
	btn.OnClick(onClick)
	btn.Children(func() {
		icon.Element(20).Style(s.Of(s.Width(20), s.Height(20), s.TextColor(iui.Primary)))
		ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
			ui.Text(title).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(13.5), s.FontWeight(s.Semibold), s.TextColor(iui.BaseContent),
			))
			ui.Text(subtitle).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim),
			))
		})
	})
}

func (a *App) storeGiftRow(c *ui.Context, g network.WalletGift, sent bool, onChanged, onCopy func()) {
	statusLabel, statusInk := storeGiftStatus(g.Status)
	card := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Gap(6), s.Padding(10, 12), s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
	))
	card.Children(func() {
		ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(8),
		)).Children(func() {
			ui.Text(g.GiftCode).Style(s.Of(
				s.Font(iui.FontMono), s.FontSize(13.5), s.FontWeight(s.Bold), s.TextColor(iui.BaseContent),
				s.Grow(1), s.SingleLine(true),
			))
			ui.Text(statusLabel).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(10.5), s.FontWeight(s.Bold), s.TextColor(statusInk),
				s.Padding(2, 7), s.Radius(iui.RadiusCapsule), s.Background(statusInk.Alpha(0.14)),
			))
		})
		meta := storeTierName(g.SubscriptionIdentifier, "")
		if sent && g.Recipient != nil {
			meta += " · " + g.Recipient.Name
		}
		if !sent && g.Gifter != nil {
			meta += " · " + g.Gifter.Name
		}
		ui.Text(meta).Style(s.Of(s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim)))
		if g.Message != nil && strings.TrimSpace(*g.Message) != "" {
			ui.Text(*g.Message).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.BaseContent), s.LineHeight(1.35),
			))
		}
		ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(8))).Children(func() {
			ui.Text(absoluteTime(c.Locale(), g.CreatedAt)).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(11), s.TextColor(iui.Faint), s.Grow(1),
			))
			iui.Button(locales.Copy(), iui.ButtonOptions{Size: iui.SizeXSmall, OnClick: onCopy})
			if sent && (g.Status == 0 || g.Status == 1) {
				id := g.ID
				iui.ButtonDanger(locales.CancelGift(), iui.ButtonOptions{
					Size: iui.SizeXSmall,
					OnClick: func() {
						src := a.session.source.(StoreSource)
						go func() {
							err := src.CancelGift(context.Background(), id)
							c.Post(func() {
								if err != nil {
									showSnackbar(c, err.Error())
									return
								}
								showSnackbar(c, locales.GiftCancelledSuccessfully())
								onChanged()
							})
						}()
					},
				})
			}
		})
	})
}

func (a *App) storeBillingRow(c *ui.Context, rec network.BillingRecord) {
	title := rec.Provider
	if rec.ProductIdentifier != nil && strings.TrimSpace(*rec.ProductIdentifier) != "" {
		title = *rec.ProductIdentifier
	}
	status := ""
	if len(rec.Orders) > 0 {
		status = orderStatusLabel(rec.Orders[0].Status)
	} else if len(rec.Subscriptions) > 0 {
		if rec.Subscriptions[0].IsActive {
			status = locales.Active()
		} else {
			status = locales.Inactive()
		}
	}
	row := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Gap(4), s.Padding(10, 12), s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
	))
	row.Children(func() {
		ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(8))).Children(func() {
			ui.Text(title).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(13.5), s.FontWeight(s.Semibold), s.TextColor(iui.BaseContent),
				s.Grow(1), s.SingleLine(true),
			))
			if status != "" {
				ui.Text(status).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(iui.Primary),
					s.Padding(2, 7), s.Radius(iui.RadiusCapsule), s.Background(iui.Primary.Alpha(0.14)),
				))
			}
		})
		detail := rec.Provider
		if strings.TrimSpace(rec.ExternalID) != "" {
			detail += " · " + rec.ExternalID
		}
		detail += " · " + absoluteTime(c.Locale(), rec.BegunAt)
		ui.Text(detail).Style(s.Of(
			s.Font(iui.FontSans), s.FontSize(11.5), s.TextColor(iui.Dim), s.SingleLine(true),
		))
		if len(rec.Orders) > 0 && strings.TrimSpace(rec.Orders[0].ID) != "" {
			orderID := rec.Orders[0].ID
			link := ui.ButtonBase().Label(locales.Details()).Style(s.Of(
				s.Direction(s.Horizontal), s.Width(s.Fit), s.Align(s.Center), s.Gap(4),
				s.Padding(2, 0), s.Background(s.Transparent),
			))
			link.OnClick(func() { a.openOrderDetail(orderID) })
			link.Children(func() {
				ui.Text(locales.Details()).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(iui.Primary),
				))
				iui.GlyphIcon(icons.MaterialChevronRight).Element(14).Style(s.Of(s.Width(14), s.Height(14), s.TextColor(iui.Primary)))
			})
		}
	})
}
