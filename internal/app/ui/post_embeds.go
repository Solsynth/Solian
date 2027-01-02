package ui

import (
	"context"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf/blueprints/iui"
	"src.solsynth.dev/islandui/iuf/icons"
	s "src.solsynth.dev/islandui/iuf/style"
	"src.solsynth.dev/islandui/iuf/ui"
	"src.solsynth.dev/islandui/iuf/ui/netimage"
)

// EmbedSource optionally loads remote data for structured post embeds
// (surveys, funds, calendar events).
type EmbedSource interface {
	GetSurvey(ctx context.Context, id string) (network.SurveySummary, error)
	GetFund(ctx context.Context, id string) (network.WalletFund, error)
	GetCalendarEvent(ctx context.Context, id string) (network.CalendarEventSummary, error)
}

var (
	wktPointRe       = regexp.MustCompile(`POINT\s*\(\s*([+-]?\d+(?:\.\d+)?)\s+([+-]?\d+(?:\.\d+)?)\s*\)`)
	standalonePostRe = regexp.MustCompile(`^\s*(?:https?://(?:www\.)?solian\.app/posts/|solian://posts/)([0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12})/?\s*$`)
)

// extractStandalonePostLinks returns deduplicated post UUIDs referenced on
// standalone lines in a post's content (matching Solian's PostLinkEmbedSyntax).
func extractStandalonePostLinks(content string) []string {
	if strings.TrimSpace(content) == "" {
		return nil
	}
	var out []string
	seen := map[string]bool{}
	for _, line := range strings.Split(content, "\n") {
		m := standalonePostRe.FindStringSubmatch(line)
		if len(m) < 2 {
			continue
		}
		id := m[1]
		if !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out
}

// postEmbeds renders Solian's EmbedListWidget (link embeds with expand/collapse,
// work_status, location, survey, fund, calendar_event, notable_day) plus
// inline PostLinkEmbed cards for standalone solian.app/posts/<uuid> links.
func (a *App) postEmbeds(p network.Post) {
	a.embedList(p.VisibleLinkEmbeds(), p.RawEmbeds(), p.Content, p.ID)
}

// chatMessageEmbeds renders Solian's EmbedListWidget for a chat message's
// meta["embeds"] (link cards, surveys, funds, locations, calendar events,
// notable days, work statuses) plus standalone post link cards.
func (a *App) chatMessageEmbeds(m network.ChatMessage) {
	ui.Box().Style(s.Of(s.Width(s.Fill), s.MaxWidth(480))).Children(func() {
		a.embedList(m.LinkEmbeds(), m.RawEmbeds(), m.Content, "")
	})
}

func (a *App) embedList(links []network.PostLinkEmbed, rawEmbeds []map[string]any, content, selfPostID string) {
	postLinks := extractStandalonePostLinks(content)
	if len(links) == 0 && len(rawEmbeds) == 0 && len(postLinks) == 0 {
		return
	}

	ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(8))).Children(func() {
		if len(links) > 0 {
			a.postLinkEmbedsSection(links)
		}
		for _, emb := range rawEmbeds {
			typ, _ := emb["type"].(string)
			switch typ {
			case "work_status":
				a.workStatusEmbedCard(emb)
			case "location":
				a.locationEmbedCard(emb)
			case "survey":
				a.surveyEmbedCard(emb)
			case "fund":
				a.fundEmbedCard(emb)
			case "calendar_event":
				a.calendarEventEmbedCard(emb)
			case "notable_day":
				a.notableDayEmbedCard(emb)
			}
		}
		for _, id := range postLinks {
			if selfPostID != "" && id == selfPostID {
				continue
			}
			a.inlinePostLinkEmbedCard(id)
		}
	})
}

// postLinkEmbedsSection renders Solian's collapsible/expandable link embeds
// block (header with count + Expand/Collapse toggle, compact card when
// collapsed, full card(s) when expanded).
func (a *App) postLinkEmbedsSection(links []network.PostLinkEmbed) {
	expanded := ui.NewSignal(len(links) == 1 || a.LinkCollapseMode() != "collapse")

	ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(6))).Children(func() {
		header := ui.ButtonBase().Label(locales.EmbedLinks(len(links))).Style(s.Of(
			s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center),
			s.Justify(s.SpaceBetween), s.Padding(4, 8), s.Radius(iui.RadiusMark),
			s.Background(s.Transparent), s.Hover(s.Background(iui.PillBg.Alpha(0.6))),
			iui.ButtonMotion,
		))
		header.OnClick(func() { expanded.Set(!expanded.Peek()) })
		header.Children(func() {
			ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6))).Children(func() {
				iui.GlyphIcon(icons.MaterialLink).Element(15).Style(s.Of(s.Width(15), s.Height(15), s.TextColor(iui.Dim)))
				ui.Text(locales.EmbedLinks(len(links))).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(12.5), s.FontWeight(s.Medium), s.TextColor(iui.Dim),
				))
			})
			ui.Dynamic(func() {
				lbl := locales.EmbedExpand()
				if expanded.Get() {
					lbl = locales.EmbedCollapse()
				}
				ui.Text(lbl).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(iui.Primary),
				))
			})
		})

		ui.Dynamic(func() {
			wrap := ui.Box().Style(s.Of(
				s.Width(s.Fill), iui.ContentMotion,
				s.Enter(s.Opacity(0), s.Y(4)),
			))
			wrap.Children(func() {
				if !expanded.Get() {
					a.postLinkEmbedCompactCard(links[0])
					return
				}
				if len(links) == 1 {
					a.postLinkEmbedFullCard(links[0])
					return
				}
				ui.Row().Style(s.Of(
					s.Direction(s.Horizontal), s.Width(s.Fill), s.Wrap(true), s.GapX(8), s.GapY(8),
				)).Children(func() {
					for _, emb := range links {
						ui.Box().Style(s.Of(s.Width(210), s.NoShrink(true))).Children(func() {
							a.postLinkEmbedFullCard(emb)
						})
					}
				})
			})
		})
	})
}

