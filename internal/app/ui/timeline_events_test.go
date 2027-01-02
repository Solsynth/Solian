package ui

import (
	"context"
	"encoding/json"
	"sync"
	"testing"
	"time"

	"solian/internal/network"
)

func makeEvent(t *testing.T, id, eventType string, at time.Time, data any) network.TimelineEvent {
	t.Helper()
	raw, err := json.Marshal(data)
	if err != nil {
		t.Fatalf("marshal event %s: %v", id, err)
	}
	return network.TimelineEvent{ID: id, Type: eventType, Data: raw, CreatedAt: at}
}

func TestExploreRendersDiscoveryAndPostEvents(t *testing.T) {
	post := makePost("p1", "Main timeline post", "Body", 5*time.Minute)
	discovery := makeEvent(t, "d1", "discovery.v2", testNow.Add(-10*time.Minute), map[string]any{
		"kind":  "publisher",
		"title": "Suggested publisher",
		"items": []any{map[string]any{
			"kind":         0,
			"reference_id": "pub-pulse",
			"label":        "Pulse",
			"score":        2.4,
			"reasons":      []string{"technology"},
			"data": map[string]any{
				"id":   "pub-pulse",
				"name": "pulse",
				"nick": "Pulse",
				"bio":  "Solar news",
			},
		}},
	})
	src := &fakeSource{}
	src.setTimeline(func(q network.TimelineQuery) (network.TimelinePage, error) {
		return network.TimelinePage{Items: []network.TimelineEvent{
			timelineEventsOf([]network.Post{post})[0],
			discovery,
		}}, nil
	})
	_, tt := newTestApp(src, 1510, 949)
	defer tt.Close()

	pumpUntil(t, tt, "post and discovery", func() bool {
		return tt.HasText("Main timeline post") && tt.HasText("Suggested Publisher")
	})
	for _, want := range []string{"Pulse", "@pulse", "Solar news", "technology"} {
		if !tt.HasText(want) {
			t.Errorf("missing %q; texts = %q", want, tt.Texts())
		}
	}
}

func TestExploreRendersPresenceAndStatusEvents(t *testing.T) {
	presence := makeEvent(t, "pr1", "presence.friend", testNow.Add(-5*time.Minute), map[string]any{
		"activity": map[string]any{
			"id":               "act-1",
			"type":             "Gaming",
			"title":            "Elden Ring",
			"subtitle":         "Level 72",
			"account_id":       "acc-alice",
			"lease_expires_at": testNow.Add(30 * time.Minute).Format(time.RFC3339),
			"account": map[string]any{
				"id":   "acc-alice",
				"name": "alice",
				"nick": "Alice",
			},
		},
	})
	status := makeEvent(t, "st1", "status.friend", testNow.Add(-4*time.Minute), map[string]any{
		"status": map[string]any{
			"id":         "st-1",
			"type":       "Busy",
			"label":      "heads down",
			"symbol":     "🔨",
			"is_online":  true,
			"account_id": "acc-bob",
			"account":    map[string]any{"id": "acc-bob", "name": "bob", "nick": "Bob"},
		},
	})
	src := &fakeSource{}
	src.setTimeline(func(q network.TimelineQuery) (network.TimelinePage, error) {
		return network.TimelinePage{Items: []network.TimelineEvent{presence, status}}, nil
	})
	_, tt := newTestApp(src, 1510, 949)
	defer tt.Close()

	pumpUntil(t, tt, "presence and status", func() bool {
		return tt.HasText("Elden Ring") && tt.HasText("heads down")
	})
	for _, want := range []string{"Alice", "Playing", "Elden Ring", "Level 72", "Bob", "🔨", "heads down"} {
		if !tt.HasText(want) {
			t.Errorf("missing %q; texts = %q", want, tt.Texts())
		}
	}
}

