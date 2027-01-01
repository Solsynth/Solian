package app

import (
	"math"
	"slices"
	"time"

	"src.solsynth.dev/islandui/iuf"
	"src.solsynth.dev/islandui/iuf/screen"
	"src.solsynth.dev/islandui/iuf/ui"
)

// overlayAnchor is the edge of the primary display's work area an overlay
// window pins to.
type overlayAnchor int

const (
	overlayAnchorTop overlayAnchor = iota
	overlayAnchorBottom
)

// overlayWindowOptions describes one overlay window: a frameless,
// transparent window floating above other apps that shows a piece of the
// app's chrome, as Solian's task and notification overlay windows do
// (task_overlay_window.dart, notification_overlay_window.dart).
type overlayWindowOptions struct {
	Title   string
	Width   int
	Height  int
	Anchor  overlayAnchor
	Margin  int
	Showing *ui.Signal[bool] // true while the window shows
	Content func(*overlayWindow)
}

// overlayWindow is an overlay window the app owns. It shows through its
// opacity and lets the mouse through outside what its content marks to take
// it, so it can appear and disappear without ever focusing or stealing a
// click, as Solian's overlay windows do.
type overlayWindow struct {
	app     *App
	win     *iuf.Window
	opts    overlayWindowOptions
	showing *ui.Signal[bool]

	hideTimer   *time.Timer
	hidePending bool
	offDisplays func()
}

// newOverlayWindow creates a hidden, click-through overlay window where the
// platform opens extra windows, and returns nil where it opens none (phones,
// browsers, tests).
func (a *App) newOverlayWindow(opts overlayWindowOptions) *overlayWindow {
	if !overlayWindowsSupported || !iuf.App.IsReady() {
		return nil
	}
	if opts.Showing == nil {
		opts.Showing = ui.NewSignal(false)
	}
	ow := &overlayWindow{app: a, opts: opts, showing: opts.Showing}
	ow.win = iuf.NewWindow(iuf.WindowOptions{
		Title:             opts.Title,
		Width:             opts.Width,
		Height:            opts.Height,
		Frameless:         true,
		Transparent:       true,
		DisableShadow:     true,
		DisableFocus:      true,
		Panel:             true,
		IgnoreMouseEvents: true,
		Content:           ui.View(func() { opts.Content(ow) }),
	})
	ow.win.SetOpacity(0)
	ow.win.SetInputRegion([]iuf.Rectangle{})
	ow.reposition()
	ow.offDisplays = screen.Screen.OnDisplaysChanged(ow.reposition)
	return ow
}

// reposition puts the window at its anchor edge, centered on the primary
// display's work area, as Solian's _positionWindow does.
func (ow *overlayWindow) reposition() {
	if ow.win == nil {
		return
	}
	d := screen.Screen.PrimaryDisplay()
	if d.WorkArea.Width <= 0 {
		return
	}
	x := d.WorkArea.X + (d.WorkArea.Width-ow.opts.Width)/2
	y := d.WorkArea.Y + ow.opts.Margin
	if ow.opts.Anchor == overlayAnchorBottom {
		y = d.WorkArea.Y + d.WorkArea.Height - ow.opts.Height - ow.opts.Margin
	}
	ow.win.SetPosition(x, y)
}

// show makes the window visible and interactive on its content's region,
// cancelling a pending hide, as Solian's _applyVisibility(true) does.
func (ow *overlayWindow) show() {
	if ow.win == nil {
		return
	}
	ow.cancelHide()
	if !ow.showing.Peek() {
		ow.showing.Set(true)
	}
	// IgnoreMouseEvents hands the mouse back to the input region.
	ow.win.SetIgnoreMouseEvents(false)
	ow.win.SetOpacity(1)
	if !ow.win.IsVisible() {
		ow.win.ShowInactive()
	}
}

// hide makes the window invisible and click-through, keeping it alive so the
// next show costs no window creation.
func (ow *overlayWindow) hide() {
	if ow.win == nil {
		return
	}
	ow.win.SetIgnoreMouseEvents(true)
	ow.win.SetOpacity(0)
	if ow.showing.Peek() {
		ow.showing.Set(false)
	}
}

// hideAfter hides the window after d, unless show comes first: the lane may
// be closing inside the still-visible window.
func (ow *overlayWindow) hideAfter(d time.Duration) {
	if ow.win == nil || !ow.showing.Peek() {
		return
	}
	if ow.hidePending {
		return
	}
	ow.hidePending = true
	ow.hideTimer = time.AfterFunc(d, func() {
		ow.hideTimer = nil
		ow.hidePending = false
		ow.hide()
	})
}

// cancelHide stops a pending hide.
func (ow *overlayWindow) cancelHide() {
	if ow.hideTimer != nil {
		ow.hideTimer.Stop()
		ow.hideTimer = nil
	}
	ow.hidePending = false
}

// close closes the window for good.
func (ow *overlayWindow) close() {
	if ow == nil {
		return
	}
	ow.cancelHide()
	if ow.offDisplays != nil {
		ow.offDisplays()
		ow.offDisplays = nil
	}
	if ow.win != nil {
		ow.win.Close()
		ow.win = nil
	}
}

// overlayHitArea keeps the window's input region at the bounds of the
// elements that take the pointer, as Solian's OverlayHitTestRegistry and
// DesktopOverlayPassthroughController do: clicks everywhere else in the
// window pass through to what is behind it.
type overlayHitArea struct {
	ow   *overlayWindow
	rect []iuf.Rectangle
	set  bool
}

// update sets the region to rects (window DIPs), padded 2 DIPs for a
// forgiving hit edge, calling the platform only when it changed.
func (h *overlayHitArea) update(rects ...ui.Rect) {
	if h == nil || h.ow == nil || h.ow.win == nil {
		return
	}
	out := make([]iuf.Rectangle, 0, len(rects))
	for _, r := range rects {
		if r.W <= 0 || r.H <= 0 {
			continue
		}
		x := int(math.Floor(float64(r.X))) - 2
		y := int(math.Floor(float64(r.Y))) - 2
		out = append(out, iuf.Rectangle{
			X: x, Y: y,
			Width:  int(math.Ceil(float64(r.X+r.W))) - x + 2,
			Height: int(math.Ceil(float64(r.Y+r.H))) - y + 2,
		})
	}
	if h.set && slices.Equal(out, h.rect) {
		return
	}
	h.set = true
	h.rect = out
	h.ow.win.SetInputRegion(out)
}
