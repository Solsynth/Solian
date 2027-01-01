package app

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

// openChatRoomForm opens the chat room form: create when editID is empty,
// otherwise edit the room with that ID.
func (a *App) openChatRoomForm(editID string) {
	a.pushRoute(chatRoomFormPath(editID))
}

// openChatInvites opens the pending chat invitations page.
func (a *App) openChatInvites() {
	a.pushRoute(pathChatInvites)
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

// chatRoomFormPage renders Solian's NewChatScreen / EditChatScreen: name,
// slug, description, visibility switches, and room picture/background
// uploads, creating or updating the room and popping on success.
func (a *App) chatRoomFormPage(editID string, wide func() bool) {
	c := ui.Current()
	editID = strings.TrimSpace(editID)
	editing := editID != ""
	src, hasSource := a.session.source.(ChatExtrasSource)
	authed := strings.TrimSpace(a.session.token) != "" || (hasSource && a.session.source != nil && isStubSource(a.session.source))
	canFetch := hasSource && authed

	name := ui.NewSignal("")
	slug := ui.NewSignal("")
	description := ui.NewSignal("")
	isPublic := ui.NewSignal(true)
	isCommunity := ui.NewSignal(false)
	receipts := ui.NewSignal(true)
	pictureID := ui.NewSignal("")
	backgroundID := ui.NewSignal("")
	uploading := ui.NewSignal("")
	loading := ui.NewSignal(editing && canFetch)
	loadErr := ui.NewSignal("")
	saving := ui.NewSignal(false)
	formErr := ui.NewSignal("")

	ctx, cancel := context.WithCancel(context.Background())
	ui.OnCleanup(cancel)

	load := func(initial bool) {
		if !editing || !canFetch {
			return
		}
		if !initial {
			loading.Set(true)
			loadErr.Set("")
		}
		go func() {
			room, err := src.GetChatRoom(ctx, editID)
			c.Post(func() {
				loading.Set(false)
				if err != nil {
					loadErr.Set(err.Error())
					return
				}
				loadErr.Set("")
				name.Set(room.Name)
				slug.Set(room.Slug)
				description.Set(room.Description)
				isPublic.Set(room.IsPublic)
				isCommunity.Set(room.IsCommunity)
				receipts.Set(room.ReadReceiptsPublic())
				if room.Picture != nil && room.Picture.ID != "" {
					pictureID.Set(room.Picture.ID)
				}
				if room.Background != nil && room.Background.ID != "" {
					backgroundID.Set(room.Background.ID)
				}
			})
		}()
	}
	if editing && canFetch {
		load(true)
	}

	uploadAsset := func(position string) {
		if !canFetch || uploading.Peek() != "" {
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
				uploading.Set(label)
				it := items[0]
				att := &composerAttachment{
					Name: it.Name, MimeType: it.MimeType, Size: it.Size, Path: it.Path, Data: it.Data,
				}
				entry := a.uploads.start(c, "chat-room-"+position+"-"+formatSeq(attachmentSeq.Add(1)), att.uploadFile(usage))
				go func() {
					file, err := entry.wait()
					c.Post(func() {
						uploading.Set("")
						if err != nil {
							showSnackbar(c, err.Error())
							return
						}
						if file.ID == "" {
							return
						}
						if position == "background" {
							backgroundID.Set(file.ID)
						} else {
							pictureID.Set(file.ID)
						}
						showSnackbar(c, locales.Saved())
					})
				}()
			})
		}()
	}

	submit := func() {
		if !canFetch || saving.Peek() {
			return
		}
		nameVal := strings.TrimSpace(name.Peek())
		if nameVal == "" {
			formErr.Set(locales.ChatRoomNameRequired())
			return
		}
		slugVal := strings.ToLower(strings.TrimSpace(slug.Peek()))
		if slugVal != "" && !chatRoomSlugPattern.MatchString(slugVal) {
			formErr.Set(locales.ChatRoomSlugInvalid())
			return
		}
		formErr.Set("")
		saving.Set(true)
		descVal := description.Peek()
		pub, comm, rr := isPublic.Peek(), isCommunity.Peek(), receipts.Peek()
		picID, bgID := pictureID.Peek(), backgroundID.Peek()
		go func() {
			var err error
			if editing {
				update := network.ChatRoomFullUpdate{
					Name:                 &nameVal,
					Description:          &descVal,
					Slug:                 &slugVal,
					IsPublic:             &pub,
					IsCommunity:          &comm,
					IsReadReceiptsPublic: &rr,
				}
				if picID != "" {
					update.PictureID = &picID
				}
				if bgID != "" {
					update.BackgroundID = &bgID
				}
				_, err = src.UpdateChatRoomFull(ctx, editID, update)
			} else {
				_, err = src.CreateChatRoomFull(ctx, network.ChatRoomDraft{
					Name: nameVal, Description: descVal, Slug: slugVal,
					PictureID: picID, BackgroundID: bgID,
					IsPublic: pub, IsCommunity: comm, IsReadReceiptsPublic: rr,
				})
			}
			c.Post(func() {
				saving.Set(false)
				if err != nil {
					showSnackbar(c, err.Error())
					return
				}
				if editing {
					showSnackbar(c, locales.ChatRoomUpdated())
				}
				a.popRoute()
			})
		}()
	}

	title := locales.CreateChatRoom()
	icon := iui.GlyphIcon(icons.MaterialGroupAdd)
	if editing {
		title = locales.EditChatRoom()
		icon = iui.GlyphIcon(icons.MaterialEdit)
	}

	page := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Height(s.Fill), s.Background(iui.Base100),
	))
	page.Children(func() {
		a.subPageHeader(title, icon, nil)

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
				ui.Dynamic(func() {
					switch {
					case loading.Get():
						iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonFeed, Rows: 4})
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
					default:
						sv := iui.ScrollView(iui.ScrollOptions{Extent: 28, Color: iui.Base100}, func() {
							ui.Column().Style(s.Of(
								s.Width(s.Fill), s.Padding(4, 0, 32, 0), s.Gap(14),
							)).Children(func() {
								fields := ui.Column().Style(s.Of(
									s.Width(s.Fill), s.Gap(12), s.Padding(14, 16),
									s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
								))
								fields.Children(func() {
									iui.TextField(name, iui.FieldOptions{
										Label: locales.ChatRoomName(),
										Size:  iui.FieldMedium,
									})
									iui.TextField(slug, iui.FieldOptions{
										Label: locales.ChatRoomSlug(),
										Hint:  locales.ChatRoomSlugHint(),
										Size:  iui.FieldMedium,
									})
									iui.TextArea(description, iui.FieldOptions{
										Label: locales.ChatRoomDescription(),
									})
								})

								options := ui.Column().Style(s.Of(
									s.Width(s.Fill), s.Gap(14), s.Padding(14, 16),
									s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
								))
								options.Children(func() {
									chatFormSwitch(isPublic, locales.PublicChat(), locales.PublicChatDescription())
									chatFormSwitch(isCommunity, locales.CommunityChat(), locales.CommunityChatDescription())
									chatFormSwitch(receipts, locales.ReadReceiptsPublic(), locales.ReadReceiptsPublicDescription())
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
											Size: iui.SizeSmall,
											OnClick: func() {
												uploadAsset("picture")
											},
										})
										ui.Dynamic(func() {
											if pictureID.Get() != "" {
												iui.GlyphIcon(icons.MaterialCheck).Element(16).Style(s.Of(
													s.Width(16), s.Height(16), s.TextColor(iui.Success),
												))
											}
										})
										iui.Button(locales.SettingsBackgroundImage(), iui.ButtonOptions{
											Size: iui.SizeSmall,
											OnClick: func() {
												uploadAsset("background")
											},
										})
										ui.Dynamic(func() {
											if backgroundID.Get() != "" {
												iui.GlyphIcon(icons.MaterialCheck).Element(16).Style(s.Of(
													s.Width(16), s.Height(16), s.TextColor(iui.Success),
												))
											}
										})
									})
									ui.Dynamic(func() {
										if msg := uploading.Get(); msg != "" {
											ui.Text(locales.UploadingFile(msg)).Style(s.Of(
												s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim),
											))
										}
									})
								})

								ui.Dynamic(func() {
									if msg := formErr.Get(); msg != "" {
										ui.Text(msg).Style(s.Of(
											s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.Error),
										))
									}
								})

								ui.Box().Style(s.Of(s.Width(s.Fill), s.Align(s.End))).Children(func() {
									ui.Dynamic(func() {
										label := locales.Save()
										if saving.Get() {
											label = locales.Processing()
										}
										iui.ButtonPrimary(label, iui.ButtonOptions{
											Size:     iui.SizeMedium,
											Disabled: saving.Get(),
											OnClick:  submit,
										})
									})
								})
							})
						})
						sv.Style(s.Of(s.Grow(1), s.MinHeight(0)))
					}
				})
			})
		})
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
	src, hasSource := a.session.source.(ChatExtrasSource)
	authed := strings.TrimSpace(a.session.token) != "" || (hasSource && a.session.source != nil && isStubSource(a.session.source))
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
	if me := a.session.me.Peek(); me != nil {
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
			avatarURL = chatFileURL(a.session.server, f)
		}
	}
	if avatarURL == "" {
		avatarURL = chatMemberPictureURL(a.session.server, &inv)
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
