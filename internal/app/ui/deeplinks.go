package ui

import (
	"net/url"
	"strings"
)

// Solian deep links arrive from iOS/Android URL schemes (solian://…), universal
// links (https://solian.app/…), notification action_uri payloads and App Intents.
// The parsing helpers below mirror Solian's
// lib/core/services/deeplink_service.dart so links produced by the Flutter app,
// widgets, watch app and Siri intents resolve the same way in the native port.

// solianLinkPathSegments returns the path segments of a Solian link, treating
// the authority of solian://host/path as its first segment. It reports false
// for links that are not Solian links.
func solianLinkPathSegments(u *url.URL) ([]string, bool) {
	if u == nil {
		return nil, false
	}
	switch {
	case strings.EqualFold(u.Scheme, "solian"):
		raw := "/" + u.Host + u.EscapedPath()
		if strings.HasPrefix(raw, "//") {
			raw = raw[1:]
		}
		return splitLinkSegments(raw), true
	case isSolianWebURI(u):
		return splitLinkSegments(u.EscapedPath()), true
	default:
		return nil, false
	}
}

func splitLinkSegments(path string) []string {
	var out []string
	for _, part := range strings.Split(path, "/") {
		if part == "" {
			continue
		}
		if decoded, err := url.PathUnescape(part); err == nil {
			part = decoded
		}
		if part != "" {
			out = append(out, part)
		}
	}
	return out
}

// isSolianWebURI reports whether u is a link to the Solian web app itself.
// Subdomains (api., nt., fs., …) serve other services, not in-app routes.
func isSolianWebURI(u *url.URL) bool {
	if u == nil {
		return false
	}
	scheme := strings.ToLower(u.Scheme)
	return (scheme == "http" || scheme == "https") && strings.EqualFold(u.Hostname(), "solian.app")
}

// solianLinkToRoutePath converts a Solian link into the in-app route path:
// solian://host/path becomes /host/path and https://solian.app/path becomes
// /path. Trailing slashes and empty authorities are normalized.
func solianLinkToRoutePath(u *url.URL) (string, bool) {
	if u == nil {
		return "", false
	}
	var path string
	switch {
	case strings.EqualFold(u.Scheme, "solian"):
		path = "/" + u.Host + u.EscapedPath()
	case isSolianWebURI(u):
		path = u.EscapedPath()
		if path == "" {
			path = "/"
		}
		if !strings.HasPrefix(path, "/") {
			path = "/" + path
		}
	default:
		return "", false
	}
	if len(path) > 1 && strings.HasSuffix(path, "/") {
		path = strings.TrimSuffix(path, "/")
	}
	for strings.HasPrefix(path, "//") {
		path = strings.TrimPrefix(path, "/")
	}
	// Keep escaped path segments intact; callers decode individual values.
	return path, path != ""
}

// actionURIToRoutePath normalizes an action URI (notification payload, intent
// route or deep link) to an in-app route path. Bare "/…" paths are accepted.
func actionURIToRoutePath(raw string) (string, bool) {
	value := strings.TrimSpace(raw)
	if value == "" {
		return "", false
	}
	if strings.HasPrefix(value, "/") {
		return value, true
	}
	u, err := url.Parse(value)
	if err != nil {
		return "", false
	}
	return solianLinkToRoutePath(u)
}

// solianLinkWebURL returns the https://solian.app equivalent of a Solian link,
// for routes the native app does not implement.
func solianLinkWebURL(raw string) (*url.URL, bool) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return nil, false
	}
	if isSolianWebURI(u) {
		return u, true
	}
	if !strings.EqualFold(u.Scheme, "solian") {
		return nil, false
	}
	web := &url.URL{
		Scheme:   "https",
		Host:     "solian.app",
		Path:     "/" + strings.TrimPrefix(u.Host, "/") + u.Path,
		RawPath:  "",
		RawQuery: u.RawQuery,
	}
	return web, true
}

// solianLinkBrowserURL returns a Solian web URL on www.solian.app so opening it
// externally does not re-enter the app through the applink for solian.app.
func solianLinkBrowserURL(raw string) (string, bool) {
	web, ok := solianLinkWebURL(raw)
	if !ok {
		return "", false
	}
	web.Host = "www.solian.app"
	return web.String(), true
}

func parseSolianLink(raw string) (*url.URL, bool) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return nil, false
	}
	switch {
	case strings.EqualFold(u.Scheme, "solian"):
		return u, true
	case isSolianWebURI(u):
		return u, true
	default:
		return nil, false
	}
}

// parseWalletTransferRequestID extracts the transfer request id from
// solian://wallet/transfer/requests/<id> or its web equivalent.
func parseWalletTransferRequestID(raw string) (string, bool) {
	u, ok := parseSolianLink(raw)
	if !ok {
		return "", false
	}
	if strings.EqualFold(u.Scheme, "solian") {
		segments := splitLinkSegments(u.EscapedPath())
		if u.Host != "wallet" || len(segments) != 3 || segments[0] != "transfer" || segments[1] != "requests" {
			return "", false
		}
		id := strings.TrimSpace(segments[2])
		return id, id != ""
	}
	segments := splitLinkSegments(u.EscapedPath())
	if len(segments) >= 4 && segments[0] == "wallet" && segments[1] == "transfer" && segments[2] == "requests" {
		id := strings.TrimSpace(segments[3])
		return id, id != ""
	}
	return "", false
}

