package network

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestClientUpdateAccountProfile(t *testing.T) {
	var bodies []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		bodies = append(bodies, string(raw))
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/stargate/accounts/me" && r.Method == http.MethodPatch:
			w.Write([]byte(`{"id":"u1","name":"me","nick":"NewNick","language":"zh-hans","region":"CN"}`))
		case r.URL.Path == "/stargate/accounts/me/profile" && r.Method == http.MethodPatch:
			w.Write([]byte(`{"id":"u1","bio":"New bio","first_name":"Sheep","links":[{"name":"Site","url":"https://example.com"}]}`))
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	c := NewClient(srv.URL)
	c.SetToken("tok")
	ctx := context.Background()
	if err := c.UpdateCurrentAccountBasicInfo(ctx, UpdateAccountBasicInfoRequest{Nick: "NewNick", Language: "zh-hans", Region: "CN"}); err != nil {
		t.Fatalf("UpdateCurrentAccountBasicInfo: %v", err)
	}
	if !strings.Contains(bodies[0], `"nick":"NewNick"`) || !strings.Contains(bodies[0], `"language":"zh-hans"`) || !strings.Contains(bodies[0], `"region":"CN"`) {
		t.Fatalf("basic body = %q", bodies[0])
	}
	bday := time.Date(2000, 5, 4, 0, 0, 0, 0, time.UTC)
	err := c.UpdateCurrentAccountProfile(ctx, UpdateProfileRequest{
		Bio: "New bio", FirstName: "Sheep", Birthday: &bday,
		UsernameColor: &UsernameColor{Type: "plain", Value: "#ff0000"},
		Links:         []ProfileLink{{Name: "Site", URL: "https://example.com"}},
		PictureID:     "pic1",
	})
	if err != nil {
		t.Fatalf("UpdateCurrentAccountProfile: %v", err)
	}
	for _, want := range []string{`"bio":"New bio"`, `"first_name":"Sheep"`, `"birthday":"2000-05-04T00:00:00Z"`, `"type":"plain"`, `"url":"https://example.com"`, `"picture_id":"pic1"`} {
		if !strings.Contains(bodies[1], want) {
			t.Fatalf("profile body missing %s: %q", want, bodies[1])
		}
	}
	if strings.Contains(bodies[1], "background_id") {
		t.Fatalf("profile body should omit empty background_id: %q", bodies[1])
	}
}
