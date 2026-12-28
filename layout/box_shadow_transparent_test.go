package layout_test

import (
	"strings"
	"testing"

	"github.com/chinmay-sawant/blinkless/layout"
)

// TestTransparentBoxShadowPaintsNothing checks that a shadow whose color has
// zero alpha adds no paint. An op alpha of zero means "not set", so such a
// layer used to come out as solid black.
func TestTransparentBoxShadowPaintsNothing(t *testing.T) {
	t.Parallel()

	const page = `<!DOCTYPE html><style>body{margin:0}
#a{width:50px;height:20px;background:rgb(0,128,0);box-shadow:%}</style><div id=a></div>`

	for _, shadow := range []string{
		"0 0 5px transparent",
		"0 0 #0000",
		"0 0 0 3px rgba(0,0,0,0)",
		"inset 0 0 5px transparent",
		"inset 0 0 0 3px #0000",
	} {
		if got := visibleRects(t, shadowPage(page, shadow)); got != 1 {
			t.Errorf("box-shadow: %s paints %d rects, want only the background", shadow, got)
		}
	}
}

// TestTransparentLayerKeepsVisibleOnes checks that a transparent layer does
// not take the visible layers of the same list with it.
func TestTransparentLayerKeepsVisibleOnes(t *testing.T) {
	t.Parallel()

	const page = `<!DOCTYPE html><style>body{margin:0}
#a{width:50px;height:20px;background:rgb(0,128,0);box-shadow:%}</style><div id=a></div>`

	if got := visibleRects(t, shadowPage(page, "0 0 #0000, 0 0 0 3px rgb(255,0,0)")); got != 2 {
		t.Errorf("mixed list paints %d rects, want the background and one shadow", got)
	}
}

func shadowPage(page, shadow string) string {
	return strings.Replace(page, "%", shadow, 1)
}

// visibleRects counts the operations that put ink on the page.
func visibleRects(t *testing.T, source string) int {
	t.Helper()

	display := displayOf(t, source)
	count := 0

	for _, index := range display.Order {
		switch display.Ops[index].Kind {
		case layout.DisplayOpUnknown, layout.DisplayOpNoop:
		default:
			count++
		}
	}

	return count
}
