package app

import (
	"fmt"
	"reflect"
	"sort"
	"strings"
	"time"

	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf/blueprints/iui"
	s "src.solsynth.dev/islandui/iuf/style"
	"src.solsynth.dev/islandui/iuf/ui"
	"src.solsynth.dev/islandui/iuf/ui/netimage"
)

const (
	chatSidebarWidth   float32 = 316
	chatBubbleAvatarSz float32 = 36
	chatBubbleAvatarGp float32 = 10
	chatBubbleRadius   float32 = 16
	chatGroupWindow            = 5 * time.Minute
)

var chatFloatSurface = s.Of(
	s.Background(iui.FrameBg),
	s.Shadow(pillShadow),
)

// chatPage renders Solian's ChatScreen: a 1:1 port of Solian's split sidebar +
// recessed rounded conversation canvas with floating full-width header and
// composer pills on wide screens, and push/back navigation on narrow screens.
func (a *App) chatPage(wide func() bool) {
	c := ui.Current()
	cs, hasSource := a.source.(ChatSource)
	authed := strings.TrimSpace(a.token) != "" || (hasSource && a.source != nil && isStubSource(a.source))

	if !authed || !hasSource {
		page := ui.Column().Style(s.Of(
			s.Width(s.Fill), s.Height(s.Fill), s.Background(iui.Base100),
		))
		page.Children(func() {
			a.subPageHeader(locales.NavMessages(), iui.ChatListIcon, nil)
			ui.Box().Style(s.Of(s.Grow(1), s.Width(s.Fill), s.Align(s.Center), s.Justify(s.Center))).Children(func() {
				iui.EmptyState(iui.EmptyStateOptions{
					Icon:  iui.ChatListIcon,
					Title: locales.ChatSignInTitle(),
					Body:  locales.ChatSignInBody(),
					Action: func() {
						iui.ButtonPrimary(locales.SettingsTitle(), iui.ButtonOptions{
							Size:    iui.SizeSmall,
							OnClick: a.openSettings,
						})
					},
				})
			})
		})
		return
	}

	st := newChatStore(a, c, cs)
	a.chatActive = st
	ui.OnCleanup(func() {
		if a.chatActive == st {
			a.chatActive = nil
		}
		st.close()
	})
	st.start(wide())
	if id := strings.TrimSpace(a.router.Query("room")); id != "" {
		c.Post(func() { st.selectRoom(id) })
	}
	a.observeBottomNavScroll(st.listScroll)
	ui.Watch(func() bool { return st.activeRoomID.Get() != "" }, func(open, _ bool) {
		if a.chatRoomOpen != nil {
			a.chatRoomOpen.Set(open)
		}
		if a.bottomNavHidden != nil {
			a.bottomNavHidden.Set(false)
		}
	})

	page := ui.Box().Style(s.Of(
		s.Width(s.Fill), s.Height(s.Fill), s.Background(iui.Base100),
	))
	page.Children(func() {
		ui.Dynamic(func() {
			if wide() {
				ui.Row().Style(s.Of(
					s.Direction(s.Horizontal), s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0),
				)).Children(func() {
					// Left sidebar sits directly on Base100, no hairline border.
					ui.Box().Style(s.Of(
						s.Width(chatSidebarWidth), s.NoShrink(true),
						s.Height(s.Fill), s.MinHeight(0),
					)).Children(func() {
						a.chatSidebar(st)
					})
					// Right conversation viewport sits inside a recessed rounded
					// canvas (ChatCanvasBg) matching Solian's desktop split pane.
					ui.Box().Style(s.Of(
						s.Grow(1), s.MinWidth(0), s.Height(s.Fill), s.MinHeight(0),
						s.Padding(6, 8, 8, 0),
					)).Children(func() {
						ui.Box().Style(s.Of(
							s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0),
							s.Radius(iui.RadiusCard), s.Background(iui.ChatCanvasBg),
							s.Overflow(s.Clip),
						)).Children(func() {
							a.chatRoomPane(st, false)
						})
					})
				})
				return
			}

			// Narrow layout: room list when no room is open, full-screen room with
			// back button when a room is selected.
			ui.Dynamic(func() {
				if st.activeRoomID.Get() == "" {
					ui.Box().Style(s.Of(s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0))).Children(func() {
						a.chatSidebar(st)
					})
					return
				}
				ui.Box().Style(s.Of(
					s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0),
					s.Background(iui.ChatCanvasBg),
				)).Children(func() {
					a.chatRoomPane(st, true)
				})
			})
		})

	})
	a.chatCreateMenuDialog(st, c)
	a.chatDetailDialog(st)
}

type chatSidebarItemKind uint8

const (
	chatSidebarItemLoading chatSidebarItemKind = iota
	chatSidebarItemError
	chatSidebarItemEmpty
	chatSidebarItemPinned
	chatSidebarItemGroup
	chatSidebarItemRoom
)

type chatSidebarItem struct {
	kind         chatSidebarItemKind
	key          string
	errMsg       string
	groupTitle   string
	groupPicture *network.File
	groupKey     string
	groupRooms   []network.ChatRoom
	collapsed    bool
	pinnedRooms  []network.ChatRoom
	room         network.ChatRoom
	myID         string
	pinned       bool
	locale       string
}

func (st *chatStore) sidebarItems(locale string) []chatSidebarItem {
	if st.loadingRooms.Get() {
		return []chatSidebarItem{{kind: chatSidebarItemLoading, key: "__loading__"}}
	}
	if msg := st.errMsg.Get(); msg != "" {
		return []chatSidebarItem{{kind: chatSidebarItemError, key: "__error__", errMsg: msg}}
	}
	rooms := st.rooms.Get()
	summaries := st.summaries.Get()
	filtered := filterChatRooms(sortChatRooms(rooms, summaries), st.filterTab.Get())
	if len(filtered) == 0 {
		return []chatSidebarItem{{kind: chatSidebarItemEmpty, key: "__empty__"}}
	}
	groups := st.groups.Get()
	collapsed := st.collapsedGroups.Get()
	pinnedMap := st.pinnedRoomIDs.Get()
	myID := st.myAccountID()

	items := make([]chatSidebarItem, 0, len(filtered)+4)
	var pinned []network.ChatRoom
	for _, r := range filtered {
		if pinnedMap[r.ID] {
			pinned = append(pinned, r)
		}
	}
	if len(pinned) > 0 {
		items = append(items, chatSidebarItem{
			kind: chatSidebarItemPinned, key: "__pinned__", pinnedRooms: pinned,
		})
	}
	roomItem := func(rm network.ChatRoom) chatSidebarItem {
		return chatSidebarItem{
			kind: chatSidebarItemRoom, key: "room:" + rm.ID, room: rm,
			myID: myID, pinned: pinnedMap[rm.ID], locale: locale,
		}
	}
	sections := buildGroupedChatSections(filtered, groups, summaries)
	for _, cg := range sections.customGroups {
		groupKey := "group:" + cg.group.ID
		items = append(items, chatSidebarItem{
			kind: chatSidebarItemGroup, key: groupKey,
			groupTitle: cg.group.Name, groupKey: groupKey,
			groupRooms: cg.rooms, collapsed: collapsed[groupKey],
		})
		if !collapsed[groupKey] {
			for _, rm := range cg.rooms {
				items = append(items, roomItem(rm))
			}
		}
	}
	for _, rg := range sections.realmGroups {
		groupKey := "realm:" + rg.realmID
		title := rg.realmID
		var pic *network.File
		if rg.realm != nil {
			title = rg.realm.DisplayName()
			pic = rg.realm.Picture
		}
		items = append(items, chatSidebarItem{
			kind: chatSidebarItemGroup, key: groupKey,
			groupTitle: title, groupPicture: pic, groupKey: groupKey,
			groupRooms: rg.rooms, collapsed: collapsed[groupKey],
		})
		if !collapsed[groupKey] {
			for _, rm := range rg.rooms {
				items = append(items, roomItem(rm))
			}
		}
	}
	for _, rm := range sections.ungroupedRooms {
		items = append(items, roomItem(rm))
	}
	return items
}

