package app

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"solian/assets"
	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf/blueprints/iui"
	"src.solsynth.dev/islandui/iuf/icons"
	s "src.solsynth.dev/islandui/iuf/style"
	"src.solsynth.dev/islandui/iuf/ui"
	"src.solsynth.dev/islandui/iuf/ui/netimage"
)

// dashTonalWell is the subtle inner surface used for tips boxes, weather
// metric summaries, and truncation banners inside dashboard cards.
var dashTonalWell = iui.Base300.Alpha(0.45)

// dashCard renders Solian's _DashboardCard: CardBg surface, RadiusCard (20),
// subtle 1px hairline border, clipped, optional click handler.
func dashCard(onClick func(), body func()) {
	if onClick != nil {
		btn := ui.ButtonBase().Style(s.Of(
			s.Direction(s.Vertical), s.Align(s.Stretch), s.Width(s.Fill),
			s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
			s.BorderWidth(1), s.BorderColor(chatCanvasBorder),
			s.Overflow(s.Clip),
			s.Hover(s.Background(iui.CardBgHover)),
			s.Pressed(s.Scale(0.99)),
			iui.ButtonMotion,
			s.Enter(s.Opacity(0), s.Y(8)),
		))
		btn.OnClick(onClick)
		btn.Children(body)
		return
	}
	ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
		s.BorderWidth(1), s.BorderColor(chatCanvasBorder),
		s.Overflow(s.Clip),
		iui.ContentMotion,
		s.Enter(s.Opacity(0), s.Y(8)),
	)).Children(body)
}

// dashCardHeader renders Solian's _DashboardCardHeader: 32x32 tinted rounded
// icon badge (radius 10, PrimarySoft bg, 18px Primary icon) + bold title +
// optional trailing widget.
func dashCardHeader(icon iui.Icon, title string, trailing func()) {
	ui.Row().Style(s.Of(
		s.Direction(s.Horizontal), s.Width(s.Fill),
		s.Padding(16, 20, 12, 20), s.Align(s.Center), s.Gap(12),
	)).Children(func() {
		ui.Box().Style(s.Of(
			s.Width(32), s.Height(32), s.Radius(10), s.NoShrink(true),
			s.Background(iui.PrimarySoft), s.Align(s.Center), s.Justify(s.Center),
		)).Children(func() {
			icon.Element(18).Style(s.Of(s.Width(18), s.Height(18), s.TextColor(iui.Primary)))
		})
		ui.Box().Style(s.Of(s.Grow(1), s.MinWidth(0))).Children(func() {
			ui.Text(title).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(15.5), s.FontWeight(s.Bold),
				s.TextColor(iui.BaseContent), s.SingleLine(true),
			))
		})
		if trailing != nil {
			ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4), s.NoShrink(true),
			)).Children(trailing)
		}
	})
}

// dashCircleAvatar renders a circular avatar of exact diameter px, delegating
// to remoteAvatar / iui.UserAvatar so avatars stay consistent across every page.
func dashCircleAvatar(name, url string, px float32) {
	ui.Box().Style(s.Of(s.Width(px), s.Height(px), s.NoShrink(true))).Children(func() {
		remoteAvatar(name, url, iui.AvatarOptions{SizePx: px})
	})
}

// dashUnreadBadge draws a compact coral/error count pill matching Material's Badge.count.
func dashUnreadBadge(count int) {
	if count <= 0 {
		return
	}
	label := strconv.Itoa(count)
	if count > 99 {
		label = "99+"
	}
	ui.Box().Style(s.Of(
		s.MinWidth(20), s.Height(20), s.Padding(0, 6),
		s.Radius(iui.RadiusCapsule), s.Background(iui.Error),
		s.Align(s.Center), s.Justify(s.Center),
	)).Children(func() {
		ui.Text(label).Style(s.Of(
			s.Font(iui.FontSans), s.FontSize(11), s.FontWeight(s.Bold),
			s.TextColor(iui.ErrorContent), s.NoWrap(true),
		))
	})
}

func checkInLevelTitle(level int) string {
	switch level {
	case 0:
		return locales.CheckInResultLevel0()
	case 1:
		return locales.CheckInResultLevel1()
	case 2:
		return locales.CheckInResultLevel2()
	case 3:
		return locales.CheckInResultLevel3()
	default:
		return locales.CheckInResultLevel4()
	}
}

// ---------------------------------------------------------------------------
// 1. CheckInWidget
// ---------------------------------------------------------------------------

