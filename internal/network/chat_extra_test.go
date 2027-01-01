package network

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestClientChatRoomFormAndGroups(t *testing.T) {
	var bodies, methods, paths []string
	var lastQuery url.Values
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		bodies = append(bodies, string(raw))
		methods = append(methods, r.Method)
		paths = append(paths, r.URL.Path)
		lastQuery = r.URL.Query()
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/messager/chat" && r.Method == http.MethodPost:
			fmt.Fprint(w, `{"id":"r-new","name":"Fresh","slug":"fresh","is_public":true,"is_community":true,"picture":{"id":"f-pic"},"background":{"id":"f-bg"}}`)
		case r.URL.Path == "/messager/chat/r-new" && r.Method == http.MethodPatch:
			fmt.Fprint(w, `{"id":"r-new","name":"Renamed","slug":"","is_public":false,"is_read_receipts_public":false}`)
		case r.URL.Path == "/messager/chat/groups" && r.Method == http.MethodGet:
			fmt.Fprint(w, `[{"id":"g1","name":"Work","color":"#4A90D9","icon":"work","order":0,"room_ids":["r-new"]}]`)
		case r.URL.Path == "/messager/chat/groups" && r.Method == http.MethodPost:
			fmt.Fprint(w, `{"id":"g2","name":"Study","color":"#7ED321","icon":"school","order":1,"room_ids":[]}`)
		case r.URL.Path == "/messager/chat/groups/g2" && r.Method == http.MethodPatch:
			fmt.Fprint(w, `{"id":"g2","name":"Reading","color":"#F5A623","icon":"folder","order":2,"room_ids":[]}`)
		case r.URL.Path == "/messager/chat/groups/g2" && r.Method == http.MethodDelete:
			w.WriteHeader(http.StatusNoContent)
		case r.URL.Path == "/messager/chat/rooms/r-new/group" && r.Method == http.MethodPatch:
			w.WriteHeader(http.StatusOK)
		case r.URL.Path == "/messager/chat/messages/search" && r.Method == http.MethodGet:
			w.Header().Set("X-Total", "7")
			fmt.Fprint(w, `[{"room":{"id":"r-new","name":"Fresh","type":0},"messages":[{"id":"m1","chat_room_id":"r-new","type":"text","content":"hello world","created_at":"2026-12-31T10:00:00Z","sender":{"id":"mem-1","account_id":"u1","account":{"id":"u1","name":"alice","nick":"Alice"}}}]}]`)
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	c := NewClient(srv.URL)
	c.SetToken("tok")
	ctx := context.Background()

	created, err := c.CreateChatRoomFull(ctx, ChatRoomDraft{
		Name: "Fresh", Description: "A room", Slug: "fresh", PictureID: "f-pic",
		BackgroundID: "f-bg", RealmID: "", IsPublic: true, IsCommunity: true, IsReadReceiptsPublic: true,
	})
	if err != nil || created.ID != "r-new" || created.Picture == nil || created.Picture.ID != "f-pic" {
		t.Fatalf("CreateChatRoomFull = %+v, %v", created, err)
	}
	createBody := bodies[0]
	for _, want := range []string{`"name":"Fresh"`, `"description":"A room"`, `"slug":"fresh"`, `"picture_id":"f-pic"`, `"background_id":"f-bg"`, `"is_public":true`, `"is_community":true`, `"is_read_receipts_public":true`} {
		if !strings.Contains(createBody, want) {
			t.Fatalf("create body %q missing %s", createBody, want)
		}
	}
	if strings.Contains(createBody, "realm_id") {
		t.Fatalf("create body %q should omit empty realm_id", createBody)
	}

	name, slug, desc := "Renamed", "", "New desc"
	pub, receipts := false, false
	updated, err := c.UpdateChatRoomFull(ctx, "r-new", ChatRoomFullUpdate{
		Name: &name, Description: &desc, Slug: &slug, IsPublic: &pub, IsReadReceiptsPublic: &receipts,
	})
	if err != nil || updated.Name != "Renamed" || updated.Slug != "" {
		t.Fatalf("UpdateChatRoomFull = %+v, %v", updated, err)
	}
	updateBody := bodies[1]
	for _, want := range []string{`"name":"Renamed"`, `"description":"New desc"`, `"slug":""`, `"is_public":false`, `"is_read_receipts_public":false`} {
		if !strings.Contains(updateBody, want) {
			t.Fatalf("update body %q missing %s", updateBody, want)
		}
	}
	if strings.Contains(updateBody, "is_community") || strings.Contains(updateBody, "picture_id") {
		t.Fatalf("update body %q should omit nil fields", updateBody)
	}

	groups, err := c.ListChatGroups(ctx)
	if err != nil || len(groups) != 1 || groups[0].Name != "Work" || groups[0].Color != "#4A90D9" || len(groups[0].RoomIDs) != 1 {
		t.Fatalf("ListChatGroups = %+v, %v", groups, err)
	}

	order := 1
	group, err := c.CreateChatGroup(ctx, ChatGroupInput{Name: "Study", Color: "#7ED321", Icon: "school", Order: &order})
	if err != nil || group.ID != "g2" || group.Name != "Study" {
		t.Fatalf("CreateChatGroup = %+v, %v", group, err)
	}
	for _, want := range []string{`"name":"Study"`, `"color":"#7ED321"`, `"icon":"school"`, `"order":1`} {
		if !strings.Contains(bodies[3], want) {
			t.Fatalf("group create body %q missing %s", bodies[3], want)
		}
	}

	newName, newColor, newIcon := "Reading", "#F5A623", "folder"
	newOrder := 2
	edited, err := c.UpdateChatGroup(ctx, "g2", ChatGroupUpdate{Name: &newName, Color: &newColor, Icon: &newIcon, Order: &newOrder})
	if err != nil || edited.Name != "Reading" || edited.Order != 2 {
		t.Fatalf("UpdateChatGroup = %+v, %v", edited, err)
	}
	for _, want := range []string{`"name":"Reading"`, `"color":"#F5A623"`, `"icon":"folder"`, `"order":2`} {
		if !strings.Contains(bodies[4], want) {
			t.Fatalf("group update body %q missing %s", bodies[4], want)
		}
	}

	if err := c.MoveChatRoomToGroup(ctx, "r-new", &group.ID); err != nil {
		t.Fatalf("MoveChatRoomToGroup = %v", err)
	}
	if !strings.Contains(bodies[5], `"group_id":"g2"`) {
		t.Fatalf("move body = %q", bodies[5])
	}
	if err := c.MoveChatRoomToGroup(ctx, "r-new", nil); err != nil {
		t.Fatalf("MoveChatRoomToGroup ungroup = %v", err)
	}
	if !strings.Contains(bodies[6], `"group_id":null`) {
		t.Fatalf("ungroup body = %q", bodies[6])
	}
	if err := c.DeleteChatGroup(ctx, "g2"); err != nil {
		t.Fatalf("DeleteChatGroup = %v", err)
	}

	after := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	before := time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC)
	page, err := c.SearchChatMessages(ctx, ChatSearchQuery{
		Query: "hello", RoomIDs: []string{"r-new", "r-dev"}, Sender: "alice",
		After: &after, Before: &before, Offset: 20, Take: 500,
	})
	if err != nil || page.Total != 7 || len(page.Groups) != 1 || page.Groups[0].Room.Name != "Fresh" ||
		len(page.Groups[0].Messages) != 1 || page.Groups[0].Messages[0].Content != "hello world" ||
		page.Groups[0].Messages[0].Sender == nil || page.Groups[0].Messages[0].Sender.DisplayName() != "Alice" {
		t.Fatalf("SearchChatMessages = %+v, %v", page, err)
	}
	if got := lastQuery.Get("query"); got != "hello" {
		t.Fatalf("query param = %q", got)
	}
	if got := lastQuery["room_ids"]; len(got) != 2 || got[0] != "r-new" || got[1] != "r-dev" {
		t.Fatalf("room_ids param = %v", got)
	}
	if got := lastQuery.Get("take"); got != "100" {
		t.Fatalf("take param = %q, want clamp to 100", got)
	}
	if got := lastQuery.Get("offset"); got != "20" {
		t.Fatalf("offset param = %q", got)
	}
	if got := lastQuery.Get("sender"); got != "alice" {
		t.Fatalf("sender param = %q", got)
	}
	if got := lastQuery.Get("after"); got != "2026-12-01T00:00:00Z" {
		t.Fatalf("after param = %q", got)
	}
	if got := lastQuery.Get("before"); got != "2026-12-31T00:00:00Z" {
		t.Fatalf("before param = %q", got)
	}
	if last := len(methods) - 1; methods[last] != http.MethodGet || paths[last] != "/messager/chat/messages/search" {
		t.Fatalf("search request = %s %s", methods[last], paths[last])
	}

	// Default take and omitted optional filters.
	if _, err := c.SearchChatMessages(ctx, ChatSearchQuery{Query: "solo"}); err != nil {
		t.Fatalf("SearchChatMessages minimal = %v", err)
	}
	if got := lastQuery.Get("take"); got != "20" {
		t.Fatalf("default take = %q", got)
	}
	for _, key := range []string{"room_ids", "sender", "after", "before"} {
		if _, ok := lastQuery[key]; ok {
			t.Fatalf("minimal search should omit %s, got %v", key, lastQuery)
		}
	}
}
