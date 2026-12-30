package layout

import (
	"math"
	"strings"

	"github.com/chinmay-sawant/blinkless/internal/html"
)

// Grid auto-flow keywords (grid-auto-flow longhand values).
const (
	gridFlowColumnDense = "column dense"
	gridFlowDense       = "dense"
	gridFlowRowDense    = "row dense"
)

// buildGrid lays out a CSS grid Stage B/C subset: column/row tracks (incl.
// minmax/fr/auto/min-content/max-content lite), independent gaps, template
// areas + named grid-area, auto-flow row/column (sparse or dense), column/row
// spanning, and justify/align-items/self.
//
// display:subgrid copy-inherits the parent's template columns (and
// unspecified gaps). Tracks are re-resolved against the subgrid's own
// content box - not shared parent sizing.
// grid-template-rows: masonry packs items into the shortest column and
// keeps intrinsic heights (no shared row stretch).
func prepareGridTemplateStyles(sty *ResolvedStyle) bool {
	masonryRows := isMasonryTrackList(sty.grid().GridTemplateRows)
	masonryCols := isMasonryTrackList(sty.grid().GridTemplateColumns)

	if masonryCols {
		sty.editGrid().GridTemplateColumns = ""
	}

	if masonryRows {
		sty.editGrid().GridTemplateRows = ""
	}

	return masonryRows
}

func (e *engine) buildGrid(node *html.Node, sty *ResolvedStyle, availW, posX, posY float64) *box {
	// Grid template preparation only mutates the style for subgrid copy-inherit
	// or masonry keyword stripping. Copy only when needed so the shared cascade
	// record is never written and normal grids avoid cloning ResolvedStyle.
	masonryRows := isMasonryTrackList(sty.grid().GridTemplateRows)
	if sty.Display == displaySubgrid || masonryRows || isMasonryTrackList(sty.grid().GridTemplateColumns) {
		local := *sty
		sty = &local
		inheritSubgridFromParent(e, node, sty)
		masonryRows = prepareGridTemplateStyles(sty)
	}

	ml := e.scalePt(sty.MarginLeft)
	mr := e.scalePt(sty.MarginRight)
	boxW := resolveUsedWidth(sty, availW, e)
	if geom := sty.geometry(); (geom.MarginLeftAuto || geom.MarginRightAuto) && boxW < availW {
		switch {
		case geom.MarginLeftAuto && geom.MarginRightAuto:
			ml = (availW - boxW) / two
		case geom.MarginLeftAuto:
			ml = max(0, availW-boxW-mr)
		}
	}

	boxNode := e.allocBox(node, e.stylePtr(node), boxKindBlock, posX+ml, posY)
	boxNode.w = boxW
	contentX, contentW := e.contentBox(boxNode.x, boxNode.w, sty)

	contentStart := len(e.ops)
	curY := e.scalePt(sty.PaddingTop) + e.scalePt(sty.borders().BorderTop.Width)

	rowGap, columnGap := e.styleGaps(sty)

	areas := parseGridTemplateAreas(sty.grid().GridTemplateAreas)
	colDefs := gridColumnDefs(sty.grid().GridTemplateColumns, areas.cols)

	// Absolute and fixed children are not grid items: they are placed against
	// the container after it has a size, as in a flex container.
	// shortcut: their grid-column and grid-row lines do not narrow the
	// containing block to a grid area.
	kids, deferred, _ := e.partitionFlexOutOfFlow(collectGridKids(e, node))
	colDefs = expandGridColumnDefsForExplicitPlacement(colDefs, kids, areas, e, sty.grid().GridAutoColumns)
	colDefs = expandGridColumnDefsForColumnFlow(colDefs, sty, areas, len(kids))

	// Handle repeat(auto-fit/auto-fill, minmax(..., 1fr)) which parseGridTrackDefs collapses to auto.
	// Expand at layout time when contentW is known: n = floor((contentW+gap)/(min+gap)), min from minmax.
	if len(colDefs) == 1 && colDefs[0].min.kind == trackAuto && colDefs[0].max.kind == trackAuto {
		if autoDefs := parseAutoFitDefs(sty.grid().GridTemplateColumns, contentW, columnGap, e, len(kids)); len(autoDefs) > 0 {
			colDefs = autoDefs
		}
	}

	nCols := max(len(colDefs), 1)
	var placed []gridCell
	if !masonryRows {
		columnMajor, densePack := gridAutoFlowMode(sty.grid().GridAutoFlow)
		explicitRows := len(parseGridTrackDefs(sty.grid().GridTemplateRows))
		placed = placeGridItems(
			e, kids, areas, newGridOccupation(nCols), nCols, columnMajor, densePack, explicitRows,
		)
		if e.err != nil {
			return boxNode
		}
	}

	// Intrinsic measure for min-content / max-content / auto / fit-content column tracks.
	var colIntrinsics []trackIntrinsic
	if gridDefsNeedIntrinsics(colDefs) {
		if masonryRows {
			colIntrinsics = measureTrackIntrinsics(e, kids, len(colDefs), true)
		} else {
			colIntrinsics = measureTrackIntrinsicsPlaced(e, placed, len(colDefs), true)
			growSpannedColumns(e, placed, colDefs, colIntrinsics, contentW, columnGap)
		}
	}

	cols := resolveGridColumnSizes(colDefs, contentW, columnGap, e, colIntrinsics, sty.flex().JustifyContent)
	if len(cols) == 0 {
		cols = []float64{contentW}
	}

	contentH := resolveContentHeightForWidth(sty, e, contentW)

	if masonryRows {
		usedH := e.emitMasonryItems(boxNode, kids, cols, columnGap, rowGap, contentX, posY, curY)
		usedH = resolveGridUsedHeight(e, *sty, usedH, contentH)
		boxNode.height = usedH
		e.prependChrome(contentStart, boxNode, sty, boxNode.x, posY, boxNode.w, boxNode.height)
	} else {
		boxNode = e.layoutStandardGrid(
			boxNode, sty, placed, areas, cols, columnGap, rowGap, contentX, contentW, curY, posY, contentH, contentStart,
		)
	}

	if len(deferred) > 0 {
		flowBottom := boxNode.height - e.scalePt(sty.PaddingBottom)
		e.flushFlexDeferredOutOfFlow(boxNode, sty, nil, deferred, contentX, contentW, flowBottom, posY)
	}

	return boxNode
}