func (a *App) dashCheckInCard(st *dashboardState) {
	result := st.checkIn.Get()
	errMsg := st.checkInErr.Get()
	checkingIn := st.checkingIn.Get()

	var bm *ui.Bitmap
	var title, body string
	var actionIcon iui.Icon

	switch {
	case result != nil:
		bm = assets.CheckInStamp(result.Level)
		title = checkInLevelTitle(result.Level)
		actionIcon = iui.GlyphIcon(icons.MaterialTempleBuddhist)
		if result.FortuneReport != nil && strings.TrimSpace(result.FortuneReport.Summary) != "" {
			body = result.FortuneReport.Summary
		} else if result.FortuneReport != nil && strings.TrimSpace(result.FortuneReport.Poem) != "" {
			body = result.FortuneReport.Poem
		} else {
			body = locales.CheckInReportPending()
		}
	case errMsg != "":
		bm = assets.ConfuseSticker()
		title = locales.CheckIn()
		body = errMsg
		actionIcon = iui.GlyphIcon(icons.MaterialError)
	default:
		bm = assets.ConfuseSticker()
		title = locales.CheckInNone()
		body = locales.CheckInNoneHint()
		actionIcon = iui.GlyphIcon(icons.MaterialLocalFireDepartment)
	}

	dashCard(nil, func() {
		ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Width(s.Fill),
			s.Padding(12, 12, 12, 12), s.Align(s.Center), s.Gap(12),
		)).Children(func() {
			if bm != nil {
				ui.Image(bm).Fit(ui.Contain).Style(s.Of(s.Width(60), s.Height(60), s.NoShrink(true)))
			}
			ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
				ui.Text(title).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(14.5), s.FontWeight(s.Bold),
					s.TextColor(iui.BaseContent), s.SingleLine(true),
				))
				ui.Text(body).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(12.5), s.LineHeight(1.35),
					s.TextColor(iui.Dim), s.MaxLines(2),
				))
			})
			ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4), s.NoShrink(true),
			)).Children(func() {
				checkBtn := ui.ButtonBase().Label(locales.CheckIn()).Tooltip(locales.CheckIn()).Disabled(checkingIn).Style(s.Of(
					s.Width(40), s.Height(40), s.Radius(20),
					s.Align(s.Center), s.Justify(s.Center),
					s.Background(iui.RailActiveBg), s.TextColor(iui.RailActiveInk),
					s.Hover(s.Background(iui.PillBg)),
					cardMotion,
				))
				checkBtn.OnClick(func() {
					if result != nil {
						st.oracleSheetOpen.Set(true)
					} else {
						st.performCheckIn()
					}
				})
				checkBtn.Children(func() {
					actionIcon.Element(20).Style(s.Of(s.Width(20), s.Height(20), s.TextColor(iui.RailActiveInk)))
				})

				calBtn := ui.ButtonBase().Label(locales.EventCalendar()).Tooltip(locales.EventCalendar()).Style(s.Of(
					s.Width(36), s.Height(36), s.Radius(18),
					s.Align(s.Center), s.Justify(s.Center),
					s.Hover(s.Background(iui.PillBg)),
					cardMotion,
				))
				calBtn.OnClick(func() {
					st.app.openCalendar("me")
				})
				calBtn.Children(func() {
					iui.GlyphIcon(icons.MaterialEvent).Element(20).Style(s.Of(s.Width(20), s.Height(20), s.TextColor(iui.BaseContent)))
				})
			})
		})
	})
}

// ---------------------------------------------------------------------------
// 2. WeatherCard
// ---------------------------------------------------------------------------

type weatherCodeMeta struct {
	icon  iui.Icon
	label string
	color s.Color
}

var (
	weatherSunColor   = s.LightDark(s.Hex("#f59e0b"), s.Hex("#fbbf24"))
	weatherMoonColor  = s.LightDark(s.Hex("#818cf8"), s.Hex("#a5b4fc"))
	weatherSkyColor   = s.LightDark(s.Hex("#38bdf8"), s.Hex("#7dd3fc"))
	weatherCloudColor = s.LightDark(s.Hex("#64748b"), s.Hex("#94a3b8"))
	weatherFogColor   = s.LightDark(s.Hex("#9ca3af"), s.Hex("#d1d5db"))
	weatherRainColor  = s.LightDark(s.Hex("#2563eb"), s.Hex("#60a5fa"))
	weatherSnowColor  = s.LightDark(s.Hex("#22d3ee"), s.Hex("#a5f3fc"))
	weatherStormColor = s.LightDark(s.Hex("#7c3aed"), s.Hex("#c4b5fd"))
)

func weatherCodeInfo(code int, isDay bool) weatherCodeMeta {
	switch code {
	case 0:
		if isDay {
			return weatherCodeMeta{iui.GlyphIcon(icons.MaterialLightMode), locales.WeatherClear(), weatherSunColor}
		}
		return weatherCodeMeta{iui.GlyphIcon(icons.MaterialClearNight), locales.WeatherClear(), weatherMoonColor}
	case 1:
		if isDay {
			return weatherCodeMeta{iui.GlyphIcon(icons.MaterialPartlyCloudyDay), locales.WeatherMainlyClear(), weatherSunColor}
		}
		return weatherCodeMeta{iui.GlyphIcon(icons.MaterialPartlyCloudyNight), locales.WeatherMainlyClear(), weatherMoonColor}
	case 2:
		if isDay {
			return weatherCodeMeta{iui.GlyphIcon(icons.MaterialPartlyCloudyDay), locales.WeatherPartlyCloudy(), weatherSkyColor}
		}
		return weatherCodeMeta{iui.GlyphIcon(icons.MaterialPartlyCloudyNight), locales.WeatherPartlyCloudy(), weatherSkyColor}
	case 3:
		return weatherCodeMeta{iui.GlyphIcon(icons.MaterialCloud), locales.WeatherOvercast(), weatherCloudColor}
	case 45, 48:
		return weatherCodeMeta{iui.GlyphIcon(icons.MaterialFoggy), locales.WeatherFog(), weatherFogColor}
	case 51, 53, 55, 56, 57:
		return weatherCodeMeta{iui.GlyphIcon(icons.MaterialGrain), locales.WeatherDrizzle(), weatherSkyColor}
	case 61, 63, 65, 66, 67:
		return weatherCodeMeta{iui.GlyphIcon(icons.MaterialRainy), locales.WeatherRain(), weatherRainColor}
	case 71, 73, 75, 77:
		return weatherCodeMeta{iui.GlyphIcon(icons.MaterialWeatherSnowy), locales.WeatherSnow(), weatherSnowColor}
	case 80, 81, 82:
		return weatherCodeMeta{iui.GlyphIcon(icons.MaterialRainy), locales.WeatherShowers(), weatherRainColor}
	case 85, 86:
		return weatherCodeMeta{iui.GlyphIcon(icons.MaterialWeatherSnowy), locales.WeatherSnowShowers(), weatherSnowColor}
	case 95:
		return weatherCodeMeta{iui.GlyphIcon(icons.MaterialThunderstorm), locales.WeatherThunderstorm(), weatherStormColor}
	case 96, 99:
		return weatherCodeMeta{iui.GlyphIcon(icons.MaterialThunderstorm), locales.WeatherThunderstormHail(), weatherStormColor}
	default:
		return weatherCodeMeta{iui.GlyphIcon(icons.MaterialThermostat), locales.WeatherUnknown(), iui.Dim}
	}
}

