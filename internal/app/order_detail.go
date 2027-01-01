package app

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"sync/atomic"
	"time"

	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf/blueprints/iui"
	"src.solsynth.dev/islandui/iuf/icons"
	s "src.solsynth.dev/islandui/iuf/style"
	"src.solsynth.dev/islandui/iuf/ui"
)

// Wallet order detail route: /orders/{id}, shared by the wallet order list
// and any order row that opens one.
const pathOrderDetail = "/orders"

const orderDetailPollInterval = 5 * time.Second

func orderDetailPath(id string) string { return "/orders/" + pathSegment(id) }

// openOrderDetail pushes the wallet order detail route.
func (a *App) openOrderDetail(id string) {
	id = strings.TrimSpace(id)
	if id == "" {
		return
	}
	a.pushRoute(orderDetailPath(id))
}

// OrderDetailSource supplies one wallet order and the shared payment flow.
type OrderDetailSource interface {
	PaymentSource
	GetMyOrder(ctx context.Context, id string) (network.OrderDetail, error)
}

var (
	orderUUIDPattern        = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)
	orderHexPattern         = regexp.MustCompile(`^[0-9a-fA-F]{16,}$`)
	orderPrefixedIDPattern  = regexp.MustCompile(`^[a-zA-Z]{2,8}[_-][0-9a-fA-F]{12,}$`)
	orderOpaqueTokenPattern = regexp.MustCompile(`^[a-zA-Z0-9]{20,}$`)
	orderCamelPattern       = regexp.MustCompile(`([a-z0-9])([A-Z])`)
	orderSeparatorPattern   = regexp.MustCompile(`[_-]+`)
	orderSpacePattern       = regexp.MustCompile(`\s+`)
)

func orderHasDigit(s string) bool {
	for _, r := range s {
		if r >= '0' && r <= '9' {
			return true
		}
	}
	return false
}

func orderHasLetter(s string) bool {
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') {
			return true
		}
	}
	return false
}

// orderOpaqueIdentifier reports whether value looks like a machine ID rather
// than readable user-facing text, as Solian's isOpaqueWalletIdentifier does.
func orderOpaqueIdentifier(value string) bool {
	v := strings.TrimSpace(value)
	if v == "" {
		return true
	}
	if orderUUIDPattern.MatchString(v) || orderHexPattern.MatchString(v) || orderPrefixedIDPattern.MatchString(v) {
		return true
	}
	return orderOpaqueTokenPattern.MatchString(v) && orderHasDigit(v) && orderHasLetter(v)
}

// orderHumanizeIdentifier turns a technical app/product identifier into a
// readable label, matching Solian's humanizeWalletIdentifier.
func orderHumanizeIdentifier(raw string) string {
	value := strings.TrimSpace(raw)
	if value == "" {
		return ""
	}
	switch strings.ToLower(value) {
	case "internal", "system", "dev.solsynth.solian", "solian", "solar_network":
		return locales.WalletInternalService()
	}
	if idx := strings.LastIndex(value, ":"); idx >= 0 {
		tail := strings.TrimSpace(value[idx+1:])
		if tail == "" || orderOpaqueIdentifier(tail) {
			return ""
		}
		value = tail
	}
	if strings.Contains(value, ".") {
		last := ""
		parts := strings.Split(value, ".")
		for i := len(parts) - 1; i >= 0; i-- {
			if p := strings.TrimSpace(parts[i]); p != "" {
				last = p
				break
			}
		}
		if last == "" || orderOpaqueIdentifier(last) {
			return ""
		}
		value = last
	}
	if orderOpaqueIdentifier(value) {
		return ""
	}
	spaced := orderCamelPattern.ReplaceAllString(value, "$1 $2")
	spaced = orderSeparatorPattern.ReplaceAllString(spaced, " ")
	spaced = orderSpacePattern.ReplaceAllString(spaced, " ")
	spaced = strings.TrimSpace(spaced)
	if spaced == "" {
		return ""
	}
	words := strings.Fields(spaced)
	for i, word := range words {
		if word == "" {
			continue
		}
		if len(word) <= 3 && word == strings.ToUpper(word) {
			continue
		}
		runes := []rune(word)
		words[i] = strings.ToUpper(string(runes[0])) + string(runes[1:])
	}
	return strings.Join(words, " ")
}

