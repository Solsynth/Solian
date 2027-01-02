package ui

import (
	"context"
	"sync"
	"testing"
	"time"

	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf/ui"
)

// walletExtraStub is a wallet source with the deep API: it serves the
// wallet lists through extendedSource and records every mutation.
type walletExtraStub struct {
	*extendedSource
	lock sync.Mutex

	walletCalls int
	walletErr   error

	walletDetail network.WalletDetail
	detailErr    error

	pin      network.WalletPinStatus
	pinErr   error
	pinCalls int

	statsByCurrency map[string]network.WalletStats
	statsErr        error
	statsQueries    []network.WalletStatsQuery

	options    []network.WalletExchangeOption
	optionsErr error
	exchanges  []network.WalletExchangeInput
	exchangeGo network.WalletExchangeResponse
	exchangeEr error

	transfers  []network.WalletTransferInput
	transferGo network.Transaction
	transferEr error

	createdFunds   []network.CreateFundInput
	createFundOut  network.WalletFundDetail
	createFundErr  error
	funds          map[string]network.WalletFundDetail
	fundErr        error
	receivedFunds  []string
	receiveFundErr error
	contributions  []walletContribution
	contributeErr  error

	invoices       []network.WalletInvoice
	invoiceListErr error
	invoiceQueries []network.InvoiceQuery
	invoiceErr     error
	paidInvoices   []string
	payOut         network.WalletInvoice
	payErr         error

	accounts      []network.Account
	searchQueries []string
}

type walletContribution struct {
	fundID string
	amount float64
}

func (s *walletExtraStub) ListWallets(ctx context.Context) ([]network.Wallet, error) {
	s.lock.Lock()
	s.walletCalls++
	err := s.walletErr
	s.lock.Unlock()
	if err != nil {
		return nil, err
	}
	return s.extendedSource.ListWallets(ctx)
}

func (s *walletExtraStub) GetCurrentWallet(ctx context.Context) (network.WalletDetail, error) {
	s.lock.Lock()
	defer s.lock.Unlock()
	if s.detailErr != nil {
		return network.WalletDetail{}, s.detailErr
	}
	return s.walletDetail, nil
}

func (s *walletExtraStub) GetWalletPinStatus(ctx context.Context) (network.WalletPinStatus, error) {
	s.lock.Lock()
	defer s.lock.Unlock()
	s.pinCalls++
	if s.pinErr != nil {
		return network.WalletPinStatus{}, s.pinErr
	}
	return s.pin, nil
}

func (s *walletExtraStub) PayOrder(ctx context.Context, orderID, pin, payerWalletID string) (network.WalletOrder, error) {
	return network.WalletOrder{ID: orderID}, nil
}

func (s *walletExtraStub) GetWalletStats(ctx context.Context, q network.WalletStatsQuery) (network.WalletStats, error) {
	s.lock.Lock()
	defer s.lock.Unlock()
	s.statsQueries = append(s.statsQueries, q)
	if s.statsErr != nil {
		return network.WalletStats{}, s.statsErr
	}
	cur := ""
	if len(q.Currencies) > 0 {
		cur = q.Currencies[0]
	}
	return s.statsByCurrency[cur], nil
}

func (s *walletExtraStub) ListExchangeOptions(ctx context.Context) ([]network.WalletExchangeOption, error) {
	s.lock.Lock()
	defer s.lock.Unlock()
	if s.optionsErr != nil {
		return nil, s.optionsErr
	}
	return append([]network.WalletExchangeOption(nil), s.options...), nil
}

func (s *walletExtraStub) ExchangeCurrency(ctx context.Context, in network.WalletExchangeInput) (network.WalletExchangeResponse, error) {
	s.lock.Lock()
	defer s.lock.Unlock()
	s.exchanges = append(s.exchanges, in)
	if s.exchangeEr != nil {
		return network.WalletExchangeResponse{}, s.exchangeEr
	}
	return s.exchangeGo, nil
}

func (s *walletExtraStub) TransferWallet(ctx context.Context, in network.WalletTransferInput) (network.Transaction, error) {
	s.lock.Lock()
	defer s.lock.Unlock()
	s.transfers = append(s.transfers, in)
	if s.transferEr != nil {
		return network.Transaction{}, s.transferEr
	}
	return s.transferGo, nil
}

func (s *walletExtraStub) CreateFund(ctx context.Context, in network.CreateFundInput) (network.WalletFundDetail, error) {
	s.lock.Lock()
	defer s.lock.Unlock()
	s.createdFunds = append(s.createdFunds, in)
	if s.createFundErr != nil {
		return network.WalletFundDetail{}, s.createFundErr
	}
	return s.createFundOut, nil
}

func (s *walletExtraStub) GetWalletFund(ctx context.Context, id string) (network.WalletFundDetail, error) {
	s.lock.Lock()
	defer s.lock.Unlock()
	if s.fundErr != nil {
		return network.WalletFundDetail{}, s.fundErr
	}
	return s.funds[id], nil
}

func (s *walletExtraStub) ReceiveFund(ctx context.Context, fundID string) (network.Transaction, error) {
	s.lock.Lock()
	defer s.lock.Unlock()
	s.receivedFunds = append(s.receivedFunds, fundID)
	if s.receiveFundErr != nil {
		return network.Transaction{}, s.receiveFundErr
	}
	return network.Transaction{ID: "tx-claim", Amount: 25, Currency: "points", Status: 2}, nil
}

