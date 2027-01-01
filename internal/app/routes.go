package app

import (
	"net/url"
	"strings"

	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf/blueprints/iui"
	"src.solsynth.dev/islandui/iuf/icons"
	s "src.solsynth.dev/islandui/iuf/style"
	"src.solsynth.dev/islandui/iuf/ui"
)

// Route paths. Standalone and tab pages follow Solian's web paths
// (Solian/lib/route.dart) where SolianNext has the same page, so a link to
// Solian can name the page it shows.
const (
	pathExplore             = "/explore"
	pathDashboard           = "/dashboard"
	pathSearch              = "/search"
	pathRealms              = "/realms"
	pathCategories          = "/posts/categories"
	pathShuffle             = "/posts/shuffle"
	pathChat                = "/chat"
	pathChatInvites         = "/chat/invites"
	pathChatGroups          = "/chat/groups"
	pathChatSearch          = "/chat/search"
	pathChatPins            = "/chat/pins"
	pathChatStorage         = "/settings/chat-room-storage"
	pathNotifications       = "/notifications"
	pathComposePost         = "/compose"
	pathComposeArticle      = "/articles/compose"
	pathAccountHub          = "/account"
	pathAccountSettings     = "/account/me/settings"
	pathAccountUpdate       = "/account/me/update"
	pathAccountBoard        = "/account/me/board"
	pathStore               = "/account/me/store"
	pathProgress            = "/account/me/progress"
	pathLeveling            = "/account/me/leveling"
	pathActionLogs          = "/account/me/action-logs"
	pathPunishments         = "/account/me/punishments"
	pathAffiliations        = "/account/me/affiliations"
	pathRelationships       = "/account/relationships"
	pathStickers            = "/account/stickers"
	pathWallet              = "/account/wallet"
	pathAuthFactors         = "/account/me/security/factors"
	pathAuthDevices         = "/account/me/security/devices"
	pathAuthSessions        = "/account/me/security/sessions"
	pathContacts            = "/account/me/security/contacts"
	pathConnections         = "/account/me/security/connections"
	pathSecurityPreferences = "/account/me/security/preferences"
	pathAuthorizedApps      = "/account/me/security/apps"
	pathAPIKeys             = "/account/me/security/api-keys"
	pathLogin               = "/auth/login"
	pathCreateAccount       = "/auth/create-account"
	pathSettings            = "/settings"
	pathConnectivity        = "/cf-ip-speed-test"
	pathAbout               = "/about"
	pathBookmarks           = "/bookmarks"
	pathDrafts              = "/drafts"
	pathDrive               = "/files"
	pathCreators            = "/creators"
	pathPublisherForm       = "/publisher-form"
	pathSurveys             = "/surveys"
	pathSurveyNew           = "/surveys/new"
)

// pathSegment escapes one part of a path, as the router's locations keep it.
func pathSegment(s string) string { return url.PathEscape(s) }

func postPath(id string) string { return "/posts/" + pathSegment(id) }

func categoryPath(slug string) string { return pathCategories + "/" + pathSegment(slug) }

func tagPath(slug string) string { return "/posts/tags/" + pathSegment(slug) }

func publisherPath(name string) string { return "/publishers/" + pathSegment(name) }

func realmPath(slug string) string { return pathRealms + "/" + pathSegment(slug) }

func realmManagePath(slug string) string { return realmPath(slug) + "/manage" }

func accountPath(name string) string { return "/accounts/" + pathSegment(name) }

func transactionPath(id string) string { return "/stargate/transactions/" + pathSegment(id) }

func calendarPath(name string) string { return "/calendar/" + pathSegment(routeCalendarName(name)) }

func calendarEventPath(name, eventID string) string {
	return calendarPath(name) + "/events/" + pathSegment(eventID)
}

// routeCalendarName normalizes the calendar owner in a calendar path.
func routeCalendarName(name string) string {
	name = strings.TrimPrefix(strings.TrimSpace(name), "@")
	if name == "" {
		return "me"
	}
	return name
}

func stickerPackPath(id string) string { return pathStickers + "/" + pathSegment(id) }

func affiliationDetailPath(id string) string { return pathAffiliations + "/" + pathSegment(id) }

func filePath(id string) string { return pathDrive + "/" + pathSegment(id) }

