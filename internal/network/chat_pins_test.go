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

func TestClientChatPinsThreadAndMessageDetail(t *testing.T) {
	var bodies, methods, paths []string
	var queries []url.Values
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		bodies = append(bodies, string(raw))
		methods = append(methods, r.Method)
		paths = append(paths, r.URL.Path)
		queries = append(queries, r.URL.Query())
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/messager/chat/r1/pins" && r.Method == http.MethodGet:
			fmt.Fprint(w, `[{"id":"p1","message_id":"m1","chat_room_id":"r1","pinned_by_member_id":"mem-me","expires_at":"2027-01-02T00:00:00Z","created_at":"2026-12-31T10:00:00Z","updated_at":"2026-12-31T10:00:00Z","message":{"id":"m1","chat_room_id":"r1","content":"Pinned note","created_at":"2026-12-31T09:00:00Z","sender":{"id":"mem-alice","account_id":"u-alice","nick":"Alice","account":{"id":"u-alice","name":"alice","nick":"Alice"}}},"pinned_by":{"id":"mem-me","account_id":"u-me","account":{"id":"u-me","name":"me","nick":"Sheep"}}}]`)
		case r.URL.Path == "/messager/chat/r1/pins" && r.Method == http.MethodPost:
			fmt.Fprint(w, `{"id":"p2","message_id":"m2","chat_room_id":"r1","pinned_by_member_id":"mem-me","expires_at":"2027-01-03T00:00:00Z","message":null,"pinned_by":null,"created_at":"2026-12-31T11:00:00Z","updated_at":"2026-12-31T11:00:00Z","deleted_at":null}`)
		case strings.HasPrefix(r.URL.Path, "/messager/chat/r1/pins/") && r.Method == http.MethodDelete:
			w.WriteHeader(http.StatusOK)
		case r.URL.Path == "/messager/chat/r1/messages/m1" && r.Method == http.MethodGet:
			fmt.Fprint(w, `{"id":"m1","chat_room_id":"r1","content":"Recovered text","created_at":"2026-12-31T09:00:00Z","sender":{"id":"mem-alice","account_id":"u-alice","nick":"Alice","account":{"id":"u-alice","name":"alice","nick":"Alice"}}}`)
		case r.URL.Path == "/messager/chat/r1/messages/m1/thread" && r.Method == http.MethodGet:
			w.Header().Set("X-Total", "2")
			fmt.Fprint(w, `{"root":{"id":"m1","chat_room_id":"r1","content":"Root question","created_at":"2026-12-31T09:00:00Z","sender":{"id":"mem-alice","account_id":"u-alice","nick":"Alice"}},"replies":[{"message":{"id":"m2","chat_room_id":"r1","thread_id":"m1","content":"First answer","created_at":"2026-12-31T09:01:00Z","sender":{"id":"mem-bob","account_id":"u-bob","nick":"Bob"}},"depth":0},{"message":{"id":"m3","chat_room_id":"r1","thread_id":"m1","content":"Nested follow-up","created_at":"2026-12-31T09:02:00Z","sender":{"id":"mem-bob","account_id":"u-bob","nick":"Bob"}},"depth":1}]}`)
		case r.URL.Path == "/messager/chat/r1/messages" && r.Method == http.MethodPost:
			fmt.Fprint(w, `{"id":"m4","chat_room_id":"r1","thread_id":"m1","content":"Thread reply","created_at":"2026-12-31T09:03:00Z","sender":{"id":"mem-me","account_id":"u-me","nick":"Sheep"}}`)
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	c := NewClient(srv.URL)
	c.SetToken("tok")
	ctx := context.Background()

	pins, err := c.ListChatPins(ctx, "r1", true)
	if err != nil || len(pins) != 1 {
		t.Fatalf("ListChatPins = %+v, %v", pins, err)
	}
	pin := pins[0]
	if pin.ID != "p1" || pin.MessageID != "m1" || pin.ChatRoomID != "r1" || pin.PinnedByMemberID != "mem-me" {
		t.Fatalf("pin fields = %+v", pin)
	}
	if pin.ExpiresAt == nil || !pin.ExpiresAt.Equal(time.Date(2027, 1, 2, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("pin expires_at = %v", pin.ExpiresAt)
	}
	if pin.Message == nil || pin.Message.ID != "m1" || pin.Message.Content != "Pinned note" ||
		pin.Message.SenderName() != "Alice" {
		t.Fatalf("pin message = %+v", pin.Message)
	}
	if pin.PinnedBy == nil || pin.PinnedBy.AccountID != "u-me" {
		t.Fatalf("pin pinned_by = %+v", pin.PinnedBy)
	}
	if got := queries[0].Get("includeExpired"); got != "true" {
		t.Fatalf("includeExpired = %q, want true", got)
	}

	if _, err := c.ListChatPins(ctx, "r1", false); err != nil {
		t.Fatalf("ListChatPins default = %v", err)
	}
	if _, ok := queries[1]["includeExpired"]; ok {
		t.Fatalf("default pins list should omit includeExpired, got %v", queries[1])
	}

	expires := time.Date(2027, 1, 3, 0, 0, 0, 0, time.UTC)
	created, err := c.PinChatMessage(ctx, "r1", "m2", &expires)
	if err != nil || created.ID != "p2" || created.MessageID != "m2" || created.Message != nil {
		t.Fatalf("PinChatMessage = %+v, %v", created, err)
	}
	pinBody := bodies[2]
	for _, want := range []string{`"message_id":"m2"`, `"expires_at":"2027-01-03T00:00:00Z"`} {
		if !strings.Contains(pinBody, want) {
			t.Fatalf("pin body %q missing %s", pinBody, want)
		}
	}

	if _, err := c.PinChatMessage(ctx, "r1", "m1", nil); err != nil {
		t.Fatalf("PinChatMessage without expiry = %v", err)
	}
	if body := bodies[3]; strings.Contains(body, "expires_at") {
		t.Fatalf("pin body without expiry should omit expires_at, got %q", body)
	}

	if err := c.UnpinChatMessage(ctx, "r1", "p1"); err != nil {
		t.Fatalf("UnpinChatMessage = %v", err)
	}
	if methods[4] != http.MethodDelete || paths[4] != "/messager/chat/r1/pins/p1" {
		t.Fatalf("unpin request = %s %s", methods[4], paths[4])
	}

	msg, err := c.GetChatMessage(ctx, "r1", "m1")
	if err != nil || msg.ID != "m1" || msg.Content != "Recovered text" || msg.SenderName() != "Alice" {
		t.Fatalf("GetChatMessage = %+v, %v", msg, err)
	}

	thread, err := c.GetChatMessageThread(ctx, "r1", "m1", 0, 0)
	if err != nil {
		t.Fatalf("GetChatMessageThread = %v", err)
	}
	if thread.Root.ID != "m1" || thread.Root.Content != "Root question" || thread.Total != 2 {
		t.Fatalf("thread root/total = %+v (total %d)", thread.Root, thread.Total)
	}
	if len(thread.Replies) != 2 || thread.Replies[0].Message.ID != "m2" || thread.Replies[0].Depth != 0 ||
		thread.Replies[1].Message.ID != "m3" || thread.Replies[1].Depth != 1 ||
		thread.Replies[1].Message.SenderName() != "Bob" {
		t.Fatalf("thread replies = %+v", thread.Replies)
	}
	threadQuery := queries[6]
	if got := threadQuery.Get("offset"); got != "0" {
		t.Fatalf("thread offset = %q", got)
	}
	if got := threadQuery.Get("take"); got != "100" {
		t.Fatalf("thread default take = %q, want 100", got)
	}

	if _, err := c.GetChatMessageThread(ctx, "r1", "m1", 20, 500); err != nil {
		t.Fatalf("GetChatMessageThread clamped = %v", err)
	}
	if got := queries[7].Get("take"); got != "100" {
		t.Fatalf("thread clamped take = %q, want 100", got)
	}
	if got := queries[7].Get("offset"); got != "20" {
		t.Fatalf("thread offset = %q, want 20", got)
	}

	reply, err := c.SendChatThreadReply(ctx, "r1", "m1", "Thread reply")
	if err != nil || reply.ID != "m4" || reply.Content != "Thread reply" {
		t.Fatalf("SendChatThreadReply = %+v, %v", reply, err)
	}
	sendBody := bodies[len(bodies)-1]
	for _, want := range []string{`"content":"Thread reply"`, `"thread_id":"m1"`} {
		if !strings.Contains(sendBody, want) {
			t.Fatalf("thread reply body %q missing %s", sendBody, want)
		}
	}
	if methods[len(methods)-1] != http.MethodPost || paths[len(paths)-1] != "/messager/chat/r1/messages" {
		t.Fatalf("thread reply request = %s %s", methods[len(methods)-1], paths[len(paths)-1])
	}
}
