package ui

import (
	"context"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf/blueprints/iui"
	"src.solsynth.dev/islandui/iuf/icons"
	s "src.solsynth.dev/islandui/iuf/style"
	"src.solsynth.dev/islandui/iuf/ui"
	"src.solsynth.dev/islandui/iuf/ui/markdown"
	"src.solsynth.dev/islandui/iuf/ui/netimage"
)

// StickerSource optionally supplies sticker packs, their contents, lookups
// and the signed-in user's owned packs. *network.Client implements it.
type StickerSource interface {
	ListOwnedStickerPacks(ctx context.Context) ([]network.StickerOwnership, error)
	ListStickerPacks(ctx context.Context, q network.StickerPackQuery) (network.StickerPackPage, error)
	GetStickerPack(ctx context.Context, packID string) (network.StickerPack, error)
	GetStickerPackByPrefix(ctx context.Context, prefix string) (network.StickerPack, error)
	ListStickerContent(ctx context.Context, packID string) ([]network.Sticker, error)
	GetStickerByIdentifier(ctx context.Context, identifier string) (network.Sticker, error)
	AcquireStickerPack(ctx context.Context, packID string) error
	ReleaseStickerPack(ctx context.Context, packID string) error
	IsStickerPackOwned(ctx context.Context, packID string) (bool, error)
	ReorderOwnedStickerPacks(ctx context.Context, items []network.StickerOrderItem) error
}

// stickerStore owns sticker metadata lookup, the owned-pack list shared by
// every picker and the marketplace, and the pack sheet dialog.
type stickerStore struct {
	mu       sync.Mutex
	cache    map[string]network.Sticker
	tried    map[string]bool
	inflight map[string]bool

	version     *ui.Signal[int]
	owned       *ui.Signal[[]network.StickerOwnership]
	ownedLoad   *ui.Signal[bool]
	ownedLoaded *ui.Signal[bool]
	ownedErr    *ui.Signal[string]
	ownedGen    int

	sheetOpen  *ui.Signal[bool]
	sheetPack  *ui.Signal[*network.StickerPack]
	sheetList  *ui.Signal[[]network.Sticker]
	sheetOwned *ui.Signal[bool]
	sheetErr   *ui.Signal[string]
	sheetLoad  *ui.Signal[bool]
	sheetGen   int
}

func newStickerStore() *stickerStore {
	return &stickerStore{
		cache:       map[string]network.Sticker{},
		tried:       map[string]bool{},
		inflight:    map[string]bool{},
		version:     ui.NewSignal(0),
		owned:       ui.NewSignalFunc[[]network.StickerOwnership](nil, nil),
		ownedLoad:   ui.NewSignal(false),
		ownedLoaded: ui.NewSignal(false),
		ownedErr:    ui.NewSignal(""),
		sheetOpen:   ui.NewSignal(false),
		sheetPack:   ui.NewSignalFunc[*network.StickerPack](nil, nil),
		sheetList:   ui.NewSignalFunc[[]network.Sticker](nil, nil),
		sheetOwned:  ui.NewSignal(false),
		sheetErr:    ui.NewSignal(""),
		sheetLoad:   ui.NewSignal(false),
	}
}

var stickerPlaceholderPattern = regexp.MustCompile(`:([A-Za-z0-9_-]*\+[A-Za-z0-9_-]*):`)

// stickerPlaceholders returns the unique pack+slug names in content's
// :prefix+slug: sticker placeholders, in the order they appear.
func stickerPlaceholders(content string) []string {
	matches := stickerPlaceholderPattern.FindAllStringSubmatch(content, -1)
	if len(matches) == 0 {
		return nil
	}
	out := make([]string, 0, len(matches))
	seen := make(map[string]bool, len(matches))
	for _, m := range matches {
		id := m[1]
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, id)
	}
	return out
}

// stickerOnlyPlaceholder returns the pack+slug of content when it consists
// of a single sticker placeholder and nothing else.
func stickerOnlyPlaceholder(content string) (string, bool) {
	trimmed := strings.TrimSpace(content)
	if len(trimmed) < 3 || trimmed[0] != ':' || trimmed[len(trimmed)-1] != ':' {
		return "", false
	}
	if !stickerPlaceholderPattern.MatchString(trimmed) {
		return "", false
	}
	m := stickerPlaceholderPattern.FindStringSubmatchIndex(trimmed)
	if m == nil || m[0] != 0 || m[1] != len(trimmed) || m[2] < 0 || m[3] < 0 {
		return "", false
	}
	id := trimmed[m[2]:m[3]]
	return id, id != ""
}

// ensureStickerLookup fetches a sticker's metadata once, when content shows
// its placeholder, and bumps stickerVersion so views rebuild with its size
// and mode. Failures are remembered so a missing sticker is not asked for
// again on every render.
func (a *App) ensureStickerLookup(c *ui.Context, id string) {
	id = strings.TrimSpace(id)
	if id == "" || a.stickers.version == nil {
		return
	}
	src, ok := a.session.Source.(StickerSource)
	if !ok {
		return
	}
	a.stickers.mu.Lock()
	if _, cached := a.stickers.cache[id]; cached || a.stickers.tried[id] {
		a.stickers.mu.Unlock()
		return
	}
	a.stickers.tried[id] = true
	a.stickers.mu.Unlock()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		st, err := src.GetStickerByIdentifier(ctx, id)
		if err != nil || st.ID == "" {
			return
		}
		a.stickers.mu.Lock()
		a.stickers.cache[id] = st
		a.stickers.cache[st.ID] = st
		if st.Pack != nil && st.Pack.Prefix != "" && st.Slug != "" {
			a.stickers.cache[st.Pack.Prefix+"+"+st.Slug] = st
		}
		a.stickers.mu.Unlock()
		if c != nil {
			c.Post(func() {
				if a.stickers.version != nil {
					a.stickers.version.Set(a.stickers.version.Peek() + 1)
				}
			})
		}
	}()
}

func (a *App) stickerByID(id string) (network.Sticker, bool) {
	a.stickers.mu.Lock()
	st, ok := a.stickers.cache[id]
	a.stickers.mu.Unlock()
	return st, ok
}

// markdownContent shows content through the app's Markdown options, with
// Solian's :prefix+slug: stickers rendered as inline images whose size and
// emote/sticker mode follow the sticker's metadata.
func (a *App) markdownContent(content string) ui.Element {
	return a.markdownContentWith(content, a.shell.md)
}

