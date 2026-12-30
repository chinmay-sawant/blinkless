package layout

import (
	"math"
	"sync/atomic"

	"github.com/chinmay-sawant/blinkless/internal/css"
	"github.com/chinmay-sawant/blinkless/internal/html"
)

var (
	gridTrackDefPool holderPool[gridTrackDef]
	gridIntPool      holderPool[int]
	trackIntrHits    atomic.Int64
	trackIntrMisses  atomic.Int64
	trackIntrBypass  atomic.Bool
)

const (
	// maxTrackKidMemoEntries bounds the per-layout intrinsic measurements.
	maxTrackKidMemoEntries = 4096
	// gridTrackDefPoolCap is the initial track-def scratch capacity.
	gridTrackDefPoolCap = 8
	// gridIntPoolCap is the initial int scratch capacity.
	gridIntPoolCap = 16
)

// trackKidKey identifies one child's track contribution: node pins the
// subtree, style pins the resolved style identity, axis separates the
// column-width path (measured under imgCBIndefinite) from the row-height
// path.
type trackKidKey struct {
	node  *html.Node
	style *ResolvedStyle
	axis  bool
}

// trackKidVal is the memoized min/max-content contribution of one child.
type trackKidVal struct {
	min float64
	max float64
}

// getGridTrackDefs rents a zero-length track-def scratch with room for count.
func getGridTrackDefs(count int) []gridTrackDef {
	if defs, ok := gridTrackDefPool.takeAtLeast(count); ok {
		return defs[:0]
	}

	return make([]gridTrackDef, 0, max(count, gridTrackDefPoolCap))
}

// putGridTrackDefs returns a track-def scratch, clearing string pointers first.
func putGridTrackDefs(defs []gridTrackDef) {
	if cap(defs) == 0 || cap(defs) > maxPooledFlexScratch {
		return
	}

	clear(defs)
	gridTrackDefPool.put(defs[:0])
}

// getGridInts rents a zero-length int scratch for track distribution.
func getGridInts(count int) []int {
	if values, ok := gridIntPool.takeAtLeast(count); ok {
		return values[:0]
	}

	return make([]int, 0, max(count, gridIntPoolCap))
}

// putGridInts returns an int scratch.
func putGridInts(values []int) {
	if cap(values) == 0 || cap(values) > maxPooledFlexScratch {
		return
	}

	gridIntPool.put(values[:0])
}

// resolveGridRows sizes the row tracks, returning the final row count and
// whether preferred-height growth should be locked (fixed template / auto-rows).
func resolveGridRows(
	eng *engine,
	sty ResolvedStyle,
	placed []gridCell,
	numRows int,
	contentH, rowGap float64,
	definiteRows bool,
) ([]float64, int, bool) {
	var rows []float64

	lockRows := false

	if definiteRows {
		rowDefs := parseGridTrackDefs(sty.grid().GridTemplateRows)
		// Pad/truncate defs to placed row count when template is shorter.
		// The padded copy rents from the track-def pool and returns before
		// resolveGridRows exits; sizes materialize into rows first.
		if len(rowDefs) < numRows {
			padded := getGridTrackDefs(numRows)
			padded = append(padded, rowDefs...)

			for len(padded) < numRows {
				padded = append(padded, gridAutoTrackDef(sty.grid().GridAutoRows))
			}

			var rowIntrinsics []trackIntrinsic
			if gridDefsNeedIntrinsics(padded) {
				rowIntrinsics = measureTrackIntrinsicsPlaced(eng, placed, len(padded), false)
			}

			rows = resolveGridTrackSizes(padded, contentH, rowGap, eng, rowIntrinsics)
			putGridTrackDefs(padded)
		} else {
			var rowIntrinsics []trackIntrinsic
			if gridDefsNeedIntrinsics(rowDefs) {
				rowIntrinsics = measureTrackIntrinsicsPlaced(eng, placed, len(rowDefs), false)
			}

			rows = resolveGridTrackSizes(rowDefs, contentH, rowGap, eng, rowIntrinsics)
		}

		lockRows = true
	}

	switch {
	case len(rows) == 0:
		rows = make([]float64, numRows)

		if mins := parseGridTrackFixedMins(sty.grid().GridTemplateRows, eng); len(mins) > 0 {
			for rowIndex := range numRows {
				if rowIndex >= len(mins) {
					break
				}

				if mins[rowIndex] > 0 {
					rows[rowIndex] = mins[rowIndex]
				}
			}
		}

		if autoPt := gridAutoFixedPt(sty.grid().GridAutoRows, eng); autoPt > 0 {
			templateCount := len(parseGridTrackDefs(sty.grid().GridTemplateRows))
			for i := range numRows {
				if i >= templateCount && rows[i] == 0 {
					rows[i] = autoPt
				}
			}

			if templateCount == 0 {
				for i := range numRows {
					if rows[i] == 0 {
						rows[i] = autoPt
					}
				}
			}

			lockRows = true
		}
	case len(rows) < numRows:
		rows = padGridRowSizes(rows, numRows)
		if autoPt := gridAutoFixedPt(sty.grid().GridAutoRows, eng); autoPt > 0 {
			for i := range rows {
				if rows[i] == 0 {
					rows[i] = autoPt
				}
			}

			lockRows = true
		}
	case len(rows) > numRows:
		numRows = len(rows)
	}

	return rows, numRows, lockRows
}

