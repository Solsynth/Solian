package ui

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf/blueprints/iui"
	"src.solsynth.dev/islandui/iuf/icons"
	s "src.solsynth.dev/islandui/iuf/style"
	"src.solsynth.dev/islandui/iuf/ui"
)

// realmBoostOrderSource optionally fetches the wallet order a boost created so
// the shared payment dialog can show its server-side amount, remarks and payer
// wallet. *network.Client implements it.
type realmBoostOrderSource interface {
	GetWalletOrder(ctx context.Context, id string) (network.WalletOrder, error)
}

var _ realmBoostOrderSource = (*network.Client)(nil)

// realmBoostStatusSource is the boost status call shared by RealmDetailSource
// and RealmManageSource; either capability is enough to fill the boost card.
type realmBoostStatusSource interface {
	GetRealmBoostStatus(ctx context.Context, slug string) (network.RealmBoostStatus, error)
}

var _ realmBoostStatusSource = (*network.Client)(nil)

// realmBoostThresholds mirrors Solian's kRealmBoostThresholds: the boost point
// thresholds that open levels 0 through 3.
var realmBoostThresholds = []float64{0, 10, 25, 50}

const (
	// realmBoostPointsPerShare is Solian's points cost of one boost share:
	// points cost 1000 per share, golds cost 1 per share.
	realmBoostPointsPerShare = 1000
	// realmBoostDefaultExpiryDays is Solian's fallback boost window.
	realmBoostDefaultExpiryDays = 30
)

// realmDetailText looks a realm extras label up in the shared catalog. The
// keys live in locales/en.json and locales/zh-Hans.json; resolving them
// through the catalog keeps the page working whether or not a generated
// accessor has landed yet.
func realmDetailText(key string) string {
	return locales.Catalog.Say(key, nil)
}

// realmDetailFormat formats a realm extras message with its named arguments.
func realmDetailFormat(key string, args map[string]any) string {
	return locales.Catalog.Say(key, args)
}

// realmBoostDefaultStatus is Solian's RealmBoostStatus fallback built from the
// realm overview when the boost status request has not landed or failed.
func realmBoostDefaultStatus(r network.Realm) network.RealmBoostStatus {
	return network.RealmBoostStatus{
		BoostPoints:      r.BoostPoints,
		BoostLevel:       r.BoostLevel,
		ExpiresAfterDays: realmBoostDefaultExpiryDays,
		Currencies:       []string{"golds", "points"},
		DefaultCurrency:  "golds",
	}
}

// realmBoostEffectiveStatus merges the loaded boost status over the overview
// fallback, keeping Solian's defaults for omitted fields.
func realmBoostEffectiveStatus(st *network.RealmBoostStatus, r network.Realm) network.RealmBoostStatus {
	out := realmBoostDefaultStatus(r)
	if st == nil {
		return out
	}
	if st.BoostPoints != nil {
		out.BoostPoints = st.BoostPoints
	}
	out.BoostLevel = st.BoostLevel
	out.LabelCap = st.LabelCap
	if st.ExpiresAfterDays > 0 {
		out.ExpiresAfterDays = st.ExpiresAfterDays
	}
	if len(st.Currencies) > 0 {
		out.Currencies = st.Currencies
	}
	if cur := strings.TrimSpace(st.DefaultCurrency); cur != "" {
		out.DefaultCurrency = cur
	}
	return out
}

// realmBoostPointsValue reads the decimal boost_points field, which the
// server sends as a JSON number and the client keeps as any.
func realmBoostPointsValue(v any) float64 {
	switch n := v.(type) {
	case float64:
		return n
	case float32:
		return float64(n)
	case int:
		return float64(n)
	case int32:
		return float64(n)
	case int64:
		return float64(n)
	case uint:
		return float64(n)
	case uint32:
		return float64(n)
	case uint64:
		return float64(n)
	case json.Number:
		if f, err := n.Float64(); err == nil {
			return f
		}
	case string:
		if f, err := strconv.ParseFloat(strings.TrimSpace(n), 64); err == nil {
			return f
		}
	}
	return 0
}

// realmBoostFormatPoints prints boost points the way Solian's decimal JSON
// prints them: whole numbers without a fractional part.
func realmBoostFormatPoints(v float64) string {
	return strconv.FormatFloat(v, 'f', -1, 64)
}

// realmBoostNextThreshold returns the boost point threshold of the level after
// level, or false when the realm is already at the highest tier.
func realmBoostNextThreshold(level int) (float64, bool) {
	if level < 0 {
		level = 0
	}
	if level >= len(realmBoostThresholds)-1 {
		return 0, false
	}
	return realmBoostThresholds[level+1], true
}

// realmBoostProgress is Solian's boost progress bar value.
func realmBoostProgress(level int, points float64) float64 {
	next, ok := realmBoostNextThreshold(level)
	if !ok || next <= 0 {
		return 1
	}
	p := points / next
	if p < 0 {
		p = 0
	}
	if p > 1 {
		p = 1
	}
	return p
}

