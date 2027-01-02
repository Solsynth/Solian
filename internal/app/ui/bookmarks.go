package ui

import (
	"context"
	"strings"

	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf/blueprints/iui"
	"src.solsynth.dev/islandui/iuf/icons"
	s "src.solsynth.dev/islandui/iuf/style"
	"src.solsynth.dev/islandui/iuf/ui"
)

// BookmarksSource optionally supplies the account's bookmarked posts and the
// posts it reacted to.
type BookmarksSource interface {
	ListBookmarks(ctx context.Context, offset, take int) (network.Page, error)
	ListUserReactions(ctx context.Context, name string, offset, take int) (network.UserReactionPage, error)
}

// bookmarksPage renders Solian's BookmarksScreen: bookmarked posts and the
// posts the account reacted to, in two tabs.
func (a *App) bookmarksPage(wide func() bool) {
	c := ui.Current()
	activeTab := ui.NewSignal("bookmarks")
	src, hasSource := a.session.Source.(BookmarksSource)
	authed := strings.TrimSpace(a.session.Token) != "" || (hasSource && a.session.Source != nil && isStubSource(a.session.Source))
	canFetch := hasSource && authed

	bookmarks := ui.NewSignalFunc[[]network.Post](nil, nil)
	bookLoading := ui.NewSignal(canFetch)
	bookMore := ui.NewSignal(false)
	bookLoadingMore := ui.NewSignal(false)
	bookErr := ui.NewSignal("")
	bookOffset := ui.NewSignal(0)

	reactions := ui.NewSignalFunc[[]network.UserReactionListItem](nil, nil)
	reactLoading := ui.NewSignal(canFetch)
	reactMore := ui.NewSignal(false)
	reactLoadingMore := ui.NewSignal(false)
	reactErr := ui.NewSignal("")
	reactOffset := ui.NewSignal(0)

	ctx, cancel := context.WithCancel(context.Background())
	ui.OnCleanup(cancel)
	replyPreviews := newReplyPreviewCache()

	me := a.session.Me.Get()
	if canFetch && me == nil {
		if cs, ok := a.session.Source.(CurrentAccountSource); ok {
			go func() {
				if acc, err := cs.GetCurrentAccount(ctx); err == nil && acc.Name != "" {
					c.Post(func() {
						cp := acc
						a.session.Me.Set(&cp)
					})
					// Fetch reactions now that the name is known.
					go func(name string) {
						page, err := src.ListUserReactions(ctx, name, 0, pageSize)
						c.Post(func() {
							reactLoading.Set(false)
							if err != nil {
								reactErr.Set(err.Error())
								return
							}
							reactions.Set(page.Items)
							reactOffset.Set(len(page.Items))
							reactMore.Set(pageHasMoreReactions(page.Items, page.Total, 0, pageSize))
						})
					}(acc.Name)
				} else {
					c.Post(func() { reactLoading.Set(false) })
				}
			}()
		}
	}

	loadBookmarks := func(off int, appendMode bool) {
		if !canFetch {
			return
		}
		if appendMode {
			if bookLoadingMore.Peek() || !bookMore.Peek() {
				return
			}
			bookLoadingMore.Set(true)
		}
		go func() {
			page, err := src.ListBookmarks(ctx, off, pageSize)
			c.Post(func() {
				bookLoading.Set(false)
				bookLoadingMore.Set(false)
				if err != nil {
					if !appendMode {
						bookErr.Set(err.Error())
					}
					return
				}
				bookErr.Set("")
				if appendMode {
					next := append(append([]network.Post(nil), bookmarks.Peek()...), page.Posts...)
					bookmarks.Set(next)
				} else {
					bookmarks.Set(page.Posts)
				}
				bookOffset.Set(off + len(page.Posts))
				bookMore.Set(pageHasMore(page, off, pageSize))
			})
		}()
	}

	loadReactions := func(off int, appendMode bool) {
		if !canFetch {
			return
		}
		name := ""
		if acc := a.session.Me.Peek(); acc != nil {
			name = acc.Name
		}
		if name == "" {
			reactLoading.Set(false)
			return
		}
		if appendMode {
			if reactLoadingMore.Peek() || !reactMore.Peek() {
				return
			}
			reactLoadingMore.Set(true)
		}
		go func(account string) {
			page, err := src.ListUserReactions(ctx, account, off, pageSize)
			c.Post(func() {
				reactLoading.Set(false)
				reactLoadingMore.Set(false)
				if err != nil {
					if !appendMode {
						reactErr.Set(err.Error())
					}
					return
				}
				reactErr.Set("")
				if appendMode {
					next := append(append([]network.UserReactionListItem(nil), reactions.Peek()...), page.Items...)
					reactions.Set(next)
				} else {
					reactions.Set(page.Items)
				}
				reactOffset.Set(off + len(page.Items))
				reactMore.Set(pageHasMoreReactions(page.Items, page.Total, off, pageSize))
			})
		}(name)
	}

	if canFetch {
		loadBookmarks(0, false)
		// When the account is already loaded, fetch reactions immediately; the
		// background fetch above handled the not-yet-known case.
		if a.session.Me.Peek() != nil {
			loadReactions(0, false)
		}
	}

	bookRows := ui.NewMemoFunc(func() []network.Post {
		list := bookmarks.Get()
		out := make([]network.Post, 0, len(list))
		for _, p := range list {
			if !a.postBookmarked(p) {
				continue
			}
			out = append(out, p)
		}
		return out
	}, nil)
	reactRows := ui.NewMemoFunc(func() []network.UserReactionListItem { return reactions.Get() }, nil)

	page := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Height(s.Fill),
	))
	page.Children(func() {
		a.subPageHeader(locales.BrowseFootprints(), iui.FilledGlyphIcon(icons.MaterialBookmark), nil)

		host := ui.Box().Style(s.Of(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Align(s.Center)))
		host.Children(func() {
			feedColumn(func() {
				if !canFetch {
					iui.EmptyState(iui.EmptyStateOptions{
						Icon:  iui.FilledGlyphIcon(icons.MaterialBookmark),
						Title: locales.SignIn(),
						Body:  locales.BookmarksSignInBody(),
						Action: func() {
							iui.ButtonPrimary(locales.SettingsTitle(), iui.ButtonOptions{
								Size:    iui.SizeSmall,
								OnClick: a.openSettings,
							})
						},
					})
					return
				}
				ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(10), s.PaddingBottom(8), s.NoShrink(true))).Children(func() {
					iui.SegmentedTabs(activeTab, []iui.Tab{
						{Key: "bookmarks", Label: locales.TabBookmarks()},
						{Key: "reactions", Label: locales.TabReactedPosts()},
					}, iui.TabBoxOptions{Label: locales.BrowseFootprints()})
				})
				ui.Box().Style(s.Of(s.Grow(1), s.Width(s.Fill), s.MinHeight(0))).Children(func() {
					ui.Show(func() bool { return activeTab.Get() == "bookmarks" }, func() {
						ui.Dynamic(func() {
							switch {
							case bookLoading.Get():
								iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonFeed, Rows: 4})
							case bookErr.Get() != "":
								iui.EmptyState(iui.EmptyStateOptions{
									Icon:  iui.GlyphIcon(icons.MaterialWarning),
									Title: locales.FailedLoad(),
									Body:  bookErr.Get(),
									Action: func() {
										iui.ButtonPrimary(locales.Retry(), iui.ButtonOptions{
											Size:    iui.SizeSmall,
											OnClick: func() { loadBookmarks(0, false) },
										})
									},
								})
							case len(bookRows.Get()) == 0:
								iui.EmptyState(iui.EmptyStateOptions{
									Icon:  iui.FilledGlyphIcon(icons.MaterialBookmark),
									Title: locales.NoBookmarks(),
								})
							default:
								list := ui.List(bookRows,
									func(p network.Post) string { return p.ID },
									func(p network.Post, _ ui.ListRow) { a.postCard(p, replyPreviews) },
								).NearEnd(4).EndReached(func(int) { loadBookmarks(bookOffset.Peek(), true) }).
									Label(locales.TabBookmarks()).Style(s.Of(
									s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0),
									s.Gap(12), s.Padding(4, 0, 24, 0),
								))
								list.Element.Scrollbars(ui.ScrollbarHidden)
								iui.FadeEdges(list.Element, iui.FadeEdgesOptions{Extent: 28, Color: iui.Base100}).
									Style(s.Of(s.MinHeight(0)))
							}
						})
					})
					ui.Show(func() bool { return activeTab.Get() == "reactions" }, func() {
						ui.Dynamic(func() {
							switch {
							case reactLoading.Get():
								iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonFeed, Rows: 4})
							case reactErr.Get() != "":
								iui.EmptyState(iui.EmptyStateOptions{
									Icon:  iui.GlyphIcon(icons.MaterialWarning),
									Title: locales.FailedLoad(),
									Body:  reactErr.Get(),
									Action: func() {
										iui.ButtonPrimary(locales.Retry(), iui.ButtonOptions{
											Size:    iui.SizeSmall,
											OnClick: func() { loadReactions(0, false) },
										})
									},
								})
							case len(reactRows.Get()) == 0:
								iui.EmptyState(iui.EmptyStateOptions{
									Icon:  iui.GlyphIcon(icons.MaterialAddReaction),
									Title: locales.NoReactedPosts(),
								})
							default:
								list := ui.List(reactRows,
									func(item network.UserReactionListItem) string {
										return item.Post.ID + ":" + item.Reaction.ID
									},
									func(item network.UserReactionListItem, _ ui.ListRow) { a.reactedPostRow(c, item, replyPreviews) },
								).NearEnd(4).EndReached(func(int) { loadReactions(reactOffset.Peek(), true) }).
									Label(locales.TabReactedPosts()).Style(s.Of(
									s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0),
									s.Gap(12), s.Padding(4, 0, 24, 0),
								))
								list.Element.Scrollbars(ui.ScrollbarHidden)
								iui.FadeEdges(list.Element, iui.FadeEdgesOptions{Extent: 28, Color: iui.Base100}).
									Style(s.Of(s.MinHeight(0)))
							}
						})
					})
				})
			})
		})
	})
}

// reactedPostRow renders a reacted-post entry: the reaction header above the
// post card, as Solian's _ReactedPostsTab does.
func (a *App) reactedPostRow(c *ui.Context, item network.UserReactionListItem, replyPreviews *replyPreviewCache) {
	ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(8))).Children(func() {
		head := ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(8),
			s.Padding(6, 6, 0, 6),
		))
		head.Children(func() {
			ui.Text(reactionEmoji(item.Reaction.Symbol)).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(18),
			))
			ui.Text(reactionLabel(item.Reaction.Symbol)).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(13), s.FontWeight(s.Semibold),
				s.TextColor(iui.BaseContent), s.Grow(1), s.SingleLine(true),
			))
			ui.Text(relativeTime(c.Locale(), c.Now(), item.Reaction.CreatedAt)).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim),
			))
		})
		a.postCard(item.Post, replyPreviews)
	})
}

func pageHasMoreReactions(items []network.UserReactionListItem, total, offset, take int) bool {
	if take <= 0 {
		return false
	}
	if total > 0 {
		return offset+len(items) < total
	}
	return len(items) >= take
}
