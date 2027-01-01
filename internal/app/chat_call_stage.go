package app

import (
	"fmt"
	"strings"
	"time"

	"solian/locales"

	"src.solsynth.dev/islandui/iuf"
	"src.solsynth.dev/islandui/iuf/blueprints/iui"
	"src.solsynth.dev/islandui/iuf/icons"
	"src.solsynth.dev/islandui/iuf/plugins/webrtc"
	s "src.solsynth.dev/islandui/iuf/style"
	"src.solsynth.dev/islandui/iuf/ui"
)

// callStage renders the active call surface matching Flutter's CallScreen:
// a single floating CallHeaderPill capsule at top, a compact CallStatusPill
// when reconnecting, the centered audio/video stage, and 52px circular
// CallControlsBar buttons sitting directly on the stage at bottom.
func (v *chatCallView) callStage(snap *callSnapshot) {
	_ = v.tick.Get()
	ui.Box().Style(s.Of(
		s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0), s.Background(iui.Base100),
	)).Children(func() {
		// Stage body + bottom controls column padded clear of the floating header pill.
		ui.Column().Style(s.Of(
			s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0), s.PaddingTop(76),
		)).Children(func() {
			if strings.TrimSpace(snap.Error) != "" {
				v.callErrorState(snap)
				return
			}
			v.callStageBody(snap)
			v.callControls(snap)
		})

		// Floating CallHeaderPill capsule (matches Flutter's CallHeaderPill).
		v.callHeaderPill(snap)

		// Transient CallStatusPill below the header when reconnecting.
		if snap.Phase == callReconnecting && strings.TrimSpace(snap.Error) == "" {
			ui.Box().Style(s.Of(
				s.Position(s.Absolute), s.Top(76), s.Left(16), s.Right(16), s.ZIndex(25),
				s.Align(s.Center),
			)).PassThrough(true).Children(func() {
				ui.Row().Style(s.Of(
					s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8),
					s.Padding(6, 14), s.Radius(iui.RadiusCapsule),
					s.Background(iui.FrameBg), s.BorderWidth(1), s.BorderColor(iui.LineSoft),
					floatMotion,
					s.Enter(s.Opacity(0), s.Y(-6)),
					s.Exit(s.Opacity(0), s.Y(-6)),
				)).Children(func() {
					iui.GlyphIcon(icons.MaterialWarning).Element(14).Style(s.Of(s.Width(14), s.Height(14), s.TextColor(iui.Warning)))
					ui.Text(callParticipantStatusLabel(snap)).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(12.5), s.FontWeight(s.Semibold),
						s.TextColor(iui.BaseContent), s.SingleLine(true),
					))
				})
			})
		}
	})
}

