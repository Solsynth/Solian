package ui

import (
	"context"
	"regexp"
	"strings"

	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf"
	"src.solsynth.dev/islandui/iuf/blueprints/iui"
	"src.solsynth.dev/islandui/iuf/icons"
	s "src.solsynth.dev/islandui/iuf/style"
	"src.solsynth.dev/islandui/iuf/ui"
)

// ChatExtrasSource supplies the new/edit chat room form and the signed-in
// account's pending chat invitations. *network.Client implements it.
type ChatExtrasSource interface {
	GetChatRoom(ctx context.Context, id string) (network.ChatRoom, error)
	CreateChatRoomFull(ctx context.Context, draft network.ChatRoomDraft) (network.ChatRoom, error)
	UpdateChatRoomFull(ctx context.Context, id string, update network.ChatRoomFullUpdate) (network.ChatRoom, error)
	ListChatInvites(ctx context.Context) ([]network.ChatMember, error)
	AcceptChatInvite(ctx context.Context, roomID string) error
	DeclineChatInvite(ctx context.Context, roomID string) error
}

// chatRoomSlugPattern mirrors the server's shareable-slug rule: lowercase
// letters, digits, hyphens, underscores or periods, never starting or ending
// with a separator.
var chatRoomSlugPattern = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9\-_.]*[a-z0-9])?$`)

// openChatRoomForm opens the create (editID empty) or edit room dialog.
func (a *App) openChatRoomForm(st *chatStore, editID string) {
	editID = strings.TrimSpace(editID)
	st.formEditID.Set(editID)
	st.formErr.Set("")
	st.formLoadErr.Set("")
	st.formUploading.Set("")
	st.formSaving.Set(false)
	st.formNick.Set("")
	if editID == "" {
		st.formName.Set("")
		st.formDesc.Set("")
		st.formSlug.Set("")
		st.formPublic.Set(true)
		st.formCommunity.Set(false)
		st.formReceipts.Set(true)
		st.formPictureID.Set("")
		st.formBackgroundID.Set("")
		st.formLoading.Set(false)
		st.formOpen.Set(true)
		return
	}
	if room := st.roomByID(editID); room != nil {
		st.detailRoom.Set(room)
		a.seedChatForm(st, *room)
	}
	if idt := st.detailIdentity.Peek(); idt != nil {
		st.formNick.Set(idt.Nick)
	}
	st.formOpen.Set(true)
	a.loadChatForm(st, editID)
}

// openChatInvites opens the pending chat invitations page.
func (a *App) openChatInvites() {
	a.pushRoute(pathChatInvites)
}

func (a *App) seedChatForm(st *chatStore, room network.ChatRoom) {
	st.formName.Set(room.Name)
	st.formDesc.Set(room.Description)
	st.formSlug.Set(room.Slug)
	st.formPublic.Set(room.IsPublic)
	st.formCommunity.Set(room.IsCommunity)
	st.formReceipts.Set(room.ReadReceiptsPublic())
	picID, bgID := "", ""
	if room.Picture != nil {
		picID = room.Picture.ID
	}
	if room.Background != nil {
		bgID = room.Background.ID
	}
	st.formPictureID.Set(picID)
	st.formBackgroundID.Set(bgID)
}

// loadChatForm refreshes the edit dialog's room fields and member identity.
func (a *App) loadChatForm(st *chatStore, editID string) {
	c := st.c
	if c == nil {
		c = ui.Current()
	}
	if c == nil || editID == "" {
		return
	}
	type roomGetter interface {
		GetChatRoom(ctx context.Context, id string) (network.ChatRoom, error)
	}
	getter, ok := a.session.Source.(roomGetter)
	if !ok {
		return
	}
	detail, hasDetail := a.session.Source.(ChatDetailSource)
	ctx := context.Background()
	st.formLoading.Set(true)
	st.formLoadErr.Set("")
	go func() {
		room, err := getter.GetChatRoom(ctx, editID)
		var identity network.ChatMember
		var idErr error
		if hasDetail {
			identity, idErr = detail.GetChatRoomIdentity(ctx, editID)
		}
		c.Post(func() {
			st.formLoading.Set(false)
			if err != nil {
				st.formLoadErr.Set(err.Error())
				return
			}
			if st.formEditID.Peek() != editID {
				return
			}
			a.seedChatForm(st, room)
			cp := room
			st.detailRoom.Set(&cp)
			st.replaceRoom(room)
			if hasDetail && idErr == nil {
				ic := identity
				st.detailIdentity.Set(&ic)
				st.formNick.Set(identity.Nick)
			}
		})
	}()
}

// chatRoomFormDialog renders the create/edit room dialog: notification and
// nickname preferences, the room fields and options with media uploads, and
// the destructive room action.
func (a *App) chatRoomFormDialog(st *chatStore) {
	c := ui.Current()
	ui.Dynamic(func() {
		editID := st.formEditID.Get()
		editing := editID != ""
		room, hasRoom := network.ChatRoom{}, false
		for _, rm := range st.rooms.Get() {
			if editID != "" && rm.ID == editID {
				room, hasRoom = rm, true
				break
			}
		}
		myID := st.myAccountID()
		canManage := hasRoom && room.AccountID != nil && *room.AccountID == myID
		extras, hasExtras := a.session.Source.(ChatExtrasSource)
		_, hasDetail := a.session.Source.(ChatDetailSource)
		authed := strings.TrimSpace(a.session.Token) != "" ||
			(a.session.Source != nil && isStubSource(a.session.Source))
		canEdit := authed && hasExtras && (!editing || canManage)
		canPrefs := authed && editing && hasDetail
		canDanger := authed && editing && hasDetail

		title := locales.CreateChatRoom()
		if editing {
			title = locales.EditChatRoom()
			if !canManage {
				title = locales.ChatRoomDetails()
			}
		}

		submit := func() {
			if !canEdit || st.formSaving.Peek() {
				return
			}
			nameVal := strings.TrimSpace(st.formName.Peek())
			if nameVal == "" {
				st.formErr.Set(locales.ChatRoomNameRequired())
				return
			}
			slugVal := strings.ToLower(strings.TrimSpace(st.formSlug.Peek()))
			if slugVal != "" && !chatRoomSlugPattern.MatchString(slugVal) {
				st.formErr.Set(locales.ChatRoomSlugInvalid())
				return
			}
			st.formErr.Set("")
			st.formSaving.Set(true)
			descVal := st.formDesc.Peek()
			pub, comm, rr := st.formPublic.Peek(), st.formCommunity.Peek(), st.formReceipts.Peek()
			picID, bgID := st.formPictureID.Peek(), st.formBackgroundID.Peek()
			go func() {
				if editing {
					update := network.ChatRoomFullUpdate{
						Name: &nameVal, Description: &descVal, Slug: &slugVal,
						IsPublic: &pub, IsCommunity: &comm, IsReadReceiptsPublic: &rr,
					}
					if picID != "" {
						update.PictureID = &picID
					}
					if bgID != "" {
						update.BackgroundID = &bgID
					}
					updated, err := extras.UpdateChatRoomFull(context.Background(), editID, update)
					c.Post(func() {
						st.formSaving.Set(false)
						if err != nil {
							showSnackbar(c, err.Error())
							return
						}
						st.replaceRoom(updated)
						st.formOpen.Set(false)
						showSnackbar(c, locales.ChatRoomUpdated())
					})
					return
				}
				_, err := extras.CreateChatRoomFull(context.Background(), network.ChatRoomDraft{
					Name: nameVal, Description: descVal, Slug: slugVal,
					PictureID: picID, BackgroundID: bgID,
					IsPublic: pub, IsCommunity: comm, IsReadReceiptsPublic: rr,
				})
				c.Post(func() {
					st.formSaving.Set(false)
					if err != nil {
						showSnackbar(c, err.Error())
						return
					}
					st.formOpen.Set(false)
					st.refreshRooms()
				})
			}()
		}

		uploadAsset := func(position string) {
			if !canEdit || st.formUploading.Peek() != "" {
				return
			}
			pick := a.shell.pickFiles
			if pick == nil {
				pick = defaultPickFiles
			}
			usage := "chat_room_picture"
			label := locales.ChatRoomPicture()
			if position == "background" {
				usage = "chat_room_background"
				label = locales.SettingsBackgroundImage()
			}
			go func() {
				paths, err := pick(false, []iuf.FileFilter{{Name: locales.Image(), MIMETypes: []string{"image/*"}}})
				if err != nil || len(paths) == 0 {
					return
				}
				items := pendingFromPaths(paths)
				if len(items) == 0 {
					return
				}
				c.Post(func() {
					st.formUploading.Set(label)
					it := items[0]
					att := &composerAttachment{
						Name: it.Name, MimeType: it.MimeType, Size: it.Size, Path: it.Path, Data: it.Data,
					}
					entry := a.uploads.start(c, "chat-room-"+position+"-"+formatSeq(attachmentSeq.Add(1)), att.uploadFile(usage))
					go func() {
						file, err := entry.wait()
						c.Post(func() {
							st.formUploading.Set("")
							if err != nil {
								showSnackbar(c, err.Error())
								return
							}
							if file.ID == "" {
								return
							}
							if position == "background" {
								st.formBackgroundID.Set(file.ID)
							} else {
								st.formPictureID.Set(file.ID)
							}
							showSnackbar(c, locales.Saved())
						})
					}()
				})
			}()
		}

		iui.Dialog(st.formOpen, iui.DialogOptions{
			Title:      title,
			CloseLabel: locales.Close(),
			MaxWidth:   540,
			Height:     680,
		}, func() {
			ui.Dynamic(func() {
				if editing && st.formLoading.Get() && !hasRoom {
					ui.Box().Style(s.Of(s.Width(s.Fill), s.Padding(18, 16))).Children(func() {
						iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonRows, Rows: 4})
					})
					return
				}
				if editing && st.formLoadErr.Get() != "" && !hasRoom {
					ui.Box().Style(s.Of(s.Width(s.Fill), s.Padding(18, 16))).Children(func() {
						iui.EmptyState(iui.EmptyStateOptions{
							Icon:  iui.GlyphIcon(icons.MaterialWarning),
							Title: locales.FailedLoad(),
							Body:  st.formLoadErr.Get(),
							Action: func() {
								iui.ButtonPrimary(locales.Retry(), iui.ButtonOptions{
									Size:    iui.SizeSmall,
									OnClick: func() { a.loadChatForm(st, editID) },
								})
							},
						})
					})
					return
				}

				body := ui.Column().Style(s.Of(
					s.Width(s.Fill), s.Padding(14, 16, 16, 18), s.Gap(14),
				))
				body.Children(func() {
					if !canEdit && !canPrefs && !canDanger {
						iui.EmptyState(iui.EmptyStateOptions{
							Icon:  iui.GlyphIcon(icons.MaterialGroupAdd),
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

					// 1. Personal preferences of an existing room.
					if canPrefs {
						a.chatDetailHeading(locales.ChatRoomDetails())
						pref := ui.Column().Style(s.Of(
							s.Width(s.Fill), s.Gap(10), s.Padding(10, 12), s.Radius(iui.RadiusCard),
							s.Background(iui.CardBg),
						))
						pref.Children(func() {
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
										src, ok := a.session.Source.(ChatDetailSource)
										if !ok {
											return
										}
										roomID := editID
										go func() {
											member, err := src.UpdateChatMemberNotify(context.Background(), roomID, val)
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

							nickFe := iui.TextField(st.formNick, iui.FieldOptions{
								Label: locales.Nickname(), Size: iui.FieldMedium,
							})
							nickFe.Style(s.Of(s.Width(s.Fill)))
							ui.Box().Style(s.Of(s.Width(s.Fill), s.Align(s.End))).Children(func() {
								iui.Button(locales.Save(), iui.ButtonOptions{
									Size: iui.SizeSmall,
									OnClick: func() {
										src, ok := a.session.Source.(ChatDetailSource)
										if !ok {
											return
										}
										roomID := editID
										nick := strings.TrimSpace(st.formNick.Peek())
										go func() {
											member, err := src.UpdateChatMemberProfile(context.Background(), roomID, nick)
											c.Post(func() {
												if err != nil {
													showSnackbar(c, err.Error())
													return
												}
												cp := member
												st.detailIdentity.Set(&cp)
												st.formNick.Set(member.Nick)
												showSnackbar(c, locales.ChatNicknameSaved())
											})
										}()
									},
								})
							})
						})
					}

					// 2. Room fields (owners, or anyone creating a room).
					if canEdit {
						a.chatDetailHeading(title)
						fields := ui.Column().Style(s.Of(
							s.Width(s.Fill), s.Gap(12), s.Padding(14, 16),
							s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
						))
						fields.Children(func() {
							iui.TextField(st.formName, iui.FieldOptions{
								Label: locales.ChatRoomName(),
								Size:  iui.FieldMedium,
							})
							iui.TextField(st.formSlug, iui.FieldOptions{
								Label: locales.ChatRoomSlug(),
								Hint:  locales.ChatRoomSlugHint(),
								Size:  iui.FieldMedium,
							})
							iui.TextArea(st.formDesc, iui.FieldOptions{
								Label: locales.ChatRoomDescription(),
							})
						})

						options := ui.Column().Style(s.Of(
							s.Width(s.Fill), s.Gap(14), s.Padding(14, 16),
							s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
						))
						options.Children(func() {
							chatFormSwitch(st.formPublic, locales.PublicChat(), locales.PublicChatDescription())
							chatFormSwitch(st.formCommunity, locales.CommunityChat(), locales.CommunityChatDescription())
							chatFormSwitch(st.formReceipts, locales.ReadReceiptsPublic(), locales.ReadReceiptsPublicDescription())
						})

						media := ui.Column().Style(s.Of(
							s.Width(s.Fill), s.Gap(10), s.Padding(14, 16),
							s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
						))
						media.Children(func() {
							ui.Row().Style(s.Of(
								s.Direction(s.Horizontal), s.Width(s.Fill), s.Wrap(true),
								s.Align(s.Center), s.Gap(8),
							)).Children(func() {
								iui.Button(locales.ChatRoomPicture(), iui.ButtonOptions{
									Size:    iui.SizeSmall,
									OnClick: func() { uploadAsset("picture") },
								})
								ui.Dynamic(func() {
									if st.formPictureID.Get() != "" {
										iui.GlyphIcon(icons.MaterialCheck).Element(16).Style(s.Of(
											s.Width(16), s.Height(16), s.TextColor(iui.Success),
										))
									}
								})
								iui.Button(locales.SettingsBackgroundImage(), iui.ButtonOptions{
									Size:    iui.SizeSmall,
									OnClick: func() { uploadAsset("background") },
								})
								ui.Dynamic(func() {
									if st.formBackgroundID.Get() != "" {
										iui.GlyphIcon(icons.MaterialCheck).Element(16).Style(s.Of(
											s.Width(16), s.Height(16), s.TextColor(iui.Success),
										))
									}
								})
							})
							ui.Dynamic(func() {
								if msg := st.formUploading.Get(); msg != "" {
									ui.Text(locales.UploadingFile(msg)).Style(s.Of(
										s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim),
									))
								}
							})
						})

						ui.Dynamic(func() {
							if msg := st.formErr.Get(); msg != "" {
								ui.Text(msg).Style(s.Of(
									s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.Error),
								))
							}
						})

						ui.Box().Style(s.Of(s.Width(s.Fill), s.Align(s.End))).Children(func() {
							ui.Dynamic(func() {
								label := locales.Save()
								if st.formSaving.Get() {
									label = locales.Processing()
								}
								iui.ButtonPrimary(label, iui.ButtonOptions{
									Size:     iui.SizeMedium,
									Disabled: st.formSaving.Get(),
									OnClick:  submit,
								})
							})
						})
					}

					// 3. Leave or delete the room.
					if canDanger {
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
					}
				})
			})
		})
	})
}

// chatFormSwitch draws a labelled switch row with a description line beneath
// the switch; the switch carries the title as its accessible label so the
// whole control toggles by click or keyboard.
func chatFormSwitch(sig *ui.Signal[bool], title, subtitle string) {
	ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(4))).Children(func() {
		ui.Switch(sig, title)
		ui.Text(subtitle).Style(s.Of(
			s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim), s.LineHeight(1.35),
		))
	})
}

// chatInviteRoomID returns the invite's room ID, preferring the hydrated room
// snapshot the server sends with each invite.
func chatInviteRoomID(m network.ChatMember) string {
	if m.ChatRoom != nil && strings.TrimSpace(m.ChatRoom.ID) != "" {
		return m.ChatRoom.ID
	}
	return strings.TrimSpace(m.ChatRoomID)
}

// chatInviteTitle resolves an invite row's room title, falling back to the
// room ID when the server sent no room snapshot.
func chatInviteTitle(m network.ChatMember, myID string) string {
	if m.ChatRoom != nil {
		if title := strings.TrimSpace(m.ChatRoom.TitleFor(myID)); title != "" {
			return title
		}
	}
	if title := strings.TrimSpace(m.DisplayName()); title != "" {
		return title
	}
	return chatInviteRoomID(m)
}

// chatInvitesPage renders Solian's ChatInvitesSheet: pending chat invitations
// with accept/decline actions and a refresh control.
func (a *App) chatInvitesPage(wide func() bool) {
	c := ui.Current()
	src, hasSource := a.session.Source.(ChatExtrasSource)
	authed := strings.TrimSpace(a.session.Token) != "" || (hasSource && a.session.Source != nil && isStubSource(a.session.Source))
	canFetch := hasSource && authed

	invites := ui.NewSignalFunc[[]network.ChatMember](nil, nil)
	loading := ui.NewSignal(canFetch)
	loadErr := ui.NewSignal("")
	busy := ui.NewSignal(false)

	ctx, cancel := context.WithCancel(context.Background())
	ui.OnCleanup(cancel)

	gen := 0
	load := func(initial bool) {
		if !canFetch {
			return
		}
		gen++
		cur := gen
		if !initial {
			loading.Set(true)
			loadErr.Set("")
		}
		go func() {
			items, err := src.ListChatInvites(ctx)
			c.Post(func() {
				if cur != gen {
					return
				}
				loading.Set(false)
				if err != nil {
					loadErr.Set(err.Error())
					return
				}
				loadErr.Set("")
				invites.Set(items)
			})
		}()
	}
	if canFetch {
		load(true)
	}

	acceptInvite := func(inv network.ChatMember) {
		roomID := chatInviteRoomID(inv)
		if !canFetch || roomID == "" || busy.Peek() {
			return
		}
		busy.Set(true)
		go func() {
			err := src.AcceptChatInvite(ctx, roomID)
			c.Post(func() {
				busy.Set(false)
				if err != nil {
					showSnackbar(c, err.Error())
					return
				}
				showSnackbar(c, locales.ChatInviteAccepted())
				load(false)
			})
		}()
	}
	declineInvite := func(inv network.ChatMember) {
		roomID := chatInviteRoomID(inv)
		if !canFetch || roomID == "" || busy.Peek() {
			return
		}
		busy.Set(true)
		go func() {
			err := src.DeclineChatInvite(ctx, roomID)
			c.Post(func() {
				busy.Set(false)
				if err != nil {
					showSnackbar(c, err.Error())
					return
				}
				showSnackbar(c, locales.ChatInviteDeclined())
				load(false)
			})
		}()
	}

	myID := ""
	if me := a.session.Me.Peek(); me != nil {
		myID = me.ID
	}

	page := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Height(s.Fill), s.Background(iui.Base100),
	))
	page.Children(func() {
		a.subPageHeader(locales.Invites(), iui.GlyphIcon(icons.MaterialGroupAdd), func() {
			if canFetch {
				headerIcon(locales.Refresh(), iui.GlyphIcon(icons.MaterialRefresh), func() { load(false) })
			}
		})

		host := ui.Box().Style(s.Of(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Align(s.Center)))
		host.Children(func() {
			feedColumn(func() {
				if !canFetch {
					iui.EmptyState(iui.EmptyStateOptions{
						Icon:  iui.GlyphIcon(icons.MaterialGroupAdd),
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
				sv := iui.ScrollView(iui.ScrollOptions{Extent: 28, Color: iui.Base100}, func() {
					ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(4, 0, 28, 0), s.Gap(8))).Children(func() {
						ui.Dynamic(func() {
							switch {
							case loading.Get() && len(invites.Get()) == 0:
								iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonFeed, Rows: 3})
							case loadErr.Get() != "":
								iui.EmptyState(iui.EmptyStateOptions{
									Icon:  iui.GlyphIcon(icons.MaterialWarning),
									Title: locales.FailedLoad(),
									Body:  loadErr.Get(),
									Action: func() {
										iui.ButtonPrimary(locales.Retry(), iui.ButtonOptions{
											Size:    iui.SizeSmall,
											OnClick: func() { load(false) },
										})
									},
								})
							case len(invites.Get()) == 0:
								iui.EmptyState(iui.EmptyStateOptions{
									Icon:  iui.GlyphIcon(icons.MaterialMail),
									Title: locales.InvitesEmpty(),
								})
							default:
								for _, inv := range invites.Get() {
									a.chatInviteRow(myID, inv, acceptInvite, declineInvite)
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

func (a *App) chatInviteRow(
	myID string,
	inv network.ChatMember,
	onAccept, onDecline func(network.ChatMember),
) {
	room := inv.ChatRoom
	title := chatInviteTitle(inv, myID)
	avatarURL := ""
	if room != nil {
		if f := room.AvatarFile(myID); f != nil {
			avatarURL = chatFileURL(a.session.Server, f)
		}
	}
	if avatarURL == "" {
		avatarURL = chatMemberPictureURL(a.session.Server, &inv)
	}

	row := ui.Row().Style(s.Of(
		s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(10),
		s.Padding(10, 12), s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
	))
	row.Children(func() {
		av := ui.Box().Style(s.Of(s.Width(38), s.Height(38), s.NoShrink(true)))
		av.Children(func() {
			remoteAvatar(title, avatarURL, iui.AvatarOptions{Size: iui.AvatarSm})
		})
		col := ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2)))
		col.Children(func() {
			ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), s.MinWidth(0),
			)).Children(func() {
				ui.Text(title).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(13.5), s.FontWeight(s.Semibold),
					s.TextColor(iui.BaseContent), s.SingleLine(true),
				))
				if room != nil && room.IsDirect() {
					ui.Text(locales.ChatTabDirect()).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(10.5), s.FontWeight(s.Bold),
						s.TextColor(iui.Primary), s.Padding(2, 7), s.Radius(iui.RadiusCapsule),
						s.Background(iui.Primary.Alpha(0.14)),
					))
				}
			})
			if room != nil {
				if desc := strings.TrimSpace(room.Description); desc != "" {
					ui.Text(desc).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim),
						s.SingleLine(true),
					))
				}
			}
		})
		ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4), s.NoShrink(true),
		)).Children(func() {
			iui.Button(locales.Confirm(), iui.ButtonOptions{
				Kind:    iui.KindPrimary,
				Size:    iui.SizeXSmall,
				OnClick: func() { onAccept(inv) },
			})
			iui.Button(locales.Cancel(), iui.ButtonOptions{
				Size:    iui.SizeXSmall,
				OnClick: func() { onDecline(inv) },
			})
		})
	})
}
