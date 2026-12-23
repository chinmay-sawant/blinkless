package layout_test

import (
	"math"
	"strings"
	"testing"

	"github.com/chinmay-sawant/blinkless/css"
	"github.com/chinmay-sawant/blinkless/html"
	"github.com/chinmay-sawant/blinkless/layout"
)

// An Arabic word takes the width of its joined glyphs, even when a fallback
// face draws it, so no gap opens between words.
func TestArabicWordWidthMatchesDrawnGlyphs(t *testing.T) {
	t.Parallel()

	doc, err := html.Parse([]byte(`<body style="font:28px 'Liberation Sans'"><p dir=rtl>سلام مرحبا بكم</p>`))
	if err != nil {
		t.Fatal(err)
	}

	styled, err := css.Apply(t.Context(), doc, css.Options{WidthPx: 540, HeightPx: 500})
	if err != nil {
		t.Fatal(err)
	}

	display, err := layout.DisplayListOptions(t.Context(), styled, layout.Options{})
	if err != nil {
		t.Fatal(err)
	}

	words := 0

	for _, op := range display.Ops {
		if op.Kind != layout.DisplayOpText || strings.TrimSpace(op.Text) == "" {
			continue
		}

		words++
		drawn := 0.0

		for _, r := range op.ShapedText() {
			drawn += op.Font.AdvanceInPoints(r, op.Size)
		}

		if math.Abs(drawn-op.W) > 0.5 {
			t.Errorf("%q takes %.2fpt but draws %.2fpt", op.Text, op.W, drawn)
		}
	}

	if words != 3 {
		t.Fatalf("laid out %d words, want 3", words)
	}
}