func (a *App) dashWeatherCard(st *dashboardState) {
	snap := st.weather.Get()
	loading := st.weatherLoading.Get()
	errMsg := st.weatherErr.Get()

	dashCard(nil, func() {
		dashCardHeader(iui.GlyphIcon(icons.MaterialPartlyCloudyDay), locales.WeatherTitle(), func() {
			if snap != nil {
				iui.GlyphIcon(icons.MaterialChevronRight).Element(18).Style(s.Of(s.Width(18), s.Height(18), s.TextColor(iui.Dim)))
			}
			refBtn := ui.ButtonBase().Label(locales.WeatherRefresh()).Tooltip(locales.WeatherRefresh()).Style(s.Of(
				s.Width(32), s.Height(32), s.Radius(16),
				s.Align(s.Center), s.Justify(s.Center),
				s.Hover(s.Background(iui.PillBg)), iui.ButtonMotion,
			))
			refBtn.OnClick(st.fetchWeather)
			refBtn.Children(func() {
				iui.GlyphIcon(icons.MaterialRefresh).Element(18).Style(s.Of(s.Width(18), s.Height(18), s.TextColor(iui.Dim)))
			})
		})

		switch {
		case loading && snap == nil:
			ui.Box().Style(s.Of(s.Padding(0, 20, 20, 20))).Children(func() {
				iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonFeed, Rows: 1})
			})
		case snap != nil:
			info := weatherCodeInfo(snap.WeatherCode, snap.IsDay)
			bodyBtn := ui.ButtonBase().Label(locales.WeatherDetails()).Style(s.Of(
				s.Direction(s.Vertical), s.Align(s.Stretch), s.Width(s.Fill),
				s.Padding(0, 20, 20, 20), s.Gap(12),
				s.Hover(s.Background(iui.CardBgHover)),
				cardMotion,
			))
			bodyBtn.OnClick(func() { st.weatherDetailOpen.Set(true) })
			bodyBtn.Children(func() {
				ui.Row().Style(s.Of(
					s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(12),
				)).Children(func() {
					info.icon.Element(36).Style(s.Of(s.Width(36), s.Height(36), s.TextColor(info.color), s.NoShrink(true)))
					ui.Text(fmt.Sprintf("%d°", int(math.Round(snap.Temperature)))).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(28), s.FontWeight(s.Bold),
						s.LineHeight(1.0), s.TextColor(iui.BaseContent), s.NoShrink(true),
					))
					ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
						ui.Text(info.label).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(13.5), s.FontWeight(s.Semibold),
							s.TextColor(iui.BaseContent), s.SingleLine(true),
						))
						ui.Text(snap.LocationLabel).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim), s.SingleLine(true),
						))
					})
					if len(snap.Daily) > 0 {
						today := snap.Daily[0]
						ui.Box().Style(s.Of(
							s.Padding(4, 10), s.Radius(iui.RadiusCapsule),
							s.Background(iui.PillBg), s.NoShrink(true),
						)).Children(func() {
							ui.Text(fmt.Sprintf("%d° / %d°", int(math.Round(today.TempMax)), int(math.Round(today.TempMin)))).Style(s.Of(
								s.Font(iui.FontSans), s.FontSize(11.5), s.FontWeight(s.Semibold),
								s.TextColor(iui.Dim), s.NoWrap(true),
							))
						})
					}
				})
				ui.Box().Style(s.Of(
					s.Width(s.Fill), s.Padding(8, 12), s.Radius(12),
					s.Background(dashTonalWell),
				)).Children(func() {
					wind := fmt.Sprintf("%.0f km/h", snap.WindSpeed)
					summary := locales.WeatherCardSummary(
						fmt.Sprintf("%d", int(math.Round(snap.ApparentTemperature))),
						fmt.Sprintf("%d", int(math.Round(snap.Humidity))),
						wind,
					)
					ui.Text(summary).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(12), s.FontWeight(s.Medium),
						s.TextColor(iui.Dim), s.SingleLine(true),
					))
				})
			})
		default:
			_ = errMsg
			ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Width(s.Fill),
				s.Padding(4, 20, 20, 20), s.Align(s.Center), s.Gap(12),
			)).Children(func() {
				iui.GlyphIcon(icons.MaterialCloudOff).Element(28).Style(s.Of(s.Width(28), s.Height(28), s.TextColor(iui.Dim), s.NoShrink(true)))
				ui.Box().Style(s.Of(s.Grow(1), s.MinWidth(0))).Children(func() {
					ui.Text(locales.WeatherLoadFailed()).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.Dim),
					))
				})
				retryBtn := ui.ButtonBase().Label(locales.Retry()).Style(s.Of(
					s.Padding(6, 12), s.Radius(iui.RadiusCapsule),
					s.Hover(s.Background(iui.PrimarySoft)), iui.ButtonMotion,
				))
				retryBtn.OnClick(st.fetchWeather)
				retryBtn.Children(func() {
					ui.Text(locales.Retry()).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(13), s.FontWeight(s.Semibold),
						s.TextColor(iui.Primary), s.NoWrap(true),
					))
				})
			})
		}
	})
}

