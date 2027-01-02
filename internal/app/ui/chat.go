package ui

import (
	"fmt"
	"reflect"
	"strings"
	"time"

	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf"
	"src.solsynth.dev/islandui/iuf/blueprints/iui"
	"src.solsynth.dev/islandui/iuf/icons"
	s "src.solsynth.dev/islandui/iuf/style"
	"src.solsynth.dev/islandui/iuf/ui"
	"src.solsynth.dev/islandui/iuf/ui/netimage"
)

const (
	chatSidebarWidth         float32 = 352
	chatBubbleAvatarSz       float32 = 36
	chatBubbleAvatarGp       float32 = 8
	chatBubbleGutter                 = chatBubbleAvatarSz + chatBubbleAvatarGp
	chatBubbleRadius         float32 = 16
	chatBubbleFontSize       float32 = 14
	chatSendingBubbleOpacity float32 = 0.65
	chatGroupWindow                  = 5 * time.Minute
	// chatStickyAvatarTop holds a pinned sender avatar below the floating room
	// header pill (top gutter + pill + rest gap), matching Solian's
	// _StickyBubbleMessageGroup.kRestGap.
	chatStickyAvatarTop = iui.PillSideGutter + iui.PillBarHeight + 12
	// chatOnlineNamesMax caps how many online member names the room header
	// pill lists before the total count.
	chatOnlineNamesMax = 3
)

var chatFloatSurface = s.Of(
	s.Background(iui.FrameBg),
	s.Shadow(iui.PillShadow),
)

// chatRowExpandMotion smoothly opens vertical space in the timeline for a new
// message group or continuation row without overshooting the scroll height.
var chatRowExpandMotion = ui.Animate(&ui.Transition{
	Animation: ui.SmoothSpring(220 * time.Millisecond),
	Opacity:   true,
})

// chatBubbleEnterFrom is the initial bottom-left-anchored pop pose for newly
// appearing chat bubbles, matching Telegram's bouncy spring entrance.
var chatBubbleEnterFrom = s.Enter(
	s.Opacity(0),
	s.Pose(s.Transform{
		Y:       16,
		Scale:   0.82,
		OriginX: s.Frac(0),
		OriginY: s.Frac(1),
	}),
)

// chatComposerAnchorSize estimates the morph-origin box dimensions for the
// current composer draft so a sent bubble launches from the typed text's
// footprint without duplicating any text node in the tree.
func chatComposerAnchorSize(draft string) (float32, float32) {
	trimmed := strings.TrimSpace(draft)
	if trimmed == "" {
		return 72, 38
	}
	lines := strings.Split(trimmed, "\n")
	var maxW float32
	for _, line := range lines {
		var w float32
		for _, r := range line {
			if r >= 0x1100 {
				w += 14
			} else {
				w += 7.5
			}
		}
		if w > maxW {
			maxW = w
		}
	}
	w := maxW + 20
	if w < 72 {
		w = 72
	}
	if w > 580 {
		w = 580
	}
	h := float32(38)
	if len(lines) > 1 {
		h = min(float32(38+(len(lines)-1)*20), 96)
	}
	return w, h
}

type chatSidebarItemKind uint8

const (
	chatSidebarItemLoading chatSidebarItemKind = iota
	chatSidebarItemError
	chatSidebarItemEmpty
	chatSidebarItemPinned
	chatSidebarItemRoom
)

type chatSidebarItem struct {
	kind        chatSidebarItemKind
	key         string
	errMsg      string
	pinnedRooms []network.ChatRoom
	room        network.ChatRoom
	myID        string
	pinned      bool
	locale      string
}

func onlineFriendForRoom(room network.ChatRoom, myID string, online map[string]network.FriendOverviewItem) (network.FriendOverviewItem, bool) {
	if !room.IsDirect() || len(online) == 0 {
		return network.FriendOverviewItem{}, false
	}
	for _, m := range room.Members {
		if m.AccountID == "" || m.AccountID == myID {
			continue
		}
		if f, ok := online[m.AccountID]; ok && f.ShowsOnlinePresence() {
			return f, true
		}
	}
	return network.FriendOverviewItem{}, false
}

// onlineMemberInRoom reports whether accountID currently shows online in
// room: the members/online list for group rooms, or the peer's direct message
// status with the friend overview as fallback for a 1:1 room.
func onlineMemberInRoom(st *chatStore, room network.ChatRoom, myID, accountID string) bool {
	if accountID == "" {
		return false
	}
	online, hasOnline := st.onlineByRoom.Get()[room.ID]
	for _, acc := range online.OnlineAccounts {
		if acc.ID == accountID {
			return true
		}
	}
	if !room.IsDirect() || accountID == myID {
		return false
	}
	if hasOnline {
		if ds := online.DirectMessageStatus; ds != nil && ds.IsOnline && !ds.IsInvisible &&
			(ds.AccountID == "" || ds.AccountID == accountID) {
			return true
		}
	}
	if f, ok := onlineFriendForRoom(room, myID, st.onlineFriends.Get()); ok && f.Account.ID == accountID {
		return true
	}
	return false
}

// chatMemberAvatar draws a message sender's avatar with the online dot when
// the member is currently online in the room.
func (a *App) chatMemberAvatar(st *chatStore, room network.ChatRoom, myID, accountID, name string, pic *network.File, px float32) {
	url := chatFileURL(a.session.Server, pic)
	opts := iui.AvatarOptions{SizePx: px, Blurhash: pic.BlurHash()}
	if !onlineMemberInRoom(st, room, myID, accountID) {
		remoteAvatar(name, url, opts)
		return
	}
	iui.AvatarWithStatus(func() {
		remoteAvatar(name, url, opts)
	}, iui.AvatarStatusOptions{
		Size: px, Color: iui.Online, BadgeSize: 10, Right: -1, Bottom: -1,
	})
}

func (a *App) chatPinnedStrip(
	st *chatStore,
	pinned []network.ChatRoom,
	myID string,
) {
	ui.Box().Style(s.Of(s.Width(s.Fill), s.Height(92), s.Padding(4, 0, 8, 0))).Children(func() {
		iui.HScroll(iui.HScrollOptions{
			Gap:      6,
			PaddingX: 4,
			PaddingY: 4,
			Extent:   16,
			Step:     220,
			Color:    a.glassColor(iui.Base200, glassBase200Alpha),
			Content: func() {
				for _, rm := range pinned {
					room := rm
					ui.Dynamic(func() {
						title := room.TitleFor(myID)
						isActive := room.ID == st.activeRoomID.Get()
						_, hasUnread := chatRoomUnreadInfo(room, st.summaries.Get())
						isPinned := st.pinnedRoomIDs.Get()[room.ID]
						_, isOnline := onlineFriendForRoom(room, myID, st.onlineFriends.Get())

						tile := ui.ButtonBase().Label(title).Style(s.Of(
							s.Direction(s.Vertical), s.Align(s.Center), s.Width(72), s.NoShrink(true),
							s.Padding(2, 2), s.Gap(4), s.Radius(12), s.Background(s.Transparent),
							s.Hover(s.Background(iui.CardBgHover)),
							cardMotion,
						))
						tile.OnClick(func() { a.openChatRoom(room.ID) })
						tile.ContextMenu(func(m *ui.Menu) {
							if isPinned {
								m.Item(locales.ChatUnpinRoom()).OnClick(func() { st.togglePin(room.ID) })
							} else {
								m.Item(locales.ChatPinRoom()).OnClick(func() { st.togglePin(room.ID) })
							}
						})
						tile.Children(func() {
							ring := ui.Box().Style(s.Of(
								s.Width(56), s.Height(56), s.Radius(iui.RadiusCapsule),
								s.Align(s.Center), s.Justify(s.Center),

								cardMotion,
							))
							ring.Children(func() {
								avatarPx := float32(52)
								if isActive {
									avatarPx = 48
								}
								if isOnline {
									a.chatRoomAvatarStatus(room, myID, avatarPx, 14, (56-avatarPx)/2)
								} else {
									a.chatRoomAvatarPx(room, myID, avatarPx, false, false)
								}
							})
							weight := s.Medium
							color := iui.Dim
							if isActive {
								weight = s.Semibold
								color = iui.Primary
							} else if hasUnread || isOnline {
								weight = s.Semibold
								color = iui.BaseContent
							}
							ui.Text(title).Style(s.Of(
								s.Font(iui.FontSans), s.FontSize(11), s.FontWeight(weight),
								s.TextColor(color), s.SingleLine(true), s.TextAlign(s.Center), s.Width(66),
							))
						})
					})
				}
			},
		})
	})
}

// chatGroupMotion animates card surfaces, radii and poses for chat panels.
var chatGroupMotion = ui.Animate(&ui.Transition{
	Animation: ui.Animation{Duration: iui.DurationBase, Ease: iui.EaseOut},
	Colors:    true,
	Radius:    true,
	Pose:      true,
})

// chatGroupMark is the 30px circular leading badge of a custom chat group:
// the group's tinted icon, or its emoji when the icon field holds a custom glyph.
func chatGroupMark(colorHex, icon string) {
	color := iui.Primary
	if c, err := s.ParseHex(colorHex); err == nil {
		color = c
	}
	box := ui.Box().Style(s.Of(
		s.Width(30), s.Height(30), s.NoShrink(true), s.Radius(iui.RadiusCapsule),
		s.Align(s.Center), s.Justify(s.Center), s.Background(color.Alpha(0.14)),
	))
	box.Children(func() {
		if glyph, ok := chatGroupEmoji(icon); ok {
			ui.Text(glyph).Style(s.Of(s.FontSize(15), s.TextColor(color)))
			return
		}
		chatGroupIcon(icon).Element(16).Style(s.Of(s.Width(16), s.Height(16), s.TextColor(color)))
	})
}

func chatGroupIcon(id string) iui.Icon {
	switch id {
	case "work":
		return iui.GlyphIcon(icons.MaterialBadge)
	case "favorite":
		return iui.FilledGlyphIcon(icons.MaterialFavorite)
	case "forum":
		return iui.GlyphIcon(icons.MaterialChat)
	case "school":
		return iui.GlyphIcon(icons.MaterialMenuBook)
	case "bolt":
		return iui.GlyphIcon(icons.MaterialBolt)
	}
	return iui.GlyphIcon(icons.MaterialFolder)
}

// chatGroupEmoji reports whether a group's icon field holds a custom glyph
// (an emoji) instead of one of Solian's preset icon ids.
func chatGroupEmoji(value string) (string, bool) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", false
	}
	switch value {
	case "folder", "work", "favorite", "forum", "school", "bolt":
		return "", false
	}
	return value, true
}

type chatRoomTileStyle struct {
	channelMode      bool
	hideRealmOverlay bool
	surfaceBg        s.Color
}

