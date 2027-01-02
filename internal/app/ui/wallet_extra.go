package ui

import (
	"context"
	"errors"
	"fmt"
	"math"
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

// WalletExtraSource is the deep wallet API behind the wallet page: statistics,
// currency exchange, transfers, fund creation and claiming, invoices, and the
// current wallet's public ID. A source that only implements WalletSource keeps
// the basic balance and list tabs; the extra actions appear when this is
// available.
type WalletExtraSource interface {
	GetWalletStats(ctx context.Context, q network.WalletStatsQuery) (network.WalletStats, error)
	ListExchangeOptions(ctx context.Context) ([]network.WalletExchangeOption, error)
	ExchangeCurrency(ctx context.Context, in network.WalletExchangeInput) (network.WalletExchangeResponse, error)
	TransferWallet(ctx context.Context, in network.WalletTransferInput) (network.Transaction, error)
	CreateFund(ctx context.Context, in network.CreateFundInput) (network.WalletFundDetail, error)
	GetWalletFund(ctx context.Context, id string) (network.WalletFundDetail, error)
	ReceiveFund(ctx context.Context, fundID string) (network.Transaction, error)
	ContributeFund(ctx context.Context, fundID string, amount float64) (network.Transaction, error)
	ListInvoices(ctx context.Context, q network.InvoiceQuery) (network.InvoicePage, error)
	GetInvoice(ctx context.Context, id string) (network.WalletInvoice, error)
	PayInvoice(ctx context.Context, id string) (network.WalletInvoice, error)
	GetCurrentWallet(ctx context.Context) (network.WalletDetail, error)
}

// walletAccountSearchSource finds a transfer payee by name or nick.
type walletAccountSearchSource interface {
	SearchAccounts(ctx context.Context, query string, offset, take int) (network.AccountSearchPage, error)
}

// walletExtra owns the wallet page's deep-feature state: the stats card, the
// current wallet's public ID, the transfer/create-fund/exchange dialogs, the
// fund detail dialog, and the invoices tab with its detail dialog. It lives
// for one view of the wallet page; dialogs are registered once with dialogs().
type walletExtra struct {
	app        *App
	c          *ui.Context
	src        WalletExtraSource
	ok         bool
	authed     bool
	ctx        context.Context
	tab        *ui.Signal[string]
	ordersMode *ui.Signal[string]
	cur        *ui.Signal[string]

	current      *ui.Signal[*network.WalletDetail]
	currentAsked bool

	stats        *ui.Signal[*network.WalletStats]
	statsLoading *ui.Signal[bool]
	statsErr     *ui.Signal[string]
	statsReload  *ui.Signal[int]

	trOpen     *ui.Signal[bool]
	trAmount   *ui.Signal[string]
	trCurrency *ui.Signal[string]
	trMode     *ui.Signal[string]
	trQuery    *ui.Signal[string]
	trResults  *ui.Signal[[]network.Account]
	trFinding  *ui.Signal[bool]
	trPayee    *ui.Signal[*network.Account]
	trPublicID *ui.Signal[string]
	trRemark   *ui.Signal[string]
	trFreeze   *ui.Signal[bool]
	trConfirm  *ui.Signal[bool]
	trPin      *ui.Signal[string]
	trNeedsPin *ui.Signal[bool]
	trBusy     *ui.Signal[bool]
	trErr      *ui.Signal[string]
	trSearchID int

	fcOpen     *ui.Signal[bool]
	fcMode     *ui.Signal[string]
	fcCurrency *ui.Signal[string]
	fcAmount   *ui.Signal[string]
	fcMessage  *ui.Signal[string]
	fcHours    *ui.Signal[int]
	fcPin      *ui.Signal[string]
	fcNeedsPin *ui.Signal[bool]
	fcBusy     *ui.Signal[bool]
	fcErr      *ui.Signal[string]

	exOpen    *ui.Signal[bool]
	exOptions *ui.Signal[[]network.WalletExchangeOption]
	exLoading *ui.Signal[bool]
	exLoadErr *ui.Signal[string]
	exSource  *ui.Signal[string]
	exAmount  *ui.Signal[string]
	exBusy    *ui.Signal[bool]
	exErr     *ui.Signal[string]

	fdOpen    *ui.Signal[bool]
	fdFund    *ui.Signal[*network.WalletFundDetail]
	fdLoading *ui.Signal[bool]
	fdErr     *ui.Signal[string]
	fdAction  *ui.Signal[string]
	fdAmount  *ui.Signal[string]
	fdBusy    *ui.Signal[bool]
	fdID      string

	invStatus   *ui.Signal[string]
	invItems    *ui.Signal[[]network.WalletInvoice]
	invLoading  *ui.Signal[bool]
	invLoadErr  *ui.Signal[string]
	invReload   *ui.Signal[int]
	invOpen     *ui.Signal[bool]
	invItem     *ui.Signal[*network.WalletInvoice]
	invErr      *ui.Signal[string]
	invPaying   *ui.Signal[bool]
	invDetailID string
}

// newWalletExtra builds the extra-state holder for one wallet page view and
// wires the reactive loads (stats per currency, invoices per tab/filter).
func newWalletExtra(a *App, c *ui.Context, src WalletExtraSource, ok, authed bool, tab, ordersMode, currency *ui.Signal[string]) *walletExtra {
	we := &walletExtra{
		app: a, c: c, src: src, ok: ok && src != nil, authed: authed,
		tab: tab, ordersMode: ordersMode, cur: currency,

		current: ui.NewSignal[*network.WalletDetail](nil),

		stats:        ui.NewSignal[*network.WalletStats](nil),
		statsLoading: ui.NewSignal(false),
		statsErr:     ui.NewSignal(""),
		statsReload:  ui.NewSignal(0),

		trOpen:     ui.NewSignal(false),
		trAmount:   ui.NewSignal(""),
		trCurrency: ui.NewSignal("golds"),
		trMode:     ui.NewSignal("account"),
		trQuery:    ui.NewSignal(""),
		trResults:  ui.NewSignalFunc[[]network.Account](nil, nil),
		trFinding:  ui.NewSignal(false),
		trPayee:    ui.NewSignal[*network.Account](nil),
		trPublicID: ui.NewSignal(""),
		trRemark:   ui.NewSignal(""),
		trFreeze:   ui.NewSignal(false),
		trConfirm:  ui.NewSignal(false),
		trPin:      ui.NewSignal(""),
		trNeedsPin: ui.NewSignal(false),
		trBusy:     ui.NewSignal(false),
		trErr:      ui.NewSignal(""),

		fcOpen:     ui.NewSignal(false),
		fcMode:     ui.NewSignal("fund"),
		fcCurrency: ui.NewSignal("golds"),
		fcAmount:   ui.NewSignal(""),
		fcMessage:  ui.NewSignal(""),
		fcHours:    ui.NewSignal(24),
		fcPin:      ui.NewSignal(""),
		fcNeedsPin: ui.NewSignal(false),
		fcBusy:     ui.NewSignal(false),
		fcErr:      ui.NewSignal(""),

		exOpen:    ui.NewSignal(false),
		exOptions: ui.NewSignalFunc[[]network.WalletExchangeOption](nil, nil),
		exLoading: ui.NewSignal(false),
		exLoadErr: ui.NewSignal(""),
		exSource:  ui.NewSignal(""),
		exAmount:  ui.NewSignal(""),
		exBusy:    ui.NewSignal(false),
		exErr:     ui.NewSignal(""),

		fdOpen:    ui.NewSignal(false),
		fdFund:    ui.NewSignal[*network.WalletFundDetail](nil),
		fdLoading: ui.NewSignal(false),
		fdErr:     ui.NewSignal(""),
		fdAction:  ui.NewSignal(""),
		fdAmount:  ui.NewSignal(""),
		fdBusy:    ui.NewSignal(false),

		invStatus:  ui.NewSignal(""),
		invItems:   ui.NewSignalFunc[[]network.WalletInvoice](nil, nil),
		invLoading: ui.NewSignal(false),
		invLoadErr: ui.NewSignal(""),
		invReload:  ui.NewSignal(0),
		invOpen:    ui.NewSignal(false),
		invItem:    ui.NewSignal[*network.WalletInvoice](nil),
		invErr:     ui.NewSignal(""),
		invPaying:  ui.NewSignal(false),
	}

	ctx, cancel := context.WithCancel(context.Background())
	we.ctx = ctx
	ui.OnCleanup(cancel)

	if !we.ok || !authed {
		return we
	}

	// Stats follow the selected currency.
	ui.Watch(func() string {
		return currency.Get() + ":" + strconv.Itoa(we.statsReload.Get())
	}, func(_, _ string) {
		we.loadStats()
	})

	// The invoices tab loads when shown under Orders -> Invoices, and reloads on filter changes.
	ui.Watch(func() string {
		return tab.Get() + "|" + ordersMode.Get() + "|" + we.invStatus.Get() + "|" + strconv.Itoa(we.invReload.Get())
	}, func(_, _ string) {
		if tab.Get() == "orders" && ordersMode.Get() == "invoices" {
			we.loadInvoices()
		}
	})

	// Payee search follows the query field.
	ui.Watch(we.trQuery.Get, func(q, _ string) {
		we.searchPayees(strings.TrimSpace(q))
	})

	we.loadCurrentWallet()

	return we
}

// loadCurrentWallet fetches the account's current wallet for its public ID.
func (we *walletExtra) loadCurrentWallet() {
	if !we.ok || !we.authed || we.currentAsked {
		return
	}
	we.currentAsked = true
	go func() {
		w, err := we.src.GetCurrentWallet(we.ctx)
		we.c.Post(func() {
			if err != nil {
				return
			}
			cp := w
			we.current.Set(&cp)
		})
	}()
}

// loadStats refreshes the income/expense card for the selected currency.
func (we *walletExtra) loadStats() {
	if !we.ok || !we.authed {
		return
	}
	currency := we.cur.Peek()
	we.statsLoading.Set(true)
	we.statsErr.Set("")
	go func() {
		stats, err := we.src.GetWalletStats(we.ctx, network.WalletStatsQuery{
			Period:     30,
			Currencies: []string{currency},
		})
		we.c.Post(func() {
			we.statsLoading.Set(false)
			if err != nil {
				we.statsErr.Set(walletMutationError(err, locales.WalletStatsLoadFailed()))
				return
			}
			we.statsErr.Set("")
			cp := stats
			we.stats.Set(&cp)
		})
	}()
}

// reloadStats refetches the stats card after a wallet mutation.
func (we *walletExtra) reloadStats() {
	if !we.ok || !we.authed {
		return
	}
	we.statsReload.Set(we.statsReload.Peek() + 1)
}

// loadInvoices refreshes the invoices tab for the current status filter.
func (we *walletExtra) loadInvoices() {
	if !we.ok || !we.authed {
		return
	}
	status := we.invStatus.Peek()
	we.invLoading.Set(true)
	we.invLoadErr.Set("")
	go func() {
		page, err := we.src.ListInvoices(we.ctx, network.InvoiceQuery{Status: status, Take: 30})
		we.c.Post(func() {
			we.invLoading.Set(false)
			if err != nil {
				we.invLoadErr.Set(walletMutationError(err, ""))
				return
			}
			we.invLoadErr.Set("")
			we.invItems.Set(page.Invoices)
		})
	}()
}

// reloadInvoices refetches the invoice list after a payment.
func (we *walletExtra) reloadInvoices() {
	if !we.ok {
		return
	}
	we.invReload.Set(we.invReload.Peek() + 1)
}

// searchPayees runs the transfer dialog's account search for query.
func (we *walletExtra) searchPayees(query string) {
	search, ok := we.app.session.Source.(walletAccountSearchSource)
	if !ok || query == "" {
		we.trResults.Set(nil)
		we.trFinding.Set(false)
		return
	}
	we.trSearchID++
	seq := we.trSearchID
	we.trFinding.Set(true)
	go func() {
		page, err := search.SearchAccounts(we.ctx, query, 0, 8)
		we.c.Post(func() {
			if seq != we.trSearchID {
				return
			}
			we.trFinding.Set(false)
			if err != nil {
				we.trResults.Set(nil)
				return
			}
			we.trResults.Set(page.Accounts)
		})
	}()
}

// pinStatus resolves the account's payment PIN requirement through the shared
// payment source, the same endpoint the order pay flow reads.
func (we *walletExtra) pinStatus(ctx context.Context) (network.WalletPinStatus, error) {
	src, ok := we.app.session.Source.(PaymentSource)
	if !ok {
		return network.WalletPinStatus{}, errors.New("no payment source")
	}
	return src.GetWalletPinStatus(ctx)
}

// fetchPinRequirement resolves whether the account needs a PIN for the next
// wallet mutation, falling back to asking for it when the status is unknown.
func (we *walletExtra) fetchPinRequirement(onReady func(needsPin bool)) {
	go func() {
		st, err := we.pinStatus(we.ctx)
		we.c.Post(func() {
			if err != nil {
				onReady(true)
				return
			}
			onReady(st.ValidationRequired)
		})
	}()
}

// mutateWallet refreshes the wallet cache after a successful mutation.
func (we *walletExtra) mutateWallet() {
	if we.app.queries != nil {
		we.app.queries.Wallet.Invalidate(struct{}{})
	}
	we.reloadStats()
}

// walletMutationError turns an API failure into a message: an invalid PIN
// code answers InvalidPin, otherwise the server's own message when it sent
// one, then fallback.
func walletMutationError(err error, fallback string) string {
	if err == nil {
		return ""
	}
	var apiErr *network.APIError
	if errors.As(err, &apiErr) {
		code := strings.ToUpper(apiErr.Code)
		if strings.Contains(code, "INVALID_PIN") || strings.Contains(code, "INVALID_PIN_CODE") {
			return locales.InvalidPin()
		}
		if apiErr.Status == 401 && strings.Contains(code, "PIN") {
			return locales.InvalidPin()
		}
		if msg := strings.TrimSpace(apiErr.Message); msg != "" {
			return msg
		}
	}
	if fallback != "" {
		return fallback
	}
	return err.Error()
}

// parseWalletAmount parses a positive amount typed in a wallet dialog.
func parseWalletAmount(raw string) (float64, bool) {
	value, err := strconv.ParseFloat(strings.TrimSpace(raw), 64)
	if err != nil || math.IsNaN(value) || math.IsInf(value, 0) || value <= 0 {
		return 0, false
	}
	return value, true
}

// sixDigitPin reports whether raw is a 6-digit payment PIN.
func sixDigitPin(raw string) bool {
	pin := strings.TrimSpace(raw)
	return len(pin) == 6 && isDigits(pin)
}

// walletFormatAmount renders an amount with at most three decimals, trimming
// trailing zeros the way the exchange preview does.
func walletFormatAmount(amount float64) string {
	s := strconv.FormatFloat(math.Trunc(amount*1000)/1000, 'f', 3, 64)
	s = strings.TrimRight(s, "0")
	return strings.TrimRight(s, ".")
}

// walletFundStatusLabel names the server's FundStatus enum.
func walletFundStatusLabel(status int) string {
	switch status {
	case 0:
		return locales.FundStatusCreated()
	case 1:
		return locales.FundStatusPartial()
	case 2:
		return locales.FundStatusCompleted()
	case 3:
		return locales.FundStatusExpired()
	case 4:
		return locales.TransactionStatusRefunded()
	default:
		return locales.FundStatusUnknown()
	}
}

// walletInvoiceStatusLabel names an invoice's status string.
func walletInvoiceStatusLabel(status string) string {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "open":
		return locales.WalletInvoiceStatusOpen()
	case "paid":
		return locales.WalletInvoiceStatusPaid()
	case "void":
		return locales.WalletInvoiceStatusVoid()
	case "refunded":
		return locales.WalletInvoiceStatusRefunded()
	}
	return status
}