// orderDetailInfo resolves the hero title, merchant, product, developer and
// remarks for an order, avoiding raw UUIDs and machine identifiers.
func orderDetailInfo(order network.OrderDetail) (title, merchant, product, developer, remarks string) {
	if order.App != nil {
		merchant = strings.TrimSpace(order.App.Name)
	}
	if merchant == "" {
		merchant = orderHumanizeIdentifier(order.AppIdentifier)
	}
	rawProduct := strings.TrimSpace(order.ProductIdentifier)
	if rawProduct == "" {
		if s, ok := order.Meta["product_identifier"].(string); ok {
			rawProduct = strings.TrimSpace(s)
		}
	}
	if rawProduct == "" {
		if s, ok := order.Meta["productIdentifier"].(string); ok {
			rawProduct = strings.TrimSpace(s)
		}
	}
	product = orderHumanizeIdentifier(rawProduct)
	if product == "" && rawProduct != "" && !orderOpaqueIdentifier(rawProduct) {
		product = rawProduct
	}
	if order.Developer != nil {
		developer = strings.TrimSpace(order.Developer.PublisherName)
	}
	remarks = strings.TrimSpace(order.Remarks)
	primary := product
	if primary == "" {
		primary = remarks
	}
	switch {
	case primary != "":
		title = primary
	case merchant != "":
		title = merchant
	default:
		title = locales.WalletOrder()
	}
	if merchant == title {
		merchant = ""
	}
	return title, merchant, product, developer, remarks
}

// orderStatusVisual picks the status label, ink, background and icon for an
// order. A cancelled order whose linked transaction was refunded reads as
// Refunded; an unpaid order past its expiry reads as Expired.
func orderStatusVisual(order network.OrderDetail, now time.Time) (label string, ink, bg s.Color, icon iui.Icon) {
	if order.Status == network.OrderStatusUnpaid && order.ExpiredAt != nil && !order.ExpiredAt.After(now) {
		return locales.OrderStatusExpired(), iui.Error, iui.Error.Alpha(0.14), iui.GlyphIcon(icons.MaterialTimerOff)
	}
	switch order.Status {
	case network.OrderStatusUnpaid:
		return locales.OrderStatusUnpaid(), iui.Warning, iui.Warning.Alpha(0.16), iui.GlyphIcon(icons.MaterialHourglassTop)
	case network.OrderStatusPaid:
		return locales.OrderStatusPaid(), iui.Success, iui.Success.Alpha(0.14), iui.FilledGlyphIcon(icons.MaterialCheckCircle)
	case network.OrderStatusCancelled:
		if order.Transaction != nil && order.Transaction.Status == 3 {
			return locales.TransactionStatusRefunded(), iui.Warning, iui.Warning.Alpha(0.16), iui.GlyphIcon(icons.MaterialRestore)
		}
		return locales.OrderStatusCancelled(), iui.Dim, iui.Base300, iui.GlyphIcon(icons.MaterialCancel)
	case network.OrderStatusFinished:
		return locales.OrderStatusFinished(), iui.Success, iui.Success.Alpha(0.14), iui.FilledGlyphIcon(icons.MaterialTaskAlt)
	case network.OrderStatusExpired:
		return locales.OrderStatusExpired(), iui.Error, iui.Error.Alpha(0.14), iui.GlyphIcon(icons.MaterialTimerOff)
	}
	return orderStatusLabel(order.Status), iui.Dim, iui.Base300, iui.GlyphIcon(icons.MaterialAccountBalanceWallet)
}

func orderDetailPayer(order network.OrderDetail) string {
	if order.PayerWalletID == nil {
		return ""
	}
	return strings.TrimSpace(*order.PayerWalletID)
}

// orderAmountText mirrors Solian's formatAmountWithSuffix.
func orderAmountText(amount float64) string {
	switch {
	case amount >= 1000000:
		return fmt.Sprintf("%.2fm", amount/1000000)
	case amount >= 1000:
		return fmt.Sprintf("%.2fk", amount/1000)
	default:
		return fmt.Sprintf("%.2f", amount)
	}
}