// gridAutoFixedPt returns a fixed grid-auto-rows/columns length in scaled pt,
// or 0 when the value is auto/fr/intrinsic.
func gridAutoFixedPt(raw string, eng *engine) float64 {
	def := gridAutoTrackDef(raw)
	if def.min.kind == trackFixed && def.max.kind == trackFixed &&
		nearFloat(def.min.val, def.max.val) {
		if eng == nil {
			return def.min.val
		}

		return eng.scalePt(def.min.val)
	}

	return 0
}

func nearFloat(left, right float64) bool {
	const eps = 1e-6

	if left > right {
		return left-right < eps
	}

	return right-left < eps
}

// padGridRowSizes extends a row-size slice to n entries, zero-filling.
func padGridRowSizes(rows []float64, n int) []float64 {
	padded := make([]float64, n)
	copy(padded, rows)

	return padded
}

type trackIntrinsic struct {
	minContent float64
	maxContent float64
}

// gridDefsNeedIntrinsics reports whether any track definition consults
// intrinsic content measurements during track resolution.
func gridDefsNeedIntrinsics(defs []gridTrackDef) bool {
	for _, def := range defs {
		if def.min.kind == trackAuto || def.min.kind == trackMinContent || def.min.kind == trackMaxContent ||
			def.max.kind == trackAuto || def.max.kind == trackMinContent || def.max.kind == trackMaxContent || def.max.kind == trackFitContent {
			return true
		}
	}

	return false
}

// measureTrackIntrinsicsPlaced estimates min/max-content contributions per
// track using each item's resolved grid placement (skipping multi-track
// spanning items so they do not bloat a single track).
func measureTrackIntrinsicsPlaced(eng *engine, placed []gridCell, nTracks int, axisColumns bool) []trackIntrinsic {
	if nTracks < 1 {
		return nil
	}

	out := make([]trackIntrinsic, nTracks)
	if eng == nil || len(placed) == 0 {
		return out
	}

	if !trackIntrBypass.Load() && eng.trackKidMemo == nil {
		eng.trackKidMemo = make(map[trackKidKey]trackKidVal, min(len(placed), maxTrackKidMemoEntries))
	}

	wasIndefinite := eng.imgCBIndefinite

	if axisColumns {
		eng.imgCBIndefinite = true
	}

	for _, cell := range placed {
		var tidx, span int
		if axisColumns {
			tidx, span = cell.col, cell.colSpan
		} else {
			tidx, span = cell.row, cell.rowSpan
		}

		if span != 1 || tidx < 0 || tidx >= nTracks || cell.n == nil {
			continue
		}

		minVal, maxVal := eng.trackKidContribution(cell.n, axisColumns)

		if minVal > out[tidx].minContent {
			out[tidx].minContent = minVal
		}

		if maxVal > out[tidx].maxContent {
			out[tidx].maxContent = maxVal
		}
	}

	if axisColumns {
		eng.imgCBIndefinite = wasIndefinite
	}

	return out
}

