package ui

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	"solian/assets"
	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf/blueprints/iui"
	"src.solsynth.dev/islandui/iuf/icons"
	s "src.solsynth.dev/islandui/iuf/style"
	"src.solsynth.dev/islandui/iuf/ui"
	"src.solsynth.dev/islandui/iuf/ui/netimage"
)

// ReactionSource optionally reads and toggles reactions on posts.
type ReactionSource interface {
	ReactPost(ctx context.Context, postID, symbol string, attitude int) (removed bool, err error)
	ListPostReactions(ctx context.Context, postID, symbol string, offset, take int) (network.ReactionPage, error)
}

// PostActionSource optionally performs bookmark and boost mutations on posts.
type PostActionSource interface {
	BoostPost(ctx context.Context, postID string) error
	ToggleBookmark(ctx context.Context, postID string, currentlyBookmarked bool) error
}

type reactionTemplate struct {
	Symbol   string
	Emoji    string
	Attitude int // 0=positive, 1=neutral, 2=negative
}

// reactionTemplates matches Solian's kReactionTemplates in solar_network_sdk.
var reactionTemplates = []reactionTemplate{
	// Positive (attitude 0)
	{Symbol: "thumb_up", Emoji: "👍", Attitude: 0},
	{Symbol: "heart", Emoji: "❤️", Attitude: 0},
	{Symbol: "clap", Emoji: "👏", Attitude: 0},
	{Symbol: "laugh", Emoji: "😂", Attitude: 0},
	{Symbol: "party", Emoji: "🎉", Attitude: 0},
	{Symbol: "salute", Emoji: "🫡", Attitude: 0},
	// Neutral (attitude 1)
	{Symbol: "hello", Emoji: "👋", Attitude: 1},
	{Symbol: "confuse", Emoji: "🧐", Attitude: 1},
	{Symbol: "shock", Emoji: "😱", Attitude: 1},
	{Symbol: "speechless", Emoji: "😶", Attitude: 1},
	{Symbol: "ridicule", Emoji: "😏", Attitude: 1},
	{Symbol: "pray", Emoji: "🙏", Attitude: 1},
	{Symbol: "cry", Emoji: "😭", Attitude: 1},
	// Negative (attitude 2)
	{Symbol: "thumb_down", Emoji: "👎", Attitude: 2},
	{Symbol: "angry", Emoji: "😡", Attitude: 2},
}

func reactionAttitude(symbol string) int {
	for _, t := range reactionTemplates {
		if t.Symbol == symbol {
			return t.Attitude
		}
	}
	return 1 // custom reactions default to neutral
}

func reactionEmoji(symbol string) string {
	for _, t := range reactionTemplates {
		if t.Symbol == symbol {
			return t.Emoji
		}
	}
	return "✨"
}

func reactionLabel(symbol string) string {
	switch symbol {
	case "thumb_up":
		return locales.ReactionThumbUp()
	case "thumb_down":
		return locales.ReactionThumbDown()
	case "cry":
		return locales.ReactionCry()
	case "confuse":
		return locales.ReactionConfuse()
	case "hello":
		return locales.ReactionHello()
	case "shock":
		return locales.ReactionShock()
	case "speechless":
		return locales.ReactionSpeechless()
	case "ridicule":
		return locales.ReactionRidicule()
	case "salute":
		return locales.ReactionSalute()
	case "clap":
		return locales.ReactionClap()
	case "laugh":
		return locales.ReactionLaugh()
	case "angry":
		return locales.ReactionAngry()
	case "party":
		return locales.ReactionParty()
	case "pray":
		return locales.ReactionPray()
	case "heart":
		return locales.ReactionHeart()
	default:
		if _, slug, ok := strings.Cut(symbol, "+"); ok && slug != "" {
			return slug
		}
		return symbol
	}
}

type reactionSnapshot struct {
	Counts map[string]int
	Made   map[string]bool
}

// reactionsStore holds the post-level overrides and the reaction details
// dialog: optimistic reaction/bookmark state applied over server data and the
// dialog that lists who reacted.
type reactionsStore struct {
	overrides    *ui.Signal[map[string]reactionSnapshot]
	bookmarks    *ui.Signal[map[string]bool]
	dialogOpen   *ui.Signal[bool]
	dialogPost   *ui.Signal[*network.Post]
	dialogTab    *ui.Signal[string]
	dialogFilter *ui.Signal[string]
}

