package ui

import (
	"context"
	"fmt"
	"slices"
	"sort"
	"strings"
	"sync"

	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf/blueprints/iui"
	"src.solsynth.dev/islandui/iuf/icons"
	s "src.solsynth.dev/islandui/iuf/style"
	"src.solsynth.dev/islandui/iuf/ui"
)

// ---------------------------------------------------------------------------
// Posts tab
// ---------------------------------------------------------------------------

func (sc *searchContext) postsTab() {
	c := ui.Current()
	a := sc.app

	// Filter state matching Solian's PostFilterWidget.
	postType := ui.NewSignal("") // "" = all, "0" = story, "1" = article
	replies := ui.NewSignal(network.RepliesExclude)
	onlyMedia := ui.NewSignal(false)
	searchEngine := ui.NewSignal("") // "" = default, "semantic", "fulltext"
	sortBy := ui.NewSignal("date")   // "date", "popularity"
	orderDir := ui.NewSignal("desc") // "desc", "asc"
	fromDate := ui.NewSignal("")
	toDate := ui.NewSignal("")
	showAdvanced := ui.NewSignal(false)

	posts := ui.NewSignalFunc[[]network.Post](nil, nil)
	loading := ui.NewSignal(true)
	loadingMore := ui.NewSignal(false)
	hasMore := ui.NewSignal(false)
	offset := ui.NewSignal(0)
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
		sc.loadingPill.Set(false)
	})

	buildQuery := func(off int) network.Query {
		order := network.OrderLatest
		if sortBy.Peek() == "popularity" {
			order = network.OrderPopular
		}
		var typ *int
		switch postType.Peek() {
		case "0":
			v := 0
			typ = &v
		case "1":
			v := 1
			typ = &v
		}
		return network.Query{
			QueryString:  strings.TrimSpace(sc.debouncedQuery.Peek()),
			Order:        order,
			OrderAsc:     orderDir.Peek() == "asc",
			SearchEngine: searchEngine.Peek(),
			Type:         typ,
			Replies:      replies.Peek(),
			OnlyMedia:    onlyMedia.Peek(),
			PeriodStart:  parseSearchUnix(fromDate.Peek(), false),
			PeriodEnd:    parseSearchUnix(toDate.Peek(), true),
			Offset:       off,
			Take:         pageSize,
		}
	}

	load := func(off int, appendMode bool) {
		if appendMode {
			if loadingMore.Peek() || !hasMore.Peek() {
				return
			}
			loadingMore.Set(true)
		} else {
			stop()
			gen++
			loading.Set(true)
			errMsg.Set("")
		}
		sc.loadingPill.Set(true)
		curGen := gen
		ctx, cf := context.WithCancel(context.Background())
		cancel = cf
		q := buildQuery(off)

		go func() {
			page, err := a.session.Source.ListPosts(ctx, q)
			c.Post(func() {
				if curGen != gen {
					return
				}
				loading.Set(false)
				loadingMore.Set(false)
				sc.loadingPill.Set(false)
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
				nextOff := off + len(page.Posts)
				offset.Set(nextOff)
				hasMore.Set(pageHasMore(page, off, q.Take))
			})
		}()
	}

	reload := func() { load(0, false) }

	// Watch query and filter changes.
	ui.Watch(sc.debouncedQuery.Get, func(now, prev string) {
		if now != prev {
			reload()
		}
	})
	ui.Watch(postType.Get, func(now, prev string) {
		if now != prev {
			reload()
		}
	})
	ui.Watch(replies.Get, func(now, prev network.ReplyFilter) {
		if now != prev {
			reload()
		}
	})
	ui.Watch(onlyMedia.Get, func(now, prev bool) {
		if now != prev {
			reload()
		}
	})
	ui.Watch(searchEngine.Get, func(now, prev string) {
		if now != prev {
			reload()
		}
	})
	ui.Watch(sortBy.Get, func(now, prev string) {
		if now != prev {
			reload()
		}
	})
	ui.Watch(orderDir.Get, func(now, prev string) {
		if now != prev {
			reload()
		}
	})
	ui.Watch(fromDate.Get, func(now, prev string) {
		if now != prev && (strings.TrimSpace(now) == "" || parseSearchDate(now, false) != nil) {
			reload()
		}
	})
	ui.Watch(toDate.Get, func(now, prev string) {
		if now != prev && (strings.TrimSpace(now) == "" || parseSearchDate(now, true) != nil) {
			reload()
		}
	})

	// Initial load (matches Solian: browsing & filtering posts works immediately).
	reload()

	advancedActiveCount := func() int {
		n := 0
		if searchEngine.Get() != "" {
			n++
		}
		if sortBy.Get() != "date" {
			n++
		}
		if orderDir.Get() != "desc" {
			n++
		}
		if parseSearchDate(fromDate.Get(), false) != nil {
			n++
		}
		if parseSearchDate(toDate.Get(), true) != nil {
			n++
		}
		return n
	}

	anyFilterActive := func() bool {
		return postType.Get() != "" ||
			replies.Get() != network.RepliesExclude ||
			onlyMedia.Get() ||
			advancedActiveCount() > 0
	}

	resetFilters := func() {
		postType.Set("")
		replies.Set(network.RepliesExclude)
		onlyMedia.Set(false)
		searchEngine.Set("")
		sortBy.Set("date")
		orderDir.Set("desc")
		fromDate.Set("")
		toDate.Set("")
		reload()
	}

	renderFilterCard := func() {
		ui.Column().Style(s.Of(
			s.Width(s.Fill), s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
			s.Padding(14, 14), s.Gap(12),
		)).Children(func() {
			// Quick filter chips: post type, 3-state replies, media-only.
			ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Width(s.Fill), s.Wrap(true),
				s.Align(s.Center), s.GapX(6), s.GapY(6),
			)).Children(func() {
				searchIconChip(icons.MaterialArticle, locales.SearchTypeAll(), func() bool { return postType.Get() == "" }, func() {
					postType.Set("")
				})
				searchIconChip(icons.MaterialArticle, locales.SearchTypeStory(), func() bool { return postType.Get() == "0" }, func() {
					postType.Set("0")
				})
				searchIconChip(icons.MaterialDescription, locales.SearchTypeArticle(), func() bool { return postType.Get() == "1" }, func() {
					postType.Set("1")
				})
			})

			ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Width(s.Fill), s.Wrap(true),
				s.Align(s.Center), s.GapX(6), s.GapY(6),
			)).Children(func() {
				// 3-state replies chip: No replies -> All posts & replies -> Replies only.
				ui.Dynamic(func() {
					r := replies.Get()
					label := locales.SearchRepliesExclude()
					active := false
					switch r {
					case network.RepliesAny:
						label = locales.SearchRepliesAny()
						active = true
					case network.RepliesOnly:
						label = locales.SearchRepliesInclude()
						active = true
					}
					searchIconChip(icons.MaterialReply, label, func() bool { return active }, func() {
						switch replies.Peek() {
						case network.RepliesExclude:
							replies.Set(network.RepliesAny)
						case network.RepliesAny:
							replies.Set(network.RepliesOnly)
						default:
							replies.Set(network.RepliesExclude)
						}
					})
				})

				searchIconChip(icons.MaterialAttachFile, locales.OnlyMedia(), onlyMedia.Get, func() {
					onlyMedia.Set(!onlyMedia.Peek())
				})

				// Advanced filters toggle chip with count badge.
				ui.Dynamic(func() {
					cnt := advancedActiveCount()
					lbl := locales.SearchAdvancedFilters()
					if cnt > 0 {
						lbl = fmt.Sprintf("%s (%d)", lbl, cnt)
					}
					searchIconChip(icons.MaterialTune, lbl, func() bool { return showAdvanced.Get() || cnt > 0 }, func() {
						showAdvanced.Set(!showAdvanced.Peek())
					})
				})
			})

			// Collapsible advanced filters.
			ui.Show(showAdvanced.Get, func() {
				ui.Column().Style(s.Of(
					s.Width(s.Fill), s.Gap(10), s.PaddingTop(4),
					iui.CollapseMotion,
					s.Enter(s.Collapse(true), s.Opacity(0)),
					s.Exit(s.Collapse(true), s.Opacity(0)),
				)).Children(func() {
					iui.SelectNamed(searchEngine, []string{"", "semantic", "fulltext"}, func(v string) string {
						switch v {
						case "semantic":
							return locales.SearchEngineSemantic()
						case "fulltext":
							return locales.SearchEngineFulltext()
						default:
							return locales.SearchEngineDefault()
						}
					}, iui.SelectOptions{Label: locales.SearchEngine(), Size: iui.FieldSmall})

					ui.Row().Style(s.Of(
						s.Direction(s.Horizontal), s.Width(s.Fill), s.Gap(8),
					)).Children(func() {
						ui.Box().Style(s.Of(s.Grow(1), s.MinWidth(0))).Children(func() {
							iui.SelectNamed(sortBy, []string{"date", "popularity"}, func(v string) string {
								if v == "popularity" {
									return locales.SortPopular()
								}
								return locales.SortLatest()
							}, iui.SelectOptions{Label: locales.SearchSortBy(), Size: iui.FieldSmall})
						})
						ui.Box().Style(s.Of(s.Grow(1), s.MinWidth(0))).Children(func() {
							iui.SelectNamed(orderDir, []string{"desc", "asc"}, func(v string) string {
								if v == "asc" {
									return locales.SearchOrderAsc()
								}
								return locales.SearchOrderDesc()
							}, iui.SelectOptions{Label: locales.SearchOrder(), Size: iui.FieldSmall})
						})
					})

					ui.Row().Style(s.Of(
						s.Direction(s.Horizontal), s.Width(s.Fill), s.Gap(8),
					)).Children(func() {
						ui.Box().Style(s.Of(s.Grow(1), s.MinWidth(0))).Children(func() {
							iui.TextField(fromDate, iui.FieldOptions{
								Label:       locales.SearchFromDate(),
								Placeholder: locales.SearchDatePlaceholder(),
								Size:        iui.FieldSmall,
							})
						})
						ui.Box().Style(s.Of(s.Grow(1), s.MinWidth(0))).Children(func() {
							iui.TextField(toDate, iui.FieldOptions{
								Label:       locales.SearchToDate(),
								Placeholder: locales.SearchDatePlaceholder(),
								Size:        iui.FieldSmall,
							})
						})
					})
				})
			})

			ui.Show(anyFilterActive, func() {
				ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Width(s.Fill), s.Justify(s.End))).Children(func() {
					iui.PillButton(locales.SearchResetFilters(), iui.GlyphIcon(icons.MaterialRestartAlt), iui.ButtonOptions{
						Size:    iui.SizeSmall,
						OnClick: resetFilters,
					})
				})
			})
		})
	}

	renderResults := func(includeNarrowFilter bool) {
		scrollSt := ui.NewScrollState()
		ui.Watch(scrollSt.Y, func(y, _ float32) { sc.scrollY.Set(y) })
		sv := iui.ScrollView(iui.ScrollOptions{State: scrollSt, Extent: 28, Color: iui.Base100}, func() {
			ui.Box().Style(s.Of(s.Width(s.Fill), s.Align(s.Center))).Children(func() {
				feedColumn(func() {
					ui.Column().Style(s.Of(
						s.Width(s.Fill), s.Gap(12), s.PaddingTop(searchHeaderBand), s.PaddingBottom(28),
					)).Children(func() {
						if includeNarrowFilter {
							ui.Show(sc.filtersVisible.Get, func() {
								ui.Box().Style(s.Of(
									s.Width(s.Fill),
									iui.CollapseMotion,
									s.Enter(s.Collapse(true), s.Opacity(0)),
									s.Exit(s.Collapse(true), s.Opacity(0)),
								)).Children(renderFilterCard)
							})
						}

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
											OnClick: reload,
										})
									},
								})
								return
							}
							if len(posts.Get()) == 0 {
								iui.EmptyState(iui.EmptyStateOptions{
									Icon:  iui.GlyphIcon(icons.MaterialSearchOff),
									Title: locales.SearchNoResults(),
									Body:  locales.SearchTryDifferent(),
								})
								return
							}
							ui.List(posts, func(p network.Post) string { return p.ID }, func(p network.Post, _ ui.ListRow) {
								a.postCard(p, nil)
							}).MadeWhileShown(func(network.Post) bool { return true }).Style(s.Of(
								s.Width(s.Fill), s.Gap(12),
							))
						})

						autoLoadMore(
							func() bool { return hasMore.Get() && !loading.Get() && errMsg.Get() == "" },
							loadingMore.Get,
							offset.Get,
							func() { load(offset.Peek(), true) },
						)
					})
				})
			})
		})
		sv.Style(s.Of(s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0)))
	}

	ui.DynamicOn(sc.wide, func(isWide bool) {
		if !isWide {
			renderResults(true)
			return
		}
		iui.SidePanel(sc.filtersVisible, iui.SidePanelOptions{
			Label:      locales.SearchShowFilters(),
			Width:      searchFilterPanelW,
			Wide:       func() bool { return true },
			Background: iui.Base100,
			Gap:        12,
		}, func() {
			renderResults(false)
		}, func() {
			sv := iui.ScrollView(iui.ScrollOptions{Extent: 20, Color: iui.Base100}, func() {
				ui.Column().Style(s.Of(
					s.Width(s.Fill), s.Padding(searchHeaderBand, 12, 24, 0),
				)).Children(renderFilterCard)
			})
			sv.Style(s.Of(s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0)))
		})
	})
}

