package app

import (
	"context"
	"strconv"

	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf/blueprints/iui"
	s "src.solsynth.dev/islandui/iuf/style"
	"src.solsynth.dev/islandui/iuf/ui"
	"src.solsynth.dev/islandui/iuf/ui/netimage"
)

// PostSource is where post lists (categories, search, publishers, shuffle)
// get their pages: the Solar Network client in the app, a stub in tests.
type PostSource interface {
	ListPosts(ctx context.Context, q network.Query) (network.Page, error)
}

// TimelineSource is where the Explore feed gets its activity timeline from.
type TimelineSource interface {
	ListTimeline(ctx context.Context, q network.TimelineQuery) (network.TimelinePage, error)
}

// Source is the data every page requires: the Explore activity timeline plus
// the post lists. Every other capability (wallet, chat, friends, profile,
// taxonomy, …) is a separate optional interface in its own file, discovered
// with a type assertion on App.source so tests and partial sources only
// implement what they exercise. *network.Client implements all of them; the
// assertions in source_check.go keep it that way at compile time.
type Source interface {
	PostSource
	TimelineSource
}

// FriendsSource optionally supplies the authenticated user's friends presence
// strip (Solian's /stargate/friends/overview). When absent or empty, the
// strip is hidden rather than inventing friends from public post publishers.
type FriendsSource interface {
	ListFriends(ctx context.Context) ([]FriendEntry, error)
}

// FriendEntry is one friend shown in the online-friends strip.
type FriendEntry struct {
	Publisher *network.Publisher
	Online    bool
}

// FeaturedSource optionally supplies the curated featured posts carousel.
type FeaturedSource interface {
	ListFeaturedPosts(ctx context.Context) ([]network.Post, error)
}

// PostDetailSource optionally fetches a single post and its replies.
type PostDetailSource interface {
	GetPost(ctx context.Context, id string) (network.Post, error)
	ListPostReplies(ctx context.Context, postID string, offset, take int) (network.Page, error)
}

// TaxonomySource optionally lists post categories and tags.
type TaxonomySource interface {
	ListCategories(ctx context.Context, offset, take int) (network.CategoryPage, error)
	ListTags(ctx context.Context, offset, take int) (network.TagPage, error)
}

// PublisherSource optionally fetches a publisher profile.
type PublisherSource interface {
	GetPublisher(ctx context.Context, name string) (network.Publisher, error)
}

const (
	pageSize = 20
	// wideBreakpoint is the width from which the frame shows its icon rail
	// instead of the bottom navigation bar (matching Solian's kWideScreenWidth).
	wideBreakpoint = 768
)

// timeline owns the Explore page's presentation state: the shared timeline
// query it reads, the friends and featured strips fetched alongside, and where
// the feed is scrolled.
type timeline struct {
	owner *App

	mode  string
	pages *ui.Async[ui.InfinitePages[string, network.TimelinePage]]

	featured     *ui.Signal[[]network.Post]
	friends      *ui.Signal[[]FriendEntry]
	refreshing   *ui.Signal[bool]
	hasItems     *ui.Signal[bool]
	featuredOpen *ui.Signal[bool]
	moreOpen     *ui.Signal[bool]

	scroll *ui.ScrollState
	list   *ui.ListElement[feedRow, string]
	c      *ui.Context

	auxStarted bool
}

// timelineModeFor maps the saved Explore mode to a timeline query key.
func timelineModeFor(mode string) string {
	switch network.TimelineMode(mode) {
	case network.TimelineTop, network.TimelineLatest:
		return mode
	default:
		return string(network.TimelinePersonalized)
	}
}

func newTimeline(owner *App) *timeline {
	return &timeline{
		owner:        owner,
		featured:     ui.NewSignalFunc[[]network.Post](nil, nil),
		friends:      ui.NewSignalFunc[[]FriendEntry](nil, nil),
		refreshing:   ui.NewSignal(false),
		hasItems:     ui.NewSignal(false),
		featuredOpen: ui.NewSignal(true),
		moreOpen:     ui.NewSignal(false),
		scroll:       ui.NewScrollState(),
	}
}

