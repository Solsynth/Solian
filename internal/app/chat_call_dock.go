package app

import (
	"encoding/json"
	"strings"
	"time"

	"solian/locales"

	"src.solsynth.dev/islandui/iuf/blueprints/iui"
	"src.solsynth.dev/islandui/iuf/icons"
	s "src.solsynth.dev/islandui/iuf/style"
	"src.solsynth.dev/islandui/iuf/ui"
)

// chatCallDock renders the minimized active call as a docked bar over the app
// shell while the user is on another page, matching Solian's CallDock: a slim
// single-line bar on desktop (40px) and a 64px rounded bar on narrow screens.
func (a *App) chatCallDock(c *ui.Context, wide func() bool) {
	ui.Show(func() bool {
		if a.calls.overlayOpen.Get() {
			return false
		}
		snap := a.calls.state.Get()
		if snap == nil || !snap.Active() {
			return false
		}
		return a.nav.router.Path() != chatCallPath(snap.RoomID)
	}, func() {
		host := ui.Box().Style(s.Of(
			s.Position(s.Absolute), s.Left(0), s.Right(0),
			s.Bottom(func() float32 {
				if wide() || (a.bottomNavVisible(c) && a.bottomNavRetracted()) {
					return 10
				}
				return 82
			}),
			s.Padding(0, 12), s.Align(s.Center), s.ZIndex(52),
			appMotion,
			s.Enter(s.Opacity(0), s.Y(12), s.Scale(0.97)),
			s.Exit(s.Opacity(0), s.Y(12), s.Scale(0.97)),
		)).PassThrough(true)
		host.Children(func() {
			ui.Dynamic(func() {
				snap := a.calls.state.Get()
				if snap == nil || !snap.Active() {
					return
				}
				compact := wide()
				maxW := float32(680)
				if !compact {
					maxW = 520
				}
				ui.Box().Style(s.Of(s.Width(s.Fill), s.MaxWidth(maxW))).Children(func() {
					if compact {
						a.chatCallCompactDockBar(c, snap)
					} else {
						a.chatCallDockBar(c, snap)
					}
				})
			})
		})
	})
}

func dockFeaturedParticipant(snap *callSnapshot) (*callParticipantSnapshot, string) {
	if snap == nil || len(snap.Participants) == 0 {
		return nil, ""
	}
	for i := range snap.Participants {
		if snap.Participants[i].Speaking {
			return &snap.Participants[i], snap.Participants[i].Name
		}
	}
	return &snap.Participants[0], ""
}