// measureTrackIntrinsics estimates min/max-content contributions per track
// using text measure APIs. Spanning items contribute to the first track only
// (lite). axisColumns=true measures widths; false measures preferred heights.
func measureTrackIntrinsics(eng *engine, kids []*html.Node, nTracks int, axisColumns bool) []trackIntrinsic {
	if nTracks < 1 {
		return nil
	}

	out := make([]trackIntrinsic, nTracks)
	if eng == nil || len(kids) == 0 {
		return out
	}

	if !trackIntrBypass.Load() && eng.trackKidMemo == nil {
		eng.trackKidMemo = make(map[trackKidKey]trackKidVal, min(len(kids), maxTrackKidMemoEntries))
	}

	// Percentage widths on items are cyclic during intrinsic track sizing
	// (CSS Grid L1 §11.5) and resolve as auto: a width:100% image must
	// contribute its intrinsic width, not the viewport. Without this the
	// percentage echo lands in a track's min-content base and an fr track is
	// floored at it, stretching every item past the grid content box.
	wasIndefinite := eng.imgCBIndefinite

	if axisColumns {
		eng.imgCBIndefinite = true
	}

	for i, kid := range kids {
		tidx := i % nTracks

		minVal, maxVal := eng.trackKidContribution(kid, axisColumns)

		if minVal > out[tidx].minContent {
			out[tidx].minContent = minVal
		}

		if maxVal > out[tidx].maxContent {
			out[tidx].maxContent = maxVal
		}
	}

	if axisColumns {
		eng.imgCBIndefinite = wasIndefinite
	}

	return out
}

// trackKidContribution returns one child's min/max-content track
// contribution, memoized per node, style, and axis for this layout. Nested
// grids rebuild on the outer measure pass and again on emit, and tables and
// shrink-to-fit ancestors remeasure too; the contribution is a pure function
// of the subtree and style for fixed fonts, so repeats hit instead of
// rewalking text.
func (e *engine) trackKidContribution(kid *html.Node, axisColumns bool) (float64, float64) {
	if !trackIntrBypass.Load() {
		key := trackKidKey{node: kid, style: e.stylePtr(kid), axis: axisColumns}

		cached, ok := e.trackKidMemo[key]

		if ok {
			trackIntrHits.Add(1)

			return cached.min, cached.max
		}
	}

	minVal, maxVal := e.trackKidContributionUncached(kid, axisColumns)

	if !trackIntrBypass.Load() {
		key := trackKidKey{node: kid, style: e.stylePtr(kid), axis: axisColumns}

		if e.trackKidMemo == nil {
			e.trackKidMemo = make(map[trackKidKey]trackKidVal)
		}

		if len(e.trackKidMemo) < maxTrackKidMemoEntries {
			e.trackKidMemo[key] = trackKidVal{min: minVal, max: maxVal}
		}

		trackIntrMisses.Add(1)
	}

	return minVal, maxVal
}

// trackKidContributionUncached measures one child's min/max-content track
// contribution. axisColumns=true measures widths; false measures preferred
// heights.
func (e *engine) trackKidContributionUncached(kid *html.Node, axisColumns bool) (float64, float64) {
	cstate := e.stylePtr(kid)

	if axisColumns {
		// Column tracks need both contributions: the auto minimum of an
		// fr track is min-content, while auto/max-content maxes grow to
		// max-content. Using max-content for both sized 1fr tracks from
		// their content instead of the equal free-space share (C2).
		margins := e.gridItemMargins(cstate)
		hChrome := e.scalePt(cstate.PaddingLeft) + e.scalePt(cstate.PaddingRight) +
			e.scalePt(cstate.borders().BorderLeft.Width) + e.scalePt(cstate.borders().BorderRight.Width)

		var minVal, maxVal float64
		if cstate.Width >= 0 && !isIntrinsicWidth(cstate.Width) {
			w := e.scalePt(cstate.Width)
			if cstate.geometry().BoxSizing != borderBox {
				w += hChrome
			}

			minVal, maxVal = w, w
		} else {
			minVal, maxVal = e.measureCellMinMax(kid, cstate)
		}

		if cstate.geometry().MinWidth > 0 {
			minW := e.scalePt(cstate.geometry().MinWidth)
			if cstate.geometry().BoxSizing != borderBox {
				minW += hChrome
			}

			if minVal < minW {
				minVal = minW
			}

			if maxVal < minW {
				maxVal = minW
			}
		}

		return minVal + margins.left + margins.right, maxVal + margins.left + margins.right
	}

	// Height intrinsic: single-line text approximation via font size.
	maxVal := e.scalePt(cstate.FontSize) * textLineHeightFactor
	maxVal += e.scalePt(cstate.PaddingTop) + e.scalePt(cstate.PaddingBottom) +
		e.scalePt(cstate.borders().BorderTop.Width) + e.scalePt(cstate.borders().BorderBottom.Width)
	margins := e.gridItemMargins(cstate)
	maxVal += margins.top + margins.bottom

	return maxVal, maxVal
}

