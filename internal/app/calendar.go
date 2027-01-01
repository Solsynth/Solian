package app

import (
	"context"
	"errors"
	"fmt"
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
	"src.solsynth.dev/islandui/iuf/ui/netimage"
)

// CalendarSource optionally supplies the event calendar for a month.
type CalendarSource interface {
	GetEventCalendar(ctx context.Context, username string, year, month int, includeNotableDays bool) ([]network.EventCalendarEntry, error)
}

// CalendarMutationSource optionally creates, updates, and deletes calendar
// events for the signed-in account.
type CalendarMutationSource interface {
	CreateCalendarEvent(ctx context.Context, req network.CreateCalendarEventRequest) (network.UserCalendarEvent, error)
	UpdateCalendarEvent(ctx context.Context, id string, req network.UpdateCalendarEventRequest) (network.UserCalendarEvent, error)
	DeleteCalendarEvent(ctx context.Context, id string) error
}

// CalendarSearchSource optionally searches events and notable days, lists used
// tags, and loads a notable day's detail.
type CalendarSearchSource interface {
	SearchCalendarEvents(ctx context.Context, q network.CalendarSearchQuery) ([]network.CalendarSearchResult, error)
	ListUsedCalendarTags(ctx context.Context) ([]string, error)
	GetNotableDayDetail(ctx context.Context, occurrenceKey string) (network.NotableDay, error)
}

// CalendarEventSource optionally fetches a single calendar event by username.
type CalendarEventSource interface {
	GetUserCalendarEvent(ctx context.Context, username, id string) (network.UserCalendarEvent, error)
}

// CalendarSubscriptionSource optionally reads and changes calendar
// subscriptions.
type CalendarSubscriptionSource interface {
	ListCalendarSubscriptions(ctx context.Context) ([]string, error)
	SubscribeToCalendar(ctx context.Context, accountID string) error
	UnsubscribeFromCalendar(ctx context.Context, accountID string) error
}

type calendarState struct {
	app    *App
	c      *ui.Context
	ctx    context.Context
	cancel context.CancelFunc

	name   string
	isSelf bool

	mode           *ui.Signal[string]
	selected       *ui.Signal[time.Time]
	focused        *ui.Signal[time.Time]
	includeNotable *ui.Signal[bool]
	entries        *ui.Signal[[]network.EventCalendarEntry]
	loading        *ui.Signal[bool]
	errMsg         *ui.Signal[string]

	searchOpen     *ui.Signal[bool]
	searchQuery    *ui.Signal[string]
	selectedTags   *ui.Signal[[]string]
	notableTag     *ui.Signal[int]
	searchResults  *ui.Signal[[]network.CalendarSearchResult]
	searchLoading  *ui.Signal[bool]
	searchErr      *ui.Signal[string]
	searchSearched *ui.Signal[bool]
	usedTags       *ui.Signal[[]string]

	filtersOpen *ui.Signal[bool]

	notableOpen    *ui.Signal[bool]
	notableKey     *ui.Signal[string]
	notableDetail  *ui.Signal[*network.NotableDay]
	notableLoading *ui.Signal[bool]
	notableErr     *ui.Signal[string]

	editor *calendarEditor

	gen         int
	searchGen   int
	cancelReq   context.CancelFunc
	cancelQuery context.CancelFunc
}