func (a *App) chatRoomTile(
	st *chatStore,
	room network.ChatRoom,
	myID string,
	pinned bool,
	locale string,
	opts chatRoomTileStyle,
) {
	ui.Dynamic(func() {
		title := room.TitleFor(myID)
		sums := st.summaries.Get()
		sm := sums[room.ID]
		selected := st.activeRoomID.Get() == room.ID
		now := ui.Current().Now()
		unreadCount, hasUnread := chatRoomUnreadInfo(room, sums)
		_, isOnline := onlineFriendForRoom(room, myID, st.onlineFriends.Get())

		bg := s.Transparent
		hoverBg := iui.CardBgHover
		if selected {
			bg = iui.RailActiveBg.Alpha(0.65)
			hoverBg = iui.RailActiveBg.Alpha(0.80)
		}

		padY, padX := float32(9), float32(10)
		avatarPx := float32(36)
		tileRadius := float32(18)
		if opts.channelMode {
			padY, padX = 8, 10
			avatarPx = 32
			tileRadius = 14
		}

		rowHost := ui.Box().Style(s.Of(
			s.Width(s.Fill), s.Align(s.Center), s.Justify(s.Center),
		))
		rowHost.Children(func() {
			// Left-edge unread dot snapped flush to the sidebar panel's left edge
			// (offsetting the sidebar list column's 8 DIP left padding).
			ui.Show(func() bool { return hasUnread && !selected }, func() {
				ui.Box().Style(s.Of(
					s.Position(s.Absolute), s.Left(-8), s.Top(0), s.Bottom(0),
					s.Justify(s.Center),
				)).PassThrough(true).Children(func() {
					ui.Box().Style(s.Of(
						s.Width(4), s.Height(8), s.Radius(0, 4, 4, 0),
						s.Background(iui.BaseContent),
						chatBadgeMotion,
						s.Enter(s.Opacity(0), s.Scale(0.4)),
						s.Exit(s.Opacity(0), s.Scale(0.4)),
					))
				})
			})

			tile := ui.ButtonBase().Label(title).Style(s.Of(
				s.Direction(s.Horizontal), s.Width(s.Fill), s.Padding(padY, padX), s.Gap(10),
				s.Align(s.Center), s.Radius(tileRadius), s.Background(bg),
				s.Hover(s.Background(hoverBg)),
				s.Pressed(s.Scale(0.985)),
				cardMotion,
			))
			tile.OnClick(func() { a.openChatRoom(room.ID) })
			tile.ContextMenu(func(m *ui.Menu) {
				if pinned {
					m.Item(locales.ChatUnpinRoom()).OnClick(func() { st.togglePin(room.ID) })
				} else {
					m.Item(locales.ChatPinRoom()).OnClick(func() { st.togglePin(room.ID) })
				}
				m.Item(locales.CopyLink()).OnClick(func() { ui.Current().WriteClipboard(room.ID) })
			})

			tile.Children(func() {
				if opts.channelMode && room.Picture == nil {
					chIcon := icons.MaterialTag
					if room.EncryptionMode != 0 {
						chIcon = icons.MaterialLock
					}
					iconBg := iui.Base300.Alpha(0.55)
					iconColor := iui.Dim
					if selected {
						iconBg = iui.Primary.Alpha(0.18)
						iconColor = iui.RailActiveInk
					} else if hasUnread {
						iconColor = iui.BaseContent
					}
					ui.Box().Style(s.Of(
						s.Width(avatarPx), s.Height(avatarPx), s.NoShrink(true),
						s.Radius(12), s.Background(iconBg),
						s.Align(s.Center), s.Justify(s.Center),
					)).Children(func() {
						iui.GlyphIcon(chIcon).Element(17).Style(s.Of(
							s.Width(17), s.Height(17), s.TextColor(iconColor),
						))
					})
				} else {
					a.chatRoomAvatarPx(room, myID, avatarPx, !opts.hideRealmOverlay, isOnline)
				}

				ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0))).Children(func() {
					// Top row: room title + encryption/public badges + relative time.
					ui.Row().Style(s.Of(
						s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(4),
					)).Children(func() {
						weight := s.Semibold
						titleColor := iui.BaseContent
						if hasUnread {
							weight = s.Bold
						}
						if selected {
							titleColor = iui.RailActiveInk
						}
						ui.Text(title).Style(s.Of(
							s.Grow(1), s.MinWidth(0), s.Font(iui.FontSans), s.FontSize(13.5),
							s.FontWeight(weight), s.TextColor(titleColor), s.SingleLine(true),
						))
						if room.EncryptionMode != 0 && !opts.channelMode {
							iui.GlyphIcon(icons.MaterialLock).Element(12.5).Style(s.Of(s.Width(12.5), s.Height(12.5), s.TextColor(iui.Faint), s.NoShrink(true)))
						}
						if room.IsPublic {
							iui.GlyphIcon(icons.MaterialTravelExplore).Element(12.5).Style(s.Of(s.Width(12.5), s.Height(12.5), s.TextColor(iui.Faint), s.NoShrink(true)))
						}
						if sm.LastMessage != nil && !sm.LastMessage.CreatedAt.IsZero() {
							timeColor := iui.Faint
							timeWeight := s.Medium
							if hasUnread {
								timeColor = iui.Primary
								timeWeight = s.Semibold
							}
							ui.Text(relativeTime(locale, now, sm.LastMessage.CreatedAt)).Style(s.Of(
								s.Font(iui.FontSans), s.FontSize(11), s.FontWeight(timeWeight),
								s.TextColor(timeColor), s.NoShrink(true),
							))
						}
					})

					// Bottom row: last message preview / fallback subtitle + important unread badge.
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
						stickerID := ""
						if sm.LastMessage != nil && !sm.LastMessage.IsDeleted() {
							if id, ok := stickerOnlyPlaceholder(sm.LastMessage.Content); ok {
								stickerID = id
							}
						}
						if stickerID != "" {
							row := ui.Row().Style(s.Of(
								s.Direction(s.Horizontal), s.Grow(1), s.MinWidth(0), s.Align(s.Center), s.Gap(5),
							))
							row.Children(func() {
								if !room.IsDirect() && sm.LastMessage.Sender != nil {
									ui.Text(sm.LastMessage.Sender.DisplayName() + ": ").Style(s.Of(
										s.Font(iui.FontSans), s.FontSize(12), s.FontWeight(subWeight),
										s.TextColor(subColor), s.SingleLine(true),
									))
								}
								netimage.Image(network.StickerLookupURL(a.session.Server, stickerID), netimage.Options{
									Placeholder: s.Transparent, Fit: ui.Contain, MaxSide: 48,
								}).Style(s.Of(s.Width(16), s.Height(16), s.NoShrink(true)))
								if len(sm.LastMessage.Attachments) > 0 {
									ui.Text(locales.ChatAttachment()).Style(s.Of(
										s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim), s.SingleLine(true),
									))
								}
							})
						} else {
							ui.Text(preview).Style(s.Of(
								s.Grow(1), s.MinWidth(0), s.Font(iui.FontSans), s.FontSize(12),
								s.FontWeight(subWeight), s.TextColor(subColor), s.SingleLine(true),
							))
						}
						if unreadCount > 0 {
							badgeText := formatUnreadBadge(unreadCount)
							ui.Box().Style(s.Of(
								s.MinWidth(18), s.Height(18), s.Padding(0, 5), s.NoShrink(true),
								s.Radius(iui.RadiusCapsule), s.Background(iui.Error),
								s.Align(s.Center), s.Justify(s.Center),
								chatBadgeMotion,
								s.Enter(s.Opacity(0), s.Scale(0.5)),
								s.Exit(s.Opacity(0), s.Scale(0.5)),
							)).Children(func() {
								ui.Text(badgeText).Style(s.Of(
									s.Font(iui.FontSans), s.FontSize(10.5), s.FontWeight(s.Bold),
									s.TextColor(iui.ErrorContent),
								))
							})
						}
					})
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
	px := float32(28)
	switch size {
	case iui.AvatarXs:
		px = 20
	case iui.AvatarMd:
		px = 36
	case iui.AvatarLg:
		px = 48
	}
	a.chatRoomAvatarPx(room, myID, px, showRealmOverlay, false)
}

func (a *App) chatRoomAvatarPx(room network.ChatRoom, myID string, px float32, showRealmOverlay, showOnlineDot bool) {
	if showOnlineDot {
		dotPx := float32(10)
		if px >= 44 {
			dotPx = 12
		}
		a.chatRoomAvatarStatus(room, myID, px, dotPx, 1)
		return
	}
	title := room.TitleFor(myID)
	avatarFile := room.AvatarFile(myID)
	avatarURL := chatFileURL(a.session.Server, avatarFile)
	box := ui.Box().Style(s.Of(s.Width(px), s.Height(px), s.NoShrink(true)))
	box.Children(func() {
		remoteAvatar(title, avatarURL, iui.AvatarOptions{SizePx: px, Blurhash: avatarFile.BlurHash()})
		if showRealmOverlay && room.Realm != nil {
			realmURL := chatFileURL(a.session.Server, room.Realm.Picture)
			ui.Box().Style(s.Of(
				s.Position(s.Absolute), s.Bottom(-2), s.Right(-2),
				s.Width(20), s.Height(20), s.Radius(iui.RadiusCapsule),
				s.Background(iui.FrameBg), s.Overflow(s.Clip),
			)).Children(func() {
				remoteAvatar(room.Realm.DisplayName(), realmURL, iui.AvatarOptions{Size: iui.AvatarXs, Blurhash: room.Realm.Picture.BlurHash()})
			})
		}
	})
}

// chatRoomAvatarStatus draws a room avatar with its online dot, dotPx across
// and overhanging the avatar box by overhang on the right and bottom.
func (a *App) chatRoomAvatarStatus(room network.ChatRoom, myID string, px, dotPx, overhang float32) {
	title := room.TitleFor(myID)
	avatarFile := room.AvatarFile(myID)
	avatarURL := chatFileURL(a.session.Server, avatarFile)
	iui.AvatarWithStatus(func() {
		remoteAvatar(title, avatarURL, iui.AvatarOptions{SizePx: px, Blurhash: avatarFile.BlurHash()})
	}, iui.AvatarStatusOptions{
		Size: px, Color: iui.Online, BadgeSize: dotPx,
		Right: -overhang, Bottom: -overhang,
	})
}

func (a *App) chatRoomPane(st *chatStore, showBack bool) {
	c := ui.Current()
	ui.DynamicOn(func() string {
		id := st.activeRoomID.Get()
		if id == "" {
			return ""
		}
		for _, r := range st.rooms.Get() {
			if r.ID == id {
				return id
			}
		}
		return ""
	}, func(roomID string) {
		if roomID == "" {
			emptyStyle := []s.Attr{
				s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center),
				s.Padding(24),
			}
			if !showBack {
				emptyStyle = append(emptyStyle,
					s.Radius(iui.RadiusCard, iui.RadiusCard, 0, 0),
					s.Background(a.glassCanvas()),
					s.Overflow(s.Clip),
				)
			}
			ui.Box().Style(s.Of(emptyStyle...)).Children(func() {
				ui.Column().Style(s.Of(
					s.Align(s.Center), s.Gap(14), s.MaxWidth(320),
				)).Children(func() {
					ui.Box().Style(s.Of(
						s.Width(64), s.Height(64), s.Radius(32),
						s.Background(iui.PrimarySoft),
						s.Align(s.Center), s.Justify(s.Center),
					)).Children(func() {
						iui.GlyphIcon(icons.MaterialChat).Element(28).Style(s.Of(s.Width(28), s.Height(28), s.TextColor(iui.Primary)))
					})
					ui.Text(locales.ChatSelectRoom()).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(15), s.FontWeight(s.Semibold),
						s.TextColor(iui.BaseContent), s.TextAlign(s.Center),
					))
				})
			})
			return
		}

		room := st.roomByID(roomID)
		if room == nil {
			return
		}
		myID := st.myAccountID()
		roomTitle := room.TitleFor(myID)

		// Opening or closing the docked room info sidebar narrows or widens the
		// timeline column, changing wrapped bubble heights. Keep the viewport
		// pinned to the bottom during the transition if the user was near it.
		ui.Watch(st.infoOpen.Get, func(_, _ bool) {
			if st.msgScroll.MaxY()-st.msgScroll.Y() < 120 {
				now := c.Now()
				if now.IsZero() {
					now = time.Now()
				}
				st.stickToBottomUntil = now.Add(450 * time.Millisecond)
				st.lastStickMaxY = st.msgScroll.MaxY()
			}
		})

		iui.SidePanel(st.infoOpen, iui.SidePanelOptions{
			Label:      locales.ChatRoomInfo(),
			Width:      304,
			Wide:       func() bool { return c.Size().Get().Width >= 1040 },
			Background: a.glassColor(iui.Base200, glassBase200Alpha),
			Gap:        8,
		}, func() {
			paneStyle := []s.Attr{
				s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0),
			}
			if !showBack {
				paneStyle = append(paneStyle,
					s.Radius(iui.RadiusCard, iui.RadiusCard, 0, 0),
					s.Background(a.glassCanvas()),
					s.Overflow(s.Clip),
				)
			}
			pane := ui.Box().Style(s.Of(paneStyle...))
			pane.Children(func() {
				// 1. Scrollable message timeline behind the floating header and composer pills.
				sv := iui.ScrollView(iui.ScrollOptions{
					State:  st.msgScroll,
					Extent: 28,
					Color:  a.glassColor(iui.ChatCanvasBg, glassCanvasAlpha),
				}, func() {
					ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(0, 14))).Children(func() {
						// Top spacer for the floating RoomAppBar pill (and optional pinned banner).
						ui.Box().Style(s.Of(s.Height(func() float32 {
							if len(st.pinsByRoom.Get()[room.ID]) > 0 {
								return 124
							}
							return 70
						})))

						roomID := room.ID
						autoLoadOlder(
							func() bool {
								entries := st.messagesByRoom.Get()[roomID]
								hasOlder := st.hasMoreOlder.Get()[roomID]
								if st.db != nil && st.window[roomID].older {
									hasOlder = true
								}
								return hasOlder && len(entries) > 0 && !st.loadingOlder.Get() &&
									!st.olderAnchorPending && !st.jumpLoading &&
									st.pendingJump.Peek() == "" && !st.pendingBottomScroll
							},
							st.loadingOlder.Get,
							func() int { return st.windowRev.Get()[roomID] },
							func() { st.loadOlderMessages(roomID) },
						)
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
										Icon:  iui.GlyphIcon(icons.MaterialChat),
										Title: locales.ChatEmptyMessages(),
									})
								})
								return
							}

							ui.ForStore(
								func() []chatTimelineGroup {
									entries := st.messagesByRoom.Get()[roomID]
									return buildChatTimelineGroups(entries)
								},
								func(g chatTimelineGroup) string { return g.key },
								func(groupItem *ui.Store[chatTimelineGroup]) {
									group := func() chatTimelineGroup { return groupItem.Get() }
									firstMsg := func() (chatTimelineRow, bool) {
										rows := group().rows
										if len(rows) == 0 {
											return chatTimelineRow{}, false
										}
										return rows[0], true
									}

									initGroup := groupItem.Peek()
									groupStyle := []s.Attr{s.Width(s.Fill), s.Padding(5, 0)}
									if len(initGroup.rows) > 0 {
										if _, ok := st.messageEnterStagger(roomID, initGroup.rows[0].key); ok {
											groupStyle = append(groupStyle,
												chatRowExpandMotion,
												s.Enter(s.Collapse(true), s.Opacity(0)),
											)
										}
									}

									ui.Column().Style(s.Of(groupStyle...)).Children(func() {
										ui.Show(func() bool {
											r, ok := firstMsg()
											return ok && r.showDate
										}, func() {
											ui.Dynamic(func() {
												if r, ok := firstMsg(); ok {
													a.chatDateDivider(c.Now(), r.entry.msg.CreatedAt)
												}
											})
										})

										// Sender name + timestamp row sits ABOVE the bubble run,
										// aligned with the bubble's left edge (avatar gutter + gap),
										// exact match of Solian.
										ui.Dynamic(func() {
											r, ok := firstMsg()
											if !ok {
												return
											}
											m := r.entry.msg
											nameColor := iui.BaseContent
											if st.isOwnMessage(m) {
												nameColor = iui.Primary
											}
											ui.Row().Style(s.Of(
												s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6),
												s.Padding(0, 0, 4, chatBubbleGutter),
											)).Children(func() {
												var senderAcc *network.Account
												if m.Sender != nil {
													senderAcc = m.Sender.Account
												}
												accountNameForAccount(senderAcc, m.SenderName(), s.Of(
													s.Font(iui.FontSans), s.FontSize(12.5), s.FontWeight(s.Semibold),
													s.TextColor(nameColor), s.SingleLine(true),
												))
												if !m.CreatedAt.IsZero() {
													ui.Text(formatMessageTime(c.Now(), m.CreatedAt)).Style(s.Of(
														s.Font(iui.FontSans), s.FontSize(11), s.TextColor(iui.Faint), s.NoShrink(true),
													))
												}
												if m.EditedAt != nil && !m.IsDeleted() {
													ui.Text("(" + locales.ChatEdited() + ")").Style(s.Of(
														s.Font(iui.FontSans), s.FontSize(10.5), s.TextColor(iui.Faint), s.NoShrink(true),
													))
												}
											})
										})

										ui.Row().Style(s.Of(
											s.Direction(s.Horizontal), s.Width(s.Fill),
											s.Align(s.Stretch), s.Gap(chatBubbleAvatarGp),
										)).Children(func() {
											// Sticky avatar gutter: the column spans the whole sender
											// run, so the avatar pins below the floating header while
											// the run scrolls past and rides up with its bottom.
											avatarCol := ui.Box().Style(s.Of(
												s.Width(chatBubbleAvatarSz), s.NoShrink(true),
											))
											avatarCol.Children(func() {
												ui.Dynamic(func() {
													r, ok := firstMsg()
													if !ok {
														return
													}
													m := r.entry.msg
													name := m.SenderName()
													var pic *network.File
													if m.Sender != nil {
														pic = m.Sender.AvatarFile()
													}
													box := ui.Box().Style(s.Of(
														s.Width(chatBubbleAvatarSz), s.Height(chatBubbleAvatarSz),
														s.Position(s.Sticky), s.Top(chatStickyAvatarTop),
													))
													box.Children(func() {
														a.chatMemberAvatar(st, *room, myID, m.SenderAccountID(), name, pic, chatBubbleAvatarSz)
													})
												})
											})

											ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0))).Children(func() {
												ui.ForStore(
													func() []chatTimelineRow { return group().rows },
													func(r chatTimelineRow) string { return r.key },
													func(item *ui.Store[chatTimelineRow]) {
														initRow := item.Peek()
														_, shouldAnimate := st.messageEnterStagger(roomID, initRow.key)

														outerStyle := []s.Attr{s.Width(s.Fill)}
														// Only continuation rows need their own Collapse expand;
														// the first row of a newly entering group expands with its group.
														if shouldAnimate && initRow.connectsAbove {
															outerStyle = append(outerStyle,
																chatRowExpandMotion,
																s.Enter(s.Collapse(true)),
															)
														}

														outer := ui.Column().Style(s.Of(outerStyle...))
														outer.Children(func() {
															// Read receipts overlay the message row in a stack so
															// appearing or clearing them never shifts the bubbles.
															rowEl := ui.ZStack().Style(s.Of(
																s.Width(s.Fill), s.Justify(s.Start), s.Align(s.Start),
															))
															if initRow.entry.msg.ID != "" {
																st.messageEls[initRow.entry.msg.ID] = rowEl
															}
															ui.Watch(
																func() string { return item.Get().entry.msg.ID },
																func(id, _ string) {
																	if id != "" && rowEl.Valid() {
																		st.messageEls[id] = rowEl
																	}
																},
															)
															rowEl.Children(func() {
																a.chatMessageBubbleStore(st, roomID, item)
																// Read-receipt avatars update independently so WS receipts
																// never rebuild the message list or drop focus. Keeping the
																// positioned row mounted lets new reader avatars enter with
																// a bouncy pop or fly from their previous message via Match.
																ui.Row().Style(s.Of(
																	s.Position(s.Absolute), s.Bottom(4), s.Right(10), s.ZIndex(1),
																	s.Direction(s.Horizontal), s.Align(s.Center),
																)).Children(func() {
																	ui.DynamicOnFunc(
																		func() []network.ChatMember {
																			cur := item.Get().entry
																			if cur.msg.ID == "" || cur.state != chatStateSent {
																				return nil
																			}
																			entries := st.messagesByRoom.Get()[roomID]
																			readMap := st.readReceiptsByRoom.Get()[roomID]
																			curRoom := st.roomByID(roomID)
																			if curRoom == nil {
																				curRoom = room
																			}
																			return computeReadReceiptsForMessage(*curRoom, entries, cur.msg.ID, myID, readMap)
																		},
																		func(readers []network.ChatMember) {
																			if len(readers) > 0 {
																				a.chatReadReceiptAvatars(roomID, readers)
																			}
																		},
																		sameReadReceiptMembers,
																	)
																})
															})
														})
													},
												)
											})
										})
									})
								},
							)
						})

						// Scrolling back down pages the newer stored window back in
						// from SQLite when the reader had slid up into older history.
						autoLoad(ui.AutoLoadOptions{
							Edge: s.End,
							More: func() bool {
								return st.windowHasNewer(roomID) && len(st.messagesByRoom.Get()[roomID]) > 0
							},
							Count: func() int { return st.windowRev.Get()[roomID] },
							Load:  func() { st.loadNewerMessages(roomID) },
						})

						a.chatUploadingPlaceholders(st, roomID)

						// Bottom spacer follows the floating composer's measured height
						// so banners, typing status, attachments and the drawer never
						// cover the newest message. The extra slack (on top of the
						// composer's 12 DIP bottom inset) is the clear gap between the
						// last bubble and the composer's top edge.
						ui.Box().Style(s.Height(func() float32 {
							h := st.composerHeight.Get()
							if h <= 0 {
								h = 48
							}
							return h + 30
						}))
					})
				})
				sv.Style(s.Of(s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0)))

				// A jump requested before the target was rendered scrolls it into
				// view once the rebuilt list has laid it out; while a new message is
				// expanding into view, keep the viewport pinned to the growing bottom.
				ui.AfterFrame(func() {
					if id := st.pendingJump.Peek(); id != "" {
						st.revealMessage(st.activeRoomID.Peek(), id)
						return
					}
					if st.pendingBottomScroll {
						if st.bottomScrollHold > 0 {
							st.bottomScrollHold--
						} else {
							st.pendingBottomScroll = false
						}
					}
					if st.olderAnchorPending {
						st.olderAnchorPending = false
						if el, ok := st.messageEls[st.olderAnchorID]; ok && el.Valid() {
							if delta := el.Bounds().Y - st.olderAnchorY; delta != 0 {
								st.msgScroll.ScrollTo(0, st.msgScroll.Y()+delta)
							}
						}
						st.olderAnchorID = ""
						// AutoLoad holds off while the anchor settles; re-evaluate
						// now so a still-short window keeps paging.
						if id := st.activeRoomID.Peek(); id != "" {
							st.bumpWindowRev(id)
						}
					}
					if !st.stickToBottomUntil.IsZero() {
						now := c.Now()
						if now.IsZero() {
							now = time.Now()
						}
						if now.After(st.stickToBottomUntil) {
							st.stickToBottomUntil = time.Time{}
							return
						}
						maxY := st.msgScroll.MaxY()
						if maxY > st.lastStickMaxY+0.5 {
							st.lastStickMaxY = maxY
							if maxY-st.msgScroll.Y() < 260 {
								st.msgScroll.ScrollTo(0, maxY)
							}
						}
					}
				})

				// 2. Floating split RoomAppBar at top: room identity on the
				// left and actions on the right, with pinned message and
				// active-call banners stacked cleanly underneath.
				a.chatRoomHeaderPill(st, *room, roomTitle, myID, showBack)
				ui.Show(func() bool { return st.searchOpen.Get() }, func() {
					a.chatRoomSearch(st, room.ID, roomTitle, myID)
				})
				ui.Show(func() bool { return !st.searchOpen.Get() }, func() {
					ui.Column().Style(s.Of(
						s.Position(s.Absolute), s.Top(70), s.Left(12), s.Right(12),
						s.ZIndex(35), s.Gap(6),
					)).PassThrough(true).Children(func() {
						a.chatRoomPinnedBanner(st, room.ID)
						a.chatCallBannerContent(room.ID)
					})
				})

				// 3. Floating "Jump to latest" button when scrolled up.
				ui.Show(func() bool {
					return !st.searchOpen.Get() && st.msgScroll.MaxY()-st.msgScroll.Y() > 160
				}, func() {
					fab := ui.ButtonBase().Label(locales.ChatJumpToLatest()).Style(s.Of(
						s.Position(s.Absolute), s.Right(18),
						s.Bottom(func() float32 {
							h := st.composerHeight.Get()
							if h <= 0 {
								h = 48
							}
							return h + 26
						}),
						s.ZIndex(25),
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
						iui.GlyphIcon(icons.MaterialExpandMore).Element(20).Style(s.Of(s.Width(20), s.Height(20)))
					})
				})

				// 4. Floating PillSurface composer at bottom, hidden while
				// the in-room search results occupy the content area.
				ui.Show(func() bool { return !st.searchOpen.Get() }, func() {
					a.chatComposerPill(st, room.ID, roomTitle, room.EncryptionMode > 0)
				})
			})
		}, func() {
			ui.Dynamic(func() {
				cur := st.roomByIDReactive(roomID)
				if cur == nil {
					cur = room
				}
				a.chatRoomInfoSidebar(st, *cur, cur.TitleFor(myID), myID)
			})
		})
	})
}

