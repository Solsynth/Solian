package app

import (
	"context"
	"strings"

	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf/blueprints/iui"
	s "src.solsynth.dev/islandui/iuf/style"
	"src.solsynth.dev/islandui/iuf/ui"
	"src.solsynth.dev/islandui/iuf/ui/netimage"
)

// RealmSource optionally lists public community realms and fetches a single
// realm by slug.
type RealmSource interface {
	ListPublicRealms(ctx context.Context, query string, offset, take int) (network.RealmPage, error)
	GetRealm(ctx context.Context, slug string) (network.Realm, error)
}

// RealmDetailSource optionally supplies boost status, labels, and members for
// a realm detail view.
type RealmDetailSource interface {
	GetRealmBoostStatus(ctx context.Context, slug string) (network.RealmBoostStatus, error)
	ListRealmLabels(ctx context.Context, slug string) ([]network.RealmLabel, error)
	ListRealmMembers(ctx context.Context, slug string, offset, take int) ([]network.RealmMember, error)
}

// realmsPage renders Solian's RealmListScreen with a toggle between 16:7 banner
// cards (RealmListTile) and compact list rows (RealmTile).
func (a *App) realmsPage(wide func() bool) {
	c := ui.Current()
	realms := ui.NewSignalFunc[[]network.Realm](nil, nil)
	rs, hasRealmSource := a.source.(RealmSource)
	loading := ui.NewSignal(hasRealmSource)
	errMsg := ui.NewSignal("")
	cardMode := ui.NewSignal(true)

	ctx, cancel := context.WithCancel(context.Background())
	ui.OnCleanup(cancel)

	if hasRealmSource {
		go func() {
			page, err := rs.ListPublicRealms(ctx, "", 0, 50)
			c.Post(func() {
				loading.Set(false)
				if err != nil {
					errMsg.Set(err.Error())
					return
				}
				realms.Set(page.Realms)
			})
		}()
	}

	page := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Height(s.Fill), s.Background(iui.Base100),
	))
	page.Children(func() {
		a.subPageHeader(locales.CommunityRealms(), iui.UsersIcon, func() {
			ui.Dynamic(func() {
				if cardMode.Get() {
					headerIcon(locales.RealmSwitchToListView(), iui.MenuIcon, func() {
						cardMode.Set(false)
					})
				} else {
					headerIcon(locales.RealmSwitchToCardView(), iui.GridIcon, func() {
						cardMode.Set(true)
					})
				}
			})
			headerIcon(locales.NavSearch(), iui.SearchIcon, a.openSearch)
		})

		host := ui.Box().Style(s.Of(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Align(s.Center)))
		host.Children(func() {
			feedColumn(func() {
				sv := iui.ScrollView(iui.ScrollOptions{Extent: 28, Color: iui.Base100}, func() {
					ui.Dynamic(func() {
						if loading.Get() {
							iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonFeed, Rows: 4})
							return
						}
						if msg := errMsg.Get(); msg != "" {
							iui.EmptyState(iui.EmptyStateOptions{
								Icon:  iui.WarningIcon,
								Title: locales.FailedRealms(),
								Body:  msg,
							})
							return
						}
						list := realms.Get()
						if len(list) == 0 {
							iui.EmptyState(iui.EmptyStateOptions{
								Icon:  iui.UsersIcon,
								Title: locales.NoRealms(),
							})
							return
						}
						isCards := cardMode.Get()
						gap := float32(8)
						if isCards {
							gap = 12
						}
						ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(gap), s.Padding(4, 0, 24, 0))).Children(func() {
							for _, r := range list {
								if isCards {
									a.realmListCard(r)
								} else {
									a.realmTile(r, iui.CardBg)
								}
							}
						})
					})
				})
				sv.Style(s.Of(s.Grow(1), s.MinHeight(0)))
			})
		})
	})
}

