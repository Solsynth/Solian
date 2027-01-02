package ui

import (
	"fmt"
	"strings"

	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf/blueprints/iui"
	"src.solsynth.dev/islandui/iuf/icons"
	s "src.solsynth.dev/islandui/iuf/style"
	"src.solsynth.dev/islandui/iuf/ui"
	"src.solsynth.dev/islandui/iuf/ui/netimage"
)

const (
	chatRailWidth    float32 = 64
	chatRailIconSize float32 = 44
)

// chatRailIconMotion morphs a rail icon smoothly between circle and squircle,
// crossfades its surface, and animates press scale.
var chatRailIconMotion = ui.Animate(&ui.Transition{
	Animation: ui.Animation{Duration: iui.DurationBase, Ease: iui.EaseOut},
	Colors:    true,
	Radius:    true,
	Pose:      true,
})

// chatRailIndicatorMotion morphs the left-edge unread dot / active pill smoothly
// in height, vertical position, opacity, and tint.
var chatRailIndicatorMotion = ui.Animate(&ui.Transition{
	Animation: ui.Animation{Duration: iui.DurationBase, Ease: iui.EaseMorph},
	Colors:    true,
	Opacity:   true,
	Height:    true,
	Position:  true,
})

// chatBadgeMotion pops unread badges and dots in and out smoothly.
var chatBadgeMotion = ui.Animate(&ui.Transition{
	Animation:    ui.Animation{Duration: iui.DurationBase, Ease: iui.EaseOut},
	Opacity:      true,
	Pose:         true,
	ExitDuration: iui.DurationFast,
	ExitEase:     iui.EaseIn,
})

// chatScopePaneMotion fades and glides the channel list when switching scopes
// on the left workspace rail.
var chatScopePaneMotion = ui.Animate(&ui.Transition{
	Animation:    ui.Animation{Duration: iui.DurationBase, Ease: iui.EaseOut},
	Opacity:      true,
	Pose:         true,
	ExitDuration: iui.DurationFast,
	ExitEase:     iui.EaseIn,
})

// chatSidebar renders the Discord-inspired two-column Spaces navigation in
// IslandUI's design language: a vertical Realm & Group icon rail on the left
// and an animated scoped room/posts list card on the right.
func (a *App) chatSidebar(st *chatStore) {
	c := ui.Current()
	ui.Row().Style(s.Of(
		s.Direction(s.Horizontal), s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0),
	)).Children(func() {
		a.chatWorkspaceRail(st)

		// Right column: scoped room/channel list inside a top-rounded tonal card
		// matching the conversation canvas's top corner geometry.
		rightPad := func() float32 {
			if c.Size().Get().Width < wideBreakpoint {
				return 8
			}
			return 0
		}
		ui.Box().Style(s.Of(
			s.Grow(1), s.MinWidth(0), s.Height(s.Fill), s.MinHeight(0),
			s.PaddingTop(12), s.PaddingRight(rightPad),
		)).Children(func() {
			ui.Box().Style(s.Of(
				s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0),
				s.Radius(iui.RadiusCard, iui.RadiusCard, 0, 0),
				s.Background(a.glassBase200()),
				s.Overflow(s.Clip),
			)).Children(func() {
				a.chatScopedListPane(st)
			})
		})
	})
}

type chatRailRealmKey struct {
	realmID string
	title   string
	picture *network.File
}

func chatRailRealmKeys(rooms []network.ChatRoom) []chatRailRealmKey {
	seen := make(map[string]int)
	out := make([]chatRailRealmKey, 0)
	for _, r := range rooms {
		if r.RealmID == nil || *r.RealmID == "" {
			continue
		}
		rid := *r.RealmID
		if idx, ok := seen[rid]; ok {
			if out[idx].picture == nil && r.Realm != nil && r.Realm.Picture != nil {
				out[idx].picture = r.Realm.Picture
			}
			if out[idx].title == rid && r.Realm != nil {
				out[idx].title = r.Realm.DisplayName()
			}
			continue
		}
		title := rid
		var pic *network.File
		if r.Realm != nil {
			title = r.Realm.DisplayName()
			pic = r.Realm.Picture
		}
		seen[rid] = len(out)
		out = append(out, chatRailRealmKey{realmID: rid, title: title, picture: pic})
	}
	return out
}