func (v *chatCallView) callHeaderPill(snap *callSnapshot) {
	title := strings.TrimSpace(snap.RoomTitle)
	if title == "" {
		title = locales.ChatCallTitle()
	}
	host := ui.Box().Style(s.Of(
		s.Position(s.Absolute), s.Top(14), s.Left(16), s.Right(16), s.ZIndex(30),
	)).PassThrough(true)
	host.Children(func() {
		ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Width(s.Fill), s.Height(52),
			s.Padding(0, 8, 0, 6), s.Gap(8), s.Align(s.Center),
			s.Radius(iui.RadiusCapsule), chatFloatSurface,
		)).Children(func() {
			back := ui.ButtonBase().Label(locales.Back()).Tooltip(locales.Back()).Style(s.Of(
				s.Width(36), s.Height(36), s.NoShrink(true), s.Radius(18),
				s.Align(s.Center), s.Justify(s.Center),
				s.Background(s.Transparent), s.TextColor(iui.BaseContent),
				s.Hover(s.Background(iui.PillBg)), headerMotion,
			))
			back.OnClick(v.app.popRoute)
			back.Children(func() {
				iui.GlyphIcon(icons.MaterialArrowBack).Element(20).Style(s.Of(s.Width(20), s.Height(20), s.TextColor(iui.BaseContent)))
			})

			ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(1))).Children(func() {
				ui.Text(title).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(14.5), s.FontWeight(s.Semibold),
					s.LineHeight(1.2), s.TextColor(iui.BaseContent), s.SingleLine(true),
				))
				ui.Dynamic(func() {
					statusText := callParticipantStatusLabel(snap)
					if snap.Phase == callConnected && snap.HasJoined && !snap.JoinedAt.IsZero() {
						statusText = formatCallDuration(v.c.Now().Sub(snap.JoinedAt))
					}
					ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(5))).Children(func() {
						ui.Text(statusText).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim), s.SingleLine(true),
						))
						if n := len(snap.Participants); n > 0 {
							ui.Text("·").Style(s.Of(s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Faint)))
							ui.Text(locales.ChatCallOngoingCount(n)).Style(s.Of(
								s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Faint), s.SingleLine(true),
							))
						}
					})
				})
			})

			pillAction := func(label string, icon iui.Icon, onClick func()) {
				btn := ui.ButtonBase().Label(label).Tooltip(label).
					TooltipPlacement(ui.Placement{Side: ui.SideBottom, Align: s.Center, Offset: 6}).
					Style(s.Of(
						s.Width(34), s.Height(34), s.NoShrink(true), s.Radius(17),
						s.Align(s.Center), s.Justify(s.Center),
						s.Background(s.Transparent), s.TextColor(iui.BaseContent),
						s.Hover(s.Background(iui.PillBg)), headerMotion,
					))
				btn.OnClick(onClick)
				btn.Children(func() {
					icon.Element(19).Style(s.Of(s.Width(19), s.Height(19), s.TextColor(iui.BaseContent)))
				})
			}

			viewLabel := locales.ChatCallStage()
			viewIcon := iui.GlyphIcon(icons.MaterialViewList)
			if snap.ViewMode == callViewStage {
				viewLabel = locales.ChatCallGrid()
				viewIcon = iui.GlyphIcon(icons.MaterialGridView)
			}
			pillAction(viewLabel, viewIcon, v.app.calls.ToggleViewMode)
			if tools := callToolParticipants(snap); len(tools) > 0 {
				pillAction("Tools in call", iui.GlyphIcon(icons.MaterialTerminal), func() {
					v.toolsOpen.Set(true)
				})
			}
			if overlayWindowsSupported {
				pillAction("Call overlay", iui.GlyphIcon(icons.MaterialOpenInNew), v.app.toggleCallOverlay)
			}
			pillAction(locales.ChatCallParticipants(), iui.GlyphIcon(icons.MaterialGroup), func() {
				v.participantsOpen.Set(true)
			})
			pillAction(locales.ChatCallInvite(), iui.GlyphIcon(icons.MaterialPersonAdd), v.openInvite)
		})
	})
}

func (v *chatCallView) callErrorState(snap *callSnapshot) {
	ui.Box().Style(s.Of(
		s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Align(s.Center), s.Justify(s.Center),
		s.Padding(24, 24, 24, 24),
	)).Children(func() {
		ui.Column().Style(s.Of(
			s.Width(s.Fill), s.MaxWidth(380), s.Align(s.Center), s.Justify(s.Center), s.Gap(12),
		)).Children(func() {
			iui.GlyphIcon(icons.MaterialError).Element(38).Style(s.Of(s.Width(38), s.Height(38), s.TextColor(iui.Error)))
			ui.Text(snap.Error).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(13.5), s.LineHeight(1.45),
				s.TextColor(iui.Dim), s.AlignSelf(s.Center),
			))
			ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Center), s.Gap(8),
			)).Children(func() {
				iui.ButtonPrimary(locales.Retry(), iui.ButtonOptions{
					Size:    iui.SizeSmall,
					OnClick: v.retry,
				})
				iui.Button(locales.ChatCallLeave(), iui.ButtonOptions{
					Size:    iui.SizeSmall,
					OnClick: v.leave,
				})
			})
		})
	})
}