func (a *App) chatSidebar(st *chatStore) {
	c := ui.Current()
	host := ui.Box().Style(s.Of(
		s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0), s.Background(iui.Base100),
	))
	host.Children(func() {
		sv := iui.ScrollView(iui.ScrollOptions{
			State:  st.listScroll,
			Extent: 24,
			Color:  iui.Base100,
		}, func() {
			bottom := 80 + a.bottomNavClearance(c)
			ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(0, 8, bottom, 8), s.Gap(2))).Children(func() {
				// Top spacer so the first row clears the floating filter pill.
				ui.Box().Style(s.Height(62))

				ui.For(
					func() []chatSidebarItem { return st.sidebarItems(c.Locale()) },
					func(item chatSidebarItem) string { return item.key },
					func(item chatSidebarItem) {
						switch item.kind {
						case chatSidebarItemLoading:
							ui.Box().Style(s.Of(s.Padding(8))).Children(func() {
								iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonFeed, Rows: 4})
							})
						case chatSidebarItemError:
							ui.Box().Style(s.Of(s.Padding(16))).Children(func() {
								iui.EmptyState(iui.EmptyStateOptions{
									Icon:  iui.WarningIcon,
									Title: locales.NavMessages(),
									Body:  item.errMsg,
									Action: func() {
										iui.ButtonPrimary(locales.Retry(), iui.ButtonOptions{
											Size:    iui.SizeSmall,
											OnClick: func() { st.refreshRooms(false) },
										})
									},
								})
							})
						case chatSidebarItemEmpty:
							ui.Box().Style(s.Of(s.Padding(20))).Children(func() {
								iui.EmptyState(iui.EmptyStateOptions{
									Icon:  iui.ChatListIcon,
									Title: locales.ChatEmptyRooms(),
								})
							})
						case chatSidebarItemPinned:
							a.chatPinnedStrip(st, item.pinnedRooms, st.myAccountIDPeek())
						case chatSidebarItemGroup:
							groupRooms := item.groupRooms
							groupTitle := item.groupTitle
							groupPic := item.groupPicture
							groupKey := item.groupKey
							collapsed := item.collapsed
							ui.DynamicOn(
								func() int { return totalUnreadForRooms(groupRooms, st.summaries.Get()) },
								func(unread int) {
									a.chatGroupHeader(groupTitle, groupPic, unread, collapsed, func() {
										st.toggleGroupCollapsed(groupKey)
									})
								},
							)
						case chatSidebarItemRoom:
							a.chatRoomTile(st, item.room, item.myID, item.pinned, item.locale)
						}
					},
				)
			})
		})
		sv.Style(s.Of(s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0)))

		// Floating top pill header (Solian's _ChatListFloatingButtons).
		a.chatSidebarFloatingHeader(st)

		// Filter dropdown popover menu.
		ui.Show(st.filterMenuOpen.Get, func() {
			a.chatFilterMenu(st)
		})

		// Floating '+' FAB at bottom-right of the sidebar (Solian's ChatFabWidget).
		fab := ui.ButtonBase().Label(locales.CreateChatRoom()).Tooltip(locales.CreateChatRoom()).Style(s.Of(
			s.Position(s.Absolute), s.Right(14),
			s.Bottom(func() float32 {
				if a.bottomNavClearance(c) > 0 && !a.bottomNavRetracted() {
					return 82
				}
				return 16
			}),
			s.ZIndex(35),
			s.Width(52), s.Height(52), s.Radius(16),
			s.Align(s.Center), s.Justify(s.Center),
			s.Background(iui.FabBg), s.TextColor(iui.FabInk),
			s.Shadow(s.BoxShadow{Y: 6, Blur: 18, Spread: -4, Color: s.RGBA(0, 0, 0, 0.45)}),
			s.Hover(s.Opacity(0.92)),
			navMotion,
		))
		fab.OnClick(func() { st.refreshRooms(false) })
		fab.Children(func() {
			iui.AddIcon.Element(24).Style(s.Of(s.Width(24), s.Height(24), s.TextColor(iui.FabInk)))
		})
	})
}

func (a *App) chatSidebarFloatingHeader(st *chatStore) {
	c := ui.Current()
	bar := ui.Box().Style(s.Of(
		s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0),
		s.Height(iui.HeaderHeight), s.ZIndex(40),
		s.Padding(12, 12, 4, 12),
	)).PassThrough(true)
	bar.Children(func() {
		// Solian's PillSplitBar: the navigation circle sits at the leading
		// edge, the filter capsule hugs it (4 DIP gap) and takes the room its
		// content needs, and the trailing action is pinned to the far edge.
		ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Width(s.Fill), s.Height(s.Fill),
			s.Align(s.Center), s.Gap(4),
		)).Children(func() {
			// Narrow screens lead the list with the drawer toggle (or the
			// back button when the chat page was pushed), as Solian's
			// PillSplitBar does.
			ui.Show(func() bool { return c.Size().Get().Width < wideBreakpoint }, func() {
				canPop := func() bool { return len(a.routes.Get()) > 1 }
				navBtn := func(label string, icon iui.Icon, onClick func()) {
					btn := ui.ButtonBase().Label(label).Tooltip(label).Style(s.Of(
						s.Width(40), s.Height(40), s.NoShrink(true), s.Radius(iui.RadiusCapsule),
						s.Align(s.Center), s.Justify(s.Center),
						chatFloatSurface, s.TextColor(iui.BaseContent),
						s.Hover(s.Background(iui.PillBg)),
						headerMotion,
					))
					btn.OnClick(onClick)
					btn.Children(func() {
						icon.Element(21).Style(s.Of(s.Width(21), s.Height(21), s.TextColor(iui.BaseContent)))
					})
				}
				ui.Show(canPop, func() {
					navBtn(locales.Back(), iui.ArrowBackIcon, a.popRoute)
				})
				ui.Show(func() bool { return !canPop() }, func() {
					navBtn(locales.OpenNavigation(), iui.MenuIcon, a.toggleMenu)
				})
			})
			// Compact floating filter pill: [inbox] All (no chevron, matching Solian).
			ui.Dynamic(func() {
				tab := st.filterTab.Get()
				label, icon := chatFilterMeta(tab)
				btn := ui.ButtonBase().Label(label).Style(s.Of(
					s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8),
					s.Height(40), s.Width(s.Fit), s.NoShrink(true),
					s.Padding(0, 16), s.Radius(iui.RadiusCapsule),
					chatFloatSurface,
					s.TextColor(iui.BaseContent), s.Font(iui.FontSans),
					s.FontSize(14.5), s.FontWeight(s.Semibold), s.NoWrap(true),
					s.Hover(s.Background(iui.PillBg)),
					s.Pressed(s.Background(iui.Base300)),
					headerMotion,
				))
				btn.OnClick(func() { st.filterMenuOpen.Set(!st.filterMenuOpen.Peek()) })
				btn.Children(func() {
					icon.Element(18).Style(s.Of(s.Width(18), s.Height(18), s.NoShrink(true), s.TextColor(iui.BaseContent)))
					ui.Text(label)
					// Syncing laps the capsule's own outline, as Solian's
					// PillSurface loading ring does.
					ui.Show(func() bool { return st.syncing.Get() || st.loadingRooms.Get() }, func() {
						ring := iui.OutlineSpinner(iui.OutlineSpinnerOptions{
							Label: locales.ChatSyncing(),
						})
						ring.Style(s.Of(
							s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Bottom(0),
							s.ZIndex(1),
							headerMotion,
							s.Enter(s.Opacity(0)),
							s.Exit(s.Opacity(0)),
						))
					})
				})
			})

			// The flexible gap keeps the trailing action at the far edge
			// while the filter capsule stays beside the navigation circle.
			ui.Box().Style(s.Of(s.Grow(1)))

			// Trailing Mark-all-read capsule appears only when unread > 0.
			ui.Dynamic(func() {
				if st.totalUnread() > 0 && st.rich != nil {
					markBtn := ui.ButtonBase().Label(locales.ChatMarkAllRead()).Tooltip(locales.ChatMarkAllRead()).Style(s.Of(
						s.MarginLeft(4),
						s.Width(40), s.Height(40), s.NoShrink(true), s.Radius(iui.RadiusCapsule),
						s.Align(s.Center), s.Justify(s.Center),
						chatFloatSurface, s.TextColor(iui.BaseContent),
						s.Hover(s.Background(iui.PillBg)),
						headerMotion,
					))
					markBtn.OnClick(st.markAllRead)
					markBtn.Children(func() {
						iui.DoneAllIcon.Element(19).Style(s.Of(s.Width(19), s.Height(19)))
					})
				}
			})
		})
	})
}

func (a *App) chatFilterMenu(st *chatStore) {
	panel := ui.Box().Style(s.Of(
		s.Position(s.Absolute), s.Top(58), s.Left(12), s.Width(184), s.ZIndex(50),
		s.Radius(iui.RadiusCard), s.Background(iui.FrameBg), s.Padding(8),
		s.Shadow(s.BoxShadow{Y: 16, Blur: 40, Spread: -12, Color: s.RGBA(0, 0, 0, 0.5)}),
		floatMotion,
		s.Enter(s.Opacity(0), s.Y(-6), s.Scale(0.96), s.Origin(0, 0)),
		s.Exit(s.Opacity(0), s.Y(-6), s.Scale(0.96), s.Origin(0, 0)),
	))
	panel.Children(func() {
		ui.DynamicOn(st.filterTab.Get, func(cur int) {
			ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(2))).Children(func() {
				for _, tab := range []int{chatFilterAll, chatFilterDirect, chatFilterGroup} {
					t := tab
					label, icon := chatFilterMeta(t)
					selected := cur == t
					row := ui.ButtonBase().Label(label).Style(s.Of(
						s.Direction(s.Horizontal), s.Width(s.Fill), s.Height(36),
						s.Padding(0, 10), s.Gap(10), s.Align(s.Center),
						s.Radius(iui.RadiusControl), s.Background(s.Transparent),
						s.When(selected, s.Background(iui.RailActiveBg)),
						s.Hover(s.Background(iui.PillBg)),
						s.Font(iui.FontSans), s.FontSize(13.5), s.TextColor(iui.BaseContent),
					))
					row.OnClick(func() {
						st.filterTab.Set(t)
						st.filterMenuOpen.Set(false)
					})
					row.Children(func() {
						icon.Element(17).Style(s.Of(s.Width(17), s.Height(17), s.TextColor(iui.Dim)))
						ui.Text(label).Style(s.Of(s.Grow(1)))
						if selected {
							iui.CheckIcon.Element(16).Style(s.Of(s.Width(16), s.Height(16), s.TextColor(iui.Primary)))
						}
					})
				}
			})
		})
	})
}

func (a *App) chatPinnedStrip(
	st *chatStore,
	pinned []network.ChatRoom,
	myID string,
) {
	ui.Box().Style(s.Of(s.Width(s.Fill), s.Height(90), s.Padding(4, 0))).Children(func() {
		iui.HScroll(iui.HScrollOptions{
			Gap:      6,
			PaddingX: 4,
			PaddingY: 4,
			Extent:   16,
			Step:     220,
			Color:    iui.Base100,
			Content: func() {
				for _, rm := range pinned {
					room := rm
					ui.Dynamic(func() {
						title := room.TitleFor(myID)
						isActive := room.ID == st.activeRoomID.Get()
						sm := st.summaries.Get()[room.ID]
						hasUnread := sm.HasUnread || sm.UnreadCount > 0

						tile := ui.ButtonBase().Label(title).Style(s.Of(
							s.Direction(s.Vertical), s.Align(s.Center), s.Width(68), s.NoShrink(true),
							s.Padding(4, 2), s.Gap(4), s.Radius(10), s.Background(s.Transparent),
							s.Hover(s.Background(iui.CardBgHover)),
						))
						tile.OnClick(func() { st.selectRoom(room.ID) })
						tile.ContextMenu(func(m *ui.Menu) {
							m.Item(locales.ChatUnpinRoom()).OnClick(func() { st.togglePin(room.ID) })
						})
						tile.Children(func() {
							ring := ui.Box().Style(s.Of(
								s.Width(54), s.Height(54), s.Radius(iui.RadiusCapsule),
								s.Align(s.Center), s.Justify(s.Center),
								s.When(isActive, s.BorderWidth(2), s.BorderColor(iui.Primary)),
							))
							ring.Children(func() {
								a.chatRoomAvatar(room, myID, iui.AvatarLg, false)
							})
							weight := s.Medium
							color := iui.Dim
							if isActive {
								weight = s.Semibold
								color = iui.Primary
							} else if hasUnread {
								weight = s.Semibold
								color = iui.BaseContent
							}
							ui.Text(title).Style(s.Of(
								s.Font(iui.FontSans), s.FontSize(11), s.FontWeight(weight),
								s.TextColor(color), s.SingleLine(true), s.Width(64),
							))
						})
					})
				}
			},
		})
	})
}