func (e *engine) layoutStandardGrid(
	boxNode *box, sty *ResolvedStyle, placed []gridCell, areas gridTemplateAreasMap,
	cols []float64, columnGap, rowGap, contentX, contentW, curY, posY, contentH float64,
	contentStart int,
) *box {
	// Default/normal align-content stretches auto rows to fill a definite
	// container height or min-height. Send those grids through the general
	// path so rows are stretched before item align-items/align-self offsets run.
	minContentH := e.gridMinContentHeight(sty)
	stretchH := contentH
	if stretchH < 0 && minContentH > 0 {
		stretchH = minContentH
	}

	rowStretch := stretchH >= 0 && !e.gridHeightFromOverride(boxNode.node, sty) &&
		gridAlignContentStretches(sty.flex().AlignContent)

	if !rowStretch && canBuildSingleColumnGrid(e, *sty, placed, cols) {
		return e.layoutSingleColumnGrid(
			boxNode, *sty, placed, cols, columnGap, contentX, contentW, curY, posY, contentH, contentStart,
		)
	}

	if !rowStretch && canBuildAutoRowGrid(e, *sty, placed, cols) {
		return e.layoutAutoRowGrid(
			boxNode, *sty, placed, cols, columnGap, rowGap, contentX, contentW,
			curY, posY, contentH, contentStart,
		)
	}

	numRows := gridRowCount(placed, areas)

	rowTemplate := strings.TrimSpace(sty.grid().GridTemplateRows)
	definiteRows := contentH >= 0 && rowTemplate != "" &&
		strings.ToLower(rowTemplate) != cssDisplayNone

	rows, numRows, lockRows := resolveGridRows(e, *sty, placed, numRows, contentH, rowGap, definiteRows)

	lockedRows := definiteRows || lockRows

	var pboxes []gridPlacedBox

	colXs := gridColLefts(contentX, cols, columnGap, contentW, sty.flex().JustifyContent)
	if lockedRows {
		// Locked tracks never consume preferred heights: row growth and span
		// distribution are both gated on unlocked rows, and emit sizes items
		// from the resolved tracks. Measuring here would rebuild every item
		// subtree once (then emit rebuilds it again); its only cross-pass
		// effect is advancing the run-local sticky/group ID counters, whose
		// absolute values nothing persists, so cells are placed directly and
		// each item is built once.
		pboxes = placeGridItemsLocked(e, placed, cols, colXs)
	} else {
		pboxes = measureGridPreferredHeights(
			e, placed, cols, colXs, rowGap, curY, posY, rows, lockedRows,
		)
	}

	if !lockedRows && rowStretch {
		stretchAutoGridRows(rows, rowGap, stretchH)
	}

	if e.noEmit {
		rowYs := gridRowTops(curY, rows, rowGap, contentH, sty.flex().AlignContent)
		boxNode.height = e.gridUsedHeightFromRows(sty, curY, rowYs, rows, numRows, contentH)

		return boxNode
	}

	rowYs := emitGridBoxes(e, sty, boxNode, pboxes, rows, rowGap, posY, curY, contentH)
	if rowYs != nil {
		e.paintGridGapRules(*sty, placed, contentX, contentW, cols, columnGap, rowYs, rows, posY)
	}

	usedH := e.gridUsedHeightFromRows(sty, curY, rowYs, rows, numRows, contentH)

	boxNode.height = usedH
	e.prependChrome(contentStart, boxNode, sty, boxNode.x, posY, boxNode.w, boxNode.height)

	return boxNode
}

// gridUsedHeightFromRows resolves the used height from the emitted row
// bottoms, keeping the locked-row fast path beside the measuring path.
// Split from layoutStandardGrid so the grid dispatch stays within the
// complexity budget.
func (e *engine) gridUsedHeightFromRows(
	sty *ResolvedStyle, curY float64, rowYs []float64, rows []float64, numRows int, contentH float64,
) float64 {
	usedH := curY
	if numRows > 0 && rowYs != nil {
		usedH = rowYs[numRows-1] + rows[numRows-1]
	}

	return resolveGridUsedHeight(e, *sty, usedH, contentH)
}

