package network

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestClientChatRoomDetailAndMembers(t *testing.T) {
	var bodies, methods, paths []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		bodies = append(bodies, string(raw))
		methods = append(methods, r.Method)
		paths = append(paths, r.URL.Path)
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/messager/chat/r1" && r.Method == http.MethodGet:
			fmt.Fprint(w, `{"id":"r1","name":"Room","slug":"room","type":0,"is_public":true,"members":[{"id":"m1","account_id":"u1","account":{"id":"u1","name":"me","nick":"Me"}}]}`)
		case r.URL.Path == "/messager/chat/r1" && r.Method == http.MethodPatch:
			fmt.Fprint(w, `{"id":"r1","name":"Renamed","is_public":false}`)
		case r.URL.Path == "/messager/chat" && r.Method == http.MethodPost:
			fmt.Fprint(w, `{"id":"new","name":"Fresh"}`)
		case r.URL.Path == "/messager/chat/r1/members" && r.Method == http.MethodGet:
			w.Header().Set("X-Total", "1")
			fmt.Fprint(w, `[{"id":"m1","account_id":"u1","account":{"id":"u1","name":"me","nick":"Me"}}]`)
		case r.URL.Path == "/messager/chat/r1/members/me/notify" && r.Method == http.MethodPatch:
			fmt.Fprint(w, `{"id":"m1","account_id":"u1","notify":1}`)
		case r.URL.Path == "/messager/chat/r1/members/me/profile" && r.Method == http.MethodPatch:
			fmt.Fprint(w, `{"id":"m1","account_id":"u1","nick":"Boss"}`)
		case r.URL.Path == "/messager/chat/r1/members/u2" && r.Method == http.MethodDelete:
			w.WriteHeader(http.StatusOK)
		case r.URL.Path == "/messager/chat/r1/members/me" && r.Method == http.MethodDelete:
			w.WriteHeader(http.StatusOK)
		case r.URL.Path == "/messager/chat/r1" && r.Method == http.MethodDelete:
			w.WriteHeader(http.StatusNoContent)
		case r.URL.Path == "/messager/chat/invites/r1" && r.Method == http.MethodPost:
			fmt.Fprint(w, `{"id":"m2","account_id":"u2"}`)
		case r.URL.Path == "/messager/chat/invites" && r.Method == http.MethodGet:
			fmt.Fprint(w, `[{"id":"m2","account_id":"u2","chat_room":{"id":"r1","name":"Room"}}]`)
		case r.URL.Path == "/messager/chat/invites/r1/accept" && r.Method == http.MethodPost:
			w.WriteHeader(http.StatusOK)
		case r.URL.Path == "/messager/chat/invites/r1/decline" && r.Method == http.MethodPost:
			w.WriteHeader(http.StatusOK)
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	c := NewClient(srv.URL)
	c.SetToken("tok")
	ctx := context.Background()
	room, err := c.GetChatRoom(ctx, "r1")
	if err != nil || room.ID != "r1" || room.Name != "Room" || len(room.Members) != 1 || room.Members[0].Account == nil {
		t.Fatalf("GetChatRoom = %+v, %v", room, err)
	}
	created, err := c.CreateChatRoom(ctx, "Fresh", "Desc")
	if err != nil || created.ID != "new" || !strings.Contains(bodies[1], `"name":"Fresh"`) || !strings.Contains(bodies[1], `"description":"Desc"`) {
		t.Fatalf("CreateChatRoom = %+v, %v, body %q", created, err, bodies[1])
	}
	name, pub := "Renamed", false
	updated, err := c.UpdateChatRoom(ctx, "r1", ChatRoomUpdate{Name: &name, IsPublic: &pub})
	if err != nil || updated.Name != "Renamed" || !strings.Contains(bodies[2], `"name":"Renamed"`) || !strings.Contains(bodies[2], `"is_public":false`) {
		t.Fatalf("UpdateChatRoom = %+v, %v, body %q", updated, err, bodies[2])
	}
	members, total, err := c.ListChatRoomMembers(ctx, "r1", 0, 100)
	if err != nil || total != 1 || len(members) != 1 {
		t.Fatalf("ListChatRoomMembers = %+v, total %d, %v", members, total, err)
	}
	notified, err := c.UpdateChatMemberNotify(ctx, "r1", 1)
	if err != nil || notified.Notify != 1 || !strings.Contains(bodies[4], `"notify_level":1`) {
		t.Fatalf("UpdateChatMemberNotify = %+v, %v, body %q", notified, err, bodies[4])
	}
	nick, err := c.UpdateChatMemberProfile(ctx, "r1", "Boss")
	if err != nil || nick.Nick != "Boss" || !strings.Contains(bodies[5], `"nick":"Boss"`) {
		t.Fatalf("UpdateChatMemberProfile = %+v, %v, body %q", nick, err, bodies[5])
	}
	cleared, err := c.UpdateChatMemberProfile(ctx, "r1", "")
	if err != nil || !strings.Contains(bodies[6], `"nick":null`) {
		t.Fatalf("UpdateChatMemberProfile clear = %+v, %v, body %q", cleared, err, bodies[6])
	}
	if err := c.RemoveChatRoomMember(ctx, "r1", "u2"); err != nil {
		t.Fatal(err)
	}
	if err := c.LeaveChatRoom(ctx, "r1"); err != nil {
		t.Fatal(err)
	}
	if err := c.DeleteChatRoom(ctx, "r1"); err != nil {
		t.Fatal(err)
	}
	invited, err := c.InviteChatMember(ctx, "r1", "u2")
	if err != nil || invited.AccountID != "u2" || !strings.Contains(bodies[10], `"related_user_id":"u2"`) {
		t.Fatalf("InviteChatMember = %+v, %v, body %q", invited, err, bodies[10])
	}
	invites, err := c.ListChatInvites(ctx)
	if err != nil || len(invites) != 1 || invites[0].ChatRoom == nil || invites[0].ChatRoom.Name != "Room" {
		t.Fatalf("ListChatInvites = %+v, %v", invites, err)
	}
	if err := c.AcceptChatInvite(ctx, "r1"); err != nil {
		t.Fatal(err)
	}
	if err := c.DeclineChatInvite(ctx, "r1"); err != nil {
		t.Fatal(err)
	}
	_ = methods
	_ = paths
}