func (a *App) chatRoomHeaderPill(st *chatStore, room network.ChatRoom, roomTitle, myID string, showBack bool) {
	host := ui.Box().Style(s.Of(
		s.Position(s.Absolute), s.Top(12), s.Left(12), s.Right(12), s.ZIndex(40),
	)).PassThrough(true)
	host.Children(func() {
		ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Width(s.Fill), s.Height(iui.PillBarHeight),
			s.Align(s.Center), s.Gap(8),
		)).Children(func() {
			// Left piece: room identity capsule hugging its avatar, title and
			// status instead of stretching across the header.
			left := iui.PillSurface(iui.PillSurfaceOptions{
				Radius:       iui.RadiusCapsule,
				Loading:      func() bool { return st.syncing.Get() || st.loadingMessages.Get() },
				LoadingLabel: locales.ChatSyncing(),
			}, func() {
				ui.Row().Style(s.Of(
					s.Direction(s.Horizontal), s.Height(iui.PillBarHeight),
					s.Padding(0, 14, 0, 20), s.Gap(10), s.Align(s.Center),
				)).Children(func() {
					if showBack {
						back := ui.ButtonBase().Label(locales.Back()).Style(s.Of(
							s.Width(36), s.Height(36), s.Radius(iui.RadiusCapsule), s.NoShrink(true),
							s.Align(s.Center), s.Justify(s.Center),
							s.Background(s.Transparent), s.TextColor(iui.BaseContent),
							s.Hover(s.Background(iui.PillBg)),
							iui.ButtonMotion,
						))
						back.OnClick(func() {
							if a.nav.Router.CanGoBack() {
								a.popRoute()
								return
							}
							st.selectRoom("")
							a.replaceRoute(pathChat)
						})
						back.Children(func() {
							iui.GlyphIcon(icons.MaterialChevronLeft).Element(22).Style(s.Of(s.Width(22), s.Height(22)))
						})
					}

					ui.Row().Style(s.Of(
						s.Direction(s.Horizontal), s.MinWidth(0), s.Height(40),
						s.Gap(12), s.Align(s.Center),
					)).Children(func() {
						_, isOnline := onlineFriendForRoom(room, myID, st.onlineFriends.Get())
						a.chatRoomAvatarPx(room, myID, 36, false, isOnline)

						ui.Column().Style(s.Of(s.MinWidth(0))).Children(func() {
							ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(5))).Children(func() {
								ui.Text(roomTitle).Style(s.Of(
									s.Font(iui.FontSans), s.FontSize(15), s.FontWeight(s.Semibold),
									s.LineHeight(1.2), s.TextColor(iui.BaseContent), s.SingleLine(true),
								))
								if room.EncryptionMode != 0 {
									iui.GlyphIcon(icons.MaterialLock).Element(13).Style(s.Of(s.Width(13), s.Height(13), s.TextColor(iui.Faint), s.NoShrink(true)))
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
					})
				})
			})
			left.Style(s.Of(s.Width(s.Fit), s.MinWidth(0), s.Height(iui.PillBarHeight)))

			// Spacer keeps the actions capsule pinned to the right edge while
			// the identity capsule takes only the width it needs.
			ui.Box().Style(s.Of(s.Grow(1)))

			// Right piece: actions capsule pinned to the far edge.
			right := iui.PillSurface(iui.PillSurfaceOptions{
				Radius: iui.RadiusCapsule,
			}, func() {
				ui.Row().Style(s.Of(
					s.Direction(s.Horizontal), s.Height(iui.PillBarHeight), s.Padding(0, 16),
					s.Align(s.Center), s.Gap(2),
				)).Children(func() {
					action := func(label string, icon iui.Icon, onClick func(), active func() bool) {
						style := []s.Attr{
							s.Width(34), s.Height(34), s.NoShrink(true), s.Radius(iui.RadiusCapsule),
							s.Align(s.Center), s.Justify(s.Center),
							s.Background(s.Transparent), s.TextColor(iui.BaseContent),
							s.Hover(s.Background(iui.PillBg)),
							s.Pressed(s.Background(iui.Base300)),
							headerMotion,
						}
						if active != nil {
							style = append(style, s.When(active, s.Background(iui.Primary.Alpha(0.14))))
						}
						btn := ui.ButtonBase().Label(label).Tooltip(label).
							TooltipPlacement(ui.Placement{Side: ui.SideBottom, Align: s.Center, Offset: 6}).
							Style(s.Of(style...))
						btn.OnClick(onClick)
						btn.Children(func() {
							icon.Element(20).Style(s.Of(s.Width(20), s.Height(20)))
						})
					}
					action(locales.ChatSearchTitle(), iui.FilledGlyphIcon(icons.MaterialSearch), func() {
						st.infoOpen.Set(false)
						st.toggleRoomSearch(room.ID)
					}, st.searchOpen.Get)
					action(locales.ChatCallTitle(), iui.FilledGlyphIcon(icons.MaterialCall), func() { a.openChatCall(room.ID) }, nil)
					action(locales.ChatRoomInfo(), iui.FilledGlyphIcon(icons.MaterialMoreVert), func() {
						if st.infoOpen.Peek() {
							st.infoOpen.Set(false)
							return
						}
						cur := room
						if latest := st.roomByID(room.ID); latest != nil {
							cur = *latest
						}
						a.openChatDetail(st, cur)
					}, nil)
				})
			})
			right.Style(s.Of(s.NoShrink(true), s.Height(iui.PillBarHeight)))
		})
	})
}

// chatRoomInfoSidebar renders the room inspector inside iui.SidePanel
// (docked right sidebar on wide viewports, modal right drawer on narrow
// viewports) with animated Overview and Members tabs.
func (a *App) chatRoomInfoSidebar(st *chatStore, room network.ChatRoom, roomTitle, myID string) {
	_, isOnline := onlineFriendForRoom(room, myID, st.onlineFriends.Get())
	subtitle := chatRoomInfoSubtitle(room)

	ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0),
	)).Children(func() {
		// Header: room identity + close button.
		ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Width(s.Fill), s.NoShrink(true),
			s.Padding(14, 12, 10, 14), s.Align(s.Center), s.Gap(10),
		)).Children(func() {
			a.chatRoomAvatarPx(room, myID, 40, false, isOnline)
			ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
				ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(5), s.MinWidth(0))).Children(func() {
					ui.Text(roomTitle).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(15), s.FontWeight(s.Bold),
						s.TextColor(iui.BaseContent), s.SingleLine(true), s.MinWidth(0),
					))
					if room.EncryptionMode != 0 {
						iui.GlyphIcon(icons.MaterialLock).Element(13).Style(s.Of(
							s.Width(13), s.Height(13), s.TextColor(iui.Faint), s.NoShrink(true),
						))
					}
				})
				if subtitle != "" {
					ui.Text(subtitle).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(11.5), s.TextColor(iui.Faint), s.SingleLine(true),
					))
				}
			})
			closeBtn := ui.ButtonBase().Label(locales.Close()).Style(s.Of(
				s.Width(28), s.Height(28), s.Radius(iui.RadiusCapsule), s.NoShrink(true),
				s.Align(s.Center), s.Justify(s.Center),
				s.Background(s.Transparent), s.TextColor(iui.Dim),
				s.Hover(s.Background(iui.PillBg), s.TextColor(iui.BaseContent)),
				s.Pressed(s.Scale(0.92)),
				iui.ButtonMotion,
			))
			closeBtn.OnClick(func() { st.infoOpen.Set(false) })
			closeBtn.Children(func() {
				iui.GlyphIcon(icons.MaterialClose).Element(16).Style(s.Of(s.Width(16), s.Height(16)))
			})
		})

		// Segmented tabs: Room Info (Overview & Actions) | Members.
		ui.Box().Style(s.Of(
			s.Width(s.Fill), s.NoShrink(true), s.Padding(0, 12, 10, 12),
		)).Children(func() {
			iui.SegmentedTabs(st.infoTab, []iui.Tab{
				{Key: "overview", Label: locales.ChatRoomInfo()},
				{Key: "members", Label: locales.ChatMembers()},
			}, iui.TabBoxOptions{Label: locales.ChatRoomInfo()})
		})

		// Scrollable animated tab body.
		sv := iui.ScrollView(iui.ScrollOptions{
			Extent: 20,
			Color:  a.glassColor(iui.Base200, glassBase200Alpha),
		}, func() {
			ui.DynamicOn(st.infoTab.Get, func(tab string) {
				ui.Column().Style(s.Of(
					s.Width(s.Fill), s.Padding(4, 12, 24, 12), s.Gap(12),
					iui.ContentMotion,
					s.Enter(s.Opacity(0), s.Y(6)),
					s.Exit(s.Opacity(0), s.Y(-4)),
				)).Children(func() {
					if tab == "members" {
						a.chatRoomInfoMembersTab(st, room, myID)
						return
					}
					a.chatRoomInfoOverviewTab(st, room, myID)
				})
			})
		})
		sv.Style(s.Of(s.Grow(1), s.Width(s.Fill), s.MinHeight(0)))
	})
}

