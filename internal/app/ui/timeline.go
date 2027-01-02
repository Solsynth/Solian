package ui

import (
	"context"
	"maps"
	"strconv"
	"time"

	"solian/internal/app/store"
	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf/blueprints/iui"
	"src.solsynth.dev/islandui/iuf/icons"
	s "src.solsynth.dev/islandui/iuf/style"
	"src.solsynth.dev/islandui/iuf/ui"
	"src.solsynth.dev/islandui/iuf/ui/netimage"
)

// The base source interfaces live in the store package; these aliases keep
// the app's optional source declarations and tests concise.
type (
	PostSource     = store.PostSource
	TimelineSource = store.TimelineSource
	Source         = store.Source
)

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
	configOpen   *ui.Signal[bool]

	scroll *ui.ScrollState
	list   *ui.ListElement[feedRow, string]
	c      *ui.Context

	lookup     timelineLookup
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
		configOpen:   ui.NewSignal(false),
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

// Equal avoids ui.List's reflect.DeepEqual fallback over full network.Post graphs.
func (r feedRow) Equal(other feedRow) bool {
	if r.key != other.key || r.kind != other.kind {
		return false
	}
	switch r.kind {
	case feedSpacer:
		return r.spacer == other.spacer
	case feedFriends:
		if r.online != other.online || len(r.friends) != len(other.friends) {
			return false
		}
		for i := range r.friends {
			a, b := r.friends[i], other.friends[i]
			if a.Online != b.Online || (a.Publisher == nil) != (b.Publisher == nil) {
				return false
			}
			if a.Publisher != nil && a.Publisher.ID != b.Publisher.ID {
				return false
			}
		}
		return true
	case feedFeatured:
		if len(r.featured) != len(other.featured) {
			return false
		}
		for i := range r.featured {
			if r.featured[i].ID != other.featured[i].ID || !equalTimePtr(r.featured[i].EditedAt, other.featured[i].EditedAt) {
				return false
			}
		}
		return true
	case feedPost:
		a, b := r.post, other.post
		return a.ID == b.ID &&
			a.RepliesCount == b.RepliesCount &&
			a.IsBookmarked == b.IsBookmarked &&
			a.Content == b.Content &&
			len(a.Attachments) == len(b.Attachments) &&
			equalTimePtr(a.EditedAt, b.EditedAt) &&
			maps.Equal(a.ReactionsCount, b.ReactionsCount)
	case feedDiscovery:
		return r.discovery == other.discovery
	case feedPresence:
		return r.presence == other.presence
	case feedStatus:
		return r.status == other.status
	case feedService:
		if r.service == other.service {
			return true
		}
		if r.service == nil || other.service == nil {
			return false
		}
		return r.service.accountID == other.service.accountID &&
			r.service.eventType == other.service.eventType &&
			r.service.totalCount() == other.service.totalCount()
	default:
		return false
	}
}

func equalTimePtr(a, b *time.Time) bool {
	if a == nil || b == nil {
		return a == b
	}
	return a.Equal(*b)
}

// view makes the Explore page. It fills the Frame's page panel: the feed
// scrolls under the floating header, whose parts turn into pills as the feed
// moves.
func (t *timeline) view() {
	c := ui.Current()
	t.c = c
	t.startAuxFetch()
	t.owner.observeBottomNavScroll(t.scroll)
	ui.DynamicOn(func() string {
		return timelineModeFor(t.owner.prefs.Get().ExploreMode)
	}, func(mode string) {
		t.mode = mode
		t.pages = t.owner.queries.Timeline.Watch(mode)
		t.pageView(c)
	})
	t.configDialog()
}

