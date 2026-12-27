package layout

import (
	"testing"

	pdf "github.com/chinmay-sawant/blinkless/internal/fonts"
)

// Indic text is measured as shaped, so conjuncts do not leave gaps.
func TestIndicShapedWidth(t *testing.T) {
	pdf.SetSystemFallback(true)
	t.Cleanup(func() { pdf.SetSystemFallback(false) })

	face := pdf.FindSystemGlyph('क', 400, false)
	if face == nil {
		t.Skip("no Devanagari system font")
	}

	const word = "क्ष"

	perRune := 0.0
	for _, r := range word {
		perRune += scaledAdvance(face, 12, r)
	}

	got, ok := pdf.ShapedAdvance(word, face, 12)
	if !ok || got <= 0 || got >= perRune {
		t.Fatalf("ShapedAdvance = %v, %v; want under the per-rune %v", got, ok, perRune)
	}
}