func (s *walletExtraStub) ContributeFund(ctx context.Context, fundID string, amount float64) (network.Transaction, error) {
	s.lock.Lock()
	defer s.lock.Unlock()
	s.contributions = append(s.contributions, walletContribution{fundID: fundID, amount: amount})
	if s.contributeErr != nil {
		return network.Transaction{}, s.contributeErr
	}
	if fund, ok := s.funds[fundID]; ok {
		fund.RaisedAmount += amount
		s.funds[fundID] = fund
	}
	return network.Transaction{ID: "tx-contribute", Amount: amount, Currency: "golds", Status: 2}, nil
}

func (s *walletExtraStub) ListInvoices(ctx context.Context, q network.InvoiceQuery) (network.InvoicePage, error) {
	s.lock.Lock()
	defer s.lock.Unlock()
	s.invoiceQueries = append(s.invoiceQueries, q)
	if s.invoiceListErr != nil {
		return network.InvoicePage{}, s.invoiceListErr
	}
	out := make([]network.WalletInvoice, 0, len(s.invoices))
	for _, inv := range s.invoices {
		if q.Status != "" && inv.Status != q.Status {
			continue
		}
		out = append(out, inv)
	}
	return network.InvoicePage{Invoices: out, Total: len(out)}, nil
}

func (s *walletExtraStub) GetInvoice(ctx context.Context, id string) (network.WalletInvoice, error) {
	s.lock.Lock()
	defer s.lock.Unlock()
	if s.invoiceErr != nil {
		return network.WalletInvoice{}, s.invoiceErr
	}
	for _, inv := range s.invoices {
		if inv.ID == id {
			return inv, nil
		}
	}
	return network.WalletInvoice{}, &network.APIError{Status: 404, Message: "invoice not found"}
}

func (s *walletExtraStub) PayInvoice(ctx context.Context, id string) (network.WalletInvoice, error) {
	s.lock.Lock()
	defer s.lock.Unlock()
	s.paidInvoices = append(s.paidInvoices, id)
	if s.payErr != nil {
		return network.WalletInvoice{}, s.payErr
	}
	paid := s.payOut
	if paid.ID == "" {
		paid = network.WalletInvoice{ID: id, Status: "paid"}
	}
	for i := range s.invoices {
		if s.invoices[i].ID == id {
			s.invoices[i] = paid
		}
	}
	return paid, nil
}

func (s *walletExtraStub) SearchAccounts(ctx context.Context, query string, offset, take int) (network.AccountSearchPage, error) {
	s.lock.Lock()
	defer s.lock.Unlock()
	s.searchQueries = append(s.searchQueries, query)
	var out []network.Account
	for _, acc := range s.accounts {
		if acc.Name == query || acc.Nick == query {
			out = append(out, acc)
		}
	}
	return network.AccountSearchPage{Accounts: out, Total: len(out)}, nil
}

// snapshot helpers keep assertions off the stub lock.

func (s *walletExtraStub) transfersSnapshot() []network.WalletTransferInput {
	s.lock.Lock()
	defer s.lock.Unlock()
	return append([]network.WalletTransferInput(nil), s.transfers...)
}

func (s *walletExtraStub) statsQueryCount() int {
	s.lock.Lock()
	defer s.lock.Unlock()
	return len(s.statsQueries)
}

func (s *walletExtraStub) lastStatsQuery() (network.WalletStatsQuery, bool) {
	s.lock.Lock()
	defer s.lock.Unlock()
	if len(s.statsQueries) == 0 {
		return network.WalletStatsQuery{}, false
	}
	return s.statsQueries[len(s.statsQueries)-1], true
}

func (s *walletExtraStub) walletCallCount() int {
	s.lock.Lock()
	defer s.lock.Unlock()
	return s.walletCalls
}

func (s *walletExtraStub) exchangesSnapshot() []network.WalletExchangeInput {
	s.lock.Lock()
	defer s.lock.Unlock()
	return append([]network.WalletExchangeInput(nil), s.exchanges...)
}

func (s *walletExtraStub) createdFundsSnapshot() []network.CreateFundInput {
	s.lock.Lock()
	defer s.lock.Unlock()
	return append([]network.CreateFundInput(nil), s.createdFunds...)
}

func (s *walletExtraStub) contributionsSnapshot() []walletContribution {
	s.lock.Lock()
	defer s.lock.Unlock()
	return append([]walletContribution(nil), s.contributions...)
}

func (s *walletExtraStub) receivedSnapshot() []string {
	s.lock.Lock()
	defer s.lock.Unlock()
	return append([]string(nil), s.receivedFunds...)
}

func (s *walletExtraStub) invoiceQueriesSnapshot() []network.InvoiceQuery {
	s.lock.Lock()
	defer s.lock.Unlock()
	return append([]network.InvoiceQuery(nil), s.invoiceQueries...)
}

func (s *walletExtraStub) paidSnapshot() []string {
	s.lock.Lock()
	defer s.lock.Unlock()
	return append([]string(nil), s.paidInvoices...)
}

