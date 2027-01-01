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

// ChatGroupSource supplies the account's custom chat room groups and room
// group assignments. *network.Client implements it.
type ChatGroupSource interface {
	ListChatRoomsWithGroups(ctx context.Context) (network.ChatRoomList, error)
	CreateChatGroup(ctx context.Context, input network.ChatGroupInput) (network.ChatGroup, error)
	UpdateChatGroup(ctx context.Context, groupID string, update network.ChatGroupUpdate) (network.ChatGroup, error)
	DeleteChatGroup(ctx context.Context, groupID string) error
	MoveChatRoomToGroup(ctx context.Context, roomID string, groupID *string) error
}

// chatGroupColorOptions are Solian's preset folder tints
// (lib/chat/widgets/chat_groups_manager.dart).
var chatGroupColorOptions = []string{"#4A90D9", "#7ED321", "#F5A623", "#E35D6A", "#8B5CF6", "#14B8A6"}

// chatGroupIconPresets are Solian's preset group icon ids, resolved by
// chatGroupIcon in chat.go.
var chatGroupIconPresets = []string{"folder", "work", "favorite", "forum", "school", "bolt"}

// openChatGroups opens the chat groups manager page.
func (a *App) openChatGroups() {
	a.pushRoute(pathChatGroups)
}

// nextChatGroupOrder returns the order value after the current groups, as
// Solian's _nextChatGroupOrder does.
func nextChatGroupOrder(groups []network.ChatGroup) int {
	next := 0
	for _, g := range groups {
		if g.Order >= next {
			next = g.Order + 1
		}
	}
	return next
}

// sortedChatGroups returns a copy of groups ordered by Order then name.
func sortedChatGroups(groups []network.ChatGroup) []network.ChatGroup {
	out := append([]network.ChatGroup(nil), groups...)
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Order != out[j].Order {
			return out[i].Order < out[j].Order
		}
		return out[i].Name < out[j].Name
	})
	return out
}

// chatGroupIDForRoom returns the ID of the group holding roomID, or "" when
// the room is ungrouped.
func chatGroupIDForRoom(groups []network.ChatGroup, roomID string) string {
	for _, g := range groups {
		for _, id := range g.RoomIDs {
			if id == roomID {
				return g.ID
			}
		}
	}
	return ""
}

// chatGroupColor parses a group's hex color, falling back to the primary tone.
func chatGroupColor(value string) s.Color {
	if c, err := s.ParseHex(strings.TrimSpace(value)); err == nil {
		return c
	}
	return iui.Primary
}

