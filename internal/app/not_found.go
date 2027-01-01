package app

import (
	"solian/locales"

	"src.solsynth.dev/islandui/iuf/blueprints/iui"
	"src.solsynth.dev/islandui/iuf/icons"
	s "src.solsynth.dev/islandui/iuf/style"
	"src.solsynth.dev/islandui/iuf/ui"
)

// notFoundPage renders Solian's NotFoundScreen for an unmatched route.
func (a *App) notFoundPage(wide func() bool) {
	page := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Height(s.Fill), s.Background(iui.Base100),
	))
	page.Children(func() {
		a.subPageHeader(locales.PageNotFound(), iui.GlyphIcon(icons.MaterialSearchOff), nil)
		ui.Box().Style(s.Of(
			s.Grow(1), s.Width(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Padding(32),
		)).Children(func() {
			ui.Column().Style(s.Of(s.MaxWidth(420), s.Align(s.Center), s.Gap(12))).Children(func() {
				iui.GlyphIcon(icons.MaterialSearchOff).Element(64).Style(s.Of(s.Width(64), s.Height(64), s.TextColor(iui.Dim)))
				ui.Text("404").Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(42), s.FontWeight(s.Bold), s.TextColor(iui.Primary),
				))
				ui.Text(locales.PageNotFoundBody()).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(15), s.LineHeight(1.45),
					s.TextColor(iui.Dim), s.TextAlign(s.Center),
				))
				iui.PillButton(locales.GoHome(), iui.GlyphIcon(icons.MaterialHome), iui.ButtonOptions{
					OnClick: a.resetExplore,
				})
			})
		})
	})
}