// chatMarkdownContent renders Markdown for chat message bubbles at the bubble's
// compact font size while keeping the app's sticker and image resolvers.
func (a *App) chatMarkdownContent(content string) ui.Element {
	opts := a.shell.chatMD
	if opts == nil {
		opts = a.shell.md
	}
	return a.markdownContentWith(content, opts)
}

func (a *App) markdownContentWith(content string, opts *markdown.Options) ui.Element {
	ids := stickerPlaceholders(content)
	if len(ids) == 0 {
		return iui.MarkdownContent(content, opts).Element
	}
	c := ui.Current()
	for _, id := range ids {
		a.ensureStickerLookup(c, id)
	}
	host := ui.Box().Style(s.Of(s.Width(s.Fill)))
	host.Children(func() {
		ui.Dynamic(func() {
			a.stickers.version.Get()
			iui.MarkdownContent(content, opts)
		})
	})
	return host
}

// inlineEmote is the Markdown InlineEmote hook: it sizes and draws one
// :prefix+slug: sticker, standalone large or inline small, as Solian does.
func (a *App) inlineEmote(name string, size float32, standalone bool) (markdown.InlineObject, bool) {
	name = strings.TrimSpace(name)
	if name == "" {
		return markdown.InlineObject{}, false
	}
	dim := float32(48)
	if standalone {
		dim = 96
	}
	if st, ok := a.stickerByID(name); ok {
		switch st.Size {
		case network.StickerSizeSmall:
			dim = 24
		case network.StickerSizeMedium:
			dim = 48
		case network.StickerSizeLarge:
			dim = 96
		default:
			if st.Mode == network.StickerModeEmote {
				if standalone {
					dim = 48
				} else {
					dim = 24
				}
			} else if standalone {
				dim = 96
			} else {
				dim = 48
			}
		}
	}
	width := dim
	if !standalone {
		width += 6
	}
	return markdown.InlineObject{
		Width: width, Height: dim,
		Element: func() ui.Element {
			return a.stickerInlineElement(name, standalone)
		},
	}, true
}

func (a *App) stickerInlineElement(name string, standalone bool) ui.Element {
	c := ui.Current()
	url := network.StickerLookupURL(a.session.Server, name)
	label := ":" + name + ":"
	if st, ok := a.stickerByID(name); ok {
		if n := st.DisplayName(); n != "" {
			label = n
		}
	}
	box := ui.Box().Style(s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Radius(4)))
	if !standalone {
		box.Style(s.Of(s.Padding(0, 3)))
	}
	box.Children(func() {
		img := netimage.Image(url, netimage.Options{
			Placeholder: iui.Base300.Alpha(0.55),
			Fit:         ui.Contain,
			MaxSide:     192,
		})
		img.Label(label).Tooltip(label)
		img.OnClick(func() { a.openStickerPackSheet(c, name) })
		img.ContextMenu(func(m *ui.Menu) {
			m.Item(locales.CopyStickerCode()).OnClick(func() {
				if c != nil {
					c.WriteClipboard(":" + name + ":")
					showSnackbar(c, locales.StickerCodeCopied())
				}
			})
		})
		img.Style(s.Of(s.Width(s.Fill), s.Height(s.Fill)))
	})
	return box
}

// clearStickerState drops cached sticker metadata and owned packs when the
// session or server changes.
func (a *App) clearStickerState() {
	a.stickers.mu.Lock()
	a.stickers.cache = map[string]network.Sticker{}
	a.stickers.tried = map[string]bool{}
	a.stickers.inflight = map[string]bool{}
	a.stickers.mu.Unlock()
	a.stickers.ownedGen++
	if a.stickers.owned != nil {
		a.stickers.owned.Set(nil)
		a.stickers.ownedLoad.Set(false)
		a.stickers.ownedErr.Set("")
		a.stickers.ownedLoaded.Set(false)
	}
	if a.stickers.version != nil {
		a.stickers.version.Set(a.stickers.version.Peek() + 1)
	}
}

// refreshOwnedStickers fetches the signed-in user's owned packs into the
// shared store every picker and the marketplace's owned tab read.
func (a *App) refreshOwnedStickers(c *ui.Context) {
	if c == nil {
		c = ui.Current()
	}
	src, ok := a.session.Source.(StickerSource)
	if !ok {
		a.stickers.ownedLoad.Set(false)
		a.stickers.ownedLoaded.Set(true)
		a.stickers.ownedErr.Set("")
		a.stickers.owned.Set(nil)
		return
	}
	a.stickers.ownedGen++
	gen := a.stickers.ownedGen
	a.stickers.ownedLoad.Set(true)
	a.stickers.ownedErr.Set("")
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		list, err := src.ListOwnedStickerPacks(ctx)
		if c == nil {
			return
		}
		c.Post(func() {
			if gen != a.stickers.ownedGen {
				return
			}
			a.stickers.ownedLoad.Set(false)
			a.stickers.ownedLoaded.Set(true)
			if err != nil {
				a.stickers.ownedErr.Set(err.Error())
				return
			}
			a.stickers.owned.Set(list)
		})
	}()
}

func sortedOwnedPacks(list []network.StickerOwnership) []network.StickerOwnership {
	out := append([]network.StickerOwnership(nil), list...)
	sort.SliceStable(out, func(i, j int) bool { return out[i].Order < out[j].Order })
	return out
}

func sortedStickers(list []network.Sticker) []network.Sticker {
	out := append([]network.Sticker(nil), list...)
	sort.SliceStable(out, func(i, j int) bool { return out[i].Order < out[j].Order })
	return out
}

// acquireStickerPack adds a pack to the collection and refreshes pickers.
func (a *App) acquireStickerPack(c *ui.Context, packID string, done func()) {
	src, ok := a.session.Source.(StickerSource)
	if !ok || packID == "" {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		err := src.AcquireStickerPack(ctx, packID)
		if c == nil {
			return
		}
		c.Post(func() {
			if err != nil {
				showSnackbar(c, err.Error())
				return
			}
			if done != nil {
				done()
			}
			showSnackbar(c, locales.StickerPackAdded())
			a.refreshOwnedStickers(c)
		})
	}()
}

