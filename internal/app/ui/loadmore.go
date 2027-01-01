package ui

import (
	"solian/locales"

	"src.solsynth.dev/islandui/iuf/blueprints/iui"
	s "src.solsynth.dev/islandui/iuf/style"
	"src.solsynth.dev/islandui/iuf/ui"
)

// autoLoadMore is the end-of-list sentinel that loads the next page when the
// user scrolls near the bottom edge. Place it once after the list, outside
// any Dynamic that rebuilds the list on the same signals: AutoLoad watches
// its own place in the scroll view, so remaking it resets that state. It
// shows a small spinner while loading.
//
// count must report how many items are loaded, so a page that still leaves
// the content near the edge keeps loading; load starts the next page.
func autoLoadMore(more, loading func() bool, count func() int, load func()) ui.Element {
	return autoLoad(ui.AutoLoadOptions{
		More:    more,
		Loading: loading,
		Count:   count,
		Load:    load,
	})
}

// autoLoadOlder is autoLoadMore for content prepended above the current
// view, as older chat messages: it triggers as the user scrolls near the
// top edge. The caller keeps the viewport on the message it showed as
// older rows come in.
func autoLoadOlder(more, loading func() bool, count func() int, load func()) ui.Element {
	return autoLoad(ui.AutoLoadOptions{
		Edge:    s.Start,
		More:    more,
		Loading: loading,
		Count:   count,
		Load:    load,
	})
}

func autoLoad(o ui.AutoLoadOptions) ui.Element {
	el := ui.AutoLoad(o)
	el.Children(func() {
		ui.Show(func() bool {
			return o.Loading != nil && o.Loading()
		}, func() {
			ui.Box().Style(s.Of(
				s.Width(s.Fill), s.Padding(10, 0), s.Align(s.Center), s.Justify(s.Center),
			)).Children(func() {
				iui.ProgressRing(iui.ProgressRingOptions{
					Size:   18,
					Stroke: 2,
					Value:  func() float32 { return -1 },
					Label:  locales.Loading(),
				})
			})
		})
	})
	return el
}