func walletFormatTime(t time.Time) string {
	return t.Local().Format("2006-01-02 15:04")
}

// ── actions ────────────────────────────────────────────────────────────────

// openTransfer resets and opens the transfer dialog, resolving the PIN
// requirement in the background.
func (we *walletExtra) openTransfer() {
	if !we.ok || !we.authed {
		return
	}
	we.trAmount.Set("")
	we.trCurrency.Set("golds")
	we.trMode.Set("account")
	we.trQuery.Set("")
	we.trResults.Set(nil)
	we.trFinding.Set(false)
	we.trPayee.Set(nil)
	we.trPublicID.Set("")
	we.trRemark.Set("")
	we.trFreeze.Set(false)
	we.trConfirm.Set(false)
	we.trPin.Set("")
	we.trNeedsPin.Set(false)
	we.trBusy.Set(false)
	we.trErr.Set("")
	we.trOpen.Set(true)
	we.fetchPinRequirement(func(needsPin bool) { we.trNeedsPin.Set(needsPin) })
}

func (we *walletExtra) submitTransfer() {
	if we.trBusy.Peek() {
		return
	}
	amount, ok := parseWalletAmount(we.trAmount.Peek())
	if !ok {
		we.trErr.Set(locales.InvalidAmount())
		return
	}
	in := network.WalletTransferInput{
		Currency:            we.trCurrency.Peek(),
		Amount:              amount,
		Remark:              strings.TrimSpace(we.trRemark.Peek()),
		Freeze:              we.trFreeze.Peek(),
		RequireConfirmation: we.trConfirm.Peek(),
	}
	if we.trMode.Peek() == "public" {
		publicID := strings.ToUpper(strings.TrimSpace(we.trPublicID.Peek()))
		if publicID == "" {
			we.trErr.Set(locales.EnterPublicId())
			return
		}
		in.PayeePublicID = publicID
	} else {
		payee := we.trPayee.Peek()
		if payee == nil || strings.TrimSpace(payee.ID) == "" {
			we.trErr.Set(locales.NoPayeeSelected())
			return
		}
		in.PayeeAccountID = payee.ID
	}
	if we.trNeedsPin.Peek() {
		pin := strings.TrimSpace(we.trPin.Peek())
		if !sixDigitPin(pin) {
			we.trErr.Set(locales.EnterPinToConfirm())
			return
		}
		in.PinCode = pin
	}
	we.trBusy.Set(true)
	we.trErr.Set("")
	go func() {
		_, err := we.src.TransferWallet(we.ctx, in)
		we.c.Post(func() {
			we.trBusy.Set(false)
			if err != nil {
				we.trErr.Set(walletMutationError(err, locales.PaymentFailed()))
				return
			}
			we.trOpen.Set(false)
			showSnackbar(we.c, locales.TransferCreatedSuccessfully())
			we.mutateWallet()
		})
	}()
}

