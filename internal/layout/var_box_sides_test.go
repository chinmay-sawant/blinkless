package layout

import "testing"

// TestVarBoxSides: a var() in a box shorthand can stand for several sides.
func TestVarBoxSides(t *testing.T) {
	t.Parallel()

	const pt = 0.75 // points in a CSS pixel

	for _, tc := range []struct {
		name, css                string
		top, right, bottom, left float64
	}{
		{"one value", `--p: 8px; padding: var(--p);`, 8, 8, 8, 8},
		{"two values", `--p: 8px 11px; padding: var(--p);`, 8, 11, 8, 11},
		{"four values", `--p: 1px 2px 3px 4px; padding: var(--p);`, 1, 2, 3, 4},
		{"beside another value", `--p: 8px 11px; padding: var(--p) 3px;`, 8, 11, 3, 11},
		{"fallback", `padding: var(--none, 8px 11px);`, 8, 11, 8, 11},
		{"a side set later wins", `--p: 8px 11px; padding: var(--p); padding-left: 2px;`, 8, 11, 8, 2},
		{"a side set earlier loses", `--p: 8px 11px; padding-left: 2px; padding: var(--p);`, 8, 11, 8, 11},
		{"border widths", `--p: 8px 11px; border-style: solid; border-width: var(--p);`, 8, 11, 8, 11},
		{"border styles", `--s: solid none; border-width: 5px; border-style: var(--s);`, 5, 0, 5, 0},
		{"undefined", `padding: var(--none);`, 0, 0, 0, 0},
		{"too many values", `--p: 1px 2px 3px 4px 5px; padding: var(--p);`, 0, 0, 0, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			res := layoutHTML(t, `<html><body><div><p></p></div></body></html>`,
				sheet(t, `body, p { margin: 0; } p { height: 10px; } div { width: 100px; `+tc.css+` }`))

			outer, inner := findBox(t, res, "div"), findBox(t, res, "p")
			got := [4]float64{
				(inner.y - outer.y) / pt,
				(outer.x + outer.w - inner.x - inner.w) / pt,
				(outer.y + outer.height - inner.y - inner.height) / pt,
				(inner.x - outer.x) / pt,
			}

			for idx, want := range [4]float64{tc.top, tc.right, tc.bottom, tc.left} {
				if !near(got[idx], want) {
					t.Fatalf("content is %.1f px from the edges, want %.0f %.0f %.0f %.0f",
						got, tc.top, tc.right, tc.bottom, tc.left)
				}
			}
		})
	}
}

// TestVarBoxSidesPosition: the same for margin and inset, and over the padding
// a button has by default.
func TestVarBoxSidesPosition(t *testing.T) {
	t.Parallel()

	const pt = 0.75

	res := layoutHTML(t, `<html><body><div></div><p></p><button><i></i></button></body></html>`,
		sheet(t, `body { margin: 0; --m: 8px 11px; }
			div { margin: var(--m); width: 10px; height: 10px; }
			p { position: absolute; margin: 0; inset: var(--m); }
			button { display: flex; border: 0; padding: var(--m); }
			i { display: block; width: 10px; height: 10px; }`))

	for tag, want := range map[string][2]float64{"div": {11, 8}, "p": {11, 8}, "button": {0, 26}, "i": {11, 34}} {
		if box := findBox(t, res, tag); !near(box.x/pt, want[0]) || !near(box.y/pt, want[1]) {
			t.Errorf("<%s> at %.1f,%.1f px, want %.0f,%.0f", tag, box.x/pt, box.y/pt, want[0], want[1])
		}
	}
}
