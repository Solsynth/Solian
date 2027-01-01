package app

import (
	"context"
	"maps"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf/blueprints/iui"
	"src.solsynth.dev/islandui/iuf/icons"
	s "src.solsynth.dev/islandui/iuf/style"
	"src.solsynth.dev/islandui/iuf/ui"
	"src.solsynth.dev/islandui/iuf/ui/netimage"
)

var cardMotion = iui.CardMotion

// postCard is one post in the feed: a Solian card on CardBg, with references,
// author, Markdown / article / blog preview, media, embeds, metadata,
// reactions, chained posts, and reply preview.
func (a *App) postCard(p network.Post) {
	a.postCardWithBg(p, iui.CardBg)
}

func (a *App) postCardWithBg(p network.Post, bg s.Color) {
	now := ui.Current().Now()
	if isCompactPost(p) {
		a.compactPostCard(p, now, bg)
		return
	}
	name := p.Publisher.DisplayName()
	label := locales.PostBy(name)
	if title := strings.TrimSpace(p.Title); title != "" {
		label = locales.PostByWithTitle(name, title)
	}
	card := ui.Column().BaseStyle(s.Of(
		s.Width(s.Fill), s.Padding(14, 16, 12, 16), s.Gap(8),
		s.Radius(iui.RadiusCard), s.Background(bg),
		s.Font(iui.FontSans), s.TextColor(iui.BaseContent),
		s.Hover(s.Background(iui.CardBgHover)),
		cardMotion,
	)).Role(ui.RoleArticle).Label(label)
	card.OnClick(func() { a.openPost(p, false) })
	card.ContextMenu(func(m *ui.Menu) { a.postMenuItems(m, p) })
	card.Children(func() {
		if p.RepliedPost != nil || p.RepliedGone {
			a.referencedReplySection(p, now)
		}
		if p.ChainedPost != nil {
			a.postChainedPrecedingRow(*p.ChainedPost, now)
		}
		if p.Sponsored {
			a.sponsoredBadge()
		}
		hasChain := len(p.ChainedPosts) > 0
		if hasChain {
			a.postChainedHeadAndChildren(p, now, false)
		} else {
			a.postHeader(p, now, false)
			a.postBody(p, now, false)
			if p.ForwardedPost != nil || p.ForwardedGone {
				a.forwardedReferenceCard(p, now)
			}
			if p.EmbedView != nil {
				a.postEmbedView(p.EmbedView)
			}
			a.postEmbeds(p)
			a.postMeta(p, now, false)
			a.postReactionList(p)
		}
		if p.RepliesCount > 0 {
			a.postReplyPreviewFooter(p)
		}
	})
}

func (a *App) postBookmarked(p network.Post) bool {
	if a.reactions.bookmarks != nil {
		if ov, ok := a.reactions.bookmarks.Get()[p.ID]; ok {
			return ov
		}
	}
	return p.IsBookmarked
}

func (a *App) toggleBookmark(p network.Post) {
	c := ui.Current()
	as, ok := a.session.source.(PostActionSource)
	if !ok {
		return
	}
	if _, isClient := a.session.source.(*network.Client); isClient && strings.TrimSpace(a.session.token) == "" {
		if c != nil {
			showSnackbar(c, locales.ReactionSignInRequired())
		}
		return
	}
	was := a.postBookmarked(p)
	next := !was
	if a.reactions.bookmarks != nil {
		cur := a.reactions.bookmarks.Peek()
		m := make(map[string]bool, len(cur)+1)
		maps.Copy(m, cur)
		m[p.ID] = next
		a.reactions.bookmarks.Set(m)
	}
	go func() {
		err := as.ToggleBookmark(context.Background(), p.ID, was)
		if c == nil {
			return
		}
		c.Post(func() {
			if err != nil {
				if a.reactions.bookmarks != nil {
					cur := a.reactions.bookmarks.Peek()
					m := make(map[string]bool, len(cur)+1)
					maps.Copy(m, cur)
					m[p.ID] = was
					a.reactions.bookmarks.Set(m)
				}
				showSnackbar(c, err.Error())
				return
			}
			if next {
				showSnackbar(c, locales.PostBookmarked())
			} else {
				showSnackbar(c, locales.PostUnbookmarked())
			}
		})
	}()
}

func (a *App) boostPost(p network.Post) {
	c := ui.Current()
	as, ok := a.session.source.(PostActionSource)
	if !ok {
		return
	}
	if _, isClient := a.session.source.(*network.Client); isClient && strings.TrimSpace(a.session.token) == "" {
		if c != nil {
			showSnackbar(c, locales.ReactionSignInRequired())
		}
		return
	}
	go func() {
		err := as.BoostPost(context.Background(), p.ID)
		if c == nil {
			return
		}
		c.Post(func() {
			if err != nil {
				showSnackbar(c, err.Error())
				return
			}
			showSnackbar(c, locales.PostBoosted())
		})
	}()
}

func (a *App) postMenuItems(m *ui.Menu, p network.Post) {
	link := network.PostWebURL(p)
	owned := a.postOwnedBy(p)
	_, canEdit := a.session.source.(EditPostSource)
	_, canDelete := a.session.source.(PublisherPostDeleteSource)
	if owned && canEdit {
		m.Item(locales.Edit()).OnClick(func() { a.openDraftEditor(p) })
	}
	if owned && canDelete {
		m.Item(locales.Delete()).Danger().OnClick(func() { a.openDeletePost(p) })
	}
	if owned && (canEdit || canDelete) {
		m.Separator()
	}
	m.Item(locales.Reply()).OnClick(func() { a.openReplyCompose(p) })
	m.Item(locales.Forward()).OnClick(func() { a.openForwardCompose(p) })
	if owned {
		m.Item(locales.ChainPost()).OnClick(func() { a.openChainCompose(p) })
	}
	m.Separator()
	m.Item(locales.Reactions()).OnClick(func() { a.openReactionDialog(p, "") })
	if _, ok := a.session.source.(PostActionSource); ok {
		bmLabel := locales.PostBookmark()
		if a.postBookmarked(p) {
			bmLabel = locales.PostUnbookmark()
		}
		m.Item(bmLabel).OnClick(func() { a.toggleBookmark(p) })
		m.Item(locales.PostBoost()).OnClick(func() { a.boostPost(p) })
	}
	m.Separator()
	m.Item(locales.CopyLink()).OnClick(func() {
		ui.Current().WriteClipboard(link)
		showSnackbar(ui.Current(), locales.LinkCopied())
	})
	m.Item(locales.OpenInSolian()).OnClick(func() { ui.Current().OpenURL(link) })
	if p.FediverseURI != nil && strings.TrimSpace(*p.FediverseURI) != "" {
		fediURL := strings.TrimSpace(*p.FediverseURI)
		m.Item(locales.OpenInBrowser()).OnClick(func() { ui.Current().OpenURL(fediURL) })
	} else if p.Type == 2 {
		if blogURL := p.BlogURL(); blogURL != "" {
			m.Item(locales.OpenInBrowser()).OnClick(func() { ui.Current().OpenURL(blogURL) })
		}
	}
}

