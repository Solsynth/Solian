package app

import (
	"context"
	"errors"
	"strconv"
	"strings"

	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf/blueprints/iui"
	s "src.solsynth.dev/islandui/iuf/style"
	"src.solsynth.dev/islandui/iuf/ui"
)

// PaymentSource pays wallet orders with the account's payment PIN.
type PaymentSource interface {
	GetWalletPinStatus(ctx context.Context) (network.WalletPinStatus, error)
	PayOrder(ctx context.Context, orderID, pin, payerWalletID string) (network.WalletOrder, error)
}

// payFlow is the shared wallet order payment dialog state.
type payFlow struct {
	open       *ui.Signal[bool]
	order      *ui.Signal[*network.WalletOrder]
	ctx        context.Context
	payer      *ui.Signal[string]
	needsPin   *ui.Signal[bool]
	loading    *ui.Signal[bool]
	paying     *ui.Signal[bool]
	pin        *ui.Signal[string]
	errMsg     *ui.Signal[string]
	onSuccess  func(network.WalletOrder)
	successMsg string
}

func newPayFlow() *payFlow {
	return &payFlow{
		open:     ui.NewSignal(false),
		order:    ui.NewSignal[*network.WalletOrder](nil),
		payer:    ui.NewSignal(""),
		needsPin: ui.NewSignal(false),
		loading:  ui.NewSignal(false),
		paying:   ui.NewSignal(false),
		pin:      ui.NewSignal(""),
		errMsg:   ui.NewSignal(""),
	}
}

// startPay opens the payment dialog for an order and resolves its PIN
// requirement before enabling the pay button.
func (a *App) startPay(c *ui.Context, p *payFlow, order network.WalletOrder, payerWalletID string, onPaid func(network.WalletOrder)) {
	src, ok := a.session.source.(PaymentSource)
	if !ok || (strings.TrimSpace(a.session.token) == "" && !isStubSource(a.session.source)) {
		showSnackbar(c, locales.PaymentFailed())
		return
	}
	p.order.Set(&order)
	p.payer.Set(payerWalletID)
	p.pin.Set("")
	p.errMsg.Set("")
	p.paying.Set(false)
	p.loading.Set(true)
	p.needsPin.Set(false)
	p.onSuccess = onPaid
	p.open.Set(true)
	go func() {
		ctx := p.ctx
		if ctx == nil {
			ctx = context.Background()
		}
		st, err := src.GetWalletPinStatus(ctx)
		c.Post(func() {
			p.loading.Set(false)
			if err != nil {
				// Fall back to asking for the PIN: the pay endpoint still
				// decides whether one is needed.
				p.needsPin.Set(true)
				return
			}
			p.needsPin.Set(st.ValidationRequired)
		})
	}()
}

// registerPayDialog renders the payment dialog once per page view.
func (a *App) registerPayDialog(p *payFlow) {
	c := ui.Current()
	ctx, cancel := context.WithCancel(context.Background())
	p.ctx = ctx
	ui.OnCleanup(cancel)
	iui.Dialog(p.open, iui.DialogOptions{
		Title:      locales.PaymentTitle(),
		CloseLabel: locales.Close(),
		MaxWidth:   420,
	}, func() {
		ui.Column().Style(s.Of(
			s.Width(s.Fill), s.Padding(14, 16, 16, 16), s.Gap(12),
		)).Children(func() {
			ui.Dynamic(func() {
				if p.loading.Get() {
					iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonFeed, Rows: 2})
					return
				}
				oPtr := p.order.Get()
				if oPtr == nil {
					return
				}
				o := *oPtr
				card := ui.Column().Style(s.Of(
					s.Width(s.Fill), s.Gap(6), s.Padding(12, 14), s.Radius(iui.RadiusCard),
					s.Background(iui.CardBg),
				))
				card.Children(func() {
					ui.Text(strconv.FormatFloat(o.Amount, 'f', 2, 64) + " " + strings.ToUpper(o.Currency)).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(20), s.FontWeight(s.Bold), s.TextColor(iui.BaseContent),
					))
					if remarks := strings.TrimSpace(o.Remarks); remarks != "" {
						ui.Text(remarks).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(13), s.TextColor(iui.Dim),
						))
					}
				})
				if msg := p.errMsg.Get(); msg != "" {
					ui.Text(msg).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(13), s.TextColor(iui.Error),
					))
				}
				if p.needsPin.Get() {
					ui.Text(locales.PaymentPinRequired()).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(13), s.TextColor(iui.Dim),
					))
					fe := iui.TextField(p.pin, iui.FieldOptions{
						Label:    locales.PaymentPin(),
						Password: true,
						Size:     iui.FieldMedium,
					})
					fe.Style(s.Of(s.Width(s.Fill)))
				} else {
					ui.Text(locales.PaymentNoPinHint()).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(13), s.TextColor(iui.Dim),
					))
				}
				label := locales.PaymentPayNow()
				if p.paying.Get() {
					label = locales.PaymentProcessing()
				}
				ui.Box().Style(s.Of(s.Width(s.Fill), s.Align(s.End))).Children(func() {
					iui.ButtonPrimary(label, iui.ButtonOptions{
						Size:     iui.SizeMedium,
						Disabled: p.paying.Get(),
						OnClick: func() {
							order := p.order.Peek()
							pin := strings.TrimSpace(p.pin.Peek())
							if p.needsPin.Peek() {
								if len(pin) != 6 || !isDigits(pin) {
									p.errMsg.Set(locales.EnterPinToConfirm())
									return
								}
							}
							p.paying.Set(true)
							p.errMsg.Set("")
							payer := p.payer.Peek()
							go func() {
								paid, err := a.payOrderWith(p.ctx, order.ID, pin, payer)
								c.Post(func() {
									p.paying.Set(false)
									if err != nil {
										var apiErr *network.APIError
										switch {
										case errors.As(err, &apiErr) && (apiErr.Status == 401 || apiErr.Status == 403):
											p.errMsg.Set(locales.InvalidPin())
										case errors.As(err, &apiErr) && apiErr.Message != "":
											p.errMsg.Set(apiErr.Message)
										default:
											p.errMsg.Set(locales.PaymentFailed())
										}
										return
									}
									p.open.Set(false)
									msg := p.successMsg
									if msg == "" {
										msg = locales.PaymentSuccess()
									}
									showSnackbar(c, msg)
									if p.onSuccess != nil {
										p.onSuccess(paid)
									}
								})
							}()
						},
					})
				})
			})
		})
	})
}

func (a *App) payOrderWith(ctx context.Context, orderID, pin, payerWalletID string) (network.WalletOrder, error) {
	src, ok := a.session.source.(PaymentSource)
	if !ok {
		return network.WalletOrder{}, errors.New("no payment source")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	return src.PayOrder(ctx, orderID, pin, payerWalletID)
}

func isDigits(s string) bool {
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return len(s) > 0
}
