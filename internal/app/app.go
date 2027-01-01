// Package app is Solian's native UI: the shell, the Explore timeline and
// the post, category, publisher and shuffle pages.
package app

import (
	"context"
	"strings"
	"sync"
	"time"

	_ "golang.org/x/image/webp" // Solian's CDN serves WebP

	"solian/assets"
	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf"
	"src.solsynth.dev/islandui/iuf/blueprints/iui"
	s "src.solsynth.dev/islandui/iuf/style"
	"src.solsynth.dev/islandui/iuf/ui"
	"src.solsynth.dev/islandui/iuf/ui/markdown"
	"src.solsynth.dev/islandui/iuf/ui/markdown/parser"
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

// NotificationUnreadCountSource optionally supplies the unread notification count.
type NotificationUnreadCountSource interface {
	GetNotificationUnreadCount(ctx context.Context) (int, error)
}

// ChatUnreadCountSource optionally supplies the total unread chat message count
// from GET /messager/chat/unread.
type ChatUnreadCountSource interface {
	GetChatUnreadCount(ctx context.Context) (int, error)
}

// App is the window's model: the shell state, navigation stack, and the
// Explore timeline. It is shared by the frame, the navigation and the pages.
type App struct {
	win           *iuf.Window
	server        string
	token         string
	refreshToken  string
	sessionPath   string
	prefs         *ui.Signal[Preferences]
	prefsPath     string
	localeApplier func(string)
	me            *ui.Signal[*network.CurrentAccount]
	notifUnread   *ui.Signal[int]
	chatUnread    *ui.Signal[int]
	sourceMu      sync.RWMutex
	source        Source
	queries       *appQueries

	ws               *network.WSClient
	wsEnabled        *ui.Signal[bool]
	wsState          *ui.Signal[network.WSState]
	wsCtx            *ui.Context
	wsGen            uint64
	wsNextID         uint64
	wsListeners      map[uint64]func(network.WSPacket)
	wsStateSubs      map[uint64]func(network.WSState, bool)
	notifSeenIDs     *boundedIDSet
	chatSeenIDs      *boundedIDSet
	dark             *ui.Signal[bool]
	menuOpen         *ui.Signal[bool]
	router           *ui.Router
	panePost         *ui.Signal[*network.Post]
	bottomNavHidden  *ui.Signal[bool]
	chatRoomOpen     *ui.Signal[bool]
	swipeBackActive  bool
	swipeBackID      uint64
	swipeBackWidth   float32
	swipeBackGesture *ui.BackGesture
	lightbox         *ui.Signal[*iui.LightboxState]
	md               *markdown.Options
	timeline         *timeline

	composeMenu    *ui.Signal[bool]
	momentOpen     *ui.Signal[bool]
	momentMin      *ui.Signal[bool]
	momentExpanded *ui.Signal[bool]
	momentState    *composeState
	articleSeed    *composeState
	linkOpen       *ui.Signal[bool]
	linkState      *composeState
	draftsDirty    *ui.Signal[int]

	reactionOverrides    *ui.Signal[map[string]reactionSnapshot]
	bookmarkOverrides    *ui.Signal[map[string]bool]
	reactionDialogOpen   *ui.Signal[bool]
	reactionDialogPost   *ui.Signal[*network.Post]
	reactionDialogTab    *ui.Signal[string]
	reactionDialogFilter *ui.Signal[string]

	// Stickers: lookup cache for Markdown placeholders, the owned-pack store
	// shared by pickers, and the pack sheet dialog.
	stickerMu           sync.Mutex
	stickerCache        map[string]network.Sticker
	stickerTried        map[string]bool
	stickerInflight     map[string]bool
	stickerVersion      *ui.Signal[int]
	ownedStickers       *ui.Signal[[]network.StickerOwnership]
	ownedStickersLoad   *ui.Signal[bool]
	ownedStickersLoaded *ui.Signal[bool]
	ownedStickersErr    *ui.Signal[string]
	ownedStickersGen    int
	stickerSheetOpen    *ui.Signal[bool]
	stickerSheetPack    *ui.Signal[*network.StickerPack]
	stickerSheetList    *ui.Signal[[]network.Sticker]
	stickerSheetOwned   *ui.Signal[bool]
	stickerSheetErr     *ui.Signal[string]
	stickerSheetLoad    *ui.Signal[bool]
	stickerSheetGen     int

	// Background tasks (file uploads, post publishing) and their sheet.
	tasks        *taskStore
	taskSheet    *ui.Signal[bool]
	taskExpanded *ui.Signal[map[string]bool]
	uploads      *uploadManager

	// System overlay windows (desktop) and the top notification lane.
	taskWin             *overlayWindow
	taskWinShown        *ui.Signal[bool]
	taskWinWant         bool
	taskWinSyncPosted   bool
	notices             *notificationOverlayStore
	noticeWin           *overlayWindow
	noticeWinShown      *ui.Signal[bool]
	noticeWinWant       bool
	noticeWinSyncPosted bool
	chatActive          *chatStore
	pickFiles           func(multiple bool, filters []iuf.FileFilter) ([]string, error)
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
	router := ui.NewRouter(pathExplore)
	// Subpages slide a short way in from the right as they fade, as Solian's
	// route pages do. The app's own touch gesture takes the page back through
	// BackGesture, so the router's built-in edge swipe stays off to keep one
	// gesture in charge.
	router.Transition = ui.PageSlideFade
	router.DisableEdgeSwipe = true
	a := &App{
		server:          server,
		source:          source,
		router:          router,
		me:              ui.NewSignalFunc[*network.CurrentAccount](nil, nil),
		notifUnread:     ui.NewSignal(0),
		chatUnread:      ui.NewSignal(0),
		draftsDirty:     ui.NewSignal(0),
		taskWinShown:    ui.NewSignal(false),
		noticeWinShown:  ui.NewSignal(false),
		notices:         newNotificationOverlayStore(),
		wsEnabled:       ui.NewSignal(false),
		wsState:         ui.NewSignal(network.WSStateDisconnected),
		wsListeners:     map[uint64]func(network.WSPacket){},
		wsStateSubs:     map[uint64]func(network.WSState, bool){},
		notifSeenIDs:    newBoundedIDSet(512),
		chatSeenIDs:     newBoundedIDSet(512),
		panePost:        ui.NewSignalFunc[*network.Post](nil, nil),
		bottomNavHidden: ui.NewSignal(false),
		chatRoomOpen:    ui.NewSignal(false),
		md: &markdown.Options{
			Theme:              &mdTheme,
			PreserveLineBreaks: true,
			LoadImage:          netimage.Resolver(1600),
			Extensions:         parser.Default | parser.ExtEmotes,
		},
		stickerCache:        map[string]network.Sticker{},
		stickerTried:        map[string]bool{},
		stickerInflight:     map[string]bool{},
		stickerVersion:      ui.NewSignal(0),
		ownedStickers:       ui.NewSignalFunc[[]network.StickerOwnership](nil, nil),
		ownedStickersLoad:   ui.NewSignal(false),
		ownedStickersLoaded: ui.NewSignal(false),
		ownedStickersErr:    ui.NewSignal(""),
		stickerSheetOpen:    ui.NewSignal(false),
		stickerSheetPack:    ui.NewSignalFunc[*network.StickerPack](nil, nil),
		stickerSheetList:    ui.NewSignalFunc[[]network.Sticker](nil, nil),
		stickerSheetOwned:   ui.NewSignal(false),
		stickerSheetErr:     ui.NewSignal(""),
		stickerSheetLoad:    ui.NewSignal(false),
	}
	a.prefs = ui.NewSignal(defaultPreferences(a.server))
	a.localeApplier = func(tag string) {
		if a.win != nil {
			iuf.App.SetLocale(tag)
		}
	}
	a.md.InlineEmote = a.inlineEmote
	a.queries = newAppQueries(a)
	a.timeline = newTimeline(a)
	a.tasks = newTaskStore()
	a.uploads = newUploadManager(a)
	// Every navigation through the router — the app's own, a link, a back
	// key or a gesture — clears transient chrome the same way.
	a.router.BeforeNavigate = func(ui.NavigationEvent) bool {
		a.resetNavChrome()
		a.stopSwipeDrag()
		return true
	}
	return a
}

// pushRoute goes to path after the page shown, carrying an optional value
// the router keeps with the entry of the history.
func (a *App) pushRoute(path string, value ...any) {
	a.resetNavChrome()
	a.stopSwipeDrag()
	a.panePost.Set(nil)
	a.router.Push(path, value...)
}

// replaceRoute shows path as a tab root, forgetting the pages before it, as
// the rail destinations and dashboard shortcuts do.
func (a *App) replaceRoute(path string, value ...any) {
	a.resetNavChrome()
	a.stopSwipeDrag()
	a.panePost.Set(nil)
	a.router.Reset(path, value...)
}

func (a *App) popRoute() {
	a.stopSwipeDrag()
	if a.router.CanGoBack() {
		a.router.Back()
		return
	}
	if a.panePost.Peek() != nil {
		a.panePost.Set(nil)
	}
}

func (a *App) resetExplore() {
	a.replaceRoute(pathExplore)
}

func (a *App) openPost(p network.Post, forceFullPage bool) {
	c := ui.Current()
	isWide := c != nil && c.Size().Get().Width >= wideBreakpoint
	if isWide && a.router.Path() == pathExplore && !forceFullPage {
		cp := p
		a.panePost.Set(&cp)
		return
	}
	a.pushRoute(postPath(p.ID), p)
}

func (a *App) openCategories() {
	a.pushRoute(pathCategories)
}

func (a *App) openCategory(cat network.Category) {
	title := strings.TrimSpace(cat.Name)
	if title == "" {
		title = cat.Slug
	}
	a.pushRoute(categoryPath(cat.Slug), title)
}

func (a *App) openTag(tag network.Tag) {
	title := strings.TrimSpace(tag.Name)
	if title == "" {
		title = "#" + tag.Slug
	} else if !strings.HasPrefix(title, "#") {
		title = "#" + title
	}
	a.pushRoute(tagPath(tag.Slug), title)
}

func (a *App) openShuffle() {
	a.pushRoute(pathShuffle)
}

func (a *App) openPublisher(pub *network.Publisher) {
	if pub == nil {
		return
	}
	a.pushRoute(publisherPath(pub.Name), pub)
}

func (a *App) openSearch() {
	a.pushRoute(pathSearch)
}

func (a *App) openRealms() {
	a.pushRoute(pathRealms)
}

func (a *App) openRealm(r network.Realm) {
	a.pushRoute(realmPath(r.Slug), r)
}

func (a *App) openAccount(name string) {
	name = strings.TrimPrefix(strings.TrimSpace(name), "@")
	if name == "" {
		return
	}
	a.pushRoute(accountPath(name))
}

func (a *App) openSettings() {
	a.pushRoute(pathSettings)
}

func (a *App) openAbout() {
	a.pushRoute(pathAbout)
}

func (a *App) openDashboard() {
	a.pushRoute(pathDashboard)
}

func (a *App) openWallet() {
	a.pushRoute(pathWallet)
}

func (a *App) openTransaction(tx network.Transaction) {
	a.pushRoute(transactionPath(tx.ID), tx)
}

func (a *App) openChat() {
	a.pushRoute(pathChat)
}

func (a *App) openStickerMarketplace() {
	a.pushRoute(pathStickers)
}

func (a *App) openProgress() {
	a.pushRoute(pathProgress)
}

func (a *App) openLeveling() {
	a.pushRoute(pathLeveling)
}

func (a *App) openRelationships() {
	a.pushRoute(pathRelationships)
}

func (a *App) openBookmarks() {
	a.pushRoute(pathBookmarks)
}

func (a *App) openDrafts() {
	a.pushRoute(pathDrafts)
}

func (a *App) openAccountSettings() {
	a.pushRoute(pathAccountSettings)
}

func (a *App) openActionLogs() {
	a.pushRoute(pathActionLogs)
}

func (a *App) openPunishments() {
	a.pushRoute(pathPunishments)
}

func (a *App) openAffiliations() {
	a.pushRoute(pathAffiliations)
}

func (a *App) openAccountUpdateProfile() {
	a.pushRoute(pathAccountUpdate)
}

func (a *App) openAccountBoardEdit() {
	a.pushRoute(pathAccountBoard)
}

func (a *App) openStore() {
	a.pushRoute(pathStore)
}

func (a *App) openNotifications() {
	a.pushRoute(pathNotifications)
}

func (a *App) openLogin() {
	a.pushRoute(pathLogin)
}

func (a *App) openCreateAccount() {
	a.pushRoute(pathCreateAccount)
}

func (a *App) openCalendar(name string) {
	a.pushRoute(calendarPath(name))
}

func (a *App) openCalendarEvent(username, eventID string) {
	if strings.TrimSpace(eventID) == "" {
		return
	}
	a.pushRoute(calendarEventPath(username, eventID))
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
	changed := a.server != server
	a.server = server
	a.sourceMu.Lock()
	_, isClient := a.source.(*network.Client)
	if isClient {
		cl := network.NewClient(server)
		cl.SetToken(a.token)
		a.source = cl
	}
	a.sourceMu.Unlock()
	if changed {
		a.clearQueries()
	}
	if changed && a.wsCtx != nil {
		a.restartWebSocket(a.wsCtx)
	}
}

// querySource returns the current data source for a fetch goroutine. Main
// thread reads can use a.source directly; setServer swaps it under sourceMu.
func (a *App) querySource() Source {
	a.sourceMu.RLock()
	defer a.sourceMu.RUnlock()
	return a.source
}

// clearQueries drops cached data, as on sign-in, sign-out or a server
// change: another account must not see the previous one's wallet or feed.
func (a *App) clearQueries() {
	if a.queries != nil {
		a.queries.cache.Clear()
	}
	a.clearStickerState()
}

func (a *App) setToken(token string) {
	a.applyToken(token, "", true)
}

func (a *App) setSession(token, refreshToken string) {
	a.applyToken(token, refreshToken, true)
}

func (a *App) refreshUnreadCounts(c *ui.Context) {
	if c == nil || a.source == nil || strings.TrimSpace(a.token) == "" {
		return
	}
	if ns, ok := a.source.(NotificationUnreadCountSource); ok {
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			n, err := ns.GetNotificationUnreadCount(ctx)
			if err != nil {
				return
			}
			if n < 0 {
				n = 0
			}
			c.Post(func() {
				if strings.TrimSpace(a.token) != "" {
					a.notifUnread.Set(n)
				}
			})
		}()
	}
	a.refreshChatUnreadCount(c)
}

