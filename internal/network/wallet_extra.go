package network

import (
	"context"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// WalletStats is Solian's wallet statistics projection: the income and
// outgoing totals of the caller's wallets over a period, grouped by the
// transaction type that produced them ("system", "transfer", "order").
type WalletStats struct {
	PeriodBegin        *time.Time         `json:"period_begin"`
	PeriodEnd          *time.Time         `json:"period_end"`
	TotalTransactions  int                `json:"total_transactions"`
	TotalOrders        int                `json:"total_orders"`
	IncomeCategories   map[string]float64 `json:"income_categories"`
	OutgoingCategories map[string]float64 `json:"outgoing_categories"`
	TotalIncome        float64            `json:"total_income"`
	TotalOutgoing      float64            `json:"total_outgoing"`
	Sum                float64            `json:"sum"`
}

// WalletStatsQuery selects the window and filters of GET
// /stargate/wallets/stats. An empty WalletIDs resolves the account's primary
// wallet; an empty Currencies falls back to points on the server.
type WalletStatsQuery struct {
	Period     int
	WalletIDs  []string
	Currencies []string
}

// GetWalletStats fetches the caller's wallet statistics.
func (c *Client) GetWalletStats(ctx context.Context, q WalletStatsQuery) (WalletStats, error) {
	params := url.Values{}
	if q.Period > 0 {
		params.Set("period", strconv.Itoa(q.Period))
	}
	for _, id := range q.WalletIDs {
		if id = strings.TrimSpace(id); id != "" {
			params.Add("wallets", id)
		}
	}
	for _, currency := range q.Currencies {
		if currency = strings.TrimSpace(currency); currency != "" {
			params.Add("currencies", currency)
		}
	}
	var stats WalletStats
	if _, err := c.getJSON(ctx, "/stargate/wallets/stats", params, &stats); err != nil {
		return WalletStats{}, err
	}
	return stats, nil
}

// WalletExchangeOption is one configured currency exchange rate:
// SourceAmount of SourceCurrency buys TargetAmount of TargetCurrency.
type WalletExchangeOption struct {
	SourceCurrency string  `json:"source_currency"`
	SourceAmount   float64 `json:"source_amount"`
	TargetCurrency string  `json:"target_currency"`
	TargetAmount   float64 `json:"target_amount"`
}

// ListExchangeOptions fetches the configured currency exchanges (anonymous).
func (c *Client) ListExchangeOptions(ctx context.Context) ([]WalletExchangeOption, error) {
	var options []WalletExchangeOption
	if _, err := c.getJSON(ctx, "/stargate/wallets/exchange", nil, &options); err != nil {
		return nil, err
	}
	return options, nil
}

// WalletExchangeInput is the body of POST /stargate/wallets/exchange. Currency
// is the source currency; the server converts it at the first rate whose
// source matches.
type WalletExchangeInput struct {
	Amount   float64
	Currency string
	WalletID string
	Remark   string
}

// WalletExchangeResponse is the pair of ledger entries an exchange posts.
type WalletExchangeResponse struct {
	WalletID          string      `json:"wallet_id"`
	SourceCurrency    string      `json:"source_currency"`
	SourceAmount      float64     `json:"source_amount"`
	TargetCurrency    string      `json:"target_currency"`
	TargetAmount      float64     `json:"target_amount"`
	DebitTransaction  Transaction `json:"debit_transaction"`
	CreditTransaction Transaction `json:"credit_transaction"`
}

// ExchangeCurrency converts the caller's currency at the configured rate.
func (c *Client) ExchangeCurrency(ctx context.Context, in WalletExchangeInput) (WalletExchangeResponse, error) {
	body := map[string]any{
		"amount":   in.Amount,
		"currency": strings.TrimSpace(in.Currency),
	}
	if walletID := strings.TrimSpace(in.WalletID); walletID != "" {
		body["wallet_id"] = walletID
	}
	if remark := strings.TrimSpace(in.Remark); remark != "" {
		body["remark"] = remark
	}
	var out WalletExchangeResponse
	if err := c.postJSON(ctx, "/stargate/wallets/exchange", body, &out); err != nil {
		return WalletExchangeResponse{}, err
	}
	return out, nil
}

// WalletTransferInput is the body of POST /stargate/wallets/transfer. The
// payee is named by PayeeAccountID, PayeeWalletID, PayeePublicID, or an active
// TransferRequestID (which supplies the locked payee and amount). The payer
// defaults to the account's primary wallet when PayerWalletID is empty.
type WalletTransferInput struct {
	PayerWalletID       string
	PayeeAccountID      string
	PayeeWalletID       string
	PayeePublicID       string
	TransferRequestID   string
	Currency            string
	Amount              float64
	Remark              string
	PinCode             string
	Freeze              bool
	RequireConfirmation bool
}

// TransferWallet moves funds between wallets and returns the ledger entry.
func (c *Client) TransferWallet(ctx context.Context, in WalletTransferInput) (Transaction, error) {
	body := map[string]any{
		"amount":               in.Amount,
		"currency":             strings.TrimSpace(in.Currency),
		"freeze":               in.Freeze,
		"require_confirmation": in.RequireConfirmation,
	}
	set := func(key, value string) {
		if v := strings.TrimSpace(value); v != "" {
			body[key] = v
		}
	}
	set("payer_wallet_id", in.PayerWalletID)
	set("payee_account_id", in.PayeeAccountID)
	set("payee_wallet_id", in.PayeeWalletID)
	set("payee_public_id", in.PayeePublicID)
	set("transfer_request_id", in.TransferRequestID)
	set("remark", in.Remark)
	set("pin_code", in.PinCode)
	var tx Transaction
	if err := c.postJSON(ctx, "/stargate/wallets/transfer", body, &tx); err != nil {
		return Transaction{}, err
	}
	return tx, nil
}

// WalletFundRecipient is one recipient row of a fund: the account entitled to
// a share and whether that share has been paid out.
type WalletFundRecipient struct {
	ID                 string     `json:"id"`
	FundID             string     `json:"fund_id"`
	RecipientAccountID string     `json:"recipient_account_id"`
	Amount             float64    `json:"amount"`
	IsReceived         bool       `json:"is_received"`
	ReceivedAt         *time.Time `json:"received_at"`
}

// WalletFundDetail is the full wire shape of a wallet fund: the fields the
// wallet list carries plus the split settings, deadline, and recipients.
type WalletFundDetail struct {
	WalletFund
	AmountOfSplits     int                   `json:"amount_of_splits"`
	SplitType          int                   `json:"split_type"`
	IsOpen             bool                  `json:"is_open"`
	ContributionType   int                   `json:"contribution_type"`
	ContributionAmount float64               `json:"contribution_amount"`
	DeadlineAt         *time.Time            `json:"deadline_at"`
	CreatorAccountID   string                `json:"creator_account_id"`
	Recipients         []WalletFundRecipient `json:"recipients"`
	ExpiredAt          *time.Time            `json:"expired_at"`
}

// CreateFundInput is the body of POST /stargate/wallets/funds. IsRaising picks
// the raising-fund shape (TargetAmount, ContributionType, ContributionAmount,
// IsOpen, DeadlineAt); otherwise the distributing shape escrowed from
// TotalAmount with AmountOfSplits shares split by SplitType (0 even, 1 random).
type CreateFundInput struct {
	Currency            string
	TotalAmount         float64
	AmountOfSplits      int
	SplitType           int
	Message             string
	ExpirationHours     int
	PinCode             string
	IsRaising           bool
	TargetAmount        float64
	ContributionType    int
	ContributionAmount  float64
	IsOpen              *bool
	DeadlineAt          *time.Time
	RecipientAccountIDs []string
}

// CreateFund creates a fund and returns it with its recipients.
func (c *Client) CreateFund(ctx context.Context, in CreateFundInput) (WalletFundDetail, error) {
	recipients := in.RecipientAccountIDs
	if recipients == nil {
		recipients = []string{}
	}
	body := map[string]any{
		"currency":              strings.TrimSpace(in.Currency),
		"total_amount":          in.TotalAmount,
		"amount_of_splits":      in.AmountOfSplits,
		"split_type":            in.SplitType,
		"recipient_account_ids": recipients,
		"is_raising":            in.IsRaising,
		"target_amount":         in.TargetAmount,
		"contribution_type":     in.ContributionType,
		"contribution_amount":   in.ContributionAmount,
	}
	if msg := strings.TrimSpace(in.Message); msg != "" {
		body["message"] = msg
	}
	if in.ExpirationHours > 0 {
		body["expiration_hours"] = in.ExpirationHours
	}
	if pin := strings.TrimSpace(in.PinCode); pin != "" {
		body["pin_code"] = pin
	}
	if in.IsOpen != nil {
		body["is_open"] = *in.IsOpen
	}
	if in.DeadlineAt != nil {
		body["deadline_at"] = in.DeadlineAt.UTC().Format(time.RFC3339)
	}
	var out WalletFundDetail
	if err := c.postJSON(ctx, "/stargate/wallets/funds", body, &out); err != nil {
		return WalletFundDetail{}, err
	}
	return out, nil
}

// GetWalletFund fetches one fund with its recipients (anonymous).
func (c *Client) GetWalletFund(ctx context.Context, id string) (WalletFundDetail, error) {
	var out WalletFundDetail
	if _, err := c.getJSON(ctx, "/stargate/wallets/funds/"+url.PathEscape(strings.TrimSpace(id)), nil, &out); err != nil {
		return WalletFundDetail{}, err
	}
	return out, nil
}

// ReceiveFund claims the caller's share of a fund, returning the credit.
func (c *Client) ReceiveFund(ctx context.Context, fundID string) (Transaction, error) {
	var tx Transaction
	if err := c.postJSON(ctx, "/stargate/wallets/funds/"+url.PathEscape(strings.TrimSpace(fundID))+"/receive", nil, &tx); err != nil {
		return Transaction{}, err
	}
	return tx, nil
}

// ContributeFund pays amount into a raising fund, returning the contribution
// ledger entry.
func (c *Client) ContributeFund(ctx context.Context, fundID string, amount float64) (Transaction, error) {
	var tx Transaction
	body := map[string]any{"amount": amount}
	if err := c.postJSON(ctx, "/stargate/wallets/funds/"+url.PathEscape(strings.TrimSpace(fundID))+"/contribute", body, &tx); err != nil {
		return Transaction{}, err
	}
	return tx, nil
}

// WalletInvoiceItem is one invoice line.
type WalletInvoiceItem struct {
	Description string  `json:"description"`
	Amount      float64 `json:"amount"`
}

// WalletInvoice is a queued invoice addressed to the signed-in account.
// Status is "open", "paid", "void" or "refunded"; PaymentError is set when
// an automatic charge failed.
type WalletInvoice struct {
	ID            string              `json:"id"`
	Reference     string              `json:"reference"`
	Status        string              `json:"status"`
	Currency      string              `json:"currency"`
	Amount        float64             `json:"amount"`
	Description   string              `json:"description"`
	Items         []WalletInvoiceItem `json:"items"`
	AppID         string              `json:"app_id"`
	AppIdentifier string              `json:"app_identifier"`
	PayerWalletID string              `json:"payer_wallet_id"`
	PayeeWalletID string              `json:"payee_wallet_id"`
	TransactionID *string             `json:"transaction_id"`
	AutoCharge    bool                `json:"auto_charge"`
	DueAt         *time.Time          `json:"due_at"`
	CreatedAt     time.Time           `json:"created_at"`
	UpdatedAt     time.Time           `json:"updated_at"`
	PaymentError  string              `json:"payment_error,omitempty"`
}

// InvoiceQuery selects one page of GET /stargate/invoices/mine.
type InvoiceQuery struct {
	Status   string
	Currency string
	Offset   int
	Take     int
}

// InvoicePage is one page of the caller's invoices and the server's X-Total.
type InvoicePage struct {
	Invoices []WalletInvoice
	Total    int
}

// ListInvoices fetches the invoices addressed to the signed-in account.
func (c *Client) ListInvoices(ctx context.Context, q InvoiceQuery) (InvoicePage, error) {
	take := q.Take
	if take <= 0 {
		take = 20
	}
	params := url.Values{}
	params.Set("offset", strconv.Itoa(max(q.Offset, 0)))
	params.Set("take", strconv.Itoa(take))
	if status := strings.TrimSpace(q.Status); status != "" {
		params.Set("status", status)
	}
	if currency := strings.TrimSpace(q.Currency); currency != "" {
		params.Set("currency", currency)
	}
	var invoices []WalletInvoice
	total, err := c.getJSON(ctx, "/stargate/invoices/mine", params, &invoices)
	if err != nil {
		return InvoicePage{}, err
	}
	return InvoicePage{Invoices: invoices, Total: total}, nil
}

// GetInvoice fetches one invoice addressed to the signed-in account.
func (c *Client) GetInvoice(ctx context.Context, id string) (WalletInvoice, error) {
	var out WalletInvoice
	if _, err := c.getJSON(ctx, "/stargate/invoices/mine/"+url.PathEscape(strings.TrimSpace(id)), nil, &out); err != nil {
		return WalletInvoice{}, err
	}
	return out, nil
}

// PayInvoice pays an open invoice from the account's wallet. It answers 402
// WALLET_INVOICE_INSUFFICIENT_FUNDS when the balance is too low.
func (c *Client) PayInvoice(ctx context.Context, id string) (WalletInvoice, error) {
	var out WalletInvoice
	if err := c.postJSON(ctx, "/stargate/invoices/mine/"+url.PathEscape(strings.TrimSpace(id))+"/pay", nil, &out); err != nil {
		return WalletInvoice{}, err
	}
	return out, nil
}