func (a *App) chatCallCompactDockBar(c *ui.Context, snap *callSnapshot) {
	title := strings.TrimSpace(snap.RoomTitle)
	if title == "" {
		title = locales.ChatCallTitle()
	}
	featured, speakingName := dockFeaturedParticipant(snap)
	reconnecting := snap.Phase == callReconnecting
	dotColor := iui.Online
	if reconnecting {
		dotColor = iui.Warning
	}
	durationText := callParticipantStatusLabel(snap)
	if snap.Phase == callConnected && !snap.JoinedAt.IsZero() {
		durationText = formatCallDuration(c.Now().Sub(snap.JoinedAt))
	}

	bar := ui.Row().Style(s.Of(
		s.Direction(s.Horizontal), s.Width(s.Fill), s.Height(40), s.Align(s.Center), s.Gap(8),
		s.Padding(0, 10), s.Radius(12),
		s.Background(iui.FrameBg), s.BorderWidth(1), s.BorderColor(iui.LineSoft),
		s.Shadow(s.BoxShadow{Y: -4, Blur: 18, Spread: -6, Color: s.RGBA(0, 0, 0, 0.24)}),
	))
	bar.Children(func() {
		open := ui.ButtonBase().Label(locales.ChatCallReturn()).Style(s.Of(
			s.Direction(s.Horizontal), s.Grow(1), s.MinWidth(0), s.Align(s.Center), s.Gap(8),
			s.Padding(4, 6), s.Radius(8), s.Background(s.Transparent),
			s.Hover(s.Background(iui.PillBg)), headerMotion,
		))
		open.OnClick(func() { a.openChatCall(snap.RoomID) })
		open.Children(func() {
			// Featured avatar (24px) with speaking ring, or primary call badge.
			if featured != nil {
				ringColor := iui.LineSoft
				ringW := float32(1)
				if featured.Speaking {
					ringColor = iui.Primary
					ringW = 2
				}
				ui.Box().Style(s.Of(
					s.Width(26), s.Height(26), s.Radius(13), s.NoShrink(true),
					s.Align(s.Center), s.Justify(s.Center),
					s.BorderWidth(ringW), s.BorderColor(ringColor),
				)).Children(func() {
					dashCircleAvatar(featured.Name, featured.PictureURL, 22)
				})
			} else {
				ui.Box().Style(s.Of(
					s.Width(26), s.Height(26), s.Radius(13), s.NoShrink(true),
					s.Background(iui.PrimarySoft), s.Align(s.Center), s.Justify(s.Center),
				)).Children(func() {
					iui.GlyphIcon(icons.MaterialCall).Element(13).Style(s.Of(s.Width(13), s.Height(13), s.TextColor(iui.Primary)))
				})
			}
			ui.Box().Style(s.Of(s.Width(7), s.Height(7), s.Radius(3.5), s.NoShrink(true), s.Background(dotColor)))
			ui.Text(title).Style(s.Of(
				s.MinWidth(0), s.Font(iui.FontSans), s.FontSize(12.5), s.FontWeight(s.Semibold),
				s.TextColor(iui.BaseContent), s.SingleLine(true),
			))
			if speakingName != "" {
				ui.Text("· " + speakingName).Style(s.Of(
					s.MinWidth(0), s.Font(iui.FontSans), s.FontSize(12), s.FontWeight(s.Medium),
					s.TextColor(iui.Primary), s.SingleLine(true),
				))
			}
		})

		durColor := iui.Dim
		if reconnecting {
			durColor = iui.Warning
		}
		ui.Text(durationText).Style(s.Of(
			s.Font(iui.FontSans), s.FontSize(11.5), s.FontWeight(s.Medium),
			s.TextColor(durColor), s.NoShrink(true),
		))
		if len(snap.Participants) > 0 {
			ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(3), s.NoShrink(true))).Children(func() {
				iui.GlyphIcon(icons.MaterialGroup).Element(13).Style(s.Of(s.Width(13), s.Height(13), s.TextColor(iui.Dim)))
				ui.Textf("%d", len(snap.Participants)).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(11.5), s.FontWeight(s.Semibold), s.TextColor(iui.Dim),
				))
			})
		}
		if snap.CameraOn {
			iui.GlyphIcon(icons.MaterialVideocam).Element(13).Style(s.Of(s.Width(13), s.Height(13), s.TextColor(iui.Dim), s.NoShrink(true)))
		}
		if snap.ScreenOn {
			iui.GlyphIcon(icons.MaterialScreenShare).Element(13).Style(s.Of(s.Width(13), s.Height(13), s.TextColor(iui.Primary), s.NoShrink(true)))
		}

		micLabel := locales.ChatCallMicrophoneOn()
		micIcon := iui.GlyphIcon(icons.MaterialMic)
		micBg, micFg := iui.Base200, iui.BaseContent
		if !snap.MicOn {
			micLabel = locales.ChatCallMicrophoneOff()
			micIcon = iui.GlyphIcon(icons.MaterialMicOff)
			micBg, micFg = iui.Error.Alpha(0.16), iui.Error
		}
		if overlayWindowsSupported {
			a.chatCallDockButtonSize("Call overlay", iui.GlyphIcon(icons.MaterialOpenInNew), iui.Base200, iui.BaseContent, 28, 14, true, a.toggleCallOverlay)
		}
		a.chatCallDockButtonSize(micLabel, micIcon, micBg, micFg, 28, 14, snap.Phase == callConnected, a.calls.ToggleMicrophone)
		a.chatCallDockButtonSize(locales.ChatCallLeave(), iui.GlyphIcon(icons.MaterialCallEnd), iui.Error, iui.ErrorContent, 28, 14, true, func() {
			a.calls.Leave(true)
		})
	})
}