func (a *App) applyToken(token, refreshToken string, persist bool) {
	prev := a.token
	a.token = strings.TrimSpace(token)
	a.refreshToken = strings.TrimSpace(refreshToken)
	if cl, ok := a.source.(*network.Client); ok {
		cl.SetToken(a.token)
	}
	if persist {
		a.persistSession()
	}
	if a.token != prev {
		a.clearQueries()
	}
	if a.token == "" {
		a.notifSeenIDs = newBoundedIDSet(512)
		a.chatSeenIDs = newBoundedIDSet(512)
		a.stopWebSocket()
		a.clearNotices()
	} else if a.wsCtx != nil && a.token != prev {
		a.restartWebSocket(a.wsCtx)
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
	a.taskSheet = ui.NewSignal(false)
	a.taskExpanded = ui.NewSignalFunc(map[string]bool{}, nil)
	a.tasks.attach(c)
	a.reactionOverrides = ui.NewSignalFunc(map[string]reactionSnapshot{}, nil)
	a.bookmarkOverrides = ui.NewSignalFunc(map[string]bool{}, nil)
	a.reactionDialogOpen = ui.NewSignal(false)
	a.reactionDialogPost = ui.NewSignalFunc[*network.Post](nil, nil)
	a.reactionDialogTab = ui.NewSignal("overview")
	a.reactionDialogFilter = ui.NewSignal("")
	lastAppearance := ""
	ui.Effect(func() {
		p := a.prefs.Get()
		key := p.ThemeMode + "\x00" + p.Accent
		if key != lastAppearance {
			lastAppearance = key
			a.applyTheme(c, p)
		}
		c.SetMotion(motionSetting(p.DisableAnimation))
	})
	ui.Effect(func() {
		if a.dark != nil {
			a.dark.Set(c.Theme().Dark)
		}
	})
	ui.Shortcut(ui.Cmd, ui.KeyR, a.timeline.refresh)
	ui.Shortcut(ui.Cmd|ui.Shift, ui.KeyD, func() {
		if a.dark != nil && a.dark.Peek() {
			a.setThemeMode(ThemeModeLight)
		} else {
			a.setThemeMode(ThemeModeDark)
		}
	})
	ui.Shortcut(0, ui.KeyEscape, a.popRoute)

	a.wsCtx = c
	ui.OnCleanup(a.stopWebSocket)
	if strings.TrimSpace(a.token) != "" {
		if a.me.Peek() == nil {
			a.fetchCurrentAccount(c, true)
		}
		a.refreshUnreadCounts(c)
		a.startWebSocket(c)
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
	a.reactionDialogView()
	a.stickerPackSheetView()
	a.composeMenuView(c)
	a.momentOverlay()
	a.linkComposeView()
	a.taskOverlay(c)
	a.notificationsOverlay(c)
	a.taskSheetView()
}

func (a *App) rail() {
	ui.Dynamic(func() {
		cur := a.router.Path()
		items := []iui.RailItem{
			{Key: "dashboard", Label: locales.NavDashboard(), Icon: iui.GridIcon, Active: cur == pathDashboard},
			{Key: "explore", Label: locales.NavExplore(), Icon: iui.CompassIcon, Active: cur == pathExplore},
			{Key: "search", Label: locales.NavSearch(), Icon: iui.SearchIcon, Active: cur == pathSearch},
			{Key: "realms", Label: locales.TabRealms(), Icon: iui.UsersIcon, Active: cur == pathRealms || pathIsRealmDetail(cur)},
			{Key: "chat", Label: locales.NavMessages(), Icon: iui.ChatListIcon, Badge: a.chatUnread.Get(), Active: cur == pathChat},
			a.accountNavItem(pathInAccountSection(cur)),
			{Key: "wallet", Label: locales.NavWallet(), Icon: iui.WalletIcon, Active: pathIsWallet(cur)},
			{Key: "tools", Label: locales.SettingsTitle(), Icon: iui.SlidersIcon, Active: cur == pathSettings || cur == pathAbout},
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

func (a *App) accountNavItem(active bool) iui.RailItem {
	me := a.me.Get()
	item := iui.RailItem{
		Key:    "account",
		Label:  locales.NavAccount(),
		Icon:   iui.AccountCircleIcon,
		Badge:  a.notifUnread.Get(),
		Active: active,
	}
	if me != nil {
		name := me.DisplayName()
		avatarURL := network.CurrentAccountPictureURL(a.server, me)
		item.Custom = func(bool) ui.Element {
			wrap := ui.Box().Style(s.Of(s.Width(28), s.Height(28), s.NoShrink(true)))
			wrap.Children(func() {
				remoteAvatar(name, avatarURL, iui.AvatarOptions{Size: iui.AvatarSm})
			})
			return wrap
		}
	}
	return item
}

func (a *App) bottomItems() []iui.RailItem {
	cur := a.router.Path()
	return []iui.RailItem{
		{Key: "dashboard", Label: locales.NavDashboard(), Icon: iui.GridIcon, Active: cur == pathDashboard},
		{Key: "explore", Label: locales.NavExplore(), Icon: iui.CompassIcon, Active: cur == pathExplore},
		{Key: "chat", Label: locales.NavMessages(), Icon: iui.ChatListIcon, Badge: a.chatUnread.Get(), Active: cur == pathChat},
		a.accountNavItem(pathInAccountSection(cur)),
	}
}

func (a *App) onNav(it iui.RailItem) {
	if a.menuOpen != nil {
		a.menuOpen.Set(false)
	}
	switch it.Key {
	case "explore":
		a.resetExplore()
		if len(a.timeline.eventListPeek()) == 0 && a.timeline.c != nil {
			a.timeline.refresh()
		} else {
			a.timeline.scrollTop()
		}
	case "dashboard":
		a.replaceRoute(pathDashboard)
	case "search":
		a.replaceRoute(pathSearch)
	case "realms":
		a.replaceRoute(pathRealms)
	case "wallet":
		a.replaceRoute(pathWallet)
	case "chat":
		a.replaceRoute(pathChat)
	case "account":
		a.replaceRoute(pathAccountHub)
	case "notifications":
		a.replaceRoute(pathNotifications)
	case "categories":
		a.replaceRoute(pathCategories)
	case "tools":
		a.replaceRoute(pathSettings)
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
		stage := ui.Box().Style(s.Of(
			s.Grow(1), s.Width(s.Fill), s.MinHeight(0),
		)).OnTouch(a.swipeBackTouch)
		stage.Children(func() {
			a.router.View(func(r *ui.Route) { a.routePage(r, wide) })
		})

		// Narrow windows swap the rail for a floating bottom navigation bar.
		ui.Show(func() bool { return a.bottomNavVisible(c) }, func() {
			host := ui.Box().Style(s.Of(
				s.Position(s.Absolute), s.Left(0), s.Right(0), s.Bottom(12),
				s.Padding(0, 12), s.Align(s.Center), s.ZIndex(50),
				appMotion,
				s.Enter(s.Opacity(0), s.Y(12), s.Scale(0.96)),
				s.Exit(s.Opacity(0), s.Y(12), s.Scale(0.96)),
			)).PassThrough(true)
			host.Children(func() {
				ui.Box().Style(s.Of(
					s.Width(s.Fill), s.MaxWidth(440),
					s.Y(func() float32 {
						if a.bottomNavRetracted() {
							return bottomNavHeight + bottomNavGutter + 24
						}
						return 0
					}),
					navMotion,
				)).Children(func() {
					ui.Dynamic(func() {
						iui.BottomNav(a.bottomItems(), a.onNav, iui.BottomNavOptions{Label: locales.NavMain()})
					})
				})
			})
		})

		// The floating compose button, above the bottom bar on narrow windows;
		// it steps aside while the Moments overlay is open.
		ui.Show(func() bool { return a.router.Path() == pathExplore && !a.momentOpen.Get() }, func() {
			fabHost := ui.Box().Style(s.Of(
				s.Position(s.Absolute), s.Right(16),
				s.Bottom(func() float32 {
					if wide() || (a.bottomNavVisible(c) && a.bottomNavRetracted()) {
						return 16
					}
					return 82
				}),
				s.ZIndex(51),
				navMotion,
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

		// App-wide floating WebSocket connection status indicator (matching Solian's AppScaffold).
		a.wsStatusPill(c)
	})
}

// explorePage renders the Explore tab: the timeline beside its detail pane,
// which keeps its place while the router keeps this page in the history.
func (a *App) explorePage(wide func() bool) {
	c := ui.Current()
	exploreHost := ui.Row().Style(s.Of(
		s.Direction(s.Horizontal), s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Stretch),
	))
	exploreHost.Children(func() {
		ui.Box().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Height(s.Fill))).Children(func() {
			a.timeline.view()
		})
		// The detail pane stays mounted and animates its width from zero,
		// so opening and closing slides the feed's room instead of
		// snapping the window in two.
		pane := ui.Box().Style(s.Of(
			s.Width(func() float32 {
				if wide() && a.panePost.Get() != nil {
					return c.Size().Get().Width / 2
				}
				return 0
			}),
			s.NoShrink(true), s.Height(s.Fill), s.Overflow(s.Clip), paneMotion,
		))
		pane.Children(func() {
			ui.Dynamic(func() {
				if p := a.panePost.Get(); p != nil && wide() {
					a.detailPaneView(*p)
				}
			})
		})
	})
}