func newCalendarState(a *App, c *ui.Context, name string) *calendarState {
	now := c.Now()
	today := calendarDateOnly(now)
	isSelf := name == "me" || name == ""
	if !isSelf {
		if me := a.session.me.Peek(); me != nil && strings.EqualFold(strings.TrimSpace(me.Name), name) {
			isSelf = true
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	st := &calendarState{
		app:            a,
		c:              c,
		ctx:            ctx,
		cancel:         cancel,
		name:           name,
		isSelf:         isSelf,
		mode:           ui.NewSignal("month"),
		selected:       ui.NewSignalFunc(today, nil),
		focused:        ui.NewSignalFunc(time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, today.Location()), nil),
		includeNotable: ui.NewSignal(true),
		entries:        ui.NewSignalFunc[[]network.EventCalendarEntry](nil, nil),
		loading:        ui.NewSignal(true),
		errMsg:         ui.NewSignal(""),
		searchOpen:     ui.NewSignal(false),
		searchQuery:    ui.NewSignal(""),
		selectedTags:   ui.NewSignalFunc([]string{}, nil),
		notableTag:     ui.NewSignal(-1),
		searchResults:  ui.NewSignalFunc[[]network.CalendarSearchResult](nil, nil),
		searchLoading:  ui.NewSignal(false),
		searchErr:      ui.NewSignal(""),
		searchSearched: ui.NewSignal(false),
		usedTags:       ui.NewSignalFunc[[]string](nil, nil),
		filtersOpen:    ui.NewSignal(false),
		notableOpen:    ui.NewSignal(false),
		notableKey:     ui.NewSignal(""),
		notableDetail:  ui.NewSignalFunc[*network.NotableDay](nil, nil),
		notableLoading: ui.NewSignal(false),
		notableErr:     ui.NewSignal(""),
	}
	st.editor = newCalendarEditor(a, c)
	st.editor.onSaved = func() { st.reload() }
	st.editor.onDeleted = func() { st.reload() }
	return st
}

func (st *calendarState) reload() {
	f := st.focused.Peek()
	st.fetch(f.Year(), int(f.Month()), st.includeNotable.Peek())
	st.loadTags()
}

func (st *calendarState) fetch(year, month int, includeNotable bool) {
	if st.cancelReq != nil {
		st.cancelReq()
		st.cancelReq = nil
	}
	st.gen++
	gen := st.gen
	src, ok := st.app.session.source.(CalendarSource)
	if !ok {
		st.loading.Set(false)
		st.errMsg.Set("")
		st.entries.Set(nil)
		return
	}
	ctx, cancel := context.WithCancel(st.ctx)
	st.cancelReq = cancel
	st.loading.Set(true)
	st.errMsg.Set("")
	name := st.name
	go func() {
		entries, err := src.GetEventCalendar(ctx, name, year, month, includeNotable)
		st.c.Post(func() {
			if gen != st.gen {
				return
			}
			st.loading.Set(false)
			if err != nil {
				if errors.Is(err, context.Canceled) {
					return
				}
				st.errMsg.Set(err.Error())
				return
			}
			st.entries.Set(entries)
		})
	}()
}

func (st *calendarState) loadTags() {
	if !st.isSelf {
		return
	}
	src, ok := st.app.session.source.(CalendarSearchSource)
	if !ok {
		return
	}
	go func() {
		if tags, err := src.ListUsedCalendarTags(st.ctx); err == nil {
			st.c.Post(func() { st.usedTags.Set(tags) })
		}
	}()
}

func (st *calendarState) hasFilters() bool {
	return strings.TrimSpace(st.searchQuery.Peek()) != "" ||
		len(st.selectedTags.Peek()) > 0 || st.notableTag.Peek() >= 0
}

func (st *calendarState) showingSearch() bool {
	if !st.hasFilters() {
		return false
	}
	return st.searchOpen.Peek() || len(st.selectedTags.Peek()) > 0 || st.notableTag.Peek() >= 0
}

func (st *calendarState) runSearch() {
	q := strings.TrimSpace(st.searchQuery.Peek())
	tags := st.selectedTags.Peek()
	notableTag := st.notableTag.Peek()
	if q == "" && len(tags) == 0 && notableTag < 0 {
		if st.cancelQuery != nil {
			st.cancelQuery()
			st.cancelQuery = nil
		}
		st.searchGen++
		st.searchLoading.Set(false)
		st.searchErr.Set("")
		st.searchSearched.Set(false)
		st.searchResults.Set(nil)
		return
	}
	src, ok := st.app.session.source.(CalendarSearchSource)
	if !ok {
		st.searchResults.Set(nil)
		st.searchLoading.Set(false)
		st.searchSearched.Set(true)
		return
	}
	if st.cancelQuery != nil {
		st.cancelQuery()
		st.cancelQuery = nil
	}
	st.searchGen++
	gen := st.searchGen
	ctx, cancel := context.WithCancel(st.ctx)
	st.cancelQuery = cancel
	st.searchLoading.Set(true)
	st.searchErr.Set("")
	st.searchSearched.Set(true)
	focused := st.focused.Peek()
	start := time.Date(focused.Year(), focused.Month(), 1, 0, 0, 0, 0, time.UTC)
	end := start.AddDate(0, 1, 0)
	query := network.CalendarSearchQuery{
		Query:     q,
		Tags:      append([]string(nil), tags...),
		StartTime: &start,
		EndTime:   &end,
		Offset:    0,
		Take:      50,
	}
	if notableTag >= 0 {
		t := notableTag
		query.NotableDayTag = &t
	}
	go func() {
		results, err := src.SearchCalendarEvents(ctx, query)
		st.c.Post(func() {
			if gen != st.searchGen {
				return
			}
			st.searchLoading.Set(false)
			if err != nil {
				if errors.Is(err, context.Canceled) {
					return
				}
				st.searchErr.Set(err.Error())
				return
			}
			st.searchResults.Set(results)
		})
	}()
}

func (st *calendarState) clearSearch() {
	if st.cancelQuery != nil {
		st.cancelQuery()
		st.cancelQuery = nil
	}
	st.searchGen++
	st.searchQuery.Set("")
	st.selectedTags.Set([]string{})
	st.notableTag.Set(-1)
	st.searchResults.Set(nil)
	st.searchLoading.Set(false)
	st.searchErr.Set("")
	st.searchSearched.Set(false)
}

func (st *calendarState) toggleTag(tag string) {
	cur := append([]string(nil), st.selectedTags.Peek()...)
	next := make([]string, 0, len(cur)+1)
	found := false
	for _, t := range cur {
		if t == tag {
			found = true
			continue
		}
		next = append(next, t)
	}
	if !found {
		next = append(next, tag)
	}
	sort.Strings(next)
	st.selectedTags.Set(next)
	st.runSearch()
}

func (st *calendarState) setNotableTag(tag int) {
	if st.notableTag.Peek() == tag {
		st.notableTag.Set(-1)
	} else {
		st.notableTag.Set(tag)
	}
	st.runSearch()
}

func (st *calendarState) selectDay(day time.Time) {
	day = calendarDateOnly(day)
	st.selected.Set(day)
	focused := st.focused.Peek()
	if day.Year() != focused.Year() || day.Month() != focused.Month() {
		st.focused.Set(time.Date(day.Year(), day.Month(), 1, 0, 0, 0, 0, day.Location()))
	}
}

func (st *calendarState) jumpToToday() {
	st.selectDay(calendarDateOnly(st.c.Now()))
}

func (st *calendarState) shiftPeriod(delta int) {
	switch st.mode.Peek() {
	case "day":
		st.selectDay(st.selected.Peek().AddDate(0, 0, delta))
	case "week":
		st.selectDay(st.selected.Peek().AddDate(0, 0, 7*delta))
	default:
		focused := st.focused.Peek()
		next := time.Date(focused.Year(), focused.Month()+time.Month(delta), 1, 0, 0, 0, 0, focused.Location())
		st.focused.Set(next)
		if !sameCalendarMonth(st.selected.Peek(), next) {
			st.selected.Set(next)
		}
	}
}

func (st *calendarState) openEvent(eventID string) {
	if strings.TrimSpace(eventID) == "" {
		return
	}
	st.app.openCalendarEvent(st.name, eventID)
}

func (st *calendarState) openNotableDetail(key string) {
	key = strings.TrimSpace(key)
	if key == "" {
		return
	}
	st.notableKey.Set(key)
	st.notableDetail.Set(nil)
	st.notableErr.Set("")
	st.notableOpen.Set(true)
	src, ok := st.app.session.source.(CalendarSearchSource)
	if !ok {
		st.notableErr.Set(locales.EventHubFailedToLoadNotableDay())
		return
	}
	st.notableLoading.Set(true)
	go func() {
		detail, err := src.GetNotableDayDetail(st.ctx, key)
		st.c.Post(func() {
			st.notableLoading.Set(false)
			if err != nil {
				st.notableErr.Set(err.Error())
				return
			}
			cp := detail
			st.notableDetail.Set(&cp)
		})
	}()
}

func (a *App) calendarPage(name string, wide func() bool) {
	c := ui.Current()
	name = routeCalendarName(name)
	st := newCalendarState(a, c, name)
	ui.OnCleanup(func() {
		if st.cancelReq != nil {
			st.cancelReq()
		}
		if st.cancelQuery != nil {
			st.cancelQuery()
		}
		st.cancel()
	})

	ui.Effect(func() {
		focused := st.focused.Get()
		include := st.includeNotable.Get()
		st.fetch(focused.Year(), int(focused.Month()), include)
	})
	ui.Effect(func() { st.loadTags() })
	ui.Watch(st.searchQuery.Get, func(q, prev string) {
		if q != prev {
			st.runSearch()
		}
	})

	page := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Height(s.Fill), s.Background(iui.Base100),
	))
	page.Children(func() {
		a.subPageHeader(locales.EventCalendar(), iui.Icon{}, func() {
			ui.Show(func() bool { return !st.searchOpen.Get() }, func() {
				calendarHeaderIcon(locales.SearchEvents(), iui.GlyphIcon(icons.MaterialSearch), func() {
					st.searchOpen.Set(true)
				})
			})
			ui.Show(func() bool { return st.searchOpen.Get() }, func() {
				calendarHeaderIcon(locales.EventHubSearchClose(), iui.GlyphIcon(icons.MaterialSearchOff), func() {
					st.clearSearch()
					st.searchOpen.Set(false)
				})
			})
			calendarHeaderIcon(locales.EventHubFilters(), iui.GlyphIcon(icons.MaterialTune), func() {
				st.filtersOpen.Set(true)
			})
			ui.Show(func() bool { return st.isSelf }, func() {
				calendarHeaderIcon(locales.CalendarEventAdd(), iui.GlyphIcon(icons.MaterialAdd), func() {
					st.editor.openEditor(nil, st.selected.Peek())
				})
			})
		})

		host := ui.Box().Style(s.Of(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Align(s.Center)))
		host.Children(func() {
			sv := iui.ScrollView(iui.ScrollOptions{Extent: 24, Color: iui.Base100}, func() {
				ui.Box().Style(s.Of(s.Width(s.Fill), s.Align(s.Center))).Children(func() {
					col := ui.Column().Style(s.Of(
						s.Width(s.Fill), s.MaxWidth(1120), s.Padding(8, 16, 32, 16), s.Gap(14),
					))
					col.Children(func() {
						ui.Show(func() bool { return st.searchOpen.Get() }, func() {
							se := iui.SearchField(st.searchQuery, iui.SearchOptions{
								Placeholder: locales.SearchEvents(),
								Label:       locales.SearchEvents(),
								ClearLabel:  locales.ClearSearch(),
							})
							se.Style(s.Of(s.Width(s.Fill), s.MaxWidth(420)))
							if se.Input != nil {
								se.Input.OnSubmit(func() { st.runSearch() })
							}
						})
						ui.Dynamic(func() {
							if st.showingSearch() {
								st.searchResultsView()
								return
							}
							st.calendarBody()
						})
					})
				})
			})
			sv.Style(s.Of(s.Grow(1), s.MinHeight(0)))
		})
	})
	st.filterModal()
	st.notableModal()
	st.editor.modal()
}

