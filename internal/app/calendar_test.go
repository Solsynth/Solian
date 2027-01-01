package app

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf/ui"
)

type calendarTestSource struct {
	*fakeSource
	mu            sync.Mutex
	entries       []network.EventCalendarEntry
	calendarCalls []calendarCall
	events        map[string]network.UserCalendarEvent
	created       []network.CreateCalendarEventRequest
	updated       []network.UpdateCalendarEventRequest
	deleted       []string
	searchResults []network.CalendarSearchResult
	searchQueries []network.CalendarSearchQuery
	tags          []string
	subs          []string
}

type calendarCall struct {
	username string
	year     int
	month    int
	notable  bool
}

func (s *calendarTestSource) GetEventCalendar(ctx context.Context, username string, year, month int, includeNotableDays bool) ([]network.EventCalendarEntry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.calendarCalls = append(s.calendarCalls, calendarCall{username, year, month, includeNotableDays})
	return s.entries, nil
}

func (s *calendarTestSource) CreateCalendarEvent(ctx context.Context, req network.CreateCalendarEventRequest) (network.UserCalendarEvent, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.created = append(s.created, req)
	ev := network.UserCalendarEvent{
		ID:          "ev-new",
		Title:       req.Title,
		Description: req.Description,
		Location:    req.Location,
		StartTime:   req.StartTime,
		EndTime:     req.EndTime,
		IsAllDay:    req.IsAllDay,
		Visibility:  req.Visibility,
		Tags:        req.Tags,
	}
	if s.events == nil {
		s.events = map[string]network.UserCalendarEvent{}
	}
	s.events[ev.ID] = ev
	return ev, nil
}

func (s *calendarTestSource) UpdateCalendarEvent(ctx context.Context, id string, req network.UpdateCalendarEventRequest) (network.UserCalendarEvent, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.updated = append(s.updated, req)
	ev := s.events[id]
	if req.Title != nil {
		ev.Title = *req.Title
	}
	if req.Description != nil {
		ev.Description = *req.Description
	}
	if req.Location != nil {
		ev.Location = *req.Location
	}
	if req.StartTime != nil {
		ev.StartTime = *req.StartTime
	}
	if req.EndTime != nil {
		ev.EndTime = *req.EndTime
	}
	if req.IsAllDay != nil {
		ev.IsAllDay = *req.IsAllDay
	}
	if req.Visibility != nil {
		ev.Visibility = *req.Visibility
	}
	ev.Recurrence = req.Recurrence
	if req.Tags != nil {
		ev.Tags = req.Tags
	}
	s.events[id] = ev
	return ev, nil
}

func (s *calendarTestSource) DeleteCalendarEvent(ctx context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.deleted = append(s.deleted, id)
	delete(s.events, id)
	return nil
}

func (s *calendarTestSource) SearchCalendarEvents(ctx context.Context, q network.CalendarSearchQuery) ([]network.CalendarSearchResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.searchQueries = append(s.searchQueries, q)
	return s.searchResults, nil
}

func (s *calendarTestSource) ListUsedCalendarTags(ctx context.Context) ([]string, error) {
	return s.tags, nil
}

func (s *calendarTestSource) GetNotableDayDetail(ctx context.Context, key string) (network.NotableDay, error) {
	return network.NotableDay{Date: time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC), GlobalName: "New Year's Eve", Description: "Last day of the year", OccurrenceKey: key}, nil
}

func (s *calendarTestSource) GetUserCalendarEvent(ctx context.Context, username, id string) (network.UserCalendarEvent, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if ev, ok := s.events[id]; ok {
		return ev, nil
	}
	return network.UserCalendarEvent{}, context.Canceled
}

func (s *calendarTestSource) ListCalendarSubscriptions(ctx context.Context) ([]string, error) {
	return s.subs, nil
}

func (s *calendarTestSource) SubscribeToCalendar(ctx context.Context, accountID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.subs = append(s.subs, accountID)
	return nil
}

func (s *calendarTestSource) UnsubscribeFromCalendar(ctx context.Context, accountID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return nil
}

