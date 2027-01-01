package network

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type recordedCallRequest struct {
	method string
	path   string
	body   string
	auth   string
}

func TestClientChatCallsSurface(t *testing.T) {
	var reqs []recordedCallRequest
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		reqs = append(reqs, recordedCallRequest{
			method: r.Method, path: r.URL.Path, body: string(raw), auth: r.Header.Get("Authorization"),
		})
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/messager/chat/realtime/active" && r.Method == http.MethodGet:
			fmt.Fprint(w, `{"r1":{"room_id":"r1","call_id":"c1","participant_count":1,"participants":[{"identity":"alice","name":"Alice","account_id":"u-alice"}]}}`)
		case r.URL.Path == "/messager/chat/realtime/r1" && r.Method == http.MethodGet:
			fmt.Fprint(w, `{"id":"c1","room_id":"r1","sender_id":"mem-alice","provider_name":"LiveKit","session_id":"sess-1","upstream_config":{"url":"wss://lk.example"},"created_at":"2027-01-01T09:00:00Z","updated_at":"2027-01-01T09:05:00Z","ended_at":null,"sender":{"id":"mem-alice","account_id":"u-alice","nick":"Alice","account":{"id":"u-alice","name":"alice","nick":"Alice"}},"room":{"id":"r1","name":"Launch Room","type":0}}`)
		case r.URL.Path == "/messager/chat/realtime/r1" && r.Method == http.MethodPost:
			fmt.Fprint(w, `{"id":"c2","room_id":"r1","sender_id":"mem-me","provider_name":"LiveKit","session_id":"sess-2","created_at":"2027-01-01T09:10:00Z","updated_at":"2027-01-01T09:10:00Z"}`)
		case r.URL.Path == "/messager/chat/realtime/r1/join" && r.Method == http.MethodGet:
			fmt.Fprint(w, `{"provider":"LiveKit","endpoint":"wss://lk.example","token":"jwt-token","call_id":"c1","room_name":"sess-1","room_title":"Launch Room","is_admin":true,"participants":[{"identity":"alice","name":"Alice","account_id":"u-alice","joined_at":"2027-01-01T09:01:00Z","track_sid":"tr-1","profile":{"id":"mem-alice","account_id":"u-alice","nick":"Alice","account":{"id":"u-alice","name":"alice","nick":"Alice"}}}]}`)
		case r.URL.Path == "/messager/chat/realtime/r1/participants" && r.Method == http.MethodGet:
			fmt.Fprint(w, `[{"identity":"alice","name":"Alice","account_id":"u-alice","joined_at":"2027-01-01T09:01:00Z","track_sid":"tr-1","profile":{"id":"mem-alice","account_id":"u-alice","nick":"Alice"}},{"identity":"bob","name":"Bob","account_id":"u-bob","joined_at":null,"track_sid":null,"profile":null}]`)
		case r.URL.Path == "/messager/chat/realtime/r1/invite/u-bob" && r.Method == http.MethodPost:
			w.WriteHeader(http.StatusNoContent)
		case r.URL.Path == "/messager/chat/realtime/r1/kick/u-bob" && r.Method == http.MethodPost:
			w.WriteHeader(http.StatusNoContent)
		case r.URL.Path == "/messager/chat/realtime/r1/mute/u-bob" && r.Method == http.MethodPost:
			w.WriteHeader(http.StatusNoContent)
		case r.URL.Path == "/messager/chat/realtime/r1/unmute/u-bob" && r.Method == http.MethodPost:
			w.WriteHeader(http.StatusNoContent)
		case r.URL.Path == "/messager/chat/realtime/r1" && r.Method == http.MethodDelete:
			w.WriteHeader(http.StatusNoContent)
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	c := NewClient(srv.URL)
	c.SetToken("tok")
	ctx := context.Background()

	active, err := c.ListActiveChatCalls(ctx)
	if err != nil || len(active) != 1 {
		t.Fatalf("ListActiveChatCalls = %+v, %v", active, err)
	}
	summary := active["r1"]
	if summary.CallID != "c1" || summary.ParticipantCount != 1 || len(summary.Participants) != 1 ||
		summary.Participants[0].Identity != "alice" || summary.Participants[0].Name != "Alice" ||
		summary.Participants[0].AccountID == nil || *summary.Participants[0].AccountID != "u-alice" {
		t.Fatalf("active summary = %+v", summary)
	}

	call, err := c.GetChatCall(ctx, "r1")
	if err != nil {
		t.Fatalf("GetChatCall = %v", err)
	}
	if call.ID != "c1" || call.RoomID != "r1" || call.SessionID == nil || *call.SessionID != "sess-1" ||
		call.ProviderName == nil || *call.ProviderName != "LiveKit" || call.CreatedAt == nil ||
		!call.CreatedAt.Equal(time.Date(2027, 1, 1, 9, 0, 0, 0, time.UTC)) || call.EndedAt != nil {
		t.Fatalf("call = %+v", call)
	}
	if call.Sender == nil || call.Sender.DisplayName() != "Alice" {
		t.Fatalf("call sender = %+v", call.Sender)
	}
	if call.Room == nil || call.Room.Name != "Launch Room" {
		t.Fatalf("call room = %+v", call.Room)
	}

	started, err := c.StartChatCall(ctx, "r1")
	if err != nil || started.ID != "c2" || started.SenderID != "mem-me" {
		t.Fatalf("StartChatCall = %+v, %v", started, err)
	}

	join, err := c.JoinChatCall(ctx, "r1")
	if err != nil {
		t.Fatalf("JoinChatCall = %v", err)
	}
	if join.Provider != "LiveKit" || join.Endpoint != "wss://lk.example" || join.Token != "jwt-token" ||
		join.CallID != "c1" || join.RoomName != "sess-1" || join.RoomTitle == nil || *join.RoomTitle != "Launch Room" ||
		!join.IsAdmin || len(join.Participants) != 1 {
		t.Fatalf("join = %+v", join)
	}
	if p := join.Participants[0]; p.Identity != "alice" || p.Profile == nil || p.Profile.DisplayName() != "Alice" ||
		p.JoinedAt == nil || p.TrackSid == nil || *p.TrackSid != "tr-1" {
		t.Fatalf("join participant = %+v", p)
	}

	parts, err := c.ListChatCallParticipants(ctx, "r1")
	if err != nil || len(parts) != 2 {
		t.Fatalf("ListChatCallParticipants = %+v, %v", parts, err)
	}
	if parts[0].Identity != "alice" || parts[0].AccountID == nil || *parts[0].AccountID != "u-alice" ||
		parts[1].Identity != "bob" || parts[1].Profile != nil || parts[1].JoinedAt != nil {
		t.Fatalf("participants = %+v", parts)
	}

	if err := c.InviteToChatCall(ctx, "r1", "u-bob"); err != nil {
		t.Fatalf("InviteToChatCall = %v", err)
	}
	if err := c.KickFromChatCall(ctx, "r1", "u-bob", nil); err != nil {
		t.Fatalf("KickFromChatCall = %v", err)
	}
	ban := 30
	reason := "spamming"
	if err := c.KickFromChatCall(ctx, "r1", "u-bob", &ChatCallKickRequest{BanDurationMinutes: &ban, Reason: &reason}); err != nil {
		t.Fatalf("KickFromChatCall with body = %v", err)
	}
	if err := c.MuteChatCallParticipant(ctx, "r1", "u-bob"); err != nil {
		t.Fatalf("MuteChatCallParticipant = %v", err)
	}
	if err := c.UnmuteChatCallParticipant(ctx, "r1", "u-bob"); err != nil {
		t.Fatalf("UnmuteChatCallParticipant = %v", err)
	}
	if err := c.LeaveChatCall(ctx, "r1"); err != nil {
		t.Fatalf("LeaveChatCall = %v", err)
	}

	want := []struct {
		method string
		path   string
	}{
		{http.MethodGet, "/messager/chat/realtime/active"},
		{http.MethodGet, "/messager/chat/realtime/r1"},
		{http.MethodPost, "/messager/chat/realtime/r1"},
		{http.MethodGet, "/messager/chat/realtime/r1/join"},
		{http.MethodGet, "/messager/chat/realtime/r1/participants"},
		{http.MethodPost, "/messager/chat/realtime/r1/invite/u-bob"},
		{http.MethodPost, "/messager/chat/realtime/r1/kick/u-bob"},
		{http.MethodPost, "/messager/chat/realtime/r1/kick/u-bob"},
		{http.MethodPost, "/messager/chat/realtime/r1/mute/u-bob"},
		{http.MethodPost, "/messager/chat/realtime/r1/unmute/u-bob"},
		{http.MethodDelete, "/messager/chat/realtime/r1"},
	}
	if len(reqs) != len(want) {
		t.Fatalf("requests = %d, want %d: %+v", len(reqs), len(want), reqs)
	}
	for i, w := range want {
		if reqs[i].method != w.method || reqs[i].path != w.path {
			t.Fatalf("request %d = %s %s, want %s %s", i, reqs[i].method, reqs[i].path, w.method, w.path)
		}
		if reqs[i].auth != "Bearer tok" {
			t.Fatalf("request %d auth = %q", i, reqs[i].auth)
		}
	}
	if body := reqs[6].body; body != "" {
		t.Fatalf("kick without request should send no body, got %q", body)
	}
	kickBody := reqs[7].body
	for _, frag := range []string{`"ban_duration_minutes":30`, `"reason":"spamming"`} {
		if !strings.Contains(kickBody, frag) {
			t.Fatalf("kick body %q missing %s", kickBody, frag)
		}
	}

	// An empty active-call map still answers a non-nil map.
	empty := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{}`)
	}))
	defer empty.Close()
	got, err := NewClient(empty.URL).ListActiveChatCalls(ctx)
	if err != nil || got == nil || len(got) != 0 {
		t.Fatalf("empty active calls = %#v, %v", got, err)
	}
}

func TestClientChatCallErrors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/messager/chat/realtime/r1/mute/u-bob":
			w.WriteHeader(http.StatusForbidden)
			fmt.Fprint(w, `{"code":"FORBIDDEN","message":"Only room admin can mute participants."}`)
		case "/messager/chat/realtime/r1/join":
			w.WriteHeader(http.StatusBadRequest)
			fmt.Fprint(w, `{"code":"CHAT_CALL_SESSION_NOT_CONFIGURED","message":"Call session is not properly configured."}`)
		default:
			w.WriteHeader(http.StatusNotFound)
			fmt.Fprint(w, `{"code":"NOT_FOUND","message":"Room not found."}`)
		}
	}))
	defer srv.Close()
	c := NewClient(srv.URL)
	ctx := context.Background()

	err := c.MuteChatCallParticipant(ctx, "r1", "u-bob")
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.Status != http.StatusForbidden ||
		apiErr.Message != "Only room admin can mute participants." || apiErr.Error() != "Only room admin can mute participants." {
		t.Fatalf("mute error = %#v", err)
	}
	if Temporary(err) {
		t.Fatalf("403 mute error should not be temporary")
	}

	_, err = c.JoinChatCall(ctx, "r1")
	apiErr = nil
	if !errors.As(err, &apiErr) || apiErr.Status != http.StatusBadRequest ||
		apiErr.Code != "CHAT_CALL_SESSION_NOT_CONFIGURED" ||
		apiErr.Message != "Call session is not properly configured." {
		t.Fatalf("join error = %#v", err)
	}

	if _, err := c.GetChatCall(ctx, "r404"); err == nil {
		t.Fatalf("GetChatCall on missing room should fail")
	} else {
		apiErr = nil
		if !errors.As(err, &apiErr) || apiErr.Status != http.StatusNotFound {
			t.Fatalf("missing room error = %#v", err)
		}
	}
}