// feedRow is one row of the vertical feed: a spacer around the header and
// bottom bar, the online-friends strip, the featured carousel, or a post.
type feedRowKind uint8

const (
	feedSpacer feedRowKind = iota
	feedFriends
	feedFeatured
	feedPost
	feedDiscovery
	feedPresence
	feedStatus
	feedService
)

type feedRow struct {
	key       string
	kind      feedRowKind
	spacer    float32
	post      network.Post
	featured  []network.Post
	friends   []FriendEntry
	online    int
	discovery *timelineDiscovery
	presence  *timelinePresence
	status    *timelineStatus
	service   *timelineServiceEvent
}

// view makes the Explore page. It fills the Frame's page panel: the feed
// scrolls under the floating header, whose parts turn into pills as the feed
// moves.
func (t *timeline) view() {
	c := ui.Current()
	t.c = c
	t.mode = timelineModeFor(t.owner.Preferences().ExploreMode)
	t.pages = t.owner.queries.timeline.Watch(t.mode)
	t.startAuxFetch()
	t.owner.observeBottomNavScroll(t.scroll)

	wide := func() bool { return t.c.Size().Get().Width >= wideBreakpoint }

	rows := ui.NewMemoFunc(func() []feedRow {
		width := t.c.Size().Get().Width
		isWide := width >= wideBreakpoint
		events := timelineFeedEvents(t.pages.Get())
		featured := t.featured.Get()
		friends := t.friends.Get()
		out := make([]feedRow, 0, len(events)+4)
		// Clear the 64px header band plus the list's 12px gap (76px total).
		out = append(out, feedRow{key: "__top__", kind: feedSpacer, spacer: iui.HeaderHeight})
		if len(friends) > 0 {
			online := 0
			for _, f := range friends {
				if f.Online {
					online++
				}
			}
			out = append(out, feedRow{key: "__friends__", kind: feedFriends, friends: friends, online: online})
		}
		if isWide && len(featured) > 0 {
			out = append(out, feedRow{key: "__featured__", kind: feedFeatured, featured: featured})
		}
		out = append(out, timelineEventRows(events)...)
		if !isWide {
			// Room to scroll the last card above the floating bottom
			// navigation.
			out = append(out, feedRow{
				key:    "__bottom__",
				kind:   feedSpacer,
				spacer: bottomNavHeight + bottomNavGutter,
			})
		}
		return out
	}, nil)

	page := ui.Box().Style(s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Background(iui.Base100)))
	page.Children(func() {
		body := ui.Box().Style(s.Of(s.Width(s.Fill), s.Height(s.Fill)))
		body.Children(func() {
			ui.Errored(func(err error, reset func()) {
				t.errorState(err, reset)
			}, func() {
				ui.Loading(t.skeleton, func() {
					t.syncRefreshing()
					ui.Watch(func() string {
						if err := t.pages.Err(); err != nil {
							return err.Error()
						}
						return ""
					}, func(msg, prev string) {
						if msg != "" && msg != prev && len(t.eventListPeek()) > 0 {
							showSnackbar(t.c, locales.RefreshFailed(msg))
						}
					})
					ui.Show(func() bool { return len(timelineFeedEvents(t.pages.Get())) == 0 }, t.empty, func() {
						t.feed(rows)
					})
				})
			})

			t.header(wide)
		})

		iui.RefreshableView(body, iui.RefreshableOptions{
			State:        t.scroll,
			Refreshing:   t.refreshing,
			OnRefresh:    t.refresh,
			Label:        locales.Refresh(),
			LeadingInset: iui.HeaderHeight,
			Disabled:     func() bool { return !t.hasItems.Get() },
		})

		// Explore entrances popover menu opened from the header's ⋮ button.
		ui.Show(t.moreOpen.Get, func() {
			t.entrancesMenu()
		})
	})
}

