package layout

import "testing"

// TestButtonBoxSizing: the width and height of a button include its padding and
// border, which is the user-agent default of every kind of button.
func TestButtonBoxSizing(t *testing.T) {
	t.Parallel()

	const pt = 0.75 // points in a CSS pixel

	for _, tc := range []struct {
		name, html, tag, css string
		w, h                 float64
	}{
		{"submit", `<input type="submit" value="Go">`, "input", ``, 100, 30},
		{"button input", `<input type="button" value="Go">`, "input", ``, 100, 30},
		{"reset", `<input type="reset" value="Go">`, "input", ``, 100, 30},
		{"button", `<button>Go</button>`, "button", ``, 100, 30},
		{"no border", `<input type="submit" value="Go">`, "input", `border: none;`, 100, 30},
		{"content-box", `<button>Go</button>`, "button", `box-sizing: content-box; padding: 5px; border: 1px solid;`, 112, 42},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			res := layoutHTML(t, `<html><body><div>`+tc.html+`</div></body></html>`,
				sheet(t, tc.tag+` { width: 100px; height: 30px; `+tc.css+` }`))

			if b := findBox(t, res, tc.tag); !near(b.w, tc.w*pt) || !near(b.height, tc.h*pt) {
				t.Errorf("%.1f by %.1f px, want %.0f by %.0f", b.w/pt, b.height/pt, tc.w, tc.h)
			}
		})
	}
}