func resolveFaviconURL(linkURL, faviconURL string) string {
	fav := strings.TrimSpace(faviconURL)
	if fav == "" {
		return ""
	}
	if strings.HasPrefix(fav, "//") {
		return "https:" + fav
	}
	if strings.HasPrefix(fav, "/") {
		if u, err := url.Parse(strings.TrimSpace(linkURL)); err == nil && u.Host != "" {
			return u.Scheme + "://" + u.Host + fav
		}
	}
	return fav
}

func (a *App) postLinkEmbedCompactCard(emb network.PostLinkEmbed) {
	linkURL := strings.TrimSpace(emb.URL)
	if linkURL == "" {
		return
	}
	host := uriHost(linkURL)
	title := strings.TrimSpace(emb.Title)
	if title == "" {
		title = host
	}
	imgURL := strings.TrimSpace(emb.ImageURL)
	if imgURL == strings.TrimSpace(emb.FaviconURL) {
		imgURL = ""
	}
	favURL := resolveFaviconURL(linkURL, emb.FaviconURL)

	btn := ui.ButtonBase().Label(title).Style(s.Of(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Width(s.Fill),
		s.Radius(iui.RadiusControl), s.Background(iui.Base200), s.Overflow(s.Clip),
		s.Padding(0), s.Hover(s.Background(iui.Base300)), cardMotion,
	))
	btn.OnClick(func() { ui.Current().OpenURL(linkURL) })
	btn.Children(func() {
		if imgURL != "" {
			pic := netimage.Image(imgURL, netimage.Options{
				Placeholder: iui.Base300,
				Fit:         ui.Cover,
				MaxSide:     240,
			})
			pic.Style(s.Of(s.Width(58), s.Height(58), s.NoShrink(true)))
		}
		ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Padding(8, 12), s.Gap(3))).Children(func() {
			ui.Text(title).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(13), s.FontWeight(s.Semibold),
				s.TextColor(iui.BaseContent), s.SingleLine(true),
			))
			ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(5))).Children(func() {
				if favURL != "" {
					fav := netimage.Image(favURL, netimage.Options{
						Placeholder: iui.Base300,
						Fit:         ui.Cover,
						MaxSide:     48,
					})
					fav.Style(s.Of(s.Width(12), s.Height(12), s.Radius(2), s.NoShrink(true)))
				}
				ui.Text(host).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(11), s.TextColor(iui.Faint), s.SingleLine(true),
				))
			})
		})
	})
}

