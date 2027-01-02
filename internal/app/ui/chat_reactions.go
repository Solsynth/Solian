package ui

import (
	"context"
	"slices"
	"strings"

	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf/blueprints/iui"
	"src.solsynth.dev/islandui/iuf/icons"
	s "src.solsynth.dev/islandui/iuf/style"
	"src.solsynth.dev/islandui/iuf/ui"
)

// chatReactionSheet is the chat message reaction sheet: overview with the
// reaction templates and custom sticker reactions already on the message,
// history of who reacted (filterable by symbol), and a custom sticker form,
// matching Solian's ChatMessageReactionSheet.
func (a *App) chatReactionSheet(st *chatStore) {
	c := ui.Current()
	if c == nil || st == nil || st.reactionSheetOpen == nil {
		return
	}
	historyList := ui.NewSignalFunc[[]network.ChatReaction](nil, nil)
	historyTotal := ui.NewSignal(0)
	historyLoading := ui.NewSignal(false)
	historyErr := ui.NewSignal("")
	historyOffset := 0
	var cancel context.CancelFunc
	loadGen := 0

	loadHistory := func(roomID, msgID, symbol string, appendMode bool) {
		if appendMode && historyLoading.Peek() {
			return
		}
		if cancel != nil {
			cancel()
			cancel = nil
		}
		loadGen++
		curGen := loadGen
		if !appendMode {
			historyOffset = 0
			historyErr.Set("")
		}
		if st.rich == nil {
			historyList.Set(nil)
			historyTotal.Set(0)
			historyLoading.Set(false)
			return
		}
		historyLoading.Set(true)
		ctx, cf := context.WithCancel(context.Background())
		cancel = cf
		offset := historyOffset
		go func() {
			page, err := st.rich.ListChatReactions(ctx, roomID, msgID, symbol, offset, 40)
			c.Post(func() {
				if curGen != loadGen {
					return
				}
				historyLoading.Set(false)
				if err != nil {
					historyErr.Set(err.Error())
					return
				}
				if appendMode {
					merged := append(append([]network.ChatReaction(nil), historyList.Peek()...), page.Reactions...)
					historyList.Set(merged)
					historyOffset = len(merged)
				} else {
					historyList.Set(page.Reactions)
					historyOffset = len(page.Reactions)
				}
				historyTotal.Set(page.Total)
			})
		}()
	}

	ui.OnCleanup(func() {
		if cancel != nil {
			cancel()
		}
	})

	ui.Effect(func() {
		open := st.reactionSheetOpen.Get()
		tab := st.reactionSheetTab.Get()
		roomID := st.reactionSheetRoomID.Get()
		msgID := st.reactionSheetMessageID.Get()
		filter := st.reactionSheetFilter.Get()
		if open && tab == "history" && roomID != "" && msgID != "" {
			loadHistory(roomID, msgID, filter, false)
		}
	})

	customSymbol := ui.NewSignal("")
	customAttitude := ui.NewSignal(1)

	iui.Dialog(st.reactionSheetOpen, iui.DialogOptions{
		Title:      locales.Reactions(),
		CloseLabel: locales.Close(),
		MaxWidth:   600,
		Height:     640,
	}, func() {
		ui.Column().Style(s.Of(s.Width(s.Fill))).Children(func() {
			ui.Dynamic(func() {
				if !st.reactionSheetOpen.Get() {
					return
				}
				roomID := st.reactionSheetRoomID.Get()
				msgID := st.reactionSheetMessageID.Get()
				var msg network.ChatMessage
				found := false
				for _, e := range st.messagesByRoom.Get()[roomID] {
					if e.msg.ID == msgID {
						msg = e.msg
						found = true
						break
					}
				}
				if !found {
					iui.EmptyState(iui.EmptyStateOptions{
						Icon:  iui.GlyphIcon(icons.MaterialAddReaction),
						Title: locales.NoReactionsYet(),
					})
					return
				}
				counts, made := msg.ReactionsCount, msg.ReactionsMade
				ui.Column().Style(s.Of(
					s.Width(s.Fill), s.Padding(14, 18, 24, 18), s.Gap(14),
				)).Children(func() {
					iui.SegmentedTabs(st.reactionSheetTab, []iui.Tab{
						{Key: "overview", Label: locales.ReactionOverview()},
						{Key: "history", Label: locales.ReactionHistory()},
						{Key: "custom", Label: locales.CustomReaction()},
					}, iui.TabBoxOptions{Label: locales.Reactions()})

					switch st.reactionSheetTab.Get() {
					case "history":
						a.chatReactionHistoryContent(
							st, counts,
							historyList, historyTotal, historyLoading, historyErr,
						)
					case "custom":
						a.reactionCustomForm(customSymbol, customAttitude, func(sym string, att int) {
							st.toggleReaction(roomID, msgID, sym, att)
							st.reactionSheetOpen.Set(false)
						})
					default:
						a.chatReactionOverviewContent(st, roomID, msgID, counts, made)
					}
				})
			})
			autoLoadMore(
				func() bool {
					return st.reactionSheetOpen.Get() && st.reactionSheetTab.Get() == "history" &&
						historyErr.Get() == "" && !historyLoading.Get() &&
						historyTotal.Get() > len(historyList.Get())
				},
				historyLoading.Get,
				func() int { return len(historyList.Get()) },
				func() {
					loadHistory(
						st.reactionSheetRoomID.Peek(), st.reactionSheetMessageID.Peek(),
						st.reactionSheetFilter.Peek(), true,
					)
				},
			)
		})
	})
}

