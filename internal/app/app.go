// Package app is Solian's native UI: the shell, the Explore timeline and
// the post, category, publisher and shuffle pages.
package app

import (
	"strings"
	"time"

	_ "golang.org/x/image/webp" // Solian's CDN serves WebP

	"solian/assets"
	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf/blueprints/iui"
	s "src.solsynth.dev/islandui/iuf/style"
	"src.solsynth.dev/islandui/iuf/ui"
	"src.solsynth.dev/islandui/iuf/ui/markdown"
	"src.solsynth.dev/islandui/iuf/ui/netimage"
)

// solianMark is Solian's cloud-and-sun mark, drawn in the BrandLockup's tint.
var solianMark = assets.Mark()

// appMotion animates floating chrome: the bottom navigation, the drawer and
// the controls that come and go over the page.
var appMotion = ui.Animate(&ui.Transition{
	Animation:    ui.Animation{Duration: iui.DurationBase, Ease: iui.EaseOut},
	Colors:       true,
	Opacity:      true,
	Pose:         true,
	Position:     true,
	Radius:       true,
	Shadow:       true,
	ExitDuration: iui.DurationFast,
	ExitEase:     iui.EaseIn,
})

// paneMotion animates the detail pane's width in and out: half the window
// while open, nothing while closed, as Solian's _WideExploreLayout does
// (260 ms easeOutCubic). The feed takes the room it gives back.
var paneMotion = ui.Animate(&ui.Transition{
	Animation: ui.Animation{Duration: 260 * time.Millisecond, Ease: ui.EaseOutCubic},
	Width:     true,
})

// paneCardMotion fades the pane's card in as the pane slides open.
var paneCardMotion = ui.Animate(&ui.Transition{
	Animation: ui.Animation{Duration: 260 * time.Millisecond, Ease: ui.EaseOutCubic},
	Opacity:   true,
})

// pageMotion swaps a subpage over Explore: it slides in from the right and
// fades, and leaves to the left, as Solian's desktop page route does.
var pageMotion = ui.Animate(&ui.Transition{
	Animation:    ui.Animation{Duration: iui.DurationBase, Ease: ui.EaseOutCubic},
	Opacity:      true,
	Pose:         true,
	ExitDuration: iui.DurationFast,
	ExitEase:     ui.EaseIn,
})

// App is the window's model: the shell state, navigation stack, and the
// Explore timeline. It is shared by the frame, the navigation and the pages.
type App struct {
	server       string
	token        string
	refreshToken string
	sessionPath  string
	me           *ui.Signal[*network.CurrentAccount]
	source       Source
	dark         *ui.Signal[bool]
	menuOpen     *ui.Signal[bool]
	routes       *ui.Signal[[]route]
	panePost     *ui.Signal[*network.Post]
	lightbox     *ui.Signal[*iui.LightboxState]
	md           *markdown.Options
	timeline     *timeline

	composeMenu    *ui.Signal[bool]
	momentOpen     *ui.Signal[bool]
	momentMin      *ui.Signal[bool]
	momentExpanded *ui.Signal[bool]
	momentState    *composeState
	linkOpen       *ui.Signal[bool]
	linkState      *composeState
}

// NewApp wires the app to its data source (the Solar Network client in main).
// server is the base URL used to resolve drive files and avatars.
func NewApp(source Source, server string) *App {
	server = strings.TrimRight(strings.TrimSpace(server), "/")
	if server == "" {
		server = network.DefaultServer
	}
	// Solian's feed sets its post body at 14 DIPs with tight leading; the
	// blueprint's reading surface (15 / 1.7) is for long-form pages.
	mdTheme := *iui.MarkdownTheme
	mdTheme.FontSize = 14
	mdTheme.LineHeight = 1.45
	mdTheme.CodeLineHeight = 1.45
	mdTheme.BlockSpacing = 0.6
	a := &App{
		server:   server,
		source:   source,
		me:       ui.NewSignalFunc[*network.CurrentAccount](nil, nil),
		routes:   ui.NewSignalFunc([]route{{kind: routeExplore}}, nil),
		panePost: ui.NewSignalFunc[*network.Post](nil, nil),
		md: &markdown.Options{
			Theme:              &mdTheme,
			PreserveLineBreaks: true,
			LoadImage:          netimage.Resolver(1600),
		},
	}
	a.timeline = newTimeline(source)
	a.timeline.owner = a
	return a
}

