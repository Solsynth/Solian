package app

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"solian/assets"
	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf/blueprints/iui"
	"src.solsynth.dev/islandui/iuf/icons"
	s "src.solsynth.dev/islandui/iuf/style"
	"src.solsynth.dev/islandui/iuf/ui"
)

type dashCardMeta struct {
	id   string
	name func() string
	icon iui.Icon
}

var dashCardCatalog = []dashCardMeta{
	{"checkIn", locales.DashCardCheckIn, iui.FilledGlyphIcon(icons.MaterialCheckCircle)},
	{"weather", locales.DashCardWeather, iui.GlyphIcon(icons.MaterialPartlyCloudyDay)},
	{"fortuneCard", locales.DashCardFortune, iui.GlyphIcon(icons.MaterialLightbulb)},
	{"postFeatured", locales.DashCardFeaturedPosts, iui.GlyphIcon(icons.MaterialHighlight)},
	{"friendsOverview", locales.DashCardFriends, iui.GlyphIcon(icons.MaterialGroup)},
	{"notifications", locales.DashCardNotifications, iui.GlyphIcon(icons.MaterialNotifications)},
	{"chatList", locales.DashCardChats, iui.GlyphIcon(icons.MaterialChat)},
	{"fortuneGraph", locales.DashCardFortuneGraph, iui.GlyphIcon(icons.MaterialTempleBuddhist)},
}

func dashCardMetaByID(id string) dashCardMeta {
	for _, m := range dashCardCatalog {
		if m.id == id {
			return m
		}
	}
	return dashCardMeta{id: id, name: func() string { return id }, icon: iui.GlyphIcon(icons.MaterialQuestionMark)}
}

// ---------------------------------------------------------------------------
// 1. DashboardCustomizationSheet
// ---------------------------------------------------------------------------