// releaseStickerPack removes a pack from the collection and refreshes pickers.
func (a *App) releaseStickerPack(c *ui.Context, packID string, done func()) {
	src, ok := a.session.Source.(StickerSource)
	if !ok || packID == "" {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		err := src.ReleaseStickerPack(ctx, packID)
		if c == nil {
			return
		}
		c.Post(func() {
			if err != nil {
				showSnackbar(c, err.Error())
				return
			}
			if done != nil {
				done()
			}
			showSnackbar(c, locales.StickerPackRemoved())
			a.refreshOwnedStickers(c)
		})
	}()
}

// openStickerPackSheet shows the pack a tapped sticker belongs to, with its
// stickers and an add/remove button for the collection.
func (a *App) openStickerPackSheet(c *ui.Context, placeholder string) {
	placeholder = strings.TrimSpace(placeholder)
	if placeholder == "" || a.stickers.sheetOpen == nil {
		return
	}
	a.stickers.sheetGen++
	gen := a.stickers.sheetGen
	a.stickers.sheetPack.Set(nil)
	a.stickers.sheetList.Set(nil)
	a.stickers.sheetOwned.Set(false)
	a.stickers.sheetErr.Set("")
	a.stickers.sheetLoad.Set(true)
	a.stickers.sheetOpen.Set(true)
	src, ok := a.session.Source.(StickerSource)
	if !ok {
		a.stickers.sheetLoad.Set(false)
		a.stickers.sheetErr.Set(locales.StickerPackUnavailable())
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		prefix, _, _ := strings.Cut(placeholder, "+")
		st, err := src.GetStickerByIdentifier(ctx, placeholder)
		if err == nil && st.Pack != nil && strings.TrimSpace(st.Pack.Prefix) != "" {
			prefix = st.Pack.Prefix
		}
		var pack network.StickerPack
		if err == nil {
			if st.PackID != "" {
				pack, err = src.GetStickerPack(ctx, st.PackID)
			} else if prefix != "" {
				pack, err = src.GetStickerPackByPrefix(ctx, prefix)
			}
		}
		var list []network.Sticker
		owned := false
		if err == nil && pack.ID != "" {
			list, err = src.ListStickerContent(ctx, pack.ID)
		}
		if err == nil && pack.ID != "" {
			owned, _ = src.IsStickerPackOwned(ctx, pack.ID)
		}
		if pack.Prefix == "" {
			pack.Prefix = prefix
		}
		if len(list) > 0 {
			pack.Stickers = list
		}
		c.Post(func() {
			if gen != a.stickers.sheetGen {
				return
			}
			a.stickers.sheetLoad.Set(false)
			if err != nil {
				a.stickers.sheetErr.Set(err.Error())
				return
			}
			a.stickers.sheetPack.Set(&pack)
			a.stickers.sheetList.Set(list)
			a.stickers.sheetOwned.Set(owned)
		})
	}()
}

// stickerPackSheetView mounts the pack sheet dialog at the app root.
func (a *App) stickerPackSheetView() {
	if a.stickers.sheetOpen == nil {
		return
	}
	iui.Dialog(a.stickers.sheetOpen, iui.DialogOptions{
		Title:      locales.StickerPackTitle(),
		CloseLabel: locales.Close(),
		MaxWidth:   520,
		Height:     600,
	}, func() {
		ui.Dynamic(func() {
			loading := a.stickers.sheetLoad.Get()
			errMsg := a.stickers.sheetErr.Get()
			pack := a.stickers.sheetPack.Get()
			list := a.stickers.sheetList.Get()
			owned := a.stickers.sheetOwned.Get()
			switch {
			case loading:
				iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonFeed, Rows: 3})
			case errMsg != "":
				iui.EmptyState(iui.EmptyStateOptions{
					Icon:  iui.GlyphIcon(icons.MaterialWarning),
					Title: locales.StickerPackTitle(),
					Body:  errMsg,
				})
			case pack == nil:
				iui.EmptyState(iui.EmptyStateOptions{
					Icon:  iui.GlyphIcon(icons.MaterialStickyNote2),
					Title: locales.StickerPackNotFound(),
				})
			default:
				a.stickerPackDetailBody(ui.Current(), *pack, list, owned, func(next bool) {
					if next {
						a.acquireStickerPack(ui.Current(), pack.ID, func() { a.stickers.sheetOwned.Set(true) })
					} else {
						a.releaseStickerPack(ui.Current(), pack.ID, func() { a.stickers.sheetOwned.Set(false) })
					}
				})
			}
		})
	})
}

// stickerPackDetailBody renders a pack's header, stickers grid and
// add/remove button, shared by the pack sheet and the pack detail page.
func (a *App) stickerPackDetailBody(
	c *ui.Context,
	pack network.StickerPack,
	list []network.Sticker,
	owned bool,
	onToggleOwned func(next bool),
) {
	if len(list) == 0 && len(pack.Stickers) > 0 {
		list = pack.Stickers
	}
	list = sortedStickers(list)
	body := ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(14, 18, 20, 18), s.Gap(14)))
	body.Children(func() {
		header := ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(14),
			s.Padding(12, 14), s.Radius(iui.RadiusControl), s.Background(iui.CardBg),
		))
		header.Children(func() {
			a.stickerPackIcon(pack, 56, 12)
			info := ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(4)))
			info.Children(func() {
				ui.Text(pack.Name).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(16), s.FontWeight(s.Bold),
					s.TextColor(iui.BaseContent), s.SingleLine(true),
				))
				if desc := strings.TrimSpace(pack.Description); desc != "" {
					ui.Text(desc).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(12.5), s.LineHeight(1.4),
						s.TextColor(iui.Dim), s.MaxLines(2),
					))
				}
				ui.Row().Style(s.Of(
					s.Direction(s.Horizontal), s.Wrap(true), s.Align(s.Center), s.GapX(6), s.GapY(4),
				)).Children(func() {
					a.stickerMetaChip(iui.GlyphIcon(icons.MaterialSell), pack.Prefix)
					a.stickerMetaChip(iui.GlyphIcon(icons.MaterialStickyNote2), locales.StickerPackCount(len(list)))
				})
			})
		})

		if len(list) == 0 {
			ui.Text(locales.NoStickersInPack()).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(13), s.TextColor(iui.Faint),
				s.Padding(12, 0),
			))
		} else {
			grid := ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Width(s.Fill), s.Wrap(true),
				s.GapX(8), s.GapY(8),
			))
			grid.Children(func() {
				for _, st := range list {
					sticker := st
					a.stickerTile(pack, sticker, 64, func() {
						if c != nil {
							c.WriteClipboard(sticker.Placeholder(pack.Prefix))
							showSnackbar(c, locales.StickerCodeCopied())
						}
					})
				}
			})
		}

		label := locales.StickerPackAdd()
		if owned {
			label = locales.StickerPackRemove()
		}
		kind := iui.KindPrimary
		if owned {
			kind = iui.KindOutline
		}
		btn := iui.Button(label, iui.ButtonOptions{
			Kind: kind, Size: iui.SizeMedium,
			OnClick: func() { onToggleOwned(!owned) },
		})
		btn.Style(s.Of(s.Width(s.Fill)))
		btn.Children(func() {
			icon := iui.GlyphIcon(icons.MaterialAddCircle)
			if owned {
				icon = iui.GlyphIcon(icons.MaterialDelete)
			}
			icon.Element(18).Style(s.Of(s.Width(18), s.Height(18)))
			ui.Text(label)
		})
	})
}

