package ui

import (
	"testing"

	"solian/internal/network"
	"solian/locales"
)

func TestWalletNavigationFromAccountPages(t *testing.T) {
	src := &extendedSource{
		fakeSource: &fakeSource{},
		wallets: []network.Wallet{{
			ID: "w1", Name: "Main",
			Pockets: []network.WalletPocket{{Currency: "points", Amount: 120.5}},
		}},
		txs: []network.Transaction{{
			ID: "tx-1", Type: 0, Status: 2, Amount: 12, Currency: "points", Remarks: "Coffee reward",
		}},
	}
	app, tt := newTestApp(src, 1510, 949)
	defer tt.Close()
	app.applyToken("tok", "", false)

	for _, start := range []string{pathAccountHub, pathAccountSettings, pathAccountQR} {
		app.replaceRoute(start)
		pumpUntil(t, tt, "account page "+start, func() bool {
			return app.nav.Router.Path() == start && !tt.HasText(locales.PageNotFound())
		})
		app.openWallet()
		pumpUntil(t, tt, "wallet page from "+start, func() bool {
			return app.nav.Router.Path() == pathWallet &&
				tt.HasText(locales.WalletTransactions()) &&
				tt.HasText("Coffee reward") &&
				!tt.HasText(locales.PageNotFound())
		})
		settleMotion(tt)
	}
}
