package layout

import (
	"math"
	"testing"
)

// TestBorderRightStyleDoubleEmitsTwoParallelLines pins the shared double
// border painter on a single side: a 6pt double right border is two 2pt
// strokes with a 2pt gap, while the other three 2pt solid sides stay single.
func TestBorderRightStyleDoubleEmitsTwoParallelLines(t *testing.T) {
	t.Parallel()

	res := layoutHTML(t, `<html style="margin:0"><body style="margin:0">`+
		`<div id="item" style="width:100pt;height:40pt;border:2pt solid #1f4b99;`+
		`border-right-width:6pt;border-right-style:double"></div>`+
		`</body></html>`)

	item := boxByID(t, res, "item")
	rightEdge := item.x + item.w

	var rightLines []Op
	for _, op := range res.Ops[item.opStart : item.opEnd+1] {
		if op.Kind != OpLine || op.W != 0 || op.H <= 0 {
			continue
		}

		if op.X > rightEdge-8 && op.X <= rightEdge {
			rightLines = append(rightLines, op)
		}
	}

	if len(rightLines) != 2 {
		t.Fatalf("double right border lines = %d, want 2: %+v", len(rightLines), rightLines)
	}

	for _, line := range rightLines {
		if !near(line.Width, 2) {
			t.Errorf("double right border line width = %g, want 2", line.Width)
		}
	}

	if !near(math.Abs(rightLines[0].X-rightLines[1].X), 4) {
		t.Errorf("double right border line centers = %g and %g, want 4pt apart",
			rightLines[0].X, rightLines[1].X)
	}

	for _, side := range []string{"top", "bottom", "left"} {
		if count := countBorderSideLines(res.Ops[item.opStart:item.opEnd+1], item, side); count != 1 {
			t.Errorf("%s solid side lines = %d, want 1", side, count)
		}
	}
}

// TestBorderTopStyleDoubleEmitsTwoParallelLines pins horizontal double edges.
func TestBorderTopStyleDoubleEmitsTwoParallelLines(t *testing.T) {
	t.Parallel()

	res := layoutHTML(t, `<html style="margin:0"><body style="margin:0">`+
		`<div id="item" style="width:100pt;height:40pt;border:2pt solid #1f4b99;`+
		`border-top-width:6pt;border-top-style:double"></div>`+
		`</body></html>`)

	item := boxByID(t, res, "item")

	var topLines []Op
	for _, op := range res.Ops[item.opStart : item.opEnd+1] {
		if op.Kind == OpLine && op.H == 0 && op.W > 0 && op.Y >= item.y && op.Y < item.y+6 {
			topLines = append(topLines, op)
		}
	}

	if len(topLines) != 2 {
		t.Fatalf("double top border lines = %d, want 2: %+v", len(topLines), topLines)
	}

	for _, line := range topLines {
		if !near(line.Width, 2) {
			t.Errorf("double top border line width = %g, want 2", line.Width)
		}
	}

	if !near(math.Abs(topLines[0].Y-topLines[1].Y), 4) {
		t.Errorf("double top border line centers = %g and %g, want 4pt apart",
			topLines[0].Y, topLines[1].Y)
	}
}

// TestBorderShorthandDoubleStylesAllSides pins double through the border
// shorthand and border-style shorthand.
func TestBorderShorthandDoubleStylesAllSides(t *testing.T) {
	t.Parallel()

	for _, decl := range []string{
		"border:6pt double #1f4b99",
		"border-width:6pt;border-style:double;border-color:#1f4b99",
	} {
		res := layoutHTML(t, `<html style="margin:0"><body style="margin:0">`+
			`<div id="item" style="width:100pt;height:40pt;`+decl+`"></div>`+
			`</body></html>`)

		item := boxByID(t, res, "item")
		lines := 0
		for _, op := range res.Ops[item.opStart : item.opEnd+1] {
			if op.Kind != OpLine {
				continue
			}

			lines++
			if !near(op.Width, 2) {
				t.Errorf("%s: line width = %g, want 2", decl, op.Width)
			}
		}

		if lines != 8 {
			t.Errorf("%s: line ops = %d, want 8 (two per edge)", decl, lines)
		}
	}
}

// countBorderSideLines counts single-op line strokes matching one side.
func countBorderSideLines(ops []Op, item *box, side string) int {
	count := 0
	for _, op := range ops {
		if op.Kind != OpLine {
			continue
		}

		switch side {
		case "top":
			if op.H == 0 && op.W > 0 && op.Y >= item.y && op.Y < item.y+2 {
				count++
			}
		case "bottom":
			if op.H == 0 && op.W > 0 && op.Y > item.y+item.height-2 && op.Y <= item.y+item.height {
				count++
			}
		case "left":
			if op.W == 0 && op.H > 0 && op.X >= item.x && op.X < item.x+2 {
				count++
			}
		}
	}

	return count
}
