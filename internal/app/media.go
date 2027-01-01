package app

import (
	"bytes"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"math"
	"os"
	"strings"

	xdraw "golang.org/x/image/draw"

	"src.solsynth.dev/islandui/iuf/ui"
)

// mediaAnalysis is the client-side media prep of an upload, mirroring
// Solian's _prepareClientImageUpload: the dimensions and blurhash sent as
// client_analysis, and a smaller compressed derivative uploaded beside the
// source when it actually saves bytes.
type mediaAnalysis struct {
	Width           int
	Height          int
	Blurhash        string
	Animated        bool
	Compression     []byte
	CompressionMime string
}

// analysisPayload is the client_analysis object the drive prepare call takes.
func (m *mediaAnalysis) analysisPayload() map[string]any {
	if m == nil {
		return nil
	}
	out := map[string]any{
		"width":  m.Width,
		"height": m.Height,
	}
	if m.Blurhash != "" {
		out["blurhash"] = m.Blurhash
	}
	if m.Animated {
		out["animated"] = true
	}
	return out
}

func readFileBytes(path string, data []byte) []byte {
	if len(data) > 0 || path == "" {
		return data
	}
	info, err := os.Stat(path)
	if err != nil || info.Size() <= 0 || info.Size() > 64<<20 {
		return nil
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	return b
}

// analyzeMedia inspects an image upload: its dimensions, a 4×3 blurhash and
// (for still pictures) a JPEG quality-80 derivative at up to 1920 px, kept
// only when it is smaller than the source. Non-images and undecodable files
// return nil: the server analyzes those.
func analyzeMedia(mimeType, path string, data []byte) *mediaAnalysis {
	if !strings.HasPrefix(strings.ToLower(mimeType), "image/") {
		return nil
	}
	raw := readFileBytes(path, data)
	if len(raw) == 0 || len(raw) > 64<<20 {
		return nil
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 {
		return nil
	}
	analysis := &mediaAnalysis{Width: cfg.Width, Height: cfg.Height}
	if strings.HasPrefix(strings.ToLower(mimeType), "image/gif") {
		if g, err := gif.DecodeAll(bytes.NewReader(raw)); err == nil && len(g.Image) > 1 {
			analysis.Animated = true
		}
	}
	img, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return analysis
	}
	analysis.Blurhash = encodeBlurhash(img, 4, 3)
	if !analysis.Animated {
		if compressed := compressImage(img, raw); len(compressed) > 0 {
			analysis.Compression = compressed
			analysis.CompressionMime = "image/jpeg"
		}
	}
	return analysis
}

// compressImage re-encodes a still picture as JPEG at quality 80, shrinking
// edges longer than 1920 px first, as Solian does before uploading a
// compression derivative. It returns nil when the picture has transparency
// or the re-encode is not smaller than the source.
func compressImage(img image.Image, original []byte) []byte {
	b := img.Bounds()
	if hasAlpha(img) {
		return nil
	}
	var scaled image.Image = img
	if max(b.Dx(), b.Dy()) > 1920 {
		w, h := b.Dx(), b.Dy()
		if w >= h {
			h = max(1, h*1920/w)
			w = 1920
		} else {
			w = max(1, w*1920/h)
			h = 1920
		}
		dst := image.NewRGBA(image.Rect(0, 0, w, h))
		xdraw.BiLinear.Scale(dst, dst.Bounds(), img, b, xdraw.Over, nil)
		scaled = dst
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, scaled, &jpeg.Options{Quality: 80}); err != nil {
		return nil
	}
	if buf.Len() >= len(original) {
		return nil
	}
	return buf.Bytes()
}

func hasAlpha(img image.Image) bool {
	if o, ok := img.(interface{ Opaque() bool }); ok {
		return !o.Opaque()
	}
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			_, _, _, a := img.At(x, y).RGBA()
			if a < 0xffff {
				return true
			}
		}
	}
	return false
}

