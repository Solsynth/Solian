package network

import (
	"encoding/json"
	"testing"
)

func TestFileURLs(t *testing.T) {
	if got := FileURL("https://api.solian.app/", "abc", ""); got != "https://api.solian.app/drive/files/abc" {
		t.Errorf("FileURL id = %q", got)
	}
	if got := FileURL("https://api.solian.app", "abc", "https://cdn.example/file.webp"); got != "https://cdn.example/file.webp" {
		t.Errorf("FileURL storage = %q", got)
	}
	if got := FileURL("https://api.solian.app", "abc", "   "); got != "https://api.solian.app/drive/files/abc" {
		t.Errorf("FileURL blank storage = %q", got)
	}
	if got := FileURL("https://api.solian.app", " ", ""); got != "" {
		t.Errorf("FileURL empty id = %q", got)
	}
	att := Attachment{ID: "att-1"}
	if got := AttachmentURL("https://api.solian.app", att); got != "https://api.solian.app/drive/files/att-1" {
		t.Errorf("AttachmentURL = %q", got)
	}
	pub := &Publisher{Picture: &File{ID: "pic-1"}}
	if got := PublisherAvatarURL("https://api.solian.app", pub); got != "https://api.solian.app/drive/files/pic-1" {
		t.Errorf("PublisherAvatarURL = %q", got)
	}
	if got := PublisherAvatarURL("https://api.solian.app", nil); got != "" {
		t.Errorf("PublisherAvatarURL(nil) = %q", got)
	}
	if got := PostWebURL(Post{ID: "post-1"}); got != "https://solian.app/posts/post-1" {
		t.Errorf("PostWebURL = %q", got)
	}
}

func TestImageRatio(t *testing.T) {
	cases := []struct {
		att  Attachment
		want float32
	}{
		{Attachment{}, float32(16.0 / 9.0)},
		{Attachment{Width: 1600, Height: 900}, float32(16.0 / 9.0)},
		{Attachment{Width: 1000, Height: 1000}, 1},
		{Attachment{Width: 5000, Height: 1000}, 1.91},
		{Attachment{Width: 500, Height: 2000}, 0.66},
	}
	for _, c := range cases {
		if got := ImageRatio(c.att); got != c.want {
			t.Errorf("ImageRatio(%v×%v) = %v, want %v", c.att.Width, c.att.Height, got, c.want)
		}
	}
}

func TestPublisherFallbacks(t *testing.T) {
	var nilPub *Publisher
	if got := nilPub.DisplayName(); got != "Unknown" {
		t.Errorf("nil DisplayName = %q", got)
	}
	if got := nilPub.Handle(); got != "" {
		t.Errorf("nil Handle = %q", got)
	}
	p := &Publisher{Nick: "  ", Name: "rocket"}
	if got := p.DisplayName(); got != "rocket" {
		t.Errorf("DisplayName fallback = %q", got)
	}
	if got := p.Handle(); got != "@rocket" {
		t.Errorf("Handle fallback = %q", got)
	}
	if got := (&Publisher{}).DisplayName(); got != "Unknown" {
		t.Errorf("empty DisplayName = %q", got)
	}
}

func TestNotificationJSON(t *testing.T) {
	var n Notification
	if err := json.Unmarshal([]byte(`{
		"id":"n1","topic":"post.replies","title":"New reply","subtitle":"Alice replied",
		"content":"Replied to your post","meta":{"pfp":"file-1","action_uri":"/posts/p1","images":["img-1"]},
		"created_at":"2026-12-31T12:00:00Z"
	}`), &n); err != nil {
		t.Fatalf("unmarshal Notification: %v", err)
	}
	if n.ID != "n1" || n.Topic != "post.replies" || n.Title != "New reply" ||
		n.Subtitle != "Alice replied" || n.Body != "Replied to your post" {
		t.Errorf("notification = %+v", n)
	}
	if n.Meta["pfp"] != "file-1" || n.Meta["action_uri"] != "/posts/p1" {
		t.Errorf("meta = %+v", n.Meta)
	}
	images, ok := n.Meta["images"].([]any)
	if !ok || len(images) != 1 || images[0] != "img-1" {
		t.Errorf("meta images = %#v", n.Meta["images"])
	}
}

func TestAttachmentBlurHash(t *testing.T) {
	if got := (Attachment{Blurhash: "  L6PZf  "}).BlurHash(); got != "L6PZf" {
		t.Errorf("direct BlurHash = %q", got)
	}
	if got := (Attachment{FileMeta: map[string]any{"blurhash": "LAB", "blur": "OTHER"}}).BlurHash(); got != "LAB" {
		t.Errorf("file_meta blurhash = %q", got)
	}
	if got := (Attachment{FileMeta: map[string]any{"blur": "OTHER"}}).BlurHash(); got != "OTHER" {
		t.Errorf("file_meta blur fallback = %q", got)
	}
	if got := (Attachment{}).BlurHash(); got != "" {
		t.Errorf("empty BlurHash = %q", got)
	}
}

func TestFileBlurHash(t *testing.T) {
	var nilFile *File
	if got := nilFile.BlurHash(); got != "" {
		t.Errorf("nil File BlurHash = %q", got)
	}
	if got := (&File{Blurhash: "  L6PZf  "}).BlurHash(); got != "L6PZf" {
		t.Errorf("direct File BlurHash = %q", got)
	}
	if got := (&File{FileMeta: map[string]any{"blurhash": "LAB", "blur": "OTHER"}}).BlurHash(); got != "LAB" {
		t.Errorf("file_meta blurhash = %q", got)
	}
	if got := (&File{FileMeta: map[string]any{"blur": "OTHER"}}).BlurHash(); got != "OTHER" {
		t.Errorf("file_meta blur fallback = %q", got)
	}
	if got := (&File{}).BlurHash(); got != "" {
		t.Errorf("empty File BlurHash = %q", got)
	}
}