func (a *App) chatReactionOverviewContent(st *chatStore, roomID, msgID string, counts map[string]int, made map[string]bool) {
	var customSyms []string
	for sym, n := range counts {
		if strings.Contains(sym, "+") && n > 0 {
			customSyms = append(customSyms, sym)
		}
	}
	slices.Sort(customSyms)

	onPick := func(symbol string, attitude int) {
		st.toggleReaction(roomID, msgID, symbol, attitude)
		st.reactionSheetOpen.Set(false)
	}
	onWho := func(symbol string) {
		st.reactionSheetFilter.Set(symbol)
		st.reactionSheetTab.Set("history")
	}

	ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(16))).Children(func() {
		if len(customSyms) > 0 {
			a.reactionSection(iui.GlyphIcon(icons.MaterialEmojiSymbols), locales.CustomReactions(), customSyms, 1, counts, made, reactionLabel, onPick, onWho)
		}
		a.reactionSection(iui.GlyphIcon(icons.MaterialMood), locales.ReactionPositive(), templatesByAttitude(0), 0, counts, made, reactionLabel, onPick, onWho)
		a.reactionSection(iui.GlyphIcon(icons.MaterialAddReaction), locales.ReactionNeutral(), templatesByAttitude(1), 1, counts, made, reactionLabel, onPick, onWho)
		a.reactionSection(iui.GlyphIcon(icons.MaterialHeartBroken), locales.ReactionNegative(), templatesByAttitude(2), 2, counts, made, reactionLabel, onPick, onWho)
	})
}

func (a *App) chatReactionHistoryContent(
	st *chatStore,
	counts map[string]int,
	list *ui.Signal[[]network.ChatReaction],
	total *ui.Signal[int],
	loading *ui.Signal[bool],
	errMsg *ui.Signal[string],
) {
	c := ui.Current()
	now := c.Now()
	locale := c.Locale()
	selected := st.reactionSheetFilter.Get()
	entries := sortedReactions(counts)

	ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(10))).Children(func() {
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
				btn.OnClick(func() { st.reactionSheetFilter.Set(sym) })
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
			filterPill("", locales.ChatTabAll(), 0)
			for _, e := range entries {
				filterPill(e.symbol, reactionLabel(e.symbol), e.count)
			}
		})

		if loading.Get() && len(list.Get()) == 0 {
			ui.Text(locales.LoadingReactions()).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(13), s.TextColor(iui.Faint), s.Padding(12, 4),
			))
			return
		}
		if msg := errMsg.Get(); msg != "" {
			ui.Text(msg).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(13), s.TextColor(iui.Error), s.Padding(12, 4),
			))
			return
		}
		items := list.Get()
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
				if r.Sender != nil {
					if dn := r.Sender.DisplayName(); dn != "" {
						name = dn
					}
					pic := r.Sender.AvatarFile()
					avatarURL = chatFileURL(a.session.Server, pic)
					avatarBH = pic.BlurHash()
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
