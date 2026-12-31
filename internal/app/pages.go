package app

import (
	"context"
	"slices"
	"strings"

	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf/blueprints/iui"
	s "src.solsynth.dev/islandui/iuf/style"
	"src.solsynth.dev/islandui/iuf/ui"
	"src.solsynth.dev/islandui/iuf/ui/netimage"
)

type routeKind uint8

const (
	routeExplore routeKind = iota
	routePostDetail
	routeCategories
	routeTaxonomyDetail
	routeShuffle
	routePublisher
	routeSearch
	routeRealms
	routeRealmDetail
	routeAccount
	routeSettings
	routeAbout
	routeDashboard
	routeWallet
	routeTransactionDetail
	routeChat
	routeNotifications
	routeComposeArticle
	routeComposePost
	routeAccountHub
	routeLogin
	routeCreateAccount
	routeCalendar
	routeCalendarEvent
)

type route struct {
	kind       routeKind
	post       network.Post
	slug       string
	title      string
	isCategory bool
	publisher  *network.Publisher
	realm      network.Realm
	tx         network.Transaction
	eventID    string
}

func (r route) key() string {
	switch r.kind {
	case routePostDetail:
		return "post:" + r.post.ID
	case routeCategories:
		return "categories"
	case routeTaxonomyDetail:
		if r.isCategory {
			return "cat:" + r.slug
		}
		return "tag:" + r.slug
	case routeShuffle:
		return "shuffle"
	case routePublisher:
		if r.publisher != nil {
			return "pub:" + r.publisher.Name
		}
		return "pub:" + r.slug
	case routeSearch:
		return "search"
	case routeRealms:
		return "realms"
	case routeRealmDetail:
		return "realm:" + r.realm.Slug
	case routeAccount:
		return "account:" + r.slug
	case routeSettings:
		return "settings"
	case routeAbout:
		return "about"
	case routeDashboard:
		return "dashboard"
	case routeWallet:
		return "wallet"
	case routeTransactionDetail:
		return "tx:" + r.tx.ID
	case routeChat:
		return "chat"
	case routeNotifications:
		return "notifications"
	case routeComposeArticle:
		return "compose-article"
	case routeComposePost:
		return "compose-post"
	case routeAccountHub:
		return "account-hub"
	case routeLogin:
		return "login"
	case routeCreateAccount:
		return "create-account"
	case routeCalendar:
		return "calendar:" + routeCalendarName(r.slug)
	case routeCalendarEvent:
		return "calendar-event:" + r.slug + ":" + r.eventID
	default:
		return "explore"
	}
}

func routeCalendarName(name string) string {
	name = strings.TrimPrefix(strings.TrimSpace(name), "@")
	if name == "" {
		return "me"
	}
	return name
}

// subPageHeader draws a consistent Solian floating/pinned top bar with a back
// button when the route stack can pop, the drawer's hamburger on narrow
// screens otherwise, title, and optional trailing action for subpages.
func (a *App) subPageHeader(title string, icon iui.Icon, trailing func()) {
	canPop := func() bool { return len(a.routes.Get()) > 1 }
	bar := ui.Row().Style(s.Of(
		s.Direction(s.Horizontal), s.Width(s.Fill), s.Height(iui.HeaderHeight),
		s.NoShrink(true), s.Padding(12, 16, 4, 16),
		s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8),
	))
	bar.Children(func() {
		left := ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.MinWidth(0), s.Grow(1),
			s.Padding(0, 12, 0, 12),
		))
		left.Children(func() {
			ui.Show(canPop, func() {
				headerIcon(locales.Back(), iui.ArrowBackIcon, a.popRoute)
			})
			ui.Show(func() bool {
				return !canPop() && ui.Current().Size().Get().Width < wideBreakpoint
			}, func() {
				headerIcon(locales.OpenNavigation(), iui.MenuIcon, a.toggleMenu)
			})
			if icon != (iui.Icon{}) {
				icon.Element(19).Style(s.Of(s.Width(19), s.Height(19), s.NoShrink(true), s.TextColor(iui.BaseContent)))
			}
			ui.Text(title).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(16), s.FontWeight(s.Semibold),
				s.TextColor(iui.BaseContent), s.SingleLine(true),
			))
		})
		if trailing != nil {
			ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4), s.NoShrink(true),
			)).Children(trailing)
		}
	})
}