func inheritSubgridTracksAndGaps(sty, parentStyle *ResolvedStyle) {
	if strings.TrimSpace(sty.grid().GridTemplateColumns) == "" &&
		strings.TrimSpace(parentStyle.grid().GridTemplateColumns) != "" {
		sty.editGrid().GridTemplateColumns = parentStyle.grid().GridTemplateColumns
	}

	if sty.flex().RowGap == 0 && sty.flex().ColumnGap == 0 && sty.flex().Gap == 0 {
		sty.editFlex().RowGap = parentStyle.flex().RowGap
		sty.editFlex().ColumnGap = parentStyle.flex().ColumnGap
		sty.editFlex().Gap = parentStyle.flex().Gap
	}
}

func inheritSubgridFromParent(eng *engine, node *html.Node, sty *ResolvedStyle) {
	if eng == nil || node == nil || sty == nil || sty.Display != displaySubgrid {
		return
	}

	sty.Display = displayGrid

	if node.Parent == nil {
		return
	}

	parentStyle := eng.stylePtr(eng.boxParent(node))
	if parentStyle == nil || parentStyle == &zeroResolvedStyle {
		return
	}

	inheritSubgridTracksAndGaps(sty, parentStyle)
}

// gridColumnDefs expands the column track list, padding with flexible tracks
// when fewer defs than template-area columns are declared.
func gridColumnDefs(raw string, areaCols int) []gridTrackDef {
	colDefs := parseGridTrackDefs(raw)

	if len(colDefs) == 0 {
		n := areaCols
		if n < 1 {
			n = 1
		}

		colDefs = make([]gridTrackDef, n)
		for i := range colDefs {
			colDefs[i] = flexibleTrack()
		}

		return colDefs
	}

	if need := areaCols - len(colDefs); need > 0 {
		padded := make([]gridTrackDef, areaCols)
		copy(padded, colDefs)

		for i := len(colDefs); i < areaCols; i++ {
			padded[i] = flexibleTrack()
		}

		return padded
	}

	return colDefs
}

// expandGridColumnDefsForExplicitPlacement grows the explicit column defs when
// an item is explicitly placed beyond the template (implicit tracks lite).
// Implicit tracks use grid-auto-columns when specified (auto or 1fr lite),
// otherwise flexibleTrack() (1fr).
func expandGridColumnDefsForExplicitPlacement(
	colDefs []gridTrackDef, kids []*html.Node, areas gridTemplateAreasMap, eng *engine, autoCols string,
) []gridTrackDef {
	need := len(colDefs)
	if areas.cols > need {
		need = areas.cols
	}

	for _, kid := range kids {
		need = gridExplicitNeedForKid(need, kid, areas, eng, colDefs)
	}

	if need <= len(colDefs) {
		return colDefs
	}

	// Cap implicit expansion to avoid unbounded allocations from bogus line numbers.
	if need > maxImplicitGridTracks {
		need = maxImplicitGridTracks
	}

	padded := make([]gridTrackDef, need)
	copy(padded, colDefs)

	autoDef := gridAutoTrackDef(autoCols)
	for i := len(colDefs); i < need; i++ {
		padded[i] = autoDef
	}

	return padded
}

// expandGridColumnDefsForColumnFlow creates implicit columns for column-major
// grid-auto-flow when items overflow the explicit column template, sizing each
// implicit column with grid-auto-columns.
func expandGridColumnDefsForColumnFlow(
	colDefs []gridTrackDef, sty *ResolvedStyle, areas gridTemplateAreasMap, kidCount int,
) []gridTrackDef {
	columnMajor, _ := gridAutoFlowMode(sty.grid().GridAutoFlow)
	if !columnMajor || kidCount == 0 {
		return colDefs
	}

	explicitRows := len(parseGridTrackDefs(sty.grid().GridTemplateRows))
	rowBand := max(areas.rows, explicitRows)
	if rowBand < 1 {
		rowBand = 1
	}

	need := (kidCount + rowBand - 1) / rowBand
	if need > maxImplicitGridTracks {
		need = maxImplicitGridTracks
	}

	autoDef := gridAutoTrackDef(sty.grid().GridAutoColumns)
	noExplicitCols := strings.TrimSpace(sty.grid().GridTemplateColumns) == "" && areas.cols == 0
	if noExplicitCols {
		all := make([]gridTrackDef, need)
		for i := range all {
			all[i] = autoDef
		}

		return all
	}

	if need <= len(colDefs) {
		return colDefs
	}

	padded := make([]gridTrackDef, need)
	copy(padded, colDefs)
	for i := len(colDefs); i < need; i++ {
		padded[i] = autoDef
	}

	return padded
}