// ---------------------------------------------------------------------------
// Accounts tab (Accounts + Publishers + optional Fediverse actors)
// ---------------------------------------------------------------------------

func (sc *searchContext) accountsTab() {
	c := ui.Current()
	a := sc.app

	scope := ui.NewSignal("local") // "local" | "remote"
	accounts := ui.NewSignalFunc[[]network.Account](nil, nil)
	publishers := ui.NewSignalFunc[[]network.PublisherProfile](nil, nil)
	fediverse := ui.NewSignalFunc[[]network.PublisherProfile](nil, nil)
	loading := ui.NewSignal(false)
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
		sc.loadingPill.Set(false)
	})

	performSearch := func() {
		q := strings.TrimSpace(sc.debouncedQuery.Peek())
		stop()
		gen++
		if q == "" {
			loading.Set(false)
			sc.loadingPill.Set(false)
			errMsg.Set("")
			accounts.Set(nil)
			publishers.Set(nil)
			fediverse.Set(nil)
			return
		}
		curGen := gen
		ctx, cf := context.WithCancel(context.Background())
		cancel = cf
		loading.Set(true)
		sc.loadingPill.Set(true)
		errMsg.Set("")
		includeRemote := scope.Peek() == "remote"

		accSrc, hasAcc := a.session.Source.(UniversalAccountSearchSource)
		pubSrc, hasPub := a.session.Source.(PublisherSearchSource)
		fediSrc, hasFedi := a.session.Source.(FediverseSearchSource)

		go func() {
			var (
				wg        sync.WaitGroup
				accRes    []network.Account
				pubRes    []network.PublisherProfile
				fediRes   []network.PublisherProfile
				firstErr  error
				errMu     sync.Mutex
				succeeded bool
			)
			recordErr := func(err error) {
				if err == nil {
					return
				}
				errMu.Lock()
				if firstErr == nil {
					firstErr = err
				}
				errMu.Unlock()
			}
			recordOK := func() {
				errMu.Lock()
				succeeded = true
				errMu.Unlock()
			}

			if hasAcc {
				wg.Add(1)
				go func() {
					defer wg.Done()
					page, err := accSrc.SearchAccounts(ctx, q, 0, pageSize)
					if err != nil {
						recordErr(err)
						return
					}
					accRes = page.Accounts
					recordOK()
				}()
			}
			if hasPub {
				wg.Add(1)
				go func() {
					defer wg.Done()
					pubs, err := pubSrc.SearchPublishers(ctx, q)
					if err != nil {
						recordErr(err)
						return
					}
					pubRes = pubs
					recordOK()
				}()
			}
			if includeRemote && hasFedi {
				wg.Add(1)
				go func() {
					defer wg.Done()
					actors, err := fediSrc.SearchFediverseActors(ctx, q, pageSize)
					if err != nil {
						recordErr(err)
						return
					}
					fediRes = actors
					recordOK()
				}()
			}
			wg.Wait()

			c.Post(func() {
				if curGen != gen {
					return
				}
				loading.Set(false)
				sc.loadingPill.Set(false)
				if !succeeded && firstErr != nil {
					errMsg.Set(firstErr.Error())
					accounts.Set(nil)
					publishers.Set(nil)
					fediverse.Set(nil)
					return
				}
				accounts.Set(accRes)
				publishers.Set(pubRes)
				fediverse.Set(fediRes)
			})
		}()
	}

	ui.Watch(sc.debouncedQuery.Get, func(now, prev string) {
		if now != prev {
			performSearch()
		}
	})
	ui.Watch(scope.Get, func(now, prev string) {
		if now != prev {
			performSearch()
		}
	})

	performSearch()

	accScroll := ui.NewScrollState()
	ui.Watch(accScroll.Y, func(y, _ float32) { sc.scrollY.Set(y) })
	sv := iui.ScrollView(iui.ScrollOptions{State: accScroll, Extent: 28, Color: iui.Base100}, func() {
		ui.Box().Style(s.Of(s.Width(s.Fill), s.Align(s.Center))).Children(func() {
			ui.Column().Style(s.Of(
				s.Width(s.Fill), s.MaxWidth(searchAccountMaxW),
				s.Padding(searchHeaderBand, 16, 28, 16), s.Gap(12),
			)).Children(func() {
				// Local only vs Include Fediverse scope switch.
				iui.SegmentedTabs(scope, []iui.Tab{
					{Key: "local", Label: locales.SearchLocalOnly()},
					{Key: "remote", Label: locales.SearchIncludeFediverse()},
				}, iui.TabBoxOptions{Label: locales.SearchTabAccounts()})

				ui.Dynamic(func() {
					if loading.Get() {
						iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonFeed, Rows: 3})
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
									OnClick: performSearch,
								})
							},
						})
						return
					}
					q := strings.TrimSpace(sc.debouncedQuery.Get())
					accs := accounts.Get()
					pubs := publishers.Get()
					fedis := fediverse.Get()
					if q == "" {
						iui.EmptyState(iui.EmptyStateOptions{
							Icon:  iui.GlyphIcon(icons.MaterialSearch),
							Title: locales.SearchAccountsEmpty(),
							Body:  locales.SearchAccountsHint(),
						})
						return
					}
					if len(accs) == 0 && len(pubs) == 0 && len(fedis) == 0 {
						iui.EmptyState(iui.EmptyStateOptions{
							Icon:  iui.GlyphIcon(icons.MaterialSearchOff),
							Title: locales.SearchAccountsNoResults(),
							Body:  locales.SearchTryDifferent(),
						})
						return
					}

					ui.Column().Style(s.Of(
						s.Width(s.Fill), s.Gap(10),
						iui.ContentMotion, s.Enter(s.Opacity(0), s.Y(6)),
					)).Children(func() {
						for _, acc := range accs {
							a.searchAccountCard(acc)
						}
						for _, pub := range pubs {
							a.searchPublisherCard(pub)
						}
						for _, actor := range fedis {
							a.searchFediverseCard(actor)
						}
					})
				})
			})
		})
	})
	sv.Style(s.Of(s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0)))
}

