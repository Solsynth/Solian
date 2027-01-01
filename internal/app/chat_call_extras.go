package app

import (
	"context"
	"fmt"
	"maps"
	"strings"

	"solian/locales"

	"src.solsynth.dev/islandui/iuf/blueprints/iui"
	"src.solsynth.dev/islandui/iuf/icons"
	"src.solsynth.dev/islandui/iuf/plugins/screencapture"
	"src.solsynth.dev/islandui/iuf/plugins/webrtc"
	"src.solsynth.dev/islandui/iuf/screen"
	s "src.solsynth.dev/islandui/iuf/style"
	"src.solsynth.dev/islandui/iuf/ui"
)

// screenShareHooks lets tests supply deterministic display/window lists
// without touching OS screen capture APIs.
type screenShareHooks struct {
	displays func() []screen.Display
	windows  func(context.Context) ([]screencapture.Window, error)
	access   func() bool
	request  func() bool
}

func defaultScreenShareHooks() screenShareHooks {
	return screenShareHooks{
		displays: func() []screen.Display { return screen.Screen.Displays() },
		windows:  screencapture.Windows,
		access:   screencapture.Access,
		request:  screencapture.RequestAccess,
	}
}

func (v *chatCallView) screenHooks() screenShareHooks {
	if v.screenShareTestHooks != nil {
		return *v.screenShareTestHooks
	}
	return defaultScreenShareHooks()
}

func (v *chatCallView) openScreenSharePicker() {
	hooks := v.screenHooks()
	v.screenPickerErr.Set("")
	v.screenPickerQuery.Set("")
	v.screenPickerAccess.Set(hooks.access())
	v.screenPickerDisplays.Set(hooks.displays())
	v.screenPickerLoading.Set(true)
	v.screenPickerOpen.Set(true)

	go func() {
		wins, err := hooks.windows(v.ctx)
		v.c.Post(func() {
			if v.ctx.Err() != nil {
				return
			}
			v.screenPickerLoading.Set(false)
			if err != nil {
				v.screenPickerWindows.Set(nil)
				return
			}
			v.screenPickerWindows.Set(wins)
		})
	}()
}

func (v *chatCallView) startPickedScreenShare(displayID int64, windowID uint64) {
	cfg := webrtc.ScreenShareConfig{
		DisplayID:    displayID,
		WindowID:     windowID,
		FrameRate:    v.screenPickerFPS.Peek(),
		HideCursor:   v.screenPickerHideCursor.Peek(),
		IncludeAudio: v.screenPickerAudio.Peek(),
	}
	v.screenPickerOpen.Set(false)
	v.app.calls.StartScreenShare(cfg)
}