// chatWorkspaceRail renders the narrow vertical icon rail on the far left of
// the Spaces sidebar with persistent, animated icon slots:
//   - Top icon: Direct Messages & Overview for all messages
//   - Realm icons: one per realm that has chat rooms
//   - Grouped chat icons: 2×2 mini-avatar folder tiles for custom chat groups
//   - Utility actions: Create (+) and Discover Realms (/spaces/discover)
func (a *App) chatWorkspaceRail(st *chatStore) {
	c := ui.Current()
	rail := ui.Box().Style(s.Of(
		s.Width(chatRailWidth), s.NoShrink(true),
		s.Height(s.Fill), s.MinHeight(0),
		s.Background(a.glassBase100()),
	))
	rail.Children(func() {
		sv := iui.ScrollView(iui.ScrollOptions{
			State:  st.railScroll,
			Extent: 16,
			Color:  a.glassColor(iui.Base100, glassBase100Alpha),
		}, func() {
			bottom := 16 + a.bottomNavClearance(c)
			ui.Column().Style(s.Of(
				s.Width(s.Fill), s.Padding(12, 0, bottom, 0),
				s.Align(s.Center), s.Gap(8),
			)).Children(func() {
				// 1. Direct Messages & All Messages Overview (persistent top icon).
				overviewActive := func() bool {
					return st.activeScope.Get() == "" && a.nav.Router.Path() != pathRealms
				}
				overviewUnread := func() bool {
					_, u := chatRoomsUnreadStats(chatOverviewBadgeRooms(st.rooms.Get()), st.summaries.Get())
					return u
				}
				overviewImportant := func() int {
					n, _ := chatRoomsUnreadStats(chatOverviewBadgeRooms(st.rooms.Get()), st.summaries.Get())
					return n
				}
				a.chatRailSlot(overviewActive, overviewUnread, overviewImportant, func() {
					btn := ui.ButtonBase().
						Label(locales.NavMessages()).
						Tooltip(locales.NavMessages()).
						TooltipPlacement(ui.Placement{Side: ui.SideRight, Align: s.Center, Offset: 8}).
						Style(s.Of(
							s.Width(chatRailIconSize), s.Height(chatRailIconSize),
							s.Align(s.Center), s.Justify(s.Center),
							s.Radius(chatRailIconSize/2),
							s.Background(iui.CardBg),
							s.TextColor(iui.BaseContent),
							s.Hover(s.Radius(14), s.Background(iui.CardBgHover)),
							s.Pressed(s.Scale(0.92)),
							s.When(overviewActive, s.Radius(14), s.Background(iui.Primary), s.TextColor(iui.PrimaryContent)),
							chatRailIconMotion,
						))
					btn.OnClick(func() {
						st.activeScope.Set("")
						if a.nav.Router.Path() == pathRealms {
							a.replaceRoute(pathSpaces)
						}
					})
					btn.Children(func() {
						iui.GlyphIcon(icons.MaterialChat).Element(22).Style(s.Of(
							s.Width(22), s.Height(22),
							s.TextColor(func() s.Color {
								if overviewActive() {
									return iui.PrimaryContent
								}
								return iui.BaseContent
							}),
							chatRailIconMotion,
						))
					})
				})

				// 2. Realm icons (persistent per realmID so morph animations run).
				ui.For(
					func() []chatRailRealmKey { return chatRailRealmKeys(st.rooms.Get()) },
					func(k chatRailRealmKey) string { return "realm:" + k.realmID },
					func(k chatRailRealmKey) {
						realmID := k.realmID
						title := k.title
						pic := k.picture
						scopeKey := "realm:" + realmID
						active := func() bool {
							return st.activeScope.Get() == scopeKey && a.nav.Router.Path() != pathRealms
						}
						realmStats := func() (int, bool) {
							rooms := st.rooms.Get()
							var matched []network.ChatRoom
							for _, r := range rooms {
								if r.RealmID != nil && *r.RealmID == realmID {
									matched = append(matched, r)
								}
							}
							return chatRoomsUnreadStats(matched, st.summaries.Get())
						}
						hasUnread := func() bool {
							_, u := realmStats()
							return u
						}
						important := func() int {
							n, _ := realmStats()
							return n
						}
						a.chatRailSlot(active, hasUnread, important, func() {
							btn := ui.ButtonBase().
								Label(title).
								Tooltip(title).
								TooltipPlacement(ui.Placement{Side: ui.SideRight, Align: s.Center, Offset: 8}).
								Style(s.Of(
									s.Width(chatRailIconSize), s.Height(chatRailIconSize),
									s.Align(s.Center), s.Justify(s.Center),
									s.Radius(chatRailIconSize/2), s.Overflow(s.Clip),
									s.Background(iui.CardBg),
									s.Hover(s.Radius(14)),
									s.Pressed(s.Scale(0.92)),
									s.When(active, s.Radius(14)),
									chatRailIconMotion,
								))
							btn.OnClick(func() {
								st.activeScope.Set(scopeKey)
								if a.nav.Router.Path() == pathRealms {
									a.replaceRoute(pathSpaces)
								}
							})
							btn.Children(func() {
								remoteAvatar(title, chatFileURL(a.session.Server, pic), iui.AvatarOptions{SizePx: chatRailIconSize, Blurhash: pic.BlurHash()})
							})
						})
					},
				)

				// 3. Custom Chat Group 2×2 folder tiles (persistent per groupID).
				ui.For(
					func() []network.ChatGroup { return sortedChatGroups(st.groups.Get()) },
					func(g network.ChatGroup) string { return "group:" + g.ID },
					func(g network.ChatGroup) {
						group := g
						scopeKey := "group:" + group.ID
						tint := chatGroupColor(group.Color)
						active := func() bool {
							return st.activeScope.Get() == scopeKey && a.nav.Router.Path() != pathRealms
						}
						groupRooms := func() []network.ChatRoom {
							rooms := st.rooms.Get()
							byID := make(map[string]network.ChatRoom, len(rooms))
							for _, r := range rooms {
								byID[r.ID] = r
							}
							var out []network.ChatRoom
							for _, rid := range group.RoomIDs {
								if r, ok := byID[rid]; ok {
									out = append(out, r)
								}
							}
							return sortChatRooms(out, st.summaries.Get())
						}
						hasUnread := func() bool {
							_, u := chatRoomsUnreadStats(groupRooms(), st.summaries.Get())
							return u
						}
						important := func() int {
							n, _ := chatRoomsUnreadStats(groupRooms(), st.summaries.Get())
							return n
						}
						a.chatRailSlot(active, hasUnread, important, func() {
							btn := ui.ButtonBase().
								Label(group.Name).
								Tooltip(group.Name).
								TooltipPlacement(ui.Placement{Side: ui.SideRight, Align: s.Center, Offset: 8}).
								Style(s.Of(
									s.Width(chatRailIconSize), s.Height(chatRailIconSize),
									s.Align(s.Center), s.Justify(s.Center),
									s.Radius(16), s.Overflow(s.Clip),
									s.Background(tint.Alpha(0.16)),

									s.Hover(s.Radius(12), s.Background(tint.Alpha(0.24))),
									s.Pressed(s.Scale(0.92)),
									s.When(active, s.Radius(12), s.Background(tint.Alpha(0.28))),
									chatRailIconMotion,
								))
							btn.OnClick(func() {
								st.activeScope.Set(scopeKey)
								if a.nav.Router.Path() == pathRealms {
									a.replaceRoute(pathSpaces)
								}
							})
							btn.Children(func() {
								ui.Dynamic(func() {
									a.chatGroupFolderMosaic(group, groupRooms(), st.myAccountID())
								})
							})
						})
					},
				)

				// 4. Utility actions: Create (+) with action sheet, Discover Realms.
				a.chatRailCreateButton(st)

				discoverActive := func() bool { return a.nav.Router.Path() == pathRealms }
				a.chatRailSlot(discoverActive, func() bool { return false }, func() int { return 0 }, func() {
					exploreBtn := ui.ButtonBase().
						Label(locales.TabRealms()).
						Tooltip(locales.TabRealms()).
						TooltipPlacement(ui.Placement{Side: ui.SideRight, Align: s.Center, Offset: 8}).
						Style(s.Of(
							s.Width(chatRailIconSize), s.Height(chatRailIconSize),
							s.Align(s.Center), s.Justify(s.Center),
							s.Radius(chatRailIconSize/2),
							s.Background(iui.CardBg), s.TextColor(iui.Dim),
							s.Hover(s.Radius(14), s.Background(iui.CardBgHover), s.TextColor(iui.BaseContent)),
							s.Pressed(s.Scale(0.92)),
							s.When(discoverActive, s.Radius(14), s.Background(iui.Primary), s.TextColor(iui.PrimaryContent)),
							chatRailIconMotion,
						))
					exploreBtn.OnClick(a.openRealms)
					exploreBtn.Children(func() {
						iui.GlyphIcon(icons.MaterialExplore).Element(20).Style(s.Of(
							s.Width(20), s.Height(20),
							s.TextColor(func() s.Color {
								if discoverActive() {
									return iui.PrimaryContent
								}
								return iui.Dim
							}),
							chatRailIconMotion,
						))
					})
				})
			})
		})
		sv.Style(s.Of(s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0)))
	})
}

