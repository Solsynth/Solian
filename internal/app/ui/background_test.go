package ui

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf"
	"src.solsynth.dev/islandui/iuf/ui"
)

func solidPNG(t *testing.T, c color.RGBA) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 32, 32))
	for y := range 32 {
		for x := range 32 {
			img.SetRGBA(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	return buf.Bytes()
}

func writePickedImage(t *testing.T, name string, data []byte) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatalf("write picked image: %v", err)
	}
	return path
}

// stubImagePicker makes the file picker hand back srcPath.
func stubImagePicker(app *App, srcPath string, calls *atomic.Int32) {
	app.shell.pickFiles = func(multiple bool, filters []iuf.FileFilter) ([]string, error) {
		calls.Add(1)
		if multiple {
			return nil, nil
		}
		if len(filters) != 1 || len(filters[0].MIMETypes) == 0 || filters[0].MIMETypes[0] != "image/*" {
			return nil, nil
		}
		return []string{srcPath}, nil
	}
}

func TestBackgroundSettingsPickToggleGenerateAndClear(t *testing.T) {
	app, tt, prefsPath := newSettingsTestApp(t, ui.TesterOptions{Now: testNow}, 1280, 1500)
	if !app.Preferences().ShowBackgroundImage {
		t.Fatal("show background image should default on")
	}
	if !tt.HasText(locales.SettingsCategoryBackground()) || !tt.HasText(locales.SettingsBackgroundImage()) {
		t.Fatalf("background section missing: %q", tt.Texts())
	}
	if tt.HasText(locales.SettingsBackgroundImageEnable()) || tt.HasText(locales.SettingsBackgroundImageClear()) {
		t.Fatal("background controls show before an image is chosen")
	}

	before := tt.Image().RGBAAt(120, 400)

	red := color.RGBA{R: 255, A: 255}
	data := solidPNG(t, red)
	srcPath := writePickedImage(t, "wallpaper.png", data)
	var calls atomic.Int32
	stubImagePicker(app, srcPath, &calls)

	if err := tt.Click(locales.SettingsBackgroundImage()); err != nil {
		t.Fatalf("pick background image: %v", err)
	}
	bgPath := filepath.Join(filepath.Dir(prefsPath), "island_app_background")
	pumpUntil(t, tt, "background chosen", func() bool {
		return calls.Load() == 1 && app.background.present.Get() &&
			app.background.image.Get() != nil && tt.HasText(locales.SettingsSaved())
	})
	saved, err := os.ReadFile(bgPath)
	if err != nil {
		t.Fatalf("read saved background: %v", err)
	}
	if !bytes.Equal(saved, data) {
		t.Errorf("saved background differs from picked image (%d vs %d bytes)", len(saved), len(data))
	}
	pumpUntil(t, tt, "background controls", func() bool {
		return tt.HasText(locales.SettingsBackgroundImageEnable()) &&
			tt.HasText(locales.SettingsBackgroundImageClear()) &&
			tt.HasText(locales.SettingsBackgroundGenerateColor())
	})

	// The red picture warms the page panel behind the transparent page root.
	after := tt.Image().RGBAAt(120, 400)
	if after == before || int(after.G)+20 >= int(before.G) {
		t.Errorf("page panel = %v, want red-tinted background from %v", after, before)
	}

	// Generate the accent from the image's dominant color.
	if err := tt.Click(locales.SettingsBackgroundGenerateColor()); err != nil {
		t.Fatalf("generate accent: %v", err)
	}
	pumpUntil(t, tt, "accent generated", func() bool { return app.Preferences().Accent == "#FF0000" })
	if raw := readPreferencesFile(t, prefsPath); raw["accent"] != "#FF0000" {
		t.Errorf("accent JSON = %#v, want #FF0000", raw["accent"])
	}

	// Toggling the switch hides the image and restores the surface.
	if err := tt.Click(locales.SettingsBackgroundImageEnable()); err != nil {
		t.Fatalf("toggle background image: %v", err)
	}
	pumpUntil(t, tt, "background hidden", func() bool { return !app.Preferences().ShowBackgroundImage })
	off := tt.Image().RGBAAt(120, 400)
	if diff := absInt(int(off.R) - int(before.R)); diff > 2 {
		t.Errorf("hidden background pixel = %v, want %v", off, before)
	}
	if diff := absInt(int(off.G) - int(before.G)); diff > 2 {
		t.Errorf("hidden background pixel = %v, want %v", off, before)
	}
	if diff := absInt(int(off.B) - int(before.B)); diff > 2 {
		t.Errorf("hidden background pixel = %v, want %v", off, before)
	}

	// A corrupt file fails to yield a color without clearing the accent.
	if err := os.WriteFile(bgPath, []byte("not an image"), 0o600); err != nil {
		t.Fatalf("corrupt background: %v", err)
	}
	if err := tt.Click(locales.SettingsBackgroundGenerateColor()); err != nil {
		t.Fatalf("generate accent from bad image: %v", err)
	}
	pumpUntil(t, tt, "accent failure", func() bool {
		return tt.HasText(locales.SettingsBackgroundGenerateColorFailed())
	})
	if got := app.Preferences().Accent; got != "#FF0000" {
		t.Errorf("accent after failed generation = %q, want #FF0000", got)
	}

	// Clearing removes the saved file and hides the dependent controls.
	if err := tt.Click(locales.SettingsBackgroundImageClear()); err != nil {
		t.Fatalf("clear background image: %v", err)
	}
	pumpUntil(t, tt, "background cleared", func() bool {
		return !app.background.present.Get() && app.background.image.Get() == nil &&
			!tt.HasText(locales.SettingsBackgroundImageEnable())
	})
	if _, err := os.Stat(bgPath); !os.IsNotExist(err) {
		t.Errorf("background file still present after clear: %v", err)
	}
}