// gridTrackPlan documents the resolved base/limit sizes and fr factors for
// the tracks of one axis. planGridTrackSidesInto fills caller-owned slices
// with the same values and returns the fr sum.
type gridTrackPlan struct {
	base, limit, frCoef []float64
	frSum               float64
}

// planGridTrackSidesInto resolves each track's base/limit sizes and fr
// factors into the caller's slices (len == len(defs)) and returns the fr
// coefficient sum, so one axis resolution rents once instead of allocating
// three slices per call.
func planGridTrackSidesInto(
	defs []gridTrackDef,
	contentSize float64,
	definite bool,
	eng *engine,
	intrinsics []trackIntrinsic,
	base, limit, frCoef []float64,
) float64 {
	frSum := 0.0

	for idx, def := range defs {
		var intr trackIntrinsic
		if idx < len(intrinsics) {
			intr = intrinsics[idx]
		}

		base[idx] = resolveTrackSide(def.min, contentSize, definite, eng, intr, true)
		lim := resolveTrackSide(def.max, contentSize, definite, eng, intr, false)

		switch {
		case def.max.kind == trackFr:
			frCoef[idx] = def.max.val
			if frCoef[idx] <= 0 {
				frCoef[idx] = 1
			}

			frSum += frCoef[idx]
			limit[idx] = math.Inf(1)
		case def.min.kind == trackFr:
			// Rare minmax(1fr, 200px): treat fr as flex with max cap.
			frCoef[idx] = def.min.val
			if frCoef[idx] <= 0 {
				frCoef[idx] = 1
			}

			frSum += frCoef[idx]
			base[idx] = 0
			limit[idx] = lim
		default:
			limit[idx] = lim
			if limit[idx] < base[idx] {
				limit[idx] = base[idx]
			}
		}
		// Auto max with auto/fixed min -> growable to content (use max-content as soft limit).
		applyAutoSoftLimit(limit, def, intr, idx)
	}

	return frSum
}

// applyAutoSoftLimit caps growable auto/max-content tracks at their measured
// max-content size.
func applyAutoSoftLimit(limit []float64, def gridTrackDef, intr trackIntrinsic, idx int) {
	if def.max.kind != trackAuto && def.max.kind != trackMaxContent {
		return
	}

	if intr.maxContent <= limit[idx] && !math.IsInf(limit[idx], 1) {
		return
	}

	if def.max.kind == trackMaxContent && intr.maxContent > 0 {
		limit[idx] = intr.maxContent
	}
}

// distributeGridTracks implements CSS Grid L1 §11.6–§11.8:
//  1. Maximize Tracks (§11.6): grow non-flex tracks with finite growth limits
//     (e.g. minmax(0, 60em), minmax(100px, 300px), fit-content()) up to limit.
//  2. Expand Flexible Tracks (§11.7): share remaining space among fr tracks.
//  3. Stretch auto Tracks (§11.8): when no fr tracks exist, share any leftover
//     space equally among tracks with an auto max sizing function.
func distributeGridTracks(defs []gridTrackDef, base, limit, frCoef []float64, frSum, space float64) []float64 {
	if space > 0 {
		maximizeGridTracks(base, limit, frCoef, space)
	}

	if frSum > 0 {
		return distributeFrGridTracks(base, limit, frCoef, space)
	}

	bases := 0.0
	for i := range base {
		bases += base[i]
	}

	free := space - bases
	if free < 0 {
		free = 0
	}

	return distributeAutoGridTracks(defs, base, limit, free, frSum)
}

