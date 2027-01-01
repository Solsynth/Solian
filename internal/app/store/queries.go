package store

import (
	"context"
	"log"
	"os"
	"time"

	"solian/internal/network"

	"src.solsynth.dev/islandui/iuf/ui"
)

// WalletData is the wallet screen's one cache entry: balances, transactions,
// funds and orders fetched together so the page has a single Loading and one
// Errored with a retry that refetches all of them.
type WalletData struct {
	Wallets []network.Wallet
	Txs     []network.Transaction
	Funds   []network.WalletFund
	Orders  []network.WalletOrder
}

// Queries holds the app's shared data cache and the typed queries on it. One
// cache per app: values outlive a page, are shared by every view of the same
// key, and are cleared when the session or server changes.
type Queries struct {
	Cache    *ui.QueryCache
	Wallet   *ui.Query[struct{}, WalletData]
	Timeline *ui.InfiniteQuery[string, string, network.TimelinePage]
}

// QueryFetchers supplies the data callbacks the store queries call.
type QueryFetchers struct {
	FetchWallet   func(ctx context.Context) (WalletData, error)
	FetchTimeline func(ctx context.Context, mode, cursor string) (network.TimelinePage, error)
}

// NewQueries builds the shared query cache and its typed timeline and wallet
// queries.
func NewQueries(fetchers QueryFetchers) *Queries {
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
	q := &Queries{Cache: cache}
	q.Wallet = ui.NewQuery(cache, ui.QueryOptions[struct{}, WalletData]{
		Name: "wallet",
		Fetch: func(ctx context.Context, _ struct{}) (WalletData, error) {
			return fetchers.FetchWallet(ctx)
		},
	})
	q.Timeline = ui.NewInfiniteQuery(cache, ui.InfiniteQueryOptions[string, string, network.TimelinePage]{
		Name:      "timeline",
		StaleTime: ui.NeverStale, // Explore refreshes on pull/keyboard, not on route entry
		Fetch: func(ctx context.Context, mode, cursor string) (network.TimelinePage, error) {
			return fetchers.FetchTimeline(ctx, mode, cursor)
		},
		Next: func(page network.TimelinePage) (string, bool) {
			return page.NextCursor, page.NextCursor != ""
		},
	})
	return q
}