func (a *App) currentRoute() route {
	stack := a.routes.Get()
	if len(stack) == 0 {
		return route{kind: routeExplore}
	}
	return stack[len(stack)-1]
}

func (a *App) pushRoute(r route) {
	a.panePost.Set(nil)
	stack := a.routes.Peek()
	next := make([]route, len(stack)+1)
	copy(next, stack)
	next[len(stack)] = r
	a.routes.Set(next)
}

func (a *App) popRoute() {
	stack := a.routes.Peek()
	if len(stack) > 1 {
		a.routes.Set(append([]route(nil), stack[:len(stack)-1]...))
		return
	}
	if a.panePost.Peek() != nil {
		a.panePost.Set(nil)
	}
}

func (a *App) replaceRoute(r route) {
	a.panePost.Set(nil)
	a.routes.Set([]route{r})
}

func (a *App) resetExplore() {
	a.replaceRoute(route{kind: routeExplore})
}

func (a *App) openPost(p network.Post, forceFullPage bool) {
	c := ui.Current()
	isWide := c != nil && c.Size().Get().Width >= wideBreakpoint
	stack := a.routes.Peek()
	onExplore := len(stack) <= 1 && (len(stack) == 0 || stack[0].kind == routeExplore)
	if isWide && onExplore && !forceFullPage {
		cp := p
		a.panePost.Set(&cp)
		return
	}
	a.pushRoute(route{kind: routePostDetail, post: p})
}

func (a *App) openCategories() {
	a.pushRoute(route{kind: routeCategories})
}

func (a *App) openCategory(cat network.Category) {
	title := strings.TrimSpace(cat.Name)
	if title == "" {
		title = cat.Slug
	}
	a.pushRoute(route{kind: routeTaxonomyDetail, slug: cat.Slug, title: title, isCategory: true})
}

func (a *App) openTag(tag network.Tag) {
	title := strings.TrimSpace(tag.Name)
	if title == "" {
		title = "#" + tag.Slug
	} else if !strings.HasPrefix(title, "#") {
		title = "#" + title
	}
	a.pushRoute(route{kind: routeTaxonomyDetail, slug: tag.Slug, title: title, isCategory: false})
}

func (a *App) openShuffle() {
	a.pushRoute(route{kind: routeShuffle})
}

func (a *App) openPublisher(pub *network.Publisher) {
	if pub == nil {
		return
	}
	a.pushRoute(route{kind: routePublisher, publisher: pub, slug: pub.Name})
}

func (a *App) openSearch() {
	a.pushRoute(route{kind: routeSearch})
}

func (a *App) openRealms() {
	a.pushRoute(route{kind: routeRealms})
}

func (a *App) openRealm(r network.Realm) {
	a.pushRoute(route{kind: routeRealmDetail, realm: r, slug: r.Slug})
}

func (a *App) openAccount(name string) {
	name = strings.TrimPrefix(strings.TrimSpace(name), "@")
	if name == "" {
		return
	}
	a.pushRoute(route{kind: routeAccount, slug: name})
}

func (a *App) openSettings() {
	a.pushRoute(route{kind: routeSettings})
}

func (a *App) openAbout() {
	a.pushRoute(route{kind: routeAbout})
}

func (a *App) openDashboard() {
	a.pushRoute(route{kind: routeDashboard})
}

func (a *App) openWallet() {
	a.pushRoute(route{kind: routeWallet})
}

