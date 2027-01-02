// Package ui is Solian's native UI: the shell, the Explore timeline and
// the post, category, publisher and shuffle pages.
package ui

import (
	"context"
	"strings"
	"sync"
	"time"

	_ "golang.org/x/image/webp" // Solian's CDN serves WebP

	"solian/assets"
	"solian/internal/app/store"
	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf"
	"src.solsynth.dev/islandui/iuf/blueprints/iui"
	"src.solsynth.dev/islandui/iuf/icons"
	s "src.solsynth.dev/islandui/iuf/style"
	"src.solsynth.dev/islandui/iuf/ui"
	"src.solsynth.dev/islandui/iuf/ui/markdown"
	"src.solsynth.dev/islandui/iuf/ui/markdown/parser"
	"src.solsynth.dev/islandui/iuf/ui/netimage"
	"src.solsynth.dev/islandui/iuf/ui/video"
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
// while open, nothing while closed. The feed takes the room it gives back.
var paneMotion = iui.PaneMotion

// paneCardMotion fades the pane's card in as the pane slides open.
var paneCardMotion = iui.ContentMotion

// NotificationUnreadCountSource optionally supplies the unread notification count.
type NotificationUnreadCountSource interface {
	GetNotificationUnreadCount(ctx context.Context) (int, error)
}

// ChatUnreadCountSource optionally supplies the total unread chat message count
// from GET /messager/chat/unread.
type ChatUnreadCountSource interface {
	GetChatUnreadCount(ctx context.Context) (int, error)
}

// App is the window's model. Its state lives in small stores, one per
// concern, so pages and views coordinate through a store instead of a single
// shared grab bag.
type App struct {
	session     *store.Session
	prefs       *store.PreferencesStore
	background  *backgroundStore
	shell       *shellStore
	nav         *store.NavStore
	queries     *store.Queries
	realtime    *realtimeStore
	chat        *chatStore
	compose     *composeStore
	reactions   *reactionsStore
	postActions *postActionStore
	stickers    *stickerStore
	embeds      *embedStore
	tasks       *taskStore
	uploads     *uploadManager
	notices     *notificationOverlayStore
	calls       *callManager
	callJoin    *chatCallJoin
	timeline    *timeline
	audio       *audioStore
	openVideo   func(url string) (*ui.VideoPlayer, error)

	updateLabel     func() string
	checkForUpdates func()

	deepLinkMu      sync.Mutex
	pendingDeepLink string
	uiCtx           *ui.Context

	iosPushOnce    sync.Once
	iosPushTokenMu sync.Mutex
	iosPushToken   string
	iosCallOnce    sync.Once
	iosVoIPToken   string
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
	a := &App{}
	a.session = store.NewSession(source, server, store.SessionHooks{
		ClearQueries:      func() { a.clearQueries() },
		ResetChat:         func() { a.resetChatStore(true) },
		ClearNotices:      func() { a.clearNotices() },
		RealtimeRunning:   func() bool { return a.realtime != nil && a.realtime.ctx != nil },
		RestartRealtime:   func() { a.realtime.restart(a.realtime.ctx) },
		StopRealtime:      func() { a.realtime.stop() },
		ResetRealtimeSeen: func() { a.realtime.resetSeen() },
		TokensRefreshed:   func() { a.SyncIOSConfig() },
		AuthFailed: func() {
			clear := func() {
				if strings.TrimSpace(a.session.CurrentToken()) == "" {
					return
				}
				a.setToken("")
				a.session.Me.Set(nil)
				a.realtime.notifUnread.Set(0)
				a.realtime.chatUnread.Set(0)
				if a.uiCtx != nil {
					showSnackbar(a.uiCtx, locales.WsUnauthorized())
				}
			}
			if a.uiCtx != nil {
				a.uiCtx.Post(clear)
			} else {
				clear()
			}
		},
	})
	a.prefs = store.NewPreferencesStore(server)
	a.background = newBackgroundStore()
	a.shell = newShellStore()
	a.shell.md = &markdown.Options{
		Theme:              &mdTheme,
		PreserveLineBreaks: true,
		LoadImage:          netimage.Resolver(1600),
		Extensions:         parser.Default | parser.ExtEmotes,
	}
	a.shell.md.InlineEmote = a.inlineEmote
	chatMDTheme := mdTheme
	chatMDTheme.FontSize = chatBubbleFontSize
	a.shell.chatMD = &markdown.Options{
		Theme:              &chatMDTheme,
		PreserveLineBreaks: true,
		LoadImage:          netimage.Resolver(1600),
		Extensions:         parser.Default | parser.ExtEmotes,
		InlineEmote:        a.inlineEmote,
		ShareImages:        a.shell.md,
	}
	iuf.App.OnMemoryWarning(func() {
		if a.shell.md != nil {
			a.shell.md.TrimImages()
		}
	})
	a.nav = store.NewNavStore(pathExplore)
	a.realtime = newRealtimeStore(a)
	a.compose = newComposeStore()
	a.reactions = newReactionStore()
	a.postActions = newPostActionStore()
	a.stickers = newStickerStore()
	a.embeds = newEmbedStore(a)
	a.tasks = newTaskStore()
	a.uploads = newUploadManager(a)
	a.notices = newNotificationOverlayStore()
	a.calls = newCallManager(a)
	a.callJoin = newChatCallJoin(a)
	a.prefs.Applier = func(tag string) {
		if a.shell.win != nil {
			iuf.App.SetLocale(tag)
		}
	}
	a.queries = newAppQueries(a)
	a.timeline = newTimeline(a)
	a.audio = newAudioStore(a)
	a.openVideo = video.OpenURL
	// Every navigation through the router — the app's own, a link, a back
	// key or a gesture — clears transient chrome the same way.
	a.nav.Router.BeforeNavigate = func(ui.NavigationEvent) bool {
		a.resetNavChrome()
		a.stopSwipeDrag()
		return true
	}
	return a
}

// SetUpdateChecker wires the app's updater, as the express plugin provides:
// label is the current language's "Check for Updates…" text, and check runs
// the check.
func (a *App) SetUpdateChecker(label func() string, check func()) {
	a.updateLabel = label
	a.checkForUpdates = check
}

// pushRoute goes to path after the page shown, carrying an optional value
// the router keeps with the entry of the history.
func (a *App) pushRoute(path string, value ...any) {
	a.resetNavChrome()
	a.stopSwipeDrag()
	a.nav.PanePost.Set(nil)
	a.nav.Router.Push(path, value...)
}

// replaceRoute shows path as a tab root, forgetting the pages before it, as
// the rail destinations and dashboard shortcuts do.
func (a *App) replaceRoute(path string, value ...any) {
	a.resetNavChrome()
	a.stopSwipeDrag()
	a.nav.PanePost.Set(nil)
	a.nav.Router.Reset(path, value...)
}

func (a *App) popRoute() {
	a.stopSwipeDrag()
	if a.nav.Router.CanGoBack() {
		a.nav.Router.Back()
		return
	}
	if a.nav.PanePost.Peek() != nil {
		a.nav.PanePost.Set(nil)
	}
}

func (a *App) resetExplore() {
	a.replaceRoute(pathExplore)
}

func (a *App) openPost(p network.Post, forceFullPage bool) {
	c := ui.Current()
	isWide := c != nil && c.Size().Get().Width >= wideBreakpoint
	// Articles and blogs keep their own full-page reading layouts; every
	// other post reads in the wide Explore detail pane.
	if isWide && a.nav.Router.Path() == pathExplore && !forceFullPage && p.Type != 1 && p.Type != 2 {
		cp := p
		a.nav.PanePost.Set(&cp)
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

func (a *App) openAboutLicenses() {
	a.pushRoute(pathAboutLicenses)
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

func (a *App) openChatRoom(roomID string) {
	roomID = strings.TrimSpace(roomID)
	if roomID == "" {
		a.replaceRoute(pathChat)
		return
	}
	target := chatRoomPath(roomID)
	cur := a.nav.Router.Path()
	if cur == target {
		return
	}
	c := ui.Current()
	isWide := c != nil && c.Size().Get().Width >= wideBreakpoint
	if isWide && (strings.HasPrefix(cur, pathSpaces+"/rooms/") || strings.HasPrefix(cur, "/chat/rooms/")) {
		a.nav.Router.Replace(target)
		return
	}
	a.pushRoute(target)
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
	if a.notices == nil || a.notices.dialogOpen == nil {
		return
	}
	a.notices.dialogOpen.Set(true)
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
	a.compose.menu.Set(true)
}

func (a *App) setServer(server string) {
	a.session.SetServer(server)
	a.SyncIOSConfig()
}

// querySource returns the current data source for a fetch goroutine. Main
// thread reads can use a.session.Source directly; setServer swaps it under
// session.SourceMu.
func (a *App) querySource() Source {
	return a.session.QuerySource()
}

// clearQueries drops cached data, as on sign-in, sign-out or a server
// change: another account must not see the previous one's wallet or feed.
func (a *App) clearQueries() {
	if a.queries != nil {
		a.queries.Cache.Clear()
	}
	a.clearStickerState()
}

// ensureChatStore returns the app-wide chat store, creating it on first use.
// Keeping it alive across page mounts preserves rooms, summaries, drafts and
// loaded timelines when switching tabs; its on-disk snapshot restores them
// on the next launch and offline.
func (a *App) ensureChatStore(c *ui.Context, cs ChatSource) *chatStore {
	if a.chat != nil && !a.chat.closed.Load() && sameChatSource(a.chat.cs, cs) {
		return a.chat
	}
	if a.chat != nil {
		a.resetChatStore(false)
	}
	st := newChatStore(a, c, cs)
	a.chat = st
	return st
}

// resetChatStore closes the shared chat store and optionally deletes its
// on-disk cache (sign-out, server switch, manual clear cache).
func (a *App) resetChatStore(removeCache bool) {
	dbPath := a.chatDBPath()
	if st := a.chat; st != nil {
		a.chat = nil
		if a.shell != nil && a.shell.activeChat == st {
			a.shell.activeChat = nil
		}
		if removeCache {
			st.cacheDiscard.Store(true)
			path := st.cachePath
			st.cachePath = ""
			st.cacheMu.Lock()
			removeChatCacheFile(path)
			st.cacheMu.Unlock()
		}
		st.close()
	}
	if removeCache {
		removeChatCacheFile(a.chatCachePath())
		removeChatMessageStore(dbPath)
	}
}

func (a *App) setToken(token string) {
	a.applyToken(token, "", true)
}

func (a *App) setSession(token, refreshToken string) {
	a.applyToken(token, refreshToken, true)
}

func (a *App) setAuthToken(tok network.AuthToken) {
	exp, refExp := network.ResolveTokenExpiry(tok, time.Now())
	a.session.ApplySession(tok.Token, tok.RefreshToken, exp, refExp, true)
	a.SyncIOSConfig()
}

func (a *App) applyToken(token, refreshToken string, persist bool) {
	a.session.ApplyToken(token, refreshToken, persist)
	a.SyncIOSConfig()
}

// View returns the app's root view function.
func (a *App) View() {
	c := ui.Current()
	a.uiCtx = c
	a.shell.dark = ui.NewSignal(ui.Untrack(c.Theme).Dark)
	a.tasks.attach(c)
	a.audio.attach(c)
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
		a.shell.dark.Set(c.Theme().Dark)
	})
	ui.Shortcut(ui.Cmd, ui.KeyR, a.timeline.refresh)
	ui.Shortcut(ui.Cmd|ui.Shift, ui.KeyD, func() {
		if a.shell.dark.Peek() {
			a.setThemeMode(ThemeModeLight)
		} else {
			a.setThemeMode(ThemeModeDark)
		}
	})
	ui.Shortcut(0, ui.KeyEscape, a.popRoute)

	a.realtime.ctx = c
	a.calls.attach(c)
	ui.OnCleanup(a.realtime.stop)
	ui.OnCleanup(a.audio.close)
	ui.OnCleanup(func() { a.resetChatStore(false) })
	if strings.TrimSpace(a.session.Token) != "" {
		if a.session.Me.Peek() == nil {
			a.fetchCurrentAccount(c, true)
		}
		a.realtime.refreshUnreadCounts(c)
		a.realtime.start(c)
	}
	if a.hasPendingDeepLink() {
		c.Post(a.flushPendingDeepLink)
	}

	wide := func() bool { return c.Size().Get().Width >= wideBreakpoint }
	a.snackbar()
	iui.Frame(iui.FrameOptions{
		Title: "Solar Network",
		Wide:  wide,
		Rail:  a.rail,
		Background: func() ui.ImageSource {
			return a.background.backdrop(a.prefs.Get().ShowBackgroundImage)
		},
		Content: func() { a.page(wide) },
	})
	a.navigationDrawer()
	a.lightboxView(c)
	a.reactionDialogView()
	a.notificationsDialog()
	a.postDeleteDialog()
	a.stickerPackSheetView()
	a.embedModalsView()
	a.composeMenuView(c)
	a.momentOverlay()
	a.linkComposeView()
	a.taskOverlay(c)
	a.notificationsOverlay(c)
	a.incomingCallInviteDialog()
	a.chatCallJoinSheet()
	a.taskSheetView()
}

func (a *App) navActive(key string) bool {
	cur := a.nav.Router.Path()
	switch key {
	case "dashboard":
		return cur == pathDashboard
	case "explore":
		return cur == pathExplore
	case "search":
		return cur == pathSearch
	case "realms":
		return cur == pathRealms || pathIsRealmDetail(cur)
	case "chat":
		return pathInChatSection(cur)
	case "account":
		return pathInAccountSection(cur)
	case "wallet":
		return pathIsWallet(cur)
	case "creators":
		return pathIsCreatorSection(cur)
	case "tools":
		return cur == pathSettings || cur == pathAbout || cur == pathAboutLicenses
	}
	return false
}

// railItem builds a navigation destination with the outlined glyph inactive
// and its filled variant active.
func (a *App) railItem(key, label string, glyph rune) iui.RailItem {
	return iui.RailItem{
		Key:        key,
		Label:      label,
		Icon:       iui.GlyphIcon(glyph),
		ActiveIcon: iui.FilledGlyphIcon(glyph),
		Active:     a.navActive(key),
	}
}

func (a *App) rail() {
	ui.Dynamic(func() {
		chat := a.railItem("chat", locales.NavMessages(), icons.MaterialChat)
		chat.Badge = a.realtime.chatUnread.Get()
		items := []iui.RailItem{
			a.railItem("dashboard", locales.NavDashboard(), icons.MaterialGridView),
			a.railItem("explore", locales.NavExplore(), icons.MaterialExplore),
			a.railItem("search", locales.NavSearch(), icons.MaterialSearch),
			chat,
			a.accountNavItem(a.navActive("account")),
			a.railItem("wallet", locales.NavWallet(), icons.MaterialAccountBalanceWallet),
			a.railItem("creators", locales.CreatorHubTitle(), icons.MaterialBuild),
			a.railItem("tools", locales.SettingsTitle(), icons.MaterialTune),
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
				iui.GlyphIcon(icons.MaterialMenu).Element(21).Style(s.Of(s.Width(21), s.Height(21), s.TextColor(iui.BaseContent)))
			})
		}})
	})
}