func (a *App) postLinkEmbedFullCard(emb network.PostLinkEmbed) {
	linkURL := strings.TrimSpace(emb.URL)
	if linkURL == "" {
		return
	}
	host := uriHost(linkURL)
	siteName := strings.TrimSpace(emb.SiteName)
	if siteName == "" {
		siteName = host
	}
	title := strings.TrimSpace(emb.Title)
	desc := strings.TrimSpace(emb.Description)
	imgURL := strings.TrimSpace(emb.ImageURL)
	if imgURL == strings.TrimSpace(emb.FaviconURL) {
		imgURL = ""
	}
	favURL := resolveFaviconURL(linkURL, emb.FaviconURL)

	// Load the embed image once and infer square vs landscape aspect ratio
	// from its decoded dimensions (matching Solian's EmbedLinkWidget
	// _checkIfSquare: 0.9..1.1 renders as a 100×100 leading thumbnail, while
	// landscape/OG images render full-bleed at 2:1 capped at 320 DIP).
	var imgSrc ui.Reader[ui.ImageSource]
	if imgURL != "" {
		imgSrc = netimage.Load(imgURL, netimage.Options{MaxSide: 1200})
	}
	isSquare := func() bool {
		if imgSrc == nil {
			return false
		}
		if bm, ok := imgSrc.Get().(*ui.Bitmap); ok && bm != nil {
			w, h := bm.Size()
			if w > 0 && h > 0 {
				ar := float64(w) / float64(h)
				return ar >= 0.9 && ar <= 1.1
			}
		}
		return false
	}

	renderImage := func(style s.Attr) {
		box := ui.Box().Style(s.Of(style, s.Background(iui.Base300), s.Overflow(s.Clip)))
		box.Children(func() {
			ui.Dynamic(func() {
				if imgSrc == nil {
					return
				}
				if bm, ok := imgSrc.Get().(*ui.Bitmap); ok && bm != nil {
					ui.Image(bm).Fit(ui.Cover).Style(s.Of(s.Width(s.Fill), s.Height(s.Fill)))
				}
			})
		})
	}

	label := title
	if label == "" {
		label = siteName
	}

	renderBody := func(square bool) {
		titleLines := 2
		descLines := 2
		if square {
			titleLines = 1
			descLines = 1
		}
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(12), s.Gap(6))).Children(func() {
			// Site row: 16px favicon (or link icon) + site name + open-in-new icon.
			ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(8),
			)).Children(func() {
				if favURL != "" {
					fav := netimage.Image(favURL, netimage.Options{
						Placeholder: iui.Base300,
						Fit:         ui.Cover,
						MaxSide:     48,
					})
					fav.Style(s.Of(s.Width(16), s.Height(16), s.Radius(4), s.NoShrink(true)))
				} else {
					iui.GlyphIcon(icons.MaterialLink).Element(16).Style(s.Of(s.Width(16), s.Height(16), s.TextColor(iui.Dim), s.NoShrink(true)))
				}
				ui.Text(siteName).Style(s.Of(
					s.Grow(1), s.MinWidth(0), s.Font(iui.FontSans), s.FontSize(12),
					s.TextColor(iui.Dim), s.SingleLine(true),
				))
				iui.GlyphIcon(icons.MaterialOpenInNew).Element(14).Style(s.Of(
					s.Width(14), s.Height(14), s.TextColor(iui.Dim), s.NoShrink(true),
				))
			})

			if title != "" {
				ui.Text(title).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(14), s.FontWeight(s.Semibold),
					s.LineHeight(1.3), s.TextColor(iui.BaseContent), s.MaxLines(titleLines),
				))
			}
			if desc != "" {
				ui.Text(desc).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(12), s.LineHeight(1.4),
					s.TextColor(iui.Dim), s.MaxLines(descLines),
				))
			}
			ui.Text(linkURL).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Primary),
				s.Underline(true), s.SingleLine(true),
			))
		})
	}

	ui.DynamicOn(isSquare, func(square bool) {
		dir := s.Vertical
		align := s.Stretch
		if square {
			dir = s.Horizontal
			align = s.Center
		}
		btn := ui.ButtonBase().Label(label).Style(s.Of(
			s.Direction(dir), s.Align(align), s.Width(s.Fill),
			s.Radius(iui.RadiusCard), s.Background(iui.Base100), s.Overflow(s.Clip),
			s.Padding(0), s.Hover(s.Background(iui.Base200)), cardMotion,
		))
		btn.OnClick(func() { ui.Current().OpenURL(linkURL) })
		btn.Children(func() {
			if square && imgURL != "" {
				renderImage(s.Of(s.Width(100), s.Height(100), s.NoShrink(true)))
				ui.Box().Style(s.Of(s.Grow(1), s.MinWidth(0))).Children(func() {
					renderBody(true)
				})
				return
			}
			if imgURL != "" {
				renderImage(s.Of(s.Width(s.Fill), s.AspectRatio(2), s.MaxHeight(320)))
			}
			renderBody(false)
		})
	})
}

func embedString(m map[string]any, key string) string {
	v, ok := m[key]
	if !ok || v == nil {
		return ""
	}
	if str, ok := v.(string); ok {
		return strings.TrimSpace(str)
	}
	return strings.TrimSpace(fmt.Sprint(v))
}

func embedInt(m map[string]any, key string) (int, bool) {
	v, ok := m[key]
	if !ok || v == nil {
		return 0, false
	}
	switch n := v.(type) {
	case int:
		return n, true
	case int64:
		return int(n), true
	case float64:
		return int(n), true
	case string:
		parsed, err := strconv.Atoi(strings.TrimSpace(n))
		return parsed, err == nil
	default:
		return 0, false
	}
}

func embedFirstArtwork(m map[string]any) string {
	if rawList, ok := m["artwork_urls"].([]any); ok {
		for _, item := range rawList {
			if s, ok := item.(string); ok && strings.TrimSpace(s) != "" {
				return strings.TrimSpace(s)
			}
		}
	}
	return embedString(m, "artwork")
}

func pulsarDomainIcon(domain string) iui.Icon {
	switch strings.ToLower(strings.TrimSpace(domain)) {
	case "music", "audio":
		return iui.GlyphIcon(icons.MaterialMusicNote)
	case "game", "games":
		return iui.GlyphIcon(icons.MaterialSportsEsports)
	case "book", "books", "reading":
		return iui.GlyphIcon(icons.MaterialMenuBook)
	case "movie", "movies", "film":
		return iui.GlyphIcon(icons.MaterialMovie)
	case "anime", "tv", "show":
		return iui.GlyphIcon(icons.MaterialLiveTv)
	case "podcast", "podcasts":
		return iui.GlyphIcon(icons.MaterialPodcasts)
	default:
		return iui.GlyphIcon(icons.MaterialAutoStories)
	}
}