func (a *App) chatCallDockBar(c *ui.Context, snap *callSnapshot) {
	title := strings.TrimSpace(snap.RoomTitle)
	if title == "" {
		title = locales.ChatCallTitle()
	}
	featured, speakingName := dockFeaturedParticipant(snap)
	reconnecting := snap.Phase == callReconnecting
	dotColor := iui.Online
	if reconnecting {
		dotColor = iui.Warning
	}
	durationText := callParticipantStatusLabel(snap)
	if snap.Phase == callConnected && !snap.JoinedAt.IsZero() {
		durationText = formatCallDuration(c.Now().Sub(snap.JoinedAt))
	}

	pill := ui.Row().Style(s.Of(
		s.Direction(s.Horizontal), s.Width(s.Fill), s.Height(64), s.Align(s.Center), s.Gap(8),
		s.Padding(6, 12), s.Radius(18),
		s.Background(iui.FrameBg), s.BorderWidth(1), s.BorderColor(iui.LineSoft),
		s.Shadow(s.BoxShadow{Y: 12, Blur: 32, Spread: -12, Color: s.RGBA(0, 0, 0, 0.42)}),
	))
	pill.Children(func() {
		open := ui.ButtonBase().Label(locales.ChatCallReturn()).Style(s.Of(
			s.Direction(s.Horizontal), s.Grow(1), s.MinWidth(0), s.Align(s.Center), s.Gap(10),
			s.Padding(4, 6), s.Radius(12), s.Background(s.Transparent),
			s.Hover(s.Background(iui.PillBg)), headerMotion,
		))
		open.OnClick(func() { a.openChatCall(snap.RoomID) })
		open.Children(func() {
			if featured != nil {
				dashCircleAvatar(featured.Name, featured.PictureURL, 42)
			} else {
				ui.Box().Style(s.Of(
					s.Width(42), s.Height(42), s.Radius(21), s.NoShrink(true),
					s.Background(iui.PrimarySoft), s.Align(s.Center), s.Justify(s.Center),
				)).Children(func() {
					iui.GlyphIcon(icons.MaterialCall).Element(20).Style(s.Of(s.Width(20), s.Height(20), s.TextColor(iui.Primary)))
				})
			}
			ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(3))).Children(func() {
				ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6))).Children(func() {
					ui.Box().Style(s.Of(s.Width(8), s.Height(8), s.Radius(4), s.NoShrink(true), s.Background(dotColor)))
					ui.Text(title).Style(s.Of(
						s.Grow(1), s.MinWidth(0), s.Font(iui.FontSans), s.FontSize(13.5), s.FontWeight(s.Semibold),
						s.TextColor(iui.BaseContent), s.SingleLine(true),
					))
					ui.Text(durationText).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(11), s.TextColor(iui.Dim), s.NoShrink(true),
					))
				})
				ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8))).Children(func() {
					if speakingName != "" {
						ui.Text(speakingName).Style(s.Of(
							s.MinWidth(0), s.Font(iui.FontSans), s.FontSize(11.5), s.FontWeight(s.Medium),
							s.TextColor(iui.Primary), s.SingleLine(true),
						))
					}
					if len(snap.Participants) > 0 {
						ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(3))).Children(func() {
							iui.GlyphIcon(icons.MaterialGroup).Element(13).Style(s.Of(s.Width(13), s.Height(13), s.TextColor(iui.Dim)))
							ui.Textf("%d", len(snap.Participants)).Style(s.Of(
								s.Font(iui.FontSans), s.FontSize(11.5), s.FontWeight(s.Semibold), s.TextColor(iui.Dim),
							))
						})
					}
					if snap.CameraOn {
						iui.GlyphIcon(icons.MaterialVideocam).Element(13).Style(s.Of(s.Width(13), s.Height(13), s.TextColor(iui.Dim)))
					}
					if snap.ScreenOn {
						iui.GlyphIcon(icons.MaterialScreenShare).Element(13).Style(s.Of(s.Width(13), s.Height(13), s.TextColor(iui.Primary)))
					}
				})
			})
		})
		micLabel := locales.ChatCallMicrophoneOn()
		micIcon := iui.GlyphIcon(icons.MaterialMic)
		micBg, micFg := iui.Base200, iui.BaseContent
		if !snap.MicOn {
			micLabel = locales.ChatCallMicrophoneOff()
			micIcon = iui.GlyphIcon(icons.MaterialMicOff)
			micBg, micFg = iui.Error.Alpha(0.16), iui.Error
		}
		a.chatCallDockButtonSize(micLabel, micIcon, micBg, micFg, 40, 19, snap.Phase == callConnected, a.calls.ToggleMicrophone)
		a.chatCallDockButtonSize(locales.ChatCallLeave(), iui.GlyphIcon(icons.MaterialCallEnd), iui.Error, iui.ErrorContent, 40, 19, true, func() {
			a.calls.Leave(true)
		})
	})
}

