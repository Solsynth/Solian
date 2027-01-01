package ui

import (
	"context"
	"errors"
	"strings"
	"sync"

	"solian/internal/app/store"
	"solian/internal/network"
)

// errSourceUnavailable is returned by a query whose capability the current
// data source does not implement. Pages gate on the source first, so it
// only shows when the source changed while a view was open.
var errSourceUnavailable = errors.New("data source unavailable")

func newAppQueries(a *App) *store.Queries {
	return store.NewQueries(store.QueryFetchers{
		FetchWallet: func(ctx context.Context) (store.WalletData, error) {
			return a.fetchWallet(ctx)
		},
		FetchTimeline: func(ctx context.Context, mode, cursor string) (network.TimelinePage, error) {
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
	})
}

// fetchWallet fetches the four wallet lists concurrently and fails when any
// of them fails, so a broken tab shows the error boundary instead of a
// misleading empty state.
func (a *App) fetchWallet(ctx context.Context) (store.WalletData, error) {
	ws, ok := a.querySource().(WalletSource)
	if !ok {
		return store.WalletData{}, errSourceUnavailable
	}
	var (
		out  store.WalletData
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
			return store.WalletData{}, err
		}
	}
	return out, nil
}
