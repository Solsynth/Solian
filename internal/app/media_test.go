package app

import (
	"encoding/base64"
	"testing"

	"src.solsynth.dev/islandui/iuf/ui"
)

// Solian's CDN serves WebP; the app registers its decoder so ui.DecodeBitmap,
// DecodeBitmapScaled and netimage can read those pictures.
func TestWebPDecoderRegistered(t *testing.T) {
	data, err := base64.StdEncoding.DecodeString("UklGRiQAAABXRUJQVlA4IBgAAAAwAQCdASoBAAEAAwA0JaQAA3AA/vuUAAA=")
	if err != nil {
		t.Fatal(err)
	}
	b, err := ui.DecodeBitmapScaled(data, 8)
	if err != nil {
		t.Fatalf("decoding WebP: %v", err)
	}
	if w, h := b.Size(); w != 1 || h != 1 {
		t.Errorf("WebP size = %d×%d, want 1×1", w, h)
	}
}