// openFund opens the create-fund dialog.
func (we *walletExtra) openFund() {
	if !we.ok || !we.authed {
		return
	}
	we.fcMode.Set("fund")
	we.fcCurrency.Set("golds")
	we.fcAmount.Set("")
	we.fcMessage.Set("")
	we.fcHours.Set(24)
	we.fcPin.Set("")
	we.fcNeedsPin.Set(false)
	we.fcBusy.Set(false)
	we.fcErr.Set("")
	we.fcOpen.Set(true)
	we.fetchPinRequirement(func(needsPin bool) { we.fcNeedsPin.Set(needsPin) })
}

func (we *walletExtra) submitFund() {
	if we.fcBusy.Peek() {
		return
	}
	amount, ok := parseWalletAmount(we.fcAmount.Peek())
	if !ok {
		we.fcErr.Set(locales.InvalidAmount())
		return
	}
	hours := we.fcHours.Peek()
	if hours <= 0 {
		hours = 24
	}
	raising := we.fcMode.Peek() == "raising"
	open := true
	in := network.CreateFundInput{
		Currency:        we.fcCurrency.Peek(),
		Message:         strings.TrimSpace(we.fcMessage.Peek()),
		ExpirationHours: hours,
		IsRaising:       raising,
	}
	if raising {
		deadline := we.c.Now().Add(time.Duration(hours) * time.Hour)
		in.TargetAmount = amount
		in.IsOpen = &open
		in.DeadlineAt = &deadline
	} else {
		in.TotalAmount = amount
		in.AmountOfSplits = 1
	}
	if we.fcNeedsPin.Peek() {
		pin := strings.TrimSpace(we.fcPin.Peek())
		if !sixDigitPin(pin) {
			we.fcErr.Set(locales.EnterPinToConfirm())
			return
		}
		in.PinCode = pin
	}
	we.fcBusy.Set(true)
	we.fcErr.Set("")
	go func() {
		_, err := we.src.CreateFund(we.ctx, in)
		we.c.Post(func() {
			we.fcBusy.Set(false)
			if err != nil {
				we.fcErr.Set(walletMutationError(err, locales.PaymentFailed()))
				return
			}
			we.fcOpen.Set(false)
			showSnackbar(we.c, locales.FundCreatedSuccessfully())
			we.mutateWallet()
		})
	}()
}

// openExchange opens the exchange dialog and loads the configured rates.
func (we *walletExtra) openExchange() {
	if !we.ok || !we.authed {
		return
	}
	we.exOptions.Set(nil)
	we.exLoading.Set(true)
	we.exLoadErr.Set("")
	we.exSource.Set("")
	we.exAmount.Set("")
	we.exBusy.Set(false)
	we.exErr.Set("")
	we.exOpen.Set(true)
	go func() {
		options, err := we.src.ListExchangeOptions(we.ctx)
		we.c.Post(func() {
			we.exLoading.Set(false)
			if err != nil {
				we.exLoadErr.Set(walletMutationError(err, ""))
				return
			}
			we.exOptions.Set(options)
			if len(options) > 0 {
				we.exSource.Set(options[0].SourceCurrency)
			}
		})
	}()
}

// exchangeOption returns the selected exchange rate, falling back to the
// first configured option.
func (we *walletExtra) exchangeOption() (network.WalletExchangeOption, bool) {
	options := we.exOptions.Peek()
	if len(options) == 0 {
		return network.WalletExchangeOption{}, false
	}
	source := we.exSource.Get()
	for _, option := range options {
		if strings.EqualFold(option.SourceCurrency, source) {
			return option, true
		}
	}
	return options[0], true
}

// exchangeTargetAmount computes the target amount of an exchange at option's
// rate, truncated to 3 decimals as the server does.
func exchangeTargetAmount(option network.WalletExchangeOption, amount float64) float64 {
	if option.SourceAmount <= 0 || amount <= 0 {
		return 0
	}
	return math.Trunc(amount*option.TargetAmount/option.SourceAmount*1000) / 1000
}

func (we *walletExtra) submitExchange() {
	if we.exBusy.Peek() {
		return
	}
	option, ok := we.exchangeOption()
	if !ok {
		return
	}
	amount, ok := parseWalletAmount(we.exAmount.Peek())
	if !ok {
		we.exErr.Set(locales.InvalidAmount())
		return
	}
	we.exBusy.Set(true)
	we.exErr.Set("")
	go func() {
		res, err := we.src.ExchangeCurrency(we.ctx, network.WalletExchangeInput{
			Amount:   amount,
			Currency: option.SourceCurrency,
		})
		we.c.Post(func() {
			we.exBusy.Set(false)
			if err != nil {
				we.exErr.Set(walletMutationError(err, locales.PaymentFailed()))
				return
			}
			we.exOpen.Set(false)
			showSnackbar(we.c, locales.WalletExchangeSuccess(
				walletFormatAmount(res.SourceAmount),
				accountQRCurrencyShort(res.SourceCurrency),
				walletFormatAmount(res.TargetAmount),
				accountQRCurrencyShort(res.TargetCurrency),
			))
			we.mutateWallet()
		})
	}()
}

// openFundDetail opens the fund dialog and fetches the fund's fresh shape.
func (we *walletExtra) openFundDetail(id string) {
	if !we.ok || !we.authed || strings.TrimSpace(id) == "" {
		return
	}
	we.fdID = strings.TrimSpace(id)
	we.fdFund.Set(nil)
	we.fdLoading.Set(true)
	we.fdErr.Set("")
	we.fdAction.Set("")
	we.fdAmount.Set("")
	we.fdBusy.Set(false)
	we.fdOpen.Set(true)
	we.loadFundDetail()
}

func (we *walletExtra) loadFundDetail() {
	if we.fdID == "" {
		return
	}
	id := we.fdID
	go func() {
		fund, err := we.src.GetWalletFund(we.ctx, id)
		we.c.Post(func() {
			if we.fdID != id {
				return
			}
			we.fdLoading.Set(false)
			if err != nil {
				we.fdErr.Set(walletMutationError(err, ""))
				return
			}
			we.fdErr.Set("")
			cp := fund
			we.fdFund.Set(&cp)
		})
	}()
}

