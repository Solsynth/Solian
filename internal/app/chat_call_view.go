package app

import (
	"context"
	"maps"
	"strings"
	"time"

	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf/blueprints/iui"
	"src.solsynth.dev/islandui/iuf/icons"
	"src.solsynth.dev/islandui/iuf/plugins/screencapture"
	"src.solsynth.dev/islandui/iuf/screen"
	s "src.solsynth.dev/islandui/iuf/style"
	"src.solsynth.dev/islandui/iuf/ui"
)

// chatCallView holds the signals and actions of one call page instance.
type chatCallView struct {
	app    *App
	c      *ui.Context
	src    ChatCallSource
	roomID string
	ctx    context.Context
	myID   string
	myName string

	call         *ui.Signal[*network.ChatCall]
	room         *ui.Signal[*network.ChatRoom]
	participants *ui.Signal[[]network.ChatCallParticipant]
	loading      *ui.Signal[bool]
	loadErr      *ui.Signal[string]
	tick         *ui.Signal[int64]

	participantsOpen *ui.Signal[bool]
	toolsOpen        *ui.Signal[bool]
	focusedIdentity  *ui.Signal[string]
	videoRotations   *ui.Signal[map[string]int]
	preJoinMic       *ui.Signal[bool]
	preJoinCam       *ui.Signal[bool]

	screenPickerOpen       *ui.Signal[bool]
	screenPickerTab        *ui.Signal[int]
	screenPickerQuery      *ui.Signal[string]
	screenPickerDisplays   *ui.Signal[[]screen.Display]
	screenPickerWindows    *ui.Signal[[]screencapture.Window]
	screenPickerLoading    *ui.Signal[bool]
	screenPickerErr        *ui.Signal[string]
	screenPickerAccess     *ui.Signal[bool]
	screenPickerFPS        *ui.Signal[int]
	screenPickerHideCursor *ui.Signal[bool]
	screenPickerAudio      *ui.Signal[bool]
	screenShareTestHooks   *screenShareHooks

	inviteOpen     *ui.Signal[bool]
	members        *ui.Signal[[]network.ChatMember]
	membersErr     *ui.Signal[string]
	membersLoading *ui.Signal[bool]
	inviteQuery    *ui.Signal[string]
	inviteErr      *ui.Signal[string]
	inviting       *ui.Signal[string]
	invited        *ui.Signal[map[string]bool]

	load         func(showLoading bool)
	join         func(start bool)
	retry        func()
	leave        func()
	toggleMuteP  func(p callParticipantSnapshot)
	kickP        func(p callParticipantSnapshot)
	openInvite   func()
	loadMembers  func()
	inviteMember func(member network.ChatMember)
}

