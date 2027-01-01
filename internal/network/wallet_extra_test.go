package network

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestClientWalletStats(t *testing.T) {
	var gotQuery string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/stargate/wallets/stats" || r.Method != http.MethodGet {
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
			return
		}
		if r.Header.Get("Authorization") != "Bearer tok" {
			t.Errorf("Authorization = %q", r.Header.Get("Authorization"))
		}
		gotQuery = r.URL.RawQuery
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"period_begin":"2026-12-02T00:00:00Z","period_end":"2027-01-01T00:00:00Z","total_transactions":3,"total_orders":1,"income_categories":{"transfer":12.5},"outgoing_categories":{"order":4},"total_income":12.5,"total_outgoing":4,"sum":8.5}`)
	}))
	defer srv.Close()
	c := NewClient(srv.URL)
	c.SetToken("tok")

	stats, err := c.GetWalletStats(context.Background(), WalletStatsQuery{
		Period:     30,
		WalletIDs:  []string{"w1"},
		Currencies: []string{"points"},
	})
	if err != nil {
		t.Fatalf("GetWalletStats: %v", err)
	}
	if !strings.Contains(gotQuery, "period=30") || !strings.Contains(gotQuery, "wallets=w1") || !strings.Contains(gotQuery, "currencies=points") {
		t.Fatalf("stats query = %q", gotQuery)
	}
	if stats.TotalIncome != 12.5 || stats.TotalOutgoing != 4 || stats.Sum != 8.5 {
		t.Fatalf("stats = %+v", stats)
	}
	if stats.TotalTransactions != 3 || stats.TotalOrders != 1 || stats.IncomeCategories["transfer"] != 12.5 {
		t.Fatalf("stats detail = %+v", stats)
	}
	if stats.PeriodBegin == nil || stats.PeriodEnd == nil {
		t.Fatalf("stats period = %+v", stats)
	}

	// An empty query sends no filters.
	if _, err := c.GetWalletStats(context.Background(), WalletStatsQuery{}); err != nil {
		t.Fatalf("GetWalletStats default: %v", err)
	}
	if gotQuery != "" {
		t.Fatalf("default stats query = %q, want empty", gotQuery)
	}
}

func TestClientExchangeCurrency(t *testing.T) {
	var gotBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/stargate/wallets/exchange" && r.Method == http.MethodGet:
			fmt.Fprint(w, `[{"source_currency":"points","source_amount":1000,"target_currency":"golds","target_amount":1},{"source_currency":"golds","source_amount":1,"target_currency":"points","target_amount":900}]`)
		case r.URL.Path == "/stargate/wallets/exchange" && r.Method == http.MethodPost:
			if r.Header.Get("Authorization") != "Bearer tok" {
				t.Errorf("Authorization = %q", r.Header.Get("Authorization"))
			}
			raw, _ := io.ReadAll(r.Body)
			if err := json.Unmarshal(raw, &gotBody); err != nil {
				t.Errorf("decode exchange body: %v", err)
			}
			fmt.Fprint(w, `{"wallet_id":"w1","source_currency":"points","source_amount":2000,"target_currency":"golds","target_amount":2,"debit_transaction":{"id":"tx-d","amount":2000,"currency":"points","status":2},"credit_transaction":{"id":"tx-c","amount":2,"currency":"golds","status":2}}`)
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	c := NewClient(srv.URL)
	c.SetToken("tok")

	options, err := c.ListExchangeOptions(context.Background())
	if err != nil {
		t.Fatalf("ListExchangeOptions: %v", err)
	}
	if len(options) != 2 || options[0].SourceCurrency != "points" || options[0].SourceAmount != 1000 ||
		options[0].TargetCurrency != "golds" || options[0].TargetAmount != 1 {
		t.Fatalf("options = %+v", options)
	}

	res, err := c.ExchangeCurrency(context.Background(), WalletExchangeInput{
		Amount: 2000, Currency: "points", WalletID: "w1", Remark: "swap",
	})
	if err != nil {
		t.Fatalf("ExchangeCurrency: %v", err)
	}
	if gotBody["currency"] != "points" || gotBody["amount"] != float64(2000) ||
		gotBody["wallet_id"] != "w1" || gotBody["remark"] != "swap" {
		t.Fatalf("exchange body = %v", gotBody)
	}
	if res.WalletID != "w1" || res.SourceAmount != 2000 || res.TargetCurrency != "golds" ||
		res.TargetAmount != 2 || res.DebitTransaction.ID != "tx-d" || res.CreditTransaction.ID != "tx-c" {
		t.Fatalf("exchange response = %+v", res)
	}

	// Omitted optional fields stay off the wire.
	gotBody = nil
	if _, err := c.ExchangeCurrency(context.Background(), WalletExchangeInput{Amount: 1, Currency: "golds"}); err != nil {
		t.Fatalf("ExchangeCurrency minimal: %v", err)
	}
	if _, ok := gotBody["wallet_id"]; ok {
		t.Fatalf("minimal exchange body carries wallet_id: %v", gotBody)
	}
	if _, ok := gotBody["remark"]; ok {
		t.Fatalf("minimal exchange body carries remark: %v", gotBody)
	}
}

func TestClientTransferWallet(t *testing.T) {
	var gotBody map[string]any
	status := http.StatusOK
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/stargate/wallets/transfer" || r.Method != http.MethodPost {
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
			return
		}
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &gotBody)
		w.Header().Set("Content-Type", "application/json")
		if status != http.StatusOK {
			w.WriteHeader(status)
			fmt.Fprint(w, `{"code":"WALLET_TRANSFER_FAILED","message":"Insufficient funds."}`)
			return
		}
		fmt.Fprint(w, `{"id":"tx-2","amount":12.5,"currency":"golds","status":1,"type":1,"remarks":"Coffee","payer_wallet_id":"w1","payee_wallet_id":"w2","created_at":"2027-01-01T00:00:00Z"}`)
	}))
	defer srv.Close()
	c := NewClient(srv.URL)
	c.SetToken("tok")

	tx, err := c.TransferWallet(context.Background(), WalletTransferInput{
		PayeePublicID:       "WALLET123",
		Currency:            "golds",
		Amount:              12.5,
		Remark:              "Coffee",
		PinCode:             "123456",
		Freeze:              true,
		RequireConfirmation: true,
	})
	if err != nil {
		t.Fatalf("TransferWallet: %v", err)
	}
	if tx.ID != "tx-2" || tx.Amount != 12.5 || tx.Status != 1 || tx.Remarks != "Coffee" {
		t.Fatalf("transaction = %+v", tx)
	}
	if gotBody["payee_public_id"] != "WALLET123" || gotBody["currency"] != "golds" ||
		gotBody["amount"] != 12.5 || gotBody["remark"] != "Coffee" ||
		gotBody["pin_code"] != "123456" || gotBody["freeze"] != true ||
		gotBody["require_confirmation"] != true {
		t.Fatalf("transfer body = %v", gotBody)
	}
	for _, absent := range []string{"payer_wallet_id", "payee_account_id", "payee_wallet_id", "transfer_request_id"} {
		if _, ok := gotBody[absent]; ok {
			t.Fatalf("minimal transfer body carries %s: %v", absent, gotBody)
		}
	}

	// A server-side rejection surfaces as an APIError with its code and body.
	status = http.StatusBadRequest
	_, err = c.TransferWallet(context.Background(), WalletTransferInput{
		PayeeAccountID: "u2", Currency: "golds", Amount: 1,
	})
	apiErr, ok := err.(*APIError)
	if !ok || apiErr.Status != http.StatusBadRequest || apiErr.Code != "WALLET_TRANSFER_FAILED" || apiErr.Message != "Insufficient funds." {
		t.Fatalf("transfer error = %#v", err)
	}
}

func TestClientWalletFunds(t *testing.T) {
	var fundBody map[string]any
	var contributeBody map[string]any
	var paths []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.Method+" "+r.URL.Path)
		w.Header().Set("Content-Type", "application/json")
		raw, _ := io.ReadAll(r.Body)
		switch {
		case r.URL.Path == "/stargate/wallets/funds" && r.Method == http.MethodPost:
			_ = json.Unmarshal(raw, &fundBody)
			fmt.Fprint(w, `{"id":"f1","currency":"golds","total_amount":0,"remaining_amount":100,"status":0,"is_raising":true,"is_open":true,"target_amount":100,"message":"Trip","contribution_type":1,"contribution_amount":10,"deadline_at":"2027-01-08T00:00:00Z","expired_at":"2027-01-08T00:00:00Z","recipients":[],"created_at":"2027-01-01T00:00:00Z"}`)
		case r.URL.Path == "/stargate/wallets/funds/f1" && r.Method == http.MethodGet:
			fmt.Fprint(w, `{"id":"f1","currency":"golds","total_amount":50,"remaining_amount":50,"status":1,"is_open":false,"expired_at":"2027-01-08T00:00:00Z","recipients":[{"id":"r1","fund_id":"f1","recipient_account_id":"u2","amount":50,"is_received":true,"received_at":"2027-01-02T00:00:00Z"}],"created_at":"2027-01-01T00:00:00Z"}`)
		case r.URL.Path == "/stargate/wallets/funds/f1/receive" && r.Method == http.MethodPost:
			fmt.Fprint(w, `{"id":"tx-r","amount":50,"currency":"golds","status":2,"type":0}`)
		case r.URL.Path == "/stargate/wallets/funds/f1/contribute" && r.Method == http.MethodPost:
			_ = json.Unmarshal(raw, &contributeBody)
			fmt.Fprint(w, `{"id":"tx-a","amount":10,"currency":"golds","status":2,"type":0}`)
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	c := NewClient(srv.URL)
	c.SetToken("tok")

	deadline := time.Date(2027, 1, 8, 0, 0, 0, 0, time.UTC)
	open := true
	fund, err := c.CreateFund(context.Background(), CreateFundInput{
		Currency:           "golds",
		IsRaising:          true,
		TargetAmount:       100,
		Message:            "Trip",
		ExpirationHours:    168,
		PinCode:            "123456",
		ContributionType:   1,
		ContributionAmount: 10,
		IsOpen:             &open,
		DeadlineAt:         &deadline,
		AmountOfSplits:     5,
	})
	if err != nil {
		t.Fatalf("CreateFund: %v", err)
	}
	if fund.ID != "f1" || !fund.IsRaising || fund.TargetAmount != 100 || fund.ContributionAmount != 10 ||
		fund.DeadlineAt == nil || !fund.DeadlineAt.Equal(deadline) || fund.Message != "Trip" {
		t.Fatalf("fund = %+v", fund)
	}
	if fundBody["currency"] != "golds" || fundBody["is_raising"] != true || fundBody["target_amount"] != float64(100) ||
		fundBody["message"] != "Trip" || fundBody["pin_code"] != "123456" ||
		fundBody["expiration_hours"] != float64(168) || fundBody["is_open"] != true ||
		fundBody["amount_of_splits"] != float64(5) || fundBody["contribution_type"] != float64(1) ||
		fundBody["contribution_amount"] != float64(10) || fundBody["deadline_at"] != "2027-01-08T00:00:00Z" {
		t.Fatalf("create fund body = %v", fundBody)
	}
	if recipients, ok := fundBody["recipient_account_ids"].([]any); !ok || len(recipients) != 0 {
		t.Fatalf("create fund recipients = %v", fundBody["recipient_account_ids"])
	}

	detail, err := c.GetWalletFund(context.Background(), "f1")
	if err != nil {
		t.Fatalf("GetWalletFund: %v", err)
	}
	if detail.ID != "f1" || detail.Status != 1 || detail.IsOpen || len(detail.Recipients) != 1 ||
		detail.Recipients[0].RecipientAccountID != "u2" || !detail.Recipients[0].IsReceived ||
		detail.Recipients[0].Amount != 50 {
		t.Fatalf("fund detail = %+v", detail)
	}

	received, err := c.ReceiveFund(context.Background(), "f1")
	if err != nil || received.ID != "tx-r" || received.Amount != 50 {
		t.Fatalf("ReceiveFund = %+v, %v", received, err)
	}
	contributed, err := c.ContributeFund(context.Background(), "f1", 10)
	if err != nil || contributed.ID != "tx-a" {
		t.Fatalf("ContributeFund = %+v, %v", contributed, err)
	}
	if contributeBody["amount"] != float64(10) {
		t.Fatalf("contribute body = %v", contributeBody)
	}
	wantPaths := []string{
		"POST /stargate/wallets/funds",
		"GET /stargate/wallets/funds/f1",
		"POST /stargate/wallets/funds/f1/receive",
		"POST /stargate/wallets/funds/f1/contribute",
	}
	if strings.Join(paths, ",") != strings.Join(wantPaths, ",") {
		t.Fatalf("paths = %v, want %v", paths, wantPaths)
	}
}

func TestClientInvoices(t *testing.T) {
	var listQuery string
	payStatus := http.StatusOK
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/stargate/invoices/mine" && r.Method == http.MethodGet:
			listQuery = r.URL.RawQuery
			w.Header().Set("X-Total", "2")
			fmt.Fprint(w, `[{"id":"inv1","reference":"REF-1","status":"open","currency":"golds","amount":15,"description":"Pro plan","items":[{"description":"Seat","amount":15}],"app_id":"app1","app_identifier":"app:demo","auto_charge":false,"due_at":"2027-01-10T00:00:00Z","created_at":"2027-01-01T00:00:00Z"}]`)
		case r.URL.Path == "/stargate/invoices/mine/inv1" && r.Method == http.MethodGet:
			fmt.Fprint(w, `{"id":"inv1","reference":"REF-1","status":"open","currency":"golds","amount":15,"description":"Pro plan","items":[{"description":"Seat","amount":15}],"app_identifier":"app:demo","created_at":"2027-01-01T00:00:00Z"}`)
		case r.URL.Path == "/stargate/invoices/mine/inv1/pay" && r.Method == http.MethodPost:
			if payStatus != http.StatusOK {
				w.WriteHeader(payStatus)
				fmt.Fprint(w, `{"code":"WALLET_INVOICE_INSUFFICIENT_FUNDS","message":"Insufficient funds."}`)
				return
			}
			fmt.Fprint(w, `{"id":"inv1","reference":"REF-1","status":"paid","currency":"golds","amount":15,"description":"Pro plan","items":[{"description":"Seat","amount":15}],"created_at":"2027-01-01T00:00:00Z"}`)
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	c := NewClient(srv.URL)
	c.SetToken("tok")

	page, err := c.ListInvoices(context.Background(), InvoiceQuery{Status: "open", Currency: "golds", Offset: 0, Take: 10})
	if err != nil {
		t.Fatalf("ListInvoices: %v", err)
	}
	if !strings.Contains(listQuery, "status=open") || !strings.Contains(listQuery, "currency=golds") ||
		!strings.Contains(listQuery, "offset=0") || !strings.Contains(listQuery, "take=10") {
		t.Fatalf("invoice query = %q", listQuery)
	}
	if page.Total != 2 || len(page.Invoices) != 1 {
		t.Fatalf("invoice page = %+v", page)
	}
	inv := page.Invoices[0]
	if inv.ID != "inv1" || inv.Reference != "REF-1" || inv.Status != "open" || inv.Amount != 15 ||
		inv.Currency != "golds" || inv.Description != "Pro plan" || len(inv.Items) != 1 ||
		inv.Items[0].Description != "Seat" || inv.Items[0].Amount != 15 || inv.DueAt == nil ||
		inv.AppIdentifier != "app:demo" {
		t.Fatalf("invoice = %+v", inv)
	}

	one, err := c.GetInvoice(context.Background(), "inv1")
	if err != nil || one.ID != "inv1" || one.Amount != 15 {
		t.Fatalf("GetInvoice = %+v, %v", one, err)
	}
	paid, err := c.PayInvoice(context.Background(), "inv1")
	if err != nil || paid.Status != "paid" {
		t.Fatalf("PayInvoice = %+v, %v", paid, err)
	}

	payStatus = http.StatusPaymentRequired
	_, err = c.PayInvoice(context.Background(), "inv1")
	apiErr, ok := err.(*APIError)
	if !ok || apiErr.Status != http.StatusPaymentRequired || apiErr.Code != "WALLET_INVOICE_INSUFFICIENT_FUNDS" {
		t.Fatalf("PayInvoice insufficient error = %#v", err)
	}

	// An empty status filter leaves status off the query.
	if _, err := c.ListInvoices(context.Background(), InvoiceQuery{}); err != nil {
		t.Fatalf("ListInvoices default: %v", err)
	}
	if strings.Contains(listQuery, "status=") || !strings.Contains(listQuery, "take=20") {
		t.Fatalf("default invoice query = %q", listQuery)
	}
}
