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
	"src.solsynth.dev/islandui/iuf/ui/netimage"
)

// pulsarShelfAspect returns the case aspect ratio (width / height) for a
// Pulsar domain: music uses a square sleeve; everything else uses a 2:3
// portrait case matching Solian's pulsarShelfAspect.
func pulsarShelfAspect(domain string) float32 {
	if strings.EqualFold(strings.TrimSpace(domain), network.PulsarDomainMusic) {
		return 1.0
	}
	return 2.0 / 3.0
}

// pulsarShelfTileWidth returns the default shelf tile width for a domain,
// matching Solian's PulsarShelf widths.
func pulsarShelfTileWidth(domain string) float32 {
	if strings.EqualFold(strings.TrimSpace(domain), network.PulsarDomainMusic) {
		return 132
	}
	return 112
}

// pulsarScrollChips renders a single-line horizontally scrolling filter chip
// row backed by iui.HScroll so many domains or statuses never wrap into a tall
// block on compact or dense screens.
func pulsarScrollChips(options [][2]string, active func(key string) bool, onSelect func(key string)) ui.Element {
	return iui.HScroll(iui.HScrollOptions{
		Extent:          20,
		Color:           iui.CardBg,
		Gap:             6,
		PaddingY:        2,
		NoScrollButtons: true,
		Content: func() {
			for _, opt := range options {
				k := opt[0]
				ui.Box().Style(s.Of(s.NoShrink(true))).Children(func() {
					filterChip(opt[1], func() bool { return active(k) }, func() { onSelect(k) })
				})
			}
		},
	})
}

// pulsarScrollChipGroup renders a horizontally scrolling filter chip row bound
// to val.
func pulsarScrollChipGroup(val *ui.Signal[string], options [][2]string) ui.Element {
	return pulsarScrollChips(options, func(key string) bool {
		return val.Get() == key
	}, func(key string) {
		val.Set(key)
	})
}

// pulsarShelfEntry describes one cover case on a horizontal Pulsar shelf,
// mirroring Solian's PulsarShelfEntry.
type pulsarShelfEntry struct {
	Title        string
	Subtitle     string
	Artwork      []string
	FallbackIcon iui.Icon
	Badge        string
	BadgeColor   s.Color
	CornerLabel  string
	CornerIcon   *iui.Icon
	ActionLabel  string
	ActionIcon   *iui.Icon
	OnAction     func()
	OnTap        func()
}

// pulsarShelfOptions configures a horizontal Pulsar shelf.
type pulsarShelfOptions struct {
	Title       string
	Icon        *iui.Icon
	Count       int
	ShowCount   bool
	Trailing    func()
	SeeAllLabel string
	OnSeeAll    func()
	Entries     []pulsarShelfEntry
	TileWidth   float32
	AspectRatio float32
	FadeColor   s.Color
}