func (a *App) searchFileURL(f *network.File) string {
	if f == nil {
		return ""
	}
	return network.FileURL(a.session.Server, f.ID, f.URL)
}

func (a *App) searchAccountCard(acc network.Account) {
	display := acc.DisplayName()
	avatarURL := ""
	bio := ""
	if acc.Profile != nil {
		avatarURL = a.searchFileURL(acc.Profile.Picture)
		bio = strings.TrimSpace(acc.Profile.Bio)
	}
	card := ui.ButtonBase().Label(display).Style(s.Of(
		s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(12),
		s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
		s.Hover(s.Background(iui.PillBg)),
		s.Padding(12, 14), iui.ButtonMotion,
	))
	card.OnClick(func() { a.openAccount(acc.Name) })
	card.Children(func() {
		ui.Box().Style(s.Of(s.Width(44), s.Height(44), s.NoShrink(true))).Children(func() {
			remoteAvatar(display, avatarURL, iui.AvatarOptions{Size: 44, Blurhash: network.AccountPictureBlurHash(&acc)})
		})
		ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
			ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), s.MinWidth(0))).Children(func() {
				accountNameForAccount(&acc, display, s.Of(
					s.Font(iui.FontSans), s.FontSize(14.5), s.FontWeight(s.Semibold),
					s.TextColor(iui.BaseContent), s.SingleLine(true),
				))
				if strings.TrimSpace(acc.Name) != "" {
					ui.Text("@" + acc.Name).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim), s.SingleLine(true),
					))
				}
			})
			if bio != "" {
				ui.Text(bio).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.Dim),
					s.LineHeight(1.35), s.MaxLines(2),
				))
			}
		})
		iui.GlyphIcon(icons.MaterialChevronRight).Element(20).Style(s.Of(
			s.Width(20), s.Height(20), s.NoShrink(true), s.TextColor(iui.Dim),
		))
	})
}

