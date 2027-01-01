package app

import (
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf/blueprints/iui"
	"src.solsynth.dev/islandui/iuf/icons"
	s "src.solsynth.dev/islandui/iuf/style"
	"src.solsynth.dev/islandui/iuf/ui"
)

func (st *calendarState) weekView(entries []network.EventCalendarEntry) {
	selected := st.selected.Get()
	locale := st.c.Locale()
	today := st.c.Now()
	start := calendarWeekStart(selected)

	ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Gap(10), s.Radius(iui.RadiusCard),
		s.Background(iui.CardBg), s.Padding(14, 14),
	)).Children(func() {
		hasToday := false
		for i := range 7 {
			if sameCalendarDate(start.AddDate(0, 0, i), today) {
				hasToday = true
			}
		}
		calendarPeriodHeader(
			locales.EventHubWeekNumber(strconv.Itoa(calendarWeekOfMonth(selected))),
			func() { st.shiftPeriod(-1) }, func() { st.shiftPeriod(1) },
			st.jumpToToday, !hasToday,
		)

		ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Width(s.Fill), s.Gap(4))).Children(func() {
			for i := range 7 {
				day := start.AddDate(0, 0, i)
				dayCopy := day
				isSelected := sameCalendarDate(day, selected)
				isToday := sameCalendarDate(day, today)
				hasEvents := len(calendarEventsForDay(entries, day)) > 0
				btn := ui.ButtonBase().Label(calendarFormatFullDate(locale, day)).Style(s.Of(
					s.Direction(s.Vertical), s.Grow(1), s.Basis(0), s.Align(s.Center), s.Gap(4),
					s.Padding(4, 2), s.Radius(12), s.Background(s.Transparent),
					s.Hover(s.Background(iui.PillBg)),
					iui.ButtonMotion,
				))
				btn.OnClick(func() { st.selectDay(dayCopy) })
				btn.Children(func() {
					ui.Text(calendarWeekdayShort(locale, day)).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(11), s.FontWeight(s.Medium),
						s.TextColor(func() s.Color {
							if isToday {
								return iui.Primary
							}
							return iui.Dim
						}()),
					))
					bg := s.Transparent
					ink := iui.BaseContent
					if isSelected {
						bg = iui.Primary
						ink = iui.PrimaryContent
					} else if isToday {
						bg = iui.PrimarySoft
						ink = iui.Primary
					}
					ui.Box().Style(s.Of(
						s.Width(36), s.Height(36), s.Radius(18), s.Background(bg),
						s.Align(s.Center), s.Justify(s.Center),
					)).Children(func() {
						ui.Text(strconv.Itoa(day.Day())).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(ink),
						))
					})
					dot := s.Transparent
					if hasEvents {
						dot = iui.Primary
					}
					ui.Box().Style(s.Of(s.Width(5), s.Height(5), s.Radius(2.5), s.Background(dot)))
				})
			}
		})

		any := false
		for i := range 7 {
			day := start.AddDate(0, 0, i)
			events := calendarEventsForDay(entries, day)
			if len(events) == 0 {
				continue
			}
			any = true
			ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(8), s.PaddingTop(4))).Children(func() {
				ui.Text(calendarFormatFullDate(locale, day)).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(14), s.FontWeight(s.Bold),
					s.TextColor(iui.BaseContent),
				))
				for _, ev := range events {
					event := ev
					st.eventTile(event, true)
				}
			})
		}
		if !any {
			ui.Box().Style(s.Of(s.Width(s.Fill), s.Padding(24), s.Align(s.Center))).Children(func() {
				ui.Text(locales.EventHubNoEventsWeek()).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(13.5), s.TextColor(iui.Dim),
				))
			})
		}
	})
}