// chatRoomInfoSubtitle builds the quiet single-line metadata line under the
// room title without noisy flags such as read-receipt visibility.
func chatRoomInfoSubtitle(room network.ChatRoom) string {
	var parts []string
	if room.Slug != "" {
		parts = append(parts, "#"+room.Slug)
	} else if room.Realm != nil {
		if name := strings.TrimSpace(room.Realm.DisplayName()); name != "" {
			parts = append(parts, name)
		}
	}
	if room.IsPublic {
		parts = append(parts, locales.ChatRoomIsPublic())
	}
	if room.IsCommunity {
		parts = append(parts, locales.ChatRoomIsCommunity())
	}
	return strings.Join(parts, " · ")
}

func (a *App) chatRoomInfoOverviewTab(st *chatStore, room network.ChatRoom, myID string) {
	c := ui.Current()
	canManage := room.AccountID != nil && *room.AccountID == myID

	if desc := strings.TrimSpace(room.Description); desc != "" {
		ui.Box().Style(s.Of(
			s.Width(s.Fill), s.Padding(12, 14), s.Radius(iui.RadiusCard),
			s.Background(iui.CardBg),
		)).Children(func() {
			ui.Text(desc).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(13), s.LineHeight(1.5), s.TextColor(iui.BaseContent),
			))
		})
	}

	// Quick actions strip: compact equal-width tiles for common in-room actions.
	quickAction := func(label, tooltip string, icon iui.Icon, onClick func()) {
		btn := ui.ButtonBase().Label(label).Tooltip(tooltip).
			TooltipPlacement(ui.Placement{Side: ui.SideBottom, Align: s.Center, Offset: 4}).
			Style(s.Of(
				s.Grow(1), s.MinWidth(0),
				s.Direction(s.Vertical), s.Align(s.Center), s.Justify(s.Center),
				s.Padding(10, 4), s.Gap(5), s.Radius(iui.RadiusCard),
				s.Background(iui.CardBg), s.TextColor(iui.BaseContent),
				s.Hover(s.Background(iui.CardBgHover)),
				s.Pressed(s.Scale(0.96)),
				cardMotion,
			))
		btn.OnClick(onClick)
		btn.Children(func() {
			icon.Element(19).Style(s.Of(s.Width(19), s.Height(19), s.TextColor(iui.Primary)))
			ui.Text(label).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(11), s.FontWeight(s.Medium),
				s.TextColor(iui.BaseContent), s.SingleLine(true), s.TextAlign(s.Center),
			))
		})
	}

	shareURL := ""
	if room.Slug != "" {
		if scope := chatRoomShareScope(room); scope != "" {
			shareURL = "https://solian.app/chat/" + scope + "/" + room.Slug
		}
	}

	ui.Row().Style(s.Of(
		s.Direction(s.Horizontal), s.Width(s.Fill), s.Gap(6),
	)).Children(func() {
		quickAction(locales.NavSearch(), locales.ChatSearchTitle(), iui.GlyphIcon(icons.MaterialSearch), func() {
			st.infoOpen.Set(false)
			a.openChatSearch(room.ID)
		})
		quickAction(locales.ChatCallTitle(), locales.ChatCallTitle(), iui.GlyphIcon(icons.MaterialCall), func() {
			st.infoOpen.Set(false)
			a.openChatCall(room.ID)
		})
		if shareURL != "" {
			quickAction(locales.CopyLink(), locales.CopyLink(), iui.GlyphIcon(icons.MaterialLink), func() {
				c.WriteClipboard(shareURL)
				showSnackbar(c, locales.LinkCopied())
			})
		}
	})

	// Room management, opt-in E2EE & sync.
	editLabel := locales.ChatRoomDetails()
	editIcon := iui.GlyphIcon(icons.MaterialTune)
	if canManage {
		editLabel = locales.EditChatRoom()
		editIcon = iui.GlyphIcon(icons.MaterialEdit)
	}
	items := []iui.GroupedListItem{
		{
			Icon:  iui.FilledGlyphIcon(icons.MaterialPushPin),
			Title: locales.ChatPinnedMessages(),
			OnClick: func() {
				st.infoOpen.Set(false)
				a.openChatPins(room.ID)
			},
		},
		{
			Icon:  editIcon,
			Title: editLabel,
			OnClick: func() {
				st.infoOpen.Set(false)
				a.openChatRoomForm(st, room.ID)
			},
		},
	}
	if room.IsE2EE() {
		items = append(items, iui.GroupedListItem{
			Icon:  iui.FilledGlyphIcon(icons.MaterialLock),
			Title: "E2EE Enabled (Olm/Megolm)",
			OnClick: func() {
				showSnackbar(c, "Messages in this room are end-to-end encrypted using Olm/Megolm.")
			},
		})
	} else if canManage || room.IsDirect() {
		items = append(items, iui.GroupedListItem{
			Icon:  iui.GlyphIcon(icons.MaterialLockOpen),
			Title: "Enable E2EE (Opt-in)",
			OnClick: func() {
				a.enableRoomE2EE(st, room)
			},
		})
	}
	items = append(items, iui.GroupedListItem{
		Icon:     iui.GlyphIcon(icons.MaterialRefresh),
		Title:    locales.Refresh(),
		Trailing: func() {},
		OnClick:  func() { st.syncLatestMessages(room.ID) },
	})
	iui.GroupedList(items)

	// TOFU device key change warning banner when detected.
	ui.Show(func() bool { return st.e2ee != nil && st.e2ee.keyWarning.Get() != "" }, func() {
		ui.Box().Style(s.Of(
			s.Width(s.Fill), s.Padding(10, 12), s.Radius(iui.RadiusCard),
			s.Background(iui.WarningTint),
		)).Children(func() {
			ui.Text(func() string { return st.e2ee.keyWarning.Get() }).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(12), s.LineHeight(1.4), s.TextColor(iui.BaseContent),
			))
		})
	})
}