// featuredPostCard draws a 320px-wide card inside the "Featured posts" horizontal
// carousel (matching _FeaturedPostCard in Solian's post_featured.dart).
func (a *App) featuredPostCard(p network.Post) {
	c := ui.Current()
	now := c.Now()
	locale := c.Locale()
	name := p.Publisher.DisplayName()
	card := ui.ButtonBase().Label(locales.FeaturedBy(name)).Style(s.Of(
		s.Direction(s.Vertical), s.Align(s.Stretch), s.Justify(s.Start),
		s.Width(320), s.MaxHeight(240), s.NoShrink(true),
		s.Padding(12, 14), s.Gap(8),
		s.Radius(iui.RadiusCard), s.Background(iui.Base100), s.Overflow(s.Clip),
		s.Hover(s.Background(iui.CardBgHover)),
		cardMotion,
	))
	card.OnClick(func() { a.openPost(p, false) })
	card.Children(func() {
		ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(8),
		)).Children(func() {
			a.avatar(p.Publisher, 28)
			ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(1))).Children(func() {
				accountNameForPublisher(p.Publisher, s.Of(
					s.Font(iui.FontSans), s.FontSize(13), s.FontWeight(s.Semibold),
					s.TextColor(iui.BaseContent), s.SingleLine(true),
				))
				ui.Text(relativeTime(locale, now, p.When())).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(11), s.TextColor(iui.Faint),
				))
			})
		})
		if title := strings.TrimSpace(p.Title); title != "" {
			ui.Text(title).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(14.5), s.FontWeight(s.Bold),
				s.LineHeight(1.3), s.TextColor(iui.BaseContent), s.MaxLines(2),
			))
		}
		if body := strings.TrimSpace(p.Content); body != "" {
			ui.Text(body).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(13), s.LineHeight(1.45),
				s.TextColor(iui.Dim), s.MaxLines(4),
			))
		}
	})
}

// postDetailCard renders the full post inside the Post Detail view or side
// pane, including the built-in Blog WebView for type==2 posts, full reactions,
// references, embeds, metadata, and engagement counts.
func (a *App) postDetailCard(p network.Post, now time.Time, embedded bool) {
	bg := iui.CardBg
	if embedded {
		bg = iui.Base100
	}
	card := ui.Column().BaseStyle(s.Of(
		s.Width(s.Fill), s.Padding(16), s.Gap(10),
		s.Radius(iui.RadiusCard), s.Background(bg),
		s.Font(iui.FontSans), s.TextColor(iui.BaseContent),
	)).Role(ui.RoleArticle).Label(locales.PostDetailBy(p.Publisher.DisplayName()))
	card.ContextMenu(func(m *ui.Menu) { a.postMenuItems(m, p) })
	card.Children(func() {
		if p.RepliedPost != nil || p.RepliedGone {
			a.referencedReplySection(p, now)
		}
		if p.ChainedPost != nil {
			a.postChainedPrecedingRow(*p.ChainedPost, now)
		}
		if p.Sponsored {
			a.sponsoredBadge()
		}
		if p.Type == 2 {
			a.postHeader(p, now, true)
			webHeight := float32(620)
			if embedded {
				webHeight = 460
			}
			a.blogPostWebView(p, webHeight)
			if title := strings.TrimSpace(p.Title); title != "" {
				ui.Text(title).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(18), s.FontWeight(s.Bold),
					s.LineHeight(1.35), s.LetterSpacing(-0.2), s.TextColor(iui.BaseContent),
				))
			}
			if desc := strings.TrimSpace(p.Description); desc != "" {
				ui.Text(desc).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(14), s.LineHeight(1.45),
					s.TextColor(iui.Dim),
				))
			}
			if p.ForwardedPost != nil || p.ForwardedGone {
				a.forwardedReferenceCard(p, now)
			}
			if p.EmbedView != nil {
				a.postEmbedView(p.EmbedView)
			}
			a.postEmbeds(p)
			a.postMeta(p, now, true)
			a.postReactionList(p)
		} else if len(p.ChainedPosts) > 0 {
			a.postChainedHeadAndChildren(p, now, true)
		} else {
			a.postHeader(p, now, true)
			if p.Type == 1 {
				if thumb := p.Thumbnail(); thumb != nil && network.AttachmentURL(a.session.server, *thumb) != "" {
					a.singleImage([]network.Attachment{*thumb})
				}
			}
			a.postBody(p, now, true)
			if p.ForwardedPost != nil || p.ForwardedGone {
				a.forwardedReferenceCard(p, now)
			}
			if p.EmbedView != nil {
				a.postEmbedView(p.EmbedView)
			}
			a.postEmbeds(p)
			a.postMeta(p, now, true)
			a.postReactionList(p)
		}
		a.postDetailActionRail(p)
		if p.RepliesCount > 0 || p.BoostCount > 0 || p.Upvotes > 0 || p.ViewsTotal > 0 {
			ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center),
				s.Gap(16), s.PaddingTop(2),
			)).Children(func() {
				stat := func(icon iui.Icon, n int) {
					if n <= 0 {
						return
					}
					ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4))).Children(func() {
						icon.Element(14).Style(s.Of(s.Width(14), s.Height(14), s.TextColor(iui.Faint)))
						ui.Textf("%d", n).Style(s.Of(s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.Faint)))
					})
				}
				stat(iui.GlyphIcon(icons.MaterialChatBubble), p.RepliesCount)
				stat(iui.GlyphIcon(icons.MaterialRepeat), p.BoostCount)
				stat(iui.GlyphIcon(icons.MaterialArrowUpward), p.Upvotes)
				stat(iui.GlyphIcon(icons.MaterialVisibility), p.ViewsTotal)
			})
		}
	})
}

// isCompactPost matches Solian's quiet text-only card: a short single-line
// regular status without a title, description, media, reactions, replies,
// references, embeds, realm, or extra metadata.
func isCompactPost(p network.Post) bool {
	if p.Type != 0 || strings.TrimSpace(p.Title) != "" || strings.TrimSpace(p.Description) != "" ||
		len(p.Attachments) > 0 || len(p.Categories) > 0 || len(p.Tags) > 0 || p.EditedAt != nil ||
		len(p.ReactionsCount) > 0 || p.RepliesCount > 0 || p.Realm != nil || p.BoostedBy != nil ||
		p.Sponsored || p.PinMode != nil || p.RepliedPost != nil || p.RepliedGone ||
		p.ForwardedPost != nil || p.ForwardedGone || len(p.ChainedPosts) > 0 || p.ChainedPost != nil ||
		p.ChainedCount > 0 || p.EmbedView != nil || p.HasAnyEmbeds() ||
		len(extractStandalonePostLinks(p.Content)) > 0 || p.Visibility != 0 ||
		p.AwardedScore != 0 || p.FediverseURI != nil || len(p.FeaturedRecords) > 0 || p.IsTruncated {
		return false
	}
	content := strings.TrimSpace(p.Content)
	if content == "" || strings.Contains(content, "\n") {
		return false
	}
	return utf8.RuneCountInString(content) <= 32
}

