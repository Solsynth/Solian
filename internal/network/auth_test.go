package network

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestStagedAuthFlow(t *testing.T) {
	step := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/stargate/auth/challenge":
			w.Write([]byte(`{"id":"ch-1","step_total":2,"step_remain":2,"blacklist_factors":[]}`))
		case r.Method == http.MethodGet && r.URL.Path == "/stargate/auth/challenge/ch-1/factors":
			// Includes filtered-out desktop factors (2, 6, 7) that ListAuthFactors must drop.
			w.Write([]byte(`[
				{"id":"f-pwd","type":0,"label":"Password"},
				{"id":"f-inapp","type":2,"label":"In-app"},
				{"id":"f-email","type":1,"label":"Email"},
				{"id":"f-nfc","type":6,"label":"NFC"},
				{"id":"f-passkey","type":7,"label":"Passkey"}
			]`))
		case r.Method == http.MethodPost && r.URL.Path == "/stargate/auth/challenge/ch-1/factors/f-email":
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodPatch && r.URL.Path == "/stargate/auth/challenge/ch-1":
			step++
			if step == 1 {
				w.Write([]byte(`{"id":"ch-1","step_total":2,"step_remain":1,"blacklist_factors":["f-pwd"]}`))
			} else {
				w.Write([]byte(`{"id":"ch-1","step_total":2,"step_remain":0,"blacklist_factors":["f-pwd","f-email"]}`))
			}
		case r.Method == http.MethodPost && r.URL.Path == "/stargate/auth/token":
			w.Write([]byte(`{"token":"sess-tok","refresh_token":"ref-1","expires_in":3600}`))
		case r.Method == http.MethodGet && r.URL.Path == "/stargate/accounts/me":
			if got := r.Header.Get("Authorization"); got != "Bearer sess-tok" {
				t.Errorf("Authorization = %q, want Bearer sess-tok", got)
			}
			w.Write([]byte(`{"id":"u1","name":"icat","nick":"iCat"}`))
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	c := NewClient(srv.URL)
	ch, err := c.CreateAuthChallenge(context.Background(), "icat", "dev-1", "Mac")
	if err != nil || ch.ID != "ch-1" || ch.StepRemain != 2 {
		t.Fatalf("CreateAuthChallenge: %+v, err=%v", ch, err)
	}
	factors, err := c.ListAuthFactors(context.Background(), ch.ID)
	if err != nil || len(factors) != 2 {
		t.Fatalf("ListAuthFactors = %+v, err=%v (want only Password + Email)", factors, err)
	}
	ch, err = c.VerifyAuthFactor(context.Background(), ch.ID, "f-pwd", "secret")
	if err != nil || ch.StepRemain != 1 {
		t.Fatalf("VerifyAuthFactor step 1: %+v, err=%v", ch, err)
	}
	if err := c.RequestAuthFactorCode(context.Background(), ch.ID, "f-email"); err != nil {
		t.Fatalf("RequestAuthFactorCode: %v", err)
	}
	ch, err = c.VerifyAuthFactor(context.Background(), ch.ID, "f-email", "123456")
	if err != nil || ch.StepRemain != 0 {
		t.Fatalf("VerifyAuthFactor step 2: %+v, err=%v", ch, err)
	}
	tok, err := c.RedeemAuthChallenge(context.Background(), ch.ID)
	if err != nil || tok.Token != "sess-tok" {
		t.Fatalf("RedeemAuthChallenge: %+v, err=%v", tok, err)
	}
	c.Token = tok.Token
	acc, err := c.GetCurrentAccount(context.Background())
	if err != nil || acc.DisplayName() != "iCat" {
		t.Fatalf("GetCurrentAccount: %+v, err=%v", acc, err)
	}
}

func TestAccountCreationAndStatusEndpoints(t *testing.T) {
	var gotValidate, gotCreate, gotRevoke, gotSetStatus, gotDeleteStatus bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/stargate/accounts/validate":
			gotValidate = true
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodPost && r.URL.Path == "/stargate/accounts":
			gotCreate = true
			w.WriteHeader(http.StatusCreated)
		case r.Method == http.MethodDelete && r.URL.Path == "/stargate/auth/sessions/current":
			gotRevoke = true
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodPost && r.URL.Path == "/stargate/accounts/me/statuses":
			gotSetStatus = true
			w.Write([]byte(`{"id":"st-1","is_customized":true,"label":"Online","type":0}`))
		case r.Method == http.MethodDelete && r.URL.Path == "/stargate/accounts/me/statuses":
			gotDeleteStatus = true
			w.WriteHeader(http.StatusNoContent)
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	c := NewClient(srv.URL)
	c.Token = "tok-1"
	if err := c.ValidateAccount(context.Background(), ValidateAccountRequest{Email: "alice@example.com"}); err != nil {
		t.Fatalf("ValidateAccount: %v", err)
	}
	if err := c.CreateAccount(context.Background(), CreateAccountRequest{Name: "alice", Nick: "Alice", Password: "secret"}); err != nil {
		t.Fatalf("CreateAccount: %v", err)
	}
	if _, err := c.SetAccountStatus(context.Background(), SetAccountStatusRequest{Label: "Online"}, false); err != nil {
		t.Fatalf("SetAccountStatus: %v", err)
	}
	if err := c.DeleteAccountStatus(context.Background()); err != nil {
		t.Fatalf("DeleteAccountStatus: %v", err)
	}
	if err := c.RevokeCurrentSession(context.Background()); err != nil {
		t.Fatalf("RevokeCurrentSession: %v", err)
	}
	if !gotValidate || !gotCreate || !gotRevoke || !gotSetStatus || !gotDeleteStatus {
		t.Fatalf("missing calls: validate=%v create=%v revoke=%v setStatus=%v delStatus=%v",
			gotValidate, gotCreate, gotRevoke, gotSetStatus, gotDeleteStatus)
	}
}
