package ui

import (
	"context"
	"net/url"
	"strings"
	"time"

	"solian/internal/network"
)

// ChatSlugSource optionally resolves a public chat room share link
// (/chat/{scope}/{slug}). *network.Client implements it.
type ChatSlugSource interface {
	GetChatRoomBySlug(ctx context.Context, scope, slug string) (network.ChatRoom, error)
}

// deepLinkTarget is the parsed form of a Solian deep link or action URI.
type deepLinkTarget struct {
	raw      string
	path     string
	query    url.Values
	segments []string
}

// parseDeepLinkTarget parses raw as a Solian link or bare in-app path.
func parseDeepLinkTarget(raw string) (deepLinkTarget, bool) {
	value := strings.TrimSpace(raw)
	if value == "" {
		return deepLinkTarget{}, false
	}
	if strings.HasPrefix(value, "/") {
		value = "https://solian.app" + value
	}
	u, err := url.Parse(value)
	if err != nil {
		return deepLinkTarget{}, false
	}
	path, ok := solianLinkToRoutePath(u)
	if !ok {
		return deepLinkTarget{}, false
	}
	path, rawQuery, _ := strings.Cut(path, "?")
	query := u.Query()
	if rawQuery != "" {
		if q, err := url.ParseQuery(rawQuery); err == nil {
			for k, vs := range q {
				query[k] = append(query[k], vs...)
			}
		}
	}
	if len(path) > 1 && strings.HasSuffix(path, "/") {
		path = strings.TrimSuffix(path, "/")
	}
	return deepLinkTarget{
		raw:      raw,
		path:     path,
		query:    query,
		segments: splitLinkSegments(path),
	}, true
}

// OpenDeepLink receives a URL from the host (URL scheme, universal link or
// notification payload) and routes it inside the app. It is safe to call
// before the window mounts; the target is applied once it is ready.
func (a *App) OpenDeepLink(raw string) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return
	}
	if !a.deepLinkReady() {
		a.deepLinkMu.Lock()
		a.pendingDeepLink = raw
		a.deepLinkMu.Unlock()
		return
	}
	a.postUI(func() { a.applyDeepLink(raw) })
}

func (a *App) deepLinkReady() bool {
	return a.shell != nil && (a.shell.win != nil || a.realtime != nil && a.realtime.ctx != nil)
}

// hasPendingDeepLink reports whether a link was queued before the window mounted.
func (a *App) hasPendingDeepLink() bool {
	a.deepLinkMu.Lock()
	defer a.deepLinkMu.Unlock()
	return a.pendingDeepLink != ""
}

// flushPendingDeepLink applies a deep link queued before the window mounted.
func (a *App) flushPendingDeepLink() {
	a.deepLinkMu.Lock()
	raw := a.pendingDeepLink
	a.pendingDeepLink = ""
	a.deepLinkMu.Unlock()
	if raw != "" {
		a.OpenDeepLink(raw)
	}
}

// applyDeepLink routes one Solian link or action URI. It returns whether the
// link was handled inside the app.
func (a *App) applyDeepLink(raw string) bool {
	t, ok := parseDeepLinkTarget(raw)
	if !ok {
		return false
	}

	// Wallet transfer requests and orders take precedence over generic routes.
	if _, ok := parseWalletTransferRequestID(raw); ok {
		a.replaceRoute(pathWallet)
		return true
	}
	if id, ok := parseWalletOrderID(raw); ok {
		a.pushRoute("/orders/" + pathSegment(id))
		return true
	}

	// Chat share links (scope/slug) resolve a public room before opening it.
	if link, ok := parseChatRoomShareLink(raw); ok {
		a.resolveChatShareLink(link)
		return true
	}

	switch {
	case t.path == "" || t.path == "/":
		a.replaceRoute(pathExplore)
		return true
	case t.path == "/notifications":
		a.openNotifications()
		return true
	case t.path == "/share":
		a.OpenPendingIOSShare()
		return true
	case t.path == "/iuf-share":
		// Handoff URL emitted by plugins/sharetarget's ShareExtension; the
		// share payload itself arrives through sharetarget.OnReceived.
		return true
	case t.path == "/dashboard":
		a.replaceRoute(pathDashboard)
		return true
	case t.path == "/compose":
		a.pushRoute(pathComposePost)
		return true
	case t.path == "/search":
		a.openSearchWithQuery(t.query.Get("q"))
		return true
	case t.path == "/chat":
		a.replaceRoute(pathChat)
		return true
	case strings.HasPrefix(t.path, "/chat/"):
		rest := t.segments[1:]
		if len(rest) == 1 {
			roomID, err := url.PathUnescape(rest[0])
			if err == nil {
				a.openChatRoom(roomID)
				return true
			}
		}
		// /chat/rooms/... and nested chat pages use the same routes as /spaces.
		a.replaceRoute(pathChat + "/" + strings.Join(t.segments[1:], "/"))
		return true
	case t.path == pathChat:
		a.replaceRoute(pathChat)
		return true
	case t.path == "/wallet" || t.path == "/account/wallet":
		a.replaceRoute(pathWallet)
		return true
	case t.path == "/login" || t.path == pathLogin:
		a.pushRoute(pathLogin)
		return true
	case t.path == "/create-account" || t.path == pathCreateAccount:
		a.pushRoute(pathCreateAccount)
		return true
	case t.path == oauthAuthorizePath():
		q := t.query
		if q == nil {
			q = url.Values{}
		}
		a.openOAuthAuthorize(q)
		return true
	}

	if isNativeRoutePath(t.path) {
		target := t.path
		if encoded := t.query.Encode(); encoded != "" {
			target += "?" + encoded
		}
		switch {
		case t.path == pathExplore || t.path == pathDashboard || t.path == pathChat ||
			t.path == pathAccountHub || t.path == pathWallet || t.path == pathCreators:
			a.replaceRoute(target)
		default:
			a.pushRoute(target)
		}
		return true
	}
	return false
}

