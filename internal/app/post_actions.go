package app

import (
	"context"
	"strings"

	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf/blueprints/iui"
	"src.solsynth.dev/islandui/iuf/icons"
	s "src.solsynth.dev/islandui/iuf/style"
	"src.solsynth.dev/islandui/iuf/ui"
)

// postActionStore owns the app-wide confirm dialog for post deletions.
type postActionStore struct {
	deleteOpen   *ui.Signal[bool]
	deleteTarget *ui.Signal[*network.Post]
	deleteBusy   *ui.Signal[bool]
}

func newPostActionStore() *postActionStore {
	return &postActionStore{
		deleteOpen:   ui.NewSignal(false),
		deleteTarget: ui.NewSignalFunc[*network.Post](nil, nil),
		deleteBusy:   ui.NewSignal(false),
	}
}

// postOwnedBy reports whether the signed-in account owns the post's publisher,
// which decides whether edit, delete and chain are offered on the post.
func (a *App) postOwnedBy(p network.Post) bool {
	me := a.session.me.Peek()
	if me == nil || p.Publisher == nil {
		return false
	}
	if p.Publisher.Account != nil && p.Publisher.Account.ID != "" && me.ID != "" {
		return p.Publisher.Account.ID == me.ID
	}
	if p.Publisher.Account != nil && p.Publisher.Account.Name != "" && me.Name != "" {
		return strings.EqualFold(p.Publisher.Account.Name, me.Name)
	}
	if p.Publisher.Name != "" && me.Name != "" {
		return strings.EqualFold(p.Publisher.Name, me.Name)
	}
	return false
}

func (a *App) openDeletePost(p network.Post) {
	if _, ok := a.session.source.(PublisherPostDeleteSource); !ok {
		return
	}
	cp := p
	a.postActions.deleteBusy.Set(false)
	a.postActions.deleteTarget.Set(&cp)
	a.postActions.deleteOpen.Set(true)
}

func (a *App) postDeleteDialog() {
	if a.postActions == nil {
		return
	}
	c := ui.Current()
	ui.Dynamic(func() {
		iui.ConfirmAction(a.postActions.deleteOpen, iui.ConfirmOptions{
			Title:       locales.DeletePost(),
			Body:        locales.DeletePostHint(),
			Action:      locales.Delete(),
			CancelLabel: locales.Cancel(),
			Tone:        iui.ToneDanger,
			Busy:        a.postActions.deleteBusy.Get(),
			OnConfirm: func() {
				target := a.postActions.deleteTarget.Peek()
				if target == nil || a.postActions.deleteBusy.Peek() {
					a.postActions.deleteOpen.Set(false)
					return
				}
				src, ok := a.session.source.(PublisherPostDeleteSource)
				if !ok {
					a.postActions.deleteOpen.Set(false)
					return
				}
				id := target.ID
				a.postActions.deleteBusy.Set(true)
				go func() {
					err := src.DeletePost(context.Background(), id)
					c.Post(func() {
						a.postActions.deleteBusy.Set(false)
						a.postActions.deleteOpen.Set(false)
						if err != nil {
							showSnackbar(c, err.Error())
							return
						}
						if pane := a.nav.panePost.Peek(); pane != nil && pane.ID == id {
							a.nav.panePost.Set(nil)
						}
						showSnackbar(c, locales.PostDeleted())
						a.timeline.refresh()
					})
				}()
			},
			OnCancel: func() { a.postActions.deleteOpen.Set(false) },
		})
	})
}

// postDetailActionRail is Solian's post detail response rail: Reply, Forward,
// Boost, Bookmark and Copy link, evenly divided across the card's width.
func (a *App) postDetailActionRail(p network.Post) {
	bookmarked := a.postBookmarked(p)
	bookmarkLabel := locales.PostBookmark()
	if bookmarked {
		bookmarkLabel = locales.PostUnbookmark()
	}
	ui.Row().Style(s.Of(
		s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center),
		s.Gap(6), s.PaddingTop(4),
	)).Children(func() {
		slot := func(label string, icon iui.Icon, active bool, onClick func()) {
			bg := iui.PillBg.Alpha(0.55)
			fg := iui.Dim
			if active {
				bg = iui.RailActiveBg
				fg = iui.RailActiveInk
			}
			btn := ui.ButtonBase().Label(label).Tooltip(label).Style(s.Of(
				s.Direction(s.Horizontal), s.Grow(1), s.Basis(0), s.Height(34),
				s.Align(s.Center), s.Justify(s.Center), s.Gap(5), s.MinWidth(0),
				s.Radius(iui.RadiusCapsule), s.Background(bg), s.TextColor(fg),
				s.Hover(s.Background(iui.Base300), s.TextColor(iui.BaseContent)),
				cardMotion,
			))
			btn.OnClick(onClick)
			btn.Children(func() {
				icon.Element(16).Style(s.Of(s.Width(16), s.Height(16), s.NoShrink(true), s.TextColor(fg)))
				ui.Text(label).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(12), s.FontWeight(s.Semibold),
					s.TextColor(fg), s.NoWrap(true),
				))
			})
		}
		slot(locales.Reply(), iui.GlyphIcon(icons.MaterialReply), false, func() { a.openReplyCompose(p) })
		slot(locales.Forward(), iui.GlyphIcon(icons.MaterialForward), false, func() { a.openForwardCompose(p) })
		slot(locales.PostBoost(), iui.GlyphIcon(icons.MaterialRepeat), false, func() { a.boostPost(p) })
		bmIcon := iui.GlyphIcon(icons.MaterialBookmark)
		if bookmarked {
			bmIcon = iui.FilledGlyphIcon(icons.MaterialBookmark)
		}
		slot(bookmarkLabel, bmIcon, bookmarked, func() { a.toggleBookmark(p) })
		slot(locales.CopyLink(), iui.GlyphIcon(icons.MaterialLink), false, func() {
			c := ui.Current()
			c.WriteClipboard(network.PostWebURL(p))
			showSnackbar(c, locales.LinkCopied())
		})
	})
}