func (a *App) searchPublisherCard(pub network.PublisherProfile) {
	display := pub.DisplayName()
	avatarURL := a.searchFileURL(pub.Picture)
	bio := strings.TrimSpace(pub.Bio)
	if bio == "" {
		bio = strings.TrimSpace(pub.Description)
	}
	card := ui.ButtonBase().Label(display).Style(s.Of(
		s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(12),
		s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
		s.Hover(s.Background(iui.PillBg)),
		s.Padding(12, 14), iui.ButtonMotion,
	))
	card.OnClick(func() {
		p := pub.Publisher
		a.openPublisher(&p)
	})
	card.Children(func() {
		ui.Box().Style(s.Of(s.Width(44), s.Height(44), s.NoShrink(true))).Children(func() {
			remoteAvatar(display, avatarURL, iui.AvatarOptions{Size: 44, Blurhash: pub.Picture.BlurHash()})
			badgeIcon := icons.MaterialPerson
			if pub.IsOrganization() {
				badgeIcon = icons.MaterialGroup
			}
			ui.Box().Style(s.Of(
				s.Position(s.Absolute), s.Right(-2), s.Bottom(-2),
				s.Width(18), s.Height(18), s.Radius(iui.RadiusCapsule),
				s.Background(iui.RailActiveBg), s.Align(s.Center), s.Justify(s.Center),
			)).Children(func() {
				iui.GlyphIcon(badgeIcon).Element(11).Style(s.Of(
					s.Width(11), s.Height(11), s.TextColor(iui.RailActiveInk),
				))
			})
		})
		ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
			ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), s.MinWidth(0))).Children(func() {
				ui.Text(display).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(14.5), s.FontWeight(s.Semibold),
					s.TextColor(iui.BaseContent), s.SingleLine(true),
				))
				if strings.TrimSpace(pub.Name) != "" {
					ui.Text("@" + pub.Name).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim), s.SingleLine(true),
					))
				}
			})
			if bio != "" {
				ui.Text(bio).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.Dim),
					s.LineHeight(1.35), s.MaxLines(2),
				))
			}
		})
		iui.GlyphIcon(icons.MaterialChevronRight).Element(20).Style(s.Of(
			s.Width(20), s.Height(20), s.NoShrink(true), s.TextColor(iui.Dim),
		))
	})
}

