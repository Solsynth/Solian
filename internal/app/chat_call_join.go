package app

import (
	"context"
	"strings"

	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf/blueprints/iui"
	"src.solsynth.dev/islandui/iuf/icons"
	s "src.solsynth.dev/islandui/iuf/style"
	"src.solsynth.dev/islandui/iuf/ui"
)

// chatCallPreJoinView is the room's pre-join call view: the room card, the
// camera and microphone toggles, the participant grid and the media notice.
// The Join Call sheet and the call page's direct-route fallback draw the same
// pieces so the two never drift.
type chatCallPreJoinView struct {
	app          *App
	myID, myName string
	room         *network.ChatRoom
	call         *network.ChatCall
	participants []network.ChatCallParticipant
	mic, cam     *ui.Signal[bool]
}

func (p chatCallPreJoinView) hero() ui.Element {
	title := locales.ChatCallTitle()
	var pictureURL string
	if rm := p.room; rm != nil {
		if t := strings.TrimSpace(rm.TitleFor(p.myID)); t != "" {
			title = t
		}
		if file := rm.AvatarFile(p.myID); file != nil {
			pictureURL = chatFileURL(p.app.session.server, file)
		}
	} else if p.call != nil && p.call.Room != nil {
		if t := strings.TrimSpace(p.call.Room.TitleFor(p.myID)); t != "" {
			title = t
		}
	}
	rows := chatCallRows(p.participants, false, p.myID, p.myName)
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
	return card
}

func (p chatCallPreJoinView) toggles() ui.Element {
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
		toggleRow(locales.KindVideo(), iui.GlyphIcon(icons.MaterialVideocam), iui.GlyphIcon(icons.MaterialVideocamOff), p.cam)
		ui.Box().Style(s.Of(s.Width(s.Fill), s.Height(1), s.Background(iui.LineSoft)))
		toggleRow(locales.KindAudio(), iui.GlyphIcon(icons.MaterialMic), iui.GlyphIcon(icons.MaterialMicOff), p.mic)
	})
	return card
}

func (p chatCallPreJoinView) participantsSection() ui.Element {
	rows := p.participants
	col := ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(8)))
	col.Children(func() {
		ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(8),
		)).Children(func() {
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
				for _, pt := range rows {
					participant := pt
					name := chatCallParticipantName(participant)
					isMe := chatCallParticipantAccountID(participant) == p.myID && p.myID != ""
					isHost := chatCallParticipantIsHost(participant, p.call, p.room)
					ui.Column().Style(s.Of(s.Width(104), s.Align(s.Center), s.Gap(6))).Children(func() {
						ui.Box().Style(s.Of(s.Width(72), s.Height(72), s.NoShrink(true))).Children(func() {
							remoteAvatar(name, chatCallParticipantPictureURL(p.app.session.server, participant), iui.AvatarOptions{Size: iui.AvatarLg, SizePx: 72})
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
									p.app.chatDetailBadge(locales.You(), iui.Primary)
								}
								if isHost {
									p.app.chatDetailBadge(locales.ChatCallHost(), iui.Secondary)
								}
							})
						}
					})
				}
			})
		})
	})
	return col
}

func (p chatCallPreJoinView) notice() ui.Element {
	return iui.Note(iui.ToneInfo, locales.ChatCallMediaNotice())
}

// chatCallJoin is the Join Call sheet's state: which room's call sheet is
// open, its fetched call summary and participants, and the local camera and
// microphone choices carried into the call.
type chatCallJoin struct {
	app *App

	open         *ui.Signal[bool]
	roomID       *ui.Signal[string]
	req          *ui.Signal[int]
	room         *ui.Signal[*network.ChatRoom]
	call         *ui.Signal[*network.ChatCall]
	participants *ui.Signal[[]network.ChatCallParticipant]
	loading      *ui.Signal[bool]
	loadErr      *ui.Signal[string]
	mic          *ui.Signal[bool]
	cam          *ui.Signal[bool]

	cancel context.CancelFunc
	gen    int
}

func newChatCallJoin(app *App) *chatCallJoin {
	return &chatCallJoin{
		app:          app,
		open:         ui.NewSignal(false),
		roomID:       ui.NewSignal(""),
		req:          ui.NewSignal(0),
		room:         ui.NewSignalFunc[*network.ChatRoom](nil, nil),
		call:         ui.NewSignalFunc[*network.ChatCall](nil, nil),
		participants: ui.NewSignalFunc[[]network.ChatCallParticipant](nil, nil),
		loading:      ui.NewSignal(false),
		loadErr:      ui.NewSignal(""),
		mic:          ui.NewSignal(true),
		cam:          ui.NewSignal(false),
	}
}

// openChatCallJoin opens the Join Call sheet for roomID over the current
// page: the pre-join participant list, camera and microphone toggles and
// join or start action, instead of a dedicated page.
func (a *App) openChatCallJoin(roomID string) {
	roomID = strings.TrimSpace(roomID)
	if roomID == "" {
		return
	}
	j := a.callJoin
	if j == nil {
		return
	}
	j.roomID.Set(roomID)
	j.room.Set(nil)
	j.call.Set(nil)
	j.participants.Set(nil)
	j.loadErr.Set("")
	j.loading.Set(true)
	j.mic.Set(true)
	j.cam.Set(false)
	j.req.Set(j.req.Peek() + 1)
	j.open.Set(true)
}

