package app

import (
	"context"
	"fmt"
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
	UpdateChatRoom(ctx context.Context, id string, update network.ChatRoomUpdate) (network.ChatRoom, error)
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

// openChatDetail opens the room detail dialog and loads the room, identity,
// and members.
func (a *App) openChatDetail(st *chatStore, room network.ChatRoom) {
	st.infoOpen.Set(false)
	cp := room
	st.detailRoom.Set(&cp)
	st.detailName.Set(room.Name)
	st.detailDesc.Set(room.Description)
	st.detailSlug.Set(room.Slug)
	st.detailNick.Set("")
	st.detailErr.Set("")
	st.detailIdentity.Set(nil)
	st.detailMembers.Set(nil)
	st.detailOpen.Set(true)
	a.loadChatDetail(st, room.ID)
}

func (a *App) loadChatDetail(st *chatStore, roomID string) {
	c := ui.Current()
	src, ok := a.session.source.(ChatDetailSource)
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
			st.detailName.Set(room.Name)
			st.detailDesc.Set(room.Description)
			st.detailSlug.Set(room.Slug)
			if idErr == nil {
				ic := identity
				st.detailIdentity.Set(&ic)
				st.detailNick.Set(identity.Nick)
			}
			if memErr == nil {
				st.detailMembers.Set(members)
			}
			st.replaceRoom(room)
		})
	}()
}

func (a *App) updateChatRoom(st *chatStore, c *ui.Context, roomID string, update network.ChatRoomUpdate) {
	src, ok := a.session.source.(ChatDetailSource)
	if !ok || st.detailSaving.Peek() {
		return
	}
	st.detailSaving.Set(true)
	go func() {
		room, err := src.UpdateChatRoom(context.Background(), roomID, update)
		c.Post(func() {
			st.detailSaving.Set(false)
			if err != nil {
				showSnackbar(c, err.Error())
				return
			}
			st.detailRoom.Set(&room)
			st.detailName.Set(room.Name)
			st.detailDesc.Set(room.Description)
			st.detailSlug.Set(room.Slug)
			st.replaceRoom(room)
			showSnackbar(c, locales.ChatRoomUpdated())
		})
	}()
}