func (a *App) compactPostCard(p network.Post, now time.Time, bg s.Color) {
	c := ui.Current()
	locale := c.Locale()
	name := p.Publisher.DisplayName()
	card := ui.Column().BaseStyle(s.Of(
		s.Width(s.Fill), s.Padding(12, 16), s.Gap(6),
		s.Radius(iui.RadiusCard), s.Background(bg),
		s.Font(iui.FontSans), s.TextColor(iui.BaseContent),
		s.Hover(s.Background(iui.CardBgHover)),
		cardMotion,
	)).Role(ui.RoleArticle).Label(locales.PostBy(name))
	card.OnClick(func() { a.openPost(p, false) })
	card.ContextMenu(func(m *ui.Menu) { a.postMenuItems(m, p) })
	card.Children(func() {
		ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Start), s.Gap(10),
		)).Children(func() {
			pubBtn := ui.ButtonBase().Label(name).Style(s.Of(
				s.Background(s.Transparent), s.Padding(0), s.NoShrink(true),
			))
			pubBtn.OnClick(func() { a.openPublisher(p.Publisher) })
			pubBtn.Children(func() { a.avatar(p.Publisher, 36) })
			ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(1))).Children(func() {
				ui.Row().Style(s.Of(
					s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(5), s.MinWidth(0),
				)).Children(func() {
					accountNameForPublisher(p.Publisher, s.Of(
						s.Font(iui.FontSans), s.FontSize(14), s.FontWeight(s.Semibold),
						s.TextColor(iui.BaseContent), s.SingleLine(true),
					))
					ui.Text("·").Style(s.Of(s.FontSize(11.5), s.TextColor(iui.Faint), s.NoShrink(true)))
					ui.Text(relativeTime(locale, now, p.When())).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(11.5), s.TextColor(iui.Faint), s.NoShrink(true),
					)).Tooltip(absoluteTime(locale, p.When()))
				})
				ui.Text(strings.TrimSpace(p.Content)).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(14), s.LineHeight(1.4),
					s.TextColor(iui.BaseContent),
				))
			})
		})
	})
}

func (a *App) sponsoredBadge() {
	ui.Box().Style(s.Of(
		s.Width(s.Fit), s.Padding(2, 8), s.Radius(iui.RadiusCapsule),
		s.Background(iui.RailActiveBg),
	)).Children(func() {
		ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4))).Children(func() {
			iui.GlyphIcon(icons.MaterialHighlight).Element(12).Style(s.Of(s.Width(12), s.Height(12), s.TextColor(iui.RailActiveInk)))
			ui.Text(locales.PostSponsored()).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(11), s.FontWeight(s.Semibold),
				s.TextColor(iui.RailActiveInk),
			))
		})
	})
}

func (a *App) postHeader(p network.Post, now time.Time, isFullPost bool) {
	c := ui.Current()
	locale := c.Locale()
	pub := p.Publisher
	name := pub.DisplayName()
	handle := pub.Handle()
	when := p.When()

	ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(4))).Children(func() {
		if p.BoostedBy != nil {
			boosterHandle := p.BoostedBy.Handle()
			if boosterHandle == "" {
				boosterHandle = p.BoostedBy.DisplayName()
			}
			ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(5), s.PaddingLeft(2),
			)).Children(func() {
				iui.GlyphIcon(icons.MaterialRepeat).Element(13).Style(s.Of(s.Width(13), s.Height(13), s.TextColor(iui.Dim)))
				ui.Text(locales.BoostedBy(boosterHandle)).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(11.5), s.TextColor(iui.Dim), s.SingleLine(true),
				))
			})
		}

		ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Start), s.Gap(10),
		)).Children(func() {
			pubBtn := ui.ButtonBase().Label(name).Style(s.Of(
				s.Background(s.Transparent), s.Padding(0), s.NoShrink(true),
			))
			pubBtn.OnClick(func() { a.openPublisher(pub) })
			pubBtn.Children(func() { a.avatar(pub, 36) })
			ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
				ui.Row().Style(s.Of(
					s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), s.MinWidth(0),
				)).Children(func() {
					nameBtn := ui.ButtonBase().Label(name).Style(s.Of(
						s.Background(s.Transparent), s.Padding(0), s.MinWidth(0),
					))
					nameBtn.OnClick(func() { a.openPublisher(pub) })
					nameBtn.Children(func() {
						accountNameForPublisher(pub, s.Of(
							s.Font(iui.FontSans), s.FontSize(14), s.FontWeight(s.Semibold),
							s.TextColor(iui.BaseContent), s.SingleLine(true),
						))
					})
					if p.Realm != nil {
						realm := *p.Realm
						iui.GlyphIcon(icons.MaterialChevronRight).Element(14).Style(s.Of(s.Width(14), s.Height(14), s.TextColor(iui.Faint), s.NoShrink(true)))
						realmBtn := ui.ButtonBase().Label(realm.DisplayName()).Style(s.Of(
							s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(5),
							s.Padding(2, 8), s.Radius(iui.RadiusCapsule),
							s.Background(iui.PillBg.Alpha(0.75)), s.NoShrink(true),
							s.Hover(s.Background(iui.Base300)),
							iui.ButtonMotion,
						))
						realmBtn.OnClick(func() { a.openRealm(realm) })
						realmBtn.Children(func() {
							ui.Text(realm.DisplayName()).Style(s.Of(
								s.Font(iui.FontSans), s.FontSize(11.5), s.FontWeight(s.Medium),
								s.TextColor(iui.Dim), s.NoWrap(true),
							))
						})
					} else if handle != "" {
						pill := ui.Box().Style(s.Of(
							s.Padding(2, 8), s.Radius(iui.RadiusCapsule),
							s.Background(iui.PillBg.Alpha(0.75)), s.NoShrink(true),
						))
						pill.Children(func() {
							ui.Text(handle).Style(s.Of(
								s.Font(iui.FontSans), s.FontSize(11.5), s.TextColor(iui.Dim), s.NoWrap(true),
							))
						})
					}
				})
				timeLabel := relativeTime(locale, now, when)
				if isFullPost {
					timeLabel = absoluteTime(locale, when)
				}
				ui.Text(timeLabel).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(11.5), s.TextColor(iui.Faint),
				)).Tooltip(absoluteTime(locale, when))
			})
			moreBtn := iui.IconButton(locales.More(), iui.GlyphIcon(icons.MaterialMoreHoriz), iui.ButtonOptions{
				Kind: iui.KindQuiet,
				Size: iui.SizeXSmall,
			})
			moreBtn.Menu(func(m *ui.Menu) { a.postMenuItems(m, p) })
		})
	})
}

// truncatePostPreview clamps regular post body previews to Solian's feed
// budget (420 runes or 8 lines).
func truncatePostPreview(content string, serverTruncated bool) (string, bool) {
	normalized := strings.TrimSpace(content)
	if normalized == "" {
		return "", serverTruncated
	}
	const maxRunes = 420
	const maxLines = 8

	runes := []rune(normalized)
	end := len(runes)
	if end > maxRunes {
		end = maxRunes
	}
	lines := 0
	for i := 0; i < end; i++ {
		if runes[i] == '\n' {
			lines++
			if lines >= maxLines {
				end = i
				break
			}
		}
	}
	if end < len(runes) {
		return strings.TrimRight(string(runes[:end]), " \t\n\r") + "...", true
	}
	if serverTruncated {
		return normalized + "...", true
	}
	return normalized, false
}

