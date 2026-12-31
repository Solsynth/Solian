package app

import (
	"time"

	"src.solsynth.dev/islandui/iuf/blueprints/iui"
	s "src.solsynth.dev/islandui/iuf/style"
	"src.solsynth.dev/islandui/iuf/ui"
)

// snackbarDuration is how long a snackbar stays, the 1.5 s Solian's shows.
const snackbarDuration = 1500 * time.Millisecond

// showSnackbar shows a Solian-style snackbar for message.
func showSnackbar(c *ui.Context, message string) {
	c.AddToast(ui.Toast{ID: message, Title: message, Timeout: snackbarDuration})
}

// snackbar installs Solian's floating snackbar look for the window's
// toasts: a 400-wide rounded card at the bottom center, the message on the
// left and the optional action as a primary text button on the right.
func (a *App) snackbar() {
	ui.ToastViewportBase(func(v ui.Element) {
		v.Style(s.Of(
			s.Position(s.Absolute), s.Left(0), s.Right(0), s.Bottom(16),
			s.Align(s.Center), s.Gap(8), s.PaddingX(16),
		))
	}, func(t ui.ToastParts) {
		card := s.Of(
			s.Width(s.Fill), s.MaxWidth(400),
			s.Padding(16, 18), s.Radius(18),
			s.Background(iui.CardBg), s.TextColor(iui.BaseContent),
			s.Font(iui.FontSans),
			s.Shadow(s.BoxShadow{Y: 7, Blur: 18, Spread: -4, Color: s.RGBA(0, 0, 0, 0.42)}),
		)
		if t.Type == "error" {
			card = s.Of(card, s.Background(iui.Error), s.TextColor(iui.ErrorContent))
		}
		t.Root.Style(card)
		ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Start), s.Gap(14),
		)).Children(func() {
			ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(4))).Children(func() {
				if t.Description != "" {
					ui.Text(t.Title).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(13), s.FontWeight(s.Bold),
						s.TextColor(iui.BaseContent), s.NoWrap(true),
					))
					ui.Text(t.Description).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(12.5), s.LineHeight(1.35),
						s.TextColor(iui.Dim),
					))
					return
				}
				ui.Text(t.Title).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(13.5), s.LineHeight(1.35),
					s.TextColor(iui.Dim),
				))
			})
			if t.Action != "" {
				btn := t.ActionButton()
				btn.Style(s.Of(
					s.Width(s.Fit), s.NoShrink(true), s.Padding(8, 12), s.Radius(10),
					s.Background(s.Transparent), s.TextColor(iui.Primary),
					s.Font(iui.FontSans), s.FontSize(13), s.FontWeight(s.Bold),
					s.Hover(s.Background(iui.PillBg)),
				))
				btn.Children(func() { ui.Text(t.Action) })
			}
		})
	})
}