func newReactionStore() *reactionsStore {
	return &reactionsStore{
		overrides:    ui.NewSignalFunc(map[string]reactionSnapshot{}, nil),
		bookmarks:    ui.NewSignalFunc(map[string]bool{}, nil),
		dialogOpen:   ui.NewSignal(false),
		dialogPost:   ui.NewSignalFunc[*network.Post](nil, nil),
		dialogTab:    ui.NewSignal("overview"),
		dialogFilter: ui.NewSignal(""),
	}
}

func (a *App) postReactions(p network.Post) (map[string]int, map[string]bool) {
	if a.reactions.overrides != nil {
		if ov, ok := a.reactions.overrides.Get()[p.ID]; ok {
			return ov.Counts, ov.Made
		}
	}
	return p.ReactionsCount, p.ReactionsMade
}

func (a *App) postReactionsPeek(p network.Post) (map[string]int, map[string]bool) {
	if a.reactions.overrides != nil {
		if ov, ok := a.reactions.overrides.Peek()[p.ID]; ok {
			return ov.Counts, ov.Made
		}
	}
	return p.ReactionsCount, p.ReactionsMade
}

func (a *App) setReactionOverride(postID string, counts map[string]int, made map[string]bool) {
	if a.reactions.overrides == nil {
		return
	}
	cur := a.reactions.overrides.Peek()
	next := make(map[string]reactionSnapshot, len(cur)+1)
	maps.Copy(next, cur)
	next[postID] = reactionSnapshot{Counts: counts, Made: made}
	a.reactions.overrides.Set(next)
}

func (a *App) openReactionDialog(p network.Post, filterSymbol string) {
	if a.reactions.dialogPost == nil || a.reactions.dialogOpen == nil {
		return
	}
	cp := p
	a.reactions.dialogPost.Set(&cp)
	if a.reactions.dialogFilter != nil {
		a.reactions.dialogFilter.Set(filterSymbol)
	}
	if a.reactions.dialogTab != nil {
		if filterSymbol != "" {
			a.reactions.dialogTab.Set("who")
		} else {
			a.reactions.dialogTab.Set("overview")
		}
	}
	a.reactions.dialogOpen.Set(true)
}

func (a *App) toggleReaction(p network.Post, symbol string, attitude int) {
	c := ui.Current()
	rs, ok := a.session.Source.(ReactionSource)
	if !ok {
		if c != nil {
			showSnackbar(c, locales.ReactionSignInRequired())
		}
		return
	}
	// When talking to the real Solar Network server, require a bearer token.
	if _, isClient := a.session.Source.(*network.Client); isClient && strings.TrimSpace(a.session.Token) == "" {
		if c != nil {
			showSnackbar(c, locales.ReactionSignInRequired())
		}
		return
	}

	curCounts, curMade := a.postReactionsPeek(p)
	nextCounts := make(map[string]int, len(curCounts)+1)
	maps.Copy(nextCounts, curCounts)
	nextMade := make(map[string]bool, len(curMade)+1)
	maps.Copy(nextMade, curMade)

	wasMade := nextMade[symbol]
	if wasMade {
		nextMade[symbol] = false
		if nextCounts[symbol] > 0 {
			nextCounts[symbol]--
		}
		if nextCounts[symbol] <= 0 {
			delete(nextCounts, symbol)
		}
	} else {
		nextMade[symbol] = true
		nextCounts[symbol]++
	}
	a.setReactionOverride(p.ID, nextCounts, nextMade)

	go func() {
		removed, err := rs.ReactPost(context.Background(), p.ID, symbol, attitude)
		if c == nil {
			return
		}
		c.Post(func() {
			if err != nil {
				// Roll back optimistic update on failure.
				origCounts := make(map[string]int, len(curCounts))
				maps.Copy(origCounts, curCounts)
				origMade := make(map[string]bool, len(curMade))
				maps.Copy(origMade, curMade)
				a.setReactionOverride(p.ID, origCounts, origMade)
				showSnackbar(c, locales.ReactionFailed(err.Error()))
				return
			}
			// Reconcile with the server's actual add/remove result if needed.
			wantMade := !removed
			if wantMade != !wasMade {
				fixedCounts := make(map[string]int, len(curCounts)+1)
				maps.Copy(fixedCounts, curCounts)
				fixedMade := make(map[string]bool, len(curMade)+1)
				maps.Copy(fixedMade, curMade)
				fixedMade[symbol] = wantMade
				if wantMade {
					fixedCounts[symbol]++
				} else {
					if fixedCounts[symbol] > 0 {
						fixedCounts[symbol]--
					}
					if fixedCounts[symbol] <= 0 {
						delete(fixedCounts, symbol)
					}
				}
				a.setReactionOverride(p.ID, fixedCounts, fixedMade)
			}
		})
	}()
}

