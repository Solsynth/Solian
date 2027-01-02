package network

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// CheckInResult is today's daily check-in / omikuji draw returned by
// GET/POST /stargate/accounts/me/check-in.
type CheckInResult struct {
	ID            string                `json:"id"`
	Level         int                   `json:"level"`
	Tips          []FortuneTip          `json:"tips"`
	FortuneReport *CheckInFortuneReport `json:"fortune_report"`
	AccountID     string                `json:"account_id"`
	Account       *Account              `json:"account"`
	CreatedAt     time.Time             `json:"created_at"`
	UpdatedAt     time.Time             `json:"updated_at"`
	DeletedAt     *time.Time            `json:"deleted_at"`
	BackdatedFrom *time.Time            `json:"backdated_from"`
}

// CheckInFortuneReport is the structured omikuji report attached to a draw.
type CheckInFortuneReport struct {
	Version        int    `json:"version"`
	Poem           string `json:"poem"`
	Summary        string `json:"summary"`
	SummaryDetail  string `json:"summary_detail"`
	Wish           string `json:"wish"`
	Love           string `json:"love"`
	Study          string `json:"study"`
	Career         string `json:"career"`
	Health         string `json:"health"`
	LostItem       string `json:"lost_item"`
	LuckyColor     string `json:"lucky_color"`
	LuckyDirection string `json:"lucky_direction"`
	LuckyTime      string `json:"lucky_time"`
	LuckyItem      string `json:"lucky_item"`
	LuckyAction    string `json:"lucky_action"`
	AvoidAction    string `json:"avoid_action"`
	Ritual         string `json:"ritual"`
}

// FortuneTip is one positive (宜) or negative (忌) guidance entry.
type FortuneTip struct {
	IsPositive bool   `json:"is_positive"`
	Title      string `json:"title"`
	Content    string `json:"content"`
}

// FortuneSaying is a literary quote returned by GET /stargate/fortune/random.
type FortuneSaying struct {
	Content  string `json:"content"`
	Source   string `json:"source"`
	Language string `json:"language"`
}

// EventCountdownType values matching SnEventCountdownType.
const (
	EventCountdownUserEvent  = 0
	EventCountdownCheckIn    = 1
	EventCountdownStatus     = 2
	EventCountdownNotableDay = 3
)

// EventCountdownItem is an upcoming holiday or user calendar event returned by
// GET /stargate/accounts/me/calendar/countdown.
type EventCountdownItem struct {
	EventID        string         `json:"event_id"`
	EventType      int            `json:"event_type"`
	Title          string         `json:"title"`
	Description    string         `json:"description"`
	Location       string         `json:"location"`
	StartTime      time.Time      `json:"start_time"`
	EndTime        time.Time      `json:"end_time"`
	IsAllDay       bool           `json:"is_all_day"`
	DaysRemaining  int            `json:"days_remaining"`
	HoursRemaining int            `json:"hours_remaining"`
	IsOngoing      bool           `json:"is_ongoing"`
	Meta           map[string]any `json:"meta"`
	AccountID      string         `json:"account_id"`
	Background     *File          `json:"background"`
	Icon           *File          `json:"icon"`
}

// FriendOverviewItem is one friend returned by GET /stargate/friends/overview.
type FriendOverviewItem struct {
	Account    Account           `json:"account"`
	Status     AccountStatus     `json:"status"`
	Activities []json.RawMessage `json:"activities"`
}

// ShowsOnlinePresence mirrors Solian's showsOnlinePresence helper.
func (f FriendOverviewItem) ShowsOnlinePresence() bool {
	return f.Status.IsOnline && !f.Status.IsInvisible
}

// IPGeoLocation is the approximate location returned by /stargate/ip-check/geo
// or geojs.io fallback.
type IPGeoLocation struct {
	Latitude    float64 `json:"latitude"`
	Longitude   float64 `json:"longitude"`
	City        string  `json:"city"`
	Subdivision string  `json:"subdivision"`
	Country     string  `json:"country"`
}

// Label formats "City, Subdivision, Country" or falls back to coordinates.
func (g IPGeoLocation) Label() string {
	var parts []string
	for _, s := range []string{g.City, g.Subdivision, g.Country} {
		if t := strings.TrimSpace(s); t != "" {
			parts = append(parts, t)
		}
	}
	if len(parts) > 0 {
		return strings.Join(parts, ", ")
	}
	return fmt.Sprintf("%.2f°, %.2f°", g.Latitude, g.Longitude)
}