// gridExplicitNeedForKid grows the needed column count for one child's
// line-based placement. Named-area items are covered by areas.cols.
func gridExplicitNeedForKid(
	need int, kid *html.Node, areas gridTemplateAreasMap, eng *engine, colDefs []gridTrackDef,
) int {
	if kid.Type != html.ElementNode || eng == nil {
		return need
	}

	itemStyle := eng.stylePtr(kid)
	if itemStyle == nil {
		return need
	}

	// Named area already covered by areas.cols; only check line-based placement.
	if strings.TrimSpace(itemStyle.grid().GridArea) != "" {
		return need
	}

	// Handle grid-column: 1 / -1 where -1 means last line (nCols+1).
	// For implicit track expansion, -1 resolves to max(len(colDefs), areas.cols, need)+1.
	effEnd := resolveExplicitColumnEnd(itemStyle, colDefs, areas, need)

	return explicitNeedForLinePlacement(itemStyle, effEnd, need)
}

// resolveExplicitColumnEnd resolves a -1 column end to the current last line.
func resolveExplicitColumnEnd(
	itemStyle *ResolvedStyle, colDefs []gridTrackDef, areas gridTemplateAreasMap, need int,
) int {
	if itemStyle.grid().GridColumnEnd != -1 {
		return itemStyle.grid().GridColumnEnd
	}

	base := len(colDefs)
	if areas.cols > base {
		base = areas.cols
	}

	if need > base {
		base = need
	}

	return base + 1
}

// explicitNeedForLinePlacement returns the column count needed by one item's
// line-based start/end/span placement.
func explicitNeedForLinePlacement(itemStyle *ResolvedStyle, effEnd, need int) int {
	switch {
	case itemStyle.grid().GridColumnStart > 0:
		end := itemStyle.grid().GridColumnStart - 1 + itemStyle.grid().GridColumnSpan
		if effEnd > itemStyle.grid().GridColumnStart {
			end = effEnd - 1
		}

		if end < 1 {
			end = 1
		}

		if end > need {
			return end
		}

		return need
	case effEnd > 0:
		// e.g. grid-column-end: 5 without start -> need at least end-1 columns.
		if effEnd-1 > need {
			return effEnd - 1
		}

		return need
	default:
		// Bare span without start does not force extra explicit tracks; auto placement wraps.
		return need
	}
}

func parseAutoFitDefs(raw string, contentW, gap float64, eng *engine, kidCount int) []gridTrackDef {
	lower := strings.ToLower(strings.TrimSpace(raw))

	idx := strings.Index(lower, "repeat(")
	if idx < 0 {
		return nil
	}

	end := -1
	depth := 0

	for scanIdx := idx; scanIdx < len(raw); scanIdx++ {
		if raw[scanIdx] == '(' {
			depth++
		} else if raw[scanIdx] == ')' {
			depth--
			if depth == 0 {
				end = scanIdx

				break
			}
		}
	}

	if end < 0 {
		return nil
	}

	inner := raw[idx+len("repeat(") : end]
	parts := splitTopLevelComma(inner)

	if len(parts) != 2 {
		return nil
	}

	first := strings.TrimSpace(strings.ToLower(parts[0]))
	if first != "auto-fit" && first != "auto-fill" {
		return nil
	}

	trackStr := strings.TrimSpace(parts[1])
	def := parseOneTrackDef(trackStr)

	minW := 200.0

	switch {
	case def.min.kind == trackFixed && def.min.val >= 0:
		minW = eng.scalePt(def.min.val)
	case def.min.kind == trackFixed && def.min.val < 0:
		pct := -def.min.val
		minW = contentW * pct / 100.0
	}

	if minW <= 0 {
		minW = 200.0
	}

	cols := 1
	if contentW > 0 && minW+gap > 0 {
		cols = int((contentW + gap) / (minW + gap))
		if cols < 1 {
			cols = 1
		}

		if kidCount > 0 && cols > kidCount {
			cols = kidCount
		}

		if cols > 12 {
			cols = 12
		}
	}

	out := make([]gridTrackDef, cols)
	for i := range out {
		out[i] = def
	}

	return out
}

// collectGridKids returns the boxes that participate in grid layout: element
// children, and each run of bare text wrapped in an anonymous item, the same
// way a flex container collects them.
func collectGridKids(eng *engine, node *html.Node) []*html.Node {
	children := eng.flexChildren(node, eng.stylePtr(node))
	kids := make([]*html.Node, 0, len(children))

	for _, child := range children {
		if child.Type != html.ElementNode {
			continue
		}

		if eng.stylePtr(child).Display == cssDisplayNone {
			continue
		}

		kids = append(kids, child)
	}

	return kids
}

// gridPlacedBox is a measured grid item with its cell geometry.
type gridPlacedBox struct {
	gridCell
	b         *box
	cellW, cx float64
	prefH     float64
}

// gridColLefts returns each column's inline-axis start position, applying
// justify-content free-space offsets when columns do not fill contentW.
func gridColLefts(contentX float64, cols []float64, columnGap, contentW float64, justifyContent string) []float64 {
	colXs := make([]float64, len(cols))
	if len(cols) == 0 {
		return colXs
	}
	colXs[0] = contentX
	for c := 1; c < len(cols); c++ {
		colXs[c] = colXs[c-1] + cols[c-1] + columnGap
	}
	applyGridAlignContentOffsets(colXs, cols, columnGap, contentW, justifyContent)

	return colXs
}

