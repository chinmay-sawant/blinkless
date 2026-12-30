package layout

import (
	"testing"

	"github.com/chinmay-sawant/blinkless/internal/css"
	"github.com/chinmay-sawant/blinkless/internal/html"
)

func backgroundTestStyle(t *testing.T, sheetText, body, element string) *ResolvedStyle {
	t.Helper()

	root, err := html.Parse(`<html><body>` + body + `</body></html>`)
	if err != nil {
		t.Fatal(err)
	}

	styles := resolveStyles(root, []*css.Stylesheet{sheet(t, sheetText)}, "screen", testViewport, 800)

	return styles[findElementByName(root, element)]
}

// TestBackgroundShorthandResetsColor checks that a background shorthand without
// a color sets background-color back to transparent, and that it does so with
// the shorthand's own place in the cascade.
func TestBackgroundShorthandResetsColor(t *testing.T) {
	t.Parallel()

	red := [4]float64{1, 0, 0, 1}
	none := [4]float64{}

	cases := []struct {
		name, sheet string
		want        [4]float64
	}{
		{"none", "div { background-color: red } div { background: none }", none},
		{"position only", "div { background-color: red } div { background: 0 0 }", none},
		{"image only", "div { background-color: red } div { background: linear-gradient(blue, blue) }", none},
		{"same rule", "div { background-color: red; background: none }", none},
		{"over a shorthand", "div { background: red } div { background: none }", none},
		{"color after", "div { background: none; background-color: red }", red},
		{"weaker shorthand", "div.a { background-color: red } div { background: none }", red},
		{"important color", "div { background-color: red !important } div { background: none }", red},
		{"invalid shorthand", "div { background-color: red } div { background: 12 bogus }", red},
		{"unitless number", "div { background-color: red } div { background: 12 }", red},
	}

	for _, testCase := range cases {
		style := backgroundTestStyle(t, testCase.sheet, `<div class="a">x</div>`, "div")
		if style.BGColor != testCase.want {
			t.Errorf("%s: background color %v, want %v", testCase.name, style.BGColor, testCase.want)
		}
	}
}

// TestBackgroundShorthandResetsLayers checks the other longhands.
func TestBackgroundShorthandResetsLayers(t *testing.T) {
	t.Parallel()

	const image = "background-image: linear-gradient(blue, blue); "

	style := backgroundTestStyle(t, "div { "+image+"background: red }", `<div>x</div>`, "div")
	if got := style.background().BackgroundImage; got != "" {
		t.Errorf("background: red keeps the image %q", got)
	}

	style = backgroundTestStyle(t, `div { background-size: cover; background-position: 5px 6px;
		background-repeat: no-repeat; background: linear-gradient(blue, blue) }`, `<div>x</div>`, "div")
	fresh := backgroundTestStyle(t, "div { background: linear-gradient(blue, blue) }", `<div>x</div>`, "div")

	if *style.background() != *fresh.background() {
		t.Errorf("earlier longhands survive the shorthand:\n got %+v\nwant %+v", *style.background(), *fresh.background())
	}
}

// TestBackgroundNoneClearsButtonFace checks the common reset on a control,
// whose gray face is a user-agent background-color.
func TestBackgroundNoneClearsButtonFace(t *testing.T) {
	t.Parallel()

	for _, scheme := range []string{"light", "dark"} {
		style := backgroundTestStyle(t, "html { color-scheme: "+scheme+" } button { background: none }",
			`<button>x</button>`, "button")
		if style.BGColor != ([4]float64{}) {
			t.Errorf("%s button face %v, want transparent", scheme, style.BGColor)
		}
	}
}