// realmBoostCurrencies lists the selectable boost currencies: the server's
// supported list (golds and points when empty), deduplicated, with the
// default currency always present first.
func realmBoostCurrencies(st network.RealmBoostStatus) []string {
	raw := st.Currencies
	if len(raw) == 0 {
		raw = []string{"golds", "points"}
	}
	out := make([]string, 0, len(raw)+1)
	seen := make(map[string]bool, len(raw)+1)
	for _, item := range raw {
		code := strings.ToLower(strings.TrimSpace(item))
		if code == "" || seen[code] {
			continue
		}
		seen[code] = true
		out = append(out, code)
	}
	if def := strings.ToLower(strings.TrimSpace(st.DefaultCurrency)); def != "" && !seen[def] {
		out = append([]string{def}, out...)
	}
	if len(out) == 0 {
		return []string{"golds", "points"}
	}
	return out
}

// realmBoostDefaultCurrency picks the currency the boost sheet starts on.
func realmBoostDefaultCurrency(st network.RealmBoostStatus) string {
	if cur := strings.ToLower(strings.TrimSpace(st.DefaultCurrency)); cur != "" {
		return cur
	}
	return "golds"
}

// realmBoostShareCost is Solian's boost cost calculation: points cost 1000
// per share, golds cost 1 per share.
func realmBoostShareCost(shares int, currency string) float64 {
	if strings.EqualFold(strings.TrimSpace(currency), "points") {
		return float64(shares) * realmBoostPointsPerShare
	}
	return float64(shares)
}

// parseRealmBoostShares validates the share count field: a positive integer,
// matching Solian's int.tryParse check.
func parseRealmBoostShares(raw string) (int, bool) {
	n, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || n <= 0 {
		return 0, false
	}
	return n, true
}

// realmBoostAmountText prints a boost cost as Solian's raw amount does.
func realmBoostAmountText(v float64) string {
	return strconv.FormatFloat(v, 'f', -1, 64)
}

// realmBoostPrimaryWallet picks the wallet the boost sheet reads balances
// from, matching the wallet page's primary-or-first rule.
func realmBoostPrimaryWallet(wallets []network.Wallet) (network.Wallet, bool) {
	for _, w := range wallets {
		if w.IsPrimary {
			return w, true
		}
	}
	if len(wallets) > 0 {
		return wallets[0], true
	}
	return network.Wallet{}, false
}

// realmDetailExtras carries the realm detail page's boost purchase, boost
// leaderboard, and realm chat room state and dialogs.
type realmDetailExtras struct {
	a     *App
	c     *ui.Context
	ctx   context.Context
	slug  string
	realm *ui.Signal[network.Realm]
	boost *ui.Signal[*network.RealmBoostStatus]

	// Boost purchase sheet.
	boostOpen      *ui.Signal[bool]
	shares         *ui.Signal[string]
	currency       *ui.Signal[string]
	formErr        *ui.Signal[string]
	busy           *ui.Signal[bool]
	wallets        *ui.Signal[[]network.Wallet]
	walletsLoading *ui.Signal[bool]
	walletErr      *ui.Signal[string]

	// Boost leaderboard dialog.
	leaderOpen    *ui.Signal[bool]
	leaders       *ui.Signal[[]network.RealmBoostLeader]
	leaderLoading *ui.Signal[bool]
	leaderErr     *ui.Signal[string]

	// Realm chat room list.
	rooms        *ui.Signal[[]network.ChatRoom]
	roomsLoading *ui.Signal[bool]
	roomsErr     *ui.Signal[string]

	pay *payFlow
}

// newRealmDetailExtras builds the realm extras state for one realm detail
// page view. The page registers its cleanup and dialogs.
func newRealmDetailExtras(
	a *App,
	c *ui.Context,
	slug string,
	realm *ui.Signal[network.Realm],
	boost *ui.Signal[*network.RealmBoostStatus],
) *realmDetailExtras {
	ctx, cancel := context.WithCancel(context.Background())
	ui.OnCleanup(cancel)
	slug = strings.TrimSpace(slug)
	_, hasManage := a.session.Source.(RealmManageSource)
	roomsLoading := hasManage && slug != ""
	return &realmDetailExtras{
		a:              a,
		c:              c,
		ctx:            ctx,
		slug:           slug,
		realm:          realm,
		boost:          boost,
		boostOpen:      ui.NewSignal(false),
		shares:         ui.NewSignal("1"),
		currency:       ui.NewSignal("golds"),
		formErr:        ui.NewSignal(""),
		busy:           ui.NewSignal(false),
		wallets:        ui.NewSignalFunc[[]network.Wallet](nil, nil),
		walletsLoading: ui.NewSignal(false),
		walletErr:      ui.NewSignal(""),
		leaderOpen:     ui.NewSignal(false),
		leaders:        ui.NewSignalFunc[[]network.RealmBoostLeader](nil, nil),
		leaderLoading:  ui.NewSignal(false),
		leaderErr:      ui.NewSignal(""),
		rooms:          ui.NewSignalFunc[[]network.ChatRoom](nil, nil),
		roomsLoading:   ui.NewSignal(roomsLoading),
		roomsErr:       ui.NewSignal(""),
		pay:            newPayFlow(),
	}
}

