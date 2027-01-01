package app

import (
	"context"
	"strings"

	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf/blueprints/iui"
	"src.solsynth.dev/islandui/iuf/icons"
	s "src.solsynth.dev/islandui/iuf/style"
	"src.solsynth.dev/islandui/iuf/ui"
)

// ensureManagedPublishers fetches the signed-in account's manageable
// publishers and default publishing settings once. Composer and quick-reply
// views call it while building; results land through c.Post.
func (a *App) ensureManagedPublishers(c *ui.Context) {
	if a.compose.publishersFetched {
		return
	}
	src, ok := a.session.source.(PublishingSource)
	if !ok {
		return
	}
	if _, isClient := a.session.source.(*network.Client); isClient && strings.TrimSpace(a.session.token) == "" {
		return
	}
	a.compose.publishersFetched = true
	if c != nil {
		c.Post(func() { a.compose.publishersLoading.Set(true) })
	}
	go func() {
		pubs, err := src.ListManagedPublishers(context.Background())
		settings, settingsErr := src.GetPublishingSettings(context.Background())
		if c == nil {
			return
		}
		c.Post(func() {
			a.compose.publishersLoading.Set(false)
			if err == nil {
				a.compose.publishers.Set(pubs)
			}
			if settingsErr == nil {
				a.compose.pubSettings.Set(&settings)
			}
		})
	}()
}

// activePublisher resolves which publisher a post is written as:
// the user's pick wins, then the preferred publisher (a chained post's
// publisher), then the configured default posting/reply publisher, then
// the first managed publisher. It reads the publisher signals, so callers
// in views update when the fetch lands.
func (a *App) activePublisher(selected, preferred *network.Publisher, reply bool) *network.Publisher {
	if selected != nil && strings.TrimSpace(selected.Name) != "" {
		cp := *selected
		return &cp
	}
	pubs := a.compose.publishers.Get()
	settings := a.compose.pubSettings.Get()
	if preferred != nil && strings.TrimSpace(preferred.Name) != "" {
		for i := range pubs {
			if (pubs[i].ID != "" && pubs[i].ID == preferred.ID) || pubs[i].Name == preferred.Name {
				cp := pubs[i]
				return &cp
			}
		}
		// Before the managed list lands (or when the source has no
		// publishing API), keep the supplied publisher as the selection.
		if len(pubs) == 0 {
			if _, ok := a.session.source.(PublishingSource); !ok {
				cp := *preferred
				return &cp
			}
			if a.compose.publishersLoading.Get() || !a.compose.publishersFetched {
				cp := *preferred
				return &cp
			}
		}
	}
	if settings != nil && len(pubs) > 0 {
		id := settings.DefaultPostingPublisherID
		if reply {
			id = settings.DefaultReplyPublisherID
		}
		if id != nil && strings.TrimSpace(*id) != "" {
			for i := range pubs {
				if pubs[i].ID == *id {
					cp := pubs[i]
					return &cp
				}
			}
		}
	}
	if len(pubs) > 0 {
		cp := pubs[0]
		return &cp
	}
	return nil
}

// composePublishPublisher is the publisher a composer publishes as. A chain
// prefers the head post's publisher, matching Solian's
// ComposeStateUtils.usePublisherInitialization.
func (a *App) composePublishPublisher(st *composeState) *network.Publisher {
	if st == nil {
		return nil
	}
	var preferred *network.Publisher
	if st.target != nil && st.target.kind == composeTargetChain {
		preferred = st.target.post.Publisher
	}
	return a.activePublisher(st.publisher.Get(), preferred, false)
}

// replyPublisher is the publisher a quick reply writes as. Replies use the
// default reply publisher; a chain to a post whose publisher the account
// manages prefers that post's publisher.
func (a *App) replyPublisher(st *postDetailState, p network.Post, chain bool) *network.Publisher {
	if st == nil {
		return nil
	}
	var preferred *network.Publisher
	if chain {
		preferred = p.Publisher
	}
	return a.activePublisher(st.publisher.Get(), preferred, true)
}

