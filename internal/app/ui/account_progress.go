package ui

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf/blueprints/iui"
	"src.solsynth.dev/islandui/iuf/icons"
	s "src.solsynth.dev/islandui/iuf/style"
	"src.solsynth.dev/islandui/iuf/ui"
)

// ProgressionSource optionally supplies the account's achievements, quests,
// reward grants, badge manifest, and badge activation.
type ProgressionSource interface {
	ListAchievements(ctx context.Context, query string) ([]network.AchievementState, error)
	GetAchievementStats(ctx context.Context) (network.AchievementStats, error)
	ListQuests(ctx context.Context) ([]network.QuestState, error)
	ListProgressRewardGrants(ctx context.Context, offset, take int) ([]network.ProgressRewardGrant, int, error)
	ActivateBadge(ctx context.Context, badgeID string) error
	GetBadgesManifest(ctx context.Context) ([]network.BadgeManifestEntry, error)
}

// LevelingSource optionally supplies the account's XP and social-credit
// history.
type LevelingSource interface {
	ListExperienceRecords(ctx context.Context, offset, take int) ([]network.ExperienceRecord, int, error)
	ListSocialCreditHistory(ctx context.Context, offset, take int) ([]network.SocialCreditRecord, int, error)
}

// Icon for a progress item from its Solian icon name.
func progressIcon(name string) iui.Icon {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "ink", "post", "edit", "draw":
		return iui.GlyphIcon(icons.MaterialEdit)
	case "spark", "reaction", "favorite", "recommend":
		return iui.FilledGlyphIcon(icons.MaterialFavorite)
	case "message-circle", "chat", "messages-square":
		return iui.GlyphIcon(icons.MaterialChat)
	case "flag", "publisher":
		return iui.GlyphIcon(icons.MaterialBadge)
	case "globe", "realm", "public":
		return iui.GlyphIcon(icons.MaterialPublic)
	case "calendar", "calendar_today", "calendar-add-on":
		return iui.GlyphIcon(icons.MaterialCalendarMonth)
	case "bolt", "bolt-boost":
		return iui.GlyphIcon(icons.MaterialBolt)
	case "whatshot":
		return iui.GlyphIcon(icons.MaterialLocalFireDepartment)
	case "moon-stars", "moon":
		return iui.GlyphIcon(icons.MaterialClearNight)
	case "shapes":
		return iui.GlyphIcon(icons.MaterialCategory)
	case "star", "stars":
		return iui.FilledGlyphIcon(icons.MaterialStar)
	}
	return iui.GlyphIcon(icons.MaterialWorkspacePremium)
}

func progressHexColor(hex string) (s.Color, bool) {
	hex = strings.TrimSpace(hex)
	if !strings.HasPrefix(hex, "#") || (len(hex) != 4 && len(hex) != 7) {
		return s.Color{}, false
	}
	return s.Hex(hex), true
}

// rewardChip is one small reward pill: "+50 EXP", "+20 points" or a badge label.
func rewardChip(icon iui.Icon, label string) ui.Element {
	row := ui.Row().Style(s.Of(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4),
		s.Padding(5, 10), s.Radius(iui.RadiusCapsule), s.Background(iui.Base300),
		s.NoShrink(true),
	))
	row.Children(func() {
		icon.Element(14).Style(s.Of(s.Width(14), s.Height(14), s.TextColor(iui.Primary)))
		ui.Text(label).Style(s.Of(
			s.Font(iui.FontSans), s.FontSize(11.5), s.FontWeight(s.Semibold),
			s.TextColor(iui.BaseContent),
		))
	})
	return row
}

// rewardChips renders a reward definition as its chips.
func rewardChips(reward *network.ProgressRewardDefinition) ui.Element {
	wrap := ui.Row().Style(s.Of(
		s.Direction(s.Horizontal), s.Wrap(true), s.Align(s.Center), s.GapX(8), s.GapY(4),
	))
	wrap.Children(func() {
		if reward == nil {
			return
		}
		if reward.Experience > 0 {
			rewardChip(iui.FilledGlyphIcon(icons.MaterialStar), locales.RewardExperience(fmt.Sprintf("%d", reward.Experience)))
		}
		if reward.SourcePoints > 0 {
			rewardChip(iui.FilledGlyphIcon(icons.MaterialFavorite), fmt.Sprintf("+%g", reward.SourcePoints))
		}
		if reward.Badge != nil {
			label := strings.TrimSpace(reward.Badge.Label)
			if label == "" {
				label = reward.Badge.Type
			}
			if label == "" {
				label = locales.TabBadges()
			}
			rewardChip(iui.GlyphIcon(icons.MaterialWorkspacePremium), label)
		}
	})
	return wrap
}

