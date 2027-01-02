package ui

import (
	"net/url"
	"strings"
	"time"

	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf"
	"src.solsynth.dev/islandui/iuf/blueprints/iui"
	"src.solsynth.dev/islandui/iuf/icons"
	s "src.solsynth.dev/islandui/iuf/style"
	"src.solsynth.dev/islandui/iuf/ui"
)

// SetWindow gives the app the host window so embedded WebViews (blog posts and
// post embed_view cards) can be created with Window.NewWebView.
func (a *App) SetWindow(w *iuf.Window) {
	a.shell.win = w
	if a.hasPendingDeepLink() {
		a.flushPendingDeepLink()
	}
}

func (a *App) newEmbeddedWebView(rawURL string) *iuf.WebView {
	if a.shell.win == nil || !iuf.WebViewAvailable() || strings.TrimSpace(rawURL) == "" {
		return nil
	}
	wv, err := a.shell.win.NewWebView(iuf.WebViewOptions{
		URL:         rawURL,
		Transparent: true,
		Page: iuf.PageOptions{
			Untrusted: true,
		},
	})
	if err != nil {
		return nil
	}
	return wv
}

func uriHost(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err == nil && u.Host != "" {
		return u.Host
	}
	return strings.TrimSpace(raw)
}

// blogWebView is one live blog web view with its loading state and estimated
// progress. The progress ramps toward the end while the document loads and
// jumps to 1 when the page finishes or fails, as Solian's loading overlay
// tracks its InAppWebView.
type blogWebView struct {
	view     *iuf.WebView
	loading  *ui.Signal[bool]
	progress *ui.Animated
}

func (a *App) newBlogWebView(rawURL string) *blogWebView {
	wv := a.newEmbeddedWebView(rawURL)
	if wv == nil {
		return nil
	}
	b := &blogWebView{
		view:     wv,
		loading:  ui.NewSignal(true),
		progress: ui.NewAnimated(0, ui.Animation{Duration: 1600 * time.Millisecond, Ease: iui.EaseOut}),
	}
	b.progress.Set(0.9)
	c := ui.Current()
	closed := false
	finish := func() {
		if c != nil {
			c.Post(func() {
				if closed {
					return
				}
				b.progress.Set(1)
				b.loading.Set(false)
			})
		}
	}
	offFinish := wv.Page().OnDidFinishLoad(finish)
	offFail := wv.Page().OnDidFailLoad(func(*iuf.LoadError) { finish() })
	// Links that leave the blog open in the system browser, as Solian's
	// shouldOverrideUrlLoading does.
	offNav := wv.Page().OnWillNavigate(func(e *iuf.NavigateEvent) {
		if e.URL == "" || e.URL == rawURL {
			return
		}
		e.PreventDefault()
		if u, err := url.Parse(e.URL); err == nil {
			switch u.Scheme {
			case "http", "https", "mailto":
				_ = iuf.Shell.OpenExternal(e.URL)
			}
		}
	})
	ui.OnCleanup(func() {
		closed = true
		offNav()
		offFinish()
		offFail()
		wv.Destroy()
	})
	return b
}

// blogPostWebView renders Solian's built-in WebView for blog posts (type == 2)
// inside the post detail surface, with a toolbar (host, reload, open external)
// and a graceful fallback when no native WebView host is available.
func (a *App) blogPostWebView(p network.Post, height float32) {
	blogURL := p.BlogURL()
	host := uriHost(blogURL)

	var (
		web *blogWebView
		wv  *iuf.WebView
	)
	if blogURL != "" {
		web = a.newBlogWebView(blogURL)
		if web != nil {
			wv = web.view
		}
	}

	card := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Radius(iui.RadiusCard), s.Background(iui.Base200),
		s.Overflow(s.Clip),
	))
	card.Children(func() {
		// Top accent strip matching Solian's blog card styling.
		ui.Box().Style(s.Of(s.Width(s.Fill), s.Height(3), s.Background(iui.Primary.Alpha(0.65))))

		// Toolbar header with host, reload, and open-in-browser.
		bar := ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Width(s.Fill), s.Height(40),
			s.Padding(0, 10, 0, 12), s.Align(s.Center), s.Gap(8),
			s.Background(iui.CardBg), s.NoShrink(true),
		))
		bar.Children(func() {
			iui.GlyphIcon(icons.MaterialTravelExplore).Element(16).Style(s.Of(s.Width(16), s.Height(16), s.TextColor(iui.Primary), s.NoShrink(true)))
			ui.Box().Style(s.Of(
				s.Padding(2, 6), s.Radius(iui.RadiusMark), s.Background(iui.PillBg), s.NoShrink(true),
			)).Children(func() {
				ui.Text(strings.ToUpper(locales.PostBlog())).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(10.5), s.FontWeight(s.Bold),
					s.TextColor(iui.Dim), s.NoWrap(true),
				))
			})
			labelText := host
			if labelText == "" {
				labelText = locales.BlogUnableToOpen()
			}
			ui.Text(labelText).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.Dim),
				s.Grow(1), s.MinWidth(0), s.SingleLine(true),
			))
			if wv != nil {
				iui.IconButton(locales.ReloadPage(), iui.GlyphIcon(icons.MaterialRefresh), iui.ButtonOptions{
					Kind:    iui.KindQuiet,
					Size:    iui.SizeXSmall,
					OnClick: func() { wv.Page().Reload() },
				})
			}
			if blogURL != "" {
				iui.IconButton(locales.OpenInBrowser(), iui.GlyphIcon(icons.MaterialOpenInNew), iui.ButtonOptions{
					Kind:    iui.KindQuiet,
					Size:    iui.SizeXSmall,
					OnClick: func() { ui.Current().OpenURL(blogURL) },
				})
			}
		})

		if blogURL == "" {
			ui.Box().Style(s.Of(
				s.Width(s.Fill), s.Height(140), s.Align(s.Center), s.Justify(s.Center),
				s.Padding(16),
			)).Children(func() {
				ui.Text(locales.BlogUnableToOpen()).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(13.5), s.TextColor(iui.Faint),
				))
			})
			return
		}

		if wv != nil {
			// The web view and its loading overlay share one box; a column
			// would split the height between them.
			ui.ZStack().Style(s.Of(s.Width(s.Fill), s.Height(height))).Children(func() {
				ui.SurfaceView(wv).Style(s.Of(s.Width(s.Fill), s.Height(s.Fill)))
				if web != nil {
					ui.Show(func() bool { return web.loading.Get() }, func() {
						iui.WebViewLoadingOverlay(iui.WebViewLoadingOptions{
							Icon:        iui.FilledGlyphIcon(icons.MaterialArticle),
							Title:       host,
							StatusLabel: locales.Loading(),
							Progress:    web.progress.Get,
							Label:       locales.Loading(),
						})
					})
				}
			})
			return
		}

		// Fallback when no OS window/WebView is attached (e.g. headless tests).
		ui.Column().Style(s.Of(
			s.Width(s.Fill), s.Padding(20), s.Gap(10), s.Align(s.Center), s.Justify(s.Center),
		)).Children(func() {
			if title := strings.TrimSpace(p.Title); title != "" {
				ui.Text(title).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(15), s.FontWeight(s.Bold),
					s.TextColor(iui.BaseContent),
				))
			}
			if desc := strings.TrimSpace(p.Description); desc != "" {
				ui.Text(desc).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(13), s.TextColor(iui.Dim),
				))
			}
			ui.Text(locales.BlogWebViewUnavailable()).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.Faint),
			))
			iui.ButtonPrimary(locales.OpenInBrowser(), iui.ButtonOptions{
				Size:    iui.SizeSmall,
				OnClick: func() { ui.Current().OpenURL(blogURL) },
			})
		})
	})
}