func (a *App) chatGroupHeader(title string, picture *network.File, unread int, collapsed bool, onToggle func()) {
	btn := ui.ButtonBase().Label(title).Style(s.Of(
		s.Direction(s.Horizontal), s.Width(s.Fill), s.Padding(8, 12), s.Gap(8),
		s.Align(s.Center), s.Radius(iui.RadiusChip), s.Background(s.Transparent),
		s.Hover(s.Background(iui.CardBgHover)),
	))
	btn.OnClick(onToggle)
	btn.Children(func() {
		if picture != nil {
			remoteAvatar(title, chatFileURL(a.server, picture), iui.AvatarOptions{Size: iui.AvatarXs})
		} else {
			iui.UsersIcon.Element(16).Style(s.Of(s.Width(16), s.Height(16), s.TextColor(iui.Dim)))
		}
		ui.Text(title).Style(s.Of(
			s.Grow(1), s.MinWidth(0), s.Font(iui.FontSans), s.FontSize(12.5),
			s.FontWeight(s.Semibold), s.TextColor(iui.Dim), s.SingleLine(true),
		))
		if unread > 0 {
			label := fmt.Sprintf("%d", unread)
			if unread > 99 {
				label = "99+"
			}
			ui.Box().Style(s.Of(
				s.Padding(1, 6), s.Radius(8), s.Background(iui.Primary),
			)).Children(func() {
				ui.Text(label).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(10.5), s.FontWeight(s.Bold),
					s.TextColor(iui.PrimaryContent),
				))
			})
		}
		chev := iui.ChevronIcon
		if collapsed {
			chev = iui.ChevronRightIcon
		}
		chev.Element(16).Style(s.Of(s.Width(16), s.Height(16), s.TextColor(iui.Faint)))
	})
}

func (a *App) chatRoomTile(
	st *chatStore,
	room network.ChatRoom,
	myID string,
	pinned bool,
	locale string,
) {
	ui.Dynamic(func() {
		title := room.TitleFor(myID)
		sm := st.summaries.Get()[room.ID]
		selected := st.activeRoomID.Get() == room.ID
		now := ui.Current().Now()
		unreadCount := sm.UnreadCount
		if unreadCount == 0 && sm.LastMessage == nil {
			unreadCount = room.UnreadCount
		}
		hasUnread := sm.HasUnread || unreadCount > 0

		bg := s.Transparent
		if selected {
			bg = iui.RailActiveBg.Alpha(0.55)
		}

		tile := ui.ButtonBase().Label(title).Style(s.Of(
			s.Direction(s.Horizontal), s.Width(s.Fill), s.Padding(10, 14), s.Gap(12),
			s.Align(s.Center), s.Radius(iui.RadiusCard), s.Background(bg),
			s.Hover(s.Background(iui.CardBgHover)),
			cardMotion,
		))
		tile.OnClick(func() { st.selectRoom(room.ID) })
		tile.ContextMenu(func(m *ui.Menu) {
			if pinned {
				m.Item(locales.ChatUnpinRoom()).OnClick(func() { st.togglePin(room.ID) })
			} else {
				m.Item(locales.ChatPinRoom()).OnClick(func() { st.togglePin(room.ID) })
			}
			m.Item(locales.CopyLink()).OnClick(func() { ui.Current().WriteClipboard(room.ID) })
		})

		tile.Children(func() {
			a.chatRoomAvatar(room, myID, iui.AvatarLg, true)

			ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(3))).Children(func() {
				// Top row: room title + encryption/public badges + relative time.
				ui.Row().Style(s.Of(
					s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(4),
				)).Children(func() {
					weight := s.Semibold
					if hasUnread {
						weight = s.Bold
					}
					ui.Text(title).Style(s.Of(
						s.Grow(1), s.MinWidth(0), s.Font(iui.FontSans), s.FontSize(14),
						s.FontWeight(weight), s.TextColor(iui.BaseContent), s.SingleLine(true),
					))
					if room.EncryptionMode != 0 {
						iui.LockIcon.Element(13).Style(s.Of(s.Width(13), s.Height(13), s.TextColor(iui.Faint), s.NoShrink(true)))
					}
					if room.IsPublic {
						iui.GlobeIcon.Element(13).Style(s.Of(s.Width(13), s.Height(13), s.TextColor(iui.Faint), s.NoShrink(true)))
					}
					if sm.LastMessage != nil && !sm.LastMessage.CreatedAt.IsZero() {
						timeColor := iui.Faint
						timeWeight := s.Medium
						if hasUnread {
							timeColor = iui.Primary
							timeWeight = s.Semibold
						}
						ui.Text(relativeTime(locale, now, sm.LastMessage.CreatedAt)).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(11.5), s.FontWeight(timeWeight),
							s.TextColor(timeColor), s.NoShrink(true),
						))
					}
				})

				// Bottom row: last message preview / fallback subtitle + unread count.
				ui.Row().Style(s.Of(
					s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(8),
				)).Children(func() {
					preview := chatRoomPreviewText(room, sm, myID)
					subColor := iui.Dim
					subWeight := s.Regular
					if hasUnread {
						subColor = iui.BaseContent
						subWeight = s.Medium
					}
					ui.Text(preview).Style(s.Of(
						s.Grow(1), s.MinWidth(0), s.Font(iui.FontSans), s.FontSize(12.5),
						s.FontWeight(subWeight), s.TextColor(subColor), s.SingleLine(true),
					))
					if unreadCount > 0 {
						badgeText := fmt.Sprintf("%d", unreadCount)
						if unreadCount > 99 {
							badgeText = "99+"
						}
						ui.Box().Style(s.Of(
							s.MinWidth(18), s.Height(18), s.Padding(0, 5), s.NoShrink(true),
							s.Radius(iui.RadiusCapsule), s.Background(iui.Primary),
							s.Align(s.Center), s.Justify(s.Center),
						)).Children(func() {
							ui.Text(badgeText).Style(s.Of(
								s.Font(iui.FontSans), s.FontSize(10.5), s.FontWeight(s.Bold),
								s.TextColor(iui.PrimaryContent),
							))
						})
					}
				})
			})
		})
	})
}

func chatFileURL(server string, f *network.File) string {
	if f == nil {
		return ""
	}
	return network.FileURL(server, f.ID, f.URL)
}

func (a *App) chatRoomAvatar(room network.ChatRoom, myID string, size iui.AvatarSize, showRealmOverlay bool) {
	title := room.TitleFor(myID)
	avatarURL := chatFileURL(a.server, room.AvatarFile(myID))

	px := float32(28)
	switch size {
	case iui.AvatarXs:
		px = 20
	case iui.AvatarMd:
		px = 36
	case iui.AvatarLg:
		px = 48
	}

	box := ui.Box().Style(s.Of(s.Width(px), s.Height(px), s.NoShrink(true)))
	box.Children(func() {
		remoteAvatar(title, avatarURL, iui.AvatarOptions{Size: size})
		if showRealmOverlay && room.Realm != nil {
			realmURL := chatFileURL(a.server, room.Realm.Picture)
			ui.Box().Style(s.Of(
				s.Position(s.Absolute), s.Bottom(-2), s.Right(-2),
				s.Width(20), s.Height(20), s.Radius(iui.RadiusCapsule),
				s.BorderWidth(1.5), s.BorderColor(iui.Base100), s.Overflow(s.Clip),
			)).Children(func() {
				remoteAvatar(room.Realm.DisplayName(), realmURL, iui.AvatarOptions{Size: iui.AvatarXs})
			})
		}
	})
}