func (a *App) chatRoomInfoMembersTab(st *chatStore, room network.ChatRoom, myID string) {
	ui.Dynamic(func() {
		online, hasOnline := st.onlineByRoom.Get()[room.ID]
		onlineIDs := make(map[string]bool, len(online.OnlineAccounts))
		for _, acc := range online.OnlineAccounts {
			if acc.ID != "" {
				onlineIDs[acc.ID] = true
			}
		}

		members := st.detailMembers.Get()
		if len(members) == 0 {
			members = room.Members
		}
		byAccount := make(map[string]network.ChatMember, len(members))
		for _, m := range members {
			if m.AccountID != "" {
				byAccount[m.AccountID] = m
			}
		}

		type memberEntry struct {
			member network.ChatMember
			online bool
		}
		entries := make([]memberEntry, 0, len(members)+len(online.OnlineAccounts))
		seen := make(map[string]bool, len(members)+len(online.OnlineAccounts))
		if hasOnline {
			for _, acc := range online.OnlineAccounts {
				if acc.ID == "" || seen[acc.ID] {
					continue
				}
				seen[acc.ID] = true
				entry := memberEntry{
					member: network.ChatMember{AccountID: acc.ID, Account: &acc},
					online: true,
				}
				if m, ok := byAccount[acc.ID]; ok {
					entry.member = m
				}
				entries = append(entries, entry)
			}
		}
		for i := range members {
			m := members[i]
			if m.AccountID != "" && seen[m.AccountID] {
				continue
			}
			if m.AccountID != "" {
				seen[m.AccountID] = true
			}
			entries = append(entries, memberEntry{member: m, online: onlineIDs[m.AccountID]})
		}

		canManage := room.AccountID != nil && *room.AccountID == myID
		ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(8),
		)).Children(func() {
			total := len(members)
			if total == 0 {
				total = len(entries)
			}
			ui.Text(locales.ChatMembers() + " " + fmt.Sprintf("(%d)", total)).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(13), s.FontWeight(s.Semibold),
				s.TextColor(iui.Dim), s.Grow(1),
			))
			iui.Button(locales.ChatInviteMember(), iui.ButtonOptions{
				Size: iui.SizeXSmall,
				OnClick: func() {
					st.detailInviteQuery.Set("")
					st.detailInviteResults.Set(nil)
					st.detailInviteErr.Set("")
					st.detailInviteOpen.Set(true)
				},
			})
		})

		if st.detailLoading.Get() && len(entries) == 0 {
			iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonRows, Rows: 3})
			return
		}
		if len(entries) == 0 {
			ui.Box().Style(s.Of(s.Padding(16))).Children(func() {
				if msg := st.detailErr.Get(); msg != "" {
					ui.Text(msg).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.Dim),
					))
					return
				}
				iui.EmptyState(iui.EmptyStateOptions{
					Icon:  iui.GlyphIcon(icons.MaterialGroup),
					Title: locales.ChatMembers(),
				})
			})
			return
		}

		var onlineEntries, offlineEntries []memberEntry
		for _, e := range entries {
			if e.online {
				onlineEntries = append(onlineEntries, e)
			} else {
				offlineEntries = append(offlineEntries, e)
			}
		}

		renderGroup := func(title string, group []memberEntry) {
			ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(6))).Children(func() {
				if title != "" {
					ui.Text(title).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(12), s.FontWeight(s.Semibold),
						s.LetterSpacing(0.2), s.TextColor(iui.Dim), s.Padding(0, 6),
					))
				}
				ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(2))).Children(func() {
					const (
						outer float32 = 16
						inner float32 = 4
					)
					n := len(group)
					for i, e := range group {
						tl, tr, br, bl := inner, inner, inner, inner
						if i == 0 {
							tl, tr = outer, outer
						}
						if i == n-1 {
							bl, br = outer, outer
						}
						a.chatRoomMemberRow(st, room, e.member, myID, canManage, e.online, [4]float32{tl, tr, br, bl})
					}
				})
			})
		}

		if len(onlineEntries) > 0 && len(offlineEntries) > 0 {
			renderGroup(fmt.Sprintf("%s · %d", locales.Online(), len(onlineEntries)), onlineEntries)
			renderGroup(fmt.Sprintf("%s · %d", locales.Offline(), len(offlineEntries)), offlineEntries)
			return
		}
		renderGroup("", entries)
	})
}

func (a *App) chatDateDivider(now, when time.Time) {
	label := formatChatDateDivider(now, when)
	ui.Box().Style(s.Of(
		s.Width(s.Fill), s.Padding(14, 0, 8, 0), s.Align(s.Center),
	)).Children(func() {
		ui.Box().Style(s.Of(
			s.Padding(3, 12), s.Radius(iui.RadiusCapsule),
			s.Background(iui.Base200.Alpha(0.75)),
		)).Children(func() {
			ui.Text(label).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(11), s.FontWeight(s.Medium), s.TextColor(iui.Faint),
			))
		})
	})
}

type chatTimelineRow struct {
	key           string
	entry         chatEntry
	quoted        *network.ChatMessage
	showDate      bool
	connectsAbove bool
	connectsBelow bool
}

func (a chatTimelineRow) Equal(b chatTimelineRow) bool {
	if a.key != b.key ||
		a.showDate != b.showDate ||
		a.connectsAbove != b.connectsAbove ||
		a.connectsBelow != b.connectsBelow {
		return false
	}
	return reflect.DeepEqual(a.entry, b.entry) && reflect.DeepEqual(a.quoted, b.quoted)
}

func buildChatTimelineRows(entries []chatEntry) []chatTimelineRow {
	if len(entries) == 0 {
		return nil
	}
	byID := make(map[string]network.ChatMessage, len(entries))
	for _, e := range entries {
		if e.msg.ID != "" {
			byID[e.msg.ID] = e.msg
		}
	}
	rows := make([]chatTimelineRow, len(entries))
	for i, entry := range entries {
		var prev, next *chatEntry
		if i > 0 {
			prev = &entries[i-1]
		}
		if i+1 < len(entries) {
			next = &entries[i+1]
		}
		rows[i] = chatTimelineRow{
			key:           entry.stableKey(),
			entry:         entry,
			quoted:        resolveQuotedMessage(entry.msg, byID),
			showDate:      prev == nil || !sameCalendarDay(prev.msg.CreatedAt, entry.msg.CreatedAt),
			connectsAbove: prev != nil && sameSenderGroup(prev.msg, entry.msg),
			connectsBelow: next != nil && sameSenderGroup(entry.msg, next.msg),
		}
	}
	return rows
}

// chatTimelineGroup is one sender run: the bubbles that share a single sender
// avatar and header. The group is the sticky avatar's containing block, so
// one avatar stays pinned across the whole run as it scrolls (Solian's
// _StickyBubbleMessageGroup).
type chatTimelineGroup struct {
	key  string
	rows []chatTimelineRow
}

func (g chatTimelineGroup) Equal(b chatTimelineGroup) bool {
	if g.key != b.key || len(g.rows) != len(b.rows) {
		return false
	}
	for i := range g.rows {
		if !g.rows[i].Equal(b.rows[i]) {
			return false
		}
	}
	return true
}

func buildChatTimelineGroups(entries []chatEntry) []chatTimelineGroup {
	rows := buildChatTimelineRows(entries)
	if len(rows) == 0 {
		return nil
	}
	groups := make([]chatTimelineGroup, 0, len(rows))
	for i := 0; i < len(rows); {
		j := i + 1
		for j < len(rows) && rows[j].connectsAbove {
			j++
		}
		groups = append(groups, chatTimelineGroup{key: rows[i].key, rows: rows[i:j]})
		i = j
	}
	return groups
}

