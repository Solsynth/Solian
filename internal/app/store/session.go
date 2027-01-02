package store

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"solian/internal/network"

	"src.solsynth.dev/islandui/iuf/ui"
)

// SessionHooks lets the session notify the rest of the app when the server or
// token changes, without making the store depend on the UI package.
type SessionHooks struct {
	ClearQueries      func()
	ResetChat         func()
	ClearNotices      func()
	RealtimeRunning   func() bool
	RestartRealtime   func()
	StopRealtime      func()
	ResetRealtimeSeen func()
	TokensRefreshed   func()
	AuthFailed        func()
}

// Session owns the signed-in session: the API server, the credentials, the
// active data source and the current account. Swapping the token or server
// clears shared state so another account never sees the previous one's data.
// Background token refreshes update credentials in place without clearing UI
// caches or restarting the chat store.
type Session struct {
	hooks SessionHooks

	credMu           sync.RWMutex
	Server           string
	Token            string
	RefreshToken     string
	TokenExpiresAt   time.Time
	RefreshExpiresAt time.Time
	Path             string
	sourceMu         sync.RWMutex
	Source           Source
	Me               *ui.Signal[*network.CurrentAccount]
}

// NewSession builds a session against source and server, with hooks wiring
// the other stores it needs to reset when credentials change.
func NewSession(source Source, server string, hooks SessionHooks) *Session {
	s := &Session{
		hooks:  hooks,
		Server: server,
		Source: source,
		Me:     ui.NewSignalFunc[*network.CurrentAccount](nil, nil),
	}
	if cl, ok := source.(*network.Client); ok {
		s.bindClient(cl, server)
	}
	return s
}

func (s *Session) bindClient(cl *network.Client, clientServer string) {
	clientServer = strings.TrimRight(strings.TrimSpace(clientServer), "/")
	cl.SetRefreshCallbacks(
		func(token, refreshToken string, expiresAt, refreshExpiresAt time.Time) {
			s.handleTokenRefresh(clientServer, token, refreshToken, expiresAt, refreshExpiresAt)
		},
		func() {
			s.handleAuthFailed(clientServer)
		},
	)
}

func (s *Session) handleTokenRefresh(clientServer, token, refreshToken string, expiresAt, refreshExpiresAt time.Time) {
	s.credMu.Lock()
	if strings.TrimRight(strings.TrimSpace(s.Server), "/") != clientServer || strings.TrimSpace(s.Token) == "" {
		s.credMu.Unlock()
		return
	}
	s.Token = strings.TrimSpace(token)
	s.RefreshToken = strings.TrimSpace(refreshToken)
	s.TokenExpiresAt = expiresAt
	s.RefreshExpiresAt = refreshExpiresAt
	s.persistLocked()
	s.credMu.Unlock()

	if s.hooks.TokensRefreshed != nil {
		s.hooks.TokensRefreshed()
	}
}

func (s *Session) handleAuthFailed(clientServer string) {
	s.credMu.RLock()
	active := strings.TrimRight(strings.TrimSpace(s.Server), "/") == clientServer && strings.TrimSpace(s.Token) != ""
	s.credMu.RUnlock()
	if !active {
		return
	}
	if s.hooks.AuthFailed != nil {
		s.hooks.AuthFailed()
		return
	}
	s.ApplySession("", "", time.Time{}, time.Time{}, true)
}

// CurrentToken returns the active bearer token safely from any goroutine.
func (s *Session) CurrentToken() string {
	s.credMu.RLock()
	defer s.credMu.RUnlock()
	return strings.TrimSpace(s.Token)
}

// CurrentRefreshToken returns the active refresh token safely from any goroutine.
func (s *Session) CurrentRefreshToken() string {
	s.credMu.RLock()
	defer s.credMu.RUnlock()
	return strings.TrimSpace(s.RefreshToken)
}

// QuerySource returns the current data source for a fetch goroutine. Main
// thread reads can use s.Source directly; SetServer swaps it under sourceMu.
func (s *Session) QuerySource() Source {
	s.sourceMu.RLock()
	defer s.sourceMu.RUnlock()
	return s.Source
}

// SetServer switches the API server and resets state tied to the old one.
func (s *Session) SetServer(server string) {
	server = strings.TrimRight(strings.TrimSpace(server), "/")
	if server == "" {
		server = network.DefaultServer
	}
	s.credMu.Lock()
	changed := s.Server != server
	s.Server = server
	tok, ref, exp, refExp := s.Token, s.RefreshToken, s.TokenExpiresAt, s.RefreshExpiresAt
	s.credMu.Unlock()
	s.sourceMu.Lock()
	if _, isClient := s.Source.(*network.Client); isClient {
		cl := network.NewClient(server)
		cl.SetSession(tok, ref, exp, refExp)
		s.bindClient(cl, server)
		s.Source = cl
	}
	s.sourceMu.Unlock()
	if changed && s.hooks.ClearQueries != nil {
		s.hooks.ClearQueries()
	}
	if changed && s.hooks.ResetChat != nil {
		s.hooks.ResetChat()
	}
	if changed && s.hooks.RealtimeRunning != nil && s.hooks.RealtimeRunning() && s.hooks.RestartRealtime != nil {
		s.hooks.RestartRealtime()
	}
}

