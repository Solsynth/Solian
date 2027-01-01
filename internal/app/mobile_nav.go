package app

import (
	"src.solsynth.dev/islandui/iuf/blueprints/iui"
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
	Animation:    ui.Animation{Duration: iui.DurationBase, Ease: iui.EaseMorph},
	Pose:         true,
	Position:     true,
	Opacity:      true,
	ExitDuration: iui.DurationFast,
	ExitEase:     iui.EaseIn,
})

// bottomNavRoute reports whether the current route is one of the bottom
// navigation's destinations.
func (a *App) bottomNavRoute() bool {
	return bottomNavRoute(a.nav.router.Path())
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
	if a.nav.router.Path() == pathChat && a.shell.chatRoomOpen != nil && a.shell.chatRoomOpen.Get() {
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
	return a.shell.bottomNavHidden != nil && a.shell.bottomNavHidden.Get() && a.bottomNavRoute()
}

// observeBottomNavScroll makes the bar slide out as a tab page scrolls down
// and return as it scrolls up, as Solian's ScrollHideBottomNav.
func (a *App) observeBottomNavScroll(st *ui.ScrollState) {
	if st == nil || a.shell.bottomNavHidden == nil {
		return
	}
	var last, acc float32
	first := true
	ui.Watch(st.Y, func(y, _ float32) {
		if !a.BottomNavHideOnScroll() {
			first = false
			last = y
			acc = 0
			a.shell.bottomNavHidden.Set(false)
			return
		}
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
			a.shell.bottomNavHidden.Set(false)
			return
		}
		if maxY := st.MaxY(); maxY <= 0 || y > maxY || y < 0 {
			return
		}
		if y <= 0 {
			acc = 0
			a.shell.bottomNavHidden.Set(false)
			return
		}
		if delta > 0 {
			if a.shell.bottomNavHidden.Peek() {
				acc = 0
				return
			}
			if acc < 0 {
				acc = 0
			}
			acc += delta
			if acc >= bottomNavHideThreshold {
				acc = 0
				a.shell.bottomNavHidden.Set(true)
			}
			return
		}
		if !a.shell.bottomNavHidden.Peek() {
			acc = 0
			return
		}
		if acc > 0 {
			acc = 0
		}
		acc += delta
		if acc <= -bottomNavHideThreshold {
			acc = 0
			a.shell.bottomNavHidden.Set(false)
		}
	})
}

// resetNavChrome clears transient navigation chrome as the route changes.
func (a *App) resetNavChrome() {
	if a.shell.bottomNavHidden != nil {
		a.shell.bottomNavHidden.Set(false)
	}
	if a.shell.chatRoomOpen != nil {
		a.shell.chatRoomOpen.Set(false)
	}
	if a.shell.menuOpen != nil {
		a.shell.menuOpen.Set(false)
	}
}

// stopSwipeDrag ends an in-progress swipe-back drag: the router slides the
// page back to rest over the page before.
func (a *App) stopSwipeDrag() {
	a.nav.swipeActive = false
	if a.nav.swipeGesture != nil {
		a.nav.swipeGesture.Cancel()
		a.nav.swipeGesture = nil
	}
}

// toggleMenu opens or closes the narrow frame's navigation drawer.
func (a *App) toggleMenu() {
	if a.shell.menuOpen != nil {
		a.shell.menuOpen.Set(!a.shell.menuOpen.Peek())
	}
}

// swipeBackTouch follows a finger landing at the leading edge, dragging the
// page right with it through the router's BackGesture, and closing it when
// let go far enough.
func (a *App) swipeBackTouch(t ui.Touch) {
	c := ui.Current()
	if c == nil || a.nav.router == nil {
		return
	}
	width := c.Size().Get().Width
	switch t.Phase {
	case ui.TouchBegan:
		if a.nav.swipeActive || !a.nav.router.CanGoBack() || width <= 0 || width >= wideBreakpoint {
			return
		}
		if t.StartX > swipeBackEdgeReach {
			return
		}
		a.nav.swipeActive = true
		a.nav.swipeID = t.ID
		a.nav.swipeWidth = width
	case ui.TouchMoved:
		if !a.nav.swipeActive || t.ID != a.nav.swipeID {
			return
		}
		dx, dy := t.X-t.StartX, t.Y-t.StartY
		adx, ady := absFloat(dx), absFloat(dy)
		if a.nav.swipeGesture == nil {
			if dx <= 0 || adx < ady {
				if ady > 12 && ady > adx {
					a.nav.swipeActive = false
				}
				return
			}
			if dx < 8 {
				return
			}
			a.nav.swipeGesture = a.nav.router.BeginBack()
		}
		if adx < ady {
			return
		}
		if a.nav.swipeGesture != nil {
			progress := dx / a.nav.swipeWidth
			if progress > 1 {
				progress = 1
			}
			a.nav.swipeGesture.Update(progress)
		}
	case ui.TouchEnded:
		if !a.nav.swipeActive || t.ID != a.nav.swipeID {
			return
		}
		a.nav.swipeActive = false
		g := a.nav.swipeGesture
		a.nav.swipeGesture = nil
		if g == nil {
			return
		}
		if t.X-t.StartX >= a.nav.swipeWidth*swipeBackFinishRatio {
			g.Finish()
		} else {
			g.Cancel()
		}
	case ui.TouchCanceled:
		if !a.nav.swipeActive || t.ID != a.nav.swipeID {
			return
		}
		a.nav.swipeActive = false
		if a.nav.swipeGesture != nil {
			a.nav.swipeGesture.Cancel()
			a.nav.swipeGesture = nil
		}
	}
}

func absFloat(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}