// maximizeGridTracks grows non-flex tracks whose finite growth limit exceeds
// their base size (CSS Grid L1 §11.6), freezing tracks as they hit their limit
// and redistributing remaining free space to the unfrozen tracks.
func maximizeGridTracks(base, limit, frCoef []float64, space float64) {
	bases := 0.0
	for i := range base {
		bases += base[i]
	}

	free := space - bases
	if free <= 0 {
		return
	}

	growable := getFlexBools(len(base))
	defer putFlexBools(growable)

	count := 0
	for i := range base {
		if frCoef[i] == 0 && !math.IsInf(limit[i], 1) && limit[i] > base[i] {
			growable[i] = true
			count++
		}
	}

	for count > 0 && free > layoutEpsilon {
		share := free / float64(count)
		capped := false

		for i := range base {
			if !growable[i] {
				continue
			}

			room := limit[i] - base[i]
			if room <= share {
				base[i] = limit[i]
				free -= room
				growable[i] = false
				count--
				capped = true
			}
		}

		if !capped {
			for i := range base {
				if growable[i] {
					base[i] += share
				}
			}

			return
		}
	}
}

// distributeFrGridTracks sizes flexible tracks with the CSS Grid "find the
// size of an fr" algorithm (Grid L1 §11.7): the base sizes of non-flexible
// tracks come out of the available space, the remainder is divided by the
// flex factor sum, and each flexible track is floored at its own base size.
// A base larger than its equal share makes the track inflexible and restarts
// the division, so floors never inflate the other tracks' shares.
func distributeFrGridTracks(base, limit, frCoef []float64, space float64) []float64 {
	out := make([]float64, len(base))
	copy(out, base)

	active := getFlexBools(len(base))
	defer putFlexBools(active)

	activeSum, remaining := frGridTrackStateInto(base, frCoef, space, active)
	frSize := frTrackShare(base, active, frCoef, remaining, activeSum)

	for idx := range out {
		if active[idx] {
			out[idx] = frSize * frCoef[idx]
		}
	}

	clampGridTracks(out, limit)

	return out
}

// frGridTrackStateInto marks the flexible tracks active in the caller's
// scratch and returns the flex sum and the space left after the
// non-flexible base sizes.
func frGridTrackStateInto(base, frCoef []float64, space float64, active []bool) (float64, float64) {
	activeSum := 0.0
	remaining := space

	for idx := range base {
		if frCoef[idx] > 0 {
			active[idx] = true
			activeSum += frCoef[idx]

			continue
		}

		remaining -= base[idx]
	}

	if remaining < 0 {
		remaining = 0
	}

	return activeSum, remaining
}

// frTrackShare resolves the final per-fr-unit share after flooring tracks
// whose base size exceeds their equal share.
func frTrackShare(base []float64, active []bool, frCoef []float64, remaining, activeSum float64) float64 {
	for activeSum > 0 {
		frSize := remaining / activeSum
		floored := false

		for idx := range base {
			if !active[idx] {
				continue
			}

			if share := frSize * frCoef[idx]; base[idx] > share {
				remaining -= base[idx]
				activeSum -= frCoef[idx]
				active[idx] = false
				floored = true
			}
		}

		if !floored {
			return frSize
		}

		if remaining < 0 {
			remaining = 0
		}
	}

	return 0
}

// clampGridTracks caps track sizes at their max track sizing function.
func clampGridTracks(sizes, limit []float64) {
	for idx := range sizes {
		if sizes[idx] > limit[idx] {
			sizes[idx] = limit[idx]
		}
	}
}

// isAutoTrackKind reports whether a track can absorb leftover space.
func isAutoTrackKind(kind trackSizeKind) bool {
	return kind == trackAuto || kind == trackMaxContent || kind == trackMinContent
}

// distributeAutoGridTracks shares leftover space equally among auto tracks.
func distributeAutoGridTracks(defs []gridTrackDef, base, limit []float64, free, frSum float64) []float64 {
	out := make([]float64, len(defs))

	autoIdx := getGridInts(len(defs))
	defer putGridInts(autoIdx)

	for i, d := range defs {
		out[i] = base[i]

		if isAutoTrackKind(d.max.kind) {
			autoIdx = append(autoIdx, i)
		}
	}

	if free > 0 && len(autoIdx) > 0 && frSum == 0 {
		each := free / float64(len(autoIdx))
		for _, i := range autoIdx {
			out[i] += each
			if out[i] > limit[i] && !math.IsInf(limit[i], 1) {
				out[i] = limit[i]
			}
		}
	}

	return out
}

