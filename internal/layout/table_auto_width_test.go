package layout

import (
	"math"
	"testing"
)

func TestDistributeColumnExtraFollowsContent(t *testing.T) {
	t.Parallel()

	cols := []float64{90, 10}
	distributeColumnExtra(cols, 500, 100, len(cols))

	if math.Abs(cols[0]-450) > 0.01 || math.Abs(cols[1]-50) > 0.01 {
		t.Errorf("columns = %v, want [450 50]", cols)
	}

	empty := []float64{0, 0}
	distributeColumnExtra(empty, 100, 0, len(empty))

	if empty[0] != 50 || empty[1] != 50 {
		t.Errorf("empty columns = %v, want [50 50]", empty)
	}
}

func TestShareCellSideBorders(t *testing.T) {
	t.Parallel()

	style := &ResolvedStyle{}
	edges := colEdges{grid: collapsedGrid{nRows: 1, nCols: 2, vEdges: make([]collapsedEdge, 3)}}

	for i := range edges.grid.vEdges {
		edges.grid.vEdges[i] = collapsedEdge{has: true, side: border{Width: 8, Style: "solid"}}
	}

	eng := &engine{}
	cell := &box{style: style, span: 1, rowSpan: 1, contentW: 20, contentMin: 20}
	eng.shareCellSideBorders(cell, edges)

	want := eng.scalePt(8)
	if math.Abs(cell.contentW-20-want) > 0.01 || math.Abs(cell.borderExtraX-want) > 0.01 {
		t.Errorf("contentW = %g extra = %g, want one edge width %g", cell.contentW, cell.borderExtraX, want)
	}
}