func (a *App) chatRoomPane(st *chatStore, showBack bool) {
	c := ui.Current()
	ui.Dynamic(func() {
		room := st.activeRoom()
		if room == nil {
			ui.Box().Style(s.Of(
				s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center),
			)).Children(func() {
				iui.EmptyState(iui.EmptyStateOptions{
					Icon:  iui.ChatListIcon,
					Title: locales.ChatSelectRoom(),
				})
			})
			return
		}

		myID := st.myAccountID()
		roomTitle := room.TitleFor(myID)

		pane := ui.Box().Style(s.Of(
			s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0), s.Background(iui.ChatCanvasBg),
		))
		pane.Children(func() {
			// 1. Scrollable message timeline behind the floating header and composer pills.
			sv := iui.ScrollView(iui.ScrollOptions{
				State:  st.msgScroll,
				Extent: 28,
				Color:  iui.ChatCanvasBg,
			}, func() {
				ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(0, 14))).Children(func() {
					// Top spacer for the floating RoomAppBar pill.
					ui.Box().Style(s.Height(70))

					roomID := room.ID
					ui.DynamicOn(func() int {
						entries := st.messagesByRoom.Get()[roomID]
						if len(entries) > 0 {
							return 2
						}
						if st.loadingMessages.Get() {
							return 0
						}
						return 1
					}, func(state int) {
						switch state {
						case 0:
							iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonFeed, Rows: 4})
							return
						case 1:
							ui.Box().Style(s.Of(
								s.Width(s.Fill), s.Padding(48, 16), s.Align(s.Center), s.Justify(s.Center),
							)).Children(func() {
								iui.EmptyState(iui.EmptyStateOptions{
									Icon:  iui.ChatListIcon,
									Title: locales.ChatEmptyMessages(),
								})
							})
							return
						}

						ui.DynamicOn(
							func() bool { return st.hasMoreOlder.Get()[roomID] },
							func(hasMore bool) {
								if !hasMore {
									return
								}
								ui.DynamicOn(st.loadingOlder.Get, func(loadingOlder bool) {
									label := locales.ChatLoadOlder()
									if loadingOlder {
										label = locales.ChatSyncing()
									}
									ui.Box().Style(s.Of(
										s.Width(s.Fill), s.Padding(4, 0, 12, 0), s.Align(s.Center),
									)).Children(func() {
										iui.ButtonQuiet(label, iui.ButtonOptions{
											Size:     iui.SizeSmall,
											Disabled: loadingOlder,
											OnClick:  func() { st.loadOlderMessages(roomID) },
										})
									})
								})
							},
						)

						ui.DynamicOnFunc(
							func() []chatEntry { return st.messagesByRoom.Get()[roomID] },
							func(entries []chatEntry) {
								byID := make(map[string]network.ChatMessage, len(entries))
								for _, e := range entries {
									if e.msg.ID != "" {
										byID[e.msg.ID] = e.msg
									}
								}

								now := c.Now()
								for i, entry := range entries {
									var prev, next *chatEntry
									if i > 0 {
										prev = &entries[i-1]
									}
									if i+1 < len(entries) {
										next = &entries[i+1]
									}

									if prev == nil || !sameCalendarDay(prev.msg.CreatedAt, entry.msg.CreatedAt) {
										a.chatDateDivider(now, entry.msg.CreatedAt)
									}

									connectsAbove := prev != nil && sameSenderGroup(prev.msg, entry.msg)
									connectsBelow := next != nil && sameSenderGroup(entry.msg, next.msg)
									msgID := entry.msg.ID
									a.chatMessageBubble(st, roomID, entry, byID, connectsAbove, connectsBelow, now)
									// Read-receipt avatars update independently so WS receipts
									// never rebuild the message list or drop focus.
									if msgID != "" && entry.state == chatStateSent {
										ui.Dynamic(func() {
											readMap := st.readReceiptsByRoom.Get()[roomID]
											readers := computeReadReceiptsForMessage(*room, entries, msgID, myID, readMap)
											if len(readers) > 0 {
												a.chatReadReceiptAvatars(readers)
											}
										})
									}
								}
							},
							func(a, b []chatEntry) bool { return reflect.DeepEqual(a, b) },
						)
					})

					// Bottom spacer so the newest message clears the floating composer pill.
					ui.Box().Style(s.Height(func() float32 {
						h := float32(82)
						if st.replyingTo.Get() != nil || st.editingMsg.Get() != nil {
							h += 46
						}
						if st.composerExpanded.Get() {
							h += 216
						}
						if hasVisibleChatActivity(st.activitiesByRoom.Get()[roomID]) {
							h += 26
						}
						return h
					}))
				})
			})
			sv.Style(s.Of(s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0)))

			// 2. Floating full-width RoomAppBar pill at top (exact match of Solian).
			a.chatRoomHeaderPill(st, *room, roomTitle, myID, showBack)
			a.chatCallRoomBanner(room.ID)

			// 3. Optional Room Details popover.
			ui.Show(st.infoOpen.Get, func() {
				a.chatRoomInfoPopover(st, *room, roomTitle, myID)
			})

			// 4. Floating "Jump to latest" button when scrolled up.
			ui.Show(func() bool {
				return st.msgScroll.MaxY()-st.msgScroll.Y() > 160
			}, func() {
				fab := ui.ButtonBase().Label(locales.ChatJumpToLatest()).Style(s.Of(
					s.Position(s.Absolute), s.Right(18), s.Bottom(80), s.ZIndex(25),
					s.Width(36), s.Height(36), s.Radius(iui.RadiusCapsule),
					s.Align(s.Center), s.Justify(s.Center),
					chatFloatSurface, s.TextColor(iui.BaseContent),
					s.Hover(s.Background(iui.PillBg)),
					floatMotion,
					s.Enter(s.Opacity(0), s.Scale(0.85)),
					s.Exit(s.Opacity(0), s.Scale(0.85)),
				)).Tooltip(locales.ChatJumpToLatest())
				fab.OnClick(func() { st.scrollToBottom(true) })
				fab.Children(func() {
					iui.ChevronIcon.Element(20).Style(s.Of(s.Width(20), s.Height(20)))
				})
			})

			// 5. Floating full-width PillSurface composer at bottom.
			a.chatComposerPill(st, room.ID, roomTitle)
		})
	})
}

func (a *App) chatRoomHeaderPill(st *chatStore, room network.ChatRoom, roomTitle, myID string, showBack bool) {
	host := ui.Box().Style(s.Of(
		s.Position(s.Absolute), s.Top(10), s.Left(12), s.Right(12), s.ZIndex(40),
	)).PassThrough(true)
	host.Children(func() {
		ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Width(s.Fill), s.Height(52),
			s.Padding(0, 8, 0, 10), s.Gap(10), s.Align(s.Center),
			s.Radius(iui.RadiusCapsule), chatFloatSurface,
		)).Children(func() {
			if showBack {
				back := ui.ButtonBase().Label(locales.Back()).Style(s.Of(
					s.Width(34), s.Height(34), s.Radius(iui.RadiusCapsule), s.NoShrink(true),
					s.Align(s.Center), s.Justify(s.Center),
					s.Background(s.Transparent), s.TextColor(iui.BaseContent),
					s.Hover(s.Background(iui.PillBg)),
				))
				back.OnClick(func() { st.selectRoom("") })
				back.Children(func() {
					iui.ChevronLeftIcon.Element(22).Style(s.Of(s.Width(22), s.Height(22)))
				})
			}

			a.chatRoomAvatar(room, myID, iui.AvatarSm, false)

			ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(1))).Children(func() {
				ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(5))).Children(func() {
					ui.Text(roomTitle).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(14.5), s.FontWeight(s.Semibold),
						s.LineHeight(1.2), s.TextColor(iui.BaseContent), s.SingleLine(true),
					))
					if room.EncryptionMode != 0 {
						iui.LockIcon.Element(13).Style(s.Of(s.Width(13), s.Height(13), s.TextColor(iui.Faint), s.NoShrink(true)))
					}
				})

				ui.Dynamic(func() {
					subtitle, onlineDot := chatRoomHeaderSubtitle(st, room, myID)
					weakMode := st.wsEnabled && st.wsState.Get() != network.WSStateConnected
					if subtitle == "" && !weakMode {
						return
					}
					ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6))).Children(func() {
						if weakMode {
							ui.Box().Style(s.Of(
								s.Padding(1, 6), s.NoShrink(true),
								s.Radius(iui.RadiusCapsule),
								s.Background(iui.WarningTint),
								s.BorderWidth(1), s.BorderColor(iui.Warning.Alpha(0.45)),
							)).Children(func() {
								ui.Text(locales.WsWeakConnection()).Style(s.Of(
									s.Font(iui.FontSans), s.FontSize(10), s.FontWeight(s.Semibold),
									s.TextColor(iui.BaseContent),
								))
							})
						}
						if onlineDot {
							ui.Box().Style(s.Of(
								s.Width(6), s.Height(6), s.NoShrink(true),
								s.Radius(iui.RadiusCapsule), s.Background(iui.Online),
							))
						}
						if subtitle != "" {
							ui.Text(subtitle).Style(s.Of(
								s.Font(iui.FontSans), s.FontSize(11), s.TextColor(iui.Dim), s.SingleLine(true),
							))
						}
					})
				})
			})

			// Trailing icons inside the same full-width pill.
			headerIcon(locales.Refresh(), iui.RefreshIcon, func() { st.syncLatestMessages(room.ID) })
			headerIcon(locales.ChatRoomInfo(), iui.MoreVerticalIcon, func() {
				st.infoOpen.Set(!st.infoOpen.Peek())
			})
		})
	})
}

func (a *App) chatRoomInfoPopover(st *chatStore, room network.ChatRoom, roomTitle, myID string) {
	panel := ui.Box().Style(s.Of(
		s.Position(s.Absolute), s.Top(68), s.Right(12), s.Width(280), s.ZIndex(50),
		s.Radius(iui.RadiusCard), s.Background(iui.FrameBg), s.Padding(14),
		s.Shadow(s.BoxShadow{Y: 16, Blur: 40, Spread: -12, Color: s.RGBA(0, 0, 0, 0.5)}),
		floatMotion,
		s.Enter(s.Opacity(0), s.Y(-6), s.Scale(0.96), s.Origin(1, 0)),
		s.Exit(s.Opacity(0), s.Y(-6), s.Scale(0.96), s.Origin(1, 0)),
	))
	panel.Children(func() {
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(10))).Children(func() {
			ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(10))).Children(func() {
				a.chatRoomAvatar(room, myID, iui.AvatarMd, false)
				ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
					ui.Text(roomTitle).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(14.5), s.FontWeight(s.Bold),
						s.TextColor(iui.BaseContent), s.SingleLine(true),
					))
					if room.Slug != "" {
						ui.Text("#" + room.Slug).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(11.5), s.TextColor(iui.Faint), s.SingleLine(true),
						))
					}
				})
				closeBtn := ui.ButtonBase().Label(locales.Close()).Style(s.Of(
					s.Width(28), s.Height(28), s.Radius(iui.RadiusCapsule),
					s.Align(s.Center), s.Justify(s.Center),
					s.Background(s.Transparent), s.TextColor(iui.Dim),
					s.Hover(s.Background(iui.PillBg)),
				))
				closeBtn.OnClick(func() { st.infoOpen.Set(false) })
				closeBtn.Children(func() {
					iui.CloseIcon.Element(16).Style(s.Of(s.Width(16), s.Height(16)))
				})
			})
			if desc := strings.TrimSpace(room.Description); desc != "" {
				ui.Text(desc).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(12.5), s.LineHeight(1.45), s.TextColor(iui.Dim),
				))
			}
			if online, ok := st.onlineByRoom.Get()[room.ID]; ok && len(online.OnlineAccounts) > 0 {
				ui.Box().Style(s.Of(s.Width(s.Fill), s.Height(1), s.Background(iui.LineSoft)))
				ui.Text(locales.ChatOnlineCount(online.OnlineCount)).Style(iui.EyebrowStyle)
				ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(6))).Children(func() {
					limit := min(len(online.OnlineAccounts), 6)
					for _, acc := range online.OnlineAccounts[:limit] {
						name := acc.DisplayName()
						var pic *network.File
						if acc.Profile != nil {
							pic = acc.Profile.Picture
						}
						ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8))).Children(func() {
							remoteAvatar(name, chatFileURL(a.server, pic), iui.AvatarOptions{Size: iui.AvatarXs})
							ui.Text(name).Style(s.Of(
								s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.BaseContent), s.SingleLine(true),
							))
						})
					}
				})
			}
		})
	})
}

