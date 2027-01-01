package app

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"solian/assets"
	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf/blueprints/iui"
	"src.solsynth.dev/islandui/iuf/icons"
	s "src.solsynth.dev/islandui/iuf/style"
	"src.solsynth.dev/islandui/iuf/ui"
)

// DashboardSource optionally supplies the check-in, daily quote, countdown,
// friends overview, unread notification count, and weather endpoints used by
// Solian's DashboardScreen. *network.Client implements all of these.
type DashboardSource interface {
	GetCheckInResultToday(ctx context.Context) (*network.CheckInResult, error)
	CheckIn(ctx context.Context) (*network.CheckInResult, error)
	GetRandomFortuneSaying(ctx context.Context) (network.FortuneSaying, error)
	ListEventCountdowns(ctx context.Context, includeNotableDays bool) ([]network.EventCountdownItem, error)
	ListFriendsOverview(ctx context.Context, includeOffline bool) ([]network.FriendOverviewItem, error)
	GetNotificationUnreadCount(ctx context.Context) (int, error)
	FetchWeather(ctx context.Context) (network.WeatherSnapshot, error)
}

// ChatSummarySource optionally supplies per-room unread counts and last messages.
type ChatSummarySource interface {
	GetChatSummary(ctx context.Context) (map[string]network.ChatSummary, error)
}

// DashboardConfig matches Solian's DashboardConfig & DashboardLayout.
type DashboardConfig struct {
	VerticalLayouts         []string `json:"vertical_layouts"`
	HorizontalLayouts       []string `json:"horizontal_layouts"`
	ShowClockAndCountdown   bool     `json:"show_clock_and_countdown"`
	CountdownIncludeNotable bool     `json:"countdown_include_notable_days"`
}

// defaultDashboardCardLayouts matches DashboardLayout.defaultCardLayouts in
// Solian's lib/misc/dashboard/dashboard_layout.dart verbatim.
var defaultDashboardCardLayouts = []string{
	"checkIn",
	"weather",
	"fortuneCard",
	"postFeatured",
	"friendsOverview",
	"notifications",
	"chatList",
	"fortuneGraph",
}

var legacyDashboardColumns = map[string][]string{
	"activityColumn": {"checkIn", "fortuneGraph", "fortuneCard"},
	"postsColumn":    {"postFeatured"},
	"socialColumn":   {"friendsOverview", "notifications"},
	"chatsColumn":    {"chatList"},
}

func defaultDashboardConfig() DashboardConfig {
	return DashboardConfig{
		VerticalLayouts:         slices.Clone(defaultDashboardCardLayouts),
		HorizontalLayouts:       slices.Clone(defaultDashboardCardLayouts),
		ShowClockAndCountdown:   true,
		CountdownIncludeNotable: true,
	}
}

func resolveDashboardCardLayouts(layouts []string) []string {
	src := layouts
	if len(src) == 0 {
		src = defaultDashboardCardLayouts
	}
	out := make([]string, 0, len(src))
	seen := make(map[string]bool, len(src))
	for _, id := range src {
		if expanded, ok := legacyDashboardColumns[id]; ok {
			for _, sub := range expanded {
				if sub != "accountUnactivated" && !seen[sub] {
					seen[sub] = true
					out = append(out, sub)
				}
			}
			continue
		}
		if id != "accountUnactivated" && !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out
}

func (a *App) dashboardConfigPath() string {
	if a.session.path != "" {
		return filepath.Join(filepath.Dir(a.session.path), "dashboard.json")
	}
	return ""
}

func (a *App) loadDashboardConfig() DashboardConfig {
	cfg := defaultDashboardConfig()
	p := a.dashboardConfigPath()
	if p == "" {
		return cfg
	}
	raw, err := os.ReadFile(p)
	if err != nil {
		return cfg
	}
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return defaultDashboardConfig()
	}
	cfg.VerticalLayouts = resolveDashboardCardLayouts(cfg.VerticalLayouts)
	cfg.HorizontalLayouts = resolveDashboardCardLayouts(cfg.HorizontalLayouts)
	return cfg
}

