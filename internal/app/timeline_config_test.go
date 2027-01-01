package app

import (
	"testing"
	"time"

	"solian/internal/network"
	"solian/locales"
)

func TestExploreConfigModeAggressiveAndEvents(t *testing.T) {
	post := makePost("p1", "Config post", "Body", 5*time.Minute)
	presence := makeEvent(t, "pr1", "presence.friend", testNow.Add(-5*time.Minute), map[string]any{
		"activity": map[string]any{
			"id":               "act-1",
			"type":             "Gaming",
			"title":            "Elden Ring",
			"subtitle":         "Level 72",
			"account_id":       "acc-alice",
			"lease_expires_at": testNow.Add(30 * time.Minute).Format(time.RFC3339),
			"account":          map[string]any{"id": "acc-alice", "name": "alice", "nick": "Alice"},
		},
	})
	src := &fakeSource{}
	src.setTimeline(func(q network.TimelineQuery) (network.TimelinePage, error) {
		return network.TimelinePage{Items: []network.TimelineEvent{
			timelineEventsOf([]network.Post{post})[0],
			presence,
		}}, nil
	})
	app, tt := newTestApp(src, 1510, 949)
	defer tt.Close()

	pumpUntil(t, tt, "initial timeline", func() bool {
		return tt.HasText("Config post") && tt.HasText("Elden Ring")
	})
	reqs := src.timelineRequests()
	if len(reqs) == 0 || reqs[0].Aggressive == nil || !*reqs[0].Aggressive || len(reqs[0].ExcludeEvents) != 0 {
		t.Fatalf("initial timeline query = %+v, want aggressive=true with no excluded events", reqs)
	}

	if err := tt.Click(locales.ExploreConfig()); err != nil {
		t.Fatalf("open explore config: %v", err)
	}
	pumpUntil(t, tt, "explore config dialog", func() bool {
		return tt.HasText(locales.ExplorePreferred()) &&
			tt.HasText(locales.ExploreAggressiveMode()) &&
			tt.HasText(locales.ExploreTimelineEvents())
	})

	// Turning aggressive mode off refetches with aggressive=false and keeps the
	// config sheet open.
	before := len(src.timelineRequests())
	if err := tt.Click(locales.ExploreAggressiveMode()); err != nil {
		t.Fatalf("toggle aggressive mode: %v", err)
	}
	pumpUntil(t, tt, "aggressive refetch", func() bool {
		reqs := src.timelineRequests()
		if len(reqs) <= before {
			return false
		}
		last := reqs[len(reqs)-1]
		return last.Aggressive != nil && !*last.Aggressive
	})
	if !tt.HasText(locales.ExploreAggressiveMode()) {
		t.Error("config dialog closed after toggling aggressive mode")
	}

	// Excluding friend presence sends the event type and hides the event even
	// when the server returns it anyway.
	before = len(src.timelineRequests())
	if err := tt.Click(locales.ExploreEventFriendPresence()); err != nil {
		t.Fatalf("toggle friend presence event: %v", err)
	}
	pumpUntil(t, tt, "presence excluded", func() bool {
		reqs := src.timelineRequests()
		if len(reqs) <= before {
			return false
		}
		last := reqs[len(reqs)-1]
		if len(last.ExcludeEvents) != 1 || last.ExcludeEvents[0] != "presence.friend" {
			return false
		}
		return !tt.HasText("Elden Ring") && tt.HasText("Config post")
	})
	if app.ExploreExcludedEvents() != "presence.friend" {
		t.Errorf("excluded events preference = %q", app.ExploreExcludedEvents())
	}

	// Switching the ranking mode reloads Explore with mode=top.
	before = len(src.timelineRequests())
	if err := tt.Click(locales.ExploreModeTop()); err != nil {
		t.Fatalf("choose top mode: %v", err)
	}
	pumpUntil(t, tt, "top mode refresh", func() bool {
		reqs := src.timelineRequests()
		if len(reqs) <= before {
			return false
		}
		last := reqs[len(reqs)-1]
		return last.Mode == network.TimelineTop
	})
	if app.Preferences().ExploreMode != string(network.TimelineTop) {
		t.Errorf("explore mode = %q, want top", app.Preferences().ExploreMode)
	}
}