// chatGroupsPage renders Solian's chat groups manager: create, rename,
// recolor, delete groups, and move rooms between groups or back to ungrouped.
func (a *App) chatGroupsPage(wide func() bool) {
	c := ui.Current()
	src, hasSource := a.session.source.(ChatGroupSource)
	authed := strings.TrimSpace(a.session.token) != "" || (hasSource && a.session.source != nil && isStubSource(a.session.source))
	canFetch := hasSource && authed

	rooms := ui.NewSignalFunc[[]network.ChatRoom](nil, nil)
	groups := ui.NewSignalFunc[[]network.ChatGroup](nil, nil)
	loading := ui.NewSignal(canFetch)
	loadErr := ui.NewSignal("")
	busy := ui.NewSignal(false)

	editorOpen := ui.NewSignal(false)
	editorEditing := ui.NewSignalFunc[*network.ChatGroup](nil, nil)
	editorName := ui.NewSignal("")
	editorColor := ui.NewSignal(chatGroupColorOptions[0])
	editorIcon := ui.NewSignal(chatGroupIconPresets[0])
	editorErr := ui.NewSignal("")
	editorSaving := ui.NewSignal(false)

	deleteOpen := ui.NewSignal(false)
	deleteTarget := ui.NewSignalFunc[*network.ChatGroup](nil, nil)

	moveOpen := ui.NewSignal(false)
	moveRoom := ui.NewSignalFunc[*network.ChatRoom](nil, nil)

	ctx, cancel := context.WithCancel(context.Background())
	ui.OnCleanup(cancel)

	load := func(initial bool) {
		if !canFetch {
			return
		}
		if !initial {
			loading.Set(true)
			loadErr.Set("")
		}
		go func() {
			list, err := src.ListChatRoomsWithGroups(ctx)
			c.Post(func() {
				loading.Set(false)
				if err != nil {
					loadErr.Set(err.Error())
					return
				}
				loadErr.Set("")
				rooms.Set(list.Rooms)
				groups.Set(list.Groups)
			})
		}()
	}
	if canFetch {
		load(true)
	}

	openEditor := func(group *network.ChatGroup) {
		editorErr.Set("")
		editorSaving.Set(false)
		if group != nil {
			g := *group
			editorEditing.Set(&g)
			editorName.Set(g.Name)
			color := strings.TrimSpace(g.Color)
			if color == "" {
				color = chatGroupColorOptions[0]
			}
			editorColor.Set(color)
			editorIcon.Set(g.Icon)
		} else {
			editorEditing.Set(nil)
			editorName.Set("")
			editorColor.Set(chatGroupColorOptions[0])
			editorIcon.Set(chatGroupIconPresets[0])
		}
		editorOpen.Set(true)
	}

	saveEditor := func() {
		if !canFetch || editorSaving.Peek() {
			return
		}
		nameVal := strings.TrimSpace(editorName.Peek())
		if nameVal == "" {
			return
		}
		colorVal := editorColor.Peek()
		iconVal := strings.TrimSpace(editorIcon.Peek())
		editing := editorEditing.Peek()
		editorErr.Set("")
		editorSaving.Set(true)
		if editing != nil {
			id := editing.ID
			go func() {
				_, err := src.UpdateChatGroup(ctx, id, network.ChatGroupUpdate{
					Name: &nameVal, Color: &colorVal, Icon: &iconVal,
				})
				c.Post(func() {
					editorSaving.Set(false)
					if err != nil {
						editorErr.Set(err.Error())
						return
					}
					editorOpen.Set(false)
					showSnackbar(c, locales.Saved())
					load(false)
				})
			}()
			return
		}
		order := nextChatGroupOrder(groups.Peek())
		go func() {
			_, err := src.CreateChatGroup(ctx, network.ChatGroupInput{
				Name: nameVal, Color: colorVal, Icon: iconVal, Order: &order,
			})
			c.Post(func() {
				editorSaving.Set(false)
				if err != nil {
					editorErr.Set(err.Error())
					return
				}
				editorOpen.Set(false)
				showSnackbar(c, locales.Saved())
				load(false)
			})
		}()
	}

	doDelete := func(group network.ChatGroup) {
		if !canFetch || busy.Peek() {
			return
		}
		busy.Set(true)
		id := group.ID
		go func() {
			err := src.DeleteChatGroup(ctx, id)
			c.Post(func() {
				busy.Set(false)
				if err != nil {
					showSnackbar(c, err.Error())
					return
				}
				showSnackbar(c, locales.Saved())
				load(false)
			})
		}()
	}

	assignRoom := func(roomID string, groupID *string) {
		if !canFetch || busy.Peek() {
			return
		}
		busy.Set(true)
		go func() {
			err := src.MoveChatRoomToGroup(ctx, roomID, groupID)
			c.Post(func() {
				busy.Set(false)
				if err != nil {
					showSnackbar(c, err.Error())
					return
				}
				moveOpen.Set(false)
				showSnackbar(c, locales.Saved())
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
		a.subPageHeader(locales.ChatGroups(), iui.GlyphIcon(icons.MaterialFolder), func() {
			if !canFetch {
				return
			}
			headerIcon(locales.ChatGroupCreate(), iui.GlyphIcon(icons.MaterialAdd), func() { openEditor(nil) })
			headerIcon(locales.Refresh(), iui.GlyphIcon(icons.MaterialRefresh), func() { load(false) })
		})

		host := ui.Box().Style(s.Of(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Align(s.Center)))
		host.Children(func() {
			feedColumn(func() {
				if !canFetch {
					iui.EmptyState(iui.EmptyStateOptions{
						Icon:  iui.GlyphIcon(icons.MaterialFolder),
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
							case loading.Get() && len(groups.Get()) == 0 && len(rooms.Get()) == 0:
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
							default:
								groupList := sortedChatGroups(groups.Get())
								if len(groupList) == 0 {
									iui.EmptyState(iui.EmptyStateOptions{
										Icon:  iui.GlyphIcon(icons.MaterialFolder),
										Title: locales.ChatGroupsEmpty(),
										Action: func() {
											iui.ButtonPrimary(locales.ChatGroupCreate(), iui.ButtonOptions{
												Size:    iui.SizeSmall,
												OnClick: func() { openEditor(nil) },
											})
										},
									})
								}
								for _, group := range groupList {
									g := group
									row := ui.Row().Style(s.Of(
										s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(10),
										s.Padding(8, 12), s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
									))
									row.Children(func() {
										chatGroupMark(g.Color, g.Icon)
										ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
											ui.Text(g.Name).Style(s.Of(
												s.Font(iui.FontSans), s.FontSize(13.5), s.FontWeight(s.Semibold),
												s.TextColor(iui.BaseContent), s.SingleLine(true),
											))
											ui.Text(locales.ChatGroupRoomsCount(len(g.RoomIDs))).Style(s.Of(
												s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim),
											))
										})
										ui.Row().Style(s.Of(
											s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(2), s.NoShrink(true),
										)).Children(func() {
											editLabel := locales.Edit() + " · " + g.Name
											iui.IconButton(editLabel, iui.GlyphIcon(icons.MaterialEdit), iui.ButtonOptions{
												Size:    iui.SizeSmall,
												Tooltip: editLabel,
												OnClick: func() { openEditor(&g) },
											})
											deleteLabel := locales.Delete() + " · " + g.Name
											iui.IconButton(deleteLabel, iui.GlyphIcon(icons.MaterialDelete), iui.ButtonOptions{
												Size:    iui.SizeSmall,
												Tooltip: deleteLabel,
												OnClick: func() {
													cp := g
													deleteTarget.Set(&cp)
													deleteOpen.Set(true)
												},
											})
										})
									})
								}

								for _, room := range rooms.Get() {
									rm := room
									title := rm.TitleFor(myID)
									subtitle := locales.ChatGroupUngrouped()
									if gid := chatGroupIDForRoom(groupList, rm.ID); gid != "" {
										for _, g := range groupList {
											if g.ID == gid {
												subtitle = g.Name
												break
											}
										}
									}
									row := ui.Row().Style(s.Of(
										s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(10),
										s.Padding(6, 10), s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
									))
									row.Children(func() {
										roomAvatar := ui.Box().Style(s.Of(s.Width(34), s.Height(34), s.NoShrink(true)))
										roomAvatar.Children(func() {
											url := ""
											if f := rm.AvatarFile(myID); f != nil {
												url = chatFileURL(a.session.server, f)
											}
											remoteAvatar(title, url, iui.AvatarOptions{Size: iui.AvatarSm})
										})
										ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
											ui.Text(title).Style(s.Of(
												s.Font(iui.FontSans), s.FontSize(13.5), s.FontWeight(s.Semibold),
												s.TextColor(iui.BaseContent), s.SingleLine(true),
											))
											ui.Text(subtitle).Style(s.Of(
												s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim),
												s.SingleLine(true),
											))
										})
										iui.Button(locales.ChatGroupMove(), iui.ButtonOptions{
											Size: iui.SizeXSmall,
											OnClick: func() {
												cp := rm
												moveRoom.Set(&cp)
												moveOpen.Set(true)
											},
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

	// Group editor dialog (create / edit).
	ui.Dynamic(func() {
		title := locales.ChatGroupCreate()
		if editorEditing.Get() != nil {
			title = locales.ChatGroupEdit()
		}
		iui.Dialog(editorOpen, iui.DialogOptions{
			Title:      title,
			CloseLabel: locales.Close(),
			MaxWidth:   460,
			MaxHeight:  620,
		}, func() {
			ui.Column().Style(s.Of(
				s.Width(s.Fill), s.Padding(14, 16, 16, 16), s.Gap(12),
			)).Children(func() {
				iui.TextField(editorName, iui.FieldOptions{
					Label: locales.ChatGroupName(),
					Size:  iui.FieldMedium,
				})
				iui.TextField(editorIcon, iui.FieldOptions{
					Label: locales.ChatGroupIcon(),
					Size:  iui.FieldMedium,
				})
				ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(8))).Children(func() {
					ui.Text(locales.Color()).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(iui.Dim),
					))
					ui.Dynamic(func() {
						cur := editorColor.Get()
						ui.Row().Style(s.Of(
							s.Direction(s.Horizontal), s.Wrap(true), s.Gap(10), s.Align(s.Center),
						)).Children(func() {
							for _, option := range chatGroupColorOptions {
								colorHex := option
								selected := cur == colorHex
								swatch := ui.ButtonBase().Label(colorHex).Tooltip(colorHex).Style(s.Of(
									s.Width(34), s.Height(34), s.Radius(iui.RadiusCapsule),
									s.Background(chatGroupColor(colorHex)),
									s.Align(s.Center), s.Justify(s.Center),
									s.BorderWidth(2),
								))
								if selected {
									swatch.Style(s.Of(s.BorderColor(iui.BaseContent)))
								} else {
									swatch.Style(s.Of(s.BorderColor(s.Transparent)))
								}
								swatch.OnClick(func() { editorColor.Set(colorHex) })
								swatch.Children(func() {
									if selected {
										iui.GlyphIcon(icons.MaterialCheck).Element(16).Style(s.Of(
											s.Width(16), s.Height(16), s.TextColor(s.Hex("#ffffff")),
										))
									}
								})
							}
						})
					})
				})
				ui.Dynamic(func() {
					cur := editorIcon.Get()
					ui.Row().Style(s.Of(
						s.Direction(s.Horizontal), s.Wrap(true), s.Gap(8), s.Align(s.Center),
					)).Children(func() {
						for _, option := range chatGroupIconPresets {
							iconID := option
							selected := cur == iconID
							btn := ui.ButtonBase().Label(iconID).Tooltip(iconID).Style(s.Of(
								s.Width(38), s.Height(38), s.Align(s.Center), s.Justify(s.Center),
								s.Radius(iui.RadiusCapsule), s.Background(iui.Base200.Alpha(0.70)),
								s.Hover(s.Background(iui.Base300)),
								iui.ButtonMotion,
							))
							if selected {
								btn.Style(s.Of(s.Background(iui.Base300), s.BorderWidth(1.5), s.BorderColor(iui.Primary)))
							}
							btn.OnClick(func() { editorIcon.Set(iconID) })
							btn.Children(func() { chatGroupMark(editorColor.Peek(), iconID) })
						}
					})
				})
				ui.Dynamic(func() {
					if msg := editorErr.Get(); msg != "" {
						ui.Text(msg).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.Error),
						))
					}
				})
				ui.Row().Style(s.Of(
					s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center),
					s.Justify(s.End), s.Gap(8),
				)).Children(func() {
					iui.Button(locales.Cancel(), iui.ButtonOptions{
						Size:    iui.SizeSmall,
						OnClick: func() { editorOpen.Set(false) },
					})
					ui.Dynamic(func() {
						label := locales.Create()
						if editorEditing.Get() != nil {
							label = locales.Save()
						}
						if editorSaving.Get() {
							label = locales.Processing()
						}
						iui.ButtonPrimary(label, iui.ButtonOptions{
							Size:     iui.SizeSmall,
							Disabled: editorSaving.Get(),
							OnClick:  saveEditor,
						})
					})
				})
			})
		})
	})

	// Delete confirmation.
	ui.Dynamic(func() {
		iui.ConfirmAction(deleteOpen, iui.ConfirmOptions{
			Title:       locales.Delete(),
			Body:        locales.ChatGroupDeleteHint(),
			Action:      locales.Delete(),
			CancelLabel: locales.Cancel(),
			Tone:        iui.ToneDanger,
			OnConfirm: func() {
				deleteOpen.Set(false)
				if g := deleteTarget.Peek(); g != nil {
					doDelete(*g)
				}
			},
			OnCancel: func() { deleteOpen.Set(false) },
		})
	})

	// Room-to-group picker.
	ui.Dynamic(func() {
		room := moveRoom.Get()
		if room == nil {
			return
		}
		iui.Dialog(moveOpen, iui.DialogOptions{
			Title:      locales.ChatGroupMove(),
			CloseLabel: locales.Close(),
			MaxWidth:   420,
			MaxHeight:  560,
		}, func() {
			ui.Dynamic(func() {
				groupList := sortedChatGroups(groups.Get())
				current := chatGroupIDForRoom(groupList, room.ID)
				ui.Column().Style(s.Of(
					s.Width(s.Fill), s.Padding(10, 10, 12, 10), s.Gap(4),
				)).Children(func() {
					moveOption(locales.ChatGroupUngrouped(), nil, current == "", func() {
						assignRoom(room.ID, nil)
					})
					for _, group := range groupList {
						g := group
						moveOption(g.Name, &g, current == g.ID, func() {
							id := g.ID
							assignRoom(room.ID, &id)
						})
					}
				})
			})
		})
	})
}

// moveOption draws one destination row of the room-to-group picker.
func moveOption(label string, group *network.ChatGroup, selected bool, onClick func()) {
	btn := ui.ButtonBase().Label(label).Style(s.Of(
		s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(10),
		s.Padding(8, 10), s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
		s.Hover(s.Background(iui.CardBgHover)), cardMotion,
	))
	btn.OnClick(onClick)
	btn.Children(func() {
		if group != nil {
			chatGroupMark(group.Color, group.Icon)
		} else {
			mark := ui.Box().Style(s.Of(
				s.Width(30), s.Height(30), s.NoShrink(true), s.Radius(iui.RadiusCapsule),
				s.Align(s.Center), s.Justify(s.Center), s.Background(iui.Base200.Alpha(0.70)),
			))
			mark.Children(func() {
				iui.GlyphIcon(icons.MaterialFolder).Element(17).Style(s.Of(
					s.Width(17), s.Height(17), s.TextColor(iui.Dim),
				))
			})
		}
		ui.Text(label).Style(s.Of(
			s.Font(iui.FontSans), s.FontSize(13.5), s.FontWeight(s.Semibold),
			s.TextColor(iui.BaseContent), s.Grow(1), s.SingleLine(true),
		))
		if selected {
			iui.GlyphIcon(icons.MaterialCheck).Element(18).Style(s.Of(
				s.Width(18), s.Height(18), s.TextColor(iui.Primary),
			))
		}
	})
}
