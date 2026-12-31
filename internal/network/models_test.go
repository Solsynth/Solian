package network

import "testing"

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
