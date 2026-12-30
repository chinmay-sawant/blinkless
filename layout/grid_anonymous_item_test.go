package layout_test

import (
	"strings"
	"testing"
)

// TestGridBareTextIsAnItem checks that bare text in a grid container paints like
// the same text in an element without declarations. It used to be skipped, which
// left nothing on screen and shrank an inline-grid to its padding.
func TestGridBareTextIsAnItem(t *testing.T) {
	t.Parallel()

	for _, style := range []string{
		"display: grid",
		"display: inline-grid; padding: 12px; background: red",
		"display: grid; grid-template-columns: auto auto; box-shadow: 0 0 0 3px red",
	} {
		text := flexItemPaint(t, style+"; width: auto; height: auto", "Text")
		element := flexItemPaint(t, style+"; width: auto; height: auto", "<span>Text</span>")

		if !strings.Contains(text, `"Text"`) || text != element {
			t.Errorf("%s\nbare text:\n%selement:\n%s", style, text, element)
		}
	}
}
