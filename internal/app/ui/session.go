package ui

import "solian/internal/app/store"

// DefaultSessionPath returns the per-user path used to persist the active
// Solar Network session across app restarts.
func DefaultSessionPath() string { return store.DefaultSessionPath() }

// EnableSessionPersistence loads any saved session from path and persists
// subsequent sign-in and sign-out changes there.
func (a *App) EnableSessionPersistence(path string) {
	a.session.EnablePersistence(path)
}
