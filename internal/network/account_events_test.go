package network

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestAccountEventsCheckInEndpoints(t *testing.T) {
	var (
		method, path, query, auth, body string
		status                          = http.StatusOK
		statusBody                      = `{"id":"ci-1","level":4,"tips":[{"is_positive":true,"title":"宜摸鱼"}],"fortune_report":{"version":2,"poem":"云开见月","summary":"静谧之日"},"account_id":"u1","created_at":"2026-12-31T08:00:00Z","updated_at":"2026-12-31T08:00:00Z"}`
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		method, path, query, auth = r.Method, r.URL.Path, r.URL.RawQuery, r.Header.Get("Authorization")
		raw, _ := io.ReadAll(r.Body)
		body = string(raw)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(statusBody))
	}))
	defer srv.Close()
	c := NewClient(srv.URL)
	c.SetToken("tok")
	ctx := context.Background()

	res, err := c.GetCheckInStatus(ctx, CheckInVersionAI)
	if err != nil || res == nil || res.Level != 4 || res.FortuneReport == nil || res.FortuneReport.Poem != "云开见月" {
		t.Fatalf("GetCheckInStatus = %+v, %v", res, err)
	}
	if method != http.MethodGet || path != "/stargate/accounts/me/check-in" || query != "version=2" || auth != "Bearer tok" {
		t.Fatalf("status request = %s %s?%s auth=%q", method, path, query, auth)
	}

	// 404 means today has not been drawn yet.
	status = http.StatusNotFound
	statusBody = `{"code":"NOT_FOUND","message":"not found"}`
	res, err = c.GetCheckInStatus(ctx, 0)
	if err != nil || res != nil {
		t.Fatalf("GetCheckInStatus 404 = (%+v, %v), want (nil, nil)", res, err)
	}
	if query != "version=2" {
		t.Fatalf("default version query = %q", query)
	}

	status = http.StatusOK
	statusBody = `{"id":"ci-2","level":3,"tips":[],"account_id":"u1","created_at":"2026-12-31T09:00:00Z","updated_at":"2026-12-31T09:00:00Z"}`
	res, err = c.PerformCheckIn(ctx, CheckInRequest{Version: CheckInVersionFallback})
	if err != nil || res == nil || res.Level != 3 {
		t.Fatalf("PerformCheckIn = %+v, %v", res, err)
	}
	if method != http.MethodPost || path != "/stargate/accounts/me/check-in" || query != "version=1" || auth != "Bearer tok" {
		t.Fatalf("perform request = %s %s?%s auth=%q", method, path, query, auth)
	}
	if strings.TrimSpace(body) != "" {
		t.Fatalf("perform without captcha body = %q, want empty", body)
	}

	// Captcha is sent as a bare JSON string and backdated as UTC midnight.
	zone := time.FixedZone("CST", 8*3600)
	day := time.Date(2026, 12, 30, 15, 30, 0, 0, zone)
	token := "captcha-token"
	res, err = c.PerformCheckIn(ctx, CheckInRequest{
		Version:      CheckInVersionAI,
		Backdated:    &day,
		CaptchaToken: &token,
	})
	if err != nil || res == nil {
		t.Fatalf("PerformCheckIn backdated = %+v, %v", res, err)
	}
	if !strings.Contains(query, "version=2") || !strings.Contains(query, "backdated=2026-12-30T00%3A00%3A00Z") {
		t.Fatalf("backdated query = %q", query)
	}
	var sent string
	if err := json.Unmarshal([]byte(body), &sent); err != nil || sent != token {
		t.Fatalf("captcha body = %q (%v), want JSON string %q", body, err, token)
	}
}

func TestAccountEventsCreditsEndpoints(t *testing.T) {
	var lastPath, lastQuery, lastAuth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		lastPath, lastQuery, lastAuth = r.URL.Path, r.URL.RawQuery, r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/stargate/accounts/me/credits":
			_, _ = w.Write([]byte(`162.5`))
		case "/stargate/accounts/me/credits/history":
			w.Header().Set("X-Total", "45")
			_, _ = w.Write([]byte(`[
				{"id":"c1","delta":2.5,"reason":"Helpful reply","reason_type":"community","created_at":"2027-01-01T00:00:00Z"},
				{"id":"c2","delta":-1,"reason":"Spam","reason_type":"moderation","expired_at":"2027-02-01T00:00:00Z","created_at":"2026-12-30T00:00:00Z"}
			]`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	c := NewClient(srv.URL)
	c.SetToken("tok")
	ctx := context.Background()

	credits, err := c.GetSocialCredits(ctx)
	if err != nil || credits != 162.5 {
		t.Fatalf("GetSocialCredits = %v, %v", credits, err)
	}
	if lastPath != "/stargate/accounts/me/credits" || lastAuth != "Bearer tok" {
		t.Fatalf("credits request = %s auth=%q", lastPath, lastAuth)
	}

	records, total, err := c.ListCreditHistory(ctx, 20, 20)
	if err != nil || total != 45 || len(records) != 2 {
		t.Fatalf("ListCreditHistory = %+v total %d, %v", records, total, err)
	}
	if lastPath != "/stargate/accounts/me/credits/history" || lastQuery != "offset=20&take=20" || lastAuth != "Bearer tok" {
		t.Fatalf("credits history request = %s?%s auth=%q", lastPath, lastQuery, lastAuth)
	}
	if records[0].Reason != "Helpful reply" || records[0].Delta != 2.5 || records[1].ExpiredAt == nil || !records[1].ExpiredAt.Equal(time.Date(2027, 2, 1, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("credits history records = %+v", records)
	}
}
