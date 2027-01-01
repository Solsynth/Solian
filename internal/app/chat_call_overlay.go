package app

import (
	"strings"
	"time"

	"solian/locales"

	"src.solsynth.dev/islandui/iuf/blueprints/iui"
	"src.solsynth.dev/islandui/iuf/icons"
	s "src.solsynth.dev/islandui/iuf/style"
	"src.solsynth.dev/islandui/iuf/ui"
)

const (
	callOverlayWindowWidth  = 280
	callOverlayWindowHeight = 340
)

// toggleCallOverlay opens or closes the frameless, always-on-top desktop call
// overlay window (matching Flutter's CallOverlayWindowController).
func (a *App) toggleCallOverlay() {
	if a.calls.overlayOpen.Peek() {
		a.closeCallOverlay()
		return
	}
	snap := a.calls.state.Peek()
	if snap == nil || !snap.Active() {
		return
	}
	if a.calls.overlayWin == nil {
		a.calls.overlayWin = a.newOverlayWindow(overlayWindowOptions{
			Title:   locales.ChatCallTitle(),
			Width:   callOverlayWindowWidth,
			Height:  callOverlayWindowHeight,
			Anchor:  overlayAnchorTop,
			Margin:  16,
			Showing: a.calls.overlayOpen,
			Content: func(ow *overlayWindow) {
				a.callOverlayWindowContent(ow)
			},
		})
	}
	if a.calls.overlayWin != nil {
		a.calls.overlayWin.show()
	} else {
		a.calls.overlayOpen.Set(true)
	}
}

func (a *App) closeCallOverlay() {
	if a.calls.overlayWin != nil {
		a.calls.overlayWin.hide()
	}
	if a.calls.overlayOpen.Peek() {
		a.calls.overlayOpen.Set(false)
	}
}

