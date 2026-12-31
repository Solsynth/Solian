package app

import (
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf/blueprints/iui"
	s "src.solsynth.dev/islandui/iuf/style"
	"src.solsynth.dev/islandui/iuf/ui"
	"src.solsynth.dev/islandui/iuf/ui/netimage"
)

var cardMotion = ui.Animate(&ui.Transition{
	Animation: ui.Animation{Duration: iui.DurationBase, Ease: iui.EaseOut},
	Colors:    true,
	Shadow:    true,
	Radius:    true,
})

// postCard is one post in the feed: a Solian card on CardBg, with the
// author, the post's Markdown, media and the reaction pill.
func (a *App) postCard(p network.Post) {
	a.postCardWithBg(p, iui.CardBg)
}

func (a *App) postCardWithBg(p network.Post, bg s.Color) {
	now := ui.Current().Now()
	if isCompactPost(p) {
		a.compactPostCard(p, now, bg)
		return
	}
	link := network.PostWebURL(p)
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
	card.ContextMenu(func(m *ui.Menu) {
		m.Item(locales.CopyLink()).OnClick(func() { ui.Current().WriteClipboard(link) })
		m.Item(locales.OpenInSolian()).OnClick(func() { ui.Current().OpenURL(link) })
	})
	card.Children(func() {
		a.postHeader(p, now)
		if title := strings.TrimSpace(p.Title); title != "" {
			ui.Text(title).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(16), s.FontWeight(s.Bold),
				s.LineHeight(1.35), s.LetterSpacing(-0.2), s.TextColor(iui.BaseContent),
			))
		}
		if strings.TrimSpace(p.Content) != "" {
			iui.MarkdownContent(p.Content, a.md)
		}
		a.postAttachments(p)
		a.postMeta(p, now)
		a.reactionPill()
	})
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
				ui.Text(name).Style(s.Of(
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
// pane, including engagement counts (replies, boosts, upvotes, views).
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
	card.Children(func() {
		a.postHeader(p, now)
		if title := strings.TrimSpace(p.Title); title != "" {
			ui.Text(title).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(18), s.FontWeight(s.Bold),
				s.LineHeight(1.35), s.LetterSpacing(-0.2), s.TextColor(iui.BaseContent),
			))
		}
		if strings.TrimSpace(p.Content) != "" {
			iui.MarkdownContent(p.Content, a.md)
		}
		a.postAttachments(p)
		a.postMeta(p, now)
		ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center),
			s.Gap(16), s.PaddingTop(4),
		)).Children(func() {
			a.reactionPill()
			stat := func(icon *ui.SVG, n int) {
				if n <= 0 {
					return
				}
				ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4))).Children(func() {
					ui.Icon(icon).Style(s.Of(s.Width(14), s.Height(14), s.TextColor(iui.Faint)))
					ui.Textf("%d", n).Style(s.Of(s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.Faint)))
				})
			}
			stat(iui.ReplyIcon, p.RepliesCount)
			stat(iui.BoostIcon, p.BoostCount)
			stat(iui.UpvoteIcon, p.Upvotes)
			stat(iui.ViewIcon, p.ViewsTotal)
		})
	})
}

// isCompactPost matches Solian's quiet text-only card: a short single-line
// status without a title, media, labels or edits.
func isCompactPost(p network.Post) bool {
	if strings.TrimSpace(p.Title) != "" || len(p.Attachments) > 0 ||
		len(p.Categories) > 0 || len(p.Tags) > 0 || p.EditedAt != nil {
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
	link := network.PostWebURL(p)
	name := p.Publisher.DisplayName()
	card := ui.Column().BaseStyle(s.Of(
		s.Width(s.Fill), s.Padding(12, 16), s.Gap(6),
		s.Radius(iui.RadiusCard), s.Background(bg),
		s.Font(iui.FontSans), s.TextColor(iui.BaseContent),
		s.Hover(s.Background(iui.CardBgHover)),
		cardMotion,
	)).Role(ui.RoleArticle).Label(locales.PostBy(name))
	card.OnClick(func() { a.openPost(p, false) })
	card.ContextMenu(func(m *ui.Menu) {
		m.Item(locales.CopyLink()).OnClick(func() { ui.Current().WriteClipboard(link) })
		m.Item(locales.OpenInSolian()).OnClick(func() { ui.Current().OpenURL(link) })
	})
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
					ui.Text(name).Style(s.Of(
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

func (a *App) postHeader(p network.Post, now time.Time) {
	c := ui.Current()
	locale := c.Locale()
	pub := p.Publisher
	name := pub.DisplayName()
	handle := pub.Handle()
	when := p.When()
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
					ui.Text(name).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(14), s.FontWeight(s.Semibold),
						s.TextColor(iui.BaseContent), s.SingleLine(true),
					))
				})
				if handle != "" {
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
			ui.Text(relativeTime(locale, now, when)).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(11.5), s.TextColor(iui.Faint),
			)).Tooltip(absoluteTime(locale, when))
		})
		iui.IconButton(locales.More(), iui.MoreHorizIcon, iui.ButtonOptions{
			Kind: iui.KindQuiet,
			Size: iui.SizeXSmall,
		})
	})
}