// detailPaneView is Solian's wide-screen floating detail card beside the
// Explore feed (_DetailPaneCard in explore.dart).
func (a *App) detailPaneView(p network.Post) {
	outer := ui.Box().Style(s.Of(
		s.Width(s.Fill), s.Height(s.Fill),
		s.Padding(12, 12, 12, 0),
		paneCardMotion, s.Enter(s.Opacity(0)),
	))
	outer.Children(func() {
		card := ui.Column().Style(s.Of(
			s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0),
			s.Radius(iui.RadiusCard), s.Background(iui.CardBg), s.Overflow(s.Clip),
		))
		card.Children(func() {
			// Pane header: title + open-in-full-page + close.
			head := ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Width(s.Fill), s.Height(52), s.NoShrink(true),
				s.Padding(0, 12, 0, 16), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8),
			))
			head.Children(func() {
				ui.Text(locales.PostDetails()).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(15), s.FontWeight(s.Semibold),
					s.TextColor(iui.BaseContent), s.NoWrap(true),
				))
				ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(2))).Children(func() {
					headerIcon(locales.OpenInNewPage(), iui.ExternalIcon, func() {
						a.panePost.Set(nil)
						a.openPost(p, true)
					})
					headerIcon(locales.Close(), iui.CloseIcon, func() {
						a.panePost.Set(nil)
					})
				})
			})
			a.postDetailBody(p, true)
		})
	})
}

// postDetailPage renders the full-page Post Detail screen.
func (a *App) postDetailPage(p network.Post, wide func() bool) {
	page := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Height(s.Fill), s.Background(iui.Base100),
	))
	page.Children(func() {
		link := network.PostWebURL(p)
		a.subPageHeader(locales.PostDetails(), iui.Icon{}, func() {
			headerIcon(locales.CopyLink(), iui.CopyIcon, func() {
				ui.Current().WriteClipboard(link)
				showSnackbar(ui.Current(), locales.LinkCopied())
			})
			headerIcon(locales.OpenInBrowser(), iui.ExternalIcon, func() {
				ui.Current().OpenURL(link)
			})
		})
		host := ui.Box().Style(s.Of(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Align(s.Center)))
		host.Children(func() {
			feedColumn(func() {
				a.postDetailBody(p, false)
			})
		})
	})
}

// postDetailBody renders the post content and its replies list, shared by both
// the wide side pane and the full-page Post Detail screen.
func (a *App) postDetailBody(initial network.Post, embedded bool) {
	c := ui.Current()
	postSig := ui.NewSignalFunc(initial, nil)
	replies := ui.NewSignalFunc[[]network.Post](nil, nil)
	ds, hasDetailSource := a.source.(PostDetailSource)
	loadingReplies := ui.NewSignal(hasDetailSource)
	repliesErr := ui.NewSignal("")

	ctx, cancel := context.WithCancel(context.Background())
	ui.OnCleanup(cancel)

	if hasDetailSource {
		go func() {
			if full, err := ds.GetPost(ctx, initial.ID); err == nil && full.ID != "" {
				c.Post(func() { postSig.Set(full) })
			}
		}()
		go func() {
			page, err := ds.ListPostReplies(ctx, initial.ID, 0, pageSize)
			c.Post(func() {
				loadingReplies.Set(false)
				if err != nil {
					repliesErr.Set(err.Error())
					return
				}
				replies.Set(page.Posts)
			})
		}()
	}

	sv := iui.ScrollView(iui.ScrollOptions{
		Extent: 24,
		Color: func() s.Color {
			if embedded {
				return iui.CardBg
			}
			return iui.Base100
		}(),
	}, func() {
		col := ui.Column().Style(s.Of(
			s.Width(s.Fill), s.Gap(12),
			s.Padding(4, func() float32 {
				if embedded {
					return 14
				}
				return 0
			}(), 32, func() float32 {
				if embedded {
					return 14
				}
				return 0
			}()),
		))
		col.Children(func() {
			ui.Dynamic(func() {
				p := postSig.Get()
				a.postDetailCard(p, c.Now(), embedded)
			})

			// Replies section header.
			ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center),
				s.Gap(6), s.Padding(6, 4, 2, 4),
			)).Children(func() {
				iui.ReplyIcon.Element(16).Style(s.Of(s.Width(16), s.Height(16), s.TextColor(iui.Dim)))
				ui.Dynamic(func() {
					n := postSig.Get().RepliesCount
					if r := replies.Get(); len(r) > n {
						n = len(r)
					}
					ui.Text(locales.Replies(n)).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(14), s.FontWeight(s.Semibold),
						s.TextColor(iui.BaseContent),
					))
				})
			})

			ui.Dynamic(func() {
				if loadingReplies.Get() {
					ui.Text(locales.LoadingReplies()).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(13), s.TextColor(iui.Faint), s.Padding(8, 4),
					))
					return
				}
				if msg := repliesErr.Get(); msg != "" {
					ui.Text(locales.FailedReplies(msg)).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(13), s.TextColor(iui.Error), s.Padding(8, 4),
					))
					return
				}
				list := replies.Get()
				if len(list) == 0 {
					ui.Text(locales.NoReplies()).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(13), s.TextColor(iui.Faint), s.Padding(8, 4),
					))
					return
				}
				ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(10))).Children(func() {
					for _, rep := range list {
						a.postCardWithBg(rep, func() s.Color {
							if embedded {
								return iui.Base100
							}
							return iui.CardBg
						}())
					}
				})
			})
		})
	})
	sv.Style(s.Of(s.Grow(1), s.MinHeight(0)))
}