func (a *App) saveDashboardConfig(cfg DashboardConfig) {
	p := a.dashboardConfigPath()
	if p == "" {
		return
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return
	}
	raw, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return
	}
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return
	}
	_ = os.Rename(tmp, p)
}

// dashboardState holds the live signals and async loaders for DashboardScreen.
type dashboardState struct {
	app *App
	c   *ui.Context
	ctx context.Context

	now    *ui.Signal[time.Time]
	config *ui.Signal[DashboardConfig]

	checkIn        *ui.Signal[*network.CheckInResult]
	checkInLoading *ui.Signal[bool]
	checkInErr     *ui.Signal[string]
	checkingIn     *ui.Signal[bool]

	fortune        *ui.Signal[*network.FortuneSaying]
	fortuneLoading *ui.Signal[bool]
	fortuneErr     *ui.Signal[string]

	countdowns        *ui.Signal[[]network.EventCountdownItem]
	countdownsLoading *ui.Signal[bool]
	countdownsErr     *ui.Signal[string]

	weather        *ui.Signal[*network.WeatherSnapshot]
	weatherLoading *ui.Signal[bool]
	weatherErr     *ui.Signal[string]

	friends        *ui.Signal[[]network.FriendOverviewItem]
	friendsLoading *ui.Signal[bool]
	friendsLoaded  *ui.Signal[bool]

	notifs        *ui.Signal[[]network.Notification]
	notifsLoading *ui.Signal[bool]
	notifsErr     *ui.Signal[string]
	notifUnread   *ui.Signal[int]

	rooms        *ui.Signal[[]network.ChatRoom]
	chatSummary  *ui.Signal[map[string]network.ChatSummary]
	roomsLoading *ui.Signal[bool]
	roomsErr     *ui.Signal[string]

	featured        *ui.Signal[[]network.Post]
	featuredLoading *ui.Signal[bool]
	featuredErr     *ui.Signal[string]
	featuredIdx     *ui.Signal[int]

	customizeOpen     *ui.Signal[bool]
	weatherDetailOpen *ui.Signal[bool]
	friendsSheetOpen  *ui.Signal[bool]
	oracleSheetOpen   *ui.Signal[bool]
}

func (st *dashboardState) fetchWeather() {
	ds, ok := st.app.session.source.(DashboardSource)
	if !ok {
		st.weatherLoading.Set(false)
		st.weatherErr.Set(locales.WeatherLoadFailed())
		return
	}
	st.weatherLoading.Set(true)
	st.weatherErr.Set("")
	go func() {
		snap, err := ds.FetchWeather(st.ctx)
		st.c.Post(func() {
			st.weatherLoading.Set(false)
			if err != nil {
				st.weatherErr.Set(err.Error())
				return
			}
			cp := snap
			st.weather.Set(&cp)
		})
	}()
}

func (st *dashboardState) performCheckIn() {
	ds, ok := st.app.session.source.(DashboardSource)
	if !ok || st.checkingIn.Peek() {
		return
	}
	st.checkingIn.Set(true)
	go func() {
		res, err := ds.CheckIn(st.ctx)
		st.c.Post(func() {
			st.checkingIn.Set(false)
			if err != nil {
				showSnackbar(st.c, err.Error())
				return
			}
			st.checkInErr.Set("")
			st.checkIn.Set(res)
			st.oracleSheetOpen.Set(true)
		})
	}()
}

