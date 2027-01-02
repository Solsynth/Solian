package ui

import (
	"src.solsynth.dev/islandui/iuf/blueprints/iui"
	s "src.solsynth.dev/islandui/iuf/style"
	"src.solsynth.dev/islandui/iuf/ui"
)

// Surface opacity while the custom background image is shown. Frame paints
// the picture at 20% over the page surface, so base plates keep most of their
// tone while letting the wallpaper read through behind chat and split panes.
const (
	glassBase100Alpha float32 = 0.58
	glassBase200Alpha float32 = 0.52
	glassCanvasAlpha  float32 = 0.42
)

// backgroundShown reports whether a custom background picture is painted
// behind the app's pages.
func (a *App) backgroundShown() bool {
	if a.background == nil || a.prefs == nil {
		return false
	}
	return a.background.backdrop(a.prefs.Get().ShowBackgroundImage) != nil
}

// glassColor returns color at alpha while the background image is shown and
// opaque otherwise.
func (a *App) glassColor(color s.Color, alpha float32) s.Color {
	if !a.backgroundShown() {
		return color
	}
	return color.Alpha(alpha)
}

// glassBackground makes a reactive Background color that follows the
// background image being picked, toggled or cleared.
func (a *App) glassBackground(color s.Color, alpha float32) func() s.Color {
	return func() s.Color { return a.glassColor(color, alpha) }
}

// glassBase100 and friends are the translucent base surfaces used by chat and
// split-pane shells over the custom background image.
func (a *App) glassBase100() func() s.Color {
	return a.glassBackground(iui.Base100, glassBase100Alpha)
}

func (a *App) glassBase200() func() s.Color {
	return a.glassBackground(iui.Base200, glassBase200Alpha)
}

func (a *App) glassCanvas() func() s.Color {
	return a.glassBackground(iui.ChatCanvasBg, glassCanvasAlpha)
}

// glassCanvasIf returns the translucent canvas tone while wide is true and a
// transparent overlay otherwise, for nested route pages in split shells.
func (a *App) glassCanvasIf(wide func() bool) func() s.Color {
	return func() s.Color {
		if !wide() {
			return s.Transparent
		}
		return a.glassColor(iui.ChatCanvasBg, glassCanvasAlpha)
	}
}

// pageBackdrop wraps a router page in its own copy of the page surface and
// custom background image. An opaque copy per page keeps the outgoing page
// from showing through translucent surfaces during a router transition.
// overlay, when non-nil, adds the translucent panes painted over that
// backdrop (the chat or split-shell canvas).
func (a *App) pageBackdrop(overlay func() s.Color, content func()) {
	host := ui.Box().Style(s.Of(
		s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0),
		s.Background(iui.Base100),
	))
	host.Children(func() {
		if a.background != nil {
			back := ui.Box().Style(s.Of(
				s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Bottom(0),
			)).IgnoreInput(true).AccessHidden(true)
			back.Children(func() {
				ui.Image(func() ui.ImageSource {
					return a.background.backdrop(a.prefs.Get().ShowBackgroundImage)
				}).Fit(ui.Cover).
					Style(s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Opacity(0.2)))
			})
		}
		if overlay != nil {
			ui.Box().Style(s.Of(
				s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Bottom(0),
				s.Background(overlay),
			)).IgnoreInput(true).AccessHidden(true)
		}
		if content != nil {
			content()
		}
	})
}
