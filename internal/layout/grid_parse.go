package layout

import (
	"strconv"
	"strings"

	"github.com/chinmay-sawant/blinkless/internal/css"
)

// --- Track parsing (minmax / fr / intrinsic) --------------------------------

// trackSizeKind names one CSS grid track sizing keyword. trackUnknown is the
// zero value: a gridTrackSize that was never assigned a kind means "no
// resolved size", so every producer (parseTrackSize and friends) assigns an
// explicit member.
type trackSizeKind int

const (
	trackUnknown trackSizeKind = iota
	trackFixed
	trackFr
	trackAuto
	trackMinContent
	trackMaxContent
	trackCalc
	trackFitContent
)

// gridTrackSize is one side of a track (min or max).
type gridTrackSize struct {
	kind trackSizeKind
	val  float64 // pt for fixed (pre-scale raw pt), or fr coefficient
	expr string  // raw calc()/min()/max()/clamp() or fit-content() limit expression
}

// gridTrackDef is minmax(min, max); a bare size is stored as minmax(size, size)
// except fr -> minmax(auto, fr) per CSS Grid.
type gridTrackDef struct {
	min, max gridTrackSize
}

func flexibleTrack() gridTrackDef {
	return gridTrackDef{
		min: gridTrackSize{kind: trackAuto},
		max: gridTrackSize{kind: trackFr, val: 1},
	}
}

// parseGridTrackFixedMins returns fixed (non-fr) track sizes as minimums for
// auto-height grids. fr / unknown / intrinsic tracks yield 0.
func parseGridTrackFixedMins(raw string, eng *engine) []float64 {
	defs := parseGridTrackDefs(raw)
	if len(defs) == 0 {
		return nil
	}

	out := make([]float64, len(defs))

	for i, d := range defs {
		if d.min.kind == trackFixed {
			out[i] = eng.scalePt(d.min.val)
		}
	}

	return out
}

// parseGridTracks parses grid-template-columns/rows into resolved lengths.
// columnGap is subtracted from contentW before distributing fr tracks so
// (n tracks + n-1 gaps) fit the content box. Supports minmax(), fr, lengths,
// %, auto, min-content, max-content (intrinsics default to 0 without measure).
func parseGridTracks(raw string, contentW, columnGap float64, eng *engine) []float64 {
	defs := parseGridTrackDefs(raw)
	if len(defs) == 0 {
		return nil
	}

	return resolveGridTrackSizes(defs, contentW, columnGap, eng, nil)
}

// parseGridTrackDefs tokenizes and expands repeat()/minmax() into track defs.
func parseGridTrackDefs(raw string) []gridTrackDef {
	raw = strings.TrimSpace(raw)
	if raw == "" || strings.EqualFold(raw, cssDisplayNone) || strings.EqualFold(raw, "masonry") {
		return nil
	}

	raw = expandRepeatFunctions(raw)

	toks := tokenizeGridTracks(raw)
	if len(toks) == 0 {
		return nil
	}

	out := make([]gridTrackDef, 0, len(toks))
	for _, t := range toks {
		out = append(out, parseOneTrackDef(t))
	}

	return out
}

// Grid repeat expansion bounds. One repeat() is at most 63 copies. Nested
// repeat() multiplies, so the pass count and the output size stop a short
// source from becoming millions of tracks before placement runs.
const (
	maxRepeatPasses = 128
	maxRepeatBytes  = 256 << 10
)

// expandRepeatFunctions replaces repeat(N, <track-list>) with N copies.
// Input that would expand past the pass or byte budget is returned unchanged,
// so the track parser sees the original repeat() text instead of a huge list.
func expandRepeatFunctions(raw string) string {
	original := raw

	for range maxRepeatPasses {
		next, ok := expandOneRepeat(raw)
		if !ok {
			return raw
		}

		if len(next) > maxRepeatBytes {
			return original
		}

		raw = next
	}

	return original
}

