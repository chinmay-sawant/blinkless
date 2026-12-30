package layout

import (
	"testing"

	"github.com/chinmay-sawant/blinkless/internal/css"
)

// TestViewportUnitsInEveryLength checks the units on properties that dropped
// them or measured vh against the viewport's width. The viewport is 500pt by
// 800pt.
func TestViewportUnitsInEveryLength(t *testing.T) {
	t.Parallel()

	tests := []struct {
		decl string
		used func(*ResolvedStyle) float64
		want float64
	}{
		{"padding: 25vh 2em 2em", func(s *ResolvedStyle) float64 { return s.PaddingTop }, 200},
		{"padding-left: 10vw", func(s *ResolvedStyle) float64 { return s.PaddingLeft }, 50},
		{"padding-block: 10vh", func(s *ResolvedStyle) float64 { return s.PaddingBottom }, 80},
		{"margin: -10vh 0 0 10vw", func(s *ResolvedStyle) float64 { return s.MarginTop }, -80},
		{"margin: -10vh 0 0 10vw", func(s *ResolvedStyle) float64 { return s.MarginLeft }, 50},
		{"margin-top: calc(10vh + 10pt)", func(s *ResolvedStyle) float64 { return s.MarginTop }, 90},
		{"margin-top: 10vmin", func(s *ResolvedStyle) float64 { return s.MarginTop }, 50},
		{"margin-top: 10DVMAX", func(s *ResolvedStyle) float64 { return s.MarginTop }, 80},
		{"font-size: 5vw", func(s *ResolvedStyle) float64 { return s.FontSize }, 25},
		{"font-size: calc(10pt + 5vh)", func(s *ResolvedStyle) float64 { return s.FontSize }, 50},
		{"line-height: 10vh", func(s *ResolvedStyle) float64 { return s.LineHeight }, 80},
		{"width: 50vh", func(s *ResolvedStyle) float64 { return s.Width }, 400},
		{"width: 50svw", func(s *ResolvedStyle) float64 { return s.Width }, 250},
		{"height: 20vw", func(s *ResolvedStyle) float64 { return s.Height }, 100},
		{"--gap: 10vh; padding-top: var(--gap)", func(s *ResolvedStyle) float64 { return s.PaddingTop }, 80},
		{"line-height: 30pt; line-height: 10vh", func(s *ResolvedStyle) float64 { return s.LineHeight }, 80},
	}

	for _, tc := range tests {
		t.Run(tc.decl, func(t *testing.T) {
			t.Parallel()

			root := mustParse(t, `<html><body><div>x</div></body></html>`)
			styles := resolveStyles(root, []*css.Stylesheet{sheet(t, `div { `+tc.decl+` }`)}, "print", testViewport, 800)

			if got := tc.used(styles[findElementByName(root, "div")]); !near(got, tc.want) {
				t.Fatalf("%s: got %.2fpt, want %.2f", tc.decl, got, tc.want)
			}
		})
	}
}

func TestViewportUnitsPlaceBoxes(t *testing.T) {
	t.Parallel()

	res := layoutHTML(t, `<html><body><div>x</div><p>x</p></body></html>`, sheet(t,
		`html, body { margin: 0; } p { margin: 0; position: absolute; top: 10vh; left: 10vw; }
		div { display: flex; position: relative; top: 5vh; }`))

	if box := findBox(t, res, "p"); !near(box.x, 50) || !near(box.y, 80) {
		t.Errorf("absolute box at %.2f, %.2f, want 50, 80", box.x, box.y)
	}

	if box := findBox(t, res, "div"); !near(box.y, 40) {
		t.Errorf("relative box at y %.2f, want 40", box.y)
	}
}

func TestViewportUnitsToPx(t *testing.T) {
	t.Parallel()

	tests := []struct{ in, want string }{
		{"10vw", "50px"},
		{"-.5vh +10VW", "-4px 50px"},
		{"calc(100vh - 2*1vw)", "calc(800px - 2*5px)"},
		{"1px solid var(--v)", "1px solid var(--v)"},
		{`"10vw" 10vw`, `"10vw" 50px`},
		{`"a\"10vw"`, `"a\"10vw"`},
		{"url(a/10vw.png) 1vw", "url(a/10vw.png) 5px"},
		{`url("a)10vw") 1vw`, `url("a)10vw") 5px`},
		{"url(10vw", "url(10vw"},
		{"a10vw h-10vw #10vw", "a10vw h-10vw #10vw"},
		{"10vwx 10v 1.2.3vw", "10vwx 10v 1.2.3vw"},
		{"visible", "visible"},
	}

	// 375pt by 600pt is 500px by 800px.
	for _, tc := range tests {
		if got, _ := viewportUnitsToPx(tc.in, 375, 600); got != tc.want {
			t.Errorf("%q became %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestSupportsViewportUnits(t *testing.T) {
	t.Parallel()

	for _, value := range []string{"10vh", "10dvh", "10svw", "10vmin", "calc(1px + 10lvh)"} {
		if !engineSupportsProperty("margin-top", value) {
			t.Errorf("margin-top: %s is not supported", value)
		}
	}
}