// gridCellExtentAt returns the content width and x offset for one placed cell
// using precomputed column start positions (which include justify-content).
func gridCellExtentAt(cols, colXs []float64, page gridCell) (float64, float64) {
	curX := colXs[page.col]
	endCol := page.col + page.colSpan - 1
	contW := colXs[endCol] + cols[endCol] - curX

	return contW, curX
}

// placeGridItemsLocked positions grid items in already-resolved tracks without
// the preferred-height measure pass. Locked rows (a definite template or fixed
// auto rows) never grow from content, so measured heights are discarded and
// each item would be built twice for nothing. Cancellation polling mirrors the
// measure loop so a cancelled context aborts at the same item boundary; item
// boxes are still built once by the emit pass below.
func placeGridItemsLocked(
	eng *engine,
	placed []gridCell,
	cols, colXs []float64,
) []gridPlacedBox {
	pboxes := make([]gridPlacedBox, 0, len(placed))

	poll := newCtxPoll(eng.ctx)
	for _, page := range placed {
		if poll.poll() {
			eng.err = poll.err

			return nil
		}

		contW, curX := gridCellExtentAt(cols, colXs, page)
		pboxes = append(pboxes, gridPlacedBox{
			gridCell: page,
			b:        nil,
			cellW:    contW,
			cx:       curX,
			prefH:    0,
		})
	}

	return pboxes
}

// measureGridPreferredHeights measures items without emitting ops so auto
// row tracks can be sized before final placement.
func measureGridPreferredHeights(
	eng *engine,
	placed []gridCell,
	cols, colXs []float64,
	rowGap, curY, posY float64,
	rows []float64,
	definiteRows bool,
) []gridPlacedBox {
	pboxes := make([]gridPlacedBox, 0, len(placed))

	poll := newCtxPoll(eng.ctx)
	for _, page := range placed {
		if poll.poll() {
			eng.err = poll.err

			return nil
		}

		contW, curX := gridCellExtentAt(cols, colXs, page)
		margins := eng.gridItemMargins(eng.stylePtr(page.n))
		prefH := measureGridItemPrefH(eng, page.n, contW, curX, posY+curY) + margins.top + margins.bottom

		pboxes = append(pboxes, gridPlacedBox{
			gridCell: page,
			b:        nil,
			cellW:    contW,
			cx:       curX,
			prefH:    prefH,
		})

		if !definiteRows && page.rowSpan == 1 && prefH > rows[page.row] {
			rows[page.row] = prefH
		}
	}

	if !definiteRows {
		growSpanningGridRows(rows, pboxes, rowGap)
	}

	return pboxes
}

// growSpanningGridRows distributes extra height across the rows a spanning
// item occupies so its preferred height fits.
func growSpanningGridRows(rows []float64, pboxes []gridPlacedBox, rowGap float64) {
	for _, pbox := range pboxes {
		if pbox.rowSpan <= 1 {
			continue
		}

		sum := 0.0
		for r := range pbox.rowSpan {
			sum += rows[pbox.row+r]
			if r > 0 {
				sum += rowGap
			}
		}

		if pbox.prefH > sum {
			extra := (pbox.prefH - sum) / float64(pbox.rowSpan)
			for r := range pbox.rowSpan {
				rows[pbox.row+r] += extra
			}
		}
	}
}

// emitGridBoxes builds and positions each item, returning the row y-offsets.
// When the container height is definite, free block-axis space is distributed
// across the tracks per align-content before items are placed.
func emitGridBoxes(
	eng *engine,
	sty *ResolvedStyle,
	boxNode *box,
	pboxes []gridPlacedBox,
	rows []float64,
	rowGap, posY, curY, contentH float64,
) []float64 {
	rowYs := make([]float64, len(rows))
	rowYs[0] = curY

	for r := 1; r < len(rows); r++ {
		rowYs[r] = rowYs[r-1] + rows[r-1] + rowGap
	}

	applyGridAlignContentOffsets(rowYs, rows, rowGap, contentH, sty.flex().AlignContent)

	containerJustify := sty.flex().JustifyItems
	if containerJustify == "" {
		containerJustify = fxStretch
	}

	containerAlign := sty.flex().AlignItems
	if containerAlign == "" {
		containerAlign = fxStretch
	}

	if len(boxNode.children) == 0 && len(pboxes) > 0 {
		boxNode.children = make([]*box, 0, len(pboxes))
	}

	poll := newCtxPoll(eng.ctx)
	for idx := range pboxes {
		if poll.poll() {
			eng.err = poll.err

			return nil
		}

		emitGridItem(eng, boxNode, &pboxes[idx], rows, rowGap, posY, rowYs, containerJustify, containerAlign)
	}

	return rowYs
}

// gridAlignContentStretches reports whether align-content stretches auto
// tracks. Grid default (empty) and normal both behave as stretch.
func gridAlignContentStretches(align string) bool {
	return align == "" || align == "normal" || align == fxStretch
}

