package store

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"solian/internal/network"
)

func TestSessionRefreshUpdatesInPlaceAndPersists(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/stargate/auth/token":
			_, _ = w.Write([]byte(`{"token":"fresh-tok","refresh_token":"ref-2","expires_in":3600,"refresh_expires_in":86400}`))
		case "/stargate/accounts/me":
			if r.Header.Get("Authorization") != "Bearer fresh-tok" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			_, _ = w.Write([]byte(`{"id":"u1","name":"icat"}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	var clears, resets, restarts, refreshed atomic.Int32
	cl := network.NewClient(srv.URL)
	sess := NewSession(cl, srv.URL, SessionHooks{
		ClearQueries:    func() { clears.Add(1) },
		ResetChat:       func() { resets.Add(1) },
		RealtimeRunning: func() bool { return true },
		RestartRealtime: func() { restarts.Add(1) },
		TokensRefreshed: func() { refreshed.Add(1) },
	})
	path := filepath.Join(t.TempDir(), "session.json")
	sess.EnablePersistence(path)
	sess.ApplySession("old-tok", "ref-1", time.Now().Add(time.Hour), time.Now().Add(2*time.Hour), true)

	// Reset counters after initial sign-in.
	clears.Store(0)
	resets.Store(0)
	restarts.Store(0)

	if _, err := cl.GetCurrentAccount(context.Background()); err != nil {
		t.Fatalf("GetCurrentAccount: %v", err)
	}
	if got := sess.CurrentToken(); got != "fresh-tok" {
		t.Fatalf("CurrentToken = %q, want fresh-tok", got)
	}
	if got := sess.CurrentRefreshToken(); got != "ref-2" {
		t.Fatalf("CurrentRefreshToken = %q, want ref-2", got)
	}
	if clears.Load() != 0 || resets.Load() != 0 || restarts.Load() != 0 {
		t.Fatalf("in-place refresh must not reset app state: clears=%d resets=%d restarts=%d",
			clears.Load(), resets.Load(), restarts.Load())
	}
	if refreshed.Load() != 1 {
		t.Fatalf("TokensRefreshed = %d, want 1", refreshed.Load())
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read persisted session: %v", err)
	}
	var saved savedSession
	if err := json.Unmarshal(raw, &saved); err != nil {
		t.Fatalf("decode persisted session: %v", err)
	}
	if saved.Token != "fresh-tok" || saved.RefreshToken != "ref-2" || saved.ExpiresAt.IsZero() || saved.RefreshExpiresAt.IsZero() {
		t.Fatalf("unexpected persisted session: %+v", saved)
	}
}
