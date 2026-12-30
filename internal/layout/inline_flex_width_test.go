package layout

import "testing"

// TestInlineFlexWidth: an inline-flex box is as wide as its items and the gaps
// between them.
func TestInlineFlexWidth(t *testing.T) {
	t.Parallel()

	const pt = 0.75 // points in a CSS pixel

	const two = `<i></i><i></i>`

	for _, tc := range []struct {
		name, css, inner string
		want             float64
	}{
		{"gap", `b { gap: 6px; }`, two, 46},
		{"white space between items", ``, "\n  <i></i>\n  <i></i>\n", 40},
		{"generated item", `b { gap: 6px; } b::after { content: ""; display: inline-block; width: 12px; height: 12px; }`, two, 64},
		{"padding and border", `b { gap: 6px; padding: 0 11px; border: 1px solid; }`, two, 70},
		{"block items", `b { gap: 6px; } i { display: block; }`, two, 46},
		{"specified width", `b { gap: 6px; width: 100px; }`, two, 100},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			res := layoutHTML(t, `<html><body><div><b>`+tc.inner+`</b></div></body></html>`,
				sheet(t, `b { display: inline-flex; } i { display: inline-block; width: 20px; height: 20px; } `+tc.css))

			if got := findBox(t, res, "b").w / pt; !near(got, tc.want) {
				t.Errorf("%.2fpx wide, want %.0fpx", got, tc.want)
			}

			// No item gives way.
			if got := findBox(t, res, "i").w / pt; !near(got, 20) {
				t.Errorf("the first item is %.2fpx wide, want 20px", got)
			}
		})
	}
}

// TestInlineFlexChromeInFloat: the padding of an inline-flex box is part of the
// width of the float around it.
func TestInlineFlexChromeInFloat(t *testing.T) {
	t.Parallel()

	res := layoutHTML(t, `<html><body><div><b><i></i></b></div></body></html>`,
		sheet(t, `div { float: left; } b { display: inline-flex; padding: 0 10px; } i { display: inline-block; width: 20px; height: 20px; }`))

	if got := findBox(t, res, "div").w / 0.75; !near(got, 40) {
		t.Errorf("%.2fpx wide, want 40px", got)
	}
}
