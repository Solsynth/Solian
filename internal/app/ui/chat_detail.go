package ui

import (
	"context"
	"strings"
	"time"

	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf/blueprints/iui"
	"src.solsynth.dev/islandui/iuf/icons"
	s "src.solsynth.dev/islandui/iuf/style"
	"src.solsynth.dev/islandui/iuf/ui"
)

// ChatDetailSource supplies the room detail, membership, and settings
// operations.
type ChatDetailSource interface {
	GetChatRoom(ctx context.Context, id string) (network.ChatRoom, error)
	DeleteChatRoom(ctx context.Context, id string) error
	LeaveChatRoom(ctx context.Context, id string) error
	GetChatRoomIdentity(ctx context.Context, roomID string) (network.ChatMember, error)
	ListChatRoomMembers(ctx context.Context, id string, offset, take int) ([]network.ChatMember, int, error)
	RemoveChatRoomMember(ctx context.Context, roomID, accountID string) error
	UpdateChatMemberNotify(ctx context.Context, roomID string, level int) (network.ChatMember, error)
	UpdateChatMemberProfile(ctx context.Context, roomID, nick string) (network.ChatMember, error)
	InviteChatMember(ctx context.Context, roomID, accountID string) (network.ChatMember, error)
}

func chatNotifyLabel(level int) string {
	switch level {
	case 0:
		return locales.ChatNotifyLevelAll()
	case 1:
		return locales.ChatNotifyLevelMention()
	default:
		return locales.ChatNotifyLevelNone()
	}
}

func chatRoomShareScope(room network.ChatRoom) string {
	if room.Realm != nil && strings.TrimSpace(room.Realm.Slug) != "" {
		return room.Realm.Slug
	}
	if room.AccountID != nil {
		for _, m := range room.Members {
			if m.AccountID == *room.AccountID && m.Account != nil && strings.TrimSpace(m.Account.Name) != "" {
				return m.Account.Name
			}
		}
	}
	return ""
}

func (st *chatStore) replaceRoom(room network.ChatRoom) {
	list := append([]network.ChatRoom(nil), st.rooms.Peek()...)
	for i := range list {
		if list[i].ID == room.ID {
			list[i] = room
		}
	}
	st.rooms.Set(list)
}

// openChatDetail opens the room info sidebar and loads the room identity and
// member list.
func (a *App) openChatDetail(st *chatStore, room network.ChatRoom) {
	cp := room
	st.detailRoom.Set(&cp)
	st.detailErr.Set("")
	st.detailIdentity.Set(nil)
	st.detailMembers.Set(nil)
	st.infoOpen.Set(true)
	a.loadChatDetail(st, room.ID)
}

func (a *App) loadChatDetail(st *chatStore, roomID string) {
	c := ui.Current()
	src, ok := a.session.Source.(ChatDetailSource)
	if !ok {
		st.detailLoading.Set(false)
		st.detailErr.Set(locales.ChatSignInBody())
		return
	}
	if c == nil {
		return
	}
	ctx := context.Background()
	st.detailLoading.Set(true)
	st.detailErr.Set("")
	go func() {
		room, err := src.GetChatRoom(ctx, roomID)
		if err != nil {
			c.Post(func() {
				st.detailLoading.Set(false)
				st.detailErr.Set(err.Error())
			})
			return
		}
		identity, idErr := src.GetChatRoomIdentity(ctx, roomID)
		members, _, memErr := src.ListChatRoomMembers(ctx, roomID, 0, 100)
		c.Post(func() {
			st.detailLoading.Set(false)
			st.detailRoom.Set(&room)
			if idErr == nil {
				ic := identity
				st.detailIdentity.Set(&ic)
			}
			if memErr == nil {
				st.detailMembers.Set(members)
			}
			st.replaceRoom(room)
		})
	}()
}