// chatCallPage renders the room call page: the server-side call summary and
// participants before joining, then the LiveKit call surface (video/audio
// stage, local device controls, reconnect state, participant moderation and
// invite picker) for the active call.
func (a *App) chatCallPage(roomID string, wide func() bool) {
	c := ui.Current()
	a.calls.attach(c)
	roomID = strings.TrimSpace(roomID)
	src, hasSource := a.session.source.(ChatCallSource)
	authed := strings.TrimSpace(a.session.token) != "" || (hasSource && a.session.source != nil && isStubSource(a.session.source))
	canFetch := hasSource && authed && roomID != ""

	ctx, cancel := context.WithCancel(context.Background())
	ui.OnCleanup(cancel)

	v := &chatCallView{
		app:    a,
		c:      c,
		src:    src,
		roomID: roomID,
		ctx:    ctx,
		call:   ui.NewSignalFunc[*network.ChatCall](nil, nil),
		room:   ui.NewSignalFunc[*network.ChatRoom](nil, nil),

		participants: ui.NewSignalFunc[[]network.ChatCallParticipant](nil, nil),
		loading:      ui.NewSignal(canFetch),
		loadErr:      ui.NewSignal(""),
		tick:         ui.NewSignal(int64(0)),

		participantsOpen:       ui.NewSignal(false),
		toolsOpen:              ui.NewSignal(false),
		focusedIdentity:        ui.NewSignal(""),
		videoRotations:         ui.NewSignalFunc(map[string]int{}, nil),
		preJoinMic:             ui.NewSignal(true),
		preJoinCam:             ui.NewSignal(false),
		screenPickerOpen:       ui.NewSignal(false),
		screenPickerTab:        ui.NewSignal(0),
		screenPickerQuery:      ui.NewSignal(""),
		screenPickerDisplays:   ui.NewSignalFunc[[]screen.Display](nil, nil),
		screenPickerWindows:    ui.NewSignalFunc[[]screencapture.Window](nil, nil),
		screenPickerLoading:    ui.NewSignal(false),
		screenPickerErr:        ui.NewSignal(""),
		screenPickerAccess:     ui.NewSignal(true),
		screenPickerFPS:        ui.NewSignal(30),
		screenPickerHideCursor: ui.NewSignal(false),
		screenPickerAudio:      ui.NewSignal(false),

		inviteOpen:     ui.NewSignal(a.nav.router.Query(chatCallInviteQueryKey) == "1"),
		members:        ui.NewSignalFunc[[]network.ChatMember](nil, nil),
		membersErr:     ui.NewSignal(""),
		membersLoading: ui.NewSignal(false),
		inviteQuery:    ui.NewSignal(""),
		inviteErr:      ui.NewSignal(""),
		inviting:       ui.NewSignal(""),
		invited:        ui.NewSignalFunc[map[string]bool](map[string]bool{}, nil),
	}
	if me := a.session.me.Peek(); me != nil {
		v.myID = me.ID
		v.myName = me.DisplayName()
	}

	var loadGen int
	v.load = func(showLoading bool) {
		if !canFetch {
			return
		}
		if showLoading {
			v.loading.Set(true)
			v.loadErr.Set("")
		}
		loadGen++
		cur := loadGen
		go func() {
			callResult, callErr := src.GetChatCall(ctx, roomID)
			parts, partErr := src.ListChatCallParticipants(ctx, roomID)
			var roomResult *network.ChatRoom
			if roomSrc, ok := a.session.source.(ChatCallRoomSource); ok {
				if rm, err := roomSrc.GetChatRoom(ctx, roomID); err == nil {
					roomResult = &rm
				}
			}
			err := callErr
			if err == nil {
				err = partErr
			}
			c.Post(func() {
				if cur != loadGen || ctx.Err() != nil {
					return
				}
				v.loading.Set(false)
				if roomResult != nil {
					v.room.Set(roomResult)
				}
				if err != nil {
					if v.call.Peek() == nil {
						v.loadErr.Set(err.Error())
					}
					return
				}
				v.loadErr.Set("")
				cp := callResult
				v.call.Set(&cp)
				v.participants.Set(parts)
			})
		}()
	}

	v.join = func(start bool) {
		if !canFetch {
			return
		}
		opts := callJoinOptions{
			start:  start,
			mic:    v.preJoinMic.Peek(),
			camera: v.preJoinCam.Peek(),
		}
		if err := a.calls.Join(roomID, opts); err != nil {
			showSnackbar(c, err.Error())
			return
		}
		v.load(false)
	}
	v.retry = func() {
		if err := a.calls.Retry(); err != nil {
			showSnackbar(c, err.Error())
		}
	}
	v.leave = func() {
		a.calls.Leave(true)
		if a.nav.router.Path() == chatCallPath(roomID) {
			a.popRoute()
		}
	}
	v.toggleMuteP = func(p callParticipantSnapshot) {
		muted := !p.Muted
		a.calls.SetParticipantMuted(p.AccountID, muted, p.Name)
	}
	v.kickP = func(p callParticipantSnapshot) {
		a.calls.KickParticipant(p.AccountID, p.Name)
	}

	var memberGen int
	v.loadMembers = func() {
		if !canFetch {
			return
		}
		memberSrc, ok := a.session.source.(ChatCallMembersSource)
		if !ok {
			v.membersLoading.Set(false)
			v.membersErr.Set(locales.ChatCallMembersUnavailable())
			return
		}
		v.membersLoading.Set(true)
		v.membersErr.Set("")
		memberGen++
		cur := memberGen
		go func() {
			list, _, err := memberSrc.ListChatRoomMembers(ctx, roomID, 0, chatCallMemberTake)
			c.Post(func() {
				if ctx.Err() != nil || cur != memberGen {
					return
				}
				v.membersLoading.Set(false)
				if err != nil {
					v.membersErr.Set(err.Error())
					return
				}
				v.members.Set(list)
			})
		}()
	}

	v.openInvite = func() {
		v.inviteQuery.Set("")
		v.inviteErr.Set("")
		v.inviteOpen.Set(true)
		v.loadMembers()
	}

	v.inviteMember = func(member network.ChatMember) {
		accountID := strings.TrimSpace(member.AccountID)
		if !canFetch || accountID == "" || v.inviting.Peek() != "" {
			return
		}
		name := member.DisplayName()
		v.inviting.Set(accountID)
		v.inviteErr.Set("")
		go func() {
			err := src.InviteToChatCall(ctx, roomID, accountID)
			c.Post(func() {
				if ctx.Err() != nil {
					return
				}
				v.inviting.Set("")
				if err != nil {
					v.inviteErr.Set(err.Error())
					return
				}
				next := maps.Clone(v.invited.Peek())
				if next == nil {
					next = map[string]bool{}
				}
				next[accountID] = true
				v.invited.Set(next)
				showSnackbar(c, locales.ChatCallInviteSent(name))
			})
		}()
	}

	if canFetch {
		v.load(true)
		if v.inviteOpen.Peek() {
			v.loadMembers()
		}
		go func() {
			ticker := time.NewTicker(time.Second)
			defer ticker.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-ticker.C:
					c.Post(func() {
						if ctx.Err() == nil {
							v.tick.Set(v.tick.Peek() + 1)
						}
					})
				}
			}
		}()
		// Refresh the server-side call summary while the page shows it (the
		// active session's participants come from LiveKit instead).
		go func() {
			ticker := time.NewTicker(chatCallPollInterval)
			defer ticker.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-ticker.C:
					if a.calls.activeForRoom(roomID) || v.loading.Peek() {
						continue
					}
					v.load(false)
				}
			}
		}()
	}

	ui.Watch(func() bool {
		snap := a.calls.state.Get()
		return snap != nil && snap.RoomID == roomID && snap.Active()
	}, func(active, prev bool) {
		if !prev || active {
			return
		}
		snap := a.calls.state.Peek()
		if (snap == nil || snap.Error == "") && a.nav.router.Path() == chatCallPath(roomID) {
			a.popRoute()
		}
	})

	page := ui.Box().Style(s.Of(
		s.Width(s.Fill), s.Height(s.Fill), s.Background(iui.Base100),
	))
	page.Children(func() {
		ui.Dynamic(func() {
			if !canFetch {
				ui.Column().Style(s.Of(s.Width(s.Fill), s.Height(s.Fill))).Children(func() {
					a.subPageHeader(locales.ChatCallTitle(), iui.GlyphIcon(icons.MaterialCall), nil)
					ui.Box().Style(s.Of(
						s.Grow(1), s.Width(s.Fill), s.Align(s.Center), s.Justify(s.Center),
					)).Children(func() {
						iui.EmptyState(iui.EmptyStateOptions{
							Icon:  iui.GlyphIcon(icons.MaterialLiveTv),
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
			// Active call uses a single floating CallHeaderPill over the full
			// stage, matching Flutter's CallScreen (no stacked subPageHeader).
			snap := a.calls.state.Get()
			if snap != nil && snap.RoomID == roomID && snap.Starting() {
				v.callStage(snap)
				return
			}
			ui.Column().Style(s.Of(s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0))).Children(func() {
				a.subPageHeader(locales.ChatCallTitle(), iui.GlyphIcon(icons.MaterialCall), func() {
					headerIcon(locales.ChatCallInvite(), iui.GlyphIcon(icons.MaterialPersonAdd), v.openInvite)
					headerIcon(locales.Refresh(), iui.GlyphIcon(icons.MaterialRefresh), func() { v.load(true) })
				})
				ui.Box().Style(s.Of(s.Grow(1), s.Width(s.Fill), s.MinHeight(0))).Children(func() {
					v.landing()
				})
			})
		})
	})
	v.inviteDialog()
	v.participantDialog()
	v.screenSharePickerDialog()
	v.toolsDialog()
	_ = wide
}

// activeParticipants returns the room's participant list for invite/in-call
// checks: LiveKit's live participants when joined, otherwise the server list.
func (v *chatCallView) activeParticipants() []network.ChatCallParticipant {
	snap := v.app.calls.state.Get()
	if snap != nil && snap.RoomID == v.roomID && snap.Starting() {
		if rows := callSnapshotParticipants(snap); len(rows) > 0 {
			return rows
		}
	}
	return v.participants.Get()
}

// landing renders the call page before this session joins: the room card, the
// start/join/invite actions, and the server's current participant list.
func (v *chatCallView) landing() {
	ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0), s.Background(iui.Base100),
	)).Children(func() {
		host := ui.Box().Style(s.Of(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Align(s.Center)))
		host.Children(func() {
			feedColumn(func() {
				sv := iui.ScrollView(iui.ScrollOptions{Extent: 28, Color: iui.Base100}, func() {
					ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(4, 0, 28, 0), s.Gap(8))).Children(func() {
						ui.Dynamic(func() {
							switch {
							case v.loading.Get() && v.call.Get() == nil:
								iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonFeed, Rows: 4})
							case v.loadErr.Get() != "" && v.call.Get() == nil:
								iui.EmptyState(iui.EmptyStateOptions{
									Icon:  iui.GlyphIcon(icons.MaterialWarning),
									Title: locales.FailedLoad(),
									Body:  v.loadErr.Get(),
									Action: func() {
										iui.ButtonPrimary(locales.Retry(), iui.ButtonOptions{
											Size:    iui.SizeSmall,
											OnClick: func() { v.load(true) },
										})
									},
								})
							default:
								v.content()
							}
						})
					})
				})
				sv.Style(s.Of(s.Grow(1), s.MinHeight(0)))
			})
		})
	})
}