func (a *App) openTransaction(tx network.Transaction) {
	a.pushRoute(route{kind: routeTransactionDetail, tx: tx})
}

func (a *App) openChat() {
	a.pushRoute(route{kind: routeChat})
}

func (a *App) openNotifications() {
	a.pushRoute(route{kind: routeNotifications})
}

func (a *App) openCalendar(name string) {
	a.pushRoute(route{kind: routeCalendar, slug: routeCalendarName(name)})
}

func (a *App) openCalendarEvent(username, eventID string) {
	if strings.TrimSpace(eventID) == "" {
		return
	}
	a.pushRoute(route{kind: routeCalendarEvent, slug: routeCalendarName(username), eventID: eventID})
}

func (a *App) openCompose() {
	if a.composeMenu == nil {
		a.composeMenu = ui.NewSignal(false)
	}
	a.composeMenu.Set(true)
}

func (a *App) setServer(server string) {
	server = strings.TrimRight(strings.TrimSpace(server), "/")
	if server == "" {
		server = network.DefaultServer
	}
	a.server = server
	if _, ok := a.source.(*network.Client); ok {
		cl := network.NewClient(server)
		cl.Token = a.token
		a.source = cl
		a.timeline.source = cl
	}
}

func (a *App) setToken(token string) {
	a.applyToken(token, "", true)
}

func (a *App) setSession(token, refreshToken string) {
	a.applyToken(token, refreshToken, true)
}

func (a *App) applyToken(token, refreshToken string, persist bool) {
	a.token = strings.TrimSpace(token)
	a.refreshToken = strings.TrimSpace(refreshToken)
	if cl, ok := a.source.(*network.Client); ok {
		cl.Token = a.token
	}
	if persist {
		a.persistSession()
	}
}

// View returns the app's root view function.
func (a *App) View() {
	c := ui.Current()
	a.dark = ui.NewSignal(ui.Untrack(c.Theme).Dark)
	a.menuOpen = ui.NewSignal(false)
	a.lightbox = ui.NewSignalFunc[*iui.LightboxState](nil, nil)
	a.composeMenu = ui.NewSignal(false)
	a.momentOpen = ui.NewSignal(false)
	a.momentMin = ui.NewSignal(false)
	a.momentExpanded = ui.NewSignal(false)
	a.linkOpen = ui.NewSignal(false)
	ui.Effect(func() {
		if a.dark.Get() {
			c.SetTheme(iui.DarkTheme())
		} else {
			c.SetTheme(iui.LightTheme())
		}
	})
	ui.Shortcut(ui.Cmd, ui.KeyR, a.timeline.refresh)
	ui.Shortcut(ui.Cmd|ui.Shift, ui.KeyD, func() { a.dark.Set(!a.dark.Peek()) })
	ui.Shortcut(0, ui.KeyEscape, a.popRoute)

	if strings.TrimSpace(a.token) != "" && a.me.Peek() == nil {
		a.fetchCurrentAccount(c, true)
	}

	wide := func() bool { return c.Size().Get().Width >= wideBreakpoint }
	a.snackbar()
	iui.Frame(iui.FrameOptions{
		Title:   "Solar Network",
		Wide:    wide,
		Rail:    a.rail,
		Content: func() { a.page(wide) },
	})
	a.lightboxView(c)
	a.composeMenuView(c)
	a.momentOverlay()
	a.linkComposeView()
}