// manageable reports whether the source can serve realm boosts, realm chat
// rooms and the boost leaderboard.
func (e *realmDetailExtras) manageable() bool {
	if e.slug == "" {
		return false
	}
	_, ok := e.a.session.Source.(RealmManageSource)
	return ok
}

// authed reports whether the page may call signed-in endpoints, using the same
// rule as the other account pages (a configured token, or a test stub source).
func (e *realmDetailExtras) authed() bool {
	return strings.TrimSpace(e.a.session.Token) != "" || (e.a.session.Source != nil && isStubSource(e.a.session.Source))
}

// canPurchase reports whether the boost sheet can open an order and pay it.
func (e *realmDetailExtras) canPurchase() bool {
	if !e.manageable() || !e.authed() {
		return false
	}
	_, ok := e.a.session.Source.(PaymentSource)
	return ok
}

// status returns the effective boost status for the card and sheet.
func (e *realmDetailExtras) status() network.RealmBoostStatus {
	return realmBoostEffectiveStatus(e.boost.Get(), e.realm.Get())
}

// startBoostStatus fetches the realm's boost status if the source supports it.
// It launches a request without writing signals in the view.
func (e *realmDetailExtras) startBoostStatus() {
	if e.slug == "" {
		return
	}
	var src realmBoostStatusSource
	if ds, ok := e.a.session.Source.(RealmDetailSource); ok {
		src = ds
	} else if ms, ok := e.a.session.Source.(RealmManageSource); ok {
		src = ms
	} else {
		return
	}
	slug := e.slug
	go func() {
		st, err := src.GetRealmBoostStatus(e.ctx, slug)
		if err != nil {
			return
		}
		e.c.Post(func() { e.boost.Set(&st) })
	}()
}

// startChatRooms fetches the realm's chat rooms without writing signals in the
// view; retryChatRooms shows the loading state from a click handler first.
func (e *realmDetailExtras) startChatRooms() {
	src, ok := e.a.session.Source.(RealmManageSource)
	if !ok || e.slug == "" {
		return
	}
	slug := e.slug
	go func() {
		rooms, err := src.ListRealmChatRooms(e.ctx, slug)
		e.c.Post(func() {
			e.roomsLoading.Set(false)
			if err != nil {
				e.roomsErr.Set(err.Error())
				return
			}
			e.roomsErr.Set("")
			e.rooms.Set(rooms)
		})
	}()
}

// retryChatRooms reloads the realm chat rooms after a failure.
func (e *realmDetailExtras) retryChatRooms() {
	if e.roomsLoading.Peek() {
		return
	}
	e.roomsLoading.Set(true)
	e.roomsErr.Set("")
	e.startChatRooms()
}

// openRealmChatRoom opens the chat tab with the room id as the route value.
// The shared chat route reads the id to select the room (see hand-off notes).
func (a *App) openRealmChatRoom(room network.ChatRoom) {
	id := strings.TrimSpace(room.ID)
	if id == "" {
		a.openChat()
		return
	}
	a.pushRoute(pathChat + "?room=" + url.QueryEscape(id))
}

// openBoostSheet resets the boost form and opens Solian's RealmBoostSheet.
func (e *realmDetailExtras) openBoostSheet() {
	if !e.manageable() {
		return
	}
	e.shares.Set("1")
	e.formErr.Set("")
	e.busy.Set(false)
	e.currency.Set(realmBoostDefaultCurrency(e.status()))
	e.boostOpen.Set(true)
	if e.canPurchase() {
		e.loadWallets()
	}
}

// loadWallets refreshes the signed-in account's wallet balances for the boost
// sheet's availability hint. A source without WalletSource leaves the balance
// unavailable rather than blocking the purchase.
func (e *realmDetailExtras) loadWallets() {
	ws, ok := e.a.session.Source.(WalletSource)
	if !ok {
		e.walletsLoading.Set(false)
		e.walletErr.Set("")
		e.wallets.Set(nil)
		return
	}
	e.walletsLoading.Set(true)
	e.walletErr.Set("")
	go func() {
		wallets, err := ws.ListWallets(e.ctx)
		e.c.Post(func() {
			e.walletsLoading.Set(false)
			if err != nil {
				e.walletErr.Set(err.Error())
				e.wallets.Set(nil)
				return
			}
			e.walletErr.Set("")
			e.wallets.Set(wallets)
		})
	}()
}