// reactionIcon draws a built-in WebP sticker, a remote custom sticker
// (pack+slug), or an emoji fallback.
func (a *App) reactionIcon(symbol string, size float32) {
	if strings.Contains(symbol, "+") {
		pic := netimage.Image(network.StickerLookupURL(a.session.Server, symbol), netimage.Options{
			Placeholder: iui.PillBg,
			Fit:         ui.Contain,
			MaxSide:     128,
		})
		pic.Style(s.Of(s.Width(size), s.Height(size), s.NoShrink(true)))
		return
	}
	if bm := assets.ReactionSticker(symbol); bm != nil {
		ui.Image(bm).Fit(ui.Contain).Style(s.Of(
			s.Width(size), s.Height(size), s.NoShrink(true),
		))
		return
	}
	ui.Text(reactionEmoji(symbol)).Style(s.Of(
		s.FontSize(size*0.75), s.NoWrap(true), s.NoShrink(true),
	))
}

type reactionEntry struct {
	symbol string
	count  int
}

func sortedReactions(counts map[string]int) []reactionEntry {
	entries := make([]reactionEntry, 0, len(counts))
	for sym, n := range counts {
		if n > 0 {
			entries = append(entries, reactionEntry{symbol: sym, count: n})
		}
	}
	slices.SortFunc(entries, func(a, b reactionEntry) int {
		if a.count != b.count {
			return b.count - a.count
		}
		return strings.Compare(a.symbol, b.symbol)
	})
	return entries
}

// postReactionList renders Solian's PostReactionList under a post: the
// "+ React" button followed by one interactive chip per active reaction.
func (a *App) postReactionList(p network.Post) {
	ui.Dynamic(func() {
		counts, made := a.postReactions(p)
		entries := sortedReactions(counts)

		ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Width(s.Fill), s.Wrap(true),
			s.Align(s.Center), s.GapX(6), s.GapY(6),
		)).Children(func() {
			reactBtn := ui.ButtonBase().Label(locales.React()).Tooltip(locales.Reactions()).Style(s.Of(
				s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Center), s.Gap(5),
				s.Width(s.Fit), s.Height(30), s.Padding(0, 11), s.NoShrink(true),
				s.Radius(iui.RadiusCapsule), s.Background(iui.PillBg.Alpha(0.75)), s.TextColor(iui.Dim),
				s.Font(iui.FontSans), s.FontSize(13), s.FontWeight(s.Medium),
				s.Hover(s.Background(iui.Base300), s.TextColor(iui.BaseContent)),
				s.Pressed(s.Background(iui.Base300)),
				cardMotion,
			))
			reactBtn.OnClick(func() { a.openReactionDialog(p, "") })
			reactBtn.Children(func() {
				iui.GlyphIcon(icons.MaterialAddReaction).Element(15).Style(s.Of(s.Width(15), s.Height(15)))
				ui.Text(locales.React())
			})

			for _, entry := range entries {
				sym := entry.symbol
				cnt := entry.count
				a.reactionChip(
					sym,
					cnt,
					made[sym],
					func() { a.toggleReaction(p, sym, reactionAttitude(sym)) },
					func() { a.openReactionDialog(p, sym) },
				)
			}
		})
	})
}