func (a *App) rail() {
	ui.Dynamic(func() {
		cur := a.currentRoute().kind
		items := []iui.RailItem{
			{Key: "dashboard", Label: locales.NavDashboard(), Icon: iui.GridIcon, Active: cur == routeDashboard},
			{Key: "explore", Label: locales.NavExplore(), Icon: iui.CompassIcon, Active: cur == routeExplore},
			{Key: "search", Label: locales.NavSearch(), Icon: iui.SearchIcon, Active: cur == routeSearch},
			{Key: "realms", Label: locales.TabRealms(), Icon: iui.UsersIcon, Active: cur == routeRealms || cur == routeRealmDetail},
			{Key: "chat", Label: locales.NavMessages(), Icon: iui.ChatListIcon, Active: cur == routeChat},
			{Key: "account", Label: locales.NavAccount(), Badge: 1, Custom: accountAvatar, Active: cur == routeAccount || cur == routeAccountHub},
			{Key: "wallet", Label: locales.NavWallet(), Icon: iui.WalletIcon, Active: cur == routeWallet || cur == routeTransactionDetail},
			{Key: "tools", Label: locales.SettingsTitle(), Icon: iui.SlidersIcon, Active: cur == routeSettings || cur == routeAbout},
		}
		iui.NavRail(items, a.onNav, iui.NavRailOptions{Footer: func() {
			btn := ui.ButtonBase().Label(locales.NavMenu()).Tooltip(locales.NavMenu()).
				TooltipPlacement(ui.Placement{Side: ui.SideRight, Align: s.Center, Offset: 8}).
				Style(s.Of(
					s.Width(42), s.Height(36), s.NoShrink(true), s.Radius(iui.RadiusCapsule),
					s.Align(s.Center), s.Justify(s.Center),
					s.Background(s.Transparent), s.TextColor(iui.RailInk),
					s.Hover(s.Background(iui.PillBg), s.TextColor(iui.BaseContent)),
					s.Pressed(s.Background(iui.Base300)),
					ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: iui.DurationBase, Ease: iui.EaseOut}, Colors: true}),
				))
			btn.OnClick(func() { a.onNav(iui.RailItem{Key: "menu", Label: locales.NavMenu()}) })
			btn.Children(func() {
				iui.MenuIcon.Element(21).Style(s.Of(s.Width(21), s.Height(21), s.TextColor(iui.BaseContent)))
			})
		}})
	})
}

func accountAvatar(bool) ui.Element {
	return iui.UserAvatar(locales.SampleAccountName(), nil, iui.AvatarOptions{Size: iui.AvatarSm})
}

func (a *App) bottomItems() []iui.RailItem {
	return []iui.RailItem{
		{Key: "dashboard", Label: locales.NavDashboard(), Icon: iui.GridIcon},
		{Key: "explore", Label: locales.NavExplore(), Icon: iui.CompassIcon, Active: true},
		{Key: "chat", Label: locales.NavMessages(), Icon: iui.ChatListIcon},
		{Key: "account", Label: locales.NavAccount(), Badge: 1, Custom: accountAvatar},
	}
}

func (a *App) onNav(it iui.RailItem) {
	if a.menuOpen != nil {
		a.menuOpen.Set(false)
	}
	switch it.Key {
	case "explore":
		a.resetExplore()
		if len(a.timeline.events.Peek()) == 0 && a.timeline.c != nil {
			a.timeline.refresh()
		} else {
			a.timeline.scrollTop()
		}
	case "dashboard":
		a.replaceRoute(route{kind: routeDashboard})
	case "search":
		a.replaceRoute(route{kind: routeSearch})
	case "realms":
		a.replaceRoute(route{kind: routeRealms})
	case "wallet":
		a.replaceRoute(route{kind: routeWallet})
	case "chat":
		a.replaceRoute(route{kind: routeChat})
	case "account":
		a.replaceRoute(route{kind: routeAccountHub})
	case "notifications":
		a.replaceRoute(route{kind: routeNotifications})
	case "categories":
		a.replaceRoute(route{kind: routeCategories})
	case "tools":
		a.replaceRoute(route{kind: routeSettings})
	case "menu":
		c := ui.Current()
		if c.Size().Get().Width >= wideBreakpoint {
			a.openSettings()
			return
		}
		a.menuOpen.Set(!a.menuOpen.Peek())
	default:
		if c := ui.Current(); c != nil {
			showSnackbar(c, locales.ComingSoon(it.Label))
		}
	}
}