func callVisibleParticipants(snap *callSnapshot) []callParticipantSnapshot {
	if snap == nil {
		return nil
	}
	out := make([]callParticipantSnapshot, 0, len(snap.Participants))
	for _, p := range snap.Participants {
		if p.IsTool {
			continue
		}
		out = append(out, p)
	}
	return out
}

func callParticipantHasVideo(snap *callSnapshot, p callParticipantSnapshot) bool {
	if p.VideoTrackSID == "" {
		return false
	}
	track, ok := snap.Tracks[p.VideoTrackSID]
	if !ok || track.Sink == nil || track.Muted {
		return false
	}
	return track.Kind == webrtc.TrackKindVideo
}

func (v *chatCallView) callStageBody(snap *callSnapshot) {
	visible := callVisibleParticipants(snap)
	body := ui.Box().Style(s.Of(
		s.Grow(1), s.Width(s.Fill), s.MinHeight(0),
		s.Padding(0, 16, 0, 16),
		s.Align(s.Center), s.Justify(s.Center),
	))
	body.Children(func() {
		switch {
		case snap.Phase == callConnecting && len(visible) == 0:
			ui.Column().Style(s.Of(s.Align(s.Center), s.Justify(s.Center), s.Gap(10))).Children(func() {
				iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonRows, Rows: 2})
				ui.Text(locales.ChatCallConnecting()).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(13), s.TextColor(iui.Dim),
				))
			})
		case len(visible) == 0:
			ui.Text(locales.ChatCallWaiting()).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(13.5), s.TextColor(iui.Dim),
			))
		default:
			hasVideo := false
			for _, p := range visible {
				if callParticipantHasVideo(snap, p) {
					hasVideo = true
					break
				}
			}
			if !hasVideo {
				v.audioLayout(snap, visible)
				return
			}
			if snap.ViewMode == callViewStage {
				v.stageLayout(snap, visible)
				return
			}
			v.gridLayout(snap, visible)
		}
	})
}

func (v *chatCallView) audioLayout(snap *callSnapshot, ps []callParticipantSnapshot) {
	ui.Box().Style(s.Of(s.Width(s.Fill), s.MaxWidth(760), s.Align(s.Center), s.Justify(s.Center))).Children(func() {
		ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Wrap(true), s.GapX(32), s.GapY(28),
			s.Align(s.Center), s.Justify(s.Center), s.Padding(8, 12, 8, 12),
		)).Children(func() {
			for _, p := range ps {
				v.audioParticipantTile(snap, p)
			}
		})
	})
}