func (a *App) chatDateDivider(now, when time.Time) {
	label := formatChatDateDivider(now, when)
	ui.Box().Style(s.Of(
		s.Width(s.Fill), s.Padding(12, 0, 8, 0), s.Align(s.Center),
	)).Children(func() {
		ui.Box().Style(s.Of(
			s.Padding(3, 10), s.Radius(iui.RadiusCapsule), s.Background(iui.FrameBg),
		)).Children(func() {
			ui.Text(label).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(11), s.FontWeight(s.Medium), s.TextColor(iui.Faint),
			))
		})
	})
}

// chatMessageBubble is a 1:1 port of Solian's MessageItemDisplayBubble:
// sender name + timestamp sit ABOVE the bubble aligned to the bubble's left
// edge, the 36px avatar sits beside the first bubble of the group, bubbles
// shrink-wrap their content with MessageBubbleShape connected corners, and a
// compact hover action toolbar appears on the right.
func (a *App) chatMessageBubble(
	st *chatStore,
	roomID string,
	entry chatEntry,
	byID map[string]network.ChatMessage,
	connectsAbove, connectsBelow bool,
	now time.Time,
) {
	m := entry.msg
	isOwn := st.isOwnMessage(m)
	showAvatar := !connectsAbove
	hovered := ui.NewSignal(false)

	topPad := float32(8)
	if connectsAbove {
		topPad = 2
	}
	bottomPad := float32(4)
	if connectsBelow {
		bottomPad = 1
	}

	tl := chatBubbleRadius
	if connectsAbove {
		tl = 0
	}
	bl := chatBubbleRadius
	if connectsBelow {
		bl = 0
	}

	bubbleBg := iui.ChatBubbleBg
	if isOwn {
		bubbleBg = iui.ChatBubbleOwnBg
	}

	wrapper := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Padding(topPad, 0, bottomPad, 0),
	))
	wrapper.OnHover(func(in bool) { hovered.Set(in) })
	wrapper.Children(func() {
		// Sender name + timestamp row sits ABOVE the bubble, aligned with the
		// bubble's left edge (avatar gutter + gap = 46px), exact match of Solian.
		if showAvatar {
			ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6),
				s.Padding(0, 0, 4, chatBubbleAvatarSz+chatBubbleAvatarGp),
			)).Children(func() {
				var senderAcc *network.Account
				if m.Sender != nil {
					senderAcc = m.Sender.Account
				}
				accountNameForAccount(senderAcc, m.SenderName(), s.Of(
					s.Font(iui.FontSans), s.FontSize(12.5), s.FontWeight(s.Semibold),
					s.TextColor(iui.Dim), s.SingleLine(true),
				))
				if !m.CreatedAt.IsZero() {
					ui.Text(formatMessageTime(now, m.CreatedAt)).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(10.5), s.TextColor(iui.Faint), s.NoShrink(true),
					))
				}
				if m.EditedAt != nil && !m.IsDeleted() {
					ui.Text("(" + locales.ChatEdited() + ")").Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(10.5), s.TextColor(iui.Faint), s.NoShrink(true),
					))
				}
			})
		}

		// Bubble row: [36px avatar gutter] [shrink-wrapped bubble] [spacer] [hover toolbar].
		ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Start), s.Gap(chatBubbleAvatarGp),
		)).Children(func() {
			gutter := ui.Box().Style(s.Of(
				s.Width(chatBubbleAvatarSz), s.NoShrink(true), s.Align(s.Center),
			))
			if showAvatar {
				gutter.Children(func() {
					name := m.SenderName()
					var pic *network.File
					if m.Sender != nil {
						pic = m.Sender.AvatarFile()
					}
					remoteAvatar(name, chatFileURL(a.server, pic), iui.AvatarOptions{Size: iui.AvatarMd})
				})
			}

			// Shrink-wrapped bubble with MessageBubbleShape connected corners.
			bubble := ui.Column().Style(s.Of(
				s.Width(s.Fit), s.MaxWidth(580), s.MinWidth(0),
				s.Radius(tl, chatBubbleRadius, chatBubbleRadius, bl),
				s.Background(bubbleBg), s.Overflow(s.Clip),
			))
			bubble.ContextMenu(func(menu *ui.Menu) {
				if !m.IsDeleted() && entry.state == chatStateSent {
					menu.Item(locales.ChatReply()).OnClick(func() { st.startReply(m) })
				}
				if strings.TrimSpace(m.Content) != "" && !m.IsDeleted() {
					menu.Item(locales.ChatCopyText()).OnClick(func() { ui.Current().WriteClipboard(m.Content) })
				}
				if st.rich != nil && !m.IsDeleted() && entry.state == chatStateSent && m.ID != "" {
					for _, r := range defaultChatReactions {
						sym := r.symbol
						menu.Item(r.emoji + " " + r.label).OnClick(func() {
							st.toggleReaction(roomID, m.ID, sym)
						})
					}
				}
				if isOwn && !m.IsDeleted() && entry.state == chatStateSent && st.rich != nil {
					menu.Item(locales.ChatEdit()).OnClick(func() { st.startEdit(m) })
				}
				if (isOwn && !m.IsDeleted() && st.rich != nil) || entry.state == chatStateFailed {
					menu.Item(locales.ChatDelete()).OnClick(func() { st.deleteMessage(roomID, entry) })
				}
			})

			bubble.Children(func() {
				// Reply quote band at the top of the bubble (full-bleed, matching Solian).
				if quoted := resolveQuotedMessage(m, byID); quoted != nil {
					ui.Column().Style(s.Of(
						s.Width(s.Fill), s.Padding(6, 12), s.Gap(2),
						s.Background(iui.Base200Soft),
						s.BorderWidth(0, 0, 1, 0), s.BorderColor(iui.LineSoft),
					)).Children(func() {
						ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4))).Children(func() {
							iui.ReplyArrowIcon.Element(13).Style(s.Of(s.Width(13), s.Height(13), s.TextColor(iui.Dim), s.NoShrink(true)))
							ui.Text(locales.ChatReplyingTo(quoted.SenderName())).Style(s.Of(
								s.Font(iui.FontSans), s.FontSize(11.5), s.FontWeight(s.Medium),
								s.TextColor(iui.Dim), s.SingleLine(true),
							))
						})
						snippet := strings.TrimSpace(quoted.Content)
						if quoted.IsDeleted() {
							snippet = locales.ChatMessageDeleted()
						} else if snippet == "" && len(quoted.Attachments) > 0 {
							snippet = locales.ChatAttachment()
						}
						if snippet != "" {
							ui.Text(snippet).Style(s.Of(
								s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim), s.SingleLine(true),
							))
						}
					})
				}

				// Attachments sit full-bleed directly in the bubble (matching Solian's
				// MessageItemDisplayBubble), clipped by the bubble's own MessageBubbleShape
				// corners instead of sitting inside the text body's padding.
				hasBodyText := m.IsDeleted() ||
					(m.IsEncrypted && strings.TrimSpace(m.Content) == "") ||
					strings.TrimSpace(m.Content) != ""
				hasReactions := len(m.ReactionsCount) > 0 && !m.IsDeleted()
				hasStatus := entry.state == chatStateSending || entry.state == chatStateFailed
				hasBodyBlock := hasBodyText || hasReactions || hasStatus

				if !m.IsDeleted() && len(m.Attachments) > 0 {
					a.chatMessageAttachments(m.Attachments, hasBodyBlock)
				}

				if hasBodyBlock {
					// Body padding matches Solian's compact bubble rhythm.
					ui.Column().Style(s.Of(s.Padding(7, 12), s.Gap(4))).Children(func() {
						switch {
						case m.IsDeleted():
							ui.Text(locales.ChatMessageDeleted()).Style(s.Of(
								s.Font(iui.FontSans), s.FontSize(13.5), s.TextColor(iui.Faint),
							))
						case m.IsEncrypted && strings.TrimSpace(m.Content) == "":
							ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(5))).Children(func() {
								iui.LockIcon.Element(14).Style(s.Of(s.Width(14), s.Height(14), s.TextColor(iui.Faint)))
								ui.Text(locales.ChatMessageEncrypted()).Style(s.Of(
									s.Font(iui.FontSans), s.FontSize(13.5), s.TextColor(iui.Faint),
								))
							})
						case strings.TrimSpace(m.Content) != "":
							content := strings.TrimSpace(m.Content)
							if looksLikeMarkdown(content) {
								iui.MarkdownContent(content, a.md)
							} else {
								ui.Text(content).Style(s.Of(
									s.Font(iui.FontSans), s.FontSize(14), s.LineHeight(1.42),
									s.TextColor(iui.BaseContent),
								))
							}
						}

						if hasReactions {
							a.chatMessageReactions(st, roomID, m)
						}

						if entry.state == chatStateSending {
							ui.Text(locales.ChatSending()).Style(s.Of(
								s.Font(iui.FontSans), s.FontSize(10.5), s.TextColor(iui.Faint),
							))
						} else if entry.state == chatStateFailed {
							ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8))).Children(func() {
								ui.Text(locales.ChatSendFailed()).Style(s.Of(
									s.Font(iui.FontSans), s.FontSize(11), s.FontWeight(s.Medium), s.TextColor(iui.Error),
								))
								retryBtn := ui.ButtonBase().Label(locales.Retry()).Style(s.Of(
									s.Padding(1, 6), s.Radius(6), s.Background(iui.ErrorSoft),
									s.Font(iui.FontSans), s.FontSize(11), s.FontWeight(s.Semibold), s.TextColor(iui.Error),
								))
								nonce := m.ClientMessageID
								retryBtn.OnClick(func() { st.retrySend(roomID, nonce) })
								retryBtn.Children(func() { ui.Text(locales.Retry()) })
							})
						}
					})
				}
			})

			// Spacer pushes hover quick-action pill to the right edge of the row.
			ui.Box().Style(s.Of(s.Grow(1), s.MinWidth(8)))

			// Hover quick-action pill toolbar (matching Solian's desktop hover bar).
			ui.Show(func() bool {
				return hovered.Get() && !m.IsDeleted() && entry.state == chatStateSent
			}, func() {
				bar := ui.Row().Style(s.Of(
					s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(2), s.NoShrink(true),
					s.Padding(2, 4), s.Radius(iui.RadiusCapsule), s.Background(iui.FrameBg),
					floatMotion,
					s.Enter(s.Opacity(0), s.Scale(0.95)),
					s.Exit(s.Opacity(0), s.Scale(0.95)),
				))
				bar.Children(func() {
					quickBtn := func(label string, icon iui.Icon, onClick func()) {
						b := ui.ButtonBase().Label(label).Tooltip(label).Style(s.Of(
							s.Width(28), s.Height(28), s.Radius(iui.RadiusCapsule),
							s.Align(s.Center), s.Justify(s.Center),
							s.Background(s.Transparent), s.TextColor(iui.Dim),
							s.Hover(s.Background(iui.PillBg), s.TextColor(iui.BaseContent)),
						))
						b.OnClick(onClick)
						b.Children(func() { icon.Element(16).Style(s.Of(s.Width(16), s.Height(16))) })
					}
					quickBtn(locales.ChatReply(), iui.ReplyArrowIcon, func() { st.startReply(m) })
					if st.rich != nil && m.ID != "" {
						quickBtn("❤️", iui.SmilePlusIcon, func() { st.toggleReaction(roomID, m.ID, "heart") })
					}
					if isOwn && st.rich != nil {
						quickBtn(locales.ChatEdit(), iui.EditIcon, func() { st.startEdit(m) })
					}
				})
			})
		})
	})
}

