package ui

import (
	"src.solsynth.dev/islandui/iuf/blueprints/iui"
	s "src.solsynth.dev/islandui/iuf/style"
	"src.solsynth.dev/islandui/iuf/ui"
)

// accountShell renders the Account tab's nested-route layout: the hub stays
// mounted as the left navigation sidebar while the page inside fills the
// recessed right card, so pushing an account page animates only that page.
// On narrow windows the page inside fills the pane and the hub page shows
// itself instead of the sidebar. Switching window widths adapts the layout.
func (a *App) accountShell(r *ui.Route, wide func() bool, section func(*ui.Route, func() bool)) {
	a.splitShell(wide,
		func() { a.accountHubPageMode(wide, true) },
		func() {
			r.View(func(in *ui.Route) {
				a.pageBackdrop(a.glassCanvasIf(wide), func() { section(in, wide) })
			})
		},
	)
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
