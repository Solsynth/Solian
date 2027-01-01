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

func TestClientPublishingSettings(t *testing.T) {
	var patchBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/sphere/account/publishing" && r.Method == http.MethodGet:
			fmt.Fprint(w, `{"id":"ps1","account_id":"u1","default_posting_publisher_id":null,"default_reply_publisher_id":null,"default_fediverse_publisher_id":null}`)
		case r.URL.Path == "/sphere/account/publishing" && r.Method == http.MethodPatch:
			raw, _ := io.ReadAll(r.Body)
			patchBody = string(raw)
			fmt.Fprint(w, `{"id":"ps1","account_id":"u1","default_posting_publisher_id":"p1","default_posting_publisher":{"id":"p1","name":"acme","nick":"Acme"}}`)
		case r.URL.Path == "/messager/chat/direct" && r.Method == http.MethodPost:
			raw, _ := io.ReadAll(r.Body)
			if !strings.Contains(string(raw), `"related_user_id":"u2"`) {
				t.Errorf("direct body = %s", raw)
			}
			fmt.Fprint(w, `{"id":"r-dm","name":"","type":1,"members":[{"id":"m1","account_id":"u2","account":{"id":"u2","name":"bob","nick":"Bob"}}]}`)
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	c := NewClient(srv.URL)
	c.SetToken("tok")
	ctx := context.Background()
	st, err := c.GetPublishingSettings(ctx)
	if err != nil || st.ID != "ps1" || st.DefaultPostingPublisherID != nil {
		t.Fatalf("GetPublishingSettings = %+v, %v", st, err)
	}
	pubID := "p1"
	updated, err := c.UpdatePublishingSettings(ctx, &pubID, nil, nil)
	if err != nil || updated.DefaultPostingPublisher == nil || updated.DefaultPostingPublisher.Name != "acme" {
		t.Fatalf("UpdatePublishingSettings = %+v, %v", updated, err)
	}
	if !strings.Contains(patchBody, `"default_posting_publisher_id":"p1"`) || strings.Contains(patchBody, "default_reply_publisher_id") {
		t.Fatalf("patch body = %s", patchBody)
	}
	room, err := c.CreateDirectChat(ctx, "u2")
	if err != nil || room.ID != "r-dm" || !room.IsDirect() {
		t.Fatalf("CreateDirectChat = %+v, %v", room, err)
	}
}