// pulsarShelf renders a horizontal rail of artwork cases with an optional
// header (icon, title, count, trailing action, "See all") and edge fades +
// hover chevron buttons via iui.HScroll.
func pulsarShelf(o pulsarShelfOptions) ui.Element {
	tileW := o.TileWidth
	if tileW <= 0 {
		tileW = 112
	}
	aspect := o.AspectRatio
	if aspect <= 0 {
		aspect = 2.0 / 3.0
	}
	imageH := tileW / aspect
	fadeColor := o.FadeColor
	if !fadeColor.IsSet() {
		fadeColor = iui.CardBg
	}
	seeAllLabel := o.SeeAllLabel
	if seeAllLabel == "" {
		seeAllLabel = locales.PulsarSeeAll()
	}

	root := ui.Column().Style(s.Of(s.Width(s.Fill), s.MinWidth(0), s.Gap(8)))
	root.Children(func() {
		if o.Title != "" || o.OnSeeAll != nil || o.Trailing != nil {
			ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(6),
			)).Children(func() {
				if o.Icon != nil {
					o.Icon.Element(15).Style(s.Of(
						s.Width(15), s.Height(15), s.TextColor(iui.Primary), s.NoShrink(true),
					))
				}
				ui.Row().Style(s.Of(
					s.Direction(s.Horizontal), s.Grow(1), s.MinWidth(0), s.Align(s.Center), s.Gap(6),
				)).Children(func() {
					if o.Title != "" {
						ui.Text(o.Title).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(13), s.FontWeight(s.Semibold),
							s.TextColor(iui.BaseContent), s.SingleLine(true),
						))
					}
					if o.ShowCount {
						ui.Text(itoa(o.Count)).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(11.5), s.TextColor(iui.Dim), s.NoShrink(true),
						))
					}
				})
				if o.Trailing != nil {
					o.Trailing()
				}
				if o.OnSeeAll != nil {
					iui.Button(seeAllLabel, iui.ButtonOptions{
						Kind:    iui.KindQuiet,
						Size:    iui.SizeXSmall,
						OnClick: o.OnSeeAll,
					})
				}
			})
		}

		iui.HScroll(iui.HScrollOptions{
			Extent:   24,
			Color:    fadeColor,
			Gap:      10,
			PaddingY: 2,
			Step:     tileW * 2.5,
			Content: func() {
				for _, entry := range o.Entries {
					pulsarShelfCase(entry, tileW, imageH)
				}
			},
		})
	})
	return root
}

func pulsarShelfCase(entry pulsarShelfEntry, tileW, imageH float32) {
	outer := ui.Box().Style(s.Of(
		s.Width(tileW), s.NoShrink(true), s.Direction(s.Vertical),
	))
	outer.Children(func() {
		body := func() {
			pulsarShelfCover(entry, tileW, imageH)
			ui.Column().Style(s.Of(s.Width(s.Fill), s.MinWidth(0), s.Gap(1), s.Padding(6, 2, 0, 2))).Children(func() {
				ui.Text(entry.Title).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(12.5), s.FontWeight(s.Semibold),
					s.TextColor(iui.BaseContent), s.SingleLine(true),
				))
				if strings.TrimSpace(entry.Subtitle) != "" {
					ui.Text(strings.TrimSpace(entry.Subtitle)).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(11),
						s.TextColor(iui.Dim), s.SingleLine(true),
					))
				}
			})
		}
		if entry.OnTap != nil {
			btn := ui.ButtonBase().Label(entry.Title).Style(s.Of(
				s.Direction(s.Vertical), s.Align(s.Stretch), s.Width(tileW),
				s.Radius(10), s.Background(s.Transparent),
				s.Hover(s.Background(iui.CardBgHover.Alpha(0.6))), cardMotion,
			))
			btn.OnClick(entry.OnTap)
			btn.Children(body)
		} else {
			ui.Column().Style(s.Of(s.Width(tileW))).Children(body)
		}

		// Overlay action button sits as a sibling of the cover ButtonBase so
		// clicking it never fires OnTap or nests interactive elements.
		if entry.ActionIcon != nil && entry.OnAction != nil {
			label := entry.ActionLabel
			if label == "" {
				label = locales.More()
			}
			act := ui.ButtonBase().Label(label).Tooltip(label).Style(s.Of(
				s.Position(s.Absolute), s.Top(6), s.Right(6), s.ZIndex(2),
				s.Width(26), s.Height(26), s.Radius(13),
				s.Align(s.Center), s.Justify(s.Center),
				s.Background(s.RGBA(0, 0, 0, 0.56)),
				s.Hover(s.Background(s.RGBA(0, 0, 0, 0.78))),
				cardMotion,
			))
			act.OnClick(entry.OnAction)
			act.Children(func() {
				entry.ActionIcon.Element(14).Style(s.Of(
					s.Width(14), s.Height(14), s.TextColor(s.RGBA(255, 255, 255, 1)),
				))
			})
		}
	})
}