func (v *chatCallView) content() {
	ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(12))).Children(func() {
		v.hero()
		v.preJoinToggles()
		v.participantSection()
		v.actions()
		iui.Note(iui.ToneInfo, locales.ChatCallMediaNotice())
	})
}

func (v *chatCallView) preJoinToggles() {
	card := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Padding(8, 14), s.Radius(iui.RadiusCard), s.Background(iui.CardBg), s.Gap(2),
	))
	card.Children(func() {
		toggleRow := func(label string, onIcon, offIcon iui.Icon, sig *ui.Signal[bool]) {
			ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(12), s.Padding(6, 0),
			)).Children(func() {
				ui.Dynamic(func() {
					on := sig.Get()
					ic := offIcon
					color := iui.Dim
					if on {
						ic = onIcon
						color = iui.Primary
					}
					ic.Element(20).Style(s.Of(s.Width(20), s.Height(20), s.TextColor(color), s.NoShrink(true)))
				})
				ui.Text(label).Style(s.Of(
					s.Grow(1), s.Font(iui.FontSans), s.FontSize(14), s.FontWeight(s.Medium),
					s.TextColor(iui.BaseContent),
				))
				iui.Switch(sig, iui.SwitchOptions{Label: label})
			})
		}
		toggleRow(locales.KindVideo(), iui.GlyphIcon(icons.MaterialVideocam), iui.GlyphIcon(icons.MaterialVideocamOff), v.preJoinCam)
		ui.Box().Style(s.Of(s.Width(s.Fill), s.Height(1), s.Background(iui.LineSoft)))
		toggleRow(locales.KindAudio(), iui.GlyphIcon(icons.MaterialMic), iui.GlyphIcon(icons.MaterialMicOff), v.preJoinMic)
	})
}

