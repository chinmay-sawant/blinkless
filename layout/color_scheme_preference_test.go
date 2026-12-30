package layout_test

import (
	"testing"

	"github.com/chinmay-sawant/blinkless/layout"
)

// TestColorSchemeFollowsPreference checks that a page supporting both schemes
// gets the one its media queries are told about. A page styles its dark theme
// in (prefers-color-scheme: dark), which is false here, so a dark canvas put
// light text and a dark page under styles written for a light one.
func TestColorSchemeFollowsPreference(t *testing.T) {
	t.Parallel()

	for scheme, wantDark := range map[string]bool{
		"light dark": false,
		"dark light": false,
		"light":      false,
		"normal":     false,
		"dark":       true,
		"only dark":  true,
	} {
		display := displayOf(t, `<!DOCTYPE html><style>:root { color-scheme: `+scheme+` }</style><p>Text</p>`)

		for index := range display.Ops {
			op := &display.Ops[index]
			if op.Kind != layout.DisplayOpUnknown && op.Text == "Text" && (op.R > 0.5) != wantDark {
				t.Errorf("color-scheme: %s paints text rgb(%.2f,%.2f,%.2f), want dark scheme %v", scheme, op.R, op.G, op.B, wantDark)
			}

			if op.IsCanvasBackground() != wantDark && op.Kind == layout.DisplayOpFillRect {
				t.Errorf("color-scheme: %s paints a canvas fill, want dark scheme %v", scheme, wantDark)
			}
		}
	}
}