func (s *walletExtraStub) searchSnapshot() []string {
	s.lock.Lock()
	defer s.lock.Unlock()
	return append([]string(nil), s.searchQueries...)
}

func (s *walletExtraStub) setPayErr(err error) {
	s.lock.Lock()
	s.payErr = err
	s.lock.Unlock()
}

func (s *walletExtraStub) setPin(st network.WalletPinStatus) {
	s.lock.Lock()
	s.pin = st
	s.lock.Unlock()
}

// newWalletExtraStub builds a stub with a primary wallet, one transaction,
// and the two configured currencies.
func newWalletExtraStub() *walletExtraStub {
	return &walletExtraStub{
		extendedSource: &extendedSource{
			fakeSource: &fakeSource{},
			wallets: []network.Wallet{{
				ID:        "w1",
				Name:      "Main Wallet",
				IsPrimary: true,
				Pockets: []network.WalletPocket{
					{Currency: "points", Amount: 120.5},
					{Currency: "golds", Amount: 5},
				},
			}},
			txs: []network.Transaction{{
				ID:        "tx-1",
				Amount:    12.5,
				Currency:  "points",
				Status:    2,
				Remarks:   "Coffee reward",
				CreatedAt: testNow.Add(-10 * time.Minute),
			}},
		},
		walletDetail: network.WalletDetail{
			Wallet:   network.Wallet{ID: "w1", Name: "Main Wallet", IsPrimary: true},
			PublicID: "DNW-AAAA-BBBB-CCCC",
		},
		pin: network.WalletPinStatus{HasPin: true, ValidationRequired: true},
		statsByCurrency: map[string]network.WalletStats{
			"points": {TotalIncome: 12.5, TotalOutgoing: 4.25},
			"golds":  {TotalIncome: 3, TotalOutgoing: 1},
		},
	}
}

func walletExtraTestApp(t *testing.T, src *walletExtraStub) (*App, *ui.Tester) {
	t.Helper()
	app := NewApp(src, network.DefaultServer)
	tt := ui.NewTesterWith(app.View, 1280, 900, ui.TesterOptions{Now: testNow})
	t.Cleanup(tt.Close)
	app.replaceRoute(pathWallet)
	return app, tt
}

// The wallet page shows the public ID copy pill and the 30-day income/expense
// card for the selected currency, refetching stats when the currency changes.
func TestWalletPageSummaryStatsAndPublicID(t *testing.T) {
	src := newWalletExtraStub()
	_, tt := walletExtraTestApp(t, src)

	pts := accountQRCurrencyShort("points")
	golds := accountQRCurrencyShort("golds")
	pumpUntil(t, tt, "wallet summary", func() bool {
		return tt.HasText("120.50") &&
			tt.HasText(pts) &&
			tt.HasText("DNW-AAAA-BBBB-CCCC") &&
			tt.HasText("12.50 "+pts) &&
			tt.HasText("4.25 "+pts) &&
			tt.HasText(locales.Income()) &&
			tt.HasText(locales.Expense()) &&
			tt.HasText(locales.Transfer()) &&
			tt.HasText(locales.CreateFund()) &&
			tt.HasText(locales.WalletExchangeTitle()) &&
			tt.HasText(locales.WalletOrders())
	})
	query, ok := src.lastStatsQuery()
	if !ok || query.Period != 30 || len(query.Currencies) != 1 || query.Currencies[0] != "points" {
		t.Fatalf("stats query = %+v, ok=%v", query, ok)
	}

	// Clicking the public ID pill copies it and toasts.
	if err := tt.Click("DNW-AAAA-BBBB-CCCC"); err != nil {
		t.Fatalf("copy public id: %v", err)
	}
	if got := tt.Clipboard(); got != "DNW-AAAA-BBBB-CCCC" {
		t.Fatalf("public id clipboard = %q", got)
	}
	pumpUntil(t, tt, "public id copied toast", func() bool {
		return tt.HasText(locales.WalletPublicIdCopied())
	})

	// Switching the currency via the inline currency dropdown reloads stats for golds.
	if err := tt.Click(pts); err != nil {
		t.Fatalf("open currency menu: %v", err)
	}
	pumpUntil(t, tt, "currency menu open", func() bool {
		return tt.HasText(golds)
	})
	if err := tt.Click(golds); err != nil {
		t.Fatalf("switch currency: %v", err)
	}
	pumpUntil(t, tt, "golds stats", func() bool {
		query, ok := src.lastStatsQuery()
		return ok && len(query.Currencies) == 1 && query.Currencies[0] == "golds" &&
			tt.HasText("5.00") && tt.HasText("3.00 "+golds) && tt.HasText("1.00 "+golds)
	})
}