func (v *chatCallView) hero() {
	title := locales.ChatCallTitle()
	var pictureURL string
	if rm := v.room.Get(); rm != nil {
		if t := strings.TrimSpace(rm.TitleFor(v.myID)); t != "" {
			title = t
		}
		if file := rm.AvatarFile(v.myID); file != nil {
			pictureURL = chatFileURL(v.app.session.server, file)
		}
	} else if call := v.call.Get(); call != nil && call.Room != nil {
		if t := strings.TrimSpace(call.Room.TitleFor(v.myID)); t != "" {
			title = t
		}
	}
	rows := chatCallRows(v.participants.Get(), false, v.myID, v.myName)
	status := locales.ChatCallEmptyTitle()
	if len(rows) > 0 {
		status = locales.ChatCallOngoingCount(len(rows))
	}

	card := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Padding(12, 14), s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
	))
	card.Children(func() {
		ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(12),
		)).Children(func() {
			av := ui.Box().Style(s.Of(s.Width(48), s.Height(48), s.NoShrink(true)))
			av.Children(func() {
				remoteAvatar(title, pictureURL, iui.AvatarOptions{Size: iui.AvatarMd})
			})
			ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(3))).Children(func() {
				ui.Text(title).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(16), s.FontWeight(s.Bold),
					s.TextColor(iui.BaseContent), s.SingleLine(true),
				))
				ui.Text(status).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.Dim), s.SingleLine(true),
				))
			})
		})
	})
}