// publisherPickerDialog lists the account's managed publishers and lets the
// caller switch its active one. The picker reads the cached publisher list,
// showing skeleton/empty states until the fetch lands.
func (a *App) publisherPickerDialog(open *ui.Signal[bool], current func() *network.Publisher, onPick func(network.Publisher)) {
	iui.Dialog(open, iui.DialogOptions{
		Title:      locales.SelectPublisher(),
		CloseLabel: locales.Close(),
		MaxWidth:   440,
		Height:     480,
	}, func() {
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(8, 8, 12, 12), s.Gap(4))).Children(func() {
			ui.Dynamic(func() {
				pubs := a.compose.publishers.Get()
				if a.compose.publishersLoading.Get() && len(pubs) == 0 {
					iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonRows, Rows: 3})
					return
				}
				if len(pubs) == 0 {
					iui.EmptyState(iui.EmptyStateOptions{
						Icon:  iui.GlyphIcon(icons.MaterialStorefront),
						Title: locales.PublishersEmpty(),
						Body:  locales.PublishersEmptyDescription(),
						Action: func() {
							open.Set(false)
							a.openPublisherForm("")
						},
					})
					return
				}
				cur := current()
				ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(2))).Children(func() {
					for i := range pubs {
						pub := pubs[i]
						selected := cur != nil &&
							((pub.ID != "" && pub.ID == cur.ID) || pub.Name == cur.Name)
						row := ui.ButtonBase().Label(pub.DisplayName()).Style(s.Of(
							s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(10),
							s.Padding(8, 10), s.Radius(iui.RadiusControl), s.Background(s.Transparent),
							s.Hover(s.Background(iui.CardBgHover)), cardMotion,
						))
						row.OnClick(func() {
							picked := pub
							onPick(picked)
							open.Set(false)
						})
						row.Children(func() {
							a.avatar(&pub, 32)
							copyCol := ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(1)))
							copyCol.Children(func() {
								ui.Text(pub.DisplayName()).Style(s.Of(
									s.Font(iui.FontSans), s.FontSize(13.5), s.FontWeight(s.Semibold),
									s.TextColor(iui.BaseContent), s.SingleLine(true),
								))
								if name := strings.TrimSpace(pub.Name); name != "" {
									ui.Text("@" + name).Style(s.Of(
										s.Font(iui.FontSans), s.FontSize(11.5), s.TextColor(iui.Dim), s.SingleLine(true),
									))
								}
							})
							if selected {
								iui.GlyphIcon(icons.MaterialCheck).Element(18).Style(s.Of(
									s.Width(18), s.Height(18), s.TextColor(iui.Primary), s.NoShrink(true),
								))
							}
						})
					}
				})
			})
		})
	})
}

// composePublisherBar is the composer's publisher pill: tapping it opens the
// managed publisher picker, matching Solian's ComposeAudienceBar publisher
// selector.
func (a *App) composePublisherBar(st *composeState) {
	if st == nil {
		return
	}
	a.ensureManagedPublishers(ui.Current())
	ui.Row().Style(s.Of(
		s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(8),
	)).Children(func() {
		ui.Dynamic(func() {
			pub := a.composePublishPublisher(st)
			label := locales.SelectPublisher()
			if pub != nil {
				label = pub.DisplayName()
			}
			pill := ui.ButtonBase().Label(locales.SelectPublisher()).Tooltip(locales.SelectPublisher()).Style(s.Of(
				s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6),
				s.Padding(4, 10, 4, 8), s.Radius(iui.RadiusCapsule),
				s.Background(iui.PillBg.Alpha(0.65)), s.TextColor(iui.BaseContent),
				s.Hover(s.Background(iui.Base300)), cardMotion,
			))
			pill.OnClick(func() { st.publisherOpen.Set(true) })
			pill.Children(func() {
				if pub != nil {
					a.avatar(pub, 22)
				} else {
					iui.GlyphIcon(icons.MaterialAccountCircle).Element(20).Style(s.Of(
						s.Width(20), s.Height(20), s.TextColor(iui.Dim), s.NoShrink(true),
					))
				}
				ui.Text(label).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(12.5), s.FontWeight(s.Semibold),
					s.TextColor(iui.BaseContent), s.SingleLine(true),
				))
				iui.GlyphIcon(icons.MaterialExpandMore).Element(16).Style(s.Of(
					s.Width(16), s.Height(16), s.TextColor(iui.Dim), s.NoShrink(true),
				))
			})
		})
	})
}

// composePublisherDialog mounts the picker for one composer state.
func (a *App) composePublisherDialog(st *composeState) {
	if st == nil {
		return
	}
	a.publisherPickerDialog(st.publisherOpen, func() *network.Publisher {
		return a.composePublishPublisher(st)
	}, func(pub network.Publisher) {
		picked := pub
		st.publisher.Set(&picked)
	})
}
