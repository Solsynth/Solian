package ui

import (
	"src.solsynth.dev/islandui/iuf"
	"src.solsynth.dev/islandui/iuf/blueprints/iui"
	"src.solsynth.dev/islandui/iuf/ui"
	"src.solsynth.dev/islandui/iuf/ui/markdown"
)

// shellStore owns the window-level chrome: the host window, theme state, the
// navigation drawer, the bottom bar visibility, the chat room toggle, the
// lightbox and the file picker hook. It is shared by the frame, the pages and
// the overlay windows.
type shellStore struct {
	win             *iuf.Window
	md              *markdown.Options
	chatMD          *markdown.Options
	dark            *ui.Signal[bool]
	menuOpen        *ui.Signal[bool]
	bottomNavHidden *ui.Signal[bool]
	chatRoomOpen    *ui.Signal[bool]
	lightbox        *ui.Signal[*iui.LightboxState]
	lightboxJump    *chatLightboxJump
	pickFiles       func(multiple bool, filters []iuf.FileFilter) ([]string, error)
	activeChat      *chatStore
}

func newShellStore() *shellStore {
	return &shellStore{
		menuOpen:        ui.NewSignal(false),
		bottomNavHidden: ui.NewSignal(false),
		chatRoomOpen:    ui.NewSignal(false),
		lightbox:        ui.NewSignalFunc[*iui.LightboxState](nil, nil),
	}
}