// screenSharePickerDialog lets the user choose a display or window plus FPS,
// cursor visibility and system audio before starting a LiveKit screen share.
func (v *chatCallView) screenSharePickerDialog() {
	iui.Dialog(v.screenPickerOpen, iui.DialogOptions{
		Title:      locales.ChatCallScreenShareOff(),
		CloseLabel: locales.Close(),
		MaxWidth:   500,
		Height:     540,
	}, func() {
		ui.Column().Style(s.Of(
			s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0),
			s.Padding(12, 16, 16, 16), s.Gap(10),
		)).Children(func() {
			// macOS Screen Recording permission banner when access is not granted.
			ui.Show(func() bool { return !v.screenPickerAccess.Get() }, func() {
				ui.Row().Style(s.Of(
					s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(10),
					s.Padding(10, 12), s.Radius(iui.RadiusControl),
					s.Background(iui.WarningTint), s.BorderWidth(1), s.BorderColor(iui.Warning.Alpha(0.45)),
				)).Children(func() {
					iui.GlyphIcon(icons.MaterialWarning).Element(18).Style(s.Of(s.Width(18), s.Height(18), s.TextColor(iui.Warning), s.NoShrink(true)))
					ui.Text("Screen recording permission is required to capture displays and windows.").Style(s.Of(
						s.Grow(1), s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.BaseContent),
					))
					iui.ButtonPrimary("Grant", iui.ButtonOptions{
						Size: iui.SizeXSmall,
						OnClick: func() {
							ok := v.screenHooks().request()
							v.screenPickerAccess.Set(ok)
						},
					})
				})
			})

			// Tab bar: Displays vs Windows.
			ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Width(s.Fill), s.Gap(6),
			)).Children(func() {
				ui.Dynamic(func() {
					tab := v.screenPickerTab.Get()
					tabBtn := func(idx int, label string) {
						active := tab == idx
						bg := iui.Base200
						fg := iui.Dim
						if active {
							bg = iui.PrimarySoft
							fg = iui.Primary
						}
						b := ui.ButtonBase().Label(label).Style(s.Of(
							s.Grow(1), s.Height(34), s.Radius(iui.RadiusControl),
							s.Align(s.Center), s.Justify(s.Center),
							s.Background(bg), s.TextColor(fg),
							s.Font(iui.FontSans), s.FontSize(13), s.FontWeight(s.Semibold),
							s.Hover(s.Background(iui.PillBg)), cardMotion,
						))
						b.OnClick(func() { v.screenPickerTab.Set(idx) })
						b.Children(func() { ui.Text(label) })
					}
					tabBtn(0, "Displays")
					tabBtn(1, "Windows")
				})
			})

			// Capture options: FPS selector + cursor & audio toggles.
			ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Width(s.Fill), s.Wrap(true),
				s.Align(s.Center), s.Gap(10),
				s.Padding(8, 10), s.Radius(iui.RadiusControl), s.Background(iui.CardBg),
			)).Children(func() {
				ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4))).Children(func() {
					ui.Dynamic(func() {
						cur := v.screenPickerFPS.Get()
						for _, fps := range []int{15, 30, 60} {
							f := fps
							active := cur == f
							bg := iui.Base200
							fg := iui.Dim
							if active {
								bg = iui.Primary
								fg = iui.PrimaryContent
							}
							b := ui.ButtonBase().Label(fmt.Sprintf("%d fps", f)).Style(s.Of(
								s.Padding(3, 8), s.Radius(iui.RadiusCapsule),
								s.Background(bg), s.TextColor(fg),
								s.Font(iui.FontSans), s.FontSize(11.5), s.FontWeight(s.Semibold),
								cardMotion,
							))
							b.OnClick(func() { v.screenPickerFPS.Set(f) })
							b.Children(func() { ui.Textf("%d fps", f) })
						}
					})
				})
				ui.Box().Style(s.Of(s.Grow(1)))
				ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6))).Children(func() {
					ui.Text("Audio").Style(s.Of(s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim)))
					iui.Switch(v.screenPickerAudio, iui.SwitchOptions{Label: "Include audio"})
				})
				ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6))).Children(func() {
					ui.Text("Hide cursor").Style(s.Of(s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim)))
					iui.Switch(v.screenPickerHideCursor, iui.SwitchOptions{Label: "Hide cursor"})
				})
			})

			// Source list.
			sv := iui.ScrollView(iui.ScrollOptions{Extent: 16, Color: iui.Base100}, func() {
				ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(6))).Children(func() {
					ui.Dynamic(func() {
						if v.screenPickerTab.Get() == 0 {
							displays := v.screenPickerDisplays.Get()
							if len(displays) == 0 {
								btn := ui.ButtonBase().Label("Primary Display").Style(s.Of(
									s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(10),
									s.Padding(12, 14), s.Radius(iui.RadiusControl), s.Background(iui.CardBg),
									s.Hover(s.Background(iui.CardBgHover)), cardMotion,
								))
								btn.OnClick(func() { v.startPickedScreenShare(0, 0) })
								btn.Children(func() {
									iui.GlyphIcon(icons.MaterialScreenShare).Element(20).Style(s.Of(s.Width(20), s.Height(20), s.TextColor(iui.Primary)))
									ui.Text("Primary Display").Style(s.Of(
										s.Grow(1), s.Font(iui.FontSans), s.FontSize(13.5), s.FontWeight(s.Semibold),
										s.TextColor(iui.BaseContent),
									))
								})
								return
							}
							for i, d := range displays {
								disp := d
								label := strings.TrimSpace(disp.Label)
								if label == "" {
									label = fmt.Sprintf("Display %d", i+1)
								}
								meta := fmt.Sprintf("%d × %d", disp.Bounds.Width, disp.Bounds.Height)
								if disp.Primary {
									meta += " · Primary"
								}
								row := ui.ButtonBase().Label(label).Style(s.Of(
									s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(12),
									s.Padding(10, 12), s.Radius(iui.RadiusControl), s.Background(iui.CardBg),
									s.Hover(s.Background(iui.CardBgHover)), cardMotion,
								))
								row.OnClick(func() { v.startPickedScreenShare(disp.ID, 0) })
								row.Children(func() {
									ui.Box().Style(s.Of(
										s.Width(36), s.Height(36), s.Radius(10), s.NoShrink(true),
										s.Background(iui.PrimarySoft), s.Align(s.Center), s.Justify(s.Center),
									)).Children(func() {
										iui.GlyphIcon(icons.MaterialScreenShare).Element(19).Style(s.Of(s.Width(19), s.Height(19), s.TextColor(iui.Primary)))
									})
									ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
										ui.Text(label).Style(s.Of(
											s.Font(iui.FontSans), s.FontSize(13.5), s.FontWeight(s.Semibold),
											s.TextColor(iui.BaseContent), s.SingleLine(true),
										))
										ui.Text(meta).Style(s.Of(
											s.Font(iui.FontSans), s.FontSize(11.5), s.TextColor(iui.Dim), s.SingleLine(true),
										))
									})
								})
							}
							return
						}

						// Windows tab.
						se := iui.SearchField(v.screenPickerQuery, iui.SearchOptions{
							Placeholder: "Filter windows...",
							Label:       "Filter windows",
							ClearLabel:  locales.ClearSearch(),
						})
						se.Style(s.Of(s.Width(s.Fill), s.MarginBottom(4)))

						if v.screenPickerLoading.Get() {
							iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonRows, Rows: 3})
							return
						}
						q := strings.ToLower(strings.TrimSpace(v.screenPickerQuery.Get()))
						wins := v.screenPickerWindows.Get()
						shown := 0
						for _, w := range wins {
							win := w
							title := strings.TrimSpace(win.Title)
							appName := strings.TrimSpace(win.App)
							if title == "" {
								title = appName
							}
							if title == "" {
								continue
							}
							if q != "" && !strings.Contains(strings.ToLower(title), q) && !strings.Contains(strings.ToLower(appName), q) {
								continue
							}
							shown++
							row := ui.ButtonBase().Label(title).Style(s.Of(
								s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(12),
								s.Padding(9, 12), s.Radius(iui.RadiusControl), s.Background(iui.CardBg),
								s.Hover(s.Background(iui.CardBgHover)), cardMotion,
							))
							row.OnClick(func() { v.startPickedScreenShare(0, win.ID) })
							row.Children(func() {
								ui.Box().Style(s.Of(
									s.Width(34), s.Height(34), s.Radius(10), s.NoShrink(true),
									s.Background(iui.Base200), s.Align(s.Center), s.Justify(s.Center),
								)).Children(func() {
									iui.GlyphIcon(icons.MaterialOpenInNew).Element(17).Style(s.Of(s.Width(17), s.Height(17), s.TextColor(iui.Dim)))
								})
								ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(1))).Children(func() {
									ui.Text(title).Style(s.Of(
										s.Font(iui.FontSans), s.FontSize(13), s.FontWeight(s.Semibold),
										s.TextColor(iui.BaseContent), s.SingleLine(true),
									))
									if appName != "" && appName != title {
										ui.Text(appName).Style(s.Of(
											s.Font(iui.FontSans), s.FontSize(11.5), s.TextColor(iui.Dim), s.SingleLine(true),
										))
									}
								})
							})
						}
						if shown == 0 {
							iui.EmptyState(iui.EmptyStateOptions{
								Icon:  iui.GlyphIcon(icons.MaterialScreenShare),
								Title: "No shareable windows found",
							})
						}
					})
				})
			})
			sv.Style(s.Of(s.Grow(1), s.Width(s.Fill), s.MinHeight(0)))
		})
	})
}