func (v *chatCallView) audioParticipantTile(snap *callSnapshot, p callParticipantSnapshot) {
	const avatarSize float32 = 108
	col := ui.Column().Style(s.Of(
		s.Width(124), s.Align(s.Center), s.Gap(8),
	)).OnClick(func() { v.participantsOpen.Set(true) })
	col.Children(func() {
		stack := ui.ZStack().Style(s.Of(
			s.Width(avatarSize+16), s.Height(avatarSize+16), s.NoShrink(true),
			s.Align(s.Center), s.Justify(s.Center),
		))
		stack.Children(func() {
			if p.Speaking {
				ui.Box().Style(s.Of(
					s.Width(avatarSize+14), s.Height(avatarSize+14),
					s.Radius(iui.RadiusCapsule), s.Background(iui.Primary.Alpha(0.36)),
					ui.Animate(&ui.Transition{
						Animation: ui.Animation{Duration: 250 * time.Millisecond, Ease: iui.EaseOut},
						Opacity:   true,
						Pose:      true,
					}),
					s.Enter(s.Opacity(0), s.Scale(0.86)),
					s.Exit(s.Opacity(0), s.Scale(0.86)),
				))
			}
			av := ui.Box().Style(s.Of(s.Width(avatarSize), s.Height(avatarSize), s.Align(s.Center), s.Justify(s.Center)))
			av.Children(func() {
				remoteAvatar(p.Name, p.PictureURL, iui.AvatarOptions{Size: iui.AvatarLg, SizePx: avatarSize})
			})
			if p.Muted {
				ui.Box().Style(s.Of(
					s.Position(s.Absolute), s.Right(4), s.Bottom(4),
					s.Width(24), s.Height(24), s.Radius(12),
					s.Background(iui.Error), s.BorderWidth(2), s.BorderColor(iui.Base100),
					s.Align(s.Center), s.Justify(s.Center),
				)).Children(func() {
					iui.GlyphIcon(icons.MaterialMicOff).Element(14).Style(s.Of(s.Width(14), s.Height(14), s.TextColor(iui.ErrorContent)))
				})
			}
			if p.ScreenSharing {
				ui.Box().Style(s.Of(
					s.Position(s.Absolute), s.Left(4), s.Bottom(4),
					s.Width(24), s.Height(24), s.Radius(12),
					s.Background(iui.Primary), s.BorderWidth(2), s.BorderColor(iui.Base100),
					s.Align(s.Center), s.Justify(s.Center),
				)).Children(func() {
					iui.GlyphIcon(icons.MaterialScreenShare).Element(13).Style(s.Of(s.Width(13), s.Height(13), s.TextColor(iui.PrimaryContent)))
				})
			} else if p.CameraOn {
				ui.Box().Style(s.Of(
					s.Position(s.Absolute), s.Left(4), s.Bottom(4),
					s.Width(24), s.Height(24), s.Radius(12),
					s.Background(iui.Primary), s.BorderWidth(2), s.BorderColor(iui.Base100),
					s.Align(s.Center), s.Justify(s.Center),
				)).Children(func() {
					iui.GlyphIcon(icons.MaterialVideocam).Element(13).Style(s.Of(s.Width(13), s.Height(13), s.TextColor(iui.PrimaryContent)))
				})
			}
		})
		ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Center), s.Gap(4), s.MaxWidth(124),
		)).Children(func() {
			ui.Text(p.Name).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(13.5), s.FontWeight(s.Medium),
				s.TextColor(iui.BaseContent), s.SingleLine(true),
			))
			if p.IsLocal {
				v.app.chatDetailBadge(locales.You(), iui.Primary)
			}
		})
	})
}

func (v *chatCallView) gridLayout(snap *callSnapshot, ps []callParticipantSnapshot) {
	width := v.c.Size().Get().Width - 64
	if width < 240 {
		width = 240
	}
	cols := 1
	switch {
	case len(ps) <= 1:
		cols = 1
	case len(ps) <= 4:
		if width > 900 {
			cols = 2
		}
	case len(ps) <= 9:
		if width > 1200 {
			cols = 3
		} else {
			cols = 2
		}
	default:
		if width > 1400 {
			cols = 4
		} else {
			cols = 3
		}
	}
	const gap float32 = 10
	tileW := (width - gap*float32(cols-1)) / float32(cols)
	if tileW > 440 {
		tileW = 440
	}
	if tileW < 150 {
		tileW = 150
	}
	tileH := tileW * 9 / 16
	if tileH > 300 {
		tileH = 300
	}
	ui.Row().Style(s.Of(
		s.Direction(s.Horizontal), s.Wrap(true), s.Width(s.Fill),
		s.Gap(gap), s.Align(s.Center), s.Justify(s.Center),
	)).Children(func() {
		for _, p := range ps {
			v.videoTile(snap, p, tileW, tileH)
		}
	})
}