// categoriesPage renders Solian's PostCategoriesListScreen (Categories & Tags).
func (a *App) categoriesPage(wide func() bool) {
	c := ui.Current()
	activeTab := ui.NewSignal("categories")
	cats := ui.NewSignalFunc[[]network.Category](nil, nil)
	tags := ui.NewSignalFunc[[]network.Tag](nil, nil)
	ts, hasTaxonomySource := a.source.(TaxonomySource)
	loading := ui.NewSignal(hasTaxonomySource)
	errMsg := ui.NewSignal("")

	ctx, cancel := context.WithCancel(context.Background())
	ui.OnCleanup(cancel)

	if hasTaxonomySource {
		go func() {
			cp, cerr := ts.ListCategories(ctx, 0, 50)
			tp, terr := ts.ListTags(ctx, 0, 50)
			c.Post(func() {
				loading.Set(false)
				if cerr != nil && terr != nil {
					errMsg.Set(cerr.Error())
					return
				}
				cats.Set(cp.Categories)
				tags.Set(tp.Tags)
			})
		}()
	}

	page := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Height(s.Fill), s.Background(iui.Base100),
	))
	page.Children(func() {
		a.subPageHeader(locales.CategoriesAndTags(), iui.CategoryIcon, nil)

		// Centered tab strip + list (maxWidth 640 matching Solian).
		host := ui.Box().Style(s.Of(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Align(s.Center)))
		host.Children(func() {
			col := ui.Column().Style(s.Of(
				s.Width(s.Fill), s.MaxWidth(640), s.Height(s.Fill), s.MinHeight(0),
				s.PaddingX(12), s.Gap(12),
			))
			col.Children(func() {
				iui.SegmentedTabs(activeTab, []iui.Tab{
					{Key: "categories", Label: locales.TabCategories()},
					{Key: "tags", Label: locales.TabTags()},
				}, iui.TabBoxOptions{Label: locales.CategoriesAndTags()})

				sv := iui.ScrollView(iui.ScrollOptions{Extent: 24, Color: iui.Base100}, func() {
					ui.Dynamic(func() {
						if loading.Get() {
							iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonFeed, Rows: 4})
							return
						}
						if msg := errMsg.Get(); msg != "" {
							iui.EmptyState(iui.EmptyStateOptions{
								Icon:  iui.WarningIcon,
								Title: locales.FailedTaxonomy(),
								Body:  msg,
							})
							return
						}
						if activeTab.Get() == "categories" {
							list := cats.Get()
							if len(list) == 0 {
								iui.EmptyState(iui.EmptyStateOptions{
									Icon:  iui.CategoryIcon,
									Title: locales.NoCategories(),
								})
								return
							}
							ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(8), s.PaddingBottom(24))).Children(func() {
								for _, item := range list {
									cat := item
									title := strings.TrimSpace(cat.Name)
									if title == "" {
										title = cat.Slug
									}
									a.taxonomyRow(title, cat.Usage, iui.CategoryIcon, func() {
										a.openCategory(cat)
									})
								}
							})
							return
						}
						list := tags.Get()
						if len(list) == 0 {
							iui.EmptyState(iui.EmptyStateOptions{
								Icon:  iui.TagIcon,
								Title: locales.NoTags(),
							})
							return
						}
						ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(8), s.PaddingBottom(24))).Children(func() {
							for _, item := range list {
								tag := item
								title := strings.TrimSpace(tag.Name)
								if title == "" {
									title = "#" + tag.Slug
								} else if !strings.HasPrefix(title, "#") {
									title = "#" + title
								}
								a.taxonomyRow(title, tag.Usage, iui.TagIcon, func() {
									a.openTag(tag)
								})
							}
						})
					})
				})
				sv.Style(s.Of(s.Grow(1), s.MinHeight(0)))
			})
		})
	})
}

