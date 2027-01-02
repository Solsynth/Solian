package ui

import (
	"fmt"
	"image/color"
	"os"
	"path/filepath"
	"strings"

	"solian/locales"

	"src.solsynth.dev/islandui/iuf"
	"src.solsynth.dev/islandui/iuf/blueprints/iui"
	"src.solsynth.dev/islandui/iuf/icons"
	"src.solsynth.dev/islandui/iuf/ui"
)

// backgroundImageMaxSide caps the decoded background's pixels. At 20%
// opacity over the page surface a 2K side is indistinguishable from the
// original while keeping the texture modest.
const backgroundImageMaxSide = 2048

// backgroundStore owns the custom background picture and the file it was
// copied into, beside the app preferences.
type backgroundStore struct {
	path    string
	image   *ui.Signal[ui.ImageSource]
	present *ui.Signal[bool]
}

func newBackgroundStore() *backgroundStore {
	return &backgroundStore{
		image:   ui.NewSignal[ui.ImageSource](nil),
		present: ui.NewSignal(false),
	}
}

// setPath points the store at path and loads the picture there, if any.
func (b *backgroundStore) setPath(path string) {
	b.path = strings.TrimSpace(path)
	b.reload()
}

func (b *backgroundStore) reload() {
	if b.path == "" {
		b.present.Set(false)
		b.image.Set(nil)
		return
	}
	data, err := os.ReadFile(b.path)
	if err != nil {
		b.present.Set(false)
		b.image.Set(nil)
		return
	}
	b.present.Set(true)
	bm, err := ui.DecodeBitmapScaled(data, backgroundImageMaxSide)
	if err != nil {
		b.image.Set(nil)
		return
	}
	b.image.Set(bm)
}

// backdrop returns the picture to paint behind pages while show is true.
func (b *backgroundStore) backdrop(show bool) ui.ImageSource {
	if !show {
		return nil
	}
	return b.image.Get()
}

// backgroundSettingsSection is Solian's Background section: choose the
// picture, show or hide it, clear it, and derive the accent color from it.
func (a *App) backgroundSettingsSection() {
	c := ui.Current()
	settingsSection(locales.SettingsCategoryBackground(), func() {
		settingsLinkRow(locales.SettingsBackgroundImage(), iui.GlyphIcon(icons.MaterialImage), func() {
			a.chooseBackgroundImage(c)
		})
		ui.Show(func() bool { return a.background.present.Get() }, func() {
			a.settingsToggleRow(
				iui.GlyphIcon(icons.MaterialHideImage), locales.SettingsBackgroundImageEnable(), "",
				func(p Preferences) bool { return p.ShowBackgroundImage },
				func(p *Preferences, v bool) { p.ShowBackgroundImage = v },
			)
			settingsLinkRow(locales.SettingsBackgroundImageClear(), iui.GlyphIcon(icons.MaterialTexture), func() {
				a.clearBackgroundImage(c)
			})
			settingsLinkRow(locales.SettingsBackgroundGenerateColor(), iui.GlyphIcon(icons.MaterialFormatColorFill), func() {
				a.generateBackgroundAccent(c)
			})
		})
	})
}

// chooseBackgroundImage picks a picture, copies it beside the preferences
// and shows it behind the pages, as Solian's Background Image row does.
func (a *App) chooseBackgroundImage(c *ui.Context) {
	if a.background.path == "" || c == nil {
		return
	}
	pick := a.shell.pickFiles
	if pick == nil {
		pick = defaultPickFiles
	}
	go func() {
		paths, err := pick(false, []iuf.FileFilter{{Name: locales.Image(), MIMETypes: []string{"image/*"}}})
		if err != nil || len(paths) == 0 {
			return
		}
		data, err := os.ReadFile(strings.TrimSpace(paths[0]))
		if err != nil {
			c.Post(func() { showSnackbar(c, locales.FailedLoad()) })
			return
		}
		bm, err := ui.DecodeBitmapScaled(data, backgroundImageMaxSide)
		if err != nil {
			c.Post(func() { showSnackbar(c, locales.FailedLoad()) })
			return
		}
		c.Post(func() {
			if a.background.path == "" {
				return
			}
			if err := writeBackgroundImageFile(a.background.path, data); err != nil {
				showSnackbar(c, locales.FailedLoad())
				return
			}
			a.background.image.Set(bm)
			a.background.present.Set(true)
			showSnackbar(c, locales.SettingsSaved())
		})
	}()
}

