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

type walletFlakySource struct {
	*extendedSource
	mu          sync.Mutex
	walletCalls int
	txErr       error
}

func (s *walletFlakySource) ListWallets(ctx context.Context) ([]network.Wallet, error) {
	s.mu.Lock()
	s.walletCalls++
	s.mu.Unlock()
	return s.extendedSource.ListWallets(ctx)
}

func (s *walletFlakySource) ListTransactions(ctx context.Context, offset, take int) ([]network.Transaction, error) {
	s.mu.Lock()
	err := s.txErr
	s.mu.Unlock()
	if err != nil {
		return nil, err
	}
	return s.extendedSource.ListTransactions(ctx, offset, take)
}

func (s *walletFlakySource) calls() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.walletCalls
}

func (s *walletFlakySource) setTxErr(err error) {
	s.mu.Lock()
	s.txErr = err
	s.mu.Unlock()
}

// A failed wallet tab shows the error boundary with a retry instead of an
// empty list, and a loaded wallet is served from the query cache when the
// page is opened again.
func TestWalletQueryErrorBoundaryRetryAndCache(t *testing.T) {
	now := testNow
	src := &walletFlakySource{
		extendedSource: &extendedSource{
			fakeSource: &fakeSource{},
			wallets: []network.Wallet{{
				ID:        "w1",
				Name:      "Main Wallet",
				IsPrimary: true,
				Pockets: []network.WalletPocket{
					{Currency: "points", Amount: 120.5},
					{Currency: "golds", Amount: 5.0},
				},
			}},
			txs: []network.Transaction{{
				ID:        "tx-1",
				Amount:    12.5,
				Currency:  "points",
				Status:    2,
				Remarks:   "Coffee reward",
				CreatedAt: now.Add(-10 * time.Minute),
			}},
		},
	}
	src.setTxErr(&network.APIError{Status: 404, Message: "transactions unavailable"})

	app := NewApp(src, network.DefaultServer)
	tt := ui.NewTesterWith(app.View, 1280, 800, ui.TesterOptions{Now: now})
	defer tt.Close()
	app.replaceRoute(pathWallet)
	pumpUntil(t, tt, "wallet error boundary", func() bool {
		return tt.HasText("transactions unavailable") && tt.HasText(locales.Retry())
	})
	if tt.HasText(locales.WalletEmptyTransactions()) {
		t.Fatalf("failed wallet fetch rendered the empty state: %q", tt.Texts())
	}

	// Retry after the API recovers loads the wallet through the same entry.
	src.setTxErr(nil)
	if err := tt.Click(locales.Retry()); err != nil {
		t.Fatalf("retry wallet: %v", err)
	}
	pumpUntil(t, tt, "wallet after retry", func() bool {
		return tt.HasText("120.50") && tt.HasText(accountQRCurrencyShort("points")) && tt.HasText("Coffee reward")
	})
	wantCalls := src.calls()

	// Leaving and re-entering within the stale time serves the cache: no
	// second wallet request and the balance is there on the first frame.
	app.replaceRoute(pathDashboard)
	tt.Frame()
	app.replaceRoute(pathWallet)
	pumpUntil(t, tt, "wallet from cache", func() bool {
		return tt.HasText("120.50") && tt.HasText(accountQRCurrencyShort("points")) && tt.HasText("Coffee reward")
	})
	if got := src.calls(); got != wantCalls {
		t.Fatalf("wallet requests after reopening = %d, want %d cached", got, wantCalls)
	}
}
