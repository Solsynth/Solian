package app

import (
	"src.solsynth.dev/islandui/iuf/blueprints/iui"
	s "src.solsynth.dev/islandui/iuf/style"
	"src.solsynth.dev/islandui/iuf/ui"
)

// nestedAccountPage renders one nested account page, or the empty right pane
// when content is nil. On wide windows the account hub stays as the left
// navigation sidebar and the nested page fills the right pane, matching
// Solian's AccountScreen AutoRouter split. On narrow windows the nested page
// fills the pane.
func (a *App) nestedAccountPage(wide func() bool, content func()) {
	if !wide() {
		if content != nil {
			content()
		}
		return
	}
	shell := ui.Row().Style(s.Of(
		s.Direction(s.Horizontal), s.Width(s.Fill), s.Height(s.Fill),
		s.Align(s.Stretch), s.Gap(8), s.Padding(8, 12, 8, 0),
	))
	shell.Children(func() {
		left := ui.Box().Style(s.Of(
			s.Grow(2), s.MinWidth(0), s.Height(s.Fill), s.Radius(iui.RadiusCard),
			s.Overflow(s.Clip), s.Background(iui.Base100), s.NoShrink(false),
		))
		left.Children(func() { a.accountHubPageMode(wide, true) })
		right := ui.Box().Style(s.Of(
			s.Grow(3), s.MinWidth(0), s.Height(s.Fill), s.Radius(iui.RadiusCard),
			s.Overflow(s.Clip), s.Background(iui.Base100),
		))
		right.Children(func() {
			if content != nil {
				content()
			}
		})
	})
}
