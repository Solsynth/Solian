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

const (
	// chatRoomSearchBarTop sits one small gap below the split pill header.
	chatRoomSearchBarTop float32 = 12 + iui.PillBarHeight + 10
	// chatRoomSearchResultsTop clears the header, search bar and their gap.
	chatRoomSearchResultsTop float32 = chatRoomSearchBarTop + 40 + 12
)

// cancelRoomSearchRequest cancels the debounce timer and any in-flight cloud
// request, and invalidates callbacks from older queries.
func (st *chatStore) cancelRoomSearchRequest() {
	if st == nil {
		return
	}
	if st.searchTimer != nil {
		cancel := st.searchTimer
		st.searchTimer = nil
		cancel()
	}
	if st.searchCancel != nil {
		cancel := st.searchCancel
		st.searchCancel = nil
		cancel()
	}
	st.searchGen++
}

func (st *chatStore) resetRoomSearchCloud() {
	if st == nil {
		return
	}
	st.cancelRoomSearchRequest()
	st.searchSearching.Set(false)
	st.searchSearched.Set(false)
	st.searchLoadingMore.Set(false)
	st.searchErr.Set("")
	st.searchGroups.Set(nil)
	st.searchTotal.Set(0)
	st.searchOffset.Set(0)
	st.searchHasMore.Set(false)
}

// closeRoomSearch closes the in-room search UI and clears its query and cloud
// results.
func (st *chatStore) closeRoomSearch() {
	if st == nil {
		return
	}
	st.resetRoomSearchCloud()
	st.searchFocusPending = false
	if st.searchOpen != nil && st.searchOpen.Peek() {
		st.searchOpen.Set(false)
	}
	if st.searchQuery != nil && st.searchQuery.Peek() != "" {
		st.searchQuery.Set("")
	}
	st.searchRoomID = ""
}

// toggleRoomSearch opens or closes the in-room search bar for roomID.
func (st *chatStore) toggleRoomSearch(roomID string) {
	if st == nil {
		return
	}
	roomID = strings.TrimSpace(roomID)
	if roomID == "" {
		return
	}
	if st.searchOpen.Peek() && st.searchRoomID == roomID {
		st.closeRoomSearch()
		return
	}
	st.resetRoomSearchCloud()
	st.searchRoomID = roomID
	st.searchQuery.Set("")
	st.searchFocusPending = true
	st.searchOpen.Set(true)
}

// roomSearchQueryChanged updates the local search state immediately and
// schedules the debounced cloud request for older history.
func (st *chatStore) roomSearchQueryChanged() {
	if st == nil {
		return
	}
	st.cancelRoomSearchRequest()
	st.searchSearching.Set(false)
	st.searchSearched.Set(false)
	st.searchLoadingMore.Set(false)
	st.searchErr.Set("")
	st.searchGroups.Set(nil)
	st.searchTotal.Set(0)
	st.searchOffset.Set(0)
	st.searchHasMore.Set(false)
	trimmed := strings.TrimSpace(st.searchQuery.Peek())
	if trimmed == "" || !st.searchOpen.Peek() || !st.app.canCloudChatSearch() {
		return
	}
	st.searchSearching.Set(true)
	if st.c == nil {
		return
	}
	st.searchTimer = st.c.After(chatSearchDebounce, func() {
		st.searchTimer = nil
		if !st.searchOpen.Peek() || strings.TrimSpace(st.searchQuery.Peek()) != trimmed {
			return
		}
		st.runRoomSearch(0, false)
	})
}