func (a *App) chatMessageAttachments(atts []network.Attachment, hasBodyBlock bool) {
	var images []network.Attachment
	var files []network.Attachment
	for _, att := range atts {
		if att.IsImage() {
			images = append(images, att)
		} else {
			files = append(files, att)
		}
	}
	if len(images) == 1 {
		img := images[0]
		url := network.AttachmentURL(a.server, img)
		ratio := network.ImageRatio(img)
		w := float32(280)
		h := w / ratio
		if h > 320 {
			h = 320
			w = h * ratio
		}
		if h < 120 {
			h = 120
		}
		// Single image snaps full-bleed to the bubble's own clipped edges (0 padding, 0 inner radius).
		btn := ui.ButtonBase().Label(img.Name).Style(s.Of(
			s.Width(w), s.Height(h), s.Radius(0), s.Overflow(s.Clip),
			s.Background(iui.Base200), s.Padding(0),
		))
		btn.OnClick(func() { a.openLightbox(images, 0) })
		btn.Children(func() {
			netimage.Image(url, netimage.Options{
				Fit:      ui.Cover,
				Blurhash: img.BlurHash(),
			}).Style(s.Of(s.Width(s.Fill), s.Height(s.Fill)))
		})
	} else if len(images) > 1 {
		bottomPad := float32(8)
		if hasBodyBlock {
			bottomPad = 4
		}
		ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Wrap(true), s.Gap(4),
			s.Padding(6, 6, bottomPad, 6),
		)).Children(func() {
			for idx, img := range images {
				i := idx
				url := network.AttachmentURL(a.server, img)
				btn := ui.ButtonBase().Label(img.Name).Style(s.Of(
					s.Width(180), s.Height(140), s.Radius(10), s.Overflow(s.Clip),
					s.Background(iui.Base200), s.Padding(0),
				))
				btn.OnClick(func() { a.openLightbox(images, i) })
				btn.Children(func() {
					netimage.Image(url, netimage.Options{
						Fit:      ui.Cover,
						Blurhash: img.BlurHash(),
					}).Style(s.Of(s.Width(s.Fill), s.Height(s.Fill)))
				})
			}
		})
	}
	if len(files) > 0 {
		bottomPad := float32(6)
		if hasBodyBlock {
			bottomPad = 2
		}
		ui.Column().Style(s.Of(s.Gap(4), s.Padding(6, 8, bottomPad, 8))).Children(func() {
			for _, f := range files {
				file := f
				url := network.AttachmentURL(a.server, file)
				row := ui.ButtonBase().Label(file.Name).Style(s.Of(
					s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8),
					s.Padding(6, 10), s.Radius(10), s.Background(iui.Base200Soft),
					s.Hover(s.Background(iui.PillBg)),
				))
				row.OnClick(func() {
					if url != "" {
						ui.Current().OpenURL(url)
					}
				})
				row.Children(func() {
					iui.ExternalIcon.Element(14).Style(s.Of(s.Width(14), s.Height(14), s.TextColor(iui.Dim)))
					name := file.Name
					if name == "" {
						name = locales.ChatAttachment()
					}
					ui.Text(name).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.BaseContent), s.SingleLine(true),
					))
				})
			}
		})
	}
}

func (a *App) chatMessageReactions(st *chatStore, roomID string, m network.ChatMessage) {
	keys := make([]string, 0, len(m.ReactionsCount))
	for k, n := range m.ReactionsCount {
		if n > 0 {
			keys = append(keys, k)
		}
	}
	if len(keys) == 0 {
		return
	}
	sort.Strings(keys)

	ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Wrap(true), s.Gap(4), s.PaddingTop(2))).Children(func() {
		for _, k := range keys {
			sym := k
			count := m.ReactionsCount[sym]
			mine := m.ReactionsMade[sym]
			bg := iui.Base200Soft
			border := s.Transparent
			fg := iui.Dim
			if mine {
				bg = iui.PrimarySoft
				border = iui.Primary
				fg = iui.Primary
			}
			chip := ui.ButtonBase().Label(sym).Style(s.Of(
				s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4),
				s.Padding(2, 8), s.Radius(iui.RadiusCapsule),
				s.Background(bg), s.BorderWidth(1), s.BorderColor(border),
				s.Hover(s.Background(iui.PillBg)),
			))
			chip.OnClick(func() { st.toggleReaction(roomID, m.ID, sym) })
			chip.Children(func() {
				ui.Text(reactionDisplaySymbol(sym)).Style(s.Of(s.FontSize(12)))
				ui.Textf("%d", count).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(11), s.FontWeight(s.Semibold), s.TextColor(fg),
				))
			})
		}
	})
}

func hasVisibleChatActivity(activities []chatActivityStatus) bool {
	for _, act := range activities {
		if act.activityType == "typing" || act.activityType == "speaking" {
			return true
		}
	}
	return false
}

type chatActivityGroup struct {
	activityType string
	items        []chatActivityStatus
}

func groupChatActivities(activities []chatActivityStatus) []chatActivityGroup {
	byType := map[string][]chatActivityStatus{}
	for _, act := range activities {
		if act.activityType == "uploading" {
			continue
		}
		if act.activityType != "typing" && act.activityType != "speaking" {
			continue
		}
		byType[act.activityType] = append(byType[act.activityType], act)
	}
	if len(byType) == 0 {
		return nil
	}
	order := []string{"typing", "speaking"}
	groups := make([]chatActivityGroup, 0, len(byType))
	for _, kind := range order {
		if items := byType[kind]; len(items) > 0 {
			groups = append(groups, chatActivityGroup{activityType: kind, items: items})
		}
	}
	return groups
}

func formatChatActivityLine(activityType string, items []chatActivityStatus) string {
	names := make([]string, 0, len(items))
	for _, it := range items {
		names = append(names, it.senderName())
	}
	joined := strings.Join(names, ", ")
	if activityType == "speaking" {
		if len(items) > 1 {
			return locales.ChatSpeakingMany(joined)
		}
		return locales.ChatSpeakingOne(joined)
	}
	if len(items) > 1 {
		return locales.ChatTypingMany(joined)
	}
	return locales.ChatTypingOne(joined)
}

func computeReadReceiptsForMessage(
	room network.ChatRoom,
	entries []chatEntry,
	targetMsgID string,
	myID string,
	readMap map[string]time.Time,
) []network.ChatMember {
	if !room.ReadReceiptsPublic() || targetMsgID == "" || len(room.Members) == 0 || len(entries) == 0 {
		return nil
	}
	var readers []network.ChatMember
	for _, m := range room.Members {
		if m.AccountID == "" || m.AccountID == myID {
			continue
		}
		var lastReadAt time.Time
		if ts, ok := readMap[m.AccountID]; ok && !ts.IsZero() {
			lastReadAt = ts
		} else if m.LastReadAt != nil && !m.LastReadAt.IsZero() {
			lastReadAt = m.LastReadAt.UTC()
		} else {
			continue
		}
		boundary := ""
		for _, e := range entries {
			if e.state != chatStateSent || e.msg.ID == "" || e.msg.CreatedAt.IsZero() {
				continue
			}
			if !e.msg.CreatedAt.UTC().After(lastReadAt) {
				boundary = e.msg.ID
			}
		}
		if boundary == targetMsgID {
			readers = append(readers, m)
		}
	}
	return readers
}

