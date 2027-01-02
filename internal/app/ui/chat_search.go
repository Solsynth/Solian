package ui

import (
	"context"
	"sort"
	"strings"
	"time"

	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf/blueprints/iui"
	"src.solsynth.dev/islandui/iuf/icons"
	s "src.solsynth.dev/islandui/iuf/style"
	"src.solsynth.dev/islandui/iuf/ui"
)

// ChatSearchSource supplies cloud chat message search and the room list used
// for its room filter. *network.Client implements it.
type ChatSearchSource interface {
	SearchChatMessages(ctx context.Context, q network.ChatSearchQuery) (network.ChatSearchPage, error)
	ListChatRooms(ctx context.Context) ([]network.ChatRoom, error)
}

const (
	chatSearchPageSize = 20
	chatSearchDebounce = 300 * time.Millisecond
)

// openChatSearch toggles the in-room search bar when the active chat room
// matches roomID, and otherwise opens the full-page chat search screen.
func (a *App) openChatSearch(roomID string) {
	roomID = strings.TrimSpace(roomID)
	if roomID != "" && a.shell.activeChat != nil && a.shell.activeChat.activeRoomID.Peek() == roomID {
		a.shell.activeChat.toggleRoomSearch(roomID)
		return
	}
	a.pushRoute(chatSearchPath(roomID))
}

// canCloudChatSearch reports whether the signed-in session's source can
// search messages through the cloud endpoint.
func (a *App) canCloudChatSearch() bool {
	if _, ok := a.session.Source.(ChatSearchSource); !ok {
		return false
	}
	return strings.TrimSpace(a.session.Token) != "" ||
		(a.session.Source != nil && isStubSource(a.session.Source))
}

// chatSearchRow is one flat result row: the room it belongs to and the hit.
type chatSearchRow struct {
	room network.ChatRoom
	msg  network.ChatMessage
}

// countChatSearchMessages counts the messages in one page of search groups.
func countChatSearchMessages(groups []network.ChatSearchRoomGroup) int {
	n := 0
	for _, g := range groups {
		n += len(g.Messages)
	}
	return n
}

// mergeChatSearchGroups folds a new page of search groups into the loaded
// groups, keeping first-seen room order and appending each room's matches.
func mergeChatSearchGroups(existing, incoming []network.ChatSearchRoomGroup) []network.ChatSearchRoomGroup {
	out := append([]network.ChatSearchRoomGroup(nil), existing...)
	index := make(map[string]int, len(out))
	for i := range out {
		index[out[i].Room.ID] = i
	}
	for _, g := range incoming {
		if i, ok := index[g.Room.ID]; ok {
			merged := append([]network.ChatMessage(nil), out[i].Messages...)
			merged = append(merged, g.Messages...)
			out[i].Messages = merged
			continue
		}
		index[g.Room.ID] = len(out)
		out = append(out, g)
	}
	return out
}

// flattenChatSearchRows flattens room groups into result rows in order.
func flattenChatSearchRows(groups []network.ChatSearchRoomGroup) []chatSearchRow {
	out := make([]chatSearchRow, 0, countChatSearchMessages(groups))
	for _, g := range groups {
		for _, m := range g.Messages {
			out = append(out, chatSearchRow{room: g.Room, msg: m})
		}
	}
	return out
}

// localChatSearchRows matches messages already loaded in the chat store,
// newest first. When roomFilter is non-empty only that room is searched;
// otherwise every room whose history is in memory is searched.
func localChatSearchRows(st *chatStore, roomFilter, query string) []chatSearchRow {
	if st == nil {
		return nil
	}
	needle := strings.ToLower(strings.TrimSpace(query))
	if needle == "" {
		return nil
	}
	roomFilter = strings.TrimSpace(roomFilter)
	byID := make(map[string]network.ChatRoom, len(st.rooms.Peek()))
	for _, r := range st.rooms.Peek() {
		byID[r.ID] = r
	}
	var rows []chatSearchRow
	for roomID, entries := range st.messagesByRoom.Peek() {
		if roomFilter != "" && roomID != roomFilter {
			continue
		}
		room, ok := byID[roomID]
		if !ok {
			room = network.ChatRoom{ID: roomID}
		}
		for _, e := range entries {
			if e.state != chatStateSent {
				continue
			}
			m := e.msg
			if m.ID == "" || m.IsDeleted() || !shouldDisplayChatMessage(m) {
				continue
			}
			if !strings.Contains(strings.ToLower(m.Content), needle) {
				continue
			}
			rows = append(rows, chatSearchRow{room: room, msg: m})
		}
	}
	sortChatSearchRows(rows)
	return rows
}