// workStatusEmbedCard renders Solian's _WorkStatusEmbedCard (Pulsar media
// progress, rating, status badge, cover artwork, note preview, and click to
// open the work detail page or full note sheet).
func (a *App) workStatusEmbedCard(emb map[string]any) {
	domain := embedString(emb, "domain")
	title := embedString(emb, "title")
	if title == "" {
		title = locales.UnknownPublisher()
	}
	subtitle := embedString(emb, "subtitle")
	collectionName := embedString(emb, "collection_name")
	status := embedString(emb, "status")
	note := embedString(emb, "note")
	catalogID := embedString(emb, "catalog_id")
	artwork := embedFirstArtwork(emb)
	rating, hasRating := embedInt(emb, "rating")
	progress, hasProgress := embedInt(emb, "progress")
	volProgress, hasVol := embedInt(emb, "volume_progress")
	icon := pulsarDomainIcon(domain)

	var metaParts []string
	if collectionName != "" {
		metaParts = append(metaParts, collectionName)
	}
	if subtitle != "" {
		metaParts = append(metaParts, subtitle)
	}
	metaStr := strings.Join(metaParts, " · ")

	coverH := float32(72)
	if strings.EqualFold(domain, "music") {
		coverH = 52
	}

	openNote := func() {
		if a.embeds != nil {
			a.embeds.openWorkStatusNote(title, metaStr, domain, artwork, status, rating, hasRating, note)
		}
	}

	card := ui.ButtonBase().Label(title).Style(s.Of(
		s.Direction(s.Vertical), s.Align(s.Stretch),
		s.Width(s.Fill), s.Padding(12, 14), s.Gap(8),
		s.Radius(iui.RadiusCard), s.Background(iui.Base200),

		s.Hover(s.Background(iui.Base300)), cardMotion,
	))
	if catalogID != "" {
		card.OnClick(func() { a.openPulsarWork(catalogID) })
	} else if note != "" {
		card.OnClick(openNote)
	}
	card.Children(func() {
		ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Start), s.Gap(12))).Children(func() {
			if artwork != "" {
				pic := netimage.Image(artwork, netimage.Options{
					Placeholder: iui.Base300,
					Fit:         ui.Cover,
					MaxSide:     240,
				})
				pic.Style(s.Of(s.Width(52), s.Height(coverH), s.Radius(iui.RadiusMark), s.NoShrink(true)))
			} else {
				ui.Box().Style(s.Of(
					s.Width(52), s.Height(coverH), s.Radius(iui.RadiusMark),
					s.Background(iui.Base300), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true),
				)).Children(func() {
					icon.Element(22).Style(s.Of(s.Width(22), s.Height(22), s.TextColor(iui.Dim)))
				})
			}

			ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(4))).Children(func() {
				ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4))).Children(func() {
					icon.Element(13).Style(s.Of(s.Width(13), s.Height(13), s.TextColor(iui.Primary)))
					ui.Text(locales.EmbedWorkStatus()).Style(s.Of(
						s.Grow(1), s.MinWidth(0), s.Font(iui.FontSans), s.FontSize(11),
						s.FontWeight(s.Semibold), s.TextColor(iui.Primary), s.SingleLine(true),
					))
					if catalogID != "" && note != "" {
						noteBtn := ui.ButtonBase().Label(locales.PulsarNote()).Tooltip(locales.PulsarNote()).Style(s.Of(
							s.Width(22), s.Height(22), s.Radius(iui.RadiusMark),
							s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true),
							s.Background(s.Transparent), s.Hover(s.Background(iui.PillBg)),
						))
						noteBtn.OnClick(openNote)
						noteBtn.Children(func() {
							iui.GlyphIcon(icons.MaterialStickyNote2).Element(14).Style(s.Of(s.Width(14), s.Height(14), s.TextColor(iui.Primary)))
						})
					}
					if catalogID != "" || note != "" {
						iui.GlyphIcon(icons.MaterialChevronRight).Element(16).Style(s.Of(s.Width(16), s.Height(16), s.TextColor(iui.Faint), s.NoShrink(true)))
					}
				})
				ui.Text(title).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(14), s.FontWeight(s.Semibold),
					s.TextColor(iui.BaseContent), s.MaxLines(2),
				))
				if metaStr != "" {
					ui.Text(metaStr).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim), s.SingleLine(true),
					))
				}
				if status != "" || hasRating || hasProgress {
					ui.Row().Style(s.Of(
						s.Direction(s.Horizontal), s.Wrap(true), s.Align(s.Center), s.GapX(6), s.GapY(4),
					)).Children(func() {
						if status != "" {
							ui.Box().Style(s.Of(
								s.Padding(2, 8), s.Radius(iui.RadiusCapsule), s.Background(iui.RailActiveBg),
							)).Children(func() {
								ui.Text(status).Style(s.Of(
									s.Font(iui.FontSans), s.FontSize(11), s.FontWeight(s.Semibold), s.TextColor(iui.RailActiveInk),
								))
							})
						}
						if hasRating {
							ui.Row().Style(s.Of(
								s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(3),
								s.Padding(2, 8), s.Radius(iui.RadiusCapsule), s.Background(iui.PillBg),
							)).Children(func() {
								iui.FilledGlyphIcon(icons.MaterialStar).Element(12).Style(s.Of(s.Width(12), s.Height(12), s.TextColor(iui.Primary)))
								ui.Textf("%d/10", rating).Style(s.Of(
									s.Font(iui.FontSans), s.FontSize(11), s.FontWeight(s.Semibold), s.TextColor(iui.BaseContent),
								))
							})
						}
						if hasProgress {
							progText := strconv.Itoa(progress)
							if hasVol {
								progText = fmt.Sprintf("%d vol · %d", volProgress, progress)
							}
							ui.Box().Style(s.Of(
								s.Padding(2, 8), s.Radius(iui.RadiusCapsule), s.Background(iui.PillBg),
							)).Children(func() {
								ui.Text(progText).Style(s.Of(
									s.Font(iui.FontSans), s.FontSize(11), s.TextColor(iui.Dim),
								))
							})
						}
					})
				}
			})
		})

		if note != "" {
			ui.Box().Style(s.Of(
				s.Width(s.Fill), s.Padding(8, 10), s.Radius(iui.RadiusMark), s.Background(iui.Base100),
			)).Children(func() {
				ui.Text(note).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(12.5), s.LineHeight(1.4),
					s.TextColor(iui.Dim), s.MaxLines(3),
				))
			})
		}
	})
}

