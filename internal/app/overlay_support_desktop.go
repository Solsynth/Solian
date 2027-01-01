//go:build (darwin && !ios) || (windows && !android && (amd64 || arm64)) || (linux && !android && (amd64 || arm64 || loong64))

package app

// overlayWindowsSupported reports whether the platform opens extra windows:
// desktops float the task pill and notifications in overlay windows of their
// own, above other apps. Phones and browsers open none, so the overlays
// stack on the app's own canvas instead.
const overlayWindowsSupported = true