// postEmbedView renders Solian's EmbedViewRenderer: a lazy-loaded embedded
// WebView card with host header, external link action, and tap-to-load gate.
func (a *App) postEmbedView(ev *network.PostEmbedView) {
	if ev == nil || strings.TrimSpace(ev.URI) == "" {
		return
	}
	uri := strings.TrimSpace(ev.URI)
	host := uriHost(uri)
	ratio := float32(16.0 / 9.0)
	if ev.AspectRatio != nil && *ev.AspectRatio > 0.2 && *ev.AspectRatio < 5 {
		ratio = float32(*ev.AspectRatio)
	}
	loaded := ui.NewSignal(false)

	card := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Radius(iui.RadiusCard), s.Background(iui.Base200),
		s.Overflow(s.Clip),
	))
	card.Children(func() {
		// Header bar.
		ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Width(s.Fill), s.Height(36),
			s.Padding(0, 8, 0, 12), s.Align(s.Center), s.Gap(8),
			s.Background(iui.Base300.Alpha(0.55)), s.NoShrink(true),
		)).Children(func() {
			iui.GlyphIcon(icons.MaterialTravelExplore).Element(15).Style(s.Of(s.Width(15), s.Height(15), s.TextColor(iui.Primary), s.NoShrink(true)))
			ui.Text(host).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim),
				s.Grow(1), s.MinWidth(0), s.SingleLine(true),
			))
			iui.IconButton(locales.OpenInBrowser(), iui.GlyphIcon(icons.MaterialOpenInNew), iui.ButtonOptions{
				Kind:    iui.KindQuiet,
				Size:    iui.SizeXSmall,
				OnClick: func() { ui.Current().OpenURL(uri) },
			})
		})

		// Body: lazy-loaded WebView or tap-to-load placeholder.
		ui.Dynamic(func() {
			if !loaded.Get() {
				btn := ui.ButtonBase().Label(locales.ViewEmbedLoadHint()).Style(s.Of(
					s.Direction(s.Vertical), s.Width(s.Fill), s.AspectRatio(ratio), s.MaxHeight(360),
					s.Align(s.Center), s.Justify(s.Center), s.Gap(8),
					s.Background(iui.Base100), s.Padding(16),
					s.Hover(s.Background(iui.Base200)),
					cardMotion,
				))
				btn.OnClick(func() { loaded.Set(true) })
				btn.Children(func() {
					iui.FilledGlyphIcon(icons.MaterialPlayCircle).Element(42).Style(s.Of(s.Width(42), s.Height(42), s.TextColor(iui.Dim)))
					ui.Text(locales.ViewEmbedLoadHint()).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(13), s.TextColor(iui.Dim),
					))
				})
				return
			}

			wv := a.newEmbeddedWebView(uri)
			if wv != nil {
				ui.OnCleanup(func() { wv.Destroy() })
				ui.SurfaceView(wv).Style(s.Of(
					s.Width(s.Fill), s.AspectRatio(ratio), s.MaxHeight(400),
				))
				return
			}
			ui.Column().Style(s.Of(
				s.Width(s.Fill), s.Padding(18), s.Gap(8),
				s.Align(s.Center), s.Justify(s.Center), s.Background(iui.Base100),
			)).Children(func() {
				ui.Text(locales.BlogWebViewUnavailable()).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.Faint),
				))
				iui.ButtonPrimary(locales.OpenInBrowser(), iui.ButtonOptions{
					Size:    iui.SizeSmall,
					OnClick: func() { ui.Current().OpenURL(uri) },
				})
			})
		})
	})
}