func (t *timeline) entrancesMenu() {
	panel := ui.Box().Style(s.Of(
		s.Position(s.Absolute), s.Right(12), s.Top(64), s.Width(216), s.ZIndex(60),
		s.Radius(iui.RadiusCard), s.Background(iui.FrameBg), s.Padding(8),
		s.Shadow(s.BoxShadow{Y: 16, Blur: 40, Spread: -12, Color: s.RGBA(0, 0, 0, 0.5)}),
		floatMotion,
		s.Enter(s.Opacity(0), s.Y(-6), s.Scale(0.96), s.Origin(1, 0)),
		s.Exit(s.Opacity(0), s.Y(-6), s.Scale(0.96), s.Origin(1, 0)),
	))
	panel.Children(func() {
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(2))).Children(func() {
			menuRow := func(label string, icon iui.Icon, onClick func()) {
				btn := ui.ButtonBase().Label(label).Style(s.Of(
					s.Width(s.Fill), s.Height(40), s.Padding(0, 12), s.Gap(10),
					s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Start),
					s.Radius(iui.RadiusControl), s.Background(s.Transparent),
					s.TextColor(iui.BaseContent), s.Font(iui.FontSans), s.FontSize(13.5),
					s.Hover(s.Background(iui.PillBg)),
					s.Pressed(s.Background(iui.Base300)),
				))
				btn.OnClick(func() {
					t.moreOpen.Set(false)
					onClick()
				})
				btn.Children(func() {
					icon.Element(18).Style(s.Of(s.Width(18), s.Height(18), s.TextColor(iui.Dim)))
					ui.Text(label)
				})
			}
			menuRow(locales.CategoriesAndTags(), iui.CategoryIcon, func() { t.owner.openCategories() })
			menuRow(locales.CommunityRealms(), iui.UsersIcon, func() { t.owner.openRealms() })
			menuRow(locales.RandomWalk(), iui.ShuffleIcon, func() { t.owner.openShuffle() })
			menuRow(locales.BrowseFootprints(), iui.BookmarkIcon, func() { t.owner.openBookmarks() })
			menuRow(locales.DraftBox(), iui.DescriptionIcon, func() { t.owner.openDrafts() })
			menuRow(locales.SettingsTitle(), iui.SlidersIcon, func() { t.owner.openSettings() })
		})
	})
}

// feedColumnMaxWidth is the 696 DIP feed column plus its 12 DIP margin on
// each side, so cards stay off the page panel's edges at every width.
const feedColumnMaxWidth = 696 + 2*12

func feedColumn(children func()) ui.Element {
	col := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.MaxWidth(feedColumnMaxWidth), s.Height(s.Fill), s.MinHeight(0),
		s.PaddingX(12),
	))
	col.Children(children)
	return col
}

func (t *timeline) skeleton() {
	host := ui.Box().Style(s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center)))
	host.Children(func() {
		feedColumn(func() {
			ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(96, 0, 0, 0))).Children(func() {
				iui.LoadingSkeleton(iui.SkeletonOptions{Variant: iui.SkeletonFeed, Rows: 4})
			})
		})
	})
}

func (t *timeline) feed(rows *ui.Memo[[]feedRow]) {
	// The feed column is centred at 696 DIPs plus 12 DIPs of horizontal
	// margin on each side, with the header floating over it so rows scroll
	// behind the pills.
	feedHost := ui.Box().Style(s.Of(
		s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center),
		contentMotion, s.Enter(s.Opacity(0)), s.Exit(s.Opacity(0)),
	))
	feedHost.Children(func() {
		feedColumn(func() {
			list := ui.List(rows, func(r feedRow) string { return r.key }, func(r feedRow, _ ui.ListRow) {
				t.feedRow(r)
			}).NearEnd(4).EndReached(func(int) {
				t.loadMore()
			}).Label(locales.ExploreFeed()).Style(s.Of(
				s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0), s.Gap(12), s.Padding(0),
			))
			list.Element.Scrollbars(false)
			list.Element.PullToRefresh(t.refreshing, t.refresh)
			t.list = list
			fade := iui.FadeEdges(list.Element, iui.FadeEdgesOptions{
				State:  t.scroll,
				Extent: 36,
				Color:  iui.Base100,
			})
			fade.Style(s.Of(s.MinHeight(0)))
		})
	})
}