func pulsarShelfCover(entry pulsarShelfEntry, tileW, imageH float32) {
	url := ""
	for _, candidate := range entry.Artwork {
		if trimmed := strings.TrimSpace(candidate); trimmed != "" {
			url = trimmed
			break
		}
	}
	cover := ui.Box().Style(s.Of(
		s.Width(tileW), s.Height(imageH), s.NoShrink(true),
		s.Radius(10), s.Overflow(s.Clip),
		s.Background(iui.Base300.Alpha(0.6)),
		s.Align(s.Center), s.Justify(s.Center),
	))
	cover.Children(func() {
		if url != "" {
			netimage.Image(url, netimage.Options{
				Placeholder: iui.Base300,
				Fit:         ui.Cover,
				MaxSide:     int(tileW * 3),
			}).Style(s.Of(s.Width(tileW), s.Height(imageH)))
		} else {
			entry.FallbackIcon.Element(28).Style(s.Of(
				s.Width(28), s.Height(28), s.TextColor(iui.Faint),
			))
		}
		if strings.TrimSpace(entry.CornerLabel) != "" {
			pulsarShelfPill(entry.CornerLabel, entry.CornerIcon, s.Color{}).Style(s.Of(
				s.Position(s.Absolute), s.Top(6), s.Left(6),
			))
		}
		if strings.TrimSpace(entry.Badge) != "" {
			dotColor := entry.BadgeColor
			if !dotColor.IsSet() {
				dotColor = iui.Primary
			}
			pulsarShelfPill(entry.Badge, nil, dotColor).Style(s.Of(
				s.Position(s.Absolute), s.Bottom(6), s.Left(6), s.MaxWidth(tileW-12),
			))
		}
	})
}

// pulsarShelfPill draws a dark-scrimmed label over artwork so text stays
// readable on any cover image; status hues appear as a dot (matching Solian).
func pulsarShelfPill(label string, icon *iui.Icon, dotColor s.Color) ui.Element {
	pill := ui.Box().Style(s.Of(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4),
		s.Padding(2, 6), s.Radius(6),
		s.Background(s.RGBA(0, 0, 0, 0.62)),
	))
	pill.Children(func() {
		if dotColor.IsSet() {
			ui.Box().Style(s.Of(
				s.Width(5), s.Height(5), s.Radius(3), s.NoShrink(true),
				s.Background(dotColor),
			))
		}
		if icon != nil {
			icon.Element(11).Style(s.Of(
				s.Width(11), s.Height(11), s.TextColor(s.RGBA(255, 255, 255, 1)), s.NoShrink(true),
			))
		}
		ui.Text(label).Style(s.Of(
			s.Font(iui.FontSans), s.FontSize(10.5), s.FontWeight(s.Semibold),
			s.TextColor(s.RGBA(255, 255, 255, 1)), s.SingleLine(true),
		))
	})
	return pill
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}