// submitFundAction runs the fund dialog's primary action: contribute to a
// raising fund, or claim a distributing fund's share.
func (we *walletExtra) submitFundAction() {
	if we.fdBusy.Peek() {
		return
	}
	fund := we.fdFund.Peek()
	if fund == nil {
		return
	}
	action := we.fdAction.Peek()
	if action == "" {
		if fund.IsRaising {
			action = "contribute"
		} else {
			action = "claim"
		}
	}
	if action == "contribute" {
		amount, ok := parseWalletAmount(we.fdAmount.Peek())
		if fund.ContributionType == 1 && fund.ContributionAmount > 0 {
			amount, ok = fund.ContributionAmount, true
		}
		if !ok {
			we.fdErr.Set(locales.InvalidAmount())
			return
		}
		we.fdBusy.Set(true)
		we.fdErr.Set("")
		go func() {
			_, err := we.src.ContributeFund(we.ctx, fund.ID, amount)
			we.c.Post(func() {
				we.fdBusy.Set(false)
				if err != nil {
					we.fdErr.Set(walletMutationError(err, locales.PaymentFailed()))
					return
				}
				showSnackbar(we.c, locales.WalletFundContributeSuccess())
				we.mutateWallet()
				we.loadFundDetail()
			})
		}()
		return
	}
	we.fdBusy.Set(true)
	we.fdErr.Set("")
	go func() {
		_, err := we.src.ReceiveFund(we.ctx, fund.ID)
		we.c.Post(func() {
			we.fdBusy.Set(false)
			if err != nil {
				we.fdErr.Set(walletMutationError(err, locales.PaymentFailed()))
				return
			}
			showSnackbar(we.c, locales.FundClaimedSuccessfully())
			we.mutateWallet()
			we.loadFundDetail()
		})
	}()
}

// openInvoice opens the invoice detail dialog with the list row's copy and
// refreshes it from the server.
func (we *walletExtra) openInvoice(inv network.WalletInvoice) {
	if !we.ok || !we.authed || strings.TrimSpace(inv.ID) == "" {
		return
	}
	we.invDetailID = inv.ID
	we.invErr.Set("")
	we.invPaying.Set(false)
	we.invOpen.Set(true)
	cp := inv
	we.invItem.Set(&cp)
	go func() {
		fresh, err := we.src.GetInvoice(we.ctx, inv.ID)
		we.c.Post(func() {
			if we.invDetailID != inv.ID {
				return
			}
			if err != nil {
				we.invErr.Set(walletMutationError(err, ""))
				return
			}
			we.invErr.Set("")
			cp := fresh
			we.invItem.Set(&cp)
		})
	}()
}

func (we *walletExtra) submitInvoicePay() {
	we.submitInvoicePayWith(nil)
}

func (we *walletExtra) submitInvoicePayWith(onPaid func(network.WalletInvoice)) {
	if we.invPaying.Peek() {
		return
	}
	inv := we.invItem.Peek()
	if inv == nil || strings.TrimSpace(inv.ID) == "" {
		return
	}
	we.invPaying.Set(true)
	we.invErr.Set("")
	go func() {
		paid, err := we.src.PayInvoice(we.ctx, inv.ID)
		we.c.Post(func() {
			we.invPaying.Set(false)
			if err != nil {
				var apiErr *network.APIError
				if errors.As(err, &apiErr) && apiErr.Code == "WALLET_INVOICE_INSUFFICIENT_FUNDS" {
					we.invErr.Set(locales.WalletInvoiceInsufficientFunds())
					return
				}
				we.invErr.Set(walletMutationError(err, locales.PaymentFailed()))
				return
			}
			we.invErr.Set("")
			cp := paid
			we.invItem.Set(&cp)
			if onPaid != nil {
				onPaid(paid)
			}
			showSnackbar(we.c, locales.PaymentSuccess())
			we.mutateWallet()
			we.reloadInvoices()
		})
	}()
}

// ── shared dialog widgets ──────────────────────────────────────────────────

// walletField is a full-width field for the wallet dialogs.
func walletField(sig *ui.Signal[string], label, placeholder string, password bool) *iui.FieldElement {
	f := iui.TextField(sig, iui.FieldOptions{
		Label: label, Placeholder: placeholder, Size: iui.FieldMedium, Password: password,
	})
	f.Style(s.Of(s.Width(s.Fill)))
	return f
}

// walletCurrencyChips picks the wallet currency (points or golds).
func walletCurrencyChips(selected *ui.Signal[string]) {
	ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Width(s.Fill), s.Gap(8), s.Wrap(true))).Children(func() {
		filterChip(accountQRCurrencyShort("points"),
			func() bool { return selected.Get() == "points" },
			func() { selected.Set("points") })
		filterChip(accountQRCurrencyShort("golds"),
			func() bool { return selected.Get() == "golds" },
			func() { selected.Set("golds") })
	})
}

// walletDialogLabel is a small section caption inside a wallet dialog.
func walletDialogLabel(text string) {
	ui.Text(text).Style(s.Of(
		s.Font(iui.FontSans), s.FontSize(12.5), s.FontWeight(s.Semibold), s.TextColor(iui.Dim),
	))
}

// walletDialogFooter is the Cancel/Confirm row of a wallet dialog.
func walletDialogFooter(cancelLabel, submitLabel string, busy bool, onCancel, onSubmit func()) {
	ui.Row().Style(s.Of(
		s.Direction(s.Horizontal), s.Width(s.Fill), s.Justify(s.End), s.Align(s.Center), s.Gap(8),
	)).Children(func() {
		iui.Button(cancelLabel, iui.ButtonOptions{Size: iui.SizeSmall, Disabled: busy, OnClick: onCancel})
		iui.ButtonPrimary(submitLabel, iui.ButtonOptions{Size: iui.SizeSmall, Disabled: busy, OnClick: onSubmit})
	})
}

// dialogs registers the wallet page's dialogs once per view.
func (we *walletExtra) dialogs() {
	we.transferDialog()
	we.fundDialog()
	we.exchangeDialog()
	we.fundDetailDialog()
	we.invoiceDialog()
}

// ── transfer ───────────────────────────────────────────────────────────────

func (we *walletExtra) transferDialog() {
	iui.Dialog(we.trOpen, iui.DialogOptions{
		Title:      locales.CreateTransfer(),
		CloseLabel: locales.Close(),
		MaxWidth:   460,
		MaxHeight:  780,
	}, func() {
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(12, 16, 16, 16), s.Gap(12))).Children(func() {
			walletField(we.trAmount, locales.TransferAmount(), "0.00", false)
			walletCurrencyChips(we.trCurrency)

			ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Width(s.Fill), s.Gap(8), s.Wrap(true))).Children(func() {
				filterChip(locales.Account(),
					func() bool { return we.trMode.Get() == "account" },
					func() { we.trMode.Set("account") })
				filterChip(locales.WalletPublicId(),
					func() bool { return we.trMode.Get() == "public" },
					func() { we.trMode.Set("public") })
			})
			ui.Dynamic(func() {
				if we.trMode.Get() == "public" {
					walletField(we.trPublicID, locales.Payee(), "DNW-XXXX-XXXX-XXXX", false)
					ui.Text(locales.SelectPayeeToTransfer()).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Faint),
					))
					return
				}
				if payee := we.trPayee.Get(); payee != nil {
					row := ui.Row().Style(s.Of(
						s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(10),
						s.Padding(8, 10), s.Radius(iui.RadiusControl), s.Background(iui.Raised),
					))
					row.Children(func() {
						ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
							ui.Text(payee.DisplayName()).Style(s.Of(
								s.Font(iui.FontSans), s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(iui.BaseContent),
							))
							if handle := strings.TrimSpace(payee.Name); handle != "" {
								ui.Text("@" + handle).Style(s.Of(
									s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim),
								))
							}
						})
						iui.Button(locales.ChangeRecipient(), iui.ButtonOptions{
							Size: iui.SizeXSmall,
							OnClick: func() {
								we.trPayee.Set(nil)
								we.trQuery.Set("")
							},
						})
					})
					return
				}
				walletField(we.trQuery, locales.SearchAccounts(), locales.SearchAccountsPlaceholder(), false)
				if we.trFinding.Get() {
					iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonFeed, Rows: 2})
					return
				}
				results := we.trResults.Get()
				if len(results) == 0 {
					ui.Text(locales.SelectPayeeToTransfer()).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Faint),
					))
					return
				}
				ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(4))).Children(func() {
					for _, account := range results {
						acc := account
						btn := ui.ButtonBase().Label("@" + acc.Name).Style(s.Of(
							s.Direction(s.Horizontal), s.Width(s.Fill), s.Padding(8, 10), s.Gap(8),
							s.Align(s.Center), s.Radius(iui.RadiusControl), s.Background(iui.Raised),
							s.Hover(s.Background(iui.PillBg)), cardMotion,
						))
						btn.OnClick(func() { we.trPayee.Set(&acc) })
						btn.Children(func() {
							ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(1))).Children(func() {
								ui.Text(acc.DisplayName()).Style(s.Of(
									s.Font(iui.FontSans), s.FontSize(13.5), s.FontWeight(s.Semibold), s.TextColor(iui.BaseContent),
								))
								ui.Text("@" + acc.Name).Style(s.Of(
									s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim),
								))
							})
						})
					}
				})
			})

			remark := iui.TextArea(we.trRemark, iui.FieldOptions{
				Label: locales.TransferRemark(), Placeholder: locales.AddRemarkForTransfer(), Size: iui.FieldMedium,
			})
			remark.Style(s.Of(s.Width(s.Fill)))

			opts := ui.Column().Style(s.Of(
				s.Width(s.Fill), s.Padding(4), s.Radius(iui.RadiusControl), s.Background(iui.Raised),
			))
			opts.Children(func() {
				accountQRToggleRow(locales.FreezeTransfer(), locales.FreezeTransferHint(), we.trFreeze)
				accountQRToggleRow(locales.RequireConfirmation(), locales.RequireConfirmationHint(), we.trConfirm)
			})

			ui.Dynamic(func() {
				if we.trNeedsPin.Get() {
					walletField(we.trPin, locales.PaymentPin(), "••••••", true)
					ui.Text(locales.PaymentPinRequired()).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim),
					))
				}
			})
			ui.Dynamic(func() {
				if msg := we.trErr.Get(); msg != "" {
					iui.Note(iui.ToneDanger, msg)
				}
				walletDialogFooter(locales.Cancel(), locales.CreateTransfer(), we.trBusy.Get(),
					func() { we.trOpen.Set(false) }, we.submitTransfer)
			})
		})
	})
}