// submitBoost validates the boost form, opens the boost order, fetches its
// wallet order, and hands it to the shared payment dialog.
func (e *realmDetailExtras) submitBoost() {
	if e.busy.Peek() {
		return
	}
	src, ok := e.a.session.Source.(RealmManageSource)
	if !ok || e.slug == "" {
		return
	}
	shares, valid := parseRealmBoostShares(e.shares.Peek())
	if !valid {
		e.formErr.Set(realmDetailText("realmBoostSharesInvalid"))
		return
	}
	cur := strings.ToLower(strings.TrimSpace(e.currency.Peek()))
	if cur == "" {
		cur = "golds"
	}
	cost := realmBoostShareCost(shares, cur)
	if e.walletErr.Peek() == "" && !e.walletsLoading.Peek() {
		if w, found := realmBoostPrimaryWallet(e.wallets.Peek()); found && w.PocketAmount(cur) < cost {
			e.formErr.Set(realmDetailText("realmBoostInsufficientBalance"))
			return
		}
	}

	e.formErr.Set("")
	e.busy.Set(true)
	slug := e.slug
	realmName := e.realm.Peek().DisplayName()
	go func() {
		order, err := src.BoostRealm(e.ctx, slug, shares, cur)
		if err != nil {
			e.c.Post(func() {
				e.busy.Set(false)
				e.formErr.Set(err.Error())
			})
			return
		}
		if strings.TrimSpace(order.OrderID) == "" {
			e.c.Post(func() {
				e.busy.Set(false)
				e.formErr.Set(locales.PaymentFailed())
			})
			return
		}
		amount := order.Amount
		if amount <= 0 {
			amount = cost
		}
		orderCurrency := strings.TrimSpace(order.Currency)
		if orderCurrency == "" {
			orderCurrency = cur
		}
		walletOrder := network.WalletOrder{
			ID:       order.OrderID,
			Amount:   amount,
			Currency: orderCurrency,
			Remarks:  realmDetailFormat("realmBoostOrderRemarks", map[string]any{"name": realmName}),
		}
		if getter, ok := e.a.session.Source.(realmBoostOrderSource); ok {
			if fetched, ferr := getter.GetWalletOrder(e.ctx, order.OrderID); ferr == nil {
				walletOrder = fetched
			}
		}
		e.c.Post(func() {
			e.busy.Set(false)
			payer := ""
			if walletOrder.PayerWalletID != nil {
				payer = *walletOrder.PayerWalletID
			}
			e.pay.successMsg = realmDetailText("realmBoostPaymentSuccess")
			e.a.startPay(e.c, e.pay, walletOrder, payer, func(network.WalletOrder) {
				e.boostOpen.Set(false)
				e.startBoostStatus()
				if e.leaderOpen.Peek() {
					e.loadLeaderboard()
				}
			})
		})
	}()
}

// openLeaderboard opens the boost leaderboard dialog and starts loading it.
func (e *realmDetailExtras) openLeaderboard() {
	if !e.manageable() {
		return
	}
	e.leaderOpen.Set(true)
	e.loadLeaderboard()
}

// loadLeaderboard fetches the top boosters of the realm for the dialog.
func (e *realmDetailExtras) loadLeaderboard() {
	src, ok := e.a.session.Source.(RealmManageSource)
	if !ok || e.slug == "" {
		return
	}
	e.leaderLoading.Set(true)
	e.leaderErr.Set("")
	slug := e.slug
	go func() {
		leaders, err := src.ListRealmBoostLeaderboard(e.ctx, slug, 20)
		e.c.Post(func() {
			e.leaderLoading.Set(false)
			if err != nil {
				e.leaderErr.Set(err.Error())
				return
			}
			e.leaderErr.Set("")
			e.leaders.Set(leaders)
		})
	}()
}