func (v *chatCallView) stageLayout(snap *callSnapshot, ps []callParticipantSnapshot) {
	if len(ps) == 0 {
		return
	}
	wanted := v.focusedIdentity.Get()
	focusedIdx := -1
	if wanted != "" {
		for i, p := range ps {
			if p.Identity == wanted {
				focusedIdx = i
				break
			}
		}
	}
	if focusedIdx < 0 {
		focusedIdx = 0
		for i, p := range ps {
			if p.Speaking {
				focusedIdx = i
				break
			}
		}
	}
	focused := ps[focusedIdx]
	rest := make([]callParticipantSnapshot, 0, len(ps)-1)
	rest = append(rest, ps[:focusedIdx]...)
	rest = append(rest, ps[focusedIdx+1:]...)

	width := v.c.Size().Get().Width - 64
	if width < 260 {
		width = 260
	}
	tileW := width * 0.86
	if tileW > 840 {
		tileW = 840
	}
	tileH := tileW * 9 / 16
	if tileH > 460 {
		tileH = 460
		tileW = tileH * 16 / 9
	}
	// Matches Flutter's CallStageView: horizontal thumbnail strip ABOVE the
	// large focused tile; clicking any thumbnail promotes it to the stage.
	ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0),
		s.Align(s.Center), s.Justify(s.Center), s.Gap(10),
	)).Children(func() {
		if len(rest) > 0 {
			ui.Box().Style(s.Of(s.Width(s.Fill), s.Height(104), s.NoShrink(true))).Children(func() {
				iui.HScroll(iui.HScrollOptions{
					Gap:      8,
					PaddingX: 4,
					PaddingY: 4,
					Extent:   16,
					Step:     240,
					Color:    iui.Base100,
					Content: func() {
						for _, p := range rest {
							part := p
							v.videoTileWithClick(snap, part, 160, 90, false, func() {
								v.focusedIdentity.Set(part.Identity)
							})
						}
					},
				})
			})
		}
		v.videoTileWithClick(snap, focused, tileW, tileH, true, func() {
			v.participantsOpen.Set(true)
		})
	})
}

func (v *chatCallView) videoTile(snap *callSnapshot, p callParticipantSnapshot, w, h float32) {
	v.videoTileWithClick(snap, p, w, h, false, func() {
		v.participantsOpen.Set(true)
	})
}

func (v *chatCallView) videoTileWithClick(snap *callSnapshot, p callParticipantSnapshot, w, h float32, forceLarge bool, onClick func()) {
	hasVideo := callParticipantHasVideo(snap, p)
	borderColor := iui.LineSoft
	borderW := float32(1)
	if p.Speaking {
		borderColor = iui.Primary
		borderW = 2.4
	}
	radius := float32(14)
	if forceLarge {
		radius = 18
	}
	tile := ui.Box().Style(s.Of(
		s.Width(w), s.Height(h), s.NoShrink(true), s.Radius(radius), s.Background(iui.CardBg),
		s.Overflow(s.Clip), s.BorderWidth(borderW), s.BorderColor(borderColor),
		chatGroupMotion,
	)).OnClick(onClick)
	tile.Children(func() {
		stack := ui.ZStack().Style(s.Of(s.Width(s.Fill), s.Height(s.Fill)))
		stack.Children(func() {
			if hasVideo {
				track := snap.Tracks[p.VideoTrackSID]
				if track.Sink != nil {
					turns := v.videoQuarterTurns(p.Identity)
					ui.Image(track.Sink.Bitmap()).Fit(ui.Cover).Style(s.Of(
						s.Width(s.Fill), s.Height(s.Fill),
						s.Rotate(float32(turns*90)),
					))
				}
				rotBtn := ui.ButtonBase().Label("Rotate video").Tooltip("Rotate video").Style(s.Of(
					s.Position(s.Absolute), s.Top(8), s.Right(8), s.ZIndex(2),
					s.Width(28), s.Height(28), s.Radius(14),
					s.Align(s.Center), s.Justify(s.Center),
					s.Background(s.RGBA(0, 0, 0, 0.58)), s.TextColor(s.Hex("#ffffff")),
					s.Hover(s.Background(s.RGBA(0, 0, 0, 0.78))),
					iui.ButtonMotion,
				))
				id := p.Identity
				rotBtn.OnClick(func() { v.rotateParticipantVideo(id) })
				rotBtn.Children(func() {
					iui.GlyphIcon(icons.MaterialRotateRight).Element(15).Style(s.Of(s.Width(15), s.Height(15), s.TextColor(s.Hex("#ffffff"))))
				})
			} else {
				avSize := w * 0.32
				if avSize > 84 {
					avSize = 84
				}
				if avSize < 38 {
					avSize = 38
				}
				av := ui.Box().Style(s.Of(s.Width(avSize), s.Height(avSize)))
				av.Children(func() {
					remoteAvatar(p.Name, p.PictureURL, iui.AvatarOptions{Size: iui.AvatarMd, SizePx: avSize})
				})
			}
			// Dark scrim caption bar matching Flutter's CallParticipantTile:
			// always readable over both light and dark video frames.
			bar := ui.Row().Style(s.Of(
				s.Position(s.Absolute), s.Left(8), s.Right(8), s.Bottom(8),
				s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6),
				s.Padding(4, 8), s.Radius(8), s.Background(s.RGBA(0, 0, 0, 0.62)),
			)).PassThrough(true)
			bar.Children(func() {
				ui.Text(p.Name).Style(s.Of(
					s.Grow(1), s.MinWidth(0),
					s.Font(iui.FontSans), s.FontSize(12), s.FontWeight(s.Semibold),
					s.TextColor(s.Hex("#ffffff")), s.SingleLine(true),
				))
				if p.ScreenSharing {
					iui.GlyphIcon(icons.MaterialScreenShare).Element(14).Style(s.Of(s.Width(14), s.Height(14), s.TextColor(iui.Primary), s.NoShrink(true)))
				} else if p.CameraOn && !hasVideo {
					iui.GlyphIcon(icons.MaterialVideocam).Element(14).Style(s.Of(s.Width(14), s.Height(14), s.TextColor(iui.Primary), s.NoShrink(true)))
				}
				if p.Muted {
					iui.GlyphIcon(icons.MaterialMicOff).Element(14).Style(s.Of(s.Width(14), s.Height(14), s.TextColor(s.Hex("#ff8a80")), s.NoShrink(true)))
				}
			})
		})
	})
}

