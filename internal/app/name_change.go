package app

import (
	"context"
	"strings"

	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf/blueprints/iui"
	"src.solsynth.dev/islandui/iuf/icons"
	s "src.solsynth.dev/islandui/iuf/style"
	"src.solsynth.dev/islandui/iuf/ui"
)

// NameChangeCardSource supplies the name change card purchase and use flow.
type NameChangeCardSource interface {
	PaymentSource
	ListNameChangeCards(ctx context.Context) ([]network.NameChangeCardPurchase, error)
	OrderNameChangeCard(ctx context.Context) (network.NameChangeCardOrder, error)
	UseNameChangeCard(ctx context.Context, target, targetID, newName string) (network.NameChangeCardPurchase, error)
}

type nameChangeState struct {
	open       *ui.Signal[bool]
	cards      *ui.Signal[[]network.NameChangeCardPurchase]
	loading    *ui.Signal[bool]
	errMsg     *ui.Signal[string]
	buying     *ui.Signal[bool]
	confirmBuy *ui.Signal[bool]
	useOpen    *ui.Signal[bool]
	useCard    *ui.Signal[*network.NameChangeCardPurchase]
	newName    *ui.Signal[string]
	useErr     *ui.Signal[string]
	using      *ui.Signal[bool]
	pay        *payFlow
}

func newNameChangeState() *nameChangeState {
	return &nameChangeState{
		open:       ui.NewSignal(false),
		cards:      ui.NewSignalFunc[[]network.NameChangeCardPurchase](nil, nil),
		loading:    ui.NewSignal(false),
		errMsg:     ui.NewSignal(""),
		buying:     ui.NewSignal(false),
		confirmBuy: ui.NewSignal(false),
		useOpen:    ui.NewSignal(false),
		useCard:    ui.NewSignalFunc[*network.NameChangeCardPurchase](nil, nil),
		newName:    ui.NewSignal(""),
		useErr:     ui.NewSignal(""),
		using:      ui.NewSignal(false),
		pay:        newPayFlow(),
	}
}

func (a *App) openNameChangeDialog(ns *nameChangeState, c *ui.Context) {
	ns.open.Set(true)
	a.loadNameChangeCards(ns, c)
}

func (a *App) loadNameChangeCards(ns *nameChangeState, c *ui.Context) {
	src, ok := a.session.source.(NameChangeCardSource)
	if !ok {
		ns.loading.Set(false)
		ns.errMsg.Set(locales.ChatSignInBody())
		return
	}
	ns.loading.Set(true)
	ns.errMsg.Set("")
	go func() {
		cards, err := src.ListNameChangeCards(context.Background())
		c.Post(func() {
			ns.loading.Set(false)
			if err != nil {
				ns.errMsg.Set(err.Error())
				return
			}
			ns.cards.Set(cards)
		})
	}()
}