func (a *App) stickerMetaChip(icon iui.Icon, label string) {
	chip := ui.Row().Style(s.Of(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4),
		s.Padding(2, 8), s.Radius(iui.RadiusCapsule), s.Background(iui.PillBg.Alpha(0.75)),
	))
	chip.Children(func() {
		icon.Element(12).Style(s.Of(s.Width(12), s.Height(12), s.TextColor(iui.Dim)))
		ui.Text(label).Style(s.Of(
			s.Font(iui.FontSans), s.FontSize(11), s.TextColor(iui.Dim), s.NoWrap(true),
		))
	})
}

func (a *App) stickerPackIcon(pack network.StickerPack, size, radius float32) {
	box := ui.Box().Style(s.Of(
		s.Width(size), s.Height(size), s.NoShrink(true), s.Radius(radius),
		s.Background(iui.Base200), s.Overflow(s.Clip),
		s.Align(s.Center), s.Justify(s.Center),
	))
	box.Children(func() {
		if url := pack.IconURL(a.session.Server); url != "" {
			netimage.Image(url, netimage.Options{
				Placeholder: iui.Base300, Fit: ui.Contain, MaxSide: int(size * 2),
			}).Style(s.Of(s.Width(s.Fill), s.Height(s.Fill)))
			return
		}
		iui.GlyphIcon(icons.MaterialFolder).Element(size * 0.5).Style(s.Of(
			s.Width(size*0.5), s.Height(size*0.5), s.TextColor(iui.Faint),
		))
	})
}

// stickerTile renders one selectable sticker cell with its sticker/emote
// badge, tooltip and label.
func (a *App) stickerTile(pack network.StickerPack, sticker network.Sticker, size float32, onClick func()) ui.Element {
	placeholder := ":" + pack.Prefix + "+" + sticker.Slug + ":"
	label := sticker.DisplayName()
	tip := placeholder
	if label != "" && label != sticker.Slug {
		tip = label + " (" + placeholder + ")"
	}
	name := label
	if name == "" {
		name = placeholder
	}
	btn := ui.ButtonBase().Label(name).Tooltip(tip).Style(s.Of(
		s.Position(s.Relative), s.Width(size), s.Height(size), s.NoShrink(true),
		s.Radius(8), s.Background(iui.Base200), s.Overflow(s.Clip), s.Padding(0),
		s.Hover(s.Background(iui.PillBg)), s.Pressed(s.Background(iui.Base300)),
		cardMotion,
	))
	btn.OnClick(onClick)
	btn.Children(func() {
		if url := network.StickerImageURL(a.session.Server, sticker); url != "" {
			netimage.Image(url, netimage.Options{
				Placeholder: s.Transparent, Fit: ui.Contain, MaxSide: int(size * 2),
			}).Style(s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Padding(5)))
		} else {
			iui.GlyphIcon(icons.MaterialStickyNote2).Element(size * 0.45).Style(s.Of(
				s.Width(size*0.45), s.Height(size*0.45), s.TextColor(iui.Faint),
			))
		}
		bg := iui.Primary
		icon := iui.GlyphIcon(icons.MaterialStickyNote2)
		if sticker.Mode == network.StickerModeEmote {
			bg = iui.Accent
			icon = iui.GlyphIcon(icons.MaterialMood)
		}
		badge := ui.Box().Style(s.Of(
			s.Position(s.Absolute), s.Top(4), s.Right(4),
			s.Width(16), s.Height(16), s.Radius(8),
			s.Background(bg), s.Align(s.Center), s.Justify(s.Center),
		))
		badge.Children(func() {
			icon.Element(10).Style(s.Of(s.Width(10), s.Height(10), s.TextColor(iui.PrimaryContent)))
		})
	})
	return btn
}

// stickerPackChip is one owned pack in a picker's chip rail.
func (a *App) stickerPackChip(pack network.StickerPack, selected bool, onClick func()) ui.Element {
	label := pack.Name
	runes := []rune(label)
	if len(runes) > 8 {
		label = string(runes[:8]) + "…"
	}
	bg := iui.PillBg.Alpha(0.75)
	fg := iui.Dim
	if selected {
		bg = iui.RailActiveBg
		fg = iui.RailActiveInk
	}
	chip := ui.ButtonBase().Label(pack.Name).Tooltip(pack.Name).Style(s.Of(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6),
		s.Height(34), s.Padding(0, 10), s.Radius(iui.RadiusCapsule),
		s.Background(bg), s.TextColor(fg), s.NoShrink(true),
		s.Hover(s.Background(iui.Base300), s.TextColor(iui.BaseContent)),
		s.Pressed(s.Background(iui.Base300)),
		cardMotion,
	))
	chip.OnClick(onClick)
	chip.Children(func() {
		avatar := ui.Box().Style(s.Of(
			s.Width(18), s.Height(18), s.Radius(9), s.NoShrink(true),
			s.Background(iui.Base200), s.Overflow(s.Clip),
			s.Align(s.Center), s.Justify(s.Center),
		))
		avatar.Children(func() {
			if url := pack.IconURL(a.session.Server); url != "" {
				netimage.Image(url, netimage.Options{
					Placeholder: s.Transparent, Fit: ui.Cover, MaxSide: 48,
				}).Style(s.Of(s.Width(s.Fill), s.Height(s.Fill)))
				return
			}
			iui.GlyphIcon(icons.MaterialStickyNote2).Element(11).Style(s.Of(
				s.Width(11), s.Height(11), s.TextColor(iui.Dim),
			))
		})
		ui.Text(label).Style(s.Of(
			s.Font(iui.FontSans), s.FontSize(12.5), s.FontWeight(s.Semibold),
			s.TextColor(fg), s.NoWrap(true),
		))
	})
	return chip
}