// runRoomSearch requests one cloud page for the active in-room search and
// merges it behind the instant local results.
func (st *chatStore) runRoomSearch(off int, appendMode bool) {
	if st == nil || !st.app.canCloudChatSearch() {
		return
	}
	st.cancelRoomSearchRequest()
	trimmed := strings.TrimSpace(st.searchQuery.Peek())
	if trimmed == "" || !st.searchOpen.Peek() || st.searchRoomID == "" {
		st.resetRoomSearchCloud()
		return
	}
	if appendMode {
		if st.searchLoadingMore.Peek() || !st.searchHasMore.Peek() {
			return
		}
		st.searchLoadingMore.Set(true)
	} else {
		st.searchSearching.Set(true)
		st.searchSearched.Set(false)
		st.searchLoadingMore.Set(false)
		st.searchErr.Set("")
		st.searchGroups.Set(nil)
		st.searchTotal.Set(0)
		st.searchOffset.Set(0)
		st.searchHasMore.Set(false)
	}
	src, _ := st.app.session.Source.(ChatSearchSource)
	if src == nil {
		st.resetRoomSearchCloud()
		return
	}
	st.searchGen++
	gen := st.searchGen
	ctx, cancel := context.WithCancel(st.ctx)
	st.searchCancel = cancel
	roomID := st.searchRoomID
	q := network.ChatSearchQuery{
		Query:   trimmed,
		RoomIDs: []string{roomID},
		Offset:  off,
		Take:    chatSearchPageSize,
	}
	go func() {
		defer cancel()
		page, err := src.SearchChatMessages(ctx, q)
		st.c.Post(func() {
			if gen != st.searchGen || st.closed.Load() {
				return
			}
			if st.searchCancel != nil {
				st.searchCancel = nil
			}
			st.searchSearching.Set(false)
			st.searchLoadingMore.Set(false)
			st.searchSearched.Set(true)
			if err != nil {
				if !appendMode {
					st.searchErr.Set(err.Error())
					st.searchGroups.Set(nil)
					st.searchTotal.Set(0)
					st.searchHasMore.Set(false)
				}
				return
			}
			st.searchErr.Set("")
			if appendMode {
				st.searchGroups.Set(mergeChatSearchGroups(st.searchGroups.Peek(), page.Groups))
			} else {
				st.searchGroups.Set(page.Groups)
			}
			loaded := countChatSearchMessages(st.searchGroups.Peek())
			st.searchOffset.Set(loaded)
			st.searchTotal.Set(page.Total)
			if page.Total > 0 {
				st.searchHasMore.Set(loaded < page.Total)
			} else {
				st.searchHasMore.Set(countChatSearchMessages(page.Groups) >= chatSearchPageSize)
			}
		})
	}()
}

// chatRoomSearch renders the in-room search bar under the split header and
// the results panel that replaces the message timeline while search is open.
func (a *App) chatRoomSearch(st *chatStore, roomID, roomTitle, myID string) {
	c := ui.Current()
	ui.Watch(st.searchQuery.Get, func(now, prev string) {
		if now != prev {
			st.roomSearchQueryChanged()
		}
	})
	ui.OnCleanup(func() { st.cancelRoomSearchRequest() })

	root := ui.Box().Style(s.Of(
		s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Bottom(0), s.ZIndex(39),
		iui.ContentMotion,
		s.Enter(s.Opacity(0), s.Y(-6)),
		s.Exit(s.Opacity(0), s.Y(-6)),
	)).PassThrough(true)

	root.Children(func() {
		panel := ui.Box().Style(s.Of(
			s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Bottom(0), s.ZIndex(1),
			s.Background(a.glassColor(iui.ChatCanvasBg, glassCanvasAlpha)),
		))
		panel.Children(func() {
			sv := iui.ScrollView(iui.ScrollOptions{
				Extent: 28,
				Color:  a.glassColor(iui.ChatCanvasBg, glassCanvasAlpha),
			}, func() {
				ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(0, 14))).Children(func() {
					ui.Box().Style(s.Height(chatRoomSearchResultsTop))
					ui.Dynamic(func() {
						a.chatRoomSearchResults(st, roomID, roomTitle, myID)
					})
					ui.Box().Style(s.Height(24))
				})
			})
			sv.Style(s.Of(s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0)))
		})

		se := iui.SearchField(st.searchQuery, iui.SearchOptions{
			Placeholder: locales.ChatSearchPlaceholder(),
			Label:       locales.ChatSearchPlaceholder(),
			ClearLabel:  locales.ClearSearch(),
		})
		se.Style(s.Of(
			s.Position(s.Absolute), s.Top(chatRoomSearchBarTop), s.Left(12), s.Right(12), s.ZIndex(2),
			s.Shadow(iui.PillShadow),
		))
		if se.Input != nil {
			se.Input.OnSubmit(func() {
				st.runRoomSearch(0, false)
			})
			se.Input.OnTextKey(func(k ui.TextKey) bool {
				if k.Key == ui.KeyEscape && k.Mods == 0 {
					st.closeRoomSearch()
					return true
				}
				return false
			})
			if st.searchFocusPending {
				st.searchFocusPending = false
				c.Post(func() {
					if st.searchOpen.Peek() && se.Input != nil {
						se.Input.Focus()
					}
				})
			}
		}
	})
}