// expandOneRepeat replaces the first repeat() call. ok is false when the
// text has no further valid repeat, and the caller keeps raw as it stands.
func expandOneRepeat(raw string) (string, bool) {
	idx := css.IndexASCIIFold(raw, "repeat(")

	if idx < 0 {
		return raw, false
	}

	start := idx + len("repeat(")
	end := findMatchingParen(raw, start-1)

	if end < 0 {
		return raw, false
	}

	parts := splitTopLevelComma(raw[start:end])
	if len(parts) != two {
		return raw, false
	}

	count, err := strconv.Atoi(strings.TrimSpace(parts[0]))
	if err != nil || count <= 0 || count >= 64 {
		return raw, false
	}

	track := strings.TrimSpace(parts[1])

	var expanded strings.Builder

	expanded.WriteString(raw[:idx])

	for i := range count {
		if i > 0 {
			expanded.WriteByte(' ')
		}

		expanded.WriteString(track)
	}

	expanded.WriteString(raw[end+1:])

	return expanded.String(), true
}

func findMatchingParen(s string, openIdx int) int {
	depth := 0

	for idx := openIdx; idx < len(s); idx++ {
		switch s[idx] {
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				return idx
			}
		}
	}

	return -1
}

func splitTopLevelComma(cssSheet string) []string {
	return splitParenArgs(cssSheet)
}

// isTrackWhitespace reports CSS whitespace between grid track tokens.
func isTrackWhitespace(c byte) bool {
	return c == ' ' || c == '\t' || c == '\n' || c == '\r'
}

// tokenizeGridTracks splits on whitespace while keeping function calls intact
// and skipping bracketed [line names] tokens.
func tokenizeGridTracks(raw string) []string {
	toks := make([]string, 0, 4)
	depth := 0
	bracketDepth := 0
	start := -1

	for i := range len(raw) {
		ch := raw[i]

		switch {
		case ch == '[' && depth == 0:
			if start >= 0 && bracketDepth == 0 {
				toks = append(toks, raw[start:i])
				start = -1
			}

			bracketDepth++
		case ch == ']' && depth == 0 && bracketDepth > 0:
			bracketDepth--
		case bracketDepth > 0:
			continue
		case ch == '(':
			if start < 0 {
				start = i
			}

			depth++
		case ch == ')':
			if start < 0 {
				start = i
			}

			if depth > 0 {
				depth--
			}
		case isTrackWhitespace(ch) && depth == 0:
			if start >= 0 {
				toks = append(toks, raw[start:i])
				start = -1
			}
		default:
			if start < 0 {
				start = i
			}
		}
	}

	if start >= 0 {
		toks = append(toks, raw[start:])
	}

	return toks
}

func parseOneTrackDef(tok string) gridTrackDef {
	tok = strings.TrimSpace(tok)
	lower := strings.ToLower(tok)

	if strings.HasPrefix(lower, "minmax(") && strings.HasSuffix(tok, ")") {
		inner := tok[len("minmax(") : len(tok)-1]

		parts := splitTopLevelComma(inner)
		if len(parts) == two {
			minS := parseTrackSize(strings.TrimSpace(parts[0]))
			maxS := parseTrackSize(strings.TrimSpace(parts[1]))
			// Spec: if max < min for fixed/fixed, use min for both (lite).
			if minS.kind == trackFixed && maxS.kind == trackFixed &&
				minS.val >= 0 && maxS.val >= 0 && maxS.val < minS.val {
				maxS = minS
			}

			return gridTrackDef{min: minS, max: maxS}
		}
	}

	if strings.HasPrefix(lower, "fit-content(") && strings.HasSuffix(tok, ")") {
		inner := strings.TrimSpace(tok[len("fit-content(") : len(tok)-1])

		return gridTrackDef{
			min: gridTrackSize{kind: trackAuto},
			max: gridTrackSize{kind: trackFitContent, expr: inner},
		}
	}

	size := parseTrackSize(tok)
	if size.kind == trackFr {
		return gridTrackDef{
			min: gridTrackSize{kind: trackAuto},
			max: size,
		}
	}

	return gridTrackDef{min: size, max: size}
}