func (a *App) postBody(p network.Post, now time.Time, isFullPost bool) {
	useCompactArticle := p.Type == 1 && (!isFullPost || p.ForwardedPostID != nil)
	useCompactBlog := p.Type == 2 && (!isFullPost || p.ForwardedPostID != nil)

	if useCompactArticle {
		a.postArticlePreviewCard(p)
		return
	}
	if useCompactBlog {
		a.postBlogPreviewCard(p)
		return
	}

	if title := strings.TrimSpace(p.Title); title != "" {
		titleSize := float32(16)
		if isFullPost {
			titleSize = 18
		}
		ui.Text(title).Style(s.Of(
			s.Font(iui.FontSans), s.FontSize(titleSize), s.FontWeight(s.Bold),
			s.LineHeight(1.35), s.LetterSpacing(-0.2), s.TextColor(iui.BaseContent),
		))
	}
	if desc := strings.TrimSpace(p.Description); desc != "" {
		ui.Text(desc).Style(s.Of(
			s.Font(iui.FontSans), s.FontSize(13.5), s.LineHeight(1.4),
			s.TextColor(iui.Dim),
		))
	}
	if raw := strings.TrimSpace(p.Content); raw != "" {
		content := raw
		truncated := false
		if !isFullPost && p.Type == 0 {
			content, truncated = truncatePostPreview(raw, p.IsTruncated)
		}
		a.markdownContent(content)
		if truncated {
			a.postTruncateHint()
		}
	}
	if p.Type != 1 && p.Type != 2 {
		a.postAttachments(p)
	}
}

func (a *App) postTruncateHint() {
	ui.Row().Style(s.Of(
		s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(6),
		s.Padding(5, 10), s.Radius(iui.RadiusCapsule), s.Background(iui.PillBg.Alpha(0.75)),
	)).Children(func() {
		iui.GlyphIcon(icons.MaterialMoreHoriz).Element(15).Style(s.Of(s.Width(15), s.Height(15), s.TextColor(iui.Dim)))
		ui.Text(locales.PostTruncated()).Style(s.Of(
			s.Font(iui.FontSans), s.FontSize(11.5), s.TextColor(iui.Dim), s.Grow(1), s.SingleLine(true),
		))
		iui.GlyphIcon(icons.MaterialChevronRight).Element(14).Style(s.Of(s.Width(14), s.Height(14), s.TextColor(iui.Dim)))
	})
}

// postArticlePreviewCard renders Solian's buildPostArticlePreviewCard for
// type == 1 posts in feeds and reference cards.
func (a *App) postArticlePreviewCard(p network.Post) {
	thumb := p.Thumbnail()
	card := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Radius(iui.RadiusCard), s.Background(iui.Base200),
		s.Overflow(s.Clip),
	))
	card.Children(func() {
		if thumb != nil && network.AttachmentURL(a.session.server, *thumb) != "" {
			img := netimage.Image(network.AttachmentURL(a.session.server, *thumb), netimage.Options{
				Placeholder: iui.Base300,
				Fit:         ui.Cover,
				MaxSide:     1200,
				Blurhash:    thumb.BlurHash(),
			})
			img.Style(s.Of(s.Width(s.Fill), s.Height(180)))
		}
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(12, 16), s.Gap(6))).Children(func() {
			ui.Box().Style(s.Of(
				s.Width(s.Fit), s.Padding(2, 8), s.Radius(iui.RadiusCapsule),
				s.Background(iui.Primary),
			)).Children(func() {
				ui.Text(locales.PostArticle()).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(11), s.FontWeight(s.Bold),
					s.TextColor(iui.PrimaryContent),
				))
			})
			if title := strings.TrimSpace(p.Title); title != "" {
				ui.Text(title).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(15.5), s.FontWeight(s.Bold),
					s.LineHeight(1.3), s.TextColor(iui.BaseContent),
				))
			}
			if desc := strings.TrimSpace(p.Description); desc != "" {
				ui.Text(desc).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(13.5), s.LineHeight(1.4),
					s.TextColor(iui.Dim), s.MaxLines(3),
				))
			}
		})
	})
}

// postBlogPreviewCard renders Solian's buildPostBlogPreviewCard for type == 2
// blog posts in feeds and reference cards.
func (a *App) postBlogPreviewCard(p network.Post) {
	preview := p.BlogLinkPreview()
	rawURL := p.BlogURL()
	if preview != nil && strings.TrimSpace(preview.URL) != "" {
		rawURL = preview.URL
	}
	host := uriHost(rawURL)
	title := strings.TrimSpace(p.Title)
	if title == "" && preview != nil {
		title = strings.TrimSpace(preview.Title)
	}
	desc := strings.TrimSpace(p.Description)
	if desc == "" && preview != nil {
		desc = strings.TrimSpace(preview.Description)
	}
	imgURL := ""
	faviconURL := ""
	if preview != nil {
		if strings.TrimSpace(preview.ImageURL) != "" && preview.ImageURL != preview.FaviconURL {
			imgURL = strings.TrimSpace(preview.ImageURL)
		}
		faviconURL = strings.TrimSpace(preview.FaviconURL)
	}

	card := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Radius(iui.RadiusCard), s.Background(iui.Base200),
		s.Overflow(s.Clip),
	))
	card.Children(func() {
		// Top accent strip.
		ui.Box().Style(s.Of(s.Width(s.Fill), s.Height(3), s.Background(iui.Primary.Alpha(0.65))))
		if imgURL != "" {
			img := netimage.Image(imgURL, netimage.Options{
				Placeholder: iui.Base300,
				Fit:         ui.Cover,
				MaxSide:     1200,
			})
			img.Style(s.Of(s.Width(s.Fill), s.Height(160)))
		}
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(12, 16, 14, 16), s.Gap(6))).Children(func() {
			ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween),
			)).Children(func() {
				ui.Text(strings.ToUpper(locales.PostBlog())).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(11), s.FontWeight(s.Semibold),
					s.LetterSpacing(0.8), s.TextColor(iui.Dim),
				))
				iui.GlyphIcon(icons.MaterialOpenInNew).Element(14).Style(s.Of(s.Width(14), s.Height(14), s.TextColor(iui.Faint)))
			})
			if title != "" {
				ui.Text(title).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(15), s.FontWeight(s.Semibold),
					s.LineHeight(1.3), s.TextColor(iui.BaseContent),
				))
			}
			if desc != "" {
				ui.Text(desc).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(13), s.LineHeight(1.4),
					s.TextColor(iui.Dim), s.MaxLines(2),
				))
			}
			if host != "" {
				ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), s.PaddingTop(2))).Children(func() {
					if faviconURL != "" {
						fav := netimage.Image(faviconURL, netimage.Options{
							Placeholder: iui.Base300,
							Fit:         ui.Cover,
							MaxSide:     64,
						})
						fav.Style(s.Of(s.Width(13), s.Height(13), s.Radius(2), s.NoShrink(true)))
					}
					ui.Text(host).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(11.5), s.TextColor(iui.Faint), s.SingleLine(true),
					))
				})
			}
		})
	})
}