func chatRoomFormPath(editID string) string {
	editID = strings.TrimSpace(editID)
	if editID == "" {
		return pathChat + "/rooms/new"
	}
	return pathChat + "/rooms/" + pathSegment(editID) + "/edit"
}

func chatSearchPath(roomID string) string {
	roomID = strings.TrimSpace(roomID)
	if roomID == "" {
		return pathChatSearch
	}
	return pathChat + "/rooms/" + pathSegment(roomID) + "/search"
}

func chatPinsPath(roomID string) string {
	roomID = strings.TrimSpace(roomID)
	if roomID == "" {
		return pathChatPins
	}
	return pathChat + "/rooms/" + pathSegment(roomID) + "/pins"
}

func chatThreadPath(roomID, messageID string) string {
	roomID = strings.TrimSpace(roomID)
	if roomID == "" {
		return pathChat + "/threads/" + pathSegment(strings.TrimSpace(messageID))
	}
	return pathChat + "/rooms/" + pathSegment(roomID) + "/threads/" + pathSegment(strings.TrimSpace(messageID))
}

// creatorName normalizes a publisher name for a nested creator path.
func creatorName(name string) string {
	return strings.TrimPrefix(strings.TrimSpace(name), "@")
}

func creatorHubPath(name string) string {
	name = creatorName(name)
	if name == "" {
		return pathCreators
	}
	return pathCreators + "/" + pathSegment(name)
}

func publisherFormPath(name string) string {
	name = creatorName(name)
	if name == "" {
		return pathPublisherForm
	}
	return pathPublisherForm + "/" + pathSegment(name)
}

func publisherDomainsPath(name string) string {
	return creatorHubPath(name) + "/domains"
}

func publisherTagsPath(name string) string { return creatorHubPath(name) + "/tags" }

func publisherPostsPath(name string) string { return creatorHubPath(name) + "/posts" }

func postCollectionsPath(name string) string { return creatorHubPath(name) + "/collections" }

// creatorStickersPath is a publisher's sticker pack management page.
func creatorStickersPath(name string) string { return creatorHubPath(name) + "/stickers" }

// creatorStickerPackPath is one publisher sticker pack's detail page.
func creatorStickerPackPath(name, packID string) string {
	return creatorStickersPath(name) + "/" + pathSegment(strings.TrimSpace(packID))
}

func surveysPath(publisher string) string {
	publisher = creatorName(publisher)
	if publisher == "" {
		return pathSurveys
	}
	return creatorHubPath(publisher) + "/surveys"
}

func surveyDetailPath(id string) string { return pathSurveys + "/" + pathSegment(id) }

func surveyEditorPath(id string) string { return surveyDetailPath(id) + "/edit" }

func surveyNewPath(publisher string) string {
	publisher = creatorName(publisher)
	if publisher == "" {
		return pathSurveyNew
	}
	return creatorHubPath(publisher) + "/surveys/new"
}

// pathInAccountSection reports whether the page at path belongs to the
// Account tab: the account root and nested pages, account profiles and the
// auth pages. The wallet is its own rail destination.
func pathInAccountSection(path string) bool {
	switch path {
	case pathAccountHub, pathLogin, pathCreateAccount:
		return true
	case pathWallet:
		return false
	}
	if strings.HasPrefix(path, "/stargate/") {
		return false
	}
	return strings.HasPrefix(path, "/account/") || strings.HasPrefix(path, "/accounts/")
}

// pathIsWallet reports whether the page at path is the wallet or a
// transaction detail page.
func pathIsWallet(path string) bool {
	return path == pathWallet || strings.HasPrefix(path, "/stargate/transactions/") || strings.HasPrefix(path, "/orders/")
}

// pathIsCreatorSection reports whether the page at path belongs to the
// Creator Hub tab: the hub root, selected publisher and nested creator pages,
// plus the publisher create/edit form.
func pathIsCreatorSection(path string) bool {
	return strings.HasPrefix(path, pathCreators) ||
		path == pathPublisherForm || strings.HasPrefix(path, pathPublisherForm+"/")
}

// pathIsRealmDetail reports whether the page at path is a realm's detail
// page (not the list or the manage page).
func pathIsRealmDetail(path string) bool {
	return strings.HasPrefix(path, pathRealms+"/") && strings.Count(path, "/") == 2
}

// bottomNavRoute reports whether the page at path is one of the bottom
// navigation's destinations.
func bottomNavRoute(path string) bool {
	switch path {
	case pathDashboard, pathExplore, pathChat, pathAccountHub:
		return true
	}
	return false
}