func (v *chatCallView) callControlButton(label string, icon iui.Icon, bg, fg s.Color, disabled bool, onClick func()) ui.Element {
	btn := ui.ButtonBase().Label(label).Tooltip(label).
		TooltipPlacement(ui.Placement{Side: ui.SideTop, Align: s.Center, Offset: 8}).
		Style(s.Of(
			s.Width(52), s.Height(52), s.NoShrink(true), s.Radius(26),
			s.Align(s.Center), s.Justify(s.Center),
			s.Background(bg), s.TextColor(fg),
			s.Hover(s.Opacity(0.86)), s.Pressed(s.Opacity(0.72)),
			s.Disabled(s.Opacity(0.45)),
			headerMotion,
		))
	if disabled {
		btn.Disabled(true)
	}
	if !disabled && onClick != nil {
		btn.OnClick(onClick)
	}
	btn.Children(func() {
		icon.Element(22).Style(s.Of(s.Width(22), s.Height(22), s.TextColor(fg)))
	})
	return btn
}

// callControls matches Flutter's CallControlsBar: 52px circular buttons
// sitting directly on the stage in [Camera, ScreenShare, Mic, Leave] order,
// with soft tonal muted fills and solid error only on Leave.
func (v *chatCallView) callControls(snap *callSnapshot) {
	connected := snap.Phase == callConnected
	mutedBg := iui.Error.Alpha(0.16)
	bar := ui.Row().Style(s.Of(
		s.Direction(s.Horizontal), s.Width(s.Fill), s.NoShrink(true),
		s.Padding(12, 16, 20, 16), s.Align(s.Center), s.Justify(s.Center), s.Gap(12),
	))
	bar.Children(func() {
		camLabel := locales.ChatCallCameraOn()
		camIcon := iui.GlyphIcon(icons.MaterialVideocam)
		camBg, camFg := iui.CardBg, iui.BaseContent
		if !snap.CameraOn {
			camLabel = locales.ChatCallCameraOff()
			camIcon = iui.GlyphIcon(icons.MaterialVideocamOff)
			camBg, camFg = mutedBg, iui.Error
		}
		v.callControlButton(camLabel, camIcon, camBg, camFg, !connected, v.app.calls.ToggleCamera)

		screenLabel := locales.ChatCallScreenShareOff()
		screenBg, screenFg := iui.CardBg, iui.BaseContent
		if snap.ScreenOn {
			screenLabel = locales.ChatCallScreenShareOn()
			screenBg, screenFg = iui.Primary, iui.PrimaryContent
		}
		v.callControlButton(screenLabel, iui.GlyphIcon(icons.MaterialScreenShare), screenBg, screenFg, !connected, func() {
			if snap.ScreenOn {
				v.app.calls.StopScreenShare()
				return
			}
			if iuf.App.IsReady() || v.screenShareTestHooks != nil {
				v.openScreenSharePicker()
				return
			}
			v.app.calls.ToggleScreenShare()
		})

		micLabel := locales.ChatCallMicrophoneOn()
		micIcon := iui.GlyphIcon(icons.MaterialMic)
		micBg, micFg := iui.CardBg, iui.BaseContent
		if !snap.MicOn {
			micLabel = locales.ChatCallMicrophoneOff()
			micIcon = iui.GlyphIcon(icons.MaterialMicOff)
			micBg, micFg = mutedBg, iui.Error
		}
		v.callControlButton(micLabel, micIcon, micBg, micFg, !connected, v.app.calls.ToggleMicrophone)

		v.callControlButton(locales.ChatCallLeave(), iui.GlyphIcon(icons.MaterialCallEnd), iui.Error, iui.ErrorContent, false, v.leave)
	})
}