type stickerPickerOptions struct {
	Height  float32
	Header  bool
	OnPick  func(pack network.StickerPack, sticker network.Sticker)
	OnClose func()
}

// stickerPicker renders the user's owned sticker packs as chips over the
// selected pack's sticker grid. Picking calls OnPick with the pack and
// sticker; it does not insert the placeholder itself.
func (a *App) stickerPicker(opts stickerPickerOptions) ui.Element {
	c := ui.Current()
	selected := ui.NewSignal(0)
	ui.Effect(func() {
		if !a.stickers.ownedLoaded.Get() && !a.stickers.ownedLoad.Get() {
			a.refreshOwnedStickers(c)
		}
	})
	host := ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(8)))
	if opts.Height > 0 {
		host.Style(s.Of(s.Height(opts.Height)))
	}
	host.Children(func() {
		if opts.Header {
			head := ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(8),
				s.Padding(2, 10, 0, 10),
			))
			head.Children(func() {
				iui.GlyphIcon(icons.MaterialStickyNote2).Element(19).Style(s.Of(s.Width(19), s.Height(19), s.TextColor(iui.BaseContent)))
				ui.Text(locales.Stickers()).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(15), s.FontWeight(s.Bold), s.TextColor(iui.BaseContent),
				))
				ui.Box().Style(s.Of(s.Grow(1)))
				if opts.OnClose != nil {
					closeBtn := ui.ButtonBase().Label(locales.Close()).Tooltip(locales.Close()).Style(s.Of(
						s.Width(28), s.Height(28), s.Radius(14), s.Align(s.Center), s.Justify(s.Center),
						s.Background(s.Transparent), s.TextColor(iui.Dim),
						s.Hover(s.Background(iui.PillBg), s.TextColor(iui.BaseContent)),
						iui.ButtonMotion,
					))
					closeBtn.OnClick(opts.OnClose)
					closeBtn.Children(func() {
						iui.GlyphIcon(icons.MaterialClose).Element(16).Style(s.Of(s.Width(16), s.Height(16)))
					})
				}
			})
		}
		body := ui.Column().Style(s.Of(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Gap(6)))
		body.Children(func() {
			ui.Dynamic(func() {
				loading := a.stickers.ownedLoad.Get()
				errMsg := a.stickers.ownedErr.Get()
				list := a.stickers.owned.Get()
				if loading && len(list) == 0 {
					ui.Text(locales.Loading()).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(13), s.TextColor(iui.Faint), s.Padding(16, 8),
					))
					return
				}
				if errMsg != "" && len(list) == 0 {
					ui.Column().Style(s.Of(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Gap(8), s.Padding(16))).Children(func() {
						ui.Text(errMsg).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.Error), s.Align(s.Center),
						))
						iui.Button(locales.Retry(), iui.ButtonOptions{
							Size: iui.SizeSmall,
							OnClick: func() {
								a.stickers.ownedLoaded.Set(false)
								a.refreshOwnedStickers(c)
							},
						})
					})
					return
				}
				packs := make([]network.StickerPack, 0, len(list))
				for _, own := range sortedOwnedPacks(list) {
					if own.Pack != nil {
						packs = append(packs, *own.Pack)
					}
				}
				if len(packs) == 0 {
					ui.Column().Style(s.Of(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Gap(10), s.Padding(16))).Children(func() {
						iui.GlyphIcon(icons.MaterialEmojiSymbols).Element(26).Style(s.Of(s.Width(26), s.Height(26), s.TextColor(iui.Faint)))
						ui.Text(locales.NoStickerPacks()).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(13), s.TextColor(iui.Dim),
						))
						iui.Button(locales.Refresh(), iui.ButtonOptions{
							Size: iui.SizeSmall,
							OnClick: func() {
								a.stickers.ownedLoaded.Set(false)
								a.refreshOwnedStickers(c)
							},
						})
					})
					return
				}
				idx := selected.Get()
				if idx < 0 {
					idx = 0
				}
				if idx >= len(packs) {
					idx = len(packs) - 1
				}
				iui.HScroll(iui.HScrollOptions{
					Gap: 6, PaddingX: 4, PaddingY: 2, NoScrollButtons: true,
					Content: func() {
						for i, pack := range packs {
							pi := i
							p := pack
							a.stickerPackChip(p, i == idx, func() { selected.Set(pi) })
						}
					},
				})
				pack := packs[idx]
				stickers := sortedStickers(pack.Stickers)
				if len(stickers) == 0 {
					ui.Box().Style(s.Of(s.Grow(1), s.Align(s.Center), s.Justify(s.Center))).Children(func() {
						ui.Text(locales.NoStickersInPack()).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(13), s.TextColor(iui.Faint),
						))
					})
					return
				}
				sv := iui.ScrollView(iui.ScrollOptions{Extent: 16, Color: iui.Base100}, func() {
					grid := ui.Row().Style(s.Of(
						s.Direction(s.Horizontal), s.Width(s.Fill), s.Wrap(true),
						s.GapX(8), s.GapY(8), s.Padding(4, 4, 8, 4),
					))
					grid.Children(func() {
						for _, st := range stickers {
							sticker := st
							a.stickerTile(pack, sticker, 56, func() {
								if opts.OnPick != nil {
									opts.OnPick(pack, sticker)
								}
							})
						}
					})
				})
				sv.Style(s.Of(s.Grow(1), s.MinHeight(0)))
			})
		})
	})
	return host
}