// The transfer dialog searches a payee account, collects amount, note, freeze
// and PIN, posts the transfer, and refreshes the wallet and stats.
func TestWalletPageTransferFlow(t *testing.T) {
	src := newWalletExtraStub()
	src.accounts = []network.Account{{ID: "u2", Name: "bob", Nick: "Bob"}}
	src.transferGo = network.Transaction{ID: "tx-transfer", Amount: 12.5, Currency: "golds", Status: 1}
	_, tt := walletExtraTestApp(t, src)

	pumpUntil(t, tt, "wallet ready", func() bool {
		return tt.HasText(locales.Transfer()) && tt.HasText("120.50")
	})
	beforeWalletCalls := src.walletCallCount()
	beforeStats := src.statsQueryCount()

	if err := tt.Click(locales.Transfer()); err != nil {
		t.Fatalf("open transfer dialog: %v", err)
	}
	pumpUntil(t, tt, "transfer dialog with PIN", func() bool {
		return tt.HasText(locales.SearchAccounts()) && tt.HasText(locales.PaymentPinRequired())
	})

	// Empty amount is rejected before any request.
	if err := tt.Click(locales.CreateTransfer()); err != nil {
		t.Fatalf("submit empty transfer: %v", err)
	}
	pumpUntil(t, tt, "invalid amount note", func() bool {
		return tt.HasText(locales.InvalidAmount())
	})
	if got := len(src.transfersSnapshot()); got != 0 {
		t.Fatalf("transfers after invalid submit = %d", got)
	}

	// Search and pick a payee account.
	if err := tt.Focus(locales.SearchAccounts()); err != nil {
		t.Fatalf("focus account search: %v", err)
	}
	tt.Type("bob")
	pumpUntil(t, tt, "account search result", func() bool {
		return tt.HasText("@bob") && tt.HasText("Bob")
	})
	if err := tt.Click("@bob"); err != nil {
		t.Fatalf("select payee: %v", err)
	}
	pumpUntil(t, tt, "payee selected", func() bool {
		return tt.HasText(locales.ChangeRecipient()) && tt.HasText("Bob")
	})

	if err := tt.Focus(locales.TransferAmount()); err != nil {
		t.Fatalf("focus amount: %v", err)
	}
	tt.Type("12.5")
	if err := tt.Focus(locales.TransferRemark()); err != nil {
		t.Fatalf("focus remark: %v", err)
	}
	tt.Type("Coffee")
	if err := tt.Click(locales.FreezeTransfer()); err != nil {
		t.Fatalf("toggle freeze: %v", err)
	}
	tt.Frame()
	if !tt.Checked(locales.FreezeTransfer()) {
		t.Fatalf("freeze checkbox did not turn on; texts=%q", tt.Texts())
	}
	if err := tt.Focus(locales.PaymentPin()); err != nil {
		t.Fatalf("focus pin: %v", err)
	}
	tt.Type("123456")
	if err := tt.Click(locales.CreateTransfer()); err != nil {
		t.Fatalf("submit transfer: %v", err)
	}

	pumpUntil(t, tt, "transfer posted", func() bool {
		return len(src.transfersSnapshot()) == 1 && tt.HasText(locales.TransferCreatedSuccessfully())
	})
	got := src.transfersSnapshot()[0]
	want := network.WalletTransferInput{
		PayeeAccountID:      "u2",
		Currency:            "golds",
		Amount:              12.5,
		Remark:              "Coffee",
		PinCode:             "123456",
		Freeze:              true,
		RequireConfirmation: false,
	}
	if got != want {
		t.Fatalf("transfer input = %+v, want %+v", got, want)
	}
	// The list is invalidated and stats reloaded after the mutation.
	pumpUntil(t, tt, "wallet refreshed after transfer", func() bool {
		return src.walletCallCount() > beforeWalletCalls && src.statsQueryCount() > beforeStats
	})
	pumpUntil(t, tt, "transfer dialog closed", func() bool {
		return !tt.HasText(locales.SearchAccounts())
	})

	// Without a PIN requirement the dialog posts a public ID transfer with no
	// PIN field.
	src.setPin(network.WalletPinStatus{HasPin: false, ValidationRequired: false})
	if err := tt.Click(locales.Transfer()); err != nil {
		t.Fatalf("reopen transfer dialog: %v", err)
	}
	pumpUntil(t, tt, "transfer dialog again", func() bool {
		return tt.HasText(locales.SearchAccounts()) && tt.HasText(locales.WalletPublicId())
	})
	if err := tt.Click(locales.WalletPublicId()); err != nil {
		t.Fatalf("switch to public id payee: %v", err)
	}
	pumpUntil(t, tt, "public id field", func() bool {
		return tt.HasText(locales.Payee()) && !tt.HasText(locales.SearchAccounts())
	})
	if err := tt.Focus(locales.Payee()); err != nil {
		t.Fatalf("focus public id: %v", err)
	}
	tt.Type("dnw-999")
	if err := tt.Focus(locales.TransferAmount()); err != nil {
		t.Fatalf("focus amount: %v", err)
	}
	tt.Type("3")
	pumpUntil(t, tt, "no pin field required", func() bool {
		// Give the PIN status fetch a frame to settle: it reports no PIN.
		tt.Frame()
		return !tt.HasText(locales.PaymentPinRequired())
	})
	if err := tt.Click(locales.CreateTransfer()); err != nil {
		t.Fatalf("submit public id transfer: %v", err)
	}
	pumpUntil(t, tt, "public id transfer posted", func() bool {
		return len(src.transfersSnapshot()) == 2
	})
	got = src.transfersSnapshot()[1]
	want = network.WalletTransferInput{
		PayeePublicID: "DNW-999",
		Currency:      "golds",
		Amount:        3,
	}
	if got != want {
		t.Fatalf("public id transfer input = %+v, want %+v", got, want)
	}
}