func orderPaymentMethodLabel(method string) string {
	switch strings.ToLower(strings.TrimSpace(method)) {
	case "solian.wallet", "wallet":
		return locales.WalletPaymentSource()
	case "gift":
		return locales.GiftSubscriptions()
	case "afdian":
		return locales.Afdian()
	case "apple_store":
		return locales.AppleIap()
	case "paddle":
		return "Paddle"
	}
	if label := orderHumanizeIdentifier(method); label != "" {
		return label
	}
	return strings.TrimSpace(method)
}

func orderPaymentMethodIcon(method string) iui.Icon {
	switch strings.ToLower(strings.TrimSpace(method)) {
	case "gift":
		return iui.GlyphIcon(icons.MaterialCardGiftcard)
	case "apple_store":
		return iui.GlyphIcon(icons.MaterialStorefront)
	default:
		return iui.GlyphIcon(icons.MaterialAccountBalanceWallet)
	}
}

func orderDetailSectionTitle(label string) {
	ui.Text(label).Style(s.Of(
		s.Font(iui.FontSans), s.FontSize(13), s.FontWeight(s.Bold),
		s.TextColor(iui.Dim), s.Padding(4, 0),
	))
}

func orderDetailStatusPill(label string, ink, bg s.Color) {
	ui.Text(label).Style(s.Of(
		s.Font(iui.FontSans), s.FontSize(10.5), s.FontWeight(s.Bold), s.TextColor(ink),
		s.Padding(2, 8), s.Radius(iui.RadiusCapsule), s.Background(bg), s.NoShrink(true),
	))
}

// orderDetailReferenceRow shows one copyable identifier (order ID, transaction
// ID). Clicking the row copies value and toasts copiedLabel.
func orderDetailReferenceRow(c *ui.Context, label, value, copiedLabel string) {
	row := ui.ButtonBase().Label(label).Style(s.Of(
		s.Direction(s.Horizontal), s.Width(s.Fill), s.Padding(12, 14), s.Gap(12),
		s.Align(s.Center), s.Background(s.Transparent),
		s.Hover(s.Background(iui.CardBgHover)), cardMotion,
	))
	row.OnClick(func() {
		value := strings.TrimSpace(value)
		if value == "" {
			return
		}
		c.WriteClipboard(value)
		showSnackbar(c, copiedLabel)
	})
	row.Children(func() {
		ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(3))).Children(func() {
			ui.Text(label).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(11.5), s.TextColor(iui.Dim),
			))
			ui.Text(strings.TrimSpace(value)).Style(s.Of(
				s.Font(iui.FontMono), s.FontSize(12.5), s.FontWeight(s.Bold),
				s.TextColor(iui.BaseContent), s.SingleLine(true),
			))
		})
		iui.GlyphIcon(icons.MaterialContentCopy).Element(18).Style(s.Of(
			s.Width(18), s.Height(18), s.TextColor(iui.Dim), s.NoShrink(true),
		))
	})
}

// orderDetailCode shows a gift or redeem code masked until revealed, with
// reveal/hide and copy actions.
func (a *App) orderDetailCode(c *ui.Context, label, value, copiedLabel string, revealed *ui.Signal[bool]) {
	value = strings.TrimSpace(value)
	if value == "" {
		return
	}
	orderDetailSectionTitle(label)
	card := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Gap(10), s.Padding(12, 14),
		s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
	))
	card.Children(func() {
		ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(8),
		)).Children(func() {
			shown := strings.Repeat("•", 8)
			if revealed.Get() {
				shown = value
			}
			ui.Text(shown).Style(s.Of(
				s.Font(iui.FontMono), s.FontSize(17), s.FontWeight(s.Bold),
				s.TextColor(iui.BaseContent), s.Grow(1), s.SingleLine(true),
			))
			iui.IconButton(locales.Copy(), iui.GlyphIcon(icons.MaterialContentCopy), iui.ButtonOptions{
				Size:    iui.SizeSmall,
				Tooltip: locales.Copy(),
				OnClick: func() {
					c.WriteClipboard(value)
					showSnackbar(c, copiedLabel)
				},
			})
		})
		toggleLabel := locales.RevealCode()
		if revealed.Get() {
			toggleLabel = locales.HideCode()
		}
		ui.Box().Style(s.Of(s.Width(s.Fill), s.Align(s.Start))).Children(func() {
			iui.Button(toggleLabel, iui.ButtonOptions{
				Size:    iui.SizeSmall,
				OnClick: func() { revealed.Set(!revealed.Peek()) },
			})
		})
	})
}