func (st *calendarState) calendarBody() {
	layoutWide := st.c.Size().Get().Width >= 1024
	entries := st.entries.Get()
	loading := st.loading.Get()
	errText := st.errMsg.Get()

	if loading && len(entries) == 0 {
		ui.Box().Style(s.Of(s.Width(s.Fill), s.Padding(16, 0))).Children(func() {
			iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonFeed, Rows: 4})
		})
		return
	}
	if errText != "" && len(entries) == 0 {
		iui.EmptyState(iui.EmptyStateOptions{
			Icon:  iui.GlyphIcon(icons.MaterialWarning),
			Title: locales.EventCalendar(),
			Body:  errText,
			Action: func() {
				iui.ButtonPrimary(locales.Retry(), iui.ButtonOptions{
					Size:    iui.SizeSmall,
					OnClick: st.reload,
				})
			},
		})
		return
	}

	main := func() {
		ui.Box().Style(s.Of(s.Width(s.Fill), cardMotion)).Children(func() {
			switch st.mode.Get() {
			case "week":
				st.weekView(entries)
			case "day":
				st.dayView(entries)
			default:
				st.monthView(entries)
			}
		})
	}

	if layoutWide && st.mode.Peek() == "month" {
		ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Start), s.Gap(16),
		)).Children(func() {
			ui.Box().Style(s.Of(s.Grow(2), s.Basis(0), s.MinWidth(0))).Children(main)
			ui.Box().Style(s.Of(s.Grow(1), s.MinWidth(300), s.MaxWidth(420))).Children(func() {
				st.agendaView()
			})
		})
		return
	}
	ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(14))).Children(func() {
		main()
		if st.mode.Peek() == "month" {
			st.agendaView()
		}
	})
}

