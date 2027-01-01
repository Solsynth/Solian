package app

import (
	"testing"
	"time"

	"solian/internal/network"
	"src.solsynth.dev/islandui/iuf/ui"
)

func TestPostImagesCarouselAndLightbox(t *testing.T) {
	src := &fakeSource{}
	withImages := makePost("p1", "Gallery", "Three pictures", 5*time.Minute)
	withImages.Attachments = []network.Attachment{
		{ID: "a", Name: "alpine.jpg", MimeType: "image/jpeg", URL: "http://127.0.0.1:1/a.jpg", Width: 1200, Height: 800, Size: 1234567},
		{ID: "b", Name: "beach.jpg", MimeType: "image/jpeg", URL: "http://127.0.0.1:1/b.jpg", Width: 800, Height: 1200, Size: 2345678},
		{ID: "c", Name: "canyon.jpg", MimeType: "image/jpeg", URL: "http://127.0.0.1:1/c.jpg", Width: 1000, Height: 1000, Size: 3456789},
	}
	src.setList(func(q network.Query) (network.Page, error) {
		return network.Page{Posts: []network.Post{withImages}, Total: 1}, nil
	})
	app, tt := newTestApp(src, 1510, 949)
	defer tt.Close()

	pumpUntil(t, tt, "the image cards", func() bool {
		a, okA := tt.Find("View image alpine.jpg")
		_, okB := tt.Find("View image beach.jpg")
		return okA && okB && a.W > 0
	})
	first, _ := tt.Find("View image alpine.jpg")
	second, _ := tt.Find("View image beach.jpg")
	if first.Y != second.Y {
		t.Errorf("carousel cards are not in one horizontal row: first Y=%.1f, second Y=%.1f", first.Y, second.Y)
	}
	if second.X <= first.X+first.W {
		t.Errorf("second card X=%.1f overlaps first card (X=%.1f W=%.1f)", second.X, first.X, first.W)
	}
	if first.W >= 664-1 || first.W < 400 {
		t.Errorf("first carousel card W=%.1f, want 75%% of the body width (~498)", first.W)
	}

	// Clicking a card opens the lightbox on that picture instead of opening
	// the post.
	if err := tt.Click("View image alpine.jpg"); err != nil {
		t.Fatalf("open first image: %v", err)
	}
	pumpUntil(t, tt, "the lightbox", func() bool { return tt.HasText("1 / 3 · Image · 1.2 MB") })
	if !tt.HasText("alpine.jpg") {
		t.Errorf("lightbox title missing: %q", tt.Texts())
	}
	if app.nav.panePost.Peek() != nil {
		t.Error("clicking a picture opened the post's detail pane")
	}
	tt.Key(0, ui.KeyRight)
	pumpUntil(t, tt, "the second picture", func() bool { return tt.HasText("2 / 3 · Image · 2.2 MB") })
	if !tt.HasText("beach.jpg") {
		t.Errorf("second picture title missing: %q", tt.Texts())
	}
	tt.Key(0, ui.KeyEscape)
	pumpUntil(t, tt, "the lightbox to close", func() bool { return !tt.HasText("2 / 3 · Image · 2.2 MB") })
	if app.nav.router.Path() != pathExplore || app.nav.panePost.Peek() != nil {
		t.Error("Escape closed the Explore page instead of only the lightbox")
	}

	tt.Key(0, ui.KeyEscape)
	tt.Frame()
}

func TestSingleImageOpensLightbox(t *testing.T) {
	src := &fakeSource{}
	solo := makePost("p2", "One picture", "Just one", 6*time.Minute)
	solo.Attachments = []network.Attachment{
		{ID: "s", Name: "solo.jpg", MimeType: "image/jpeg", URL: "http://127.0.0.1:1/s.jpg", Width: 1600, Height: 900, Size: 512000},
	}
	src.setList(func(q network.Query) (network.Page, error) {
		return network.Page{Posts: []network.Post{solo}, Total: 1}, nil
	})
	_, tt := newTestApp(src, 1510, 949)
	defer tt.Close()

	pumpUntil(t, tt, "the single image card", func() bool {
		b, ok := tt.Find("View image solo.jpg")
		return ok && b.W > 0
	})
	if err := tt.Click("View image solo.jpg"); err != nil {
		t.Fatalf("open solo image: %v", err)
	}
	pumpUntil(t, tt, "the single-image lightbox", func() bool { return tt.HasText("Image · 500 KB") })
	if !tt.HasText("solo.jpg") {
		t.Errorf("solo title missing: %q", tt.Texts())
	}
	if tt.HasText("Previous image") || tt.HasText("Next image") {
		t.Error("single-image lightbox offered previous/next")
	}
	tt.Key(0, ui.KeyEscape)
	pumpUntil(t, tt, "the lightbox to close", func() bool { return !tt.HasText("Image · 500 KB") })
}

func TestCarouselRatio(t *testing.T) {
	att := func(w, h float64) network.Attachment {
		return network.Attachment{Width: w, Height: h}
	}
	cases := []struct {
		name string
		atts []network.Attachment
		want float32
	}{
		{"none", []network.Attachment{{}}, 4.0 / 3.0},
		{"one wide", []network.Attachment{att(1600, 900)}, 16.0 / 9.0},
		{"common", []network.Attachment{att(1600, 900), att(1920, 1080), att(1000, 1000)}, 16.0 / 9.0},
		{"tie median", []network.Attachment{att(1200, 800), att(800, 1200), att(1000, 1000)}, 1},
		{"two tie median", []network.Attachment{att(1000, 1000), att(1600, 900)}, (1 + 16.0/9.0) / 2},
	}
	for _, c := range cases {
		if got := carouselRatio(c.atts); got != c.want {
			t.Errorf("%s: carouselRatio = %v, want %v", c.name, got, c.want)
		}
	}
}