// participantDialog lists the live call's participants with moderator
// controls (mute/unmute/kick) for room admins.
func (v *chatCallView) participantDialog() {
	iui.Dialog(v.participantsOpen, iui.DialogOptions{
		Title:      locales.ChatCallParticipants(),
		CloseLabel: locales.Close(),
		MaxWidth:   460,
		Height:     520,
	}, func() {
		ui.Dynamic(func() {
			snap := v.app.calls.state.Get()
			if snap == nil || snap.RoomID != v.roomID || len(snap.Participants) == 0 {
				iui.EmptyState(iui.EmptyStateOptions{
					Icon: iui.GlyphIcon(icons.MaterialGroup),
					Body: locales.ChatCallWaiting(),
				})
				return
			}
			sv := iui.ScrollView(iui.ScrollOptions{Extent: 20, Color: iui.Base100}, func() {
				ui.Column().Style(s.Of(
					s.Width(s.Fill), s.Padding(12, 14, 14, 14), s.Gap(8),
				)).Children(func() {
					for _, p := range snap.Participants {
						p := p
						card := ui.Column().Style(s.Of(
							s.Width(s.Fill), s.Padding(10, 12), s.Gap(8),
							s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
						))
						card.Children(func() {
							row := ui.Row().Style(s.Of(
								s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(10),
							))
							row.Children(func() {
								av := ui.Box().Style(s.Of(s.Width(36), s.Height(36), s.NoShrink(true)))
								av.Children(func() {
									remoteAvatar(p.Name, p.PictureURL, iui.AvatarOptions{Size: iui.AvatarSm})
								})
								ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
									ui.Row().Style(s.Of(
										s.Direction(s.Horizontal), s.Wrap(true), s.Align(s.Center), s.Gap(6),
									)).Children(func() {
										ui.Text(p.Name).Style(s.Of(
											s.Font(iui.FontSans), s.FontSize(13.5), s.FontWeight(s.Semibold),
											s.TextColor(iui.BaseContent), s.SingleLine(true),
										))
										if p.IsLocal {
											v.app.chatDetailBadge(locales.You(), iui.Primary)
										}
										if p.IsHost {
											v.app.chatDetailBadge(locales.ChatCallHost(), iui.Secondary)
										}
										if p.Muted {
											v.app.chatDetailBadge(locales.ChatCallMutedBadge(), iui.Warning)
										}
										if p.ScreenSharing {
											v.app.chatDetailBadge(locales.ChatCallScreenSharingBadge(), iui.Primary)
										}
									})
									if p.Handle != "" {
										ui.Text(p.Handle).Style(s.Of(
											s.Font(iui.FontSans), s.FontSize(11.5), s.TextColor(iui.Dim), s.SingleLine(true),
										))
									} else if p.IsTool && p.ToolSlug != "" {
										ui.Text(p.ToolSlug).Style(s.Of(
											s.Font(iui.FontSans), s.FontSize(11.5), s.TextColor(iui.Dim), s.SingleLine(true),
										))
									}
								})
								if snap.IsAdmin && !p.IsLocal && p.AccountID != "" {
									muteLabel := locales.ChatCallMuteMember(p.Name)
									if p.Muted {
										muteLabel = locales.ChatCallUnmuteMember(p.Name)
									}
									iui.ButtonQuiet(muteLabel, iui.ButtonOptions{
										Size:    iui.SizeXSmall,
										OnClick: func() { v.toggleMuteP(p) },
									})
									iui.ButtonQuiet(locales.ChatCallKickMember(p.Name), iui.ButtonOptions{
										Size:    iui.SizeXSmall,
										OnClick: func() { v.kickP(p) },
									}).Style(s.Of(s.TextColor(iui.Error)))
								}
							})

							// Local volume & video rotation controls (matching Flutter's CallParticipantCard).
							if !p.IsLocal {
								vol := v.app.calls.ParticipantVolume(p.Identity)
								volSig := ui.NewSignal(vol)
								ui.Row().Style(s.Of(
									s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(8),
								)).Children(func() {
									muteBtn := ui.ButtonBase().Label("Mute track").Style(s.Of(
										s.Width(26), s.Height(26), s.Radius(13), s.NoShrink(true),
										s.Align(s.Center), s.Justify(s.Center),
										s.Background(iui.Base200), s.TextColor(iui.Dim),
										s.Hover(s.Background(iui.PillBg)),
										iui.ButtonMotion,
									))
									muteBtn.OnClick(func() {
										if volSig.Peek() <= 0.01 {
											volSig.Set(1.0)
											v.app.calls.SetParticipantVolume(p.Identity, 1.0)
										} else {
											volSig.Set(0)
											v.app.calls.SetParticipantVolume(p.Identity, 0)
										}
									})
									muteBtn.Children(func() {
										iui.GlyphIcon(icons.MaterialMusicNote).Element(14).Style(s.Of(s.Width(14), s.Height(14)))
									})
									sl := ui.Slider(volSig, 0, 2).Step(0.05).OnChange(func() {
										v.app.calls.SetParticipantVolume(p.Identity, volSig.Peek())
									})
									sl.Style(s.Of(s.Grow(1)))
									ui.Text(func() string {
										return fmt.Sprintf("%d%%", int(volSig.Get()*100+0.5))
									}).Style(s.Of(
										s.Width(38), s.TextAlign(s.End), s.NoShrink(true),
										s.Font(iui.FontSans), s.FontSize(11.5), s.FontWeight(s.Semibold),
										s.TextColor(iui.Dim),
									))
								})
							}

							if callParticipantHasVideo(snap, p) {
								turns := v.videoQuarterTurns(p.Identity)
								rotLabel := "Rotate 90°"
								if turns != 0 {
									rotLabel = fmt.Sprintf("Rotate (%d°)", turns*90)
								}
								ui.Row().Style(s.Of(
									s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8),
								)).Children(func() {
									iui.Button(rotLabel, iui.ButtonOptions{
										Size:    iui.SizeXSmall,
										OnClick: func() { v.rotateParticipantVideo(p.Identity) },
									})
									if turns != 0 {
										iui.ButtonQuiet("Reset", iui.ButtonOptions{
											Size:    iui.SizeXSmall,
											OnClick: func() { v.resetParticipantVideoRotation(p.Identity) },
										})
									}
								})
							}
						})
					}
				})
			})
			sv.Style(s.Of(s.Grow(1), s.MinHeight(0)))
		})
	})
}