// ApplyToken updates the session credentials and resets cached data when the
// token changed. Zero expiry metadata falls back to JWT exp claims.
func (s *Session) ApplyToken(token, refreshToken string, persist bool) {
	s.ApplySession(token, refreshToken, time.Time{}, time.Time{}, persist)
}

// ApplySession updates the session credentials and expiry metadata, resetting
// cached data when the access token changed (sign-in, account switch, sign-out).
func (s *Session) ApplySession(token, refreshToken string, expiresAt, refreshExpiresAt time.Time, persist bool) {
	token = strings.TrimSpace(token)
	refreshToken = strings.TrimSpace(refreshToken)
	if token != "" && expiresAt.IsZero() {
		if t, ok := network.DecodeJWTExpiry(token); ok {
			expiresAt = t
		}
	}
	if refreshToken != "" && refreshExpiresAt.IsZero() {
		if t, ok := network.DecodeJWTExpiry(refreshToken); ok {
			refreshExpiresAt = t
		}
	}
	if token == "" {
		refreshToken = ""
		expiresAt = time.Time{}
		refreshExpiresAt = time.Time{}
	}

	s.credMu.Lock()
	prev := s.Token
	s.Token = token
	s.RefreshToken = refreshToken
	s.TokenExpiresAt = expiresAt
	s.RefreshExpiresAt = refreshExpiresAt
	if persist {
		s.persistLocked()
	}
	s.credMu.Unlock()

	s.sourceMu.RLock()
	cl, ok := s.Source.(*network.Client)
	s.sourceMu.RUnlock()
	if ok {
		cl.SetSession(token, refreshToken, expiresAt, refreshExpiresAt)
	}
	if token != prev && s.hooks.ClearQueries != nil {
		s.hooks.ClearQueries()
	}
	if token != prev && prev != "" && s.hooks.ResetChat != nil {
		s.hooks.ResetChat()
	}
	if token == "" {
		if s.hooks.ResetRealtimeSeen != nil {
			s.hooks.ResetRealtimeSeen()
		}
		if s.hooks.StopRealtime != nil {
			s.hooks.StopRealtime()
		}
		if s.hooks.ClearNotices != nil {
			s.hooks.ClearNotices()
		}
	} else if token != prev && s.hooks.RealtimeRunning != nil && s.hooks.RealtimeRunning() && s.hooks.RestartRealtime != nil {
		s.hooks.RestartRealtime()
	}
}

// EnablePersistence loads any saved session from path and persists later
// credential changes there.
func (s *Session) EnablePersistence(path string) {
	s.credMu.Lock()
	s.Path = strings.TrimSpace(path)
	p := s.Path
	server := s.Server
	s.credMu.Unlock()
	if p == "" {
		return
	}
	data, err := os.ReadFile(p)
	if err != nil {
		return
	}
	var sess savedSession
	if err := json.Unmarshal(data, &sess); err != nil {
		return
	}
	if sess.Server != "" && strings.TrimRight(sess.Server, "/") != server {
		return
	}
	if tok := strings.TrimSpace(sess.Token); tok != "" {
		s.ApplySession(tok, strings.TrimSpace(sess.RefreshToken), sess.ExpiresAt, sess.RefreshExpiresAt, false)
	}
}

// Persist writes the active session beside the preferences, or removes the
// saved file once signed out.
func (s *Session) Persist() {
	s.credMu.Lock()
	defer s.credMu.Unlock()
	s.persistLocked()
}

func (s *Session) persistLocked() {
	if s.Path == "" {
		return
	}
	if strings.TrimSpace(s.Token) == "" {
		_ = os.Remove(s.Path)
		return
	}
	dir := filepath.Dir(s.Path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return
	}
	raw, err := json.MarshalIndent(savedSession{
		Server:           s.Server,
		Token:            s.Token,
		RefreshToken:     s.RefreshToken,
		ExpiresAt:        s.TokenExpiresAt,
		RefreshExpiresAt: s.RefreshExpiresAt,
	}, "", "  ")
	if err != nil {
		return
	}
	tmp := s.Path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return
	}
	_ = os.Rename(tmp, s.Path)
}

type savedSession struct {
	Server           string    `json:"server,omitempty"`
	Token            string    `json:"token,omitempty"`
	RefreshToken     string    `json:"refresh_token,omitempty"`
	ExpiresAt        time.Time `json:"expires_at,omitempty"`
	RefreshExpiresAt time.Time `json:"refresh_expires_at,omitempty"`
}

// DefaultSessionPath returns the per-user path used to persist the active
// Solar Network session across app restarts.
func DefaultSessionPath() string {
	dir, err := os.UserConfigDir()
	if err != nil || strings.TrimSpace(dir) == "" {
		return ""
	}
	return filepath.Join(dir, "SolianNext", "session.json")
}
