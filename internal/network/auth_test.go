package network

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"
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

func testJWTWithExp(exp time.Time) string {
	hdr := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"HS256","typ":"JWT"}`))
	body, _ := json.Marshal(map[string]any{"exp": exp.Unix()})
	return hdr + "." + base64.RawURLEncoding.EncodeToString(body) + ".sig"
}

func TestDecodeJWTExpiryAndResolveTokenExpiry(t *testing.T) {
	want := time.Unix(1800000000, 0).UTC()
	tok := testJWTWithExp(want)
	got, ok := DecodeJWTExpiry(tok)
	if !ok || !got.Equal(want) {
		t.Fatalf("DecodeJWTExpiry = (%v, %v), want (%v, true)", got, ok, want)
	}
	if _, ok := DecodeJWTExpiry("not-a-jwt"); ok {
		t.Fatal("DecodeJWTExpiry accepted invalid token")
	}

	now := time.Unix(1700000000, 0).UTC()
	exp, refExp := ResolveTokenExpiry(AuthToken{
		Token:            tok,
		RefreshToken:     tok,
		ExpiresIn:        120,
		RefreshExpiresIn: 0,
	}, now)
	if !exp.Equal(now.Add(120 * time.Second)) {
		t.Fatalf("exp = %v, want %v", exp, now.Add(120*time.Second))
	}
	if !refExp.Equal(want) {
		t.Fatalf("refExp = %v, want JWT fallback %v", refExp, want)
	}
}

func TestClientProactiveRefresh(t *testing.T) {
	var refreshCalls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/stargate/auth/token":
			refreshCalls.Add(1)
			if got := r.Header.Get("Authorization"); got != "" {
				t.Errorf("refresh must not send Authorization header, got %q", got)
			}
			var body map[string]string
			_ = json.NewDecoder(r.Body).Decode(&body)
			if body["grant_type"] != "refresh_token" || body["refresh_token"] != "ref-1" {
				t.Errorf("unexpected refresh body: %+v", body)
			}
			_, _ = w.Write([]byte(`{"token":"fresh-tok","refresh_token":"ref-2","expires_in":3600}`))
		case r.Method == http.MethodGet && r.URL.Path == "/stargate/accounts/me":
			if got := r.Header.Get("Authorization"); got != "Bearer fresh-tok" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			_, _ = w.Write([]byte(`{"id":"u1","name":"icat"}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	c := NewClient(srv.URL)
	var callbackTok, callbackRef string
	c.SetRefreshCallbacks(func(tok, ref string, _, _ time.Time) {
		callbackTok, callbackRef = tok, ref
	}, nil)
	c.SetSession("stale-tok", "ref-1", time.Now().Add(5*time.Second), time.Now().Add(time.Hour))

	acc, err := c.GetCurrentAccount(context.Background())
	if err != nil || acc.ID != "u1" {
		t.Fatalf("GetCurrentAccount = %+v, err=%v", acc, err)
	}
	if refreshCalls.Load() != 1 {
		t.Fatalf("refreshCalls = %d, want 1", refreshCalls.Load())
	}
	if callbackTok != "fresh-tok" || callbackRef != "ref-2" {
		t.Fatalf("callback = (%q, %q), want (fresh-tok, ref-2)", callbackTok, callbackRef)
	}
}

