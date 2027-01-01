package app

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

// chatCanvasBorder is the subtle 1px hairline border shared by recessed split
// panes and IslandUI surface cards in both light and dark modes.
var chatCanvasBorder = s.LightDark(s.RGBA(31, 31, 34, 0.07), s.RGBA(255, 255, 255, 0.06))

// subPageHeader draws the shared IslandUI pill header with a back button
// when the router can go back, the drawer's hamburger on narrow screens
// otherwise, the page icon and title, and optional trailing actions.
func (a *App) subPageHeader(title string, icon iui.Icon, trailing func()) {
	a.subPageHeaderMode(title, icon, trailing, true)
}

// subPageHeaderMode draws the IslandUI pill header with an optional back
// button; the back button is suppressed when the page is embedded as a
// sidebar. The capsule stays in the flow with fixed geometry, matching
// Solian's PillAppBar with no scroll fade.
func (a *App) subPageHeaderMode(title string, icon iui.Icon, trailing func(), allowBack bool) {
	c := ui.Current()
	canPop := func() bool { return allowBack && a.nav.router.CanGoBack() }
	bar := ui.Box().Style(s.Of(
		s.Width(s.Fill), s.Height(iui.HeaderHeight), s.NoShrink(true),
		s.Padding(12, iui.PillSideGutter, 4, iui.PillSideGutter),
	))
	bar.Children(func() {
		iui.PillBar(iui.PillBarOptions{Height: iui.PillSplitSize}, func() {
			ui.Show(canPop, func() {
				headerIcon(locales.Back(), iui.GlyphIcon(icons.MaterialArrowBack), a.popRoute)
			})
			ui.Show(func() bool {
				return !canPop() && c != nil && c.Size().Get().Width < wideBreakpoint
			}, func() {
				headerIcon(locales.OpenNavigation(), iui.GlyphIcon(icons.MaterialMenu), a.toggleMenu)
			})
			if icon != (iui.Icon{}) {
				icon.Element(20).Style(s.Of(
					s.Width(20), s.Height(20), s.NoShrink(true), s.TextColor(iui.BaseContent),
				))
			}
			ui.Text(title).Style(s.Of(
				s.Grow(1), s.MinWidth(0),
				s.Font(iui.FontSans), s.FontSize(16), s.FontWeight(s.Semibold),
				s.LetterSpacing(-0.1), s.LineHeight(1.2),
				s.TextColor(iui.BaseContent), s.SingleLine(true),
			))
			if trailing != nil {
				ui.Row().Style(s.Of(
					s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4), s.NoShrink(true),
				)).Children(trailing)
			}
		})
	})
}