// stickersPage renders Solian's StickerMarketplaceScreen: a marketplace tab
// with search and popularity/date sorting, and a tab of the user's owned
// packs with reordering and removal.
func (a *App) stickersPage(wide func() bool) {
	c := ui.Current()
	_, hasSource := a.session.Source.(StickerSource)
	authed := strings.TrimSpace(a.session.Token) != "" || (hasSource && a.session.Source != nil && isStubSource(a.session.Source))

	tab := ui.NewSignal("marketplace")
	sortByUsage := ui.NewSignal(true)
	search := ui.NewSignal("")
	query := ui.NewSignal("")
	packs := ui.NewSignalFunc[[]network.StickerPack](nil, nil)
	total := ui.NewSignal(0)
	loading := ui.NewSignal(false)
	loadingMore := ui.NewSignal(false)
	errMsg := ui.NewSignal("")
	loaded := ui.NewSignal(false)
	gen := 0

	removeOpen := ui.NewSignal(false)
	removeTarget := ui.NewSignalFunc[*network.StickerOwnership](nil, nil)

	load := func(offset int, appendMode bool) {
		src, ok := a.session.Source.(StickerSource)
		if !ok {
			loading.Set(false)
			loadingMore.Set(false)
			errMsg.Set(locales.StickerPackUnavailable())
			return
		}
		gen++
		curGen := gen
		if appendMode {
			loadingMore.Set(true)
		} else {
			loading.Set(true)
			errMsg.Set("")
		}
		q := network.StickerPackQuery{
			Offset: offset, Take: 20,
			Query: strings.TrimSpace(query.Peek()),
		}
		if sortByUsage.Peek() {
			q.Order = "usage"
		}
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			page, err := src.ListStickerPacks(ctx, q)
			if c == nil {
				return
			}
			c.Post(func() {
				if curGen != gen {
					return
				}
				loading.Set(false)
				loadingMore.Set(false)
				if err != nil {
					errMsg.Set(err.Error())
					if !appendMode {
						packs.Set(nil)
					}
					return
				}
				errMsg.Set("")
				total.Set(page.Total)
				if appendMode {
					next := append(append([]network.StickerPack(nil), packs.Peek()...), page.Packs...)
					packs.Set(next)
				} else {
					packs.Set(page.Packs)
				}
			})
		}()
	}

	ui.Effect(func() {
		if loaded.Get() {
			return
		}
		loaded.Set(true)
		load(0, false)
	})

	var cancelDebounce func()
	ui.WatchFunc(search.Get, func(v, prev string) {
		if v == prev {
			return
		}
		if cancelDebounce != nil {
			cancelDebounce()
		}
		cancelDebounce = c.After(400*time.Millisecond, func() {
			query.Set(v)
			load(0, false)
		})
	}, nil)
	ui.OnCleanup(func() {
		if cancelDebounce != nil {
			cancelDebounce()
		}
	})

	iui.ConfirmAction(removeOpen, iui.ConfirmOptions{
		Title:       locales.StickerPackRemove(),
		Body:        locales.StickerPackRemoveConfirm(),
		Action:      locales.Delete(),
		CancelLabel: locales.Cancel(),
		Tone:        iui.ToneDanger,
		OnConfirm: func() {
			own := removeTarget.Peek()
			removeOpen.Set(false)
			if own != nil {
				a.releaseStickerPack(c, own.PackID, nil)
			}
		},
		OnCancel: func() { removeOpen.Set(false) },
	})

	page := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Height(s.Fill), s.Background(iui.Base100),
	))
	page.Children(func() {
		a.subPageHeader(locales.Stickers(), iui.GlyphIcon(icons.MaterialStickyNote2), func() {
			ui.Dynamic(func() {
				if tab.Get() != "marketplace" {
					return
				}
				label := locales.OrderByReleaseDate()
				icon := iui.GlyphIcon(icons.MaterialSchedule)
				if sortByUsage.Get() {
					label = locales.OrderByPopularity()
					icon = iui.GlyphIcon(icons.MaterialLocalFireDepartment)
				}
				headerIcon(label, icon, func() {
					sortByUsage.Set(!sortByUsage.Peek())
					load(0, false)
				})
			})
		})
		host := ui.Box().Style(s.Of(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Align(s.Center)))
		host.Children(func() {
			feedColumn(func() {
				if !hasSource {
					iui.EmptyState(iui.EmptyStateOptions{
						Icon:  iui.GlyphIcon(icons.MaterialStickyNote2),
						Title: locales.Stickers(),
						Body:  locales.StickerPackUnavailable(),
					})
					return
				}
				ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(0, 12, 8, 12), s.Gap(10))).Children(func() {
					iui.SegmentedTabs(tab, []iui.Tab{
						{Key: "marketplace", Label: locales.Marketplace()},
						{Key: "owned", Label: locales.MyStickers()},
					}, iui.TabBoxOptions{Label: locales.Stickers()})
				})
				ui.Dynamic(func() {
					if tab.Get() == "owned" {
						a.ownedStickersTab(c, authed, removeOpen, removeTarget)
						return
					}
					a.marketplaceStickersTab(c, search, packs, total, loading, loadingMore, errMsg, load)
				})
			})
		})
	})
}

func (a *App) marketplaceStickersTab(
	c *ui.Context,
	search *ui.Signal[string],
	packs *ui.Signal[[]network.StickerPack],
	total *ui.Signal[int],
	loading *ui.Signal[bool],
	loadingMore *ui.Signal[bool],
	errMsg *ui.Signal[string],
	load func(offset int, appendMode bool),
) {
	sv := iui.ScrollView(iui.ScrollOptions{Extent: 24, Color: iui.Base100}, func() {
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(0, 4, 32, 4), s.Gap(12))).Children(func() {
			iui.SearchField(search, iui.SearchOptions{
				Placeholder: locales.StickerSearch(),
				Label:       locales.StickerSearch(),
				ClearLabel:  locales.Close(),
				Size:        iui.SizeSmall,
			})
			ui.Dynamic(func() {
				if loading.Get() {
					iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonFeed, Rows: 3})
					return
				}
				if msg := errMsg.Get(); msg != "" && len(packs.Get()) == 0 {
					iui.EmptyState(iui.EmptyStateOptions{
						Icon:  iui.GlyphIcon(icons.MaterialWarning),
						Title: locales.Stickers(),
						Body:  msg,
						Action: func() {
							load(0, false)
						},
					})
					return
				}
				list := packs.Get()
				if len(list) == 0 {
					iui.EmptyState(iui.EmptyStateOptions{
						Icon:  iui.GlyphIcon(icons.MaterialStickyNote2),
						Title: locales.NoStickerPacks(),
					})
					return
				}
				ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(12))).Children(func() {
					for _, pack := range list {
						p := pack
						a.marketplacePackCard(p)
					}
				})
			})
			autoLoadMore(
				func() bool {
					return len(packs.Get()) < total.Get() && !loading.Get() && errMsg.Get() == ""
				},
				loadingMore.Get,
				func() int { return len(packs.Get()) },
				func() { load(len(packs.Peek()), true) },
			)
		})
	})
	sv.Style(s.Of(s.Grow(1), s.MinHeight(0)))
}