func gridAutoTrackDef(raw string) gridTrackDef {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return flexibleTrack()
	}

	lower := strings.ToLower(raw)
	if lower == "auto" {
		return gridTrackDef{
			min: gridTrackSize{kind: trackAuto},
			max: gridTrackSize{kind: trackAuto},
		}
	}

	if size, ok := parseFrSize(lower); ok {
		return gridTrackDef{min: gridTrackSize{kind: trackAuto}, max: size}
	}

	def := parseOneTrackDef(raw)
	if def.min.kind == trackFixed || def.max.kind == trackFr || def.min.kind == trackAuto ||
		def.min.kind == trackCalc || def.max.kind == trackCalc || def.max.kind == trackFitContent {
		return def
	}

	return flexibleTrack()
}

// parseFrSize parses a "Nfr" track size; ok=false when tok is not fr.
func parseFrSize(tok string) (gridTrackSize, bool) {
	lower := strings.ToLower(tok)
	if !strings.HasSuffix(lower, "fr") {
		return gridTrackSize{}, false
	}

	v, ok := parseFiniteFloat(strings.TrimSuffix(lower, "fr"))
	if !ok || v <= 0 {
		v = 1
	}

	return gridTrackSize{kind: trackFr, val: v}, true
}

// parseTrackPct parses a percentage track size into the negative fixed
// sentinel used by resolveTrackSide; ok=false when tok is not a valid %.
func parseTrackPct(tok string) (gridTrackSize, bool) {
	if !strings.HasSuffix(tok, "%") {
		return gridTrackSize{}, false
	}

	pct, ok := parseFiniteFactor(strings.TrimSuffix(tok, "%"))
	if !ok {
		return gridTrackSize{}, false
	}

	return gridTrackSize{kind: trackFixed, val: -pct}, true
}

func parseTrackSize(tok string) gridTrackSize {
	tok = strings.TrimSpace(tok)

	lower := strings.ToLower(tok)
	switch lower {
	case overflowAuto:
		return gridTrackSize{kind: trackAuto}
	case "min-content":
		return gridTrackSize{kind: trackMinContent}
	case "max-content":
		return gridTrackSize{kind: trackMaxContent}
	}

	if size, ok := parseFrSize(lower); ok {
		return size
	}

	if isCSSMathFunc(lower) {
		return gridTrackSize{kind: trackCalc, expr: tok}
	}

	if isTrackViewportLength(lower) {
		return gridTrackSize{kind: trackCalc, expr: "calc(" + tok + ")"}
	}

	if val, ok := lengthBox(tok, trackDefaultFontPt, 0, overflowAuto); ok && val >= 0 {
		// Percentages are re-resolved in resolveGridTrackSizes against the
		// definite container; store raw % as a sentinel via kind+val.
		if pctSize, ok := parseTrackPct(tok); ok {
			return pctSize
		}

		return gridTrackSize{kind: trackFixed, val: val}
	}

	return gridTrackSize{kind: trackAuto}
}

// isTrackViewportLength reports whether a lowercased track token uses a
// viewport-relative length unit that must resolve at layout time.
func isTrackViewportLength(lower string) bool {
	for _, unit := range []string{"vw", "vh", "dvh", "svh", "lvh", "vmin", "vmax"} {
		if num, ok := strings.CutSuffix(lower, unit); ok {
			if _, valid := parseFiniteFloat(num); valid {
				return true
			}
		}
	}

	return false
}

// --- Areas + auto-flow placement (kept separate from track parsing) ---------

// gridAreaRect is a 0-based rectangle covering a named template area.
type gridAreaRect struct {
	row, col, rowSpan, colSpan int
}

// gridTemplateAreasMap holds the parsed grid-template-areas name -> rect map.
type gridTemplateAreasMap struct {
	names      map[string]gridAreaRect
	rows, cols int
}