// ---------------------------------------------------------------------------
// 3. FortuneCard (Daily Quote)
// ---------------------------------------------------------------------------

func (a *App) dashFortuneSayingCard(st *dashboardState) {
	saying := st.fortune.Get()
	loading := st.fortuneLoading.Get()
	errMsg := st.fortuneErr.Get()

	dashCard(nil, func() {
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Align(s.Start), s.Padding(20), s.Gap(8))).Children(func() {
			switch {
			case loading && saying == nil:
				iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonFeed, Rows: 1})
			case saying != nil:
				ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Width(s.Fill), s.Justify(s.Start))).Children(func() {
					iui.GlyphIcon(icons.MaterialFormatQuote).Element(24).Style(s.Of(s.Width(24), s.Height(24), s.TextColor(iui.Primary.Alpha(0.45))))
				})
				ui.Text(saying.Content).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(15.5), s.LineHeight(1.55),
					s.TextColor(iui.BaseContent),
				))
				ui.Box().Style(s.Of(s.Width(s.Fill), s.Align(s.End), s.PaddingTop(4))).Children(func() {
					ui.Text("—— " + saying.Source).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(12), s.FontWeight(s.Semibold),
						s.TextColor(iui.Dim),
					))
				})
			case errMsg != "":
				ui.Text(errMsg).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.Dim), s.MaxLines(2),
				))
			default:
				iui.GlyphIcon(icons.MaterialFormatQuote).Element(24).Style(s.Of(s.Width(24), s.Height(24), s.TextColor(iui.Primary.Alpha(0.45))))
			}
		})
	})
}

// ---------------------------------------------------------------------------
// 4. PostFeaturedList (Featured Posts Carousel Card)
// ---------------------------------------------------------------------------

func truncatePostText(text string, maxRunes int) (string, bool) {
	trimmed := strings.TrimSpace(text)
	if utf8.RuneCountInString(trimmed) <= maxRunes {
		return trimmed, false
	}
	runes := []rune(trimmed)
	return string(runes[:maxRunes]) + " ...", true
}

func (a *App) dashFeaturedCard(st *dashboardState) {
	posts := st.featured.Get()
	loading := st.featuredLoading.Get()
	errMsg := st.featuredErr.Get()
	if !loading && errMsg == "" && len(posts) == 0 {
		return
	}

	idx := st.featuredIdx.Get()
	if len(posts) > 0 {
		if idx < 0 {
			idx = 0
		}
		if idx >= len(posts) {
			idx = len(posts) - 1
		}
	}

	dashCard(nil, func() {
		dashCardHeader(iui.GlyphIcon(icons.MaterialHighlight), locales.FeaturedPosts(), func() {
			prevBtn := ui.ButtonBase().Label(locales.ScrollFeaturedPrev()).Disabled(idx <= 0).Style(s.Of(
				s.Width(28), s.Height(28), s.Radius(14),
				s.Align(s.Center), s.Justify(s.Center),
				s.Hover(s.Background(iui.PillBg)), iui.ButtonMotion,
			))
			prevBtn.OnClick(func() {
				if idx > 0 {
					st.featuredIdx.Set(idx - 1)
				}
			})
			prevBtn.Children(func() {
				col := iui.BaseContent
				if idx <= 0 {
					col = iui.Faint
				}
				iui.GlyphIcon(icons.MaterialArrowLeft).Element(20).Style(s.Of(s.Width(20), s.Height(20), s.TextColor(col)))
			})

			nextBtn := ui.ButtonBase().Label(locales.ScrollFeaturedNext()).Disabled(idx >= len(posts)-1).Style(s.Of(
				s.Width(28), s.Height(28), s.Radius(14),
				s.Align(s.Center), s.Justify(s.Center),
				s.Hover(s.Background(iui.PillBg)), iui.ButtonMotion,
			))
			nextBtn.OnClick(func() {
				if idx < len(posts)-1 {
					st.featuredIdx.Set(idx + 1)
				}
			})
			nextBtn.Children(func() {
				col := iui.BaseContent
				if idx >= len(posts)-1 {
					col = iui.Faint
				}
				iui.GlyphIcon(icons.MaterialArrowRight).Element(20).Style(s.Of(s.Width(20), s.Height(20), s.TextColor(col)))
			})
		})

		if loading && len(posts) == 0 {
			ui.Box().Style(s.Of(s.Padding(0, 20, 20, 20))).Children(func() {
				iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonFeed, Rows: 2})
			})
			return
		}
		if errMsg != "" {
			ui.Box().Style(s.Of(s.Padding(0, 20, 20, 20))).Children(func() {
				ui.Text(errMsg).Style(s.Of(s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.Dim)))
			})
			return
		}

		p := posts[idx]
		now := st.now.Get()
		locale := st.c.Locale()
		name := p.Publisher.DisplayName()

		ui.Box().Style(s.Of(s.Padding(0, 16, 16, 16), s.MaxHeight(360), s.Overflow(s.Clip))).Children(func() {
			inner := ui.ButtonBase().Label(locales.FeaturedBy(name)).Style(s.Of(
				s.Direction(s.Vertical), s.Align(s.Stretch), s.Width(s.Fill),
				s.Padding(12, 14), s.Gap(8),
				s.Radius(16), s.Background(iui.Base100), s.Overflow(s.Clip),
				s.Hover(s.Background(iui.CardBgHover)),
				cardMotion,
			))
			inner.OnClick(func() { a.openPost(p, true) })
			inner.Children(func() {
				// Author header row.
				ui.Row().Style(s.Of(
					s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(10),
				)).Children(func() {
					a.avatar(p.Publisher, 34)
					ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(1))).Children(func() {
						ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6))).Children(func() {
							accountNameForPublisher(p.Publisher, s.Of(
								s.Font(iui.FontSans), s.FontSize(13.5), s.FontWeight(s.Bold),
								s.TextColor(iui.Info), s.SingleLine(true),
							))
							if p.Publisher != nil && strings.TrimSpace(p.Publisher.Name) != "" {
								ui.Text("@" + p.Publisher.Name).Style(s.Of(
									s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Faint), s.SingleLine(true),
								))
							}
						})
						ui.Text(relativeTime(locale, now, p.When())).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(11.5), s.TextColor(iui.Faint),
						))
					})
					iui.GlyphIcon(icons.MaterialMoreHoriz).Element(18).Style(s.Of(s.Width(18), s.Height(18), s.TextColor(iui.Dim), s.NoShrink(true)))
				})

				if title := strings.TrimSpace(p.Title); title != "" {
					ui.Text(title).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(15), s.FontWeight(s.Bold),
						s.LineHeight(1.35), s.TextColor(iui.BaseContent), s.MaxLines(2),
					))
				}

				if body := strings.TrimSpace(p.Content); body != "" {
					preview, truncated := truncatePostText(body, 110)
					ui.Text(preview).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(13.5), s.LineHeight(1.5),
						s.TextColor(iui.Dim), s.MaxLines(4),
					))
					if truncated {
						ui.Row().Style(s.Of(
							s.Direction(s.Horizontal), s.Width(s.Fill),
							s.Padding(6, 10), s.Radius(10),
							s.Background(dashTonalWell), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8),
						)).Children(func() {
							ui.Text("··· " + locales.PostTruncated()).Style(s.Of(
								s.Font(iui.FontSans), s.FontSize(11.5), s.TextColor(iui.Dim), s.SingleLine(true),
							))
							iui.GlyphIcon(icons.MaterialArrowForward).Element(14).Style(s.Of(s.Width(14), s.Height(14), s.TextColor(iui.Dim), s.NoShrink(true)))
						})
					}
				}

				// First image attachment preview if present.
				for _, att := range p.Attachments {
					if strings.HasPrefix(att.MimeType, "image/") && att.ID != "" {
						imgURL := network.AttachmentURL(a.session.server, att)
						if imgURL != "" {
							ui.Box().Style(s.Of(
								s.Width(s.Fill), s.Height(124), s.Radius(12), s.Overflow(s.Clip),
								s.Background(iui.Base200),
							)).Children(func() {
								pic := netimage.Image(imgURL, netimage.Options{
									Placeholder: iui.Base300,
									Fit:         ui.Cover,
									MaxSide:     640,
								})
								pic.Style(s.Of(s.Width(s.Fill), s.Height(s.Fill)))
							})
							break
						}
					}
				}
			})
		})
	})
}