// gridHeightFromOverride reports whether node's definite height comes only
// from a transient layout style override (for example, a grid item stretched
// to its parent's row height). That height is not author-declared on the
// container, so auto-row stretch must not switch the grid onto the general
// path for it.
func (e *engine) gridHeightFromOverride(node *html.Node, sty *ResolvedStyle) bool {
	if e == nil || node == nil || sty == nil || len(e.styleOverrides) == 0 {
		return false
	}

	overridden := false
	for i := len(e.styleOverrides) - 1; i >= 0; i-- {
		if e.styleOverrides[i].node == node {
			overridden = true

			break
		}
	}

	if !overridden || (sty.Height < 0 && sty.HeightPercent < 0) {
		return false
	}

	base := e.styles[node]

	return base != nil && base.Height < 0 && base.HeightPercent < 0
}

// stretchAutoGridRows expands auto row tracks equally to fill the remaining
// definite content height, matching align-content normal/stretch.
func stretchAutoGridRows(rows []float64, rowGap, contentH float64) {
	if len(rows) == 0 || contentH < 0 {
		return
	}

	tracksH := rowGap * float64(len(rows)-1)
	for _, h := range rows {
		tracksH += h
	}

	free := contentH - tracksH
	if free <= layoutEpsilon {
		return
	}

	each := free / float64(len(rows))
	for i := range rows {
		rows[i] += each
	}
}

// applyGridAlignContentOffsets shifts row track positions in place so free
// block-axis space follows align-content. Height:auto (contentH < 0) and
// stretch/start pack at the start (no-op). Single-track containers only honor
// center/end; space-between/around/evenly need at least two tracks.
func applyGridAlignContentOffsets(rowYs, rows []float64, rowGap, contentH float64, align string) {
	count := len(rowYs)
	if contentH < 0 || count == 0 {
		return
	}

	switch align {
	case fxCenter, fxFlexEnd, fxEnd, fxBetween, fxAround, fxEvenly:
	default:
		return
	}

	if count == 1 {
		switch align {
		case fxBetween, fxAround, fxEvenly:
			return
		}
	}

	tracksH := rowGap * float64(count-1)
	for _, h := range rows {
		tracksH += h
	}

	free := contentH - tracksH
	if free <= layoutEpsilon {
		return
	}

	offsets := rentFloats(count)
	defer returnFloats(offsets)
	alignContentOffsetsInto(offsets, align, free)

	for i := range rowYs {
		rowYs[i] += offsets[i]
	}
}

// gridRowTops returns each row's block-axis position, applying the align-content
// free-space offsets when the container height is definite.
func gridRowTops(curY float64, rows []float64, rowGap, contentH float64, alignContent string) []float64 {
	rowYs := make([]float64, len(rows))
	gridRowTopsInto(rowYs, curY, rows, rowGap, contentH, alignContent)

	return rowYs
}

// gridRowTopsInto fills rowYs (len == len(rows)) with each row's block-axis
// position, applying align-content free-space offsets when contentH is definite.
func gridRowTopsInto(rowYs []float64, curY float64, rows []float64, rowGap, contentH float64, alignContent string) {
	if len(rowYs) == 0 {
		return
	}

	rowYs[0] = curY

	for row := 1; row < len(rowYs); row++ {
		rowYs[row] = rowYs[row-1] + rows[row-1] + rowGap
	}

	if contentH >= 0 {
		applyGridAlignContentOffsets(rowYs, rows, rowGap, contentH, alignContent)
	}
}

// emitGridItem builds one item's box and shifts it into its cell.
func emitGridItem(
	eng *engine,
	boxNode *box,
	pbox *gridPlacedBox,
	rows []float64,
	rowGap, posY float64,
	rowYs []float64,
	containerJustify, containerAlign string,
) {
	cellH := gridItemCellHeight(*pbox, rows, rowGap)

	targetX := pbox.cx
	targetY := posY + rowYs[pbox.row]

	cstate := eng.stylePtr(pbox.n)
	justify := gridItemJustifyPtr(cstate, containerJustify)
	align := gridItemAlignPtr(cstate, containerAlign)

	margins := eng.gridItemMargins(cstate)
	buildH := gridStretchBuildHeightPtr(align, cellH-margins.top-margins.bottom, cstate)
	buildW := gridItemBuildWidthPtr(eng, pbox.n, cstate, justify, pbox.cellW)

	oldMax := eng.imgMaxW

	if pbox.cellW > 0 {
		eng.imgMaxW = pbox.cellW
	}

	var cblock *box

	if buildH > 0 {
		override := eng.allocStyle(cstate)
		override.Height = buildH
		override.HeightPercent = -1
		override.editGeometry().BoxSizing = borderBox
		cblock = eng.buildWithStyle(pbox.n, override, buildW, pbox.cx, targetY)
	} else {
		cblock = eng.build(pbox.n, buildW, pbox.cx, targetY)
	}

	eng.imgMaxW = oldMax

	if cblock == nil {
		return
	}

	pbox.b = cblock

	deltaX := targetX - pbox.b.x + margins.offsetX(justify, pbox.cellW, pbox.b.w)
	deltaY := targetY - pbox.b.y + margins.offsetY(align, cellH, pbox.b.height)

	eng.shiftBoxOps(pbox.b, deltaX, deltaY)
	pbox.b.x += deltaX
	pbox.b.y += deltaY
	boxNode.children = append(boxNode.children, pbox.b)
}