// writeBackgroundImageFile writes data to path through a temporary file so
// a failed write never leaves half a picture behind.
func writeBackgroundImageFile(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

// clearBackgroundImage removes the saved background picture, as Solian's
// Clear Background Image row does.
func (a *App) clearBackgroundImage(c *ui.Context) {
	if a.background.path != "" {
		_ = os.Remove(a.background.path)
	}
	a.background.image.Set(nil)
	a.background.present.Set(false)
	if c != nil {
		showSnackbar(c, locales.SettingsSaved())
	}
}

// generateBackgroundAccent derives the app's accent seed from the saved
// background picture's dominant color.
func (a *App) generateBackgroundAccent(c *ui.Context) {
	if a.background.path == "" {
		return
	}
	data, err := os.ReadFile(a.background.path)
	if err == nil {
		if seed, ok := dominantColor(data); ok {
			a.setAccent(fmt.Sprintf("#%02X%02X%02X", seed.R, seed.G, seed.B))
			if c != nil {
				showSnackbar(c, locales.SettingsSaved())
			}
			return
		}
	}
	if c != nil {
		showSnackbar(c, locales.SettingsBackgroundGenerateColorFailed())
	}
}

// dominantColor returns a representative color from an encoded picture,
// preferring a colorful pixel cluster over plain white, black or grey so a
// photo's background does not wash out the accent, as Solian's extraction
// scores candidate colors.
func dominantColor(data []byte) (color.RGBA, bool) {
	img, err := ui.DecodeImageScaled(data, 96)
	if err != nil {
		return color.RGBA{}, false
	}
	type bucket struct {
		count   int
		r, g, b uint64
	}
	buckets := map[uint32]*bucket{}
	bounds := img.Bounds()
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			n := color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA)
			if n.A < 128 {
				continue
			}
			key := uint32(n.R>>4)<<8 | uint32(n.G>>4)<<4 | uint32(n.B>>4)
			b := buckets[key]
			if b == nil {
				b = &bucket{}
				buckets[key] = b
			}
			b.count++
			b.r += uint64(n.R)
			b.g += uint64(n.G)
			b.b += uint64(n.B)
		}
	}
	if len(buckets) == 0 {
		return color.RGBA{}, false
	}
	var best, fallback color.RGBA
	bestKey, fallbackKey := uint32(0), uint32(0)
	bestScore, fallbackCount := -1.0, -1
	for key, b := range buckets {
		c := color.RGBA{
			R: uint8(b.r / uint64(b.count)),
			G: uint8(b.g / uint64(b.count)),
			B: uint8(b.b / uint64(b.count)),
			A: 255,
		}
		if b.count > fallbackCount || (b.count == fallbackCount && key < fallbackKey) {
			fallback, fallbackCount, fallbackKey = c, b.count, key
		}
		hi, lo := uint8(0), uint8(255)
		for _, v := range [3]uint8{c.R, c.G, c.B} {
			if v > hi {
				hi = v
			}
			if v < lo {
				lo = v
			}
		}
		chroma := hi - lo
		luma := (299*int(c.R) + 587*int(c.G) + 114*int(c.B)) / 1000
		if chroma < 20 || luma < 24 || luma > 232 {
			continue
		}
		score := float64(b.count) * (0.5 + float64(chroma)/255)
		if score > bestScore || (score == bestScore && key < bestKey) {
			best, bestScore, bestKey = c, score, key
		}
	}
	if bestScore >= 0 {
		return best, true
	}
	return fallback, true
}