// progressPage renders Solian's ProgressScreen: achievements (with search and
// stats), quests, reward grants and badges.
func (a *App) progressPage(wide func() bool) {
	c := ui.Current()
	activeTab := ui.NewSignal("achievements")
	src, hasSource := a.session.Source.(ProgressionSource)
	authed := strings.TrimSpace(a.session.Token) != "" || (hasSource && a.session.Source != nil && isStubSource(a.session.Source))
	canFetch := hasSource && authed

	loading := ui.NewSignal(canFetch)
	achErr := ui.NewSignal("")
	questErr := ui.NewSignal("")
	grantsErr := ui.NewSignal("")
	badgesErr := ui.NewSignal("")

	achievements := ui.NewSignalFunc[[]network.AchievementState](nil, nil)
	stats := ui.NewSignalFunc[*network.AchievementStats](nil, nil)
	quests := ui.NewSignalFunc[[]network.QuestState](nil, nil)
	grants := ui.NewSignalFunc[[]network.ProgressRewardGrant](nil, nil)
	badges := ui.NewSignalFunc[[]network.AccountBadge](nil, nil)
	manifest := ui.NewSignalFunc[map[string]network.BadgeManifestEntry](nil, nil)

	searchQuery := ui.NewSignal("")
	searchResults := ui.NewSignalFunc[[]network.AchievementState](nil, nil)
	searching := ui.NewSignal(false)
	searchErr := ui.NewSignal("")

	detailOpen := ui.NewSignal(false)
	detailKind := ui.NewSignal("")
	detailAch := ui.NewSignalFunc[*network.AchievementState](nil, nil)
	detailQuest := ui.NewSignalFunc[*network.QuestState](nil, nil)

	ctx, cancel := context.WithCancel(context.Background())
	ui.OnCleanup(cancel)

	loadBadges := func() {
		if cs, ok := a.session.Source.(CurrentAccountSource); ok {
			go func() {
				items, err := cs.GetMyBadges(ctx)
				c.Post(func() {
					if err != nil {
						badgesErr.Set(err.Error())
						return
					}
					badgesErr.Set("")
					badges.Set(items)
				})
			}()
		} else {
			badgesErr.Set(locales.SignIn())
		}
	}

	if canFetch {
		go func() {
			var wg sync.WaitGroup
			wg.Add(4)
			go func() {
				defer wg.Done()
				items, err := src.ListAchievements(ctx, "")
				c.Post(func() {
					if err != nil {
						achErr.Set(err.Error())
						return
					}
					achievements.Set(items)
				})
			}()
			go func() {
				defer wg.Done()
				st, err := src.GetAchievementStats(ctx)
				c.Post(func() {
					if err == nil {
						stats.Set(&st)
					}
				})
			}()
			go func() {
				defer wg.Done()
				items, err := src.ListQuests(ctx)
				c.Post(func() {
					if err != nil {
						questErr.Set(err.Error())
						return
					}
					quests.Set(items)
				})
			}()
			go func() {
				defer wg.Done()
				items, total, err := src.ListProgressRewardGrants(ctx, 0, 50)
				_ = total
				c.Post(func() {
					if err != nil {
						grantsErr.Set(err.Error())
						return
					}
					grants.Set(items)
				})
			}()
			go func() {
				if items, err := src.GetBadgesManifest(ctx); err == nil {
					c.Post(func() {
						byID := make(map[string]network.BadgeManifestEntry, len(items))
						for _, it := range items {
							byID[it.Identifier] = it
							if it.AchievementIdentifier != "" {
								byID[it.AchievementIdentifier] = it
							}
						}
						manifest.Set(byID)
					})
				}
			}()
			wg.Wait()
			c.Post(func() { loading.Set(false) })
		}()
		loadBadges()
	}

	// Search achievements as the query changes (the server filters).
	ui.Watch(searchQuery.Get, func(q, prev string) {
		if q == prev {
			return
		}
		q = strings.TrimSpace(q)
		if q == "" {
			searchResults.Set(nil)
			searchErr.Set("")
			searching.Set(false)
			return
		}
		if !canFetch {
			return
		}
		searching.Set(true)
		go func(query string) {
			items, err := src.ListAchievements(ctx, query)
			c.Post(func() {
				if strings.TrimSpace(searchQuery.Peek()) != query {
					return
				}
				searching.Set(false)
				if err != nil {
					searchErr.Set(err.Error())
					return
				}
				searchErr.Set("")
				searchResults.Set(items)
			})
		}(q)
	})

	activate := func(id string) {
		if !canFetch {
			return
		}
		go func() {
			if err := src.ActivateBadge(ctx, id); err != nil {
				c.Post(func() { showSnackbar(c, err.Error()) })
				return
			}
			now := c.Now()
			c.Post(func() {
				cur := badges.Peek()
				next := make([]network.AccountBadge, len(cur))
				copy(next, cur)
				for i := range next {
					if next[i].ID == id {
						t := now
						next[i].ActivatedAt = &t
					} else {
						next[i].ActivatedAt = nil
					}
				}
				badges.Set(next)
			})
		}()
	}

	showAchievementDetail := func(ach network.AchievementState) {
		cp := ach
		detailKind.Set("achievement")
		detailAch.Set(&cp)
		detailQuest.Set(nil)
		detailOpen.Set(true)
	}
	showQuestDetail := func(q network.QuestState) {
		cp := q
		detailKind.Set("quest")
		detailQuest.Set(&cp)
		detailAch.Set(nil)
		detailOpen.Set(true)
	}

	page := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Height(s.Fill), s.Background(iui.Base100),
	))
	page.Children(func() {
		a.subPageHeader(locales.ProgressTitle(), iui.GlyphIcon(icons.MaterialWorkspacePremium), nil)

		host := ui.Box().Style(s.Of(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Align(s.Center)))
		host.Children(func() {
			feedColumn(func() {
				if !canFetch {
					iui.EmptyState(iui.EmptyStateOptions{
						Icon:  iui.GlyphIcon(icons.MaterialWorkspacePremium),
						Title: locales.SignIn(),
						Body:  locales.ProgressSignInBody(),
						Action: func() {
							iui.ButtonPrimary(locales.SettingsTitle(), iui.ButtonOptions{
								Size:    iui.SizeSmall,
								OnClick: a.openSettings,
							})
						},
					})
					return
				}

				ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(10), s.PaddingBottom(8), s.NoShrink(true))).Children(func() {
					iui.SegmentedTabs(activeTab, []iui.Tab{
						{Key: "achievements", Label: locales.TabAchievements()},
						{Key: "quests", Label: locales.TabQuests()},
						{Key: "rewards", Label: locales.TabRewards()},
						{Key: "badges", Label: locales.TabBadges()},
					}, iui.TabBoxOptions{Label: locales.ProgressTitle()})
				})

				ui.Box().Style(s.Of(s.Grow(1), s.Width(s.Fill), s.MinHeight(0))).Children(func() {
					sv := iui.ScrollView(iui.ScrollOptions{Extent: 28, Color: iui.Base100}, func() {
						ui.Dynamic(func() {
							if loading.Get() {
								iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonFeed, Rows: 4})
								return
							}
							switch activeTab.Get() {
							case "achievements":
								a.achievementsTab(c, achievements, stats, achErr, searchQuery, searchResults, searching, searchErr, showAchievementDetail)
							case "quests":
								a.questsTab(quests, questErr, showQuestDetail)
							case "rewards":
								a.rewardsTab(grants, grantsErr)
							case "badges":
								a.badgesTab(c, badges, manifest, badgesErr, activate)
							}
						})
					})
					sv.Style(s.Of(s.Grow(1), s.MinHeight(0)))
				})
			})
		})
	})

	// Achievement / quest detail dialog.
	iui.Dialog(detailOpen, iui.DialogOptions{
		Title:      locales.ProgressTitle(),
		CloseLabel: locales.Close(),
		MaxWidth:   560,
		MaxHeight:  640,
	}, func() {
		ui.Dynamic(func() {
			if detailKind.Get() == "quest" {
				if q := detailQuest.Get(); q != nil {
					a.questDetailBody(c, *q)
				}
				return
			}
			if ach := detailAch.Get(); ach != nil {
				a.achievementDetailBody(c, *ach)
			}
		})
	})
}