// An invalid PIN answer from the server is shown as the PIN error, not the
// raw server message.
func TestWalletPageTransferInvalidPin(t *testing.T) {
	src := newWalletExtraStub()
	src.accounts = []network.Account{{ID: "u2", Name: "bob", Nick: "Bob"}}
	src.transferEr = &network.APIError{Status: 400, Code: "AUTH_INVALID_PIN", Message: "Wrong pin."}
	_, tt := walletExtraTestApp(t, src)

	pumpUntil(t, tt, "wallet ready", func() bool { return tt.HasText(locales.Transfer()) })
	if err := tt.Click(locales.Transfer()); err != nil {
		t.Fatalf("open transfer: %v", err)
	}
	pumpUntil(t, tt, "transfer dialog", func() bool {
		return tt.HasText(locales.SearchAccounts()) && tt.HasText(locales.PaymentPinRequired())
	})
	if err := tt.Click(locales.WalletPublicId()); err != nil {
		t.Fatalf("switch payee mode: %v", err)
	}
	if err := tt.Focus(locales.Payee()); err != nil {
		t.Fatalf("focus payee: %v", err)
	}
	tt.Type("DNW-1")
	if err := tt.Focus(locales.TransferAmount()); err != nil {
		t.Fatalf("focus amount: %v", err)
	}
	tt.Type("1")
	if err := tt.Focus(locales.PaymentPin()); err != nil {
		t.Fatalf("focus pin: %v", err)
	}
	tt.Type("000000")
	if err := tt.Click(locales.CreateTransfer()); err != nil {
		t.Fatalf("submit transfer: %v", err)
	}
	pumpUntil(t, tt, "invalid pin note", func() bool {
		return tt.HasText(locales.InvalidPin()) && tt.HasText(locales.CreateTransfer())
	})
}

// The create-fund dialog posts a raising fund with target, currency, message,
// duration and PIN, and a distributing fund from the amount only.
func TestWalletPageCreateFundFlow(t *testing.T) {
	src := newWalletExtraStub()
	src.createFundOut = network.WalletFundDetail{WalletFund: network.WalletFund{ID: "f-new"}}
	_, tt := walletExtraTestApp(t, src)

	pumpUntil(t, tt, "wallet ready", func() bool {
		return tt.HasText(locales.CreateFund()) && tt.HasText("120.50")
	})
	beforeWalletCalls := src.walletCallCount()

	if err := tt.Click(locales.CreateFund()); err != nil {
		t.Fatalf("open create fund dialog: %v", err)
	}
	pumpUntil(t, tt, "create fund dialog", func() bool {
		return tt.HasText(locales.PersonalMessage()) && tt.HasText(locales.RaisingMode()) &&
			tt.HasText(locales.PaymentPinRequired())
	})

	if err := tt.Click(locales.RaisingMode()); err != nil {
		t.Fatalf("pick raising mode: %v", err)
	}
	pumpUntil(t, tt, "raising hint", func() bool {
		return tt.HasText(locales.RaisingModeHint()) && tt.HasText(locales.TargetAmount())
	})
	if err := tt.Focus(locales.PersonalMessage()); err != nil {
		t.Fatalf("focus message: %v", err)
	}
	tt.Type("Trip")
	if err := tt.Focus(locales.TargetAmount()); err != nil {
		t.Fatalf("focus target: %v", err)
	}
	tt.Type("50")
	if err := tt.Click(locales.Duration7Days()); err != nil {
		t.Fatalf("pick duration: %v", err)
	}
	if err := tt.Focus(locales.PaymentPin()); err != nil {
		t.Fatalf("focus pin: %v", err)
	}
	tt.Type("654321")
	if err := tt.Click(locales.CreateFund()); err != nil {
		t.Fatalf("submit raising fund: %v", err)
	}

	pumpUntil(t, tt, "raising fund created", func() bool {
		return len(src.createdFundsSnapshot()) == 1 && tt.HasText(locales.FundCreatedSuccessfully())
	})
	got := src.createdFundsSnapshot()[0]
	if !got.IsRaising || got.TargetAmount != 50 || got.TotalAmount != 0 ||
		got.Currency != "golds" || got.Message != "Trip" || got.ExpirationHours != 168 ||
		got.PinCode != "654321" || got.IsOpen == nil || !*got.IsOpen {
		t.Fatalf("raising fund input = %+v", got)
	}
	if got.DeadlineAt == nil {
		t.Fatal("raising fund input has no deadline")
	}
	wantDeadline := testNow.Add(168 * time.Hour)
	if diff := got.DeadlineAt.Sub(wantDeadline); diff < -time.Minute || diff > time.Minute {
		t.Fatalf("raising deadline = %v, want about %v", got.DeadlineAt, wantDeadline)
	}
	pumpUntil(t, tt, "wallet refreshed after fund", func() bool {
		return src.walletCallCount() > beforeWalletCalls
	})
	pumpUntil(t, tt, "fund dialog closed", func() bool {
		return !tt.HasText(locales.PersonalMessage())
	})

	// A distributing fund needs only an amount; without a PIN requirement no
	// PIN is sent.
	src.setPin(network.WalletPinStatus{HasPin: false, ValidationRequired: false})
	if err := tt.Click(locales.CreateFund()); err != nil {
		t.Fatalf("reopen create fund dialog: %v", err)
	}
	pumpUntil(t, tt, "create fund dialog again", func() bool {
		return tt.HasText(locales.FundAmount()) && tt.HasText(locales.PersonalMessage())
	})
	if err := tt.Focus(locales.FundAmount()); err != nil {
		t.Fatalf("focus fund amount: %v", err)
	}
	tt.Type("20")
	if err := tt.Click(locales.CreateFund()); err != nil {
		t.Fatalf("submit distributing fund: %v", err)
	}
	pumpUntil(t, tt, "distributing fund created", func() bool {
		return len(src.createdFundsSnapshot()) == 2
	})
	got = src.createdFundsSnapshot()[1]
	if got.IsRaising || got.TotalAmount != 20 || got.AmountOfSplits != 1 ||
		got.Currency != "golds" || got.PinCode != "" || got.Message != "" {
		t.Fatalf("distributing fund input = %+v", got)
	}
}

