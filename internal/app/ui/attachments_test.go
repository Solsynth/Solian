package ui

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"solian/internal/network"
	"src.solsynth.dev/islandui/iuf/ui"
	"src.solsynth.dev/islandui/iuf/ui/netimage"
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
	if _, ok := tt.Find("Scroll fade end"); !ok {
		t.Error("carousel is missing the right edge scroll fade")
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
	if app.nav.PanePost.Peek() != nil {
		t.Error("clicking a picture opened the post's detail pane")
	}
	tt.Key(0, ui.KeyRight)
	pumpUntil(t, tt, "the second picture", func() bool { return tt.HasText("2 / 3 · Image · 2.2 MB") })
	if !tt.HasText("beach.jpg") {
		t.Errorf("second picture title missing: %q", tt.Texts())
	}
	tt.Key(0, ui.KeyEscape)
	pumpUntil(t, tt, "the lightbox to close", func() bool { return !tt.HasText("2 / 3 · Image · 2.2 MB") })
	if app.nav.Router.Path() != pathExplore || app.nav.PanePost.Peek() != nil {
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

// TestSingleVerticalImageFitsContentLeftAligned proves a portrait preview
// takes its aspect-ratio width up to the max height, flush with the post
// body's left edge, instead of stretching across the whole body.
func TestSingleVerticalImageFitsContentLeftAligned(t *testing.T) {
	src := &fakeSource{}
	portrait := makePost("p3", "Portrait post", "Portrait body", 7*time.Minute)
	portrait.Attachments = []network.Attachment{
		{ID: "v", Name: "portrait.jpg", MimeType: "image/jpeg", URL: "http://127.0.0.1:1/v.jpg", Width: 1000, Height: 1500, Size: 512000},
	}
	src.setList(func(q network.Query) (network.Page, error) {
		return network.Page{Posts: []network.Post{portrait}, Total: 1}, nil
	})
	_, tt := newTestApp(src, 1510, 949)
	defer tt.Close()

	var card, body ui.Rect
	pumpUntil(t, tt, "the portrait preview", func() bool {
		var okCard, okBody bool
		card, okCard = tt.Find("View image portrait.jpg")
		body, okBody = tt.Find("Portrait body")
		return okCard && okBody && card.W > 0
	})
	if d := card.X - body.X; d < -1 || d > 1 {
		t.Errorf("portrait card X=%.1f, want the body's left edge %.1f", card.X, body.X)
	}
	if card.H < 379 || card.H > 381 {
		t.Errorf("portrait card H=%.1f, want the 380 max height", card.H)
	}
	wantW := 380 * 1000.0 / 1500.0
	if d := float64(card.W) - wantW; d < -2 || d > 2 {
		t.Errorf("portrait card W=%.1f, want %.1f (aspect-fitted to 380)", card.W, wantW)
	}
}

// TestLightboxFliesFromThumbnail proves opening the lightbox shares the
// picture's element with its post preview: the picture flies from the
// thumbnail's box to its fitted place on the stage.
func TestLightboxFliesFromThumbnail(t *testing.T) {
	src := &fakeSource{}
	banner := makePost("p4", "Banner post", "Banner body", 8*time.Minute)
	banner.Attachments = []network.Attachment{
		{ID: "b", Name: "banner.jpg", MimeType: "image/jpeg", URL: "http://127.0.0.1:1/banner.jpg", Width: 1600, Height: 900, Size: 512000},
	}
	src.setList(func(q network.Query) (network.Page, error) {
		return network.Page{Posts: []network.Post{banner}, Total: 1}, nil
	})
	_, tt := newTestApp(src, 1510, 900)
	defer tt.Close()

	var thumb ui.Rect
	pumpUntil(t, tt, "the banner preview", func() bool {
		var ok bool
		thumb, ok = tt.Find("View image banner.jpg")
		return ok && thumb.W > 0
	})
	if err := tt.Click("View image banner.jpg"); err != nil {
		t.Fatalf("open the lightbox: %v", err)
	}
	tt.Advance(50 * time.Millisecond)
	mid, ok := tt.Find("banner.jpg")
	if !ok {
		t.Fatal("lightbox picture missing mid-flight")
	}
	if !(mid.W > thumb.W+10 && mid.W < 1400) || !(mid.X < thumb.X-1 && mid.X > 1) {
		t.Errorf("picture did not fly from the thumbnail: thumb=%+v mid=%+v", thumb, mid)
	}
	tt.Advance(500 * time.Millisecond)
	end, ok := tt.Find("banner.jpg")
	if !ok {
		t.Fatal("lightbox picture missing after the flight")
	}
	if end.W < 1499 || end.H < 849-2 || end.H > 849+2 {
		t.Errorf("picture settled at %+v, want 1500x849 centered on the 1510-wide stage", end)
	}
}

// TestAttachmentOriginalURL proves the original-quality address asks the
// drive endpoint for the original bytes and drops any thumbnail marker
// without rewriting the other query parameters.
func TestAttachmentOriginalURL(t *testing.T) {
	const server = "https://api.example"
	cases := []struct {
		name string
		att  network.Attachment
		want string
	}{
		{"drive file", network.Attachment{ID: "f1"}, "https://api.example/drive/files/f1?original=true"},
		{"drops thumbnail", network.Attachment{ID: "f1", URL: "https://cdn.example/f1?thumbnail=true"}, "https://cdn.example/f1?original=true"},
		{"keeps other params", network.Attachment{ID: "f1", URL: "https://cdn.example/f1?thumbnail=true&v=abc"}, "https://cdn.example/f1?v=abc&original=true"},
		{"keeps original marker", network.Attachment{ID: "f1", URL: "https://cdn.example/f1?original=true&v=abc"}, "https://cdn.example/f1?original=true&v=abc"},
		{"no address", network.Attachment{}, ""},
	}
	for _, tc := range cases {
		if got := attachmentOriginalURL(server, tc.att); got != tc.want {
			t.Errorf("%s: got %q, want %q", tc.name, got, tc.want)
		}
	}
}

// testPNG returns a solid picture for the lightbox's original-quality flow.
func testPNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 8, 8))
	for y := range 8 {
		for x := range 8 {
			img.Set(x, y, color.RGBA{R: 200, G: 90, B: 60, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// TestLightboxOriginalQualityToggle proves the lightbox offers the original
// quality for a picture, requests it from the drive endpoint, and goes back
// to the compressed preview on the next picture.
func TestLightboxOriginalQualityToggle(t *testing.T) {
	picture := testPNG(t)
	var (
		mu               sync.Mutex
		originalRequests = map[string]int{}
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "max-age=3600")
		if r.URL.Query().Get("original") == "true" {
			mu.Lock()
			originalRequests[r.URL.Path]++
			mu.Unlock()
		}
		w.Write(picture)
	}))
	defer srv.Close()
	netimage.SetClient(http.DefaultClient)
	t.Cleanup(func() {
		netimage.SetClient(nil)
		netimage.Forget(srv.URL + "/drive/files/orig1")
		netimage.Forget(srv.URL + "/drive/files/orig1?original=true")
		netimage.Forget(srv.URL + "/drive/files/orig2")
	})

	src := &fakeSource{}
	post := makePost("p9", "Two pictures", "Body", 2*time.Minute)
	post.Attachments = []network.Attachment{
		{ID: "orig1", Name: "photo.jpg", MimeType: "image/jpeg", Width: 1600, Height: 900, Size: 512000},
		{ID: "orig2", Name: "second.jpg", MimeType: "image/jpeg", Width: 1600, Height: 900, Size: 512000},
	}
	src.setList(func(q network.Query) (network.Page, error) {
		return network.Page{Posts: []network.Post{post}, Total: 1}, nil
	})
	app := NewApp(src, srv.URL)
	tt := ui.NewTesterWith(app.View, 1510, 949, ui.TesterOptions{Now: testNow})
	defer tt.Close()

	pumpUntil(t, tt, "the picture cards", func() bool {
		b, ok := tt.Find("View image photo.jpg")
		return ok && b.W > 0
	})
	if err := tt.Click("View image photo.jpg"); err != nil {
		t.Fatalf("open picture: %v", err)
	}
	pumpUntil(t, tt, "the lightbox with its quality toggle", func() bool {
		return tt.HasText("photo.jpg") && tt.HasText("Original quality — HD")
	})
	st := app.shell.lightbox.Peek()
	if st == nil || len(st.Items) != 2 {
		t.Fatalf("lightbox state = %+v, want two items", st)
	}
	if got, want := st.Items[0].URL, srv.URL+"/drive/files/orig1"; got != want {
		t.Errorf("preview URL = %q, want %q", got, want)
	}
	if got, want := st.Items[0].Original, srv.URL+"/drive/files/orig1?original=true"; got != want {
		t.Errorf("original URL = %q, want %q", got, want)
	}
	if got := st.Items[1].URL; got != srv.URL+"/drive/files/orig2" {
		t.Errorf("second preview URL = %q", got)
	}

	if err := tt.Click("Original quality — HD"); err != nil {
		t.Fatalf("load original quality: %v", err)
	}
	pumpUntil(t, tt, "the original picture request", func() bool {
		mu.Lock()
		defer mu.Unlock()
		return originalRequests["/drive/files/orig1"] > 0
	})
	if !tt.HasText("Compressed quality — SD") {
		t.Errorf("quality toggle did not flip: %q", tt.Texts())
	}

	// The next picture starts on the compressed preview again.
	tt.Key(0, ui.KeyRight)
	pumpUntil(t, tt, "the second picture", func() bool {
		return tt.HasText("second.jpg") && tt.HasText("Original quality — HD")
	})
	mu.Lock()
	second := originalRequests["/drive/files/orig2"]
	mu.Unlock()
	if second != 0 {
		t.Errorf("swiping to the next picture downloaded its original %d times", second)
	}

	tt.Key(0, ui.KeyEscape)
	pumpUntil(t, tt, "the lightbox to close", func() bool { return app.shell.lightbox.Peek() == nil })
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