// gridItemBuildWidthPtr is the pointer-based item width used by internal grid
// emission so fit-content checks pay no copy.
func gridItemBuildWidthPtr(
	eng *engine, node *html.Node, style *ResolvedStyle, justify string, cellW float64,
) float64 {
	geom := style.geometry()
	if cellW <= 0 || !isPlaceAlignmentKeyword(justify) && !geom.MarginLeftAuto && !geom.MarginRightAuto {
		return cellW
	}

	if style.Width >= 0 || style.WidthPercent >= 0 {
		return cellW
	}

	fit := eng.blockFitContentMarginBoxPtr(node, style)
	if fit <= 0 || fit >= cellW {
		return cellW
	}

	return fit
}

// gridItemCellHeight sums the track sizes a spanning item occupies (with gaps).
func gridItemCellHeight(pbox gridPlacedBox, rows []float64, rowGap float64) float64 {
	cellH := 0.0

	for r := range pbox.rowSpan {
		cellH += rows[pbox.row+r]
		if r > 0 {
			cellH += rowGap
		}
	}

	return cellH
}

// gridItemJustifyPtr is the pointer-based justify resolver used by internal
// grid emission.
func gridItemJustifyPtr(cstate *ResolvedStyle, container string) string {
	justify := cstate.flex().JustifySelf
	if justify == "" || justify == overflowAuto {
		justify = container
	}

	return justify
}

// gridItemAlignPtr is the pointer-based align resolver used by internal grid
// emission.
func gridItemAlignPtr(cstate *ResolvedStyle, container string) string {
	align := cstate.flex().AlignSelf
	if align == "" || align == overflowAuto {
		align = container
	}

	return align
}

// gridStretchBuildHeightPtr is the pointer-based stretch test used by internal
// grid emission.
func gridStretchBuildHeightPtr(align string, cellH float64, cstate *ResolvedStyle) float64 {
	// Default stretch: border box fills the grid area (CSS Grid Section 10.2).
	// An auto block margin turns stretch off.
	if (align == fxStretch || align == "") && cellH > 0 &&
		!cstate.geometry().MarginTopAuto && !cstate.geometry().MarginBottomAuto &&
		cstate.Height < 0 && cstate.HeightPercent < 0 {
		return cellH
	}

	return -1
}

// gridMinContentHeight returns the grid container's content-box min-height in
// scaled pt, or 0 when min-height is unset or cyclic.
func (e *engine) gridMinContentHeight(sty *ResolvedStyle) float64 {
	geom := sty.geometry()
	vChrome := e.scalePt(sty.PaddingTop) + e.scalePt(sty.PaddingBottom) +
		e.scalePt(sty.borders().BorderTop.Width) + e.scalePt(sty.borders().BorderBottom.Width)

	var minH float64
	switch {
	case geom.MinHeightPercent >= 0:
		cbH := e.containingBlockHeight()
		if cbH < 0 || cbH >= 1e12 {
			return 0
		}

		minH = cbH * geom.MinHeightPercent / oneHundred
	case geom.MinHeight > 0:
		minH = e.scalePt(geom.MinHeight)
	default:
		return 0
	}

	if geom.BoxSizing == borderBox {
		minH -= vChrome
	}

	if minH < 0 {
		return 0
	}

	return minH
}

// resolveGridUsedHeight bumps the used height to the definite height, the
// min/max-height constraints, and the min border-box floor.
func resolveGridUsedHeight(eng *engine, sty ResolvedStyle, usedH, contentH float64) float64 {
	usedH = eng.borderBoxBottom(&sty, usedH)

	if sty.Height >= 0 {
		height := eng.scalePt(sty.Height)
		if sty.geometry().BoxSizing != borderBox {
			height += eng.scalePt(sty.PaddingTop) + eng.scalePt(sty.PaddingBottom) +
				eng.scalePt(sty.borders().BorderTop.Width) + eng.scalePt(sty.borders().BorderBottom.Width)
		}

		if usedH < height {
			usedH = height
		}
	}

	minBorderH := eng.scalePt(sty.PaddingTop) + eng.scalePt(sty.borders().BorderTop.Width) +
		eng.scalePt(sty.PaddingBottom) + eng.scalePt(sty.borders().BorderBottom.Width)
	if contentH >= 0 {
		minBorderH += contentH
	}

	if usedH < minBorderH {
		usedH = minBorderH
	}

	cbH := eng.containingBlockHeight()
	vChrome := eng.scalePt(sty.PaddingTop) + eng.scalePt(sty.PaddingBottom) +
		eng.scalePt(sty.borders().BorderTop.Width) + eng.scalePt(sty.borders().BorderBottom.Width)
	usedH = eng.clampBlockMaxHeight(&sty, usedH, cbH, vChrome)
	usedH = eng.clampBlockMinHeight(&sty, usedH, cbH, vChrome)

	return usedH
}

// --- Width / height helpers -------------------------------------------------