// chatRoomOverlays renders the room dialogs owned by the chat shell: the
// create/edit room form, the invite member picker and the destructive-action
// confirmation.
func (a *App) chatRoomOverlays(st *chatStore) {
	c := ui.Current()
	a.chatRoomFormDialog(st)

	// Invite member dialog.
	iui.Dialog(st.detailInviteOpen, iui.DialogOptions{
		Title:      locales.ChatInviteMember(),
		CloseLabel: locales.Close(),
		MaxWidth:   440,
		Height:     480,
	}, func() {
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(12, 14, 16, 16), s.Gap(10))).Children(func() {
			se := iui.SearchField(st.detailInviteQuery, iui.SearchOptions{
				Placeholder: locales.ChatInviteMemberPlaceholder(),
				Label:       locales.ChatInviteMemberPlaceholder(),
				ClearLabel:  locales.ClearSearch(),
			})
			se.Style(s.Of(s.Width(s.Fill)))
			if msg := st.detailInviteErr.Get(); msg != "" {
				ui.Text(msg).Style(s.Of(s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.Error)))
			}
			ui.Dynamic(func() {
				results := st.detailInviteResults.Get()
				if st.detailInviting.Get() {
					ui.Text(locales.Processing()).Style(s.Of(s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim)))
				}
				for i := range results {
					acc := results[i]
					btn := ui.ButtonBase().Label(acc.DisplayName()).Style(s.Of(
						s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(10),
						s.Padding(8, 10), s.Radius(iui.RadiusControl), s.Background(s.Transparent),
						s.Hover(s.Background(iui.CardBgHover)), cardMotion,
					))
					btn.OnClick(func() {
						st.detailInviting.Set(true)
						src, ok := a.session.Source.(ChatDetailSource)
						room := st.detailRoom.Peek()
						if !ok || room == nil {
							st.detailInviting.Set(false)
							return
						}
						go func() {
							_, err := src.InviteChatMember(context.Background(), room.ID, acc.ID)
							c.Post(func() {
								st.detailInviting.Set(false)
								if err != nil {
									st.detailInviteErr.Set(err.Error())
									return
								}
								st.detailInviteOpen.Set(false)
								showSnackbar(c, locales.ChatInviteSent())
								a.loadChatDetail(st, room.ID)
							})
						}()
					})
					btn.Children(func() {
						av := ui.Box().Style(s.Of(s.Width(32), s.Height(32), s.NoShrink(true)))
						av.Children(func() {
							remoteAvatar(acc.Name, network.AccountPictureURL(a.session.Server, &acc), iui.AvatarOptions{Size: iui.AvatarXs, Blurhash: network.AccountPictureBlurHash(&acc)})
						})
						ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(1))).Children(func() {
							ui.Text(acc.DisplayName()).Style(s.Of(
								s.Font(iui.FontSans), s.FontSize(13), s.FontWeight(s.Semibold),
								s.TextColor(iui.BaseContent), s.SingleLine(true),
							))
							ui.Text("@" + acc.Name).Style(s.Of(
								s.Font(iui.FontSans), s.FontSize(11.5), s.TextColor(iui.Dim), s.SingleLine(true),
							))
						})
					})
				}
			})
		})
	})

	// Confirm dialog for remove member / leave / delete.
	ui.Dynamic(func() {
		kind := st.detailConfirmKind.Get()
		title := locales.DeleteChatRoom()
		body := locales.DeleteChatRoomHint()
		action := locales.DeleteChatRoom()
		switch kind {
		case "leave":
			title = locales.LeaveChatRoom()
			body = locales.LeaveChatRoomHint()
			action = locales.LeaveChatRoom()
		case "remove":
			title = locales.ChatRemoveMember()
			body = ""
			if m := st.detailConfirmTarget.Peek(); m != nil {
				body = locales.ChatRemoveMember() + ": " + m.DisplayName()
			}
			action = locales.ChatRemoveMember()
		}
		iui.Dialog(st.detailConfirmOpen, iui.DialogOptions{
			Title:      title,
			CloseLabel: locales.Close(),
			MaxWidth:   420,
		}, func() {
			ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(12, 14, 16, 16), s.Gap(14))).Children(func() {
				if body != "" {
					ui.Text(body).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(13.5), s.TextColor(iui.BaseContent), s.LineHeight(1.45),
					))
				}
				ui.Row().Style(s.Of(
					s.Direction(s.Horizontal), s.Width(s.Fill), s.Justify(s.End), s.Gap(8),
				)).Children(func() {
					iui.Button(locales.Cancel(), iui.ButtonOptions{
						Size:    iui.SizeSmall,
						OnClick: func() { st.detailConfirmOpen.Set(false) },
					})
					iui.ButtonDanger(action, iui.ButtonOptions{
						Size: iui.SizeSmall,
						OnClick: func() {
							st.detailConfirmOpen.Set(false)
							room := st.detailRoom.Peek()
							src, ok := a.session.Source.(ChatDetailSource)
							if room == nil || !ok {
								return
							}
							k := st.detailConfirmKind.Peek()
							target := st.detailConfirmTarget.Peek()
							go func() {
								var err error
								switch k {
								case "leave":
									err = src.LeaveChatRoom(context.Background(), room.ID)
								case "delete":
									err = src.DeleteChatRoom(context.Background(), room.ID)
								case "remove":
									if target != nil {
										err = src.RemoveChatRoomMember(context.Background(), room.ID, target.AccountID)
									}
								}
								c.Post(func() {
									if err != nil {
										showSnackbar(c, err.Error())
										return
									}
									switch k {
									case "leave":
										st.formOpen.Set(false)
										st.selectRoom("")
										st.refreshRooms()
										showSnackbar(c, locales.ChatRoomLeft())
									case "delete":
										st.formOpen.Set(false)
										st.selectRoom("")
										st.refreshRooms()
										showSnackbar(c, locales.ChatRoomDeleted())
									case "remove":
										showSnackbar(c, locales.ChatMemberRemoved())
										a.loadChatDetail(st, room.ID)
									}
								})
							}()
						},
					})
				})
			})
		})
	})

	// Invite recipient search.
	var searchSeq int
	ui.Watch(st.detailInviteQuery.Get, func(q, _ string) {
		q = strings.TrimSpace(q)
		if q == "" {
			st.detailInviteResults.Set(nil)
			return
		}
		search, ok := a.session.Source.(storeAccountSearchSource)
		if !ok {
			return
		}
		searchSeq++
		seq := searchSeq
		go func() {
			res, err := search.SearchAccounts(context.Background(), q, 0, 10)
			c.Post(func() {
				if seq != searchSeq {
					return
				}
				if err != nil {
					st.detailInviteErr.Set(err.Error())
					return
				}
				st.detailInviteResults.Set(res.Accounts)
			})
		}()
	})
}