// chatRailSlot frames a rail icon with an animated left-edge unread/active
// indicator pill and an animated bottom-right important unread badge.
func (a *App) chatRailSlot(active, hasUnread func() bool, importantCount func() int, renderButton func()) {
	slot := ui.Box().Style(s.Of(
		s.Width(s.Fill), s.Height(chatRailIconSize+4),
		s.Align(s.Center), s.Justify(s.Center),
	))
	slot.Children(func() {
		// Left-edge indicator pill: persists across state changes so IUF
		// morphs smoothly between hidden (0), unread dot (8), and active bar (28).
		indHeight := func() float32 {
			if active() {
				return 28
			}
			if hasUnread() {
				return 8
			}
			return 0
		}
		ui.Box().Style(s.Of(
			s.Position(s.Absolute), s.Left(0),
			s.Top(func() float32 { return (chatRailIconSize + 4 - indHeight()) / 2 }),
			s.Width(4), s.Height(indHeight),
			s.Opacity(func() float32 {
				if active() || hasUnread() {
					return 1
				}
				return 0
			}),
			s.Radius(0, 4, 4, 0),
			s.Background(func() s.Color {
				if active() {
					return iui.Primary
				}
				return iui.BaseContent
			}),
			chatRailIndicatorMotion,
		))

		renderButton()

		// Bottom-right badge for important/notification-worthy unread messages.
		ui.Show(func() bool { return importantCount() > 0 }, func() {
			ui.Box().Style(s.Of(
				s.Position(s.Absolute), s.Bottom(0), s.Right(6),
				s.MinWidth(18), s.Height(18), s.Padding(0, 5),
				s.Radius(iui.RadiusCapsule),
				s.Background(iui.Error),

				s.Align(s.Center), s.Justify(s.Center),
				chatBadgeMotion,
				s.Enter(s.Opacity(0), s.Scale(0.5)),
				s.Exit(s.Opacity(0), s.Scale(0.5)),
			)).PassThrough(true).Children(func() {
				ui.Text(func() string { return formatUnreadBadge(importantCount()) }).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(10), s.FontWeight(s.Bold),
					s.TextColor(iui.ErrorContent),
				))
			})
		})
	})
}