// boostCard renders Solian's RealmBoostCard: level, label cap, progress toward
// the next tier, the tier hint and the boost window. Tapping the card opens
// the boost sheet when the source supports boosting.
func (e *realmDetailExtras) boostCard() {
	ui.Dynamic(func() {
		r := e.realm.Get()
		st := realmBoostEffectiveStatus(e.boost.Get(), r)
		level := st.BoostLevel
		points := realmBoostPointsValue(st.BoostPoints)
		next, hasNext := realmBoostNextThreshold(level)
		progress := realmBoostProgress(level, points)

		style := s.Of(
			s.Direction(s.Vertical), s.Align(s.Stretch), s.Width(s.Fill),
			s.Radius(iui.RadiusCard), s.Background(iui.CardBg), s.Padding(14, 16), s.Gap(8),
		)
		interactive := e.manageable()
		var card ui.Element
		if interactive {
			btn := ui.ButtonBase().Label(locales.RealmBoostTitle()).Style(s.Of(style,
				s.Hover(s.Background(iui.CardBgHover)),
				s.Pressed(s.Background(iui.PillBg)),
				cardMotion,
			))
			btn.OnClick(e.openBoostSheet)
			card = btn
		} else {
			card = ui.Column().Style(style)
		}

		card.Children(func() {
			ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(8),
			)).Children(func() {
				ui.Text(locales.RealmBoostTitle()).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(14), s.FontWeight(s.Bold), s.TextColor(iui.BaseContent),
				))
				ui.Box().Style(s.Of(s.Grow(1)))
				if interactive {
					ui.Row().Style(s.Of(
						s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4),
						s.Padding(3, 9), s.Radius(iui.RadiusCapsule), s.Background(iui.Primary.Alpha(0.14)),
						s.NoShrink(true),
					)).Children(func() {
						iui.GlyphIcon(icons.MaterialRepeat).Element(15).Style(s.Of(s.Width(15), s.Height(15), s.TextColor(iui.Primary)))
						ui.Text(realmDetailText("boost")).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(iui.Primary),
						))
					})
				}
			})

			boostLine := func(icon iui.Icon, text string, ink s.Color) {
				ui.Row().Style(s.Of(
					s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(6),
				)).Children(func() {
					icon.Element(16).Style(s.Of(s.Width(16), s.Height(16), s.TextColor(ink), s.NoShrink(true)))
					ui.Text(text).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(ink), s.SingleLine(true),
					))
				})
			}
			boostLine(iui.GlyphIcon(icons.MaterialRocketLaunch), locales.RealmBoostLevel(level), iui.Primary)
			boostLine(iui.GlyphIcon(icons.MaterialSell),
				realmDetailFormat("realmBoostLabelCap", map[string]any{"cap": strconv.Itoa(st.LabelCap)}),
				iui.Dim)
			if hasNext {
				boostLine(iui.GlyphIcon(icons.MaterialLocalFireDepartment), realmDetailFormat("realmBoostProgress", map[string]any{
					"points": realmBoostFormatPoints(points),
					"next":   realmBoostFormatPoints(next),
				}), iui.Dim)
			} else {
				boostLine(iui.GlyphIcon(icons.MaterialLocalFireDepartment), realmDetailText("boostMax"), iui.Dim)
			}

			ui.ProgressBar(func() float64 { return progress }).Style(s.Of(
				s.Width(s.Fill), s.Height(6), s.TextColor(iui.Primary),
			))

			hint := realmDetailText("boostProgressAvailable")
			switch {
			case level >= 3:
				hint = realmDetailText("boostAllUnlocked")
			case level <= 0:
				hint = realmDetailText("boostLevel1Hint")
			case level == 1:
				hint = realmDetailText("boostLevel2Hint")
			case level == 2:
				hint = realmDetailText("boostLevel3Hint")
			}
			ui.Text(hint).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim), s.LineHeight(1.4),
			))
			ui.Text(realmDetailFormat("boostInfo", map[string]any{
				"days":       strconv.Itoa(st.ExpiresAfterDays),
				"currencies": strings.Join(realmBoostCurrencies(st), ", "),
			})).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Faint), s.LineHeight(1.4),
			))
		})
	})
}

// registerDialogs renders the boost purchase and boost leaderboard dialogs
// (and the shared payment dialog) once per realm detail page view.
func (e *realmDetailExtras) registerDialogs() {
	e.boostDialog()
	e.leaderboardDialog()
}

// boostDialog renders Solian's RealmBoostSheet.
func (e *realmDetailExtras) boostDialog() {
	iui.Dialog(e.boostOpen, iui.DialogOptions{
		Title:      realmDetailText("realmBoostSheetTitle"),
		CloseLabel: locales.Close(),
		MaxWidth:   460,
		MaxHeight:  640,
	}, func() {
		if !e.canPurchase() {
			e.boostSignInBody()
			return
		}
		e.boostFormBody()
	})
}

// boostSignInBody is the sheet state when the visitor is signed out or the
// source cannot pay orders.
func (e *realmDetailExtras) boostSignInBody() {
	ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Padding(18, 20, 20, 20), s.Gap(10), s.Align(s.Center),
	)).Children(func() {
		iui.GlyphIcon(icons.MaterialAccountBalanceWallet).Element(34).Style(s.Of(s.Width(34), s.Height(34), s.TextColor(iui.Primary)))
		ui.Text(realmDetailText("realmBoostSignInTitle")).Style(s.Of(
			s.Font(iui.FontSans), s.FontSize(16), s.FontWeight(s.Bold),
			s.TextColor(iui.BaseContent), s.TextAlign(s.Center), s.Width(s.Fill),
		))
		ui.Text(realmDetailText("realmBoostSignInBody")).Style(s.Of(
			s.Font(iui.FontSans), s.FontSize(13), s.TextColor(iui.Dim),
			s.LineHeight(1.45), s.TextAlign(s.Center), s.Width(s.Fill),
		))
		iui.ButtonPrimary(locales.SettingsTitle(), iui.ButtonOptions{
			Size:    iui.SizeSmall,
			OnClick: e.a.openSettings,
		})
	})
}