func (st *calendarState) dayView(entries []network.EventCalendarEntry) {
	selected := st.selected.Get()
	locale := st.c.Locale()
	today := st.c.Now()
	events := calendarEventsForDay(entries, selected)

	ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Gap(10), s.Radius(iui.RadiusCard),
		s.Background(iui.CardBg), s.Padding(14, 14),
	)).Children(func() {
		calendarPeriodHeader(
			calendarFormatFullDate(locale, selected),
			func() { st.shiftPeriod(-1) }, func() { st.shiftPeriod(1) },
			st.jumpToToday, !sameCalendarDate(selected, today),
		)
		if len(events) == 0 {
			ui.Box().Style(s.Of(s.Width(s.Fill), s.Padding(24), s.Align(s.Center))).Children(func() {
				ui.Text(locales.EventHubNoEvents()).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(13.5), s.TextColor(iui.Dim),
				))
			})
			return
		}
		for _, ev := range events {
			event := ev
			ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Start), s.Gap(8))).Children(func() {
				timeLabel := locales.EventHubAllDay()
				if !event.IsAllDay {
					timeLabel = event.StartTime.Local().Format("15:04")
				}
				ui.Text(timeLabel).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(12), s.FontWeight(s.Semibold),
					s.TextColor(iui.Dim), s.Width(64), s.TextAlign(s.End), s.PaddingTop(12), s.NoShrink(true),
				))
				ui.Box().Style(s.Of(s.Grow(1), s.MinWidth(0))).Children(func() {
					st.eventTile(event, false)
				})
			})
		}
	})
}

func (st *calendarState) searchResultsView() {
	ui.Dynamic(func() {
		if st.searchLoading.Get() {
			iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonFeed, Rows: 4})
			return
		}
		if errText := st.searchErr.Get(); errText != "" {
			iui.EmptyState(iui.EmptyStateOptions{
				Icon:  iui.GlyphIcon(icons.MaterialWarning),
				Title: locales.EventHubSearchFailed(),
				Body:  errText,
			})
			return
		}
		results := st.searchResults.Get()
		if len(results) == 0 {
			if st.searchSearched.Get() {
				iui.EmptyState(iui.EmptyStateOptions{
					Icon:  iui.GlyphIcon(icons.MaterialSearchOff),
					Title: locales.SearchNoResults(),
					Body:  locales.EventHubNoResultsHint(),
				})
			}
			return
		}
		grouped := map[string][]network.CalendarSearchResult{}
		for _, res := range results {
			key := res.StartTime.Format("2006-01-02")
			grouped[key] = append(grouped[key], res)
		}
		keys := make([]string, 0, len(grouped))
		for k := range grouped {
			keys = append(keys, k)
		}
		sort.Strings(keys)

		ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(12))).Children(func() {
			ui.Text(locales.EventHubSearchResults(strconv.Itoa(len(results)))).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(18), s.FontWeight(s.Bold), s.TextColor(iui.BaseContent),
			))
			for _, key := range keys {
				items := grouped[key]
				sort.SliceStable(items, func(i, j int) bool {
					if (items[i].UserEvent != nil) != (items[j].UserEvent != nil) {
						return items[i].UserEvent != nil
					}
					return items[i].StartTime.Before(items[j].StartTime)
				})
				date := items[0].StartTime
				ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(8))).Children(func() {
					ui.Text(calendarFormatFullDate(st.c.Locale(), date)).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(14), s.FontWeight(s.Semibold),
						s.TextColor(iui.Dim),
					))
					for _, res := range items {
						item := res
						switch {
						case item.UserEvent != nil:
							ev := *item.UserEvent
							st.eventTile(ev, false)
						case item.NotableDay != nil:
							st.notableResultCard(*item.NotableDay)
						}
					}
				})
			}
		})
	})
}

func (st *calendarState) notableResultCard(day network.NotableDay) {
	locale := st.c.Locale()
	name := calendarNotableName(locale, day)
	btn := ui.ButtonBase().Label(name).Style(s.Of(
		s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(10),
		s.Padding(12, 12), s.Radius(12), s.Background(iui.WarningTint),
		s.Hover(s.Background(iui.PillBg)), cardMotion,
	))
	key := day.OccurrenceKey
	btn.OnClick(func() {
		if key != "" {
			st.openNotableDetail(key)
		}
	})
	btn.Children(func() {
		iui.GlyphIcon(icons.MaterialCelebration).Element(18).Style(s.Of(s.Width(18), s.Height(18), s.TextColor(iui.Warning), s.NoShrink(true)))
		ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
			ui.Text(name).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(13.5), s.FontWeight(s.Semibold),
				s.TextColor(iui.BaseContent), s.SingleLine(true),
			))
			if !day.Date.IsZero() {
				ui.Text(calendarFormatMonthDay(locale, day.Date)).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(11.5), s.TextColor(iui.Dim),
				))
			}
			if len(day.Tags) > 0 {
				ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Wrap(true), s.Gap(4), s.PaddingTop(2))).Children(func() {
					for _, tag := range day.Tags {
						iui.Chip(calendarNotableTagLabel(tag))
					}
				})
			}
		})
		iui.GlyphIcon(icons.MaterialChevronRight).Element(18).Style(s.Of(s.Width(18), s.Height(18), s.TextColor(iui.Faint), s.NoShrink(true)))
	})
}