func (st *calendarState) monthView(entries []network.EventCalendarEntry) {
	focused := st.focused.Get()
	selected := st.selected.Get()
	c := st.c
	today := c.Now()

	card := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Padding(14, 14), s.Gap(10),
		s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
	))
	card.Children(func() {
		ui.Dynamic(func() {
			f := st.focused.Get()
			title := calendarFormatMonthYear(c.Locale(), f)
			showToday := !sameCalendarMonth(f, c.Now())
			calendarPeriodHeader(title, func() { st.shiftPeriod(-1) }, func() { st.shiftPeriod(1) },
				st.jumpToToday, showToday)
		})

		weekdays := []func() string{
			locales.EventHubWeekdayMon, locales.EventHubWeekdayTue, locales.EventHubWeekdayWed,
			locales.EventHubWeekdayThu, locales.EventHubWeekdayFri, locales.EventHubWeekdaySat,
			locales.EventHubWeekdaySun,
		}
		ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Width(s.Fill), s.Gap(4), s.Padding(0, 2),
		)).Children(func() {
			for i, fn := range weekdays {
				label := fn()
				idx := i
				ui.Box().Style(s.Of(s.Grow(1), s.Basis(0))).Children(func() {
					ui.Text(label).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(11), s.FontWeight(s.Semibold),
						s.TextColor(func() s.Color {
							if idx >= 5 {
								return iui.Faint
							}
							return iui.Dim
						}()), s.Padding(2, 4),
					))
				})
			}
		})

		first := time.Date(focused.Year(), focused.Month(), 1, 0, 0, 0, 0, focused.Location())
		offset := (int(first.Weekday()) + 6) % 7
		start := first.AddDate(0, 0, -offset)
		cellH := float32(74)
		if st.c.Size().Get().Width < 560 {
			cellH = 68
		}
		for week := 0; week < 6; week++ {
			rowIndex := week
			ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Width(s.Fill), s.Height(cellH), s.Gap(4),
			)).Children(func() {
				for d := 0; d < 7; d++ {
					day := start.AddDate(0, 0, rowIndex*7+d)
					st.dayCell(day, focused, selected, today, entries)
				}
			})
		}
	})
}

func calendarPeriodHeader(title string, onPrev, onNext, onToday func(), showToday bool) {
	ui.Row().Style(s.Of(
		s.Direction(s.Horizontal), s.Width(s.Fill),
		s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8), s.Padding(2, 6),
	)).Children(func() {
		ui.Text(title).Style(s.Of(
			s.Font(iui.FontSans), s.FontSize(18), s.FontWeight(s.Bold),
			s.TextColor(iui.BaseContent), s.SingleLine(true), s.Grow(1), s.MinWidth(0),
		))
		ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4), s.NoShrink(true))).Children(func() {
			if showToday && onToday != nil {
				iui.Button(locales.EventHubToday(), iui.ButtonOptions{
					Kind:    iui.KindQuiet,
					Size:    iui.SizeXSmall,
					OnClick: onToday,
				})
			}
			if onPrev != nil {
				calendarIconAction(locales.PreviousMonth(), iui.GlyphIcon(icons.MaterialChevronLeft), onPrev)
			}
			if onNext != nil {
				calendarIconAction(locales.NextMonth(), iui.GlyphIcon(icons.MaterialChevronRight), onNext)
			}
		})
	})
}