// dashboardPage is a 1:1 port of Solian's DashboardScreen (lib/misc/dashboard/dash.dart):
//   - No header pill on desktop; narrow windows float only a glass hamburger at top-left.
//   - Signed out: strictly the centered _UnauthorizedCard with hello.webp mascot.
//   - Signed in: breathing top band, live-ticking ClockCard + Countdown pill,
//     maxWidth-1400 masonry waterfall of the 8 Solian section cards (checkIn,
//     weather, fortuneCard, postFeatured, friendsOverview, notifications,
//     chatList, fortuneGraph), bottom-right Customize pill, and full modals.
func (a *App) dashboardPage(wide func() bool) {
	c := ui.Current()
	isAuthed := strings.TrimSpace(a.session.token) != "" || a.session.me.Get() != nil
	dashScroll := ui.NewScrollState()
	a.observeBottomNavScroll(dashScroll)

	ctx, cancel := context.WithCancel(context.Background())
	ui.OnCleanup(cancel)

	st := &dashboardState{
		app:               a,
		c:                 c,
		ctx:               ctx,
		now:               ui.NewSignal(c.Now()),
		config:            ui.NewSignalFunc(a.loadDashboardConfig(), nil),
		checkIn:           ui.NewSignalFunc[*network.CheckInResult](nil, nil),
		checkInLoading:    ui.NewSignal(false),
		checkInErr:        ui.NewSignal(""),
		checkingIn:        ui.NewSignal(false),
		fortune:           ui.NewSignalFunc[*network.FortuneSaying](nil, nil),
		fortuneLoading:    ui.NewSignal(false),
		fortuneErr:        ui.NewSignal(""),
		countdowns:        ui.NewSignalFunc[[]network.EventCountdownItem](nil, nil),
		countdownsLoading: ui.NewSignal(false),
		countdownsErr:     ui.NewSignal(""),
		weather:           ui.NewSignalFunc[*network.WeatherSnapshot](nil, nil),
		weatherLoading:    ui.NewSignal(false),
		weatherErr:        ui.NewSignal(""),
		friends:           ui.NewSignalFunc[[]network.FriendOverviewItem](nil, nil),
		friendsLoading:    ui.NewSignal(false),
		friendsLoaded:     ui.NewSignal(false),
		notifs:            ui.NewSignalFunc[[]network.Notification](nil, nil),
		notifsLoading:     ui.NewSignal(false),
		notifsErr:         ui.NewSignal(""),
		notifUnread:       ui.NewSignal(0),
		rooms:             ui.NewSignalFunc[[]network.ChatRoom](nil, nil),
		chatSummary:       ui.NewSignalFunc[map[string]network.ChatSummary](map[string]network.ChatSummary{}, nil),
		roomsLoading:      ui.NewSignal(false),
		roomsErr:          ui.NewSignal(""),
		featured:          ui.NewSignalFunc[[]network.Post](nil, nil),
		featuredLoading:   ui.NewSignal(false),
		featuredErr:       ui.NewSignal(""),
		featuredIdx:       ui.NewSignal(0),
		customizeOpen:     ui.NewSignal(false),
		weatherDetailOpen: ui.NewSignal(false),
		friendsSheetOpen:  ui.NewSignal(false),
		oracleSheetOpen:   ui.NewSignal(false),
	}

	if isAuthed {
		// Live 1-second clock & countdown ticker (matching ClockCard's Timer.periodic).
		go func() {
			ticker := time.NewTicker(time.Second)
			defer ticker.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-ticker.C:
					c.Post(func() { st.now.Set(c.Now()) })
				}
			}
		}()

		if ds, ok := a.session.source.(DashboardSource); ok {
			st.checkInLoading.Set(true)
			go func() {
				res, err := ds.GetCheckInResultToday(ctx)
				c.Post(func() {
					st.checkInLoading.Set(false)
					if err != nil {
						st.checkInErr.Set(err.Error())
						return
					}
					st.checkIn.Set(res)
				})
			}()

			st.fortuneLoading.Set(true)
			go func() {
				saying, err := ds.GetRandomFortuneSaying(ctx)
				c.Post(func() {
					st.fortuneLoading.Set(false)
					if err != nil {
						st.fortuneErr.Set(err.Error())
						return
					}
					cp := saying
					st.fortune.Set(&cp)
				})
			}()

			st.countdownsLoading.Set(true)
			go func() {
				includeNotable := st.config.Peek().CountdownIncludeNotable
				items, err := ds.ListEventCountdowns(ctx, includeNotable)
				c.Post(func() {
					st.countdownsLoading.Set(false)
					if err != nil {
						st.countdownsErr.Set(err.Error())
						return
					}
					st.countdowns.Set(items)
				})
			}()

			st.friendsLoading.Set(true)
			go func() {
				items, err := ds.ListFriendsOverview(ctx, true)
				c.Post(func() {
					st.friendsLoading.Set(false)
					st.friendsLoaded.Set(true)
					if err == nil {
						st.friends.Set(items)
					}
				})
			}()

			go func() {
				if unread, err := ds.GetNotificationUnreadCount(ctx); err == nil {
					if unread < 0 {
						unread = 0
					}
					c.Post(func() {
						st.notifUnread.Set(unread)
						if strings.TrimSpace(a.session.token) != "" && a.realtime.notifUnread != nil {
							a.realtime.notifUnread.Set(unread)
						}
					})
				}
			}()

			st.fetchWeather()
		} else if frs, ok := a.session.source.(FriendsSource); ok {
			// Fallback for stubs that only implement FriendsSource.
			st.friendsLoading.Set(true)
			go func() {
				list, err := frs.ListFriends(ctx)
				c.Post(func() {
					st.friendsLoading.Set(false)
					st.friendsLoaded.Set(true)
					if err == nil {
						out := make([]network.FriendOverviewItem, 0, len(list))
						for _, f := range list {
							if f.Publisher == nil {
								continue
							}
							acc := network.Account{
								ID:   f.Publisher.ID,
								Name: f.Publisher.Name,
								Nick: f.Publisher.Nick,
								Profile: &network.AccountProfile{
									Picture: f.Publisher.Picture,
								},
							}
							if f.Publisher.Account != nil {
								acc = *f.Publisher.Account
							}
							out = append(out, network.FriendOverviewItem{
								Account: acc,
								Status:  network.AccountStatus{IsOnline: f.Online},
							})
						}
						st.friends.Set(out)
					}
				})
			}()
		}

		if fs, ok := a.session.source.(FeaturedSource); ok {
			st.featuredLoading.Set(true)
			go func() {
				list, err := fs.ListFeaturedPosts(ctx)
				c.Post(func() {
					st.featuredLoading.Set(false)
					if err != nil {
						st.featuredErr.Set(err.Error())
						return
					}
					st.featured.Set(list)
				})
			}()
		}

		if ns, ok := a.session.source.(NotificationSource); ok {
			st.notifsLoading.Set(true)
			go func() {
				list, err := ns.ListNotifications(ctx, 0, 5)
				c.Post(func() {
					st.notifsLoading.Set(false)
					if err != nil {
						st.notifsErr.Set(err.Error())
						return
					}
					st.notifs.Set(list)
					if _, hasDS := a.session.source.(DashboardSource); !hasDS {
						unread := 0
						for _, n := range list {
							if n.ViewedAt == nil {
								unread++
							}
						}
						st.notifUnread.Set(unread)
					}
				})
			}()
		}

		if cs, ok := a.session.source.(ChatSource); ok {
			st.roomsLoading.Set(true)
			go func() {
				list, err := cs.ListChatRooms(ctx)
				c.Post(func() {
					st.roomsLoading.Set(false)
					if err != nil {
						st.roomsErr.Set(err.Error())
						return
					}
					st.rooms.Set(list)
				})
			}()
		}
		if css, ok := a.session.source.(ChatSummarySource); ok {
			go func() {
				if sum, err := css.GetChatSummary(ctx); err == nil {
					c.Post(func() { st.chatSummary.Set(sum) })
				}
			}()
		}
	}

	page := ui.Box().Style(s.Of(
		s.Width(s.Fill), s.Height(s.Fill), s.Background(iui.Base100),
	))
	page.Children(func() {
		if !isAuthed {
			ui.Box().Style(s.Of(
				s.Width(s.Fill), s.Height(s.Fill),
				s.Align(s.Center), s.Justify(s.Center), s.Padding(16),
			)).Children(func() {
				a.dashboardUnauthorizedCard(wide)
			})
		} else {
			sv := iui.ScrollView(iui.ScrollOptions{State: dashScroll, Extent: 80, Color: iui.Base100}, func() {
				ui.Dynamic(func() {
					size := c.Size().Get()
					winH := size.Height
					winW := size.Width
					isWide := wide()
					cfg := st.config.Get()

					rawTopBand := winH * 0.14
					topBand := rawTopBand
					if isWide {
						if topBand < 48 {
							topBand = 48
						} else if topBand > 140 {
							topBand = 140
						}
					} else {
						if topBand < 64 {
							topBand = 64
						} else if topBand > 120 {
							topBand = 120
						}
					}
					bottomBand := rawTopBand
					if bottomBand < 48 {
						bottomBand = 48
					}
					if !isWide {
						if need := a.bottomNavClearance(c) + 16; bottomBand < need {
							bottomBand = need
						}
					}

					gutter := float32(iui.SpacePage)
					if isWide {
						gutter = iui.SpacePageWide
					}

					ui.Box().Style(s.Of(s.Width(s.Fill), s.Align(s.Center))).Children(func() {
						col := ui.Column().Style(s.Of(
							s.Width(s.Fill), s.MaxWidth(1400),
							s.Padding(topBand, gutter, bottomBand, gutter),
							s.Gap(24),
						))
						col.Children(func() {
							if cfg.ShowClockAndCountdown {
								a.clockCard(st, !isWide)
							}

							var cardIDs []string
							if isWide {
								cardIDs = resolveDashboardCardLayouts(cfg.HorizontalLayouts)
							} else {
								cardIDs = resolveDashboardCardLayouts(cfg.VerticalLayouts)
							}

							if isWide {
								// Compute column count matching SliverSimpleGridDelegateWithMaxCrossAxisExtent(480).
								avail := winW - iui.RailWidth - gutter*2
								if avail > 1400-gutter*2 {
									avail = 1400 - gutter*2
								}
								cols := 1
								if avail >= 960 {
									cols = 3
								} else if avail >= 520 {
									cols = 2
								}
								a.dashMasonryGrid(st, cardIDs, cols)
							} else {
								ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(20))).Children(func() {
									for _, id := range cardIDs {
										a.dashRenderCard(st, id)
									}
									// Narrow-screen Customize button at the bottom of the column.
									ui.Box().Style(s.Of(
										s.Width(s.Fill), s.Align(s.Center), s.PaddingTop(8), s.PaddingBottom(16),
									)).Children(func() {
										a.dashCustomizeButton(st, false)
									})
								})
							}
						})
					})
				})
			})
			sv.Style(s.Of(s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0)))

			// Floating bottom-right Customize pill on wide screens (matching dash.dart).
			ui.Show(wide, func() {
				host := ui.Box().Style(s.Of(
					s.Position(s.Absolute), s.Right(24), s.Bottom(24), s.ZIndex(45),
				))
				host.Children(func() {
					a.dashCustomizeButton(st, true)
				})
			})

			// Engine-managed modal dialogs (ui.DialogBase via iui.Dialog).
			a.dashboardCustomizeModal(st)
			a.dashboardWeatherDetailModal(st)
			a.dashboardFriendsModal(st)
			a.dashboardOracleModal(st)
		}

		// Narrow screens float only a crisp glass hamburger at top-left (no header pill).
		ui.Show(func() bool { return !wide() }, func() {
			btn := ui.ButtonBase().Label(locales.OpenNavigation()).Tooltip(locales.OpenNavigation()).Style(s.Of(
				s.Position(s.Absolute), s.Left(12), s.Top(12), s.ZIndex(50),
				s.Width(48), s.Height(48), s.Radius(24),
				s.Align(s.Center), s.Justify(s.Center),
				chatFloatSurface, s.TextColor(iui.BaseContent),
				s.Hover(s.Background(iui.PillBg)),
				headerMotion,
			))
			btn.OnClick(func() { a.shell.menuOpen.Set(!a.shell.menuOpen.Peek()) })
			btn.Children(func() {
				iui.GlyphIcon(icons.MaterialMenu).Element(22).Style(s.Of(s.Width(22), s.Height(22), s.TextColor(iui.BaseContent)))
			})
		})
	})
}

