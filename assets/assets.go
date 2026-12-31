// Package assets embeds the fonts, brand mark, and sticker/check-in artwork
// the app draws with.
package assets

import (
	"bytes"
	"embed"
	"fmt"
	"image"
	"sync"

	_ "golang.org/x/image/webp" // embedded stickers and check-in stamps are WebP

	"src.solsynth.dev/islandui/iuf/ui"
)

//go:embed fonts/Nunito-Regular.ttf fonts/Nunito-Bold.ttf fonts/Nunito-Italic.ttf solian-mark.svg stickers/*.webp check-in/*.webp oidc/*.svg
var files embed.FS

func read(name string) []byte {
	b, err := files.ReadFile(name)
	if err != nil {
		panic(fmt.Sprintf("solian: embedded %s: %v", name, err))
	}
	return b
}

// Mark is Solian's cloud-and-sun mark, for the BrandLockup's tint.
func Mark() *ui.SVG {
	return ui.MustParseSVG(read("solian-mark.svg"))
}

// OIDCProviderIcon returns the embedded SVG for a supported OIDC provider
// ("github", "google", "apple"), or nil if unknown.
func OIDCProviderIcon(provider string) *ui.SVG {
	switch provider {
	case "github", "google", "apple":
		return ui.MustParseSVG(read("oidc/" + provider + ".svg"))
	default:
		return nil
	}
}

var (
	bitmapMu    sync.Mutex
	bitmapCache = map[string]*ui.Bitmap{}
)

func loadBitmap(name string) *ui.Bitmap {
	bitmapMu.Lock()
	defer bitmapMu.Unlock()
	if bm, ok := bitmapCache[name]; ok {
		return bm
	}
	img, _, err := image.Decode(bytes.NewReader(read(name)))
	if err != nil {
		return nil
	}
	bm := ui.NewBitmap(img)
	bitmapCache[name] = bm
	return bm
}

// HelloSticker is the mascot waving hello (used on the signed-out Dashboard card).
func HelloSticker() *ui.Bitmap {
	return loadBitmap("stickers/hello.webp")
}

// ConfuseSticker is the mascot shown on the Check-In card before today's draw.
func ConfuseSticker() *ui.Bitmap {
	return loadBitmap("stickers/confuse.webp")
}

// ReactionSticker returns the embedded WebP artwork for a built-in reaction
// symbol (matching Solian's kAvailableStickers), or nil if no local sticker
// asset exists for symbol.
func ReactionSticker(symbol string) *ui.Bitmap {
	switch symbol {
	case "angry", "clap", "confuse", "cry", "heart", "hello", "laugh",
		"party", "pray", "ridicule", "salute", "shock", "sorry",
		"speechless", "thumb_down", "thumb_up":
		return loadBitmap("stickers/" + symbol + ".webp")
	default:
		return nil
	}
}

// CheckInStamp returns the check-in tier stamp (t0..t4) for the given fortune level.
func CheckInStamp(level int) *ui.Bitmap {
	if level < 0 {
		level = 0
	} else if level > 4 {
		level = 4
	}
	return loadBitmap(fmt.Sprintf("check-in/t%d.webp", level))
}

var fontsOnce sync.Once

// RegisterFonts registers the Nunito faces Solian's theme uses. IUF reads
// the data in place for the life of the process, which the embedded files
// are.
func RegisterFonts() {
	fontsOnce.Do(func() {
		for _, name := range []string{
			"fonts/Nunito-Regular.ttf",
			"fonts/Nunito-Bold.ttf",
			"fonts/Nunito-Italic.ttf",
		} {
			if err := ui.RegisterFont(read(name), "Nunito"); err != nil {
				panic(fmt.Sprintf("solian: registering %s: %v", name, err))
			}
		}
	})
}