func newCalendarTestSource() *calendarTestSource {
	start := time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)
	end := start.Add(time.Hour)
	ev := network.UserCalendarEvent{
		ID:          "ev-1",
		Title:       "Team lunch",
		Description: "Year end lunch",
		Location:    "Canteen",
		StartTime:   start,
		EndTime:     end,
		Visibility:  network.EventVisibilityPrivate,
		Tags:        []string{"work"},
	}
	return &calendarTestSource{
		fakeSource: &fakeSource{},
		entries: []network.EventCalendarEntry{{
			Date:       time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC),
			CheckIn:    &network.CheckInResult{ID: "ci-1", Level: 4, Tips: []network.FortuneTip{{IsPositive: true, Title: "宜摸鱼"}}},
			Statuses:   []network.AccountStatus{{Attitude: 0, IsOnline: true, Label: "Coding", Symbol: "💻"}},
			UserEvents: []network.UserCalendarEvent{ev},
			NotableDays: []network.NotableDay{{
				Date:          time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC),
				GlobalName:    "New Year's Eve",
				OccurrenceKey: "cn|2026-12-31|new-years-eve",
			}},
		}},
		events: map[string]network.UserCalendarEvent{ev.ID: ev},
		tags:   []string{"work"},
		searchResults: []network.CalendarSearchResult{{
			Type:      "UserEvent",
			StartTime: start,
			EndTime:   end,
			UserEvent: &ev,
		}},
	}
}

func TestCalendarRendersMonthAgendaAndDetail(t *testing.T) {
	src := newCalendarTestSource()
	app, tt := newTestApp(src, 1280, 900)
	defer tt.Close()
	app.applyToken("tok", "", false)
	app.openCalendar("me")
	pumpUntil(t, tt, "calendar entries", func() bool {
		return tt.HasText("Team lunch") && tt.HasText("New Year's Eve") && tt.HasText("Coding")
	})
	settleMotion(tt)
	src.mu.Lock()
	calls := append([]calendarCall(nil), src.calendarCalls...)
	src.mu.Unlock()
	if len(calls) == 0 || calls[0].year != 2026 || calls[0].month != 12 || !calls[0].notable {
		t.Fatalf("calendar calls = %+v, want Dec 2026 with notable days", calls)
	}

	// Filter to the day view so the event tile is the only occurrence and opens detail.
	if err := tt.Click(locales.EventHubFilters()); err != nil {
		t.Fatalf("open filters: %v", err)
	}
	pumpUntil(t, tt, "filter dialog", func() bool { return tt.HasText(locales.EventHubViewDay()) })
	if err := tt.Click(locales.EventHubViewDay()); err != nil {
		t.Fatalf("choose day view: %v", err)
	}
	// Close the filters dialog through the close button.
	if err := tt.Click(locales.Close()); err != nil {
		t.Fatalf("close filters: %v", err)
	}
	pumpUntil(t, tt, "day view event", func() bool {
		return !tt.HasText(locales.EventHubIncludeNotableDays()) && tt.HasText("Team lunch")
	})
	if err := tt.Click("Team lunch"); err != nil {
		t.Fatalf("open event detail: %v", err)
	}
	pumpUntil(t, tt, "event detail", func() bool {
		return tt.HasText("Year end lunch") && tt.HasText("Canteen") && tt.HasText(locales.CalendarEvent())
	})
}

func TestCalendarCreatesEvent(t *testing.T) {
	src := newCalendarTestSource()
	app, tt := newTestApp(src, 1280, 900)
	defer tt.Close()
	app.applyToken("tok", "", false)
	app.openCalendar("me")
	pumpUntil(t, tt, "calendar loaded", func() bool { return tt.HasText("Team lunch") })
	settleMotion(tt)

	if err := tt.Click(locales.CalendarEventAdd()); err != nil {
		t.Fatalf("open editor: %v", err)
	}
	pumpUntil(t, tt, "create dialog", func() bool { return tt.HasText(locales.CalendarEventCreate()) })
	if err := tt.Focus(locales.EventTitle()); err != nil {
		t.Fatalf("focus title: %v", err)
	}
	tt.Type("Dentist")
	if err := tt.Focus(locales.EventLocation()); err != nil {
		t.Fatalf("focus location: %v", err)
	}
	tt.Type("Clinic")
	if err := tt.Click(locales.Create()); err != nil {
		t.Fatalf("create event: %v", err)
	}
	pumpUntil(t, tt, "event created", func() bool {
		src.mu.Lock()
		defer src.mu.Unlock()
		return len(src.created) == 1
	})
	src.mu.Lock()
	req := src.created[0]
	src.mu.Unlock()
	if req.Title != "Dentist" || req.Location != "Clinic" {
		t.Fatalf("created request = %+v", req)
	}
	if req.StartTime.IsZero() || req.EndTime.Before(req.StartTime) {
		t.Fatalf("created times = %v – %v", req.StartTime, req.EndTime)
	}
	pumpUntil(t, tt, "editor closed", func() bool { return !tt.HasText(locales.CalendarEventCreate()) })
}