func (a *App) taxonomyRow(title string, usage int, icon iui.Icon, onClick func()) {
	row := ui.ButtonBase().Label(title).Style(s.Of(
		s.Direction(s.Horizontal), s.Width(s.Fill), s.Padding(12, 16), s.Gap(12),
		s.Align(s.Center), s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
		s.Hover(s.Background(iui.CardBgHover)),
		s.Pressed(s.Background(iui.PillBg)),
		cardMotion,
	))
	row.OnClick(onClick)
	row.Children(func() {
		icon.Element(20).Style(s.Of(s.Width(20), s.Height(20), s.TextColor(iui.Primary), s.NoShrink(true)))
		ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
			ui.Text(title).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(14.5), s.FontWeight(s.Semibold),
				s.TextColor(iui.BaseContent), s.SingleLine(true),
			))
			if usage > 0 {
				ui.Text(locales.PostCount(usage)).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Faint),
				))
			}
		})
		iui.ChevronRightIcon.Element(18).Style(s.Of(s.Width(18), s.Height(18), s.TextColor(iui.Faint), s.NoShrink(true)))
	})
}

// filteredFeedPage renders Category Detail, Tag Detail, or Post Shuffle.
func (a *App) filteredFeedPage(title string, icon iui.Icon, base network.Query, wide func() bool) {
	c := ui.Current()
	posts := ui.NewSignalFunc[[]network.Post](nil, nil)
	loading := ui.NewSignal(true)
	loadingMore := ui.NewSignal(false)
	hasMore := ui.NewSignal(false)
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

	load := func(offset int, appendMode bool) {
		if !appendMode {
			stop()
			gen++
			loading.Set(true)
			errMsg.Set("")
		} else {
			if loadingMore.Peek() || !hasMore.Peek() || base.Shuffle {
				return
			}
			loadingMore.Set(true)
		}
		curGen := gen
		ctx, cf := context.WithCancel(context.Background())
		cancel = cf
		q := base
		q.Offset = offset
		if q.Take <= 0 {
			q.Take = pageSize
		}
		go func() {
			page, err := a.source.ListPosts(ctx, q)
			c.Post(func() {
				if curGen != gen {
					return
				}
				loading.Set(false)
				loadingMore.Set(false)
				if err != nil {
					if !appendMode {
						errMsg.Set(err.Error())
					}
					return
				}
				if appendMode {
					existing := posts.Peek()
					seen := make(map[string]struct{}, len(existing))
					for _, p := range existing {
						seen[p.ID] = struct{}{}
					}
					next := slices.Clone(existing)
					for _, p := range page.Posts {
						if _, ok := seen[p.ID]; ok {
							continue
						}
						seen[p.ID] = struct{}{}
						next = append(next, p)
					}
					posts.Set(next)
				} else {
					posts.Set(page.Posts)
				}
				hasMore.Set(!base.Shuffle && pageHasMore(page, offset, q.Take))
			})
		}()
	}

	load(0, false)

	rows := ui.NewMemoFunc(func() []network.Post { return posts.Get() }, nil)

	page := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Height(s.Fill), s.Background(iui.Base100),
	))
	page.Children(func() {
		a.subPageHeader(title, icon, func() {
			if base.Shuffle {
				iui.PillButton(locales.ShuffleAgain(), iui.ShuffleIcon, iui.ButtonOptions{
					OnClick: func() { load(0, false) },
				})
			} else {
				headerIcon(locales.Refresh(), iui.RefreshIcon, func() { load(0, false) })
			}
		})

		host := ui.Box().Style(s.Of(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Align(s.Center)))
		host.Children(func() {
			feedColumn(func() {
				ui.Dynamic(func() {
					if loading.Get() {
						iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonFeed, Rows: 4})
						return
					}
					if msg := errMsg.Get(); msg != "" {
						iui.EmptyState(iui.EmptyStateOptions{
							Icon:  iui.WarningIcon,
							Title: locales.FailedPosts(),
							Body:  msg,
							Action: func() {
								iui.ButtonPrimary(locales.Retry(), iui.ButtonOptions{
									Size:    iui.SizeSmall,
									OnClick: func() { load(0, false) },
								})
							},
						})
						return
					}
					if len(posts.Get()) == 0 {
						iui.EmptyState(iui.EmptyStateOptions{
							Icon:  iui.SunIcon,
							Title: locales.NoPostsHere(),
						})
						return
					}
					list := ui.List(rows, func(p network.Post) string { return p.ID }, func(p network.Post, _ ui.ListRow) {
						a.postCard(p)
					}).NearEnd(4).EndReached(func(int) {
						load(len(posts.Peek()), true)
					}).Label(title).Style(s.Of(
						s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0), s.Gap(12), s.Padding(4, 0, 24, 0),
					))
					list.Element.Scrollbars(false)
					fade := iui.FadeEdges(list.Element, iui.FadeEdgesOptions{Extent: 28, Color: iui.Base100})
					fade.Style(s.Of(s.MinHeight(0)))
				})
			})
		})
	})
}