func calendarIconAction(label string, icon iui.Icon, onClick func()) ui.Element {
	btn := ui.ButtonBase().Label(label).Tooltip(label).Style(s.Of(
		s.Width(32), s.Height(32), s.Radius(16), s.NoShrink(true),
		s.Align(s.Center), s.Justify(s.Center),
		s.Background(s.Transparent), s.TextColor(iui.Dim),
		s.Hover(s.Background(iui.PillBg), s.TextColor(iui.BaseContent)),
		cardMotion,
	))
	if onClick != nil {
		btn.OnClick(onClick)
	}
	btn.Children(func() {
		icon.Element(19).Style(s.Of(s.Width(19), s.Height(19), s.TextColor(iui.Dim)))
	})
	return btn
}

func (st *calendarState) dayCell(day, focused, selected, today time.Time, entries []network.EventCalendarEntry) {
	isSelected := sameCalendarDate(day, selected)
	isToday := sameCalendarDate(day, today)
	isOutside := !sameCalendarMonth(day, focused)
	events := calendarEventsForDay(entries, day)
	entry := calendarEntryForDay(entries, day)

	bg := s.Transparent
	if isSelected {
		bg = iui.RailActiveBg
	} else if isToday {
		bg = iui.PrimarySoft
	} else if !isOutside {
		bg = iui.Base200.Alpha(0.55)
	}

	label := calendarFormatFullDate(st.c.Locale(), day)
	cell := ui.Box().Label(label).Style(s.Of(
		s.Grow(1), s.Basis(0), s.Height(s.Fill), s.Padding(5, 5, 4, 4),
		s.Radius(10), s.Background(bg), s.Hover(s.Background(iui.CardBgHover)),
		s.Overflow(s.Clip), cardMotion,
	))
	dayCopy := day
	cell.OnClick(func() { st.selectDay(dayCopy) })
	cell.Children(func() {
		ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Start))).Children(func() {
			dayColor := iui.BaseContent
			badgeBg := s.Transparent
			if isToday {
				dayColor = iui.PrimaryContent
				badgeBg = iui.Primary
			} else if isSelected {
				dayColor = iui.RailActiveInk
				badgeBg = iui.RailActiveBg
			} else if isOutside {
				dayColor = iui.Faint.Alpha(0.55)
			}
			ui.Box().Style(s.Of(
				s.Width(24), s.Height(24), s.Radius(12), s.Background(badgeBg),
				s.Align(s.Center), s.Justify(s.Center),
			)).Children(func() {
				ui.Text(strconv.Itoa(day.Day())).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(12.5), s.FontWeight(s.Semibold),
					s.TextColor(dayColor), s.LineHeight(1),
				))
			})
			ui.Box().Style(s.Of(s.Grow(1)))
			if entry != nil && len(entry.Statuses) > 0 {
				calendarStatusIcon(entry.Statuses[0], isOutside)
			}
		})
		if entry != nil && entry.CheckIn != nil && (isSelected || !isOutside) {
			ui.Text(calendarCheckInShortLabel(entry.CheckIn.Level)).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(9.5), s.FontWeight(s.Semibold),
				s.LineHeight(1.1), s.PaddingTop(2), s.NoWrap(true),
				s.TextColor(func() s.Color {
					if isSelected {
						return iui.Primary
					}
					return iui.Secondary
				}()),
			))
		}
		if len(events) > 0 {
			first := events[0]
			ui.Box().Style(s.Of(
				s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(3),
				s.MarginTop(2), s.Padding(2, 4), s.Radius(5),
				s.Background(iui.PrimarySoft), s.Overflow(s.Clip),
			)).Children(func() {
				if first.Icon != nil && network.FileURL(st.app.session.server, first.Icon.ID, first.Icon.URL) != "" {
					ui.Box().Style(s.Of(s.Width(12), s.Height(12), s.Radius(3), s.Overflow(s.Clip), s.NoShrink(true))).Children(func() {
						calendarFileImage(st.app.session.server, first.Icon, 12)
					})
				} else {
					iui.GlyphIcon(icons.MaterialEvent).Element(11).Style(s.Of(s.Width(11), s.Height(11), s.TextColor(iui.Primary), s.NoShrink(true)))
				}
				ui.Box().Style(s.Of(s.Grow(1), s.MinWidth(0))).Children(func() {
					ui.Text(first.Title).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(10), s.FontWeight(s.Semibold),
						s.LineHeight(1.15), s.TextColor(iui.BaseContent), s.SingleLine(true),
					))
				})
			})
			if len(events) > 1 {
				ui.Text(fmt.Sprintf("+%d", len(events)-1)).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(9), s.FontWeight(s.Semibold),
					s.LineHeight(1.1), s.TextColor(iui.Primary), s.Padding(1, 2),
				))
			}
		} else if entry != nil && len(entry.NotableDays) > 0 && !isOutside {
			nd := entry.NotableDays[0]
			ui.Box().Style(s.Of(
				s.Width(s.Fill), s.MarginTop(2), s.Padding(1, 4), s.Radius(4),
				s.Background(iui.WarningTint), s.Overflow(s.Clip),
			)).Children(func() {
				ui.Text(calendarNotableName(st.c.Locale(), nd)).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(9), s.FontWeight(s.Semibold),
					s.LineHeight(1.15), s.TextColor(iui.Warning), s.SingleLine(true),
				))
			})
		}
	})
}