func (a *App) dashboardCustomizeModal(st *dashboardState) {
	initial := st.config.Peek()
	tab := ui.NewSignal(1) // 0=Mobile, 1=Desktop
	mobileLayouts := ui.NewSignalFunc(slices.Clone(resolveDashboardCardLayouts(initial.VerticalLayouts)), nil)
	desktopLayouts := ui.NewSignalFunc(slices.Clone(resolveDashboardCardLayouts(initial.HorizontalLayouts)), nil)
	showClock := ui.NewSignal(initial.ShowClockAndCountdown)

	// Re-sync draft state whenever the dialog opens.
	ui.Effect(func() {
		if st.customizeOpen.Get() {
			cur := st.config.Peek()
			mobileLayouts.Set(slices.Clone(resolveDashboardCardLayouts(cur.VerticalLayouts)))
			desktopLayouts.Set(slices.Clone(resolveDashboardCardLayouts(cur.HorizontalLayouts)))
			showClock.Set(cur.ShowClockAndCountdown)
		}
	})

	save := func() {
		cur := st.config.Peek()
		next := DashboardConfig{
			VerticalLayouts:         slices.Clone(mobileLayouts.Peek()),
			HorizontalLayouts:       slices.Clone(desktopLayouts.Peek()),
			ShowClockAndCountdown:   showClock.Peek(),
			CountdownIncludeNotable: cur.CountdownIncludeNotable,
		}
		st.config.Set(next)
		a.saveDashboardConfig(next)
		st.customizeOpen.Set(false)
	}

	iui.Dialog(st.customizeOpen, iui.DialogOptions{
		Title:      locales.DashCustomizeTitle(),
		CloseLabel: locales.Close(),
		MaxWidth:   520,
		Height:     640,
		Trailing: func() {
			iui.ButtonPrimary(locales.DashSave(), iui.ButtonOptions{
				Size:    iui.SizeSmall,
				OnClick: save,
			})
		},
	}, func() {
		ui.Dynamic(func() {
			activeTab := tab.Get()
			curSig := desktopLayouts
			heading := locales.DashLayoutDesktop()
			if activeTab == 0 {
				curSig = mobileLayouts
				heading = locales.DashLayoutMobile()
			}
			cur := curSig.Get()

			ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(16, 20, 24, 20), s.Gap(16))).Children(func() {
				// Mobile / Desktop segmented switcher.
				ui.Row().Style(s.Of(
					s.Direction(s.Horizontal), s.Width(s.Fill), s.Padding(4),
					s.Radius(iui.RadiusCapsule), s.Background(iui.CardBg), s.Gap(4),
				)).Children(func() {
					for i, label := range []string{locales.DashTabMobile(), locales.DashTabDesktop()} {
						idx := i
						selected := activeTab == idx
						bg := s.Transparent
						fg := iui.Dim
						if selected {
							bg = iui.RailActiveBg
							fg = iui.RailActiveInk
						}
						tBtn := ui.ButtonBase().Label(label).Style(s.Of(
							s.Grow(1), s.Height(34), s.Radius(iui.RadiusCapsule),
							s.Align(s.Center), s.Justify(s.Center),
							s.Background(bg),
						))
						tBtn.OnClick(func() { tab.Set(idx) })
						tBtn.Children(func() {
							ui.Text(label).Style(s.Of(
								s.Font(iui.FontSans), s.FontSize(13), s.FontWeight(s.Semibold),
								s.TextColor(fg),
							))
						})
					}
				})

				ui.Text(heading).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(14), s.FontWeight(s.Bold), s.TextColor(iui.BaseContent),
				))

				// Active cards with move-up / move-down / remove controls.
				ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(6))).Children(func() {
					for i, id := range cur {
						idx := i
						cardID := id
						meta := dashCardMetaByID(cardID)
						ui.Row().Style(s.Of(
							s.Direction(s.Horizontal), s.Width(s.Fill),
							s.Padding(10, 12), s.Radius(14), s.Background(iui.CardBg),
							s.Align(s.Center), s.Gap(10),
						)).Children(func() {
							meta.icon.Element(18).Style(s.Of(s.Width(18), s.Height(18), s.TextColor(iui.Primary), s.NoShrink(true)))
							ui.Box().Style(s.Of(s.Grow(1), s.MinWidth(0))).Children(func() {
								ui.Text(meta.name()).Style(s.Of(
									s.Font(iui.FontSans), s.FontSize(13.5), s.FontWeight(s.Medium),
									s.TextColor(iui.BaseContent), s.SingleLine(true),
								))
							})
							// Move up.
							upBtn := ui.ButtonBase().Disabled(idx == 0).Style(s.Of(
								s.Width(28), s.Height(28), s.Radius(14),
								s.Align(s.Center), s.Justify(s.Center), s.Hover(s.Background(iui.PillBg)), iui.ButtonMotion,
							))
							upBtn.OnClick(func() {
								if idx > 0 {
									next := slices.Clone(cur)
									next[idx-1], next[idx] = next[idx], next[idx-1]
									curSig.Set(next)
								}
							})
							upBtn.Children(func() {
								iui.GlyphIcon(icons.MaterialArrowUpward).Element(16).Style(s.Of(s.Width(16), s.Height(16), s.TextColor(iui.Dim)))
							})
							// Move down.
							dnBtn := ui.ButtonBase().Disabled(idx == len(cur)-1).Style(s.Of(
								s.Width(28), s.Height(28), s.Radius(14),
								s.Align(s.Center), s.Justify(s.Center), s.Hover(s.Background(iui.PillBg)), iui.ButtonMotion,
							))
							dnBtn.OnClick(func() {
								if idx < len(cur)-1 {
									next := slices.Clone(cur)
									next[idx+1], next[idx] = next[idx], next[idx+1]
									curSig.Set(next)
								}
							})
							dnBtn.Children(func() {
								iui.GlyphIcon(icons.MaterialArrowDownward).Element(16).Style(s.Of(s.Width(16), s.Height(16), s.TextColor(iui.Dim)))
							})
							// Remove.
							rmBtn := ui.ButtonBase().Label(locales.Close()).Style(s.Of(
								s.Width(28), s.Height(28), s.Radius(14),
								s.Align(s.Center), s.Justify(s.Center), s.Hover(s.Background(iui.ErrorSoft)), iui.ButtonMotion,
							))
							rmBtn.OnClick(func() {
								next := make([]string, 0, len(cur)-1)
								for _, x := range cur {
									if x != cardID {
										next = append(next, x)
									}
								}
								curSig.Set(next)
							})
							rmBtn.Children(func() {
								iui.GlyphIcon(icons.MaterialClose).Element(16).Style(s.Of(s.Width(16), s.Height(16), s.TextColor(iui.Error)))
							})
						})
					}
				})

				// Available cards to add back.
				var available []dashCardMeta
				for _, m := range dashCardCatalog {
					if !slices.Contains(cur, m.id) {
						available = append(available, m)
					}
				}
				if len(available) > 0 {
					ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(8))).Children(func() {
						ui.Text(locales.DashAvailableCards()).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(12.5), s.FontWeight(s.Bold), s.TextColor(iui.Dim),
						))
						ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Wrap(true), s.Gap(8))).Children(func() {
							for _, m := range available {
								meta := m
								chip := ui.ButtonBase().Label(meta.name()).Style(s.Of(
									s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6),
									s.Padding(6, 12), s.Radius(iui.RadiusCapsule),
									s.Background(iui.CardBg), s.Hover(s.Background(iui.PillBg)),
								))
								chip.OnClick(func() {
									curSig.Set(append(slices.Clone(cur), meta.id))
								})
								chip.Children(func() {
									meta.icon.Element(15).Style(s.Of(s.Width(15), s.Height(15), s.TextColor(iui.Primary)))
									ui.Text(meta.name()).Style(s.Of(
										s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.BaseContent),
									))
								})
							}
						})
					})
				}

				// Display settings.
				ui.Box().Style(s.Of(s.Width(s.Fill), s.Height(1), s.Background(iui.LineSoft)))
				ui.Column().Style(s.Of(s.Width(s.Fill), s.PaddingTop(4), s.Gap(8))).Children(func() {
					ui.Text(locales.DashDisplaySettings()).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(14), s.FontWeight(s.Bold), s.TextColor(iui.BaseContent),
					))
					checked := showClock.Get()
					toggleBtn := ui.ButtonBase().Label(locales.DashShowClockAndCountdown()).Style(s.Of(
						s.Direction(s.Horizontal), s.Width(s.Fill), s.Padding(10, 12),
						s.Radius(12), s.Background(iui.CardBg), s.Align(s.Center), s.Justify(s.SpaceBetween),
						s.Hover(s.Background(iui.CardBgHover)),
					))
					toggleBtn.OnClick(func() { showClock.Set(!checked) })
					toggleBtn.Children(func() {
						ui.Text(locales.DashShowClockAndCountdown()).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(13.5), s.TextColor(iui.BaseContent),
						))
						boxBg := iui.Base300
						if checked {
							boxBg = iui.Primary
						}
						ui.Box().Style(s.Of(
							s.Width(20), s.Height(20), s.Radius(6), s.Background(boxBg),
							s.Align(s.Center), s.Justify(s.Center),
						)).Children(func() {
							if checked {
								iui.GlyphIcon(icons.MaterialCheck).Element(14).Style(s.Of(s.Width(14), s.Height(14), s.TextColor(iui.PrimaryContent)))
							}
						})
					})
				})

				// Reset to defaults.
				resetBtn := ui.ButtonBase().Label(locales.DashResetToDefaults()).Style(s.Of(
					s.Direction(s.Horizontal), s.Width(s.Fill), s.Padding(12, 14),
					s.Radius(14), s.Background(iui.CardBg), s.Align(s.Center), s.Gap(12),
					s.Hover(s.Background(iui.CardBgHover)),
				))
				resetBtn.OnClick(func() {
					def := defaultDashboardConfig()
					mobileLayouts.Set(slices.Clone(def.VerticalLayouts))
					desktopLayouts.Set(slices.Clone(def.HorizontalLayouts))
					showClock.Set(def.ShowClockAndCountdown)
				})
				resetBtn.Children(func() {
					iui.GlyphIcon(icons.MaterialRestore).Element(20).Style(s.Of(s.Width(20), s.Height(20), s.TextColor(iui.Primary)))
					ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
						ui.Text(locales.DashResetToDefaults()).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(13.5), s.FontWeight(s.Semibold), s.TextColor(iui.BaseContent),
						))
						ui.Text(locales.DashResetToDefaultsSubtitle()).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim),
						))
					})
					iui.GlyphIcon(icons.MaterialChevronRight).Element(18).Style(s.Of(s.Width(18), s.Height(18), s.TextColor(iui.Dim)))
				})
			})
		})
	})
}