// chatGroupFolderMosaic renders a Discord-style 2×2 mini-avatar grid inside a
// custom chat group tile, falling back to the group's icon/emoji when empty.
func (a *App) chatGroupFolderMosaic(group network.ChatGroup, rooms []network.ChatRoom, myID string) {
	if len(rooms) == 0 {
		tint := chatGroupColor(group.Color)
		if glyph, ok := chatGroupEmoji(group.Icon); ok {
			ui.Text(glyph).Style(s.Of(s.FontSize(18), s.TextColor(tint)))
			return
		}
		chatGroupIcon(group.Icon).Element(20).Style(s.Of(s.Width(20), s.Height(20), s.TextColor(tint)))
		return
	}
	mini := func(idx int) {
		if idx >= len(rooms) {
			ui.Box().Style(s.Of(s.Width(16), s.Height(16), s.NoShrink(true)))
			return
		}
		rm := rooms[idx]
		title := rm.TitleFor(myID)
		avatarFile := rm.AvatarFile(myID)
		avatarURL := chatFileURL(a.session.Server, avatarFile)
		dot := ui.Box().Style(s.Of(
			s.Width(16), s.Height(16), s.NoShrink(true),
			s.Radius(iui.RadiusCapsule), s.Overflow(s.Clip),
			s.Background(iui.PrimaryContainer),
			s.Align(s.Center), s.Justify(s.Center),
		)).PassThrough(true)
		dot.Children(func() {
			if avatarURL != "" {
				netimage.Image(avatarURL, netimage.Options{
					Placeholder: iui.PrimaryContainer, Fit: ui.Cover, MaxSide: 48,
					Blurhash: avatarFile.BlurHash(),
				}).Style(s.Of(s.Width(16), s.Height(16)))
				return
			}
			initial := "?"
			for _, r := range strings.TrimSpace(title) {
				initial = strings.ToUpper(string(r))
				break
			}
			ui.Text(initial).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(8.5), s.FontWeight(s.Bold),
				s.TextColor(iui.PrimaryContainerContent),
			))
		})
	}
	ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Height(s.Fill), s.Padding(4), s.Gap(2),
		s.Align(s.Center), s.Justify(s.Center),
	)).PassThrough(true).Children(func() {
		ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Gap(2), s.Align(s.Center))).Children(func() {
			mini(0)
			mini(1)
		})
		ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Gap(2), s.Align(s.Center))).Children(func() {
			mini(2)
			mini(3)
		})
	})
}

func (a *App) chatRailCreateButton(st *chatStore) {
	btn := ui.ButtonBase().
		Label(locales.CreateChatRoom()).
		Tooltip(locales.CreateChatRoom()).
		TooltipPlacement(ui.Placement{Side: ui.SideRight, Align: s.Center, Offset: 8}).
		Style(s.Of(
			s.Width(chatRailIconSize), s.Height(chatRailIconSize),
			s.Align(s.Center), s.Justify(s.Center),
			s.Radius(chatRailIconSize/2),
			s.Background(iui.CardBg), s.TextColor(iui.Primary),
			s.Hover(s.Radius(14), s.Background(iui.PrimarySoft)),
			s.Pressed(s.Scale(0.92)),
			chatRailIconMotion,
		))
	btn.OnClick(func() { st.createMenuOpen.Set(!st.createMenuOpen.Peek()) })
	btn.Children(func() {
		iui.GlyphIcon(icons.MaterialAdd).Element(22).Style(s.Of(s.Width(22), s.Height(22), s.TextColor(iui.Primary)))
	})
	iui.Sheet(btn, st.createMenuOpen, []iui.SheetItem{
		{Label: locales.CreateChatRoom(), Icon: iui.GlyphIcon(icons.MaterialAdd), OnClick: func() { a.openChatRoomForm(st, "") }},
		{Label: locales.CreateDirectMessage(), Icon: iui.GlyphIcon(icons.MaterialAccountCircle), OnClick: func() {
			st.directQuery.Set("")
			st.directResults.Set(nil)
			st.directErr.Set("")
			st.directOpen.Set(true)
		}},
		{Label: locales.Invites(), Icon: iui.GlyphIcon(icons.MaterialMail), OnClick: a.openChatInvites},
		{Label: locales.ChatGroups(), Icon: iui.GlyphIcon(icons.MaterialFolder), OnClick: a.openChatGroups},
	}, iui.SheetOptions{
		Label: locales.CreateChatRoom(),
		Place: ui.Placement{Side: ui.SideRight, Align: s.End, Offset: 8},
	})
}