func (v *chatCallView) actions() {
	rows := v.participants.Get()
	ui.Row().Style(s.Of(
		s.Direction(s.Horizontal), s.Wrap(true), s.Align(s.Center), s.Gap(8),
	)).Children(func() {
		if len(rows) > 0 {
			iui.ButtonPrimary(locales.ChatCallJoin(), iui.ButtonOptions{
				Size:    iui.SizeSmall,
				OnClick: func() { v.join(false) },
			})
		} else {
			iui.ButtonPrimary(locales.ChatCallStart(), iui.ButtonOptions{
				Size:    iui.SizeSmall,
				OnClick: func() { v.join(true) },
			})
		}
		iui.Button(locales.ChatCallInvite(), iui.ButtonOptions{
			Size:    iui.SizeSmall,
			OnClick: v.openInvite,
		})
	})
}

func (v *chatCallView) participantSection() {
	call := v.call.Get()
	room := v.room.Get()
	rows := v.participants.Get()

	head := ui.Row().Style(s.Of(
		s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(8),
	))
	head.Children(func() {
		ui.Text(locales.ChatCallParticipants()).Style(s.Of(
			s.Font(iui.FontSans), s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(iui.Dim), s.Grow(1),
		))
		ui.Text(locales.ChatMembersCount(len(rows))).Style(s.Of(
			s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Faint),
		))
	})

	if len(rows) == 0 {
		iui.EmptyState(iui.EmptyStateOptions{
			Icon: iui.GlyphIcon(icons.MaterialGroup),
			Body: locales.ChatCallEmptyBody(),
		})
		return
	}
	// Centered avatar wrap matching Flutter's PendingJoinSheet participant grid.
	ui.Box().Style(s.Of(
		s.Width(s.Fill), s.Padding(16, 12), s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
		s.Align(s.Center), s.Justify(s.Center),
	)).Children(func() {
		ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Wrap(true), s.GapX(22), s.GapY(16),
			s.Align(s.Start), s.Justify(s.Center),
		)).Children(func() {
			for _, p := range rows {
				name := chatCallParticipantName(p)
				isMe := chatCallParticipantAccountID(p) == v.myID && v.myID != ""
				isHost := chatCallParticipantIsHost(p, call, room)
				ui.Column().Style(s.Of(s.Width(104), s.Align(s.Center), s.Gap(6))).Children(func() {
					ui.Box().Style(s.Of(s.Width(72), s.Height(72), s.NoShrink(true))).Children(func() {
						remoteAvatar(name, chatCallParticipantPictureURL(v.app.session.server, p), iui.AvatarOptions{Size: iui.AvatarLg, SizePx: 72})
					})
					ui.Text(name).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(13), s.FontWeight(s.Semibold),
						s.TextColor(iui.BaseContent), s.SingleLine(true), s.TextAlign(s.Center), s.Width(100),
					))
					if isMe || isHost {
						ui.Row().Style(s.Of(
							s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Center), s.Gap(4),
						)).Children(func() {
							if isMe {
								v.app.chatDetailBadge(locales.You(), iui.Primary)
							}
							if isHost {
								v.app.chatDetailBadge(locales.ChatCallHost(), iui.Secondary)
							}
						})
					}
				})
			}
		})
	})
}

