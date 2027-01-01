package app

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/gif"
	"strings"
	"sync"
	"testing"
	"time"

	"solian/internal/network"

	"src.solsynth.dev/islandui/iuf/ui"
)

func TestMediaHeroTagsAreDistinct(t *testing.T) {
	a, b := new(mediaHeroTag), new(mediaHeroTag)
	if a == b {
		t.Fatal("two attachment previews share one hero tag; every post's picture would fly together")
	}
}

// previewGIF builds a tiny two-frame GIF for a stand-in video player.
func previewGIF(t *testing.T) []byte {
	t.Helper()
	g := &gif.GIF{Config: image.Config{Width: 4, Height: 4}}
	for _, c := range []color.RGBA{{255, 0, 0, 255}, {0, 255, 0, 255}} {
		g.Image = append(g.Image, image.NewPaletted(image.Rect(0, 0, 4, 4), color.Palette{c}))
		g.Delay = append(g.Delay, 10)
		g.Disposal = append(g.Disposal, gif.DisposalNone)
	}
	var b bytes.Buffer
	if err := gif.EncodeAll(&b, g); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestVideoAttachmentThumbnailAndLightboxPlayback(t *testing.T) {
	src := &fakeSource{}
	post := makePost("p-video", "Clip", "Watch this", 5*time.Minute)
	post.Attachments = []network.Attachment{{
		ID: "vid-1", Name: "clip.mp4", MimeType: "video/mp4",
		URL: "http://127.0.0.1:1/clip.mp4", Width: 1920, Height: 1080, Size: 1234567,
		FileMeta: map[string]any{
			"media": map[string]any{"format": map[string]any{"duration": 65.0}},
		},
	}}
	src.setList(func(network.Query) (network.Page, error) {
		return network.Page{Posts: []network.Post{post}, Total: 1}, nil
	})
	app, tt := newTestApp(src, 1510, 949)
	defer tt.Close()

	gifData := previewGIF(t)
	var player *ui.VideoPlayer
	app.openVideo = func(string) (*ui.VideoPlayer, error) {
		d, err := ui.NewGIFDecoder(gifData)
		if err != nil {
			return nil, err
		}
		p, err := ui.NewVideoPlayer(d)
		player = p
		return p, err
	}

	pumpUntil(t, tt, "the video card", func() bool {
		b, ok := tt.Find("Play video clip.mp4")
		return ok && b.W > 0 && tt.HasText("1:05") && tt.HasText("1080p")
	})
	if err := tt.Click("Play video clip.mp4"); err != nil {
		t.Fatalf("open video: %v", err)
	}
	pumpUntil(t, tt, "the video lightbox", func() bool {
		return tt.HasText("Video · 1.2 MB") && tt.HasText("Pause") && player != nil
	})
	if !tt.HasText("clip.mp4") {
		t.Errorf("video title missing: %q", tt.Texts())
	}
	if !tt.HasText("Seek") || !tt.HasText("Mute") {
		t.Errorf("video controls missing: %q", tt.Texts())
	}
	if !player.Playing() {
		t.Error("the lightbox video did not autoplay")
	}
	if err := tt.Click("Pause"); err != nil {
		t.Fatalf("pause: %v", err)
	}
	if player.Playing() {
		t.Error("Pause did not pause the video")
	}
	tt.Frame()
	if err := tt.Click("Play"); err != nil {
		t.Fatalf("play: %v", err)
	}
	if !player.Playing() {
		t.Error("Play did not resume the video")
	}
	if err := tt.Click("Mute"); err != nil {
		t.Fatalf("mute: %v", err)
	}
	if !player.Muted() {
		t.Error("Mute did not mute the video")
	}
	tt.Key(0, ui.KeyEscape)
	pumpUntil(t, tt, "the lightbox to close", func() bool { return !tt.HasText("Video · 1.2 MB") })
}

type fakeAudioControl struct {
	mu      sync.Mutex
	playing bool
	pos     time.Duration
	dur     time.Duration
	closed  bool
}

func (f *fakeAudioControl) Play() {
	f.mu.Lock()
	f.playing = true
	f.mu.Unlock()
}
func (f *fakeAudioControl) Pause() {
	f.mu.Lock()
	f.playing = false
	f.mu.Unlock()
}
func (f *fakeAudioControl) Seek(t time.Duration) {
	f.mu.Lock()
	f.pos = t
	f.mu.Unlock()
}
func (f *fakeAudioControl) Playing() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.playing
}
func (f *fakeAudioControl) Position() time.Duration {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.pos
}
func (f *fakeAudioControl) Duration() time.Duration {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.dur
}
func (f *fakeAudioControl) Err() error { return nil }
func (f *fakeAudioControl) Close() {
	f.mu.Lock()
	f.playing = false
	f.closed = true
	f.mu.Unlock()
}

