package app

import (
	"time"

	"src.solsynth.dev/islandui/iuf/ui"
)

const (
	// bottomNavHeight and bottomNavGutter match iui.BottomNav's floating
	// capsule and its gap from the bottom edge.
	bottomNavHeight = 56
	bottomNavGutter = 12
	// bottomNavHideThreshold is how far the page must scroll one way before
	// the bar follows it, as Solian's ScrollHideBottomNav (8 DIPs).
	bottomNavHideThreshold = 8

	// swipeBackEdgeReach is how close to the leading edge a finger lands for
	// iOS's back swipe, as IUF's Router uses.
	swipeBackEdgeReach = 24
	// swipeBackFinishRatio is how far across the page a back swipe goes
	// before lifting closes it.
	swipeBackFinishRatio = 0.35
)

// navMotion animates the floating navigation chrome as it leaves and returns
// with the page's scroll.
var navMotion = ui.Animate(&ui.Transition{
	Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseOutCubic},
	Pose:      true,
	Position:  true,
	Opacity:   true,
})

// bottomNavRoute reports whether the current route is one of the bottom
// navigation's destinations.
func (a *App) bottomNavRoute() bool {
	switch a.currentRoute().kind {
	case routeDashboard, routeExplore, routeChat, routeAccountHub:
		return true
	}
	return false
}

// bottomNavVisible reports whether the narrow frame's floating bottom
// navigation shows on the current page: only on tab roots, never in a chat
// room (matching Solian's ConditionalBottomNav routes).
func (a *App) bottomNavVisible(c *ui.Context) bool {
	if c == nil || c.Size().Get().Width >= wideBreakpoint {
		return false
	}
	if !a.bottomNavRoute() {
		return false
	}
	if a.currentRoute().kind == routeChat && a.chatRoomOpen != nil && a.chatRoomOpen.Get() {
		return false
	}
	return true
}

// bottomNavClearance is the room a scrolling page leaves below its content
// for the floating bar. IUF keeps the end of the content clear of the bottom
// inset already, so this is only the bar and its gutter.
func (a *App) bottomNavClearance(c *ui.Context) float32 {
	if !a.bottomNavVisible(c) {
		return 0
	}
	return bottomNavHeight + bottomNavGutter
}

// bottomNavRetracted reports whether the bar is slid away while scrolling.
func (a *App) bottomNavRetracted() bool {
	return a.bottomNavHidden != nil && a.bottomNavHidden.Get() && a.bottomNavRoute()
}

// observeBottomNavScroll makes the bar slide out as a tab page scrolls down
// and return as it scrolls up, as Solian's ScrollHideBottomNav.
func (a *App) observeBottomNavScroll(st *ui.ScrollState) {
	if st == nil || a.bottomNavHidden == nil {
		return
	}
	var last, acc float32
	first := true
	ui.Watch(st.Y, func(y, _ float32) {
		if first {
			first = false
			last = y
			return
		}
		delta := y - last
		last = y
		if delta == 0 {
			return
		}
		c := ui.Current()
		if c == nil || !a.bottomNavVisible(c) {
			acc = 0
			a.bottomNavHidden.Set(false)
			return
		}
		if maxY := st.MaxY(); maxY <= 0 || y > maxY || y < 0 {
			return
		}
		if y <= 0 {
			acc = 0
			a.bottomNavHidden.Set(false)
			return
		}
		if delta > 0 {
			if a.bottomNavHidden.Peek() {
				acc = 0
				return
			}
			if acc < 0 {
				acc = 0
			}
			acc += delta
			if acc >= bottomNavHideThreshold {
				acc = 0
				a.bottomNavHidden.Set(true)
			}
			return
		}
		if !a.bottomNavHidden.Peek() {
			acc = 0
			return
		}
		if acc > 0 {
			acc = 0
		}
		acc += delta
		if acc <= -bottomNavHideThreshold {
			acc = 0
			a.bottomNavHidden.Set(false)
		}
	})
}

// resetNavChrome clears transient navigation chrome as the route changes.
func (a *App) resetNavChrome() {
	if a.bottomNavHidden != nil {
		a.bottomNavHidden.Set(false)
	}
	if a.chatRoomOpen != nil {
		a.chatRoomOpen.Set(false)
	}
	if a.menuOpen != nil {
		a.menuOpen.Set(false)
	}
}

// stopSwipeDrag ends an in-progress swipe-back drag without clearing the
// page's offset: a closing page keeps it as the start of its exit.
func (a *App) stopSwipeDrag() {
	a.swipeBackActive = false
	if a.swipeBackDrag != nil {
		a.swipeBackDrag.Set(false)
	}
}

// resetSwipeBack puts the next page at rest before it enters.
func (a *App) resetSwipeBack() {
	a.stopSwipeDrag()
	if a.swipeBackX != nil {
		a.swipeBackX.Set(0)
	}
}

// toggleMenu opens or closes the narrow frame's navigation drawer.
func (a *App) toggleMenu() {
	if a.menuOpen != nil {
		a.menuOpen.Set(!a.menuOpen.Peek())
	}
}

// swipeBackTouch follows a finger landing at the leading edge, dragging the
// page right with it, and closing it when let go far enough.
func (a *App) swipeBackTouch(t ui.Touch) {
	c := ui.Current()
	if c == nil || a.swipeBackX == nil || a.swipeBackDrag == nil {
		return
	}
	width := c.Size().Get().Width
	switch t.Phase {
	case ui.TouchBegan:
		if a.swipeBackActive || len(a.routes.Peek()) <= 1 || width <= 0 || width >= wideBreakpoint {
			return
		}
		if t.StartX > swipeBackEdgeReach {
			return
		}
		a.swipeBackActive = true
		a.swipeBackID = t.ID
		a.swipeBackX.Set(0)
	case ui.TouchMoved:
		if !a.swipeBackActive || t.ID != a.swipeBackID {
			return
		}
		dx, dy := t.X-t.StartX, t.Y-t.StartY
		adx, ady := absFloat(dx), absFloat(dy)
		if dx <= 0 || adx < ady {
			if ady > 12 && ady > adx {
				a.swipeBackActive = false
				a.swipeBackDrag.Set(false)
				a.swipeBackX.Set(0)
			}
			return
		}
		if !a.swipeBackDrag.Peek() {
			if dx < 8 {
				return
			}
			a.swipeBackDrag.Set(true)
		}
		if dx > width {
			dx = width
		}
		a.swipeBackX.Set(dx)
	case ui.TouchEnded:
		if !a.swipeBackActive || t.ID != a.swipeBackID {
			return
		}
		a.swipeBackActive = false
		if !a.swipeBackDrag.Peek() {
			a.swipeBackX.Set(0)
			return
		}
		dx := a.swipeBackX.Peek()
		a.swipeBackDrag.Set(false)
		if dx >= width*swipeBackFinishRatio {
			a.popRoute()
		} else {
			a.swipeBackX.Set(0)
		}
	case ui.TouchCanceled:
		if !a.swipeBackActive || t.ID != a.swipeBackID {
			return
		}
		a.swipeBackActive = false
		a.swipeBackDrag.Set(false)
		a.swipeBackX.Set(0)
	}
}

func absFloat(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}