func (a *App) page(wide func() bool) {
	c := ui.Current()
	page := ui.Box().Style(s.Of(s.Width(s.Fill), s.Height(s.Fill)))
	page.Children(func() {
		onExplore := func() bool { return a.currentRoute().kind == routeExplore }
		exploreInStack := func() bool {
			stack := a.routes.Get()
			return len(stack) > 0 && stack[0].kind == routeExplore
		}

		// Keep the Explore timeline mounted only while it is at the base of the
		// current stack (so pushing a post/category/publisher preserves scroll
		// position). Rail replaceRoute unmounts it completely.
		ui.Show(exploreInStack, func() {
			exploreHost := ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Stretch),
			)).IgnoreInput(func() bool { return !onExplore() })
			exploreHost.Children(func() {
				ui.Box().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Height(s.Fill))).Children(func() {
					a.timeline.view()
				})
				// The detail pane stays mounted and animates its width from zero,
				// so opening and closing slides the feed's room instead of
				// snapping the window in two.
				pane := ui.Box().Style(s.Of(
					s.Width(func() float32 {
						if wide() && onExplore() && a.panePost.Get() != nil {
							return c.Size().Get().Width / 2
						}
						return 0
					}),
					s.NoShrink(true), s.Height(s.Fill), s.Overflow(s.Clip), paneMotion,
				))
				pane.Children(func() {
					ui.Dynamic(func() {
						if p := a.panePost.Get(); p != nil && wide() && onExplore() {
							a.detailPaneView(*p)
						}
					})
				})
			})
		})

		// Subpages overlay the Explore timeline while active.
		ui.Show(func() bool { return !onExplore() }, func() {
			sub := ui.Box().Style(s.Of(
				s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0),
				s.ZIndex(48), s.Background(iui.Base100),
				pageMotion,
				s.Enter(s.Opacity(0), s.X(16)),
				s.Exit(s.Opacity(0), s.X(-8)),
			)).PassThrough(false)
			sub.Children(func() {
				ui.Dynamic(func() {
					r := a.currentRoute()
					switch r.kind {
					case routePostDetail:
						a.postDetailPage(r.post, wide)
					case routeCategories:
						a.categoriesPage(wide)
					case routeTaxonomyDetail:
						q := network.Query{Order: network.OrderLatest}
						icon := iui.TagIcon
						if r.isCategory {
							q.Category = r.slug
							icon = iui.CategoryIcon
						} else {
							q.Tag = r.slug
						}
						a.filteredFeedPage(r.title, icon, q, wide)
					case routeShuffle:
						a.filteredFeedPage(locales.RandomWalk(), iui.ShuffleIcon, network.Query{Shuffle: true}, wide)
					case routePublisher:
						a.publisherPage(r.publisher, wide)
					case routeSearch:
						a.searchPage(wide)
					case routeRealms:
						a.realmsPage(wide)
					case routeRealmDetail:
						a.realmDetailPage(r.realm, wide)
					case routeAccount:
						a.accountPage(r.slug, wide)
					case routeAccountHub:
						a.accountHubPage(wide)
					case routeSettings:
						a.settingsPage(wide)
					case routeAbout:
						a.aboutPage(wide)
					case routeDashboard:
						a.dashboardPage(wide)
					case routeWallet:
						a.walletPage(wide)
					case routeTransactionDetail:
						a.transactionDetailPage(r.tx, wide)
					case routeChat:
						a.chatPage(wide)
					case routeNotifications:
						a.notificationsPage(wide)
					case routeCompose:
						a.composePage(wide)
					case routeComposeArticle:
						a.articleComposePage(wide)
					case routeCalendar:
						a.calendarPage(r.slug, wide)
					case routeCalendarEvent:
						a.calendarEventDetailPage(r.slug, r.eventID, wide)
					}
				})
			})
		})

		// Narrow windows swap the rail for a floating bottom navigation bar.
		ui.Show(func() bool { return !wide() && onExplore() }, func() {
			host := ui.Box().Style(s.Of(
				s.Position(s.Absolute), s.Left(0), s.Right(0), s.Bottom(12),
				s.Padding(0, 12), s.Align(s.Center), s.ZIndex(50),
				appMotion,
				s.Enter(s.Opacity(0), s.Y(12), s.Scale(0.96)),
				s.Exit(s.Opacity(0), s.Y(12), s.Scale(0.96)),
			)).PassThrough(true)
			host.Children(func() {
				ui.Box().Style(s.Of(s.Width(s.Fill), s.MaxWidth(440))).Children(func() {
					iui.BottomNav(a.bottomItems(), a.onNav, iui.BottomNavOptions{Label: locales.NavMain()})
				})
			})
		})

		// The floating compose button, above the bottom bar on narrow windows.
		ui.Show(onExplore, func() {
			fabHost := ui.Box().Style(s.Of(
				s.Position(s.Absolute), s.Right(16),
				s.Bottom(func() float32 {
					if wide() {
						return 16
					}
					return 82
				}),
				s.ZIndex(51),
			))
			fabHost.Children(func() {
				iui.Fab(locales.Compose(), iui.EditIcon, a.openCompose)
			})
		})

		// The narrow window's navigation drawer, opened by the header's
		// hamburger.
		ui.Show(func() bool { return a.menuOpen.Get() && !wide() }, func() {
			panel := ui.Box().Style(s.Of(
				s.Position(s.Absolute), s.Left(12), s.Top(68), s.Width(220), s.ZIndex(60),
				s.Radius(iui.RadiusCard), s.Background(iui.FrameBg), s.Padding(8),
				s.Shadow(s.BoxShadow{Y: 16, Blur: 40, Spread: -12, Color: s.RGBA(0, 0, 0, 0.5)}),
				appMotion,
				s.Enter(s.Opacity(0), s.Y(-8), s.Scale(0.96), s.Origin(0, 0)),
				s.Exit(s.Opacity(0), s.Y(-8), s.Scale(0.96), s.Origin(0, 0)),
			))
			panel.Children(func() {
				head := ui.Row().Style(s.Of(
					s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center),
					s.Gap(8), s.Padding(6, 8, 10, 8),
				))
				head.Children(func() {
					iui.BrandLockup(iui.BrandLockupOptions{Name: "Solian", Tagline: "Solar Network", Icon: iui.SVGIcon(solianMark)})
				})
				ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(2))).Children(func() {
					for _, item := range []struct {
						key, label string
						icon       iui.Icon
					}{
						{"explore", locales.NavExplore(), iui.CompassIcon},
						{"search", locales.NavSearch(), iui.SearchIcon},
						{"realms", locales.TabRealms(), iui.UsersIcon},
						{"categories", locales.CategoriesAndTags(), iui.CategoryIcon},
						{"tools", locales.SettingsTitle(), iui.SlidersIcon},
					} {
						it := item
						row := ui.ButtonBase().Label(it.label).Style(s.Of(
							s.Width(s.Fill), s.Height(40), s.Padding(0, 10), s.Gap(10),
							s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Start),
							s.Radius(iui.RadiusControl), s.Background(s.Transparent),
							s.TextColor(iui.Dim), s.Font(iui.FontSans), s.FontSize(13),
							s.Hover(s.Background(iui.PillBg), s.TextColor(iui.BaseContent)),
						))
						row.OnClick(func() {
							a.onNav(iui.RailItem{Key: it.key, Label: it.label})
						})
						row.Children(func() {
							it.icon.Element(18).Style(s.Of(s.Width(18), s.Height(18)))
							ui.Text(it.label)
						})
					}
				})
			})
		})
	})
}
