package layout_test

import (
	"fmt"
	"strings"
	"testing"
)

// TestFlexTextTakesNoBoxStyleFromContainer checks that bare text in a flex
// container paints like the same text in an element without declarations.
// CSS wraps the text in an anonymous item that only inherits. It used to start
// as a copy of the container, so the container's shadow, gradient or outline
// was painted a second time around the text and its opacity applied twice.
func TestFlexTextTakesNoBoxStyleFromContainer(t *testing.T) {
	t.Parallel()

	for _, style := range []string{
		"color: rgb(255,0,0); font-weight: bold; letter-spacing: 1px",
		"box-shadow: 0 0 0 3px red",
		"background: linear-gradient(red, blue)",
		"outline: 2px solid red",
		"opacity: .5",
		"filter: blur(2px)",
		"backdrop-filter: blur(3px)",
		"clip-path: inset(2px)",
		"mask-image: linear-gradient(red, transparent)",
		"mix-blend-mode: multiply",
		"isolation: isolate",
		"border: 2px solid red; border-image: linear-gradient(red, blue) 1",
		"content-visibility: hidden",
		"align-self: center",
		"padding: 5px; margin: 5px; border: 1px solid red; min-width: 60px",
		"zoom: 1.5; line-height: 1.5",
	} {
		for _, display := range []string{"flex", "inline-flex"} {
			style := "display: " + display + "; " + style
			text := flexItemPaint(t, style, "Text")
			element := flexItemPaint(t, style, "<span>Text</span>")

			if text != element {
				t.Errorf("%s\nbare text:\n%selement:\n%s", style, text, element)
			}
		}
	}
}

func flexItemPaint(t *testing.T, style, content string) string {
	t.Helper()

	display := displayOf(t, `<!DOCTYPE html><style>body { margin: 0 }
#a { width: 80px; height: 40px; `+style+` }</style><div id=a>`+content+`</div>`)

	var out strings.Builder

	for _, index := range display.Order {
		op := &display.Ops[index]
		fmt.Fprintf(&out, "  kind %d %q at %.2f,%.2f size %.2fx%.2f color %.2f,%.2f,%.2f opacity %.3f\n",
			op.Kind, op.Text, op.X, op.Y, op.W, op.H, op.R, op.G, op.B, op.Opacity())
	}

	return out.String()
}
