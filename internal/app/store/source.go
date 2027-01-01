package store

import (
	"context"

	"solian/internal/network"
)

// PostSource is where post lists (categories, search, publishers, shuffle)
// get their pages: the Solar Network client in the app, a stub in tests.
type PostSource interface {
	ListPosts(ctx context.Context, q network.Query) (network.Page, error)
}

// TimelineSource is where the Explore feed gets its activity timeline from.
type TimelineSource interface {
	ListTimeline(ctx context.Context, q network.TimelineQuery) (network.TimelinePage, error)
}

// Source is the data every page requires: the Explore activity timeline plus
// the post lists. Every other capability (wallet, chat, friends, profile,
// taxonomy, …) is a separate optional interface in its own file, discovered
// with a type assertion on a store's Source so tests and partial sources only
// implement what they exercise. *network.Client implements all of them; the
// assertions in the UI package's source_check.go keep it that way at compile
// time.
type Source interface {
	PostSource
	TimelineSource
}
