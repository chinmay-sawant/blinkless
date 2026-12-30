package layout

import (
	"testing"

	"github.com/chinmay-sawant/blinkless/internal/css"
	"github.com/chinmay-sawant/blinkless/internal/html"
)

func layerTestStyle(t *testing.T, sheetText, body, element string) *ResolvedStyle {
	t.Helper()

	root, err := html.Parse(`<html><body>` + body + `</body></html>`)
	if err != nil {
		t.Fatal(err)
	}

	styles := resolveStyles(root, []*css.Stylesheet{sheet(t, sheetText)}, "screen", testViewport, 800)

	return styles[findElementByName(root, element)]
}

// TestLayeredRulesBeatUserAgentDefaults checks that origin comes before layers
// in the cascade: a reset inside @layer removes the browser defaults.
func TestLayeredRulesBeatUserAgentDefaults(t *testing.T) {
	t.Parallel()

	heading := layerTestStyle(t, `@layer base { h1 { margin: 0; font-size: 10px; font-weight: 400 } }`, `<h1>x</h1>`, "h1")
	if heading.MarginTop != 0 || heading.FontSize != 7.5 || heading.FontWeight != 400 {
		t.Errorf("h1 margin %.2fpt size %.2fpt weight %d, want 0pt 7.50pt 400",
			heading.MarginTop, heading.FontSize, heading.FontWeight)
	}

	list := layerTestStyle(t, `@layer base { ul { list-style: none; margin: 0 } }`, `<ul><li>x</li></ul>`, "ul")
	if list.content().ListStyleType != cssDisplayNone || list.MarginTop != 0 {
		t.Errorf("ul marker %q margin %.2fpt, want none 0pt", list.content().ListStyleType, list.MarginTop)
	}

	link := layerTestStyle(t, `@layer base { a { color: rgb(255,0,0); text-decoration: none } }`, `<a href="x">x</a>`, "a")
	if link.Color != ([3]float64{1, 0, 0}) || link.inlineText().TextDecoration == cssTextDecorationUnderline {
		t.Errorf("a color %v decoration %q, want red and none", link.Color, link.inlineText().TextDecoration)
	}

	// Presentational hints rank with the user-agent sheet here.
	table := layerTestStyle(t, `@layer base { table { width: 100px } }`, `<table width="400"><tr><td>x</td></tr></table>`, "table")
	if table.Width != 75 {
		t.Errorf("table width %.2fpt, want 75pt", table.Width)
	}
}

// TestLayerOrderStillHolds pins the ranking between author rules.
func TestLayerOrderStillHolds(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name, sheet string
		want        [3]float64
	}{
		{"unlayered wins", `h1 { color: rgb(255,0,0) } @layer a { h1.x { color: rgb(0,0,255) } }`, [3]float64{1, 0, 0}},
		{"later layer wins", `@layer a, b; @layer b { h1 { color: rgb(255,0,0) } } @layer a { h1 { color: rgb(0,0,255) } }`,
			[3]float64{1, 0, 0}},
		{"important wins", `@layer a { h1 { color: rgb(255,0,0) !important } } h1 { color: rgb(0,0,255) }`, [3]float64{1, 0, 0}},
	}

	for _, testCase := range cases {
		if got := layerTestStyle(t, testCase.sheet, `<h1 class="x">x</h1>`, "h1").Color; got != testCase.want {
			t.Errorf("%s: color %v, want %v", testCase.name, got, testCase.want)
		}
	}
}

// TestLayeredRevertKeepsUserAgentDefaults checks all: revert and revert-layer
// in a layer, which roll back to the user-agent value.
func TestLayeredRevertKeepsUserAgentDefaults(t *testing.T) {
	t.Parallel()

	for _, keyword := range []string{"revert", "revert-layer"} {
		style := layerTestStyle(t, `@layer base { h1 { all: `+keyword+` } }`, `<h1>x</h1>`, "h1")
		if style.FontSize != 24 || style.MarginTop == 0 {
			t.Errorf("all: %s gives size %.2fpt margin %.2fpt, want the h1 defaults", keyword, style.FontSize, style.MarginTop)
		}
	}

	style := layerTestStyle(t, `@layer base { h1 { font-size: 10px } } @layer top { h1 { all: revert-layer } }`, `<h1>x</h1>`, "h1")
	if style.FontSize != 7.5 {
		t.Errorf("revert-layer over a lower layer gives %.2fpt, want 7.50pt", style.FontSize)
	}
}