func (a *App) chatDetailDialog(st *chatStore) {
	c := ui.Current()
	iui.Dialog(st.detailOpen, iui.DialogOptions{
		Title:      locales.ChatRoomDetails(),
		CloseLabel: locales.Close(),
		MaxWidth:   540,
		Height:     680,
	}, func() {
		ui.Dynamic(func() {
			if msg := st.detailErr.Get(); msg != "" && st.detailRoom.Get() == nil {
				iui.EmptyState(iui.EmptyStateOptions{
					Icon:  iui.GlyphIcon(icons.MaterialWarning),
					Title: locales.FailedLoad(),
					Body:  msg,
					Action: func() {
						iui.ButtonPrimary(locales.Retry(), iui.ButtonOptions{
							Size: iui.SizeSmall,
							OnClick: func() {
								if rm := st.detailRoom.Peek(); rm != nil {
									a.loadChatDetail(st, rm.ID)
								}
							},
						})
					},
				})
				return
			}
			roomPtr := st.detailRoom.Get()
			if roomPtr == nil {
				return
			}
			room := *roomPtr
			myID := st.myAccountID()
			canManage := room.AccountID != nil && *room.AccountID == myID
			title := room.TitleFor(myID)

			body := ui.Column().Style(s.Of(
				s.Width(s.Fill), s.Padding(14, 16, 16, 18), s.Gap(14),
			))
			body.Children(func() {
				// Hero.
				hero := ui.Row().Style(s.Of(
					s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(12),
				))
				hero.Children(func() {
					av := ui.Box().Style(s.Of(s.Width(52), s.Height(52), s.NoShrink(true)))
					av.Children(func() { a.chatRoomAvatar(room, myID, iui.AvatarLg, true) })
					ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(3))).Children(func() {
						ui.Row().Style(s.Of(
							s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6),
						)).Children(func() {
							ui.Text(title).Style(s.Of(
								s.Font(iui.FontSans), s.FontSize(17), s.FontWeight(s.Bold),
								s.TextColor(iui.BaseContent), s.SingleLine(true),
							))
							if room.EncryptionMode != 0 {
								iui.GlyphIcon(icons.MaterialLock).Element(14).Style(s.Of(s.Width(14), s.Height(14), s.TextColor(iui.Faint)))
							}
						})
						if room.Slug != "" {
							ui.Text("#" + room.Slug).Style(s.Of(
								s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Faint),
							))
						}
						ui.Row().Style(s.Of(
							s.Direction(s.Horizontal), s.Wrap(true), s.Gap(6),
						)).Children(func() {
							if room.IsPublic {
								a.chatDetailBadge(locales.ChatRoomIsPublic(), iui.Primary)
							}
							if room.IsCommunity {
								a.chatDetailBadge(locales.ChatRoomIsCommunity(), iui.Secondary)
							}
							if room.ReadReceiptsPublic() {
								a.chatDetailBadge(locales.ReadReceiptsPublic(), iui.Success)
							}
						})
					})
				})
				if desc := strings.TrimSpace(room.Description); desc != "" {
					ui.Text(desc).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(13), s.LineHeight(1.45), s.TextColor(iui.Dim),
					))
				}

				// Share link.
				if room.Slug != "" {
					if scope := chatRoomShareScope(room); scope != "" {
						url := "https://solian.app/chat/" + scope + "/" + room.Slug
						share := ui.ButtonBase().Label(locales.ShareChatRoom()).Style(s.Of(
							s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(10),
							s.Padding(10, 12), s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
							s.Hover(s.Background(iui.CardBgHover)), cardMotion,
						))
						share.OnClick(func() {
							c.WriteClipboard(url)
							showSnackbar(c, locales.LinkCopied())
						})
						share.Children(func() {
							iui.GlyphIcon(icons.MaterialLink).Element(18).Style(s.Of(s.Width(18), s.Height(18), s.TextColor(iui.Primary)))
							ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
								ui.Text(locales.ShareChatRoom()).Style(s.Of(
									s.Font(iui.FontSans), s.FontSize(13), s.FontWeight(s.Semibold),
									s.TextColor(iui.BaseContent),
								))
								ui.Text(url).Style(s.Of(
									s.Font(iui.FontSans), s.FontSize(11.5), s.TextColor(iui.Dim), s.SingleLine(true),
								))
							})
							iui.GlyphIcon(icons.MaterialContentCopy).Element(16).Style(s.Of(s.Width(16), s.Height(16), s.TextColor(iui.Dim)))
						})
					}
				}

				// Preferences.
				a.chatDetailHeading(locales.ChatRoomDetails())
				pref := ui.Column().Style(s.Of(
					s.Width(s.Fill), s.Gap(8), s.Padding(10, 12), s.Radius(iui.RadiusCard),
					s.Background(iui.CardBg),
				))
				pref.Children(func() {
					// Read receipts toggle.
					rr := room.ReadReceiptsPublic()
					toggle := ui.ButtonBase().Label(locales.ReadReceiptsPublic()).Style(s.Of(
						s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(10),
						s.Padding(6, 8), s.Radius(iui.RadiusControl), s.Hover(s.Background(iui.CardBgHover)), cardMotion,
					))
					toggle.OnClick(func() {
						if !canManage || st.detailSaving.Peek() {
							return
						}
						v := !room.ReadReceiptsPublic()
						a.updateChatRoom(st, c, room.ID, network.ChatRoomUpdate{IsReadReceiptsPublic: &v})
					})
					toggle.Children(func() {
						a.chatDetailCheckbox(rr)
						ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
							ui.Text(locales.ReadReceiptsPublic()).Style(s.Of(
								s.Font(iui.FontSans), s.FontSize(13.5), s.TextColor(iui.BaseContent),
							))
							ui.Text(locales.ReadReceiptsPublicDescription()).Style(s.Of(
								s.Font(iui.FontSans), s.FontSize(11.5), s.TextColor(iui.Dim),
							))
						})
					})

					// Notification level.
					ui.Text(locales.ChatNotifyLevel()).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(iui.BaseContent),
					))
					level := 0
					if idt := st.detailIdentity.Get(); idt != nil {
						level = idt.Notify
					}
					ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Wrap(true), s.Gap(8))).Children(func() {
						for _, lv := range []int{0, 1, 2} {
							val := lv
							btn := ui.ButtonBase().Label(chatNotifyLabel(val)).Style(s.Of(
								s.Direction(s.Horizontal), s.Align(s.Center), s.Padding(5, 11),
								s.Radius(iui.RadiusCapsule), s.Hover(s.Background(iui.CardBgHover)), navMotion,
							))
							btn.OnClick(func() {
								src, ok := a.session.source.(ChatDetailSource)
								if !ok {
									return
								}
								go func() {
									member, err := src.UpdateChatMemberNotify(context.Background(), room.ID, val)
									c.Post(func() {
										if err != nil {
											showSnackbar(c, err.Error())
											return
										}
										cp := member
										st.detailIdentity.Set(&cp)
										showSnackbar(c, locales.ChatNotifyLevelSaved())
									})
								}()
							})
							btn.Children(func() {
								ui.Dynamic(func() {
									active := level == val
									if active {
										btn.Style(s.Of(s.Background(iui.Primary.Alpha(0.16))))
									} else {
										btn.Style(s.Of(s.Background(iui.Base200)))
									}
									ui.Text(chatNotifyLabel(val)).Style(s.Of(
										s.Font(iui.FontSans), s.FontSize(12), s.FontWeight(s.Semibold),
										s.TextColor(inkFor(active)),
									))
								})
							})
						}
					})

					// Chat nickname.
					nickFe := iui.TextField(st.detailNick, iui.FieldOptions{
						Label: locales.Nickname(), Size: iui.FieldMedium,
					})
					nickFe.Style(s.Of(s.Width(s.Fill)))
					ui.Box().Style(s.Of(s.Width(s.Fill), s.Align(s.End))).Children(func() {
						iui.Button(locales.Save(), iui.ButtonOptions{
							Size: iui.SizeSmall,
							OnClick: func() {
								src, ok := a.session.source.(ChatDetailSource)
								if !ok {
									return
								}
								nick := strings.TrimSpace(st.detailNick.Peek())
								go func() {
									member, err := src.UpdateChatMemberProfile(context.Background(), room.ID, nick)
									c.Post(func() {
										if err != nil {
											showSnackbar(c, err.Error())
											return
										}
										cp := member
										st.detailIdentity.Set(&cp)
										showSnackbar(c, locales.ChatNicknameSaved())
									})
								}()
							},
						})
					})
				})

				// Edit room.
				if canManage {
					a.chatDetailHeading(locales.EditChatRoom())
					edit := ui.Column().Style(s.Of(
						s.Width(s.Fill), s.Gap(10), s.Padding(10, 12), s.Radius(iui.RadiusCard),
						s.Background(iui.CardBg),
					))
					edit.Children(func() {
						nameFe := iui.TextField(st.detailName, iui.FieldOptions{
							Label: locales.ChatRoomName(), Size: iui.FieldMedium,
						})
						nameFe.Style(s.Of(s.Width(s.Fill)))
						descFe := iui.TextArea(st.detailDesc, iui.FieldOptions{
							Label: locales.ChatRoomDescription(), Size: iui.FieldMedium,
						})
						descFe.Style(s.Of(s.Width(s.Fill)))
						slugFe := iui.TextField(st.detailSlug, iui.FieldOptions{
							Label: locales.ChatRoomSlug(), Size: iui.FieldMedium,
						})
						slugFe.Style(s.Of(s.Width(s.Fill)))
						// Public / community toggles.
						for _, fl := range []struct {
							label string
							isOn  bool
							set   func(*bool)
						}{
							{locales.ChatRoomIsPublic(), room.IsPublic, func(v *bool) {}},
							{locales.ChatRoomIsCommunity(), room.IsCommunity, func(v *bool) {}},
						} {
							fl := fl
							row := ui.ButtonBase().Label(fl.label).Style(s.Of(
								s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(10),
								s.Padding(6, 8), s.Radius(iui.RadiusControl), s.Hover(s.Background(iui.CardBgHover)), cardMotion,
							))
							row.OnClick(func() {
								v := !fl.isOn
								if fl.label == locales.ChatRoomIsPublic() {
									a.updateChatRoom(st, c, room.ID, network.ChatRoomUpdate{IsPublic: &v})
								} else {
									a.updateChatRoom(st, c, room.ID, network.ChatRoomUpdate{IsCommunity: &v})
								}
							})
							row.Children(func() {
								a.chatDetailCheckbox(fl.isOn)
								ui.Text(fl.label).Style(s.Of(
									s.Font(iui.FontSans), s.FontSize(13.5), s.TextColor(iui.BaseContent),
								))
							})
						}
						ui.Box().Style(s.Of(s.Width(s.Fill), s.Align(s.End))).Children(func() {
							label := locales.Save()
							if st.detailSaving.Get() {
								label = locales.Processing()
							}
							iui.ButtonPrimary(label, iui.ButtonOptions{
								Size:     iui.SizeSmall,
								Disabled: st.detailSaving.Get(),
								OnClick: func() {
									n := strings.TrimSpace(st.detailName.Peek())
									d := strings.TrimSpace(st.detailDesc.Peek())
									sl := strings.TrimSpace(st.detailSlug.Peek())
									a.updateChatRoom(st, c, room.ID, network.ChatRoomUpdate{
										Name: &n, Description: &d, Slug: &sl,
									})
								},
							})
						})
					})
				}

				// Members.
				members := st.detailMembers.Get()
				head := ui.Row().Style(s.Of(
					s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(8),
				))
				head.Children(func() {
					ui.Text(locales.ChatMembers() + " " + fmt.Sprintf("(%d)", len(members))).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(13), s.FontWeight(s.Bold),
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
				if st.detailLoading.Get() && len(members) == 0 {
					iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonRows, Rows: 3})
				} else {
					for i := range members {
						member := members[i]
						a.chatDetailMemberRow(st, c, room, member, myID, canManage)
					}
				}

				// Dangerous actions.
				if canManage {
					a.chatDetailAction(iui.GlyphIcon(icons.MaterialDelete), locales.DeleteChatRoom(), "", iui.Error, func() {
						st.detailConfirmKind.Set("delete")
						st.detailConfirmTarget.Set(nil)
						st.detailConfirmOpen.Set(true)
					})
				} else {
					a.chatDetailAction(iui.GlyphIcon(icons.MaterialLogout), locales.LeaveChatRoom(), "", iui.Error, func() {
						st.detailConfirmKind.Set("leave")
						st.detailConfirmTarget.Set(nil)
						st.detailConfirmOpen.Set(true)
					})
				}
			})
		})
	})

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
						src, ok := a.session.source.(ChatDetailSource)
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
							remoteAvatar(acc.Name, network.AccountPictureURL(a.session.server, &acc), iui.AvatarOptions{Size: iui.AvatarXs})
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
							src, ok := a.session.source.(ChatDetailSource)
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
										st.detailOpen.Set(false)
										st.selectRoom("")
										st.refreshRooms()
										showSnackbar(c, locales.ChatRoomLeft())
									case "delete":
										st.detailOpen.Set(false)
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
		search, ok := a.session.source.(storeAccountSearchSource)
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
		box.Style(s.Of(s.Background(s.Transparent), s.BorderWidth(1.5), s.BorderColor(iui.Base300)))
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