func (a *App) dashCustomizeButton(st *dashboardState, floating bool) {
	base := s.Of(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Center),
		s.Padding(10, 16), s.Gap(8),
		s.Radius(iui.RadiusCapsule),
		s.Hover(s.Background(iui.PillBg)),
		headerMotion,
	)
	if floating {
		base = s.Of(base, chatFloatSurface)
	} else {
		base = s.Of(base, s.Background(iui.RailActiveBg), s.BorderWidth(1), s.BorderColor(chatCanvasBorder))
	}
	btn := ui.ButtonBase().Label(locales.DashCustomize()).Style(base)
	btn.OnClick(func() { st.customizeOpen.Set(true) })
	btn.Children(func() {
		iui.GlyphIcon(icons.MaterialTune).Element(18).Style(s.Of(s.Width(18), s.Height(18), s.TextColor(iui.Primary)))
		ui.Text(locales.DashCustomize()).Style(s.Of(
			s.Font(iui.FontSans), s.FontSize(13.5), s.FontWeight(s.Semibold),
			s.TextColor(iui.BaseContent), s.NoWrap(true),
		))
	})
}

// dashCardEstimatedHeight approximates each card's height so shortest-column
// masonry places the 8 default cards identically to Solian's SliverMasonryGrid:
//
//	Col 0: checkIn, postFeatured
//	Col 1: weather, friendsOverview, chatList
//	Col 2: fortuneCard, notifications, fortuneGraph
func dashCardEstimatedHeight(id string) int {
	switch id {
	case "checkIn":
		return 92
	case "weather":
		return 135
	case "fortuneCard":
		return 135
	case "postFeatured":
		return 400
	case "friendsOverview":
		return 175
	case "notifications":
		return 210
	case "chatList":
		return 340
	case "fortuneGraph":
		return 280
	default:
		return 160
	}
}