// referencedReplySection draws Solian's ReferencedPostWidget above a reply post,
// with a collapsible header and a vertical threading line into the main post.
func (a *App) referencedReplySection(p network.Post, now time.Time) {
	collapsed := ui.NewSignal(false)
	ref := p.RepliedPost
	isGone := p.RepliedGone

	ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(6))).Children(func() {
		toggle := ui.ButtonBase().Label(locales.RepliedTo()).Style(s.Of(
			s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center),
			s.Justify(s.SpaceBetween), s.Padding(2, 4), s.Radius(iui.RadiusMark),
			s.Background(s.Transparent), s.Hover(s.Background(iui.PillBg.Alpha(0.6))),
			iui.ButtonMotion,
		))
		toggle.OnClick(func() { collapsed.Set(!collapsed.Peek()) })
		toggle.Children(func() {
			ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6))).Children(func() {
				iui.GlyphIcon(icons.MaterialReply).Element(14).Style(s.Of(s.Width(14), s.Height(14), s.TextColor(iui.Dim)))
				ui.Text(locales.RepliedTo()).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(iui.Dim),
				))
			})
			iui.GlyphIcon(icons.MaterialKeyboardArrowUp).Element(16).Style(s.Of(
				s.Width(16), s.Height(16), s.TextColor(iui.Dim),
				s.When(collapsed.Get, s.Rotate(180)),
				iui.ButtonMotion,
			))
		})

		ui.Show(func() bool { return !collapsed.Get() }, func() {
			row := ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Stretch), s.Gap(10),
				iui.CollapseMotion,
				s.Enter(s.Collapse(true), s.Opacity(0)),
				s.Exit(s.Collapse(true), s.Opacity(0)),
			))
			row.Children(func() {
				// Threading line column aligned under the 36px avatar.
				ui.Column().Style(s.Of(s.Width(36), s.Align(s.Center), s.NoShrink(true), s.Gap(4))).Children(func() {
					if isGone || ref == nil {
						ui.Box().Style(s.Of(
							s.Width(26), s.Height(26), s.Radius(13), s.Background(iui.Base200),
							s.Align(s.Center), s.Justify(s.Center),
						)).Children(func() {
							iui.GlyphIcon(icons.MaterialVisibilityOff).Element(13).Style(s.Of(s.Width(13), s.Height(13), s.TextColor(iui.Faint)))
						})
					} else {
						a.avatar(ref.Publisher, 28)
					}
					ui.Box().Style(s.Of(
						s.Width(2), s.Grow(1), s.MinHeight(12),
						s.Radius(1), s.Background(iui.LineSoft),
					))
				})

				if isGone || ref == nil {
					ui.Text(locales.PostReferenceUnavailable()).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(13), s.TextColor(iui.Faint),
						s.Padding(4, 0, 8, 0), s.Grow(1),
					))
					return
				}

				refPost := *ref
				bodyBtn := ui.ButtonBase().Label(locales.PostBy(refPost.Publisher.DisplayName())).Style(s.Of(
					s.Direction(s.Vertical), s.Align(s.Stretch), s.Grow(1), s.MinWidth(0),
					s.Padding(0, 0, 6, 0), s.Gap(4), s.Background(s.Transparent),
				))
				bodyBtn.OnClick(func() { a.openPost(refPost, false) })
				bodyBtn.Children(func() {
					ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6))).Children(func() {
						accountNameForPublisher(refPost.Publisher, s.Of(
							s.Font(iui.FontSans), s.FontSize(13), s.FontWeight(s.Semibold),
							s.TextColor(iui.BaseContent), s.SingleLine(true),
						))
						ui.Text(relativeTime(ui.Current().Locale(), now, refPost.When())).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(11), s.TextColor(iui.Faint),
						))
					})
					switch refPost.Type {
					case 1:
						a.postArticlePreviewCard(refPost)
					case 2:
						a.postBlogPreviewCard(refPost)
					default:
						if title := strings.TrimSpace(refPost.Title); title != "" {
							ui.Text(title).Style(s.Of(
								s.Font(iui.FontSans), s.FontSize(13.5), s.FontWeight(s.Bold),
								s.TextColor(iui.BaseContent), s.MaxLines(2),
							))
						}
						if content := strings.TrimSpace(refPost.Content); content != "" {
							preview, _ := truncatePostPreview(content, refPost.IsTruncated)
							ui.Text(preview).Style(s.Of(
								s.Font(iui.FontSans), s.FontSize(13), s.LineHeight(1.4),
								s.TextColor(iui.Dim), s.MaxLines(4),
							))
						}
					}
				})
			})
		})
	})
}

// forwardedReferenceCard renders Solian's _ForwardedReferenceCard for quoted /
// forwarded posts inside a post card.
func (a *App) forwardedReferenceCard(p network.Post, now time.Time) {
	ref := p.ForwardedPost
	isGone := p.ForwardedGone

	box := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Padding(10, 12, 12, 12), s.Gap(6),
		s.Radius(iui.RadiusCard), s.Background(iui.Base200),
		s.BorderWidth(1), s.BorderColor(iui.LineSoft), s.Overflow(s.Clip),
	))
	box.Children(func() {
		ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6))).Children(func() {
			iui.GlyphIcon(icons.MaterialRepeat).Element(13).Style(s.Of(s.Width(13), s.Height(13), s.TextColor(iui.Dim)))
			ui.Text(locales.Forwarded()).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(iui.Dim),
			))
		})
		if isGone || ref == nil {
			ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6))).Children(func() {
				iui.GlyphIcon(icons.MaterialVisibilityOff).Element(15).Style(s.Of(s.Width(15), s.Height(15), s.TextColor(iui.Faint)))
				ui.Text(locales.PostReferenceUnavailable()).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(13), s.TextColor(iui.Faint),
				))
			})
			return
		}

		refPost := *ref
		btn := ui.ButtonBase().Label(locales.PostBy(refPost.Publisher.DisplayName())).Style(s.Of(
			s.Direction(s.Vertical), s.Align(s.Stretch), s.Width(s.Fill),
			s.Gap(6), s.Padding(0), s.Background(s.Transparent),
		))
		btn.OnClick(func() { a.openPost(refPost, false) })
		btn.Children(func() {
			ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8))).Children(func() {
				a.avatar(refPost.Publisher, 28)
				accountNameForPublisher(refPost.Publisher, s.Of(
					s.Font(iui.FontSans), s.FontSize(13), s.FontWeight(s.Semibold),
					s.TextColor(iui.BaseContent), s.SingleLine(true),
				))
				ui.Text(relativeTime(ui.Current().Locale(), now, refPost.When())).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(11), s.TextColor(iui.Faint),
				))
			})
			switch refPost.Type {
			case 1:
				a.postArticlePreviewCard(refPost)
			case 2:
				a.postBlogPreviewCard(refPost)
			default:
				if title := strings.TrimSpace(refPost.Title); title != "" {
					ui.Text(title).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(13.5), s.FontWeight(s.Bold),
						s.TextColor(iui.BaseContent),
					))
				}
				if desc := strings.TrimSpace(refPost.Description); desc != "" {
					ui.Text(desc).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.Dim), s.MaxLines(2),
					))
				}
				if content := strings.TrimSpace(refPost.Content); content != "" {
					preview, truncated := truncatePostPreview(content, refPost.IsTruncated)
					a.markdownContent(preview)
					if truncated {
						a.postTruncateHint()
					}
				}
				a.postAttachments(refPost)
			}
		})
	})
}