// The exchange dialog loads the configured rates, previews the converted
// amount, and posts the exchange for the chosen source currency.
func TestWalletPageExchangeFlow(t *testing.T) {
	src := newWalletExtraStub()
	src.options = []network.WalletExchangeOption{
		{SourceCurrency: "points", SourceAmount: 1000, TargetCurrency: "golds", TargetAmount: 1},
		{SourceCurrency: "golds", SourceAmount: 1, TargetCurrency: "points", TargetAmount: 900},
	}
	src.exchangeGo = network.WalletExchangeResponse{
		WalletID: "w1", SourceCurrency: "points", SourceAmount: 2000,
		TargetCurrency: "golds", TargetAmount: 2,
	}
	_, tt := walletExtraTestApp(t, src)

	pumpUntil(t, tt, "wallet ready", func() bool {
		return tt.HasText(locales.WalletExchangeTitle()) && tt.HasText("120.50")
	})
	beforeStats := src.statsQueryCount()

	if err := tt.Click(locales.WalletExchangeTitle()); err != nil {
		t.Fatalf("open exchange dialog: %v", err)
	}
	pumpUntil(t, tt, "exchange dialog", func() bool {
		return tt.HasText(locales.WalletExchangeRate()) && tt.HasText(locales.Amount())
	})
	if err := tt.Focus(locales.Amount()); err != nil {
		t.Fatalf("focus exchange amount: %v", err)
	}
	tt.Type("2000")
	pumpUntil(t, tt, "exchange preview", func() bool {
		return tt.HasText(locales.WalletExchangePreview()) && tt.HasText("2 "+accountQRCurrencyShort("golds"))
	})
	if err := tt.Click(locales.WalletExchangeSubmit()); err != nil {
		t.Fatalf("submit exchange: %v", err)
	}
	pumpUntil(t, tt, "exchange posted", func() bool {
		return len(src.exchangesSnapshot()) == 1
	})
	got := src.exchangesSnapshot()[0]
	if got.Amount != 2000 || got.Currency != "points" {
		t.Fatalf("exchange input = %+v", got)
	}
	wantToast := locales.WalletExchangeSuccess("2000", accountQRCurrencyShort("points"), "2", accountQRCurrencyShort("golds"))
	pumpUntil(t, tt, "exchange toast and refresh", func() bool {
		return tt.HasText(wantToast) && src.statsQueryCount() > beforeStats &&
			!tt.HasText(locales.WalletExchangePreview())
	})

	settleMotion(tt)

	// Picking the other rate switches the source currency.
	if err := tt.Click(locales.WalletExchangeTitle()); err != nil {
		t.Fatalf("reopen exchange dialog: %v", err)
	}
	pumpUntil(t, tt, "exchange dialog again", func() bool {
		return tt.HasText(locales.WalletExchangeRate()) && tt.HasText(locales.Amount())
	})
	otherRate := accountQRCurrencyShort("golds") + " → " + accountQRCurrencyShort("points")
	if err := tt.Click(otherRate); err != nil {
		t.Fatalf("pick golds rate: %v", err)
	}
	pumpUntil(t, tt, "golds rate selected", func() bool {
		return tt.HasText("1 " + accountQRCurrencyShort("golds") + " = 900 " + accountQRCurrencyShort("points"))
	})
	if err := tt.Focus(locales.Amount()); err != nil {
		t.Fatalf("focus exchange amount: %v", err)
	}
	tt.Type("2")
	pumpUntil(t, tt, "golds preview", func() bool {
		return tt.HasText("1800 " + accountQRCurrencyShort("points"))
	})
	if err := tt.Click(locales.Close()); err != nil {
		t.Fatalf("close exchange dialog: %v", err)
	}
	pumpUntil(t, tt, "exchange dialog closed", func() bool {
		return !tt.HasText(locales.WalletExchangePreview())
	})
}

