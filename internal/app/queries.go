package app

import (
	"context"
	"errors"
	"log"
	"os"
	"strings"
	"sync"
	"time"

	"solian/internal/network"

	"src.solsynth.dev/islandui/iuf/ui"
)

// errSourceUnavailable is returned by a query whose capability the current
// data source does not implement. Pages gate on the source first, so it
// only shows when the source changed while a view was open.
var errSourceUnavailable = errors.New("data source unavailable")

// walletData is the wallet screen's one cache entry: balances, transactions,
// funds and orders fetched together so the page has a single Loading and one
// Errored with a retry that refetches all of them.
type walletData struct {
	Wallets []network.Wallet
	Txs     []network.Transaction
	Funds   []network.WalletFund
	Orders  []network.WalletOrder
}

// appQueries holds the app's shared data cache and the typed queries on it.
// One cache per App: values outlive a page, are shared by every view of the
// same key, and are cleared when the session or server changes.
type appQueries struct {
	cache    *ui.QueryCache
	wallet   *ui.Query[struct{}, walletData]
	timeline *ui.InfiniteQuery[string, string, network.TimelinePage]
}

func newAppQueries(a *App) *appQueries {
	cfg := ui.QueryCacheConfig{
		StaleTime:  30 * time.Second,
		GC:         5 * time.Minute,
		Retry:      2,
		RetryDelay: 250 * time.Millisecond,
		Retryable:  network.Temporary,
	}
	if os.Getenv("SOLIAN_QUERY_LOG") != "" {
		cfg.Log = func(ev ui.QueryEvent) {
			if ev.Err != nil {
				log.Printf("query %s %s: %v", ev.Kind, ev.Key, ev.Err)
			} else {
				log.Printf("query %s %s", ev.Kind, ev.Key)
			}
		}
	}
	cache := ui.NewQueryCache(cfg)
	q := &appQueries{cache: cache}
	q.wallet = ui.NewQuery(cache, ui.QueryOptions[struct{}, walletData]{
		Name: "wallet",
		Fetch: func(ctx context.Context, _ struct{}) (walletData, error) {
			return a.fetchWallet(ctx)
		},
	})
	q.timeline = ui.NewInfiniteQuery(cache, ui.InfiniteQueryOptions[string, string, network.TimelinePage]{
		Name:      "timeline",
		StaleTime: ui.NeverStale, // Explore refreshes on pull/keyboard, not on route entry
		Fetch: func(ctx context.Context, mode, cursor string) (network.TimelinePage, error) {
			ts, ok := a.querySource().(TimelineSource)
			if !ok {
				return network.TimelinePage{}, errSourceUnavailable
			}
			p := a.Preferences()
			aggressive := p.ExploreAggressive
			var exclude []string
			for _, eventType := range strings.Split(p.ExploreExcludedEvents, ",") {
				if eventType = strings.TrimSpace(eventType); eventType != "" {
					exclude = append(exclude, eventType)
				}
			}
			return ts.ListTimeline(ctx, network.TimelineQuery{
				Cursor:        cursor,
				Take:          pageSize,
				Mode:          network.TimelineMode(mode),
				Aggressive:    &aggressive,
				ExcludeEvents: exclude,
			})
		},
		Next: func(page network.TimelinePage) (string, bool) {
			return page.NextCursor, page.NextCursor != ""
		},
	})
	return q
}

// fetchWallet fetches the four wallet lists concurrently and fails when any
// of them fails, so a broken tab shows the error boundary instead of a
// misleading empty state.
func (a *App) fetchWallet(ctx context.Context) (walletData, error) {
	ws, ok := a.querySource().(WalletSource)
	if !ok {
		return walletData{}, errSourceUnavailable
	}
	var (
		out  walletData
		wg   sync.WaitGroup
		errs [4]error
	)
	wg.Add(4)
	go func() {
		defer wg.Done()
		out.Wallets, errs[0] = ws.ListWallets(ctx)
	}()
	go func() {
		defer wg.Done()
		out.Txs, errs[1] = ws.ListTransactions(ctx, 0, 30)
	}()
	go func() {
		defer wg.Done()
		out.Funds, errs[2] = ws.ListWalletFunds(ctx, 0, 20)
	}()
	go func() {
		defer wg.Done()
		out.Orders, errs[3] = ws.ListWalletOrders(ctx, 0, 20)
	}()
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			return walletData{}, err
		}
	}
	return out, nil
}