// ---------------------------------------------------------------------------
// 5. FriendsOverviewWidget
// ---------------------------------------------------------------------------

func (a *App) dashFriendsCard(st *dashboardState) {
	all := st.friends.Get()
	loading := st.friendsLoading.Get()
	loaded := st.friendsLoaded.Get()

	var online, offline []network.FriendOverviewItem
	for _, f := range all {
		if f.ShowsOnlinePresence() {
			online = append(online, f)
		} else {
			offline = append(offline, f)
		}
	}
	display := online
	if len(display) == 0 {
		display = offline
	}

	dashCard(func() { st.friendsSheetOpen.Set(true) }, func() {
		dashCardHeader(iui.GlyphIcon(icons.MaterialGroup), locales.OnlineFriends(), func() {
			if loaded {
				ui.Box().Style(s.Of(
					s.Padding(3, 9), s.Radius(iui.RadiusCapsule),
					s.Background(iui.RailActiveBg),
				)).Children(func() {
					ui.Text(strconv.Itoa(len(all))).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(11.5), s.FontWeight(s.Bold),
						s.TextColor(iui.RailActiveInk), s.NoWrap(true),
					))
				})
				iui.GlyphIcon(icons.MaterialChevronRight).Element(18).Style(s.Of(s.Width(18), s.Height(18), s.TextColor(iui.Dim)))
			}
		})

		if loading && !loaded {
			ui.Box().Style(s.Of(s.Padding(0, 20, 20, 20))).Children(func() {
				iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonFeed, Rows: 1})
			})
			return
		}
		if len(display) == 0 {
			ui.Box().Style(s.Of(s.Padding(4, 20, 20, 20))).Children(func() {
				ui.Text(locales.FriendsNoOnline()).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(13.5), s.TextColor(iui.Dim),
				))
			})
			return
		}

		ui.Box().Style(s.Of(s.Width(s.Fill), s.Height(100), s.Padding(0, 12, 12, 12))).Children(func() {
			iui.HScroll(iui.HScrollOptions{
				Gap:       12,
				PaddingX:  8,
				Extent:    20,
				Step:      220,
				Color:     iui.CardBg,
				PrevLabel: locales.ScrollFriendsPrev(),
				NextLabel: locales.ScrollFriendsNext(),
				Content: func() {
					for _, friend := range display {
						f := friend
						name := f.Account.DisplayName()
						if name == "" {
							name = f.Account.Name
						}
						isOnline := f.ShowsOnlinePresence()
						picURL := network.AccountPictureURL(a.session.server, &f.Account)

						ui.Column().Style(s.Of(
							s.Width(72), s.Align(s.Center), s.Gap(6), s.NoShrink(true),
						)).Children(func() {
							ui.Box().Style(s.Of(s.Width(60), s.Height(60))).Children(func() {
								dashCircleAvatar(name, picURL, 60)
								if isOnline {
									ui.Box().Style(s.Of(
										s.Position(s.Absolute), s.Right(0), s.Bottom(0),
										s.Width(16), s.Height(16), s.Radius(8),
										s.Background(iui.Online),
										s.BorderWidth(2.5), s.BorderColor(iui.CardBg),
									))
								}
							})
							accountNameForAccount(&f.Account, name, s.Of(
								s.Font(iui.FontSans), s.FontSize(12), s.FontWeight(s.Medium),
								s.TextColor(iui.BaseContent), s.TextAlign(s.Center), s.SingleLine(true),
							))
						})
					}
				},
			})
		})
	})
}

