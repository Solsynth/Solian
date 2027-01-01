package app

import (
	"context"
	"strings"
	"time"

	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf/blueprints/iui"
	"src.solsynth.dev/islandui/iuf/icons"
	s "src.solsynth.dev/islandui/iuf/style"
	"src.solsynth.dev/islandui/iuf/ui"
)

// DraftsSource optionally supplies the account's cloud drafts, scheduling
// updates and batch deletion.
type DraftsSource interface {
	ListDrafts(ctx context.Context, offset, take int) (network.Page, error)
	BatchDeletePosts(ctx context.Context, ids []string) error
	BatchUpdatePostVisibility(ctx context.Context, ids []string, visibility *int, draftedAt, publishedAt *time.Time) error
}

// draftIsScheduled reports whether a fetched entry is a scheduled post
// (published in the future without a draft timestamp).
func draftIsScheduled(p network.Post, now time.Time) bool {
	return p.DraftedAt == nil && p.PublishedAt != nil && p.PublishedAt.After(now)
}

// draftsPage renders Solian's DraftBoxScreen: cloud drafts and scheduled
// posts, with filters and row actions.
func (a *App) draftsPage(wide func() bool) {
	c := ui.Current()
	src, hasSource := a.session.source.(DraftsSource)
	authed := strings.TrimSpace(a.session.token) != "" || (hasSource && a.session.source != nil && isStubSource(a.session.source))
	canFetch := hasSource && authed

	loading := ui.NewSignal(canFetch)
	errMsg := ui.NewSignal("")
	posts := ui.NewSignalFunc[[]network.Post](nil, nil)
	filter := ui.NewSignal("all")
	busy := ui.NewSignal(false)
	deleteOpen := ui.NewSignal(false)
	deleteTarget := ui.NewSignalFunc[*network.Post](nil, nil)

	ctx, cancel := context.WithCancel(context.Background())
	ui.OnCleanup(cancel)

	load := func() {
		if !canFetch {
			return
		}
		loading.Set(true)
		go func() {
			page, err := src.ListDrafts(ctx, 0, 50)
			c.Post(func() {
				loading.Set(false)
				if err != nil {
					errMsg.Set(err.Error())
					return
				}
				errMsg.Set("")
				posts.Set(page.Posts)
			})
		}()
	}

	if a.compose.draftsDirty != nil {
		ui.Watch(a.compose.draftsDirty.Get, func(v, prev int) {
			if v != prev {
				load()
			}
		})
	}
	if canFetch {
		load()
	}

	publishNow := func(p network.Post) {
		if busy.Peek() {
			return
		}
		busy.Set(true)
		go func() {
			now := time.Now()
			err := src.BatchUpdatePostVisibility(ctx, []string{p.ID}, nil, nil, &now)
			c.Post(func() {
				busy.Set(false)
				if err != nil {
					showSnackbar(c, err.Error())
					return
				}
				showSnackbar(c, locales.DraftPublishNowDone())
				load()
				if a.timeline != nil {
					a.timeline.refresh()
				}
			})
		}()
	}
	unschedule := func(p network.Post) {
		if busy.Peek() {
			return
		}
		busy.Set(true)
		go func() {
			now := time.Now()
			err := src.BatchUpdatePostVisibility(ctx, []string{p.ID}, nil, &now, nil)
			c.Post(func() {
				busy.Set(false)
				if err != nil {
					showSnackbar(c, err.Error())
					return
				}
				showSnackbar(c, locales.DraftUnscheduleDone())
				load()
			})
		}()
	}
	doDelete := func(p network.Post) {
		if busy.Peek() {
			return
		}
		busy.Set(true)
		go func() {
			err := src.BatchDeletePosts(ctx, []string{p.ID})
			c.Post(func() {
				busy.Set(false)
				if err != nil {
					showSnackbar(c, err.Error())
					return
				}
				load()
			})
		}()
	}

	filtered := func(now time.Time) []network.Post {
		list := posts.Get()
		switch filter.Get() {
		case "drafts":
			out := make([]network.Post, 0, len(list))
			for _, p := range list {
				if !draftIsScheduled(p, now) {
					out = append(out, p)
				}
			}
			return out
		case "scheduled":
			out := make([]network.Post, 0, len(list))
			for _, p := range list {
				if draftIsScheduled(p, now) {
					out = append(out, p)
				}
			}
			return out
		}
		return list
	}

	page := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Height(s.Fill), s.Background(iui.Base100),
	))
	page.Children(func() {
		a.subPageHeader(locales.DraftBox(), iui.GlyphIcon(icons.MaterialDescription), func() {
			headerIcon(locales.Refresh(), iui.GlyphIcon(icons.MaterialRefresh), load)
		})

		host := ui.Box().Style(s.Of(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Align(s.Center)))
		host.Children(func() {
			feedColumn(func() {
				if !canFetch {
					iui.EmptyState(iui.EmptyStateOptions{
						Icon:  iui.GlyphIcon(icons.MaterialDescription),
						Title: locales.SignIn(),
						Body:  locales.DraftsSignInBody(),
						Action: func() {
							iui.ButtonPrimary(locales.SettingsTitle(), iui.ButtonOptions{
								Size:    iui.SizeSmall,
								OnClick: a.openSettings,
							})
						},
					})
					return
				}

				ui.Dynamic(func() {
					now := c.Now()
					all := posts.Get()
					draftCount, scheduledCount := 0, 0
					for _, p := range all {
						if draftIsScheduled(p, now) {
							scheduledCount++
						} else {
							draftCount++
						}
					}
					ui.Row().Style(s.Of(
						s.Direction(s.Horizontal), s.Width(s.Fill), s.Wrap(true),
						s.Align(s.Center), s.GapX(8), s.GapY(6), s.Padding(4, 0, 4, 0),
					)).Children(func() {
						filterChip(locales.All(), func() bool { return filter.Get() == "all" }, func() {
							filter.Set("all")
						})
						filterChip(locales.Draft()+" ("+strconvItoa(draftCount)+")", func() bool { return filter.Get() == "drafts" }, func() {
							filter.Set("drafts")
						})
						if scheduledCount > 0 {
							filterChip(locales.Scheduled()+" ("+strconvItoa(scheduledCount)+")", func() bool { return filter.Get() == "scheduled" }, func() {
								filter.Set("scheduled")
							})
						}
					})
				})

				sv := iui.ScrollView(iui.ScrollOptions{Extent: 28, Color: iui.Base100}, func() {
					ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(4, 0, 28, 0), s.Gap(8))).Children(func() {
						ui.Dynamic(func() {
							switch {
							case loading.Get() && len(posts.Get()) == 0:
								iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonFeed, Rows: 4})
							case errMsg.Get() != "":
								iui.EmptyState(iui.EmptyStateOptions{
									Icon:  iui.GlyphIcon(icons.MaterialWarning),
									Title: locales.FailedLoad(),
									Body:  errMsg.Get(),
									Action: func() {
										iui.ButtonPrimary(locales.Retry(), iui.ButtonOptions{
											Size:    iui.SizeSmall,
											OnClick: load,
										})
									},
								})
							default:
								now := c.Now()
								list := filtered(now)
								if len(list) == 0 {
									iui.EmptyState(iui.EmptyStateOptions{
										Icon:  iui.GlyphIcon(icons.MaterialDescription),
										Title: locales.DraftBoxEmpty(),
									})
									return
								}
								for i := range list {
									p := list[i]
									a.draftRow(c, now, p, &draftRowActions{
										onEdit:       func() { a.openDraftEditor(p) },
										onPublishNow: func() { publishNow(p) },
										onUnschedule: func() { unschedule(p) },
										onDelete: func() {
											cp := p
											deleteTarget.Set(&cp)
											deleteOpen.Set(true)
										},
									})
								}
							}
						})
					})
				})
				sv.Style(s.Of(s.Grow(1), s.MinHeight(0)))
			})
		})
	})

	// Delete confirmation.
	ui.Dynamic(func() {
		iui.ConfirmAction(deleteOpen, iui.ConfirmOptions{
			Title:       locales.DeleteDraft(),
			Body:        locales.DeleteDraftConfirmHint(),
			Action:      locales.DeleteDraft(),
			CancelLabel: locales.Cancel(),
			Tone:        iui.ToneDanger,
			OnConfirm: func() {
				deleteOpen.Set(false)
				if p := deleteTarget.Peek(); p != nil {
					doDelete(*p)
				}
			},
			OnCancel: func() { deleteOpen.Set(false) },
		})
	})
}