// encodeBlurhash computes a BlurHash string from img with the given component
// counts (4×3 in the app), following the reference encoder: linearized sRGB
// samples projected on cosine basis functions, quantized to base83.
func encodeBlurhash(img image.Image, xComp, yComp int) string {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= 0 || h <= 0 || xComp < 1 || yComp < 1 || xComp > 9 || yComp > 9 {
		return ""
	}
	// Sample a bounded grid so a huge photo does not cost millions of cosines;
	// each sample averages its cell so thin detail still contributes.
	const target = 32
	sw, sh := min(w, target), min(h, target)
	stepX := float64(w) / float64(sw)
	stepY := float64(h) / float64(sh)
	lin := make([]float32, sw*sh*3)
	for sy := range sh {
		for sx := range sw {
			x0 := int(float64(sx) * stepX)
			y0 := int(float64(sy) * stepY)
			x1 := max(x0+1, int(float64(sx+1)*stepX))
			y1 := max(y0+1, int(float64(sy+1)*stepY))
			var r, g, bl float64
			count := 0
			for y := y0; y < y1; y++ {
				for x := x0; x < x1; x++ {
					c := color.NRGBAModel.Convert(img.At(b.Min.X+x, b.Min.Y+y)).(color.NRGBA)
					r += srgbToLinear(float64(c.R) / 255)
					g += srgbToLinear(float64(c.G) / 255)
					bl += srgbToLinear(float64(c.B) / 255)
					count++
				}
			}
			if count == 0 {
				continue
			}
			i := (sy*sw + sx) * 3
			lin[i] = float32(r / float64(count))
			lin[i+1] = float32(g / float64(count))
			lin[i+2] = float32(bl / float64(count))
		}
	}

	factors := make([][3]float32, xComp*yComp)
	for j := range yComp {
		for i := range xComp {
			normalisation := float32(1)
			if i != 0 || j != 0 {
				normalisation = 2
			}
			var r, g, bl float32
			for sy := range sh {
				cy := float32(math.Cos(math.Pi * float64(j) * (float64(sy) + 0.5) / float64(sh)))
				for sx := range sw {
					cx := float32(math.Cos(math.Pi * float64(i) * (float64(sx) + 0.5) / float64(sw)))
					basis := cx * cy
					idx := (sy*sw + sx) * 3
					r += lin[idx] * basis
					g += lin[idx+1] * basis
					bl += lin[idx+2] * basis
				}
			}
			scale := normalisation / float32(sw*sh)
			factors[j*xComp+i] = [3]float32{r * scale, g * scale, bl * scale}
		}
	}

	dc := factors[0]
	ac := factors[1:]
	maximumValue := float32(1)
	if len(ac) > 0 {
		actual := float32(0)
		for _, f := range ac {
			for _, v := range f {
				if a := float32(math.Abs(float64(v))); a > actual {
					actual = a
				}
			}
		}
		maximumValue = actual
	}
	quantisedMaximum := int(math.Max(0, math.Min(82, math.Floor(float64(maximumValue*166-0.5)))))
	scale := float32(0)
	if len(ac) > 0 && quantisedMaximum > 0 {
		scale = float32(quantisedMaximum+1) / maximumValue
	}

	var out strings.Builder
	sizeFlag := (xComp - 1) + (yComp-1)*9
	out.WriteString(encodeBase83(sizeFlag, 1))
	writeDC := func(v float32) {
		out.WriteString(encodeBase83(int(math.Max(0, math.Min(63, math.Floor(math.Floor(float64(linearToSrgb(v)))*63+0.5)))), 1))
	}
	out.WriteString(encodeBase83(quantisedMaximum, 1))
	writeDC(dc[0])
	writeDC(dc[1])
	writeDC(dc[2])
	for _, f := range ac {
		quant := func(v float32) uint8 {
			q := math.Floor(float64(signPow(v*scale, 0.5)*9 + 9.5))
			return uint8(math.Max(0, math.Min(18, q)))
		}
		quantR := quant(f[0])
		quantG := quant(f[1])
		quantB := quant(f[2])
		value := int(quantR)*19*19 + int(quantG)*19 + int(quantB)
		out.WriteString(encodeBase83(value, 2))
	}
	return out.String()
}

func signPow(v, exp float32) float32 {
	mag := float32(math.Pow(math.Abs(float64(v)), float64(exp)))
	if v < 0 {
		return -mag
	}
	return mag
}

func srgbToLinear(v float64) float64 {
	if v <= 0.04045 {
		return v / 12.92
	}
	return math.Pow((v+0.055)/1.055, 2.4)
}

func linearToSrgb(v float32) float32 {
	f := float64(v)
	if f <= 0 {
		return 0
	}
	if f >= 1 {
		return 1
	}
	if f <= 0.0031308 {
		return float32(f * 12.92)
	}
	return float32(1.055*math.Pow(f, 1/2.4) - 0.055)
}

const base83Chars = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz#$%*+,-.:;=?@[]^_{|}~"

func encodeBase83(value, length int) string {
	if value < 0 {
		value = 0
	}
	out := make([]byte, length)
	divisor := 1
	for i := 1; i < length; i++ {
		divisor *= 83
	}
	for i := range length {
		digit := (value / divisor) % 83
		out[i] = base83Chars[digit]
		divisor /= 83
	}
	return string(out)
}

// previewBitmap decodes a scaled local thumbnail for an attachment card. It
// returns nil for undecodable or non-image files.
func previewBitmap(mimeType string, data []byte) *ui.Bitmap {
	if !strings.HasPrefix(strings.ToLower(mimeType), "image/") || len(data) == 0 {
		return nil
	}
	bitmap, err := ui.DecodeBitmapScaled(data, 480)
	if err != nil {
		return nil
	}
	return bitmap
}