func (a *App) chatCallDockButtonSize(label string, icon iui.Icon, bg, fg s.Color, size, iconPx float32, enabled bool, onClick func()) ui.Element {
	btn := ui.ButtonBase().Label(label).Tooltip(label).
		TooltipPlacement(ui.Placement{Side: ui.SideTop, Align: s.Center, Offset: 8}).
		Style(s.Of(
			s.Width(size), s.Height(size), s.NoShrink(true), s.Radius(size/2),
			s.Align(s.Center), s.Justify(s.Center),
			s.Background(bg), s.TextColor(fg),
			s.Hover(s.Opacity(0.86)), s.Pressed(s.Opacity(0.72)),
			s.Disabled(s.Opacity(0.45)),
			headerMotion,
		))
	if !enabled {
		btn.Disabled(true)
	}
	if enabled && onClick != nil {
		btn.OnClick(onClick)
	}
	btn.Children(func() {
		icon.Element(iconPx).Style(s.Of(s.Width(iconPx), s.Height(iconPx), s.TextColor(fg)))
	})
	return btn
}

// incomingCallInvite is the payload of the server's call.invited WebSocket
// packet (SnIncomingCallInvite).
type incomingCallInvite struct {
	RoomID     string `json:"room_id"`
	CallID     string `json:"call_id"`
	SessionID  string `json:"session_id"`
	CallerID   string `json:"caller_id"`
	CallerName string `json:"caller_name"`
	RoomName   string `json:"room_name"`
}

func (i incomingCallInvite) valid() bool {
	return strings.TrimSpace(i.RoomID) != "" &&
		(strings.TrimSpace(i.CallID) != "" || strings.TrimSpace(i.SessionID) != "")
}

func (i incomingCallInvite) dedupeKey() string {
	callID := strings.TrimSpace(i.CallID)
	if callID != "" {
		return "call:" + callID
	}
	return "room:" + strings.TrimSpace(i.RoomID) + "/session:" + strings.TrimSpace(i.SessionID)
}

func (i incomingCallInvite) callerLabel() string {
	if name := strings.TrimSpace(i.CallerName); name != "" {
		return name
	}
	return locales.ChatCallIncomingUnknownCaller()
}

func (i incomingCallInvite) roomLabel() string {
	if name := strings.TrimSpace(i.RoomName); name != "" {
		return name
	}
	return strings.TrimSpace(i.RoomID)
}

func parseIncomingCallInvite(raw json.RawMessage) (incomingCallInvite, bool) {
	var inv incomingCallInvite
	if err := json.Unmarshal(raw, &inv); err != nil {
		return incomingCallInvite{}, false
	}
	inv.RoomID = strings.TrimSpace(inv.RoomID)
	inv.CallID = strings.TrimSpace(inv.CallID)
	inv.SessionID = strings.TrimSpace(inv.SessionID)
	inv.CallerID = strings.TrimSpace(inv.CallerID)
	inv.CallerName = strings.TrimSpace(inv.CallerName)
	inv.RoomName = strings.TrimSpace(inv.RoomName)
	if !inv.valid() {
		return incomingCallInvite{}, false
	}
	return inv, true
}