func parseWKTPoint(wkt string) (lat, lon float64, ok bool) {
	m := wktPointRe.FindStringSubmatch(wkt)
	if len(m) < 3 {
		return 0, 0, false
	}
	lon, err1 := strconv.ParseFloat(m[1], 64)
	lat, err2 := strconv.ParseFloat(m[2], 64)
	if err1 != nil || err2 != nil {
		return 0, 0, false
	}
	return lat, lon, true
}

// locationEmbedCard renders Solian's _LocationEmbedCard with name, address,
// parsed WKT coordinates, and tap-to-open the Location Detail sheet.
func (a *App) locationEmbedCard(emb map[string]any) {
	name := embedString(emb, "name")
	address := embedString(emb, "address")
	wkt := embedString(emb, "wkt")
	lat, lon, hasCoords := parseWKTPoint(wkt)

	displayTitle := name
	if displayTitle == "" {
		displayTitle = locales.EmbedLocation()
	}

	card := ui.ButtonBase().Label(displayTitle).Style(s.Of(
		s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center),
		s.Padding(12, 14), s.Gap(12),
		s.Radius(iui.RadiusCard), s.Background(iui.Base200),
		s.Hover(s.Background(iui.Base300)), cardMotion,
	))
	card.OnClick(func() {
		if a.embeds != nil {
			a.embeds.openLocationEmbed(name, address, wkt)
		}
	})
	card.Children(func() {
		ui.Box().Style(s.Of(
			s.Width(38), s.Height(38), s.Radius(19), s.Background(iui.RailActiveBg),
			s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true),
		)).Children(func() {
			iui.GlyphIcon(icons.MaterialLocationOn).Element(20).Style(s.Of(s.Width(20), s.Height(20), s.TextColor(iui.RailActiveInk)))
		})
		ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
			ui.Text(displayTitle).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(14), s.FontWeight(s.Semibold),
				s.TextColor(iui.BaseContent), s.SingleLine(true),
			))
			if address != "" {
				ui.Text(address).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim), s.MaxLines(2),
				))
			}
			if hasCoords {
				ui.Textf("%.4f, %.4f", lat, lon).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(11), s.TextColor(iui.Faint),
				))
			}
		})
		iui.GlyphIcon(icons.MaterialChevronRight).Element(18).Style(s.Of(s.Width(18), s.Height(18), s.TextColor(iui.Faint), s.NoShrink(true)))
	})
}

// surveyEmbedCard renders Solian's _SurveyEmbedCard, fetching survey details
// and opening the interactive survey answer page on tap.
func (a *App) surveyEmbedCard(emb map[string]any) {
	c := ui.Current()
	id := embedString(emb, "id")
	if id == "" {
		a.unavailableEmbedCard(locales.EmbedSurvey())
		return
	}
	surveySig := ui.NewSignalFunc[*network.SurveySummary](nil, nil)
	if ss, ok := a.session.Source.(SurveySource); ok {
		ctx, cancel := context.WithCancel(context.Background())
		ui.OnCleanup(cancel)
		go func() {
			if full, err := ss.GetSurveyDetail(ctx, id); err == nil && full.ID != "" && c != nil {
				qs := make([]any, len(full.Questions))
				for i, q := range full.Questions {
					qs[i] = q
				}
				var ua any
				if full.UserAnswer != nil {
					ua = full.UserAnswer
				}
				sum := network.SurveySummary{
					ID:          full.ID,
					Title:       full.Title,
					Description: full.Description,
					Questions:   qs,
					UserAnswer:  ua,
				}
				c.Post(func() { surveySig.Set(&sum) })
			}
		}()
	} else if es, ok := a.session.Source.(EmbedSource); ok {
		ctx, cancel := context.WithCancel(context.Background())
		ui.OnCleanup(cancel)
		go func() {
			if sv, err := es.GetSurvey(ctx, id); err == nil && sv.ID != "" && c != nil {
				c.Post(func() { surveySig.Set(&sv) })
			}
		}()
	}

	ui.Dynamic(func() {
		sv := surveySig.Get()
		title := locales.EmbedSurvey()
		desc := ""
		qCount := 0
		answered := false
		if sv != nil {
			if strings.TrimSpace(sv.Title) != "" {
				title = strings.TrimSpace(sv.Title)
			}
			desc = strings.TrimSpace(sv.Description)
			qCount = len(sv.Questions)
			answered = sv.UserAnswer != nil
		}
		card := ui.ButtonBase().Label(title).Style(s.Of(
			s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center),
			s.Padding(12, 14), s.Gap(12),
			s.Radius(iui.RadiusCard), s.Background(iui.Base200),
			s.Hover(s.Background(iui.Base300)), cardMotion,
		))
		card.OnClick(func() { a.openSurveyDetail(id) })
		card.Children(func() {
			ui.Box().Style(s.Of(
				s.Width(38), s.Height(38), s.Radius(19), s.Background(iui.RailActiveBg),
				s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true),
			)).Children(func() {
				iui.GlyphIcon(icons.MaterialHowToVote).Element(20).Style(s.Of(s.Width(20), s.Height(20), s.TextColor(iui.RailActiveInk)))
			})
			ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(3))).Children(func() {
				ui.Text(title).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(14), s.FontWeight(s.Semibold),
					s.TextColor(iui.BaseContent), s.SingleLine(true),
				))
				if desc != "" {
					ui.Text(desc).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim), s.MaxLines(2),
					))
				}
				if qCount > 0 {
					ui.Text(locales.EmbedSurveyQuestions(qCount)).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(11.5), s.TextColor(iui.Faint),
					))
				}
			})
			if answered {
				iui.FilledGlyphIcon(icons.MaterialCheckCircle).Element(18).Style(s.Of(s.Width(18), s.Height(18), s.TextColor(iui.Primary), s.NoShrink(true)))
			}
			iui.GlyphIcon(icons.MaterialChevronRight).Element(18).Style(s.Of(s.Width(18), s.Height(18), s.TextColor(iui.Faint), s.NoShrink(true)))
		})
	})
}

