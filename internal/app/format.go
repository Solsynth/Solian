package app

import (
	"fmt"
	"strings"
	"time"

	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf/i18n"
)

// relativeTime says how long ago t was in locale: just now, minutes, hours
// or days ago, or a calendar date further back.
func relativeTime(locale string, now, t time.Time) string {
	if t.IsZero() {
		return ""
	}
	d := now.Sub(t)
	msgs := locales.In(locale)
	if d < time.Minute {
		return msgs.JustNow()
	}
	if d < time.Hour {
		return i18n.FormatRelativeTime(locale, -mathFloor(d, time.Minute), i18n.RelativeMinute, i18n.RelativeTimeOptions{})
	}
	if d < 24*time.Hour {
		return i18n.FormatRelativeTime(locale, -mathFloor(d, time.Hour), i18n.RelativeHour, i18n.RelativeTimeOptions{})
	}
	if d < 30*24*time.Hour {
		return i18n.FormatRelativeTime(locale, -mathFloor(d, 24*time.Hour), i18n.RelativeDay, i18n.RelativeTimeOptions{})
	}
	local, nowLocal := t.Local(), now.Local()
	if local.Year() == nowLocal.Year() {
		return i18n.FormatDate(locale, t, i18n.DateOptions{Skeleton: "MMMd"})
	}
	return i18n.FormatDate(locale, t, i18n.DateOptions{Skeleton: "yMMMd"})
}

// mathFloor counts how many whole units d holds.
func mathFloor(d, unit time.Duration) float64 {
	return float64(d / unit)
}

// absoluteTime is the tooltip of a relative time: the full local timestamp.
func absoluteTime(locale string, t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return i18n.FormatDate(locale, t, i18n.DateOptions{Skeleton: "yMMMdjm"})
}

// attachmentLabel names a non-image attachment for its chip, as
// "Video · clip.mp4".
func attachmentLabel(locale string, a network.Attachment) string {
	msgs := locales.In(locale)
	kind := msgs.KindFile()
	mime := strings.ToLower(a.MimeType)
	switch {
	case strings.HasPrefix(mime, "video/"):
		kind = msgs.KindVideo()
	case strings.HasPrefix(mime, "audio/"):
		kind = msgs.KindAudio()
	case strings.HasPrefix(mime, "text/"):
		kind = msgs.KindText()
	case mime == "application/pdf":
		kind = msgs.KindPdf()
	}
	name := strings.TrimSpace(a.Name)
	if name == "" {
		name = msgs.AttachmentFallbackName()
	}
	return msgs.AttachmentLabel(kind, name)
}

// formatFileSize names a byte count in binary units, as Solian's file
// header shows it: "1.2 MB".
func formatFileSize(n int64) string {
	if n < 1024 {
		return fmt.Sprintf("%d B", n)
	}
	v := float64(n)
	for _, unit := range []string{"KB", "MB", "GB", "TB"} {
		v /= 1024
		if v < 1024 || unit == "TB" {
			if v >= 100 || v == float64(int64(v)) {
				return fmt.Sprintf("%.0f %s", v, unit)
			}
			return fmt.Sprintf("%.1f %s", v, unit)
		}
	}
	return fmt.Sprintf("%d B", n)
}