func formatUnreadBadge(n int) string {
	if n > 99 {
		return "99+"
	}
	return fmt.Sprintf("%d", n)
}

// chatScopedListPane renders the room/channel list column for whichever scope
// is selected on the left rail, animating smoothly between scopes.
func (a *App) chatScopedListPane(st *chatStore) {
	ui.DynamicOn(st.activeScope.Get, func(scope string) {
		ui.Box().Style(s.Of(
			s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0),
			chatScopePaneMotion,
			s.Enter(s.Opacity(0), s.Y(8)),
			s.Exit(s.Opacity(0), s.Y(-6)),
		)).Children(func() {
			switch {
			case strings.HasPrefix(scope, "realm:"):
				a.chatRealmRoomsPane(st, strings.TrimPrefix(scope, "realm:"))
			case strings.HasPrefix(scope, "group:"):
				a.chatGroupRoomsPane(st, strings.TrimPrefix(scope, "group:"))
			default:
				a.chatOverviewListPane(st)
			}
		})
	})
}

// chatOverviewListPane renders the Direct Messages & All Messages Overview
// column with the floating IslandUI filter pill header, quick-access strip,
// and activity-sorted room list.
func (a *App) chatOverviewListPane(st *chatStore) {
	c := ui.Current()
	host := ui.Box().Style(s.Of(
		s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0),
	))
	host.Children(func() {
		sv := iui.ScrollView(iui.ScrollOptions{
			State:  st.listScroll,
			Extent: 24,
			Color:  a.glassColor(iui.Base200, glassBase200Alpha),
		}, func() {
			bottom := 24 + a.bottomNavClearance(c)
			ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(8, 8, bottom, 8), s.Gap(2))).Children(func() {
				ui.For(
					func() []chatSidebarItem { return st.overviewSidebarItems(c.Locale()) },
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
									Icon:  iui.GlyphIcon(icons.MaterialWarning),
									Title: locales.NavMessages(),
									Body:  item.errMsg,
									Action: func() {
										iui.ButtonPrimary(locales.Retry(), iui.ButtonOptions{
											Size:    iui.SizeSmall,
											OnClick: func() { st.refreshRooms() },
										})
									},
								})
							})
						case chatSidebarItemEmpty:
							ui.Box().Style(s.Of(s.Padding(20))).Children(func() {
								iui.EmptyState(iui.EmptyStateOptions{
									Icon:  iui.GlyphIcon(icons.MaterialChat),
									Title: locales.ChatEmptyRooms(),
								})
							})
						case chatSidebarItemPinned:
							a.chatPinnedStrip(st, item.pinnedRooms, st.myAccountIDPeek())
						case chatSidebarItemRoom:
							a.chatRoomTile(st, item.room, item.myID, item.pinned, item.locale, chatRoomTileStyle{
								surfaceBg: iui.Base200,
							})
						}
					},
				)
			})
		})
		sv.Style(s.Of(s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0)))

	})
}

func (st *chatStore) overviewSidebarItems(locale string) []chatSidebarItem {
	if st.loadingRooms.Get() {
		return []chatSidebarItem{{kind: chatSidebarItemLoading, key: "__loading__"}}
	}
	if msg := st.errMsg.Get(); msg != "" {
		return []chatSidebarItem{{kind: chatSidebarItemError, key: "__error__", errMsg: msg}}
	}
	rooms := st.rooms.Get()
	summaries := st.summaries.Get()
	// The first workspace tab lists direct messages only: realm rooms live
	// under their realm tab, and custom groups under their group tab.
	sorted := sortChatRooms(rooms, summaries)
	filtered := make([]network.ChatRoom, 0, len(sorted))
	for _, r := range sorted {
		if r.IsDirect() {
			filtered = append(filtered, r)
		}
	}
	if len(filtered) == 0 {
		return []chatSidebarItem{{kind: chatSidebarItemEmpty, key: "__empty__"}}
	}
	pinnedMap := st.pinnedRoomIDs.Get()
	myID := st.myAccountID()

	items := make([]chatSidebarItem, 0, len(filtered)+1)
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
	for _, rm := range filtered {
		items = append(items, chatSidebarItem{
			kind: chatSidebarItemRoom, key: "room:" + rm.ID, room: rm,
			myID: myID, pinned: pinnedMap[rm.ID], locale: locale,
		})
	}
	return items
}