// routePost returns the post carried by a post page's navigation, or the
// one named by its path when it was opened without one (a link or a
// restored history), which the page then fetches.
func routePost(r *ui.Route) network.Post {
	if p, ok := r.Value().(network.Post); ok && p.ID != "" {
		return p
	}
	return network.Post{ID: r.Param("id")}
}

// routePublisher returns the publisher carried by a publisher page's
// navigation, or the one named by its path.
func routePublisherAt(r *ui.Route) *network.Publisher {
	if p, ok := r.Value().(*network.Publisher); ok && p != nil && strings.TrimSpace(p.Name) != "" {
		return p
	}
	return &network.Publisher{Name: r.Param("name")}
}

// routeRealm returns the realm carried by a realm page's navigation, or
// the one named by its path.
func routeRealm(r *ui.Route) network.Realm {
	if realm, ok := r.Value().(network.Realm); ok && realm.Slug != "" {
		return realm
	}
	return network.Realm{Slug: r.Param("slug")}
}

// routeTransaction returns the transaction ID of a transaction page and the
// transaction its navigation carried, if any.
func routeTransaction(r *ui.Route) (string, network.Transaction) {
	id := r.Param("id")
	if tx, ok := r.Value().(network.Transaction); ok && tx.ID != "" {
		return id, tx
	}
	return id, network.Transaction{ID: id}
}

// routeTitle returns the string carried by a navigation (a category or tag
// name), or fallback when it carried none.
func routeTitle(r *ui.Route, fallback string) string {
	if s, ok := r.Value().(string); ok && strings.TrimSpace(s) != "" {
		return s
	}
	return fallback
}