// feedRow draws one row of the vertical feed.
func (t *timeline) feedRow(r feedRow) {
	switch r.kind {
	case feedSpacer:
		ui.Box().Style(s.Height(r.spacer))
	case feedFriends:
		t.friendsStrip(r.friends, r.online)
	case feedFeatured:
		t.featuredSection(r.featured)
	case feedPost:
		t.owner.postCard(r.post)
	case feedDiscovery:
		t.discoveryCard(r.discovery)
	case feedPresence:
		t.presenceCard(r.presence)
	case feedStatus:
		t.statusCard(r.status)
	case feedService:
		t.serviceEventCard(r.service)
	}
}

// featuredSection is Solian's PostFeaturedList: a collapsible card holding a
// horizontal snapping strip of curated featured posts from /sphere/posts/featured.
// Toggling it only collapses or expands the featured strip, never the main feed.
func (t *timeline) featuredSection(posts []network.Post) {
	card := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Radius(iui.RadiusCard),
		s.Background(iui.CardBg), s.Overflow(s.Clip),
	))
	card.Children(func() {
		btn := ui.ButtonBase().Label(locales.FeaturedPosts()).Style(s.Of(
			s.Direction(s.Horizontal), s.Width(s.Fill), s.Height(46), s.Gap(8),
			s.Align(s.Center), s.Padding(0, 18), s.NoShrink(true),
			s.Background(s.Transparent), s.TextColor(iui.BaseContent),
			s.Font(iui.FontSans),
			s.Hover(s.Background(iui.CardBgHover)),
			s.Pressed(s.Background(iui.PillBg)),
			ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: iui.DurationBase, Ease: iui.EaseOut}, Colors: true}),
		))
		btn.OnClick(func() { t.featuredOpen.Set(!t.featuredOpen.Peek()) })
		btn.Children(func() {
			iui.HighlightIcon.Element(20).Style(s.Of(s.Width(20), s.Height(20), s.TextColor(iui.Primary)))
			ui.Text(locales.FeaturedPosts()).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(15.5), s.FontWeight(s.Bold),
				s.TextColor(iui.BaseContent), s.NoWrap(true),
			))
			ui.Box().Style(s.Grow(1))
			iui.ChevronIcon.Element(20).Style(s.Of(s.Width(20), s.Height(20), s.TextColor(iui.BaseContent),
				s.Dynamic(func() s.Attr {
					if t.featuredOpen.Get() {
						return s.Rotate(180)
					}
					return s.Rotate(0)
				}),
				ui.Animate(&ui.Transition{
					Animation: ui.Animation{Duration: iui.DurationBase, Ease: iui.EaseOut},
					Pose:      true,
				})))
		})

		ui.Show(t.featuredOpen.Get, func() {
			strip := ui.Box().Style(s.Of(s.Width(s.Fill), s.PaddingBottom(12)))
			strip.Children(func() {
				iui.HScroll(iui.HScrollOptions{
					Gap:       12,
					PaddingX:  12,
					PaddingY:  2,
					Extent:    28,
					Step:      332,
					Color:     iui.CardBg,
					PrevLabel: locales.ScrollFeaturedPrev(),
					NextLabel: locales.ScrollFeaturedNext(),
					Content: func() {
						for _, fp := range posts {
							t.owner.featuredPostCard(fp)
						}
					},
				})
			})
		})
	})
}

// friendsStrip is the horizontal online-friends card at the top of the feed.
func (t *timeline) friendsStrip(friends []FriendEntry, online int) {
	card := ui.Box().Style(s.Of(
		s.Width(s.Fill), s.Height(84), s.Radius(iui.RadiusCard),
		s.Background(iui.CardBg), s.Overflow(s.Clip),
	))
	card.Children(func() {
		iui.HScroll(iui.HScrollOptions{
			Gap:       2,
			PaddingX:  10,
			PaddingY:  9,
			Extent:    32,
			Step:      240,
			Color:     iui.CardBg,
			PrevLabel: locales.ScrollFriendsPrev(),
			NextLabel: locales.ScrollFriendsNext(),
			Content: func() {
				onlineTile(online)
				for _, f := range friends {
					t.friendTile(f)
				}
			},
		})
	})
}