func orderDetailItemRow(order network.OrderDetail, item network.OrderItem) {
	currency := strings.TrimSpace(item.Currency)
	if currency == "" {
		currency = order.Currency
	}
	title := orderHumanizeIdentifier(item.ProductIdentifier)
	if title == "" {
		title = strings.TrimSpace(item.ProductIdentifier)
	}
	if title == "" {
		title = locales.WalletOrder()
	}
	short := accountQRCurrencyShort(currency)
	row := ui.Row().Style(s.Of(
		s.Direction(s.Horizontal), s.Width(s.Fill), s.Padding(12, 14),
		s.Gap(12), s.Align(s.Center),
	))
	row.Children(func() {
		ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
			ui.Text(title).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(13.5), s.FontWeight(s.Semibold),
				s.TextColor(iui.BaseContent), s.SingleLine(true),
			))
			ui.Text(fmt.Sprintf("%d × %.2f %s", item.Quantity, item.UnitPrice, short)).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(11.5), s.TextColor(iui.Dim),
			))
		})
		ui.Text(fmt.Sprintf("%.2f %s", float64(item.Quantity)*item.UnitPrice, short)).Style(s.Of(
			s.Font(iui.FontSans), s.FontSize(13.5), s.FontWeight(s.Bold), s.TextColor(iui.BaseContent),
		))
	})
}

// orderDetailPage renders Solian's WalletOrderDetailScreen: status hero with
// amount, line items, details, references, codes and the pay action.
func (a *App) orderDetailPage(id string, wide func() bool) {
	c := ui.Current()
	src, hasSource := a.session.source.(OrderDetailSource)
	authed := strings.TrimSpace(a.session.token) != "" || (hasSource && a.session.source != nil && isStubSource(a.session.source))
	canFetch := hasSource && authed && strings.TrimSpace(id) != ""

	order := ui.NewSignalFunc[*network.OrderDetail](nil, nil)
	loading := ui.NewSignal(canFetch)
	loadErr := ui.NewSignal("")
	revealed := ui.NewSignal(false)

	pay := newPayFlow()

	ctx, cancel := context.WithCancel(context.Background())
	ui.OnCleanup(cancel)

	var fetching atomic.Bool
	load := func() {
		if !canFetch {
			return
		}
		if !fetching.CompareAndSwap(false, true) {
			return
		}
		go func() {
			detail, err := src.GetMyOrder(ctx, id)
			fetching.Store(false)
			if ctx.Err() != nil {
				return
			}
			c.Post(func() {
				if ctx.Err() != nil {
					return
				}
				loading.Set(false)
				if err != nil {
					if order.Peek() == nil {
						loadErr.Set(err.Error())
					} else {
						showSnackbar(c, locales.RefreshFailed(err.Error()))
					}
					return
				}
				d := detail
				order.Set(&d)
				loadErr.Set("")
			})
		}()
	}
	reload := func() {
		if order.Peek() == nil {
			loading.Set(true)
			loadErr.Set("")
		}
		load()
	}
	onPay := func() {
		cur := order.Peek()
		if cur == nil {
			return
		}
		payer := ""
		if cur.PayerWalletID != nil {
			payer = strings.TrimSpace(*cur.PayerWalletID)
		}
		pay.successMsg = locales.PaymentSuccess()
		a.startPay(c, pay, cur.WalletOrder, payer, func(paid network.WalletOrder) {
			if current := order.Peek(); current != nil {
				next := *current
				next.WalletOrder = paid
				order.Set(&next)
			}
			revealed.Set(false)
			load()
		})
	}

	if canFetch {
		load()
		// Refresh an unpaid order periodically while the page is shown.
		go func() {
			ticker := time.NewTicker(orderDetailPollInterval)
			defer ticker.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-ticker.C:
					o := order.Peek()
					if o == nil || !o.IsPayable(time.Now()) {
						continue
					}
					load()
				}
			}
		}()
	}

	page := ui.Box().Style(s.Of(
		s.Width(s.Fill), s.Height(s.Fill), s.Background(iui.Base100),
	))
	page.Children(func() {
		a.subPageHeader(locales.WalletOrder(), iui.GlyphIcon(icons.MaterialAccountBalanceWallet), func() {
			if canFetch {
				headerIcon(locales.Refresh(), iui.GlyphIcon(icons.MaterialRefresh), reload)
			}
		})
		host := ui.Box().Style(s.Of(
			s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Align(s.Center),
		))
		host.Children(func() {
			feedColumn(func() {
				if !canFetch {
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
				sv := iui.ScrollView(iui.ScrollOptions{Extent: 28, Color: iui.Base100}, func() {
					ui.Column().Style(s.Of(
						s.Width(s.Fill), s.Padding(4, 0, 28, 28), s.Gap(16),
					)).Children(func() {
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
											OnClick: reload,
										})
									},
								})
							case order.Get() != nil:
								a.orderDetailBody(c, *order.Get(), revealed, onPay)
							}
						})
					})
				})
				sv.Style(s.Of(s.Grow(1), s.MinHeight(0)))
			})
		})
	})

	a.registerPayDialog(pay)
}