// ── create fund ────────────────────────────────────────────────────────────

func (we *walletExtra) fundDialog() {
	iui.Dialog(we.fcOpen, iui.DialogOptions{
		Title:      locales.CreateFund(),
		CloseLabel: locales.Close(),
		MaxWidth:   460,
		MaxHeight:  780,
	}, func() {
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(12, 16, 16, 16), s.Gap(12))).Children(func() {
			walletField(we.fcMessage, locales.PersonalMessage(), locales.AddPersonalMessageForRecipients(), false)
			ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Width(s.Fill), s.Gap(8), s.Wrap(true))).Children(func() {
				filterChip(locales.Fund(),
					func() bool { return we.fcMode.Get() == "fund" },
					func() { we.fcMode.Set("fund") })
				filterChip(locales.RaisingMode(),
					func() bool { return we.fcMode.Get() == "raising" },
					func() { we.fcMode.Set("raising") })
			})
			ui.Dynamic(func() {
				if we.fcMode.Get() == "raising" {
					ui.Text(locales.RaisingModeHint()).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Faint),
					))
				}
			})
			walletCurrencyChips(we.fcCurrency)
			ui.Dynamic(func() {
				label := locales.FundAmount()
				if we.fcMode.Get() == "raising" {
					label = locales.TargetAmount()
				}
				walletField(we.fcAmount, label, "0.00", false)
			})
			walletDialogLabel(locales.ExpiresAt())
			ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Width(s.Fill), s.Gap(8), s.Wrap(true))).Children(func() {
				for _, option := range []struct {
					hours int
					label func() string
				}{
					{24, locales.Duration24Hours},
					{168, locales.Duration7Days},
					{720, locales.Duration30Days},
				} {
					opt := option
					filterChip(opt.label(),
						func() bool { return we.fcHours.Get() == opt.hours },
						func() { we.fcHours.Set(opt.hours) })
				}
			})
			ui.Dynamic(func() {
				if we.fcNeedsPin.Get() {
					walletField(we.fcPin, locales.PaymentPin(), "••••••", true)
					ui.Text(locales.PaymentPinRequired()).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim),
					))
				}
			})
			ui.Dynamic(func() {
				if msg := we.fcErr.Get(); msg != "" {
					iui.Note(iui.ToneDanger, msg)
				}
				walletDialogFooter(locales.Cancel(), locales.CreateFund(), we.fcBusy.Get(),
					func() { we.fcOpen.Set(false) }, we.submitFund)
			})
		})
	})
}

// ── exchange ───────────────────────────────────────────────────────────────

func (we *walletExtra) exchangeDialog() {
	iui.Dialog(we.exOpen, iui.DialogOptions{
		Title:      locales.WalletExchangeTitle(),
		CloseLabel: locales.Close(),
		MaxWidth:   440,
		MaxHeight:  620,
	}, func() {
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(12, 16, 16, 16), s.Gap(12))).Children(func() {
			ui.Dynamic(func() {
				if we.exLoading.Get() {
					iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonFeed, Rows: 3})
					return
				}
				if msg := we.exLoadErr.Get(); msg != "" {
					iui.Note(iui.ToneDanger, msg)
					walletDialogFooter(locales.Close(), locales.Retry(), false,
						func() { we.exOpen.Set(false) }, we.openExchange)
					return
				}
				options := we.exOptions.Get()
				if len(options) == 0 {
					ui.Text(locales.WalletExchangeUnavailable()).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(13), s.TextColor(iui.Dim), s.LineHeight(1.45),
					))
					walletDialogFooter(locales.Close(), locales.WalletExchangeTitle(), true,
						func() { we.exOpen.Set(false) }, func() {})
					return
				}
				option, _ := we.exchangeOption()

				walletDialogLabel(locales.WalletExchangeRate())
				ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Width(s.Fill), s.Gap(8), s.Wrap(true))).Children(func() {
					for i, opt := range options {
						o := opt
						idx := i
						label := fmt.Sprintf("%s → %s",
							accountQRCurrencyShort(o.SourceCurrency), accountQRCurrencyShort(o.TargetCurrency))
						filterChip(label,
							func() bool {
								return strings.EqualFold(we.exSource.Get(), o.SourceCurrency) && idx == firstExchangeIndex(options, o.SourceCurrency)
							},
							func() { we.exSource.Set(o.SourceCurrency) })
					}
				})
				walletField(we.exAmount, locales.Amount(), "0.000", false)
				ui.Dynamic(func() {
					amount, _ := parseWalletAmount(we.exAmount.Get())
					target := exchangeTargetAmount(option, amount)
					card := ui.Column().Style(s.Of(
						s.Width(s.Fill), s.Padding(12, 14), s.Gap(6), s.Radius(iui.RadiusCard),
						s.Background(iui.Raised),
					))
					card.Children(func() {
						ui.Text(locales.WalletExchangeRate()).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim),
						))
						ui.Text(fmt.Sprintf("%s %s = %s %s",
							walletFormatAmount(option.SourceAmount), accountQRCurrencyShort(option.SourceCurrency),
							walletFormatAmount(option.TargetAmount), accountQRCurrencyShort(option.TargetCurrency),
						)).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(13), s.TextColor(iui.BaseContent),
						))
						ui.Text(locales.WalletExchangePreview()).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim), s.MarginTop(4),
						))
						preview := "—"
						if target > 0 {
							preview = fmt.Sprintf("%s %s", walletFormatAmount(target), accountQRCurrencyShort(option.TargetCurrency))
						}
						ui.Text(preview).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(22), s.FontWeight(s.Bold), s.TextColor(iui.BaseContent),
						))
					})
				})
				ui.Dynamic(func() {
					if msg := we.exErr.Get(); msg != "" {
						iui.Note(iui.ToneDanger, msg)
					}
					walletDialogFooter(locales.Cancel(), locales.WalletExchangeSubmit(), we.exBusy.Get(),
						func() { we.exOpen.Set(false) }, we.submitExchange)
				})
			})
		})
	})
}

// firstExchangeIndex is the index of the first option with source currency,
// the rate the server would apply for that currency.
func firstExchangeIndex(options []network.WalletExchangeOption, source string) int {
	for i, option := range options {
		if strings.EqualFold(option.SourceCurrency, source) {
			return i
		}
	}
	return 0
}