// pulsarArtworkSlice builds a single-item artwork slice omitting blanks.
func pulsarArtworkSlice(urls ...string) []string {
	var out []string
	for _, u := range urls {
		if trimmed := strings.TrimSpace(u); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

// pulsarIconPtr returns a heap copy of icon for optional struct fields.
func pulsarIconPtr(icon iui.Icon) *iui.Icon { return &icon }

// pulsarManageRecentHistorySection is a horizontal quick-action shelf of
// recent playback records on the Manage tab, matching Solian's
// _HistoryQuickActionsCard.
func (a *App) pulsarManageHistorySection(st *pulsarManageState, c *ui.Context, src PulsarSource, ctx context.Context) {
	openManual := func() {
		st.scrubDomain.Set(pulsarFirstNonEmpty(st.historyDomain.Peek(), network.PulsarDomainMusic))
		st.scrubTitle.Set("")
		st.scrubSub.Set("")
		st.scrubCap.Set("")
		st.scrubMinutes.Set("")
		st.scrubErr.Set("")
		st.scrubBusy.Set(false)
		st.scrubOpen.Set(true)
	}
	pulsarCard(func() {
		pulsarSectionHeader(iui.GlyphIcon(icons.MaterialHistory), locales.PulsarHistory(), func() {
			ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4), s.NoShrink(true))).Children(func() {
				ui.Show(func() bool {
					return len(st.history.Get()) >= pulsarHistoryPageSize || st.historyTotal.Get() > len(st.history.Get())
				}, func() {
					iui.Button(locales.PulsarSeeAll(), iui.ButtonOptions{
						Kind:    iui.KindQuiet,
						Size:    iui.SizeXSmall,
						OnClick: func() { st.tab.Set(pulsarTabActivity) },
					})
				})
				iui.PillButton(locales.PulsarManualScrobble(), iui.GlyphIcon(icons.MaterialAdd), iui.ButtonOptions{
					Size:    iui.SizeXSmall,
					OnClick: openManual,
				})
			})
		})
		options := append([][2]string{{"", locales.PulsarAll()}}, pulsarDomainOptions()...)
		pulsarScrollChipGroup(st.historyDomain, options)
		ui.Dynamic(func() {
			if msg := st.historyErr.Get(); msg != "" && len(st.history.Get()) == 0 {
				pulsarErrorText(msg)
				ui.Box().Style(s.Of(s.Width(s.Fill), s.Align(s.Start))).Children(func() {
					iui.ButtonPrimary(locales.Retry(), iui.ButtonOptions{
						Size: iui.SizeXSmall,
						OnClick: func() {
							a.pulsarManageLoadHistory(st, c, src, ctx, false)
						},
					})
				})
				return
			}
			if st.historyBusy.Get() && len(st.history.Get()) == 0 {
				iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonRows, Rows: 2})
				return
			}
			list := st.history.Get()
			if len(list) == 0 {
				pulsarHint(locales.PulsarHistoryEmpty())
				return
			}
			limit := len(list)
			if limit > 12 {
				limit = 12
			}
			entries := make([]pulsarShelfEntry, 0, limit)
			for _, sc := range list[:limit] {
				sc := sc
				artwork := sc.ArtworkURL
				if artwork == "" && sc.CatalogItem != nil {
					artwork = sc.CatalogItem.ArtworkURL
				}
				sub := ""
				if !sc.PlayedAt.IsZero() {
					sub = relativeTime(c.Locale(), c.Now(), sc.PlayedAt)
				}
				entries = append(entries, pulsarShelfEntry{
					Title:        pulsarFirstNonEmpty(sc.Title, locales.PulsarCollectionItem()),
					Subtitle:     sub,
					Artwork:      pulsarArtworkSlice(artwork),
					FallbackIcon: pulsarDomainIcon(sc.Domain),
					ActionLabel:  locales.PulsarAddFavorite(),
					ActionIcon:   pulsarIconPtr(iui.FilledGlyphIcon(icons.MaterialFavorite)),
					OnAction: func() {
						a.pulsarAddFavouriteFromScrobble(st, c, src, ctx, sc)
					},
					OnTap: func() {
						a.pulsarOpenTrackDialog(st, pulsarScrobbleCatalogID(sc), sc.Title, sc.Subtitle, artwork, sc.Domain)
					},
				})
			}
			pulsarShelf(pulsarShelfOptions{
				Entries:     entries,
				TileWidth:   96,
				AspectRatio: 1.0,
			})
		})
	})
}