// load fetches the room's call summary, participants and room record for the
// sheet. Results land through the UI context so stale fetches are dropped.
func (j *chatCallJoin) load(c *ui.Context, roomID string) {
	if c == nil || roomID == "" {
		return
	}
	src, hasSource := j.app.session.source.(ChatCallSource)
	authed := strings.TrimSpace(j.app.session.token) != "" ||
		(hasSource && j.app.session.source != nil && isStubSource(j.app.session.source))
	if !hasSource || !authed {
		j.loading.Set(false)
		return
	}
	if j.cancel != nil {
		j.cancel()
		j.cancel = nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	j.cancel = cancel
	j.gen++
	gen := j.gen
	j.loading.Set(true)
	j.loadErr.Set("")
	go func() {
		callResult, callErr := src.GetChatCall(ctx, roomID)
		parts, partErr := src.ListChatCallParticipants(ctx, roomID)
		var roomResult *network.ChatRoom
		if roomSrc, ok := j.app.session.source.(ChatCallRoomSource); ok {
			if rm, err := roomSrc.GetChatRoom(ctx, roomID); err == nil {
				roomResult = &rm
			}
		}
		err := callErr
		if err == nil {
			err = partErr
		}
		c.Post(func() {
			if ctx.Err() != nil || gen != j.gen {
				return
			}
			j.loading.Set(false)
			if roomResult != nil {
				j.room.Set(roomResult)
			}
			if err != nil {
				if j.call.Peek() == nil {
					j.loadErr.Set(err.Error())
				}
				return
			}
			j.loadErr.Set("")
			cp := callResult
			j.call.Set(&cp)
			j.participants.Set(parts)
		})
	}()
}

func (j *chatCallJoin) join(c *ui.Context, start bool) {
	roomID := j.roomID.Peek()
	opts := callJoinOptions{
		start:  start,
		mic:    j.mic.Peek(),
		camera: j.cam.Peek(),
	}
	if err := j.app.calls.Join(roomID, opts); err != nil {
		showSnackbar(c, err.Error())
		return
	}
	j.open.Set(false)
	j.app.pushRoute(chatCallPath(roomID))
}

// chatCallJoinSheet renders the app-wide Join Call bottom sheet. The call
// page carries the active call surface; joining starts here so the pre-join
// choices and participant list stay over the conversation.
func (a *App) chatCallJoinSheet() {
	j := a.callJoin
	if j == nil {
		return
	}
	c := ui.Current()

	type request struct {
		roomID string
		seq    int
	}
	ui.Watch(func() request {
		if !j.open.Get() {
			return request{}
		}
		return request{roomID: j.roomID.Get(), seq: j.req.Get()}
	}, func(req, prev request) {
		if req.roomID == "" {
			if j.cancel != nil {
				j.cancel()
				j.cancel = nil
			}
			return
		}
		c.Post(func() {
			if !j.open.Peek() || j.roomID.Peek() != req.roomID || j.req.Peek() != req.seq {
				return
			}
			j.load(c, req.roomID)
		})
	})

	iui.SheetScaffold(j.open, iui.SheetScaffoldOptions{
		Title:        locales.ChatCallTitle(),
		CloseLabel:   locales.Close(),
		MaxWidth:     520,
		HeightFactor: 0.6,
		Footer:       func() { j.footer(c) },
	}, func() { j.body(c) })
}

func (j *chatCallJoin) body(c *ui.Context) {
	authed := strings.TrimSpace(j.app.session.token) != "" ||
		(j.app.session.source != nil && isStubSource(j.app.session.source))
	ui.Dynamic(func() {
		if !authed {
			ui.Box().Style(s.Of(s.Width(s.Fill), s.Padding(16))).Children(func() {
				iui.EmptyState(iui.EmptyStateOptions{
					Icon:  iui.GlyphIcon(icons.MaterialLiveTv),
					Title: locales.ChatSignInTitle(),
					Body:  locales.ChatSignInBody(),
					Action: func() {
						j.open.Set(false)
						j.app.openSettings()
					},
				})
			})
			return
		}
		call := j.call.Get()
		if call == nil {
			if errMsg := j.loadErr.Get(); errMsg != "" {
				ui.Box().Style(s.Of(s.Width(s.Fill), s.Padding(16))).Children(func() {
					iui.EmptyState(iui.EmptyStateOptions{
						Icon:  iui.GlyphIcon(icons.MaterialWarning),
						Title: locales.FailedLoad(),
						Body:  errMsg,
						Action: func() {
							iui.ButtonPrimary(locales.Retry(), iui.ButtonOptions{
								Size:    iui.SizeSmall,
								OnClick: func() { j.load(c, j.roomID.Peek()) },
							})
						},
					})
				})
				return
			}
			ui.Box().Style(s.Of(s.Width(s.Fill), s.Padding(16))).Children(func() {
				iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonFeed, Rows: 4})
			})
			return
		}
		var myID, myName string
		if me := j.app.session.me.Get(); me != nil {
			myID = me.ID
			myName = me.DisplayName()
		}
		p := chatCallPreJoinView{
			app:          j.app,
			myID:         myID,
			myName:       myName,
			room:         j.room.Get(),
			call:         call,
			participants: j.participants.Get(),
			mic:          j.mic,
			cam:          j.cam,
		}
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(4, 20, 16, 20), s.Gap(12))).Children(func() {
			p.hero()
			p.toggles()
			p.participantsSection()
			p.notice()
		})
	})
}

func (j *chatCallJoin) footer(c *ui.Context) {
	ui.Dynamic(func() {
		if j.call.Get() == nil || j.loadErr.Get() != "" {
			return
		}
		label, start := locales.ChatCallJoin(), false
		if len(j.participants.Get()) == 0 {
			label, start = locales.ChatCallStart(), true
		}
		btn := iui.ButtonPrimary(label, iui.ButtonOptions{
			OnClick: func() { j.join(c, start) },
		})
		btn.Style(s.Of(s.Width(s.Fill), s.Height(48)))
	})
}
