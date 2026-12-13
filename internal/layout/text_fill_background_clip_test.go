package layout

import (
	"strings"
	"testing"
)

// background-clip:text paints the element's gradient background through its
// glyphs: the text run carries the gradient as its fill and the box paints no
// background image behind it.
func TestBackgroundClipTextFillsGlyphsWithGradient(t *testing.T) {
	t.Parallel()

	res := layoutHTML(t, `<html><body style="margin:0"><div style="font-size:20px;color:transparent;`+
		`background:linear-gradient(90deg,#1f4b99,#e4572e);-webkit-background-clip:text;background-clip:text">`+
		`Gradient</div></body></html>`)

	found := false

	for _, op := range opsOfKind(res, OpText) {
		if op.Text == "" {
			continue
		}

		if _, ok := op.TextFillImage(); !ok {
			t.Fatalf("run %q has no gradient text fill under background-clip:text", op.Text)
		}

		found = true
	}

	if !found {
		t.Fatal("no text run found")
	}

	for _, op := range opsOfKind(res, OpImage) {
		if op.IsBackground {
			t.Fatalf("background-clip:text still painted a background image box %v", op)
		}
	}
}

// A plain gradient background keeps painting as a box and leaves the glyphs
// on their own color.
func TestBackgroundClipBorderBoxKeepsGradientBox(t *testing.T) {
	t.Parallel()

	res := layoutHTML(t, `<html><body style="margin:0"><div style="font-size:20px;`+
		`background:linear-gradient(90deg,#1f4b99,#e4572e)">Gradient</div></body></html>`)

	for _, op := range opsOfKind(res, OpText) {
		if _, ok := op.TextFillImage(); ok {
			t.Fatalf("run %q got a text fill without background-clip:text", op.Text)
		}
	}
}

// background-position-inline and -block take the logical start and end
// keywords; with horizontal left-to-right text they are left/right and
// top/bottom.
func TestBackgroundPositionLogicalKeywords(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct{ css, wantX, wantY string }{
		{"background-position-inline:end", "right", ""},
		{"background-position-inline:start", "left", ""},
		{"background-position-block:end", "", "bottom"},
		{"background-position-block:start", "", "top"},
	} {
		var style ResolvedStyle

		prop, value, _ := strings.Cut(tc.css, ":")
		if !applyColorBackgroundProps(&style, prop, value) {
			t.Fatalf("%s not handled", prop)
		}

		if got := style.background().BackgroundPosX; got != tc.wantX {
			t.Errorf("%s: BackgroundPosX = %q, want %q", tc.css, got, tc.wantX)
		}

		if got := style.background().BackgroundPosY; got != tc.wantY {
			t.Errorf("%s: BackgroundPosY = %q, want %q", tc.css, got, tc.wantY)
		}
	}
}
