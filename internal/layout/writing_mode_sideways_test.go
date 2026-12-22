package layout

import (
	"reflect"
	"testing"
)

func sidewaysDoc(mode, extra, body string) string {
	return `<html><body style="margin:0"><div id="v" style="writing-mode:` + mode +
		`;height:100pt;font-size:10pt;` + extra + `">` + body + `</div></body></html>`
}

func textOps(res *Result) []Op {
	var out []Op

	for _, op := range res.Ops {
		if op.Kind == OpText {
			out = append(out, op)
		}
	}

	return out
}

// sideways-rl lays out like vertical-rl and ignores text-orientation.
func TestSidewaysRLMatchesVerticalRL(t *testing.T) {
	t.Parallel()

	want := textOps(layoutHTML(t, sidewaysDoc("vertical-rl", "", verticalWords)))
	got := textOps(layoutHTML(t, sidewaysDoc("sideways-rl", "text-orientation:upright", verticalWords)))

	if len(got) != len(want) || len(got) < 3 {
		t.Fatalf("got %d runs, want %d", len(got), len(want))
	}

	for i, op := range got {
		have := []any{op.Text, op.X, op.Y, op.W, op.RotateDeg}
		if expect := []any{want[i].Text, want[i].X, want[i].Y, want[i].W, float32(-90)}; !reflect.DeepEqual(have, expect) {
			t.Fatalf("run %d = %v, want %v", i, have, expect)
		}
	}
}

// sideways-lr reads bottom to top, its columns advance left to right and the
// glyph tops point left.
func TestSidewaysLRReadsBottomToTop(t *testing.T) {
	t.Parallel()

	res := layoutHTML(t, sidewaysDoc("sideways-lr", "", verticalWords))
	box := boxByID(t, res, "v")
	runs := textOps(res)

	if len(runs) < 3 {
		t.Fatalf("got %d columns, want at least 3", len(runs))
	}

	for i, op := range runs {
		if op.RotateDeg != 90 {
			t.Fatalf("%q RotateDeg = %v, want 90", op.Text, op.RotateDeg)
		}

		// The run starts at Y and reads upward for W.
		if op.Y > box.y+box.height+0.01 || op.Y-op.W < box.y-0.01 || box.y+box.height-op.Y > op.Size {
			t.Fatalf("%q spans %.2f..%.2f, box %.2f..%.2f", op.Text, op.Y-op.W, op.Y, box.y, box.y+box.height)
		}

		// Ascenders are left of the baseline, descenders right of it.
		if op.X-op.Size*0.7 < box.x-0.01 || op.X+op.Size*0.2 > box.x+box.w+0.01 {
			t.Fatalf("%q baseline x %.2f leaves box %.2f..%.2f", op.Text, op.X, box.x, box.x+box.w)
		}

		if i > 0 && op.X <= runs[i-1].X {
			t.Fatalf("column %d does not advance to the right", i)
		}
	}
}

// Underlines sit under the baseline, which is to its right, along the run.
func TestSidewaysLRDecorationAndLink(t *testing.T) {
	t.Parallel()

	res := layoutHTML(t, sidewaysDoc("sideways-lr", "", `<a href="https://example.test/" style="text-decoration:underline">under</a>`))
	run := textOps(res)[0]

	var line, link bool

	for _, op := range res.Ops {
		switch op.Kind {
		case OpLine:
			line = true

			if op.X <= run.X || op.W != 0 || !near(op.Y, run.Y-run.W) || !near(op.H, run.W) {
				t.Fatalf("underline x=%.2f y=%.2f h=%.2f, run x=%.2f y=%.2f w=%.2f", op.X, op.Y, op.H, run.X, run.Y, run.W)
			}
		case OpLinkURI:
			link = true

			if op.X >= run.X || op.X+op.W <= run.X || !near(op.Y, run.Y-run.W) || !near(op.H, run.W) {
				t.Fatalf("link rect %+v does not cover the run", op)
			}
		default:
		}
	}

	if !line || !link {
		t.Fatalf("underline %v, link %v", line, link)
	}
}

// Logical edges: sideways-rl maps like vertical-rl; sideways-lr starts its
// block axis at the left and its inline axis at the bottom.
func TestSidewaysLogicalEdges(t *testing.T) {
	t.Parallel()

	const decls = "padding-inline-start:4pt;padding-block-start:2pt;margin-inline-start:6pt;" +
		"border-inline-start:3pt solid red"

	for mode, want := range map[string][4]string{
		// padding-inline-start, padding-block-start, margin-inline-start, border-inline-start
		"sideways-rl":               {"top", "right", "top", "top"},
		"sideways-lr":               {"bottom", "left", "bottom", "bottom"},
		"sideways-lr;direction:rtl": {"top", "left", "top", "top"},
	} {
		res := layoutHTML(t, `<html><body style="margin:0;padding:1pt"><div id="v" style="writing-mode:`+mode+";"+decls+
			`">x</div></body></html>`)
		style := boxByID(t, res, "v").style
		edge := func(top, right, bottom, left float64) string {
			switch {
			case top > 0:
				return "top"
			case right > 0:
				return "right"
			case bottom > 0:
				return "bottom"
			case left > 0:
				return "left"
			}

			return ""
		}
		borders := style.borders()
		got := [4]string{
			"", "",
			edge(style.MarginTop, style.MarginRight, style.MarginBottom, style.MarginLeft),
			edge(borders.BorderTop.Width, borders.BorderRight.Width, borders.BorderBottom.Width, borders.BorderLeft.Width),
		}

		for _, side := range []struct {
			name  string
			value float64
		}{
			{"top", style.PaddingTop}, {"right", style.PaddingRight},
			{"bottom", style.PaddingBottom}, {"left", style.PaddingLeft},
		} {
			switch {
			case near(side.value, 4):
				got[0] = side.name
			case near(side.value, 2):
				got[1] = side.name
			}
		}

		if got != want {
			t.Errorf("%s: edges = %v, want %v", mode, got, want)
		}
	}
}