// resolveUsedWidth computes border-box width. WidthPercent against a
// non-positive (indefinite) availW is treated as auto (fill remaining).
// Shared by flex/grid/multicol (block keeps its own min/max/margin-auto path).
func resolveUsedWidth(sty *ResolvedStyle, availW float64, engN *engine) float64 {
	ml, mr := engN.scalePt(sty.MarginLeft), engN.scalePt(sty.MarginRight)

	width := availW - ml - mr
	if width < 0 {
		width = 0
	}

	hChrome := engN.scalePt(sty.PaddingLeft) + engN.scalePt(sty.PaddingRight) +
		engN.scalePt(sty.borders().BorderLeft.Width) + engN.scalePt(sty.borders().BorderRight.Width)
	definiteAvail := availW > 0 && !math.IsInf(availW, 0) && availW < 1e12

	if sty.WidthPercent >= 0 {
		// Cyclic % -> auto (keep fill-remaining width).
		if definiteAvail {
			width = max(0, availW*sty.WidthPercent/oneHundred+engN.scalePt(sty.geometry().WidthOffset))
		}
	} else if sty.Width >= 0 {
		width = engN.scalePt(sty.Width)
		if sty.geometry().BoxSizing != borderBox {
			width += hChrome
		}
	} else if contentH := resolveContentHeight(sty, engN); contentH >= 0 {
		if wPt, ok := aspectRatioAutoWidthPt(sty, contentH, engN); ok {
			width = engN.scalePt(wPt)
			if sty.geometry().BoxSizing != borderBox {
				width += hChrome
			}
		}
	}

	geom := sty.geometry()
	if geom.MaxWidthPercent >= 0 && definiteAvail {
		maxW := availW * geom.MaxWidthPercent / oneHundred
		if geom.BoxSizing != borderBox {
			maxW += hChrome
		}

		if width > maxW {
			width = maxW
		}
	} else if geom.MaxWidth >= 0 {
		maxW := engN.scalePt(geom.MaxWidth)
		if geom.BoxSizing != borderBox {
			maxW += hChrome
		}

		if width > maxW {
			width = maxW
		}
	}

	if geom.MinWidthPercent >= 0 && definiteAvail {
		minW := availW * geom.MinWidthPercent / oneHundred
		if geom.BoxSizing != borderBox {
			minW += hChrome
		}

		if width < minW {
			width = minW
		}
	} else if geom.MinWidth > 0 {
		minW := engN.scalePt(geom.MinWidth)
		if geom.BoxSizing != borderBox {
			minW += hChrome
		}

		if width < minW {
			width = minW
		}
	}

	return width
}

// resolveContentHeight returns definite content-box height, or -1 when auto.
// HeightPercent only resolves when Height was already made definite by a parent
// stretch; unresolved HeightPercent (indefinite CB) is treated as auto.
// Shared by flex/grid/multicol.
func resolveContentHeight(sty *ResolvedStyle, engN *engine) float64 {
	return resolveContentHeightForWidth(sty, engN, -1)
}

// resolveContentHeightForWidth is resolveContentHeight plus aspect-ratio when
// height is auto and contentW (scaled) is definite.
func resolveContentHeightForWidth(sty *ResolvedStyle, engN *engine, contentW float64) float64 {
	if sty.HeightPercent >= 0 && sty.Height < 0 {
		cbH := engN.containingBlockHeight()
		if cbH < 0 {
			// Cyclic % honesty: indefinite containing block -> auto.
			return -1
		}

		height := cbH * sty.HeightPercent / oneHundred
		if sty.geometry().BoxSizing == borderBox {
			height -= engN.scalePt(sty.PaddingTop) + engN.scalePt(sty.PaddingBottom) +
				engN.scalePt(sty.borders().BorderTop.Width) + engN.scalePt(sty.borders().BorderBottom.Width)
		}
		if height < 0 {
			height = 0
		}

		return height
	}

	hPt := sty.Height
	if hPt < 0 {
		if sty.geometry().AspectRatio <= 0 || contentW <= 0 {
			return -1
		}
		var ok bool
		hPt, ok = aspectRatioAutoHeightPt(sty, contentW, engN)
		if !ok || hPt < 0 {
			return -1
		}
	}

	height := engN.scalePt(hPt)
	if sty.geometry().BoxSizing == borderBox {
		height -= engN.scalePt(sty.PaddingTop) + engN.scalePt(sty.PaddingBottom) +
			engN.scalePt(sty.borders().BorderTop.Width) + engN.scalePt(sty.borders().BorderBottom.Width)
	}

	if height < 0 {
		height = 0
	}

	return height
}

// --- Gaps / alignment -------------------------------------------------------

// styleGaps returns scaled row/column gaps. When both longhands are unset (0),
// fall back to the Gap shorthand for both axes. Shared by flex and grid.
func (e *engine) styleGaps(sty *ResolvedStyle) (float64, float64) {
	if sty.flex().RowGap == 0 && sty.flex().ColumnGap == 0 {
		g := e.scalePt(sty.flex().Gap)

		return g, g
	}

	return e.scalePt(sty.flex().RowGap), e.scalePt(sty.flex().ColumnGap)
}

// gridAlignOffset returns the inline/block offset for start/end/center/stretch.
// stretch is treated as start (lite).
func gridAlignOffset(value string, cell, item float64) float64 {
	switch value {
	case fxFlexEnd, fxEnd, cssVerticalAlignBottom, floatRight:
		if cell > item {
			return cell - item
		}
	case fxCenter:
		if cell > item {
			return (cell - item) / two
		}
	}

	return 0
}
