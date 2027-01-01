package app

import (
	"context"
	"testing"
	"time"

	"solian/internal/network"
	"solian/locales"
)

type bookmarksStubSource struct {
	*reactionFakeSource
	bookmarks []network.Post
	reacted   []network.UserReactionListItem
}

func (s *bookmarksStubSource) ListBookmarks(ctx context.Context, offset, take int) (network.Page, error) {
	return network.Page{Posts: append([]network.Post(nil), s.bookmarks...), Total: len(s.bookmarks)}, nil
}

func (s *bookmarksStubSource) ListUserReactions(ctx context.Context, name string, offset, take int) (network.UserReactionPage, error) {
	return network.UserReactionPage{Items: append([]network.UserReactionListItem(nil), s.reacted...), Total: len(s.reacted)}, nil
}

func TestBookmarksPageTabsAndUnbookmark(t *testing.T) {
	saved := makePost("p1", "Saved post", "Saved body", 10*time.Minute)
	saved.IsBookmarked = true
	reactedPost := makePost("p2", "Reacted post", "Reacted body", 20*time.Minute)
	src := &bookmarksStubSource{
		reactionFakeSource: &reactionFakeSource{fakeSource: &fakeSource{}},
		bookmarks:          []network.Post{saved},
		reacted: []network.UserReactionListItem{{
			Reaction: network.PostReaction{ID: "r1", Symbol: "party", Attitude: 0, PostID: "p2", CreatedAt: testNow.Add(-5 * time.Minute)},
			Post:     reactedPost,
		}},
	}
	app, tt := newTestApp(src, 1280, 900)
	tt.Frame()
	app.session.me.Set(&network.CurrentAccount{ID: "u1", Name: "me", Nick: "Me"})
	app.openBookmarks()

	pumpUntil(t, tt, "bookmarks tab", func() bool {
		return tt.HasText(locales.BrowseFootprints()) && tt.HasText("Saved post")
	})

	if err := tt.Click(locales.TabReactedPosts()); err != nil {
		t.Fatalf("open reacted tab: %v", err)
	}
	pumpUntil(t, tt, "reacted tab", func() bool {
		return tt.HasText("Reacted post") && tt.HasText(locales.ReactionParty())
	})

	if err := tt.Click(locales.TabBookmarks()); err != nil {
		t.Fatalf("return to bookmarks tab: %v", err)
	}
	pumpUntil(t, tt, "bookmarks tab again", func() bool { return tt.HasText("Saved post") })

	// Unbookmarking removes the post from the list.
	if err := tt.RightClick("Saved post"); err != nil {
		t.Fatalf("open post menu: %v", err)
	}
	if err := tt.ChooseMenuItem(locales.PostUnbookmark()); err != nil {
		t.Fatalf("choose unbookmark: %v", err)
	}
	pumpUntil(t, tt, "post removed from bookmarks", func() bool {
		return !tt.HasText("Saved post") && tt.HasText(locales.NoBookmarks())
	})
	src.rmu.Lock()
	calls := append([]string(nil), src.bookmarkCalls...)
	src.rmu.Unlock()
	if len(calls) != 1 || calls[0] != "p1" {
		t.Fatalf("bookmarkCalls = %q, want [p1]", calls)
	}
}