// mergeChatSearchRows combines local hits with cloud hits, drops messages
// present in both, and orders the result newest first.
func mergeChatSearchRows(local []chatSearchRow, groups []network.ChatSearchRoomGroup) []chatSearchRow {
	rows := make([]chatSearchRow, 0, len(local)+countChatSearchMessages(groups))
	seen := make(map[string]bool, len(local)+countChatSearchMessages(groups))
	add := func(row chatSearchRow) {
		if id := row.msg.ID; id != "" {
			if seen[id] {
				return
			}
			seen[id] = true
		}
		rows = append(rows, row)
	}
	for _, row := range local {
		add(row)
	}
	for _, row := range flattenChatSearchRows(groups) {
		add(row)
	}
	sortChatSearchRows(rows)
	return rows
}

func sortChatSearchRows(rows []chatSearchRow) {
	sort.SliceStable(rows, func(i, j int) bool {
		a, b := rows[i].msg, rows[j].msg
		if !a.CreatedAt.Equal(b.CreatedAt) {
			return a.CreatedAt.After(b.CreatedAt)
		}
		return a.ID > b.ID
	})
}

// openChatSearchHit leaves the search screen, opens the hit's room and
// smoothly jumps to the message, loading older history when needed.
func (a *App) openChatSearchHit(st *chatStore, row chatSearchRow, roomScoped bool) {
	roomID := strings.TrimSpace(row.room.ID)
	if roomID == "" {
		roomID = strings.TrimSpace(row.msg.ChatRoomID)
	}
	msgID := strings.TrimSpace(row.msg.ID)
	if roomID == "" || msgID == "" {
		return
	}
	cur := a.nav.Router.Path()
	target := chatRoomPath(roomID)
	if cur != target {
		if roomScoped && strings.HasSuffix(cur, "/search") && a.nav.Router.CanGoBack() {
			a.popRoute()
		} else {
			a.openChatRoom(roomID)
		}
	}
	if st != nil {
		st.jumpToSearchMessage(roomID, msgID)
	}
}

