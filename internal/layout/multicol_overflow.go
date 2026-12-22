package layout

import "math"

// multicolOverflowsInline reports whether content past the last column goes to
// overflow columns beside it (Multicol 2, column-wrap) rather than to a new row
// or page. That needs an author constraint on the column height: column-height
// with column-wrap:nowrap, or column-fill:auto against a definite height that
// fits the current page. column-fill:balance ignores a definite height here,
// because flex stretch probes set one the author never wrote.
func (e *engine) multicolOverflowsInline(
	style ResolvedStyle, balance bool, definiteH, maxColH, curY, padTop float64,
) bool {
	if columnWrapCreatesRows(style) {
		return false
	}

	if style.columns().ColumnHeight >= 0 {
		return true
	}

	return !balance && definiteH >= 0 && maxColH >= definiteH-math.Max(curY-padTop, 0)-1e-6
}

// multicolColumnsNeeded counts the columns of height maxColH that items fill
// when stacked in order.
func multicolColumnsNeeded(items []multicolItem, maxColH float64) int {
	cols, height := 1, 0.0

	for _, item := range items {
		if height > 0 && height+item.h > maxColH+1e-6 {
			cols++
			height = 0
		}

		height += item.h
	}

	return cols
}

// multicolOverflow describes a text strip whose lines do not fit one row of
// columns. The zero value means everything fits.
type multicolOverflow struct {
	cols   int     // columns needed in total
	lines  int     // text lines in the strip
	keep   int     // whole lines per column
	pitch  float64 // line pitch
	gap    float64 // row-gap between wrapped rows
	bandH  float64 // keep * pitch, the strip height of one column
	inline bool
}

// newMulticolOverflow cuts a strip with the given sorted baselines into columns
// of whole lines no taller than maxColH.
func newMulticolOverflow(baselines []float64, nCols int, maxColH float64, inline bool) multicolOverflow {
	if maxColH <= 0 || len(baselines) < 2 {
		return multicolOverflow{}
	}

	pitch := baselines[1] - baselines[0]
	keep := max(int((maxColH+1e-6)/pitch), 1)

	if len(baselines) <= keep*nCols {
		return multicolOverflow{}
	}

	return multicolOverflow{
		cols:   (len(baselines) + keep - 1) / keep,
		lines:  len(baselines),
		keep:   keep,
		pitch:  pitch,
		bandH:  float64(keep) * pitch,
		inline: inline,
	}
}

// position maps a column index to its slot across and its row down.
func (o multicolOverflow) position(col, nCols int) (int, int) {
	if o.cols == 0 || o.inline {
		return col, 0
	}

	return col % nCols, col / nCols
}

// height is the block size of all rows. A column-height row keeps its full
// height; a page-limited last row ends with its tallest column.
func (o multicolOverflow) height(nCols int, rowH float64, fixedRows bool) float64 {
	if o.inline {
		return rowH
	}

	rows := (o.cols + nCols - 1) / nCols
	gaps := float64(rows-1) * o.gap
	if fixedRows {
		return float64(rows)*rowH + gaps
	}

	last := min(o.keep, o.lines-(rows-1)*nCols*o.keep)

	return float64(rows-1)*rowH + float64(last)*o.pitch + gaps
}

// multicolRowGap is the row-gap between wrapped rows of columns (Multicol 2).
// Rows exist only when the author set their height: column-height, or
// column-wrap:wrap with column-fill:auto against a definite height. Rows that
// are page strips get no gap, since a gap is dropped at a page break.
func (e *engine) multicolRowGap(style ResolvedStyle, balance bool, definiteH float64) float64 {
	authored := style.columns().ColumnHeight >= 0 || !balance && definiteH >= 0
	if !authored || !columnWrapCreatesRows(style) {
		return 0
	}

	return e.scalePt(style.flex().RowGap)
}

// multicolFloats returns the floated boxes bundled into an anonymous item.
func multicolFloats(item *box) []*box {
	if item == nil {
		return nil
	}

	var floats []*box

	for _, child := range item.children {
		if child != nil && child.style != nil && child.style.Float != "" && child.style.Float != cssDisplayNone {
			floats = append(floats, child)
		}
	}

	return floats
}

func inFloatOps(floats []*box, index int) bool {
	for _, float := range floats {
		if index >= float.opStart && index <= float.opEnd {
			return true
		}
	}

	return false
}

// multicolStripBaselines returns the line baselines of ops[start:end], leaving
// out the text inside floats.
func multicolStripBaselines(ops []Op, start, end int, floats []*box, dst []float64) []float64 {
	if len(floats) == 0 {
		return stripLineBaselinesInto(ops, start, end, dst)
	}

	strip := make([]Op, 0, max(end-start, 0))

	for k := max(start, 0); k < end && k < len(ops); k++ {
		if !inFloatOps(floats, k) {
			strip = append(strip, ops[k])
		}
	}

	return stripLineBaselinesInto(strip, 0, len(strip), dst)
}

// splitTallFloats separates the floats that have text and are taller than the
// column, which must fragment, from those that stay whole.
func splitTallFloats(ops []Op, floats []*box, maxColH float64) (kept, tall []*box) {
	if maxColH <= 0 {
		return floats, nil
	}

	for _, float := range floats {
		if float.height > maxColH+1e-6 && floatHasText(ops, float) {
			tall = append(tall, float)
		} else {
			kept = append(kept, float)
		}
	}

	return kept, tall
}

func floatHasText(ops []Op, float *box) bool {
	for k := max(float.opStart, 0); k <= float.opEnd && k < len(ops); k++ {
		if ops[k].Kind == OpText || ops[k].Kind == OpBullet {
			return true
		}
	}

	return false
}

// newTallFloatOverflow counts columns by how far the lines reach, since a
// fragmenting float and the text beside it need not share a line pitch. strip
// holds the baselines outside floats and all adds the fragmenting ones.
func newTallFloatOverflow(strip, all []float64, top, maxColH float64, inline bool) multicolOverflow {
	pitched := strip
	if len(pitched) < 2 {
		pitched = all
	}

	if maxColH <= 0 || len(pitched) < 2 {
		return multicolOverflow{}
	}

	pitch := pitched[1] - pitched[0]
	keep := max(int((maxColH+1e-6)/pitch), 1)
	bandH := float64(keep) * pitch
	// Set even when the float fits nCols columns: it is cut into bands of
	// whole lines either way, not into a balanced share of the other text.
	last := int((all[len(all)-1] - top) / bandH)

	lines := last*keep + min(keep, int((all[len(all)-1]-top-float64(last)*bandH)/pitch)+1)

	return multicolOverflow{
		cols:   last + 1,
		lines:  lines,
		keep:   keep,
		pitch:  pitch,
		bandH:  bandH,
		inline: inline,
	}
}