func TestChatSurfacesSoftenOverBackground(t *testing.T) {
	app := NewApp(sampleRichChatStub(), network.DefaultServer)
	app.session.Token = "tok"
	app.openChat()
	tt := ui.NewTesterWith(app.View, 1380, 900, ui.TesterOptions{
		Now: time.Date(2026, 12, 31, 14, 20, 0, 0, time.UTC),
	})
	defer tt.Close()
	pumpUntil(t, tt, "chat rooms", func() bool { return tt.HasText("Alice") })
	if err := tt.Click("Alice"); err != nil {
		t.Fatalf("open Alice room: %v", err)
	}
	pumpUntil(t, tt, "messages", func() bool {
		return tt.HasText("Hey! How is SolianNext coming along?")
	})
	tt.Advance(1200 * time.Millisecond)

	// Sample the empty chat canvas and the sidebar list plate.
	canvasBefore := tt.Image().RGBAAt(1100, 320)
	sidebarBefore := tt.Image().RGBAAt(320, 520)

	// A red wallpaper should tint both plates through their translucent
	// Base/ChatCanvas fills rather than being hidden behind opaque surfaces.
	red := image.NewRGBA(image.Rect(0, 0, 4, 4))
	for y := range 4 {
		for x := range 4 {
			red.SetRGBA(x, y, color.RGBA{R: 255, A: 255})
		}
	}
	app.background.image.Set(ui.NewBitmap(red))
	app.background.present.Set(true)
	tt.Advance(32 * time.Millisecond)

	canvasAfter := tt.Image().RGBAAt(1100, 320)
	if int(canvasBefore.G)-int(canvasAfter.G) < 15 {
		t.Errorf("chat canvas = %v over red wallpaper from %v, want a warmer translucent tint", canvasAfter, canvasBefore)
	}
	sidebarAfter := tt.Image().RGBAAt(320, 520)
	if int(sidebarBefore.G)-int(sidebarAfter.G) < 15 {
		t.Errorf("chat sidebar = %v over red wallpaper from %v, want a warmer translucent tint", sidebarAfter, sidebarBefore)
	}

	// Hiding the wallpaper makes the surfaces opaque again in place.
	app.updatePrefs(func(p *Preferences) { p.ShowBackgroundImage = false })
	tt.Advance(32 * time.Millisecond)
	canvasOff := tt.Image().RGBAAt(1100, 320)
	if absInt(int(canvasOff.R)-int(canvasBefore.R)) > 2 ||
		absInt(int(canvasOff.G)-int(canvasBefore.G)) > 2 ||
		absInt(int(canvasOff.B)-int(canvasBefore.B)) > 2 {
		t.Errorf("hidden wallpaper canvas = %v, want %v", canvasOff, canvasBefore)
	}
}

