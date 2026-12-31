package network

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestCalendarClientEndpoints(t *testing.T) {
	var gotPaths []string
	var gotQueries []string
	var createBody map[string]any
	var updateBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPaths = append(gotPaths, r.URL.Path)
		gotQueries = append(gotQueries, r.URL.RawQuery)
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/stargate/accounts/me/calendar":
			_, _ = w.Write([]byte(`[{
				"date":"2026-12-31T00:00:00Z",
				"check_in_result":{"id":"ci-1","level":4,"tips":[],"account_id":"u1","created_at":"2026-12-31T08:00:00Z","updated_at":"2026-12-31T08:00:00Z"},
				"statuses":[{"id":"s1","attitude":0,"is_online":true,"label":"Coding"}],
				"user_events":[{"id":"ev-1","title":"Lunch","start_time":"2026-12-31T12:00:00Z","end_time":"2026-12-31T13:00:00Z","visibility":100,"tags":["work"],"account_id":"u1","created_at":"2026-12-30T00:00:00Z","updated_at":"2026-12-30T00:00:00Z"}],
				"notable_days":[{"date":"2026-12-31T00:00:00Z","global_name":"New Year's Eve","localizable_key":"newYearEve","occurrence_key":"cn|2026-12-31|nye","holidays":["public"],"tags":["holiday",1]}]
			}]`))
		case r.Method == http.MethodGet && r.URL.Path == "/stargate/accounts/alice/calendar":
			_, _ = w.Write([]byte(`[]`))
		case r.Method == http.MethodGet && r.URL.Path == "/stargate/accounts/me/calendar/search":
			_, _ = w.Write([]byte(`[
				{"type":0,"start_time":"2026-12-31T12:00:00Z","end_time":"2026-12-31T13:00:00Z","user_event":{"id":"ev-1","title":"Lunch","start_time":"2026-12-31T12:00:00Z","end_time":"2026-12-31T13:00:00Z","account_id":"u1"}},
				{"type":"NotableDay","start_time":"2026-12-31T00:00:00Z","end_time":"2026-12-31T23:59:59Z","notable_day":{"date":"2026-12-31T00:00:00Z","global_name":"New Year's Eve"}}
			]`))
		case r.Method == http.MethodGet && r.URL.Path == "/stargate/accounts/me/calendar/tags":
			_, _ = w.Write([]byte(`["work","birthday"]`))
		case r.Method == http.MethodGet && r.URL.Path == "/stargate/accounts/me/calendar/notable-days/cn|2026-12-31|nye":
			_, _ = w.Write([]byte(`{"date":"2026-12-31T00:00:00Z","global_name":"New Year's Eve","description":"Last day","tags":[0]}`))
		case r.Method == http.MethodGet && r.URL.Path == "/stargate/accounts/me/calendar/countdown":
			_, _ = w.Write([]byte(`[{"event_type":0,"title":"Lunch","start_time":"2026-12-31T12:00:00Z","end_time":"2026-12-31T13:00:00Z","is_ongoing":true}]`))
		case r.Method == http.MethodGet && r.URL.Path == "/stargate/accounts/me/calendar/events":
			w.Header().Set("X-Total", "1")
			_, _ = w.Write([]byte(`[{"id":"ev-1","title":"Lunch","start_time":"2026-12-31T12:00:00Z","end_time":"2026-12-31T13:00:00Z","account_id":"u1"}]`))
		case r.Method == http.MethodPost && r.URL.Path == "/stargate/accounts/me/calendar/events":
			_ = json.NewDecoder(r.Body).Decode(&createBody)
			_, _ = w.Write([]byte(`{"id":"ev-new","title":"Dentist","start_time":"2026-12-31T09:00:00Z","end_time":"2026-12-31T10:00:00Z","account_id":"u1"}`))
		case r.Method == http.MethodGet && r.URL.Path == "/stargate/accounts/me/calendar/events/ev-1":
			_, _ = w.Write([]byte(`{"id":"ev-1","title":"Lunch","start_time":"2026-12-31T12:00:00Z","end_time":"2026-12-31T13:00:00Z","account_id":"u1"}`))
		case r.Method == http.MethodPut && r.URL.Path == "/stargate/accounts/me/calendar/events/ev-1":
			_ = json.NewDecoder(r.Body).Decode(&updateBody)
			_, _ = w.Write([]byte(`{"id":"ev-1","title":"Updated","start_time":"2026-12-31T12:00:00Z","end_time":"2026-12-31T13:00:00Z","account_id":"u1"}`))
		case r.Method == http.MethodDelete && r.URL.Path == "/stargate/accounts/me/calendar/events/ev-1":
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodGet && r.URL.Path == "/stargate/accounts/me/calendar/subscriptions":
			_, _ = w.Write([]byte(`["acc-1"]`))
		case r.Method == http.MethodPost && r.URL.Path == "/stargate/accounts/me/calendar/subscriptions/acc-1":
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"id":"sub-1","subscriber_id":"u1","target_account_id":"acc-1"}`))
		case r.Method == http.MethodDelete && r.URL.Path == "/stargate/accounts/me/calendar/subscriptions/acc-1":
			w.WriteHeader(http.StatusNoContent)
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	c := NewClient(srv.URL)
	ctx := context.Background()

	entries, err := c.GetEventCalendar(ctx, "me", 2026, 12, true)
	if err != nil || len(entries) != 1 {
		t.Fatalf("GetEventCalendar = %+v, %v", entries, err)
	}
	e := entries[0]
	if e.CheckIn == nil || e.CheckIn.Level != 4 || len(e.Statuses) != 1 || e.Statuses[0].Label != "Coding" {
		t.Fatalf("entry details = %+v", e)
	}
	if len(e.UserEvents) != 1 || e.UserEvents[0].Title != "Lunch" || e.UserEvents[0].Visibility != EventVisibilityFriends {
		t.Fatalf("user events = %+v", e.UserEvents)
	}
	if len(e.NotableDays) != 1 || e.NotableDays[0].DisplayName() != "New Year's Eve" {
		t.Fatalf("notable days = %+v", e.NotableDays)
	}
	if len(e.NotableDays[0].Holidays) != 1 || e.NotableDays[0].Holidays[0] != NotableHolidayPublic {
		t.Fatalf("holidays = %+v", e.NotableDays[0].Holidays)
	}
	if len(e.NotableDays[0].Tags) != 2 || e.NotableDays[0].Tags[0] != NotableDayTagHoliday || e.NotableDays[0].Tags[1] != NotableDayTagEvent {
		t.Fatalf("notable tags = %+v", e.NotableDays[0].Tags)
	}
	if !strings.Contains(gotQueries[0], "includeNotableDays=true") || !strings.Contains(gotQueries[0], "year=2026") || !strings.Contains(gotQueries[0], "month=12") {
		t.Fatalf("calendar query = %q", gotQueries[0])
	}
	if _, err := c.GetEventCalendar(ctx, "alice", 2026, 12, false); err != nil {
		t.Fatalf("GetEventCalendar alice: %v", err)
	}

	tag := NotableDayTagFestival
	results, err := c.SearchCalendarEvents(ctx, CalendarSearchQuery{
		Query: "Team", Tags: []string{"work", "birthday"}, NotableDayTag: &tag,
	})
	if err != nil || len(results) != 2 {
		t.Fatalf("SearchCalendarEvents = %+v, %v", results, err)
	}
	if results[0].Type != "UserEvent" || results[0].UserEvent == nil || results[0].UserEvent.Title != "Lunch" {
		t.Fatalf("user result = %+v", results[0])
	}
	if results[1].Type != "NotableDay" || results[1].NotableDay == nil {
		t.Fatalf("notable result = %+v", results[1])
	}
	searchQuery := gotQueries[len(gotPaths)-1]
	_ = searchQuery
	for _, q := range gotQueries {
		if strings.Contains(q, "query=Team") {
			for _, want := range []string{"tags=work", "tags=birthday", "notableDayTag=4"} {
				if !strings.Contains(q, want) {
					t.Errorf("search query %q lacks %q", q, want)
				}
			}
		}
	}

	tags, err := c.ListUsedCalendarTags(ctx)
	if err != nil || len(tags) != 2 || tags[0] != "work" {
		t.Fatalf("ListUsedCalendarTags = %+v, %v", tags, err)
	}
	detail, err := c.GetNotableDayDetail(ctx, "cn|2026-12-31|nye")
	if err != nil || detail.Description != "Last day" {
		t.Fatalf("GetNotableDayDetail = %+v, %v", detail, err)
	}
	countdowns, err := c.ListCalendarCountdowns(ctx, "me", true, "", 0, 10)
	if err != nil || len(countdowns) != 1 || !countdowns[0].IsOngoing {
		t.Fatalf("ListCalendarCountdowns = %+v, %v", countdowns, err)
	}
	page, err := c.ListCalendarEvents(ctx, "", nil, nil, "", nil, 0, 10)
	if err != nil || page.Total != 1 || len(page.Events) != 1 {
		t.Fatalf("ListCalendarEvents = %+v, %v", page, err)
	}

	start := time.Date(2026, 12, 31, 9, 0, 0, 0, time.UTC)
	end := start.Add(time.Hour)
	occ := 3
	created, err := c.CreateCalendarEvent(ctx, CreateCalendarEventRequest{
		Title: "Dentist", StartTime: start, EndTime: end, Visibility: EventVisibilityPrivate,
		Recurrence: &RecurrencePattern{Frequency: RecurrenceWeekly, Interval: 2, Occurrences: &occ, DaysOfWeek: []string{"Thursday"}},
		Tags:       []string{"health"},
	})
	if err != nil || created.ID != "ev-new" {
		t.Fatalf("CreateCalendarEvent = %+v, %v", created, err)
	}
	if createBody["title"] != "Dentist" || createBody["tags"].([]any)[0] != "health" {
		t.Fatalf("create body = %+v", createBody)
	}
	if rec, ok := createBody["recurrence"].(map[string]any); !ok || rec["frequency"] != float64(RecurrenceWeekly) {
		t.Fatalf("create recurrence = %+v", createBody["recurrence"])
	}
	got, err := c.GetUserCalendarEvent(ctx, "me", "ev-1")
	if err != nil || got.Title != "Lunch" {
		t.Fatalf("GetUserCalendarEvent = %+v, %v", got, err)
	}
	updated, err := c.UpdateCalendarEvent(ctx, "ev-1", UpdateCalendarEventRequest{
		Title: new("Updated"), SetRecurrence: true, Recurrence: nil, Tags: []string{},
	})
	if err != nil || updated.Title != "Updated" {
		t.Fatalf("UpdateCalendarEvent = %+v, %v", updated, err)
	}
	if updateBody["title"] != "Updated" {
		t.Fatalf("update body = %+v", updateBody)
	}
	if rec, ok := updateBody["recurrence"]; !ok || rec != nil {
		t.Fatalf("update recurrence = %v (present=%v), want explicit null", rec, ok)
	}
	if err := c.DeleteCalendarEvent(ctx, "ev-1"); err != nil {
		t.Fatalf("DeleteCalendarEvent: %v", err)
	}
	subs, err := c.ListCalendarSubscriptions(ctx)
	if err != nil || len(subs) != 1 || subs[0] != "acc-1" {
		t.Fatalf("ListCalendarSubscriptions = %+v, %v", subs, err)
	}
	if err := c.SubscribeToCalendar(ctx, "acc-1"); err != nil {
		t.Fatalf("SubscribeToCalendar: %v", err)
	}
	if err := c.UnsubscribeFromCalendar(ctx, "acc-1"); err != nil {
		t.Fatalf("UnsubscribeFromCalendar: %v", err)
	}
}