// chatSearchPage renders Solian's ChatSearchScreen: loaded room history is
// searched locally as the query changes, while the cloud endpoint searches
// older history in the background. Matches from both are merged and
// deduplicated by message ID.
func (a *App) chatSearchPage(roomID string, wide func() bool) {
	c := ui.Current()
	roomID = strings.TrimSpace(roomID)
	st := a.shell.activeChat
	src, hasSource := a.session.Source.(ChatSearchSource)
	authed := strings.TrimSpace(a.session.Token) != "" || (hasSource && a.session.Source != nil && isStubSource(a.session.Source))
	canFetch := hasSource && authed
	canSearch := canFetch || st != nil

	query := ui.NewSignal("")
	roomFilter := ui.NewSignal(roomID)
	rooms := ui.NewSignalFunc[[]network.ChatRoom](nil, nil)
	groups := ui.NewSignalFunc[[]network.ChatSearchRoomGroup](nil, nil)
	searching := ui.NewSignal(false)
	searched := ui.NewSignal(false)
	loadingMore := ui.NewSignal(false)
	hasMore := ui.NewSignal(false)
	total := ui.NewSignal(0)
	offset := ui.NewSignal(0)
	errMsg := ui.NewSignal("")

	ctx, cancel := context.WithCancel(context.Background())
	var searchTimer func()
	cancelTimer := func() {
		if searchTimer != nil {
			searchTimer()
			searchTimer = nil
		}
	}
	ui.OnCleanup(func() {
		cancelTimer()
		cancel()
	})

	if canFetch {
		go func() {
			list, err := src.ListChatRooms(ctx)
			if err != nil {
				return
			}
			c.Post(func() { rooms.Set(list) })
		}()
	} else if st != nil {
		rooms.Set(append([]network.ChatRoom(nil), st.rooms.Peek()...))
	}

	gen := 0
	runSearch := func(off int, appendMode bool) {
		if !canFetch {
			return
		}
		cancelTimer()
		trimmed := strings.TrimSpace(query.Peek())
		if trimmed == "" {
			gen++
			searching.Set(false)
			searched.Set(false)
			loadingMore.Set(false)
			errMsg.Set("")
			groups.Set(nil)
			total.Set(0)
			offset.Set(0)
			hasMore.Set(false)
			return
		}
		if appendMode {
			if loadingMore.Peek() || !hasMore.Peek() {
				return
			}
			loadingMore.Set(true)
		} else {
			searching.Set(true)
			searched.Set(false)
			loadingMore.Set(false)
			errMsg.Set("")
			groups.Set(nil)
			total.Set(0)
			offset.Set(0)
			hasMore.Set(false)
		}
		gen++
		cur := gen
		q := network.ChatSearchQuery{Query: trimmed, Offset: off, Take: chatSearchPageSize}
		if filter := strings.TrimSpace(roomFilter.Peek()); filter != "" {
			q.RoomIDs = []string{filter}
		}
		go func() {
			page, err := src.SearchChatMessages(ctx, q)
			c.Post(func() {
				if cur != gen {
					return
				}
				searching.Set(false)
				loadingMore.Set(false)
				searched.Set(true)
				if err != nil {
					if !appendMode {
						errMsg.Set(err.Error())
						groups.Set(nil)
						total.Set(0)
						hasMore.Set(false)
					}
					return
				}
				errMsg.Set("")
				if appendMode {
					groups.Set(mergeChatSearchGroups(groups.Peek(), page.Groups))
				} else {
					groups.Set(page.Groups)
				}
				loaded := countChatSearchMessages(groups.Peek())
				offset.Set(loaded)
				total.Set(page.Total)
				if page.Total > 0 {
					hasMore.Set(loaded < page.Total)
				} else {
					hasMore.Set(countChatSearchMessages(page.Groups) >= chatSearchPageSize)
				}
			})
		}()
	}
	submitSearch := func() {
		cancelTimer()
		if canFetch {
			runSearch(0, false)
		}
	}
	selectRoom := func(id string) {
		if roomFilter.Peek() == id {
			return
		}
		roomFilter.Set(id)
		if strings.TrimSpace(query.Peek()) != "" && canFetch {
			runSearch(0, false)
		}
	}

	// Local matches appear as the query changes; the cloud request follows
	// after a short pause so typing does not send a request per keystroke.
	ui.Watch(query.Get, func(now, prev string) {
		if now == prev {
			return
		}
		cancelTimer()
		gen++
		searching.Set(false)
		searched.Set(false)
		loadingMore.Set(false)
		errMsg.Set("")
		groups.Set(nil)
		total.Set(0)
		offset.Set(0)
		hasMore.Set(false)
		trimmed := strings.TrimSpace(now)
		if trimmed == "" || !canFetch {
			return
		}
		searching.Set(true)
		searchTimer = c.After(chatSearchDebounce, func() {
			searchTimer = nil
			if strings.TrimSpace(query.Peek()) != trimmed {
				return
			}
			runSearch(0, false)
		})
	})

	myID := ""
	if me := a.session.Me.Peek(); me != nil {
		myID = me.ID
	}

	page := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Height(s.Fill),
	))
	page.Children(func() {
		a.subPageHeader(locales.ChatSearchTitle(), iui.GlyphIcon(icons.MaterialSearch), func() {
			if canFetch {
				headerIcon(locales.Refresh(), iui.GlyphIcon(icons.MaterialRefresh), submitSearch)
			}
		})

		host := ui.Box().Style(s.Of(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Align(s.Center)))
		host.Children(func() {
			feedColumn(func() {
				if !canSearch {
					iui.EmptyState(iui.EmptyStateOptions{
						Icon:  iui.GlyphIcon(icons.MaterialSearch),
						Title: locales.ChatSignInTitle(),
						Body:  locales.ChatSignInBody(),
						Action: func() {
							iui.ButtonPrimary(locales.SettingsTitle(), iui.ButtonOptions{
								Size:    iui.SizeSmall,
								OnClick: a.openSettings,
							})
						},
					})
					return
				}

				ui.Column().Style(s.Of(
					s.Width(s.Fill), s.Gap(10), s.PaddingBottom(8), s.NoShrink(true),
				)).Children(func() {
					ui.Row().Style(s.Of(
						s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(8),
					)).Children(func() {
						se := iui.SearchField(query, iui.SearchOptions{
							Placeholder: locales.ChatSearchPlaceholder(),
							Label:       locales.ChatSearchPlaceholder(),
							ClearLabel:  locales.ClearSearch(),
						})
						se.Style(s.Of(s.Width(s.Fill), s.Grow(1)))
						if se.Input != nil {
							se.Input.OnSubmit(submitSearch)
						}
						if canFetch {
							iui.ButtonPrimary(locales.NavSearch(), iui.ButtonOptions{
								Size:    iui.SizeSmall,
								OnClick: submitSearch,
							})
						}
					})
					ui.Dynamic(func() {
						curFilter := roomFilter.Get()
						roomList := append([]network.ChatRoom(nil), rooms.Get()...)
						if len(roomList) == 0 && st != nil {
							roomList = append(roomList, st.rooms.Get()...)
						}
						sort.SliceStable(roomList, func(i, j int) bool {
							return strings.ToLower(roomList[i].TitleFor(myID)) < strings.ToLower(roomList[j].TitleFor(myID))
						})
						ui.Row().Style(s.Of(
							s.Direction(s.Horizontal), s.Width(s.Fill), s.Wrap(true),
							s.Align(s.Center), s.GapX(8), s.GapY(6),
						)).Children(func() {
							filterChip(locales.ChatSearchAllRooms(), func() bool { return curFilter == "" }, func() {
								selectRoom("")
							})
							for _, room := range roomList {
								rm := room
								label := rm.TitleFor(myID)
								if strings.TrimSpace(label) == "" {
									continue
								}
								filterChip(label, func() bool { return curFilter == rm.ID }, func() {
									selectRoom(rm.ID)
								})
							}
						})
					})
				})

				sv := iui.ScrollView(iui.ScrollOptions{Extent: 28, Color: iui.Base100}, func() {
					ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(4, 0, 28, 0), s.Gap(8))).Children(func() {
						ui.Dynamic(func() {
							trimmed := strings.TrimSpace(query.Get())
							if trimmed == "" {
								iui.EmptyState(iui.EmptyStateOptions{
									Icon:  iui.GlyphIcon(icons.MaterialSearch),
									Title: locales.ChatSearchIdleTitle(),
									Body:  locales.ChatSearchIdleBody(),
								})
								return
							}
							var localRows []chatSearchRow
							if st != nil {
								localRows = localChatSearchRows(st, strings.TrimSpace(roomFilter.Get()), trimmed)
							}
							rows := mergeChatSearchRows(localRows, groups.Get())
							cloudErr := errMsg.Get()
							cloudSearching := searching.Get()
							switch {
							case len(rows) > 0:
								shown := total.Get()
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
								} else if !canFetch {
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
											OnClick: submitSearch,
										})
									})
								}
								for _, row := range rows {
									r := row
									a.chatSearchResultRow(c, r, myID, true, func() {
										a.openChatSearchHit(st, r, roomID != "")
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
											OnClick: submitSearch,
										})
									},
								})
							case !canFetch || searched.Get():
								iui.EmptyState(iui.EmptyStateOptions{
									Icon:  iui.GlyphIcon(icons.MaterialSearchOff),
									Title: locales.NoMessagesFound(),
									Body:  locales.ChatSearchNoResultsBody(),
								})
							default:
								iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonFeed, Rows: 4})
							}
						})
						autoLoadMore(
							func() bool {
								return hasMore.Get() && searched.Get() && !searching.Get() && errMsg.Get() == ""
							},
							loadingMore.Get,
							offset.Get,
							func() { runSearch(offset.Peek(), true) },
						)
					})
				})
				sv.Style(s.Of(s.Grow(1), s.MinHeight(0)))
			})
		})
	})
}