func (v *chatCallView) inviteDialog() {
	iui.Dialog(v.inviteOpen, iui.DialogOptions{
		Title:      locales.ChatCallInvite(),
		CloseLabel: locales.Close(),
		MaxWidth:   440,
		Height:     480,
	}, func() {
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(12, 14, 16, 16), s.Gap(10))).Children(func() {
			se := iui.SearchField(v.inviteQuery, iui.SearchOptions{
				Placeholder: locales.ChatInviteMemberPlaceholder(),
				Label:       locales.ChatInviteMemberPlaceholder(),
				ClearLabel:  locales.ClearSearch(),
			})
			se.Style(s.Of(s.Width(s.Fill)))
			ui.Dynamic(func() {
				if msg := v.membersErr.Get(); msg != "" {
					ui.Text(msg).Style(s.Of(s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.Error)))
				}
				if msg := v.inviteErr.Get(); msg != "" {
					ui.Text(msg).Style(s.Of(s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.Error)))
				}
				if v.membersLoading.Get() {
					iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonRows, Rows: 3})
					return
				}
				if v.membersErr.Get() != "" {
					return
				}
				candidates := chatCallInviteCandidates(v.members.Get(), v.activeParticipants(), v.myID)
				candidates = filterChatCallMembers(candidates, v.inviteQuery.Get())
				invited := v.invited.Get()
				inviting := v.inviting.Get()
				if len(candidates) == 0 {
					iui.EmptyState(iui.EmptyStateOptions{
						Icon:  iui.GlyphIcon(icons.MaterialSearchOff),
						Title: locales.ChatCallNoInviteCandidates(),
					})
					return
				}
				for i := range candidates {
					member := candidates[i]
					name := member.DisplayName()
					isInvited := invited[member.AccountID]
					row := ui.Row().Style(s.Of(
						s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(10),
						s.Padding(6, 8), s.Radius(iui.RadiusControl), s.Hover(s.Background(iui.CardBgHover)), cardMotion,
					))
					row.Children(func() {
						av := ui.Box().Style(s.Of(s.Width(32), s.Height(32), s.NoShrink(true)))
						av.Children(func() {
							remoteAvatar(name, chatMemberPictureURL(v.app.session.server, &member), iui.AvatarOptions{Size: iui.AvatarXs})
						})
						ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(1))).Children(func() {
							ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6))).Children(func() {
								ui.Text(name).Style(s.Of(
									s.Font(iui.FontSans), s.FontSize(13), s.FontWeight(s.Semibold),
									s.TextColor(iui.BaseContent), s.SingleLine(true),
								))
								if isInvited {
									v.app.chatDetailBadge(locales.ChatCallInvited(), iui.Success)
								}
							})
							if handle := member.Handle(); handle != "" {
								ui.Text(handle).Style(s.Of(
									s.Font(iui.FontSans), s.FontSize(11.5), s.TextColor(iui.Dim), s.SingleLine(true),
								))
							}
						})
						m := member
						iui.Button(locales.ChatCallInviteMember(name), iui.ButtonOptions{
							Size:     iui.SizeXSmall,
							Disabled: isInvited || inviting != "",
							OnClick:  func() { v.inviteMember(m) },
						})
					})
				}
			})
		})
	})
}
