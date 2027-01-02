package ui

import "testing"

func TestPushPayloadHelpers(t *testing.T) {
	cases := []struct {
		name string
		raw  string
		want string
	}{
		{"meta action_uri", `{"type":"posts.reactions.new","meta":{"action_uri":"solian://posts/p1"}}`, "solian://posts/p1"},
		{"flat action_uri", `{"action_uri":"https://solian.app/chat/room-1"}`, "https://solian.app/chat/room-1"},
		{"payload fallback", `{"payload":"/notifications"}`, "/notifications"},
		{"nested data", `{"data":{"meta":{"action_uri":"solian://dashboard"}}}`, "solian://dashboard"},
		{"none", `{"aps":{"alert":"Hi"}}`, ""},
	}
	for _, tc := range cases {
		if got := pushActionURI([]byte(tc.raw)); got != tc.want {
			t.Errorf("%s: pushActionURI = %q, want %q", tc.name, got, tc.want)
		}
	}
	if got := iosCallRoomID(map[string]any{"room_id": "r1"}); got != "r1" {
		t.Errorf("iosCallRoomID direct = %q", got)
	}
	if got := iosCallRoomID(map[string]any{"extra": map[string]any{"room_id": "r2"}}); got != "r2" {
		t.Errorf("iosCallRoomID extra = %q", got)
	}
}