// realmListCard matches Solian's RealmListTile: 16:7 banner with an overlapping
// 48px circular avatar, title, boost badge, and 2-line description.
func (a *App) realmListCard(r network.Realm) {
	name := r.DisplayName()
	card := ui.ButtonBase().Label(name).Style(s.Of(
		s.Direction(s.Vertical), s.Align(s.Stretch), s.Width(s.Fill),
		s.Radius(iui.RadiusCard), s.Background(iui.CardBg), s.Overflow(s.Clip),
		s.Hover(s.Background(iui.CardBgHover)),
		s.Pressed(s.Background(iui.PillBg)),
		cardMotion,
	))
	card.OnClick(func() { a.openRealm(r) })
	card.Children(func() {
		bannerWrap := ui.Box().Style(s.Of(
			s.Width(s.Fill), s.Height(156), s.Background(iui.Base300),
		))
		bannerWrap.Children(func() {
			if bgURL := network.RealmBackgroundURL(a.server, &r); bgURL != "" {
				img := netimage.Image(bgURL, netimage.Options{
					Placeholder: iui.Base300,
					Fit:         ui.Cover,
					MaxSide:     1200,
				})
				img.Style(s.Of(s.Width(s.Fill), s.Height(s.Fill)))
			}
			avatar := ui.Box().Style(s.Of(
				s.Position(s.Absolute), s.Left(18), s.Bottom(-24),
				s.Width(48), s.Height(48), s.Radius(24),
				s.BorderWidth(3), s.BorderColor(iui.CardBg),
				s.Overflow(s.Clip), s.Background(iui.CardBg),
			))
			avatar.Children(func() {
				remoteAvatar(name, network.RealmPictureURL(a.server, &r), iui.AvatarOptions{Size: iui.AvatarLg})
			})
		})

		ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(32, 20, 14, 20), s.Gap(4))).Children(func() {
			ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8))).Children(func() {
				ui.Text(name).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(16), s.FontWeight(s.Bold),
					s.TextColor(iui.BaseContent), s.SingleLine(true),
				))
				if r.BoostLevel > 0 {
					ui.Box().Style(s.Of(
						s.Padding(2, 8), s.Radius(iui.RadiusCapsule), s.Background(iui.RailActiveBg),
					)).Children(func() {
						ui.Text(locales.RealmBoostLevel(r.BoostLevel)).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(11), s.FontWeight(s.Semibold), s.TextColor(iui.RailActiveInk),
						))
					})
				}
			})
			if desc := strings.TrimSpace(r.Description); desc != "" {
				ui.Text(desc).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(13), s.LineHeight(1.4),
					s.TextColor(iui.Dim), s.MaxLines(2),
				))
			} else if r.Slug != "" {
				ui.Text("#" + r.Slug).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Faint),
				))
			}
		})
	})
}

// realmTile matches Solian's compact RealmTile row.
func (a *App) realmTile(r network.Realm, bg s.Color) {
	name := r.DisplayName()
	row := ui.ButtonBase().Label(name).Style(s.Of(
		s.Direction(s.Horizontal), s.Width(s.Fill), s.Padding(12, 16), s.Gap(12),
		s.Align(s.Center), s.Radius(iui.RadiusCard), s.Background(bg),
		s.Hover(s.Background(iui.CardBgHover)),
		s.Pressed(s.Background(iui.PillBg)),
		cardMotion,
	))
	row.OnClick(func() { a.openRealm(r) })
	row.Children(func() {
		ui.Box().Style(s.Of(s.Width(40), s.Height(40), s.Radius(20), s.Overflow(s.Clip), s.NoShrink(true))).Children(func() {
			remoteAvatar(name, network.RealmPictureURL(a.server, &r), iui.AvatarOptions{Size: iui.AvatarLg})
		})
		ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
			ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6))).Children(func() {
				ui.Text(name).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(14.5), s.FontWeight(s.Semibold),
					s.TextColor(iui.BaseContent), s.SingleLine(true),
				))
				if r.BoostLevel > 0 {
					ui.Box().Style(s.Of(
						s.Padding(1, 7), s.Radius(iui.RadiusCapsule), s.Background(iui.RailActiveBg),
					)).Children(func() {
						ui.Text(locales.RealmBoostLevel(r.BoostLevel)).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(11), s.FontWeight(s.Semibold), s.TextColor(iui.RailActiveInk),
						))
					})
				}
			})
			if desc := strings.TrimSpace(r.Description); desc != "" {
				ui.Text(desc).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.Dim), s.SingleLine(true),
				))
			} else if r.Slug != "" {
				ui.Text("#" + r.Slug).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Faint),
				))
			}
		})
		iui.ChevronRightIcon.Element(18).Style(s.Of(s.Width(18), s.Height(18), s.TextColor(iui.Faint), s.NoShrink(true)))
	})
}