func (a *App) dashMasonryGrid(st *dashboardState, cardIDs []string, cols int) {
	if cols <= 1 {
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(20))).Children(func() {
			for _, id := range cardIDs {
				a.dashRenderCard(st, id)
			}
		})
		return
	}
	buckets := make([][]string, cols)
	heights := make([]int, cols)
	for _, id := range cardIDs {
		best := 0
		for i := 1; i < cols; i++ {
			if heights[i] < heights[best] {
				best = i
			}
		}
		buckets[best] = append(buckets[best], id)
		heights[best] += dashCardEstimatedHeight(id) + 20
	}

	ui.Row().Style(s.Of(
		s.Direction(s.Horizontal), s.Width(s.Fill),
		s.Align(s.Start), s.Gap(20),
	)).Children(func() {
		for _, colCards := range buckets {
			col := colCards
			ui.Column().Style(s.Of(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Gap(20))).Children(func() {
				for _, id := range col {
					a.dashRenderCard(st, id)
				}
			})
		}
	})
}

func (a *App) dashRenderCard(st *dashboardState, id string) {
	switch id {
	case "checkIn":
		a.dashCheckInCard(st)
	case "weather":
		a.dashWeatherCard(st)
	case "fortuneCard":
		a.dashFortuneSayingCard(st)
	case "postFeatured":
		a.dashFeaturedCard(st)
	case "friendsOverview":
		a.dashFriendsCard(st)
	case "notifications":
		a.dashNotificationsCard(st)
	case "chatList":
		a.dashChatCard(st)
	case "fortuneGraph":
		a.dashTodayOracleCard(st)
	}
}

