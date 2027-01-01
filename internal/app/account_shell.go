package app

import (
	"solian/locales"

	"src.solsynth.dev/islandui/iuf/blueprints/iui"
	"src.solsynth.dev/islandui/iuf/icons"
	s "src.solsynth.dev/islandui/iuf/style"
	"src.solsynth.dev/islandui/iuf/ui"
)

// nestedAccountPage renders one nested account page, or an IslandUI empty
// selection pane when content is nil. On wide windows the account hub stays
// as the left navigation sidebar and the nested page fills the recessed right
// card; on narrow windows the nested page fills the pane. Switching window
// widths dynamically adapts the layout.
func (a *App) nestedAccountPage(wide func() bool, content func()) {
	ui.Dynamic(func() {
		if !wide() {
			if content != nil {
				content()
				return
			}
			a.accountHubPageMode(wide, false)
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
			left.Children(func() { a.accountHubPageMode(wide, true) })

			right := ui.Box().Style(s.Of(
				s.Grow(3), s.MinWidth(0), s.Height(s.Fill),
				s.Radius(iui.RadiusCard), s.Overflow(s.Clip),
				s.Background(iui.ChatCanvasBg),
				s.BorderWidth(1), s.BorderColor(chatCanvasBorder),
			))
			right.Children(func() {
				if content != nil {
					content()
					return
				}
				splitPaneEmptyMedallion(iui.GlyphIcon(icons.MaterialPerson), locales.NavAccount())
			})
		})
	})
}

// splitPaneEmptyMedallion renders a centered welcoming IslandUI medallion for
// an unselected wide split-pane detail surface (Account Hub, Creator Hub, etc.).
func splitPaneEmptyMedallion(icon iui.Icon, title string) {
	ui.Box().Style(s.Of(
		s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center),
		s.Padding(24),
	)).Children(func() {
		ui.Column().Style(s.Of(s.Align(s.Center), s.Gap(14), s.MaxWidth(320))).Children(func() {
			ui.Box().Style(s.Of(
				s.Width(64), s.Height(64), s.Radius(32),
				s.Background(iui.PrimarySoft),
				s.Align(s.Center), s.Justify(s.Center),
			)).Children(func() {
				icon.Element(28).Style(s.Of(s.Width(28), s.Height(28), s.TextColor(iui.Primary)))
			})
			ui.Text(title).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(15), s.FontWeight(s.Semibold),
				s.TextColor(iui.Dim), s.TextAlign(s.Center),
			))
		})
	})
}