// postChainedHeadAndChildren renders a chain head post and its chained
// children as one continuous Twitter-style thread (matching Solian's PostItem
// rail + PostChainedSection). Every avatar sits on the same 36px left rail,
// and chains longer than 3 children collapse behind a "Show N more" row.
func (a *App) postChainedHeadAndChildren(p network.Post, now time.Time, isFullPost bool) {
	const collapseThreshold = 3
	expanded := ui.NewSignal(false)

	// Head post with rail extending down from its avatar.
	ui.Row().Style(s.Of(
		s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Stretch), s.Gap(10),
	)).Children(func() {
		ui.Column().Style(s.Of(s.Width(36), s.Align(s.Center), s.NoShrink(true), s.Gap(4))).Children(func() {
			pubBtn := ui.ButtonBase().Label(p.Publisher.DisplayName()).Style(s.Of(
				s.Background(s.Transparent), s.Padding(0), s.NoShrink(true),
			))
			pubBtn.OnClick(func() { a.openPublisher(p.Publisher) })
			pubBtn.Children(func() { a.avatar(p.Publisher, 36) })
			ui.Box().Style(s.Of(
				s.Width(2), s.Grow(1), s.MinHeight(12), s.Radius(1), s.Background(iui.LineSoft),
			))
		})

		ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(8), s.PaddingBottom(8))).Children(func() {
			a.postHeaderWithoutAvatar(p, now, isFullPost)
			if isFullPost && p.Type == 1 {
				if thumb := p.Thumbnail(); thumb != nil && network.AttachmentURL(a.session.server, *thumb) != "" {
					a.singleImage([]network.Attachment{*thumb})
				}
			}
			a.postBody(p, now, isFullPost)
			if p.ForwardedPost != nil || p.ForwardedGone {
				a.forwardedReferenceCard(p, now)
			}
			if p.EmbedView != nil {
				a.postEmbedView(p.EmbedView)
			}
			a.postEmbeds(p)
			a.postMeta(p, now, isFullPost)
			a.postReactionList(p)
		})
	})

	// Chained children continuing the same rail.
	ui.Dynamic(func() {
		children := p.ChainedPosts
		hiddenCount := 0
		if len(children) > collapseThreshold && !expanded.Get() {
			hiddenCount = len(children) - collapseThreshold
			children = children[:collapseThreshold]
		}
		collapsed := hiddenCount > 0

		ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(0))).Children(func() {
			for i, item := range children {
				child := item
				isLast := !collapsed && i == len(children)-1
				a.postChainedChildRow(child, now, isLast)
			}
			if collapsed {
				ui.Row().Style(s.Of(
					s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(10), s.PaddingTop(4),
				)).Children(func() {
					ui.Column().Style(s.Of(s.Width(36), s.Align(s.Center), s.NoShrink(true), s.Gap(4))).Children(func() {
						for range 3 {
							ui.Box().Style(s.Of(s.Width(3), s.Height(3), s.Radius(2), s.Background(iui.LineSoft)))
						}
					})
					btn := ui.ButtonBase().Label(locales.ShowMoreChainedPosts(hiddenCount)).Style(s.Of(
						s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(5),
						s.Padding(4, 10), s.Radius(iui.RadiusCapsule),
						s.Background(s.Transparent), s.TextColor(iui.Primary),
						s.Hover(s.Background(iui.PillBg)),
						iui.ButtonMotion,
					))
					btn.OnClick(func() { expanded.Set(true) })
					btn.Children(func() {
						iui.GlyphIcon(icons.MaterialExpandMore).Element(16).Style(s.Of(s.Width(16), s.Height(16), s.TextColor(iui.Primary)))
						ui.Text(locales.ShowMoreChainedPosts(hiddenCount)).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(12.5), s.FontWeight(s.Semibold), s.TextColor(iui.Primary),
						))
					})
				})
			}
		})
	})
}

func (a *App) postChainedPrecedingRow(parent network.Post, now time.Time) {
	a.postChainedChildRow(parent, now, false)
}

func (a *App) postChainedChildRow(child network.Post, now time.Time, isLast bool) {
	row := ui.Row().Style(s.Of(
		s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Stretch), s.Gap(10),
	))
	row.Children(func() {
		ui.Column().Style(s.Of(s.Width(36), s.Align(s.Center), s.NoShrink(true), s.Gap(4))).Children(func() {
			pubBtn := ui.ButtonBase().Label(child.Publisher.DisplayName()).Style(s.Of(
				s.Background(s.Transparent), s.Padding(0), s.NoShrink(true),
			))
			pubBtn.OnClick(func() { a.openPublisher(child.Publisher) })
			pubBtn.Children(func() { a.avatar(child.Publisher, 36) })
			if !isLast {
				ui.Box().Style(s.Of(
					s.Width(2), s.Grow(1), s.MinHeight(12), s.Radius(1), s.Background(iui.LineSoft),
				))
			}
		})

		padBottom := float32(8)
		if isLast {
			padBottom = 0
		}
		col := ui.Column().Style(s.Of(
			s.Grow(1), s.MinWidth(0), s.Gap(6), s.PaddingBottom(padBottom),
		))
		col.OnClick(func() { a.openPost(child, false) })
		col.Children(func() {
			a.postHeaderWithoutAvatar(child, now, false)
			a.postBody(child, now, false)
			if child.ForwardedPost != nil || child.ForwardedGone {
				a.forwardedReferenceCard(child, now)
			}
			if child.EmbedView != nil {
				a.postEmbedView(child.EmbedView)
			}
			a.postEmbeds(child)
			a.postMeta(child, now, false)
			a.postReactionList(child)
		})
	})
}

func (a *App) postHeaderWithoutAvatar(p network.Post, now time.Time, isFullPost bool) {
	c := ui.Current()
	locale := c.Locale()
	pub := p.Publisher
	name := pub.DisplayName()
	handle := pub.Handle()
	when := p.When()

	ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(4))).Children(func() {
		if p.BoostedBy != nil {
			boosterHandle := p.BoostedBy.Handle()
			if boosterHandle == "" {
				boosterHandle = p.BoostedBy.DisplayName()
			}
			ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(5),
			)).Children(func() {
				iui.GlyphIcon(icons.MaterialRepeat).Element(13).Style(s.Of(s.Width(13), s.Height(13), s.TextColor(iui.Dim)))
				ui.Text(locales.BoostedBy(boosterHandle)).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(11.5), s.TextColor(iui.Dim), s.SingleLine(true),
				))
			})
		}

		ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Start), s.Gap(8),
		)).Children(func() {
			ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
				ui.Row().Style(s.Of(
					s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), s.MinWidth(0),
				)).Children(func() {
					nameBtn := ui.ButtonBase().Label(name).Style(s.Of(
						s.Background(s.Transparent), s.Padding(0), s.MinWidth(0),
					))
					nameBtn.OnClick(func() { a.openPublisher(pub) })
					nameBtn.Children(func() {
						accountNameForPublisher(pub, s.Of(
							s.Font(iui.FontSans), s.FontSize(14), s.FontWeight(s.Semibold),
							s.TextColor(iui.BaseContent), s.SingleLine(true),
						))
					})
					if p.Realm != nil {
						realm := *p.Realm
						iui.GlyphIcon(icons.MaterialChevronRight).Element(14).Style(s.Of(s.Width(14), s.Height(14), s.TextColor(iui.Faint), s.NoShrink(true)))
						realmBtn := ui.ButtonBase().Label(realm.DisplayName()).Style(s.Of(
							s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(5),
							s.Padding(2, 8), s.Radius(iui.RadiusCapsule),
							s.Background(iui.PillBg.Alpha(0.75)), s.NoShrink(true),
							s.Hover(s.Background(iui.Base300)),
							iui.ButtonMotion,
						))
						realmBtn.OnClick(func() { a.openRealm(realm) })
						realmBtn.Children(func() {
							ui.Text(realm.DisplayName()).Style(s.Of(
								s.Font(iui.FontSans), s.FontSize(11.5), s.FontWeight(s.Medium),
								s.TextColor(iui.Dim), s.NoWrap(true),
							))
						})
					} else if handle != "" {
						pill := ui.Box().Style(s.Of(
							s.Padding(2, 8), s.Radius(iui.RadiusCapsule),
							s.Background(iui.PillBg.Alpha(0.75)), s.NoShrink(true),
						))
						pill.Children(func() {
							ui.Text(handle).Style(s.Of(
								s.Font(iui.FontSans), s.FontSize(11.5), s.TextColor(iui.Dim), s.NoWrap(true),
							))
						})
					}
				})
				timeLabel := relativeTime(locale, now, when)
				if isFullPost {
					timeLabel = absoluteTime(locale, when)
				}
				ui.Text(timeLabel).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(11.5), s.TextColor(iui.Faint),
				)).Tooltip(absoluteTime(locale, when))
			})
			moreBtn := iui.IconButton(locales.More(), iui.GlyphIcon(icons.MaterialMoreHoriz), iui.ButtonOptions{
				Kind: iui.KindQuiet,
				Size: iui.SizeXSmall,
			})
			moreBtn.Menu(func(m *ui.Menu) { a.postMenuItems(m, p) })
		})
	})
}