// dashboardUnauthorizedCard matches Solian's _UnauthorizedCard verbatim in
// layout and proportions (maxWidth 420, padding 48x40 wide / 32x32 narrow,
// 136x136 hello.webp mascot, headline, body, and Login button).
func (a *App) dashboardUnauthorizedCard(wide func() bool) {
	padX := float32(32)
	padY := float32(32)
	if wide() {
		padX = 48
		padY = 40
	}
	card := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.MaxWidth(420), s.Padding(padY, padX),
		s.Radius(iui.RadiusCard), s.Background(iui.CardBg),
		s.Align(s.Center), s.Gap(12),
		iui.ContentMotion, s.Enter(s.Opacity(0), s.Y(8), s.Scale(0.98)),
	))
	card.Children(func() {
		if bm := assets.HelloSticker(); bm != nil {
			ui.Box().Style(s.Of(s.PaddingBottom(12))).Children(func() {
				ui.Image(bm).Fit(ui.Contain).Style(s.Of(s.Width(136), s.Height(136)))
			})
		} else {
			ui.Box().Style(s.Of(s.PaddingBottom(12))).Children(func() {
				iui.BrandLockup(iui.BrandLockupOptions{Name: "Solian", Tagline: "Solar Network", Icon: iui.SVGIcon(solianMark)})
			})
		}
		ui.Text(locales.WelcomeToSolarNetwork()).Style(s.Of(
			s.Font(iui.FontSans), s.FontSize(22), s.FontWeight(s.Semibold),
			s.LineHeight(1.25), s.TextColor(iui.BaseContent), s.TextAlign(s.Center),
		))
		ui.Box().Style(s.Of(s.Width(s.Fill), s.MaxWidth(320), s.PaddingBottom(20))).Children(func() {
			ui.Text(locales.LoginToAccessDashboard()).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(14), s.LineHeight(1.5),
				s.TextColor(iui.Dim), s.TextAlign(s.Center),
			))
		})
		btn := ui.ButtonBase().Label(locales.SignIn()).Style(s.Of(
			s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Center),
			s.Padding(14, 32), s.Gap(8), s.Radius(12),
			s.Background(iui.Primary), s.TextColor(iui.PrimaryContent),
			s.Hover(s.Background(iui.Primary.Alpha(0.9))),
			cardMotion,
		))
		btn.OnClick(func() { a.replaceRoute(pathAccountHub) })
		btn.Children(func() {
			iui.GlyphIcon(icons.MaterialLogin).Element(20).Style(s.Of(s.Width(20), s.Height(20), s.TextColor(iui.PrimaryContent)))
			ui.Text(locales.SignIn()).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(14.5), s.FontWeight(s.Semibold),
				s.TextColor(iui.PrimaryContent), s.NoWrap(true),
			))
		})
	})
}