// reactionChip renders the shared interactive reaction pill used by both posts
// (posts.go / post_detail.go) and chat messages (chat.go).
func (a *App) reactionChip(sym string, count int, mine bool, onToggle, onWho func()) {
	bg := iui.PillBg.Alpha(0.75)
	fg := iui.BaseContent
	if mine {
		bg = iui.RailActiveBg
		fg = iui.RailActiveInk
	}
	lbl := reactionLabel(sym)
	chip := ui.ButtonBase().Label(fmt.Sprintf("%s x%d", lbl, count)).Tooltip(lbl).Style(s.Of(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Center), s.Gap(5),
		s.Width(s.Fit), s.Height(30), s.Padding(0, 10), s.NoShrink(true),
		s.Radius(iui.RadiusCapsule), s.Background(bg), s.TextColor(fg),
		s.Font(iui.FontSans), s.FontSize(12.5),
		s.Hover(s.Background(iui.Base300), s.TextColor(iui.BaseContent)),
		s.Pressed(s.Background(iui.Base300)),
		cardMotion,
	))
	if onToggle != nil {
		chip.OnClick(onToggle)
	}
	if onWho != nil {
		chip.ContextMenu(func(m *ui.Menu) {
			m.Item(locales.ViewWhoReacted()).OnClick(onWho)
		})
	}
	chip.Children(func() {
		a.reactionIcon(sym, 18)
		ui.Text(lbl).Style(s.Of(
			s.Font(iui.FontSans), s.FontSize(12.5), s.NoWrap(true),
		))
		ui.Textf("x%d", count).Style(s.Of(
			s.Font(iui.FontSans), s.FontSize(12.5), s.FontWeight(s.Bold), s.NoWrap(true),
		))
	})
}

// reactionDialogView mounts the modal Reaction Dialog (matching Solian's
// PostReactionSheet + ReactionDetailsPopup) at the app root.
func (a *App) reactionDialogView() {
	c := ui.Current()
	if a.reactions.dialogOpen == nil || a.reactions.dialogPost == nil || a.reactions.dialogTab == nil || a.reactions.dialogFilter == nil {
		return
	}

	whoList := ui.NewSignalFunc[[]network.PostReaction](nil, nil)
	whoLoading := ui.NewSignal(false)
	whoErr := ui.NewSignal("")
	customSymbol := ui.NewSignal("")
	customAttitude := ui.NewSignal(1)

	var cancel context.CancelFunc
	loadGen := 0
	loadWho := func(postID, symbol string) {
		if cancel != nil {
			cancel()
			cancel = nil
		}
		loadGen++
		curGen := loadGen
		rs, ok := a.session.Source.(ReactionSource)
		if !ok || postID == "" {
			whoLoading.Set(false)
			whoList.Set(nil)
			whoErr.Set("")
			return
		}
		whoLoading.Set(true)
		whoErr.Set("")
		ctx, cf := context.WithCancel(context.Background())
		cancel = cf
		go func() {
			page, err := rs.ListPostReactions(ctx, postID, symbol, 0, 40)
			if c == nil {
				return
			}
			c.Post(func() {
				if curGen != loadGen {
					return
				}
				whoLoading.Set(false)
				if err != nil {
					whoErr.Set(err.Error())
					return
				}
				whoList.Set(page.Reactions)
			})
		}()
	}

	ui.OnCleanup(func() {
		if cancel != nil {
			cancel()
		}
	})

	ui.Effect(func() {
		open := a.reactions.dialogOpen.Get()
		tab := a.reactions.dialogTab.Get()
		sym := a.reactions.dialogFilter.Get()
		p := a.reactions.dialogPost.Get()
		if open && tab == "who" && p != nil {
			loadWho(p.ID, sym)
		}
	})

	iui.Dialog(a.reactions.dialogOpen, iui.DialogOptions{
		Title:      locales.Reactions(),
		CloseLabel: locales.Close(),
		MaxWidth:   560,
		Height:     600,
	}, func() {
		ui.Dynamic(func() {
			p := a.reactions.dialogPost.Get()
			if p == nil {
				return
			}
			counts, made := a.postReactions(*p)
			activeTab := a.reactions.dialogTab.Get()

			ui.Column().Style(s.Of(
				s.Width(s.Fill), s.Padding(14, 18, 24, 18), s.Gap(14),
			)).Children(func() {
				iui.SegmentedTabs(a.reactions.dialogTab, []iui.Tab{
					{Key: "overview", Label: locales.ReactionOverview()},
					{Key: "who", Label: locales.ReactionWhoReacted()},
					{Key: "custom", Label: locales.CustomReaction()},
				}, iui.TabBoxOptions{Label: locales.Reactions()})

				switch activeTab {
				case "overview":
					a.reactionOverviewContent(*p, counts, made)
				case "custom":
					a.reactionCustomForm(customSymbol, customAttitude, func(sym string, att int) {
						if p == nil {
							return
						}
						a.toggleReaction(*p, sym, att)
						a.reactions.dialogOpen.Set(false)
					})
				default:
					a.reactionWhoContent(*p, counts, whoList, whoLoading, whoErr)
				}
			})
		})
	})
}