func (a *App) nameChangeCardDialog(ns *nameChangeState, c *ui.Context) {
	iui.Dialog(ns.open, iui.DialogOptions{
		Title:      locales.NameChangeCardSheetTitle(),
		CloseLabel: locales.Close(),
		MaxWidth:   500,
		Height:     620,
	}, func() {
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(14, 16, 16, 18), s.Gap(12))).Children(func() {
			info := ui.Column().Style(s.Of(
				s.Width(s.Fill), s.Gap(4), s.Padding(12, 14), s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
			)).Children(func() {
				ui.Text(locales.NameChangeCardPrice()).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(16), s.FontWeight(s.Bold), s.TextColor(iui.BaseContent),
				))
				ui.Text(locales.NameChangeCardCooldownHint()).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.Dim),
				))
			})
			_ = info
			ui.Box().Style(s.Of(s.Width(s.Fill))).Children(func() {
				label := locales.NameChangeCardPurchase()
				if ns.buying.Get() {
					label = locales.Processing()
				}
				iui.ButtonPrimary(label, iui.ButtonOptions{
					Size:     iui.SizeSmall,
					Disabled: ns.buying.Get(),
					OnClick: func() {
						ns.confirmBuy.Set(true)
					},
				})
			})
			ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(8),
			)).Children(func() {
				ui.Text(locales.NameChangeCardHistory()).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(13), s.FontWeight(s.Bold),
					s.TextColor(iui.Dim), s.Grow(1),
				))
				iui.Button(locales.Refresh(), iui.ButtonOptions{
					Size:    iui.SizeXSmall,
					OnClick: func() { a.loadNameChangeCards(ns, c) },
				})
			})
			if msg := ns.errMsg.Get(); msg != "" {
				ui.Text(msg).Style(s.Of(s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.Error)))
			}
			ui.Dynamic(func() {
				switch {
				case ns.loading.Get() && len(ns.cards.Get()) == 0:
					iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonRows, Rows: 3})
				case len(ns.cards.Get()) == 0:
					iui.EmptyState(iui.EmptyStateOptions{
						Icon:  iui.GlyphIcon(icons.MaterialBadge),
						Title: locales.NameChangeCardNoCards(),
					})
				default:
					for i := range ns.cards.Get() {
						card := ns.cards.Get()[i]
						a.nameChangeCardRow(ns, c, card)
					}
				}
			})
		})
	})

	// Purchase confirmation.
	iui.Dialog(ns.confirmBuy, iui.DialogOptions{
		Title:      locales.NameChangeCardPurchaseConfirmTitle(),
		CloseLabel: locales.Close(),
		MaxWidth:   400,
	}, func() {
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(12, 14, 16, 16), s.Gap(14))).Children(func() {
			ui.Text(locales.NameChangeCardPurchaseConfirmMessage("100")).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(13.5), s.TextColor(iui.BaseContent), s.LineHeight(1.45),
			))
			ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Width(s.Fill), s.Justify(s.End), s.Gap(8),
			)).Children(func() {
				iui.Button(locales.Cancel(), iui.ButtonOptions{
					Size:    iui.SizeSmall,
					OnClick: func() { ns.confirmBuy.Set(false) },
				})
				iui.ButtonPrimary(locales.NameChangeCardPurchase(), iui.ButtonOptions{
					Size:     iui.SizeSmall,
					Disabled: ns.buying.Get(),
					OnClick: func() {
						ns.confirmBuy.Set(false)
						a.orderNameChangeCard(ns, c)
					},
				})
			})
		})
	})

	// Use card dialog.
	iui.Dialog(ns.useOpen, iui.DialogOptions{
		Title:      locales.NameChangeCardUse(),
		CloseLabel: locales.Close(),
		MaxWidth:   420,
	}, func() {
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(12, 14, 16, 16), s.Gap(12))).Children(func() {
			me := a.session.me.Peek()
			current := ""
			if me != nil {
				current = me.Name
			}
			ui.Text(locales.NameChangeCardCurrentName(current)).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.Dim),
			))
			field := iui.TextField(ns.newName, iui.FieldOptions{
				Label:       locales.NameChangeCardNewName(),
				Placeholder: locales.NameChangeCardNameHintAccount(),
				Size:        iui.FieldMedium,
			})
			field.Style(s.Of(s.Width(s.Fill)))
			if msg := ns.useErr.Get(); msg != "" {
				ui.Text(msg).Style(s.Of(s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.Error)))
			}
			ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Width(s.Fill), s.Justify(s.End), s.Gap(8),
			)).Children(func() {
				iui.Button(locales.Cancel(), iui.ButtonOptions{
					Size:    iui.SizeSmall,
					OnClick: func() { ns.useOpen.Set(false) },
				})
				label := locales.NameChangeCardRename()
				if ns.using.Get() {
					label = locales.Processing()
				}
				iui.ButtonPrimary(label, iui.ButtonOptions{
					Size:     iui.SizeSmall,
					Disabled: ns.using.Get(),
					OnClick: func() {
						src, ok := a.session.source.(NameChangeCardSource)
						name := strings.TrimSpace(ns.newName.Peek())
						if !ok {
							return
						}
						if name == "" {
							ns.useErr.Set(locales.NameChangeCardInvalidName())
							return
						}
						ns.using.Set(true)
						ns.useErr.Set("")
						go func() {
							_, err := src.UseNameChangeCard(context.Background(), "account", "", name)
							c.Post(func() {
								ns.using.Set(false)
								if err != nil {
									ns.useErr.Set(err.Error())
									return
								}
								ns.useOpen.Set(false)
								ns.newName.Set("")
								showSnackbar(c, locales.NameChangeCardUseSuccess())
								a.loadNameChangeCards(ns, c)
								a.refreshCurrentAccount(c)
							})
						}()
					},
				})
			})
		})
	})
}