// pulsarCollectionsSeeAllDialog opens the full vertical collections manager
// with domain filtering, visibility toggle, edit, and delete actions.
func (a *App) pulsarCollectionsSeeAllDialog(st *pulsarManageState, c *ui.Context, src PulsarSource, ctx context.Context) {
	iui.Dialog(st.colSeeAllOpen, iui.DialogOptions{
		Title:      locales.PulsarCollections(),
		CloseLabel: locales.Close(),
		MaxWidth:   560,
		MaxHeight:  680,
		Trailing: func() {
			iui.IconButton(locales.PulsarCreateCollection(), iui.GlyphIcon(icons.MaterialAdd), iui.ButtonOptions{
				Kind:    iui.KindQuiet,
				Size:    iui.SizeXSmall,
				Tooltip: locales.PulsarCreateCollection(),
				OnClick: func() {
					a.pulsarOpenCollectionEditor(st, nil)
				},
			})
		},
	}, func() {
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(12, 16, 16, 16), s.Gap(10))).Children(func() {
			options := append([][2]string{{"", locales.PulsarAll()}}, pulsarDomainOptions()...)
			pulsarScrollChips(options, func(key string) bool {
				return st.colDomainFilter.Get() == key
			}, func(key string) {
				st.colDomainFilter.Set(key)
			})
			ui.Dynamic(func() {
				filter := st.colDomainFilter.Get()
				var filtered []network.PulsarCollection
				for _, coll := range st.collections.Get() {
					if filter != "" && pulsarCollectionDomain(coll) != filter {
						continue
					}
					filtered = append(filtered, coll)
				}
				if len(filtered) == 0 {
					pulsarHint(locales.PulsarCollectionsEmpty())
					return
				}
				for _, coll := range filtered {
					coll := coll
					a.pulsarCollectionRow(st, c, src, ctx, coll)
				}
			})
		})
	})
}

// pulsarFavouritesSeeAllDialog opens the full vertical favourites list with
// domain filtering, work detail navigation, and remove controls.
func (a *App) pulsarFavouritesSeeAllDialog(st *pulsarManageState, c *ui.Context, src PulsarSource, ctx context.Context) {
	iui.Dialog(st.favSeeAllOpen, iui.DialogOptions{
		Title:      locales.PulsarFavorites(),
		CloseLabel: locales.Close(),
		MaxWidth:   560,
		MaxHeight:  680,
	}, func() {
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(12, 16, 16, 16), s.Gap(10))).Children(func() {
			pulsarScrollChipGroup(st.favDomain, pulsarDomainOptions())
			ui.Dynamic(func() {
				switch {
				case st.favLoading.Get():
					iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonRows, Rows: 3})
				case st.favErr.Get() != "":
					pulsarErrorText(st.favErr.Get())
				case len(st.favourites.Get()) == 0:
					pulsarHint(locales.PulsarFavoritesEmpty())
				default:
					domain := st.favDomain.Get()
					for _, item := range st.favourites.Get() {
						a.pulsarFavouriteRow(st, c, src, ctx, domain, item)
					}
				}
			})
		})
	})
}

// pulsarWorkStatusesSeeAllDialog opens the full vertical work statuses list
// (optionally scoped to one collection) with status filtering and quick edit.
func (a *App) pulsarWorkStatusesSeeAllDialog(st *pulsarManageState, c *ui.Context, src PulsarSource) {
	iui.Dialog(st.workSeeAllOpen, iui.DialogOptions{
		Title:      locales.PulsarWorkStatuses(),
		CloseLabel: locales.Close(),
		MaxWidth:   560,
		MaxHeight:  680,
	}, func() {
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(12, 16, 16, 16), s.Gap(10))).Children(func() {
			pulsarScrollChipGroup(st.workFilter, append([][2]string{{"", locales.PulsarAll()}}, pulsarStatusOptions()...))
			ui.Dynamic(func() {
				filter := st.workFilter.Get()
				scopeID := st.workSeeAllColID.Get()
				count := 0
				for _, coll := range st.collections.Get() {
					if scopeID != "" && coll.ID != scopeID {
						continue
					}
					var items []network.PulsarCollectionItem
					for _, item := range coll.Items {
						if filter != "" && item.Status != filter {
							continue
						}
						if filter == "" && item.Status == "" && item.Rating == nil &&
							strings.TrimSpace(item.Note) == "" && coll.Kind == network.PulsarKindPlaylist {
							continue
						}
						items = append(items, item)
					}
					if len(items) == 0 {
						continue
					}
					count += len(items)
					ui.Text(coll.Name).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(12), s.FontWeight(s.Semibold),
						s.TextColor(iui.Dim), s.MarginTop(4),
					))
					for _, item := range items {
						a.pulsarWorkStatusRow(st, c, src, coll, item)
					}
				}
				if count == 0 {
					pulsarHint(locales.PulsarWorkStatusesEmpty())
				}
			})
		})
	})
}