// isNativeRoutePath reports whether path is implemented by SolianNext's router
// (or one of its nested shells). Unknown Solian web routes fall through so the
// caller can open them externally instead of showing the not-found page.
func isNativeRoutePath(path string) bool {
	switch path {
	case "", "/":
		return true
	case pathExplore, pathDashboard, pathSearch, pathSpaces, pathRealms,
		pathCategories, pathShuffle, pathChatStorage, pathComposePost,
		pathComposeArticle, pathAccountHub, pathAccountSettings, pathAccountUpdate,
		pathAccountBoard, pathStore, pathProgress, pathLeveling, pathActionLogs,
		pathPunishments, pathAffiliations, pathRelationships, pathStickers,
		pathWallet, pathAuthFactors, pathAuthDevices, pathAuthSessions,
		pathContacts, pathConnections, pathSecurityPreferences, pathAuthorizedApps,
		pathAPIKeys, pathLogin, pathCreateAccount, pathSettings, pathConnectivity,
		pathAbout, pathAboutLicenses, pathBookmarks, pathDrafts, pathDrive, pathCreators,
		pathPublisherForm, pathSurveys, pathSurveyNew:
		return true
	}
	for _, prefix := range []string{
		"/posts/", "/publishers/", "/fediverse/actors/", "/spaces/", "/chat/",
		"/realms/", "/realms", "/accounts/", "/account/", "/creators/",
		"/publisher-form/", "/surveys/", "/calendar/", "/files/", "/orders/",
		"/stargate/transactions/", "/auth/authorize",
	} {
		if strings.HasPrefix(path, prefix) {
			return true
		}
	}
	return false
}

// resolveChatShareLink fetches the public room named by a chat share link and
// opens it, falling back to the web app when the room cannot be resolved.
func (a *App) resolveChatShareLink(link chatRoomShareLink) {
	src, ok := a.session.QuerySource().(ChatSlugSource)
	if !ok {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
		defer cancel()
		room, err := src.GetChatRoomBySlug(ctx, link.Scope, link.Slug)
		if err != nil || strings.TrimSpace(room.ID) == "" {
			return
		}
		a.postUI(func() {
			a.openChatRoom(room.ID)
		})
	}()
}

// postUI runs fn in the UI context, where Current is valid and signal writes
// are safe. It uses the host window when there is one, else the mounted view's
// context, and falls back to calling fn directly in tests without a view.
func (a *App) postUI(fn func()) {
	if a.shell != nil && a.shell.win != nil {
		a.shell.win.Update(fn)
		return
	}
	if a.uiCtx != nil {
		a.uiCtx.Post(fn)
		return
	}
	fn()
}

// openSearchWithQuery opens Universal Search pre-filled with query.
func (a *App) openSearchWithQuery(query string) {
	query = strings.TrimSpace(query)
	if query == "" {
		a.openSearch()
		return
	}
	a.pushRoute(pathSearch + "?q=" + url.QueryEscape(query))
}