// boostFormBody is Solian's RealmBoostSheet form: realm summary, share count,
// currency chooser, calculated cost with wallet availability, and the donate
// action.
func (e *realmDetailExtras) boostFormBody() {
	ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Padding(14, 16, 16, 16), s.Gap(12),
	)).Children(func() {
		ui.Dynamic(func() {
			r := e.realm.Get()
			st := e.status()
			ui.Column().Style(s.Of(
				s.Width(s.Fill), s.Padding(14), s.Gap(6),
				s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
			)).Children(func() {
				ui.Text(r.DisplayName()).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(15), s.FontWeight(s.Bold), s.TextColor(iui.BaseContent),
				))
				ui.Text(realmDetailFormat("realmBoostSheetHint", map[string]any{
					"days": strconv.Itoa(st.ExpiresAfterDays),
				})).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.Dim), s.LineHeight(1.45),
				))
			})
		})

		fe := iui.TextField(e.shares, iui.FieldOptions{
			Label:       realmDetailText("realmBoostSharesLabel"),
			Placeholder: realmDetailText("realmBoostSharesPlaceholder"),
			Size:        iui.FieldMedium,
		})
		fe.Style(s.Of(s.Width(s.Fill)))

		ui.Dynamic(func() {
			st := e.status()
			cur := strings.ToLower(strings.TrimSpace(e.currency.Get()))
			ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(6))).Children(func() {
				ui.Text(realmDetailText("currency")).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(iui.Dim),
				))
				ui.Row().Style(s.Of(
					s.Direction(s.Horizontal), s.Width(s.Fill), s.Wrap(true),
					s.Align(s.Center), s.GapX(8), s.GapY(6),
				)).Children(func() {
					for _, code := range realmBoostCurrencies(st) {
						c := code
						e.a.realmManageFilterChip(accountQRCurrencyShort(c), cur == c, func() {
							e.currency.Set(c)
							e.formErr.Set("")
						})
					}
				})
			})
		})

		ui.Dynamic(func() { e.boostSummary() })

		ui.Dynamic(func() {
			if msg := e.formErr.Get(); msg != "" {
				ui.Text(msg).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(12.5), s.FontWeight(s.Semibold), s.TextColor(iui.Error),
				))
			}
		})

		ui.Dynamic(func() {
			iui.ButtonPrimary(realmDetailText("realmBoostDonate"), iui.ButtonOptions{
				Size:     iui.SizeMedium,
				Disabled: e.busy.Get(),
				OnClick:  e.submitBoost,
			})
		})
	})
}

// boostSummary renders the calculated cost and wallet availability lines.
func (e *realmDetailExtras) boostSummary() {
	shares, valid := parseRealmBoostShares(e.shares.Get())
	cur := strings.ToLower(strings.TrimSpace(e.currency.Get()))
	if cur == "" {
		cur = "golds"
	}
	cost := realmBoostShareCost(shares, cur)

	ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(8))).Children(func() {
		ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(12),
			s.Padding(14), s.Radius(iui.RadiusCard), s.Background(iui.PrimaryContainer.Alpha(0.28)),
		)).Children(func() {
			ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
				ui.Text(realmDetailFormat("realmBoostSharesCount", map[string]any{
					"count": strconv.Itoa(shares),
				})).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(15), s.FontWeight(s.Bold), s.TextColor(iui.BaseContent),
				))
				ui.Text(realmBoostAmountText(cost) + " " + accountQRCurrencyShort(cur)).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(13), s.TextColor(iui.BaseContent),
				))
			})
			iui.GlyphIcon(icons.MaterialAccountBalanceWallet).Element(24).Style(s.Of(s.Width(24), s.Height(24), s.TextColor(iui.Primary)))
		})

		switch {
		case e.walletsLoading.Get():
			iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonRows, Rows: 1})
		case e.walletErr.Get() != "":
			ui.Text(realmDetailText("realmBoostWalletUnavailable")).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.Faint),
			))
		default:
			if w, ok := realmBoostPrimaryWallet(e.wallets.Get()); ok {
				balance := w.PocketAmount(cur)
				balanceText := fmt.Sprintf("%.2f %s", balance, accountQRCurrencyShort(cur))
				ui.Text(realmDetailFormat("realmBoostWalletBalance", map[string]any{
					"balance": balanceText,
				})).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.Dim),
				))
				if valid && cost > 0 && balance < cost {
					ui.Text(realmDetailText("realmBoostInsufficientBalance")).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(12.5), s.FontWeight(s.Semibold), s.TextColor(iui.Error),
					))
				}
			} else {
				ui.Text(realmDetailText("realmBoostWalletUnavailable")).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.Faint),
				))
			}
		}
	})
}

