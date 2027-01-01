package network

import (
	"encoding/json"
	"testing"
)

func TestSendChatMessageRequestEmbedsJSON(t *testing.T) {
	req := SendChatMessageRequest{
		Content: "",
		Embeds: []map[string]any{
			{"type": "survey", "id": "sv-1"},
			{"type": "location", "name": "Taipei 101", "wkt": FormatWKTPoint(25.033, 121.5654)},
		},
	}
	b, err := json.Marshal(req)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(b, &decoded); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	embeds, ok := decoded["embeds"].([]any)
	if !ok || len(embeds) != 2 {
		t.Fatalf("embeds = %#v, want 2 items", decoded["embeds"])
	}
	first := embeds[0].(map[string]any)
	if first["type"] != "survey" || first["id"] != "sv-1" {
		t.Fatalf("first embed = %#v", first)
	}
	second := embeds[1].(map[string]any)
	if second["type"] != "location" || second["wkt"] != "POINT (121.5654 25.033)" {
		t.Fatalf("second embed = %#v", second)
	}
}

func TestChatMessageEmbedHelpers(t *testing.T) {
	raw := `{
		"id": "m-1",
		"content": "check this out",
		"meta": {
			"embeds": [
				{"type": "link", "url": "https://example.com", "title": "Example"},
				{"type": "survey", "id": "sv-1"},
				{"type": "work_status", "title": "Elden Ring", "status": "completed", "rating": 10}
			]
		}
	}`
	var msg ChatMessage
	if err := json.Unmarshal([]byte(raw), &msg); err != nil {
		t.Fatalf("unmarshal ChatMessage: %v", err)
	}
	if !msg.HasAnyEmbeds() {
		t.Fatal("HasAnyEmbeds() = false, want true")
	}
	links := msg.LinkEmbeds()
	if len(links) != 1 || links[0].URL != "https://example.com" || links[0].Title != "Example" {
		t.Fatalf("LinkEmbeds() = %+v", links)
	}
	others := msg.RawEmbeds()
	if len(others) != 2 {
		t.Fatalf("RawEmbeds() len = %d, want 2", len(others))
	}
	if others[0]["type"] != "survey" || others[1]["type"] != "work_status" {
		t.Fatalf("RawEmbeds() = %#v", others)
	}

	// Optimistic local message with []map[string]any before JSON round-trip.
	opt := ChatMessage{
		Meta: map[string]any{
			"embeds": []map[string]any{
				{"type": "fund", "id": "f-1"},
			},
		},
	}
	if !opt.HasAnyEmbeds() || len(opt.RawEmbeds()) != 1 || opt.RawEmbeds()[0]["id"] != "f-1" {
		t.Fatalf("optimistic RawEmbeds() = %#v", opt.RawEmbeds())
	}
}

func TestCalendarEventSummaryEmbedFields(t *testing.T) {
	raw := `{
		"id": "ev-1",
		"title": "Launch Party",
		"description": "Celebrate!",
		"start_time": "2027-02-01T12:00:00Z",
		"account_id": "acc-1",
		"account": {"id": "acc-1", "name": "alice", "nick": "Alice"},
		"icon": {"id": "f-icon", "url": "https://cdn.example/icon.png"},
		"background": {"id": "f-bg", "url": "https://cdn.example/bg.png"}
	}`
	var ev CalendarEventSummary
	if err := json.Unmarshal([]byte(raw), &ev); err != nil {
		t.Fatalf("unmarshal CalendarEventSummary: %v", err)
	}
	if ev.Account == nil || ev.Account.Name != "alice" {
		t.Fatalf("Account = %+v, want alice", ev.Account)
	}
	if ev.Icon == nil || ev.Icon.ID != "f-icon" || ev.Background == nil || ev.Background.ID != "f-bg" {
		t.Fatalf("Icon/Background = %+v / %+v", ev.Icon, ev.Background)
	}
}

func TestCreatePostRequestEmbedsJSON(t *testing.T) {
	req := CreatePostRequest{
		Content: "Check out this survey",
		Type:    0,
		Embeds: []map[string]any{
			{"type": "survey", "id": "sv-42"},
			{"type": "calendar_event", "id": "ev-7"},
		},
	}
	b, err := json.Marshal(req)
	if err != nil {
		t.Fatalf("marshal CreatePostRequest: %v", err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(b, &decoded); err != nil {
		t.Fatalf("unmarshal CreatePostRequest: %v", err)
	}
	embeds, ok := decoded["embeds"].([]any)
	if !ok || len(embeds) != 2 {
		t.Fatalf("embeds = %#v, want 2 items", decoded["embeds"])
	}
}
