package layout

import (
	"fmt"
	"strings"
	"testing"
)

// paintedWith lays out a box with the declarations and returns what it paints.
// Its parent sets the properties that inherit.
func paintedWith(t *testing.T, tag, decls string) string {
	t.Helper()

	res := layoutHTML(t, `<html><body><section><`+tag+`>some words of text here<b>x</b></`+tag+`><i>after</i></section></body></html>`,
		sheet(t, `body { margin: 0; }
			section { position: relative; width: 300px; height: 200px; font-size: 20px; color: #123456;
				text-align: right; line-height: 40px; }
			b { display: block; width: 10px; height: 10px; } `+tag+` { `+decls+` }`))

	var out strings.Builder
	for _, op := range res.Ops {
		fmt.Fprintf(&out, "%d %.1f %.1f %.1f %.1f %.1f %s %.2f %.2f %.2f\n",
			op.Kind, op.X, op.Y, op.W, op.H, op.Size, op.Text, op.R, op.G, op.B)
	}

	return out.String()
}

// TestWideKeywordsLeavePropertyUnset: a property reset with a wide keyword is as
// if nothing had declared it, alone and over an earlier value.
func TestWideKeywordsLeavePropertyUnset(t *testing.T) {
	t.Parallel()

	const (
		abs  = "position: absolute; "
		all  = "unset initial revert"
		some = "unset revert" // initial differs: the parent sets the property
	)

	for _, tc := range []struct{ base, prop, value, keywords string }{
		{abs, "left", "20px", all},
		{abs + "right: 18px; ", "left", "20px", all},
		{abs, "right", "20px", all},
		{abs, "top", "20px", all},
		{abs + "bottom: 18px; ", "top", "20px", all},
		{abs, "bottom", "20px", all},
		{abs, "inset", "9px", all},
		{"", "background", "red", all},
		{"", "background-color", "red", all},
		{"", "border", "3px solid red", all},
		{"", "border-left", "3px solid red", all},
		{"border: solid; ", "border-width", "9px", all},
		{"border: 3px solid; ", "border-color", "red", all},
		{"", "color", "red", some},
		{"", "font-size", "9px", some},
		{"", "font-weight", "bold", some},
		{"", "line-height", "80px", some},
		{"", "text-align", "center", some},
		{"", "text-transform", "uppercase", all},
		{"", "letter-spacing", "9px", all},
		{"", "width", "50px", all},
		{"", "margin", "20px", all},
		{"", "padding", "20px", all},
		{"", "float", "left", all},
	} {
		t.Run(tc.base+tc.prop, func(t *testing.T) {
			t.Parallel()

			want := paintedWith(t, "div", tc.base)
			if paintedWith(t, "div", tc.base+tc.prop+": "+tc.value) == want {
				t.Fatalf("%s: %s changes nothing here", tc.prop, tc.value)
			}

			for keyword := range strings.FieldsSeq(tc.keywords) {
				reset := tc.prop + ": " + keyword
				if got := paintedWith(t, "div", tc.base+reset); got != want {
					t.Errorf("%s\ngot\n%swant\n%s", reset, got, want)
				}

				over := tc.prop + ": " + tc.value + "; " + reset
				if got := paintedWith(t, "div", tc.base+over); got != want {
					t.Errorf("%s\ngot\n%swant\n%s", over, got, want)
				}
			}
		})
	}
}

// TestWideKeywordsAndUserAgentRules: revert goes back to the user-agent value,
// and unset drops that too.
func TestWideKeywordsAndUserAgentRules(t *testing.T) {
	t.Parallel()

	plain := paintedWith(t, "p", "")

	if got := paintedWith(t, "p", "margin: 50px; margin: revert"); got != plain {
		t.Errorf("margin: revert\ngot\n%swant\n%s", got, plain)
	}

	flat := paintedWith(t, "p", "margin: 0")
	if flat == plain {
		t.Fatal("p has no margin of its own")
	}

	if got := paintedWith(t, "p", "margin: unset"); got != flat {
		t.Errorf("margin: unset\ngot\n%swant\n%s", got, flat)
	}

	// The user-agent rules give both sides of a list or figure at once.
	for _, side := range []string{"margin-left", "margin-top", "padding-left"} {
		for _, tag := range []string{"ul", "figure", "blockquote", "button"} {
			want := paintedWith(t, tag, side+": 0")
			if got := paintedWith(t, tag, side+": unset"); got != want {
				t.Errorf("%s %s: unset\ngot\n%swant\n%s", tag, side, got, want)
			}
		}
	}

	link := `<html><body><a href="/x">link</a></body></html>`
	color := func(css string) string {
		op := textOpWith(layoutHTML(t, link, sheet(t, `body { color: #ff0000; } `+css)), "link")

		return fmt.Sprintf("%.2f %.2f %.2f", op.R, op.G, op.B)
	}

	if got, want := color(`a { color: green; color: revert; }`), color(``); got != want {
		t.Errorf("a color: revert is %s, want %s", got, want)
	}

	if got, want := color(`a { color: unset; }`), "1.00 0.00 0.00"; got != want {
		t.Errorf("a color: unset is %s, want that of the parent, %s", got, want)
	}
}
