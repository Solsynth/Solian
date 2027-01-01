package network

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestClientActivationProgressRecheckAndInvite(t *testing.T) {
	var bodies []string
	var paths []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		bodies = append(bodies, string(raw))
		paths = append(paths, r.Method+" "+r.URL.Path)
		if got := r.Header.Get("Authorization"); got != "Bearer tok" {
			t.Errorf("%s %s auth = %q, want Bearer tok", r.Method, r.URL.Path, got)
		}
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/stargate/accounts/me/activation/progress":
			fmt.Fprint(w, `{"is_activated":false,"tests_enabled":true,"tests_bypassed":false,"require_verified_contact":true,"has_verified_contact":false,"required_requirement_count":2,"completed_requirement_count":1,"tests":[{"key":"entry","title":"Platform entry","available":true,"passed":false,"max_attempts":2,"used_attempt_count":1},{"key":"open","title":"Open exam","available":true,"passed":true,"used_attempt_count":0}]}`)
		case r.Method == http.MethodPost && r.URL.Path == "/stargate/tests/activation/recheck":
			w.WriteHeader(http.StatusOK)
		case r.Method == http.MethodPost && r.URL.Path == "/stargate/affiliations/registration-invites/consume":
			fmt.Fprint(w, `{"consumed":true,"skips_tests":true,"is_activated":false,"tests_bypassed":true}`)
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	c := NewClient(srv.URL)
	c.SetToken("tok")
	ctx := context.Background()

	p, err := c.GetActivationProgress(ctx)
	if err != nil {
		t.Fatalf("GetActivationProgress: %v", err)
	}
	if !p.TestsEnabled || p.IsActivated || p.TestsBypassed || !p.RequireVerifiedContact || p.HasVerifiedContact ||
		p.RequiredRequirementCount != 2 || p.CompletedRequirementCount != 1 || len(p.Tests) != 2 {
		t.Fatalf("GetActivationProgress = %+v", p)
	}
	entry := p.Tests[0]
	if entry.Key != "entry" || entry.Title != "Platform entry" || !entry.Available || entry.Passed ||
		entry.MaxAttempts == nil || *entry.MaxAttempts != 2 || entry.UsedAttemptCount != 1 {
		t.Fatalf("entry test = %+v", entry)
	}
	open := p.Tests[1]
	if open.Key != "open" || !open.Passed || open.MaxAttempts != nil || open.UsedAttemptCount != 0 {
		t.Fatalf("open test = %+v", open)
	}

	if err := c.RecheckActivation(ctx); err != nil {
		t.Fatalf("RecheckActivation: %v", err)
	}
	if err := c.ConsumeRegistrationInvite(ctx, "INVITE2027"); err != nil {
		t.Fatalf("ConsumeRegistrationInvite: %v", err)
	}
	if len(paths) != 3 || paths[1] != "POST /stargate/tests/activation/recheck" ||
		paths[2] != "POST /stargate/affiliations/registration-invites/consume" {
		t.Fatalf("paths = %q", paths)
	}
	if len(bodies) != 3 || bodies[1] != "" || bodies[2] != `{"spell":"INVITE2027"}` {
		t.Fatalf("bodies = %q", bodies)
	}
}

func TestClientConsumeRegistrationInviteError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/stargate/affiliations/registration-invites/consume" {
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		fmt.Fprint(w, `{"code":"PASSPORT_AFFILIATION_INVITE_INVALID","message":"The registration invitation is invalid, expired, or has no remaining uses."}`)
	}))
	defer srv.Close()
	c := NewClient(srv.URL)
	c.SetToken("tok")
	err := c.ConsumeRegistrationInvite(context.Background(), "BAD")
	apiErr, ok := err.(*APIError)
	if !ok {
		t.Fatalf("error = %#v, want *APIError", err)
	}
	if apiErr.Status != http.StatusBadRequest || apiErr.Code != "PASSPORT_AFFILIATION_INVITE_INVALID" ||
		apiErr.Message == "" {
		t.Fatalf("APIError = %+v", apiErr)
	}
}