// routePage renders the page at r, once when its entry first shows. Only
// Explore keeps its state while a subpage shows, as the timeline did before
// the router: subpages start fresh when returned to, so lists refetch and
// forms save cleanly.
func (a *App) routePage(r *ui.Route, wide func() bool) {
	if r.Path() != pathExplore {
		r.KeepAlive(false)
	}
	switch {
	case r.Match(pathExplore):
		r.Title(locales.NavExplore())
		a.explorePage(wide)
	case r.Match("/posts/categories/{slug}"):
		slug := r.Param("slug")
		title := routeTitle(r, slug)
		r.Title(title)
		a.filteredFeedPage(title, iui.GlyphIcon(icons.MaterialCategory), network.Query{Order: network.OrderLatest, Category: slug}, wide)
	case r.Match("/posts/tags/{slug}"):
		slug := r.Param("slug")
		title := routeTitle(r, "#"+slug)
		r.Title(title)
		a.filteredFeedPage(title, iui.GlyphIcon(icons.MaterialSell), network.Query{Order: network.OrderLatest, Tag: slug}, wide)
	case r.Match(pathCategories):
		r.Title(locales.CategoriesAndTags())
		a.categoriesPage(wide)
	case r.Match(pathShuffle):
		r.Title(locales.RandomWalk())
		a.filteredFeedPage(locales.RandomWalk(), iui.GlyphIcon(icons.MaterialShuffle), network.Query{Shuffle: true}, wide)
	case r.Match("/posts/{id}"):
		r.Title(locales.PostDetails())
		a.postDetailPage(routePost(r), wide)
	case r.Match("/publishers/{name}"):
		pub := routePublisherAt(r)
		r.Title(pub.DisplayName())
		a.publisherProfilePage(pub, wide)
	case r.Match("/fediverse/actors/{id}"):
		r.Title("@" + r.Param("id"))
		a.publisherProfilePageByName(r.Param("id"), wide)
	case r.Match(pathSearch):
		r.Title(locales.NavSearch())
		a.searchPage(wide)
	case r.Match("/realms/{slug}/manage"):
		r.Title(locales.RealmManage())
		a.realmManagePage(r.Param("slug"), wide)
	case r.Match("/realms/{slug}"):
		realm := routeRealm(r)
		r.Title(realm.DisplayName())
		a.realmDetailPage(realm, wide)
	case r.Match(pathRealms):
		r.Title(locales.TabRealms())
		a.realmsPage(wide)
	case r.Match("/accounts/{name}"):
		r.Title("@" + r.Param("name"))
		a.accountPage(r.Param("name"), wide)
	case r.Match(pathSettings):
		r.Title(locales.SettingsTitle())
		a.settingsPage(wide)
	case r.Match(pathConnectivity):
		r.Title(locales.ConnectivitySelfCheck())
		a.connectivityPage(wide)
	case r.Match(pathAbout):
		r.Title(locales.AboutTitle())
		a.aboutPage(wide)
	case r.Match(pathDashboard):
		r.Title(locales.NavDashboard())
		a.dashboardPage(wide)
	case r.Match(pathWallet):
		r.Title(locales.NavWallet())
		a.walletPage(wide)
	case r.Match("/orders/{id}"):
		r.Title(locales.WalletOrder())
		a.orderDetailPage(r.Param("id"), wide)
	case r.Match("/stargate/transactions/{id}"):
		r.Title(locales.TransactionDetails())
		id, tx := routeTransaction(r)
		a.transactionDetailPage(id, tx, wide)
	case r.Match(pathChat):
		r.Title(locales.NavMessages())
		a.chatPage(wide)
	case r.Match("/chat/rooms/new"):
		r.Title(locales.CreateChatRoom())
		a.chatRoomFormPage("", wide)
	case r.Match("/chat/rooms/{id}/edit"):
		r.Title(locales.EditChatRoom())
		a.chatRoomFormPage(r.Param("id"), wide)
	case r.Match("/chat/rooms/{id}/search"):
		r.Title(locales.ChatSearchTitle())
		a.chatSearchPage(r.Param("id"), wide)
	case r.Match(pathChatSearch):
		r.Title(locales.ChatSearchTitle())
		a.chatSearchPage("", wide)
	case r.Match("/chat/rooms/{id}/call"):
		r.Title(locales.ChatCallTitle())
		a.chatCallPage(r.Param("id"), wide)
	case r.Match("/chat/rooms/{id}/pins"):
		r.Title(locales.ChatPinnedMessages())
		a.chatPinsPage(r.Param("id"), wide)
	case r.Match(pathChatPins):
		r.Title(locales.ChatPinnedMessages())
		a.chatPinsPage("", wide)
	case r.Match("/chat/rooms/{id}/threads/{message}"):
		r.Title(locales.ChatThread())
		a.chatThreadPage(r.Param("id"), r.Param("message"), wide)
	case r.Match("/chat/threads/{message}"):
		r.Title(locales.ChatThread())
		a.chatThreadPage("", r.Param("message"), wide)
	case r.Match(pathChatInvites):
		r.Title(locales.Invites())
		a.chatInvitesPage(wide)
	case r.Match(pathChatGroups):
		r.Title(locales.ChatGroups())
		a.chatGroupsPage(wide)
	case r.Match(pathChatStorage):
		r.Title(locales.SettingsChatRoomStorage())
		a.chatStoragePage(wide)
	case r.Match(pathNotifications):
		r.Title(locales.NotificationsTitle())
		a.notificationsPage(wide)
	case r.Match(pathComposeArticle):
		a.articleComposePage(wide)
	case r.Match(pathComposePost):
		r.Title(locales.ComposeMomentTitle())
		a.composePostPage(wide)
	case r.Match(pathAccountHub + "/{section...}"):
		r.Title(locales.NavAccount())
		a.accountShell(r, wide, a.accountSectionPage)
	case r.Match(pathCreators + "/{aside...}"):
		r.Title(locales.CreatorHubTitle())
		a.creatorShell(r, wide, pathCreators, a.creatorSectionPage)
	case r.Match(pathPublisherForm + "/{aside...}"):
		r.Title(locales.CreatePublisherTitle())
		a.creatorShell(r, wide, pathPublisherForm, a.publisherFormSectionPage)
	case r.Match(pathLogin):
		r.Title(locales.LoginTitle())
		a.loginPage(wide)
	case r.Match(pathCreateAccount):
		a.createAccountPage(wide)
	case r.Match(oauthAuthorizePath()):
		r.Title(locales.AuthorizeAppTitle())
		a.oauthAuthorizePage(wide)
	case r.Match("/calendar/{name}/events/{id}"):
		r.Title(locales.CalendarEvent())
		a.calendarEventDetailPage(r.Param("name"), r.Param("id"), wide)
	case r.Match("/calendar/{name}"):
		r.Title(locales.EventCalendar())
		a.calendarPage(r.Param("name"), wide)
	case r.Match(pathBookmarks):
		r.Title(locales.BrowseFootprints())
		a.bookmarksPage(wide)
	case r.Match(pathDrafts):
		r.Title(locales.DraftBox())
		a.draftsPage(wide)
	case r.Match("/files/{id}"):
		r.Title(driveText("filePreviewDetailsTitle"))
		a.driveFileDetailPage(r.Param("id"), wide)
	case r.Match(pathDrive):
		r.Title(driveText("drive"))
		a.driveBrowserPage(wide)
	case r.Match(pathSurveyNew):
		r.Title(locales.SurveyCreate())
		a.surveyEditorPage("", "", wide)
	case r.Match("/surveys/{id}/edit"):
		r.Title(locales.SurveyEdit())
		a.surveyEditorPage(r.Param("id"), "", wide)
	case r.Match("/surveys/{id}"):
		r.Title(locales.SurveyView())
		a.surveyDetailPage(r.Param("id"), wide)
	case r.Match(pathSurveys):
		r.Title(locales.Surveys())
		a.surveysPage("", wide)
	default:
		r.Title(locales.PageNotFound())
		a.notFoundPage(wide)
	}
}