// avatar shows the publisher's picture over the IslandUI initials avatar.
func (a *App) avatar(p *network.Publisher, size float32) {
	name := p.DisplayName()
	var opts iui.AvatarOptions
	switch size {
	case 48:
		opts.Size = iui.AvatarLg
	case 28:
		opts.Size = iui.AvatarSm
	default:
		opts.Size = iui.AvatarMd
	}
	holder := ui.Box().Style(s.Of(s.Width(size), s.Height(size), s.NoShrink(true)))
	holder.Children(func() {
		remoteAvatar(name, network.PublisherAvatarURL(a.server, p), opts)
	})
}

func (a *App) postAttachments(p network.Post) {
	c := ui.Current()
	locale := c.Locale()
	var images, files []network.Attachment
	for _, att := range p.Attachments {
		if att.IsImage() && network.AttachmentURL(a.server, att) != "" {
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
	url := network.AttachmentURL(a.server, att)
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

// singleImage draws a lone picture as Solian does: bounded to 300 DIPs tall
// for landscape pictures and 380 for portrait ones, contained in its box over
// the BlurHash backdrop so nothing is cropped.
func (a *App) singleImage(images []network.Attachment) {
	att := images[0]
	ratio := network.ImageRatio(att)
	maxHeight := float32(380)
	if ratio > 1 {
		maxHeight = 300
	}
	locale := ui.Current().Locale()
	btn := ui.ButtonBase().Label(imageCardLabel(locale, att)).Style(s.Of(
		s.Width(s.Fill), s.AspectRatio(ratio), s.MaxHeight(maxHeight),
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

// postMeta draws the category and edited lines under a post's content.
func (a *App) postMeta(p network.Post, now time.Time) {
	c := ui.Current()
	if len(p.Categories) > 0 || len(p.Tags) > 0 {
		ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Width(s.Fill), s.Wrap(true),
			s.Align(s.Center), s.GapX(12), s.GapY(6),
		)).Children(func() {
			for _, c := range p.Categories {
				cat := c
				label := strings.TrimSpace(cat.Name)
				if label == "" {
					label = strings.TrimSpace(cat.Slug)
				}
				if label == "" {
					continue
				}
				catBtn := ui.ButtonBase().Label(label).Style(s.Of(
					s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(5),
					s.Background(s.Transparent), s.Padding(2, 4), s.Radius(iui.RadiusMark),
					s.Hover(s.Background(iui.PillBg)),
				))
				catBtn.OnClick(func() { a.openCategory(cat) })
				catBtn.Children(func() {
					ui.Icon(iui.CategoryIcon).Style(s.Of(s.Width(15), s.Height(15), s.TextColor(iui.Dim)))
					ui.Text(label).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(14), s.TextColor(iui.Dim),
					))
				})
			}
			for _, tag := range p.Tags {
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
				))
				tagBtn.OnClick(func() { a.openTag(tg) })
				tagBtn.Children(func() {
					ui.Text(tagText).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(14), s.TextColor(iui.Dim),
					))
				})
			}
		})
	}
	if p.EditedAt != nil {
		ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(5),
		)).Children(func() {
			ui.Icon(iui.EditIcon).Style(s.Of(s.Width(14), s.Height(14), s.TextColor(iui.Faint)))
			ui.Text(locales.EditedAt(relativeTime(c.Locale(), now, *p.EditedAt))).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(13.5), s.TextColor(iui.Faint),
			))
		})
	}
}

// reactionPill is the capsule under a post that opens reactions; the port is
// read-only, so it is present for the frame's look and announces itself.
func (a *App) reactionPill() {
	btn := ui.ButtonBase().Label(locales.Reactions()).Tooltip(locales.Reactions()).Style(s.Of(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Center), s.Gap(6),
		s.Width(s.Fit), s.Height(30), s.Padding(0, 12), s.NoShrink(true),
		s.Radius(iui.RadiusCapsule), s.Background(iui.PillBg.Alpha(0.75)), s.TextColor(iui.Dim),
		s.Font(iui.FontSans), s.FontSize(13.5), s.FontWeight(s.Medium),
		s.Hover(s.Background(iui.Base300), s.TextColor(iui.BaseContent)),
		s.Pressed(s.Background(iui.Base300)),
		cardMotion,
	))
	btn.Children(func() {
		ui.Icon(iui.SmilePlusIcon).Style(s.Of(s.Width(15), s.Height(15)))
		ui.Text(locales.Reactions())
	})
}