// fundEmbedCard renders Solian's FundEnvelopeWidget for fund embeds and opens
// the interactive Fund Envelope modal (claim / contribute) on tap.
func (a *App) fundEmbedCard(emb map[string]any) {
	c := ui.Current()
	id := embedString(emb, "id")
	if id == "" {
		a.unavailableEmbedCard(locales.EmbedFund())
		return
	}
	fundSig := ui.NewSignalFunc[*network.WalletFund](nil, nil)
	if fs, ok := a.session.Source.(FundActionSource); ok {
		ctx, cancel := context.WithCancel(context.Background())
		ui.OnCleanup(cancel)
		go func() {
			if f, err := fs.GetWalletFund(ctx, id); err == nil && f.ID != "" && c != nil {
				wf := f.WalletFund
				c.Post(func() { fundSig.Set(&wf) })
			}
		}()
	} else if es, ok := a.session.Source.(EmbedSource); ok {
		ctx, cancel := context.WithCancel(context.Background())
		ui.OnCleanup(cancel)
		go func() {
			if f, err := es.GetFund(ctx, id); err == nil && f.ID != "" && c != nil {
				c.Post(func() { fundSig.Set(&f) })
			}
		}()
	}

	ui.Dynamic(func() {
		f := fundSig.Get()
		title := locales.EmbedFund()
		progress := float32(0)
		amountLine := ""
		statusText := ""
		if f != nil {
			if msg := strings.TrimSpace(f.Message); msg != "" {
				title = msg
			}
			statusText = walletFundStatusLabel(f.Status)
			if f.IsRaising {
				if f.TargetAmount > 0 {
					progress = float32(f.RaisedAmount / f.TargetAmount)
					if progress > 1 {
						progress = 1
					}
					amountLine = fmt.Sprintf("%.2f / %.2f %s", f.RaisedAmount, f.TargetAmount, strings.ToUpper(f.Currency))
				}
			} else if f.TotalAmount > 0 {
				amountLine = fmt.Sprintf("%.2f %s", f.TotalAmount, strings.ToUpper(f.Currency))
			}
		}
		card := ui.ButtonBase().Label(title).Style(s.Of(
			s.Direction(s.Vertical), s.Align(s.Stretch),
			s.Width(s.Fill), s.Padding(12, 14), s.Gap(8),
			s.Radius(iui.RadiusCard), s.Background(iui.Base200),
			s.Hover(s.Background(iui.Base300)), cardMotion,
		))
		card.OnClick(func() {
			if a.embeds != nil {
				a.embeds.openFundEmbed(c, id)
			}
		})
		card.Children(func() {
			ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(10))).Children(func() {
				ui.Box().Style(s.Of(
					s.Width(36), s.Height(36), s.Radius(18), s.Background(iui.RailActiveBg),
					s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true),
				)).Children(func() {
					iui.GlyphIcon(icons.MaterialCurrencyExchange).Element(18).Style(s.Of(s.Width(18), s.Height(18), s.TextColor(iui.RailActiveInk)))
				})
				ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
					ui.Text(title).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(14), s.FontWeight(s.Semibold),
						s.TextColor(iui.BaseContent), s.SingleLine(true),
					))
					if statusText != "" {
						ui.Text(statusText).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(11.5), s.TextColor(iui.Dim),
						))
					}
				})
				iui.GlyphIcon(icons.MaterialChevronRight).Element(18).Style(s.Of(s.Width(18), s.Height(18), s.TextColor(iui.Faint), s.NoShrink(true)))
			})
			if amountLine != "" {
				ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(4))).Children(func() {
					if f != nil && f.IsRaising {
						ui.Box().Style(s.Of(
							s.Width(s.Fill), s.Height(6), s.Radius(3), s.Background(iui.Base300), s.Overflow(s.Clip),
						)).Children(func() {
							ui.Box().Style(s.Of(
								s.Width(s.Percent(progress*100)), s.Height(s.Fill), s.Radius(3), s.Background(iui.Primary),
							))
						})
					}
					ui.Text(amountLine).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(11.5), s.FontWeight(s.Medium), s.TextColor(iui.Dim),
					))
				})
			}
		})
	})
}