func strconvItoa(v int) string {
	if v == 0 {
		return "0"
	}
	neg := v < 0
	if neg {
		v = -v
	}
	var buf [20]byte
	i := len(buf)
	for v > 0 {
		i--
		buf[i] = byte('0' + v%10)
		v /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}

type draftRowActions struct {
	onEdit       func()
	onPublishNow func()
	onUnschedule func()
	onDelete     func()
}

func (a *App) draftRow(c *ui.Context, now time.Time, p network.Post, act *draftRowActions) {
	scheduled := draftIsScheduled(p, now)
	title := strings.TrimSpace(p.Title)
	content := strings.TrimSpace(p.Content)
	if strings.TrimSpace(p.Description) != "" && content == "" {
		content = strings.TrimSpace(p.Description)
	}
	updated := p.UpdatedAt
	if updated.IsZero() {
		updated = p.CreatedAt
	}
	icon := iui.GlyphIcon(icons.MaterialEdit)
	switch p.Type {
	case 1:
		icon = iui.GlyphIcon(icons.MaterialArticle)
	case 2:
		icon = iui.GlyphIcon(icons.MaterialTravelExplore)
		if scheduled {
			icon = iui.GlyphIcon(icons.MaterialEvent)
		}
	case 0:
		if scheduled {
			icon = iui.GlyphIcon(icons.MaterialEvent)
		}
	default:
		if scheduled {
			icon = iui.GlyphIcon(icons.MaterialEvent)
		}
	}
	badgeBg := iui.Base300
	badgeInk := iui.Dim
	if scheduled {
		badgeBg = iui.Primary.Alpha(0.14)
		badgeInk = iui.Primary
	}

	card := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
		s.Padding(12, 12, 8, 12),
	))
	contentRow := ui.Row().Style(s.Of(
		s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Start), s.Gap(12),
	))
	card.Children(func() {
		contentRow.Children(func() {
			openArea := ui.ButtonBase().Label(draftRowLabel(title, content)).Style(s.Of(
				s.Direction(s.Horizontal), s.Grow(1), s.MinWidth(0), s.Align(s.Start),
				s.Gap(12), s.Background(s.Transparent), s.Padding(0),
				s.Hover(s.Background(iui.CardBgHover)),
				s.Radius(iui.RadiusControl),
				cardMotion,
			))
			openArea.OnClick(act.onEdit)
			openArea.Children(func() {
				ui.Box().Style(s.Of(
					s.Width(36), s.Height(36), s.NoShrink(true), s.Radius(iui.RadiusMark),
					s.Background(badgeBg), s.Align(s.Center), s.Justify(s.Center),
				)).Children(func() {
					icon.Element(18).Style(s.Of(s.Width(18), s.Height(18), s.TextColor(badgeInk)))
				})
				ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(4))).Children(func() {
					if title != "" {
						ui.Text(title).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(14), s.FontWeight(s.Semibold),
							s.TextColor(iui.BaseContent), s.SingleLine(true),
						))
						if content != "" {
							ui.Text(content).Style(s.Of(
								s.Font(iui.FontSans), s.FontSize(12.5), s.LineHeight(1.35),
								s.TextColor(iui.Dim), s.MaxLines(2),
							))
						}
					} else {
						text := content
						ink := iui.BaseContent
						if text == "" {
							text = locales.PostPlaceholder()
							ink = iui.Dim
						}
						ui.Text(text).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(13.5), s.LineHeight(1.4),
							s.TextColor(ink), s.MaxLines(3),
						))
					}
					ui.Row().Style(s.Of(
						s.Direction(s.Horizontal), s.Wrap(true), s.Align(s.Center),
						s.GapX(6), s.GapY(6),
					)).Children(func() {
						chipLabel := locales.Draft()
						if scheduled && p.PublishedAt != nil {
							chipLabel = locales.PostScheduledFor(absoluteTime(c.Locale(), *p.PublishedAt))
						}
						a.draftChip(icon, chipLabel, badgeBg, badgeInk)
						if len(p.Attachments) > 0 {
							a.draftChip(iui.GlyphIcon(icons.MaterialAttachFile), strconvItoa(len(p.Attachments)), iui.Base300, iui.Dim)
						}
						if p.Publisher != nil {
							name := p.Publisher.Nick
							if strings.TrimSpace(name) == "" {
								name = p.Publisher.Name
							}
							if strings.TrimSpace(name) != "" {
								a.draftChip(iui.GlyphIcon(icons.MaterialPerson), name, iui.Base300, iui.Dim)
							}
						}
						if !updated.IsZero() {
							a.draftChip(iui.GlyphIcon(icons.MaterialSchedule), absoluteTime(c.Locale(), updated), iui.Base300, iui.Dim)
						}
					})
				})
			})

			more := ui.ButtonBase().Label(locales.MoreActions()).Tooltip(locales.MoreActions()).
				TooltipPlacement(ui.Placement{Side: ui.SideBottom, Align: s.Center, Offset: 6}).
				Style(s.Of(
					s.Width(34), s.Height(34), s.NoShrink(true), s.Radius(17),
					s.Align(s.Center), s.Justify(s.Center),
					s.Background(s.Transparent), s.Hover(s.Background(iui.PillBg)),
					iui.ButtonMotion,
				))
			more.Menu(func(m *ui.Menu) {
				m.Item(locales.Edit()).OnClick(act.onEdit)
				if scheduled {
					m.Item(locales.PostPublishNow()).OnClick(act.onPublishNow)
					m.Item(locales.DraftUnschedule()).OnClick(act.onUnschedule)
				}
				m.Separator()
				m.Item(locales.DeleteDraft()).OnClick(act.onDelete)
			})
			more.Children(func() {
				iui.GlyphIcon(icons.MaterialMoreVert).Element(20).Style(s.Of(s.Width(20), s.Height(20), s.TextColor(iui.Dim)))
			})
		})
	})
}

func draftRowLabel(title, content string) string {
	if title != "" {
		return title
	}
	if content != "" {
		return content
	}
	return locales.Untitled()
}

func (a *App) draftChip(icon iui.Icon, label string, bg, ink s.Color) {
	chip := ui.Row().Style(s.Of(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4),
		s.Padding(3, 8), s.Radius(iui.RadiusCapsule), s.Background(bg),
		s.NoShrink(true),
	))
	chip.Children(func() {
		icon.Element(12).Style(s.Of(s.Width(12), s.Height(12), s.TextColor(ink)))
		ui.Text(label).Style(s.Of(
			s.Font(iui.FontSans), s.FontSize(10.5), s.FontWeight(s.Semibold), s.TextColor(ink),
		))
	})
}