func (v *chatCallView) videoQuarterTurns(identity string) int {
	m := v.videoRotations.Get()
	if m == nil {
		return 0
	}
	return m[identity] % 4
}

func (v *chatCallView) rotateParticipantVideo(identity string) {
	next := maps.Clone(v.videoRotations.Peek())
	if next == nil {
		next = map[string]int{}
	}
	next[identity] = (next[identity] + 1) % 4
	v.videoRotations.Set(next)
}

func (v *chatCallView) resetParticipantVideoRotation(identity string) {
	next := maps.Clone(v.videoRotations.Peek())
	if next == nil {
		return
	}
	delete(next, identity)
	v.videoRotations.Set(next)
}

func callToolParticipants(snap *callSnapshot) []callParticipantSnapshot {
	if snap == nil {
		return nil
	}
	var out []callParticipantSnapshot
	for _, p := range snap.Participants {
		if p.IsTool {
			out = append(out, p)
		}
	}
	return out
}

// toolsDialog lists active tool participants in the call (matching Flutter's
// showToolParticipantsSheet).
func (v *chatCallView) toolsDialog() {
	iui.Dialog(v.toolsOpen, iui.DialogOptions{
		Title:      "Tools in call",
		CloseLabel: locales.Close(),
		MaxWidth:   420,
		Height:     420,
	}, func() {
		ui.Dynamic(func() {
			tools := callToolParticipants(v.app.calls.state.Get())
			if len(tools) == 0 {
				iui.EmptyState(iui.EmptyStateOptions{
					Icon:  iui.GlyphIcon(icons.MaterialTerminal),
					Title: "No tools in call",
				})
				return
			}
			sv := iui.ScrollView(iui.ScrollOptions{Extent: 16, Color: iui.Base100}, func() {
				ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(12, 14), s.Gap(8))).Children(func() {
					for _, p := range tools {
						row := ui.Row().Style(s.Of(
							s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(10),
							s.Padding(10, 12), s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
						))
						row.Children(func() {
							ui.Box().Style(s.Of(
								s.Width(36), s.Height(36), s.Radius(10), s.NoShrink(true),
								s.Background(iui.PrimarySoft), s.Align(s.Center), s.Justify(s.Center),
							)).Children(func() {
								iui.GlyphIcon(icons.MaterialTerminal).Element(18).Style(s.Of(s.Width(18), s.Height(18), s.TextColor(iui.Primary)))
							})
							ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
								ui.Text(p.Name).Style(s.Of(
									s.Font(iui.FontSans), s.FontSize(13.5), s.FontWeight(s.Semibold),
									s.TextColor(iui.BaseContent), s.SingleLine(true),
								))
								sub := p.Identity
								if p.ToolSlug != "" {
									sub = p.ToolSlug + " · " + p.Identity
								}
								ui.Text(sub).Style(s.Of(
									s.Font(iui.FontSans), s.FontSize(11.5), s.TextColor(iui.Dim), s.SingleLine(true),
								))
							})
							if p.Speaking {
								iui.GlyphIcon(icons.MaterialMusicNote).Element(16).Style(s.Of(s.Width(16), s.Height(16), s.TextColor(iui.Primary)))
							}
						})
					}
				})
			})
			sv.Style(s.Of(s.Grow(1), s.Width(s.Fill), s.MinHeight(0)))
		})
	})
}