func (a *App) chatReadReceiptAvatars(readers []network.ChatMember) {
	const (
		maxAvatars = 2
		avatarPx   = float32(16)
		overlap    = float32(4)
	)
	names := make([]string, 0, len(readers))
	for _, m := range readers {
		names = append(names, m.DisplayName())
	}
	tip := locales.ChatReadBy(strings.Join(names, ", "))

	visible := readers
	extra := 0
	if len(readers) > maxAvatars {
		visible = readers[:maxAvatars]
		extra = len(readers) - maxAvatars
	}
	row := ui.Row().Style(s.Of(
		s.Direction(s.Horizontal), s.Align(s.Center),
		s.Padding(2, 0, 2, chatBubbleAvatarSz+chatBubbleAvatarGp),
	)).Tooltip(tip)
	row.Children(func() {
		for i, m := range visible {
			ml := float32(0)
			if i > 0 {
				ml = -overlap
			}
			name := m.DisplayName()
			url := chatFileURL(a.server, m.AvatarFile())
			ui.Box().Style(s.Of(
				s.MarginLeft(ml), s.Width(avatarPx), s.Height(avatarPx),
				s.Radius(avatarPx/2), s.Overflow(s.Clip), s.NoShrink(true),
				s.BorderWidth(1), s.BorderColor(iui.ChatCanvasBg),
			)).Children(func() {
				dashCircleAvatar(name, url, avatarPx)
			})
		}
		if extra > 0 {
			ui.Box().Style(s.Of(
				s.MarginLeft(-overlap), s.MinWidth(avatarPx), s.Height(avatarPx),
				s.Padding(0, 4), s.Radius(avatarPx/2), s.NoShrink(true),
				s.Background(iui.Base200), s.Align(s.Center), s.Justify(s.Center),
				s.BorderWidth(1), s.BorderColor(iui.ChatCanvasBg),
			)).Children(func() {
				ui.Textf("+%d", extra).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(9.5), s.FontWeight(s.Bold), s.TextColor(iui.Dim),
				))
			})
		}
	})
}

func (a *App) chatActivityIndicator(st *chatStore, roomID string) {
	ui.Show(func() bool {
		return hasVisibleChatActivity(st.activitiesByRoom.Get()[roomID])
	}, func() {
		bar := ui.Column().Style(s.Of(
			s.Width(s.Fill), s.Padding(0, 12, 2, 12), s.Gap(2),
			floatMotion,
			s.Enter(s.Opacity(0), s.Y(6)),
			s.Exit(s.Opacity(0), s.Y(6)),
		))
		bar.Children(func() {
			ui.Dynamic(func() {
				groups := groupChatActivities(st.activitiesByRoom.Get()[roomID])
				for _, g := range groups {
					ui.Row().Style(s.Of(
						s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6),
					)).Children(func() {
						ui.Row().Style(s.Of(
							s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(2), s.NoShrink(true),
						)).Children(func() {
							for i := 0; i < 3; i++ {
								ui.Box().Style(s.Of(
									s.Width(4), s.Height(4), s.Radius(2), s.Background(iui.Dim),
								))
							}
						})
						ui.Text(formatChatActivityLine(g.activityType, g.items)).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(11.5), s.FontWeight(s.Medium),
							s.TextColor(iui.Dim), s.SingleLine(true),
						))
					})
				}
			})
		})
	})
}

func (a *App) chatComposerPill(st *chatStore, roomID, roomTitle string) {
	host := ui.Column().Style(s.Of(
	host := ui.AnimatedView(ui.SmoothSpring(300 * time.Millisecond)).Style(s.Of(
		s.Position(s.Absolute), s.Left(12), s.Right(12), s.Bottom(12), s.ZIndex(30),
		s.Gap(4),
	)).PassThrough(true)
	host.Children(func() {
		a.chatActivityIndicator(st, roomID)
		ui.Column().Style(s.Of(
			s.Width(s.Fill), s.Radius(24), chatFloatSurface,
			s.Padding(6, 8), s.Gap(6),
		)).Children(func() {
			// Reply / Edit context banner.
			ui.Dynamic(func() {
				reply := st.replyingTo.Get()
				editing := st.editingMsg.Get()
				if reply == nil && editing == nil {
					return
				}
				icon := iui.ReplyArrowIcon
				title := ""
				snippet := ""
				if reply != nil {
					title = locales.ChatReplyingTo(reply.SenderName())
					snippet = strings.TrimSpace(reply.Content)
				} else if editing != nil {
					icon = iui.EditIcon
					title = locales.ChatEditing()
					snippet = strings.TrimSpace(editing.Content)
				}
				ui.Row().Style(s.Of(
					s.Direction(s.Horizontal), s.Width(s.Fill), s.Padding(6, 10), s.Gap(8),
					s.Align(s.Center), s.Radius(iui.RadiusControl), s.Background(iui.CardBg),
				)).Children(func() {
					icon.Element(16).Style(s.Of(s.Width(16), s.Height(16), s.TextColor(iui.Primary), s.NoShrink(true)))
					ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(1))).Children(func() {
						ui.Text(title).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(12), s.FontWeight(s.Semibold),
							s.TextColor(iui.BaseContent), s.SingleLine(true),
						))
						if snippet != "" {
							ui.Text(snippet).Style(s.Of(
								s.Font(iui.FontSans), s.FontSize(11.5), s.TextColor(iui.Dim), s.SingleLine(true),
							))
						}
					})
					closeBtn := ui.ButtonBase().Label(locales.Close()).Style(s.Of(
						s.Width(24), s.Height(24), s.Radius(iui.RadiusCapsule),
						s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true),
						s.Background(s.Transparent), s.TextColor(iui.Dim),
						s.Hover(s.Background(iui.PillBg)),
					))
					closeBtn.OnClick(st.cancelComposerAction)
					closeBtn.Children(func() {
						iui.CloseIcon.Element(15).Style(s.Of(s.Width(15), s.Height(15)))
					})
				})
			})

			// Pending attachments sit above the input row, each showing its upload.
			ui.Show(func() bool { return len(st.attachments.Get()) > 0 }, func() {
				ui.Box().Style(s.Of(s.Width(s.Fill), s.Padding(2, 4, 0, 4))).Children(func() {
					a.attachmentStrip(st.attachments, "chat_message", true)
				})
			})

			// Single-row floating PillSurface composer: [+] [attach] [frameless input] [send icon].
			ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Width(s.Fill), s.Padding(6, 10), s.Gap(8),
				s.Align(s.Center), s.Radius(iui.RadiusControl), s.Background(iui.CardBg),
			)).Children(func() {
				addBtn := ui.ButtonBase().Label(locales.MoreOptions()).Tooltip(locales.MoreOptions()).Style(s.Of(
					s.Width(36), s.Height(36), s.Radius(iui.RadiusCapsule), s.NoShrink(true),
					s.Align(s.Center), s.Justify(s.Center),
					s.Background(s.Transparent), s.TextColor(iui.Dim),
					s.Hover(s.Background(iui.PillBg), s.TextColor(iui.BaseContent)),
				))
				closeBtn.OnClick(st.cancelComposerAction)
				closeBtn.Children(func() {
					iui.CloseIcon.Element(15).Style(s.Of(s.Width(15), s.Height(15)))
				})
				addBtn.Children(func() {
					ui.Dynamic(func() {
						if st.composerExpanded.Get() {
							iui.CloseIcon.Element(20).Style(s.Of(s.Width(20), s.Height(20)))
							return
						}
						iui.AddIcon.Element(20).Style(s.Of(s.Width(20), s.Height(20)))
					})
				})

				ui.TextInput(st.draft).
					Placeholder(locales.ChatMessageHint(roomTitle)).
					OnChange(func() {
						if strings.TrimSpace(st.draft.Peek()) != "" {
							st.sendTypingStatus(roomID)
						}
					}).
					OnPaste(st.pasteAttachments).
					OnSubmit(st.submitComposer).
					Style(s.Of(
						s.Grow(1), s.MinWidth(0), s.Height(36),
						s.Background(s.Transparent), s.BorderWidth(0),
						s.Padding(7, 4),
						s.Font(iui.FontSans), s.FontSize(14), s.TextColor(iui.BaseContent),
					))

				sendBtn := ui.ButtonBase().Label(locales.ChatSend()).Tooltip(locales.ChatSend()).Style(s.Of(
					s.Width(36), s.Height(36), s.Radius(iui.RadiusCapsule), s.NoShrink(true),
					s.Align(s.Center), s.Justify(s.Center),
					s.Background(s.Transparent), s.TextColor(iui.Primary),
					s.Hover(s.Background(iui.PillBg)),
				))
				sendBtn.OnClick(st.submitComposer)
				sendBtn.Children(func() {
					iui.SendIcon.Element(20).Style(s.Of(s.Width(20), s.Height(20)))
				})
			})

			// Expandable composer drawer inside the same PillSurface, matching
			// Solian's _ExpandedSection (Actions / Formatting / Emoji tabs).
			ui.Show(st.composerExpanded.Get, func() {
				a.chatComposerExpandedDrawer(st)
			})
		})
	})
}