// reactionCustomForm lets the user pick a sticker from their packs and an
// attitude to add as a custom sticker reaction, as Solian's
// CustomReactionForm does.
func (a *App) reactionCustomForm(symbol *ui.Signal[string], attitude *ui.Signal[int], onAdd func(symbol string, attitude int)) {
	ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(14))).Children(func() {
		info := ui.Column().Style(s.Of(
			s.Width(s.Fill), s.Padding(12), s.Gap(6),
			s.Radius(iui.RadiusControl), s.Background(iui.PrimarySoft),
		))
		info.Children(func() {
			ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6))).Children(func() {
				iui.GlyphIcon(icons.MaterialInfo).Element(16).Style(s.Of(s.Width(16), s.Height(16), s.TextColor(iui.Primary)))
				ui.Text(locales.CustomReaction()).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(13.5), s.FontWeight(s.Semibold), s.TextColor(iui.Primary),
				))
			})
			ui.Text(locales.CustomReactionHint()).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(12), s.LineHeight(1.4), s.TextColor(iui.Dim),
			))
		})
		iui.TextField(symbol, iui.FieldOptions{
			Label:       locales.StickerPlaceholder(),
			Placeholder: "prefix+slug",
			Size:        iui.FieldSmall,
		})
		panel := ui.Column().Style(s.Of(
			s.Width(s.Fill), s.Height(260), s.Padding(6),
			s.Radius(iui.RadiusControl), s.Background(iui.Base200), s.Overflow(s.Clip),
		))
		panel.Children(func() {
			a.stickerPicker(stickerPickerOptions{
				Height: 248,
				OnPick: func(pack network.StickerPack, sticker network.Sticker) {
					symbol.Set(pack.Prefix + "+" + sticker.Slug)
				},
			})
		})
		ui.Text(locales.ReactionAttitude()).Style(s.Of(
			s.Font(iui.FontSans), s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(iui.BaseContent),
		))
		ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Width(s.Fill), s.Gap(8))).Children(func() {
			options := []struct {
				value int
				label string
				icon  iui.Icon
			}{
				{0, locales.AttitudePositive(), iui.GlyphIcon(icons.MaterialMood)},
				{1, locales.AttitudeNeutral(), iui.GlyphIcon(icons.MaterialAddReaction)},
				{2, locales.AttitudeNegative(), iui.GlyphIcon(icons.MaterialHeartBroken)},
			}
			ui.Dynamic(func() {
				cur := attitude.Get()
				for _, opt := range options {
					o := opt
					active := cur == o.value
					bg := iui.PillBg.Alpha(0.75)
					fg := iui.Dim
					if active {
						bg = iui.RailActiveBg
						fg = iui.RailActiveInk
					}
					btn := ui.ButtonBase().Label(o.label).Style(s.Of(
						s.Direction(s.Horizontal), s.Grow(1), s.Basis(0), s.Height(36),
						s.Align(s.Center), s.Justify(s.Center), s.Gap(5),
						s.Radius(iui.RadiusCapsule), s.Background(bg), s.TextColor(fg),
						s.Hover(s.Background(iui.Base300)),
						cardMotion,
					))
					btn.OnClick(func() { attitude.Set(o.value) })
					btn.Children(func() {
						o.icon.Element(15).Style(s.Of(s.Width(15), s.Height(15)))
						ui.Text(o.label).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(12), s.FontWeight(s.Semibold), s.NoWrap(true),
						))
					})
				}
			})
		})
		ui.Dynamic(func() {
			empty := strings.TrimSpace(symbol.Get()) == ""
			btn := iui.ButtonPrimary(locales.AddReaction(), iui.ButtonOptions{
				Size:     iui.SizeMedium,
				Disabled: empty,
				OnClick: func() {
					val := strings.Trim(strings.TrimSpace(symbol.Peek()), ":")
					if val == "" || onAdd == nil {
						return
					}
					onAdd(val, attitude.Peek())
				},
			})
			btn.Style(s.Of(s.Width(s.Fill)))
		})
	})
}

