package network

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestPublicAccountAndProfileEndpoints(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/stargate/accounts/icat", "/stargate/accounts/id/acc-1":
			w.Write([]byte(`{
				"id":"acc-1",
				"name":"icat",
				"nick":"iCat",
				"is_superuser":false,
				"automated_id":"bot-1",
				"profile":{
					"bio":"Hello **Solar**\nsecond line",
					"pronouns":"they/them",
					"location":"Earth",
					"time_zone":"UTC+8",
					"birthday":"2000-05-01T00:00:00Z",
					"links":[{"name":"Blog","url":"example.com"}],
					"picture":{"id":"f-avatar","url":"https://cdn.example/avatar.webp"},
					"background":{"id":"f-bg"},
					"level":7,
					"experience":1234,
					"leveling_progress":0.5,
					"social_credits":120.5,
					"social_credits_level":1,
					"verification":{"type":1,"title":"Official"}
				},
				"badges":[{"id":"b1","type":"founder","label":"Founder"}],
				"contacts":[{"id":"c1","type":0,"content":"me@example.com","is_public":true}],
				"perk_subscription":{"identifier":"solian.stellar.nova","is_active":true},
				"friend_count":12,
				"follower_count":34,
				"following_count":56,
				"post_count":78,
				"created_at":"2024-01-02T03:04:05Z"
			}`))
		case "/sphere/publishers/of/acc-1":
			w.Write([]byte(`[{"id":"p1","name":"icat-pub","nick":"iCat Studio"}]`))
		default:
			t.Errorf("unexpected path %q", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	c := NewClient(srv.URL)
	acc, err := c.GetAccountByUsername(context.Background(), "@icat")
	if err != nil {
		t.Fatalf("GetAccountByUsername: %v", err)
	}
	if acc.ID != "acc-1" || acc.DisplayName() != "iCat" || acc.Profile == nil {
		t.Fatalf("unexpected account: %+v", acc)
	}
	byID, err := c.GetAccountByID(context.Background(), "acc-1")
	if err != nil {
		t.Fatalf("GetAccountByID: %v", err)
	}
	if byID.ID != "acc-1" || byID.DisplayName() != "iCat" || byID.Profile == nil {
		t.Fatalf("unexpected account by id: %+v", byID)
	}
	p := acc.Profile
	if p.Bio == "" || p.Pronouns != "they/them" || p.Location != "Earth" || p.TimeZone != "UTC+8" {
		t.Errorf("profile fields not decoded: %+v", p)
	}
	if p.Birthday == nil || len(p.Links) != 1 || p.Links[0].URL != "example.com" {
		t.Errorf("profile birthday/links not decoded: %+v", p)
	}
	if p.Picture == nil || p.Picture.URL != "https://cdn.example/avatar.webp" || p.Background == nil || p.Background.ID != "f-bg" {
		t.Errorf("profile files not decoded: %+v", p)
	}
	if p.Level != 7 || p.Experience != 1234 || p.LevelingProgress != 0.5 || p.SocialCredits != 120.5 || p.SocialCreditsLevel != 1 {
		t.Errorf("profile progression not decoded: %+v", p)
	}
	if len(acc.Badges) != 1 || acc.Badges[0].DisplayLabel() != "Founder" {
		t.Errorf("badges not decoded: %+v", acc.Badges)
	}
	if len(acc.Contacts) != 1 || !acc.Contacts[0].IsPublic || acc.Contacts[0].Content != "me@example.com" {
		t.Errorf("contacts not decoded: %+v", acc.Contacts)
	}
	if acc.FriendCount != 12 || acc.FollowerCount != 34 || acc.FollowingCount != 56 || acc.PostCount != 78 {
		t.Errorf("counts not decoded: %+v", acc)
	}
	if acc.PerkSubscription == nil || !acc.PerkSubscription.Active() {
		t.Errorf("perk subscription should be active: %+v", acc.PerkSubscription)
	}
	if acc.EffectiveUsernameColor() != nil {
		t.Errorf("no username color set, want nil")
	}

	pubs, err := c.GetAccountPublishers(context.Background(), "acc-1")
	if err != nil || len(pubs) != 1 || pubs[0].Nick != "iCat Studio" {
		t.Fatalf("GetAccountPublishers: %+v, err=%v", pubs, err)
	}
}

func TestAccountProfileTimelineAndPresenceActivities(t *testing.T) {
	var gotCapability, gotQuery string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/stargate/accounts/icat/timeline":
			gotCapability = r.Header.Get("X-Client-Capabilities")
			gotQuery = r.URL.RawQuery
			w.Header().Set("X-Total", "3")
			w.Write([]byte(`[
				{"id":"t1","created_at":"2026-12-31T10:00:00Z","event_type":0,"status":{"label":"Coding","symbol":"💻","is_online":true}},
				{"id":"t2","created_at":"2026-12-31T09:00:00Z","event_type":1,"activity":{"id":"a1","type":1,"manual_id":"steam","title":"Portal 2","large_image":"sha256:abc","meta":{"game_id":620}}},
				{"id":"t3","created_at":"2026-12-31T08:00:00Z","event_type":2,"event":{"id":"e1","created_at":"2026-12-31T08:00:00Z","event_type":"work.status_updated","source":"pulsar","payload":{"status":"watching"}}}
			]`))
		case "/pulsar/users/icat/now-playing":
			w.Write([]byte(`[{"id":"a1","account_id":"acc-1","domain":"music","manual_id":"spotify","title":"Song","subtitle":"Artist","artwork_url":"sha256:art","progress_seconds":60,"duration_seconds":180,"created_at":"2026-12-31T09:00:00Z"}]`))
		default:
			t.Errorf("unexpected path %q", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	c := NewClient(srv.URL)
	page, err := c.ListAccountProfileTimeline(context.Background(), "icat", 20, 10)
	if err != nil {
		t.Fatalf("ListAccountProfileTimeline: %v", err)
	}
	if gotCapability != "timeline.service-events" {
		t.Errorf("capability header = %q, want timeline.service-events", gotCapability)
	}
	if gotQuery != "offset=20&take=10" {
		t.Errorf("query = %q, want offset=20&take=10", gotQuery)
	}
	if page.Total != 3 || len(page.Items) != 3 {
		t.Fatalf("unexpected page: %+v", page)
	}
	if page.Items[0].Status == nil || page.Items[0].Status.Label != "Coding" {
		t.Errorf("status item not decoded: %+v", page.Items[0])
	}
	act := page.Items[1].Activity
	if act == nil || act.Kind() != "gaming" || act.ManualID != "steam" || act.Title != "Portal 2" {
		t.Fatalf("activity item not decoded: %+v", act)
	}
	if act.LargeImage != "sha256:abc" || act.Meta["game_id"] != float64(620) {
		t.Errorf("activity artwork/meta not decoded: %+v", act)
	}
	ev := page.Items[2].Event
	if ev == nil || ev.EventType != "work.status_updated" || ev.Source != "pulsar" || ev.Payload["status"] != "watching" {
		t.Fatalf("service event not decoded: %+v", ev)
	}

	activities, err := c.ListAccountPresenceActivities(context.Background(), "icat")
	if err != nil || len(activities) != 1 {
		t.Fatalf("ListAccountPresenceActivities: %+v, err=%v", activities, err)
	}
	if activities[0].Kind() != "music" || activities[0].Title != "Song" ||
		activities[0].LargeImage != "sha256:art" || activities[0].AccountID != "acc-1" {
		t.Errorf("presence activity not normalised: %+v", activities[0])
	}
	if activities[0].Meta["progress_ms"] != float64(60000) || activities[0].Meta["track_duration_ms"] != float64(180000) {
		t.Errorf("presence activity progress meta: %+v", activities[0].Meta)
	}
}