func (a *App) accountNavItem(active bool) iui.RailItem {
	me := a.session.Me.Get()
	item := iui.RailItem{
		Key:        "account",
		Label:      locales.NavAccount(),
		Icon:       iui.GlyphIcon(icons.MaterialAccountCircle),
		ActiveIcon: iui.FilledGlyphIcon(icons.MaterialAccountCircle),
		Badge:      a.realtime.notifUnread.Get(),
		Active:     active,
	}
	if me != nil {
		name := me.DisplayName()
		avatarURL := network.CurrentAccountPictureURL(a.session.Server, me)
		avatarBH := network.CurrentAccountPictureBlurHash(me)
		item.Custom = func(bool) ui.Element {
			return remoteAvatar(name, avatarURL, iui.AvatarOptions{SizePx: 21, Blurhash: avatarBH})
		}
	}
	return item
}

func (a *App) bottomItems() []iui.RailItem {
	chat := a.railItem("chat", locales.NavMessages(), icons.MaterialChat)
	chat.Badge = a.realtime.chatUnread.Get()
	return []iui.RailItem{
		a.railItem("dashboard", locales.NavDashboard(), icons.MaterialGridView),
		a.railItem("explore", locales.NavExplore(), icons.MaterialExplore),
		chat,
		a.accountNavItem(a.navActive("account")),
	}
}