// ---------------------------------------------------------------------------
// 2. WeatherDetailSheet
// ---------------------------------------------------------------------------

func (a *App) dashboardWeatherDetailModal(st *dashboardState) {
	iui.Dialog(st.weatherDetailOpen, iui.DialogOptions{
		Title:      locales.WeatherDetails(),
		CloseLabel: locales.Close(),
		MaxWidth:   520,
		Height:     560,
		Trailing: func() {
			refBtn := ui.ButtonBase().Label(locales.WeatherRefresh()).Style(s.Of(
				s.Width(32), s.Height(32), s.Radius(16),
				s.Align(s.Center), s.Justify(s.Center), s.Hover(s.Background(iui.PillBg)), iui.ButtonMotion,
			))
			refBtn.OnClick(st.fetchWeather)
			refBtn.Children(func() {
				iui.GlyphIcon(icons.MaterialRefresh).Element(18).Style(s.Of(s.Width(18), s.Height(18), s.TextColor(iui.Dim)))
			})
		},
	}, func() {
		ui.Dynamic(func() {
			snap := st.weather.Get()
			if snap == nil {
				ui.Box().Style(s.Of(s.Padding(24))).Children(func() {
					ui.Text(locales.WeatherLoadFailed()).Style(s.Of(s.Font(iui.FontSans), s.FontSize(14), s.TextColor(iui.Dim)))
				})
				return
			}
			info := weatherCodeInfo(snap.WeatherCode, snap.IsDay)
			ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(20), s.Gap(16))).Children(func() {
				ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(16))).Children(func() {
					info.icon.Element(56).Style(s.Of(s.Width(56), s.Height(56), s.TextColor(info.color)))
					ui.Column().Style(s.Of(s.Gap(2))).Children(func() {
						ui.Text(fmt.Sprintf("%d°", int(math.Round(snap.Temperature)))).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(40), s.FontWeight(s.Bold), s.LineHeight(1.05), s.TextColor(iui.BaseContent),
						))
						ui.Text(info.label).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(15), s.FontWeight(s.Medium), s.TextColor(iui.Dim),
						))
						ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4))).Children(func() {
							iui.GlyphIcon(icons.MaterialLocationOn).Element(14).Style(s.Of(s.Width(14), s.Height(14), s.TextColor(iui.Dim)))
							ui.Text(snap.LocationLabel).Style(s.Of(s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.Dim)))
						})
					})
				})

				if len(snap.Daily) > 0 {
					ui.Column().Style(s.Of(s.Width(s.Fill), s.Radius(16), s.Background(iui.CardBg), s.Padding(12, 16), s.Gap(8))).Children(func() {
						for _, d := range snap.Daily {
							di := weatherCodeInfo(d.WeatherCode, true)
							ui.Row().Style(s.Of(
								s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(12),
							)).Children(func() {
								ui.Text(d.Date.Format("01/02 Mon")).Style(s.Of(
									s.Font(iui.FontSans), s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(iui.BaseContent), s.Width(86),
								))
								ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), s.Grow(1))).Children(func() {
									di.icon.Element(18).Style(s.Of(s.Width(18), s.Height(18), s.TextColor(di.color)))
									ui.Text(di.label).Style(s.Of(s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.Dim)))
								})
								ui.Text(fmt.Sprintf("%d° / %d°", int(math.Round(d.TempMax)), int(math.Round(d.TempMin)))).Style(s.Of(
									s.Font(iui.FontMono), s.FontSize(12.5), s.FontWeight(s.Semibold), s.TextColor(iui.BaseContent),
								))
							})
						}
					})
				}

				ui.Box().Style(s.Of(s.Width(s.Fill), s.Align(s.Center), s.PaddingTop(4))).Children(func() {
					ui.Text(locales.WeatherDataBy()).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(11.5), s.TextColor(iui.Faint),
					))
				})
			})
		})
	})
}