func (t *timeline) pageView(c *ui.Context) {
	wide := ui.NewMemo(func() bool { return c.Size().Get().Width >= wideBreakpoint })
	replyPreviews := newReplyPreviewCache()
	rowCache := newTimelineEventRowCache()

	rows := ui.NewMemoFunc(func() []feedRow {
		isWide := wide.Get()
		events := timelineFeedEvents(t.pages.Get())
		events = filterExcludedTimelineEvents(events, t.owner.Preferences().ExploreExcludedEvents)
		featured := t.featured.Get()
		friends := t.friends.Get()
		out := make([]feedRow, 0, len(events)+4)
		// Clear the header band plus the list's 12px gap.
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
		out = append(out, timelineEventRowsCached(events, rowCache)...)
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

	page := ui.Box().Style(s.Of(s.Width(s.Fill), s.Height(s.Fill)))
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
						t.feed(rows, replyPreviews)
					})
				})
			})

			t.header(wide.Get)
		})

		iui.RefreshableView(body, iui.RefreshableOptions{
			State:        t.scroll,
			Refreshing:   t.refreshing,
			OnRefresh:    t.refresh,
			Label:        locales.Refresh(),
			LeadingInset: iui.HeaderHeight,
			Disabled:     func() bool { return !t.hasItems.Get() },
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

func (t *timeline) feed(rows *ui.Memo[[]feedRow], replyPreviews *replyPreviewCache) {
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
				t.feedRow(r, replyPreviews)
			}).NearEnd(4).EndReached(func(int) {
				t.loadMore()
			}).Label(locales.ExploreFeed()).Style(s.Of(
				s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0), s.Gap(12), s.Padding(0),
			))
			list.Element.Scrollbars(ui.ScrollbarHidden)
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
func (t *timeline) feedRow(r feedRow, replyPreviews *replyPreviewCache) {
	switch r.kind {
	case feedSpacer:
		ui.Box().Style(s.Height(r.spacer))
	case feedFriends:
		t.friendsStrip(r.friends, r.online)
	case feedFeatured:
		t.featuredSection(r.featured, replyPreviews)
	case feedPost:
		t.owner.postCard(r.post, replyPreviews)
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
func (t *timeline) featuredSection(posts []network.Post, replyPreviews *replyPreviewCache) {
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
			iui.GlyphIcon(icons.MaterialHighlight).Element(20).Style(s.Of(s.Width(20), s.Height(20), s.TextColor(iui.Primary)))
			ui.Text(locales.FeaturedPosts()).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(15.5), s.FontWeight(s.Bold),
				s.TextColor(iui.BaseContent), s.NoWrap(true),
			))
			ui.Box().Style(s.Grow(1))
			iui.GlyphIcon(icons.MaterialExpandMore).Element(20).Style(s.Of(s.Width(20), s.Height(20), s.TextColor(iui.BaseContent),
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
			strip := ui.Box().Style(s.Of(
				s.Width(s.Fill), s.PaddingBottom(12),
				iui.CollapseMotion,
				s.Enter(s.Collapse(true), s.Opacity(0)),
				s.Exit(s.Collapse(true), s.Opacity(0)),
			))
			strip.Children(func() {
				iui.HScroll(iui.HScrollOptions{
					Gap:       12,
					PaddingX:  12,
					PaddingY:  2,
					Align:     s.Start,
					Extent:    28,
					Step:      332,
					Color:     iui.CardBg,
					PrevLabel: locales.ScrollFeaturedPrev(),
					NextLabel: locales.ScrollFeaturedNext(),
					Content: func() {
						for _, fp := range posts {
							t.owner.featuredPostCard(fp, replyPreviews)
						}
					},
				}).Style(s.Of(s.MaxHeight(480)))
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
				iui.GlyphIcon(icons.MaterialGroup).Element(22).Style(s.Of(s.Width(22), s.Height(22), s.TextColor(iui.FabInk)))
			})
			if count > 0 {
				badge := ui.Box().Style(s.Of(
					s.Position(s.Absolute), s.Top(0), s.Right(0),
					s.MinWidth(16), s.Height(16), s.Padding(0, 4), s.Radius(8),
					s.Background(iui.Online), s.TextColor(s.Hex("#ffffff")),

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
			dotColor := iui.Line
			if f.Online {
				dotColor = iui.Online
			}
			iui.AvatarWithStatus(func() {
				ui.Box().Style(s.Of(s.Width(44), s.Height(44), s.Radius(22), s.Overflow(s.Clip))).Children(func() {
					remoteAvatar(name, network.PublisherAvatarURL(t.owner.session.Server, pub), iui.AvatarOptions{Size: iui.AvatarLg, Blurhash: network.PublisherAvatarBlurHash(pub)})
				})
			}, iui.AvatarStatusOptions{
				Size: 44, Color: dotColor, BadgeSize: 13, Right: -2, Bottom: -2,
			})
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

// remoteAvatar shows the picture at url inside the IslandUI avatar. When url
// is set and the picture is still loading, it shows Blurhash (or the avatar
// fill) instead of initials; initials only show when no picture URL exists.
func remoteAvatar(name, url string, opts iui.AvatarOptions) ui.Element {
	host := ui.Box().Style(s.Of(
		s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center),
	))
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
			cur := opts
			if bm == nil {
				cur.Loading = true
			}
			iui.UserAvatar(name, bm, cur)
		})
	})
	return host
}

var (
	headerMotion  = iui.HeaderMotion
	floatMotion   = iui.FloatMotion
	contentMotion = iui.ContentMotion
)

var pillShadow = s.BoxShadow{
	Y: 4, Blur: 14, Spread: -4,
	Color: s.LightDark(s.RGBA(20, 18, 28, 0.10), s.RGBA(0, 0, 0, 0.40)),
}

// header is the Explore page's floating split pill header: plain controls at
// the top, turning into dark pills once the feed scrolls under them.
func (t *timeline) header(wide func() bool) {
	scrolled := func() bool { return t.scroll.Y() > 12 }
	iui.PillHeader(iui.PillHeaderOptions{
		Title:    locales.NavExplore(),
		Icon:     iui.GlyphIcon(icons.MaterialExplore),
		Floating: true,
		Surfaced: scrolled,
		ShowLeading: func() bool {
			return !wide()
		},
		Leading: func() {
			iui.PillNavButton(locales.OpenNavigation(), iui.GlyphIcon(icons.MaterialMenu), func() {
				t.owner.shell.menuOpen.Set(!t.owner.shell.menuOpen.Peek())
			})
		},
		Trailing: func() {
			more := headerIcon(locales.MoreOptions(), iui.GlyphIcon(icons.MaterialMoreVert), func() {
				t.moreOpen.Set(!t.moreOpen.Peek())
			})
			iui.Sheet(more, t.moreOpen, []iui.SheetItem{
				{Label: locales.CategoriesAndTags(), Icon: iui.GlyphIcon(icons.MaterialCategory), OnClick: func() { t.owner.openCategories() }},
				{Label: locales.CommunityRealms(), Icon: iui.GlyphIcon(icons.MaterialGroup), OnClick: func() { t.owner.openRealms() }},
				{Label: locales.RandomWalk(), Icon: iui.GlyphIcon(icons.MaterialShuffle), OnClick: func() { t.owner.openShuffle() }},
				{Label: locales.BrowseFootprints(), Icon: iui.FilledGlyphIcon(icons.MaterialBookmark), OnClick: func() { t.owner.openBookmarks() }},
				{Label: locales.DraftBox(), Icon: iui.GlyphIcon(icons.MaterialDescription), OnClick: func() { t.owner.openDrafts() }},
				{Label: locales.SettingsTitle(), Icon: iui.GlyphIcon(icons.MaterialTune), OnClick: func() { t.owner.openSettings() }},
			}, iui.SheetOptions{Label: locales.MoreOptions()})
			headerIcon(locales.ExploreConfig(), iui.GlyphIcon(icons.MaterialSettings), func() {
				t.configOpen.Set(true)
			})
		},
	})
}

// headerIcon draws a header's trailing action button. Header actions use the
// rounded FILL 1 glyphs, so every icon they pass is filled here.
func headerIcon(label string, icon iui.Icon, onClick func()) ui.Element {
	return iui.PillHeaderAction(label, icon.Filled(), onClick)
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
					Icon:  iui.GlyphIcon(icons.MaterialWarning),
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
				Icon:  iui.GlyphIcon(icons.MaterialLightMode),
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
			Icon:  iui.GlyphIcon(icons.MaterialWarning),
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
	t.owner.queries.Timeline.Invalidate(t.mode)
}

func (t *timeline) loadMore() {
	t.owner.queries.Timeline.LoadMore(t.mode)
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