// realmCard keeps compatibility with Universal Search's realm results.
func (a *App) realmCard(r network.Realm) {
	a.realmTile(r, iui.CardBg)
}

// realmDetailPage matches Solian's RealmDetailScreen: a 3:2 split layout on
// wide screens (pinned + regular posts on the left; overview, boost status,
// labels, and members on the right), and stacked on narrow screens.
func (a *App) realmDetailPage(initial network.Realm, wide func() bool) {
	c := ui.Current()
	realmSig := ui.NewSignal(initial)
	pinnedPosts := ui.NewSignalFunc[[]network.Post](nil, nil)
	posts := ui.NewSignalFunc[[]network.Post](nil, nil)
	boostSig := ui.NewSignalFunc[*network.RealmBoostStatus](nil, nil)
	labelsSig := ui.NewSignalFunc[[]network.RealmLabel](nil, nil)
	membersSig := ui.NewSignalFunc[[]network.RealmMember](nil, nil)
	loading := ui.NewSignal(true)
	errMsg := ui.NewSignal("")

	ctx, cancel := context.WithCancel(context.Background())
	ui.OnCleanup(cancel)

	if rs, ok := a.source.(RealmSource); ok && initial.Slug != "" {
		go func() {
			if full, err := rs.GetRealm(ctx, initial.Slug); err == nil && full.Slug != "" {
				c.Post(func() { realmSig.Set(full) })
			}
		}()
	}
	if ds, ok := a.source.(RealmDetailSource); ok && initial.Slug != "" {
		go func() {
			if st, err := ds.GetRealmBoostStatus(ctx, initial.Slug); err == nil {
				c.Post(func() { boostSig.Set(&st) })
			}
		}()
		go func() {
			if lbs, err := ds.ListRealmLabels(ctx, initial.Slug); err == nil {
				c.Post(func() { labelsSig.Set(lbs) })
			}
		}()
		go func() {
			if mems, err := ds.ListRealmMembers(ctx, initial.Slug, 0, 12); err == nil {
				c.Post(func() { membersSig.Set(mems) })
			}
		}()
	}
	pinnedTrue := true
	go func() {
		if page, err := a.source.ListPosts(ctx, network.Query{
			Realm:  initial.Slug,
			Pinned: &pinnedTrue,
			Order:  network.OrderLatest,
			Take:   5,
		}); err == nil {
			c.Post(func() { pinnedPosts.Set(page.Posts) })
		}
	}()
	go func() {
		page, err := a.source.ListPosts(ctx, network.Query{
			Realm: initial.Slug,
			Order: network.OrderLatest,
			Take:  pageSize,
		})
		c.Post(func() {
			loading.Set(false)
			if err != nil {
				errMsg.Set(err.Error())
				return
			}
			posts.Set(page.Posts)
		})
	}()

	page := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Height(s.Fill), s.Background(iui.Base100),
	))
	page.Children(func() {
		link := network.RealmWebURL(initial)
		a.subPageHeader(initial.DisplayName(), iui.UsersIcon, func() {
			headerIcon(locales.CopyLink(), iui.CopyIcon, func() {
				ui.Current().WriteClipboard(link)
				showSnackbar(ui.Current(), locales.LinkCopied())
			})
			headerIcon(locales.OpenInBrowser(), iui.ExternalIcon, func() {
				ui.Current().OpenURL(link)
			})
		})

		postsColumn := func() {
			ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(12))).Children(func() {
				ui.Dynamic(func() {
					pinned := pinnedPosts.Get()
					if len(pinned) == 0 {
						return
					}
					ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(8))).Children(func() {
						ui.Text(locales.RealmPinnedPosts()).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(13.5), s.FontWeight(s.Semibold),
							s.TextColor(iui.Primary), s.Padding(0, 4),
						))
						for _, p := range pinned {
							a.postCard(p)
						}
					})
				})

				ui.Text(locales.RealmPosts()).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(14), s.FontWeight(s.Semibold),
					s.TextColor(iui.BaseContent), s.Padding(4, 4, 0, 4),
				))

				ui.Dynamic(func() {
					if loading.Get() {
						iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonFeed, Rows: 3})
						return
					}
					if msg := errMsg.Get(); msg != "" {
						iui.EmptyState(iui.EmptyStateOptions{
							Icon:  iui.WarningIcon,
							Title: locales.FailedPosts(),
							Body:  msg,
						})
						return
					}
					list := posts.Get()
					if len(list) == 0 {
						iui.EmptyState(iui.EmptyStateOptions{
							Icon:  iui.SunIcon,
							Title: locales.NoPostsHere(),
						})
						return
					}
					ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(12))).Children(func() {
						for _, p := range list {
							a.postCard(p)
						}
					})
				})
			})
		}

		sidebarColumn := func() {
			ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(12))).Children(func() {
				// Realm overview card (RealmBasisCard).
				ui.Dynamic(func() {
					r := realmSig.Get()
					card := ui.Column().Style(s.Of(
						s.Width(s.Fill), s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
						s.Overflow(s.Clip),
					))
					card.Children(func() {
						if bgURL := network.RealmBackgroundURL(a.server, &r); bgURL != "" {
							img := netimage.Image(bgURL, netimage.Options{
								Placeholder: iui.Base300,
								Fit:         ui.Cover,
								MaxSide:     1200,
							})
							img.Style(s.Of(s.Width(s.Fill), s.Height(140)))
						}
						ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(16), s.Gap(10))).Children(func() {
							ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(12))).Children(func() {
								ui.Box().Style(s.Of(s.Width(48), s.Height(48), s.Radius(24), s.Overflow(s.Clip), s.NoShrink(true))).Children(func() {
									remoteAvatar(r.DisplayName(), network.RealmPictureURL(a.server, &r), iui.AvatarOptions{Size: iui.AvatarLg})
								})
								ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(4))).Children(func() {
									ui.Text(r.DisplayName()).Style(s.Of(
										s.Font(iui.FontSans), s.FontSize(18), s.FontWeight(s.Bold),
										s.TextColor(iui.BaseContent), s.SingleLine(true),
									))
									ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6))).Children(func() {
										if r.IsCommunity {
											ui.Box().Style(s.Of(
												s.Padding(2, 8), s.Radius(iui.RadiusCapsule), s.Background(iui.PillBg),
											)).Children(func() {
												ui.Text(locales.RealmBadgeCommunity()).Style(s.Of(
													s.Font(iui.FontSans), s.FontSize(11.5), s.TextColor(iui.Dim),
												))
											})
										}
										if r.BoostLevel > 0 {
											ui.Box().Style(s.Of(
												s.Padding(2, 8), s.Radius(iui.RadiusCapsule), s.Background(iui.RailActiveBg),
											)).Children(func() {
												ui.Text(locales.RealmBoostLevel(r.BoostLevel)).Style(s.Of(
													s.Font(iui.FontSans), s.FontSize(11.5), s.FontWeight(s.Semibold), s.TextColor(iui.RailActiveInk),
												))
											})
										}
									})
								})
							})
							if desc := strings.TrimSpace(r.Description); desc != "" {
								ui.Text(desc).Style(s.Of(
									s.Font(iui.FontSans), s.FontSize(14), s.LineHeight(1.45),
									s.TextColor(iui.Dim),
								))
							}
						})
					})
				})

				// Boost status card (RealmBoostCard).
				ui.Dynamic(func() {
					st := boostSig.Get()
					level := realmSig.Get().BoostLevel
					if st != nil {
						level = st.BoostLevel
					}
					if level <= 0 && st == nil {
						return
					}
					ui.Column().Style(s.Of(
						s.Width(s.Fill), s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
						s.Padding(14, 16), s.Gap(6),
					)).Children(func() {
						ui.Text(locales.RealmBoostTitle()).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(14), s.FontWeight(s.Bold), s.TextColor(iui.BaseContent),
						))
						ui.Text(locales.RealmBoostLevel(level)).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(iui.Primary),
						))
					})
				})

				// Realm labels card.
				ui.Dynamic(func() {
					labels := labelsSig.Get()
					if len(labels) == 0 {
						return
					}
					ui.Column().Style(s.Of(
						s.Width(s.Fill), s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
						s.Padding(14, 16), s.Gap(8),
					)).Children(func() {
						ui.Text(locales.RealmLabelsTitle()).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(14), s.FontWeight(s.Bold), s.TextColor(iui.BaseContent),
						))
						ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Wrap(true), s.Gap(6))).Children(func() {
							for _, lb := range labels {
								ui.Box().Style(s.Of(
									s.Padding(3, 10), s.Radius(iui.RadiusCapsule), s.Background(iui.PillBg),
								)).Children(func() {
									ui.Text(lb.Name).Style(s.Of(
										s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.BaseContent),
									))
								})
							}
						})
					})
				})

				// Realm members card.
				ui.Dynamic(func() {
					members := membersSig.Get()
					if len(members) == 0 {
						return
					}
					ui.Column().Style(s.Of(
						s.Width(s.Fill), s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
						s.Padding(14, 16), s.Gap(8),
					)).Children(func() {
						ui.Text(locales.RealmMembersTitle()).Style(s.Of(
							s.Font(iui.FontSans), s.FontSize(14), s.FontWeight(s.Bold), s.TextColor(iui.BaseContent),
						))
						ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(6))).Children(func() {
							for _, m := range members {
								mName := m.DisplayName()
								ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(10))).Children(func() {
									iui.UserAvatar(mName, nil, iui.AvatarOptions{Size: iui.AvatarSm})
									ui.Text(mName).Style(s.Of(
										s.Font(iui.FontSans), s.FontSize(13.5), s.TextColor(iui.BaseContent), s.SingleLine(true),
									))
								})
							}
						})
					})
				})
			})
		}

		host := ui.Box().Style(s.Of(s.Grow(1), s.Width(s.Fill), s.MinHeight(0)))
		host.Children(func() {
			sv := iui.ScrollView(iui.ScrollOptions{Extent: 28, Color: iui.Base100}, func() {
				ui.Dynamic(func() {
					if wide() {
						// Wide 3:2 split layout matching Solian's RealmDetailScreen.
						ui.Box().Style(s.Of(s.Width(s.Fill), s.Align(s.Center), s.Padding(4, 16, 32, 16))).Children(func() {
							ui.Row().Style(s.Of(
								s.Direction(s.Horizontal), s.Width(s.Fill), s.MaxWidth(1200),
								s.Align(s.Start), s.Gap(16),
							)).Children(func() {
								ui.Box().Style(s.Of(s.Grow(3), s.Basis(0), s.MinWidth(0))).Children(postsColumn)
								ui.Box().Style(s.Of(s.Grow(2), s.Basis(0), s.MinWidth(0))).Children(sidebarColumn)
							})
						})
						return
					}
					ui.Box().Style(s.Of(s.Width(s.Fill), s.Align(s.Center), s.Padding(4, 12, 32, 12))).Children(func() {
						ui.Column().Style(s.Of(s.Width(s.Fill), s.MaxWidth(feedColumnMaxWidth), s.Gap(12))).Children(func() {
							sidebarColumn()
							postsColumn()
						})
					})
				})
			})
			sv.Style(s.Of(s.Grow(1), s.MinHeight(0)))
		})
	})
}