// The funds tab opens a fund's detail dialog: a raising fund contributes and
// reloads, a distributing fund claims, and a rejection shows the server note.
func TestWalletPageFundsDetailActions(t *testing.T) {
	src := newWalletExtraStub()
	src.extendedSource.funds = []network.WalletFund{
		{ID: "f1", Message: "Server fund", Currency: "golds", IsRaising: true, TargetAmount: 100, RaisedAmount: 20, Status: 1},
		{ID: "f2", Message: "Split fund", Currency: "points", TotalAmount: 50, Status: 0},
	}
	deadline := testNow.Add(72 * time.Hour)
	src.funds = map[string]network.WalletFundDetail{
		"f1": {
			WalletFund:     network.WalletFund{ID: "f1", Message: "Server fund", Currency: "golds", IsRaising: true, TargetAmount: 100, RaisedAmount: 20, Status: 1},
			DeadlineAt:     &deadline,
			AmountOfSplits: 10,
			Recipients: []network.WalletFundRecipient{
				{ID: "r1", RecipientAccountID: "u9", Amount: 10, IsReceived: true},
			},
		},
		"f2": {
			WalletFund: network.WalletFund{ID: "f2", Message: "Split fund", Currency: "points", TotalAmount: 50, Status: 0},
			Recipients: []network.WalletFundRecipient{
				{ID: "r2", RecipientAccountID: "u2", Amount: 0, IsReceived: false},
			},
		},
	}
	_, tt := walletExtraTestApp(t, src)

	pumpUntil(t, tt, "wallet ready", func() bool {
		return tt.HasText(locales.WalletFunds()) && tt.HasText("120.50")
	})
	if err := tt.Click(locales.WalletFunds()); err != nil {
		t.Fatalf("open funds tab: %v", err)
	}
	pumpUntil(t, tt, "funds tab", func() bool {
		return tt.HasText("Server fund") && tt.HasText("Split fund")
	})

	// Raising fund: contribute an amount.
	if err := tt.Click("Server fund"); err != nil {
		t.Fatalf("open raising fund: %v", err)
	}
	pumpUntil(t, tt, "raising fund dialog", func() bool {
		return tt.HasText(locales.FundDetails()) &&
			tt.HasText(locales.FundStatusPartial()) &&
			tt.HasText("20 / 100 "+accountQRCurrencyShort("golds")) &&
			tt.HasText(locales.WalletFundContributeAmount()) &&
			tt.HasText(locales.Deadline())
	})
	beforeWalletCalls := src.walletCallCount()
	if err := tt.Focus(locales.WalletFundContributeAmount()); err != nil {
		t.Fatalf("focus contribution: %v", err)
	}
	tt.Type("10")
	if err := tt.Click(locales.WalletFundContribute()); err != nil {
		t.Fatalf("contribute: %v", err)
	}
	pumpUntil(t, tt, "fund contributed", func() bool {
		return tt.HasText(locales.WalletFundContributeSuccess()) &&
			tt.HasText("30 / 100 "+accountQRCurrencyShort("golds")) &&
			len(src.contributionsSnapshot()) == 1 &&
			src.walletCallCount() > beforeWalletCalls
	})
	got := src.contributionsSnapshot()[0]
	if got.fundID != "f1" || got.amount != 10 {
		t.Fatalf("contribution = %+v", got)
	}
	if err := tt.Click(locales.Close()); err != nil {
		t.Fatalf("close fund dialog: %v", err)
	}
	pumpUntil(t, tt, "fund dialog closed", func() bool {
		return !tt.HasText(locales.FundDetails())
	})

	// Distributing fund: claim the share.
	if err := tt.Click("Split fund"); err != nil {
		t.Fatalf("open distributing fund: %v", err)
	}
	pumpUntil(t, tt, "distributing fund dialog", func() bool {
		return tt.HasText(locales.FundDetails()) &&
			tt.HasText("50 "+accountQRCurrencyShort("points")) &&
			tt.HasText(locales.Claim()) &&
			!tt.HasText(locales.WalletFundContribute())
	})
	if err := tt.Click(locales.Claim()); err != nil {
		t.Fatalf("claim fund: %v", err)
	}
	pumpUntil(t, tt, "fund claimed", func() bool {
		received := src.receivedSnapshot()
		return len(received) == 1 && received[0] == "f2" && tt.HasText(locales.FundClaimedSuccessfully())
	})

	// A rejected claim shows the server's message.
	src.lock.Lock()
	src.receiveFundErr = &network.APIError{Status: 400, Message: "you have already received this fund"}
	src.lock.Unlock()
	if err := tt.Click(locales.Claim()); err != nil {
		t.Fatalf("claim fund again: %v", err)
	}
	pumpUntil(t, tt, "claim rejection note", func() bool {
		return tt.HasText("you have already received this fund")
	})
	if err := tt.Click(locales.Close()); err != nil {
		t.Fatalf("close fund dialog: %v", err)
	}
	pumpUntil(t, tt, "fund dialog closed again", func() bool {
		return !tt.HasText(locales.FundDetails())
	})
}

