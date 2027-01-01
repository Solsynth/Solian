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

// searchPage renders Solian's Universal Search screen for public posts and
// community realms.
func (a *App) searchPage(wide func() bool) {
	c := ui.Current()
	query := ui.NewSignal("")
	activeTab := ui.NewSignal("posts")
	sortOrder := ui.NewSignal(network.OrderLatest)
	onlyMedia := ui.NewSignal(false)

	posts := ui.NewSignalFunc[[]network.Post](nil, nil)
	realms := ui.NewSignalFunc[[]network.Realm](nil, nil)
	loading := ui.NewSignal(false)
	searched := ui.NewSignal(false)
	errMsg := ui.NewSignal("")

	var cancel context.CancelFunc
	gen := 0
	stop := func() {
		if cancel != nil {
			cancel()
			cancel = nil
		}
	}
	ui.OnCleanup(func() {
		gen++
		stop()
	})

	runSearch := func() {
		q := strings.TrimSpace(query.Peek())
		tab := activeTab.Peek()
		stop()
		gen++
		if q == "" {
			loading.Set(false)
			searched.Set(false)
			errMsg.Set("")
			posts.Set(nil)
			realms.Set(nil)
			return
		}
		curGen := gen
		ctx, cf := context.WithCancel(context.Background())
		cancel = cf
		loading.Set(true)
		searched.Set(true)
		errMsg.Set("")

		if tab == "realms" {
			rs, ok := a.session.source.(RealmSource)
			if !ok {
				loading.Set(false)
				realms.Set(nil)
				return
			}
			go func() {
				page, err := rs.ListPublicRealms(ctx, q, 0, pageSize)
				c.Post(func() {
					if curGen != gen {
						return
					}
					loading.Set(false)
					if err != nil {
						errMsg.Set(err.Error())
						return
					}
					realms.Set(page.Realms)
				})
			}()
			return
		}

		order := sortOrder.Peek()
		media := onlyMedia.Peek()
		go func() {
			page, err := a.session.source.ListPosts(ctx, network.Query{
				QueryString: q,
				Order:       order,
				OnlyMedia:   media,
				Take:        pageSize,
			})
			c.Post(func() {
				if curGen != gen {
					return
				}
				loading.Set(false)
				if err != nil {
					errMsg.Set(err.Error())
					return
				}
				posts.Set(page.Posts)
			})
		}()
	}

	ui.Watch(activeTab.Get, func(tab, prev string) {
		if tab == prev {
			return
		}
		runSearch()
	})
	ui.Watch(sortOrder.Get, func(order, prev network.PostOrder) {
		if order == prev || activeTab.Peek() != "posts" || strings.TrimSpace(query.Peek()) == "" {
			return
		}
		runSearch()
	})
	ui.Watch(onlyMedia.Get, func(media, prev bool) {
		if media == prev || activeTab.Peek() != "posts" || strings.TrimSpace(query.Peek()) == "" {
			return
		}
		runSearch()
	})

	postRows := ui.NewMemoFunc(func() []network.Post { return posts.Get() }, nil)

	page := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Height(s.Fill), s.Background(iui.Base100),
	))
	page.Children(func() {
		a.subPageHeader(locales.NavSearch(), iui.GlyphIcon(icons.MaterialSearch), nil)

		host := ui.Box().Style(s.Of(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Align(s.Center)))
		host.Children(func() {
			feedColumn(func() {
				ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(10), s.PaddingTop(8), s.PaddingBottom(10), s.NoShrink(true))).Children(func() {
					se := iui.SearchField(query, iui.SearchOptions{
						Placeholder: locales.SearchPlaceholder(),
						Label:       locales.NavSearch(),
						ClearLabel:  locales.ClearSearch(),
					})
					se.Style(s.Of(s.Width(s.Fill)))
					if se.Input != nil {
						se.Input.OnSubmit(runSearch)
					}

					iui.SegmentedTabs(activeTab, []iui.Tab{
						{Key: "posts", Label: locales.TabPosts()},
						{Key: "realms", Label: locales.TabRealms()},
					}, iui.TabBoxOptions{Label: locales.NavSearch()})

					// Filter pills for the Posts tab (wrap cleanly on narrow viewports).
					ui.Show(func() bool { return activeTab.Get() == "posts" }, func() {
						ui.Row().Style(s.Of(
							s.Direction(s.Horizontal), s.Width(s.Fill), s.Wrap(true),
							s.Align(s.Center), s.GapX(8), s.GapY(6),
							iui.CollapseMotion,
							s.Enter(s.Collapse(true), s.Opacity(0)),
							s.Exit(s.Collapse(true), s.Opacity(0)),
						)).Children(func() {
							filterChip(locales.SortLatest(), func() bool { return sortOrder.Get() == network.OrderLatest }, func() {
								sortOrder.Set(network.OrderLatest)
							})
							filterChip(locales.SortPopular(), func() bool { return sortOrder.Get() == network.OrderPopular }, func() {
								sortOrder.Set(network.OrderPopular)
							})
							filterChip(locales.OnlyMedia(), onlyMedia.Get, func() {
								onlyMedia.Set(!onlyMedia.Peek())
							})
						})
					})
				})

				// Search results area.
				ui.Box().Style(s.Of(s.Grow(1), s.Width(s.Fill), s.MinHeight(0))).Children(func() {
					ui.Dynamic(func() {
						if loading.Get() {
							iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonFeed, Rows: 4})
							return
						}
						if msg := errMsg.Get(); msg != "" {
							iui.EmptyState(iui.EmptyStateOptions{
								Icon:  iui.GlyphIcon(icons.MaterialWarning),
								Title: locales.SearchFailed(),
								Body:  msg,
								Action: func() {
									iui.ButtonPrimary(locales.Retry(), iui.ButtonOptions{
										Size:    iui.SizeSmall,
										OnClick: runSearch,
									})
								},
							})
							return
						}
						if !searched.Get() {
							iui.EmptyState(iui.EmptyStateOptions{
								Icon:  iui.GlyphIcon(icons.MaterialSearch),
								Title: locales.SearchEmptyTitle(),
								Body:  locales.SearchEmptyBody(),
							})
							return
						}
						if activeTab.Get() == "realms" {
							list := realms.Get()
							if len(list) == 0 {
								iui.EmptyState(iui.EmptyStateOptions{
									Icon:  iui.GlyphIcon(icons.MaterialSearch),
									Title: locales.SearchNoResults(),
								})
								return
							}
							sv := iui.ScrollView(iui.ScrollOptions{Extent: 24, Color: iui.Base100}, func() {
								ui.Column().Style(s.Of(
									s.Width(s.Fill), s.Gap(10), s.Padding(4, 0, 24, 0),
									iui.ContentMotion, s.Enter(s.Opacity(0), s.Y(6)),
								)).Children(func() {
									for _, r := range list {
										a.realmCard(r)
									}
								})
							})
							sv.Style(s.Of(s.Grow(1), s.MinHeight(0)))
							return
						}
						if len(posts.Get()) == 0 {
							iui.EmptyState(iui.EmptyStateOptions{
								Icon:  iui.GlyphIcon(icons.MaterialSearch),
								Title: locales.SearchNoResults(),
							})
							return
						}
						list := ui.List(postRows, func(p network.Post) string { return p.ID }, func(p network.Post, _ ui.ListRow) {
							a.postCard(p)
						}).Label(locales.NavSearch()).Style(s.Of(
							s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0), s.Gap(12), s.Padding(4, 0, 24, 0),
						))
						list.Element.Scrollbars(false)
						fade := iui.FadeEdges(list.Element, iui.FadeEdgesOptions{Extent: 28, Color: iui.Base100})
						fade.Style(s.Of(s.MinHeight(0)))
					})
				})
			})
		})
	})
}

func filterChip(label string, active func() bool, onClick func()) {
	btn := ui.ButtonBase().Label(label).Style(s.Of(
		s.Height(30), s.Padding(0, 12), s.Radius(iui.RadiusCapsule),
		s.Align(s.Center), s.Justify(s.Center),
		s.Font(iui.FontSans), s.FontSize(12.5), s.FontWeight(s.Semibold),
		s.Background(iui.CardBg), s.TextColor(iui.Dim),
		s.Hover(s.Background(iui.PillBg), s.TextColor(iui.BaseContent)),
		s.When(active, s.Background(iui.RailActiveBg), s.TextColor(iui.RailActiveInk)),
		headerMotion,
	))
	btn.OnClick(onClick)
	btn.Children(func() { ui.Text(label) })
}