func TestAudioAttachmentPlaysInline(t *testing.T) {
	src := &fakeSource{}
	src.fetch = func(url string) ([]byte, error) {
		if !strings.HasSuffix(url, "song.mp3") {
			return nil, errors.New("unexpected fetch " + url)
		}
		return []byte("fake mp3 bytes"), nil
	}
	post := makePost("p-audio", "Song", "Listen", 6*time.Minute)
	post.Attachments = []network.Attachment{{
		ID: "aud-1", Name: "song.mp3", MimeType: "audio/mpeg",
		URL: "http://127.0.0.1:1/song.mp3", Size: 2202009,
	}}
	src.setList(func(network.Query) (network.Page, error) {
		return network.Page{Posts: []network.Post{post}, Total: 1}, nil
	})
	app, tt := newTestApp(src, 1510, 949)
	defer tt.Close()

	fake := &fakeAudioControl{dur: 125 * time.Second}
	app.audio.open = func([]byte) (audioControl, error) { return fake, nil }

	pumpUntil(t, tt, "the audio card", func() bool {
		_, ok := tt.Find("Play song.mp3")
		return ok && tt.HasText("song.mp3") && tt.HasText("Ready to play")
	})
	if err := tt.Click("Play song.mp3"); err != nil {
		t.Fatalf("play audio: %v", err)
	}
	pumpUntil(t, tt, "the audio to play", func() bool {
		return tt.HasText("Pause song.mp3") && tt.HasText("0:00 / 2:05")
	})
	if !fake.Playing() {
		t.Error("audio did not start playing")
	}
	if err := tt.Click("Pause song.mp3"); err != nil {
		t.Fatalf("pause audio: %v", err)
	}
	pumpUntil(t, tt, "the audio to pause", func() bool {
		_, ok := tt.Find("Play song.mp3")
		return ok
	})
	if fake.Playing() {
		t.Error("audio did not pause")
	}
	if err := tt.Click("Play song.mp3"); err != nil {
		t.Fatalf("resume audio: %v", err)
	}
	pumpUntil(t, tt, "the audio to resume", func() bool { return fake.Playing() })
}

func TestAudioAttachmentFailureShowsError(t *testing.T) {
	src := &fakeSource{}
	src.fetch = func(string) ([]byte, error) { return nil, errors.New("offline") }
	post := makePost("p-audio-fail", "Song", "Listen", 6*time.Minute)
	post.Attachments = []network.Attachment{{
		ID: "aud-2", Name: "lost.mp3", MimeType: "audio/mpeg",
		URL: "http://127.0.0.1:1/lost.mp3", Size: 120000,
	}}
	src.setList(func(network.Query) (network.Page, error) {
		return network.Page{Posts: []network.Post{post}, Total: 1}, nil
	})
	_, tt := newTestApp(src, 1510, 949)
	defer tt.Close()

	pumpUntil(t, tt, "the audio card", func() bool {
		_, ok := tt.Find("Play lost.mp3")
		return ok
	})
	if err := tt.Click("Play lost.mp3"); err != nil {
		t.Fatalf("play audio: %v", err)
	}
	pumpUntil(t, tt, "the audio failure", func() bool { return tt.HasText("Couldn't play this audio") })
}

func TestTextAttachmentInlinePreviewAndFileCard(t *testing.T) {
	src := &fakeSource{}
	var fetched []string
	src.fetch = func(url string) ([]byte, error) {
		fetched = append(fetched, url)
		if strings.HasSuffix(url, "notes.md") {
			return []byte("# Preview heading\n\nPreview body text"), nil
		}
		return nil, errors.New("unexpected fetch " + url)
	}
	post := makePost("p-docs", "Docs", "Files", 7*time.Minute)
	post.Attachments = []network.Attachment{
		{ID: "doc-1", Name: "notes.md", MimeType: "text/markdown", URL: "http://127.0.0.1:1/notes.md", Size: 2010},
		{ID: "pdf-1", Name: "paper.pdf", MimeType: "application/pdf", URL: "http://127.0.0.1:1/paper.pdf", Size: 307200},
	}
	src.setList(func(network.Query) (network.Page, error) {
		return network.Page{Posts: []network.Post{post}, Total: 1}, nil
	})
	app, tt := newTestApp(src, 1510, 949)
	defer tt.Close()

	pumpUntil(t, tt, "the document previews", func() bool {
		return tt.HasText("notes.md") && tt.HasText("Preview body text") &&
			tt.HasText("paper.pdf") && tt.HasText("PDF · 300 KB")
	})
	if len(fetched) != 1 || !strings.Contains(fetched[0], "notes.md") {
		t.Errorf("fetched = %q, want only notes.md", fetched)
	}
	if err := tt.Click("PDF · paper.pdf"); err != nil {
		t.Fatalf("open PDF file detail: %v", err)
	}
	if got := app.nav.router.Path(); got != filePath("pdf-1") {
		t.Errorf("file card opened %q, want %q", got, filePath("pdf-1"))
	}
}

func TestTextAttachmentPreviewErrorShowsFallback(t *testing.T) {
	src := &fakeSource{}
	src.fetch = func(string) ([]byte, error) { return nil, errors.New("missing") }
	post := makePost("p-doc-fail", "Docs", "Files", 7*time.Minute)
	post.Attachments = []network.Attachment{{
		ID: "doc-2", Name: "readme.txt", MimeType: "text/plain",
		URL: "http://127.0.0.1:1/readme.txt", Size: 120,
	}}
	src.setList(func(network.Query) (network.Page, error) {
		return network.Page{Posts: []network.Post{post}, Total: 1}, nil
	})
	_, tt := newTestApp(src, 1510, 949)
	defer tt.Close()

	pumpUntil(t, tt, "the document failure fallback", func() bool {
		return tt.HasText("Couldn't load preview") && tt.HasText("Retry")
	})
}