// chatMessageBubbleStore is a 1:1 port of Solian's MessageItemDisplayBubble
// backed by a per-row ui.Store so optimistic sends, edits, reactions and
// connected-corner transitions update in place without rebuilding the row or
// restarting its new-message enter animation.
func (a *App) chatMessageBubbleStore(
	st *chatStore,
	roomID string,
	item *ui.Store[chatTimelineRow],
) {
	hovered := ui.NewSignal(false)

	wrapper := ui.Column().Style(s.Of(
		s.Width(s.Fill),
		s.PaddingTop(func() float32 {
			if item.Get().connectsAbove {
				return 1
			}
			return 0
		}),
		s.PaddingBottom(func() float32 {
			if item.Get().connectsBelow {
				return 1
			}
			return 0
		}),
	))
	wrapper.OnHover(func(in bool) { hovered.Set(in) })
	wrapper.Children(func() {
		// Bubble row sits inside the sender group's right column; the group's
		// sticky avatar lives in its left gutter. The hover quick-action pill
		// overlays the row in a stack so showing it never reflows the bubble.
		ui.ZStack().Style(s.Of(
			s.Width(s.Fill), s.Justify(s.Start), s.Align(s.Start),
		)).Children(func() {
			// Hover timestamp in the gutter for continuation bubbles.
			ui.Show(func() bool { return item.Get().connectsAbove && hovered.Get() }, func() {
				m := item.Peek().entry.msg
				if !m.CreatedAt.IsZero() {
					ui.Box().Style(s.Of(
						s.Position(s.Absolute), s.Left(-chatBubbleGutter), s.Top(10),
						s.Width(chatBubbleAvatarSz), s.Align(s.Center),
					)).Children(func() {
						ui.Text(m.CreatedAt.Local().Format("15:04")).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(10), s.TextColor(iui.Faint), s.SingleLine(true),
						))
					})
				}
			})
			ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.End),
			)).Children(func() {
				// Shrink-wrapped IslandUI ChatBubble with Telegram-style softly
				// rounded connected corners, bouncy pop-in for incoming messages,
				// and composer-to-timeline morph flight for user-sent messages.
				initRow := item.Peek()
				bubble := iui.ChatBubble(iui.ChatBubbleOptions{
					OwnFn:         func() bool { return st.isOwnMessage(item.Get().entry.msg) },
					ConnectsAbove: func() bool { return item.Get().connectsAbove },
					ConnectsBelow: func() bool { return item.Get().connectsBelow },
					Radius:        chatBubbleRadius,
					MaxWidth:      580,
					Highlight: func() bool {
						id := item.Get().entry.msg.ID
						return id != "" && st.flashMsgID.Get() == id
					},
				}, nil)
				bubble.Style(s.Opacity(func() float32 {
					if item.Get().entry.state == chatStateSending {
						return chatSendingBubbleOpacity
					}
					return 1
				}))
				if morphTag, ok := st.messageSendMorphTag(roomID, initRow.key); ok {
					bubble.Style(
						iui.ChatBubbleMorphMotion(morphTag),
						chatBubbleEnterFrom,
					)
				} else if stagger, ok := st.messageEnterStagger(roomID, initRow.key); ok {
					bubble.Style(
						iui.ChatBubbleEnterMotion(time.Duration(stagger*35)*time.Millisecond),
						chatBubbleEnterFrom,
					)
				}
				bubble.ContextMenu(func(menu *ui.Menu) {
					entry := item.Peek().entry
					m := entry.msg
					isOwn := st.isOwnMessage(m)
					if !m.IsDeleted() && entry.state == chatStateSent {
						menu.Item(locales.ChatReply()).OnClick(func() { st.startReply(m) })
					}
					if !m.IsDeleted() && entry.state == chatStateSent && m.ID != "" {
						menu.Item(locales.ChatThread()).OnClick(func() { a.openChatThread(roomID, m.ID) })
						menu.Item(locales.ChatPinMessage()).OnClick(func() { a.pinChatMessage(roomID, m.ID) })
					}
					if strings.TrimSpace(m.Content) != "" && !m.IsDeleted() {
						menu.Item(locales.ChatCopyText()).OnClick(func() { ui.Current().WriteClipboard(m.Content) })
					}
					if st.rich != nil && !m.IsDeleted() && entry.state == chatStateSent && m.ID != "" {
						menu.Item(locales.React()).OnClick(func() {
							st.openReactionSheet(roomID, m.ID, "overview", "")
						})
					}
					if isOwn && !m.IsDeleted() && entry.state == chatStateSent && st.rich != nil {
						menu.Item(locales.ChatEdit()).OnClick(func() { st.startEdit(m) })
					}
					if (isOwn && !m.IsDeleted() && st.rich != nil) || entry.state == chatStateFailed {
						menu.Item(locales.ChatDelete()).OnClick(func() { st.deleteMessage(roomID, entry) })
					}
					menu.Separator()
					menu.EditItems()
				})

				bubble.Selectable()
				bubble.Children(func() {
					ui.DynamicOnFunc(
						func() struct {
							entry  chatEntry
							quoted *network.ChatMessage
						} {
							r := item.Get()
							return struct {
								entry  chatEntry
								quoted *network.ChatMessage
							}{entry: r.entry, quoted: r.quoted}
						},
						func(data struct {
							entry  chatEntry
							quoted *network.ChatMessage
						}) {
							entry := data.entry
							m := entry.msg
							quoted := data.quoted

							// Reply quote band at the top of the bubble (full-bleed wash,
							// matching Solian's MessageQuoteWidget merged style).
							if quoted != nil {
								targetID := ""
								if m.RepliedMessageID != nil {
									targetID = *m.RepliedMessageID
								}
								if targetID == "" {
									targetID = quoted.ID
								}
								quoteInk := iui.BaseContent
								if st.isOwnMessage(m) {
									quoteInk = iui.ChatBubbleOwnInk
								}
								band := ui.ButtonBase().Label(locales.ChatReplyingTo(quoted.SenderName())).Style(s.Of(
									s.Direction(s.Vertical), s.Align(s.Start), s.Width(s.Fill),
									s.Padding(6, 12), s.Gap(2),
									s.Background(iui.ChatQuoteWash),
									s.Hover(s.Background(iui.BaseContent.Alpha(0.09))),
									iui.CardMotion,
								))
								if targetID != "" {
									band.OnClick(func() { st.jumpToMessage(roomID, targetID) })
								}
								band.Children(func() {
									ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(5))).Children(func() {
										iui.GlyphIcon(icons.MaterialReply).Element(13).Style(s.Of(s.Width(13), s.Height(13), s.TextColor(quoteInk.Alpha(0.75)), s.NoShrink(true)))
										ui.Text(locales.ChatReplyingTo(quoted.SenderName())).Style(s.Of(
											s.Font(iui.FontSans), s.FontSize(11.5), s.FontWeight(s.Medium),
											s.TextColor(quoteInk.Alpha(0.85)), s.SingleLine(true),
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
											s.Font(iui.FontSans), s.FontSize(12), s.TextColor(quoteInk.Alpha(0.72)), s.SingleLine(true),
										))
									}
								})
							}

							// Local attachments of a pending message show their names while the
							// upload runs; the server's copy replaces them once sent.
							if len(entry.localAttachments) > 0 && entry.state != chatStateSent {
								ui.Column().Style(s.Of(
									s.Width(s.Fill), s.Gap(4), s.Padding(6, 8, 4, 8),
								)).Children(func() {
									for _, att := range entry.localAttachments {
										row := ui.Row().Style(s.Of(
											s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8),
											s.Padding(6, 10), s.Radius(10), s.Background(iui.Base200Soft),
										))
										row.Children(func() {
											att.icon().Element(14).Style(s.Of(s.Width(14), s.Height(14), s.TextColor(iui.Dim)))
											ui.Text(att.Name).Style(s.Of(
												s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.BaseContent), s.SingleLine(true),
											))
										})
									}
								})
							}

							// Attachments sit full-bleed directly in the bubble (matching Solian's
							// MessageItemDisplayBubble), clipped by the bubble's own MessageBubbleShape
							// corners instead of sitting inside the text body's padding.
							hasBodyText := m.IsDeleted() ||
								(m.IsEncrypted && strings.TrimSpace(m.Content) == "") ||
								strings.TrimSpace(m.Content) != ""
							hasEmbeds := !m.IsDeleted() && (m.HasAnyEmbeds() || len(extractStandalonePostLinks(m.Content)) > 0)
							hasReactions := len(m.ReactionsCount) > 0 && !m.IsDeleted()
							hasStatus := (entry.state == chatStateSending && entry.uploading) || entry.state == chatStateFailed
							hasBodyBlock := hasBodyText || hasEmbeds || hasReactions || hasStatus

							if !m.IsDeleted() && len(m.Attachments) > 0 {
								a.chatMessageAttachments(st, roomID, m.ID, m.Attachments, hasBodyBlock)
							}

							if hasBodyBlock {
								bodyInk := iui.BaseContent
								if st.isOwnMessage(m) {
									bodyInk = iui.ChatBubbleOwnInk
								}
								// Compact bubble padding matching Solian's MessageItemDisplayBubble
								// (EdgeInsets.fromLTRB(10, 6, 10, 6)).
								ui.Column().Style(s.Of(s.Padding(6, 10), s.Gap(4))).Children(func() {
									switch {
									case m.IsDeleted():
										ui.Text(locales.ChatMessageDeleted()).Style(s.Of(
											s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.Faint),
										))
									case m.IsEncrypted && strings.TrimSpace(m.Content) == "":
										ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(5))).Children(func() {
											iui.GlyphIcon(icons.MaterialLock).Element(13).Style(s.Of(s.Width(13), s.Height(13), s.TextColor(iui.Faint)))
											ui.Text(locales.ChatMessageEncrypted()).Style(s.Of(
												s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.Faint),
											))
										})
									case strings.TrimSpace(m.Content) != "":
										content := strings.TrimSpace(m.Content)
										if looksLikeMarkdown(content) || len(stickerPlaceholders(content)) > 0 {
											a.chatMarkdownContent(content)
										} else {
											ui.Text(content).Style(s.Of(
												s.Font(iui.FontSans), s.FontSize(chatBubbleFontSize), s.LineHeight(1.45),
												s.TextColor(bodyInk),
											))
										}
									}

									if hasEmbeds {
										a.chatMessageEmbeds(m)
									}

									if hasReactions {
										a.chatMessageReactions(st, roomID, m)
									}

									if entry.state == chatStateSending && entry.uploading {
										ui.ProgressBar(func() float64 {
											if cur, ok := st.pendingEntry(roomID, m.ClientMessageID); ok {
												return cur.uploadProgress
											}
											return entry.uploadProgress
										}).Style(s.Of(s.Width(160), s.Height(4), s.TextColor(iui.Primary)))
										ui.Text(locales.UploadingPercent(formatSeq(uint64(int(entry.uploadProgress*100 + 0.5))))).Style(s.Of(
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
						},
						func(a, b struct {
							entry  chatEntry
							quoted *network.ChatMessage
						}) bool {
							return reflect.DeepEqual(a, b)
						},
					)
				})

				// Sending indicator sits outside the bubble at its bottom-right as a
				// circular spinner (matching Solian's MessageIndicators). It stays
				// hidden for fast sends (the bubble is subtly translucent instead)
				// and appears only after chatSendingSpinnerDelay or on HTTP fallback.
				// Hidden while an inline attachment upload progress bar is already visible.
				ui.Show(func() bool {
					entry := item.Get().entry
					return entry.state == chatStateSending && !entry.uploading && (entry.showSpinner || entry.httpFallback)
				}, func() {
					ui.Box().Style(s.Of(
						s.Padding(0, 0, 2, 6), s.NoShrink(true),
						floatMotion,
						s.Enter(s.Opacity(0), s.Scale(0.75)),
						s.Exit(s.Opacity(0), s.Scale(0.75)),
					)).Children(func() {
						iui.ProgressRing(iui.ProgressRingOptions{
							Size:   12,
							Stroke: 1.8,
							Color:  iui.Dim,
							Track:  s.Transparent,
							Value:  func() float32 { return -1 },
							Label:  locales.ChatSending(),
						})
					})
				})
			})

			// Hover quick-action pill toolbar (matching Solian's desktop hover bar),
			// pinned to the row's top-right corner as Solian's Stack/Positioned does.
			ui.Show(func() bool {
				entry := item.Get().entry
				return hovered.Get() && !entry.msg.IsDeleted() && entry.state == chatStateSent
			}, func() {
				entry := item.Peek().entry
				m := entry.msg
				isOwn := st.isOwnMessage(m)
				bar := ui.Row().Style(s.Of(
					s.Position(s.Absolute), s.Top(-12), s.Right(8), s.ZIndex(5),
					s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(2), s.NoShrink(true),
					s.Padding(3, 5), s.Radius(iui.RadiusCapsule), chatFloatSurface,
					floatMotion,
					s.Enter(s.Opacity(0), s.Scale(0.94)),
					s.Exit(s.Opacity(0), s.Scale(0.94)),
				))
				bar.Children(func() {
					quickBtn := func(label string, icon iui.Icon, onClick func()) {
						b := ui.ButtonBase().Label(label).Tooltip(label).Style(s.Of(
							s.Width(28), s.Height(28), s.Radius(iui.RadiusCapsule),
							s.Align(s.Center), s.Justify(s.Center),
							s.Background(s.Transparent), s.TextColor(iui.Dim),
							s.Hover(s.Background(iui.PillBg), s.TextColor(iui.BaseContent)),
							iui.ButtonMotion,
						))
						b.OnClick(onClick)
						b.Children(func() { icon.Element(16).Style(s.Of(s.Width(16), s.Height(16))) })
					}
					quickBtn(locales.ChatReply(), iui.GlyphIcon(icons.MaterialReply), func() { st.startReply(m) })
					if st.rich != nil && m.ID != "" {
						quickBtn(locales.React(), iui.GlyphIcon(icons.MaterialAddReaction), func() {
							st.openReactionSheet(roomID, m.ID, "overview", "")
						})
					}
					if m.ID != "" {
						quickBtn(locales.ChatThread(), iui.GlyphIcon(icons.MaterialChatBubble), func() {
							a.openChatThread(roomID, m.ID)
						})
					}
					if isOwn && st.rich != nil {
						quickBtn(locales.ChatEdit(), iui.GlyphIcon(icons.MaterialEdit), func() { st.startEdit(m) })
					}
				})
			})
		})
	})
}