func (a *App) marketplacePackCard(pack network.StickerPack) {
	stickers := sortedStickers(pack.Stickers)
	card := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Radius(iui.RadiusCard), s.Background(iui.CardBg), s.Overflow(s.Clip),
	))
	card.Children(func() {
		if len(stickers) > 0 {
			preview := ui.Column().Style(s.Of(
				s.Width(s.Fill), s.Padding(16), s.Gap(8), s.Background(iui.Base200),
			))
			preview.Children(func() {
				for row := 0; row < 2; row++ {
					start := row * 4
					if start >= len(stickers) {
						break
					}
					count := min(4, len(stickers)-start)
					rowEl := ui.Row().Style(s.Of(
						s.Direction(s.Horizontal), s.Width(s.Fill),
						s.Align(s.Center), s.Justify(s.Center), s.Gap(8),
					))
					rowEl.Children(func() {
						for i := 0; i < count; i++ {
							sticker := stickers[start+i]
							tile := ui.Box().Style(s.Of(
								s.Width(64), s.Height(64), s.Radius(8), s.NoShrink(true),
								s.Background(iui.Base100), s.Overflow(s.Clip), s.Padding(4),
							))
							tile.Children(func() {
								if url := network.StickerImageURL(a.session.Server, sticker); url != "" {
									netimage.Image(url, netimage.Options{
										Placeholder: s.Transparent, Fit: ui.Contain, MaxSide: 128,
									}).Style(s.Of(s.Width(s.Fill), s.Height(s.Fill)))
								}
							})
						}
					})
				}
			})
		}
		row := ui.ButtonBase().Label(pack.Name).Style(s.Of(
			s.Direction(s.Horizontal), s.Width(s.Fill), s.Padding(12, 14),
			s.Align(s.Center), s.Gap(12), s.Background(s.Transparent),
			s.Hover(s.Background(iui.CardBgHover)),
		))
		row.OnClick(func() { a.openStickerPack(pack.ID) })
		row.Children(func() {
			a.stickerPackIcon(pack, 48, 10)
			info := ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2)))
			info.Children(func() {
				ui.Text(pack.Name).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(15), s.FontWeight(s.Semibold),
					s.TextColor(iui.BaseContent), s.SingleLine(true),
				))
				if desc := strings.TrimSpace(pack.Description); desc != "" {
					ui.Text(desc).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.Dim), s.SingleLine(true),
					))
				}
			})
			iui.GlyphIcon(icons.MaterialChevronRight).Element(18).Style(s.Of(
				s.Width(18), s.Height(18), s.TextColor(iui.Faint), s.NoShrink(true),
			))
		})
	})
}

func (a *App) ownedStickersTab(
	c *ui.Context,
	authed bool,
	removeOpen *ui.Signal[bool],
	removeTarget *ui.Signal[*network.StickerOwnership],
) {
	if !authed {
		iui.EmptyState(iui.EmptyStateOptions{
			Icon:  iui.GlyphIcon(icons.MaterialStickyNote2),
			Title: locales.StickerSignInTitle(),
			Body:  locales.StickerSignInBody(),
			Action: func() {
				iui.ButtonPrimary(locales.SettingsTitle(), iui.ButtonOptions{
					Size: iui.SizeSmall, OnClick: a.openSettings,
				})
			},
		})
		return
	}
	ui.Effect(func() {
		if !a.stickers.ownedLoaded.Get() && !a.stickers.ownedLoad.Get() {
			a.refreshOwnedStickers(c)
		}
	})
	ui.Dynamic(func() {
		loading := a.stickers.ownedLoad.Get()
		errMsg := a.stickers.ownedErr.Get()
		list := a.stickers.owned.Get()
		if loading && len(list) == 0 {
			iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonFeed, Rows: 3})
			return
		}
		if errMsg != "" && len(list) == 0 {
			iui.EmptyState(iui.EmptyStateOptions{
				Icon:  iui.GlyphIcon(icons.MaterialWarning),
				Title: locales.MyStickers(),
				Body:  errMsg,
				Action: func() {
					a.stickers.ownedLoaded.Set(false)
					a.refreshOwnedStickers(c)
				},
			})
			return
		}
		ordered := sortedOwnedPacks(list)
		if len(ordered) == 0 {
			iui.EmptyState(iui.EmptyStateOptions{
				Icon:  iui.GlyphIcon(icons.MaterialStickyNote2),
				Title: locales.NoStickerPacks(),
			})
			return
		}
		sv := iui.ScrollView(iui.ScrollOptions{Extent: 24, Color: iui.Base100}, func() {
			ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(0, 4, 32, 4), s.Gap(10))).Children(func() {
				for i, own := range ordered {
					idx := i
					ownership := own
					a.ownedPackCard(c, ownership, idx, ordered, removeOpen, removeTarget)
				}
			})
		})
		sv.Style(s.Of(s.Grow(1), s.MinHeight(0)))
	})
}

