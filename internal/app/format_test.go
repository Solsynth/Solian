package app

import (
	"testing"
	"time"

	"solian/internal/network"
)

func TestRelativeTime(t *testing.T) {
	now := time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)
	cases := []struct {
		locale string
		when   time.Time
		want   string
	}{
		{"zh-Hans", now.Add(-20 * time.Second), "刚刚"},
		{"zh-Hans", now.Add(-5 * time.Minute), "5分钟前"},
		{"zh-Hans", now.Add(-3 * time.Hour), "3小时前"},
		{"zh-Hans", now.Add(-2 * 24 * time.Hour), "2天前"},
		{"zh-Hans", time.Date(2026, 3, 3, 10, 0, 0, 0, time.UTC), "3月3日"},
		{"zh-Hans", time.Date(2025, 3, 3, 10, 0, 0, 0, time.UTC), "2025年3月3日"},
		{"en", now.Add(-20 * time.Second), "just now"},
		{"en", now.Add(-5 * time.Minute), "5 minutes ago"},
		{"en", now.Add(-3 * time.Hour), "3 hours ago"},
		{"en", now.Add(-2 * 24 * time.Hour), "2 days ago"},
		{"en", time.Date(2026, 3, 3, 10, 0, 0, 0, time.UTC), "Mar 3"},
		{"en", time.Date(2025, 3, 3, 10, 0, 0, 0, time.UTC), "Mar 3, 2025"},
		{"zh-Hans", time.Time{}, ""},
	}
	for _, c := range cases {
		if got := relativeTime(c.locale, now, c.when); got != c.want {
			t.Errorf("relativeTime(%s, %v) = %q, want %q", c.locale, c.when, got, c.want)
		}
	}
	if got := absoluteTime("zh-Hans", now); got != "2026年12月31日 12:00" {
		t.Errorf("absoluteTime(zh-Hans) = %q", got)
	}
	if got := absoluteTime("en", now); got != "Dec 31, 2026, 12:00 PM" {
		t.Errorf("absoluteTime(en) = %q", got)
	}
	if got := absoluteTime("en", time.Time{}); got != "" {
		t.Errorf("absoluteTime(zero) = %q", got)
	}
}

func TestAttachmentLabel(t *testing.T) {
	cases := []struct {
		locale string
		att    network.Attachment
		want   string
	}{
		{"en", network.Attachment{Name: "clip.mp4", MimeType: "video/mp4"}, "Video · clip.mp4"},
		{"en", network.Attachment{Name: "notes.txt", MimeType: "text/plain; charset=utf-8"}, "Text · notes.txt"},
		{"en", network.Attachment{Name: "song.flac", MimeType: "audio/flac"}, "Audio · song.flac"},
		{"en", network.Attachment{Name: "paper.pdf", MimeType: "application/pdf"}, "PDF · paper.pdf"},
		{"en", network.Attachment{Name: "", MimeType: "application/zip"}, "File · attachment"},
		{"zh-Hans", network.Attachment{Name: "clip.mp4", MimeType: "video/mp4"}, "视频 · clip.mp4"},
		{"zh-Hans", network.Attachment{Name: "", MimeType: "application/zip"}, "文件 · 附件"},
	}
	for _, c := range cases {
		if got := attachmentLabel(c.locale, c.att); got != c.want {
			t.Errorf("attachmentLabel(%s, %+v) = %q, want %q", c.locale, c.att, got, c.want)
		}
	}
}

func TestFormatFileSize(t *testing.T) {
	cases := []struct {
		n    int64
		want string
	}{
		{512, "512 B"},
		{1024, "1 KB"},
		{1536, "1.5 KB"},
		{1234567, "1.2 MB"},
		{2345678, "2.2 MB"},
		{512000, "500 KB"},
		{104857600, "100 MB"},
	}
	for _, c := range cases {
		if got := formatFileSize(c.n); got != c.want {
			t.Errorf("formatFileSize(%d) = %q, want %q", c.n, got, c.want)
		}
	}
}