// leaderboardDialog renders Solian's RealmBoostLeaderboardSheet.
func (e *realmDetailExtras) leaderboardDialog() {
	iui.Dialog(e.leaderOpen, iui.DialogOptions{
		Title:      realmDetailText("realmBoostLeaderboardTitle"),
		CloseLabel: locales.Close(),
		MaxWidth:   520,
		MaxHeight:  640,
	}, func() {
		ui.Column().Style(s.Of(
			s.Width(s.Fill), s.Padding(10, 10, 16, 12), s.Gap(8),
		)).Children(func() {
			ui.Dynamic(func() {
				switch {
				case e.leaderLoading.Get():
					iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonRows, Rows: 4})
				case e.leaderErr.Get() != "":
					iui.EmptyState(iui.EmptyStateOptions{
						Icon:  iui.GlyphIcon(icons.MaterialWarning),
						Title: realmDetailText("realmBoostLeaderboardFailed"),
						Body:  e.leaderErr.Get(),
						Action: func() {
							iui.ButtonPrimary(locales.Retry(), iui.ButtonOptions{
								Size:    iui.SizeSmall,
								OnClick: e.loadLeaderboard,
							})
						},
					})
				default:
					leaders := e.leaders.Get()
					if len(leaders) == 0 {
						iui.EmptyState(iui.EmptyStateOptions{
							Icon:  iui.GlyphIcon(icons.MaterialTrendingUp),
							Title: realmDetailText("realmBoostLeaderboardEmpty"),
						})
						return
					}
					ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(8))).Children(func() {
						for i, entry := range leaders {
							e.leaderboardRow(i+1, entry)
						}
					})
				}
			})
		})
	})
}

// leaderboardRow is one ranked booster: rank, avatar, name, boost order count,
// last boost time, and the contributed golds, points and shares.
func (e *realmDetailExtras) leaderboardRow(rank int, entry network.RealmBoostLeader) {
	locale := ui.Current().Locale()
	rankColor := iui.Dim
	switch rank {
	case 1:
		rankColor = iui.Warning
	case 2:
		rankColor = iui.Faint
	case 3:
		rankColor = iui.Accent
	}
	name := strings.TrimSpace(entry.AccountID)
	if entry.Account != nil {
		if n := strings.TrimSpace(entry.Account.DisplayName()); n != "" {
			name = n
		}
	}
	if name == "" {
		name = "?"
	}

	ui.Row().Style(s.Of(
		s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(12),
		s.Padding(12), s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
	)).Children(func() {
		ui.Box().Style(s.Of(
			s.Width(36), s.Height(36), s.Radius(18), s.NoShrink(true),
			s.Background(rankColor.Alpha(0.18)), s.Align(s.Center), s.Justify(s.Center),
		)).Children(func() {
			ui.Text(strconv.Itoa(rank)).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(14), s.FontWeight(s.Bold), s.TextColor(rankColor),
			))
		})

		ui.Box().Style(s.Of(
			s.Width(36), s.Height(36), s.Radius(18), s.Overflow(s.Clip), s.NoShrink(true),
		)).Children(func() {
			if entry.Account != nil {
				remoteAvatar(name, network.AccountPictureURL(e.a.session.Server, entry.Account), iui.AvatarOptions{Size: iui.AvatarMd, Blurhash: network.AccountPictureBlurHash(entry.Account)})
			} else {
				iui.UserAvatar("?", nil, iui.AvatarOptions{Size: iui.AvatarMd})
			}
		})

		ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
			accountNameForAccount(entry.Account, name, s.Of(
				s.Font(iui.FontSans), s.FontSize(13.5), s.FontWeight(s.Semibold),
				s.TextColor(iui.BaseContent), s.SingleLine(true),
			))
			ui.Text(realmDetailFormat("realmBoostLeaderboardOrders", map[string]any{
				"count": strconv.FormatInt(entry.Boosts, 10),
			})).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim), s.SingleLine(true),
			))
			if entry.LastBoostedAt != nil && !entry.LastBoostedAt.IsZero() {
				ui.Text(realmDetailFormat("realmBoostLeaderboardLast", map[string]any{
					"time": absoluteTime(locale, *entry.LastBoostedAt),
				})).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim), s.SingleLine(true),
				))
			}
		})

		ui.Column().Style(s.Of(s.Align(s.End), s.Gap(2), s.NoShrink(true))).Children(func() {
			ui.Text(fmt.Sprintf("%.0f %s", entry.AmountGolds, accountQRCurrencyShort("golds"))).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(iui.Primary),
			))
			if entry.AmountPoints > 0 {
				ui.Text(fmt.Sprintf("%.0f %s", entry.AmountPoints, accountQRCurrencyShort("points"))).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim),
				))
			}
			ui.Text(realmDetailFormat("realmBoostSharesCount", map[string]any{
				"count": strconv.FormatFloat(entry.Shares, 'f', 0, 64),
			})).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Faint),
			))
		})
	})
}