// achievementsTab renders the achievements list with its stats card.
func (a *App) achievementsTab(
	c *ui.Context,
	achievements *ui.Signal[[]network.AchievementState],
	stats *ui.Signal[*network.AchievementStats],
	achErr *ui.Signal[string],
	searchQuery *ui.Signal[string],
	searchResults *ui.Signal[[]network.AchievementState],
	searching *ui.Signal[bool],
	searchErr *ui.Signal[string],
	open func(network.AchievementState),
) {
	list := achievements.Get()
	if msg := achErr.Get(); msg != "" {
		iui.EmptyState(iui.EmptyStateOptions{
			Icon:  iui.GlyphIcon(icons.MaterialWarning),
			Title: locales.FailedLoad(),
			Body:  msg,
		})
		return
	}
	ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(12), s.Padding(4, 0, 28, 0))).Children(func() {
		se := iui.SearchField(searchQuery, iui.SearchOptions{
			Placeholder: locales.SearchAchievements(),
			Label:       locales.SearchAchievements(),
			ClearLabel:  locales.ClearSearch(),
		})
		se.Style(s.Of(s.Width(s.Fill)))
		if st := stats.Get(); st != nil {
			a.achievementStatsCard(*st)
		}
		if strings.TrimSpace(searchQuery.Get()) != "" {
			if searching.Get() {
				iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonFeed, Rows: 3})
				return
			}
			if msg := searchErr.Get(); msg != "" {
				iui.EmptyState(iui.EmptyStateOptions{
					Icon:  iui.GlyphIcon(icons.MaterialWarning),
					Title: locales.FailedLoad(),
					Body:  msg,
				})
				return
			}
			results := searchResults.Get()
			if len(results) == 0 {
				iui.EmptyState(iui.EmptyStateOptions{
					Icon:  iui.GlyphIcon(icons.MaterialSearchOff),
					Title: locales.NoSearchResults(),
				})
				return
			}
			for i := range results {
				ach := results[i]
				a.achievementRow(ach, func() { open(ach) })
			}
			return
		}
		if len(list) == 0 {
			iui.EmptyState(iui.EmptyStateOptions{
				Icon:  iui.GlyphIcon(icons.MaterialWorkspacePremium),
				Title: locales.NoAchievements(),
			})
			return
		}
		for i := range list {
			ach := list[i]
			a.achievementRow(ach, func() { open(ach) })
		}
	})
}

func (a *App) achievementStatsCard(st network.AchievementStats) {
	pct := st.CompletionPercentage
	if pct < 0 {
		pct = 0
	}
	if pct > 100 {
		pct = 100
	}
	card := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
		s.Padding(16), s.Gap(12),
	))
	card.Children(func() {
		ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center),
			s.Justify(s.SpaceBetween),
		)).Children(func() {
			ui.Text(locales.OverallProgress()).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(15), s.FontWeight(s.Semibold), s.TextColor(iui.BaseContent),
			))
			ui.Text(fmt.Sprintf("%.0f%%", pct)).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(14), s.FontWeight(s.Bold), s.TextColor(iui.BaseContent),
			))
		})
		ui.ProgressBar(func() float64 { return pct / 100 }).Style(s.Of(
			s.Width(s.Fill), s.Height(6), s.TextColor(iui.Primary),
		))
		ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(16),
		)).Children(func() {
			a.progressStatItem(locales.CompletedCount(), st.CompletedCount, st.TotalCount)
			a.progressStatItem(locales.HiddenCount(), st.HiddenCompletedCount, st.HiddenTotalCount)
		})
	})
}

func (a *App) progressStatItem(label string, value, total int) {
	ui.Column().Style(s.Of(s.Grow(1), s.Align(s.Center), s.Gap(4))).Children(func() {
		ui.Text(label).Style(s.Of(
			s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim),
		))
		ui.Text(fmt.Sprintf("%d / %d", value, total)).Style(s.Of(
			s.Font(iui.FontSans), s.FontSize(17), s.FontWeight(s.Bold), s.TextColor(iui.BaseContent),
		))
	})
}

func (a *App) achievementRow(ach network.AchievementState, onClick func()) {
	btn := ui.ButtonBase().Label(ach.Title).Style(s.Of(
		s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center),
		s.Padding(12, 12), s.Gap(12), s.Radius(iui.RadiusControl),
		s.Background(iui.CardBg),
		s.Hover(s.Background(iui.CardBgHover)),
		s.Pressed(s.Background(iui.PillBg)),
		cardMotion,
	))
	btn.OnClick(onClick)
	btn.Children(func() {
		iconBg := iui.Base300
		iconInk := iui.Dim
		if ach.IsCompleted {
			iconBg = iui.Primary.Alpha(0.15)
			iconInk = iui.Primary
		}
		ui.Box().Style(s.Of(
			s.Width(44), s.Height(44), s.NoShrink(true), s.Radius(22),
			s.Background(iconBg), s.Align(s.Center), s.Justify(s.Center),
		)).Children(func() {
			progressIcon(ach.Icon).Element(22).Style(s.Of(
				s.Width(22), s.Height(22), s.TextColor(iconInk),
			))
		})
		ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(4))).Children(func() {
			ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8),
			)).Children(func() {
				ui.Text(ach.Title).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(14.5), s.FontWeight(s.Semibold),
					s.TextColor(iui.BaseContent), s.SingleLine(true),
				))
				if ach.SeriesTotalSteps > 1 {
					ui.Text(fmt.Sprintf("%d/%d", ach.SeriesCompletedSteps, ach.SeriesTotalSteps)).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(10.5), s.TextColor(iui.Dim),
						s.Padding(2, 5), s.Radius(4), s.Background(iui.Base300),
					))
				}
			})
			if strings.TrimSpace(ach.Summary) != "" {
				ui.Text(ach.Summary).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(12.5), s.LineHeight(1.35),
					s.TextColor(iui.Dim), s.MaxLines(2),
				))
			}
			if ach.Reward.HasRewards() {
				rewardChips(&ach.Reward)
			}
		})
		if ach.IsCompleted {
			iui.FilledGlyphIcon(icons.MaterialCheckCircle).Element(20).Style(s.Of(
				s.Width(20), s.Height(20), s.TextColor(iui.Primary), s.NoShrink(true),
			))
		} else if ach.TargetCount > 0 {
			ui.Text(fmt.Sprintf("%d/%d", ach.ProgressCount, ach.TargetCount)).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(12), s.FontWeight(s.Semibold),
				s.TextColor(iui.BaseContent), s.NoShrink(true),
			))
		}
	})
}

