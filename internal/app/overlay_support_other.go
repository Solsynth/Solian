//go:build !((darwin && !ios) || (windows && !android && (amd64 || arm64)) || (linux && !android && (amd64 || arm64 || loong64)))

package app

// overlayWindowsSupported is false where the platform has no extra windows, as
// on phones and in browsers: the overlays stack on the app's own canvas.
const overlayWindowsSupported = false