// ── fund detail ────────────────────────────────────────────────────────────

func (we *walletExtra) fundDetailDialog() {
	iui.Dialog(we.fdOpen, iui.DialogOptions{
		Title:      locales.FundDetails(),
		CloseLabel: locales.Close(),
		MaxWidth:   480,
		MaxHeight:  780,
	}, func() {
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(12, 16, 16, 16), s.Gap(12))).Children(func() {
			ui.Dynamic(func() {
				if we.fdLoading.Get() {
					iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonFeed, Rows: 3})
					return
				}
				fund := we.fdFund.Get()
				if fund == nil {
					if msg := we.fdErr.Get(); msg != "" {
						iui.Note(iui.ToneDanger, msg)
					}
					walletDialogFooter(locales.Close(), locales.Retry(), we.fdBusy.Get(), func() {
						we.fdOpen.Set(false)
					}, func() {
						we.fdLoading.Set(true)
						we.loadFundDetail()
					})
					return
				}
				short := accountQRCurrencyShort(fund.Currency)
				amountText := fmt.Sprintf("%s %s", walletFormatAmount(fund.TotalAmount), short)
				if fund.IsRaising {
					amountText = fmt.Sprintf("%s / %s %s",
						walletFormatAmount(fund.RaisedAmount), walletFormatAmount(fund.TargetAmount), short)
				}
				card := ui.Column().Style(s.Of(
					s.Width(s.Fill), s.Padding(16, 18), s.Gap(6), s.Radius(iui.RadiusCard),
					s.Background(iui.CardBg),
				))
				card.Children(func() {
					ui.Text(amountText).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(24), s.FontWeight(s.Bold), s.TextColor(iui.BaseContent),
					))
					if msg := strings.TrimSpace(fund.Message); msg != "" {
						ui.Text(msg).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(13), s.TextColor(iui.Dim), s.LineHeight(1.45),
						))
					}
				})
				settingsSection(locales.FundDetails(), func() {
					infoRow(locales.TransactionStatus(), walletFundStatusLabel(fund.Status))
					if fund.IsRaising {
						infoRow(locales.Raised(), fmt.Sprintf("%s %s", walletFormatAmount(fund.RaisedAmount), short))
						infoRow(locales.TargetAmount(), fmt.Sprintf("%s %s", walletFormatAmount(fund.TargetAmount), short))
					} else {
						infoRow(locales.FundAmount(), fmt.Sprintf("%s %s", walletFormatAmount(fund.TotalAmount), short))
					}
					deadline := ""
					if fund.DeadlineAt != nil {
						deadline = walletFormatTime(*fund.DeadlineAt)
					} else if fund.ExpiredAt != nil {
						deadline = walletFormatTime(*fund.ExpiredAt)
					}
					if deadline == "" {
						deadline = locales.NoDeadline()
					}
					infoRow(locales.Deadline(), deadline)
					claimed := 0
					for _, r := range fund.Recipients {
						if r.IsReceived {
							claimed++
						}
					}
					label := locales.Recipients()
					if fund.IsRaising {
						label = locales.Contributors()
					}
					infoRow(label, fmt.Sprintf("%d/%d", claimed, len(fund.Recipients)))
				})
				if len(fund.Recipients) > 0 {
					settingsSection(locales.Recipients(), func() {
						for _, recipient := range fund.Recipients {
							status := locales.FundEnvelopeAvailableToClaim()
							if recipient.IsReceived {
								status = locales.FundEnvelopeAlreadyClaimed()
							}
							infoRow(shortWalletID(recipient.RecipientAccountID),
								fmt.Sprintf("%s %s · %s", walletFormatAmount(recipient.Amount), short, status))
						}
					})
				}
				active := fund.Status == 0 || fund.Status == 1
				if fund.IsRaising && active {
					if fund.ContributionType == 1 && fund.ContributionAmount > 0 {
						infoRow(locales.WalletFundContributeAmount(),
							fmt.Sprintf("%s %s", walletFormatAmount(fund.ContributionAmount), short))
					} else {
						walletField(we.fdAmount, locales.WalletFundContributeAmount(), "0.00", false)
					}
					ui.Dynamic(func() {
						if msg := we.fdErr.Get(); msg != "" {
							iui.Note(iui.ToneDanger, msg)
						}
						walletDialogFooter(locales.Close(), locales.WalletFundContribute(), we.fdBusy.Get(), func() {
							we.fdOpen.Set(false)
						}, func() {
							we.fdAction.Set("contribute")
							we.submitFundAction()
						})
					})
					return
				}
				if !fund.IsRaising && active {
					ui.Dynamic(func() {
						if msg := we.fdErr.Get(); msg != "" {
							iui.Note(iui.ToneDanger, msg)
						}
						walletDialogFooter(locales.Close(), locales.Claim(), we.fdBusy.Get(), func() {
							we.fdOpen.Set(false)
						}, func() {
							we.fdAction.Set("claim")
							we.submitFundAction()
						})
					})
					return
				}
				ui.Dynamic(func() {
					if msg := we.fdErr.Get(); msg != "" {
						iui.Note(iui.ToneDanger, msg)
					}
					ui.Row().Style(s.Of(
						s.Direction(s.Horizontal), s.Width(s.Fill), s.Justify(s.End), s.Align(s.Center), s.Gap(8),
					)).Children(func() {
						iui.Button(locales.Close(), iui.ButtonOptions{
							Size:    iui.SizeSmall,
							OnClick: func() { we.fdOpen.Set(false) },
						})
					})
				})
			})
		})
	})
}

// shortWalletID shortens an account or wallet id for a list row.
func shortWalletID(id string) string {
	id = strings.TrimSpace(id)
	if len(id) > 8 {
		return id[:8]
	}
	return id
}

// ── invoice detail ─────────────────────────────────────────────────────────

func (we *walletExtra) invoiceDialog() {
	iui.Dialog(we.invOpen, iui.DialogOptions{
		Title:      locales.WalletInvoice(),
		CloseLabel: locales.Close(),
		MaxWidth:   480,
		MaxHeight:  780,
	}, func() {
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(12, 16, 16, 16), s.Gap(12))).Children(func() {
			ui.Dynamic(func() {
				inv := we.invItem.Get()
				if inv == nil {
					iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonFeed, Rows: 3})
					return
				}
				short := accountQRCurrencyShort(inv.Currency)
				card := ui.Column().Style(s.Of(
					s.Width(s.Fill), s.Padding(16, 18), s.Gap(6), s.Radius(iui.RadiusCard),
					s.Background(iui.CardBg),
				))
				card.Children(func() {
					ui.Text(fmt.Sprintf("%.2f %s", inv.Amount, short)).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(26), s.FontWeight(s.Bold), s.TextColor(iui.BaseContent),
					))
					if desc := strings.TrimSpace(inv.Description); desc != "" {
						ui.Text(desc).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(13), s.TextColor(iui.Dim), s.LineHeight(1.45),
						))
					}
					ui.Text(walletInvoiceStatusLabel(inv.Status)).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(12.5), s.FontWeight(s.Semibold), s.TextColor(iui.Dim),
					))
				})
				settingsSection(locales.WalletInvoice(), func() {
					infoRow(locales.WalletInvoiceId(), inv.ID)
					if ref := strings.TrimSpace(inv.Reference); ref != "" {
						infoRow(locales.WalletInvoiceReference(), ref)
					}
					if app := strings.TrimSpace(inv.AppIdentifier); app != "" {
						issuer := orderHumanizeIdentifier(app)
						if issuer == "" {
							issuer = shortWalletID(app)
						}
						infoRow(locales.WalletIssuedBy(), issuer)
					}
					infoRow(locales.TransactionStatus(), walletInvoiceStatusLabel(inv.Status))
					if inv.DueAt != nil {
						infoRow(locales.WalletInvoiceDueAt(), walletFormatTime(*inv.DueAt))
					}
				})
				if len(inv.Items) > 0 {
					settingsSection(locales.WalletInvoiceItems(), func() {
						for _, item := range inv.Items {
							infoRow(item.Description, fmt.Sprintf("%.2f %s", item.Amount, short))
						}
					})
				}
				if strings.TrimSpace(inv.PaymentError) != "" {
					iui.Note(iui.ToneWarning, locales.WalletInvoicePaymentFailed())
				}
				if msg := we.invErr.Get(); msg != "" {
					iui.Note(iui.ToneDanger, msg)
				}
				if inv.Status != "open" {
					ui.Row().Style(s.Of(
						s.Direction(s.Horizontal), s.Width(s.Fill), s.Justify(s.End), s.Align(s.Center), s.Gap(8),
					)).Children(func() {
						iui.Button(locales.Close(), iui.ButtonOptions{
							Size:    iui.SizeSmall,
							OnClick: func() { we.invOpen.Set(false) },
						})
					})
					return
				}
				walletDialogFooter(locales.Close(), locales.WalletInvoicePay(), we.invPaying.Get(),
					func() { we.invOpen.Set(false) }, we.submitInvoicePay)
			})
		})
	})
}