// ---------------------------------------------------------------------------
// 3. FriendsOverviewSheet
// ---------------------------------------------------------------------------

func (a *App) dashboardFriendsModal(st *dashboardState) {
	iui.Dialog(st.friendsSheetOpen, iui.DialogOptions{
		Title:      locales.OnlineFriends(),
		CloseLabel: locales.Close(),
		MaxWidth:   480,
		Height:     560,
	}, func() {
		ui.Dynamic(func() {
			all := st.friends.Get()
			onlineCount := 0
			activeCount := 0
			for _, f := range all {
				if f.ShowsOnlinePresence() {
					onlineCount++
				}
				if len(f.Activities) > 0 {
					activeCount++
				}
			}
			ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(16, 20, 24, 20), s.Gap(12))).Children(func() {
				ui.Row().Style(s.Of(
					s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(12),
				)).Children(func() {
					ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Gap(12))).Children(func() {
						ui.Text(locales.FriendsSheetOnline(strconv.Itoa(onlineCount))).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(iui.Primary),
						))
						ui.Text(locales.FriendsSheetActive(strconv.Itoa(activeCount))).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(13), s.TextColor(iui.Dim),
						))
					})
					ui.Text(locales.FriendsSheetTotal(strconv.Itoa(len(all)))).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(13), s.TextColor(iui.Dim),
					))
				})

				for _, friend := range all {
					f := friend
					name := f.Account.DisplayName()
					if name == "" {
						name = f.Account.Name
					}
					picURL := network.AccountPictureURL(a.session.server, &f.Account)
					row := ui.ButtonBase().Label(name).Style(s.Of(
						s.Direction(s.Horizontal), s.Width(s.Fill), s.Padding(8, 10),
						s.Radius(14), s.Align(s.Center), s.Gap(12),
						s.Hover(s.Background(iui.CardBg)),
					))
					row.OnClick(func() {
						st.friendsSheetOpen.Set(false)
						if f.Account.Name != "" {
							a.openAccount(f.Account.Name)
						}
					})
					row.Children(func() {
						ui.Box().Style(s.Of(s.Width(40), s.Height(40), s.NoShrink(true))).Children(func() {
							dashCircleAvatar(name, picURL, 40)
							if f.ShowsOnlinePresence() {
								ui.Box().Style(s.Of(
									s.Position(s.Absolute), s.Right(0), s.Bottom(0),
									s.Width(12), s.Height(12), s.Radius(6),
									s.Background(iui.Online),
									s.BorderWidth(2), s.BorderColor(iui.Base100),
								))
							}
						})
						ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
							accountNameForAccount(&f.Account, name, s.Of(
								s.Font(iui.FontSans), s.FontSize(14), s.FontWeight(s.Semibold),
								s.TextColor(iui.BaseContent), s.SingleLine(true),
							))
							sub := "@" + f.Account.Name
							if lbl := strings.TrimSpace(f.Status.Label); lbl != "" {
								sub = lbl
							}
							ui.Text(sub).Style(s.Of(
								s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim), s.SingleLine(true),
							))
						})
					})
				}
			})
		})
	})
}