func (a *App) reactionOverviewContent(p network.Post, counts map[string]int, made map[string]bool) {
	// Custom reactions already present on this post.
	var customSyms []string
	for sym, n := range counts {
		if strings.Contains(sym, "+") && n > 0 {
			customSyms = append(customSyms, sym)
		}
	}
	slices.Sort(customSyms)

	onPick := func(symbol string, attitude int) {
		a.toggleReaction(p, symbol, attitude)
		a.reactions.dialogOpen.Set(false)
	}
	onWho := func(symbol string) {
		a.reactions.dialogFilter.Set(symbol)
		a.reactions.dialogTab.Set("who")
	}
	ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(16))).Children(func() {
		if len(customSyms) > 0 {
			a.reactionSection(iui.FilledGlyphIcon(icons.MaterialStar), locales.CustomReactions(), customSyms, 1, counts, made, reactionLabel, onPick, onWho)
		}
		a.reactionSection(iui.GlyphIcon(icons.MaterialMood), locales.ReactionPositive(), templatesByAttitude(0), 0, counts, made, reactionLabel, onPick, onWho)
		a.reactionSection(iui.GlyphIcon(icons.MaterialAddReaction), locales.ReactionNeutral(), templatesByAttitude(1), 1, counts, made, reactionLabel, onPick, onWho)
		a.reactionSection(iui.GlyphIcon(icons.MaterialHeartBroken), locales.ReactionNegative(), templatesByAttitude(2), 2, counts, made, reactionLabel, onPick, onWho)
	})
}

func templatesByAttitude(attitude int) []string {
	var out []string
	for _, t := range reactionTemplates {
		if t.Attitude == attitude {
			out = append(out, t.Symbol)
		}
	}
	return out
}

func (a *App) reactionSection(icon iui.Icon, title string, symbols []string, attitude int, counts map[string]int, made map[string]bool, labelFor func(string) string, onPick func(symbol string, attitude int), onWho func(symbol string)) {
	ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(8))).Children(func() {
		ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6),
		)).Children(func() {
			icon.Element(18).Style(s.Of(s.Width(18), s.Height(18), s.TextColor(iui.Primary)))
			ui.Text(title).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(15), s.FontWeight(s.Bold),
				s.TextColor(iui.BaseContent),
			))
		})

		ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Width(s.Fill), s.Wrap(true),
			s.GapX(8), s.GapY(8),
		)).Children(func() {
			for _, sym := range symbols {
				symbol := sym
				cnt := counts[symbol]
				isMine := made[symbol]
				lbl := labelFor(symbol)
				if lbl == "" {
					lbl = reactionLabel(symbol)
				}

				bg := iui.CardBg
				if isMine {
					bg = iui.RailActiveBg
				}
				card := ui.ButtonBase().Label(lbl).Style(s.Of(
					s.Direction(s.Vertical), s.Align(s.Center), s.Justify(s.Center),
					s.Width(96), s.Height(104), s.Padding(8, 6), s.Gap(6),
					s.Radius(iui.RadiusControl), s.Background(bg),
					s.Hover(s.Background(iui.CardBgHover)),
					s.Pressed(s.Background(iui.PillBg)),
					cardMotion,
				))
				card.OnClick(func() {
					if onPick != nil {
						onPick(symbol, attitude)
					}
				})
				card.ContextMenu(func(m *ui.Menu) {
					if cnt > 0 && onWho != nil {
						m.Item(locales.ViewWhoReacted()).OnClick(func() { onWho(symbol) })
					}
				})
				card.Children(func() {
					a.reactionIcon(symbol, 48)
					ui.Row().Style(s.Of(
						s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Center), s.Gap(4),
					)).Children(func() {
						ui.Text(lbl).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(12), s.FontWeight(s.Medium),
							s.TextColor(iui.BaseContent), s.SingleLine(true),
						))
						if cnt > 0 {
							ui.Box().Style(s.Of(
								s.Padding(1, 5), s.Radius(iui.RadiusCapsule),
								s.Background(iui.Primary),
							)).Children(func() {
								ui.Textf("x%d", cnt).Style(s.Of(
									s.Font(iui.FontSans), s.FontSize(10.5), s.FontWeight(s.Bold),
									s.TextColor(iui.PrimaryContent), s.NoWrap(true),
								))
							})
						}
					})
				})
			}
		})
	})
}