// detailPaneView is Solian's wide-screen floating detail card beside the
// Explore feed (_DetailPaneCard in explore.dart).
func (a *App) detailPaneView(p network.Post) {
	outer := ui.Box().Style(s.Of(
		s.Width(s.Fill), s.Height(s.Fill),
		s.Padding(10, 12, 10, 0),
		paneCardMotion, s.Enter(s.Opacity(0)),
	))
	outer.Children(func() {
		card := ui.Column().Style(s.Of(
			s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0),
			s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
			s.BorderWidth(1), s.BorderColor(chatCanvasBorder),
			s.Overflow(s.Clip),
		))
		card.Children(func() {
			// Pane header: title + open-in-full-page + close.
			head := ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Width(s.Fill), s.Height(52), s.NoShrink(true),
				s.Padding(0, 12, 0, 16), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8),
				s.BorderWidth(0, 0, 1, 0), s.BorderColor(iui.LineSoft),
			))
			head.Children(func() {
				ui.Text(locales.PostDetails()).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(15), s.FontWeight(s.Semibold),
					s.TextColor(iui.BaseContent), s.NoWrap(true),
				))
				ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(2))).Children(func() {
					headerIcon(locales.OpenInNewPage(), iui.GlyphIcon(icons.MaterialOpenInNew), func() {
						a.nav.panePost.Set(nil)
						a.openPost(p, true)
					})
					headerIcon(locales.Close(), iui.GlyphIcon(icons.MaterialClose), func() {
						a.nav.panePost.Set(nil)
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
			headerIcon(locales.CopyLink(), iui.GlyphIcon(icons.MaterialContentCopy), func() {
				ui.Current().WriteClipboard(link)
				showSnackbar(ui.Current(), locales.LinkCopied())
			})
			headerIcon(locales.OpenInBrowser(), iui.GlyphIcon(icons.MaterialOpenInNew), func() {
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
	ds, hasDetailSource := a.session.source.(PostDetailSource)
	loadingReplies := ui.NewSignal(hasDetailSource)
	repliesErr := ui.NewSignal("")
	replyText := ui.NewSignal("")
	replySending := ui.NewSignal(false)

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

	sendReply := func() {
		if replySending.Peek() {
			return
		}
		content := strings.TrimSpace(replyText.Peek())
		target := postSig.Peek()
		if content == "" || target.ID == "" {
			return
		}
		cs, ok := a.composeAuthed()
		if !ok {
			showSnackbar(c, locales.ComposeSignInRequired())
			return
		}
		replySending.Set(true)
		go func() {
			post, err := cs.CreatePost(context.Background(), network.CreatePostRequest{
				Content:       content,
				Type:          0,
				RepliedPostID: target.ID,
			})
			c.Post(func() {
				replySending.Set(false)
				if err != nil {
					showSnackbar(c, err.Error())
					return
				}
				replyText.Set("")
				replies.Set(append([]network.Post{post}, replies.Peek()...))
				updated := postSig.Peek()
				updated.RepliesCount++
				postSig.Set(updated)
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
				iui.GlyphIcon(icons.MaterialChatBubble).Element(16).Style(s.Of(s.Width(16), s.Height(16), s.TextColor(iui.Dim)))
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

	outer := ui.Column().Style(s.Of(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)))
	outer.Children(func() {
		sv.Style(s.Of(s.Grow(1), s.MinHeight(0)))
		ui.Box().Style(s.Of(
			s.Width(s.Fill), s.NoShrink(true), s.Padding(8, 12, 12, 12),
			s.Background(func() s.Color {
				if embedded {
					return iui.CardBg
				}
				return iui.Base100
			}()),
		)).Children(func() {
			ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(8),
			)).Children(func() {
				field := iui.TextField(replyText, iui.FieldOptions{
					Label:       locales.PostQuickReply(),
					Placeholder: locales.PostQuickReplyPlaceholder(),
					Size:        iui.FieldSmall,
				})
				field.Input.OnSubmit(sendReply)
				field.Style(s.Of(s.Grow(1), s.MinWidth(0)))
				ui.Dynamic(func() {
					btn := iui.IconButton(locales.Send(), iui.GlyphIcon(icons.MaterialSend), iui.ButtonOptions{
						Disabled: replySending.Get() || strings.TrimSpace(replyText.Get()) == "",
						OnClick:  sendReply,
					})
					btn.Style(s.Of(s.NoShrink(true)))
				})
			})
		})
	})
}

// categoriesPage renders Solian's PostCategoriesListScreen (Categories & Tags).
func (a *App) categoriesPage(wide func() bool) {
	c := ui.Current()
	activeTab := ui.NewSignal("categories")
	cats := ui.NewSignalFunc[[]network.Category](nil, nil)
	tags := ui.NewSignalFunc[[]network.Tag](nil, nil)
	ts, hasTaxonomySource := a.session.source.(TaxonomySource)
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
		a.subPageHeader(locales.CategoriesAndTags(), iui.GlyphIcon(icons.MaterialCategory), nil)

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
								Icon:  iui.GlyphIcon(icons.MaterialWarning),
								Title: locales.FailedTaxonomy(),
								Body:  msg,
							})
							return
						}
						if activeTab.Get() == "categories" {
							list := cats.Get()
							if len(list) == 0 {
								iui.EmptyState(iui.EmptyStateOptions{
									Icon:  iui.GlyphIcon(icons.MaterialCategory),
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
									a.taxonomyRow(title, cat.Usage, iui.GlyphIcon(icons.MaterialCategory), func() {
										a.openCategory(cat)
									})
								}
							})
							return
						}
						list := tags.Get()
						if len(list) == 0 {
							iui.EmptyState(iui.EmptyStateOptions{
								Icon:  iui.GlyphIcon(icons.MaterialSell),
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
								a.taxonomyRow(title, tag.Usage, iui.GlyphIcon(icons.MaterialSell), func() {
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
		iui.GlyphIcon(icons.MaterialChevronRight).Element(18).Style(s.Of(s.Width(18), s.Height(18), s.TextColor(iui.Faint), s.NoShrink(true)))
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
			page, err := a.session.source.ListPosts(ctx, q)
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
				iui.PillButton(locales.ShuffleAgain(), iui.GlyphIcon(icons.MaterialShuffle), iui.ButtonOptions{
					OnClick: func() { load(0, false) },
				})
			} else {
				headerIcon(locales.Refresh(), iui.GlyphIcon(icons.MaterialRefresh), func() { load(0, false) })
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
							Icon:  iui.GlyphIcon(icons.MaterialWarning),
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
							Icon:  iui.GlyphIcon(icons.MaterialLightMode),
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