func (a *App) onNav(it iui.RailItem) {
	if it.Key == "menu" {
		a.toggleMenu()
		return
	}
	if a.shell.menuOpen != nil {
		a.shell.menuOpen.Set(false)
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
	case "creators":
		a.replaceRoute(pathCreators)
	case "chat":
		a.replaceRoute(pathChat)
	case "account":
		a.replaceRoute(pathAccountHub)
	case "notifications":
		a.openNotifications()
	case "categories":
		a.replaceRoute(pathCategories)
	case "tools":
		a.replaceRoute(pathSettings)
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
			a.nav.Router.View(func(r *ui.Route) {
				a.pageBackdrop(nil, func() { a.routePage(r, wide) })
			})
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
		ui.Show(func() bool { return a.nav.Router.Path() == pathExplore && !a.compose.momentOpen.Get() }, func() {
			fabHost := ui.Box().Style(s.Of(
				s.Position(s.Absolute), s.Right(func() float32 {
					// The FAB belongs to the feed column, so it steps left of
					// the detail pane instead of floating over its composer.
					if wide() && a.nav.PanePost.Get() != nil {
						return c.Size().Get().Width/2 + 16
					}
					return 16
				}),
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
				iui.Fab(locales.Compose(), iui.GlyphIcon(icons.MaterialEdit), a.openCompose)
			})
		})

		// Docked active-call bar while the call is minimized to another page.
		a.chatCallDock(c, wide)

		// App-wide floating WebSocket connection status indicator (matching Solian's AppScaffold).
		a.realtime.statusPill(c)
	})
}