// The invoices tab lists the caller's invoices with status filters; the detail
// dialog shows line items and pays an open invoice, surfacing insufficient
// funds from the server.
func TestWalletPageInvoicesTabAndPay(t *testing.T) {
	src := newWalletExtraStub()
	due := testNow.Add(48 * time.Hour)
	inv1 := network.WalletInvoice{
		ID: "inv1", Reference: "REF-1", Status: "open", Currency: "golds", Amount: 15,
		Description: "Pro plan", Items: []network.WalletInvoiceItem{{Description: "Seat", Amount: 15}},
		AppIdentifier: "app:demo", DueAt: &due, CreatedAt: testNow,
	}
	inv2 := network.WalletInvoice{
		ID: "inv2", Reference: "REF-2", Status: "open", Currency: "points", Amount: 8,
		Description: "Storage pack", CreatedAt: testNow,
	}
	src.invoices = []network.WalletInvoice{inv1, inv2}
	_, tt := walletExtraTestApp(t, src)

	pumpUntil(t, tt, "wallet ready", func() bool {
		return tt.HasText(locales.WalletOrders()) && tt.HasText("120.50")
	})
	if err := tt.Click(locales.WalletOrders()); err != nil {
		t.Fatalf("open orders tab: %v", err)
	}
	pumpUntil(t, tt, "orders subtabs", func() bool {
		return tt.HasText(locales.WalletInvoices())
	})
	if err := tt.Click(locales.WalletInvoices()); err != nil {
		t.Fatalf("open invoices tab: %v", err)
	}
	pumpUntil(t, tt, "invoices tab", func() bool {
		return tt.HasText("Pro plan") && tt.HasText("Storage pack") &&
			tt.HasText("15.00 "+accountQRCurrencyShort("golds"))
	})
	queries := src.invoiceQueriesSnapshot()
	if len(queries) != 1 || queries[0].Status != "" || queries[0].Take != 30 {
		t.Fatalf("initial invoice queries = %+v", queries)
	}

	// Status filter refetches with the selected status.
	if err := tt.Click(locales.WalletInvoiceStatusOpen()); err != nil {
		t.Fatalf("filter open invoices: %v", err)
	}
	pumpUntil(t, tt, "open invoice filter", func() bool {
		queries := src.invoiceQueriesSnapshot()
		return len(queries) >= 2 && queries[len(queries)-1].Status == "open"
	})
	if err := tt.Click(locales.All()); err != nil {
		t.Fatalf("clear invoice filter: %v", err)
	}
	pumpUntil(t, tt, "all invoices filter", func() bool {
		queries := src.invoiceQueriesSnapshot()
		return len(queries) >= 3 && queries[len(queries)-1].Status == "" && tt.HasText("Pro plan")
	})

	// Open the first invoice and pay it.
	if err := tt.Click("Pro plan"); err != nil {
		t.Fatalf("open invoice detail: %v", err)
	}
	pumpUntil(t, tt, "invoice dialog", func() bool {
		return tt.HasText(locales.WalletInvoiceId()) && tt.HasText("inv1") &&
			tt.HasText("REF-1") && tt.HasText(locales.WalletInvoiceItems()) &&
			tt.HasText("Seat") && tt.HasText(locales.WalletInvoicePay())
	})
	paidInv := inv1
	paidInv.Status = "paid"
	src.lock.Lock()
	src.payOut = paidInv
	src.lock.Unlock()
	if err := tt.Click(locales.WalletInvoicePay()); err != nil {
		t.Fatalf("pay invoice: %v", err)
	}
	pumpUntil(t, tt, "invoice paid", func() bool {
		paid := src.paidSnapshot()
		return len(paid) == 1 && paid[0] == "inv1" &&
			tt.HasText(locales.PaymentSuccess()) &&
			tt.HasText(locales.WalletInvoiceStatusPaid()) &&
			!tt.HasText(locales.WalletInvoicePay())
	})
	pumpUntil(t, tt, "invoice list reloaded", func() bool {
		queries := src.invoiceQueriesSnapshot()
		return len(queries) >= 4 && queries[len(queries)-1].Status == ""
	})

	// Insufficient funds blocks payment with the invoice-specific message.
	if err := tt.Click("Storage pack"); err != nil {
		t.Fatalf("open second invoice: %v", err)
	}
	pumpUntil(t, tt, "second invoice dialog", func() bool {
		return tt.HasText("inv2") && tt.HasText(locales.WalletInvoicePay())
	})
	src.lock.Lock()
	src.payErr = &network.APIError{Status: 402, Code: "WALLET_INVOICE_INSUFFICIENT_FUNDS", Message: "Insufficient funds."}
	src.lock.Unlock()
	if err := tt.Click(locales.WalletInvoicePay()); err != nil {
		t.Fatalf("pay second invoice: %v", err)
	}
	pumpUntil(t, tt, "insufficient funds note", func() bool {
		return tt.HasText(locales.WalletInvoiceInsufficientFunds()) && tt.HasText(locales.WalletInvoicePay())
	})
	src.setPayErr(nil)
	paidInv = inv2
	paidInv.Status = "paid"
	src.lock.Lock()
	src.payOut = paidInv
	src.lock.Unlock()
	if err := tt.Click(locales.WalletInvoicePay()); err != nil {
		t.Fatalf("retry second invoice pay: %v", err)
	}
	pumpUntil(t, tt, "second invoice paid", func() bool {
		paid := src.paidSnapshot()
		return len(paid) == 3 && paid[2] == "inv2" &&
			tt.HasText(locales.WalletInvoiceStatusPaid()) &&
			!tt.HasText(locales.WalletInvoicePay())
	})
}