// presentIncomingCallInvite shows the incoming call dialog unless the invite
// was already handled, is being shown, or the app is already in that room's
// call. Mirrors Solian's AppWrapper.shouldSuppressInvite/dedupe window.
func (a *App) presentIncomingCallInvite(c *ui.Context, inv incomingCallInvite) {
	if !inv.valid() {
		return
	}
	key := inv.dedupeKey()
	now := time.Now()
	if c != nil {
		now = c.Now()
	}
	for k, until := range a.calls.inviteHandled {
		if !until.After(now) {
			delete(a.calls.inviteHandled, k)
		}
	}
	if _, handled := a.calls.inviteHandled[key]; handled {
		return
	}
	if a.calls.inviteActive == key || a.calls.inviteOpen.Peek() {
		return
	}
	if snap := a.calls.state.Peek(); snap != nil && snap.RoomID == inv.RoomID && snap.Error == "" &&
		(snap.HasJoined || snap.Phase == callConnecting || snap.Phase == callReconnecting) {
		return
	}
	cp := inv
	a.calls.inviteActive = key
	a.calls.invite.Set(&cp)
	a.calls.inviteOpen.Set(true)
}

func (a *App) finishCallInvite(accepted bool) {
	key := a.calls.inviteActive
	now := time.Now()
	if a.realtime.ctx != nil {
		now = a.realtime.ctx.Now()
	}
	if key != "" {
		ttl := 30 * time.Second
		if accepted {
			ttl = 2 * time.Minute
		}
		a.calls.inviteHandled[key] = now.Add(ttl)
	}
	a.calls.inviteActive = ""
	a.calls.inviteOpen.Set(false)
	a.calls.invite.Set(nil)
}

func (a *App) acceptIncomingCall(inv incomingCallInvite) {
	a.finishCallInvite(true)
	if err := a.calls.Join(inv.RoomID, callJoinDefaults); err != nil {
		if a.realtime.ctx != nil {
			showSnackbar(a.realtime.ctx, err.Error())
		}
		return
	}
	a.openChatCall(inv.RoomID)
}

// incomingCallInviteDialog is the in-app ringing sheet for call.invited
// packets: caller, room, Dismiss and Join.
func (a *App) incomingCallInviteDialog() {
	iui.Dialog(a.calls.inviteOpen, iui.DialogOptions{
		Title:      locales.ChatCallIncomingTitle(),
		CloseLabel: locales.Close(),
		MaxWidth:   380,
		OnClose:    func() { a.finishCallInvite(false) },
	}, func() {
		ui.Dynamic(func() {
			inv := a.calls.invite.Get()
			if inv == nil {
				return
			}
			ui.Column().Style(s.Of(
				s.Width(s.Fill), s.Padding(20, 20, 20, 20),
				s.Align(s.Center), s.Justify(s.Center), s.Gap(10),
			)).Children(func() {
				ring := ui.Box().Style(s.Of(
					s.Width(64), s.Height(64), s.Radius(iui.RadiusCapsule),
					s.Background(iui.PrimarySoft), s.Align(s.Center), s.Justify(s.Center),
				))
				ring.Children(func() {
					iui.GlyphIcon(icons.MaterialCall).Element(30).Style(s.Of(s.Width(30), s.Height(30), s.TextColor(iui.Primary)))
				})
				ui.Text(inv.callerLabel()).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(18), s.FontWeight(s.Bold),
					s.TextColor(iui.BaseContent), s.AlignSelf(s.Center),
				))
				ui.Text(locales.ChatCallIncomingBody(inv.callerLabel(), inv.roomLabel())).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(13), s.TextColor(iui.Dim),
					s.AlignSelf(s.Center),
				))
				ui.Row().Style(s.Of(
					s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center),
					s.Justify(s.Center), s.Gap(10), s.PaddingTop(8),
				)).Children(func() {
					iui.Button(locales.ChatCallDismiss(), iui.ButtonOptions{
						Size:    iui.SizeSmall,
						OnClick: func() { a.finishCallInvite(false) },
					})
					iui.ButtonPrimary(locales.ChatCallJoin(), iui.ButtonOptions{
						Size:    iui.SizeSmall,
						OnClick: func() { a.acceptIncomingCall(*inv) },
					})
				})
			})
		})
	})
}