func onlineTile(count int) {
	item := ui.Column().Style(s.Of(
		s.Width(64), s.Height(66), s.Align(s.Center), s.Gap(4), s.NoShrink(true),
	))
	item.Children(func() {
		holder := ui.Box().Style(s.Of(
			s.Width(48), s.Height(48), s.Align(s.Center), s.Justify(s.Center),
		))
		holder.Children(func() {
			circle := ui.Box().Style(s.Of(
				s.Width(44), s.Height(44), s.Radius(22), s.Background(iui.FabBg.Alpha(0.75)),
				s.Align(s.Center), s.Justify(s.Center), s.TextColor(iui.FabInk),
			))
			circle.Children(func() {
				iui.UsersIcon.Element(22).Style(s.Of(s.Width(22), s.Height(22), s.TextColor(iui.FabInk)))
			})
			if count > 0 {
				badge := ui.Box().Style(s.Of(
					s.Position(s.Absolute), s.Top(0), s.Right(0),
					s.MinWidth(16), s.Height(16), s.Padding(0, 4), s.Radius(8),
					s.Background(iui.Online), s.TextColor(s.Hex("#ffffff")),
					s.BorderWidth(1.5), s.BorderColor(iui.CardBg),
					s.Align(s.Center), s.Justify(s.Center),
					s.Font(iui.FontSans), s.FontSize(9.5), s.FontWeight(s.Bold),
				)).Label(locales.OnlineFriendsCount(count))
				badge.Children(func() { ui.Text(strconv.Itoa(count)) })
			}
		})
		ui.Text(locales.OnlineFriends()).Style(s.Of(
			s.Font(iui.FontSans), s.FontSize(11), s.FontWeight(s.Semibold),
			s.TextColor(iui.Primary), s.SingleLine(true), s.TextAlign(s.Center),
		))
	})
}

func (t *timeline) friendTile(f FriendEntry) {
	pub := f.Publisher
	name := pub.DisplayName()
	item := ui.Column().Style(s.Of(
		s.Width(64), s.Height(66), s.Align(s.Center), s.Gap(4), s.NoShrink(true),
	))
	item.Children(func() {
		holder := ui.Box().Style(s.Of(
			s.Width(48), s.Height(48), s.Align(s.Center), s.Justify(s.Center),
		))
		holder.Children(func() {
			ui.Box().Style(s.Of(s.Width(44), s.Height(44), s.Radius(22), s.Overflow(s.Clip))).Children(func() {
				remoteAvatar(name, network.PublisherAvatarURL(t.owner.server, pub), iui.AvatarOptions{Size: iui.AvatarLg})
			})
			dot := ui.Box().Style(s.Of(
				s.Position(s.Absolute), s.Right(0), s.Bottom(0),
				s.Width(15), s.Height(15), s.Radius(7.5),
				s.BorderWidth(2), s.BorderColor(iui.Base100),
			))
			if f.Online {
				dot.Style(s.Background(iui.Online))
			} else {
				dot.Style(s.Background(iui.Line))
			}
		})
		nameColor := iui.BaseContent.Alpha(0.70)
		if f.Online {
			nameColor = iui.BaseContent.Alpha(0.95)
		}
		accountNameForPublisher(pub, s.Of(
			s.Font(iui.FontSans), s.FontSize(11), s.TextColor(nameColor),
			s.SingleLine(true), s.TextAlign(s.Center), s.Width(62),
		)).Tooltip(name)
	})
}

