package layout

import (
	"strings"

	"github.com/chinmay-sawant/blinkless/internal/html"
)

// measuresAsGrid reports whether a box sized by its content takes the sum of
// its columns. Subgrids and masonry keep the plain measure: their columns come
// from elsewhere or have no order yet.
func measuresAsGrid(style *ResolvedStyle) bool {
	if style.Display != displayGrid && style.Display != displayInlineGrid {
		return false
	}

	grid := style.grid()

	return !isMasonryTrackList(grid.GridTemplateRows) && !isMasonryTrackList(grid.GridTemplateColumns)
}

// gridIntrinsicWidth returns the min-content and max-content border-box widths
// of a grid container: its columns, each as wide as its content asks, and the
// gaps between them. ok is false when the columns depend on a width that is not
// known yet.
func (e *engine) gridIntrinsicWidth(node *html.Node, style *ResolvedStyle) (minW, maxW float64, ok bool) {
	raw := style.grid().GridTemplateColumns
	if lower := strings.ToLower(raw); strings.Contains(lower, "auto-fit") || strings.Contains(lower, "auto-fill") {
		return 0, 0, false
	}

	areas := parseGridTemplateAreas(style.grid().GridTemplateAreas)
	kids := e.gridItemsInFlow(node)
	defs := gridColumnDefs(raw, areas.cols)
	defs = expandGridColumnDefsForExplicitPlacement(defs, kids, areas, e, style.grid().GridAutoColumns)
	defs = expandGridColumnDefsForColumnFlow(defs, style, areas, len(kids))
	columnMajor, dense := gridAutoFlowMode(style.grid().GridAutoFlow)

	nCols := max(len(defs), 1)
	placed := placeGridItems(
		e, kids, areas, newGridOccupation(nCols), nCols, columnMajor, dense,
		len(parseGridTrackDefs(style.grid().GridTemplateRows)),
	)
	if e.err != nil {
		return 0, 0, false
	}

	mins, maxs := gridIntrinsicColumns(e, defs, measureTrackIntrinsicsPlaced(e, placed, nCols, true))
	_, gap := e.styleGaps(style)
	e.widenSpannedColumns(placed, mins, maxs, gap)

	chrome := style.horizontalChrome(e) + gap*float64(nCols-1)

	return sumColWidths(mins) + chrome, sumColWidths(maxs) + chrome, true
}

// measureGrid adds a nested grid to the measure as one unit, on a line of its
// own unless it is an inline-grid.
func (m *cellMeasure) measureGrid(node *html.Node, style *ResolvedStyle, ownLine bool) {
	if ownLine {
		m.flushLine()
	}

	margins := m.engine.scalePt(style.MarginLeft) + m.engine.scalePt(style.MarginRight)
	minW, maxW := m.engine.measureCellMinMax(node, style)
	m.noteWord(minW + margins)
	m.lineW += maxW + margins
	m.lineHasInk = m.lineHasInk || maxW > 0
	m.lineOnlyNowrap = false

	if ownLine {
		m.flushLine()
	}
}

// gridItemsInFlow returns the children that take part in the grid's columns.
func (e *engine) gridItemsInFlow(node *html.Node) []*html.Node {
	kids := collectGridKids(e, node)
	inFlow := kids[:0]

	for _, kid := range kids {
		if !isOutOfFlowNode(kid, e.stylePtr(kid)) {
			inFlow = append(inFlow, kid)
		}
	}

	return inFlow
}

// gridIntrinsicColumns sizes each column for a container of no definite width.
// Percentages count as auto there, and fr columns keep their ratio while each
// holds its content (CSS Grid L1 §11.7.1).
func gridIntrinsicColumns(eng *engine, defs []gridTrackDef, content []trackIntrinsic) (mins, maxs []float64) {
	mins = make([]float64, len(defs))
	maxs = make([]float64, len(defs))
	perFr := 0.0

	for i, def := range defs {
		mins[i] = gridIntrinsicSide(eng, def.min, content[i], content[i].minContent)
		maxs[i] = max(mins[i], gridIntrinsicSide(eng, def.max, content[i], content[i].maxContent))

		if def.max.kind == trackFr {
			perFr = max(perFr, max(content[i].maxContent, mins[i])/max(1, def.max.val))
		}
	}

	for i, def := range defs {
		if def.max.kind == trackFr {
			maxs[i] = max(mins[i], perFr*def.max.val)
		}
	}

	return mins, maxs
}

// gridIntrinsicSide resolves one side of a column, auto being what an automatic
// or percentage size comes to.
func gridIntrinsicSide(eng *engine, size gridTrackSize, content trackIntrinsic, auto float64) float64 {
	if size.kind == trackAuto || (size.kind == trackFixed && size.val < 0) {
		return auto
	}

	if size.kind == trackFr {
		return 0
	}

	return resolveTrackSide(size, -1, false, eng, content, false)
}

// widenSpannedColumns makes room for the items that lie across several columns,
// in the last of them: the total is what matters here.
func (e *engine) widenSpannedColumns(placed []gridCell, mins, maxs []float64, gap float64) {
	// A percentage width counts as auto here, as in measureTrackIntrinsicsPlaced.
	wasIndefinite := e.imgCBIndefinite
	e.imgCBIndefinite = true

	defer func() { e.imgCBIndefinite = wasIndefinite }()

	for _, cell := range placed {
		last := cell.col + cell.colSpan - 1
		if cell.n == nil || cell.colSpan < 2 || cell.col < 0 || last >= len(mins) {
			continue
		}

		itemMin, itemMax := e.trackKidContribution(cell.n, true)
		gaps := gap * float64(cell.colSpan-1)
		mins[last] += max(0, itemMin-gaps-sumColWidths(mins[cell.col:last+1]))
		maxs[last] += max(0, itemMax-gaps-sumColWidths(maxs[cell.col:last+1]))
	}
}
