package app

import (
	"sort"
	"strconv"
	"strings"
	"time"

	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf/blueprints/iui"
	"src.solsynth.dev/islandui/iuf/i18n"
	"src.solsynth.dev/islandui/iuf/icons"
	s "src.solsynth.dev/islandui/iuf/style"
	"src.solsynth.dev/islandui/iuf/ui"
	"src.solsynth.dev/islandui/iuf/ui/netimage"
)

func calendarDateOnly(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, t.Location())
}

func sameCalendarDate(a, b time.Time) bool {
	ay, am, ad := a.Date()
	by, bm, bd := b.Date()
	return ay == by && am == bm && ad == bd
}

func sameCalendarMonth(a, b time.Time) bool {
	return a.Year() == b.Year() && a.Month() == b.Month()
}

func calendarFormatMonthYear(locale string, t time.Time) string {
	return i18n.FormatDate(locale, t, i18n.DateOptions{Skeleton: "yMMMM"})
}

func calendarFormatFullDate(locale string, t time.Time) string {
	return i18n.FormatDate(locale, t, i18n.DateOptions{Skeleton: "yMMMMEEEEd"})
}

func calendarFormatMonthDay(locale string, t time.Time) string {
	return i18n.FormatDate(locale, t, i18n.DateOptions{Skeleton: "MMMd"})
}

func calendarWeekdayName(locale string, t time.Time) string {
	return i18n.FormatDate(locale, t, i18n.DateOptions{Skeleton: "EEEE"})
}

func calendarWeekdayShort(locale string, t time.Time) string {
	return i18n.FormatDate(locale, t, i18n.DateOptions{Skeleton: "EEE"})
}

func calendarWeekStart(day time.Time) time.Time {
	d := calendarDateOnly(day)
	offset := (int(d.Weekday()) + 6) % 7
	return d.AddDate(0, 0, -offset)
}

func calendarWeekOfMonth(day time.Time) int {
	first := time.Date(day.Year(), day.Month(), 1, 0, 0, 0, 0, day.Location())
	weekday := (int(first.Weekday()) + 6) % 7
	return (day.Day()+weekday-1)/7 + 1
}

func calendarEntryForDay(entries []network.EventCalendarEntry, day time.Time) *network.EventCalendarEntry {
	for i := range entries {
		if sameCalendarDate(entries[i].Date, day) {
			return &entries[i]
		}
	}
	return nil
}

func calendarEventsForDay(entries []network.EventCalendarEntry, day time.Time) []network.UserCalendarEvent {
	d := calendarDateOnly(day)
	seen := map[string]bool{}
	var events []network.UserCalendarEvent
	for _, entry := range entries {
		for _, event := range entry.UserEvents {
			start := calendarDateOnly(event.StartTime)
			end := calendarDateOnly(event.EndTime)
			if d.Before(start) || d.After(end) {
				continue
			}
			if seen[event.ID] {
				continue
			}
			seen[event.ID] = true
			events = append(events, event)
		}
	}
	sort.SliceStable(events, func(i, j int) bool {
		if events[i].IsAllDay != events[j].IsAllDay {
			return events[i].IsAllDay
		}
		return events[i].StartTime.Before(events[j].StartTime)
	})
	return events
}

func calendarNotableName(locale string, day network.NotableDay) string {
	key := strings.TrimSpace(day.LocalizableKey)
	if key != "" {
		if _, _, ok := locales.Catalog.Message(locale, key); ok {
			return locales.Catalog.Format(locale, key, nil)
		}
	}
	return day.DisplayName()
}

func calendarHolidayLabel(kind int) string {
	switch kind {
	case network.NotableHolidayPublic:
		return locales.HolidayPublic()
	case network.NotableHolidayBank:
		return locales.HolidayBank()
	case network.NotableHolidaySchool:
		return locales.HolidaySchool()
	case network.NotableHolidayAuthorities:
		return locales.HolidayAuthorities()
	case network.NotableHolidayOptional:
		return locales.HolidayOptional()
	case network.NotableHolidayObservance:
		return locales.HolidayObservance()
	default:
		return locales.HolidayOther()
	}
}

func calendarNotableTagLabel(tag int) string {
	switch tag {
	case network.NotableDayTagHoliday:
		return locales.EventHubNotableHoliday()
	case network.NotableDayTagEvent:
		return locales.EventHubNotableEvent()
	case network.NotableDayTagAnniversary:
		return locales.EventHubNotableAnniversary()
	case network.NotableDayTagMemorial:
		return locales.EventHubNotableMemorial()
	case network.NotableDayTagFestival:
		return locales.EventHubNotableFestival()
	default:
		return strconv.Itoa(tag)
	}
}

