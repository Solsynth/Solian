package ui

import (
	"strings"

	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf/blueprints/iui"
	"src.solsynth.dev/islandui/iuf/icons"
	s "src.solsynth.dev/islandui/iuf/style"
	"src.solsynth.dev/islandui/iuf/ui"
)

// blogDetailStage renders the full-page blog web view with its loading
// overlay, or the graceful fallback when the platform has no embedded web
// view (headless tests, browsers without a native web view).
func (a *App) blogDetailStage(p network.Post) {
	blogURL := p.BlogURL()
	host := uriHost(blogURL)
	var web *blogWebView
	if blogURL != "" {
		web = a.newBlogWebView(blogURL)
	}

	ui.ZStack().Style(s.Of(
		s.Width(s.Fill), s.Height(s.Fill), s.Background(iui.Base100), s.Overflow(s.Clip),
	)).Children(func() {
		if blogURL == "" {
			ui.Box().Style(s.Of(
				s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center),
				s.Padding(24),
			)).Children(func() {
				ui.Text(locales.BlogUnableToOpen()).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(13.5), s.TextColor(iui.Faint),
				))
			})
			return
		}
		if web != nil {
			ui.SurfaceView(web.view).Style(s.Of(s.Width(s.Fill), s.Height(s.Fill)))
			ui.Show(func() bool { return web.loading.Get() }, func() {
				iui.WebViewLoadingOverlay(iui.WebViewLoadingOptions{
					Icon:        iui.FilledGlyphIcon(icons.MaterialArticle),
					Title:       host,
					StatusLabel: locales.Loading(),
					Progress:    web.progress.Get,
					Label:       locales.Loading(),
				})
			})
			return
		}

		// Headless fallback: keep the page usable without a native web view.
		ui.Box().Style(s.Of(
			s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center),
			s.Padding(24),
		)).Children(func() {
			col := ui.Column().Style(s.Of(s.Width(s.Fill), s.MaxWidth(420), s.Gap(10), s.Align(s.Center)))
			col.Children(func() {
				if title := strings.TrimSpace(p.Title); title != "" {
					ui.Text(title).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(18), s.FontWeight(s.Bold),
						s.TextColor(iui.BaseContent), s.TextAlign(s.Center),
					))
				}
				if host != "" {
					ui.Text(host).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(13), s.TextColor(iui.Dim),
						s.TextAlign(s.Center), s.SingleLine(true),
					))
				}
				ui.Text(locales.BlogWebViewUnavailable()).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.Faint),
					s.TextAlign(s.Center),
				))
				iui.ButtonPrimary(locales.OpenInBrowser(), iui.ButtonOptions{
					Size:    iui.SizeSmall,
					OnClick: func() { ui.Current().OpenURL(blogURL) },
				})
			})
		})
	})
}

// blogSummaryCard renders Solian's _BlogPostSummaryCard: the accent strip,
// BLOG eyebrow, post title and description, with an open-in-browser action.
func (a *App) blogSummaryCard(p network.Post) {
	blogURL := p.BlogURL()
	card := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Radius(iui.RadiusCard), s.Background(iui.Base200),
		s.Overflow(s.Clip),
	))
	card.Children(func() {
		ui.Box().Style(s.Of(
			s.Width(s.Fill), s.Height(3), s.Background(iui.Primary.Alpha(0.6)),
		))
		body := ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(14, 16, 16, 16), s.Gap(8)))
		body.Children(func() {
			ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(8),
			)).Children(func() {
				ui.Text(strings.ToUpper(locales.PostBlog())).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(11), s.FontWeight(s.Semibold),
					s.LetterSpacing(0.08), s.TextColor(iui.Dim), s.Grow(1),
				))
				if blogURL != "" {
					iui.IconButton(locales.OpenInBrowser(), iui.GlyphIcon(icons.MaterialOpenInNew), iui.ButtonOptions{
						Kind:    iui.KindQuiet,
						Size:    iui.SizeXSmall,
						OnClick: func() { ui.Current().OpenURL(blogURL) },
					})
				}
			})
			if title := strings.TrimSpace(p.Title); title != "" {
				ui.Text(title).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(15.5), s.FontWeight(s.Bold),
					s.LineHeight(1.3), s.TextColor(iui.BaseContent),
				))
			}
			if desc := strings.TrimSpace(p.Description); desc != "" {
				ui.Text(desc).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(13), s.LineHeight(1.5),
					s.TextColor(iui.Dim), s.MaxLines(3),
				))
			}
		})
	})
}