// sanitizeGridTrackSizes clamps NaN/negative track sizes to zero.
func sanitizeGridTrackSizes(out []float64) {
	for i := range out {
		if out[i] < 0 || math.IsNaN(out[i]) {
			out[i] = 0
		}
	}
}

// resolveGridTrackSizes distributes free space with fr, honoring minmax floors.
// Percent mins/maxes require a definite contentSize (>=0); otherwise % -> auto.
func resolveGridTrackSizes(
	defs []gridTrackDef,
	contentSize, gap float64,
	eng *engine,
	intrinsics []trackIntrinsic,
) []float64 {
	node := len(defs)
	if node == 0 {
		return nil
	}

	gapTotal := 0.0
	if node > 1 {
		gapTotal = gap * float64(node-1)
	}

	definite := contentSize >= 0 && !math.IsNaN(contentSize) && !math.IsInf(contentSize, 0)

	// Plan slices rent from the float pool and return on exit; distribute
	// copies the result into out, so nothing escapes.
	base := rentFloats(node)
	defer returnFloats(base)

	limit := rentFloats(node)
	defer returnFloats(limit)

	frCoef := rentFloats(node)
	defer returnFloats(frCoef)
	plan := gridTrackPlan{
		base: base, limit: limit, frCoef: frCoef,
		frSum: planGridTrackSidesInto(defs, contentSize, definite, eng, intrinsics, base, limit, frCoef),
	}

	// Flexible tracks size from the space left after the non-flexible bases,
	// not from a free amount that already subtracted the flexible bases.
	space := contentSize - gapTotal
	if !definite {
		space = 0
	}

	out := distributeGridTracks(defs, plan.base, plan.limit, plan.frCoef, plan.frSum, space)
	sanitizeGridTrackSizes(out)

	return out
}

// resolveGridColumnSizes is resolveGridTrackSizes for columns, whose content is
// measured before they are sized. An auto maximum then ends at the max-content
// size (CSS Grid L1 §11.5), and only what is left over after that goes to the
// auto tracks, unless justify-content places it elsewhere (§11.8).
//
// shortcut: flex-start is also the initial value here, so a grid that asks for
// it still stretches its auto columns.
func resolveGridColumnSizes(
	defs []gridTrackDef, contentSize, gap float64, eng *engine, intrinsics []trackIntrinsic, justify string,
) []float64 {
	if len(intrinsics) < len(defs) || contentSize < 0 {
		return resolveGridTrackSizes(defs, contentSize, gap, eng, intrinsics)
	}

	bounded := getGridTrackDefs(len(defs))
	defer putGridTrackDefs(bounded)

	autoTracks := 0

	for _, def := range defs {
		if def.max.kind == trackAuto {
			def.max.kind = trackMaxContent
			autoTracks++
		}

		bounded = append(bounded, def)
	}

	out := resolveGridTrackSizes(bounded, contentSize, gap, eng, intrinsics)
	if autoTracks == 0 || (justify != "" && justify != flexStartKeyword) {
		return out
	}

	free := contentSize - gap*float64(len(out)-1)
	for _, size := range out {
		free -= size
	}

	if free <= 0 {
		return out
	}

	for i, def := range defs {
		if def.max.kind == trackAuto {
			out[i] += free / float64(autoTracks)
		}
	}

	return out
}