// postReplyPreviewFooter renders the compact reply bar at the bottom of a feed
// post card when RepliesCount > 0 (matching Solian's PostReplyPreview).
func (a *App) postReplyPreviewFooter(p network.Post) {
	btn := ui.ButtonBase().Label(locales.Replies(p.RepliesCount)).Style(s.Of(
		s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center),
		s.Justify(s.SpaceBetween), s.Padding(8, 12),
		s.Radius(iui.RadiusControl), s.Background(iui.Base200.Alpha(0.7)),
		s.BorderWidth(1), s.BorderColor(iui.LineSoft),
		s.Hover(s.Background(iui.Base200)), cardMotion,
	))
	btn.OnClick(func() { a.openPost(p, false) })
	btn.Children(func() {
		ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6))).Children(func() {
			iui.GlyphIcon(icons.MaterialChatBubble).Element(14).Style(s.Of(s.Width(14), s.Height(14), s.TextColor(iui.Dim)))
			ui.Text(locales.Replies(p.RepliesCount)).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(12.5), s.FontWeight(s.Semibold),
				s.TextColor(iui.BaseContent),
			))
		})
		iui.GlyphIcon(icons.MaterialChevronRight).Element(16).Style(s.Of(s.Width(16), s.Height(16), s.TextColor(iui.Faint)))
	})
}

// avatar shows the publisher's picture over the IslandUI initials avatar.
func (a *App) avatar(p *network.Publisher, size float32) {
	name := p.DisplayName()
	// Size the avatar to the requested diameter: the preset buckets round
	// 24/32/34 up to 28/36 and overflow the holder.
	opts := iui.AvatarOptions{SizePx: size}
	holder := ui.Box().Style(s.Of(s.Width(size), s.Height(size), s.NoShrink(true)))
	holder.Children(func() {
		remoteAvatar(name, network.PublisherAvatarURL(a.session.server, p), opts)
	})
}

func (a *App) postAttachments(p network.Post) {
	c := ui.Current()
	locale := c.Locale()
	var images, files []network.Attachment
	for _, att := range p.Attachments {
		if att.IsImage() && network.AttachmentURL(a.session.server, att) != "" {
			images = append(images, att)
		} else if !att.IsImage() {
			files = append(files, att)
		}
	}
	switch len(images) {
	case 0:
	case 1:
		a.singleImage(images)
	default:
		a.imageCarousel(images)
	}
	if len(files) > 0 {
		ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Width(s.Fill), s.Wrap(true), s.GapX(6), s.GapY(6),
		)).Children(func() {
			for _, f := range files {
				iui.Chip(attachmentLabel(locale, f))
			}
		})
	}
}

// imageCardLabel names an image attachment's card for assistive technology.
func imageCardLabel(locale string, att network.Attachment) string {
	msgs := locales.In(locale)
	name := strings.TrimSpace(att.Name)
	if name == "" {
		name = msgs.AttachmentFallbackName()
	}
	return msgs.ViewImage(name)
}

// imageLayers paints an image attachment's card: its BlurHash backdrop until
// the picture comes, then the picture over it, fitted as fit says.
func (a *App) imageLayers(att network.Attachment, fit ui.Fit, maxSide int) {
	url := network.AttachmentURL(a.session.server, att)
	bh := att.BlurHash()
	if bh != "" {
		ui.Box().Style(s.Of(
			s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Bottom(0),
		)).Children(func() {
			netimage.BlurhashImage(bh)
		})
	}
	ui.Box().Style(s.Of(
		s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Bottom(0),
	)).Children(func() {
		pic := netimage.Image(url, netimage.Options{
			Placeholder: iui.Base300,
			Fit:         fit,
			MaxSide:     maxSide,
			Blurhash:    bh,
		})
		pic.Style(s.Of(s.Width(s.Fill), s.Height(s.Fill)))
	})
}

// singleImage draws a lone picture as Solian does: fit to its aspect ratio
// within 300 DIPs tall for landscape pictures and 380 for portrait ones,
// contained in its box over the BlurHash backdrop so nothing is cropped, and
// left-aligned so a vertical picture keeps its own narrower width.
func (a *App) singleImage(images []network.Attachment) {
	att := images[0]
	ratio := network.ImageRatio(att)
	maxHeight := float32(380)
	if ratio > 1 {
		maxHeight = 300
	}
	locale := ui.Current().Locale()
	btn := ui.ButtonBase().Label(imageCardLabel(locale, att)).Style(s.Of(
		s.AspectRatio(ratio), s.MaxHeight(maxHeight),
		s.Radius(iui.RadiusInput), s.Overflow(s.Clip), s.Background(iui.Base300),
		s.Padding(0),
	))
	btn.OnClick(func() { a.openLightbox(images, 0) })
	btn.Children(func() {
		a.imageLayers(att, ui.Contain, 1400)
	})
}

// imageCarousel draws a post's pictures as Solian's contained carousel: a
// snapping horizontal strip at the pictures' common aspect ratio, with each
// card taking 75% of the width so the next peeks in from the right. Clicking
// a card opens the lightbox on that picture.
func (a *App) imageCarousel(images []network.Attachment) {
	locale := ui.Current().Locale()
	msgs := locales.In(locale)
	iui.Carousel(iui.CarouselOptions{
		Gap:          8,
		Fraction:     0.75,
		MaxItemWidth: 640,
		AspectRatio:  carouselRatio(images),
		MaxHeight:    560,
		Radius:       iui.RadiusInput,
		Background:   iui.Base300,
		FadeColor:    iui.CardBg,
		PrevLabel:    msgs.PreviousImage(),
		NextLabel:    msgs.NextImage(),
	}, len(images), func(i int) ui.Element {
		att := images[i]
		idx := i
		btn := ui.ButtonBase().Label(imageCardLabel(locale, att)).Style(s.Of(
			s.Width(s.Fill), s.Height(s.Fill), s.Padding(0), s.Background(s.Transparent),
		))
		btn.OnClick(func() { a.openLightbox(images, idx) })
		btn.Children(func() {
			a.imageLayers(att, ui.Cover, 900)
		})
		return btn
	})
}