func calendarChoiceChip(label string, icon iui.Icon, active func() bool, onClick func()) ui.Element {
	on := active()
	bg := iui.CardBg
	ink := iui.Dim
	if on {
		bg = iui.RailActiveBg
		ink = iui.RailActiveInk
	}
	btn := ui.ButtonBase().Label(label).Style(s.Of(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6),
		s.Padding(6, 12), s.Radius(iui.RadiusCapsule),
		s.Background(bg), s.TextColor(ink),
		s.Font(iui.FontSans), s.FontSize(12.5), s.FontWeight(s.Medium),
		s.Hover(s.Background(iui.PillBg)), cardMotion,
	))
	btn.OnClick(onClick)
	btn.Children(func() {
		icon.Element(15).Style(s.Of(s.Width(15), s.Height(15), s.TextColor(ink)))
		ui.Text(label).Style(s.Of(
			s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(ink),
		))
	})
	return btn
}

func (st *calendarState) filterModal() {
	iui.Dialog(st.filtersOpen, iui.DialogOptions{
		Title:      locales.EventHubFilters(),
		CloseLabel: locales.Close(),
		MaxWidth:   440,
		Height:     640,
	}, func() {
		ui.Dynamic(func() {
			mode := st.mode.Get()
			selected := st.selected.Get()
			focused := st.focused.Get()
			includeNotable := st.includeNotable.Get()
			usedTags := st.usedTags.Get()
			selectedTags := st.selectedTags.Get()
			notableTag := st.notableTag.Get()
			locale := st.c.Locale()

			ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(16, 16, 24, 16), s.Gap(16))).Children(func() {
				// View mode.
				ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Wrap(true), s.Gap(6))).Children(func() {
					for _, m := range []struct {
						key, label string
					}{
						{"day", locales.EventHubViewDay()},
						{"week", locales.EventHubViewWeek()},
						{"month", locales.EventHubViewMonth()},
					} {
						opt := m
						ui.Box().Style(s.Of(s.Grow(1))).Children(func() {
							calendarChoiceChip(opt.label, iui.GlyphIcon(icons.MaterialCalendarMonth),
								func() bool { return mode == opt.key },
								func() { st.mode.Set(opt.key) })
						})
					}
				})

				// Month picker.
				ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(6))).Children(func() {
					ui.Text(calendarFormatMonthYear(locale, focused)).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(14), s.FontWeight(s.Bold), s.TextColor(iui.BaseContent),
					))
					cal := ui.Calendar(st.selected)
					cal.Label(locales.EventHubSelectedDate())
					cal.Style(s.Of(s.Width(s.Fill), s.AlignSelf(s.Center)))
					cal.OnChoose(func(day time.Time) {
						st.selectDay(day)
						st.focused.Set(time.Date(day.Year(), day.Month(), 1, 0, 0, 0, 0, day.Location()))
						st.filtersOpen.Set(false)
					})
				})

				// Include notable days toggle.
				ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(2))).Children(func() {
					calendarChoiceChip(locales.EventHubIncludeNotableDays(), iui.GlyphIcon(icons.MaterialCelebration),
						func() bool { return includeNotable },
						func() { st.includeNotable.Set(!st.includeNotable.Peek()) })
					ui.Text(locales.EventHubIncludeNotableDaysDesc()).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim),
					))
				})

				if len(usedTags) > 0 || len(selectedTags) > 0 {
					ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(8))).Children(func() {
						ui.Text(locales.EventHubFilterByTags()).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(iui.Dim),
						))
						ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Wrap(true), s.Gap(6))).Children(func() {
							all := append([]string(nil), usedTags...)
							for _, t := range selectedTags {
								if !slices.Contains(all, t) {
									all = append(all, t)
								}
							}
							sort.Strings(all)
							for _, tag := range all {
								t := tag
								calendarChoiceChip(t, iui.GlyphIcon(icons.MaterialSell),
									func() bool { return slices.Contains(selectedTags, t) },
									func() { st.toggleTag(t) })
							}
						})
					})
				}

				ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(8))).Children(func() {
					ui.Text(locales.EventHubNotableDayType()).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(iui.Dim),
					))
					ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Wrap(true), s.Gap(6))).Children(func() {
						for tag := 0; tag <= 4; tag++ {
							value := tag
							calendarChoiceChip(calendarNotableTagLabel(value), iui.GlyphIcon(icons.MaterialCelebration),
								func() bool { return notableTag == value },
								func() { st.setNotableTag(value) })
						}
					})
				})

				if len(selectedTags) > 0 || notableTag >= 0 {
					ui.Row().Style(s.Of(s.Direction(s.Horizontal))).Children(func() {
						iui.Button(locales.EventHubClearFilters(), iui.ButtonOptions{
							Kind: iui.KindQuiet,
							Size: iui.SizeSmall,
							OnClick: func() {
								st.selectedTags.Set([]string{})
								st.notableTag.Set(-1)
								st.runSearch()
							},
						})
					})
				}

				ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(4), s.PaddingTop(4))).Children(func() {
					ui.Text(locales.EventHubSelectedDate()).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(iui.Dim),
					))
					ui.Row().Style(s.Of(
						s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center),
						s.Justify(s.SpaceBetween), s.Gap(8),
					)).Children(func() {
						ui.Text(calendarFormatFullDate(locale, selected)).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(13.5), s.TextColor(iui.BaseContent),
						))
						iui.Button(locales.EventHubToday(), iui.ButtonOptions{
							Kind:    iui.KindQuiet,
							Size:    iui.SizeXSmall,
							OnClick: st.jumpToToday,
						})
					})
				})
			})
		})
	})
}

