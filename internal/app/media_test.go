package app

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"math"
	"strings"
	"testing"
)

func gradientImage(w, h int, alpha bool) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			r := uint8(x * 255 / max(1, w-1))
			g := uint8(y * 255 / max(1, h-1))
			b := uint8((x + y) % 256)
			a := uint8(255)
			if alpha && x < w/2 {
				a = 128
			}
			img.SetNRGBA(x, y, color.NRGBA{R: r, G: g, B: b, A: a})
		}
	}
	return img
}

func TestAnalyzeMediaImage(t *testing.T) {
	img := gradientImage(320, 200, false)
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 95}); err != nil {
		t.Fatal(err)
	}
	src := buf.Bytes()
	analysis := analyzeMedia("image/jpeg", "", src)
	if analysis == nil {
		t.Fatal("analyzeMedia returned nil")
	}
	if analysis.Width != 320 || analysis.Height != 200 {
		t.Errorf("dims = %dx%d, want 320x200", analysis.Width, analysis.Height)
	}
	// 4×3 blurhash: 1 size flag + 1 maxAC + 3 DC + 11 AC pairs.
	if len(analysis.Blurhash) != 27 {
		t.Errorf("blurhash %q has length %d, want 27", analysis.Blurhash, len(analysis.Blurhash))
	}
	for _, r := range analysis.Blurhash {
		if !strings.ContainsRune(base83Chars, r) {
			t.Errorf("blurhash has non-base83 rune %q", r)
		}
	}
	payload := analysis.analysisPayload()
	if payload["width"] != 320 || payload["height"] != 200 || payload["blurhash"] != analysis.Blurhash {
		t.Errorf("analysis payload = %+v", payload)
	}
	if len(analysis.Compression) == 0 || len(analysis.Compression) >= len(src) {
		t.Errorf("compression = %d bytes, source %d; want a smaller derivative", len(analysis.Compression), len(src))
	}
	if analysis.CompressionMime != "image/jpeg" {
		t.Errorf("compression mime = %q", analysis.CompressionMime)
	}
	var dec image.Image
	var err error
	if dec, err = jpeg.Decode(bytes.NewReader(analysis.Compression)); err != nil {
		t.Fatalf("compression derivative is not JPEG: %v", err)
	}
	if dec.Bounds().Dx() != 320 || dec.Bounds().Dy() != 200 {
		t.Errorf("compressed dims = %v", dec.Bounds())
	}
	// The blurhash of a black and a white picture differ in their DC header.
	black := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	white := gradientImage(16, 16, false)
	for i := range white.Pix {
		white.Pix[i] = 255
	}
	if encodeBlurhash(black, 4, 3) == encodeBlurhash(white, 4, 3) {
		t.Error("black and white blurhashes are equal")
	}
	if encodeBlurhash(black, 4, 3) == "" {
		t.Error("empty blurhash for black image")
	}
}

func TestAnalyzeMediaSkipsNonImagesAndKeepsAlpha(t *testing.T) {
	if got := analyzeMedia("text/plain", "", []byte("hello")); got != nil {
		t.Errorf("non-image analyzed: %+v", got)
	}
	if got := analyzeMedia("image/png", "", []byte("not a png")); got != nil {
		t.Errorf("invalid image analyzed: %+v", got)
	}
	// Pictures with transparency keep the source: no JPEG derivative.
	img := gradientImage(64, 64, true)
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	if got := compressImage(img, buf.Bytes()); got != nil {
		t.Errorf("transparent picture compressed to %d bytes", len(got))
	}
	if hasAlpha(gradientImage(64, 64, false)) {
		t.Error("opaque gradient reported alpha")
	}
	// Large pictures are scaled to 1920 px before the derivative is encoded.
	big := gradientImage(2400, 1200, false)
	var bigBuf bytes.Buffer
	if err := jpeg.Encode(&bigBuf, big, &jpeg.Options{Quality: 100}); err != nil {
		t.Fatal(err)
	}
	scaled := compressImage(big, bigBuf.Bytes())
	if len(scaled) == 0 {
		t.Fatal("large picture produced no derivative")
	}
	dec, err := jpeg.Decode(bytes.NewReader(scaled))
	if err != nil {
		t.Fatal(err)
	}
	if dec.Bounds().Dx() != 1920 || dec.Bounds().Dy() != 960 {
		t.Errorf("scaled dims = %v, want 1920x960", dec.Bounds())
	}
}

func TestEncodeBlurhashDeterministic(t *testing.T) {
	img := gradientImage(64, 48, false)
	a := encodeBlurhash(img, 4, 3)
	b := encodeBlurhash(img, 4, 3)
	if a != b {
		t.Errorf("blurhash not deterministic: %q vs %q", a, b)
	}
	// A flat colour has no AC energy: maxAC digit is 0.
	var flat bytes.Buffer
	_ = flat
	solid := image.NewNRGBA(image.Rect(0, 0, 8, 8))
	for i := range solid.Pix {
		solid.Pix[i] = 200
	}
	hash := encodeBlurhash(solid, 4, 3)
	if len(hash) != 27 {
		t.Fatalf("solid blurhash length = %d", len(hash))
	}
	if hash[1] != '0' {
		t.Errorf("solid maxAC digit = %q, want 0", hash[1])
	}
	// Sanity on sRGB round trips.
	for _, v := range []float32{0, 0.05, 0.25, 0.5, 0.8, 1} {
		if got := linearToSrgb(float32(math.Max(0, math.Abs(float64(float32(srgbToLinear(float64(v)))))))); math.Abs(float64(got)-float64(v)) > 0.002 {
			t.Errorf("sRGB round trip %v → %v", v, got)
		}
	}
}