// drawerItems returns all root destinations for the narrow navigation drawer,
// matching Solian's NavigationDrawer destination order.
func (a *App) drawerItems() []iui.RailItem {
	chat := a.railItem("chat", locales.NavMessages(), icons.MaterialChat)
	chat.Badge = a.realtime.chatUnread.Get()
	return []iui.RailItem{
		a.railItem("dashboard", locales.NavDashboard(), icons.MaterialGridView),
		a.railItem("explore", locales.NavExplore(), icons.MaterialExplore),
		a.railItem("search", locales.NavSearch(), icons.MaterialSearch),
		chat,
		a.railItem("realms", locales.TabRealms(), icons.MaterialGroup),
		a.accountNavItem(a.navActive("account")),
		a.railItem("wallet", locales.NavWallet(), icons.MaterialAccountBalanceWallet),
		a.railItem("creators", locales.CreatorHubTitle(), icons.MaterialBuild),
		a.railItem("tools", locales.SettingsTitle(), icons.MaterialTune),
	}
}

// navigationDrawer mounts the Material 3 modal navigation drawer for narrow
// windows, matching Solian's NavigationDrawer and account header card.
func (a *App) navigationDrawer() {
	if a.shell.menuOpen == nil {
		return
	}
	iui.NavigationDrawer(a.shell.menuOpen, a.drawerItems, a.onNav, iui.DrawerOptions{
		Label:  locales.NavMenu(),
		Header: a.navigationDrawerHeader,
	})
}