func calendarCheckInShortLabel(level int) string {
	switch level {
	case 0:
		return locales.CheckInResultT0()
	case 1:
		return locales.CheckInResultT1()
	case 2:
		return locales.CheckInResultT2()
	case 3:
		return locales.CheckInResultT3()
	case 4:
		return locales.CheckInResultT4()
	default:
		return locales.CheckInResultT4()
	}
}

func calendarVisibilityIcon(visibility int) iui.Icon {
	switch visibility {
	case network.EventVisibilityPublic:
		return iui.GlyphIcon(icons.MaterialPublic)
	case network.EventVisibilityFriends:
		return iui.GlyphIcon(icons.MaterialGroup)
	default:
		return iui.GlyphIcon(icons.MaterialLock)
	}
}

func calendarVisibilityColor(visibility int) s.Color {
	switch visibility {
	case network.EventVisibilityPublic:
		return iui.Primary
	case network.EventVisibilityFriends:
		return iui.Secondary
	default:
		return iui.Dim
	}
}

func calendarVisibilityLabel(visibility int) string {
	switch visibility {
	case network.EventVisibilityPublic:
		return locales.VisibilityPublic()
	case network.EventVisibilityFriends:
		return locales.VisibilityFriends()
	default:
		return locales.VisibilityPrivate()
	}
}

func calendarVisibilityDescription(visibility int) string {
	switch visibility {
	case network.EventVisibilityPublic:
		return locales.VisibilityPublicDescription()
	case network.EventVisibilityFriends:
		return locales.VisibilityFriendsDescription()
	default:
		return locales.VisibilityPrivateDescription()
	}
}

func calendarEventTimeText(locale string, event network.UserCalendarEvent) string {
	if event.IsAllDay {
		return locales.EventAllDay()
	}
	start := event.StartTime.Local()
	end := event.EndTime.Local()
	if sameCalendarDate(start, end) {
		return start.Format("15:04") + " – " + end.Format("15:04")
	}
	return calendarFormatMonthDay(locale, start) + " " + start.Format("15:04") + " – " +
		calendarFormatMonthDay(locale, end) + " " + end.Format("15:04")
}

func calendarEventTimeRange(event network.UserCalendarEvent) string {
	if event.IsAllDay {
		return locales.EventAllDay()
	}
	start := event.StartTime.Local()
	end := event.EndTime.Local()
	if sameCalendarDate(start, end) {
		return start.Format("15:04") + " – " + end.Format("15:04")
	}
	return calendarFormatFullDate(ui.Current().Locale(), start) + " " + start.Format("15:04") + " – " +
		calendarFormatFullDate(ui.Current().Locale(), end) + " " + end.Format("15:04")
}

func calendarRecurrenceLabel(rec *network.RecurrencePattern) string {
	if rec == nil || rec.Frequency == network.RecurrenceNone {
		return ""
	}
	var freq string
	switch rec.Frequency {
	case network.RecurrenceDaily:
		freq = locales.RecurrenceDaily()
	case network.RecurrenceWeekly:
		freq = locales.RecurrenceWeekly()
	case network.RecurrenceMonthly:
		freq = locales.RecurrenceMonthly()
	case network.RecurrenceYearly:
		freq = locales.RecurrenceYearly()
	default:
		return ""
	}
	if rec.Interval > 1 {
		return freq + " (" + strconv.Itoa(rec.Interval) + ")"
	}
	return freq
}

func eventBackgroundURL(server string, f *network.File) string {
	if f == nil {
		return ""
	}
	return network.FileURL(server, f.ID, f.URL)
}

func calendarFileImage(server string, f *network.File, size float32) {
	if f == nil {
		return
	}
	url := network.FileURL(server, f.ID, f.URL)
	if strings.TrimSpace(url) == "" {
		return
	}
	src := netimage.Load(url, netimage.Options{MaxSide: int(size * 2)})
	ui.Dynamic(func() {
		if v := src.Get(); v != nil {
			if bm, ok := v.(*ui.Bitmap); ok && bm != nil {
				ui.Image(bm).Fit(ui.Cover).Style(s.Of(s.Width(size), s.Height(size)))
			}
		}
	})
}

