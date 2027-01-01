package network

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestClientCreateSudoChallenge(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/stargate/auth/sudo" {
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"id":"ch1","step_total":1,"step_remain":1}`)
	}))
	defer srv.Close()
	c := NewClient(srv.URL)
	c.SetToken("tok")
	ch, err := c.CreateSudoChallenge(context.Background())
	if err != nil || ch.ID != "ch1" || ch.StepRemain != 1 {
		t.Fatalf("CreateSudoChallenge = %+v, %v", ch, err)
	}
}
