package layout_test

import (
	"testing"

	"github.com/chinmay-sawant/blinkless/layout"
)

// emphasisDisplaySignature returns the Y of every op, which moves when the
// emphasis marks move above or below the text.
func emphasisDisplaySignature(display *layout.Display) []float64 {
	ys := make([]float64, 0, len(display.Ops))

	for i := range display.Ops {
		ys = append(ys, display.Ops[i].Y)
	}

	return ys
}

// TestTextEmphasisPositionAcceptsSideKeyword: text-emphasis-position is
// [ over | under ] && [ right | left ]?, so "under left" and "left under" are
// valid and place the marks below the text like "under" does, while an invalid
// value changes nothing.
func TestTextEmphasisPositionAcceptsSideKeyword(t *testing.T) {
	t.Parallel()

	page := func(pos string) *layout.Display {
		return displayOf(t, `<html><body><p style="margin:0;font-size:12pt;text-emphasis-style:dot;text-emphasis-position:`+pos+`">hello</p></body></html>`)
	}

	sameY := func(a, b *layout.Display) bool {
		ya, yb := emphasisDisplaySignature(a), emphasisDisplaySignature(b)
		if len(ya) != len(yb) {
			return false
		}

		for i := range ya {
			if ya[i] != yb[i] {
				return false
			}
		}

		return true
	}

	under := page("under")

	for _, pos := range []string{"under left", "left under", "under right", "right under"} {
		if !sameY(under, page(pos)) {
			t.Errorf("%q does not place the marks like under", pos)
		}
	}

	if sameY(under, page("over")) {
		t.Fatal("under and over place the marks identically, the probe proves nothing")
	}

	for _, pos := range []string{"left right", "under over", "under under", "left", "over left right"} {
		if !sameY(page("over"), page(pos)) {
			t.Errorf("invalid %q changed the marks, want the default over", pos)
		}
	}
}
