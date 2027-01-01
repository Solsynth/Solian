package app

import (
	"context"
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

type calendarEditor struct {
	app *App
	c   *ui.Context

	open        *ui.Signal[bool]
	editing     *ui.Signal[*network.UserCalendarEvent]
	initialDate *ui.Signal[time.Time]

	title       *ui.Signal[string]
	location    *ui.Signal[string]
	description *ui.Signal[string]
	tags        *ui.Signal[string]
	start       *ui.Signal[time.Time]
	end         *ui.Signal[time.Time]
	allDay      *ui.Signal[bool]
	visibility  *ui.Signal[int]

	recFreq        *ui.Signal[int]
	recInterval    *ui.Signal[string]
	recEndMode     *ui.Signal[int]
	recEndDate     *ui.Signal[time.Time]
	recOccurrences *ui.Signal[string]
	recWeekdays    *ui.Signal[[]string]

	saving        *ui.Signal[bool]
	confirmDelete *ui.Signal[bool]

	onSaved   func()
	onDeleted func()
}

func newCalendarEditor(a *App, c *ui.Context) *calendarEditor {
	return &calendarEditor{
		app:            a,
		c:              c,
		open:           ui.NewSignal(false),
		editing:        ui.NewSignalFunc[*network.UserCalendarEvent](nil, nil),
		initialDate:    ui.NewSignalFunc(time.Time{}, nil),
		title:          ui.NewSignal(""),
		location:       ui.NewSignal(""),
		description:    ui.NewSignal(""),
		tags:           ui.NewSignal(""),
		start:          ui.NewSignal(time.Time{}),
		end:            ui.NewSignal(time.Time{}),
		allDay:         ui.NewSignal(false),
		visibility:     ui.NewSignal(network.EventVisibilityPrivate),
		recFreq:        ui.NewSignal(network.RecurrenceNone),
		recInterval:    ui.NewSignal("1"),
		recEndMode:     ui.NewSignal(0),
		recEndDate:     ui.NewSignal(time.Time{}),
		recOccurrences: ui.NewSignal("1"),
		recWeekdays:    ui.NewSignalFunc([]string{}, nil),
		saving:         ui.NewSignal(false),
		confirmDelete:  ui.NewSignal(false),
	}
}

func (ed *calendarEditor) openEditor(ev *network.UserCalendarEvent, date time.Time) {
	if date.IsZero() {
		date = ed.c.Now()
	}
	date = calendarDateOnly(date)
	ed.initialDate.Set(date)
	if ev != nil {
		cp := *ev
		if ev.Recurrence != nil {
			rec := *ev.Recurrence
			cp.Recurrence = &rec
		}
		ed.editing.Set(&cp)
	} else {
		ed.editing.Set(nil)
	}
	ed.open.Set(true)
}

func (ed *calendarEditor) modal() {
	ui.Effect(func() {
		if !ed.open.Get() {
			return
		}
		ed.saving.Set(false)
		ev := ed.editing.Get()
		if ev != nil {
			ed.title.Set(ev.Title)
			ed.location.Set(ev.Location)
			ed.description.Set(ev.Description)
			ed.tags.Set(strings.Join(ev.Tags, ", "))
			start := ev.StartTime.Local()
			end := ev.EndTime.Local()
			if start.IsZero() {
				start = calendarDateOnly(ed.c.Now())
			}
			if end.IsZero() {
				end = start.Add(time.Hour)
			}
			ed.start.Set(start)
			ed.end.Set(end)
			ed.allDay.Set(ev.IsAllDay)
			ed.visibility.Set(ev.Visibility)
			freq := network.RecurrenceNone
			interval := "1"
			endMode := 0
			endDate := time.Time{}
			occurrences := "1"
			weekdays := []string{}
			if ev.Recurrence != nil {
				freq = ev.Recurrence.Frequency
				if ev.Recurrence.Interval > 0 {
					interval = strconv.Itoa(ev.Recurrence.Interval)
				}
				if ev.Recurrence.EndDate != nil {
					endMode = 1
					endDate = *ev.Recurrence.EndDate
				}
				if ev.Recurrence.Occurrences != nil && *ev.Recurrence.Occurrences > 0 {
					endMode = 2
					occurrences = strconv.Itoa(*ev.Recurrence.Occurrences)
				}
				weekdays = append([]string(nil), ev.Recurrence.DaysOfWeek...)
			}
			ed.recFreq.Set(freq)
			ed.recInterval.Set(interval)
			ed.recEndMode.Set(endMode)
			ed.recEndDate.Set(endDate)
			ed.recOccurrences.Set(occurrences)
			ed.recWeekdays.Set(weekdays)
			return
		}
		date := calendarDateOnly(ed.initialDate.Get())
		if date.IsZero() {
			date = calendarDateOnly(ed.c.Now())
		}
		loc := date.Location()
		ed.title.Set("")
		ed.location.Set("")
		ed.description.Set("")
		ed.tags.Set("")
		ed.start.Set(time.Date(date.Year(), date.Month(), date.Day(), 9, 0, 0, 0, loc))
		ed.end.Set(time.Date(date.Year(), date.Month(), date.Day(), 10, 0, 0, 0, loc))
		ed.allDay.Set(false)
		ed.visibility.Set(network.EventVisibilityPrivate)
		ed.recFreq.Set(network.RecurrenceNone)
		ed.recInterval.Set("1")
		ed.recEndMode.Set(0)
		ed.recEndDate.Set(date)
		ed.recOccurrences.Set("1")
		ed.recWeekdays.Set([]string{})
	})

	ed.confirmDeleteModal()

	ui.Dynamic(func() {
		editing := ed.editing.Get() != nil
		title := locales.CalendarEventCreate()
		if editing {
			title = locales.CalendarEventUpdate()
		}
		iui.Dialog(ed.open, iui.DialogOptions{
			Title:      title,
			CloseLabel: locales.Close(),
			MaxWidth:   560,
			MaxHeight:  720,
			Trailing: func() {
				ui.Dynamic(func() {
					if ed.editing.Get() != nil {
						iui.Button(locales.Delete(), iui.ButtonOptions{
							Kind:    iui.KindDanger,
							Size:    iui.SizeSmall,
							OnClick: func() { ed.confirmDelete.Set(true) },
						})
					}
					label := locales.Create()
					if ed.editing.Get() != nil {
						label = locales.Update()
					}
					iui.ButtonPrimary(label, iui.ButtonOptions{
						Size:     iui.SizeSmall,
						Disabled: ed.saving.Get(),
						OnClick:  ed.save,
					})
				})
			},
		}, func() {
			ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(16, 18, 24, 18), s.Gap(14))).Children(func() {
				iui.TextField(ed.title, iui.FieldOptions{
					Label:       locales.EventTitle(),
					Placeholder: locales.EventTitleHint(),
				})
				iui.TextField(ed.location, iui.FieldOptions{
					Label:       locales.EventLocation(),
					Placeholder: locales.EventLocationHint(),
				})
				iui.TextArea(ed.description, iui.FieldOptions{
					Label:       locales.EventDescription(),
					Placeholder: locales.EventDescriptionHint(),
				})

				// All-day toggle.
				ui.Row().Style(s.Of(
					s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center),
					s.Justify(s.SpaceBetween), s.Gap(12),
				)).Children(func() {
					ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
						ui.Text(locales.EventAllDay()).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(13.5), s.FontWeight(s.Semibold),
							s.TextColor(iui.BaseContent),
						))
						ui.Text(locales.EventAllDayDescription()).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim),
						))
					})
					ui.Switch(ed.allDay, "")
				})

				// Date and time.
				ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(10))).Children(func() {
					ui.Text(locales.EventDateTime()).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(iui.Dim),
					))
					ui.Field(locales.EventStartTime(), func() {
						ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8))).Children(func() {
							ui.DateInput(ed.start).Style(s.Of(s.BorderWidth(0)))
							ui.Dynamic(func() {
								if ed.allDay.Get() {
									return
								}
								ui.TimeInput(ed.start).Label(locales.EventStartTime()).Style(s.Of(s.BorderWidth(0)))
							})
						})
					})
					ui.Field(locales.EventEndTime(), func() {
						ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8))).Children(func() {
							ui.DateInput(ed.end).Style(s.Of(s.BorderWidth(0)))
							ui.Dynamic(func() {
								if ed.allDay.Get() {
									return
								}
								ui.TimeInput(ed.end).Label(locales.EventEndTime()).Style(s.Of(s.BorderWidth(0)))
							})
						})
					})
				})

				// Visibility.
				ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(8))).Children(func() {
					ui.Text(locales.EventVisibility()).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(iui.Dim),
					))
					ui.Dynamic(func() {
						cur := ed.visibility.Get()
						ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Wrap(true), s.Gap(6))).Children(func() {
							for _, vis := range []int{
								network.EventVisibilityPrivate,
								network.EventVisibilityFriends,
								network.EventVisibilityPublic,
							} {
								v := vis
								calendarChoiceChip(calendarVisibilityLabel(v), calendarVisibilityIcon(v),
									func() bool { return cur == v },
									func() { ed.visibility.Set(v) })
							}
						})
						ui.Text(calendarVisibilityDescription(cur)).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim),
						))
					})
				})

				// Tags.
				iui.TextField(ed.tags, iui.FieldOptions{
					Label:       locales.EventTagsLabel(),
					Placeholder: locales.EventTagsHint(),
					Hint:        locales.EventTagsHelper(),
				})
				ui.Dynamic(func() {
					tags := calendarParseTags(ed.tags.Get())
					if len(tags) == 0 {
						return
					}
					ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Wrap(true), s.Gap(4))).Children(func() {
						for _, tag := range tags {
							iui.Chip(tag)
						}
					})
				})

				// Recurrence.
				ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(8))).Children(func() {
					ui.Text(locales.EventRecurrence()).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(iui.Dim),
					))
					ui.Dynamic(func() {
						freq := ed.recFreq.Get()
						ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Wrap(true), s.Gap(6))).Children(func() {
							for _, opt := range []struct {
								value int
								label string
							}{
								{network.RecurrenceNone, locales.RecurrenceNone()},
								{network.RecurrenceDaily, locales.RecurrenceDaily()},
								{network.RecurrenceWeekly, locales.RecurrenceWeekly()},
								{network.RecurrenceMonthly, locales.RecurrenceMonthly()},
								{network.RecurrenceYearly, locales.RecurrenceYearly()},
							} {
								o := opt
								calendarChoiceChip(o.label, iui.GlyphIcon(icons.MaterialRepeat),
									func() bool { return freq == o.value },
									func() {
										ed.recFreq.Set(o.value)
										if o.value == network.RecurrenceWeekly && len(ed.recWeekdays.Peek()) == 0 {
											ed.recWeekdays.Set([]string{calendarWeekdayNameFromTime(ed.start.Peek())})
										}
									})
							}
						})

						if freq == network.RecurrenceWeekly {
							ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(6), s.PaddingTop(4))).Children(func() {
								ui.Text(locales.RecurrenceDaysOfWeek()).Style(s.Of(
									s.Font(iui.FontSans), s.FontSize(12.5), s.FontWeight(s.Semibold),
									s.TextColor(iui.Dim),
								))
								selected := ed.recWeekdays.Get()
								locale := ed.c.Locale()
								monday := time.Date(2024, 1, 1, 0, 0, 0, 0, time.Local)
								ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Wrap(true), s.Gap(6))).Children(func() {
									for i, name := range calendarWeekdayNames() {
										n := name
										label := calendarWeekdayShort(locale, monday.AddDate(0, 0, i))
										on := false
										for _, d := range selected {
											if strings.EqualFold(d, n) {
												on = true
											}
										}
										calendarChoiceChip(label, iui.GlyphIcon(icons.MaterialCalendarMonth),
											func() bool { return on },
											func() { ed.toggleWeekday(n) })
									}
								})
							})
						}

						if freq != network.RecurrenceNone {
							ui.Row().Style(s.Of(
								s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(8),
							)).Children(func() {
								ui.Text(locales.RecurrenceEvery()).Style(s.Of(
									s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.Dim),
								))
								ui.Box().Style(s.Of(s.Width(84))).Children(func() {
									iui.TextField(ed.recInterval, iui.FieldOptions{Size: iui.FieldSmall})
								})
								unit := locales.RecurrenceDays()
								switch freq {
								case network.RecurrenceWeekly:
									unit = locales.RecurrenceWeeks()
								case network.RecurrenceMonthly:
									unit = locales.RecurrenceMonths()
								case network.RecurrenceYearly:
									unit = locales.RecurrenceYears()
								}
								ui.Text(unit).Style(s.Of(
									s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.Dim),
								))
							})

							ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Wrap(true), s.Gap(6))).Children(func() {
								endMode := ed.recEndMode.Get()
								for _, opt := range []struct {
									value int
									label string
								}{
									{0, locales.RecurrenceEndsNone()},
									{1, locales.RecurrenceEndsOnDate()},
									{2, locales.RecurrenceEndsAfter()},
								} {
									o := opt
									calendarChoiceChip(o.label, iui.GlyphIcon(icons.MaterialToday),
										func() bool { return endMode == o.value },
										func() { ed.recEndMode.Set(o.value) })
								}
							})
							ui.Dynamic(func() {
								switch ed.recEndMode.Get() {
								case 1:
									ui.DateInput(ed.recEndDate).Style(s.Of(s.BorderWidth(0)))
								case 2:
									ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8))).Children(func() {
										ui.Box().Style(s.Of(s.Width(96))).Children(func() {
											iui.TextField(ed.recOccurrences, iui.FieldOptions{Size: iui.FieldSmall})
										})
										ui.Text(locales.RecurrenceTimes()).Style(s.Of(
											s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.Dim),
										))
									})
								}
							})
							ui.Dynamic(func() {
								rec := ed.recurrenceDraft()
								if rec == nil {
									return
								}
								occurrences := calendarOccurrenceDates(ed.start.Get(), rec, 3)
								if len(occurrences) == 0 {
									return
								}
								ui.Column().Style(s.Of(
									s.Width(s.Fill), s.Padding(10, 12), s.Gap(4), s.Radius(12),
									s.Background(iui.CardBg),
								)).Children(func() {
									ui.Text(locales.RecurrencePreview()).Style(s.Of(
										s.Font(iui.FontSans), s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(iui.Dim),
									))
									locale := ed.c.Locale()
									for _, occ := range occurrences {
										ui.Text(calendarFormatFullDate(locale, occ) + " " + occ.Format("15:04")).Style(s.Of(
											s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.BaseContent),
										))
									}
								})
							})
						}
					})
				})

				ui.Box().Style(s.Of(s.Height(8)))
			})
		})
	})
}

