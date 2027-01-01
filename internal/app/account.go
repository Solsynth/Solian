package app

import (
	"context"

	"solian/internal/network"
)

// AccountSource optionally supplies public account status, badges, board
// widgets, social credits, and timeline items.
type AccountSource interface {
	GetAccountStatus(ctx context.Context, name string) (network.AccountStatus, error)
	GetAccountBadges(ctx context.Context, name string) ([]network.AccountBadge, error)
	GetAccountBoard(ctx context.Context, name string) ([]network.AccountBoardItem, error)
	GetAccountCredits(ctx context.Context, name string) (float64, error)
	ListAccountTimeline(ctx context.Context, name string, offset, take int) (network.AccountTimelinePage, error)
}

// accountPage renders an account's public profile: banner and summary, status,
// social credits, badges, relationship actions, activity timeline, board
// widgets, and the Solink tab. The implementation lives in
// account_profile.go.
func (a *App) accountPage(name string, wide func() bool) {
	a.accountProfilePage(name, wide)
}
