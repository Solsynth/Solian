package app

import (
	"src.solsynth.dev/islandui/iuf/blueprints/iui"
	"src.solsynth.dev/islandui/iuf/ui"
)

// snackbarDuration is how long a snackbar stays, the 1.5 s Solian's shows.
const snackbarDuration = iui.SnackbarDuration

// showSnackbar shows a Solian-style snackbar for message.
func showSnackbar(c *ui.Context, message string) {
	c.AddToast(ui.Toast{ID: message, Title: message, Timeout: snackbarDuration})
}

// snackbar installs IslandUI's floating snackbar look and show/hide motion
// for the window's toasts.
func (a *App) snackbar() {
	iui.Snackbar()
}