var zhWeekdays = [...]string{"日", "一", "二", "三", "四", "五", "六"}

func formatDashboardDate(locale string, t time.Time) string {
	if strings.HasPrefix(strings.ToLower(locale), "zh") {
		return fmt.Sprintf("%d月%d日星期%s", t.Month(), t.Day(), zhWeekdays[t.Weekday()])
	}
	return t.Format("Monday, January 2")
}

func formatCountdownDuration(d time.Duration) string {
	if d <= 0 {
		return "00 : 00"
	}
	totalSec := int(d.Seconds())
	days := totalSec / 86400
	hours := (totalSec % 86400) / 3600
	mins := (totalSec % 3600) / 60
	secs := totalSec % 60
	if days > 0 {
		return fmt.Sprintf("%dd %02d:%02d:%02d", days, hours, mins, secs)
	}
	if hours > 0 {
		return fmt.Sprintf("%02d : %02d : %02d", hours, mins, secs)
	}
	return fmt.Sprintf("%02d : %02d", mins, secs)
}

// clockCard matches Solian's floating ClockCard: transparent surface, date
// badge (28px primary-container circle + sun/moon icon + localized date) over
// the large monospace HH:MM:ss readout, paired with the live event countdown pill.
func (a *App) clockCard(st *dashboardState, compact bool) {
	ui.Dynamic(func() {
		now := st.now.Get().Local()
		locale := st.c.Locale()
		hour := now.Hour()
		icon := iui.GlyphIcon(icons.MaterialDarkMode)
		if hour >= 6 && hour < 18 {
			icon = iui.GlyphIcon(icons.MaterialLightMode)
		}
		hhmm := fmt.Sprintf("%02d:%02d", hour, now.Minute())
		ss := fmt.Sprintf(":%02d", now.Second())
		dateText := formatDashboardDate(locale, now)

		timeSize := float32(44)
		secSize := float32(22)
		if compact {
			timeSize = 36
			secSize = 18
		}

		dateBadge := func() {
			ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8))).Children(func() {
				ui.Box().Style(s.Of(
					s.Width(28), s.Height(28), s.Radius(14),
					s.Background(iui.PrimarySoft), s.Align(s.Center), s.Justify(s.Center),
				)).Children(func() {
					icon.Element(16).Style(s.Of(s.Width(16), s.Height(16), s.TextColor(iui.Primary)))
				})
				ui.Text(dateText).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(14), s.FontWeight(s.Medium), s.TextColor(iui.Dim),
				))
			})
		}

		timeDisplay := func() {
			ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Baseline), s.Gap(2))).Children(func() {
				ui.Text(hhmm).Style(s.Of(
					s.Font(iui.FontMono), s.FontSize(timeSize), s.FontWeight(s.Bold),
					s.LetterSpacing(-1.5), s.LineHeight(1.05), s.TextColor(iui.BaseContent),
				))
				ui.Text(ss).Style(s.Of(
					s.Font(iui.FontMono), s.FontSize(secSize), s.FontWeight(s.Medium),
					s.LineHeight(1.05), s.TextColor(iui.Faint),
				))
			})
		}

		countdownPill := func() {
			items := st.countdowns.Get()
			loading := st.countdownsLoading.Get()
			errMsg := st.countdownsErr.Get()

			pill := ui.ButtonBase().Label(locales.EventCalendar()).Style(s.Of(
				s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6),
				s.Padding(7, 12), s.Radius(iui.RadiusCapsule),
				s.Background(iui.CardBg),
				s.Hover(s.Background(iui.CardBgHover)),
				cardMotion,
			))
			pill.OnClick(func() {
				st.app.openCalendar("me")
			})
			pill.Children(func() {
				switch {
				case loading:
					iui.GlyphIcon(icons.MaterialCalendarToday).Element(14).Style(s.Of(s.Width(14), s.Height(14), s.TextColor(iui.Dim)))
					ui.Text(locales.EventCalendar()).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.Dim), s.NoWrap(true),
					))
				case errMsg != "":
					iui.GlyphIcon(icons.MaterialCalendarToday).Element(14).Style(s.Of(s.Width(14), s.Height(14), s.TextColor(iui.Dim)))
					ui.Text(locales.EventCalendar()).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.Dim), s.NoWrap(true),
					))
				case len(items) == 0:
					iui.GlyphIcon(icons.MaterialCalendarToday).Element(14).Style(s.Of(s.Width(14), s.Height(14), s.TextColor(iui.Dim)))
					ui.Text(locales.CountdownEmpty()).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(12.5), s.TextColor(iui.Dim), s.NoWrap(true),
					))
				default:
					item := items[0]
					evIcon := iui.GlyphIcon(icons.MaterialCelebration)
					if item.EventType == network.EventCountdownUserEvent {
						evIcon = iui.GlyphIcon(icons.MaterialEvent)
					}
					evIcon.Element(14).Style(s.Of(s.Width(14), s.Height(14), s.TextColor(iui.Primary)))
					ui.Text(item.Title).Style(s.Of(
						s.Font(iui.FontSans), s.FontSize(12.5), s.FontWeight(s.Medium),
						s.TextColor(iui.BaseContent), s.NoWrap(true),
					))
					if item.IsOngoing {
						ui.Box().Style(s.Of(
							s.Padding(2, 6), s.Radius(iui.RadiusCapsule),
							s.Background(iui.RailActiveBg),
						)).Children(func() {
							ui.Text(locales.CountdownOngoing()).Style(s.Of(
								s.Font(iui.FontSans), s.FontSize(10.5), s.FontWeight(s.Semibold),
								s.TextColor(iui.RailActiveInk), s.NoWrap(true),
							))
						})
					} else {
						ui.Text(formatCountdownDuration(item.StartTime.Sub(now))).Style(s.Of(
							s.Font(iui.FontMono), s.FontSize(12), s.FontWeight(s.Bold),
							s.TextColor(iui.Primary), s.NoWrap(true),
						))
					}
				}
				iui.GlyphIcon(icons.MaterialChevronRight).Element(15).Style(s.Of(s.Width(15), s.Height(15), s.TextColor(iui.Faint)))
			})
		}

		if compact {
			ui.Column().Style(s.Of(
				s.Width(s.Fill), s.Align(s.Center), s.Padding(8, 8), s.Gap(4),
			)).Children(func() {
				dateBadge()
				timeDisplay()
				ui.Box().Style(s.Of(s.PaddingTop(8))).Children(countdownPill)
			})
			return
		}

		ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Width(s.Fill),
			s.Align(s.Center), s.Padding(8, 8), s.Gap(24),
		)).Children(func() {
			ui.Column().Style(s.Of(s.Align(s.Start), s.Gap(4))).Children(func() {
				dateBadge()
				timeDisplay()
			})
			countdownPill()
		})
	})
}
