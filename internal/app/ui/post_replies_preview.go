package ui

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

const postReplyPreviewCount = 3

type replyPreviewEntry struct {
	requested bool
	replies   *ui.Signal[[]network.Post]
	loading   *ui.Signal[bool]
	errMsg    *ui.Signal[string]
}

// replyPreviewCache keeps post reply preview state alive across row recycling
// and list rebuilds within one mounted view. Its entries live until the view
// unmounts (ui.OnCleanup cancels in-flight fetches and clears the map), not
// merely while a card stays in the visible area.
type replyPreviewCache struct {
	ctx      context.Context
	cancel   context.CancelFunc
	entries  map[string]*replyPreviewEntry
	disposed bool
}

func newReplyPreviewCache() *replyPreviewCache {
	ctx, cancel := context.WithCancel(context.Background())
	c := &replyPreviewCache{
		ctx:     ctx,
		cancel:  cancel,
		entries: make(map[string]*replyPreviewEntry),
	}
	ui.OnCleanup(c.dispose)
	return c
}

func (c *replyPreviewCache) dispose() {
	if c == nil || c.disposed {
		return
	}
	c.disposed = true
	c.cancel()
	clear(c.entries)
}

func (c *replyPreviewCache) entry(postID string) *replyPreviewEntry {
	if e, ok := c.entries[postID]; ok {
		return e
	}
	e := &replyPreviewEntry{
		replies: ui.NewSignalFunc[[]network.Post](nil, nil),
		loading: ui.NewSignal(false),
		errMsg:  ui.NewSignal(""),
	}
	c.entries[postID] = e
	return e
}

// postRepliesPreview renders Solian's inline PostReplyPreview under a feed
// post: the reply count header and up to three compact replies. Unlike
// Solian's eager autoload, the replies are fetched only once the preview
// itself scrolls into view, and then cached in cache until the enclosing view
// unmounts (so virtual-list recycling or scrolling away never refetches).
func (a *App) postRepliesPreview(parent network.Post, cache *replyPreviewCache) {
	c := ui.Current()
	if cache == nil {
		cache = newReplyPreviewCache()
	}
	entry := cache.entry(parent.ID)
	ds, hasSource := a.session.Source.(PostDetailSource)

	card := ui.ButtonBase().Label(locales.Replies(parent.RepliesCount)).Style(s.Of(
		s.Direction(s.Vertical), s.Align(s.Stretch), s.Width(s.Fill),
		s.Padding(10, 12), s.Gap(8),
		s.Radius(iui.RadiusControl), s.Background(iui.Base200.Alpha(0.7)),

		s.Hover(s.Background(iui.Base200)), cardMotion,
	))
	card.OnClick(func() { a.openPost(parent, false) })
	card.Children(func() {
		ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(6),
		)).Children(func() {
			iui.FilledGlyphIcon(icons.MaterialChatBubble).Element(14).Style(s.Of(
				s.Width(14), s.Height(14), s.TextColor(iui.Dim), s.NoShrink(true),
			))
			ui.Text(locales.Replies(parent.RepliesCount)).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(12.5), s.FontWeight(s.Semibold),
				s.TextColor(iui.BaseContent), s.Grow(1),
			))
			iui.GlyphIcon(icons.MaterialChevronRight).Element(16).Style(s.Of(
				s.Width(16), s.Height(16), s.TextColor(iui.Faint), s.NoShrink(true),
			))
		})
		ui.Dynamic(func() {
			if entry.loading.Get() {
				ui.Row().Style(s.Of(
					s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(8),
				)).Children(func() {
					iui.ProgressRing(iui.ProgressRingOptions{
						Size: 14, Stroke: 2,
						Value: func() float32 { return -1 },
					})
					ui.Text(locales.Loading()).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Faint),
					))
				})
				return
			}
			if msg := entry.errMsg.Get(); msg != "" {
				ui.Text(msg).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Error),
					s.SingleLine(true), s.MinWidth(0),
				))
				return
			}
			list := entry.replies.Get()
			if len(list) == 0 {
				return
			}
			if len(list) > postReplyPreviewCount {
				list = list[:postReplyPreviewCount]
			}
			ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(6))).Children(func() {
				for _, rep := range list {
					a.postReplyPreviewRow(rep)
				}
			})
			if parent.RepliesCount > len(list) {
				ui.Text(locales.Replies(parent.RepliesCount)).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(11.5), s.TextColor(iui.Faint),
				))
			}
		})
	})

	visible := card.InView(ui.InViewOptions{})
	ui.Watch(func() bool { return visible.Get() }, func(in bool, _ bool) {
		if !in || entry.requested || cache.disposed || !hasSource || strings.TrimSpace(parent.ID) == "" {
			return
		}
		entry.requested = true
		entry.errMsg.Set("")
		entry.loading.Set(true)
		go func() {
			page, err := ds.ListPostReplies(cache.ctx, parent.ID, 0, postReplyPreviewCount)
			c.Post(func() {
				if cache.disposed {
					return
				}
				entry.loading.Set(false)
				if err != nil {
					entry.errMsg.Set(err.Error())
					return
				}
				entry.replies.Set(page.Posts)
			})
		}()
	})
}

// postReplyPreviewRow is one compact reply row of the feed preview: avatar
// and content, matching Solian's CompactPostRow.
func (a *App) postReplyPreviewRow(rep network.Post) {
	if rep.Publisher == nil {
		return
	}
	content := strings.TrimSpace(rep.Content)
	if content == "" {
		return
	}
	ui.Row().Style(s.Of(
		s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Start), s.Gap(8),
	)).Children(func() {
		a.avatar(rep.Publisher, 24)
		ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
			ui.Text(content).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(12.5), s.LineHeight(1.4),
				s.TextColor(iui.BaseContent), s.MaxLines(2),
			))
			if rep.RepliesCount > 0 {
				ui.Text(locales.Replies(rep.RepliesCount)).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(11), s.TextColor(iui.Faint),
				))
			}
		})
	})
}