// chatRealmRoomsPane renders a selected Realm's banner/header, its Posts
// entry (merging the Realms view into the Spaces shell), and its chat rooms.
func (a *App) chatRealmRoomsPane(st *chatStore, realmID string) {
	c := ui.Current()
	ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0),
	)).Children(func() {
		ui.Dynamic(func() {
			rooms := st.rooms.Get()
			summaries := st.summaries.Get()
			pinnedMap := st.pinnedRoomIDs.Get()
			myID := st.myAccountID()

			var (
				realm      *network.Realm
				realmRooms []network.ChatRoom
			)
			for _, rg := range chatRealmRailSections(rooms, summaries) {
				if rg.realmID == realmID {
					realm = rg.realm
					realmRooms = rg.rooms
					break
				}
			}
			title := realmID
			if realm != nil {
				title = realm.DisplayName()
			}

			a.chatRealmHeader(realm, title, len(realmRooms))

			sv := iui.ScrollView(iui.ScrollOptions{
				Extent: 20,
				Color:  a.glassColor(iui.Base200, glassBase200Alpha),
			}, func() {
				bottom := 24 + a.bottomNavClearance(c)
				ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(8, 8, bottom, 8), s.Gap(2))).Children(func() {
					// First-class Posts entry for this Realm (opens /spaces/realms/{slug} inside the shell).
					if realm != nil && realm.Slug != "" {
						a.chatRealmPostsTile(*realm)
					}

					if len(realmRooms) == 0 {
						ui.Box().Style(s.Of(s.Padding(20))).Children(func() {
							iui.EmptyState(iui.EmptyStateOptions{
								Icon:  iui.GlyphIcon(icons.MaterialChat),
								Title: locales.ChatEmptyRooms(),
							})
						})
						return
					}
					ui.Row().Style(s.Of(
						s.Direction(s.Horizontal), s.Width(s.Fill),
						s.Padding(4, 10, 4, 10), s.Align(s.Center), s.Gap(6),
					)).Children(func() {
						ui.Text(strings.ToUpper(locales.ChatTabGroup())).Style(s.Of(iui.EyebrowStyle, s.Grow(1)))
						ui.Text(fmt.Sprintf("%d", len(realmRooms))).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(11), s.FontWeight(s.Semibold), s.TextColor(iui.Faint),
						))
					})
					tileStyle := chatRoomTileStyle{
						channelMode:      true,
						hideRealmOverlay: true,
						surfaceBg:        iui.Base200,
					}
					for _, rm := range realmRooms {
						room := rm
						a.chatRoomTile(st, room, myID, pinnedMap[room.ID], c.Locale(), tileStyle)
					}
				})
			})
			sv.Style(s.Of(s.Grow(1), s.Width(s.Fill), s.MinHeight(0)))
		})
	})
}

// chatRealmPostsTile is the Realm's dedicated Posts & Overview entry at the
// top of its channel column, opening /spaces/realms/{slug} inside the shell.
func (a *App) chatRealmPostsTile(realm network.Realm) {
	selected := func() bool {
		return chatRouteRealmSlug(a.nav.Router.Location()) == realm.Slug
	}
	sub := strings.TrimSpace(realm.Description)
	if sub == "" {
		sub = locales.CommunityRealms()
	}
	btn := ui.ButtonBase().Label(locales.RealmPosts()).Style(s.Of(
		s.Direction(s.Horizontal), s.Width(s.Fill), s.Padding(9, 10), s.Gap(10),
		s.Align(s.Center), s.Radius(14), s.Background(s.Transparent),
		s.Hover(s.Background(iui.CardBgHover)),
		s.Pressed(s.Scale(0.985)),
		s.When(selected, s.Background(iui.RailActiveBg.Alpha(0.65))),
		cardMotion,
	))
	btn.OnClick(func() { a.openRealm(realm) })
	btn.Children(func() {
		ui.Box().Style(s.Of(
			s.Width(32), s.Height(32), s.NoShrink(true), s.Radius(12),
			s.Background(iui.PrimarySoft),
			s.When(selected, s.Background(iui.Primary.Alpha(0.22))),
			s.Align(s.Center), s.Justify(s.Center),
			cardMotion,
		)).Children(func() {
			iui.GlyphIcon(icons.MaterialForum).Element(17).Style(s.Of(
				s.Width(17), s.Height(17), s.TextColor(iui.Primary),
			))
		})
		ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(1))).Children(func() {
			ui.Text(locales.RealmPosts()).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(13.5), s.FontWeight(s.Semibold),
				s.TextColor(func() s.Color {
					if selected() {
						return iui.RailActiveInk
					}
					return iui.BaseContent
				}),
				s.SingleLine(true),
			))
			ui.Text(sub).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(11.5), s.TextColor(iui.Dim), s.SingleLine(true),
			))
		})
		iui.GlyphIcon(icons.MaterialChevronRight).Element(16).Style(s.Of(
			s.Width(16), s.Height(16), s.TextColor(iui.Faint), s.NoShrink(true),
		))
	})
}