// calendarEventEmbedCard renders Solian's _CalendarEventEmbedCard with cover,
// icon, countdown badge, and tap-to-open the calendar event detail page.
func (a *App) calendarEventEmbedCard(emb map[string]any) {
	c := ui.Current()
	id := embedString(emb, "id")
	if id == "" {
		a.unavailableEmbedCard(locales.EmbedCalendarEvent())
		return
	}
	now := time.Now()
	if c != nil && !c.Now().IsZero() {
		now = c.Now()
	}
	evSig := ui.NewSignalFunc[*network.CalendarEventSummary](nil, nil)
	if es, ok := a.session.Source.(EmbedSource); ok {
		ctx, cancel := context.WithCancel(context.Background())
		ui.OnCleanup(cancel)
		go func() {
			if ev, err := es.GetCalendarEvent(ctx, id); err == nil && ev.ID != "" && c != nil {
				c.Post(func() { evSig.Set(&ev) })
			}
		}()
	}

	ui.Dynamic(func() {
		ev := evSig.Get()
		title := locales.EmbedCalendarEvent()
		desc := ""
		dateStr := ""
		countdownText := ""
		isPast := false
		username := "unknown"
		var bgURL, iconURL string
		if ev != nil {
			if strings.TrimSpace(ev.Title) != "" {
				title = strings.TrimSpace(ev.Title)
			}
			desc = strings.TrimSpace(ev.Description)
			if !ev.StartTime.IsZero() {
				dateStr = ev.StartTime.Format("2006/01/02")
				daysDiff := int(ev.StartTime.Sub(now).Hours() / 24)
				if ev.StartTime.Before(now) {
					isPast = true
					d := -daysDiff
					if d == 0 {
						countdownText = locales.CountdownNow()
					} else {
						countdownText = locales.CountdownDaysPast(strconv.Itoa(d))
					}
				} else {
					if daysDiff == 0 {
						countdownText = locales.CountdownNow()
					} else {
						countdownText = locales.CountdownDaysFuture(strconv.Itoa(daysDiff))
					}
				}
			}
			if ev.Account != nil && strings.TrimSpace(ev.Account.Name) != "" {
				username = strings.TrimSpace(ev.Account.Name)
			}
			if ev.Background != nil {
				bgURL = network.FileURL(a.session.Server, ev.Background.ID, ev.Background.URL)
			}
			if ev.Icon != nil {
				iconURL = network.FileURL(a.session.Server, ev.Icon.ID, ev.Icon.URL)
			}
		}

		card := ui.ButtonBase().Label(title).Style(s.Of(
			s.Direction(s.Vertical), s.Align(s.Stretch), s.Width(s.Fill),
			s.Radius(iui.RadiusCard), s.Background(iui.Base200), s.Overflow(s.Clip),
			s.Padding(0), s.Hover(s.Background(iui.Base300)), cardMotion,
		))
		card.OnClick(func() { a.openCalendarEvent(username, id) })
		card.Children(func() {
			if bgURL != "" {
				bg := netimage.Image(bgURL, netimage.Options{
					Placeholder: iui.Base300,
					Fit:         ui.Cover,
					MaxSide:     800,
				})
				bg.Style(s.Of(s.Width(s.Fill), s.Height(92)))
			}
			ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center),
				s.Padding(12, 14), s.Gap(12),
			)).Children(func() {
				if iconURL != "" {
					ic := netimage.Image(iconURL, netimage.Options{
						Placeholder: iui.RailActiveBg,
						Fit:         ui.Cover,
						MaxSide:     96,
					})
					ic.Style(s.Of(s.Width(38), s.Height(38), s.Radius(19), s.NoShrink(true)))
				} else {
					ui.Box().Style(s.Of(
						s.Width(38), s.Height(38), s.Radius(19), s.Background(iui.RailActiveBg),
						s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true),
					)).Children(func() {
						iui.GlyphIcon(icons.MaterialCalendarMonth).Element(20).Style(s.Of(s.Width(20), s.Height(20), s.TextColor(iui.RailActiveInk)))
					})
				}
				ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(3))).Children(func() {
					ui.Text(title).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(14), s.FontWeight(s.Semibold),
						s.TextColor(iui.BaseContent), s.SingleLine(true),
					))
					if dateStr != "" {
						ui.Text(dateStr).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Primary),
						))
					}
					if desc != "" {
						ui.Text(desc).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim), s.MaxLines(2),
						))
					}
					if countdownText != "" {
						bg := iui.RailActiveBg
						fg := iui.RailActiveInk
						if isPast {
							bg = iui.Base300
							fg = iui.Dim
						}
						ui.Box().Style(s.Of(
							s.Padding(2, 8), s.Radius(iui.RadiusCapsule), s.Background(bg),
						)).Children(func() {
							ui.Text(countdownText).Style(s.Of(
								s.Font(iui.FontSans), s.FontSize(11), s.FontWeight(s.Semibold), s.TextColor(fg),
							))
						})
					}
				})
				iui.GlyphIcon(icons.MaterialChevronRight).Element(18).Style(s.Of(s.Width(18), s.Height(18), s.TextColor(iui.Faint), s.NoShrink(true)))
			})
		})
	})
}

