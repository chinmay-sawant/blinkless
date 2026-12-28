package layout

import (
	"testing"

	"github.com/chinmay-sawant/blinkless/internal/css"
	"github.com/chinmay-sawant/blinkless/internal/html"
)

// TestNegativePadding checks both ways a padding can come out negative: a math
// function clamps to zero, and a plain negative length is not a padding value,
// so the earlier declaration stays.
func TestNegativePadding(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name  string
		style string
		want  float64 // left padding in points
	}{
		{"calc side", "padding-left: calc(10px - 50px)", 0},
		{"calc shorthand", "padding: calc(10px - 50px)", 0},
		{"calc logical side", "padding-inline-start: calc(10px - 50px)", 0},
		{"calc logical pair", "padding-inline: calc(10px - 50px)", 0},
		{"calc wins over earlier", "padding-left: 40px; padding-left: calc(10px - 50px)", 0},
		{"positive calc", "padding-left: calc(50px - 10px)", 30},
		{"plain negative side", "padding-left: 40px; padding-left: -5px", 30},
		{"plain negative shorthand", "padding: 40px; padding: 0 -5px", 30},
		{"plain negative logical", "padding-inline-start: 40px; padding-inline-start: -5px", 30},
	}

	for _, testCase := range cases {
		root, err := html.Parse(`<html><body><div>x</div></body></html>`)
		if err != nil {
			t.Fatal(err)
		}

		sheets := []*css.Stylesheet{sheet(t, "div { "+testCase.style+" }")}
		styles := resolveStyles(root, sheets, "print", testViewport, 800)

		if got := styles[findElementByName(root, "div")].PaddingLeft; got != testCase.want {
			t.Errorf("%s: left padding %.2fpt, want %.2fpt", testCase.name, got, testCase.want)
		}
	}
}

// TestNegativeMarginStays checks that the padding rule leaves margins alone.
func TestNegativeMarginStays(t *testing.T) {
	t.Parallel()

	root, err := html.Parse(`<html><body><div>x</div></body></html>`)
	if err != nil {
		t.Fatal(err)
	}

	sheets := []*css.Stylesheet{sheet(t, "div { margin-left: calc(10px - 50px); margin-top: -4px }")}
	div := resolveStyles(root, sheets, "print", testViewport, 800)[findElementByName(root, "div")]

	if div.MarginLeft != -30 || div.MarginTop != -3 {
		t.Errorf("margins %.2fpt %.2fpt, want -30pt -3pt", div.MarginLeft, div.MarginTop)
	}
}
