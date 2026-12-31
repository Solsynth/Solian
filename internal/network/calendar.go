package network

import (
	"context"
	"encoding/json"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Event visibility levels matching EventVisibility on the server.
const (
	EventVisibilityPrivate = 0
	EventVisibilityFriends = 100
	EventVisibilityPublic  = 200
)

// RecurrenceFrequency values matching RecurrenceFrequency on the server.
const (
	RecurrenceNone    = 0
	RecurrenceDaily   = 1
	RecurrenceWeekly  = 2
	RecurrenceMonthly = 3
	RecurrenceYearly  = 4
)

// Notable day tags matching NotableDayTag on the server.
const (
	NotableDayTagHoliday     = 0
	NotableDayTagEvent       = 1
	NotableDayTagAnniversary = 2
	NotableDayTagMemorial    = 3
	NotableDayTagFestival    = 4
)

// Holiday types matching NotableHolidayType on the server.
const (
	NotableHolidayPublic      = 0
	NotableHolidayBank        = 1
	NotableHolidaySchool      = 2
	NotableHolidayAuthorities = 3
	NotableHolidayOptional    = 4
	NotableHolidayObservance  = 5
)

// RecurrencePattern is an event's recurrence rule (RecurrencePattern on the
// server). DaysOfWeek uses weekday names such as "Monday".
type RecurrencePattern struct {
	Frequency   int        `json:"frequency"`
	Interval    int        `json:"interval"`
	EndDate     *time.Time `json:"end_date,omitempty"`
	Occurrences *int       `json:"occurrences,omitempty"`
	DaysOfWeek  []string   `json:"days_of_week,omitempty"`
	DayOfMonth  *int       `json:"day_of_month,omitempty"`
	MonthOfYear *int       `json:"month_of_year,omitempty"`
}

// UserCalendarEvent is a calendar event owned by an account.
type UserCalendarEvent struct {
	ID          string             `json:"id"`
	Title       string             `json:"title"`
	Description string             `json:"description"`
	Location    string             `json:"location"`
	StartTime   time.Time          `json:"start_time"`
	EndTime     time.Time          `json:"end_time"`
	IsAllDay    bool               `json:"is_all_day"`
	Visibility  int                `json:"visibility"`
	Recurrence  *RecurrencePattern `json:"recurrence"`
	Tags        []string           `json:"tags"`
	Meta        map[string]any     `json:"meta"`
	Icon        *File              `json:"icon"`
	Background  *File              `json:"background"`
	AccountID   string             `json:"account_id"`
	Account     *Account           `json:"account"`
	CreatedAt   time.Time          `json:"created_at"`
	UpdatedAt   time.Time          `json:"updated_at"`
	DeletedAt   *time.Time         `json:"deleted_at"`
}

// NotableDay is a holiday or notable date attached to a calendar entry.
type NotableDay struct {
	Date           time.Time      `json:"date"`
	LocalName      string         `json:"local_name"`
	GlobalName     string         `json:"global_name"`
	LocalizableKey string         `json:"localizable_key"`
	CountryCode    string         `json:"country_code"`
	Description    string         `json:"description"`
	Meta           map[string]any `json:"meta"`
	OccurrenceKey  string         `json:"occurrence_key"`
	Holidays       []int          `json:"holidays"`
	Tags           []int          `json:"tags"`
}

// UnmarshalJSON accepts both numeric enum values (the server's default) and
// their string names for Holidays and Tags.
func (n *NotableDay) UnmarshalJSON(data []byte) error {
	type alias NotableDay
	raw := struct {
		*alias
		Holidays json.RawMessage `json:"holidays"`
		Tags     json.RawMessage `json:"tags"`
	}{alias: (*alias)(n)}
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	n.Holidays = flexEnumList(raw.Holidays, map[string]int{
		"public":      NotableHolidayPublic,
		"bank":        NotableHolidayBank,
		"school":      NotableHolidaySchool,
		"authorities": NotableHolidayAuthorities,
		"optional":    NotableHolidayOptional,
		"observance":  NotableHolidayObservance,
	})
	n.Tags = flexEnumList(raw.Tags, map[string]int{
		"holiday":     NotableDayTagHoliday,
		"event":       NotableDayTagEvent,
		"anniversary": NotableDayTagAnniversary,
		"memorial":    NotableDayTagMemorial,
		"festival":    NotableDayTagFestival,
	})
	return nil
}

// DisplayName is the localized name when present, else the global name.
func (n NotableDay) DisplayName() string {
	if s := strings.TrimSpace(n.LocalName); s != "" {
		return s
	}
	if s := strings.TrimSpace(n.GlobalName); s != "" {
		return s
	}
	return n.LocalizableKey
}

// MergedCalendarEvent is one entry of the merged calendar response.
type MergedCalendarEvent struct {
	ID          string         `json:"id"`
	Type        string         `json:"type"`
	Title       string         `json:"title"`
	Description string         `json:"description"`
	Location    string         `json:"location"`
	StartTime   time.Time      `json:"start_time"`
	EndTime     time.Time      `json:"end_time"`
	IsAllDay    bool           `json:"is_all_day"`
	Meta        map[string]any `json:"meta"`
}

// EventCalendarEntry is one day returned by the event calendar endpoint.
type EventCalendarEntry struct {
	Date         time.Time             `json:"date"`
	CheckIn      *CheckInResult        `json:"check_in_result"`
	Statuses     []AccountStatus       `json:"statuses"`
	UserEvents   []UserCalendarEvent   `json:"user_events"`
	NotableDays  []NotableDay          `json:"notable_days"`
	MergedEvents []MergedCalendarEvent `json:"merged_events"`
}

// CalendarEventPage is one page of ListCalendarEvents.
type CalendarEventPage struct {
	Events []UserCalendarEvent
	Total  int
}

// CalendarSearchQuery filters calendar events and notable days.
type CalendarSearchQuery struct {
	Query         string
	AccountID     string
	Tags          []string
	StartTime     *time.Time
	EndTime       *time.Time
	NotableDayTag *int
	Offset        int
	Take          int
}

// CalendarSearchResult is one hit from the calendar search endpoint.
type CalendarSearchResult struct {
	Type       string
	StartTime  time.Time
	EndTime    time.Time
	UserEvent  *UserCalendarEvent
	NotableDay *NotableDay
}

// UnmarshalJSON accepts type spelled as an enum number or name.
func (r *CalendarSearchResult) UnmarshalJSON(data []byte) error {
	var raw struct {
		Type       json.RawMessage    `json:"type"`
		StartTime  time.Time          `json:"start_time"`
		EndTime    time.Time          `json:"end_time"`
		UserEvent  *UserCalendarEvent `json:"user_event"`
		NotableDay *NotableDay        `json:"notable_day"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	r.StartTime = raw.StartTime
	r.EndTime = raw.EndTime
	r.UserEvent = raw.UserEvent
	r.NotableDay = raw.NotableDay
	name := strings.ToLower(strings.TrimSpace(stringValue(raw.Type)))
	isNotable := false
	if name == "" {
		if flexibleEnum(raw.Type, nil) == 1 {
			isNotable = true
		}
	} else if name == "notableday" {
		isNotable = true
	}
	if isNotable {
		r.Type = "NotableDay"
	} else {
		r.Type = "UserEvent"
	}
	return nil
}

// CreateCalendarEventRequest is the payload for creating a calendar event.
type CreateCalendarEventRequest struct {
	Title        string             `json:"title"`
	Description  string             `json:"description,omitempty"`
	Location     string             `json:"location,omitempty"`
	StartTime    time.Time          `json:"start_time"`
	EndTime      time.Time          `json:"end_time"`
	IsAllDay     bool               `json:"is_all_day"`
	Visibility   int                `json:"visibility"`
	Recurrence   *RecurrencePattern `json:"recurrence,omitempty"`
	Tags         []string           `json:"tags"`
	Meta         map[string]any     `json:"meta,omitempty"`
	IconID       string             `json:"icon_id,omitempty"`
	BackgroundID string             `json:"background_id,omitempty"`
}

// UpdateCalendarEventRequest is the payload for updating a calendar event.
// Nil fields are left untouched; SetRecurrence sends Recurrence even when nil
// so clearing the recurrence works.
type UpdateCalendarEventRequest struct {
	Title         *string
	Description   *string
	Location      *string
	StartTime     *time.Time
	EndTime       *time.Time
	IsAllDay      *bool
	Visibility    *int
	SetRecurrence bool
	Recurrence    *RecurrencePattern
	Tags          []string
	Meta          map[string]any
	IconID        *string
	BackgroundID  *string
}

func (r UpdateCalendarEventRequest) payload() map[string]any {
	out := map[string]any{}
	if r.Title != nil {
		out["title"] = *r.Title
	}
	if r.Description != nil {
		out["description"] = *r.Description
	}
	if r.Location != nil {
		out["location"] = *r.Location
	}
	if r.StartTime != nil {
		out["start_time"] = r.StartTime.UTC()
	}
	if r.EndTime != nil {
		out["end_time"] = r.EndTime.UTC()
	}
	if r.IsAllDay != nil {
		out["is_all_day"] = *r.IsAllDay
	}
	if r.Visibility != nil {
		out["visibility"] = *r.Visibility
	}
	if r.SetRecurrence {
		out["recurrence"] = r.Recurrence
	}
	if r.Tags != nil {
		out["tags"] = r.Tags
	}
	if r.Meta != nil {
		out["meta"] = r.Meta
	}
	if r.IconID != nil {
		out["icon_id"] = *r.IconID
	}
	if r.BackgroundID != nil {
		out["background_id"] = *r.BackgroundID
	}
	return out
}

func calendarAccountPath(username string) string {
	name := strings.TrimPrefix(strings.TrimSpace(username), "@")
	if name == "" || name == "me" {
		return "/stargate/accounts/me"
	}
	return "/stargate/accounts/" + url.PathEscape(name)
}

// GetEventCalendar fetches one month of a user's event calendar. username
// "me" (or empty) means the authenticated account.
func (c *Client) GetEventCalendar(ctx context.Context, username string, year, month int, includeNotableDays bool) ([]EventCalendarEntry, error) {
	params := url.Values{}
	params.Set("year", strconv.Itoa(year))
	params.Set("month", strconv.Itoa(month))
	params.Set("includeNotableDays", strconv.FormatBool(includeNotableDays))
	var entries []EventCalendarEntry
	if _, err := c.getJSON(ctx, calendarAccountPath(username)+"/calendar", params, &entries); err != nil {
		return nil, err
	}
	return entries, nil
}

// GetMergedCalendar fetches the merged monthly calendar entry for a user.
func (c *Client) GetMergedCalendar(ctx context.Context, username string, year, month int) (EventCalendarEntry, error) {
	params := url.Values{}
	params.Set("year", strconv.Itoa(year))
	params.Set("month", strconv.Itoa(month))
	var entry EventCalendarEntry
	if _, err := c.getJSON(ctx, calendarAccountPath(username)+"/calendar/merged", params, &entry); err != nil {
		return EventCalendarEntry{}, err
	}
	return entry, nil
}

// ListCalendarEvents fetches accessible calendar events, optionally filtered.
func (c *Client) ListCalendarEvents(ctx context.Context, accountID string, startTime, endTime *time.Time, query string, tags []string, offset, take int) (CalendarEventPage, error) {
	if take <= 0 {
		take = 50
	}
	params := url.Values{}
	params.Set("offset", strconv.Itoa(max(offset, 0)))
	params.Set("take", strconv.Itoa(take))
	if strings.TrimSpace(accountID) != "" {
		params.Set("accountId", strings.TrimSpace(accountID))
	}
	if strings.TrimSpace(query) != "" {
		params.Set("query", strings.TrimSpace(query))
	}
	for _, tag := range tags {
		if t := strings.TrimSpace(tag); t != "" {
			params.Add("tags", t)
		}
	}
	if startTime != nil {
		params.Set("startTime", startTime.UTC().Format(time.RFC3339))
	}
	if endTime != nil {
		params.Set("endTime", endTime.UTC().Format(time.RFC3339))
	}
	var events []UserCalendarEvent
	total, err := c.getJSON(ctx, "/stargate/accounts/me/calendar/events", params, &events)
	if err != nil {
		return CalendarEventPage{}, err
	}
	return CalendarEventPage{Events: events, Total: total}, nil
}

// CreateCalendarEvent creates a calendar event for the current account.
func (c *Client) CreateCalendarEvent(ctx context.Context, req CreateCalendarEventRequest) (UserCalendarEvent, error) {
	req.StartTime = req.StartTime.UTC()
	req.EndTime = req.EndTime.UTC()
	var out UserCalendarEvent
	if err := c.postJSON(ctx, "/stargate/accounts/me/calendar/events", req, &out); err != nil {
		return UserCalendarEvent{}, err
	}
	return out, nil
}

// GetUserCalendarEvent fetches one event by its owner's username.
func (c *Client) GetUserCalendarEvent(ctx context.Context, username, id string) (UserCalendarEvent, error) {
	var out UserCalendarEvent
	if _, err := c.getJSON(ctx, calendarAccountPath(username)+"/calendar/events/"+url.PathEscape(id), nil, &out); err != nil {
		return UserCalendarEvent{}, err
	}
	return out, nil
}

// UpdateCalendarEvent updates a calendar event owned by the current account.
func (c *Client) UpdateCalendarEvent(ctx context.Context, id string, req UpdateCalendarEventRequest) (UserCalendarEvent, error) {
	var out UserCalendarEvent
	if err := c.putJSON(ctx, "/stargate/accounts/me/calendar/events/"+url.PathEscape(id), req.payload(), &out); err != nil {
		return UserCalendarEvent{}, err
	}
	return out, nil
}

// DeleteCalendarEvent deletes a calendar event owned by the current account.
func (c *Client) DeleteCalendarEvent(ctx context.Context, id string) error {
	return c.deleteJSON(ctx, "/stargate/accounts/me/calendar/events/"+url.PathEscape(id), nil, nil)
}

// ListCalendarSubscriptions returns account IDs whose public calendars the
// current user follows.
func (c *Client) ListCalendarSubscriptions(ctx context.Context) ([]string, error) {
	var ids []string
	if _, err := c.getJSON(ctx, "/stargate/accounts/me/calendar/subscriptions", nil, &ids); err != nil {
		return nil, err
	}
	return ids, nil
}

// SubscribeToCalendar subscribes to an account's public events.
func (c *Client) SubscribeToCalendar(ctx context.Context, accountID string) error {
	return c.postJSON(ctx, "/stargate/accounts/me/calendar/subscriptions/"+url.PathEscape(accountID), nil, nil)
}

// UnsubscribeFromCalendar removes a calendar subscription.
func (c *Client) UnsubscribeFromCalendar(ctx context.Context, accountID string) error {
	return c.deleteJSON(ctx, "/stargate/accounts/me/calendar/subscriptions/"+url.PathEscape(accountID), nil, nil)
}

// ListUsedCalendarTags returns the current user's distinct event tags.
func (c *Client) ListUsedCalendarTags(ctx context.Context) ([]string, error) {
	var tags []string
	if _, err := c.getJSON(ctx, "/stargate/accounts/me/calendar/tags", nil, &tags); err != nil {
		return nil, err
	}
	return tags, nil
}

// SearchCalendarEvents searches accessible events and notable days.
func (c *Client) SearchCalendarEvents(ctx context.Context, q CalendarSearchQuery) ([]CalendarSearchResult, error) {
	take := q.Take
	if take <= 0 {
		take = 50
	}
	params := url.Values{}
	params.Set("offset", strconv.Itoa(max(q.Offset, 0)))
	params.Set("take", strconv.Itoa(take))
	if strings.TrimSpace(q.Query) != "" {
		params.Set("query", strings.TrimSpace(q.Query))
	}
	if strings.TrimSpace(q.AccountID) != "" {
		params.Set("accountId", strings.TrimSpace(q.AccountID))
	}
	for _, tag := range q.Tags {
		if t := strings.TrimSpace(tag); t != "" {
			params.Add("tags", t)
		}
	}
	if q.StartTime != nil {
		params.Set("startTime", q.StartTime.UTC().Format(time.RFC3339))
	}
	if q.EndTime != nil {
		params.Set("endTime", q.EndTime.UTC().Format(time.RFC3339))
	}
	if q.NotableDayTag != nil {
		params.Set("notableDayTag", strconv.Itoa(*q.NotableDayTag))
	}
	var items []CalendarSearchResult
	if _, err := c.getJSON(ctx, "/stargate/accounts/me/calendar/search", params, &items); err != nil {
		return nil, err
	}
	return items, nil
}

// GetNotableDayDetail fetches the generated detail for a notable day key.
func (c *Client) GetNotableDayDetail(ctx context.Context, occurrenceKey string) (NotableDay, error) {
	var out NotableDay
	if _, err := c.getJSON(ctx, "/stargate/accounts/me/calendar/notable-days/"+url.PathEscape(occurrenceKey), nil, &out); err != nil {
		return NotableDay{}, err
	}
	return out, nil
}

// ListCalendarCountdowns fetches upcoming event countdowns for a user.
func (c *Client) ListCalendarCountdowns(ctx context.Context, username string, includeNotableDays bool, tag string, offset, take int) ([]EventCountdownItem, error) {
	if take <= 0 {
		take = 20
	}
	params := url.Values{}
	params.Set("take", strconv.Itoa(take))
	params.Set("offset", strconv.Itoa(max(offset, 0)))
	params.Set("includeNotableDays", strconv.FormatBool(includeNotableDays))
	if strings.TrimSpace(tag) != "" {
		params.Set("tag", strings.TrimSpace(tag))
	}
	var items []EventCountdownItem
	if _, err := c.getJSON(ctx, calendarAccountPath(username)+"/calendar/countdown", params, &items); err != nil {
		return nil, err
	}
	return items, nil
}

func flexEnumList(raw json.RawMessage, names map[string]int) []int {
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	var items []json.RawMessage
	if err := json.Unmarshal(raw, &items); err != nil {
		return nil
	}
	out := make([]int, 0, len(items))
	for _, item := range items {
		if n, ok := parseEnumItem(item, names); ok {
			out = append(out, n)
		}
	}
	return out
}

func parseEnumItem(raw json.RawMessage, names map[string]int) (int, bool) {
	text := strings.TrimSpace(string(raw))
	if text == "" || text == "null" {
		return 0, false
	}
	if n, err := strconv.Atoi(text); err == nil {
		return n, true
	}
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		return 0, false
	}
	n, ok := names[strings.ToLower(strings.TrimSpace(s))]
	return n, ok
}
