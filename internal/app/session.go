package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"solian/internal/network"

	"src.solsynth.dev/islandui/iuf/ui"
)

// sessionStore owns the signed-in session: the API server, the credentials,
// the active data source, the shared query cache and the current account.
// Swapping the token or server clears the cache so another account never
// sees the previous one's data.
type sessionStore struct {
	app          *App
	server       string
	token        string
	refreshToken string
	path         string
	sourceMu     sync.RWMutex
	source       Source
	me           *ui.Signal[*network.CurrentAccount]
	queries      *appQueries
}

func newSessionStore(app *App, source Source, server string) *sessionStore {
	return &sessionStore{
		app:    app,
		server: server,
		source: source,
		me:     ui.NewSignalFunc[*network.CurrentAccount](nil, nil),
	}
}

// querySource returns the current data source for a fetch goroutine. Main
// thread reads can use s.source directly; setServer swaps it under sourceMu.
func (s *sessionStore) querySource() Source {
	s.sourceMu.RLock()
	defer s.sourceMu.RUnlock()
	return s.source
}

func (s *sessionStore) setServer(server string) {
	server = strings.TrimRight(strings.TrimSpace(server), "/")
	if server == "" {
		server = network.DefaultServer
	}
	changed := s.server != server
	s.server = server
	s.sourceMu.Lock()
	if _, isClient := s.source.(*network.Client); isClient {
		cl := network.NewClient(server)
		cl.SetToken(s.token)
		s.source = cl
	}
	s.sourceMu.Unlock()
	if changed {
		s.app.clearQueries()
	}
	if changed && s.app.realtime.ctx != nil {
		s.app.realtime.restart(s.app.realtime.ctx)
	}
}

func (s *sessionStore) applyToken(token, refreshToken string, persist bool) {
	prev := s.token
	s.token = strings.TrimSpace(token)
	s.refreshToken = strings.TrimSpace(refreshToken)
	if cl, ok := s.source.(*network.Client); ok {
		cl.SetToken(s.token)
	}
	if persist {
		s.persist()
	}
	if s.token != prev {
		s.app.clearQueries()
	}
	if s.token == "" {
		s.app.realtime.resetSeen()
		s.app.realtime.stop()
		s.app.clearNotices()
	} else if s.app.realtime.ctx != nil && s.token != prev {
		s.app.realtime.restart(s.app.realtime.ctx)
	}
}

func (s *sessionStore) enablePersistence(path string) {
	s.path = strings.TrimSpace(path)
	if s.path == "" {
		return
	}
	data, err := os.ReadFile(s.path)
	if err != nil {
		return
	}
	var sess savedSession
	if err := json.Unmarshal(data, &sess); err != nil {
		return
	}
	if sess.Server != "" && strings.TrimRight(sess.Server, "/") != s.server {
		return
	}
	if tok := strings.TrimSpace(sess.Token); tok != "" {
		s.applyToken(tok, strings.TrimSpace(sess.RefreshToken), false)
	}
}

func (s *sessionStore) persist() {
	if s.path == "" {
		return
	}
	if strings.TrimSpace(s.token) == "" {
		_ = os.Remove(s.path)
		return
	}
	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return
	}
	raw, err := json.MarshalIndent(savedSession{
		Server:       s.server,
		Token:        s.token,
		RefreshToken: s.refreshToken,
	}, "", "  ")
	if err != nil {
		return
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return
	}
	_ = os.Rename(tmp, s.path)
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

// EnableSessionPersistence loads any saved session from path and persists
// subsequent sign-in and sign-out changes there.
func (a *App) EnableSessionPersistence(path string) {
	a.session.enablePersistence(path)
}