// chatRoomsCard renders Solian's realm chat room list card: loading, signed-out
// and error/retry states, empty state, and one tappable row per room.
func (e *realmDetailExtras) chatRoomsCard() {
	ui.Dynamic(func() {
		ui.Column().Style(s.Of(
			s.Width(s.Fill), s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
			s.Padding(14, 16), s.Gap(8),
		)).Children(func() {
			ui.Text(locales.ChatTabGroup()).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(14), s.FontWeight(s.Bold), s.TextColor(iui.BaseContent),
			))
			switch {
			case e.roomsLoading.Get():
				iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonRows, Rows: 3})
			case e.roomsErr.Get() != "":
				if !e.authed() {
					e.chatRoomsSignIn()
					return
				}
				ui.Text(e.roomsErr.Get()).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.Error), s.LineHeight(1.4),
				))
				iui.ButtonPrimary(locales.Retry(), iui.ButtonOptions{
					Size:    iui.SizeSmall,
					OnClick: e.retryChatRooms,
				})
			default:
				rooms := e.rooms.Get()
				if len(rooms) == 0 {
					ui.Text(locales.DataEmpty()).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.Dim),
					))
					return
				}
				ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(4))).Children(func() {
					for _, room := range rooms {
						e.chatRoomRow(room)
					}
				})
			}
		})
	})
}

// chatRoomsSignIn is the realm chat card state for a signed-out visitor when
// the room list cannot be read (for example a private realm).
func (e *realmDetailExtras) chatRoomsSignIn() {
	ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(6), s.Padding(2, 0))).Children(func() {
		ui.Text(locales.ChatSignInTitle()).Style(s.Of(
			s.Font(iui.FontSans), s.FontSize(13.5), s.FontWeight(s.Semibold), s.TextColor(iui.BaseContent),
		))
		ui.Text(locales.ChatSignInBody()).Style(s.Of(
			s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.Dim), s.LineHeight(1.4),
		))
		ui.Box().Style(s.Of(s.Width(s.Fill), s.Align(s.End))).Children(func() {
			iui.ButtonPrimary(locales.SettingsTitle(), iui.ButtonOptions{
				Size:    iui.SizeSmall,
				OnClick: e.a.openSettings,
			})
		})
	})
}

// chatRoomRow is one realm chat room: avatar, name, topic, public badge and
// unread count, matching Solian's ChatRoomListTile with showPublicBadge.
func (e *realmDetailExtras) chatRoomRow(room network.ChatRoom) {
	myID := ""
	if me := e.a.session.Me.Get(); me != nil {
		myID = me.ID
	}
	title := room.TitleFor(myID)
	if strings.TrimSpace(title) == "" {
		title = room.ID
	}
	row := ui.ButtonBase().Label(title).Style(s.Of(
		s.Direction(s.Horizontal), s.Width(s.Fill), s.Padding(8, 10), s.Gap(10),
		s.Align(s.Center), s.Radius(iui.RadiusControl), s.Background(s.Transparent),
		s.Hover(s.Background(iui.CardBgHover)), s.Pressed(s.Background(iui.PillBg)), cardMotion,
	))
	row.OnClick(func() { e.a.openRealmChatRoom(room) })
	row.Children(func() {
		e.a.chatRoomAvatar(room, myID, iui.AvatarMd, false)
		ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
			ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(6),
			)).Children(func() {
				ui.Text(title).Style(s.Of(
					s.Grow(1), s.MinWidth(0), s.Font(iui.FontSans), s.FontSize(13.5),
					s.FontWeight(s.Semibold), s.TextColor(iui.BaseContent), s.SingleLine(true),
				))
				if room.IsPublic {
					ui.Box().Style(s.Of(
						s.Padding(1, 7), s.Radius(iui.RadiusCapsule), s.Background(iui.PillBg), s.NoShrink(true),
					)).Children(func() {
						ui.Text(locales.ChatRoomIsPublic()).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(10.5), s.FontWeight(s.Semibold), s.TextColor(iui.Dim),
						))
					})
				}
				if room.UnreadCount > 0 {
					badge := strconv.Itoa(room.UnreadCount)
					if room.UnreadCount > 99 {
						badge = "99+"
					}
					ui.Box().Style(s.Of(
						s.MinWidth(18), s.Height(18), s.Padding(0, 5), s.NoShrink(true),
						s.Radius(iui.RadiusCapsule), s.Background(iui.Primary),
						s.Align(s.Center), s.Justify(s.Center),
					)).Children(func() {
						ui.Text(badge).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(10.5), s.FontWeight(s.Bold), s.TextColor(iui.PrimaryContent),
						))
					})
				}
			})
			topic := strings.TrimSpace(room.Description)
			if topic == "" && strings.TrimSpace(room.Slug) != "" {
				topic = "#" + strings.TrimSpace(room.Slug)
			}
			if topic != "" {
				ui.Text(topic).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim), s.SingleLine(true),
				))
			}
		})
	})
}