func calendarStatusIcon(status network.AccountStatus, muted bool) {
	color := iui.Dim
	if muted {
		color = iui.Faint
	}
	icon := iui.GlyphIcon(icons.MaterialMood)
	switch status.Attitude {
	case 0:
		icon = iui.GlyphIcon(icons.MaterialThumbUp)
	case 2:
		icon = iui.GlyphIcon(icons.MaterialThumbDown)
	}
	icon.Element(14).Style(s.Of(s.Width(14), s.Height(14), s.TextColor(color), s.NoShrink(true)))
}

func (st *calendarState) agendaView() {
	ui.Dynamic(func() {
		selected := st.selected.Get()
		entries := st.entries.Get()
		locale := st.c.Locale()
		events := calendarEventsForDay(entries, selected)
		entry := calendarEntryForDay(entries, selected)

		card := ui.Column().Style(s.Of(
			s.Width(s.Fill), s.Padding(16, 16, 20, 16), s.Gap(12),
			s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
		))
		card.Children(func() {
			ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(12))).Children(func() {
				ui.Box().Style(s.Of(
					s.Width(44), s.Height(44), s.Radius(12), s.NoShrink(true),
					s.Background(iui.PrimarySoft), s.Align(s.Center), s.Justify(s.Center),
				)).Children(func() {
					ui.Text(strconv.Itoa(selected.Day())).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(19), s.FontWeight(s.Bold),
						s.TextColor(iui.Primary),
					))
				})
				ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
					ui.Text(calendarWeekdayName(locale, selected)).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(15), s.FontWeight(s.Semibold),
						s.TextColor(iui.BaseContent), s.SingleLine(true),
					))
					ui.Text(calendarFormatFullDate(locale, selected)).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim), s.SingleLine(true),
					))
				})
				if st.isSelf {
					btn := ui.ButtonBase().Label(locales.CalendarEventAdd()).Tooltip(locales.CalendarEventAdd()).Style(s.Of(
						s.Width(36), s.Height(36), s.Radius(18), s.NoShrink(true),
						s.Align(s.Center), s.Justify(s.Center),
						s.Background(iui.PrimarySoft), s.Hover(s.Background(iui.PillBg)),
						cardMotion,
					))
					day := selected
					btn.OnClick(func() { st.editor.openEditor(nil, day) })
					btn.Children(func() {
						iui.GlyphIcon(icons.MaterialAdd).Element(19).Style(s.Of(s.Width(19), s.Height(19), s.TextColor(iui.Primary)))
					})
				}
			})

			hasNotable := entry != nil && len(entry.NotableDays) > 0
			hasEvents := len(events) > 0
			hasCheckIn := entry != nil && entry.CheckIn != nil
			hasStatuses := entry != nil && len(entry.Statuses) > 0
			if !hasNotable && !hasEvents && !hasCheckIn && !hasStatuses {
				ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(16, 12), s.Align(s.Center), s.Gap(10))).Children(func() {
					iui.GlyphIcon(icons.MaterialCalendarMonth).Element(38).Style(s.Of(s.Width(38), s.Height(38), s.TextColor(iui.Faint)))
					ui.Text(locales.EventCalendarEmpty()).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(13.5), s.TextColor(iui.Dim), s.TextAlign(s.Center),
					))
				})
			}
			if hasNotable {
				calendarSectionTitle(iui.GlyphIcon(icons.MaterialCelebration), locales.EventNotableDays(), iui.Warning)
				for _, nd := range entry.NotableDays {
					st.notableDayCard(nd, locale)
				}
			}
			if hasEvents {
				calendarSectionTitle(iui.GlyphIcon(icons.MaterialEvent), locales.EventUserEvents(), iui.Primary)
				for _, ev := range events {
					event := ev
					st.eventTile(event, false)
				}
			}
			if hasCheckIn {
				calendarSectionTitle(iui.GlyphIcon(icons.MaterialTempleBuddhist), locales.EventCheckIn(), iui.Secondary)
				st.checkInCard(*entry.CheckIn)
			}
			if hasStatuses {
				calendarSectionTitle(iui.GlyphIcon(icons.MaterialMood), locales.EventStatuses(), iui.Primary)
				for _, status := range entry.Statuses {
					st.statusCard(status)
				}
			}
		})
	})
}

func calendarSectionTitle(icon iui.Icon, title string, color s.Color) {
	ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.PaddingTop(2))).Children(func() {
		icon.Element(16).Style(s.Of(s.Width(16), s.Height(16), s.TextColor(color), s.NoShrink(true)))
		ui.Text(title).Style(s.Of(
			s.Font(iui.FontSans), s.FontSize(12.5), s.FontWeight(s.Bold), s.TextColor(color),
		))
	})
}