// publisherPage renders Solian's PublisherProfileScreen.
func (a *App) publisherPage(initial *network.Publisher, wide func() bool) {
	c := ui.Current()
	pubSig := ui.NewSignal(initial)
	posts := ui.NewSignalFunc[[]network.Post](nil, nil)
	loading := ui.NewSignal(true)
	errMsg := ui.NewSignal("")

	pubName := ""
	if initial != nil {
		pubName = initial.Name
	}

	ctx, cancel := context.WithCancel(context.Background())
	ui.OnCleanup(cancel)

	if ps, ok := a.source.(PublisherSource); ok && pubName != "" {
		go func() {
			if full, err := ps.GetPublisher(ctx, pubName); err == nil && full.Name != "" {
				c.Post(func() { pubSig.Set(&full) })
			}
		}()
	}
	go func() {
		page, err := a.source.ListPosts(ctx, network.Query{Publisher: pubName, Order: network.OrderLatest, Take: pageSize})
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
		a.subPageHeader(initial.DisplayName(), iui.UserIcon, func() {
			if initial != nil && initial.Account != nil && strings.TrimSpace(initial.Account.Name) != "" {
				accountName := strings.TrimSpace(initial.Account.Name)
				iui.PillButton(locales.ViewAccountProfile(), iui.UserIcon, iui.ButtonOptions{
					Size:    iui.SizeSmall,
					OnClick: func() { a.openAccount(accountName) },
				})
			}
		})

		host := ui.Box().Style(s.Of(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Align(s.Center)))
		host.Children(func() {
			feedColumn(func() {
				sv := iui.ScrollView(iui.ScrollOptions{Extent: 28, Color: iui.Base100}, func() {
					ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(12), s.Padding(4, 0, 32, 0))).Children(func() {
						// Publisher profile card.
						ui.Dynamic(func() {
							pub := pubSig.Get()
							card := ui.Column().Style(s.Of(
								s.Width(s.Fill), s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
								s.Overflow(s.Clip),
							))
							card.Children(func() {
								if pub != nil && pub.Background != nil {
									if bgURL := network.FileURL(a.server, pub.Background.ID, pub.Background.URL); bgURL != "" {
										img := netimage.Image(bgURL, netimage.Options{
											Placeholder: iui.Base300,
											Fit:         ui.Cover,
											MaxSide:     1200,
										})
										img.Style(s.Of(s.Width(s.Fill), s.Height(140)))
									}
								}
								ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(16), s.Gap(10))).Children(func() {
									ui.Row().Style(s.Of(
										s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(12),
									)).Children(func() {
										a.avatar(pub, 48)
										ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(3))).Children(func() {
											accountNameForPublisher(pub, s.Of(
												s.Font(iui.FontSans), s.FontSize(18), s.FontWeight(s.Bold),
												s.TextColor(iui.BaseContent), s.SingleLine(true),
											))
											if h := pub.Handle(); h != "" {
												ui.Box().Style(s.Of(
													s.Width(s.Fit), s.Padding(2, 8), s.Radius(iui.RadiusCapsule),
													s.Background(iui.PillBg.Alpha(0.75)),
												)).Children(func() {
													ui.Text(h).Style(s.Of(
														s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim),
													))
												})
											}
										})
									})
									if pub != nil && strings.TrimSpace(pub.Description) != "" {
										ui.Text(strings.TrimSpace(pub.Description)).Style(s.Of(
											s.Font(iui.FontSans), s.FontSize(14), s.LineHeight(1.45),
											s.TextColor(iui.Dim),
										))
									}
								})
							})
						})

						// Publisher's posts.
						ui.Dynamic(func() {
							if loading.Get() {
								iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonFeed, Rows: 3})
								return
							}
							if msg := errMsg.Get(); msg != "" {
								iui.EmptyState(iui.EmptyStateOptions{
									Icon:  iui.WarningIcon,
									Title: locales.FailedPublisherPosts(),
									Body:  msg,
								})
								return
							}
							list := posts.Get()
							if len(list) == 0 {
								iui.EmptyState(iui.EmptyStateOptions{
									Icon:  iui.SunIcon,
									Title: locales.NoPublicPosts(),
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
				})
				sv.Style(s.Of(s.Grow(1), s.MinHeight(0)))
			})
		})
	})
}