// questsTab renders the quest list with its completion header.
func (a *App) questsTab(quests *ui.Signal[[]network.QuestState], questErr *ui.Signal[string], open func(network.QuestState)) {
	if msg := questErr.Get(); msg != "" {
		iui.EmptyState(iui.EmptyStateOptions{
			Icon:  iui.GlyphIcon(icons.MaterialWarning),
			Title: locales.FailedLoad(),
			Body:  msg,
		})
		return
	}
	list := quests.Get()
	if len(list) == 0 {
		iui.EmptyState(iui.EmptyStateOptions{
			Icon:  iui.GlyphIcon(icons.MaterialChecklist),
			Title: locales.NoQuests(),
		})
		return
	}
	completed := 0
	for _, q := range list {
		if q.IsCompleted {
			completed++
		}
	}
	pct := 0.0
	if len(list) > 0 {
		pct = float64(completed) / float64(len(list))
	}
	ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(12), s.Padding(4, 0, 28, 0))).Children(func() {
		card := ui.Column().Style(s.Of(
			s.Width(s.Fill), s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
			s.Padding(16), s.Gap(12),
		))
		card.Children(func() {
			ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center),
				s.Justify(s.SpaceBetween),
			)).Children(func() {
				ui.Text(locales.CompletedCount()).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(15), s.FontWeight(s.Semibold), s.TextColor(iui.BaseContent),
				))
				ui.Text(fmt.Sprintf("%d / %d", completed, len(list))).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(14), s.FontWeight(s.Bold), s.TextColor(iui.BaseContent),
				))
			})
			ui.ProgressBar(func() float64 { return pct }).Style(s.Of(
				s.Width(s.Fill), s.Height(6), s.TextColor(iui.Primary),
			))
		})
		for i := range list {
			q := list[i]
			a.questCard(q, func() { open(q) })
		}
	})
}

func (a *App) questCard(q network.QuestState, onClick func()) {
	card := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
		s.Padding(14), s.Gap(10),
	))
	card.Children(func() {
		head := ui.ButtonBase().Label(q.Title).Style(s.Of(
			s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center),
			s.Gap(12), s.Background(s.Transparent),
		))
		head.OnClick(onClick)
		head.Children(func() {
			iconBg := iui.Base300
			iconInk := iui.Dim
			if q.IsCompleted {
				iconBg = iui.Primary.Alpha(0.15)
				iconInk = iui.Primary
			}
			ui.Box().Style(s.Of(
				s.Width(48), s.Height(48), s.NoShrink(true), s.Radius(10),
				s.Background(iconBg), s.Align(s.Center), s.Justify(s.Center),
			)).Children(func() {
				progressIcon(q.Icon).Element(24).Style(s.Of(
					s.Width(24), s.Height(24), s.TextColor(iconInk),
				))
			})
			ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
				ui.Text(q.Title).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(14.5), s.FontWeight(s.Bold),
					s.TextColor(iui.BaseContent), s.SingleLine(true),
				))
				if strings.TrimSpace(q.Summary) != "" {
					ui.Text(q.Summary).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(12.5), s.LineHeight(1.35),
						s.TextColor(iui.Dim), s.MaxLines(2),
					))
				}
			})
			if schedule := questScheduleLabel(q.Schedule); schedule != "" {
				ui.Text(schedule).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(11), s.FontWeight(s.Bold),
					s.TextColor(iui.Info), s.Padding(3, 8), s.Radius(6),
					s.Background(iui.Info.Alpha(0.12)), s.NoShrink(true),
				))
			}
			if q.IsCompleted {
				iui.FilledGlyphIcon(icons.MaterialCheckCircle).Element(22).Style(s.Of(s.Width(22), s.Height(22), s.TextColor(iui.Primary)))
			}
		})
		ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(8),
		)).Children(func() {
			if q.IsCompleted {
				ui.Text(locales.CompletedCount()).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(11), s.FontWeight(s.Bold),
					s.TextColor(iui.Primary), s.Padding(2, 8), s.Radius(4),
					s.Background(iui.Primary.Alpha(0.12)),
				))
			} else {
				ratio := 0.0
				if q.TargetCount > 0 {
					ratio = float64(q.ProgressCount) / float64(q.TargetCount)
				}
				ui.ProgressBar(func() float64 { return ratio }).Style(s.Of(
					s.Grow(1), s.Height(6), s.TextColor(iui.Primary),
				))
				ui.Text(fmt.Sprintf("%d/%d", q.ProgressCount, q.TargetCount)).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(12), s.FontWeight(s.Bold),
					s.TextColor(iui.BaseContent),
				))
			}
		})
		if !q.IsCompleted && q.NextResetAt != nil {
			ui.Text(locales.NextReset(absoluteTime(c0Locale(), *q.NextResetAt))).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(11.5), s.TextColor(iui.Dim),
			))
		}
		if q.Reward.HasRewards() {
			rewardChips(&q.Reward)
		}
	})
}

func questScheduleLabel(sch *network.QuestScheduleConfig) string {
	if sch == nil {
		return ""
	}
	switch sch.Repeatability {
	case "daily":
		return locales.QuestDaily()
	case "weekly":
		return locales.QuestWeekly()
	case "monthly":
		return locales.QuestMonthly()
	}
	return ""
}

func c0Locale() string {
	if c := ui.Current(); c != nil {
		return c.Locale()
	}
	return ""
}

// rewardsTab renders the reward grant history.
func (a *App) rewardsTab(grants *ui.Signal[[]network.ProgressRewardGrant], grantsErr *ui.Signal[string]) {
	if msg := grantsErr.Get(); msg != "" {
		iui.EmptyState(iui.EmptyStateOptions{
			Icon:  iui.GlyphIcon(icons.MaterialWarning),
			Title: locales.FailedLoad(),
			Body:  msg,
		})
		return
	}
	list := grants.Get()
	if len(list) == 0 {
		iui.EmptyState(iui.EmptyStateOptions{
			Icon:  iui.GlyphIcon(icons.MaterialWorkspacePremium),
			Title: locales.NoRewardsYet(),
		})
		return
	}
	now := ui.Current().Now()
	ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(10), s.Padding(4, 0, 28, 0))).Children(func() {
		for i := range list {
			g := list[i]
			isAch := g.DefinitionType == "achievement"
			icon := iui.GlyphIcon(icons.MaterialChecklist)
			ink := iui.Info
			if isAch {
				icon = iui.GlyphIcon(icons.MaterialWorkspacePremium)
				ink = iui.Warning
			}
			card := ui.Column().Style(s.Of(
				s.Width(s.Fill), s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
				s.Padding(14), s.Gap(10),
			))
			card.Children(func() {
				ui.Row().Style(s.Of(
					s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(12),
				)).Children(func() {
					ui.Box().Style(s.Of(
						s.Width(48), s.Height(48), s.NoShrink(true), s.Radius(24),
						s.Background(ink.Alpha(0.18)), s.Align(s.Center), s.Justify(s.Center),
					)).Children(func() {
						icon.Element(24).Style(s.Of(s.Width(24), s.Height(24), s.TextColor(ink)))
					})
					ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
						ui.Text(g.DefinitionTitle).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(14), s.FontWeight(s.Bold),
							s.TextColor(iui.BaseContent), s.SingleLine(true),
						))
						kind := locales.TabQuests()
						if isAch {
							kind = locales.TabAchievements()
						}
						ui.Row().Style(s.Of(
							s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8),
						)).Children(func() {
							ui.Text(kind).Style(s.Of(
								s.Font(iui.FontSans), s.FontSize(10.5), s.FontWeight(s.Bold),
								s.TextColor(ink), s.Padding(2, 6), s.Radius(4), s.Background(ink.Alpha(0.14)),
							))
							ui.Text(relativeTime(c0Locale(), now, g.CreatedAt)).Style(s.Of(
								s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim),
							))
						})
					})
				})
				if g.Reward.HasRewards() {
					rewardChips(g.Reward)
				}
			})
		}
	})
}