func (a *App) searchFediverseCard(actor network.PublisherProfile) {
	display := actor.DisplayName()
	avatarURL := a.searchFileURL(actor.Picture)
	domain := actor.Domain()
	bio := publisherHTMLToText(actor.Bio)
	if bio == "" {
		bio = publisherHTMLToText(actor.Description)
	}
	card := ui.ButtonBase().Label(display).Style(s.Of(
		s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(12),
		s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
		s.Hover(s.Background(iui.PillBg)),
		s.Padding(12, 14), iui.ButtonMotion,
	))
	card.OnClick(func() { a.openFediverseActor(actor.ID) })
	card.Children(func() {
		ui.Box().Style(s.Of(s.Width(44), s.Height(44), s.NoShrink(true))).Children(func() {
			remoteAvatar(display, avatarURL, iui.AvatarOptions{Size: 44, Blurhash: actor.Picture.BlurHash()})
			ui.Box().Style(s.Of(
				s.Position(s.Absolute), s.Right(-2), s.Bottom(-2),
				s.Width(18), s.Height(18), s.Radius(iui.RadiusCapsule),
				s.Background(iui.Primary), s.Align(s.Center), s.Justify(s.Center),
			)).Children(func() {
				iui.GlyphIcon(icons.MaterialPublic).Element(11).Style(s.Of(
					s.Width(11), s.Height(11), s.TextColor(iui.PrimaryContent),
				))
			})
		})
		ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
			ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), s.MinWidth(0))).Children(func() {
				ui.Text(display).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(14.5), s.FontWeight(s.Semibold),
					s.TextColor(iui.BaseContent), s.SingleLine(true),
				))
				if domain != "" {
					ui.Text(domain).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(11), s.FontWeight(s.Semibold),
						s.TextColor(iui.RailActiveInk), s.Background(iui.RailActiveBg),
						s.Padding(2, 6), s.Radius(6), s.SingleLine(true), s.NoShrink(true),
					))
				}
			})
			if bio != "" {
				ui.Text(bio).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.Dim),
					s.LineHeight(1.35), s.MaxLines(2),
				))
			}
		})
		iui.GlyphIcon(icons.MaterialChevronRight).Element(20).Style(s.Of(
			s.Width(20), s.Height(20), s.NoShrink(true), s.TextColor(iui.Dim),
		))
	})
}

// ---------------------------------------------------------------------------
// Realms tab (paginated public realm discovery & search)
// ---------------------------------------------------------------------------