// blogPostDetailPage renders Solian's _BlogPostDetailLayout: the blog web
// view fills the page, a draggable overlay sheet carries the post header,
// summary card, actions, replies and quick reply, and a floating pill header
// keeps the title, bookmark and share reachable over the page.
func (a *App) blogPostDetailPage(p network.Post, wide func() bool) {
	c := ui.Current()
	st := a.newPostDetailState(p, false)
	st.mountPublisherDialog()

	size := c.Size().Get()
	safe := c.SafeArea().Get()
	avail := max(size.Height-iui.HeaderHeight-safe.Top-safe.Bottom, 200)
	minHeight := float32(26)
	initialHeight := min(max(avail*0.34, 220), 360)
	maxHeight := min(max(avail*0.86, 420), 760)
	snapHeights := []float32{
		minHeight,
		min(max(avail*0.24, 160), 240),
		initialHeight,
		min(max(avail*0.52, 320), 520),
		maxHeight,
	}
	sheetHeight := ui.NewSignal(initialHeight)

	title := strings.TrimSpace(p.Title)
	if title == "" {
		title = locales.PostDetails()
	}
	link := network.PostWebURL(p)

	page := ui.Box().Style(s.Of(
		s.Width(s.Fill), s.Height(s.Fill), s.Background(iui.Base100),
	))
	page.Children(func() {
		iui.DraggableOverlaySheet(iui.OverlaySheetOptions{
			MinHeight:     minHeight,
			InitialHeight: initialHeight,
			MaxHeight:     maxHeight,
			SnapHeights:   snapHeights,
			HandleLabel:   locales.ResizePanel(),
			Background:    iui.Base200.Alpha(0.97),
			Body: func() {
				a.blogDetailStage(p)
			},
			Child: func() {
				ui.Column().Style(s.Of(
					s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0),
				)).Children(func() {
					sv := iui.ScrollView(iui.ScrollOptions{Extent: 24, Color: iui.Base200}, func() {
						host := ui.Box().Style(s.Of(s.Width(s.Fill), s.Align(s.Center)))
						host.Children(func() {
							col := ui.Column().Style(s.Of(
								s.Width(s.Fill), s.MaxWidth(640), s.Padding(16, 16, 24, 16), s.Gap(10),
							))
							col.Children(func() {
								ui.Dynamic(func() {
									current := st.postSig.Get()
									now := c.Now()
									if current.RepliedPost != nil || current.RepliedGone {
										a.referencedReplySection(current, now)
									}
									if current.ChainedPost != nil {
										a.postChainedPrecedingRow(*current.ChainedPost, now)
									}
									a.postHeader(current, now, true)
									a.blogSummaryCard(current)
									if current.ForwardedPost != nil || current.ForwardedGone {
										a.forwardedReferenceCard(current, now)
									}
									if current.EmbedView != nil {
										a.postEmbedView(current.EmbedView)
									}
									a.postEmbeds(current)
									a.postReactionList(current)
									a.postDetailActionRail(current)
									for i, child := range current.ChainedPosts {
										a.postChainedChildRow(child, now, i == len(current.ChainedPosts)-1)
									}
								})
								st.repliesSection()
							})
						})
					})
					sv.Style(s.Of(s.Grow(1), s.MinHeight(0)))
					ui.Show(func() bool { return sheetHeight.Get() >= 320 }, func() {
						st.quickReplyBarOn(iui.Base200.Alpha(0.96))
					})
				})
			},
			OnHeightChanged: func(h float32) {
				sheetHeight.Set(h)
			},
		})

		iui.PillHeader(iui.PillHeaderOptions{
			Title:    title,
			Floating: true,
			Surfaced: func() bool { return true },
			ShowLeading: func() bool {
				return a.nav.Router.CanGoBack()
			},
			Leading: func() {
				iui.PillNavButton(locales.Back(), iui.GlyphIcon(icons.MaterialArrowBack), a.popRoute)
			},
			Trailing: func() {
				ui.Dynamic(func() {
					bookmarked := a.postBookmarked(p)
					label := locales.PostBookmark()
					icon := iui.GlyphIcon(icons.MaterialBookmarkBorder)
					if bookmarked {
						label = locales.PostUnbookmark()
						icon = iui.FilledGlyphIcon(icons.MaterialBookmark)
					}
					iui.PillHeaderAction(label, icon, func() { a.toggleBookmark(p) })
				})
				iui.PillHeaderAction(locales.CopyLink(), iui.GlyphIcon(icons.MaterialShare), func() {
					c.WriteClipboard(link)
					showSnackbar(c, locales.LinkCopied())
				})
			},
		})
	})
}