func (a *App) chatMessageAttachments(st *chatStore, roomID, msgID string, atts []network.Attachment, hasBodyBlock bool) {
	g := a.splitAttachments(atts)
	heroes := make([]any, len(g.media))
	for i := range g.media {
		heroes[i] = new(mediaHeroTag)
	}
	if len(g.media) == 1 {
		att := g.media[0]
		ratio := network.ImageRatio(att)
		w := float32(280)
		h := w / ratio
		if h > 320 {
			h = 320
			w = h * ratio
		}
		if h < 120 {
			h = 120
		}
		locale := ui.Current().Locale()
		a.attachmentMediaButton(att, heroes[0], attachmentMediaLabel(locale, att), s.Of(
			s.Width(w), s.Height(h), s.Radius(0), s.Overflow(s.Clip),
			s.Background(iui.Base200), s.Padding(0),
		), ui.Cover, 600, func() {
			a.openChatLightbox(st, roomID, msgID, g.media, 0, heroes...)
		})
	} else if len(g.media) > 1 {
		bottomPad := float32(8)
		if hasBodyBlock {
			bottomPad = 4
		}
		locale := ui.Current().Locale()
		ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Wrap(true), s.Gap(4),
			s.Padding(6, 6, bottomPad, 6),
		)).Children(func() {
			for idx, att := range g.media {
				i := idx
				item := att
				a.attachmentMediaButton(item, heroes[i], attachmentMediaLabel(locale, item), s.Of(
					s.Width(180), s.Height(140), s.Radius(10), s.Overflow(s.Clip),
					s.Background(iui.Base200), s.Padding(0),
				), ui.Cover, 600, func() {
					a.openChatLightbox(st, roomID, msgID, g.media, i, heroes...)
				})
			}
		})
	}
	bottomPad := float32(6)
	if hasBodyBlock {
		bottomPad = 2
	}
	if len(g.audio) > 0 {
		ui.Column().Style(s.Of(
			s.Width(s.Fill), s.MaxWidth(320), s.Gap(4), s.Padding(6, 6, bottomPad, 6),
		)).Children(func() {
			for _, att := range g.audio {
				a.audioAttachmentCard(att, true)
			}
		})
	}
	if len(g.docs) > 0 {
		ui.Column().Style(s.Of(
			s.Width(s.Fill), s.MaxWidth(attachmentDocMaxWidth), s.Gap(4), s.Padding(6, 6, bottomPad, 6),
		)).Children(func() {
			for _, att := range g.docs {
				a.attachmentDocument(att, true)
			}
		})
	}
}

func (a *App) chatMessageReactions(st *chatStore, roomID string, m network.ChatMessage) {
	entries := sortedReactions(m.ReactionsCount)
	if len(entries) == 0 {
		return
	}

	ui.Row().Style(s.Of(
		s.Direction(s.Horizontal), s.Wrap(true), s.Align(s.Center),
		s.GapX(6), s.GapY(6), s.PaddingTop(4),
	)).Children(func() {
		for _, entry := range entries {
			sym := entry.symbol
			a.reactionChip(
				sym,
				entry.count,
				m.ReactionsMade[sym],
				func() { st.toggleReaction(roomID, m.ID, sym, reactionAttitude(sym)) },
				func() { st.openReactionSheet(roomID, m.ID, "history", sym) },
			)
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

// chatUploadingActivities returns active peer file-upload placeholders in a
// stable sender order so rows do not jump as progress packets arrive.
func chatUploadingActivities(activities []chatActivityStatus) []chatActivityStatus {
	var out []chatActivityStatus
	for _, act := range activities {
		if act.activityType == "uploading" {
			out = append(out, act)
		}
	}
	return out
}

func (a *App) chatUploadingPlaceholders(st *chatStore, roomID string) {
	ui.ForStore(
		func() []chatActivityStatus {
			return chatUploadingActivities(st.activitiesByRoom.Get()[roomID])
		},
		func(act chatActivityStatus) string {
			if act.sender.ID != "" {
				return act.sender.ID
			}
			return act.sender.AccountID
		},
		func(item *ui.Store[chatActivityStatus]) {
			row := ui.Column().Style(s.Of(
				s.Width(s.Fill), s.Padding(5, 0),
				chatRowExpandMotion,
				s.Enter(s.Collapse(true), s.Opacity(0)),
				s.Exit(s.Collapse(true), s.Opacity(0)),
			))
			row.Children(func() {
				ui.Dynamic(func() {
					act := item.Get()
					ui.Row().Style(s.Of(
						s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6),
						s.Padding(0, 0, 4, chatBubbleGutter),
					)).Children(func() {
						accountNameForAccount(act.sender.Account, act.senderName(), s.Of(
							s.Font(iui.FontSans), s.FontSize(12.5), s.FontWeight(s.Semibold),
							s.TextColor(iui.BaseContent), s.SingleLine(true),
						))
					})
				})

				ui.Row().Style(s.Of(
					s.Direction(s.Horizontal), s.Width(s.Fill),
					s.Align(s.Start), s.Gap(chatBubbleAvatarGp),
				)).Children(func() {
					ui.Dynamic(func() {
						act := item.Get()
						remoteAvatar(act.senderName(), chatFileURL(a.session.Server, act.sender.AvatarFile()), iui.AvatarOptions{Size: iui.AvatarMd, Blurhash: act.sender.AvatarFile().BlurHash()})
					})

					bubble := iui.ChatBubble(iui.ChatBubbleOptions{
						Own:      false,
						Radius:   chatBubbleRadius,
						MaxWidth: 320,
					}, func() {
						ui.Column().Style(s.Of(s.Padding(8, 12), s.Gap(6))).Children(func() {
							ui.Row().Style(s.Of(
								s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6),
							)).Children(func() {
								iui.GlyphIcon(icons.MaterialUploadFile).Element(15).Style(s.Of(
									s.Width(15), s.Height(15), s.TextColor(iui.Primary), s.NoShrink(true),
								))
								ui.Dynamic(func() {
									p := item.Get().progress
									if p < 0 {
										p = 0
									} else if p > 1 {
										p = 1
									}
									pct := formatSeq(uint64(int(p*100 + 0.5)))
									ui.Text(locales.UploadingPercent(pct)).Style(s.Of(
										s.Font(iui.FontSans), s.FontSize(12.5), s.FontWeight(s.Medium),
										s.TextColor(iui.BaseContent), s.SingleLine(true),
									))
								})
							})
							ui.ProgressBar(func() float64 {
								p := item.Get().progress
								if p < 0 {
									return 0
								}
								if p > 1 {
									return 1
								}
								return p
							}).Style(s.Of(s.Width(180), s.Height(4), s.TextColor(iui.Primary)))
						})
					})
					bubble.Style(s.Opacity(chatSendingBubbleOpacity))
				})
			})
		},
	)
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

type chatReadReceiptMatchTag struct {
	roomID    string
	accountID string
}

var chatReadReceiptBadgeMotion = ui.Animate(&ui.Transition{
	Animation:    ui.BouncySpring(340 * time.Millisecond),
	Opacity:      true,
	Pose:         true,
	Position:     true,
	ExitDuration: iui.DurationFast,
	ExitEase:     iui.EaseIn,
})

func sameReadReceiptMembers(a, b []network.ChatMember) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].AccountID != b[i].AccountID {
			return false
		}
	}
	return true
}

func (a *App) chatReadReceiptAvatars(roomID string, readers []network.ChatMember) {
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
	for i, m := range visible {
		ml := float32(0)
		if i > 0 {
			ml = -overlap
		}
		name := m.DisplayName()
		url := chatFileURL(a.session.Server, m.AvatarFile())
		bh := m.AvatarFile().BlurHash()
		ui.Box().Style(s.Of(
			s.MarginLeft(ml), s.Width(avatarPx), s.Height(avatarPx),
			s.Radius(avatarPx/2), s.Overflow(s.Clip), s.NoShrink(true),
			ui.Animate(&ui.Transition{
				Animation:    ui.BouncySpring(360 * time.Millisecond),
				Match:        chatReadReceiptMatchTag{roomID: roomID, accountID: m.AccountID},
				Fly:          true,
				ScaleContent: true,
				Opacity:      true,
				Pose:         true,
				Position:     true,
				ExitDuration: iui.DurationFast,
				ExitEase:     iui.EaseIn,
			}),
			s.Enter(s.Opacity(0), s.Scale(0.45)),
			s.Exit(s.Opacity(0), s.Scale(0.45)),
		)).Tooltip(tip).Children(func() {
			remoteAvatar(name, url, iui.AvatarOptions{SizePx: avatarPx, Blurhash: bh})
		})
	}
	if extra > 0 {
		ui.Box().Style(s.Of(
			s.MarginLeft(-overlap), s.MinWidth(avatarPx), s.Height(avatarPx),
			s.Padding(0, 4), s.Radius(avatarPx/2), s.NoShrink(true),
			s.Background(iui.Base200), s.Align(s.Center), s.Justify(s.Center),
			chatReadReceiptBadgeMotion,
			s.Enter(s.Opacity(0), s.Scale(0.5)),
			s.Exit(s.Opacity(0), s.Scale(0.5)),
		)).Tooltip(tip).Children(func() {
			ui.Textf("+%d", extra).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(9.5), s.FontWeight(s.Bold), s.TextColor(iui.Dim),
			))
		})
	}
}