// carouselRatio picks the height the attachment carousel shares, as Solian's
// CloudFileList: the most common of the pictures' aspect ratios, rounded to
// the nearest standard ratio within 0.05 so mixed pictures settle on one
// shape, with the median breaking a tie. Pictures without dimensions fall
// back to 4:3.
func carouselRatio(images []network.Attachment) float32 {
	ratios := make([]float32, 0, len(images))
	for _, att := range images {
		if att.Width > 0 && att.Height > 0 {
			ratios = append(ratios, float32(att.Width/att.Height))
		}
	}
	if len(ratios) == 0 {
		return 4.0 / 3.0
	}
	if len(ratios) == 1 {
		return ratios[0]
	}
	standard := []float32{
		1, 4.0 / 3.0, 3.0 / 2.0, 16.0 / 9.0, 5.0 / 3.0, 5.0 / 4.0,
		7.0 / 5.0, 9.0 / 16.0, 2.0 / 3.0, 3.0 / 4.0, 4.0 / 5.0,
	}
	counts := make(map[float32]int, len(ratios))
	for _, r := range ratios {
		closest := r
		minDiff := float32(1e9)
		for _, std := range standard {
			diff := r - std
			if diff < 0 {
				diff = -diff
			}
			if diff < minDiff && diff <= 0.05 {
				minDiff = diff
				closest = std
			}
		}
		counts[closest]++
	}
	maxCount := 0
	var most []float32
	for r, n := range counts {
		switch {
		case n > maxCount:
			maxCount = n
			most = []float32{r}
		case n == maxCount:
			most = append(most, r)
		}
	}
	slices.Sort(most)
	mid := len(most) / 2
	if len(most)%2 == 1 {
		return most[mid]
	}
	return (most[mid-1] + most[mid]) / 2
}

func visibilityLabel(v int) string {
	switch v {
	case 1:
		return locales.PostVisibilityFriends()
	case 2:
		return locales.PostVisibilityUnlisted()
	case 3:
		return locales.PostVisibilityPrivate()
	case 4:
		return locales.PostVisibilityCloseFriends()
	case 5:
		return locales.PostVisibilityQuitePublic()
	default:
		return ""
	}
}

// postMeta draws the metadata lines under a post's content (matching Solian's
// PostBody metadataChildren): pinned, tags, categories, edited, visibility,
// awards, views (detail), featured dates, and fediverse indicator.
func (a *App) postMeta(p network.Post, now time.Time, isFullPost bool) {
	c := ui.Current()
	metaRow := func(icon iui.Icon, text string) {
		ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6),
		)).Children(func() {
			icon.Element(14).Style(s.Of(s.Width(14), s.Height(14), s.TextColor(iui.Faint)))
			ui.Text(text).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.Faint),
			))
		})
	}

	if p.PinMode != nil {
		metaRow(iui.FilledGlyphIcon(icons.MaterialStar), locales.PinnedPost())
	}

	if len(p.Tags) > 0 {
		shown := p.Tags
		extra := 0
		if !isFullPost && len(shown) > 3 {
			extra = len(shown) - 3
			shown = shown[:3]
		}
		ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Width(s.Fill), s.Wrap(true),
			s.Align(s.Center), s.GapX(8), s.GapY(4),
		)).Children(func() {
			iui.GlyphIcon(icons.MaterialSell).Element(14).Style(s.Of(s.Width(14), s.Height(14), s.TextColor(iui.Dim)))
			for _, tag := range shown {
				tg := tag
				label := strings.TrimSpace(tg.Name)
				if label == "" {
					label = strings.TrimSpace(tg.Slug)
				}
				if label == "" {
					continue
				}
				tagText := "#" + strings.TrimPrefix(label, "#")
				tagBtn := ui.ButtonBase().Label(tagText).Style(s.Of(
					s.Background(s.Transparent), s.Padding(2, 4), s.Radius(iui.RadiusMark),
					s.Hover(s.Background(iui.PillBg)),
					iui.ButtonMotion,
				))
				tagBtn.OnClick(func() { a.openTag(tg) })
				tagBtn.Children(func() {
					ui.Text(tagText).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(13.5), s.TextColor(iui.Dim),
					))
				})
			}
			if extra > 0 {
				ui.Textf("+%d", extra).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.Faint),
				))
			}
		})
	}

	if len(p.Categories) > 0 {
		shown := p.Categories
		extra := 0
		if !isFullPost && len(shown) > 2 {
			extra = len(shown) - 2
			shown = shown[:2]
		}
		ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Width(s.Fill), s.Wrap(true),
			s.Align(s.Center), s.GapX(8), s.GapY(4),
		)).Children(func() {
			iui.GlyphIcon(icons.MaterialCategory).Element(14).Style(s.Of(s.Width(14), s.Height(14), s.TextColor(iui.Dim)))
			for _, catItem := range shown {
				cat := catItem
				label := strings.TrimSpace(cat.Name)
				if label == "" {
					label = strings.TrimSpace(cat.Slug)
				}
				if label == "" {
					continue
				}
				catBtn := ui.ButtonBase().Label(label).Style(s.Of(
					s.Background(s.Transparent), s.Padding(2, 4), s.Radius(iui.RadiusMark),
					s.Hover(s.Background(iui.PillBg)),
					iui.ButtonMotion,
				))
				catBtn.OnClick(func() { a.openCategory(cat) })
				catBtn.Children(func() {
					ui.Text(label).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(13.5), s.TextColor(iui.Dim),
					))
				})
			}
			if extra > 0 {
				ui.Textf("+%d", extra).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.Faint),
				))
			}
		})
	}

	if p.EditedAt != nil {
		when := relativeTime(c.Locale(), now, *p.EditedAt)
		if isFullPost {
			when = absoluteTime(c.Locale(), *p.EditedAt)
		}
		metaRow(iui.GlyphIcon(icons.MaterialEdit), locales.EditedAt(when))
	}
	if p.Visibility != 0 {
		if label := visibilityLabel(p.Visibility); label != "" {
			metaRow(iui.GlyphIcon(icons.MaterialLock), label)
		}
	}
	if p.AwardedScore != 0 {
		metaRow(iui.GlyphIcon(icons.MaterialWorkspacePremium), locales.AwardPoints(p.AwardedScore))
	}
	if p.ViewsTotal != 0 && isFullPost {
		metaRow(iui.GlyphIcon(icons.MaterialVisibility), locales.PostViewsCount(p.ViewsTotal))
	}
	if len(p.FeaturedRecords) > 0 {
		dates := make([]string, 0, len(p.FeaturedRecords))
		for _, rec := range p.FeaturedRecords {
			ts := rec.CreatedAt
			if rec.FeaturedAt != nil {
				ts = *rec.FeaturedAt
			}
			if !ts.IsZero() {
				dates = append(dates, ts.Format("2006/01/02"))
			}
		}
		if len(dates) > 0 {
			metaRow(iui.GlyphIcon(icons.MaterialHighlight), locales.PostFeaturedOn(strings.Join(dates, ", ")))
		}
	}
	if p.FediverseURI != nil && strings.TrimSpace(*p.FediverseURI) != "" {
		metaRow(iui.GlyphIcon(icons.MaterialTravelExplore), locales.FediversePostDescribe())
	}
}