// remoteAvatar shows the picture at url over the IslandUI initials avatar,
// keeping the initials until the picture lands. The caller sizes the box.
func remoteAvatar(name, url string, opts iui.AvatarOptions) ui.Element {
	host := ui.Box().Style(s.Of(s.Width(s.Fill), s.Height(s.Fill)))
	if url == "" {
		host.Children(func() { iui.UserAvatar(name, nil, opts) })
		return host
	}
	src := netimage.Load(url, netimage.Options{MaxSide: 160})
	host.Children(func() {
		ui.Dynamic(func() {
			var bm *ui.Bitmap
			if v := src.Get(); v != nil {
				if b, ok := v.(*ui.Bitmap); ok {
					bm = b
				}
			}
			iui.UserAvatar(name, bm, opts)
		})
	})
	return host
}

var headerMotion = ui.Animate(&ui.Transition{
	Animation:    ui.Animation{Duration: iui.DurationBase, Ease: iui.EaseOut},
	Colors:       true,
	Radius:       true,
	Shadow:       true,
	Opacity:      true,
	Pose:         true,
	ExitDuration: iui.DurationFast,
	ExitEase:     iui.EaseIn,
})

var floatMotion = ui.Animate(&ui.Transition{
	Animation:    ui.Animation{Duration: iui.DurationBase, Ease: iui.EaseOut},
	Opacity:      true,
	Pose:         true,
	Position:     true,
	ExitDuration: iui.DurationFast,
	ExitEase:     iui.EaseIn,
})

var contentMotion = ui.Animate(&ui.Transition{
	Animation:    ui.Animation{Duration: iui.DurationBase, Ease: iui.EaseOut},
	Opacity:      true,
	ExitDuration: iui.DurationFast,
	ExitEase:     iui.EaseIn,
})

var pillShadow = s.BoxShadow{Y: 6, Blur: 18, Spread: -6, Color: s.RGBA(0, 0, 0, 0.35)}

// header is the Explore page's floating header: plain controls at the top,
// turning into dark pills once the feed scrolls under them.
func (t *timeline) header(wide func() bool) {
	scrolled := func() bool { return t.scroll.Y() > 12 }
	bar := ui.Box().Style(s.Of(
		s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0),
		s.Height(iui.HeaderHeight), s.ZIndex(40),
		s.Padding(12, 12, 4, 12),
	)).PassThrough(true)
	bar.Children(func() {
		row := ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Width(s.Fill), s.Height(s.Fill),
			s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8),
		))
		row.Children(func() {
			left := ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4), s.MinWidth(0),
			))
			left.Children(func() {
				ui.Show(func() bool { return !wide() }, func() {
					btn := ui.ButtonBase().Label(locales.OpenNavigation()).Tooltip(locales.OpenNavigation()).
						TooltipPlacement(ui.Placement{Side: ui.SideBottom, Align: s.Center, Offset: 6}).
						Style(s.Of(
							s.Width(48), s.Height(48), s.NoShrink(true), s.Radius(24),
							s.Align(s.Center), s.Justify(s.Center),
							s.Background(s.Transparent), s.TextColor(iui.BaseContent),
							s.Hover(s.Background(iui.PillBg)),
							s.Pressed(s.Background(iui.Base300)),
							s.When(scrolled, s.Background(iui.FrameBg), s.Shadow(pillShadow)),
							headerMotion,
							s.Enter(s.Opacity(0), s.Scale(0.9)),
							s.Exit(s.Opacity(0), s.Scale(0.9)),
						))
					btn.OnClick(func() {
						t.owner.menuOpen.Set(!t.owner.menuOpen.Peek())
					})
					btn.Children(func() {
						iui.MenuIcon.Element(22).Style(s.Of(s.Width(22), s.Height(22), s.TextColor(iui.BaseContent)))
					})
				})

				// The pill keeps its padding in the flat state too, so the flat
				// and pill looks animate by color, radius and shadow alone and
				// the title never jumps sideways.
				title := ui.Row().Style(s.Of(
					s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8),
					s.Height(48), s.Width(s.Fit), s.NoShrink(true),
					s.PaddingX(16), s.Radius(iui.RadiusCapsule), s.Background(s.Transparent),
					s.When(scrolled, s.Background(iui.FrameBg), s.Shadow(pillShadow)),
					headerMotion,
				))
				title.Children(func() {
					iui.CompassIcon.Element(20).Style(s.Of(s.Width(20), s.Height(20), s.NoShrink(true), s.TextColor(iui.BaseContent)))
					ui.Text(locales.NavExplore()).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(16), s.FontWeight(s.Semibold),
						s.LineHeight(1.2), s.LetterSpacing(-0.1), s.TextColor(iui.BaseContent),
						s.NoWrap(true),
					))
				})
			})

			right := ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(2),
				s.Height(48), s.Radius(iui.RadiusCapsule), s.Background(s.Transparent),
				s.Padding(0, 4),
				s.When(scrolled, s.Background(iui.FrameBg), s.Shadow(pillShadow)),
				headerMotion,
			))
			right.Children(func() {
				headerIcon(locales.MoreOptions(), iui.MoreVerticalIcon, func() {
					t.moreOpen.Set(!t.moreOpen.Peek())
				})
				headerIcon(locales.Filter(), iui.SlidersIcon, func() {
					t.owner.openCategories()
				})
			})
		})
	})
}