// chatSearchResultRow draws one matching message: sender, room, time, and
// the message content. Clicking the row opens its room at that message.
func (a *App) chatSearchResultRow(c *ui.Context, row chatSearchRow, myID string, showRoom bool, onOpen func()) {
	msg := row.msg
	roomTitle := row.room.TitleFor(myID)
	if strings.TrimSpace(roomTitle) == "" {
		roomTitle = row.room.DisplayName()
	}
	content := msg.Content
	if msg.IsDeleted() || strings.TrimSpace(content) == "" {
		content = locales.ChatMessageDeleted()
	}
	card := ui.ButtonBase().Label(content).Style(s.Of(
		s.Direction(s.Vertical), s.Width(s.Fill), s.NoShrink(false),
		s.Align(s.Start), s.Justify(s.Start),
		s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
		s.Hover(s.Background(iui.CardBgHover)),
		s.Pressed(s.Scale(0.995)),
		s.Padding(12, 14), s.Gap(6),
		cardMotion,
	))
	if onOpen != nil {
		card.OnClick(onOpen)
	}
	card.Children(func() {
		ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(8),
		)).Children(func() {
			ui.Text(msg.SenderName()).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(13), s.FontWeight(s.Semibold),
				s.TextColor(iui.BaseContent), s.SingleLine(true), s.NoShrink(true),
			))
			if showRoom && strings.TrimSpace(roomTitle) != "" {
				ui.Text(roomTitle).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(11.5), s.FontWeight(s.Semibold),
					s.TextColor(iui.Primary), s.Padding(2, 7), s.Radius(iui.RadiusCapsule),
					s.Background(iui.Primary.Alpha(0.12)), s.SingleLine(true),
				))
			}
			ui.Box().Style(s.Of(s.Grow(1)))
			if !msg.CreatedAt.IsZero() {
				ui.Text(formatMessageTime(c.Now(), msg.CreatedAt)).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(11.5), s.TextColor(iui.Dim), s.NoShrink(true),
				))
			}
		})
		ui.Text(content).Style(s.Of(
			s.Font(iui.FontSans), s.FontSize(13.5), s.TextColor(iui.BaseContent),
			s.LineHeight(1.45),
		))
	})
}