func (a *App) reactionWhoContent(
	p network.Post,
	counts map[string]int,
	whoList *ui.Signal[[]network.PostReaction],
	whoLoading *ui.Signal[bool],
	whoErr *ui.Signal[string],
) {
	c := ui.Current()
	now := c.Now()
	locale := c.Locale()
	selected := a.reactions.dialogFilter.Get()
	entries := sortedReactions(counts)

	ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(12))).Children(func() {
		// Filter bar by reaction symbol.
		if len(entries) > 0 {
			ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Width(s.Fill), s.Wrap(true),
				s.Align(s.Center), s.GapX(6), s.GapY(6),
			)).Children(func() {
				filterPill := func(sym, label string, count int) {
					active := selected == sym
					bg := iui.PillBg.Alpha(0.75)
					fg := iui.Dim
					if active {
						bg = iui.RailActiveBg
						fg = iui.RailActiveInk
					}
					btn := ui.ButtonBase().Label(label).Style(s.Of(
						s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4),
						s.Height(28), s.Padding(0, 10), s.Radius(iui.RadiusCapsule),
						s.Background(bg), s.TextColor(fg),
						s.Font(iui.FontSans), s.FontSize(12), s.FontWeight(s.Medium),
						s.Hover(s.Background(iui.Base300), s.TextColor(iui.BaseContent)),
						iui.ButtonMotion,
					))
					btn.OnClick(func() { a.reactions.dialogFilter.Set(sym) })
					btn.Children(func() {
						if sym != "" {
							a.reactionIcon(sym, 16)
						}
						ui.Text(label)
						if count > 0 {
							ui.Textf("x%d", count).Style(s.Of(s.FontWeight(s.Bold)))
						}
					})
				}
				filterPill("", locales.ReactionOverview(), 0)
				for _, e := range entries {
					filterPill(e.symbol, reactionLabel(e.symbol), e.count)
				}
			})
		}

		if whoLoading.Get() {
			ui.Text(locales.LoadingReactions()).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(13), s.TextColor(iui.Faint), s.Padding(12, 4),
			))
			return
		}
		if msg := whoErr.Get(); msg != "" {
			ui.Text(msg).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(13), s.TextColor(iui.Error), s.Padding(12, 4),
			))
			return
		}
		items := whoList.Get()
		if len(items) == 0 {
			iui.EmptyState(iui.EmptyStateOptions{
				Icon:  iui.GlyphIcon(icons.MaterialAddReaction),
				Title: locales.NoReactionsYet(),
			})
			return
		}
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(8))).Children(func() {
			for _, item := range items {
				r := item
				name := locales.UnknownPublisher()
				avatarURL, avatarBH := "", ""
				if r.Publisher != nil {
					name = r.Publisher.DisplayName()
					avatarURL = network.PublisherAvatarURL(a.session.Server, r.Publisher)
					avatarBH = network.PublisherAvatarBlurHash(r.Publisher)
				} else if r.Account != nil {
					if dn := r.Account.DisplayName(); dn != "" {
						name = dn
					}
					avatarURL = network.AccountPictureURL(a.session.Server, r.Account)
					avatarBH = network.AccountPictureBlurHash(r.Account)
				}

				row := ui.Row().Style(s.Of(
					s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center),
					s.Padding(10, 12), s.Gap(10),
					s.Radius(iui.RadiusControl), s.Background(iui.CardBg),
				))
				row.Children(func() {
					ui.Box().Style(s.Of(s.Width(36), s.Height(36), s.NoShrink(true))).Children(func() {
						remoteAvatar(name, avatarURL, iui.AvatarOptions{Size: iui.AvatarMd, Blurhash: avatarBH})
					})
					ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
						ui.Text(name).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(14), s.FontWeight(s.Semibold),
							s.TextColor(iui.BaseContent), s.SingleLine(true),
						))
						ui.Text(relativeTime(locale, now, r.CreatedAt) + " · " + absoluteTime(locale, r.CreatedAt)).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(11.5), s.TextColor(iui.Faint), s.SingleLine(true),
						))
					})
					ui.Row().Style(s.Of(
						s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), s.NoShrink(true),
					)).Children(func() {
						ui.Text(reactionLabel(r.Symbol)).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.Dim),
						))
						a.reactionIcon(r.Symbol, 24)
					})
				})
			}
		})
	})
}