func (ed *calendarEditor) confirmDeleteModal() {
	iui.ConfirmAction(ed.confirmDelete, iui.ConfirmOptions{
		Title:        locales.CalendarEventDelete(),
		Body:         locales.CalendarEventDeleteConfirm(),
		Action:       locales.Delete(),
		CancelLabel:  locales.Cancel(),
		WorkingLabel: locales.Loading(),
		Tone:         iui.ToneDanger,
		Busy:         ed.saving.Get(),
		OnConfirm: func() {
			ed.deleteEditing()
		},
		OnCancel: func() { ed.confirmDelete.Set(false) },
	})
}

func calendarWeekdayNames() []string {
	return []string{"Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday", "Sunday"}
}

func calendarWeekdayNameFromTime(t time.Time) string {
	switch t.Weekday() {
	case time.Monday:
		return "Monday"
	case time.Tuesday:
		return "Tuesday"
	case time.Wednesday:
		return "Wednesday"
	case time.Thursday:
		return "Thursday"
	case time.Friday:
		return "Friday"
	case time.Saturday:
		return "Saturday"
	default:
		return "Sunday"
	}
}

func (ed *calendarEditor) toggleWeekday(name string) {
	cur := append([]string(nil), ed.recWeekdays.Peek()...)
	next := make([]string, 0, len(cur)+1)
	found := false
	for _, d := range cur {
		if strings.EqualFold(d, name) {
			found = true
			continue
		}
		next = append(next, d)
	}
	if !found {
		next = append(next, name)
	}
	ed.recWeekdays.Set(next)
}