func (st *calendarState) notableDayCard(day network.NotableDay, locale string) {
	name := calendarNotableName(locale, day)
	btn := ui.ButtonBase().Label(name).Style(s.Of(
		s.Direction(s.Vertical), s.Width(s.Fill), s.Align(s.Stretch),
		s.Padding(12, 12), s.Gap(6), s.Radius(12), s.Background(iui.WarningTint),
		s.Hover(s.Background(iui.PillBg)), cardMotion,
	))
	btn.OnClick(func() {
		if day.OccurrenceKey != "" {
			st.openNotableDetail(day.OccurrenceKey)
		}
	})
	btn.Children(func() {
		ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8))).Children(func() {
			iui.GlyphIcon(icons.MaterialCelebration).Element(16).Style(s.Of(s.Width(16), s.Height(16), s.TextColor(iui.Warning), s.NoShrink(true)))
			ui.Box().Style(s.Of(s.Grow(1), s.MinWidth(0))).Children(func() {
				ui.Text(name).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(13.5), s.FontWeight(s.Semibold),
					s.TextColor(iui.BaseContent), s.SingleLine(true),
				))
			})
		})
		if local := strings.TrimSpace(day.LocalName); local != "" && local != name {
			ui.Text(local).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim), s.SingleLine(true),
			))
		}
		if desc := strings.TrimSpace(day.Description); desc != "" {
			ui.Text(desc).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(12), s.LineHeight(1.4), s.TextColor(iui.Dim), s.MaxLines(2),
			))
		}
		if len(day.Holidays) > 0 {
			ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Wrap(true), s.Gap(4))).Children(func() {
				for _, h := range day.Holidays {
					iui.Chip(calendarHolidayLabel(h))
				}
			})
		}
	})
}

func (st *calendarState) checkInCard(result network.CheckInResult) {
	ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Padding(12), s.Gap(8), s.Radius(12),
		s.Background(iui.RailActiveBg),
	)).Children(func() {
		ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6))).Children(func() {
			iui.GlyphIcon(icons.MaterialTempleBuddhist).Element(16).Style(s.Of(s.Width(16), s.Height(16), s.TextColor(iui.RailActiveInk)))
			ui.Text(checkInLevelTitle(result.Level)).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(13.5), s.FontWeight(s.Bold), s.TextColor(iui.RailActiveInk),
			))
		})
		if len(result.Tips) > 0 {
			ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(6))).Children(func() {
				for _, tip := range result.Tips {
					ic := iui.GlyphIcon(icons.MaterialThumbDown)
					if tip.IsPositive {
						ic = iui.GlyphIcon(icons.MaterialThumbUp)
					}
					ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Start), s.Gap(6))).Children(func() {
						ic.Element(14).Style(s.Of(s.Width(14), s.Height(14), s.TextColor(iui.RailActiveInk), s.NoShrink(true)))
						ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(1))).Children(func() {
							ui.Text(tip.Title).Style(s.Of(
								s.Font(iui.FontSans), s.FontSize(12), s.FontWeight(s.Semibold),
								s.TextColor(iui.RailActiveInk),
							))
							if strings.TrimSpace(tip.Content) != "" {
								ui.Text(tip.Content).Style(s.Of(
									s.Font(iui.FontSans), s.FontSize(11.5), s.LineHeight(1.35),
									s.TextColor(iui.RailActiveInk.Alpha(0.82)),
								))
							}
						})
					})
				}
			})
		}
	})
}

func (st *calendarState) statusCard(status network.AccountStatus) {
	title := strings.TrimSpace(status.Label)
	if title == "" {
		title = locales.StatusUpdated()
	}
	if sym := strings.TrimSpace(status.Symbol); sym != "" {
		title = sym + " " + title
	}
	ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Padding(12, 12), s.Gap(4), s.Radius(12),
		s.Background(iui.Base200),
	)).Children(func() {
		ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(10))).Children(func() {
			iui.GlyphIcon(icons.MaterialMood).Element(18).Style(s.Of(s.Width(18), s.Height(18), s.TextColor(iui.Primary), s.NoShrink(true)))
			ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
				ui.Text(title).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(13), s.FontWeight(s.Semibold),
					s.TextColor(iui.BaseContent), s.SingleLine(true),
				))
				onlineLabel := locales.StatusOffline()
				if status.IsOnline {
					onlineLabel = locales.StatusOnline()
				}
				ui.Text(onlineLabel).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(11.5), s.TextColor(iui.Dim),
				))
			})
		})
	})
}

