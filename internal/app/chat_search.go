package app

import (
	"context"
	"sort"
	"strings"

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

const chatSearchPageSize = 20

// openChatSearch opens message search, optionally pre-filtered to roomID.
func (a *App) openChatSearch(roomID string) {
	a.pushRoute(chatSearchPath(roomID))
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

// chatSearchPage renders Solian's ChatSearchScreen against the cloud
// message search endpoint: a query field, room filter chips, and a paged
// list of matching messages with sender, room, time and content.
func (a *App) chatSearchPage(roomID string, wide func() bool) {
	c := ui.Current()
	roomID = strings.TrimSpace(roomID)
	src, hasSource := a.session.source.(ChatSearchSource)
	authed := strings.TrimSpace(a.session.token) != "" || (hasSource && a.session.source != nil && isStubSource(a.session.source))
	canFetch := hasSource && authed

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
	ui.OnCleanup(cancel)

	if canFetch {
		go func() {
			list, err := src.ListChatRooms(ctx)
			if err != nil {
				return
			}
			c.Post(func() { rooms.Set(list) })
		}()
	}

	gen := 0
	runSearch := func(off int, appendMode bool) {
		if !canFetch {
			return
		}
		trimmed := strings.TrimSpace(query.Peek())
		if trimmed == "" {
			searching.Set(false)
			searched.Set(false)
			errMsg.Set("")
			groups.Set(nil)
			total.Set(0)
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
			errMsg.Set("")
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
	submitSearch := func() { runSearch(0, false) }
	selectRoom := func(id string) {
		if roomFilter.Peek() == id {
			return
		}
		roomFilter.Set(id)
		if strings.TrimSpace(query.Peek()) != "" {
			runSearch(0, false)
		}
	}

	myID := ""
	if me := a.session.me.Peek(); me != nil {
		myID = me.ID
	}

	page := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Height(s.Fill), s.Background(iui.Base100),
	))
	page.Children(func() {
		a.subPageHeader(locales.ChatSearchTitle(), iui.GlyphIcon(icons.MaterialSearch), func() {
			if canFetch {
				headerIcon(locales.Refresh(), iui.GlyphIcon(icons.MaterialRefresh), func() { runSearch(0, false) })
			}
		})

		host := ui.Box().Style(s.Of(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Align(s.Center)))
		host.Children(func() {
			feedColumn(func() {
				if !canFetch {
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
						iui.ButtonPrimary(locales.NavSearch(), iui.ButtonOptions{
							Size:    iui.SizeSmall,
							OnClick: submitSearch,
						})
					})
					ui.Dynamic(func() {
						curFilter := roomFilter.Get()
						roomList := append([]network.ChatRoom(nil), rooms.Get()...)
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
							switch {
							case searching.Get():
								iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonFeed, Rows: 4})
							case errMsg.Get() != "":
								iui.EmptyState(iui.EmptyStateOptions{
									Icon:  iui.GlyphIcon(icons.MaterialWarning),
									Title: locales.SearchError(),
									Body:  errMsg.Get(),
									Action: func() {
										iui.ButtonPrimary(locales.Retry(), iui.ButtonOptions{
											Size:    iui.SizeSmall,
											OnClick: submitSearch,
										})
									},
								})
							case !searched.Get():
								iui.EmptyState(iui.EmptyStateOptions{
									Icon:  iui.GlyphIcon(icons.MaterialSearch),
									Title: locales.ChatSearchIdleTitle(),
									Body:  locales.ChatSearchIdleBody(),
								})
							case len(groups.Get()) == 0:
								iui.EmptyState(iui.EmptyStateOptions{
									Icon:  iui.GlyphIcon(icons.MaterialSearchOff),
									Title: locales.NoMessagesFound(),
									Body:  locales.ChatSearchNoResultsBody(),
								})
							default:
								ui.Text(locales.ChatSearchMatches(total.Get())).Style(s.Of(
									s.Font(iui.FontSans), s.FontSize(12.5), s.FontWeight(s.Semibold),
									s.TextColor(iui.Dim), s.Padding(2, 4),
								))
								for _, row := range flattenChatSearchRows(groups.Get()) {
									a.chatSearchResultRow(c, row, myID)
								}
								if hasMore.Get() {
									ui.Box().Style(s.Of(
										s.Width(s.Fill), s.Align(s.Center), s.PaddingTop(6),
									)).Children(func() {
										iui.Button(locales.ChatLoadOlder(), iui.ButtonOptions{
											Size:     iui.SizeSmall,
											Disabled: loadingMore.Get(),
											OnClick:  func() { runSearch(offset.Peek(), true) },
										})
									})
								}
							}
						})
					})
				})
				sv.Style(s.Of(s.Grow(1), s.MinHeight(0)))
			})
		})
	})
}

// chatSearchResultRow draws one matching message: sender, room, time, and
// the message content.
func (a *App) chatSearchResultRow(c *ui.Context, row chatSearchRow, myID string) {
	msg := row.msg
	roomTitle := row.room.TitleFor(myID)
	if strings.TrimSpace(roomTitle) == "" {
		roomTitle = row.room.DisplayName()
	}
	card := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
		s.Padding(12, 14), s.Gap(6),
	))
	card.Children(func() {
		ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(8),
		)).Children(func() {
			ui.Text(msg.SenderName()).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(13), s.FontWeight(s.Semibold),
				s.TextColor(iui.BaseContent), s.SingleLine(true), s.NoShrink(true),
			))
			ui.Text(roomTitle).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(11.5), s.FontWeight(s.Semibold),
				s.TextColor(iui.Primary), s.Padding(2, 7), s.Radius(iui.RadiusCapsule),
				s.Background(iui.Primary.Alpha(0.12)), s.SingleLine(true),
			))
			ui.Box().Style(s.Of(s.Grow(1)))
			if !msg.CreatedAt.IsZero() {
				ui.Text(formatMessageTime(c.Now(), msg.CreatedAt)).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(11.5), s.TextColor(iui.Dim), s.NoShrink(true),
				))
			}
		})
		content := msg.Content
		if msg.IsDeleted() || strings.TrimSpace(content) == "" {
			content = locales.ChatMessageDeleted()
		}
		ui.Text(content).Style(s.Of(
			s.Font(iui.FontSans), s.FontSize(13.5), s.TextColor(iui.BaseContent),
			s.LineHeight(1.45),
		))
	})
}