func calendarParseTags(raw string) []string {
	seen := map[string]bool{}
	var out []string
	for _, part := range strings.Split(raw, ",") {
		tag := strings.ToLower(strings.TrimSpace(part))
		if tag == "" || seen[tag] {
			continue
		}
		seen[tag] = true
		out = append(out, tag)
	}
	sort.Strings(out)
	return out
}

func calendarHeaderIcon(label string, icon iui.Icon, onClick func()) ui.Element {
	btn := ui.ButtonBase().Label(label).Tooltip(label).
		TooltipPlacement(ui.Placement{Side: ui.SideBottom, Align: s.Center, Offset: 6}).
		Style(s.Of(
			s.Width(40), s.Height(40), s.NoShrink(true), s.Radius(20),
			s.Align(s.Center), s.Justify(s.Center),
			s.Background(s.Transparent), s.TextColor(iui.BaseContent),
			s.Hover(s.Background(iui.PillBg)),
			s.Pressed(s.Background(iui.Base300)),
			headerMotion,
		))
	if onClick != nil {
		btn.OnClick(onClick)
	}
	btn.Children(func() {
		icon.Element(21).Style(s.Of(s.Width(21), s.Height(21), s.TextColor(iui.BaseContent)))
	})
	return btn
}

func calendarOccurrenceDates(start time.Time, rec *network.RecurrencePattern, maxItems int) []time.Time {
	if rec == nil || rec.Frequency == network.RecurrenceNone || maxItems <= 0 {
		return nil
	}
	interval := rec.Interval
	if interval < 1 {
		interval = 1
	}
	limit := maxItems
	if rec.Occurrences != nil && *rec.Occurrences > 0 && *rec.Occurrences < limit {
		limit = *rec.Occurrences
	}
	out := []time.Time{start}
	cur := start
	for len(out) < limit {
		next := calendarNextOccurrence(cur, start, rec, interval)
		if next.IsZero() {
			break
		}
		if rec.EndDate != nil && next.After(*rec.EndDate) {
			break
		}
		out = append(out, next)
		cur = next
	}
	return out
}

func calendarNextOccurrence(cur, anchor time.Time, rec *network.RecurrencePattern, interval int) time.Time {
	switch rec.Frequency {
	case network.RecurrenceDaily:
		return cur.AddDate(0, 0, interval)
	case network.RecurrenceWeekly:
		weekdays := map[time.Weekday]bool{}
		for _, name := range rec.DaysOfWeek {
			if wd, ok := calendarWeekdayFromName(name); ok {
				weekdays[wd] = true
			}
		}
		if len(weekdays) == 0 {
			weekdays[anchor.Weekday()] = true
		}
		anchorWeek := calendarWeekStart(anchor)
		candidate := cur.AddDate(0, 0, 1)
		for range 4000 {
			if candidate.After(anchor) && weekdays[candidate.Weekday()] {
				weeks := int(calendarWeekStart(candidate).Sub(anchorWeek).Hours()/24) / 7
				if weeks%interval == 0 {
					return candidate
				}
			}
			candidate = candidate.AddDate(0, 0, 1)
		}
		return time.Time{}
	case network.RecurrenceMonthly:
		return calendarAddMonthsClamped(cur, interval)
	case network.RecurrenceYearly:
		return calendarAddMonthsClamped(cur, interval*12)
	default:
		return time.Time{}
	}
}

func calendarWeekdayFromName(name string) (time.Weekday, bool) {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "monday":
		return time.Monday, true
	case "tuesday":
		return time.Tuesday, true
	case "wednesday":
		return time.Wednesday, true
	case "thursday":
		return time.Thursday, true
	case "friday":
		return time.Friday, true
	case "saturday":
		return time.Saturday, true
	case "sunday":
		return time.Sunday, true
	default:
		return time.Sunday, false
	}
}

func calendarAddMonthsClamped(date time.Time, months int) time.Time {
	y, m, d := date.Date()
	total := int(m) - 1 + months
	year := y + total/12
	month := total%12 + 1
	if month <= 0 {
		month += 12
		year--
	}
	last := time.Date(year, time.Month(month)+1, 0, 0, 0, 0, 0, date.Location()).Day()
	if d > last {
		d = last
	}
	return time.Date(year, time.Month(month), d, date.Hour(), date.Minute(), date.Second(), date.Nanosecond(), date.Location())
}