func (a *App) nameChangeCardRow(ns *nameChangeState, c *ui.Context, card network.NameChangeCardPurchase) {
	label := locales.NameChangeCardPendingPayment()
	ink := iui.Warning
	usable := false
	switch {
	case card.Consumed():
		label = locales.NameChangeCardConsumed()
		ink = iui.Dim
	case card.Fulfilled():
		label = locales.NameChangeCardReady()
		ink = iui.Success
		usable = true
	}
	row := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Gap(6), s.Padding(10, 12), s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
	))
	row.Children(func() {
		ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(8),
		)).Children(func() {
			ui.Text(locales.NameChangeCardSheetTitle()).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(13.5), s.FontWeight(s.Semibold),
				s.TextColor(iui.BaseContent), s.Grow(1),
			))
			ui.Text(label).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(10.5), s.FontWeight(s.Bold), s.TextColor(ink),
				s.Padding(2, 7), s.Radius(iui.RadiusCapsule), s.Background(ink.Alpha(0.14)),
			))
		})
		if card.Fulfilled() && card.OldName != nil && card.NewName != nil && card.Consumed() {
			ui.Text("@" + *card.OldName + " → @" + *card.NewName).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim),
			))
		}
		ui.Text(absoluteTime(c.Locale(), card.CreatedAt)).Style(s.Of(
			s.Font(iui.FontSans), s.FontSize(11), s.TextColor(iui.Faint),
		))
		if usable {
			ui.Box().Style(s.Of(s.Width(s.Fill), s.Align(s.End))).Children(func() {
				iui.ButtonPrimary(locales.NameChangeCardUse(), iui.ButtonOptions{
					Size: iui.SizeSmall,
					OnClick: func() {
						cp := card
						ns.useCard.Set(&cp)
						ns.newName.Set("")
						ns.useErr.Set("")
						ns.useOpen.Set(true)
					},
				})
			})
		}
	})
}

func (a *App) orderNameChangeCard(ns *nameChangeState, c *ui.Context) {
	src, ok := a.session.source.(NameChangeCardSource)
	if !ok || ns.buying.Peek() {
		return
	}
	ns.buying.Set(true)
	ns.errMsg.Set("")
	go func() {
		created, err := src.OrderNameChangeCard(context.Background())
		if err != nil {
			c.Post(func() {
				ns.buying.Set(false)
				ns.errMsg.Set(err.Error())
			})
			return
		}
		order := network.WalletOrder{
			ID: created.OrderID, Amount: created.Amount, Currency: "points",
			Remarks: locales.NameChangeCardSheetTitle(),
		}
		if getter, ok := a.session.source.(interface {
			GetWalletOrder(ctx context.Context, id string) (network.WalletOrder, error)
		}); ok {
			if fetched, err := getter.GetWalletOrder(context.Background(), created.OrderID); err == nil {
				order = fetched
			}
		}
		c.Post(func() {
			ns.buying.Set(false)
			payer := ""
			if order.PayerWalletID != nil {
				payer = *order.PayerWalletID
			}
			ns.pay.successMsg = locales.NameChangeCardPurchaseSuccess()
			a.startPay(c, ns.pay, order, payer, func(network.WalletOrder) {
				a.loadNameChangeCards(ns, c)
			})
		})
	}()
}