// badgesTab renders the badge collection with activate actions.
func (a *App) badgesTab(
	c *ui.Context,
	badges *ui.Signal[[]network.AccountBadge],
	manifest *ui.Signal[map[string]network.BadgeManifestEntry],
	badgesErr *ui.Signal[string],
	activate func(string),
) {
	if msg := badgesErr.Get(); msg != "" {
		iui.EmptyState(iui.EmptyStateOptions{
			Icon:  iui.GlyphIcon(icons.MaterialWarning),
			Title: locales.FailedLoad(),
			Body:  msg,
		})
		return
	}
	list := badges.Get()
	if len(list) == 0 {
		iui.EmptyState(iui.EmptyStateOptions{
			Icon:  iui.GlyphIcon(icons.MaterialWorkspacePremium),
			Title: locales.NoBadges(),
		})
		return
	}
	man := manifest.Get()
	ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(12), s.Padding(4, 0, 28, 0))).Children(func() {
		// Intro card.
		intro := ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Start), s.Gap(12),
			s.Padding(14, 16), s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
		))
		intro.Children(func() {
			iui.GlyphIcon(icons.MaterialInfo).Element(20).Style(s.Of(s.Width(20), s.Height(20), s.TextColor(iui.Dim), s.NoShrink(true)))
			ui.Text(locales.BadgeInfoDescription()).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(13), s.LineHeight(1.35), s.TextColor(iui.Dim), s.Grow(1),
			))
		})
		for i := range list {
			b := list[i]
			name := b.DisplayLabel()
			desc := b.Caption
			ink := iui.Dim
			icon := iui.GlyphIcon(icons.MaterialWorkspacePremium)
			if m, ok := man[b.Type]; ok {
				if strings.TrimSpace(m.Label) != "" {
					name = m.Label
				}
				if strings.TrimSpace(m.Caption) != "" {
					desc = m.Caption
				}
				if col, ok := progressHexColor(m.Color); ok {
					ink = col
				}
				icon = progressIcon(m.Icon)
			}
			isActive := b.ActivatedAt != nil
			card := ui.Column().Style(s.Of(
				s.Width(s.Fill), s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
				s.Padding(14),
			))
			card.Children(func() {
				ui.Row().Style(s.Of(
					s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(12),
				)).Children(func() {
					ui.Box().Style(s.Of(
						s.Width(46), s.Height(46), s.NoShrink(true), s.Radius(13),
						s.Background(iui.Base300), s.Align(s.Center), s.Justify(s.Center),
					)).Children(func() {
						icon.Element(24).Style(s.Of(s.Width(24), s.Height(24), s.TextColor(ink)))
					})
					ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(3))).Children(func() {
						ui.Text(name).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(14), s.FontWeight(s.Bold),
							s.TextColor(iui.BaseContent), s.SingleLine(true),
						))
						if strings.TrimSpace(desc) != "" {
							ui.Text(desc).Style(s.Of(
								s.Font(iui.FontSans), s.FontSize(12.5), s.LineHeight(1.3),
								s.TextColor(iui.Dim), s.MaxLines(2),
							))
						}
					})
					if isActive {
						ui.Box().Style(s.Of(
							s.Padding(6, 9), s.Radius(10), s.Background(iui.Primary.Alpha(0.12)),
						)).Children(func() {
							iui.GlyphIcon(icons.MaterialCheck).Element(17).Style(s.Of(s.Width(17), s.Height(17), s.TextColor(iui.Primary)))
						})
					} else {
						iui.PillButton(locales.Activate(), iui.GlyphIcon(icons.MaterialCheck), iui.ButtonOptions{
							Size:    iui.SizeSmall,
							OnClick: func() { activate(b.ID) },
						})
					}
				})
			})
		}
	})
}

// achievementDetailBody renders an achievement's expanded details inside the
// detail dialog.
func (a *App) achievementDetailBody(c *ui.Context, ach network.AchievementState) {
	col := ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(14, 18, 20, 18), s.Gap(14)))
	col.Children(func() {
		a.progressDetailHeader(ach.Icon, ach.Title, ach.Summary, ach.IsCompleted, ach.CompletedAt, ach.SeriesTitle, ach.SeriesTotalSteps, ach.SeriesCompletedSteps, ach.SeriesStages, c.Now())
		if ach.Reward.HasRewards() {
			ui.Text(locales.RewardsTitle()).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(iui.BaseContent),
			))
			rewardChips(&ach.Reward)
		}
	})
}

// questDetailBody renders a quest's expanded details inside the detail dialog.
func (a *App) questDetailBody(c *ui.Context, q network.QuestState) {
	col := ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(14, 18, 20, 18), s.Gap(14)))
	col.Children(func() {
		a.progressDetailHeader(q.Icon, q.Title, q.Summary, q.IsCompleted, q.CompletedAt, q.SeriesTitle, q.SeriesTotalSteps, q.SeriesCompletedSteps, q.SeriesStages, c.Now())
		ratio := 0.0
		if q.TargetCount > 0 {
			ratio = float64(q.ProgressCount) / float64(q.TargetCount)
		}
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(4))).Children(func() {
			ui.Text(locales.TaskProgress()).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(iui.BaseContent),
			))
			ui.ProgressBar(func() float64 { return ratio }).Style(s.Of(
				s.Width(s.Fill), s.Height(6), s.TextColor(iui.Primary),
			))
			ui.Text(fmt.Sprintf("%d / %d", q.ProgressCount, q.TargetCount)).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim),
			))
		})
		if q.NextResetAt != nil {
			ui.Text(locales.NextReset(absoluteTime(c.Locale(), *q.NextResetAt))).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Secondary),
			))
		}
		if q.Reward.HasRewards() {
			ui.Text(locales.RewardsTitle()).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(iui.BaseContent),
			))
			rewardChips(&q.Reward)
		}
	})
}