func (ed *calendarEditor) recurrenceDraft() *network.RecurrencePattern {
	freq := ed.recFreq.Peek()
	if freq == network.RecurrenceNone {
		return nil
	}
	interval, err := strconv.Atoi(strings.TrimSpace(ed.recInterval.Peek()))
	if err != nil || interval < 1 {
		interval = 1
	}
	rec := &network.RecurrencePattern{Frequency: freq, Interval: interval}
	if freq == network.RecurrenceWeekly {
		if days := ed.recWeekdays.Peek(); len(days) > 0 {
			rec.DaysOfWeek = append([]string(nil), days...)
		}
	}
	switch ed.recEndMode.Peek() {
	case 1:
		d := ed.recEndDate.Peek()
		if !d.IsZero() {
			rec.EndDate = &d
		}
	case 2:
		n, _ := strconv.Atoi(strings.TrimSpace(ed.recOccurrences.Peek()))
		if n > 0 {
			rec.Occurrences = &n
		}
	}
	return rec
}

func (ed *calendarEditor) save() {
	if ed.saving.Peek() {
		return
	}
	c := ed.c
	title := strings.TrimSpace(ed.title.Peek())
	if title == "" {
		showSnackbar(c, locales.CalendarEventTitleRequired())
		return
	}
	start := ed.start.Peek()
	end := ed.end.Peek()
	isAllDay := ed.allDay.Peek()
	if isAllDay {
		sd := calendarDateOnly(start)
		endDay := calendarDateOnly(end)
		start = time.Date(sd.Year(), sd.Month(), sd.Day(), 0, 0, 0, 0, sd.Location())
		end = time.Date(endDay.Year(), endDay.Month(), endDay.Day(), 23, 59, 59, 0, endDay.Location())
	}
	if end.Before(start) {
		showSnackbar(c, locales.CalendarEventEndTimeError())
		return
	}
	mut, ok := ed.app.session.source.(CalendarMutationSource)
	if !ok {
		showSnackbar(c, locales.EventCalendar())
		return
	}
	description := strings.TrimSpace(ed.description.Peek())
	location := strings.TrimSpace(ed.location.Peek())
	tags := calendarParseTags(ed.tags.Peek())
	if tags == nil {
		tags = []string{}
	}
	rec := ed.recurrenceDraft()
	editing := ed.editing.Peek()
	ed.saving.Set(true)
	if editing != nil {
		id := editing.ID
		req := network.UpdateCalendarEventRequest{
			Title:         new(title),
			Description:   new(description),
			Location:      new(location),
			StartTime:     &start,
			EndTime:       &end,
			IsAllDay:      new(isAllDay),
			Visibility:    new(ed.visibility.Peek()),
			SetRecurrence: true,
			Recurrence:    rec,
			Tags:          tags,
		}
		go func() {
			_, err := mut.UpdateCalendarEvent(context.Background(), id, req)
			ed.c.Post(func() {
				ed.saving.Set(false)
				if err != nil {
					showSnackbar(c, err.Error())
					return
				}
				ed.finish()
			})
		}()
		return
	}
	req := network.CreateCalendarEventRequest{
		Title:       title,
		Description: description,
		Location:    location,
		StartTime:   start,
		EndTime:     end,
		IsAllDay:    isAllDay,
		Visibility:  ed.visibility.Peek(),
		Recurrence:  rec,
		Tags:        tags,
	}
	go func() {
		_, err := mut.CreateCalendarEvent(context.Background(), req)
		ed.c.Post(func() {
			ed.saving.Set(false)
			if err != nil {
				showSnackbar(c, err.Error())
				return
			}
			ed.finish()
		})
	}()
}

func (ed *calendarEditor) deleteEditing() {
	if ed.saving.Peek() {
		return
	}
	ev := ed.editing.Peek()
	mut, ok := ed.app.session.source.(CalendarMutationSource)
	if ev == nil || !ok {
		ed.confirmDelete.Set(false)
		return
	}
	ed.saving.Set(true)
	id := ev.ID
	go func() {
		err := mut.DeleteCalendarEvent(context.Background(), id)
		ed.c.Post(func() {
			ed.saving.Set(false)
			ed.confirmDelete.Set(false)
			if err != nil {
				showSnackbar(ed.c, err.Error())
				return
			}
			ed.open.Set(false)
			ed.editing.Set(nil)
			if ed.onDeleted != nil {
				ed.onDeleted()
			}
		})
	}()
}

func (ed *calendarEditor) finish() {
	ed.open.Set(false)
	ed.editing.Set(nil)
	if ed.onSaved != nil {
		ed.onSaved()
	}
}
