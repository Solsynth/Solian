package network

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestDashboardClientEndpoints(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/stargate/accounts/me/check-in":
			if r.Method == http.MethodGet && r.URL.Query().Get("version") == "2" {
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{
					"id": "ci-1",
					"level": 4,
					"tips": [
						{"is_positive": true, "title": "宜摸鱼", "content": ""},
						{"is_positive": false, "title": "忌开会", "content": ""}
					],
					"fortune_report": {
						"version": 2,
						"summary": "元旦前最后一天，摸鱼也算正经事",
						"lucky_color": "奶白色",
						"lucky_time": "下午四点",
						"lucky_direction": "东南",
						"lucky_action": "把明天要用的东西提前摆到桌上",
						"avoid_action": "下午三点后还硬啃复杂报表"
					},
					"account_id": "u1",
					"created_at": "2026-12-31T08:00:00Z",
					"updated_at": "2026-12-31T08:00:00Z"
				}`))
				return
			}
		case "/stargate/fortune/random":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`[{"content":"读书不觉已春深，一寸光阴一寸金。","source":"白鹿洞二首·其一","language":"zh"}]`))
			return
		case "/stargate/accounts/me/calendar/countdown":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`[{"event_type":3,"title":"2027年元旦","start_time":"2027-01-01T00:00:00+08:00","end_time":"2027-01-02T00:00:00+08:00","is_ongoing":false,"days_remaining":0,"hours_remaining":1}]`))
			return
		case "/stargate/friends/overview":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`[{"account":{"id":"f1","name":"bluepants","nick":"BluePants"},"status":{"is_online":true,"is_invisible":false},"activities":[]}]`))
			return
		case "/metoer/notifications/count":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"count":3}`))
			return
		case "/stargate/ip-check/geo":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"latitude":31.23,"longitude":121.47,"city":"Shanghai","country":"China"}`))
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()

	cl := NewClient(srv.URL)
	cl.Token = "tok"
	ctx := context.Background()

	ci, err := cl.GetCheckInResultToday(ctx)
	if err != nil || ci == nil || ci.Level != 4 || ci.FortuneReport == nil || ci.FortuneReport.LuckyColor != "奶白色" {
		t.Fatalf("GetCheckInResultToday = %+v, %v", ci, err)
	}
	saying, err := cl.GetRandomFortuneSaying(ctx)
	if err != nil || saying.Source != "白鹿洞二首·其一" {
		t.Fatalf("GetRandomFortuneSaying = %+v, %v", saying, err)
	}
	cds, err := cl.ListEventCountdowns(ctx, true)
	if err != nil || len(cds) != 1 || cds[0].Title != "2027年元旦" {
		t.Fatalf("ListEventCountdowns = %+v, %v", cds, err)
	}
	friends, err := cl.ListFriendsOverview(ctx, true)
	if err != nil || len(friends) != 1 || !friends[0].ShowsOnlinePresence() {
		t.Fatalf("ListFriendsOverview = %+v, %v", friends, err)
	}
	unread, err := cl.GetNotificationUnreadCount(ctx)
	if err != nil || unread != 3 {
		t.Fatalf("GetNotificationUnreadCount = %d, %v", unread, err)
	}
	geo, err := cl.GetIPGeo(ctx)
	if err != nil || geo.Label() != "Shanghai, China" {
		t.Fatalf("GetIPGeo = %+v, %v", geo, err)
	}
}

func TestGetCheckInResultTodayNotFound(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	defer srv.Close()
	cl := NewClient(srv.URL)
	ci, err := cl.GetCheckInResultToday(context.Background())
	if err != nil || ci != nil {
		t.Fatalf("want (nil, nil) on 404, got (%+v, %v)", ci, err)
	}
}
