// Package app is the composition root for SolianNext's native UI. The UI
// itself lives in internal/app/ui and the state stores in internal/app/store.
package app

import (
	_ "golang.org/x/image/webp" // Solian's CDN serves WebP

	"solian/internal/app/ui"
)

// App is the window's model, as built by the UI package.
type App = ui.App

// NewApp wires the UI to its data source (the Solar Network client in main).
// server is the base URL used to resolve drive files and avatars.
func NewApp(source ui.Source, server string) *App {
	return ui.NewApp(source, server)
}

// DefaultPreferencesPath returns the per-user path used to persist
// preferences across app restarts.
func DefaultPreferencesPath() string { return ui.DefaultPreferencesPath() }

// DefaultSessionPath returns the per-user path used to persist the active
// Solar Network session across app restarts.
func DefaultSessionPath() string { return ui.DefaultSessionPath() }