// parseAuthQRChallengeID extracts the auth QR challenge id from
// solian://auth/qr/<id> or https://solian.app/auth/qr/<id>.
func parseAuthQRChallengeID(raw string) (string, bool) {
	u, ok := parseSolianLink(raw)
	if !ok {
		return "", false
	}
	if strings.EqualFold(u.Scheme, "solian") {
		segments := splitLinkSegments(u.EscapedPath())
		if u.Host != "auth" || len(segments) != 2 || segments[0] != "qr" {
			return "", false
		}
		id := strings.TrimSpace(segments[1])
		return id, id != ""
	}
	segments := splitLinkSegments(u.EscapedPath())
	if len(segments) >= 3 && segments[0] == "auth" && segments[1] == "qr" {
		id := strings.TrimSpace(segments[2])
		return id, id != ""
	}
	return "", false
}

// parseWalletOrderID extracts an order id from solian://orders/<id> or
// https://solian.app/orders/<id>.
func parseWalletOrderID(raw string) (string, bool) {
	u, ok := parseSolianLink(raw)
	if !ok {
		return "", false
	}
	if strings.EqualFold(u.Scheme, "solian") {
		segments := splitLinkSegments(u.EscapedPath())
		if (u.Host != "orders" && u.Host != "order") || len(segments) != 1 {
			return "", false
		}
		id := strings.TrimSpace(segments[0])
		return id, id != ""
	}
	segments := splitLinkSegments(u.EscapedPath())
	if len(segments) >= 2 && segments[0] == "orders" {
		id := strings.TrimSpace(segments[1])
		return id, id != ""
	}
	return "", false
}

// parsePostLinkID extracts the post id from https://solian.app/posts/<id> or
// solian://posts/<id>.
func parsePostLinkID(raw string) (string, bool) {
	u, ok := parseSolianLink(raw)
	if !ok {
		return "", false
	}
	segments, ok := solianLinkPathSegments(u)
	if !ok || len(segments) < 2 || segments[0] != "posts" {
		return "", false
	}
	id := strings.TrimSpace(segments[1])
	return id, id != ""
}

// parseShareMediaRef parses a Pulsar share media link, returning (ref, true)
// for https://solian.app/share/m/<ref> and solian://share/m/<ref>.
func parseShareMediaRef(raw string) (string, bool) {
	u, ok := parseSolianLink(raw)
	if !ok {
		return "", false
	}
	segments, ok := solianLinkPathSegments(u)
	if !ok || len(segments) != 3 || segments[0] != "share" || segments[1] != "m" {
		return "", false
	}
	ref := strings.TrimSpace(segments[2])
	return ref, ref != ""
}

// chatRoomShareLink is a chat room share URL's (scope, slug) pair.
type chatRoomShareLink struct {
	Scope string
	Slug  string
}

// parseChatRoomShareLink parses https://solian.app/chat/<scope>/<slug>,
// solian://chat/<scope>/<slug> and bare /chat/<scope>/<slug> links.
func parseChatRoomShareLink(raw string) (chatRoomShareLink, bool) {
	value := strings.TrimSpace(raw)
	if value == "" {
		return chatRoomShareLink{}, false
	}
	if strings.HasPrefix(value, "/") {
		value = "https://solian.app" + value
	}
	u, ok := parseSolianLink(value)
	if !ok {
		return chatRoomShareLink{}, false
	}
	segments, ok := solianLinkPathSegments(u)
	if !ok || len(segments) != 3 || segments[0] != "chat" {
		return chatRoomShareLink{}, false
	}
	scope := strings.TrimSpace(segments[1])
	slug := strings.TrimSpace(segments[2])
	if scope == "" || slug == "" {
		return chatRoomShareLink{}, false
	}
	return chatRoomShareLink{Scope: scope, Slug: slug}, true
}

// physicalPassportDeepLink is a Solian physical passport (NFC tag) link.
type physicalPassportDeepLink struct {
	TagID string
	Query url.Values
}

// parsePhysicalPassportDeepLink parses solian://phpass/<tagId> and
// https://solian.app/phpass/<tagId> links, or their query parameters.
func parsePhysicalPassportDeepLink(raw string) (physicalPassportDeepLink, bool) {
	value := strings.TrimSpace(raw)
	if value == "" {
		return physicalPassportDeepLink{}, false
	}
	u, err := url.Parse(value)
	if err != nil {
		return physicalPassportDeepLink{}, false
	}
	isScheme := strings.EqualFold(u.Scheme, "solian") && u.Host == "phpass"
	isWeb := (strings.EqualFold(u.Scheme, "http") || strings.EqualFold(u.Scheme, "https")) &&
		(strings.EqualFold(u.Hostname(), "solian.app") || strings.HasSuffix(strings.ToLower(u.Hostname()), ".solian.app"))
	segments := splitLinkSegments(u.EscapedPath())
	if isWeb {
		if len(segments) == 0 || segments[0] != "phpass" {
			return physicalPassportDeepLink{}, false
		}
	}
	if !isScheme && !isWeb {
		return physicalPassportDeepLink{}, false
	}
	if isScheme && len(segments) > 0 {
		if id := strings.TrimSpace(segments[0]); id != "" {
			return physicalPassportDeepLink{TagID: id}, true
		}
	}
	if isWeb && len(segments) >= 2 {
		if id := strings.TrimSpace(segments[1]); id != "" {
			return physicalPassportDeepLink{TagID: id}, true
		}
	}
	if q := u.Query(); len(q) > 0 {
		return physicalPassportDeepLink{Query: q}, true
	}
	return physicalPassportDeepLink{}, false
}