// WeatherSnapshot is the current + hourly + daily weather forecast from Open-Meteo.
type WeatherSnapshot struct {
	Latitude            float64
	Longitude           float64
	LocationLabel       string
	Temperature         float64
	ApparentTemperature float64
	Humidity            float64
	WindSpeed           float64
	WindDirection       float64
	WindGusts           float64
	Precipitation       float64
	Pressure            float64
	CloudCover          float64
	WeatherCode         int
	IsDay               bool
	Hourly              []HourlyForecast
	Daily               []DailyForecast
	FetchedAt           time.Time
}

// HourlyForecast is one hour of the 24-hour forecast.
type HourlyForecast struct {
	Time                     time.Time
	Temperature              float64
	WeatherCode              int
	PrecipitationProbability float64
	IsDay                    bool
}

// DailyForecast is one day of the 7-day forecast.
type DailyForecast struct {
	Date                     time.Time
	WeatherCode              int
	TempMax                  float64
	TempMin                  float64
	PrecipitationProbability float64
	PrecipitationSum         float64
	UVIndexMax               float64
	WindSpeedMax             float64
}

// GetCheckInResultToday fetches today's check-in draw. Returns (nil, nil) when
// the server answers 404 (not yet checked in today).
func (c *Client) GetCheckInResultToday(ctx context.Context) (*CheckInResult, error) {
	endpoint := c.Server + "/stargate/accounts/me/check-in?version=2"
	resp, err := c.doWithAuthRetry(ctx, c.HTTP, true, func(tok string) (*http.Request, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Accept", "application/json")
		req.Header.Set("User-Agent", "SolianNext/0.1 (IUF)")
		if tok != "" {
			req.Header.Set("Authorization", "Bearer "+tok)
		}
		return req, nil
	})
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return nil, nil
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("check-in: %s", resp.Status)
	}
	var out CheckInResult
	if err := json.Unmarshal(body, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// CheckIn performs today's daily check-in draw.
func (c *Client) CheckIn(ctx context.Context) (*CheckInResult, error) {
	var out CheckInResult
	if err := c.postJSON(ctx, "/stargate/accounts/me/check-in?version=2", map[string]any{}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// GetRandomFortuneSaying fetches a random daily quote from /stargate/fortune/random.
func (c *Client) GetRandomFortuneSaying(ctx context.Context) (FortuneSaying, error) {
	var list []FortuneSaying
	if _, err := c.getJSON(ctx, "/stargate/fortune/random", nil, &list); err != nil {
		return FortuneSaying{}, err
	}
	if len(list) == 0 {
		return FortuneSaying{}, errors.New("empty fortune saying response")
	}
	return list[0], nil
}

// ListEventCountdowns fetches upcoming holiday and user event countdowns.
func (c *Client) ListEventCountdowns(ctx context.Context, includeNotableDays bool) ([]EventCountdownItem, error) {
	params := url.Values{}
	params.Set("take", "5")
	params.Set("offset", "0")
	params.Set("includeNotableDays", strconv.FormatBool(includeNotableDays))
	var items []EventCountdownItem
	if _, err := c.getJSON(ctx, "/stargate/accounts/me/calendar/countdown", params, &items); err != nil {
		return nil, err
	}
	return items, nil
}

// ListFriendsOverview fetches the authenticated user's friends presence list.
func (c *Client) ListFriendsOverview(ctx context.Context, includeOffline bool) ([]FriendOverviewItem, error) {
	params := url.Values{}
	if includeOffline {
		params.Set("includeOffline", "true")
	}
	var items []FriendOverviewItem
	if _, err := c.getJSON(ctx, "/stargate/friends/overview", params, &items); err != nil {
		return nil, err
	}
	return items, nil
}

// GetNotificationUnreadCount returns the unread notification count from /metoer/notifications/count.
func (c *Client) GetNotificationUnreadCount(ctx context.Context) (int, error) {
	var raw json.RawMessage
	if _, err := c.getJSON(ctx, "/metoer/notifications/count", nil, &raw); err != nil {
		return 0, err
	}
	var n int
	if err := json.Unmarshal(raw, &n); err == nil {
		return n, nil
	}
	var obj struct {
		Count int `json:"count"`
	}
	if err := json.Unmarshal(raw, &obj); err == nil {
		return obj.Count, nil
	}
	return 0, nil
}

// GetIPGeo resolves approximate location from Solar Network's /stargate/ip-check/geo,
// falling back to get.geojs.io if unavailable.
func (c *Client) GetIPGeo(ctx context.Context) (IPGeoLocation, error) {
	var loc IPGeoLocation
	if _, err := c.getJSON(ctx, "/stargate/ip-check/geo", nil, &loc); err == nil && (loc.Latitude != 0 || loc.Longitude != 0) {
		return loc, nil
	}
	// Public fallback (matching Solian's weather.dart).
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://get.geojs.io/v1/ip/geo.json", nil)
	if err != nil {
		return IPGeoLocation{}, err
	}
	req.Header.Set("User-Agent", "SolianNext/0.1 (IUF)")
	hc := c.HTTP
	if hc == nil {
		hc = &http.Client{Timeout: 8 * time.Second}
	}
	resp, err := hc.Do(req)
	if err != nil {
		return IPGeoLocation{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return IPGeoLocation{}, fmt.Errorf("geojs: %s", resp.Status)
	}
	var raw struct {
		Latitude  string `json:"latitude"`
		Longitude string `json:"longitude"`
		City      string `json:"city"`
		Region    string `json:"region"`
		Country   string `json:"country"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&raw); err != nil {
		return IPGeoLocation{}, err
	}
	lat, err1 := strconv.ParseFloat(raw.Latitude, 64)
	lon, err2 := strconv.ParseFloat(raw.Longitude, 64)
	if err1 != nil || err2 != nil {
		return IPGeoLocation{}, errors.New("missing coordinates in geo response")
	}
	return IPGeoLocation{
		Latitude:    lat,
		Longitude:   lon,
		City:        raw.City,
		Subdivision: raw.Region,
		Country:     raw.Country,
	}, nil
}

// FetchWeather resolves the user's approximate IP location and fetches the
// current, 24h hourly, and 7-day daily forecast from Open-Meteo.
func (c *Client) FetchWeather(ctx context.Context) (WeatherSnapshot, error) {
	loc, err := c.GetIPGeo(ctx)
	if err != nil {
		return WeatherSnapshot{}, err
	}
	return c.FetchWeatherAt(ctx, loc)
}

// FetchWeatherAt fetches Open-Meteo forecast data for the given location.
func (c *Client) FetchWeatherAt(ctx context.Context, loc IPGeoLocation) (WeatherSnapshot, error) {
	params := url.Values{}
	params.Set("latitude", strconv.FormatFloat(loc.Latitude, 'f', 4, 64))
	params.Set("longitude", strconv.FormatFloat(loc.Longitude, 'f', 4, 64))
	params.Set("current", "temperature_2m,apparent_temperature,relative_humidity_2m,wind_speed_10m,wind_direction_10m,wind_gusts_10m,precipitation,pressure_msl,cloud_cover,weather_code,is_day")
	params.Set("hourly", "temperature_2m,weather_code,precipitation_probability,is_day")
	params.Set("daily", "weather_code,temperature_2m_max,temperature_2m_min,precipitation_probability_max,precipitation_sum,uv_index_max,wind_speed_10m_max")
	params.Set("forecast_days", "7")
	params.Set("forecast_hours", "24")
	params.Set("timezone", "auto")

	endpoint := "https://api.open-meteo.com/v1/forecast?" + params.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return WeatherSnapshot{}, err
	}
	req.Header.Set("User-Agent", "SolianNext/0.1 (https://solsynth.dev)")
	hc := c.HTTP
	if hc == nil {
		hc = &http.Client{Timeout: 12 * time.Second}
	}
	resp, err := hc.Do(req)
	if err != nil {
		return WeatherSnapshot{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return WeatherSnapshot{}, fmt.Errorf("open-meteo: %s", resp.Status)
	}

	var payload struct {
		Current struct {
			Temperature2m       float64 `json:"temperature_2m"`
			ApparentTemperature float64 `json:"apparent_temperature"`
			RelativeHumidity2m  float64 `json:"relative_humidity_2m"`
			WindSpeed10m        float64 `json:"wind_speed_10m"`
			WindDirection10m    float64 `json:"wind_direction_10m"`
			WindGusts10m        float64 `json:"wind_gusts_10m"`
			Precipitation       float64 `json:"precipitation"`
			PressureMSL         float64 `json:"pressure_msl"`
			CloudCover          float64 `json:"cloud_cover"`
			WeatherCode         int     `json:"weather_code"`
			IsDay               int     `json:"is_day"`
		} `json:"current"`
		Hourly struct {
			Time                     []string  `json:"time"`
			Temperature2m            []float64 `json:"temperature_2m"`
			WeatherCode              []int     `json:"weather_code"`
			PrecipitationProbability []float64 `json:"precipitation_probability"`
			IsDay                    []int     `json:"is_day"`
		} `json:"hourly"`
		Daily struct {
			Time                        []string  `json:"time"`
			WeatherCode                 []int     `json:"weather_code"`
			Temperature2mMax            []float64 `json:"temperature_2m_max"`
			Temperature2mMin            []float64 `json:"temperature_2m_min"`
			PrecipitationProbabilityMax []float64 `json:"precipitation_probability_max"`
			PrecipitationSum            []float64 `json:"precipitation_sum"`
			UVIndexMax                  []float64 `json:"uv_index_max"`
			WindSpeed10mMax             []float64 `json:"wind_speed_10m_max"`
		} `json:"daily"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&payload); err != nil {
		return WeatherSnapshot{}, err
	}

	hourly := make([]HourlyForecast, 0, len(payload.Hourly.Time))
	for i, ts := range payload.Hourly.Time {
		t, err := time.ParseInLocation("2006-01-02T15:04", ts, time.Local)
		if err != nil {
			continue
		}
		h := HourlyForecast{Time: t, IsDay: true}
		if i < len(payload.Hourly.Temperature2m) {
			h.Temperature = payload.Hourly.Temperature2m[i]
		}
		if i < len(payload.Hourly.WeatherCode) {
			h.WeatherCode = payload.Hourly.WeatherCode[i]
		}
		if i < len(payload.Hourly.PrecipitationProbability) {
			h.PrecipitationProbability = payload.Hourly.PrecipitationProbability[i]
		}
		if i < len(payload.Hourly.IsDay) {
			h.IsDay = payload.Hourly.IsDay[i] == 1
		}
		hourly = append(hourly, h)
	}

	daily := make([]DailyForecast, 0, len(payload.Daily.Time))
	for i, ds := range payload.Daily.Time {
		t, err := time.ParseInLocation("2006-01-02", ds, time.Local)
		if err != nil {
			continue
		}
		d := DailyForecast{Date: t}
		if i < len(payload.Daily.WeatherCode) {
			d.WeatherCode = payload.Daily.WeatherCode[i]
		}
		if i < len(payload.Daily.Temperature2mMax) {
			d.TempMax = payload.Daily.Temperature2mMax[i]
		}
		if i < len(payload.Daily.Temperature2mMin) {
			d.TempMin = payload.Daily.Temperature2mMin[i]
		}
		if i < len(payload.Daily.PrecipitationProbabilityMax) {
			d.PrecipitationProbability = payload.Daily.PrecipitationProbabilityMax[i]
		}
		if i < len(payload.Daily.PrecipitationSum) {
			d.PrecipitationSum = payload.Daily.PrecipitationSum[i]
		}
		if i < len(payload.Daily.UVIndexMax) {
			d.UVIndexMax = payload.Daily.UVIndexMax[i]
		}
		if i < len(payload.Daily.WindSpeed10mMax) {
			d.WindSpeedMax = payload.Daily.WindSpeed10mMax[i]
		}
		daily = append(daily, d)
	}

	return WeatherSnapshot{
		Latitude:            loc.Latitude,
		Longitude:           loc.Longitude,
		LocationLabel:       loc.Label(),
		Temperature:         payload.Current.Temperature2m,
		ApparentTemperature: payload.Current.ApparentTemperature,
		Humidity:            payload.Current.RelativeHumidity2m,
		WindSpeed:           payload.Current.WindSpeed10m,
		WindDirection:       payload.Current.WindDirection10m,
		WindGusts:           payload.Current.WindGusts10m,
		Precipitation:       payload.Current.Precipitation,
		Pressure:            payload.Current.PressureMSL,
		CloudCover:          payload.Current.CloudCover,
		WeatherCode:         payload.Current.WeatherCode,
		IsDay:               payload.Current.IsDay == 1,
		Hourly:              hourly,
		Daily:               daily,
		FetchedAt:           time.Now(),
	}, nil
}