func (a *App) progressDetailHeader(
	iconName, title, summary string,
	completed bool,
	completedAt *time.Time,
	seriesTitle string,
	seriesTotal, seriesDone int,
	stages []network.ProgressSeriesStage,
	now time.Time,
) {
	iconBg := iui.Base300
	iconInk := iui.Dim
	if completed {
		iconBg = iui.Primary.Alpha(0.18)
		iconInk = iui.Primary
	}
	ui.Row().Style(s.Of(
		s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(14),
	)).Children(func() {
		ui.Box().Style(s.Of(
			s.Width(62), s.Height(62), s.NoShrink(true), s.Radius(31),
			s.Background(iconBg), s.Align(s.Center), s.Justify(s.Center),
		)).Children(func() {
			progressIcon(iconName).Element(30).Style(s.Of(
				s.Width(30), s.Height(30), s.TextColor(iconInk),
			))
		})
		ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(3))).Children(func() {
			ui.Text(title).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(18), s.FontWeight(s.Bold), s.TextColor(iui.BaseContent),
			))
			if seriesTitle != "" && seriesTotal > 1 {
				ui.Text(fmt.Sprintf("%s · %d/%d", seriesTitle, seriesDone, seriesTotal)).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim),
				))
			}
			if completed && completedAt != nil {
				ui.Text(locales.CompletedAtTime(relativeTime(c0Locale(), now, *completedAt))).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Primary),
				))
			}
		})
	})
	if strings.TrimSpace(summary) != "" {
		ui.Text(summary).Style(s.Of(
			s.Font(iui.FontSans), s.FontSize(13.5), s.LineHeight(1.45), s.TextColor(iui.BaseContent),
		))
	}
	if len(stages) > 1 {
		ui.Text(locales.StagesTitle()).Style(s.Of(
			s.Font(iui.FontSans), s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(iui.BaseContent),
		))
		for _, stage := range stages {
			ic := iui.FilledGlyphIcon(icons.MaterialCheckCircle)
			ink := iui.Primary
			if !stage.IsCompleted {
				ic = iui.GlyphIcon(icons.MaterialRadioButtonUnchecked)
				ink = iui.Dim
			}
			ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(12),
			)).Children(func() {
				ic.Element(19).Style(s.Of(s.Width(19), s.Height(19), s.TextColor(ink), s.NoShrink(true)))
				ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(1))).Children(func() {
					ui.Text(stage.Title).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(13), s.TextColor(iui.BaseContent),
					))
					ui.Text(fmt.Sprintf("%d", stage.TargetCount)).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(11.5), s.TextColor(iui.Dim),
					))
				})
				if stage.IsCompleted && stage.CompletedAt != nil {
					ui.Text(relativeTime(c0Locale(), now, *stage.CompletedAt)).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(11.5), s.TextColor(iui.Primary),
					))
				}
			})
		}
	}
}

