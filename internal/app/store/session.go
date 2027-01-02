package store

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"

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
}

// Session owns the signed-in session: the API server, the credentials, the
// active data source and the current account. Swapping the token or server
// clears shared state so another account never sees the previous one's data.
type Session struct {
	hooks SessionHooks

	Server       string
	Token        string
	RefreshToken string
	Path         string
	sourceMu     sync.RWMutex
	Source       Source
	Me           *ui.Signal[*network.CurrentAccount]
}

// NewSession builds a session against source and server, with hooks wiring
// the other stores it needs to reset when credentials change.
func NewSession(source Source, server string, hooks SessionHooks) *Session {
	return &Session{
		hooks:  hooks,
		Server: server,
		Source: source,
		Me:     ui.NewSignalFunc[*network.CurrentAccount](nil, nil),
	}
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
	changed := s.Server != server
	s.Server = server
	s.sourceMu.Lock()
	if _, isClient := s.Source.(*network.Client); isClient {
		cl := network.NewClient(server)
		cl.SetToken(s.Token)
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
// token changed.
func (s *Session) ApplyToken(token, refreshToken string, persist bool) {
	prev := s.Token
	s.Token = strings.TrimSpace(token)
	s.RefreshToken = strings.TrimSpace(refreshToken)
	if cl, ok := s.Source.(*network.Client); ok {
		cl.SetToken(s.Token)
	}
	if persist {
		s.Persist()
	}
	if s.Token != prev && s.hooks.ClearQueries != nil {
		s.hooks.ClearQueries()
	}
	if s.Token != prev && prev != "" && s.hooks.ResetChat != nil {
		s.hooks.ResetChat()
	}
	if s.Token == "" {
		if s.hooks.ResetRealtimeSeen != nil {
			s.hooks.ResetRealtimeSeen()
		}
		if s.hooks.StopRealtime != nil {
			s.hooks.StopRealtime()
		}
		if s.hooks.ClearNotices != nil {
			s.hooks.ClearNotices()
		}
	} else if s.Token != prev && s.hooks.RealtimeRunning != nil && s.hooks.RealtimeRunning() && s.hooks.RestartRealtime != nil {
		s.hooks.RestartRealtime()
	}
}

// EnablePersistence loads any saved session from path and persists later
// credential changes there.
func (s *Session) EnablePersistence(path string) {
	s.Path = strings.TrimSpace(path)
	if s.Path == "" {
		return
	}
	data, err := os.ReadFile(s.Path)
	if err != nil {
		return
	}
	var sess savedSession
	if err := json.Unmarshal(data, &sess); err != nil {
		return
	}
	if sess.Server != "" && strings.TrimRight(sess.Server, "/") != s.Server {
		return
	}
	if tok := strings.TrimSpace(sess.Token); tok != "" {
		s.ApplyToken(tok, strings.TrimSpace(sess.RefreshToken), false)
	}
}

// Persist writes the active session beside the preferences, or removes the
// saved file once signed out.
func (s *Session) Persist() {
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
		Server:       s.Server,
		Token:        s.Token,
		RefreshToken: s.RefreshToken,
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
	Server       string `json:"server,omitempty"`
	Token        string `json:"token,omitempty"`
	RefreshToken string `json:"refresh_token,omitempty"`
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