func (sc *searchContext) realmsTab() {
	c := ui.Current()
	a := sc.app

	realms := ui.NewSignalFunc[[]network.Realm](nil, nil)
	loading := ui.NewSignal(true)
	loadingMore := ui.NewSignal(false)
	hasMore := ui.NewSignal(false)
	offset := ui.NewSignal(0)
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
		sc.loadingPill.Set(false)
	})

	load := func(off int, appendMode bool) {
		rs, ok := a.session.Source.(RealmSource)
		if !ok {
			loading.Set(false)
			realms.Set(nil)
			return
		}
		if appendMode {
			if loadingMore.Peek() || !hasMore.Peek() {
				return
			}
			loadingMore.Set(true)
		} else {
			stop()
			gen++
			loading.Set(true)
			errMsg.Set("")
		}
		sc.loadingPill.Set(true)
		curGen := gen
		ctx, cf := context.WithCancel(context.Background())
		cancel = cf
		q := strings.TrimSpace(sc.debouncedQuery.Peek())

		go func() {
			page, err := rs.ListPublicRealms(ctx, q, off, pageSize)
			c.Post(func() {
				if curGen != gen {
					return
				}
				loading.Set(false)
				loadingMore.Set(false)
				sc.loadingPill.Set(false)
				if err != nil {
					if !appendMode {
						errMsg.Set(err.Error())
					}
					return
				}
				if appendMode {
					existing := realms.Peek()
					seen := make(map[string]struct{}, len(existing))
					for _, r := range existing {
						seen[r.ID] = struct{}{}
					}
					next := slices.Clone(existing)
					for _, r := range page.Realms {
						if _, ok := seen[r.ID]; ok {
							continue
						}
						seen[r.ID] = struct{}{}
						next = append(next, r)
					}
					realms.Set(next)
				} else {
					realms.Set(page.Realms)
				}
				nextOff := off + len(page.Realms)
				offset.Set(nextOff)
				if page.Total > 0 {
					hasMore.Set(nextOff < page.Total)
				} else {
					hasMore.Set(len(page.Realms) >= pageSize)
				}
			})
		}()
	}

	reload := func() { load(0, false) }

	ui.Watch(sc.debouncedQuery.Get, func(now, prev string) {
		if now != prev {
			reload()
		}
	})

	reload()

	realmScroll := ui.NewScrollState()
	ui.Watch(realmScroll.Y, func(y, _ float32) { sc.scrollY.Set(y) })
	sv := iui.ScrollView(iui.ScrollOptions{State: realmScroll, Extent: 28, Color: iui.Base100}, func() {
		ui.Box().Style(s.Of(s.Width(s.Fill), s.Align(s.Center))).Children(func() {
			feedColumn(func() {
				ui.Column().Style(s.Of(
					s.Width(s.Fill), s.Gap(10), s.PaddingTop(searchHeaderBand), s.PaddingBottom(28),
				)).Children(func() {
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
										OnClick: reload,
									})
								},
							})
							return
						}
						if len(realms.Get()) == 0 {
							iui.EmptyState(iui.EmptyStateOptions{
								Icon:  iui.GlyphIcon(icons.MaterialSearchOff),
								Title: locales.SearchNoResults(),
								Body:  locales.SearchTryDifferent(),
							})
							return
						}
						ui.Column().Style(s.Of(
							s.Width(s.Fill), s.Gap(10),
							iui.ContentMotion, s.Enter(s.Opacity(0), s.Y(6)),
						)).Children(func() {
							ui.List(realms, func(r network.Realm) string { return r.ID }, func(r network.Realm, _ ui.ListRow) {
								a.realmCard(r)
							}).MadeWhileShown(func(network.Realm) bool { return true }).Style(s.Of(
								s.Width(s.Fill), s.Gap(10),
							))
						})
					})

					autoLoadMore(
						func() bool { return hasMore.Get() && !loading.Get() && errMsg.Get() == "" },
						loadingMore.Get,
						offset.Get,
						func() { load(offset.Peek(), true) },
					)
				})
			})
		})
	})
	sv.Style(s.Of(s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0)))
}

// ---------------------------------------------------------------------------
// Messages tab (inline cloud chat message search + filters)
// ---------------------------------------------------------------------------