func (a *App) chatComposerExpandedDrawer(st *chatStore) {
	insertDraft := func(snippet string) {
		cur := st.draft.Peek()
		if cur != "" && !strings.HasSuffix(cur, " ") && !strings.HasSuffix(cur, "\n") {
			cur += " "
		}
		st.draft.Set(cur + snippet)
	}

	drawer := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Padding(4, 4, 6, 4), s.Gap(8),
		floatMotion,
		s.Enter(s.Opacity(0), s.Y(8)),
		s.Exit(s.Opacity(0), s.Y(8)),
	))
	drawer.Children(func() {
		ui.Box().Style(s.Of(s.Width(s.Fill), s.Height(1), s.Background(iui.LineSoft)))

		// Tab strip matching Solian's compact 32px expanded section tabs.
		ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Width(s.Fill), s.Gap(4), s.Align(s.Center),
		)).Children(func() {
			tabs := []struct {
				idx   int
				label string
				icon  iui.Icon
			}{
				{0, "Quick", iui.EditIcon},
				{1, "Emoji", iui.SmilePlusIcon},
			}
			ui.Dynamic(func() {
				cur := st.composerTab.Get()
				for _, tb := range tabs {
					tab := tb
					active := cur == tab.idx
					bg := s.Transparent
					fg := iui.Dim
					if active {
						bg = iui.RailActiveBg.Alpha(0.65)
						fg = iui.BaseContent
					}
					btn := ui.ButtonBase().Label(tab.label).Style(s.Of(
						s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6),
						s.Height(30), s.Padding(0, 12), s.Radius(iui.RadiusCapsule),
						s.Background(bg), s.TextColor(fg),
						s.Hover(s.Background(iui.PillBg)),
						s.Font(iui.FontSans), s.FontSize(12.5), s.FontWeight(s.Semibold),
					))
					btn.OnClick(func() { st.composerTab.Set(tab.idx) })
					btn.Children(func() {
						tab.icon.Element(15).Style(s.Of(s.Width(15), s.Height(15)))
						ui.Text(tab.label)
					})
				}
			})
		})

		// Tab content grid.
		ui.Dynamic(func() {
			if st.composerTab.Get() == 1 {
				emojis := []string{
					"👍", "❤️", "😂", "🎉", "🙏", "✨", "🔥", "👀",
					"😮", "😢", "🤔", "😎", "🥳", "🫡", "💯", "🌙",
				}
				ui.Row().Style(s.Of(
					s.Direction(s.Horizontal), s.Wrap(true), s.Gap(6), s.Padding(4, 2),
				)).Children(func() {
					for _, em := range emojis {
						e := em
						tile := ui.ButtonBase().Label(e).Style(s.Of(
							s.Width(44), s.Height(40), s.Radius(12),
							s.Align(s.Center), s.Justify(s.Center),
							s.Background(iui.CardBg), s.Hover(s.Background(iui.PillBg)),
						))
						tile.OnClick(func() { insertDraft(e) })
						tile.Children(func() {
							ui.Text(e).Style(s.Of(s.FontSize(20)))
						})
					}
				})
				return
			}

			actions := []struct {
				label   string
				icon    iui.Icon
				snippet string
			}{
				{"Code", iui.CodeIcon, "```\n\n```"},
				{"Quote", iui.ReplyArrowIcon, "> "},
				{"Link", iui.ExternalIcon, "[title](https://)"},
				{"Bold", iui.EditIcon, "**text**"},
			}
			ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Wrap(true), s.Gap(8), s.Padding(4, 2),
			)).Children(func() {
				for _, act := range actions {
					item := act
					card := ui.ButtonBase().Label(item.label).Style(s.Of(
						s.Direction(s.Vertical), s.Align(s.Center), s.Justify(s.Center),
						s.Width(84), s.Height(72), s.Gap(6),
						s.Radius(iui.RadiusControl), s.Background(iui.CardBg),
						s.Hover(s.Background(iui.PillBg)),
					))
					card.OnClick(func() { insertDraft(item.snippet) })
					card.Children(func() {
						item.icon.Element(20).Style(s.Of(s.Width(20), s.Height(20), s.TextColor(iui.BaseContent)))
						ui.Text(item.label).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim),
						))
					})
				}
			})
		})
	})
}

func chatFilterMeta(tab int) (string, iui.Icon) {
	switch tab {
	case chatFilterDirect:
		return locales.ChatTabDirect(), iui.UserIcon
	case chatFilterGroup:
		return locales.ChatTabGroup(), iui.UsersIcon
	default:
		return locales.ChatTabAll(), iui.InboxIcon
	}
}

func totalUnreadForRooms(rooms []network.ChatRoom, summaries map[string]network.ChatSummary) int {
	total := 0
	for _, r := range rooms {
		total += summaries[r.ID].UnreadCount
	}
	return total
}

func chatRoomPreviewText(room network.ChatRoom, sm network.ChatSummary, myID string) string {
	if sm.LastMessage != nil {
		m := sm.LastMessage
		prefix := ""
		if !room.IsDirect() && m.Sender != nil {
			prefix = m.Sender.DisplayName() + ": "
		}
		if m.IsDeleted() {
			return prefix + locales.ChatMessageDeleted()
		}
		if text := strings.TrimSpace(m.Content); text != "" {
			text = strings.ReplaceAll(text, "\n", " ")
			return prefix + text
		}
		if m.IsEncrypted {
			return prefix + locales.ChatMessageEncrypted()
		}
		if n := len(m.Attachments); n == 1 {
			return prefix + locales.ChatAttachment()
		} else if n > 1 {
			return prefix + locales.ChatAttachmentsCount(n)
		}
	}
	if room.IsDirect() && strings.TrimSpace(room.Description) == "" {
		others := room.OtherMembers(myID)
		if len(others) > 0 {
			handles := make([]string, 0, len(others))
			for i := range others {
				if h := others[i].Handle(); h != "" {
					handles = append(handles, h)
				}
			}
			if len(handles) > 0 {
				return strings.Join(handles, ", ")
			}
		}
	}
	if desc := strings.TrimSpace(room.Description); desc != "" {
		return desc
	}
	return locales.ChatNoDescription()
}

func chatRoomHeaderSubtitle(st *chatStore, room network.ChatRoom, myID string) (string, bool) {
	if st.syncing.Get() || st.wsState.Get() == network.WSStateReconnecting {
		return locales.ChatSyncing(), false
	}
	online, hasOnline := st.onlineByRoom.Get()[room.ID]
	if room.IsDirect() {
		if hasOnline && online.DirectMessageStatus != nil {
			ds := online.DirectMessageStatus
			if strings.TrimSpace(ds.Label) != "" {
				return strings.TrimSpace(ds.Label), ds.IsOnline
			}
			if ds.IsOnline {
				return locales.ChatOnlineCount(1), true
			}
		}
		others := room.OtherMembers(myID)
		if len(others) > 0 {
			if h := others[0].Handle(); h != "" {
				return h, false
			}
		}
		return "", false
	}
	if hasOnline && online.OnlineCount > 0 {
		return locales.ChatOnlineCount(online.OnlineCount), online.OnlineCount >= 2
	}
	if len(room.Members) > 0 {
		return locales.ChatMembersCount(len(room.Members)), false
	}
	if desc := strings.TrimSpace(room.Description); desc != "" {
		return desc, false
	}
	return "", false
}

func sameCalendarDay(a, b time.Time) bool {
	if a.IsZero() || b.IsZero() {
		return true
	}
	al, bl := a.Local(), b.Local()
	return al.Year() == bl.Year() && al.YearDay() == bl.YearDay()
}

func sameSenderGroup(prev, cur network.ChatMessage) bool {
	if !sameCalendarDay(prev.CreatedAt, cur.CreatedAt) {
		return false
	}
	if prev.SenderID != "" && cur.SenderID != "" {
		if prev.SenderID != cur.SenderID {
			return false
		}
	} else if prev.SenderAccountID() != "" && cur.SenderAccountID() != "" {
		if prev.SenderAccountID() != cur.SenderAccountID() {
			return false
		}
	} else {
		return false
	}
	diff := cur.CreatedAt.Sub(prev.CreatedAt)
	return diff >= 0 && diff <= chatGroupWindow
}

func formatChatDateDivider(now, when time.Time) string {
	if when.IsZero() {
		return locales.ChatToday()
	}
	nl, wl := now.Local(), when.Local()
	if nl.Year() == wl.Year() && nl.YearDay() == wl.YearDay() {
		return locales.ChatToday()
	}
	y := nl.AddDate(0, 0, -1)
	if y.Year() == wl.Year() && y.YearDay() == wl.YearDay() {
		return locales.ChatYesterday()
	}
	if nl.Year() == wl.Year() {
		return wl.Format("01/02")
	}
	return wl.Format("2006/01/02")
}

func formatMessageTime(now, when time.Time) string {
	wl := when.Local()
	if now.Sub(when) > 365*24*time.Hour {
		return wl.Format("2006/01/02 15:04")
	}
	if !sameCalendarDay(now, when) {
		return wl.Format("01/02 15:04")
	}
	return wl.Format("15:04")
}

func resolveQuotedMessage(m network.ChatMessage, byID map[string]network.ChatMessage) *network.ChatMessage {
	if m.RepliedMessage != nil {
		return m.RepliedMessage
	}
	if m.RepliedMessageID != nil && *m.RepliedMessageID != "" {
		if found, ok := byID[*m.RepliedMessageID]; ok {
			return &found
		}
	}
	return nil
}

func looksLikeMarkdown(s string) bool {
	return strings.ContainsAny(s, "*_`[]#>") || strings.Contains(s, "http://") || strings.Contains(s, "https://")
}

type chatReactionOption struct {
	symbol string
	emoji  string
	label  string
}

var defaultChatReactions = []chatReactionOption{
	{symbol: "thumb_up", emoji: "👍", label: "Like"},
	{symbol: "heart", emoji: "❤️", label: "Love"},
	{symbol: "laugh", emoji: "😂", label: "Laugh"},
	{symbol: "party", emoji: "🎉", label: "Party"},
	{symbol: "pray", emoji: "🙏", label: "Thanks"},
}

func reactionDisplaySymbol(sym string) string {
	switch sym {
	case "thumb_up":
		return "👍"
	case "thumb_down":
		return "👎"
	case "laugh":
		return "😂"
	case "surprised":
		return "😮"
	case "cry":
		return "😢"
	case "angry":
		return "😠"
	case "party":
		return "🎉"
	case "pray":
		return "🙏"
	case "heart":
		return "❤️"
	default:
		return sym
	}
}
