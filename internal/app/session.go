package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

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
	a.sessionPath = strings.TrimSpace(path)
	if a.sessionPath == "" {
		return
	}
	data, err := os.ReadFile(a.sessionPath)
	if err != nil {
		return
	}
	var sess savedSession
	if err := json.Unmarshal(data, &sess); err != nil {
		return
	}
	if sess.Server != "" && strings.TrimRight(sess.Server, "/") != a.server {
		return
	}
	if tok := strings.TrimSpace(sess.Token); tok != "" {
		a.applyToken(tok, strings.TrimSpace(sess.RefreshToken), false)
	}
}

func (a *App) persistSession() {
	if a.sessionPath == "" {
		return
	}
	if strings.TrimSpace(a.token) == "" {
		_ = os.Remove(a.sessionPath)
		return
	}
	dir := filepath.Dir(a.sessionPath)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return
	}
	raw, err := json.MarshalIndent(savedSession{
		Server:       a.server,
		Token:        a.token,
		RefreshToken: a.refreshToken,
	}, "", "  ")
	if err != nil {
		return
	}
	tmp := a.sessionPath + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return
	}
	_ = os.Rename(tmp, a.sessionPath)
}