func (st *calendarState) notableModal() {
	iui.Dialog(st.notableOpen, iui.DialogOptions{
		Title:      locales.EventNotableDays(),
		CloseLabel: locales.Close(),
		MaxWidth:   420,
		MaxHeight:  480,
	}, func() {
		ui.Dynamic(func() {
			if st.notableLoading.Get() {
				ui.Box().Style(s.Of(s.Padding(24), s.Align(s.Center))).Children(func() {
					ui.Text(locales.Loading()).Style(s.Of(s.Font(iui.FontSans), s.FontSize(13), s.TextColor(iui.Dim)))
				})
				return
			}
			if errText := st.notableErr.Get(); errText != "" {
				iui.EmptyState(iui.EmptyStateOptions{
					Icon:  iui.GlyphIcon(icons.MaterialWarning),
					Title: locales.EventHubFailedToLoadNotableDay(),
					Body:  errText,
				})
				return
			}
			detail := st.notableDetail.Get()
			if detail == nil {
				return
			}
			locale := st.c.Locale()
			name := calendarNotableName(locale, *detail)
			ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(20), s.Gap(10))).Children(func() {
				ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(10))).Children(func() {
					iui.GlyphIcon(icons.MaterialCelebration).Element(24).Style(s.Of(s.Width(24), s.Height(24), s.TextColor(iui.Warning)))
					ui.Text(name).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(18), s.FontWeight(s.Bold),
						s.TextColor(iui.BaseContent), s.Grow(1), s.MinWidth(0),
					))
				})
				if !detail.Date.IsZero() {
					ui.Text(calendarFormatFullDate(locale, detail.Date)).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(13), s.TextColor(iui.Dim),
					))
				}
				if desc := strings.TrimSpace(detail.Description); desc != "" {
					ui.Text(desc).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(13.5), s.LineHeight(1.5), s.TextColor(iui.BaseContent),
					))
				}
				if len(detail.Tags) > 0 {
					ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Wrap(true), s.Gap(6))).Children(func() {
						for _, tag := range detail.Tags {
							iui.Chip(calendarNotableTagLabel(tag))
						}
					})
				}
				if len(detail.Holidays) > 0 {
					ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Wrap(true), s.Gap(6))).Children(func() {
						for _, h := range detail.Holidays {
							iui.Chip(calendarHolidayLabel(h))
						}
					})
				}
			})
		})
	})
}