// accountSectionPage renders the page inside the Account Hub shell at in.
// The shell stays mounted while these pages replace each other, so pushing
// one animates only this pane.
func (a *App) accountSectionPage(in *ui.Route, wide func() bool) {
	in.KeepAlive(false)
	switch {
	case in.Path() == "/":
		in.Title(locales.NavAccount())
		if wide() {
			splitPaneEmptyMedallion(iui.GlyphIcon(icons.MaterialPerson), locales.NavAccount())
			return
		}
		a.accountHubPageMode(wide, false)
	case in.Match("/me/pulsar/works/{id}"):
		in.Title(locales.AccountPulsar())
		a.pulsarWorkDetailPage(in.Param("id"), wide)
	case in.Match("/me/pulsar"):
		in.Title(locales.AccountPulsar())
		a.pulsarManagePage(wide)
	case in.Match("/stickers/{id}"):
		in.Title(locales.StickerPackTitle())
		a.stickerPackDetailPage(in.Param("id"), wide)
	case in.Match("/stickers"):
		in.Title(locales.Stickers())
		a.stickersPage(wide)
	case in.Match("/me/qr"):
		in.Title(locales.AccountQrCodeTitle())
		a.accountQRPage(wide)
	case in.Match("/me/settings"):
		in.Title(locales.AccountSettings())
		a.accountSettingsPage(wide)
	case in.Match("/me/action-logs"):
		in.Title(locales.ActionLogs())
		a.actionLogsPage(wide)
	case in.Match("/me/punishments"):
		in.Title(locales.Punishments())
		a.punishmentsPage(wide)
	case in.Match("/me/affiliations/{id}"):
		in.Title(locales.AffiliationDetail())
		a.affiliationDetailPage(in.Param("id"), wide)
	case in.Match("/me/affiliations"):
		in.Title(locales.Affiliations())
		a.affiliationsPage(wide)
	case in.Match("/me/progress"):
		in.Title(locales.ProgressTitle())
		a.progressPage(wide)
	case in.Match("/me/leveling"):
		in.Title(locales.LevelingTitle())
		a.levelingPage(wide)
	case in.Match("/relationships"):
		in.Title(locales.RelationshipsTitle())
		a.relationshipsPage(wide)
	case in.Match("/me/update"):
		in.Title(locales.UpdateYourProfile())
		a.accountProfileEditorPage(wide)
	case in.Match("/me/board"):
		in.Title(locales.EditBoard())
		a.accountBoardEditorPage(wide)
	case in.Match("/me/store"):
		in.Title(locales.StoreTitle())
		a.storePage(wide)
	case in.Match("/me/check-in"):
		in.Title(locales.CheckIn())
		a.checkInPage(wide)
	case in.Match("/me/credits"):
		in.Title(locales.SocialCreditsTitle())
		a.creditsPage(wide)
	case in.Match("/me/activation"):
		in.Title(locales.ActivationTitle())
		a.activationPage(wide)
	case in.Match("/me/security/factors"):
		in.Title(locales.AccountAuthFactor())
		a.authFactorsPage(wide)
	case in.Match("/me/security/devices"):
		in.Title(locales.AuthDevicesTab())
		a.authDevicesPage(wide)
	case in.Match("/me/security/sessions"):
		in.Title(locales.AuthSessions())
		a.authSessionsPage(wide)
	case in.Match("/me/security/contacts"):
		in.Title(locales.AccountContactMethod())
		a.contactsPage(wide)
	case in.Match("/me/security/connections"):
		in.Title(locales.AccountConnections())
		a.connectionsPage(wide)
	case in.Match("/me/security/preferences"):
		in.Title(locales.SecurityMode())
		a.securityPreferencesPage(wide)
	case in.Match("/me/security/apps"):
		in.Title(locales.AuthorizedApps())
		a.authorizedAppsPage(wide)
	case in.Match("/me/security/api-keys"):
		in.Title(locales.ApiKeys())
		a.apiKeysPage(wide)
	case in.Match("/me/security/webdav"):
		in.Title(locales.StorageSettings())
		a.webdavPage(wide)
	default:
		in.Title(locales.PageNotFound())
		a.notFoundPage(wide)
	}
}