func (a *App) chatActivityIndicator(st *chatStore, roomID string) {
	ui.Show(func() bool {
		return hasVisibleChatActivity(st.activitiesByRoom.Get()[roomID])
	}, func() {
		bar := ui.Column().Style(s.Of(
			s.Width(s.Fill), s.Padding(6, 12), s.Gap(4),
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
						iui.TypingDots(iui.TypingDotsOptions{Color: iui.Dim})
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

func (a *App) chatComposerPill(st *chatStore, roomID, roomTitle string, isE2EE bool) {
	host := ui.AnimatedView(ui.Animation{Duration: iui.DurationSlow, Ease: iui.EaseOut}).Style(s.Of(
		s.Position(s.Absolute), s.Left(12), s.Right(12), s.Bottom(12), s.ZIndex(30),
	)).PassThrough(true)
	host.Children(func() {
		a.chatComposerCard(st, roomID, roomTitle, isE2EE)
	})
}

// chatComposerCard is the floating composer card: activity status, reply and
// edit banners, selected embed banners, attachment strip, input row and the
// expandable drawer.
func (a *App) chatComposerCard(st *chatStore, roomID, roomTitle string, isE2EE bool) {
	pill := iui.PillSurface(iui.PillSurfaceOptions{
		Radius:   28,
		PaddingY: 6,
		PaddingX: 8,
	}, func() {
		card := ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(6)))
		card.Children(func() {
			// Typing status lives inside the composer card surface.
			a.chatActivityIndicator(st, roomID)

			// Reply / Edit context banner.
			ui.Dynamic(func() {
				reply := st.replyingTo.Get()
				editing := st.editingMsg.Get()
				if reply == nil && editing == nil {
					return
				}
				icon := iui.GlyphIcon(icons.MaterialReply)
				title := ""
				snippet := ""
				if reply != nil {
					title = locales.ChatReplyingTo(reply.SenderName())
					snippet = strings.TrimSpace(reply.Content)
				} else if editing != nil {
					icon = iui.GlyphIcon(icons.MaterialEdit)
					title = locales.ChatEditing()
					snippet = strings.TrimSpace(editing.Content)
				}
				ui.Row().Style(s.Of(
					s.Direction(s.Horizontal), s.Width(s.Fill), s.Padding(8, 12), s.Gap(8),
					s.Align(s.Center), s.Radius(iui.RadiusControl), s.Background(iui.Base200),
				)).Children(func() {
					icon.Element(16).Style(s.Of(s.Width(16), s.Height(16), s.TextColor(iui.Primary), s.NoShrink(true)))
					ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
						ui.Text(title).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(12), s.FontWeight(s.Semibold),
							s.TextColor(iui.BaseContent), s.SingleLine(true),
						))
						if snippet != "" {
							ui.Text(snippet).Style(s.Of(
								s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim), s.SingleLine(true),
							))
						}
					})
					closeBtn := ui.ButtonBase().Label(locales.Close()).Style(s.Of(
						s.Width(26), s.Height(26), s.Radius(iui.RadiusCapsule),
						s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true),
						s.Background(s.Transparent), s.TextColor(iui.Dim),
						s.Hover(s.Background(iui.PillBg), s.TextColor(iui.BaseContent)),
						iui.ButtonMotion,
					))
					closeBtn.OnClick(st.cancelComposerAction)
					closeBtn.Children(func() {
						iui.GlyphIcon(icons.MaterialClose).Element(15).Style(s.Of(s.Width(15), s.Height(15)))
					})
				})
			})

			// Selected embed banners sit above the input row (matching Solian's
			// selected-survey / selected-fund / selected-location /
			// selected-calendar-event / selected-work-status banners).
			a.chatComposerSelectedEmbeds(st)

			// Pending attachments sit above the input row, each showing its upload.
			ui.Show(func() bool { return len(st.attachments.Get()) > 0 }, func() {
				ui.Box().Style(s.Of(s.Width(s.Fill), s.Padding(2, 4, 0, 4))).Children(func() {
					a.attachmentStrip(st.attachments, "chat_message", true)
				})
			})

			// Single-row floating PillSurface composer matching Solian's ChatInput:
			// [+] [frameless input] [send].
			ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(4),
			)).Children(func() {
				addBtn := ui.ButtonBase().Label(locales.MoreOptions()).Tooltip(locales.MoreOptions()).Style(s.Of(
					s.Width(38), s.Height(38), s.Radius(iui.RadiusCapsule), s.NoShrink(true),
					s.Align(s.Center), s.Justify(s.Center),
					s.Background(s.Transparent), s.TextColor(iui.Dim),
					s.When(st.composerExpanded.Get, s.Background(iui.PrimarySoft), s.TextColor(iui.Primary)),
					s.Hover(s.Background(iui.PillBg), s.TextColor(iui.BaseContent)),
					iui.ButtonMotion,
				))
				addBtn.OnClick(func() {
					st.composerExpanded.Set(!st.composerExpanded.Peek())
				})
				addBtn.Children(func() {
					ui.Dynamic(func() {
						if st.composerExpanded.Get() {
							iui.GlyphIcon(icons.MaterialClose).Element(20).Style(s.Of(s.Width(20), s.Height(20)))
							return
						}
						iui.GlyphIcon(icons.MaterialAdd).Element(20).Style(s.Of(s.Width(20), s.Height(20)))
					})
				})

				ui.ZStack().Style(s.Of(
					s.Grow(1), s.MinWidth(0), s.Height(38),
					s.Align(s.Center), s.Justify(s.Start),
				)).Children(func() {
					// Invisible morph-origin anchor matching the composer's surface
					// and the draft's footprint so sent bubbles fly straight out of
					// the input into the message timeline (Telegram-style).
					ui.Box().PassThrough(true).Style(s.Of(
						s.Radius(18), s.Background(iui.FrameBg),
						s.Dynamic(func() s.Attr {
							w, h := chatComposerAnchorSize(st.draft.Get())
							return s.Of(
								s.Width(w), s.Height(h),
								ui.Animate(&ui.Transition{
									Match: chatSendMorphTag{roomID: roomID, seq: st.sendMorphSeq.Get()},
									Fly:   true,
								}),
							)
						}),
					))

					in := ui.TextInput(st.draft).
						CaretGlide(iui.CaretGlideDuration).
						Placeholder(locales.ChatMessageHint(roomTitle)).
						OnChange(func() {
							if strings.TrimSpace(st.draft.Peek()) != "" {
								st.sendTypingStatus(roomID)
							}
						}).
						OnPaste(st.pasteAttachments).
						OnSubmit(func() {
							if a.EnterToSend() {
								st.submitComposer()
							}
						})
					in.FocusRing(false)
					in.Style(s.Of(
						s.Width(s.Fill), s.Height(38),
						s.Background(s.Transparent), s.BorderWidth(0),
						s.Padding(8, 6),
						s.Font(iui.FontSans), s.FontSize(14),
						s.TextColor(iui.BaseContent),
						s.CaretColor(iui.Primary), s.CaretWidth(iui.CaretWidth),
						s.SelectionColor(iui.Primary.Alpha(0.30)),
						s.PlaceholderColor(iui.Faint.Alpha(0.80)),
					))
				})

				// Send button transitions from quiet icon to filled Primary circle when ready.
				canSend := func() bool {
					return strings.TrimSpace(st.draft.Get()) != "" ||
						len(st.attachments.Get()) > 0 ||
						len(st.embeds.Get()) > 0
				}
				sendBtn := ui.ButtonBase().Label(locales.ChatSend()).Tooltip(locales.ChatSend()).Style(s.Of(
					s.Width(38), s.Height(38), s.Radius(iui.RadiusCapsule), s.NoShrink(true),
					s.Align(s.Center), s.Justify(s.Center),
					s.Background(s.Transparent), s.TextColor(iui.Dim),
					s.When(canSend, s.Background(iui.Primary), s.TextColor(iui.PrimaryContent)),
					s.Hover(s.Background(iui.PillBg)),
					iui.ButtonMotion,
				))
				sendBtn.OnClick(st.submitComposer)
				sendBtn.Children(func() {
					iui.GlyphIcon(icons.MaterialSend).Element(19).Style(s.Of(s.Width(19), s.Height(19)))
				})
			})

			// Expandable composer drawer inside the same PillSurface, matching
			// Solian's _ExpandedSection (Features / Attachments / Stickers tabs).
			ui.Show(st.composerExpanded.Get, func() {
				a.chatComposerExpandedDrawer(st, isE2EE)
			})
		})
	})
	pill.Style(s.Of(s.Width(s.Fill)))
	ui.AfterFrame(func() {
		if !pill.Valid() {
			return
		}
		h := pill.Bounds().H
		prev := st.composerHeight.Peek()
		if h > 0 && (h-prev > 0.5 || prev-h > 0.5) {
			if h > prev && st.msgScroll.MaxY()-st.msgScroll.Y() < 120 {
				now := ui.Current().Now()
				if now.IsZero() {
					now = time.Now()
				}
				st.stickToBottomUntil = now.Add(250 * time.Millisecond)
				st.lastStickMaxY = st.msgScroll.MaxY()
			}
			st.composerHeight.Set(h)
		}
	})
}

// chatComposerDrawerHeight is the fixed height of the expanded composer's
// content area, matching Solian's kInputDrawerExpandedHeight.
const chatComposerDrawerHeight float32 = 280

// chatComposerExpandedDrawer is Solian's _ExpandedSection: a rounded sheet
// under the input row holding the Features / Attachments / Stickers tabs,
// each an equal third with an underline indicator on the active tab.
func (a *App) chatComposerExpandedDrawer(st *chatStore, isE2EE bool) {
	insertDraft := func(snippet string) {
		cur := st.draft.Peek()
		if cur != "" && !strings.HasSuffix(cur, " ") && !strings.HasSuffix(cur, "\n") {
			cur += " "
		}
		st.draft.Set(cur + snippet)
	}

	drawer := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
		s.Overflow(s.Clip),
		floatMotion,
		s.Enter(s.Opacity(0), s.Y(8)),
		s.Exit(s.Opacity(0), s.Y(8)),
	))
	drawer.Children(func() {
		ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Width(s.Fill), s.Height(40), s.Align(s.Stretch),
		)).Children(func() {
			tabs := []struct {
				idx   int
				label string
			}{
				{0, locales.ChatComposerFeatures()},
				{1, locales.ChatComposerAttachments()},
				{2, locales.Stickers()},
			}
			ui.Dynamic(func() {
				cur := st.composerTab.Get()
				for _, tb := range tabs {
					tab := tb
					active := cur == tab.idx
					fg := iui.Dim
					bar := s.Transparent
					if active {
						fg = iui.BaseContent
						bar = iui.Primary
					}
					btn := ui.ButtonBase().Label(tab.label).Style(s.Of(
						s.Direction(s.Vertical), s.Grow(1), s.Height(s.Fill),
						s.Align(s.Center), s.Background(s.Transparent),
						s.Hover(s.Background(iui.CardBgHover)),
						cardMotion,
					))
					btn.OnClick(func() { st.composerTab.Set(tab.idx) })
					btn.Children(func() {
						ui.Box().Style(s.Of(
							s.Grow(1), s.Width(s.Fill), s.Align(s.Center), s.Justify(s.Center),
						)).Children(func() {
							ui.Text(tab.label).Style(s.Of(
								s.Font(iui.FontSans), s.FontSize(13.5), s.FontWeight(s.Semibold),
								s.TextColor(fg), s.SingleLine(true),
							))
						})
						ui.Box().Style(s.Of(
							s.Width(28), s.Height(3), s.Radius(2), s.Background(bar),
						))
					})
				}
			})
		})

		ui.Dynamic(func() {
			switch st.composerTab.Get() {
			case 1:
				a.chatComposerAttachmentsTab(st)
			case 2:
				a.stickerPicker(stickerPickerOptions{
					Height: chatComposerDrawerHeight,
					OnPick: func(pack network.StickerPack, sticker network.Sticker) {
						placeholder := ":" + pack.Prefix + "+" + sticker.Slug + ":"
						if sticker.Mode == network.StickerModeSticker {
							st.draft.Set(placeholder)
							st.submitComposer()
							return
						}
						insertDraft(placeholder)
					},
				})
			default:
				a.chatComposerFeaturesTab(st, isE2EE)
			}
		})
	})
}

// chatComposerGrid is the scrollable square-tile grid shared by the expanded
// composer's Features and Attachments tabs.
func chatComposerGrid(children func()) {
	ui.Box().Style(s.Of(
		s.Width(s.Fill), s.Height(chatComposerDrawerHeight), s.Padding(12),
	)).Children(func() {
		sv := iui.ScrollView(iui.ScrollOptions{Extent: 16, Color: iui.CardBg}, func() {
			ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Width(s.Fill), s.Wrap(true),
				s.GapX(8), s.GapY(8),
			)).Children(children)
		})
		sv.Style(s.Of(s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0)))
	})
}

// chatComposerTile is one square feature card: icon above label on a raised
// surface, as Solian's features grid draws them.
func chatComposerTile(label string, icon iui.Icon, onClick func()) {
	tile := ui.ButtonBase().Label(label).Style(s.Of(
		s.Direction(s.Vertical), s.Align(s.Center), s.Justify(s.Center), s.Gap(6),
		s.Width(96), s.Height(96), s.NoShrink(true),
		s.Radius(iui.RadiusControl), s.Background(iui.FrameBg),
		s.Hover(s.Background(iui.PillBg)),
		cardMotion,
	))
	tile.OnClick(onClick)
	tile.Children(func() {
		icon.Element(22).Style(s.Of(s.Width(22), s.Height(22), s.TextColor(iui.BaseContent)))
		ui.Text(label).Style(s.Of(
			s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim), s.SingleLine(true),
		))
	})
}

func (a *App) chatComposerSelectedEmbeds(st *chatStore) {
	a.composerEmbedBanners(st.embeds)
}

func (a *App) chatComposerFeaturesTab(st *chatStore, isE2EE bool) {
	chatComposerGrid(func() {
		a.composerFeatureTiles(isE2EE, st.setComposerEmbed)
	})
}

func (a *App) chatComposerAttachmentsTab(st *chatStore) {
	actions := []struct {
		label   string
		icon    iui.Icon
		filters []iuf.FileFilter
	}{
		{locales.ChatAttachImage(), iui.GlyphIcon(icons.MaterialImage), []iuf.FileFilter{{Name: locales.ChatAttachImage(), MIMETypes: []string{"image/*"}}}},
		{locales.ChatAttachVideo(), iui.GlyphIcon(icons.MaterialMovie), []iuf.FileFilter{{Name: locales.ChatAttachVideo(), MIMETypes: []string{"video/*"}}}},
		{locales.ChatAttachAudio(), iui.GlyphIcon(icons.MaterialMusicNote), []iuf.FileFilter{{Name: locales.ChatAttachAudio(), MIMETypes: []string{"audio/*"}}}},
		{locales.ChatAttachFile(), iui.GlyphIcon(icons.MaterialAttachFile), nil},
	}
	chatComposerGrid(func() {
		for _, act := range actions {
			item := act
			chatComposerTile(item.label, item.icon, func() { st.pickAttachments(item.filters) })
		}
	})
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
		names := make([]string, 0, chatOnlineNamesMax)
		for _, acc := range online.OnlineAccounts {
			name := strings.TrimSpace(acc.DisplayName())
			if name == "" {
				continue
			}
			names = append(names, name)
			if len(names) == chatOnlineNamesMax {
				break
			}
		}
		if len(names) > 0 {
			return locales.ChatOnlineUsers(strings.Join(names, ", "), online.OnlineCount), online.OnlineCount >= 2
		}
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