func (sc *searchContext) messagesTab() {
	c := ui.Current()
	a := sc.app

	src, hasSource := a.session.Source.(ChatSearchSource)
	authed := strings.TrimSpace(a.session.Token) != "" || (hasSource && a.session.Source != nil && isStubSource(a.session.Source))
	canFetch := hasSource && authed

	roomFilter := ui.NewSignal("")
	senderFilter := ui.NewSignal("")
	fromDate := ui.NewSignal("")
	toDate := ui.NewSignal("")

	rooms := ui.NewSignalFunc[[]network.ChatRoom](nil, nil)
	groups := ui.NewSignalFunc[[]network.ChatSearchRoomGroup](nil, nil)
	searching := ui.NewSignal(false)
	searched := ui.NewSignal(false)
	loadingMore := ui.NewSignal(false)
	hasMore := ui.NewSignal(false)
	total := ui.NewSignal(0)
	offset := ui.NewSignal(0)
	errMsg := ui.NewSignal("")

	var cancel context.CancelFunc
	gen := 0
	stop := func() {
		if cancel != nil {
			cancel()
			cancel = nil
		}
	}
	roomsCtx, roomsCancel := context.WithCancel(context.Background())
	ui.OnCleanup(func() {
		gen++
		stop()
		roomsCancel()
		sc.loadingPill.Set(false)
	})

	if canFetch {
		go func() {
			list, err := src.ListChatRooms(roomsCtx)
			if err != nil {
				return
			}
			c.Post(func() { rooms.Set(list) })
		}()
	}

	runSearch := func(off int, appendMode bool) {
		if !canFetch {
			return
		}
		trimmed := strings.TrimSpace(sc.debouncedQuery.Peek())
		if trimmed == "" {
			stop()
			gen++
			searching.Set(false)
			searched.Set(false)
			sc.loadingPill.Set(false)
			errMsg.Set("")
			groups.Set(nil)
			total.Set(0)
			hasMore.Set(false)
			return
		}
		if appendMode {
			if loadingMore.Peek() || !hasMore.Peek() {
				return
			}
			loadingMore.Set(true)
		} else {
			stop()
			gen++
			searching.Set(true)
			errMsg.Set("")
		}
		sc.loadingPill.Set(true)
		curGen := gen
		ctx, cf := context.WithCancel(context.Background())
		cancel = cf

		q := network.ChatSearchQuery{
			Query:  trimmed,
			Sender: strings.TrimSpace(senderFilter.Peek()),
			After:  parseSearchDate(fromDate.Peek(), false),
			Before: parseSearchDate(toDate.Peek(), true),
			Offset: off,
			Take:   chatSearchPageSize,
		}
		if rid := strings.TrimSpace(roomFilter.Peek()); rid != "" {
			q.RoomIDs = []string{rid}
		}

		go func() {
			page, err := src.SearchChatMessages(ctx, q)
			c.Post(func() {
				if curGen != gen {
					return
				}
				searching.Set(false)
				loadingMore.Set(false)
				sc.loadingPill.Set(false)
				searched.Set(true)
				if err != nil {
					if !appendMode {
						errMsg.Set(err.Error())
						groups.Set(nil)
						total.Set(0)
						hasMore.Set(false)
					}
					return
				}
				errMsg.Set("")
				if appendMode {
					groups.Set(mergeChatSearchGroups(groups.Peek(), page.Groups))
				} else {
					groups.Set(page.Groups)
				}
				loaded := countChatSearchMessages(groups.Peek())
				offset.Set(loaded)
				total.Set(page.Total)
				if page.Total > 0 {
					hasMore.Set(loaded < page.Total)
				} else {
					hasMore.Set(countChatSearchMessages(page.Groups) >= chatSearchPageSize)
				}
			})
		}()
	}

	reload := func() { runSearch(0, false) }

	ui.Watch(sc.debouncedQuery.Get, func(now, prev string) {
		if now != prev {
			reload()
		}
	})
	ui.Watch(roomFilter.Get, func(now, prev string) {
		if now != prev && strings.TrimSpace(sc.debouncedQuery.Peek()) != "" {
			reload()
		}
	})
	ui.Watch(senderFilter.Get, func(now, prev string) {
		if now != prev && strings.TrimSpace(sc.debouncedQuery.Peek()) != "" {
			reload()
		}
	})
	ui.Watch(fromDate.Get, func(now, prev string) {
		if now != prev && strings.TrimSpace(sc.debouncedQuery.Peek()) != "" &&
			(strings.TrimSpace(now) == "" || parseSearchDate(now, false) != nil) {
			reload()
		}
	})
	ui.Watch(toDate.Get, func(now, prev string) {
		if now != prev && strings.TrimSpace(sc.debouncedQuery.Peek()) != "" &&
			(strings.TrimSpace(now) == "" || parseSearchDate(now, true) != nil) {
			reload()
		}
	})

	reload()

	myID := ""
	if me := a.session.Me.Peek(); me != nil {
		myID = me.ID
	}

	anyFilterActive := func() bool {
		return roomFilter.Get() != "" ||
			strings.TrimSpace(senderFilter.Get()) != "" ||
			parseSearchDate(fromDate.Get(), false) != nil ||
			parseSearchDate(toDate.Get(), true) != nil
	}

	resetFilters := func() {
		roomFilter.Set("")
		senderFilter.Set("")
		fromDate.Set("")
		toDate.Set("")
		reload()
	}

	renderFilterCard := func() {
		ui.Column().Style(s.Of(
			s.Width(s.Fill), s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
			s.Padding(14, 14), s.Gap(12),
		)).Children(func() {
			// Room filter chips.
			ui.Dynamic(func() {
				curFilter := roomFilter.Get()
				roomList := append([]network.ChatRoom(nil), rooms.Get()...)
				sort.SliceStable(roomList, func(i, j int) bool {
					return strings.ToLower(roomList[i].TitleFor(myID)) < strings.ToLower(roomList[j].TitleFor(myID))
				})
				ui.Row().Style(s.Of(
					s.Direction(s.Horizontal), s.Width(s.Fill), s.Wrap(true),
					s.Align(s.Center), s.GapX(6), s.GapY(6),
				)).Children(func() {
					filterChip(locales.ChatSearchAllRooms(), func() bool { return curFilter == "" }, func() {
						roomFilter.Set("")
					})
					for _, room := range roomList {
						rm := room
						label := rm.TitleFor(myID)
						if strings.TrimSpace(label) == "" {
							continue
						}
						filterChip(label, func() bool { return curFilter == rm.ID }, func() {
							roomFilter.Set(rm.ID)
						})
					}
				})
			})

			iui.TextField(senderFilter, iui.FieldOptions{
				Label:       locales.SearchSender(),
				Placeholder: locales.SearchSenderPlaceholder(),
				Size:        iui.FieldSmall,
			})

			ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Width(s.Fill), s.Gap(8))).Children(func() {
				ui.Box().Style(s.Of(s.Grow(1), s.MinWidth(0))).Children(func() {
					iui.TextField(fromDate, iui.FieldOptions{
						Label:       locales.SearchFromDate(),
						Placeholder: locales.SearchDatePlaceholder(),
						Size:        iui.FieldSmall,
					})
				})
				ui.Box().Style(s.Of(s.Grow(1), s.MinWidth(0))).Children(func() {
					iui.TextField(toDate, iui.FieldOptions{
						Label:       locales.SearchToDate(),
						Placeholder: locales.SearchDatePlaceholder(),
						Size:        iui.FieldSmall,
					})
				})
			})

			ui.Show(anyFilterActive, func() {
				ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Width(s.Fill), s.Justify(s.End))).Children(func() {
					iui.PillButton(locales.SearchResetFilters(), iui.GlyphIcon(icons.MaterialRestartAlt), iui.ButtonOptions{
						Size:    iui.SizeSmall,
						OnClick: resetFilters,
					})
				})
			})
		})
	}

	renderResults := func(includeNarrowFilter bool) {
		scrollSt := ui.NewScrollState()
		ui.Watch(scrollSt.Y, func(y, _ float32) { sc.scrollY.Set(y) })
		sv := iui.ScrollView(iui.ScrollOptions{State: scrollSt, Extent: 28, Color: iui.Base100}, func() {
			ui.Box().Style(s.Of(s.Width(s.Fill), s.Align(s.Center))).Children(func() {
				feedColumn(func() {
					ui.Column().Style(s.Of(
						s.Width(s.Fill), s.Gap(10), s.PaddingTop(searchHeaderBand), s.PaddingBottom(28),
					)).Children(func() {
						if !canFetch {
							iui.EmptyState(iui.EmptyStateOptions{
								Icon:  iui.GlyphIcon(icons.MaterialChat),
								Title: locales.ChatSignInTitle(),
								Body:  locales.ChatSignInBody(),
								Action: func() {
									iui.ButtonPrimary(locales.SettingsTitle(), iui.ButtonOptions{
										Size:    iui.SizeSmall,
										OnClick: a.openSettings,
									})
								},
							})
							return
						}

						if includeNarrowFilter {
							ui.Show(sc.filtersVisible.Get, func() {
								ui.Box().Style(s.Of(
									s.Width(s.Fill),
									iui.CollapseMotion,
									s.Enter(s.Collapse(true), s.Opacity(0)),
									s.Exit(s.Collapse(true), s.Opacity(0)),
								)).Children(renderFilterCard)
							})
						}

						ui.Dynamic(func() {
							switch {
							case searching.Get():
								iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonFeed, Rows: 4})
							case errMsg.Get() != "":
								iui.EmptyState(iui.EmptyStateOptions{
									Icon:  iui.GlyphIcon(icons.MaterialWarning),
									Title: locales.SearchError(),
									Body:  errMsg.Get(),
									Action: func() {
										iui.ButtonPrimary(locales.Retry(), iui.ButtonOptions{
											Size:    iui.SizeSmall,
											OnClick: reload,
										})
									},
								})
							case !searched.Get():
								iui.EmptyState(iui.EmptyStateOptions{
									Icon:  iui.GlyphIcon(icons.MaterialSearch),
									Title: locales.ChatSearchIdleTitle(),
									Body:  locales.ChatSearchIdleBody(),
								})
							case len(groups.Get()) == 0:
								iui.EmptyState(iui.EmptyStateOptions{
									Icon:  iui.GlyphIcon(icons.MaterialSearchOff),
									Title: locales.NoMessagesFound(),
									Body:  locales.ChatSearchNoResultsBody(),
								})
							default:
								ui.Text(locales.ChatSearchMatches(total.Get())).Style(s.Of(
									s.Font(iui.FontSans), s.FontSize(12.5), s.FontWeight(s.Semibold),
									s.TextColor(iui.Dim), s.Padding(2, 4),
								))
								for _, row := range flattenChatSearchRows(groups.Get()) {
									r := row
									a.chatSearchResultRow(c, r, myID, true, func() {
										if r.room.ID != "" {
											a.openChatRoom(r.room.ID)
										}
									})
								}
							}
						})

						autoLoadMore(
							func() bool {
								return hasMore.Get() && searched.Get() && !searching.Get() && errMsg.Get() == ""
							},
							loadingMore.Get,
							offset.Get,
							func() { runSearch(offset.Peek(), true) },
						)
					})
				})
			})
		})
		sv.Style(s.Of(s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0)))
	}

	ui.DynamicOn(sc.wide, func(isWide bool) {
		if !isWide || !canFetch {
			renderResults(canFetch)
			return
		}
		iui.SidePanel(sc.filtersVisible, iui.SidePanelOptions{
			Label:      locales.SearchShowFilters(),
			Width:      searchFilterPanelW,
			Wide:       func() bool { return true },
			Background: iui.Base100,
			Gap:        12,
		}, func() {
			renderResults(false)
		}, func() {
			sv := iui.ScrollView(iui.ScrollOptions{Extent: 20, Color: iui.Base100}, func() {
				ui.Column().Style(s.Of(
					s.Width(s.Fill), s.Padding(searchHeaderBand, 12, 24, 0),
				)).Children(renderFilterCard)
			})
			sv.Style(s.Of(s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0)))
		})
	})
}