func TestClientSingleflight401Retry(t *testing.T) {
	var refreshCalls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/stargate/auth/token":
			refreshCalls.Add(1)
			time.Sleep(40 * time.Millisecond)
			_, _ = w.Write([]byte(`{"token":"new-tok","refresh_token":"ref-2","expires_in":3600}`))
		case r.Method == http.MethodGet && r.URL.Path == "/stargate/accounts/me":
			if r.Header.Get("Authorization") != "Bearer new-tok" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			_, _ = w.Write([]byte(`{"id":"u1","name":"icat"}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	c := NewClient(srv.URL)
	c.SetSession("old-tok", "ref-1", time.Now().Add(time.Hour), time.Now().Add(2*time.Hour))

	const n = 5
	var wg sync.WaitGroup
	errs := make(chan error, n)
	for range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := c.GetCurrentAccount(context.Background())
			errs <- err
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatalf("concurrent GetCurrentAccount failed: %v", err)
		}
	}
	if got := refreshCalls.Load(); got != 1 {
		t.Fatalf("refreshCalls = %d, want 1", got)
	}
}

func TestClientRefreshRejectedVsTransient(t *testing.T) {
	t.Run("rejected clears refresh token and fires onAuthFailed", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			if r.URL.Path == "/stargate/auth/token" {
				w.WriteHeader(http.StatusBadRequest)
				_, _ = w.Write([]byte(`{"error":"invalid_grant","error_description":"refresh token expired"}`))
				return
			}
			w.WriteHeader(http.StatusUnauthorized)
		}))
		defer srv.Close()

		c := NewClient(srv.URL)
		var failed atomic.Int32
		c.SetRefreshCallbacks(nil, func() { failed.Add(1) })
		c.SetSession("old-tok", "ref-bad", time.Now().Add(time.Hour), time.Now().Add(2*time.Hour))

		_, err := c.GetCurrentAccount(context.Background())
		var apiErr *APIError
		if !errors.As(err, &apiErr) || apiErr.Status != http.StatusUnauthorized {
			t.Fatalf("err = %v, want 401 APIError", err)
		}
		if failed.Load() != 1 {
			t.Fatalf("onAuthFailed called %d times, want 1", failed.Load())
		}
		_, ref, _, _ := c.TokenPair()
		if ref != "" {
			t.Fatalf("refresh token still stored after rejection: %q", ref)
		}
	})

	t.Run("transient 500 preserves refresh token", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/stargate/auth/token" {
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			w.WriteHeader(http.StatusUnauthorized)
		}))
		defer srv.Close()

		c := NewClient(srv.URL)
		var failed atomic.Int32
		c.SetRefreshCallbacks(nil, func() { failed.Add(1) })
		c.SetSession("old-tok", "ref-ok", time.Now().Add(time.Hour), time.Now().Add(2*time.Hour))

		_, err := c.GetCurrentAccount(context.Background())
		var apiErr *APIError
		if !errors.As(err, &apiErr) || apiErr.Status != http.StatusUnauthorized {
			t.Fatalf("err = %v, want 401 APIError", err)
		}
		if failed.Load() != 0 {
			t.Fatalf("onAuthFailed must not fire on 500, got %d", failed.Load())
		}
		_, ref, _, _ := c.TokenPair()
		if ref != "ref-ok" {
			t.Fatalf("refresh token lost on transient 500: %q", ref)
		}
	})

	t.Run("retry stops after one attempt on repeated 401", func(t *testing.T) {
		var apiCalls, refreshCalls atomic.Int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			if r.URL.Path == "/stargate/auth/token" {
				refreshCalls.Add(1)
				_, _ = w.Write([]byte(`{"token":"still-rejected","refresh_token":"ref-2","expires_in":3600}`))
				return
			}
			apiCalls.Add(1)
			w.WriteHeader(http.StatusUnauthorized)
		}))
		defer srv.Close()

		c := NewClient(srv.URL)
		c.SetSession("old-tok", "ref-1", time.Now().Add(time.Hour), time.Now().Add(2*time.Hour))
		_, err := c.GetCurrentAccount(context.Background())
		var apiErr *APIError
		if !errors.As(err, &apiErr) || apiErr.Status != http.StatusUnauthorized {
			t.Fatalf("err = %v, want 401 APIError", err)
		}
		if apiCalls.Load() != 2 || refreshCalls.Load() != 1 {
			t.Fatalf("apiCalls=%d refreshCalls=%d, want 2 and 1", apiCalls.Load(), refreshCalls.Load())
		}
	})
}
