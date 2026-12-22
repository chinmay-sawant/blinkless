package layout_test

import (
	"slices"
	"testing"

	"github.com/chinmay-sawant/blinkless/css"
	"github.com/chinmay-sawant/blinkless/html"
	"github.com/chinmay-sawant/blinkless/layout"
)

// A var() inside the list-style shorthand keeps the image whatever keywords
// stand beside it.
func TestListStyleShorthandWithVarKeepsEveryPart(t *testing.T) {
	t.Parallel()

	values := []string{
		"var(--c) inside",
		"inside var(--c)",
		"square var(--c) inside",
		"var(--none, url(c.png)) inside",
		"var(--t) var(--c)",
	}

	for _, value := range values {
		page := `<style>:root { --c: url(c.png); --t: inside } #a { display: list-item; list-style: ` +
			value + ` }</style><div id="a">a</div>`

		if got := imageRequests(t, "", page, nil); !slices.Equal(got, []string{"c.png"}) {
			t.Errorf("list-style: %s: image callback got %q", value, got)
		}
	}
}

// The shorthand's position and type survive the var() too.
func TestListStyleShorthandWithVarKeepsTypeAndPosition(t *testing.T) {
	t.Parallel()

	textOps := func(value string) []layout.DisplayOp {
		doc, err := html.Parse([]byte(`<style>:root { --t: square; --p: inside } li { list-style: ` +
			value + ` }</style><ul><li>a</li></ul>`))
		if err != nil {
			t.Fatal(err)
		}

		styled, err := css.Apply(t.Context(), doc, css.Options{WidthPx: 200, HeightPx: 200})
		if err != nil {
			t.Fatal(err)
		}

		list, err := layout.DisplayList(t.Context(), styled)
		if err != nil {
			t.Fatal(err)
		}

		return list.Ops
	}

	for _, value := range []string{"var(--t) inside", "square var(--p)"} {
		if got, want := textOps(value), textOps("square inside"); !slices.EqualFunc(got, want,
			func(a, b layout.DisplayOp) bool { return a.X == b.X && a.Y == b.Y && a.Text == b.Text && a.W == b.W }) {
			t.Errorf("list-style: %s: ops %+v, want %+v", value, got, want)
		}
	}
}

// Inline boxes, generated or not, paint their background image.
func TestInlineBoxesPaintBackgroundImages(t *testing.T) {
	t.Parallel()

	sheets := []string{
		`#c::before { content: "x"; background-image: url(c.png) }`,
		`#c::after { content: "x"; background: url(c.png) }`,
		`#c::before { content: "x"; background-color: red; background-image: url(c.png) }`,
		`span { background-image: url(c.png) }`,
	}

	for _, sheet := range sheets {
		page := `<style>` + sheet + `</style><div id="c"><span>s</span> c</div>`
		if got := imageRequests(t, "", page, nil); !slices.Equal(got, []string{"c.png"}) {
			t.Errorf("%q: image callback got %q", sheet, got)
		}
	}
}