// levelingPage renders Solian's LevelingScreen: the level card and XP history,
// plus the social-credit scale and history.
func (a *App) levelingPage(wide func() bool) {
	c := ui.Current()
	activeTab := ui.NewSignal("leveling")
	src, hasLeveling := a.session.Source.(LevelingSource)
	cs, hasAccount := a.session.Source.(CurrentAccountSource)
	authed := strings.TrimSpace(a.session.Token) != "" || (hasLeveling && a.session.Source != nil && isStubSource(a.session.Source))
	canFetch := authed && hasLeveling

	loading := ui.NewSignal(canFetch)
	errMsg := ui.NewSignal("")
	expRecords := ui.NewSignalFunc[[]network.ExperienceRecord](nil, nil)
	expOffset := ui.NewSignal(0)
	expMore := ui.NewSignal(false)
	expLoadingMore := ui.NewSignal(false)
	credits := ui.NewSignalFunc[*float64](nil, nil)
	creditRecords := ui.NewSignalFunc[[]network.SocialCreditRecord](nil, nil)
	creditOffset := ui.NewSignal(0)
	creditMore := ui.NewSignal(false)
	creditLoadingMore := ui.NewSignal(false)
	creditErr := ui.NewSignal("")
	infoOpen := ui.NewSignal(false)

	ctx, cancel := context.WithCancel(context.Background())
	ui.OnCleanup(cancel)

	pageSizeLocal := 20
	loadExp := func(offset int, appendMode bool) {
		if !canFetch {
			return
		}
		if appendMode {
			if expLoadingMore.Peek() || !expMore.Peek() {
				return
			}
			expLoadingMore.Set(true)
		}
		go func() {
			items, total, err := src.ListExperienceRecords(ctx, offset, pageSizeLocal)
			c.Post(func() {
				if appendMode {
					expLoadingMore.Set(false)
				}
				if err != nil {
					if !appendMode {
						errMsg.Set(err.Error())
						loading.Set(false)
					}
					return
				}
				if appendMode {
					next := append(append([]network.ExperienceRecord(nil), expRecords.Peek()...), items...)
					expRecords.Set(next)
				} else {
					expRecords.Set(items)
				}
				expOffset.Set(offset + len(items))
				hasMore := len(items) == pageSizeLocal
				if total > 0 {
					hasMore = offset+len(items) < total
				}
				expMore.Set(hasMore)
				if !appendMode {
					loading.Set(false)
				}
			})
		}()
	}
	loadCredits := func(offset int, appendMode bool) {
		if !canFetch {
			return
		}
		if appendMode {
			if creditLoadingMore.Peek() || !creditMore.Peek() {
				return
			}
			creditLoadingMore.Set(true)
		}
		go func() {
			items, total, err := src.ListSocialCreditHistory(ctx, offset, pageSizeLocal)
			c.Post(func() {
				if appendMode {
					creditLoadingMore.Set(false)
				}
				if err != nil {
					if !appendMode {
						creditErr.Set(err.Error())
					}
					return
				}
				if appendMode {
					next := append(append([]network.SocialCreditRecord(nil), creditRecords.Peek()...), items...)
					creditRecords.Set(next)
				} else {
					creditRecords.Set(items)
				}
				creditOffset.Set(offset + len(items))
				hasMore := len(items) == pageSizeLocal
				if total > 0 {
					hasMore = offset+len(items) < total
				}
				creditMore.Set(hasMore)
			})
		}()
	}

	if canFetch {
		loadExp(0, false)
		loadCredits(0, false)
		if hasAccount {
			go func() {
				score, err := cs.GetMyCredits(ctx)
				if err != nil {
					return
				}
				c.Post(func() {
					cp := score
					credits.Set(&cp)
				})
			}()
			if a.session.Me.Peek() == nil {
				go func() {
					if me, err := cs.GetCurrentAccount(ctx); err == nil && me.Name != "" {
						c.Post(func() {
							cp := me
							a.session.Me.Set(&cp)
						})
					}
				}()
			}
		}
	}

	// Refresh the history when switching to social credits the first time.
	ui.Watch(activeTab.Get, func(tab, prev string) {
		if tab == prev || tab != "credits" {
			return
		}
		if len(creditRecords.Peek()) == 0 && canFetch {
			loadCredits(0, false)
		}
	})

	page := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Height(s.Fill), s.Background(iui.Base100),
	))
	page.Children(func() {
		a.subPageHeader(locales.LevelingTitle(), iui.GlyphIcon(icons.MaterialTrendingUp), nil)

		host := ui.Box().Style(s.Of(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Align(s.Center)))
		host.Children(func() {
			feedColumn(func() {
				if !canFetch {
					iui.EmptyState(iui.EmptyStateOptions{
						Icon:  iui.GlyphIcon(icons.MaterialTrendingUp),
						Title: locales.SignIn(),
						Body:  locales.LevelingSignInBody(),
						Action: func() {
							iui.ButtonPrimary(locales.SettingsTitle(), iui.ButtonOptions{
								Size:    iui.SizeSmall,
								OnClick: a.openSettings,
							})
						},
					})
					return
				}
				ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(10), s.PaddingBottom(8), s.NoShrink(true))).Children(func() {
					iui.SegmentedTabs(activeTab, []iui.Tab{
						{Key: "leveling", Label: locales.LevelingTitle()},
						{Key: "credits", Label: locales.SocialCreditsTitle()},
					}, iui.TabBoxOptions{Label: locales.LevelingTitle()})
				})
				ui.Box().Style(s.Of(s.Grow(1), s.Width(s.Fill), s.MinHeight(0))).Children(func() {
					sv := iui.ScrollView(iui.ScrollOptions{Extent: 28, Color: iui.Base100}, func() {
						ui.Column().Style(s.Of(s.Width(s.Fill))).Children(func() {
							ui.Dynamic(func() {
								if loading.Get() {
									iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonFeed, Rows: 4})
									return
								}
								if activeTab.Get() == "credits" {
									a.socialCreditsTab(c, credits, creditRecords, creditErr, infoOpen)
									return
								}
								ui.Dynamic(func() {
									me := a.session.Me.Get()
									level, exp, progress := 1, 0, 0.0
									if me != nil && me.Profile != nil {
										if me.Profile.Level > 0 {
											level = me.Profile.Level
										}
										exp = me.Profile.Experience
										progress = me.Profile.LevelingProgress
									}
									a.levelingTab(c, level, exp, progress, expRecords, errMsg)
								})
							})
							autoLoadMore(
								func() bool {
									if loading.Get() {
										return false
									}
									if activeTab.Get() == "credits" {
										return creditMore.Get() && creditErr.Get() == ""
									}
									return expMore.Get() && errMsg.Get() == ""
								},
								func() bool {
									if activeTab.Get() == "credits" {
										return creditLoadingMore.Get()
									}
									return expLoadingMore.Get()
								},
								func() int {
									if activeTab.Get() == "credits" {
										return len(creditRecords.Get())
									}
									return len(expRecords.Get())
								},
								func() {
									if activeTab.Peek() == "credits" {
										loadCredits(creditOffset.Peek(), true)
										return
									}
									loadExp(expOffset.Peek(), true)
								},
							)
						})
					})
					sv.Style(s.Of(s.Grow(1), s.MinHeight(0)))
				})
			})
		})
	})

	iui.Dialog(infoOpen, iui.DialogOptions{
		Title:      locales.SocialCreditsTitle(),
		CloseLabel: locales.Close(),
		MaxWidth:   460,
	}, func() {
		ui.Text(locales.SocialCreditsDescription()).Style(s.Of(
			s.Font(iui.FontSans), s.FontSize(14), s.LineHeight(1.5),
			s.TextColor(iui.BaseContent), s.Padding(16, 20, 20, 20),
		))
	})
}

func (a *App) levelingTab(
	c *ui.Context,
	level, exp int,
	progress float64,
	records *ui.Signal[[]network.ExperienceRecord],
	errMsg *ui.Signal[string],
) {
	if progress < 0 {
		progress = 0
	}
	if progress > 1 {
		progress = 1
	}
	stage := levelingStage(level)
	stageColor := levelingStageColor(level)
	ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(16), s.Padding(8, 0, 28, 0))).Children(func() {
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(6))).Children(func() {
			ui.Text(levelingStageName(stage)).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(12.5), s.FontWeight(s.Semibold),
				s.TextColor(stageColor), s.LetterSpacing(0.8),
			))
			ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Align(s.Baseline), s.Gap(8),
			)).Children(func() {
				ui.Text(fmt.Sprintf("%d", level)).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(36), s.FontWeight(s.Bold),
					s.TextColor(iui.BaseContent), s.LineHeight(1.1),
				))
				ui.Text("/ 120").Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(15), s.FontWeight(s.Medium),
					s.TextColor(iui.Dim), s.PaddingBottom(4),
				))
			})
			ui.ProgressBar(func() float64 { return progress }).Style(s.Of(
				s.Width(s.Fill), s.Height(6), s.TextColor(stageColor),
			))
			ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center),
				s.Justify(s.SpaceBetween),
			)).Children(func() {
				ui.Text(locales.LevelingExperience(formatCompactExp(exp))).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim),
				))
				ui.Text(fmt.Sprintf("%.1f%%", progress*100)).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim),
				))
			})
		})

		ui.Text(locales.LevelingHistoryTitle()).Style(s.Of(
			s.Font(iui.FontSans), s.FontSize(12.5), s.FontWeight(s.Semibold),
			s.TextColor(iui.Dim), s.Padding(8, 0),
		))
		if msg := errMsg.Get(); msg != "" {
			iui.EmptyState(iui.EmptyStateOptions{
				Icon:  iui.GlyphIcon(icons.MaterialWarning),
				Title: locales.FailedLoad(),
				Body:  msg,
			})
			return
		}
		list := records.Get()
		if len(list) == 0 {
			iui.EmptyState(iui.EmptyStateOptions{
				Icon:  iui.GlyphIcon(icons.MaterialTrendingUp),
				Title: locales.NoHistoryYet(),
			})
			return
		}
		for i := range list {
			rec := list[i]
			ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center),
				s.Padding(8, 12), s.Gap(12),
			)).Children(func() {
				ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
					reason := strings.TrimSpace(rec.Reason)
					if reason == "" {
						reason = rec.ReasonType
					}
					ui.Text(reason).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(13.5), s.TextColor(iui.BaseContent), s.SingleLine(true),
					))
					ui.Text(relativeTime(c.Locale(), c.Now(), rec.CreatedAt)).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim),
					))
				})
				ui.Column().Style(s.Of(s.Align(s.End), s.Gap(1))).Children(func() {
					ink := iui.BaseContent
					sign := ""
					if rec.Delta < 0 {
						ink = iui.Error
					} else if rec.Delta > 0 {
						sign = "+"
					}
					ui.Text(fmt.Sprintf("%s%d", sign, rec.Delta)).Style(s.Of(
						s.Font(iui.FontMono), s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(ink),
					))
					if rec.BonusMultiplier != 0 && rec.BonusMultiplier != 1 {
						ui.Text(fmt.Sprintf("×%g", rec.BonusMultiplier)).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(11), s.TextColor(iui.Dim),
						))
					}
				})
			})
		}
	})
}

