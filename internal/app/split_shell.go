package app

import (
	"src.solsynth.dev/islandui/iuf/blueprints/iui"
	s "src.solsynth.dev/islandui/iuf/style"
	"src.solsynth.dev/islandui/iuf/ui"
)

// splitShell renders the split-pane shell shared by Account Hub and Creator
// Hub: the sidebar stays in the left card while content fills the recessed
// right card on wide windows; on narrow windows content fills the pane.
// Switching window widths adapts the layout.
func (a *App) splitShell(wide func() bool, sidebar, content func()) {
	ui.Dynamic(func() {
		if !wide() {
			content()
			return
		}
		shell := ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Width(s.Fill), s.Height(s.Fill),
			s.Align(s.Stretch), s.Gap(10), s.Padding(8, 10, 10, 0),
			s.Background(iui.Base100),
		))
		shell.Children(func() {
			left := ui.Box().Style(s.Of(
				s.Grow(2), s.MinWidth(300), s.MaxWidth(440), s.Height(s.Fill),
				s.Radius(iui.RadiusCard), s.Overflow(s.Clip), s.Background(iui.Base100),
			))
			left.Children(sidebar)

			right := ui.Box().Style(s.Of(
				s.Grow(3), s.MinWidth(0), s.Height(s.Fill),
				s.Radius(iui.RadiusCard), s.Overflow(s.Clip),
				s.Background(iui.ChatCanvasBg),
				s.BorderWidth(1), s.BorderColor(chatCanvasBorder),
			))
			right.Children(content)
		})
	})
}