// chatRoomSearchResults draws the combined local and cloud results for the
// active room search.
func (a *App) chatRoomSearchResults(st *chatStore, roomID, roomTitle, myID string) {
	c := ui.Current()
	trimmed := strings.TrimSpace(st.searchQuery.Get())
	if trimmed == "" {
		iui.EmptyState(iui.EmptyStateOptions{
			Icon:  iui.GlyphIcon(icons.MaterialSearch),
			Title: locales.ChatSearchInRoomIdleTitle(),
			Body:  locales.ChatSearchInRoomIdleBody(),
		})
		return
	}
	localRows := localChatSearchRows(st, roomID, trimmed)
	rows := mergeChatSearchRows(localRows, st.searchGroups.Get())
	cloudSearching := st.searchSearching.Get()
	cloudErr := st.searchErr.Get()
	canCloud := a.canCloudChatSearch()
	switch {
	case len(rows) > 0:
		shown := st.searchTotal.Get()
		if len(rows) > shown {
			shown = len(rows)
		}
		ui.Text(locales.ChatSearchMatches(shown)).Style(s.Of(
			s.Font(iui.FontSans), s.FontSize(12.5), s.FontWeight(s.Semibold),
			s.TextColor(iui.Dim), s.Padding(2, 4),
		))
		if cloudSearching {
			ui.Text(locales.ChatSearchCloudSearching()).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(11.5), s.TextColor(iui.Faint),
				s.Padding(0, 4),
			))
		} else if !canCloud {
			ui.Text(locales.ChatSearchLocalOnly()).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(11.5), s.TextColor(iui.Faint),
				s.Padding(0, 4),
			))
		}
		if cloudErr != "" {
			ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(8),
				s.Padding(2, 4),
			)).Children(func() {
				ui.Text(locales.SearchError()).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Error), s.Grow(1),
				))
				iui.ButtonPrimary(locales.Retry(), iui.ButtonOptions{
					Size:    iui.SizeSmall,
					OnClick: func() { st.runRoomSearch(0, false) },
				})
			})
		}
		for _, row := range rows {
			r := row
			msgID := r.msg.ID
			a.chatSearchResultRow(c, chatSearchRow{room: network.ChatRoom{ID: roomID, Name: roomTitle}, msg: r.msg}, myID, false, func() {
				st.closeRoomSearch()
				st.jumpToMessage(roomID, msgID)
			})
		}
	case cloudSearching:
		iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonFeed, Rows: 4})
	case cloudErr != "":
		iui.EmptyState(iui.EmptyStateOptions{
			Icon:  iui.GlyphIcon(icons.MaterialWarning),
			Title: locales.SearchError(),
			Body:  cloudErr,
			Action: func() {
				iui.ButtonPrimary(locales.Retry(), iui.ButtonOptions{
					Size:    iui.SizeSmall,
					OnClick: func() { st.runRoomSearch(0, false) },
				})
			},
		})
	case !canCloud || st.searchSearched.Get():
		iui.EmptyState(iui.EmptyStateOptions{
			Icon:  iui.GlyphIcon(icons.MaterialSearchOff),
			Title: locales.NoMessagesFound(),
			Body:  locales.ChatSearchNoResultsBody(),
		})
	default:
		iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonFeed, Rows: 4})
	}
	autoLoadMore(
		func() bool {
			return st.searchHasMore.Get() && st.searchSearched.Get() &&
				!st.searchSearching.Get() && st.searchErr.Get() == ""
		},
		st.searchLoadingMore.Get,
		st.searchOffset.Get,
		func() { st.runRoomSearch(st.searchOffset.Peek(), true) },
	)
}
