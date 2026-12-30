package layout

import "testing"

// TestShrinkToFitSkipsOutOfFlow: a box sized by its content does not make room
// for absolutely positioned descendants, such as the hidden label of an icon.
func TestShrinkToFitSkipsOutOfFlow(t *testing.T) {
	t.Parallel()

	const pt = 0.75 // points in a CSS pixel

	const icon = `<i></i><b>A label for screen readers</b>`

	for _, tc := range []struct {
		name, css, inner string
		want             float64
	}{
		{"absolute box", `.x { position: absolute; }`, icon, 20},
		{"absolute box, room taken off", `.x { position: absolute; left: -11px; }`, icon, 20},
		{"minimum width", `.x { position: absolute; min-width: 22px; }`, icon, 22},
		{"float", `.x { float: left; }`, icon, 20},
		{"inline-block", `.x { display: inline-block; }`, icon, 20},
		{"fixed label", `.x { float: left; } b { position: fixed; }`, icon, 20},
		{"nested", `.x { float: left; }`, `<span>` + icon + `</span>`, 20},
		{"label alone", `.x { float: left; }`, `<b>A label</b>`, 0},
		{"label in flow", `.x { float: left; } b { position: static; display: block; width: 50px; }`, icon, 50},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			res := layoutHTML(t, `<html><body><main><div class="x">`+tc.inner+`</div></main></body></html>`,
				sheet(t, `main { position: relative; width: 200px; } b { position: absolute; }
					i { display: inline-block; width: 20px; height: 20px; } `+tc.css))

			if got := findBox(t, res, "div").w / pt; !near(got, tc.want) {
				t.Errorf("%.2fpx wide, want %.0fpx", got, tc.want)
			}
		})
	}
}

// TestColumnSkipsOutOfFlow: neither does the column of a table.
func TestColumnSkipsOutOfFlow(t *testing.T) {
	t.Parallel()

	const pt = 0.75

	res := layoutHTML(t, `<html><body><table><tr><td><i></i><b>A label for screen readers</b></td></tr></table></body></html>`,
		sheet(t, `table { border-spacing: 0; } td { padding: 0; position: relative; } b { position: absolute; }
			i { display: inline-block; width: 20px; height: 20px; }`))

	if got := findBox(t, res, "td").w / pt; !near(got, 20) {
		t.Errorf("the column is %.2fpx wide, want 20px", got)
	}
}

// TestFlexItemSkipsOutOfFlow: nor does a flex item, whose menu hangs below it.
func TestFlexItemSkipsOutOfFlow(t *testing.T) {
	t.Parallel()

	const pt = 0.75

	res := layoutHTML(t, `<html><body><main><nav><i></i><div><p>A menu wider than its button</p></div></nav></main></body></html>`,
		sheet(t, `main { display: flex; } nav { position: relative; } div { position: absolute; top: 100%; width: max-content; }
			i { display: inline-block; width: 20px; height: 20px; }`))

	if got := findBox(t, res, "nav").w / pt; !near(got, 20) {
		t.Errorf("the item is %.2fpx wide, want 20px", got)
	}

	if got := findBox(t, res, "div").w / pt; got < 60 {
		t.Errorf("the menu is %.2fpx wide, want the width of its text", got)
	}
}