// parseGridTemplateAreas parses quoted area rows into a name map.
// Tokens "none", ".", and empty cells are holes (no name).
func parseGridTemplateAreas(raw string) gridTemplateAreasMap {
	raw = strings.TrimSpace(raw)

	if raw == "" || strings.EqualFold(raw, cssDisplayNone) {
		return gridTemplateAreasMap{}
	}

	// Collect quoted strings: "a b" "c d" or 'a b'
	rows := collectGridAreaRows(raw)
	if len(rows) == 0 {
		return gridTemplateAreasMap{}
	}

	var out gridTemplateAreasMap
	out.rows = len(rows)
	for _, r := range rows {
		if len(r) > out.cols {
			out.cols = len(r)
		}
	}

	// Pad short rows with "." so indexing is safe.
	for i := range rows {
		for len(rows[i]) < out.cols {
			rows[i] = append(rows[i], ".")
		}
	}

	out.names = accumulateGridAreaBounds(rows)

	return out
}

// collectGridAreaRows extracts the quoted template-area rows from raw text.
func collectGridAreaRows(raw string) [][]string {
	var rows [][]string

	for idx := 0; idx < len(raw); {
		for idx < len(raw) && isTrackWhitespace(raw[idx]) {
			idx++
		}

		if idx >= len(raw) {
			break
		}

		quote := raw[idx]
		if quote != '"' && quote != '\'' {
			// Unquoted token - skip (invalid lite)
			idx = skipGridUnquotedToken(raw, idx)

			continue
		}

		cell, nextIdx := scanGridAreaCell(raw, idx, quote)
		idx = nextIdx

		toks := strings.Fields(cell)
		if len(toks) == 0 {
			continue
		}

		rows = append(rows, toks)
	}

	return rows
}

// skipGridUnquotedToken advances past an unquoted template-area token.
func skipGridUnquotedToken(raw string, idx int) int {
	for idx < len(raw) && raw[idx] != ' ' && raw[idx] != '\t' && raw[idx] != '"' && raw[idx] != '\'' {
		idx++
	}

	return idx
}

// scanGridAreaCell advances to the closing quote and returns the cell text
// plus the index just past the closing quote.
func scanGridAreaCell(raw string, idx int, quote byte) (string, int) {
	idx++
	start := idx

	for idx < len(raw) && raw[idx] != quote {
		idx++
	}

	cell := raw[start:idx]

	if idx < len(raw) {
		idx++ // closing quote
	}

	return cell, idx
}

// gridAreaBounds tracks the running bounds of one named template area.
type gridAreaBounds struct {
	r0, c0, r1, c1 int
	seen           bool
}

// accumulateGridAreaBounds folds each area name onto its bounding rectangle.
func accumulateGridAreaBounds(rows [][]string) map[string]gridAreaRect {
	acc := map[string]*gridAreaBounds{}

	for runic, row := range rows {
		for child, name := range row {
			if name == "." || strings.EqualFold(name, cssDisplayNone) {
				continue
			}

			cur := acc[name]
			if cur == nil {
				acc[name] = &gridAreaBounds{r0: runic, c0: child, r1: runic, c1: child, seen: true}

				continue
			}

			extendGridAreaBounds(cur, runic, child)
		}
	}

	out := make(map[string]gridAreaRect, len(acc))
	for name, b := range acc {
		out[name] = gridAreaRect{
			row:     b.r0,
			col:     b.c0,
			rowSpan: b.r1 - b.r0 + 1,
			colSpan: b.c1 - b.c0 + 1,
		}
	}

	return out
}

// extendGridAreaBounds grows a bounds rect to include (row, col).
func extendGridAreaBounds(cur *gridAreaBounds, runic, child int) {
	if runic < cur.r0 {
		cur.r0 = runic
	}

	if runic > cur.r1 {
		cur.r1 = runic
	}

	if child < cur.c0 {
		cur.c0 = child
	}

	if child > cur.c1 {
		cur.c1 = child
	}
}

// resolveNamedGridArea looks up a custom-ident in the areas map.
func resolveNamedGridArea(areas gridTemplateAreasMap, name string) (gridAreaRect, bool) {
	if areas.names == nil {
		return gridAreaRect{}, false
	}

	rect, ok := areas.names[name]

	return rect, ok
}