func (a *App) chatRealmHeader(realm *network.Realm, title string, roomCount int) {
	c := ui.Current()
	narrow := c.Size().Get().Width < wideBreakpoint
	if realm != nil && realm.Background != nil {
		bannerURL := chatFileURL(a.session.Server, realm.Background)
		box := ui.Box().Style(s.Of(
			s.Width(s.Fill), s.Height(116), s.NoShrink(true), s.Overflow(s.Clip),
			s.Background(iui.CardBg),
		))
		box.Children(func() {
			netimage.Image(bannerURL, netimage.Options{
				Placeholder: iui.CardBg, Fit: ui.Cover, MaxSide: 640,
			}).Style(s.Of(s.Width(s.Fill), s.Height(s.Fill)))

			if narrow {
				ui.Box().Style(s.Of(s.Position(s.Absolute), s.Top(8), s.Left(8))).Children(func() {
					a.chatCompactMobileNavButton()
				})
			}

			// Bottom scrim holding realm avatar, title and open-realm action.
			ui.Row().Style(s.Of(
				s.Position(s.Absolute), s.Left(0), s.Right(0), s.Bottom(0),
				s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8),
				s.Padding(10, 12),
				s.Background(s.RGBA(12, 12, 16, 0.58)),
			)).Children(func() {
				ui.Box().Style(s.Of(s.Width(26), s.Height(26), s.NoShrink(true))).Children(func() {
					remoteAvatar(title, chatFileURL(a.session.Server, realm.Picture), iui.AvatarOptions{SizePx: 26, Blurhash: realm.Picture.BlurHash()})
				})
				ui.Text(title).Style(s.Of(
					s.Grow(1), s.MinWidth(0), s.Font(iui.FontSans), s.FontSize(14.5),
					s.FontWeight(s.Bold), s.TextColor(iui.MediaChromeFg), s.SingleLine(true),
				))
				if realm.Slug != "" {
					r := *realm
					openBtn := ui.ButtonBase().Label(title).Tooltip(title).Style(s.Of(
						s.Width(28), s.Height(28), s.Radius(iui.RadiusCapsule), s.NoShrink(true),
						s.Align(s.Center), s.Justify(s.Center),
						s.Background(s.Transparent), s.TextColor(iui.MediaChromeFg),
						s.Hover(s.Background(iui.MediaChromeSelect)),
						s.Pressed(s.Scale(0.92)),
						iui.ButtonMotion,
					))
					openBtn.OnClick(func() { a.openRealm(r) })
					openBtn.Children(func() {
						iui.GlyphIcon(icons.MaterialOpenInNew).Element(16).Style(s.Of(s.Width(16), s.Height(16)))
					})
				}
			})
		})
		return
	}

	// Compact tonal header when the realm has no banner background.
	ui.Column().Style(s.Of(s.Width(s.Fill), s.NoShrink(true))).Children(func() {
		ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Width(s.Fill),
			s.Padding(12, 12, 10, 12), s.Align(s.Center), s.Gap(10),
		)).Children(func() {
			if narrow {
				a.chatCompactMobileNavButton()
			}
			var pic *network.File
			if realm != nil {
				pic = realm.Picture
			}
			ui.Box().Style(s.Of(s.Width(32), s.Height(32), s.NoShrink(true))).Children(func() {
				remoteAvatar(title, chatFileURL(a.session.Server, pic), iui.AvatarOptions{SizePx: 32, Blurhash: pic.BlurHash()})
			})
			ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(1))).Children(func() {
				ui.Text(title).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(14.5), s.FontWeight(s.Bold),
					s.TextColor(iui.BaseContent), s.SingleLine(true),
				))
				ui.Text(fmt.Sprintf("%d %s", roomCount, locales.ChatTabGroup())).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(11.5), s.TextColor(iui.Faint), s.SingleLine(true),
				))
			})
			if realm != nil && realm.Slug != "" {
				r := *realm
				openBtn := ui.ButtonBase().Label(title).Tooltip(title).Style(s.Of(
					s.Width(32), s.Height(32), s.Radius(iui.RadiusCapsule), s.NoShrink(true),
					s.Align(s.Center), s.Justify(s.Center),
					s.Background(s.Transparent), s.TextColor(iui.Dim),
					s.Hover(s.Background(iui.CardBgHover), s.TextColor(iui.BaseContent)),
					s.Pressed(s.Scale(0.92)),
					iui.ButtonMotion,
				))
				openBtn.OnClick(func() { a.openRealm(r) })
				openBtn.Children(func() {
					iui.GlyphIcon(icons.MaterialOpenInNew).Element(17).Style(s.Of(s.Width(17), s.Height(17)))
				})
			}
		})
	})
}