// growSpannedColumns raises the max-content size of the columns under an item
// over several of them, so that together they can hold it (CSS Grid L1 §11.5.1).
// The columns that grow with their content take equal parts of what is missing.
// An item over an fr column needs nothing: that one takes the free space.
//
// shortcut: items are taken in their order, not those over fewer columns first,
// and their min-content size does not count, as before.
func growSpannedColumns(
	eng *engine, placed []gridCell, defs []gridTrackDef, intrinsics []trackIntrinsic, contentW, gap float64,
) {
	definite := contentW >= 0 && !math.IsInf(contentW, 0)

	// A percentage width counts as auto here, as in measureTrackIntrinsicsPlaced.
	wasIndefinite := eng.imgCBIndefinite
	eng.imgCBIndefinite = true

	defer func() { eng.imgCBIndefinite = wasIndefinite }()

	for _, cell := range placed {
		end := cell.col + cell.colSpan
		if cell.n == nil || cell.colSpan < 2 || cell.col < 0 || end > len(defs) || end > len(intrinsics) {
			continue
		}

		_, missing := eng.trackKidContribution(cell.n, true)
		missing -= gap * float64(cell.colSpan-1)
		growing := 0

		for i := cell.col; i < end; i++ {
			switch defs[i].max.kind {
			case trackFr:
				missing = 0
			case trackAuto, trackMaxContent:
				growing++

				missing -= max(intrinsics[i].maxContent, resolveTrackSide(defs[i].min, contentW, definite, eng, intrinsics[i], true))
			default:
				missing -= resolveTrackSide(defs[i].max, contentW, definite, eng, intrinsics[i], false)
			}
		}

		if missing <= 0 || growing == 0 {
			continue
		}

		for i := cell.col; i < end; i++ {
			if defs[i].max.kind == trackAuto || defs[i].max.kind == trackMaxContent {
				intrinsics[i].maxContent += missing / float64(growing)
			}
		}
	}
}

// resolveTrackSide resolves one min or max track size.
// pctSentinel: trackFixed with val < 0 stores -percent.
func resolveTrackSide(
	size gridTrackSize,
	contentSize float64,
	definite bool,
	eng *engine,
	intr trackIntrinsic,
	isMin bool,
) float64 {
	switch size.kind {
	case trackUnknown:
		// Zero-value size: never produced by parseTrackSize; resolves to zero.
		return 0
	case trackFixed:
		return resolveTrackFixedSide(size, contentSize, definite, eng, isMin)
	case trackFr:
		if isMin {
			return 0
		}

		return math.Inf(1)
	case trackMinContent:
		return intr.minContent
	case trackMaxContent:
		return intr.maxContent
	case trackAuto:
		if isMin {
			return intr.minContent // auto min ~= min-content lite
		}

		return math.Inf(1)
	case trackCalc:
		return resolveTrackCalcSide(size.expr, contentSize, definite, eng)
	case trackFitContent:
		lim := resolveTrackFitContentLimit(size.expr, contentSize, definite, eng)
		if isMin {
			return intr.minContent
		}

		if intr.maxContent <= 0 {
			return intr.minContent
		}

		return min(intr.maxContent, max(intr.minContent, lim))
	}

	return 0
}

// resolveTrackCalcSide evaluates a calc()/min()/max()/clamp() or viewport
// length track side against the definite container size and viewport.
func resolveTrackCalcSide(expr string, contentSize float64, definite bool, eng *engine) float64 {
	scale := 1.0
	vpW, vpH := 0.0, 0.0
	if eng != nil {
		if eng.scale > 0 {
			scale = eng.scale
		}

		vpW = ptToPx(eng.opts.Width)
		vpH = ptToPx(eng.opts.Height)
	}

	pctPx := 0.0
	if definite && contentSize > 0 {
		pctPx = ptToPx(contentSize / scale)
	}

	px, ok := css.EvalMath(expr, css.MathEnv{
		FontSizePx: ptToPx(trackDefaultFontPt),
		PercentPx:  pctPx,
		ViewportW:  vpW,
		ViewportH:  vpH,
	})
	if !ok || px < 0 {
		return 0
	}

	pt := pxToPt(px)
	if eng != nil {
		return eng.scalePt(pt)
	}

	return pt
}

// resolveTrackFitContentLimit resolves the argument of fit-content(<len|%>).
func resolveTrackFitContentLimit(expr string, contentSize float64, definite bool, eng *engine) float64 {
	parsed := parseTrackSize(expr)

	return resolveTrackSide(parsed, contentSize, definite, eng, trackIntrinsic{}, false)
}

// resolveTrackFixedSide resolves a fixed (or percentage) track side.
// Percentage: cyclic honesty - indefinite container -> auto (0 min / inf max).
func resolveTrackFixedSide(size gridTrackSize, contentSize float64, definite bool, eng *engine, isMin bool) float64 {
	if size.val < 0 {
		if !definite || contentSize < 0 {
			if isMin {
				return 0
			}

			return math.Inf(1)
		}

		pct := -size.val

		return contentSize * pct / oneHundred
	}

	if eng != nil {
		return eng.scalePt(size.val)
	}

	return size.val
}