// ── wallet page pieces ─────────────────────────────────────────────────────

// statsRow is the income/expense card under the balance: the 30-day totals
// for the selected currency.
func (we *walletExtra) statsRow() {
	if !we.ok {
		return
	}
	ui.Dynamic(func() {
		if we.statsLoading.Get() && we.stats.Peek() == nil {
			ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Width(s.Fill), s.Gap(12))).Children(func() {
				for i := 0; i < 2; i++ {
					box := ui.Box().Style(s.Of(
						s.Grow(1), s.Height(68), s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
					))
					iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonFeed, Rows: 1})
					_ = box
				}
			})
			return
		}
		if msg := we.statsErr.Get(); msg != "" {
			ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(8))).Children(func() {
				iui.Note(iui.ToneDanger, msg)
				iui.Button(locales.Retry(), iui.ButtonOptions{
					Size:    iui.SizeXSmall,
					OnClick: we.reloadStats,
				})
			})
			return
		}
		stats := we.stats.Get()
		if stats == nil {
			return
		}
		cur := walletCurrencyShort(we.cur.Get())
		ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Width(s.Fill), s.Gap(12))).Children(func() {
			we.statCard(locales.Income(), fmt.Sprintf("%s %s", walletFormatSuffix(stats.TotalIncome), cur), iui.GlyphIcon(icons.MaterialArrowDownwardAlt), walletIncomeColor)
			we.statCard(locales.Expense(), fmt.Sprintf("%s %s", walletFormatSuffix(stats.TotalOutgoing), cur), iui.GlyphIcon(icons.MaterialArrowUpwardAlt), walletExpenseColor)
		})
	})
}

// statCard is one income/expense figure of the stats row, matching Solian's
// circular tinted badge + label + colored figure.
func (we *walletExtra) statCard(label, amount string, icon iui.Icon, color s.Color) {
	card := ui.Row().Style(s.Of(
		s.Direction(s.Horizontal), s.Grow(1), s.MinWidth(0), s.Padding(12, 14), s.Gap(12),
		s.Align(s.Center), s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
	))
	card.Children(func() {
		ui.Box().Style(s.Of(
			s.Width(36), s.Height(36), s.Radius(iui.RadiusCapsule),
			s.Background(color.Alpha(0.14)), s.NoShrink(true),
			s.Align(s.Center), s.Justify(s.Center),
		)).Children(func() {
			icon.Element(18).Style(s.Of(s.Width(18), s.Height(18), s.TextColor(color)))
		})
		ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
			ui.Text(label).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(11.5), s.FontWeight(s.Semibold), s.TextColor(iui.Dim),
				s.SingleLine(true),
			))
			ui.Text(amount).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(14.5), s.FontWeight(s.Bold), s.TextColor(color),
				s.SingleLine(true),
			))
		})
	})
}

// quickActions is the Transfer / Create Fund / Exchange tile row matching
// Solian's 3-column circular-badge grid.
func (we *walletExtra) quickActions() {
	if !we.ok {
		return
	}
	ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Width(s.Fill), s.Gap(10))).Children(func() {
		we.actionTile(locales.Transfer(), iui.GlyphIcon(icons.MaterialArrowOutward), iui.PrimaryContainer, iui.PrimaryContainerContent, we.openTransfer)
		we.actionTile(locales.CreateFund(), iui.GlyphIcon(icons.MaterialMoneyBag), iui.SecondaryContainer, iui.SecondaryContainerContent, we.openFund)
		we.actionTile(locales.WalletExchangeTitle(), iui.GlyphIcon(icons.MaterialCurrencyExchange), walletExchangeBadgeBg, walletExchangeBadgeInk, we.openExchange)
	})
}

// actionTile is one quick action: a circular tinted icon badge over its label.
func (we *walletExtra) actionTile(label string, icon iui.Icon, badgeBg, iconColor s.Color, onClick func()) {
	btn := ui.ButtonBase().Label(label).Style(s.Of(
		s.Direction(s.Vertical), s.Grow(1), s.MinWidth(0), s.Padding(14, 8), s.Gap(8),
		s.Align(s.Center), s.Justify(s.Center),
		s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
		s.Hover(s.Background(iui.CardBgHover)), s.Pressed(s.Background(iui.PillBg)), cardMotion,
	))
	btn.OnClick(onClick)
	btn.Children(func() {
		ui.Box().Style(s.Of(
			s.Width(40), s.Height(40), s.Radius(iui.RadiusCapsule),
			s.Background(badgeBg), s.Align(s.Center), s.Justify(s.Center),
		)).Children(func() {
			icon.Element(20).Style(s.Of(s.Width(20), s.Height(20), s.TextColor(iconColor)))
		})
		ui.Text(label).Style(s.Of(
			s.Font(iui.FontSans), s.FontSize(12.5), s.FontWeight(s.Bold), s.TextColor(iui.BaseContent),
			s.SingleLine(true),
		))
	})
}

// publicIDPill shows the current wallet's public ID on the balance card;
// clicking copies it, as Solian's copyable Wallet ID chip does.
func (we *walletExtra) publicIDPill() {
	if !we.ok {
		return
	}
	ui.Dynamic(func() {
		cw := we.current.Get()
		if cw == nil {
			return
		}
		publicID := strings.TrimSpace(cw.PublicID)
		if publicID == "" {
			return
		}
		btn := ui.ButtonBase().Label(publicID).Style(s.Of(
			s.Direction(s.Horizontal), s.Padding(4, 10), s.Gap(6), s.Align(s.Center),
			s.Radius(iui.RadiusCapsule), s.Background(iui.PillBg),
			s.Hover(s.Background(iui.CardBgHover)), cardMotion,
		))
		btn.OnClick(func() {
			we.c.WriteClipboard(publicID)
			showSnackbar(we.c, locales.WalletPublicIdCopied())
		})
		btn.Children(func() {
			iui.GlyphIcon(icons.MaterialSell).Element(13).Style(s.Of(s.Width(13), s.Height(13), s.TextColor(iui.Dim)))
			ui.Text(publicID).Style(s.Of(
				s.Font(iui.FontMono), s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(iui.Dim),
			))
			iui.GlyphIcon(icons.MaterialContentCopy).Element(12).Style(s.Of(s.Width(12), s.Height(12), s.TextColor(iui.Faint)))
		})
	})
}

// fundCard renders one fund in the funds tab; with the extra source it opens
// the fund detail dialog when clicked.
func (we *walletExtra) fundCard(f network.WalletFund) ui.Element {
	title := strings.TrimSpace(f.Message)
	if title == "" {
		title = f.ID
	}
	short := accountQRCurrencyShort(f.Currency)
	amount := fmt.Sprintf("%.2f %s", f.TotalAmount, short)
	subtitle := walletFundStatusLabel(f.Status)
	if f.IsRaising {
		goal := "∞"
		if f.TargetAmount > 0 {
			goal = fmt.Sprintf("%.2f", f.TargetAmount)
		}
		amount = fmt.Sprintf("%.2f / %s %s", f.RaisedAmount, goal, short)
	} else {
		amount = fmt.Sprintf("%.2f %s", f.TotalAmount, short)
	}
	body := func(el ui.Element) {
		el.Children(func() {
			ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
				ui.Text(title).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(14.5), s.FontWeight(s.Semibold), s.TextColor(iui.BaseContent),
					s.SingleLine(true),
				))
				ui.Text(amount + " · " + subtitle).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.Dim), s.SingleLine(true),
				))
			})
		})
	}
	if !we.ok {
		card := ui.Column().Style(s.Of(
			s.Width(s.Fill), s.Padding(14, 16), s.Gap(4),
			s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
		))
		body(card)
		return card
	}
	card := ui.ButtonBase().Label(title).Style(s.Of(
		s.Direction(s.Horizontal), s.Width(s.Fill), s.Padding(14, 16), s.Gap(4),
		s.Align(s.Center), s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
		s.Hover(s.Background(iui.CardBgHover)), s.Pressed(s.Background(iui.PillBg)), cardMotion,
	))
	card.OnClick(func() { we.openFundDetail(f.ID) })
	body(card)
	return card
}