// creatorSectionPage renders the page inside the Creator Hub shell at in.
// The sidebar stays mounted while these pages replace each other, so pushing
// one animates only this pane.
func (a *App) creatorSectionPage(in *ui.Route, wide func() bool) {
	in.KeepAlive(false)
	switch {
	case in.Path() == "/":
		in.Title(locales.CreatorHubTitle())
		a.creatorHubRootContent("", wide)
	case in.Match("/{name}/surveys/new"):
		name := in.Param("name")
		in.Title(locales.SurveyCreate())
		a.surveyEditorPage("", name, wide)
	case in.Match("/{name}/surveys"):
		name := in.Param("name")
		in.Title(locales.Surveys())
		a.surveysPage(name, wide)
	case in.Match("/{name}/collections"):
		name := in.Param("name")
		in.Title(locales.Collections())
		a.postCollectionsPage(name, wide)
	case in.Match("/{name}/posts/{post}"):
		name := in.Param("name")
		in.Title(locales.PostDetails())
		a.publisherPostDetailPage(name, in.Param("post"), wide)
	case in.Match("/{name}/posts"):
		name := in.Param("name")
		in.Title(locales.PublisherPosts())
		a.publisherPostsPage(name, wide)
	case in.Match("/{name}/domains"):
		name := creatorName(in.Param("name"))
		in.Title(locales.VerifiedDomains())
		a.publisherDomainsContent(name)
	case in.Match("/{name}/tags"):
		name := creatorName(in.Param("name"))
		in.Title(locales.PublisherTags())
		a.publisherTagsContent(name)
	case in.Match("/{name}/stickers/{pack}"):
		name := creatorName(in.Param("name"))
		in.Title(locales.StickerPackTitle())
		a.creatorStickerPackContent(name, in.Param("pack"))
	case in.Match("/{name}/stickers"):
		name := creatorName(in.Param("name"))
		in.Title(locales.CreatorStickers())
		a.creatorStickersContent(name)
	case in.Match("/{name}"):
		in.Title(locales.CreatorHubTitle())
		a.creatorHubRootContent(creatorName(in.Param("name")), wide)
	default:
		in.Title(locales.PageNotFound())
		a.notFoundPage(wide)
	}
}

// publisherFormSectionPage renders the page inside the Creator Hub shell
// when the publisher form is open.
func (a *App) publisherFormSectionPage(in *ui.Route, wide func() bool) {
	in.KeepAlive(false)
	switch {
	case in.Path() == "/":
		in.Title(locales.CreatePublisherTitle())
		a.publisherFormContent("")
	case in.Match("/{name}"):
		in.Title(locales.EditPublisher())
		a.publisherFormContent(creatorName(in.Param("name")))
	default:
		in.Title(locales.PageNotFound())
		a.notFoundPage(wide)
	}
}

// creatorHubRootContent renders the Creator Hub's own page (root or a
// selected publisher's overview): the empty right card on wide windows, and
// the full hub content on narrow windows.
func (a *App) creatorHubRootContent(selected string, wide func() bool) {
	if wide() {
		splitPaneEmptyMedallion(iui.GlyphIcon(icons.MaterialBuild), locales.CreatorHubTitle())
		return
	}
	page := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Height(s.Fill), s.Background(iui.Base100),
	))
	page.Children(func() {
		a.creatorHubContent(selected, false)
	})
}
