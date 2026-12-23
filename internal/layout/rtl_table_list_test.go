package layout

import "testing"

func TestRTLTableMirrorsColumns(t *testing.T) {
	const cells = `><tr><td id="a">A</td><td id="b" style="width:200px">B</td><td id="c" rowspan="2">C</td></tr>` +
		`<tr><td id="d" colspan="2">D</td></tr></table>`
	for name, open := range map[string]string{
		"attribute": `<table dir="rtl"`,
		"css":       `<table style="direction:rtl"`,
		"inherited": `<div dir="rtl"><table`,
	} {
		res := layoutHTML(t, open+cells)
		a, b, c, d := boxByID(t, res, "a"), boxByID(t, res, "b"), boxByID(t, res, "c"), boxByID(t, res, "d")

		if !(c.x < b.x && b.x < a.x) {
			t.Errorf("%s: column order c=%.1f b=%.1f a=%.1f, want c, b, a", name, c.x, b.x, a.x)
		}

		if !near(d.x, b.x) || !near(d.x+d.w, a.x+a.w) {
			t.Errorf("%s: colspan d=[%.1f %.1f], want the span of b and a [%.1f %.1f]",
				name, d.x, d.x+d.w, b.x, a.x+a.w)
		}
	}
}

func TestRTLListIndentsFromTheRight(t *testing.T) {
	for _, tc := range []struct {
		name, html  string
		left, right float64
	}{
		{"ol", `<ol dir="rtl" id="l"><li>one</li></ol>`, 0, 30},
		{"ul css", `<ul style="direction:rtl" id="l"><li>one</li></ul>`, 0, 30},
		{"author reset", `<ul dir="rtl" id="l" style="padding:0"><li>one</li></ul>`, 0, 0},
		{"author left", `<ul dir="rtl" id="l" style="padding-left:8px"><li>one</li></ul>`, 6, 30},
		{"ltr logical", `<ul id="l" style="padding-inline-start:0"><li>one</li></ul>`, 0, 0},
		{"ltr", `<ul id="l"><li>one</li></ul>`, 30, 0},
	} {
		box := boxByID(t, layoutHTML(t, tc.html), "l")
		if !near(box.style.PaddingLeft, tc.left) || !near(box.style.PaddingRight, tc.right) {
			t.Errorf("%s: padding L %.1f R %.1f, want %.1f/%.1f",
				tc.name, box.style.PaddingLeft, box.style.PaddingRight, tc.left, tc.right)
		}
	}
}

// The indent for an inside marker or text-indent is on the start side, so a
// right-to-left first line ends short of the right edge.
func TestRTLFirstLineIndentIsOnTheRight(t *testing.T) {
	for name, src := range map[string]string{
		"inside marker": `<ul dir="rtl" style="padding:0;list-style-position:inside"><li>x</li></ul>`,
		"text-indent":   `<div dir="rtl" style="text-indent:40px">x</div>`,
	} {
		res := layoutHTML(t, src)

		var text, bare float64

		for _, op := range res.Ops {
			if op.Kind == OpText && op.Text == "x" {
				text = op.X + op.W
			}
		}

		for _, op := range layoutHTML(t, `<div dir="rtl">x</div>`).Ops {
			if op.Kind == OpText && op.Text == "x" {
				bare = op.X + op.W
			}
		}

		if text <= 0 || bare-text < 5 {
			t.Errorf("%s: text ends at %.1f, flush text at %.1f, want it inset from the right", name, text, bare)
		}
	}
}