// ---------------------------------------------------------------------------
// 6. NotificationsCard
// ---------------------------------------------------------------------------

func notificationTopicIcon(topic string) iui.Icon {
	switch topic {
	case "post.replies":
		return iui.GlyphIcon(icons.MaterialReply)
	case "wallet.transactions":
		return iui.GlyphIcon(icons.MaterialAccountBalanceWallet)
	case "relationships.friends.request":
		return iui.GlyphIcon(icons.MaterialGroupAdd)
	case "invites.chat":
		return iui.GlyphIcon(icons.MaterialChat)
	case "auth.login":
		return iui.GlyphIcon(icons.MaterialLogin)
	case "posts.reactions.new":
		return iui.GlyphIcon(icons.MaterialAddReaction)
	default:
		return iui.GlyphIcon(icons.MaterialNotifications)
	}
}

func (a *App) dashNotificationsCard(st *dashboardState) {
	items := st.notifs.Get()
	loading := st.notifsLoading.Get()
	errMsg := st.notifsErr.Get()
	unread := st.notifUnread.Get()

	dashCard(func() { a.replaceRoute(pathNotifications) }, func() {
		dashCardHeader(iui.GlyphIcon(icons.MaterialNotifications), locales.NotificationsTitle(), func() {
			dashUnreadBadge(unread)
		})

		switch {
		case loading && len(items) == 0:
			ui.Box().Style(s.Of(s.Padding(0, 20, 12, 20))).Children(func() {
				iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonFeed, Rows: 1})
			})
		case errMsg != "":
			ui.Box().Style(s.Of(s.Padding(0, 20, 12, 20))).Children(func() {
				ui.Text(errMsg).Style(s.Of(s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.Dim), s.MaxLines(2)))
			})
		case len(items) == 0:
			ui.Box().Style(s.Of(s.Padding(0, 20, 12, 20))).Children(func() {
				ui.Text(locales.NotificationsEmpty()).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(13.5), s.TextColor(iui.Dim),
				))
			})
		default:
			recent := items[0]
			now := st.now.Get()
			locale := st.c.Locale()
			ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(0, 20, 4, 20), s.Gap(8))).Children(func() {
				ui.Text(locales.MostRecent()).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(11.5), s.TextColor(iui.Dim),
				))
				ui.Row().Style(s.Of(
					s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Start), s.Gap(12),
				)).Children(func() {
					ui.Box().Style(s.Of(
						s.Width(32), s.Height(32), s.Radius(10), s.NoShrink(true),
						s.Background(iui.RailActiveBg), s.Align(s.Center), s.Justify(s.Center),
					)).Children(func() {
						notificationTopicIcon(recent.Topic).Element(17).Style(s.Of(s.Width(17), s.Height(17), s.TextColor(iui.RailActiveInk)))
					})
					ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
						ui.Text(recent.Title).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(13), s.FontWeight(s.Semibold),
							s.TextColor(iui.BaseContent), s.SingleLine(true),
						))
						ts := recent.CreatedAt.Local().Format("2006/01/02 15:04") + " · " + relativeTime(locale, now, recent.CreatedAt)
						ui.Text(ts).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(10.5), s.TextColor(iui.Faint), s.SingleLine(true),
						))
						if body := strings.TrimSpace(recent.Body); body != "" {
							preview, _ := truncatePostText(strings.ReplaceAll(body, "\n", " "), 60)
							ui.Text(preview).Style(s.Of(
								s.Font(iui.FontSans), s.FontSize(11.5), s.LineHeight(1.4),
								s.TextColor(iui.Dim), s.MaxLines(2),
							))
						}
					})
					if recent.ViewedAt == nil {
						ui.Box().Style(s.Of(
							s.Width(8), s.Height(8), s.Radius(4),
							s.Background(iui.Primary), s.NoShrink(true),
						))
					}
				})
			})
		}

		// Footer row: "轻点显示所有通知 >"
		ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Width(s.Fill),
			s.Padding(10, 20, 16, 20), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8),
		)).Children(func() {
			ui.Text(locales.TapToViewAllNotifications()).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(12), s.FontWeight(s.Medium),
				s.TextColor(iui.Dim),
			))
			iui.GlyphIcon(icons.MaterialChevronRight).Element(16).Style(s.Of(s.Width(16), s.Height(16), s.TextColor(iui.Dim)))
		})
	})
}

// ---------------------------------------------------------------------------
// 7. ChatListCard (Recent Chats)
// ---------------------------------------------------------------------------

