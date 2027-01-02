// Package iosnative bridges SolianNext's iOS host to the native features
// ported from Solian's iOS app: app-group sync for widgets, Live Activities,
// App Intents and the watch app; pending deep links and share targets; local
// communication notifications and Siri App Intents.
//
// On platforms other than iOS its calls are no-ops returning
// errors.ErrUnsupported, so the shared app UI can call the hooks without build
// tags.
package iosnative

import (
	"context"
	"errors"
	"runtime"
)

// AppGroupID is the shared container used by the app and its extensions. It
// matches the app group declared in iuf-plugin.json and the extension
// entitlements.
const AppGroupID = "group.solsynth.solian.next"

const pluginID = "solian"

// ErrUnsupported reports a native iOS feature on another platform.
var ErrUnsupported = errors.ErrUnsupported

// Supported reports whether the iOS native plugin can answer on this platform.
func Supported() bool { return runtime.GOOS == "ios" }

// Config is the session and server configuration extensions need. It mirrors
// Solian's app-group keys (flutter.app_server_url and flutter.dyn_user_tk) so
// the widgets, watch app and App Intents can share them.
type Config struct {
	Server       string `json:"serverUrl"`
	Token        string `json:"token"`
	RefreshToken string `json:"refreshToken,omitempty"`
	Language     string `json:"language,omitempty"`
}

// CommunicationNotification describes a chat notification enriched with
// INSendMessageIntent so iOS shows the sender's avatar, name and inline reply.
type CommunicationNotification struct {
	ID              string         `json:"id"`
	Title           string         `json:"title"`
	Body            string         `json:"body"`
	Topic           string         `json:"topic"`
	ThreadID        string         `json:"threadId"`
	Payload         string         `json:"payload,omitempty"`
	Meta            map[string]any `json:"meta,omitempty"`
	AttachmentPaths []string       `json:"attachmentPaths,omitempty"`
	SenderImagePath string         `json:"senderImagePath,omitempty"`
}

func call(ctx context.Context, method string, args any, out any) error {
	if !Supported() {
		return ErrUnsupported
	}
	return pluginCall(ctx, method, args, out)
}

// SyncConfig writes the server URL and auth token to the shared app group and
// reloads widgets, Live Activities and App Intents.
func SyncConfig(ctx context.Context, cfg Config) error {
	return call(ctx, "syncConfig", cfg, nil)
}

// ReloadWidgets asks WidgetKit to reload every widget timeline.
func ReloadWidgets(ctx context.Context) error {
	return call(ctx, "reloadWidgets", nil, nil)
}

// ConsumePendingDeepLink reads and clears the deep link queued by an App Intent,
// notification or the watch app in the app group.
func ConsumePendingDeepLink(ctx context.Context) (string, error) {
	if !Supported() {
		return "", ErrUnsupported
	}
	var out struct {
		URL string `json:"url"`
	}
	if err := pluginCall(ctx, "consumePendingDeepLink", nil, &out); err != nil {
		return "", err
	}
	return out.URL, nil
}

// ConsumePendingNotificationPayload returns the action URI stored for a local
// notification the user tapped.
func ConsumePendingNotificationPayload(ctx context.Context, id string) (string, error) {
	if !Supported() {
		return "", ErrUnsupported
	}
	var out struct {
		Payload string `json:"payload"`
	}
	if err := pluginCall(ctx, "consumeNotificationPayload", map[string]string{"id": id}, &out); err != nil {
		return "", err
	}
	return out.Payload, nil
}

// ShowCommunicationNotification posts a local chat notification with a
// communication intent and attachment support.
func ShowCommunicationNotification(ctx context.Context, n CommunicationNotification) error {
	return call(ctx, "showCommunicationNotification", n, nil)
}

// AlternateIconState reports whether alternate icons are supported and the
// current icon name ("" for the primary icon).
type AlternateIconState struct {
	Supported bool   `json:"supported"`
	Current   string `json:"current,omitempty"`
}

// AlternateIcon reads the current app icon state.
func AlternateIcon(ctx context.Context) (AlternateIconState, error) {
	if !Supported() {
		return AlternateIconState{}, ErrUnsupported
	}
	var out AlternateIconState
	if err := pluginCall(ctx, "getIconState", nil, &out); err != nil {
		return AlternateIconState{}, err
	}
	return out, nil
}

// SetAlternateIcon switches the app icon; an empty name selects the primary.
func SetAlternateIcon(ctx context.Context, name string) error {
	return call(ctx, "setAlternateIcon", map[string]string{"name": name}, nil)
}

// OpenURL opens an external URL in the system browser.
func OpenURL(ctx context.Context, raw string) error {
	return call(ctx, "openURL", map[string]string{"url": raw}, nil)
}