func TestBackgroundImagePersistsAcrossReload(t *testing.T) {
	app, tt, prefsPath := newSettingsTestApp(t, ui.TesterOptions{Now: testNow}, 1280, 1500)
	blue := color.RGBA{B: 255, A: 255}
	srcPath := writePickedImage(t, "blue.png", solidPNG(t, blue))
	var calls atomic.Int32
	stubImagePicker(app, srcPath, &calls)
	if err := tt.Click(locales.SettingsBackgroundImage()); err != nil {
		t.Fatalf("pick background image: %v", err)
	}
	pumpUntil(t, tt, "background chosen", func() bool {
		return app.background.present.Get() && app.background.image.Get() != nil
	})
	if err := tt.Click(locales.SettingsBackgroundImageEnable()); err != nil {
		t.Fatalf("hide background image: %v", err)
	}
	pumpUntil(t, tt, "background hidden", func() bool { return !app.Preferences().ShowBackgroundImage })
	tt.Close()

	reloaded := NewApp(&fakeSource{}, network.DefaultServer)
	reloaded.EnablePreferencesPersistence(prefsPath)
	if reloaded.Preferences().ShowBackgroundImage {
		t.Error("reloaded show background image = true, want false")
	}
	if !reloaded.background.present.Get() || reloaded.background.image.Get() == nil {
		t.Fatal("reloaded app did not load the saved background image")
	}
	if got := reloaded.background.backdrop(reloaded.Preferences().ShowBackgroundImage); got != nil {
		t.Errorf("hidden background backdrop = %v, want nil", got)
	}
}

func TestDominantColorPrefersVividCluster(t *testing.T) {
	blue, ok := dominantColor(solidPNG(t, color.RGBA{R: 0x33, G: 0x66, B: 0xCC, A: 255}))
	if !ok || blue != (color.RGBA{R: 0x33, G: 0x66, B: 0xCC, A: 255}) {
		t.Errorf("solid color = %v, %v; want 3366CC", blue, ok)
	}

	// A mostly white photo with a vivid patch should pick the patch, not white.
	img := image.NewRGBA(image.Rect(0, 0, 96, 96))
	for y := range 96 {
		for x := range 96 {
			img.SetRGBA(x, y, color.RGBA{R: 250, G: 250, B: 250, A: 255})
		}
	}
	for y := 30; y < 60; y++ {
		for x := 30; x < 60; x++ {
			img.SetRGBA(x, y, color.RGBA{G: 200, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode photo: %v", err)
	}
	got, ok := dominantColor(buf.Bytes())
	if !ok || got.G < 150 || got.R > 80 {
		t.Errorf("photo dominant = %v, %v; want the green patch", got, ok)
	}

	if _, ok := dominantColor([]byte("not an image")); ok {
		t.Error("invalid data yielded a dominant color")
	}
	clear := image.NewRGBA(image.Rect(0, 0, 4, 4))
	var clearBuf bytes.Buffer
	if err := png.Encode(&clearBuf, clear); err != nil {
		t.Fatalf("encode transparent: %v", err)
	}
	if _, ok := dominantColor(clearBuf.Bytes()); ok {
		t.Error("fully transparent image yielded a dominant color")
	}
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}