func (a *App) chatDetailMemberRow(st *chatStore, c *ui.Context, room network.ChatRoom, member network.ChatMember, myID string, canManage bool) {
	row := ui.Row().Style(s.Of(
		s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(10),
		s.Padding(6, 8), s.Radius(iui.RadiusControl), s.Background(iui.CardBg),
	))
	row.Children(func() {
		av := ui.Box().Style(s.Of(s.Width(34), s.Height(34), s.NoShrink(true)))
		av.Children(func() {
			remoteAvatar(member.DisplayName(), chatMemberPictureURL(a.session.server, &member), iui.AvatarOptions{Size: iui.AvatarSm})
		})
		ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(1))).Children(func() {
			ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6),
			)).Children(func() {
				ui.Text(member.DisplayName()).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(13.5), s.FontWeight(s.Semibold),
					s.TextColor(iui.BaseContent), s.SingleLine(true),
				))
				if member.AccountID == myID {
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
					s.Font(iui.FontSans), s.FontSize(11.5), s.TextColor(iui.Dim), s.SingleLine(true),
				))
			}
		})
		if canManage && member.AccountID != myID {
			more := ui.ButtonBase().Label(locales.MoreActions()).Tooltip(locales.MoreActions()).Style(s.Of(
				s.Width(32), s.Height(32), s.NoShrink(true), s.Radius(16), s.Align(s.Center),
				s.Justify(s.Center), s.Hover(s.Background(iui.CardBgHover)), cardMotion,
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