// navigationDrawerHeader renders Solian's 120 DIP account banner card at the
// top of the navigation drawer: profile artwork (when available), dark
// bottom-weighted gradient scrim, avatar or sign-in icon, name/handle, and a
// trailing chevron that opens the Account tab.
func (a *App) navigationDrawerHeader() {
	ui.Dynamic(func() {
		me := a.session.Me.Get()
		signedIn := strings.TrimSpace(a.session.Token) != "" || me != nil
		bgURL := ""
		if me != nil {
			bgURL = network.CurrentAccountBackgroundURL(a.session.Server, me)
		}

		cardWrap := ui.Box().Style(s.Of(
			s.Width(s.Fill), s.Padding(16, 16, 8, 16), s.NoShrink(true),
		))
		cardWrap.Children(func() {
			card := ui.ButtonBase().Label(locales.NavAccount()).Style(s.Of(
				s.Position(s.Relative), s.Width(s.Fill), s.Height(120),
				s.Radius(16), s.Overflow(s.Clip), s.Background(iui.Base300),
				s.Align(s.Stretch), s.Justify(s.End),
				iui.CardMotion,
			))
			card.OnClick(func() {
				a.onNav(iui.RailItem{Key: "account", Label: locales.NavAccount()})
			})
			card.Children(func() {
				if bgURL != "" {
					src := netimage.Load(bgURL, netimage.Options{MaxSide: 640})
					ui.Box().Style(s.Of(
						s.Position(s.Absolute), s.Top(0), s.Right(0), s.Bottom(0), s.Left(0),
					)).PassThrough(true).Children(func() {
						ui.Dynamic(func() {
							if v := src.Get(); v != nil {
								if bm, ok := v.(*ui.Bitmap); ok && bm != nil {
									ui.Image(bm).Fit(ui.Cover).Style(s.Of(s.Width(s.Fill), s.Height(s.Fill)))
								}
							}
						})
					})
				}

				// Dark gradient scrim for legible white text over artwork or fallback surface.
				ui.Box().Style(s.Of(
					s.Position(s.Absolute), s.Top(0), s.Right(0), s.Bottom(0), s.Left(0),
					ui.GradientFill(ui.LinearGradient{
						Angle: 180,
						From:  s.RGBA(0, 0, 0, 0.12),
						To:    s.RGBA(0, 0, 0, 0.48),
					}),
				)).PassThrough(true)

				// Foreground identity row pinned to the bottom of the 120 DIP banner.
				ui.Row().Style(s.Of(
					s.Direction(s.Horizontal), s.Width(s.Fill),
					s.Padding(12), s.Align(s.End), s.Gap(10),
				)).Children(func() {
					if me != nil {
						avatarURL := network.CurrentAccountPictureURL(a.session.Server, me)
						ui.Box().Style(s.Of(s.Width(36), s.Height(36), s.NoShrink(true))).Children(func() {
							remoteAvatar(me.DisplayName(), avatarURL, iui.AvatarOptions{Size: iui.AvatarMd, Blurhash: network.CurrentAccountPictureBlurHash(me)})
						})
					} else {
						icon := iui.LoginIcon
						if signedIn {
							icon = iui.AccountCircleIcon
						}
						ui.Box().Style(s.Of(
							s.Width(36), s.Height(36), s.Radius(18), s.NoShrink(true),
							s.Background(iui.PrimaryContainer), s.TextColor(iui.PrimaryContainerContent),
							s.Align(s.Center), s.Justify(s.Center),
						)).Children(func() {
							icon.Element(20).Style(s.TextColor(iui.PrimaryContainerContent))
						})
					}

					ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
						if !signedIn {
							ui.Text(locales.NotLoggedIn()).Style(s.Of(
								s.Font(iui.FontSans), s.FontSize(14), s.FontWeight(s.Semibold),
								s.TextColor(s.Hex("#ffffff")), s.SingleLine(true),
							))
							ui.Text(locales.TapToSignIn()).Style(s.Of(
								s.Font(iui.FontSans), s.FontSize(12),
								s.TextColor(s.RGBA(255, 255, 255, 0.72)), s.SingleLine(true),
							))
						} else {
							title := locales.NavAccount()
							handle := ""
							if me != nil {
								title = me.DisplayName()
								if me.Name != "" {
									handle = "@" + me.Name
								}
							}
							ui.Text(title).Style(s.Of(
								s.Font(iui.FontSans), s.FontSize(14), s.FontWeight(s.Semibold),
								s.TextColor(s.Hex("#ffffff")), s.SingleLine(true),
							))
							if handle != "" {
								ui.Text(handle).Style(s.Of(
									s.Font(iui.FontSans), s.FontSize(12),
									s.TextColor(s.RGBA(255, 255, 255, 0.72)), s.SingleLine(true),
								))
							}
						}
					})

					iui.ChevronRightIcon.Element(20).Style(s.Of(
						s.NoShrink(true), s.TextColor(s.Hex("#ffffff")),
					))
				})
			})
		})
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
				if wide() && a.nav.PanePost.Get() != nil {
					return c.Size().Get().Width / 2
				}
				return 0
			}),
			s.NoShrink(true), s.Height(s.Fill), s.Overflow(s.Clip), paneMotion,
		))
		pane.Children(func() {
			ui.Dynamic(func() {
				if p := a.nav.PanePost.Get(); p != nil && wide() {
					a.detailPaneView(*p)
				}
			})
		})
	})
}
