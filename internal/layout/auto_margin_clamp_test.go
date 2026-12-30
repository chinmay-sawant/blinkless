package layout

import "testing"

// TestAutoMarginsCenterClampedWidth covers CSS 2.1 section 10.4: a box that
// max-width keeps narrower than its container has room for its auto margins,
// as one with that width set does. The viewport is 500pt wide.
func TestAutoMarginsCenterClampedWidth(t *testing.T) {
	t.Parallel()

	const reset = `html, body { margin: 0; } `

	tests := []struct {
		name, css    string
		wantX, wantW float64
	}{
		{"both", `div { max-width: 200pt; margin: auto; }`, 150, 200},
		{"zero auto", `div { max-width: 200pt; margin: 0 auto; }`, 150, 200},
		{"percentage", `div { max-width: 50%; margin: 0 auto; }`, 125, 250},
		{"left", `div { max-width: 200pt; margin-left: auto; margin-right: 10pt; }`, 290, 200},
		{"right", `div { max-width: 200pt; margin-right: auto; margin-left: 10pt; }`, 10, 200},
		{"content box", `div { max-width: 200pt; padding: 0 20pt; margin: auto; }`, 130, 240},
		{"border box", `div { box-sizing: border-box; max-width: 200pt; padding: 0 20pt; margin: auto; }`, 150, 200},
		{"room left over is none", `div { max-width: 600pt; margin: auto; }`, 0, 500},
		{"no auto margin", `div { max-width: 200pt; }`, 0, 200},
		{"rtl", `body { direction: rtl; } div { max-width: 200pt; margin-right: auto; }`, 0, 200},
		{"rtl both", `body { direction: rtl; } div { max-width: 200pt; margin: auto; }`, 150, 200},
		{"flex container", `div { display: flex; max-width: 200pt; margin: auto; }`, 150, 200},
		{"grid container", `div { display: grid; max-width: 200pt; margin: auto; }`, 150, 200},
		{"flow-root", `div { display: flow-root; max-width: 200pt; margin: auto; }`, 150, 200},
		{"list item", `div { display: list-item; max-width: 200pt; margin: auto; }`, 150, 200},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			box := findBox(t, layoutHTML(t, `<html><body><div>x</div></body></html>`, sheet(t, reset+tc.css)), "div")
			if !near(box.x, tc.wantX) || !near(box.w, tc.wantW) {
				t.Errorf("box at x %.2f, width %.2f, want %.2f, %.2f", box.x, box.w, tc.wantX, tc.wantW)
			}
		})
	}
}

// TestAutoMarginsClampedBody has the page's column, the most common case.
func TestAutoMarginsClampedBody(t *testing.T) {
	t.Parallel()

	res := layoutHTML(t, `<html><body><p>x</p></body></html>`, sheet(t, `body { max-width: 300pt; margin: auto; }`))
	if box := findBox(t, res, "body"); !near(box.x, 100) || !near(box.w, 300) {
		t.Errorf("body at x %.2f, width %.2f, want 100, 300", box.x, box.w)
	}

	if box := findBox(t, res, "p"); !near(box.x, 100) || !near(box.w, 300) {
		t.Errorf("paragraph at x %.2f, width %.2f, want 100, 300", box.x, box.w)
	}
}

// TestAutoMarginsClampedItem checks that an item of a flex or grid container
// is moved once: those containers place their items' auto margins themselves.
func TestAutoMarginsClampedItem(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct{ name, css string }{
		{"column", `section { display: flex; flex-direction: column; }`},
		{"grid", `section { display: grid; }`},
		{"nested block", ``},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			res := layoutHTML(t, `<html><body><section><div>x</div></section></body></html>`,
				sheet(t, `html, body { margin: 0; } div { width: 100%; max-width: 200pt; margin: 0 auto; } `+tc.css))
			auto := layoutHTML(t, `<html><body><section><div><p>x</p></div></section></body></html>`,
				sheet(t, `html, body, p { margin: 0; } div { max-width: 200pt; margin: 0 auto; } p { width: 200pt; } `+tc.css))

			for _, r := range []*Result{res, auto} {
				if box := findBox(t, r, "div"); !near(box.x, 150) || !near(box.w, 200) {
					t.Errorf("box at x %.2f, width %.2f, want 150, 200", box.x, box.w)
				}
			}
		})
	}
}