func headerIcon(label string, icon iui.Icon, onClick func()) ui.Element {
	btn := ui.ButtonBase().Label(label).Tooltip(label).
		TooltipPlacement(ui.Placement{Side: ui.SideBottom, Align: s.Center, Offset: 6}).
		Style(s.Of(
			s.Width(40), s.Height(40), s.NoShrink(true), s.Radius(20),
			s.Align(s.Center), s.Justify(s.Center),
			s.Background(s.Transparent), s.TextColor(iui.BaseContent),
			s.Hover(s.Background(iui.PillBg)),
			s.Pressed(s.Background(iui.Base300)),
			headerMotion,
		))
	if onClick != nil {
		btn.OnClick(onClick)
	}
	btn.Children(func() {
		icon.Element(21).Style(s.Of(s.Width(21), s.Height(21), s.TextColor(iui.BaseContent)))
	})
	return btn
}

// empty is the state when the timeline loaded and has no items: a refresh
// failure that still has a stale error beside the kept (empty) pages shows
// the failed state with a retry instead.
func (t *timeline) empty() {
	ui.Box().Style(s.Of(
		s.Grow(1), s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center),
		contentMotion, s.Enter(s.Opacity(0)), s.Exit(s.Opacity(0)),
	)).Children(func() {
		ui.Dynamic(func() {
			if err := t.pages.Err(); err != nil {
				iui.EmptyState(iui.EmptyStateOptions{
					Icon:  iui.WarningIcon,
					Title: locales.FailedExplore(),
					Body:  err.Error(),
					Action: func() {
						iui.ButtonPrimary(locales.Retry(), iui.ButtonOptions{
							Size:    iui.SizeSmall,
							OnClick: t.refresh,
						})
					},
				})
				return
			}
			iui.EmptyState(iui.EmptyStateOptions{
				Icon:  iui.SunIcon,
				Title: locales.EmptyExploreTitle(),
				Body:  locales.EmptyExploreBody(),
				Action: func() {
					iui.Button(locales.Refresh(), iui.ButtonOptions{
						Size:    iui.SizeSmall,
						OnClick: t.refresh,
					})
				},
			})
		})
	})
}

// errorState is the Errored fallback for a first load that failed.
func (t *timeline) errorState(err error, reset func()) {
	ui.Box().Style(s.Of(
		s.Grow(1), s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center),
		contentMotion, s.Enter(s.Opacity(0)), s.Exit(s.Opacity(0)),
	)).Children(func() {
		iui.EmptyState(iui.EmptyStateOptions{
			Icon:  iui.WarningIcon,
			Title: locales.FailedExplore(),
			Body:  err.Error(),
			Action: func() {
				iui.ButtonPrimary(locales.Retry(), iui.ButtonOptions{
					Size:    iui.SizeSmall,
					OnClick: reset,
				})
			},
		})
	})
}