func (st *calendarState) eventTile(event network.UserCalendarEvent, compact bool) {
	locale := st.c.Locale()
	hasBg := event.Background != nil && eventBackgroundURL(st.app.session.server, event.Background) != ""
	card := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Radius(iui.RadiusCard), s.Background(iui.Base200),
		s.Overflow(s.Clip), s.NoShrink(true), cardMotion,
	))
	card.Children(func() {
		if hasBg {
			url := eventBackgroundURL(st.app.session.server, event.Background)
			src := netimage.Load(url, netimage.Options{MaxSide: 720})
			ui.Box().Style(s.Of(s.Width(s.Fill), s.Height(84), s.Background(iui.PrimarySoft), s.Overflow(s.Clip))).Children(func() {
				ui.Dynamic(func() {
					if v := src.Get(); v != nil {
						if bm, ok := v.(*ui.Bitmap); ok && bm != nil {
							ui.Image(bm).Fit(ui.Cover).Style(s.Of(s.Width(s.Fill), s.Height(84)))
						}
					}
				})
			})
		}
		row := ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Start), s.Gap(10),
			s.Padding(12, 12),
		))
		row.Children(func() {
			main := ui.ButtonBase().Label(event.Title).Style(s.Of(
				s.Direction(s.Horizontal), s.Grow(1), s.MinWidth(0), s.Align(s.Start), s.Gap(10),
				s.Background(s.Transparent),
			))
			id := event.ID
			main.OnClick(func() { st.openEvent(id) })
			main.Children(func() {
				if event.Icon != nil && network.FileURL(st.app.session.server, event.Icon.ID, event.Icon.URL) != "" {
					ui.Box().Style(s.Of(s.Width(34), s.Height(34), s.Radius(8), s.NoShrink(true), s.Overflow(s.Clip))).Children(func() {
						calendarFileImage(st.app.session.server, event.Icon, 34)
					})
				} else {
					ui.Box().Style(s.Of(
						s.Width(34), s.Height(34), s.NoShrink(true), s.Radius(9),
						s.Background(iui.PrimarySoft), s.Align(s.Center), s.Justify(s.Center),
					)).Children(func() {
						iui.GlyphIcon(icons.MaterialEvent).Element(18).Style(s.Of(s.Width(18), s.Height(18), s.TextColor(iui.Primary)))
					})
				}
				ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(3))).Children(func() {
					ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4))).Children(func() {
						ui.Box().Style(s.Of(s.Grow(1), s.MinWidth(0))).Children(func() {
							ui.Text(event.Title).Style(s.Of(
								s.Font(iui.FontSans), s.FontSize(14), s.FontWeight(s.Bold),
								s.TextColor(iui.BaseContent), s.SingleLine(true),
							))
						})
						calendarVisibilityIcon(event.Visibility).Element(14).Style(s.Of(
							s.Width(14), s.Height(14), s.TextColor(calendarVisibilityColor(event.Visibility)), s.NoShrink(true),
						))
						if event.Recurrence != nil && event.Recurrence.Frequency != network.RecurrenceNone {
							iui.GlyphIcon(icons.MaterialRepeat).Element(14).Style(s.Of(s.Width(14), s.Height(14), s.TextColor(iui.Dim), s.NoShrink(true)))
						}
					})
					ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4))).Children(func() {
						iui.GlyphIcon(icons.MaterialSchedule).Element(13).Style(s.Of(s.Width(13), s.Height(13), s.TextColor(iui.Dim), s.NoShrink(true)))
						ui.Text(calendarEventTimeText(locale, event)).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(11.5), s.TextColor(iui.Dim), s.SingleLine(true),
						))
					})
					if loc := strings.TrimSpace(event.Location); loc != "" {
						ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4))).Children(func() {
							iui.GlyphIcon(icons.MaterialLocationOn).Element(13).Style(s.Of(s.Width(13), s.Height(13), s.TextColor(iui.Dim), s.NoShrink(true)))
							ui.Text(loc).Style(s.Of(
								s.Font(iui.FontSans), s.FontSize(11.5), s.TextColor(iui.Dim), s.SingleLine(true),
							))
						})
					}
					if event.Account != nil && !st.isSelf && !strings.EqualFold(event.Account.Name, st.name) {
						ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4))).Children(func() {
							iui.GlyphIcon(icons.MaterialPerson).Element(13).Style(s.Of(s.Width(13), s.Height(13), s.TextColor(iui.Dim), s.NoShrink(true)))
							ui.Text(event.Account.DisplayName()).Style(s.Of(
								s.Font(iui.FontSans), s.FontSize(11.5), s.TextColor(iui.Dim), s.SingleLine(true),
							))
						})
					}
					if !compact && len(event.Tags) > 0 {
						ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Wrap(true), s.Gap(4), s.PaddingTop(3))).Children(func() {
							for _, tag := range event.Tags {
								iui.Chip(tag)
							}
						})
					}
				})
			})
			if st.isSelf {
				ev := event
				btn := ui.ButtonBase().Label(locales.Edit()).Tooltip(locales.Edit()).Style(s.Of(
					s.Width(32), s.Height(32), s.Radius(16), s.NoShrink(true),
					s.Align(s.Center), s.Justify(s.Center),
					s.Hover(s.Background(iui.PillBg)), cardMotion,
				))
				btn.OnClick(func() { st.editor.openEditor(&ev, ev.StartTime.Local()) })
				btn.Children(func() {
					iui.GlyphIcon(icons.MaterialEdit).Element(16).Style(s.Of(s.Width(16), s.Height(16), s.TextColor(iui.Dim)))
				})
			}
		})
	})
}