// callOverlayWindowContent renders Flutter's CallOverlayWindowApp:
// transparent at rest with only floating speaker avatars + dark-scrim name
// pills (ideal for screen recording/streaming), and revealing a rounded frame
// with room title, duration and quick controls on hover.
func (a *App) callOverlayWindowContent(ow *overlayWindow) {
	c := ui.Current()
	hit := &overlayHitArea{ow: ow}
	hovered := ui.NewSignal(false)
	var cardEl ui.Element

	ui.AfterFrame(func() {
		if ow == nil || !a.calls.overlayOpen.Peek() {
			return
		}
		if cardEl.Valid() {
			hit.update(cardEl.Bounds())
		}
	})

	ui.Box().Style(s.Of(
		s.Width(s.Fill), s.Height(s.Fill), s.Padding(8),
		s.Align(s.Start), s.Justify(s.Start),
	)).Children(func() {
		ui.Dynamic(func() {
			snap := a.calls.state.Get()
			if snap == nil || !snap.Active() {
				c.Post(a.closeCallOverlay)
				return
			}
			visible := callVisibleParticipants(snap)
			title := strings.TrimSpace(snap.RoomTitle)
			if title == "" {
				title = locales.ChatCallTitle()
			}
			isHover := hovered.Get()

			cardBg := s.Transparent
			cardBorder := s.Transparent
			if isHover {
				cardBg = iui.FrameBg.Alpha(0.94)
				cardBorder = iui.LineSoft
			}

			card := ui.Column().Style(s.Of(
				s.Width(s.Fill), s.Radius(iui.RadiusCard), s.Padding(10), s.Gap(8),
				s.Background(cardBg), s.BorderWidth(1), s.BorderColor(cardBorder),
				chatGroupMotion,
			))
			cardEl = card
			card.OnHover(func(in bool) { hovered.Set(in) })
			card.Children(func() {
				// Hover header: room title + live duration + close overlay button.
				ui.Show(hovered.Get, func() {
					ui.Row().Style(s.Of(
						s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(6),
						floatMotion,
						s.Enter(s.Opacity(0), s.Y(-4)),
						s.Exit(s.Opacity(0), s.Y(-4)),
					)).Children(func() {
						ui.Box().Style(s.Of(s.Width(7), s.Height(7), s.Radius(3.5), s.Background(iui.Online), s.NoShrink(true)))
						ui.Text(title).Style(s.Of(
							s.Grow(1), s.MinWidth(0), s.Font(iui.FontSans), s.FontSize(12.5),
							s.FontWeight(s.Semibold), s.TextColor(iui.BaseContent), s.SingleLine(true),
						))
						if snap.Phase == callConnected && !snap.JoinedAt.IsZero() {
							ui.Text(formatCallDuration(c.Now().Sub(snap.JoinedAt))).Style(s.Of(
								s.Font(iui.FontSans), s.FontSize(11), s.TextColor(iui.Dim), s.NoShrink(true),
							))
						}
						closeBtn := ui.ButtonBase().Label(locales.Close()).Style(s.Of(
							s.Width(24), s.Height(24), s.Radius(12), s.NoShrink(true),
							s.Align(s.Center), s.Justify(s.Center),
							s.Background(s.Transparent), s.TextColor(iui.Dim),
							s.Hover(s.Background(iui.PillBg)),
							iui.ButtonMotion,
						))
						closeBtn.OnClick(a.closeCallOverlay)
						closeBtn.Children(func() {
							iui.GlyphIcon(icons.MaterialClose).Element(14).Style(s.Of(s.Width(14), s.Height(14)))
						})
					})
				})

				// Floating participant rows: avatar with speaking ring + dark-scrim name pill.
				ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(6))).Children(func() {
					limit := min(len(visible), 6)
					for _, p := range visible[:limit] {
						ui.Row().Style(s.Of(
							s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8),
						)).Children(func() {
							ringColor := s.Transparent
							if p.Speaking {
								ringColor = iui.Primary
							}
							ui.Box().Style(s.Of(
								s.Width(36), s.Height(36), s.Radius(18), s.NoShrink(true),
								s.Align(s.Center), s.Justify(s.Center),
								s.BorderWidth(2), s.BorderColor(ringColor),
								ui.Animate(&ui.Transition{
									Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: iui.EaseOut},
									Colors:    true,
								}),
							)).Children(func() {
								dashCircleAvatar(p.Name, p.PictureURL, 30)
							})
							ui.Row().Style(s.Of(
								s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(5),
								s.Padding(4, 10), s.Radius(iui.RadiusCapsule),
								s.Background(s.RGBA(20, 20, 24, 0.78)),
							)).Children(func() {
								ui.Text(p.Name).Style(s.Of(
									s.Font(iui.FontSans), s.FontSize(12), s.FontWeight(s.Semibold),
									s.TextColor(s.Hex("#ffffff")), s.SingleLine(true),
								))
								if p.Muted {
									iui.GlyphIcon(icons.MaterialMicOff).Element(12).Style(s.Of(s.Width(12), s.Height(12), s.TextColor(s.Hex("#ff8a80"))))
								}
							})
						})
					}
				})

				// Hover footer: quick mic, open call, and leave controls.
				ui.Show(hovered.Get, func() {
					ui.Row().Style(s.Of(
						s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center),
						s.Justify(s.Center), s.Gap(8), s.PaddingTop(4),
						floatMotion,
						s.Enter(s.Opacity(0), s.Y(4)),
						s.Exit(s.Opacity(0), s.Y(4)),
					)).Children(func() {
						micLabel := locales.ChatCallMicrophoneOn()
						micIcon := iui.GlyphIcon(icons.MaterialMic)
						micBg, micFg := iui.Base200, iui.BaseContent
						if !snap.MicOn {
							micLabel = locales.ChatCallMicrophoneOff()
							micIcon = iui.GlyphIcon(icons.MaterialMicOff)
							micBg, micFg = iui.Error.Alpha(0.16), iui.Error
						}
						a.chatCallDockButtonSize(micLabel, micIcon, micBg, micFg, 32, 16, snap.Phase == callConnected, a.calls.ToggleMicrophone)
						a.chatCallDockButtonSize(locales.ChatCallReturn(), iui.GlyphIcon(icons.MaterialOpenInNew), iui.Base200, iui.BaseContent, 32, 16, true, func() {
							a.closeCallOverlay()
							a.openChatCall(snap.RoomID)
						})
						a.chatCallDockButtonSize(locales.ChatCallLeave(), iui.GlyphIcon(icons.MaterialCallEnd), iui.Error, iui.ErrorContent, 32, 16, true, func() {
							a.closeCallOverlay()
							a.calls.Leave(true)
						})
					})
				})
			})
		})
	})
}