// syncRefreshing mirrors the timeline query's pending state into the signal
// RefreshableView and PullToRefresh read, so the spinner stays up until the
// refetch lands (or fails to).
func (t *timeline) syncRefreshing() {
	type refreshState struct{ refreshing, hasItems bool }
	ui.Watch(func() refreshState {
		pages := t.pages.Get()
		return refreshState{
			refreshing: ui.IsPending(func() { t.pages.Get() }),
			hasItems:   len(timelineFeedEvents(pages)) > 0,
		}
	}, func(st, _ refreshState) {
		t.refreshing.Set(st.refreshing)
		t.hasItems.Set(st.hasItems)
	})
}

// refresh revalidates the timeline in place: the feed keeps its rows and the
// refreshing signal stays up until the first page lands or fails.
func (t *timeline) refresh() {
	t.owner.queries.timeline.Invalidate(t.mode)
}

func (t *timeline) loadMore() {
	t.owner.queries.timeline.LoadMore(t.mode)
}

// startAuxFetch loads the friends strip and featured carousel once. They are
// decorative, so they stay separate signals: a slow friends request must not
// hold the feed behind Loading.
func (t *timeline) startAuxFetch() {
	if t.auxStarted {
		return
	}
	t.auxStarted = true
	src := t.owner.querySource()
	ctx := context.Background()
	if fs, ok := src.(FriendsSource); ok {
		go func() {
			friends, err := fs.ListFriends(ctx)
			if err != nil {
				return
			}
			t.c.Post(func() { t.friends.Set(friends) })
		}()
	}
	if fs, ok := src.(FeaturedSource); ok {
		go func() {
			featured, err := fs.ListFeaturedPosts(ctx)
			if err != nil {
				return
			}
			t.c.Post(func() { t.featured.Set(featured) })
		}()
	}
}

// timelineEventsOf flattens the loaded cursor pages into feed items, dropping
// the server's empty sentinel, malformed entries and repeats across pages.
func timelineFeedEvents(pages ui.InfinitePages[string, network.TimelinePage]) []network.TimelineEvent {
	var out []network.TimelineEvent
	var seen map[string]struct{}
	for _, page := range pages.Pages {
		for _, ev := range timelinePageItems(page) {
			if seen == nil {
				seen = map[string]struct{}{}
			}
			if _, ok := seen[ev.ID]; ok {
				continue
			}
			seen[ev.ID] = struct{}{}
			out = append(out, ev)
		}
	}
	return out
}

// eventListPeek reads the loaded events without subscribing, for handlers
// and the refresh pill's Disabled check.
func (t *timeline) eventListPeek() []network.TimelineEvent {
	if t.pages == nil {
		return nil
	}
	return timelineFeedEvents(t.pages.Peek())
}

// hasMorePeek says whether the cursor pages have another page, for tests.
func (t *timeline) hasMorePeek() bool {
	if t.pages == nil {
		return false
	}
	return t.pages.Peek().HasMore
}

// timelinePageItems drops the server's empty sentinel and malformed entries
// before they reach the feed.
func timelinePageItems(page network.TimelinePage) []network.TimelineEvent {
	out := make([]network.TimelineEvent, 0, len(page.Items))
	for _, ev := range page.Items {
		if ev.ID == "" || ev.Type == "empty" {
			continue
		}
		out = append(out, ev)
	}
	return out
}

// pageHasMore says whether another page follows the one that covered offset
// through offset+len(page.Posts). X-Total is authoritative when present; a
// server that sends none is assumed to have more while pages come full.
func pageHasMore(page network.Page, offset, take int) bool {
	if page.Total > 0 {
		return offset+len(page.Posts) < page.Total
	}
	return len(page.Posts) >= take
}

// scrollTop returns to the top of the feed, for the navigation's Explore
// item.
func (t *timeline) scrollTop() {
	if t.list != nil && t.list.Valid() {
		t.list.ScrollTo(0, s.Start, ui.Smooth)
	}
}