// ---------------------------------------------------------------------------
// 4. OracleDetailSheet (Shrine Check-In Result)
// ---------------------------------------------------------------------------

func (a *App) dashboardOracleModal(st *dashboardState) {
	iui.Dialog(st.oracleSheetOpen, iui.DialogOptions{
		Title:      locales.CheckInTodayOracle(),
		CloseLabel: locales.Close(),
		MaxWidth:   480,
		Height:     520,
	}, func() {
		ui.Dynamic(func() {
			res := st.checkIn.Get()
			if res == nil {
				return
			}
			ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(20), s.Align(s.Center), s.Gap(12))).Children(func() {
				if bm := assets.CheckInStamp(res.Level); bm != nil {
					ui.Image(bm).Fit(ui.Contain).Style(s.Of(s.Width(96), s.Height(96)))
				}
				ui.Box().Style(s.Of(
					s.Padding(5, 16), s.Radius(iui.RadiusCapsule), s.Background(iui.RailActiveBg),
				)).Children(func() {
					ui.Text(checkInLevelTitle(res.Level)).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(15), s.FontWeight(s.Bold), s.TextColor(iui.RailActiveInk),
					))
				})
				if r := res.FortuneReport; r != nil {
					if r.Poem != "" {
						ui.Text(r.Poem).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(15), s.FontWeight(s.Semibold),
							s.TextColor(iui.BaseContent), s.TextAlign(s.Center), s.LineHeight(1.5),
						))
					}
					if r.Summary != "" {
						ui.Text(r.Summary).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(13.5), s.TextColor(iui.Dim),
							s.TextAlign(s.Center), s.LineHeight(1.5),
						))
					}
					ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Wrap(true), s.Justify(s.Center), s.Gap(8))).Children(func() {
						if r.LuckyColor != "" {
							oracleMetaChip(iui.GlyphIcon(icons.MaterialPalette), r.LuckyColor)
						}
						if r.LuckyTime != "" {
							oracleMetaChip(iui.GlyphIcon(icons.MaterialSchedule), r.LuckyTime)
						}
						if r.LuckyDirection != "" {
							oracleMetaChip(iui.GlyphIcon(icons.MaterialExplore), r.LuckyDirection)
						}
					})
					if r.LuckyAction != "" || r.AvoidAction != "" {
						ui.Column().Style(s.Of(
							s.Width(s.Fill), s.Padding(12, 14), s.Radius(14),
							s.Background(iui.CardBg), s.Gap(8),
						)).Children(func() {
							if r.LuckyAction != "" {
								oracleActionRow(iui.FilledGlyphIcon(icons.MaterialTaskAlt), r.LuckyAction, iui.Primary)
							}
							if r.AvoidAction != "" {
								oracleActionRow(iui.GlyphIcon(icons.MaterialBlock), r.AvoidAction, iui.Error)
							}
						})
					}
				}
			})
		})
	})
}