func (a *App) dashChatCard(st *dashboardState) {
	rooms := st.rooms.Get()
	summaries := st.chatSummary.Get()
	loading := st.roomsLoading.Get()
	errMsg := st.roomsErr.Get()

	totalUnread := 0
	for _, sum := range summaries {
		totalUnread += sum.UnreadCount
	}

	dashCard(nil, func() {
		dashCardHeader(iui.GlyphIcon(icons.MaterialChat), locales.RecentChats(), func() {
			dashUnreadBadge(totalUnread)
		})

		switch {
		case loading && len(rooms) == 0:
			ui.Box().Style(s.Of(s.Padding(0, 20, 20, 20))).Children(func() {
				iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonFeed, Rows: 2})
			})
		case errMsg != "":
			ui.Box().Style(s.Of(s.Padding(0, 20, 20, 20))).Children(func() {
				ui.Text(errMsg).Style(s.Of(s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.Dim), s.MaxLines(2)))
			})
		case len(rooms) == 0:
			ui.Box().Style(s.Of(s.Padding(4, 20, 20, 20))).Children(func() {
				ui.Text(locales.ChatEmptyRooms()).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(13.5), s.TextColor(iui.Dim),
				))
			})
		default:
			sorted := slices.Clone(rooms)
			slices.SortStableFunc(sorted, func(x, y network.ChatRoom) int {
				var tx, ty int64
				if sx, ok := summaries[x.ID]; ok && sx.LastMessage != nil {
					tx = sx.LastMessage.CreatedAt.UnixNano()
				}
				if sy, ok := summaries[y.ID]; ok && sy.LastMessage != nil {
					ty = sy.LastMessage.CreatedAt.UnixNano()
				}
				if tx == ty {
					return 0
				}
				if tx > ty {
					return -1
				}
				return 1
			})
			if len(sorted) > 5 {
				sorted = sorted[:5]
			}
			now := st.now.Get()
			locale := st.c.Locale()
			myID := ""
			if me := a.session.me.Peek(); me != nil {
				myID = me.ID
			}

			ui.Column().Style(s.Of(s.Width(s.Fill), s.PaddingBottom(8))).Children(func() {
				for _, r := range sorted {
					room := r
					sum := summaries[room.ID]
					unread := sum.UnreadCount
					hasUnread := unread > 0 || sum.HasUnread
					name := room.TitleFor(myID)
					if name == "" {
						name = room.DisplayName()
					}
					var picURL string
					if af := room.AvatarFile(myID); af != nil && af.ID != "" {
						picURL = network.FileURL(a.session.server, af.ID, af.URL)
					}

					rowBtn := ui.ButtonBase().Label(name).Style(s.Of(
						s.Direction(s.Horizontal), s.Width(s.Fill),
						s.Padding(10, 20), s.Gap(12), s.Align(s.Center),
						s.Hover(s.Background(iui.CardBgHover)),
						cardMotion,
					))
					rowBtn.OnClick(func() { a.replaceRoute(pathChat) })
					rowBtn.Children(func() {
						ui.Box().Style(s.Of(s.Width(44), s.Height(44), s.NoShrink(true))).Children(func() {
							dashCircleAvatar(name, picURL, 44)
							if unread > 0 {
								ui.Box().Style(s.Of(
									s.Position(s.Absolute), s.Right(-3), s.Top(-3),
								)).Children(func() {
									dashUnreadBadge(unread)
								})
							}
						})
						ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(3))).Children(func() {
							ui.Row().Style(s.Of(
								s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(8),
							)).Children(func() {
								weight := s.Semibold
								if hasUnread {
									weight = s.Bold
								}
								ui.Box().Style(s.Of(s.Grow(1), s.MinWidth(0))).Children(func() {
									ui.Text(name).Style(s.Of(
										s.Font(iui.FontSans), s.FontSize(14), s.FontWeight(weight),
										s.TextColor(iui.BaseContent), s.SingleLine(true),
									))
								})
								if sum.LastMessage != nil && !sum.LastMessage.CreatedAt.IsZero() {
									tColor := iui.Faint
									if hasUnread {
										tColor = iui.Primary
									}
									ui.Text(relativeTime(locale, now, sum.LastMessage.CreatedAt)).Style(s.Of(
										s.Font(iui.FontSans), s.FontSize(11.5), s.FontWeight(weight),
										s.TextColor(tColor), s.NoWrap(true),
									))
								}
							})
							preview := strings.TrimSpace(room.Description)
							if sum.LastMessage != nil {
								msgBody := strings.TrimSpace(sum.LastMessage.Content)
								sender := sum.LastMessage.SenderName()
								if sender != "" && msgBody != "" {
									preview = sender + ": " + msgBody
								} else if msgBody != "" {
									preview = msgBody
								}
							}
							if preview != "" {
								ui.Text(preview).Style(s.Of(
									s.Font(iui.FontSans), s.FontSize(12.5),
									s.TextColor(iui.Dim), s.SingleLine(true),
								))
							}
						})
					})
				}
			})
		}
	})
}

// ---------------------------------------------------------------------------
// 8. TodayOracleCard (今日签文)
// ---------------------------------------------------------------------------