// invoicesTab is the invoices tab body: status filters over the caller's
// queued invoices, each opening its detail pane or dialog.
func (we *walletExtra) invoicesTab(isWide bool, selected *ui.Signal[*network.WalletInvoice], onSelect func(network.WalletInvoice)) {
	ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(10))).Children(func() {
		ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Width(s.Fill), s.Wrap(true), s.GapX(6), s.GapY(6))).Children(func() {
			filters := []struct {
				value string
				label func() string
			}{
				{"", locales.All},
				{"open", locales.WalletInvoiceStatusOpen},
				{"paid", locales.WalletInvoiceStatusPaid},
				{"void", locales.WalletInvoiceStatusVoid},
				{"refunded", locales.WalletInvoiceStatusRefunded},
			}
			for _, f := range filters {
				filter := f
				filterChip(filter.label(),
					func() bool { return we.invStatus.Get() == filter.value },
					func() { we.invStatus.Set(filter.value) })
			}
		})
		ui.Dynamic(func() {
			if msg := we.invLoadErr.Get(); msg != "" {
				ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(8))).Children(func() {
					iui.Note(iui.ToneDanger, msg)
					iui.Button(locales.Retry(), iui.ButtonOptions{Size: iui.SizeXSmall, OnClick: we.reloadInvoices})
				})
				return
			}
			if we.invLoading.Get() && len(we.invItems.Peek()) == 0 {
				iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonFeed, Rows: 3})
				return
			}
			list := we.invItems.Get()
			if len(list) == 0 {
				iui.EmptyState(iui.EmptyStateOptions{
					Icon:  iui.GlyphIcon(icons.MaterialRequestQuote),
					Title: locales.WalletInvoiceEmpty(),
					Body:  locales.WalletInvoiceEmptyHint(),
				})
				return
			}
			selInv := selected.Get()
			ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(8))).Children(func() {
				for _, invoice := range list {
					inv := invoice
					title := strings.TrimSpace(inv.Description)
					if title == "" {
						title = strings.TrimSpace(inv.Reference)
					}
					if title == "" {
						title = inv.ID
					}
					short := accountQRCurrencyShort(inv.Currency)
					bg := iui.CardBg
					hoverBg := iui.CardBgHover
					if isWide && selInv != nil && selInv.ID == inv.ID {
						bg = iui.PrimaryContainer.Alpha(0.78)
						hoverBg = iui.PrimaryContainer.Alpha(0.88)
					}
					row := ui.ButtonBase().Label(title).Style(s.Of(
						s.Direction(s.Horizontal), s.Width(s.Fill), s.Padding(12, 16),
						s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(12),
						s.Radius(iui.RadiusCard), s.Background(bg),
						s.Hover(s.Background(hoverBg)), s.Pressed(s.Background(iui.PillBg)),
						cardMotion,
					))
					row.OnClick(func() { onSelect(inv) })
					row.Children(func() {
						ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
							ui.Text(title).Style(s.Of(
								s.Font(iui.FontSans), s.FontSize(14.5), s.FontWeight(s.Semibold),
								s.TextColor(iui.BaseContent), s.SingleLine(true),
							))
							subtitle := walletInvoiceStatusLabel(inv.Status)
							if inv.DueAt != nil {
								subtitle += " · " + walletFormatTime(*inv.DueAt)
							}
							ui.Text(subtitle).Style(s.Of(
								s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Faint),
							))
						})
						ui.Column().Style(s.Of(s.Align(s.End), s.Gap(2))).Children(func() {
							ui.Text(fmt.Sprintf("%s %s", walletFormatSuffix(inv.Amount), short)).Style(s.Of(
								s.Font(iui.FontSans), s.FontSize(14), s.FontWeight(s.Bold), s.TextColor(iui.BaseContent),
							))
							if strings.TrimSpace(inv.PaymentError) != "" {
								ui.Text(locales.WalletInvoicePaymentFailed()).Style(s.Of(
									s.Font(iui.FontSans), s.FontSize(11), s.TextColor(iui.Error),
								))
							}
						})
					})
				}
			})
		})
	})
}

// invoiceDetailPane renders a selected invoice inline in the wide right pane.
func (we *walletExtra) invoiceDetailPane(inv *network.WalletInvoice, onUpdated func(network.WalletInvoice)) {
	short := accountQRCurrencyShort(inv.Currency)
	sv := iui.ScrollView(iui.ScrollOptions{Extent: 28, Color: iui.CardBg}, func() {
		ui.Box().Style(s.Of(s.Width(s.Fill), s.Align(s.Center))).Children(func() {
			ui.Column().Style(s.Of(s.Width(s.Fill), s.MaxWidth(640), s.Padding(28, 32, 40, 32), s.Gap(20))).Children(func() {
				ui.Column().Style(s.Of(s.Width(s.Fill), s.Align(s.Center), s.Gap(8))).Children(func() {
					ui.Box().Style(s.Of(
						s.Width(56), s.Height(56), s.Radius(iui.RadiusCapsule),
						s.Background(iui.PrimaryContainer), s.Align(s.Center), s.Justify(s.Center),
					)).Children(func() {
						iui.GlyphIcon(icons.MaterialRequestQuote).Element(26).Style(s.Of(
							s.Width(26), s.Height(26), s.TextColor(iui.PrimaryContainerContent),
						))
					})
					ui.Text(fmt.Sprintf("%s %s", walletFormatSuffix(inv.Amount), short)).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(30), s.FontWeight(s.Bold), s.TextColor(iui.BaseContent),
					))
					if desc := strings.TrimSpace(inv.Description); desc != "" {
						ui.Text(desc).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(14), s.TextColor(iui.Dim),
						))
					}
					ui.Text(walletInvoiceStatusLabel(inv.Status)).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(12.5), s.FontWeight(s.Bold), s.TextColor(iui.Dim),
					))
				})
				walletDetailSection(locales.WalletInvoice(), func() {
					walletDetailKVRow(locales.WalletInvoiceId(), inv.ID)
					if ref := strings.TrimSpace(inv.Reference); ref != "" {
						walletDetailKVRow(locales.WalletInvoiceReference(), ref)
					}
					if app := strings.TrimSpace(inv.AppIdentifier); app != "" {
						issuer := orderHumanizeIdentifier(app)
						if issuer == "" {
							issuer = shortWalletID(app)
						}
						walletDetailKVRow(locales.WalletIssuedBy(), issuer)
					}
					walletDetailKVRow(locales.TransactionStatus(), walletInvoiceStatusLabel(inv.Status))
					if inv.DueAt != nil {
						walletDetailKVRow(locales.WalletInvoiceDueAt(), walletFormatTime(*inv.DueAt))
					}
				})
				if len(inv.Items) > 0 {
					walletDetailSection(locales.WalletInvoiceItems(), func() {
						for _, item := range inv.Items {
							walletDetailKVRow(item.Description, fmt.Sprintf("%.2f %s", item.Amount, short))
						}
					})
				}
				if strings.TrimSpace(inv.PaymentError) != "" {
					iui.Note(iui.ToneWarning, locales.WalletInvoicePaymentFailed())
				}
				ui.Dynamic(func() {
					if msg := we.invErr.Get(); msg != "" {
						iui.Note(iui.ToneDanger, msg)
					}
					if inv.Status == "open" {
						ui.Box().Style(s.Of(s.Width(s.Fill), s.Align(s.Center))).Children(func() {
							iui.ButtonPrimary(locales.WalletInvoicePay(), iui.ButtonOptions{
								Size:     iui.SizeSmall,
								Disabled: we.invPaying.Get(),
								OnClick: func() {
									we.invItem.Set(inv)
									we.submitInvoicePayWith(onUpdated)
								},
							})
						})
					}
				})
			})
		})
	})
	sv.Style(s.Of(s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0)))
}