func (a *App) chatDetailBadge(label string, ink s.Color) {
	ui.Text(label).Style(s.Of(
		s.Font(iui.FontSans), s.FontSize(10.5), s.FontWeight(s.Bold), s.TextColor(ink),
		s.Padding(2, 7), s.Radius(iui.RadiusCapsule), s.Background(ink.Alpha(0.14)),
		s.NoShrink(true), s.SingleLine(true),
	))
}

func (a *App) chatDetailHeading(title string) {
	ui.Text(title).Style(s.Of(
		s.Font(iui.FontSans), s.FontSize(13), s.FontWeight(s.Bold),
		s.TextColor(iui.Dim), s.PaddingTop(2),
	))
}

func (a *App) chatDetailCheckbox(on bool) {
	box := ui.Box().Style(s.Of(
		s.Width(20), s.Height(20), s.NoShrink(true), s.Radius(5),
		s.Align(s.Center), s.Justify(s.Center),
	))
	if on {
		box.Style(s.Of(s.Background(iui.Primary)))
		box.Children(func() {
			iui.GlyphIcon(icons.MaterialCheck).Element(15).Style(s.Of(s.Width(15), s.Height(15), s.TextColor(iui.PrimaryContent)))
		})
	} else {
		box.Style(s.Of(s.Background(iui.Base300)))
	}
}