func (a *App) ownedPackCard(
	c *ui.Context,
	own network.StickerOwnership,
	idx int,
	ordered []network.StickerOwnership,
	removeOpen *ui.Signal[bool],
	removeTarget *ui.Signal[*network.StickerOwnership],
) {
	pack := own.Pack
	card := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Padding(12), s.Gap(8),
		s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
	))
	card.Children(func() {
		row := ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(10),
		))
		row.Children(func() {
			if pack != nil {
				a.stickerPackIcon(*pack, 44, 10)
			}
			info := ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2)))
			info.Children(func() {
				name := own.PackID
				desc := ""
				if pack != nil {
					name = pack.Name
					desc = pack.Description
				}
				ui.Text(name).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(14), s.FontWeight(s.Semibold),
					s.TextColor(iui.BaseContent), s.SingleLine(true),
				))
				if strings.TrimSpace(desc) != "" {
					ui.Text(desc).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim), s.SingleLine(true),
					))
				}
			})
			iconBtn := func(label string, icon iui.Icon, disabled bool, onClick func()) {
				btn := ui.ButtonBase().Label(label).Tooltip(label).Style(s.Of(
					s.Width(32), s.Height(32), s.Radius(16), s.NoShrink(true),
					s.Align(s.Center), s.Justify(s.Center),
					s.Background(s.Transparent), s.TextColor(iui.Dim),
					s.Hover(s.Background(iui.PillBg), s.TextColor(iui.BaseContent)),
					s.Disabled(s.Opacity(0.35)),
					iui.ButtonMotion,
				))
				if disabled {
					btn.Disabled(true)
				} else {
					btn.OnClick(onClick)
				}
				btn.Children(func() {
					icon.Element(17).Style(s.Of(s.Width(17), s.Height(17)))
				})
			}
			iconBtn(locales.MoveUp(), iui.GlyphIcon(icons.MaterialArrowUpward), idx == 0, func() {
				a.moveOwnedStickerPack(c, ordered, idx, idx-1)
			})
			iconBtn(locales.MoveDown(), iui.GlyphIcon(icons.MaterialArrowDownward), idx >= len(ordered)-1, func() {
				a.moveOwnedStickerPack(c, ordered, idx, idx+1)
			})
			iconBtn(locales.StickerPackRemove(), iui.GlyphIcon(icons.MaterialDelete), false, func() {
				cp := own
				removeTarget.Set(&cp)
				removeOpen.Set(true)
			})
		})
		if pack != nil {
			stickers := sortedStickers(pack.Stickers)
			if len(stickers) == 0 {
				ui.Text(locales.NoStickersInPack()).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Faint),
				))
			} else {
				iui.HScroll(iui.HScrollOptions{
					Gap: 6, PaddingX: 0, PaddingY: 0, NoScrollButtons: true,
					Content: func() {
						for _, st := range stickers {
							sticker := st
							p := *pack
							a.stickerTile(p, sticker, 48, func() {
								if c != nil {
									c.WriteClipboard(sticker.Placeholder(p.Prefix))
									showSnackbar(c, locales.StickerCodeCopied())
								}
							})
						}
					},
				})
			}
		}
	})
}

func (a *App) moveOwnedStickerPack(c *ui.Context, ordered []network.StickerOwnership, from, to int) {
	if from == to || from < 0 || to < 0 || from >= len(ordered) || to >= len(ordered) {
		return
	}
	reordered := append([]network.StickerOwnership(nil), ordered...)
	item := reordered[from]
	reordered = append(reordered[:from], reordered[from+1:]...)
	reordered = append(reordered[:to], append([]network.StickerOwnership{item}, reordered[to:]...)...)
	next := make([]network.StickerOwnership, len(reordered))
	items := make([]network.StickerOrderItem, len(reordered))
	for i, own := range reordered {
		own.Order = i
		next[i] = own
		items[i] = network.StickerOrderItem{ID: own.ID, Order: i}
	}
	a.stickers.owned.Set(next)
	src, ok := a.session.Source.(StickerSource)
	if !ok {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		err := src.ReorderOwnedStickerPacks(ctx, items)
		if c == nil {
			return
		}
		c.Post(func() {
			if err != nil {
				a.stickers.owned.Set(ordered)
				showSnackbar(c, err.Error())
				return
			}
			a.refreshOwnedStickers(c)
		})
	}()
}

// openStickerPack pushes the marketplace pack detail page.
func (a *App) openStickerPack(id string) {
	if strings.TrimSpace(id) == "" {
		return
	}
	a.pushRoute(stickerPackPath(id))
}

// stickerPackDetailPage renders Solian's StickerMarketplacePackDetailScreen.
func (a *App) stickerPackDetailPage(packID string, wide func() bool) {
	c := ui.Current()
	packSig := ui.NewSignalFunc[*network.StickerPack](nil, nil)
	listSig := ui.NewSignalFunc[[]network.Sticker](nil, nil)
	ownedSig := ui.NewSignal(false)
	loading := ui.NewSignal(true)
	errMsg := ui.NewSignal("")
	reload := ui.NewSignal(0)

	ui.Effect(func() {
		_ = reload.Get()
		src, ok := a.session.Source.(StickerSource)
		if !ok {
			loading.Set(false)
			errMsg.Set(locales.StickerPackUnavailable())
			return
		}
		loading.Set(true)
		errMsg.Set("")
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			pack, err := src.GetStickerPack(ctx, packID)
			var list []network.Sticker
			if err == nil {
				list, err = src.ListStickerContent(ctx, packID)
			}
			owned := false
			if err == nil {
				owned, _ = src.IsStickerPackOwned(ctx, packID)
			}
			if len(list) > 0 {
				pack.Stickers = list
			}
			c.Post(func() {
				loading.Set(false)
				if err != nil {
					errMsg.Set(err.Error())
					return
				}
				cp := pack
				packSig.Set(&cp)
				listSig.Set(list)
				ownedSig.Set(owned)
			})
		}()
	})

	page := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Height(s.Fill), s.Background(iui.Base100),
	))
	page.Children(func() {
		a.subPageHeader(locales.StickerPackTitle(), iui.GlyphIcon(icons.MaterialStickyNote2), nil)
		host := ui.Box().Style(s.Of(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Align(s.Center)))
		host.Children(func() {
			feedColumn(func() {
				sv := iui.ScrollView(iui.ScrollOptions{Extent: 24, Color: iui.Base100}, func() {
					ui.Dynamic(func() {
						if loading.Get() {
							iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonFeed, Rows: 3})
							return
						}
						if msg := errMsg.Get(); msg != "" {
							iui.EmptyState(iui.EmptyStateOptions{
								Icon:  iui.GlyphIcon(icons.MaterialWarning),
								Title: locales.StickerPackTitle(),
								Body:  msg,
								Action: func() {
									reload.Set(reload.Peek() + 1)
								},
							})
							return
						}
						pack := packSig.Get()
						if pack == nil {
							iui.EmptyState(iui.EmptyStateOptions{
								Icon:  iui.GlyphIcon(icons.MaterialStickyNote2),
								Title: locales.StickerPackNotFound(),
							})
							return
						}
						owned := ownedSig.Get()
						a.stickerPackDetailBody(c, *pack, listSig.Get(), owned, func(next bool) {
							if next {
								a.acquireStickerPack(c, pack.ID, func() { ownedSig.Set(true) })
							} else {
								a.releaseStickerPack(c, pack.ID, func() { ownedSig.Set(false) })
							}
						})
					})
				})
				sv.Style(s.Of(s.Grow(1), s.MinHeight(0)))
			})
		})
	})
}