// notableDayEmbedCard renders Solian's _NotableDayEmbedCard.
func (a *App) notableDayEmbedCard(emb map[string]any) {
	title := embedString(emb, "title")
	if title == "" {
		title = locales.EmbedNotableDay()
	}
	hint := embedString(emb, "description")
	if hint == "" {
		hint = locales.EmbedNotableDayHint()
	}
	ui.Row().Style(s.Of(
		s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center),
		s.Padding(12, 14), s.Gap(12),
		s.Radius(iui.RadiusCard), s.Background(iui.Base200),
	)).Children(func() {
		ui.Box().Style(s.Of(
			s.Width(38), s.Height(38), s.Radius(19), s.Background(iui.RailActiveBg),
			s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true),
		)).Children(func() {
			iui.GlyphIcon(icons.MaterialCelebration).Element(20).Style(s.Of(s.Width(20), s.Height(20), s.TextColor(iui.RailActiveInk)))
		})
		ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
			ui.Text(title).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(14), s.FontWeight(s.Semibold),
				s.TextColor(iui.BaseContent), s.SingleLine(true),
			))
			ui.Text(hint).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim), s.SingleLine(true),
			))
		})
	})
}

func (a *App) unavailableEmbedCard(label string) {
	ui.Row().Style(s.Of(
		s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center),
		s.Padding(10, 14), s.Gap(8),
		s.Radius(iui.RadiusCard), s.Background(iui.Base200),
	)).Children(func() {
		iui.GlyphIcon(icons.MaterialInfo).Element(16).Style(s.Of(s.Width(16), s.Height(16), s.TextColor(iui.Faint)))
		ui.Text(label + " · " + locales.EmbedUnavailable()).Style(s.Of(
			s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.Faint),
		))
	})
}

// inlinePostLinkEmbedCard renders Solian's PostLinkEmbed for standalone
// https://solian.app/posts/<uuid> links inside post content.
func (a *App) inlinePostLinkEmbedCard(postID string) {
	c := ui.Current()
	now := time.Now()
	locale := ""
	if c != nil {
		now = c.Now()
		locale = c.Locale()
	}
	postSig := ui.NewSignalFunc[*network.Post](nil, nil)
	if ds, ok := a.session.Source.(PostDetailSource); ok {
		ctx, cancel := context.WithCancel(context.Background())
		ui.OnCleanup(cancel)
		go func() {
			if linked, err := ds.GetPost(ctx, postID); err == nil && linked.ID != "" && c != nil {
				c.Post(func() { postSig.Set(&linked) })
			}
		}()
	}

	ui.Dynamic(func() {
		linked := postSig.Get()
		if linked == nil {
			return
		}
		lp := *linked
		name := lp.Publisher.DisplayName()
		btn := ui.ButtonBase().Label(locales.PostBy(name)).Style(s.Of(
			s.Direction(s.Vertical), s.Align(s.Stretch), s.Width(s.Fill),
			s.Padding(12), s.Gap(6),
			s.Radius(iui.RadiusCard), s.Background(iui.Base200),

			s.Hover(s.Background(iui.Base300)), cardMotion,
		))
		btn.OnClick(func() { a.openPost(lp, false) })
		btn.Children(func() {
			ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8))).Children(func() {
				a.avatar(lp.Publisher, 28)
				ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(1))).Children(func() {
					accountNameForPublisher(lp.Publisher, s.Of(
						s.Font(iui.FontSans), s.FontSize(13), s.FontWeight(s.Semibold),
						s.TextColor(iui.BaseContent), s.SingleLine(true),
					))
					sub := relativeTime(locale, now, lp.When())
					if h := lp.Publisher.Handle(); h != "" {
						sub = h + " · " + sub
					}
					ui.Text(sub).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(11), s.TextColor(iui.Faint), s.SingleLine(true),
					))
				})
				iui.GlyphIcon(icons.MaterialOpenInNew).Element(14).Style(s.Of(s.Width(14), s.Height(14), s.TextColor(iui.Faint), s.NoShrink(true)))
			})
			if title := strings.TrimSpace(lp.Title); title != "" {
				ui.Text(title).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(13.5), s.FontWeight(s.Semibold),
					s.TextColor(iui.BaseContent), s.MaxLines(2),
				))
			}
			if content := strings.TrimSpace(lp.Content); content != "" {
				preview, _ := truncatePostPreview(content, lp.IsTruncated)
				ui.Text(preview).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(12.5), s.LineHeight(1.35),
					s.TextColor(iui.Dim), s.MaxLines(3),
				))
			}
			totalReactions := 0
			for _, n := range lp.ReactionsCount {
				totalReactions += n
			}
			if lp.RepliesCount > 0 || totalReactions > 0 {
				ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(12))).Children(func() {
					if lp.RepliesCount > 0 {
						ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4))).Children(func() {
							iui.GlyphIcon(icons.MaterialChatBubble).Element(13).Style(s.Of(s.Width(13), s.Height(13), s.TextColor(iui.Faint)))
							ui.Text(locales.Replies(lp.RepliesCount)).Style(s.Of(
								s.Font(iui.FontSans), s.FontSize(11.5), s.TextColor(iui.Faint),
							))
						})
					}
					if totalReactions > 0 {
						ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4))).Children(func() {
							iui.GlyphIcon(icons.MaterialAddReaction).Element(13).Style(s.Of(s.Width(13), s.Height(13), s.TextColor(iui.Faint)))
							ui.Textf("%d", totalReactions).Style(s.Of(
								s.Font(iui.FontSans), s.FontSize(11.5), s.TextColor(iui.Faint),
							))
						})
					}
				})
			}
		})
	})
}