// chatGroupRoomsPane renders a selected Custom Chat Group's header and rooms.
func (a *App) chatGroupRoomsPane(st *chatStore, groupID string) {
	c := ui.Current()
	narrow := c.Size().Get().Width < wideBreakpoint
	ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0),
	)).Children(func() {
		ui.Dynamic(func() {
			rooms := st.rooms.Get()
			groups := st.groups.Get()
			summaries := st.summaries.Get()
			pinnedMap := st.pinnedRoomIDs.Get()
			myID := st.myAccountID()

			var (
				found      bool
				group      network.ChatGroup
				groupRooms []network.ChatRoom
			)
			for _, cg := range chatCustomGroupRailSections(rooms, groups, summaries) {
				if cg.group.ID == groupID {
					found = true
					group = cg.group
					groupRooms = cg.rooms
					break
				}
			}
			if !found {
				ui.Box().Style(s.Of(s.Padding(20))).Children(func() {
					iui.EmptyState(iui.EmptyStateOptions{
						Icon:  iui.GlyphIcon(icons.MaterialFolder),
						Title: locales.ChatEmptyRooms(),
					})
				})
				return
			}

			// Group header.
			ui.Column().Style(s.Of(s.Width(s.Fill), s.NoShrink(true))).Children(func() {
				ui.Row().Style(s.Of(
					s.Direction(s.Horizontal), s.Width(s.Fill),
					s.Padding(12, 12, 10, 12), s.Align(s.Center), s.Gap(10),
				)).Children(func() {
					if narrow {
						a.chatCompactMobileNavButton()
					}
					chatGroupMark(group.Color, group.Icon)
					ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(1))).Children(func() {
						ui.Text(group.Name).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(14.5), s.FontWeight(s.Bold),
							s.TextColor(iui.BaseContent), s.SingleLine(true),
						))
						ui.Text(fmt.Sprintf("%d", len(groupRooms))).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(11.5), s.TextColor(iui.Faint), s.SingleLine(true),
						))
					})
					manageBtn := ui.ButtonBase().Label(locales.ChatGroups()).Tooltip(locales.ChatGroups()).Style(s.Of(
						s.Width(32), s.Height(32), s.Radius(iui.RadiusCapsule), s.NoShrink(true),
						s.Align(s.Center), s.Justify(s.Center),
						s.Background(s.Transparent), s.TextColor(iui.Dim),
						s.Hover(s.Background(iui.CardBgHover), s.TextColor(iui.BaseContent)),
						s.Pressed(s.Scale(0.92)),
						iui.ButtonMotion,
					))
					manageBtn.OnClick(a.openChatGroups)
					manageBtn.Children(func() {
						iui.GlyphIcon(icons.MaterialTune).Element(17).Style(s.Of(s.Width(17), s.Height(17)))
					})
				})
			})

			sv := iui.ScrollView(iui.ScrollOptions{
				Extent: 20,
				Color:  a.glassColor(iui.Base200, glassBase200Alpha),
			}, func() {
				bottom := 24 + a.bottomNavClearance(c)
				ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(8, 8, bottom, 8), s.Gap(2))).Children(func() {
					if len(groupRooms) == 0 {
						ui.Box().Style(s.Of(s.Padding(20))).Children(func() {
							iui.EmptyState(iui.EmptyStateOptions{
								Icon:  iui.GlyphIcon(icons.MaterialChat),
								Title: locales.ChatEmptyRooms(),
							})
						})
						return
					}
					tileStyle := chatRoomTileStyle{surfaceBg: iui.Base200}
					for _, rm := range groupRooms {
						room := rm
						a.chatRoomTile(st, room, myID, pinnedMap[room.ID], c.Locale(), tileStyle)
					}
				})
			})
			sv.Style(s.Of(s.Grow(1), s.Width(s.Fill), s.MinHeight(0)))
		})
	})
}

func (a *App) chatCompactMobileNavButton() {
	canPop := a.nav.Router.CanGoBack()
	label := locales.OpenNavigation()
	icon := iui.GlyphIcon(icons.MaterialMenu)
	onClick := a.toggleMenu
	if canPop {
		label = locales.Back()
		icon = iui.GlyphIcon(icons.MaterialArrowBack)
		onClick = a.popRoute
	}
	btn := ui.ButtonBase().Label(label).Tooltip(label).Style(s.Of(
		s.Width(32), s.Height(32), s.NoShrink(true), s.Radius(iui.RadiusCapsule),
		s.Align(s.Center), s.Justify(s.Center),
		s.Background(iui.CardBg), s.TextColor(iui.BaseContent),
		s.Hover(s.Background(iui.PillBg)),
		s.Pressed(s.Scale(0.92)),
		iui.ButtonMotion,
	))
	btn.OnClick(onClick)
	btn.Children(func() {
		icon.Element(18).Style(s.Of(s.Width(18), s.Height(18)))
	})
}