func TestExploreRendersAndCoalescesServiceEvents(t *testing.T) {
	at := testNow.Add(-10 * time.Minute)
	workPayload := func(catalogID, title string, extra map[string]any) map[string]any {
		payload := map[string]any{
			"catalog_id":        catalogID,
			"work_title":        title,
			"work_domain":       "gaming",
			"work_artwork_url":  "",
			"work_provider":     "steam",
			"work_provider_key": "1245620",
		}
		for k, v := range extra {
			payload[k] = v
		}
		return payload
	}
	service := func(id, eventType string, payload map[string]any, at time.Time) network.TimelineEvent {
		return makeEvent(t, id, "service.event", at, map[string]any{
			"source":     "pulsar",
			"event_type": eventType,
			"account_id": "acc-1",
			"payload":    payload,
		})
	}
	events := []network.TimelineEvent{
		service("s1", "work.status_updated", workPayload("ghost", "Ghostrunner", map[string]any{"status": "watching"}), at),
		service("s2", "work.reviewed", workPayload("ghost", "Ghostrunner", map[string]any{"rating": 8, "body": "Tight platforming"}), at.Add(-time.Minute)),
		service("s3", "work.reviewed", workPayload("forza", "Forza", map[string]any{"rating": 9}), at.Add(-2*time.Minute)),
		makeEvent(t, "r1", "service.event", at.Add(-3*time.Minute), map[string]any{
			"source":     "stargate",
			"event_type": "realm.joined",
			"account_id": "acc-2",
			"payload":    map[string]any{"slug": "solar", "name": "Solar Hub"},
		}),
		makeEvent(t, "u1", "unknown.event", at, map[string]any{"x": 1}),
	}
	src := &fakeSource{}
	src.setTimeline(func(q network.TimelineQuery) (network.TimelinePage, error) {
		return network.TimelinePage{Items: events}, nil
	})
	_, tt := newTestApp(src, 1510, 949)
	defer tt.Close()

	pumpUntil(t, tt, "service events", func() bool {
		return tt.HasText("Reviewed a work") && tt.HasText("Ghostrunner") && tt.HasText("Joined a realm")
	})
	for _, want := range []string{
		"Reviewed a work", "Ghostrunner", "8/10", "Tight platforming",
		"Forza", "9/10", "+1",
		"Joined a realm", "Solar Hub", "@solar",
	} {
		if !tt.HasText(want) {
			t.Errorf("missing %q; texts = %q", want, tt.Texts())
		}
	}
	if tt.HasText("Updated a work's status") {
		t.Errorf("upgraded work status row stayed visible: %q", tt.Texts())
	}
}

type serviceLookupSource struct {
	*fakeSource

	mu         sync.Mutex
	account    network.PublicAccount
	realm      network.Realm
	accountIDs []string
	realmSlugs []string
}

func (s *serviceLookupSource) GetAccountByID(ctx context.Context, id string) (network.PublicAccount, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.accountIDs = append(s.accountIDs, id)
	return s.account, nil
}

func (s *serviceLookupSource) GetRealm(ctx context.Context, slug string) (network.Realm, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.realmSlugs = append(s.realmSlugs, slug)
	return s.realm, nil
}

func (s *serviceLookupSource) ListPublicRealms(ctx context.Context, query string, offset, take int) (network.RealmPage, error) {
	return network.RealmPage{}, nil
}

func (s *serviceLookupSource) lookups() ([]string, []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.accountIDs...), append([]string(nil), s.realmSlugs...)
}

func TestExploreHydratesServiceEventActorAndRealm(t *testing.T) {
	at := testNow.Add(-10 * time.Minute)
	automated := "bot-1"
	src := &serviceLookupSource{
		fakeSource: &fakeSource{},
		account: network.PublicAccount{
			ID:          "acc-lingyun",
			Name:        "lingyun",
			Nick:        "灵云",
			AutomatedID: &automated,
			Profile:     &network.PublicAccountProfile{Bio: "A bot"},
		},
		realm: network.Realm{
			ID:          "realm-solsynth",
			Slug:        "solsynth",
			Name:        "Solsynth",
			Description: "Solsynth 官方 Solar Network 领域\n在这里了解我们的最近动向",
			IsCommunity: true,
		},
	}
	events := []network.TimelineEvent{
		makeEvent(t, "r1", "service.event", at, map[string]any{
			"source":     "stargate",
			"event_type": "realm.joined",
			"account_id": "acc-lingyun",
			"payload": map[string]any{
				"realm_id": "realm-solsynth",
				"slug":     "solsynth",
				"name":     "Solsynth",
			},
		}),
		makeEvent(t, "r2", "service.event", at.Add(-time.Minute), map[string]any{
			"source":     "stargate",
			"event_type": "realm.joined",
			"account_id": "acc-lingyun",
			"payload": map[string]any{
				"realm_id": "realm-solsynth",
				"slug":     "solsynth",
				"name":     "Solsynth",
			},
		}),
	}
	src.setTimeline(func(q network.TimelineQuery) (network.TimelinePage, error) {
		return network.TimelinePage{Items: events}, nil
	})
	_, tt := newTestApp(src, 1510, 949)
	defer tt.Close()

	pumpUntil(t, tt, "hydrated service actor and realm", func() bool {
		return tt.HasText("灵云") && tt.HasText("Solsynth 官方 Solar Network 领域")
	})
	for _, want := range []string{
		"灵云", "Joined a realm", "Solsynth", "@solsynth", "Solsynth 官方 Solar Network 领域",
	} {
		if !tt.HasText(want) {
			t.Errorf("missing %q; texts = %q", want, tt.Texts())
		}
	}
	accountIDs, realmSlugs := src.lookups()
	if len(accountIDs) != 1 || accountIDs[0] != "acc-lingyun" {
		t.Errorf("account lookups = %v, want one for acc-lingyun", accountIDs)
	}
	if len(realmSlugs) != 1 || realmSlugs[0] != "solsynth" {
		t.Errorf("realm lookups = %v, want one for solsynth", realmSlugs)
	}
}