// orderDetailBody draws the loaded order's content under the current parent.
func (a *App) orderDetailBody(c *ui.Context, order network.OrderDetail, revealed *ui.Signal[bool], onPay func()) {
	now := c.Now()
	title, merchant, _, developer, remarks := orderDetailInfo(order)
	statusLabel, statusInk, statusBg, statusIcon := orderStatusVisual(order, now)

	hero := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Gap(12), s.Padding(18, 20),
		s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
	))
	hero.Children(func() {
		ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(12),
		)).Children(func() {
			box := ui.Box().Style(s.Of(
				s.Width(46), s.Height(46), s.NoShrink(true), s.Radius(iui.RadiusCard),
				s.Background(statusBg), s.Align(s.Center), s.Justify(s.Center),
			))
			box.Children(func() {
				statusIcon.Element(24).Style(s.Of(
					s.Width(24), s.Height(24), s.TextColor(statusInk),
				))
			})
			ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
				ui.Text(title).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(16), s.FontWeight(s.Bold),
					s.TextColor(iui.BaseContent), s.SingleLine(true),
				))
				if merchant != "" {
					ui.Text(merchant).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.Dim), s.SingleLine(true),
					))
				}
			})
			orderDetailStatusPill(statusLabel, statusInk, statusBg)
		})
		ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center),
			s.Justify(s.SpaceBetween), s.Gap(8),
		)).Children(func() {
			ui.Text(orderAmountText(order.Amount)).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(34), s.FontWeight(s.Bold),
				s.LetterSpacing(-0.6), s.TextColor(iui.BaseContent),
			))
			ui.Text(accountQRCurrencyShort(order.Currency)).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(15), s.FontWeight(s.Bold), s.TextColor(iui.Dim),
			))
		})
		if order.ExpiredAt != nil && order.Status == network.OrderStatusUnpaid {
			expired := !order.ExpiredAt.After(now)
			ink, bg := iui.BaseContent, iui.Base300
			if expired {
				ink, bg = iui.Error, iui.Error.Alpha(0.14)
			}
			pill := ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6),
				s.Padding(4, 10), s.Radius(iui.RadiusCapsule), s.Background(bg),
			))
			pill.Children(func() {
				iui.GlyphIcon(icons.MaterialSchedule).Element(14).Style(s.Of(
					s.Width(14), s.Height(14), s.TextColor(ink),
				))
				ui.Text(locales.ExpiresAt() + ": " + absoluteTime(c.Locale(), *order.ExpiredAt)).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(11.5), s.FontWeight(s.Bold), s.TextColor(ink),
				))
			})
		}
	})

	if len(order.Items) > 0 {
		orderDetailSectionTitle(locales.PaymentSummary())
		items := ui.Column().Style(s.Of(
			s.Width(s.Fill), s.Radius(iui.RadiusCard),
			s.Background(iui.CardBg), s.Overflow(s.Clip),
		))
		items.Children(func() {
			for i, item := range order.Items {
				if i > 0 {
					ui.Box().Style(s.Of(s.Width(s.Fill), s.Height(1), s.Background(iui.Base200)))
				}
				orderDetailItemRow(order, item)
			}
		})
	}

	orderDetailSectionTitle(locales.Details())
	rows := []iui.SegmentedListItem{
		{Icon: statusIcon, Title: locales.TransactionStatus(), Subtitle: statusLabel},
	}
	if merchant != "" {
		rows = append(rows, iui.SegmentedListItem{
			Icon: iui.GlyphIcon(icons.MaterialStorefront), Title: locales.WalletMerchant(), Subtitle: merchant,
		})
	}
	if developer != "" && developer != merchant {
		rows = append(rows, iui.SegmentedListItem{
			Icon: iui.GlyphIcon(icons.MaterialBadge), Title: locales.DeveloperBadgeName(), Subtitle: developer,
		})
	}
	if payer := orderDetailPayer(order); payer != "" {
		rows = append(rows, iui.SegmentedListItem{
			Icon: iui.GlyphIcon(icons.MaterialAccountBalanceWallet), Title: locales.WalletPaymentSource(), Subtitle: payer,
		})
	}
	rows = append(rows, iui.SegmentedListItem{
		Icon: iui.GlyphIcon(icons.MaterialSchedule), Title: locales.Date(), Subtitle: absoluteTime(c.Locale(), order.CreatedAt),
	})
	if order.ExpiredAt != nil {
		expired := order.Status == network.OrderStatusUnpaid && !order.ExpiredAt.After(now)
		rows = append(rows, iui.SegmentedListItem{
			Icon: iui.GlyphIcon(icons.MaterialTimerOff), Title: locales.ExpiresAt(),
			Subtitle: absoluteTime(c.Locale(), *order.ExpiredAt), Danger: expired,
		})
	}
	if paidAt := order.PaidAt(); paidAt != nil {
		rows = append(rows, iui.SegmentedListItem{
			Icon: iui.FilledGlyphIcon(icons.MaterialCheckCircle), Title: locales.PaidAt(), Subtitle: absoluteTime(c.Locale(), *paidAt),
		})
	}
	if remarks != "" && remarks != title {
		rows = append(rows, iui.SegmentedListItem{
			Icon: iui.GlyphIcon(icons.MaterialDescription), Title: locales.Remarks(), Subtitle: remarks,
		})
	}
	iui.SegmentedList(rows)

	if methods := order.PaymentMethods(); len(methods) > 0 {
		orderDetailSectionTitle(locales.PaymentMethods())
		methodRows := make([]iui.SegmentedListItem, 0, len(methods))
		for _, method := range methods {
			methodRows = append(methodRows, iui.SegmentedListItem{
				Icon: orderPaymentMethodIcon(method), Title: orderPaymentMethodLabel(method),
			})
		}
		iui.SegmentedList(methodRows)
	}

	refs := make([][2]string, 0, 2)
	if id := strings.TrimSpace(order.ID); id != "" {
		refs = append(refs, [2]string{locales.OrderId(), id})
	}
	if order.TransactionID != nil && strings.TrimSpace(*order.TransactionID) != "" {
		refs = append(refs, [2]string{locales.TransactionId(), strings.TrimSpace(*order.TransactionID)})
	}
	if len(refs) > 0 {
		refCard := ui.Column().Style(s.Of(
			s.Width(s.Fill), s.Radius(iui.RadiusCard),
			s.Background(iui.CardBg), s.Overflow(s.Clip),
		))
		refCard.Children(func() {
			for i, ref := range refs {
				if i > 0 {
					ui.Box().Style(s.Of(s.Width(s.Fill), s.Height(1), s.Background(iui.Base200)))
				}
				orderDetailReferenceRow(c, ref[0], ref[1], locales.CopiedToClipboard())
			}
		})
	}

	a.orderDetailCode(c, locales.StoreGiftCode(), order.GiftCodeValue(), locales.StoreGiftCodeCopied(), revealed)
	a.orderDetailCode(c, locales.RedeemCode(), order.RedeemCodeValue(), locales.RedeemCodeCopied(), revealed)

	if order.IsPayable(now) {
		payBtn := iui.ButtonPrimary(locales.WalletOrderPayNow(), iui.ButtonOptions{
			Size:    iui.SizeMedium,
			OnClick: onPay,
		})
		payBtn.Style(s.Of(s.Width(s.Fill)))
	}
}
