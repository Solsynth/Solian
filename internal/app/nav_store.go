package app

import (
	"solian/internal/network"

	"src.solsynth.dev/islandui/iuf/ui"
)

// navStore owns the router and the navigation chrome that moves with it: the
// Explore detail pane and the swipe-back drag state.
type navStore struct {
	router       *ui.Router
	panePost     *ui.Signal[*network.Post]
	swipeActive  bool
	swipeID      uint64
	swipeWidth   float32
	swipeGesture *ui.BackGesture
}

func newNavStore() *navStore {
	// Subpages slide a short way in from the right as they fade, as Solian's
	// route pages do. The app's own touch gesture takes the page back through
	// BackGesture, so the router's built-in edge swipe stays off to keep one
	// gesture in charge.
	router := ui.NewRouter(pathExplore)
	router.Transition = ui.PageSlideFade
	router.DisableEdgeSwipe = true
	return &navStore{
		router:   router,
		panePost: ui.NewSignalFunc[*network.Post](nil, nil),
	}
}