func (a *App) chatDetailAction(icon iui.Icon, label, subtitle string, ink s.Color, onClick func()) {
	btn := ui.ButtonBase().Label(label).Style(s.Of(
		s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(10),
		s.Padding(10, 12), s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
		s.Hover(s.Background(iui.CardBgHover)), cardMotion,
	))
	btn.OnClick(onClick)
	btn.Children(func() {
		icon.Element(18).Style(s.Of(s.Width(18), s.Height(18), s.TextColor(ink)))
		ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
			ui.Text(label).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(13.5), s.FontWeight(s.Semibold), s.TextColor(ink),
			))
			if subtitle != "" {
				ui.Text(subtitle).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(11.5), s.TextColor(iui.Dim),
				))
			}
		})
	})
}

// chatRoomMemberRow renders one member of the sidebar's grouped member list
// with its online dot, role badges and (for managers) the remove action.
func (a *App) chatRoomMemberRow(st *chatStore, room network.ChatRoom, member network.ChatMember, myID string, canManage, isOnline bool, radii [4]float32) {
	row := ui.ButtonBase().Label(member.DisplayName()).Style(s.Of(
		s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(10),
		s.Padding(8, 12), s.Radius(radii[0], radii[1], radii[2], radii[3]),
		s.Background(iui.CardBg),
		s.Hover(s.Background(iui.CardBgHover)),
		s.Pressed(s.Background(iui.Base300)),
		iui.ButtonMotion,
	))
	row.OnClick(func() {
		if uname := strings.TrimPrefix(member.Handle(), "@"); uname != "" {
			a.openAccount(uname)
		}
	})
	row.Children(func() {
		dotColor := s.Color{}
		if isOnline {
			dotColor = iui.Online
		}
		iui.AvatarWithStatus(func() {
			remoteAvatar(member.DisplayName(), chatMemberPictureURL(a.session.Server, &member), iui.AvatarOptions{SizePx: 32, Blurhash: member.AvatarFile().BlurHash()})
		}, iui.AvatarStatusOptions{
			Size: 32, Color: dotColor, BadgeSize: 9, Right: -1, Bottom: -1,
		})
		ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(1))).Children(func() {
			ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(5), s.MinWidth(0),
			)).Children(func() {
				ui.Text(member.DisplayName()).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(13.5), s.FontWeight(s.Semibold),
					s.TextColor(iui.BaseContent), s.SingleLine(true), s.MinWidth(0),
				))
				if myID != "" && member.AccountID == myID {
					a.chatDetailBadge(locales.You(), iui.Primary)
				}
				if room.AccountID != nil && member.AccountID == *room.AccountID {
					a.chatDetailBadge(locales.Owner(), iui.Secondary)
				}
				if member.TimeoutUntil != nil && member.TimeoutUntil.After(time.Now()) {
					a.chatDetailBadge(locales.ChatTimeout(), iui.Warning)
				}
			})
			if handle := member.Handle(); handle != "" {
				ui.Text(handle).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(11.5), s.TextColor(iui.Faint), s.SingleLine(true),
				))
			}
		})
		if canManage && member.AccountID != "" && member.AccountID != myID {
			more := ui.ButtonBase().Label(locales.MoreActions()).Tooltip(locales.MoreActions()).Style(s.Of(
				s.Width(30), s.Height(30), s.NoShrink(true), s.Radius(15), s.Align(s.Center),
				s.Justify(s.Center), s.Hover(s.Background(iui.PillBg)), cardMotion,
			))
			more.Menu(func(m *ui.Menu) {
				m.Item(locales.ChatRemoveMember()).OnClick(func() {
					cp := member
					st.detailConfirmTarget.Set(&cp)
					st.detailConfirmKind.Set("remove")
					st.detailConfirmOpen.Set(true)
				})
			})
			more.Children(func() {
				iui.GlyphIcon(icons.MaterialMoreVert).Element(18).Style(s.Of(s.Width(18), s.Height(18), s.TextColor(iui.Dim)))
			})
		}
	})
}

func chatMemberPictureURL(server string, member *network.ChatMember) string {
	if member == nil || member.Account == nil {
		return ""
	}
	return network.AccountPictureURL(server, member.Account)
}