func (a *App) socialCreditsTab(
	c *ui.Context,
	credits *ui.Signal[*float64],
	records *ui.Signal[[]network.SocialCreditRecord],
	errMsg *ui.Signal[string],
	infoOpen *ui.Signal[bool],
) {
	ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(16), s.Padding(8, 0, 28, 0))).Children(func() {
		ui.Dynamic(func() {
			score := 0.0
			if v := credits.Get(); v != nil {
				score = *v
			}
			tier := locales.SocialCreditsNormal()
			ink := iui.Dim
			switch {
			case score < 100:
				tier = locales.SocialCreditsPoor()
				ink = iui.Error
			case score < 150:
				tier = locales.SocialCreditsNormal()
				ink = iui.Dim
			case score < 200:
				tier = locales.SocialCreditsGood()
				ink = iui.Primary
			default:
				tier = locales.SocialCreditsExcellent()
				ink = iui.Primary
			}
			ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(8))).Children(func() {
				ui.Row().Style(s.Of(
					s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center),
					s.Justify(s.SpaceBetween),
				)).Children(func() {
					ui.Text(tier).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(12.5), s.FontWeight(s.Semibold),
						s.TextColor(ink), s.LetterSpacing(0.8),
					))
					btn := ui.ButtonBase().Label(locales.SocialCreditsInfo()).Style(s.Of(
						s.Width(32), s.Height(32), s.Radius(16), s.Align(s.Center), s.Justify(s.Center),
						s.Background(s.Transparent), s.Hover(s.Background(iui.PillBg)),
						iui.ButtonMotion,
					))
					btn.OnClick(func() { infoOpen.Set(true) })
					btn.Children(func() {
						iui.GlyphIcon(icons.MaterialInfo).Element(18).Style(s.Of(s.Width(18), s.Height(18), s.TextColor(iui.Dim)))
					})
				})
				ui.Row().Style(s.Of(
					s.Direction(s.Horizontal), s.Align(s.Baseline), s.Gap(8),
				)).Children(func() {
					ui.Text(fmt.Sprintf("%.1f", score)).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(34), s.FontWeight(s.Bold),
						s.TextColor(iui.BaseContent), s.LineHeight(1.1),
					))
					ui.Text("/ 200").Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(15), s.FontWeight(s.Medium),
						s.TextColor(iui.Dim), s.PaddingBottom(4),
					))
				})
				// 0-200 scale with a midpoint tick at the base score of 100.
				frac := score / 200
				if frac < 0 {
					frac = 0
				}
				if frac > 1 {
					frac = 1
				}
				ui.Box().Style(s.Of(s.Width(s.Fill), s.Height(10))).Children(func() {
					ui.Box().Style(s.Of(
						s.Position(s.Absolute), s.Left(0), s.Right(0), s.Top(3), s.Height(4),
						s.Radius(2), s.Background(iui.Base300),
					))
					ui.Box().Style(s.Of(
						s.Position(s.Absolute), s.Left(0), s.Top(3), s.Height(4), s.Radius(2),
						s.Background(ink), s.Width(s.Percent(float32(frac*100))),
						authProgressMotion,
					))
					ui.Box().Style(s.Of(
						s.Position(s.Absolute), s.Left(0), s.Right(0), s.Top(5), s.Height(8),
						s.Align(s.Center),
					)).Children(func() {
						ui.Box().Style(s.Of(s.Width(2), s.Height(8), s.Background(iui.Line)))
					})
				})
				ui.Row().Style(s.Of(
					s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center),
					s.Justify(s.SpaceBetween),
				)).Children(func() {
					ui.Text(fmt.Sprintf("%.2f pts", score)).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim),
					))
					pct := frac * 100
					ui.Text(fmt.Sprintf("%.0f%%", pct)).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim),
					))
				})
			})
		})

		if msg := errMsg.Get(); msg != "" {
			iui.EmptyState(iui.EmptyStateOptions{
				Icon:  iui.GlyphIcon(icons.MaterialWarning),
				Title: locales.FailedLoad(),
				Body:  msg,
			})
			return
		}
		now := c.Now()
		list := records.Get()
		if len(list) == 0 {
			iui.EmptyState(iui.EmptyStateOptions{
				Icon:  iui.FilledGlyphIcon(icons.MaterialFavorite),
				Title: locales.NoHistoryYet(),
			})
			return
		}
		for i := range list {
			rec := list[i]
			expired := rec.ExpiredAt != nil && rec.ExpiredAt.Before(now)
			ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(12),
			)).Children(func() {
				ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Padding(8, 12), s.Gap(2))).Children(func() {
					name := strings.TrimSpace(rec.Reason)
					if name == "" {
						name = rec.ReasonType
					}
					ink := iui.BaseContent
					if expired {
						ink = iui.Dim
					}
					ui.Text(name).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(13.5), s.TextColor(ink), s.SingleLine(true),
					))
					ui.Text(absoluteTime(c.Locale(), rec.CreatedAt)).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim),
					))
				})
				ui.Text(formatDelta(rec.Delta)).Style(s.Of(
					s.Font(iui.FontMono), s.FontSize(13), s.FontWeight(s.Semibold),
					s.TextColor(func() s.Color {
						if rec.Delta > 0 {
							return iui.Success
						}
						return iui.Error
					}()),
				))
			})
		}
	})
}

func formatDelta(v float64) string {
	if v > 0 {
		return fmt.Sprintf("+%g", v)
	}
	return fmt.Sprintf("%g", v)
}
