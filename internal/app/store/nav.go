package store

import (
	"solian/internal/network"

	"src.solsynth.dev/islandui/iuf/ui"
)

// NavStore owns the router and the navigation chrome that moves with it: the
// Explore detail pane and the swipe-back drag state.
type NavStore struct {
	Router       *ui.Router
	PanePost     *ui.Signal[*network.Post]
	SwipeActive  bool
	SwipeID      uint64
	SwipeWidth   float32
	SwipeGesture *ui.BackGesture
}

// NewNavStore builds the router starting at initialPath. Subpages slide a
// short way in from the right as they fade, as Solian's route pages do. The
// app's own touch gesture takes the page back through BackGesture, so the
// router's built-in edge swipe stays off to keep one gesture in charge.
func NewNavStore(initialPath string) *NavStore {
	router := ui.NewRouter(initialPath)
	router.Transition = ui.PageSlideFade
	router.DisableEdgeSwipe = true
	return &NavStore{
		Router:   router,
		PanePost: ui.NewSignalFunc[*network.Post](nil, nil),
	}
}