func TestCalendarSearchAndNotableFilter(t *testing.T) {
	src := newCalendarTestSource()
	app, tt := newTestApp(src, 1280, 900)
	defer tt.Close()
	app.applyToken("tok", "", false)
	app.openCalendar("me")
	pumpUntil(t, tt, "calendar loaded", func() bool { return tt.HasText("Team lunch") })

	if err := tt.Click(locales.SearchEvents()); err != nil {
		t.Fatalf("open search: %v", err)
	}
	pumpUntil(t, tt, "search field", func() bool {
		return tt.HasText(locales.EventHubSearchClose())
	})
	if err := tt.Focus(locales.SearchEvents()); err != nil {
		t.Fatalf("focus search: %v", err)
	}
	tt.Type("Team")
	pumpUntil(t, tt, "search results", func() bool {
		src.mu.Lock()
		defer src.mu.Unlock()
		return len(src.searchQueries) > 0
	})
	src.mu.Lock()
	q := src.searchQueries[len(src.searchQueries)-1]
	src.mu.Unlock()
	if q.Query != "Team" {
		t.Fatalf("search query = %q, want Team", q.Query)
	}
	pumpUntil(t, tt, "search result rendered", func() bool { return tt.HasText("Team lunch") })
}

func TestCalendarEditsAndDeletesFromDetail(t *testing.T) {
	src := newCalendarTestSource()
	app, tt := newTestApp(src, 1280, 900)
	defer tt.Close()
	app.applyToken("tok", "", false)
	app.openCalendarEvent("me", "ev-1")
	pumpUntil(t, tt, "event detail", func() bool {
		return tt.HasText("Team lunch") && tt.HasText("Year end lunch")
	})
	settleMotion(tt)

	if err := tt.Click(locales.Edit()); err != nil {
		t.Fatalf("open edit: %v", err)
	}
	pumpUntil(t, tt, "edit dialog", func() bool { return tt.HasText(locales.CalendarEventUpdate()) })
	if err := tt.Focus(locales.EventTitle()); err != nil {
		t.Fatalf("focus title: %v", err)
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("Updated lunch")
	if err := tt.Click(locales.Update()); err != nil {
		t.Fatalf("update event: %v", err)
	}
	pumpUntil(t, tt, "event updated", func() bool {
		src.mu.Lock()
		defer src.mu.Unlock()
		return len(src.updated) == 1
	})
	src.mu.Lock()
	upd := src.updated[0]
	src.mu.Unlock()
	if upd.Title == nil || *upd.Title != "Updated lunch" {
		t.Fatalf("update title = %v", upd.Title)
	}
	pumpUntil(t, tt, "detail reloaded", func() bool {
		return tt.HasText("Updated lunch") && !tt.HasText(locales.CalendarEventUpdate())
	})

	if err := tt.Click(locales.Delete()); err != nil {
		t.Fatalf("open delete confirm: %v", err)
	}
	pumpUntil(t, tt, "delete confirm", func() bool {
		return tt.HasText(locales.CalendarEventDeleteConfirm())
	})
	if err := tt.Click(locales.Delete()); err != nil {
		t.Fatalf("confirm delete: %v", err)
	}
	pumpUntil(t, tt, "event deleted", func() bool {
		src.mu.Lock()
		defer src.mu.Unlock()
		return len(src.deleted) == 1 && src.deleted[0] == "ev-1"
	})
}

func TestCalendarEntryFromDashboardCountdownPill(t *testing.T) {
	src := newTestDashboardSource(testNow)
	app, tt := newTestApp(src, 1280, 900)
	defer tt.Close()
	app.applyToken("tok", "", false)
	app.replaceRoute(pathDashboard)
	pumpUntil(t, tt, "dashboard countdown pill", func() bool { return tt.HasText(locales.EventCalendar()) })
	if err := tt.Click(locales.EventCalendar()); err != nil {
		t.Fatalf("open calendar from dashboard: %v", err)
	}
	pumpUntil(t, tt, "calendar page", func() bool {
		return strings.HasPrefix(app.nav.router.Path(), "/calendar/") && tt.HasText(locales.EventHubFilters())
	})
}

func TestCalendarIncludeNotableToggleRefetches(t *testing.T) {
	src := newCalendarTestSource()
	app, tt := newTestApp(src, 1280, 900)
	defer tt.Close()
	app.applyToken("tok", "", false)
	app.openCalendar("me")
	pumpUntil(t, tt, "calendar loaded", func() bool { return tt.HasText("Team lunch") })
	settleMotion(tt)

	if err := tt.Click(locales.EventHubFilters()); err != nil {
		t.Fatalf("open filters: %v", err)
	}
	pumpUntil(t, tt, "filter dialog", func() bool { return tt.HasText(locales.EventHubIncludeNotableDays()) })
	if err := tt.Click(locales.EventHubIncludeNotableDays()); err != nil {
		t.Fatalf("toggle notable days: %v", err)
	}
	pumpUntil(t, tt, "calendar refetched without notable days", func() bool {
		src.mu.Lock()
		defer src.mu.Unlock()
		last := src.calendarCalls[len(src.calendarCalls)-1]
		return last.notable == false
	})
}