func (a *App) dashTodayOracleCard(st *dashboardState) {
	result := st.checkIn.Get()
	loading := st.checkInLoading.Get()
	errMsg := st.checkInErr.Get()

	dashCard(nil, func() {
		dashCardHeader(iui.GlyphIcon(icons.MaterialTempleBuddhist), locales.CheckInTodayOracle(), func() {
			calBtn := ui.ButtonBase().Label(locales.EventCalendar()).Tooltip(locales.EventCalendar()).Style(s.Of(
				s.Width(32), s.Height(32), s.Radius(16),
				s.Align(s.Center), s.Justify(s.Center),
				s.Hover(s.Background(iui.PillBg)), iui.ButtonMotion,
			))
			calBtn.OnClick(func() {
				st.app.openCalendar("me")
			})
			calBtn.Children(func() {
				iui.GlyphIcon(icons.MaterialCalendarMonth).Element(19).Style(s.Of(s.Width(19), s.Height(19), s.TextColor(iui.Dim)))
			})
		})

		switch {
		case loading && result == nil:
			ui.Box().Style(s.Of(s.Padding(0, 20, 20, 20))).Children(func() {
				iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonFeed, Rows: 2})
			})
		case errMsg != "":
			ui.Box().Style(s.Of(s.Padding(0, 20, 20, 20))).Children(func() {
				ui.Text(errMsg).Style(s.Of(s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.Dim), s.MaxLines(2)))
			})
		case result == nil:
			ui.Box().Style(s.Of(s.Padding(0, 20, 20, 20))).Children(func() {
				ui.Text(locales.CheckInViewTemple()).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(13.5), s.TextColor(iui.Dim),
				))
			})
		default:
			report := result.FortuneReport
			var posTips, negTips []string
			for _, tip := range result.Tips {
				if tip.IsPositive {
					posTips = append(posTips, tip.Title)
				} else {
					negTips = append(negTips, tip.Title)
				}
			}

			ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(0, 20, 20, 20), s.Gap(12))).Children(func() {
				// Level pill (e.g. "大吉").
				ui.Row().Style(s.Of(s.Direction(s.Horizontal))).Children(func() {
					ui.Box().Style(s.Of(
						s.Padding(4, 12), s.Radius(iui.RadiusCapsule),
						s.Background(iui.RailActiveBg),
					)).Children(func() {
						ui.Text(checkInLevelTitle(result.Level)).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(12), s.FontWeight(s.Bold),
							s.TextColor(iui.RailActiveInk), s.NoWrap(true),
						))
					})
				})

				if report != nil {
					// Meta chips: luckyColor, luckyTime, luckyDirection.
					ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Wrap(true), s.Gap(8))).Children(func() {
						if report.LuckyColor != "" {
							oracleMetaChip(iui.GlyphIcon(icons.MaterialPalette), report.LuckyColor)
						}
						if report.LuckyTime != "" {
							oracleMetaChip(iui.GlyphIcon(icons.MaterialSchedule), report.LuckyTime)
						}
						if report.LuckyDirection != "" {
							oracleMetaChip(iui.GlyphIcon(icons.MaterialExplore), report.LuckyDirection)
						}
					})

					// Positive / negative tips tonal box.
					if len(posTips) > 0 || len(negTips) > 0 {
						ui.Column().Style(s.Of(
							s.Width(s.Fill), s.Padding(10, 12), s.Radius(12),
							s.Background(dashTonalWell), s.Gap(6),
						)).Children(func() {
							if len(posTips) > 0 {
								ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8))).Children(func() {
									iui.GlyphIcon(icons.MaterialThumbUp).Element(14).Style(s.Of(s.Width(14), s.Height(14), s.TextColor(iui.Primary), s.NoShrink(true)))
									ui.Text(strings.Join(posTips, " · ")).Style(s.Of(
										s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.BaseContent), s.SingleLine(true),
									))
								})
							}
							if len(negTips) > 0 {
								ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8))).Children(func() {
									iui.GlyphIcon(icons.MaterialThumbDown).Element(14).Style(s.Of(s.Width(14), s.Height(14), s.TextColor(iui.Error), s.NoShrink(true)))
									ui.Text(strings.Join(negTips, " · ")).Style(s.Of(
										s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.BaseContent), s.SingleLine(true),
									))
								})
							}
						})
					}

					// Lucky action & avoid action rows.
					if report.LuckyAction != "" {
						oracleActionRow(iui.FilledGlyphIcon(icons.MaterialTaskAlt), report.LuckyAction, iui.Primary)
					}
					if report.AvoidAction != "" {
						oracleActionRow(iui.GlyphIcon(icons.MaterialBlock), report.AvoidAction, iui.Error)
					}
				}
			})
		}
	})
}

func oracleMetaChip(icon iui.Icon, text string) {
	ui.Row().Style(s.Of(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6),
		s.Padding(5, 10), s.Radius(iui.RadiusCapsule),
		s.Background(iui.PillBg),
	)).Children(func() {
		icon.Element(14).Style(s.Of(s.Width(14), s.Height(14), s.TextColor(iui.Primary)))
		ui.Text(text).Style(s.Of(
			s.Font(iui.FontSans), s.FontSize(12), s.FontWeight(s.Medium),
			s.TextColor(iui.BaseContent), s.NoWrap(true),
		))
	})
}

func oracleActionRow(icon iui.Icon, text string, col s.Color) {
	ui.Row().Style(s.Of(
		s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Start), s.Gap(8),
	)).Children(func() {
		ui.Box().Style(s.Of(s.PaddingTop(2), s.NoShrink(true))).Children(func() {
			icon.Element(15).Style(s.Of(s.Width(15), s.Height(15), s.TextColor(col)))
		})
		ui.Box().Style(s.Of(s.Grow(1), s.MinWidth(0))).Children(func() {
			ui.Text(text).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(12.5), s.LineHeight(1.4),
				s.TextColor(iui.BaseContent), s.MaxLines(2),
			))
		})
	})
}
