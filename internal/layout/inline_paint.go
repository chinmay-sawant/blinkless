package layout

import (
	"math"
	"strconv"
	"strings"

	pdf "github.com/chinmay-sawant/blinkless/internal/fonts"
)

const (
	textOverflowEllipsis = "ellipsis"
	emphasisStyleFilled  = "filled"
	inlineStyleNone      = "none"

	fallbackAscentRatio  = 0.8
	fallbackDescentRatio = 0.2

	emptyRunEpsilon = 0.01

	lineThroughOffsetRatio = 0.3

	underlineWidthRatio = 0.05
	underlineMinWidth   = 0.25
	underlineMaxWidth   = 0.45
	underlineYTolerance = 0.5
	skipInkGapPadRatio  = 1.5

	dashLenRatio = 4
	dashGapRatio = 2.8
	dotGapRatio  = 2.5
	minDotGap    = 2.5
	wavyAmpRatio = 1.2
	minWavyAmp   = 0.8
	maxWavyAmp   = 1.8
	wavySegRatio = 2.6

	minVisibleSeg = 0.2

	// maxDecorationSteps caps dash, dot, and wave pieces on one decoration.
	// letter-spacing and tab-size can stretch a run far past the page, and
	// each step emits an op. 1024 matches the background tile cap.
	maxDecorationSteps = 1024

	emphasisDotRatio = 0.18
	minEmphasisDot   = 1.1
	maxEmphasisDot   = 2.4
	emphasisUnderGap = 1.2

	emphasisOpenStrokeWidth = 0.4

	minEllipsisAvail = 10

	tabSpaceRatio = 0.25

	shadowBlurRatio    = 0.3
	shadowOpacityFloor = 0.2

	fallbackAdvanceRatio = 0.5
	fallbackMinAdvance   = 6.0
)

// undRun accumulates one continuous underline stroke across adjacent
// same-href (or same-decoration) runs on a line. Multi-face items already
// share one span; this also merges bold/italic/nested chunks and skips
// whitespace-only runs so dense reference lists (wrapped archive.org URLs) do
// not paint a forest of short double-rules.
type undRun struct {
	active    bool
	x, y, w   float64
	uw        float64
	r, g, b   float64
	href      string
	hasHref   bool
	style     string
	blendMode string
	group     *BlendGroup
}

// flush emits the accumulated underline stroke, if any.
func (u *undRun) flush(e *engine) {
	if u.active && u.w > 0.01 {
		col := [3]float64{u.r, u.g, u.b}
		prevBlend, prevGroup := e.blendMode, e.blendGroup
		e.blendMode, e.blendGroup = u.blendMode, u.group
		switch strings.ToLower(strings.TrimSpace(u.style)) {
		case "dashed":
			e.emitDashedLine(u.x, u.y, u.w, u.uw, col)
		case "dotted":
			e.emitDottedLine(u.x, u.y, u.w, u.uw, col)
		case "wavy":
			e.emitWavyLine(u.x, u.y, u.w, u.uw, col)
		case "double":
			e.emitDoubleLine(u.x, u.y, u.w, u.uw, col)
		default:
			e.add(Op{
				Kind: OpLine, X: u.x, Y: u.y, W: u.w, H: 0,
				Width: u.uw, R: u.r, G: u.g, B: u.b,
			})
		}
		e.blendMode = prevBlend
		e.blendGroup = prevGroup
	}

	*u = undRun{}
}

// emitInlineBlock relocates a block-in-inline box onto the current line and
// returns the updated x cursor.
func (e *engine) emitInlineBlock(
	boxNode *box, item *inlineItem, leftX, lineY, lineH, baseline, justifyGap float64,
	gapAfter bool, und *undRun,
) float64 {
	und.flush(e)

	leftX = e.placeInlineBlock(boxNode, item, leftX, lineY, lineH, baseline)

	leftX += item.blockBox.w + item.marginR
	if gapAfter && isJustifyGapAfter(*item) {
		leftX += justifyGap
	}

	return leftX
}

// placeInlineBlock moves a block-in-inline box onto its line position and
// attaches it to the parent, without painting anything. The hidden-item path
// shares it so a visibility toggle keeps the box tree while skipping paint.
func (e *engine) placeInlineBlock(
	boxNode *box, item *inlineItem, leftX, lineY, lineH, baseline float64,
) float64 {
	dx, dy := e.inlineBlockPlacementDelta(item, leftX, lineY, lineH, baseline)
	e.shiftBoxOps(item.blockBox, dx, dy)
	item.blockBox.x += dx
	item.blockBox.y += dy
	// Attach to parent so paint-time transforms/opacity stamp the subtree.
	if boxNode != nil {
		boxNode.children = append(boxNode.children, item.blockBox)
	}

	return leftX
}

// emitInlineText paints the face runs of one text item and returns the
// updated x cursor.
func (e *engine) emitInlineText(
	boxNode *box, item *inlineItem, leftX, baseline, justifyGap float64,
	gapAfter bool, und *undRun,
) float64 {
	child := item.style.Color
	primary := e.faceFor(item.style)
	if primary == nil {
		primary = e.font
	}

	size := usedFontSize(item.style, primary) * e.scale
	ascent, descent, allPrimary := e.inlineFontMetricsWithPrimary(item.text, item.style, primary)

	if ascent+descent < size*0.5 {
		// Fallback when font metrics are missing — keep hit targets usable.
		ascent = size * fallbackAscentRatio
		descent = size * fallbackDescentRatio
	}

	chromeLeft, chromeRight := 0.0, 0.0
	if item.chrome {
		chromeLeft, chromeRight = e.itemChromeLR(item)
	}

	contentWidth := item.w - chromeLeft - chromeRight
	if contentWidth < 0 {
		contentWidth = 0
	}

	if item.chrome {
		e.paintInlineDecorationBreak(item, leftX, baseline, ascent, descent, contentWidth)
	}

	leftX += chromeLeft

	if _, ok := textOverflowMarker(item.style.inlineText().TextOverflow); ok {
		prevText := item.text
		e.applyEllipsis(item)
		if item.text != prevText {
			allPrimary = primary != nil && faceRunAllPrimary(item.text, primary)
		}
	}

	// text-overflow:fade (text_lines_tail.go): truncate at the avail edge with
	// no marker; the faded emitter ramps alpha over the last two em.
	faded := item.style.inlineText().TextOverflow == textOverflowFadeKeyword && e.applyTextOverflowFade(item)

	runStart := leftX

	// Apply vertical-align <length> for text spans: positive raises.
	shiftedBaseline := baseline
	if item.style != nil {
		shiftedBaseline -= e.scalePt(e.effectiveVerticalAlignShiftInBox(item.style, boxNode))
	}

	textBaseline := shiftedBaseline

	if isVerticalWritingMode(item.style.positioning().WritingMode) {
		// A rotated run uses the baseline as its vertical start. The normal
		// horizontal baseline already includes ascent, which would otherwise
		// push vertical labels down by one ascent before rotation.
		textBaseline -= ascent
	}

	var runSpan float64

	if faded {
		leftX, runSpan = e.emitFadedTextRuns(item, leftX, textBaseline, size, ascent, descent)
	} else {
		leftX, runSpan = e.emitTextRunsKnown(item, primary, allPrimary, leftX, textBaseline, shiftedBaseline, size, ascent, descent)
	}

	// Decorations: one stroke per logical link run on this line (not per
	// face-run / nested style chunk). Thin stroke ~5% em, clamped for
	// dense reference print (min 0.25pt, max 0.45pt). Cascade wins:
	// text-decoration:none stays none; --print-link-underline sets
	// underline after cascade when operators want a visible link underline.
	e.paintDecoration(item, runStart, runSpan, size, ascent, descent, shiftedBaseline, child, und)
	e.paintEmphasis(item, runStart, runSpan, shiftedBaseline, ascent, descent, size)

	leftX += chromeRight + item.marginR
	if gapAfter && isJustifyGapAfter(*item) {
		leftX += justifyGap
	}

	return leftX
}

// emitInlineFaceRuns paints the primary face run (or the per-face fallback
// runs) of one text item and returns the updated x cursor and total span.
func (e *engine) emitInlineFaceRuns(
	item *inlineItem, leftX, textBaseline, size, ascent, descent float64,
) (float64, float64) {
	var runSpan float64

	if run, ok := e.primaryFaceRun(item.text, item.style); ok {
		e.emitInlineTextRun(item, run, leftX, textBaseline, size, ascent, descent)
		leftX += run.w
		runSpan = run.w

		return leftX, runSpan
	}

	for _, run := range e.splitTextByFace(item.text, item.style) {
		e.emitInlineTextRun(item, run, leftX, textBaseline, size, ascent, descent)
		leftX += run.w
		runSpan += run.w
	}

	return leftX, runSpan
}

// emitInlineFaceRunsKnown is emitInlineFaceRuns when the caller already
// resolved primary and verified faceRunAllPrimary during inlineFontMetrics,
// avoiding a duplicate faceFor and sharedTextCoverage lock per text op.
func (e *engine) emitInlineFaceRunsKnown(
	item *inlineItem, primary *pdf.Font, allPrimary bool, leftX, textBaseline, size, ascent, descent float64,
) (float64, float64) {
	if allPrimary && item.text != "" && item.style != nil {
		run := e.buildPrimaryFaceRun(item.text, item.style, primary)
		e.emitInlineTextRun(item, run, leftX, textBaseline, size, ascent, descent)

		return leftX + run.w, run.w
	}

	return e.emitInlineFaceRuns(item, leftX, textBaseline, size, ascent, descent)
}

func writingModeRotate(mode string) float64 {
	if isVerticalWritingMode(mode) {
		return -90
	}

	return 0
}

// inlineRunRotation returns the text matrix rotation for one run. Horizontal
// writing modes never rotate. In vertical writing modes:
//   - text-orientation:upright draws glyphs upright (0 degrees)
//   - text-combine-upright combines a whole digit run into one upright cell
//   - mixed and sideways keep the existing rotated run (-90 degrees)
//
// Subset: there is no per-character orientation pass and no scaled combine
// cell, so a combined run is painted upright at its normal font size.
func inlineRunRotation(sty *ResolvedStyle, text string) float32 {
	if sty == nil || !isVerticalWritingMode(sty.positioning().WritingMode) {
		return 0
	}

	switch strings.ToLower(strings.TrimSpace(sty.inlineText().TextOrientation)) {
	case textOrientationUpright:
		return 0
	case textOrientationSideways:
		return float32(writingModeRotate(sty.positioning().WritingMode))
	default:
		if isGlyphOrientationVerticalUpright(sty) || combinesUpright(sty.inlineText().TextCombineUpright, text) {
			return 0
		}

		return float32(writingModeRotate(sty.positioning().WritingMode))
	}
}

func isGlyphOrientationVerticalUpright(sty *ResolvedStyle) bool {
	if sty == nil {
		return false
	}

	switch strings.ToLower(strings.TrimSpace(sty.declared().GlyphOrientationVertical)) {
	case "0", "0deg":
		return true
	default:
		return false
	}
}

// combinesUpright reports whether text-combine-upright combines this run.
// Subset: the engine paints one op per run, so the whole run combines when
// "all" is set or when it is all digits within the "digits N" cap. Mixed
// digit/letter runs and over-cap digit runs stay rotated.
func combinesUpright(mode, text string) bool {
	low := strings.ToLower(strings.TrimSpace(mode))
	if low == columnSpanAll {
		return text != ""
	}

	if !strings.HasPrefix(low, "digits ") {
		return false
	}

	limit, err := strconv.Atoi(strings.TrimSpace(strings.TrimPrefix(low, "digits ")))
	if err != nil || limit < 1 {
		return false
	}

	digits := 0

	for _, r := range text {
		if r < '0' || r > '9' {
			return false
		}

		digits++
	}

	return digits > 0 && digits <= limit
}

func (e *engine) emitInlineTextRun(
	item *inlineItem,
	run faceRun,
	leftX, baseline, size, ascent, descent float64,
) {
	child := item.style.Color
	// Op.Text stays source text (soft hyphens stripped). CSS text-transform is
	// carried on opExtra and applied at paint/measure time, matching pre-87.4.
	raw := stripSoftHyphens(run.text)
	// The primary-face path stores the post-transform paint string at run
	// construction; reuse it instead of transforming again. Multi-face runs
	// carry none and transform here as before.
	shaped := run.paint
	if shaped == "" {
		shaped = transformInlineText(raw, item.style.inlineText().TextTransform)
	}
	if runs, active := synthesizeSmallCapsRuns(item.style, shaped); active {
		e.emitInlineSmallCapsRun(item, run, runs, leftX, baseline, size, ascent, descent)
		return
	}
	paintSize := size
	paintBaseline := baseline
	if posScale, posShift := synthesizePositionAdjust(item.style, paintSize); posScale != 1 || posShift != 0 {
		paintSize *= posScale
		paintBaseline += posShift
	}
	widthScale := fontWidthScale(item.style)
	textWidth := run.w
	if shaped != run.text || paintSize != size {
		textWidth = e.measureTextFace(shaped, item.style) * (paintSize / size)
	}

	textX := leftX
	textDelta := textWidth - run.w
	switch item.style.TextAlign {
	case floatRight:
		textX -= textDelta
	case fxCenter:
		textX -= textDelta / two
	}

	if item.style.inlineText().TextShadowSet {
		e.emitTextShadowRuns(item, run, textX, paintBaseline, textWidth, paintSize, descent)
	}

	letterSpacing := item.style.inlineText().LetterSpacing * e.scale
	rotateDeg := e.noteRotatedRun(item, run, textWidth)
	if widthScale != 1 && rotateDeg != 0 {
		letterSpacing *= widthScale
	}

	textOp := decorateTextOp(Op{
		Kind: OpText, X: textX, Y: paintBaseline, W: textWidth, H: item.h,
		Text: raw, Font: run.face, Size: paintSize,
		InkDescent:    descent,
		LetterSpacing: letterSpacing,
		Bold:          item.style.FontWeight >= fontWeightBoldValue,
		R:             child[0], G: child[1], B: child[2],
		RotateDeg: rotateDeg,
	}, item.style)
	if widthScale != 1 && textOp.RotateDeg == 0 && !textOp.XformSet {
		textOp.setXform(Matrix2D{A: widthScale, D: 1})
	}

	textOp = textOp.withTextPaint(e, item.style, ascent, descent, item.lineTop, paintBaseline)
	textOp = textOp.withWordSpacing(item.style.inlineText().WordSpacing * e.scale)
	e.add(textOp)

	if item.href != "" {
		e.add((Op{
			Kind: OpLinkURI, X: textX, Y: baseline - ascent, W: textWidth,
			H: ascent + descent,
		}).withURI(item.href))
	}
}

// smallCapsPaintPiece is one positioned synthetic small-caps segment.
type smallCapsPaintPiece struct {
	text     string
	size     float64
	width    float64
	baseline float64
}

// emitInlineSmallCapsRun paints a single face run split into full-size
// capitals and scaled uppercase pairs, preserving each segment's advance and
// alignment.
func (e *engine) emitInlineSmallCapsRun(
	item *inlineItem, run faceRun, runs []smallCapsTextRun,
	leftX, baseline, size, ascent, descent float64,
) {
	pieces := make([]smallCapsPaintPiece, 0, len(runs))
	totalWidth := 0.0

	for _, segment := range runs {
		segmentSize := size * segment.scale
		paintSize := segmentSize
		paintBaseline := baseline

		if posScale, posShift := synthesizePositionAdjust(item.style, segmentSize); posScale != 1 || posShift != 0 {
			paintSize *= posScale
			paintBaseline += posShift
		}

		baseWidth := e.measurePlainTextWidth(segment.text, item.style, run.face, segmentSize)
		width := baseWidth
		if segmentSize > 0 && paintSize != segmentSize {
			width = baseWidth * (paintSize / segmentSize)
		}

		pieces = append(pieces, smallCapsPaintPiece{
			text: segment.text, size: paintSize, width: width, baseline: paintBaseline,
		})
		totalWidth += width
	}

	textX := leftX
	textDelta := totalWidth - run.w

	switch item.style.TextAlign {
	case floatRight:
		textX -= textDelta
	case fxCenter:
		textX -= textDelta / two
	}

	widthScale := fontWidthScale(item.style)
	letterSpacing := item.style.inlineText().LetterSpacing * e.scale
	rotateDeg := e.noteRotatedRun(item, run, totalWidth)
	if widthScale != 1 && rotateDeg != 0 {
		letterSpacing *= widthScale
	}

	if item.style.inlineText().TextShadowSet {
		cursor := textX

		for _, piece := range pieces {
			shadowRun := faceRun{text: piece.text, face: run.face, w: piece.width}
			e.emitTextShadowRuns(item, shadowRun, cursor, piece.baseline, piece.width, piece.size, descent)
			cursor += piece.width
		}
	}

	cursor := textX
	for _, piece := range pieces {
		textOp := decorateTextOp(Op{
			Kind: OpText, X: cursor, Y: piece.baseline, W: piece.width, H: item.h,
			Text: piece.text, Font: run.face, Size: piece.size,
			InkDescent:    descent,
			LetterSpacing: letterSpacing,
			Bold:          item.style.FontWeight >= fontWeightBoldValue,
			R:             item.style.Color[0], G: item.style.Color[1], B: item.style.Color[2],
			RotateDeg: rotateDeg,
		}, item.style)
		if widthScale != 1 && textOp.RotateDeg == 0 && !textOp.XformSet {
			textOp.setXform(Matrix2D{A: widthScale, D: 1})
		}

		textOp = textOp.withTextPaint(e, item.style, ascent, descent, item.lineTop, piece.baseline)
		textOp = textOp.withWordSpacing(item.style.inlineText().WordSpacing * e.scale)
		e.add(textOp)
		cursor += piece.width
	}

	if item.href != "" {
		e.add((Op{
			Kind: OpLinkURI, X: textX, Y: baseline - ascent, W: totalWidth,
			H: ascent + descent,
		}).withURI(item.href))
	}
}

// emitTextShadowRuns paints one soft text-shadow copy per collected shadow.
func (e *engine) emitTextShadowRuns(
	item *inlineItem, run faceRun, textX, baseline, textWidth, size, descent float64,
) {
	shadows := e.collectTextShadows(item.style)

	for _, shadow := range shadows {
		opacity := shadowOpacity(shadow.blur)

		shadowOp := decorateTextOp(Op{
			Kind: OpText, X: textX + shadow.x, Y: baseline + shadow.y, W: textWidth, H: item.h,
			Text: run.text, Font: run.face, Size: size,
			InkDescent:    descent,
			LetterSpacing: item.style.inlineText().LetterSpacing * e.scale,
			Bold:          item.style.FontWeight >= fontWeightBoldValue,
			R:             shadow.color[0], G: shadow.color[1], B: shadow.color[2],
			RotateDeg: inlineRunRotation(item.style, run.text),
		}, item.style)
		if opacity > 0 && opacity < 1 {
			shadowOp.setPaintOpacity(opacity)
		}

		shadowOp.detachExtra().TextShadow = true

		e.add(shadowOp)
	}
}

// shadowOpacity fades a text shadow with its blur radius: sharp shadows stay
// opaque and wide ones fade toward the floor so dense print stays legible.
func shadowOpacity(blur float64) float64 {
	if blur <= 0 {
		return 0
	}

	opacity := 1.0 / (1.0 + blur*shadowBlurRatio)
	if opacity < shadowOpacityFloor {
		opacity = shadowOpacityFloor
	}

	if opacity > 1 {
		opacity = 1
	}

	return opacity
}

// textDecorationSkipPolicy is the paint-time view of the text-decoration-skip
// longhands. Initial values resolve per CSS Text Decoration 4 even when the
// plumbing still stores the legacy "objects" keyword: skip-spaces "objects"
// resolves to "start end", skip-self/box to auto/none.
type textDecorationSkipPolicy struct {
	skipSpacesStart bool
	skipSpacesEnd   bool
	skipSpacesAll   bool
	skipSelfAll     bool
	noSkipSelf      bool
	skipBoxAll      bool
}

// resolveTextDecorationSkipPolicy reads TextDecorationSkipSelf, -Box, and
// -Spaces. Subset notes:
//   - skip-self controls ancestor decorations in the spec; this engine paints
//     decorations per item and does not propagate ancestor decorations, so
//     skip-all suppresses the item's own decoration and no-skip disables
//     space and ink skipping for it.
//   - skip-box:all breaks a continuous stroke at an item with inline chrome
//     (padding/border) instead of drawing across it; there are no ink bounds
//     to compute the full margin-box skip geometry.
func resolveTextDecorationSkipPolicy(sty *ResolvedStyle) textDecorationSkipPolicy {
	var policy textDecorationSkipPolicy

	if sty == nil {
		return policy
	}

	it := sty.inlineText()
	if it.TextDecorationSkipSelf == "" && it.TextDecorationSkipBox == "" && it.TextDecorationSkipSpaces == "" {
		return textDecorationSkipPolicy{
			skipSpacesStart: true,
			skipSpacesEnd:   true,
		}
	}

	switch strings.ToLower(strings.TrimSpace(it.TextDecorationSkipSelf)) {
	case "skip-all":
		policy.skipSelfAll = true
	case textDecorationSkipNoSkip:
		policy.noSkipSelf = true
	}

	if strings.EqualFold(strings.TrimSpace(it.TextDecorationSkipBox), columnSpanAll) {
		policy.skipBoxAll = true
	}

	spaces := strings.ToLower(strings.TrimSpace(it.TextDecorationSkipSpaces))
	if spaces == "" || spaces == "objects" {
		spaces = textDecorationSkipStartEnd
	}

	// Allocation-free token scan: strings.Fields allocated a slice per
	// decorated text item, which showed up as ~15 percent of 500-page
	// benchmark allocations. The field holds at most two keywords.
	for spaces != "" {
		spaces = strings.TrimLeft(spaces, " \t\r\n")
		if spaces == "" {
			break
		}

		tok := spaces
		if idx := strings.IndexAny(spaces, " \t\r\n"); idx >= 0 {
			tok, spaces = spaces[:idx], spaces[idx:]
		} else {
			spaces = ""
		}

		switch tok {
		case cssDisplayNone:
			return policy
		case columnSpanAll:
			policy.skipSpacesAll = true
		case fxStart:
			policy.skipSpacesStart = true
		case fxEnd:
			policy.skipSpacesEnd = true
		}
	}

	if policy.noSkipSelf {
		policy.skipSpacesAll = false
		policy.skipSpacesStart = false
		policy.skipSpacesEnd = false
	}

	if policy.skipSpacesAll {
		policy.skipSpacesStart = false
		policy.skipSpacesEnd = false
	}

	return policy
}

// decoSeg is one paintable decoration span on a text item, in canvas X.
type decoSeg struct {
	start, end float64
}

func (s decoSeg) width() float64 { return s.end - s.start }

// maxDecoSegs caps the per-item decoration segments held inline. A nowrap or
// pre run with more words than this keeps a continuous stroke across the
// overflow instead of allocating; decoration space skipping is best-effort
// for those runs.
const maxDecoSegs = 8

// decoSegSet is a fixed-capacity segment list returned by value so the paint
// hot path does not allocate per decorated text item.
type decoSegSet struct {
	segs [maxDecoSegs]decoSeg
	n    int
}

func (s *decoSegSet) add(start, end float64) {
	if s.n >= len(s.segs) {
		s.segs[len(s.segs)-1].end = end

		return
	}

	s.segs[s.n] = decoSeg{start: start, end: end}
	s.n++
}

func (s *decoSegSet) count() int { return s.n }

func (s *decoSegSet) get(i int) decoSeg { return s.segs[i] }

func (s *decoSegSet) expandChrome(left, right float64) {
	if s.n == 0 {
		return
	}

	s.segs[0].start -= left
	s.segs[s.n-1].end += right
}

// decorationSegments maps an item's text onto the spans its decoration lines
// cover after text-decoration-skip-spaces and text-decoration-inset. Spaces
// are skipped per the policy; inset trims the outer endpoints of the whole
// span (positive) or extends them (negative). Advances come from rune
// measurement, not glyph ink.
func (e *engine) decorationSegments(
	item *inlineItem, runStart, runSpan float64, policy textDecorationSkipPolicy, insetStart, insetEnd float64,
) decoSegSet {
	var none decoSegSet

	if item.text == "" || runSpan <= emptyRunEpsilon {
		return none
	}

	firstInk, lastInk := decorationInkBounds(item.text)
	if firstInk < 0 {
		return none
	}

	segs := e.decorationRuns(item, runStart, runSpan, firstInk, lastInk, policy)
	if segs.n == 0 {
		return segs
	}

	// Inset applies to the decoration as a whole: trim the first segment's
	// start and the last segment's end.
	segs.segs[0].start += insetStart
	segs.segs[segs.n-1].end -= insetEnd

	var out decoSegSet

	for i := range segs.n {
		if segs.segs[i].end-segs.segs[i].start > emptyRunEpsilon {
			out.add(segs.segs[i].start, segs.segs[i].end)
		}
	}

	return out
}

// decorationInkBounds returns the rune indexes of the first and last
// non-spacer runes, or -1 for the first when the text is all spacers.
func decorationInkBounds(text string) (int, int) {
	firstInk, lastInk := -1, -1

	idx := 0

	for _, r := range text {
		if !isDecorationSpacer(r) {
			if firstInk < 0 {
				firstInk = idx
			}

			lastInk = idx
		}

		idx++
	}

	return firstInk, lastInk
}

// decorationRuns walks the item's advances and accumulates the segments the
// decoration covers, flushing at every skipped spacer.
func (e *engine) decorationRuns(
	item *inlineItem, runStart, runSpan float64, firstInk, lastInk int, policy textDecorationSkipPolicy,
) decoSegSet {
	var segs decoSegSet

	spanEnd := runStart + runSpan
	cur := runStart
	segStart := -1.0

	idx := 0

	// One batched advance walk serves every spacer check in order; values
	// match sequential skipInkAdvance calls exactly.
	e.eachRuneAdvance(item.text, item.style, func(char rune, adv float64) bool {
		adv = decorationAdvance(item, adv, cur, spanEnd)

		if isDecorationSpacer(char) && skipDecorationSpacer(idx, firstInk, lastInk, policy) {
			segs.flush(&segStart, cur, spanEnd)

			cur += adv
			idx++

			return true
		}

		if segStart < 0 {
			segStart = cur
		}

		cur += adv
		idx++

		return true
	})

	segs.flush(&segStart, cur, spanEnd)

	return segs
}

// flush adds the pending segment from segStart to cur, clamped to spanEnd,
// and clears the pending start.
func (s *decoSegSet) flush(segStart *float64, cur, spanEnd float64) {
	if *segStart < 0 {
		return
	}

	end := cur
	if end > spanEnd {
		end = spanEnd
	}

	if end > *segStart {
		s.add(*segStart, end)
	}

	*segStart = -1
}

// decorationAdvance clamps one rune advance to the remaining span, falling
// back to the font size when the face reported none.
func decorationAdvance(item *inlineItem, adv, cur, spanEnd float64) float64 {
	if adv <= 0 {
		adv = item.style.FontSize * fallbackAdvanceRatio
		if adv <= 0 {
			adv = fallbackMinAdvance
		}
	}

	if cur+adv > spanEnd {
		adv = spanEnd - cur
	}

	if adv < 0 {
		return 0
	}

	return adv
}

// skipDecorationSpacer reports whether the spacer at rune index idx is
// skipped under the resolved policy.
func skipDecorationSpacer(idx, firstInk, lastInk int, policy textDecorationSkipPolicy) bool {
	switch {
	case policy.skipSpacesAll:
		return true
	case idx < firstInk:
		return policy.skipSpacesStart
	case idx > lastInk:
		return policy.skipSpacesEnd
	default:
		return false
	}
}

// isDecorationSpacer reports a CSS spacer for text-decoration-skip-spaces:
// Unicode Zs except U+202F NARROW NO-BREAK SPACE, plus the ASCII whitespace
// inline layout already treats as a run separator.
func isDecorationSpacer(r rune) bool {
	switch r {
	case ' ', '\t', '\n', '\r', '\u00A0':
		return true
	default:
		return false
	}
}

// paintDecoration draws the underline / line-through / overline strokes for one text
// item, extending the active underline run when the styling continues.
func (e *engine) paintDecoration(
	item *inlineItem, runStart, runSpan, size, ascent, descent, baseline float64,
	child [3]float64, und *undRun,
) {
	policy := resolveTextDecorationSkipPolicy(item.style)
	if policy.skipSelfAll {
		und.flush(e)

		return
	}

	// A visible border-bottom is already a link affordance (wiki
	// `.mw-body a:not(.image){border-bottom:1px solid #aaa}`). Skip the
	// CSS underline when a bottom border is already painted.
	hasBottomBorder := item.href != "" && inlineBorderVisible(item.style.borders().BorderBottom)
	wantUnderline := !hasBottomBorder && hasUnderline(item.style)
	wsOnly := strings.TrimSpace(item.text) == ""
	wantLineThrough := hasLineThrough(item.style)
	wantOverline := hasOverline(item.style)

	if runSpan <= emptyRunEpsilon {
		if !wantUnderline {
			und.flush(e)
		}

		return
	}

	if !wantUnderline && !wantLineThrough && !wantOverline {
		und.flush(e)

		return
	}

	decColor := child
	if item.style.inlineText().TextDecorationColorSet {
		decColor = item.style.inlineText().TextDecorationColor
	}

	uWidth := underlineStrokeWidth(size)
	if item.style.inlineText().TextDecorationThickness > 0 {
		uWidth = item.style.inlineText().TextDecorationThickness
	}

	underY := baseline + descent + size*0.22 + item.style.inlineText().TextUnderlineOffset +
		underlinePositionShift(item.style, size, descent)

	if wsOnly {
		// Do not start a decoration on whitespace-only, but extend an active
		// same-href underline across inter-word spaces.
		if wantUnderline {
			e.paintUnderline(item, runStart, runSpan, underY, uWidth, size, true, decColor, und)
		} else {
			und.flush(e)
		}

		return
	}

	// skip-box:all breaks a continuous stroke at an item with inline chrome
	// (padding/border) and keeps the stroke inside the text content; skip-box:none
	// extends the stroke across the inline box's padding and border.
	if item.chrome && policy.skipBoxAll {
		und.flush(e)
	}

	insetStart := e.scalePt(item.style.inlineText().TextDecorationInset)
	insetEnd := e.scalePt(textDecorationInsetEnd(item.style))
	segs := e.decorationSegments(item, runStart, runSpan, policy, insetStart, insetEnd)

	if segs.count() == 0 {
		// Every rune was a skipped spacer: nothing to paint.
		if !wantUnderline {
			und.flush(e)
		}

		return
	}

	if item.chrome && !policy.skipBoxAll {
		segs.expandChrome(e.itemChromeLR(item))
	}

	if wantUnderline {
		skipInk := strings.ToLower(strings.TrimSpace(item.style.inlineText().TextDecorationSkipInk))
		if policy.noSkipSelf {
			skipInk = cssDisplayNone
		}

		switch {
		case segs.count() > 1:
			// Spaces split the decoration; paint each word segment directly.
			und.flush(e)

			for i := range segs.count() {
				seg := segs.get(i)
				e.emitDecorationLineStyled(item.style, seg.start, underY, seg.width(), uWidth, decColor)
			}
		case skipInk == overflowAuto || skipInk == columnSpanAll:
			und.flush(e)
			e.paintUnderlineSkipInk(item, runStart, segs.get(0).start, segs.get(0).end, underY, uWidth, decColor)
		default:
			e.paintUnderline(item, segs.get(0).start, segs.get(0).width(), underY, uWidth, size, false, decColor, und)
		}
	} else {
		und.flush(e)
	}

	// Line-through and overline have no accumulator: per-item start/end space
	// trims would leave a gap at every word boundary, so those decorations
	// keep full spans unless the policy skips all spaces. Underlines heal
	// interior trims in the undRun accumulator, so they use the edge policy.
	bodyPolicy := policy
	bodyPolicy.skipSpacesStart = false
	bodyPolicy.skipSpacesEnd = false

	bodySegs := segs
	if !policy.skipSpacesAll {
		bodySegs = e.decorationSegments(item, runStart, runSpan, bodyPolicy, insetStart, insetEnd)
	}

	if wantLineThrough {
		strikeY := baseline - ascent*lineThroughOffsetRatio
		e.paintDecorationSegments(item.style, bodySegs, strikeY, uWidth, decColor)
	}

	if wantOverline {
		overlineY := baseline - ascent
		e.paintDecorationSegments(item.style, bodySegs, overlineY, uWidth, decColor)
	}
}

// hasUnderline reports whether cascade resolved an underline decoration.
// Struck-through / overlined links keep only those decorations; author
// text-decoration:none is honored (use --print-link-underline to force).
func hasUnderline(style *ResolvedStyle) bool {
	if style == nil {
		return false
	}

	if style.inlineText().TextDecoration == cssTextDecorationLineThrough {
		return false
	}

	if style.inlineText().TextDecoration == cssTextDecorationOverline || hasOverline(style) {
		return false
	}

	if style.inlineText().TextDecoration == cssTextDecorationUnderline {
		return true
	}

	return strings.Contains(strings.ToLower(style.inlineText().TextDecorationLine), "underline")
}

func hasOverline(style *ResolvedStyle) bool {
	if style == nil {
		return false
	}

	if style.inlineText().TextDecoration == cssTextDecorationOverline {
		return true
	}

	return strings.Contains(strings.ToLower(style.inlineText().TextDecorationLine), "overline")
}

func hasLineThrough(style *ResolvedStyle) bool {
	if style == nil {
		return false
	}

	if style.inlineText().TextDecoration == cssTextDecorationLineThrough {
		return true
	}

	return strings.Contains(strings.ToLower(style.inlineText().TextDecorationLine), "line-through")
}

// paintDecorationSegments strokes each segment of one decoration line at lineY
// using the item's text-decoration-style.
func (e *engine) paintDecorationSegments(
	sty *ResolvedStyle, segs decoSegSet, lineY, uWidth float64, col [3]float64,
) {
	for i := range segs.count() {
		seg := segs.get(i)
		e.emitDecorationLineStyled(sty, seg.start, lineY, seg.width(), uWidth, col)
	}
}

// emitDecorationLineStyled strokes one decoration line span with the item's
// text-decoration-style.
func (e *engine) emitDecorationLineStyled(
	sty *ResolvedStyle, startX, lineY, lineW, width float64, col [3]float64,
) {
	switch strings.ToLower(strings.TrimSpace(sty.inlineText().TextDecorationStyle)) {
	case "dashed":
		e.emitDashedLine(startX, lineY, lineW, width, col)
	case "dotted":
		e.emitDottedLine(startX, lineY, lineW, width, col)
	case "wavy":
		e.emitWavyLine(startX, lineY, lineW, width, col)
	case "double":
		e.emitDoubleLine(startX, lineY, lineW, width, col)
	default:
		e.add(Op{
			Kind: OpLine, X: startX, Y: lineY, W: lineW, H: 0,
			Width: width, R: col[0], G: col[1], B: col[2],
		})
	}
}

// descenderRune reports Latin letters whose ink typically crosses an underline.
func descenderRune(r rune) bool {
	switch r {
	case 'g', 'j', 'p', 'q', 'y', 'Q':
		return true
	default:
		return false
	}
}

// skipInkGap tracks the active underline segment while skipping descenders.
type skipInkGap struct {
	segStart float64
	inGap    bool
}

// startSkipInkGap ends the active segment before a descender glyph.
func startSkipInkGap(gap *skipInkGap, curX, gapPad float64, flush func(float64)) {
	if gap.inGap {
		return
	}

	end := curX - gapPad
	if end < gap.segStart {
		end = gap.segStart
	}

	flush(end)

	gap.inGap = true
}

// endSkipInkGap resumes the segment after a descender glyph.
func endSkipInkGap(gap *skipInkGap, curX, adv, gapPad float64) {
	if !gap.inGap {
		return
	}

	gap.segStart = curX + gapPad
	if gap.segStart > curX+adv {
		gap.segStart = curX + adv
	}

	gap.inGap = false
}

// paintUnderlineSkipInk draws per-glyph underline segments, omitting strokes
// under descender letters so skip-ink:auto/all is visible in print. The
// painted span is clipped to [spanStart, spanEnd], which carries the
// text-decoration-skip-spaces edge trims and text-decoration-inset.
func (e *engine) paintUnderlineSkipInk(
	item *inlineItem, runStart, spanStart, spanEnd, underY, uWidth float64, col [3]float64,
) {
	if spanEnd <= spanStart {
		return
	}

	curX := runStart

	gap := skipInkGap{segStart: spanStart, inGap: false}

	// Nudge the gap a little past the glyph box so the break reads in print.
	gapPad := uWidth * skipInkGapPadRatio

	flushSeg := func(endX float64) {
		if endX > spanEnd {
			endX = spanEnd
		}

		segStart := gap.segStart
		if segStart < spanStart {
			segStart = spanStart
		}

		w := endX - segStart
		if w > emptyRunEpsilon {
			e.add(Op{
				Kind: OpLine, X: segStart, Y: underY, W: w, H: 0,
				Width: uWidth, R: col[0], G: col[1], B: col[2],
			})
		}
	}

	// One batched advance walk serves every glyph step in order; values
	// match sequential skipInkAdvance calls exactly.
	e.eachRuneAdvance(item.text, item.style, func(runic rune, adv float64) bool {
		if adv <= 0 {
			adv = item.style.FontSize * fallbackAdvanceRatio
			if adv <= 0 {
				adv = fallbackMinAdvance
			}
		}

		if descenderRune(runic) {
			startSkipInkGap(&gap, curX, gapPad, flushSeg)
		} else {
			endSkipInkGap(&gap, curX, adv, gapPad)
		}

		curX += adv

		return true
	})

	if !gap.inGap {
		flushSeg(curX)
	}
}

// paintUnderline extends or starts the active underline run for one text item.
func (e *engine) paintUnderline(
	item *inlineItem, runStart, runSpan, underY, uWidth, size float64,
	wsOnly bool, child [3]float64, und *undRun,
) {
	if wsOnly {
		// Do not start an underline on whitespace-only, but extend
		// an active same-href run across inter-word spaces.
		if und.active && item.href != "" && und.hasHref && item.href == und.href {
			extendUnder(und, runStart, runSpan, uWidth)
		}

		return
	}

	if startsActiveUnder(item, und, runStart, underY, size) {
		extendUnder(und, runStart, runSpan, uWidth)

		return
	}
	// Prefer first chunk's color (title) when styles mix.
	und.flush(e)
	und.active = true
	und.x = runStart
	und.y = underY
	und.w = runSpan
	und.uw = uWidth
	und.r, und.g, und.b = child[0], child[1], child[2]
	und.href = item.href
	und.hasHref = item.href != ""
	und.style = item.style.inlineText().TextDecorationStyle
	und.blendMode = e.blendMode
	und.group = e.blendGroup
}

// startsActiveUnder reports that the item continues an active underline run:
// same href (or both href-less), same Y, same decoration style, and near
// enough in X — justify rivers / margins between nested chunks (up to ~2em)
// do not split it.
func startsActiveUnder(item *inlineItem, und *undRun, runStart, underY, size float64) bool {
	if !und.active || !nearUndY(und.y, underY) {
		return false
	}

	undStyle := strings.ToLower(strings.TrimSpace(und.style))
	itemStyle := strings.ToLower(strings.TrimSpace(item.style.inlineText().TextDecorationStyle))

	if undStyle != itemStyle {
		return false
	}

	if (item.href != "" && und.hasHref && item.href == und.href) ||
		(item.href == "" && !und.hasHref) {
		return runStart <= und.x+und.w+size*2+0.5
	}

	return false
}

// extendUnder widens the active underline run over this text span and keeps
// the thinner of the two stroke widths.
func extendUnder(und *undRun, runStart, runSpan, uWidth float64) {
	end := runStart + runSpan
	if end > und.x+und.w {
		und.w = end - und.x
	}

	if uWidth < und.uw {
		und.uw = uWidth
	}
}

// underlineStrokeWidth returns a light print-friendly underline thickness.
// ~5% em, clamped so small ref text stays visible without dense double-rules.
func underlineStrokeWidth(em float64) float64 {
	uWidth := em * underlineWidthRatio
	if uWidth < underlineMinWidth {
		uWidth = underlineMinWidth
	}

	if uWidth > underlineMaxWidth {
		uWidth = underlineMaxWidth
	}

	return uWidth
}

func nearUndY(a, b float64) bool {
	d := a - b
	if d < 0 {
		d = -d
	}

	return d < underlineYTolerance
}

func (e *engine) emitDashedLine(startX, lineY, lineW, width float64, col [3]float64) {
	dash := width * dashLenRatio
	if dash < three {
		dash = three
	}

	gap := width * dashGapRatio
	if gap < two {
		gap = two
	}

	for cur, n := startX, 0; cur < startX+lineW && n < maxDecorationSteps; n++ {
		seg := dash
		if cur+seg > startX+lineW {
			seg = startX + lineW - cur
		}

		if seg > minVisibleSeg {
			e.add(Op{
				Kind: OpLine, X: cur, Y: lineY, W: seg, H: 0,
				Width: width, R: col[0], G: col[1], B: col[2],
			})
		}

		cur += dash + gap
	}
}

func (e *engine) emitDottedLine(startX, lineY, lineW, width float64, col [3]float64) {
	dot := width
	if dot < 1 {
		dot = 1
	}

	gap := width * dotGapRatio
	if gap < minDotGap {
		gap = minDotGap
	}

	for cur, n := startX, 0; cur < startX+lineW && n < maxDecorationSteps; n++ {
		seg := dot
		if cur+seg > startX+lineW {
			seg = startX + lineW - cur
		}

		if seg > minVisibleSeg {
			e.add(Op{
				Kind: OpLine, X: cur, Y: lineY, W: seg, H: 0,
				Width: width, R: col[0], G: col[1], B: col[2],
			})
		}

		cur += dot + gap
	}
}

func wavyStepCount(lineW, segW float64) int {
	steps := maxDecorationSteps
	if segW > 0 && lineW > 0 && lineW/segW < float64(maxDecorationSteps) {
		steps = int(lineW / segW)
	}

	if steps < 1 {
		return 1
	}

	return steps
}

func (e *engine) emitWavyLine(startX, lineY, lineW, width float64, col [3]float64) {
	amp := width * wavyAmpRatio
	if amp < minWavyAmp {
		amp = minWavyAmp
	}

	if amp > maxWavyAmp {
		amp = maxWavyAmp
	}

	segW := width * wavySegRatio
	if segW < three {
		segW = three
	}

	steps := wavyStepCount(lineW, segW)

	step := lineW / float64(steps)

	for segIdx := range steps {
		segStart := startX + float64(segIdx)*step
		segEnd := segStart + step

		if segEnd > startX+lineW {
			segEnd = startX + lineW
		}

		segStartY := lineY
		segEndY := lineY

		if segIdx%2 == 0 {
			segStartY -= amp
			segEndY += amp
		} else {
			segStartY += amp
			segEndY -= amp
		}

		segWidth := segEnd - segStart
		if segWidth < minVisibleSeg {
			continue
		}

		// approximate wave with two diagonals
		segMid := (segStart + segEnd) / two

		e.add(Op{
			Kind: OpLine, X: segStart, Y: segStartY, W: segMid - segStart, H: lineY - segStartY,
			Width: width, R: col[0], G: col[1], B: col[2],
		})

		e.add(Op{
			Kind: OpLine, X: segMid, Y: lineY, W: segEnd - segMid, H: segEndY - lineY,
			Width: width, R: col[0], G: col[1], B: col[2],
		})
	}
}

func (e *engine) emitDoubleLine(startX, lineY, lineW, width float64, col [3]float64) {
	gap := width + 1.0

	e.add(Op{
		Kind: OpLine, X: startX, Y: lineY - gap/2, W: lineW, H: 0,
		Width: width, R: col[0], G: col[1], B: col[2],
	})

	e.add(Op{
		Kind: OpLine, X: startX, Y: lineY + gap/2, W: lineW, H: 0,
		Width: width, R: col[0], G: col[1], B: col[2],
	})
}

// emphasisMark is one resolved text-emphasis dot style: geometry plus color.
type emphasisMark struct {
	dotD, dotY                   float64
	isCircle, isTriangle, isOpen bool
	customText                   string
	red, green, blue             float64
}

func (e *engine) paintEmphasis(item *inlineItem, runStart, runSpan, baseline, ascent, descent, size float64) {
	mark, ok := resolveEmphasisMark(item, baseline, ascent, descent, size)
	if !ok {
		return
	}

	skipSpaces, skipPunct, skipSymbols, skipNarrow := emphasisSkipModes(item.style)
	curX := runStart

	// One batched advance walk serves every dot position in order; values
	// match sequential measureRuneFace calls exactly.
	e.eachRuneAdvance(item.text, item.style, func(runic rune, adv float64) bool {
		if skipEmphasisRune(runic, skipSpaces, skipPunct, skipSymbols, skipNarrow) {
			curX += adv

			return true
		}

		if adv <= 0 {
			adv = size * fallbackAdvanceRatio
		}

		if mark.customText != "" {
			markSize := size * 0.5
			if markSize < 5 {
				markSize = 5
			}
			markRun, _ := e.primaryFaceRun(mark.customText, item.style)
			markW := e.measureTextFace(mark.customText, item.style) * (markSize / max(size, 1))
			tx := curX + (adv-markW)/two
			ty := mark.dotY + markSize*0.85
			e.add(Op{
				Kind: OpText,
				X:    tx,
				Y:    ty,
				W:    markW,
				H:    markSize,
				Text: mark.customText,
				Size: markSize,
				Font: markRun.face,
				R:    mark.red,
				G:    mark.green,
				B:    mark.blue,
			})
		} else {
			cx := curX + adv/two - mark.dotD/two
			e.emitEmphasisDot(cx, mark.dotY, mark.dotD, mark.isCircle, mark.isTriangle, mark.isOpen,
				mark.red, mark.green, mark.blue)
		}

		curX += adv

		return curX <= runStart+runSpan+0.5
	})
}

// hasEmphasisProps reports whether any text-emphasis custom prop is set.
func hasEmphasisProps(style *ResolvedStyle) bool {
	if style == nil || style.CustomProps == nil {
		return false
	}

	return style.CustomProps["__emph_style"] != "" ||
		style.CustomProps["__emph_color"] != "" ||
		style.CustomProps["__emph_position"] != "" ||
		style.CustomProps["__emph_skip"] != ""
}

// resolveEmphasisMark reads the __emph_* custom props into paint-ready mark
// geometry. It reports false when emphasis is absent or disabled.
func resolveEmphasisMark(item *inlineItem, baseline, ascent, descent, size float64) (emphasisMark, bool) {
	var mark emphasisMark

	if !hasEmphasisProps(item.style) {
		return mark, false
	}

	styleVal := item.style.CustomProps["__emph_style"]
	colorStr := item.style.CustomProps["__emph_color"]
	posStr := item.style.CustomProps["__emph_position"]

	if strings.EqualFold(styleVal, inlineStyleNone) {
		return mark, false
	}

	if styleVal == "" {
		styleVal = emphasisStyleFilled
	}

	mark.red, mark.green, mark.blue = item.style.Color[0], item.style.Color[1], item.style.Color[2]

	if colorStr != "" {
		if parsed, ok := parseUsedColor(colorStr, item.style.Color); ok {
			mark.red, mark.green, mark.blue = parsed[0], parsed[1], parsed[2]
		}
	}

	lowStyle := strings.ToLower(styleVal)
	if unquoted, isStr := unquoteCSSMarkerString(styleVal); isStr && unquoted != "" {
		mark.customText = unquoted
	}
	mark.isCircle = strings.Contains(lowStyle, "circle") || strings.Contains(lowStyle, "dot")
	mark.isTriangle = strings.Contains(lowStyle, "triangle")
	mark.isOpen = strings.Contains(lowStyle, "open")

	isUnder := strings.Contains(strings.ToLower(posStr), "under")
	mark.dotD, mark.dotY = emphasisDotGeometry(size, ascent, descent, baseline, isUnder)

	return mark, true
}

// emphasisDotGeometry sizes one text-emphasis dot and returns its diameter
// and canvas Y above or below the text.
func emphasisDotGeometry(size, ascent, descent, baseline float64, isUnder bool) (float64, float64) {
	dotD := size * emphasisDotRatio
	if dotD < minEmphasisDot {
		dotD = minEmphasisDot
	}

	if dotD > maxEmphasisDot {
		dotD = maxEmphasisDot
	}

	var dotY float64

	if isUnder {
		dotY = baseline + descent + dotD + emphasisUnderGap
	} else {
		dotY = baseline - ascent - dotD - 1.0
	}

	return dotD, dotY
}

// emitEmphasisDot paints one text-emphasis mark: a triangle reads as a square
// (true triangles need path ops), open marks stroke, solid marks fill.
func (e *engine) emitEmphasisDot(
	centerX, dotY, dotD float64, isCircle, isTriangle, isOpen bool, red, green, blue float64,
) {
	radius := 0.0
	if isCircle {
		radius = dotD / two
	}

	switch {
	case isTriangle:
		// triangle emphasis: keep visible as square with slight offset
		// (true triangle would need path ops; square is distinguishable and visible)
		e.add(Op{
			Kind: OpFillRect, X: centerX, Y: dotY, W: dotD, H: dotD,
			R: red, G: green, B: blue, Alpha: 1,
		})
	case isOpen:
		e.add(Op{
			Kind: OpStrokeRect, X: centerX, Y: dotY, W: dotD, H: dotD,
			R: red, G: green, B: blue, Alpha: 1, Width: emphasisOpenStrokeWidth, Radius: radius,
		})
	default:
		e.add(Op{
			Kind: OpFillRect, X: centerX, Y: dotY, W: dotD, H: dotD,
			R: red, G: green, B: blue, Alpha: 1, Radius: radius,
		})
	}
}

// ellipsisAvail resolves the width budget for text-overflow ellipsis from the
// style width, the inline containing block, or the page width.
func (e *engine) ellipsisAvail(item *inlineItem) (float64, bool) {
	switch {
	case item.style.Width > 0:
		return e.scalePt(item.style.Width), true
	case e.inlineCBW > 0:
		return e.inlineCBW, true
	case e.opts.Width > 0:
		return e.opts.Width, true
	default:
		return 0, false
	}
}

func (e *engine) applyEllipsis(item *inlineItem) {
	if item.style == nil {
		return
	}

	if item.text == "" {
		return
	}

	avail, ok := e.ellipsisAvail(item)
	if !ok {
		return
	}

	if avail < minEllipsisAvail {
		return
	}

	totalW := e.measureTextFace(item.text, item.style)
	if totalW <= avail+0.5 {
		return
	}

	ellipsis, hasMarker := textOverflowMarker(item.style.inlineText().TextOverflow)
	if !hasMarker {
		return
	}

	ellipsisW := e.measureTextFace(ellipsis, item.style)
	budget := avail - ellipsisW - 1

	if budget <= 0 {
		item.text = ellipsis
		item.w = ellipsisW

		return
	}

	trimmed := e.truncateForEllipsis(item.text, budget, item.style)
	if trimmed == "" {
		item.text = ellipsis
		item.w = ellipsisW

		return
	}

	item.text = trimmed + ellipsis
	item.w = e.measureTextFace(item.text, item.style)
}

func (e *engine) truncateForEllipsis(text string, budget float64, sty *ResolvedStyle) string {
	var runWidth float64

	end := 0

	for idx, runic := range text {
		adv := e.measureRuneFace(runic, sty)
		if runWidth+adv > budget {
			break
		}

		runWidth += adv
		end = idx + len(string(runic))
	}

	if end <= 0 {
		return ""
	}

	// avoid cutting mid-word leaving trailing space
	res := strings.TrimRight(text[:end], " ")

	return res
}

// measureTextFace measures s using per-rune CSS font-family fallback
// (same face selection as paint). The per-layout map serves repeats inside
// one run; the shared cache serves repeats across full layouts and subtree
// relayouts. A long string bypasses both caches but still measures correctly.
//
// Primary-face fast path: resolve the style face once and only consult the
// fallback cache when a glyph is missing — Latin report text almost never
// leaves the primary face.
func (e *engine) measureTextFace(cssSheet string, sty *ResolvedStyle) float64 {
	if cssSheet == "" || sty == nil {
		return 0
	}

	var primary *pdf.Font
	var size float64
	var styleID uint64

	if e.hasLastTextFace && e.lastTextFaceSty == sty {
		primary = e.lastTextFace
		size = e.lastTextFaceSize
		styleID = e.lastTextFaceID
	} else {
		primary = e.faceFor(sty)
		if primary == nil {
			primary = e.font
		}

		size = usedFontSize(sty, primary) * e.scale
		styleID = e.measureStyleID(sty, primary, math.Float64bits(size))
		e.lastTextFaceSty = sty
		e.lastTextFace = primary
		e.lastTextFaceSize = size
		e.lastTextFaceID = styleID
		e.hasLastTextFace = true
	}

	if len(cssSheet) > maxCachedTextLen {
		return e.measureTextFaceUncached(cssSheet, sty, primary, size)
	}

	var key textWidthLocalKey
	if styleID != 0 {
		key = textWidthLocalKey{key: textWidthKey{styleID: styleID, text: cssSheet}}
	} else {
		key = textWidthLocalKey{
			key:      textWidthKey{text: cssSheet},
			style:    sty,
			sizeBits: math.Float64bits(size),
		}
	}

	if w, ok := e.fetchTextWidth(key, e.scale); ok {
		return w
	}

	w := e.measureTextFaceUncached(cssSheet, sty, primary, size)
	e.storeTextWidth(key, w)
	storeSharedTextWidthFor(key, e.scale, w, e.testCfg.sharedTextBound())

	return w
}

// measureTextFaceUncached sums per-rune advances for cssSheet without
// consulting the string cache. Synthetic small caps measure each segment at
// its own scale so mixed-case width matches the painted glyph sizes.
func (e *engine) measureTextFaceUncached(cssSheet string, sty *ResolvedStyle, primary *pdf.Font, size float64) float64 {
	if runs, active := synthesizeSmallCapsRuns(sty, cssSheet); active {
		total := 0.0

		for _, run := range runs {
			total += e.measurePlainTextWidth(run.text, sty, primary, size*run.scale)
		}

		return total
	}

	return e.measurePlainTextWidth(cssSheet, sty, primary, size)
}

// measurePlainTextWidth measures text at size without applying synthetic
// small-caps again. Callers pass already-transformed segment text.
func (e *engine) measurePlainTextWidth(cssSheet string, sty *ResolvedStyle, primary *pdf.Font, size float64) float64 {
	lstyle := sty.inlineText().LetterSpacing * e.scale
	wstyle := sty.inlineText().WordSpacing * e.scale

	total, runeCount, spaceCount := e.accumulateTextFaceWidth(cssSheet, sty, primary, size)

	if lstyle != 0 && runeCount > 0 {
		total += lstyle * float64(runeCount)
	}

	if wstyle != 0 && spaceCount > 0 {
		total += wstyle * float64(spaceCount)
	}

	return (total + e.textKerningAdjustment(cssSheet, sty, primary, size, true)) * fontWidthScale(sty)
}

func (e *engine) accumulateTextFaceWidth(
	cssSheet string, sty *ResolvedStyle, primary *pdf.Font, size float64,
) (float64, int, int) {
	// Hoist the per-run decisions and primary scaled face out of the per-rune
	// loop: one autospace read, one emoji check, and one SharedScaledFace lock
	// serve the whole run.
	auto := autospaceForRun(sty)
	emRun := emojiRunFor(sty, size)
	primaryScaled := pdf.SharedScaledFace(primary, size)

	if !auto.enabled && !emRun.active {
		if total, spaceCount, ok := primaryScaled.MeasureSimpleASCII(cssSheet); ok {
			return total, len(cssSheet), spaceCount
		}
	}

	var total float64

	runeCount := 0
	spaceCount := 0

	var prev rune

	for _, runic := range cssSheet {
		if runic == softHyphenRune || isVariationSelector(runic) {
			// Soft hyphens are invisible unless a break occurs at that point.
			// Variation selectors have no glyf in bundled faces; skip .notdef.
			continue
		}

		if runic == '\t' {
			total += e.tabStopAdvance(sty, primary, size)
			runeCount++
			prev = runic

			continue
		}

		var adv float64
		if isRuneWhitespace(runic) || primary.GlyphID(runic) != 0 {
			adv = primaryScaled.Advance(runic)
		} else {
			face := e.faceForRuneFallback(sty, runic, primary)
			if face == nil {
				face = e.font
			}

			if face == primary {
				adv = primaryScaled.Advance(runic)
			} else {
				adv = scaledAdvance(face, size, runic)
			}
		}

		if em := emRun.advance(runic); em > adv {
			adv = em
		}

		total += adv
		total += auto.gap(prev, runic, size)
		runeCount++

		if runic == ' ' {
			spaceCount++
		}

		prev = runic
	}

	return total, runeCount, spaceCount
}

// tabStopAdvance returns the advance width of a tab stop: an absolute length
// when tab-size is a length, else TabSize (default 8) space widths.
func (e *engine) tabStopAdvance(sty *ResolvedStyle, primary *pdf.Font, size float64) float64 {
	if isTabSizeLength(sty) {
		return e.scalePt(sty.inlineText().TabSize)
	}

	tabSize := sty.inlineText().TabSize
	if tabSize <= 0 {
		tabSize = 8
	}

	spaceW := scaledAdvance(primary, size, ' ')
	if spaceW <= 0 {
		spaceW = size * tabSpaceRatio
	}

	return spaceW * tabSize
}

// splitTextByFace splits s into contiguous runs that share the same face
// under CSS font-family fallback.
func (e *engine) splitTextByFace(cssSheet string, sty *ResolvedStyle) []faceRun {
	if cssSheet == "" || sty == nil {
		return nil
	}

	primaryRun, allPrimary := e.primaryFaceRun(cssSheet, sty)
	// Fast path: every non-whitespace glyph is on the primary face (typical
	// for Latin). One faceFor + per-rune GlyphID, single output run.
	if allPrimary {
		return []faceRun{primaryRun}
	}

	size := sty.FontSize * e.scale

	primary := e.faceFor(sty)
	if primary == nil {
		primary = e.font
	}

	runs := make([]faceRun, 0, 1)
	start := 0

	var current *pdf.Font

	var width float64
	runeCount := 0
	spaceCount := 0
	var prev rune

	// One autospace read serves every boundary in this run.
	auto := autospaceForRun(sty)

	for idx, runic := range cssSheet {
		if runic == softHyphenRune {
			continue
		}

		renderRune := runic
		runeSize := size

		if out, scale, active := synthesizeSmallCapsRune(sty, runic); active {
			renderRune = out
			runeSize *= scale
		}

		face := primary
		if isRuneWhitespace(renderRune) {
			face = primary
		} else if primary.GlyphID(renderRune) == 0 {
			face = e.faceForRuneFallback(sty, renderRune, primary)
			if face == nil {
				face = e.font
			}
		}

		gap := auto.gap(prev, renderRune, runeSize)

		if current != nil && face != current {
			runs = append(runs, faceRun{
				text: cssSheet[start:idx],
				face: current,
				w: width + sty.inlineText().LetterSpacing*e.scale*float64(runeCount) +
					sty.inlineText().WordSpacing*e.scale*float64(spaceCount),
				paint: "", // paint derives the string from text on this path
			})
			start = idx
			width = 0
			runeCount = 0
			spaceCount = 0
		}

		if current == nil {
			start = idx
		}

		current = face
		if face != nil {
			width += scaledAdvance(face, runeSize, renderRune)
		}

		width += gap
		runeCount++

		if runic == ' ' {
			spaceCount++
		}

		prev = renderRune
	}

	if current != nil {
		runs = append(runs, faceRun{
			text: cssSheet[start:],
			face: current,
			w: width + sty.inlineText().LetterSpacing*e.scale*float64(runeCount) +
				sty.inlineText().WordSpacing*e.scale*float64(spaceCount),
			paint: "", // paint derives the string from text on this path
		})
	}

	if kernTextWidth(sty) {
		for i := range runs {
			run := &runs[i]
			paint := paintTextOf(run.text, sty.inlineText().TextTransform)
			run.w += e.textKerningAdjustment(paint, sty, run.face, size, false)
		}
	}

	return runs
}

// paintTextOf returns the painted string for a face run: text-transform
// applied, soft hyphens stripped. The fast paths reuse the input string
// with no allocation: no transform and no soft hyphen means paint equals
// source.
func paintTextOf(runText, transform string) string {
	if transform == "" || transform == textTransformNone {
		return stripSoftHyphens(runText)
	}

	return stripSoftHyphens(transformInlineText(runText, transform))
}

func (e *engine) primaryFaceRun(cssSheet string, sty *ResolvedStyle) (faceRun, bool) {
	if cssSheet == "" || sty == nil {
		return faceRun{}, false
	}

	primary := e.faceFor(sty)
	if primary == nil {
		primary = e.font
	}

	if !faceRunAllPrimary(cssSheet, primary) {
		return faceRun{}, false
	}

	return e.buildPrimaryFaceRun(cssSheet, sty, primary), true
}

func (e *engine) buildPrimaryFaceRun(cssSheet string, sty *ResolvedStyle, primary *pdf.Font) faceRun {
	size := sty.FontSize * e.scale
	paintText := paintTextOf(cssSheet, sty.inlineText().TextTransform)
	painted := primaryPaintedText(cssSheet, paintText, sty)

	// Paint consults the collect-time width: collect measured the same
	// transformed string through the same cache, so a hit skips the
	// per-rune loop below. The loop stays as the miss fallback.
	if width, ok := e.cachedPaintRunWidth(sty, primary, size, paintText); ok {
		return primaryFaceRunValue(cssSheet, primary, width, painted)
	}

	width := e.primaryRunWidth(primary, paintText, sty, size)

	// The loop width equals the cached measure semantics only when the reuse
	// gate holds; then the fallback result is worth storing for the next
	// identical run. Long strings stay uncached, matching the measure path.
	if len(paintText) <= maxCachedTextLen && paintRunWidthReusable(sty, paintText) {
		key := e.textWidthCacheKey(sty, primary, size, paintText)
		e.storeTextWidth(key, width)
		storeSharedTextWidthFor(key, e.scale, width, e.testCfg.sharedTextBound())
	}

	return primaryFaceRunValue(cssSheet, primary, width, painted)
}

// primaryPaintedText returns the stored paint string. It follows the original
// order (strip, then transform) so it matches what paint derived before:
// transform-then-strip would lose a capitalize trigger after a leading soft
// hyphen.
func primaryPaintedText(cssSheet, paintText string, sty *ResolvedStyle) string {
	if sty.inlineText().TextTransform == "" || sty.inlineText().TextTransform == textTransformNone {
		return paintText
	}

	return transformInlineText(stripSoftHyphens(cssSheet), sty.inlineText().TextTransform)
}

// primaryFaceRunValue builds one primary-face run, carrying the paint string
// only when it differs from the source text.
func primaryFaceRunValue(cssSheet string, primary *pdf.Font, width float64, painted string) faceRun {
	if painted != cssSheet {
		return faceRun{text: cssSheet, face: primary, w: width, paint: painted}
	}

	return faceRun{text: cssSheet, face: primary, w: width, paint: ""}
}

// primaryRunWidth sums the advances, autospace gaps, and letter/word spacing
// of one primary-face run. Synthetic small caps measure each same-scale
// segment at its scaled size so mixed-case geometry matches paint.
func (e *engine) primaryRunWidth(primary *pdf.Font, paintText string, sty *ResolvedStyle, size float64) float64 {
	if runs, active := synthesizeSmallCapsRuns(sty, paintText); active {
		total := 0.0

		for _, run := range runs {
			total += e.primaryPlainRunWidth(primary, run.text, sty, size*run.scale)
		}

		return total
	}

	return e.primaryPlainRunWidth(primary, paintText, sty, size)
}

// primaryPlainRunWidth sums advances for already-transformed text at size.
func (e *engine) primaryPlainRunWidth(primary *pdf.Font, paintText string, sty *ResolvedStyle, size float64) float64 {
	// One autospace read and one scaled-face lookup serve every boundary in this run.
	auto := autospaceForRun(sty)
	primaryScaled := pdf.SharedScaledFace(primary, size)

	if !auto.enabled {
		if width, spaceCount, ok := primaryScaled.MeasureSimpleASCII(paintText); ok {
			return width + sty.inlineText().LetterSpacing*e.scale*float64(len(paintText)) +
				sty.inlineText().WordSpacing*e.scale*float64(spaceCount) +
				e.textKerningAdjustment(paintText, sty, primary, size, false)
		}
	}

	var width float64

	runeCount := 0
	spaceCount := 0

	var prev rune

	for _, runic := range paintText {
		if runic == '\t' {
			width += e.tabStopAdvance(sty, primary, size)
		} else {
			width += primaryScaled.Advance(runic)
		}

		width += auto.gap(prev, runic, size)
		runeCount++

		if runic == ' ' {
			spaceCount++
		}

		prev = runic
	}

	return width + sty.inlineText().LetterSpacing*e.scale*float64(runeCount) +
		sty.inlineText().WordSpacing*e.scale*float64(spaceCount) + e.textKerningAdjustment(paintText, sty, primary, size, false)
}

// paintRunWidthReusable reports whether the collect-time string width may
// stand in for the per-word paint loop: no variation selector (measure
// skips them, the loop advances them) and no emoji candidate under active
// emoji presentation (measure folds the 1em minimum, the loop does not).
func paintRunWidthReusable(sty *ResolvedStyle, paintText string) bool {
	if textHasVariantSelector(paintText) {
		return false
	}

	return !emojiAdvanceActive(sty) || !textHasEmojiCandidate(paintText)
}

// cachedPaintRunWidth returns the collect-time width for a paint string.
// Runs the loop would measure differently keep the per-rune loop.
func (e *engine) cachedPaintRunWidth(
	sty *ResolvedStyle, primary *pdf.Font, size float64, paintText string,
) (float64, bool) {
	if paintText == "" || len(paintText) > maxCachedTextLen {
		return 0, false
	}

	if !paintRunWidthReusable(sty, paintText) {
		return 0, false
	}

	return e.fetchTextWidth(e.textWidthCacheKey(sty, primary, size, paintText), e.scale)
}

// faceRunAllPrimary reports that every non-whitespace rune in s is covered by
// primary (so splitTextByFace can emit a single run). The bit is shared
// across metrics and paint through the coverage cache: one scan serves both.
func faceRunAllPrimary(cssSheet string, primary *pdf.Font) bool {
	if primary == nil {
		return false
	}

	if covered, ok := lookupTextCoverage(primary, cssSheet); ok {
		return covered
	}

	covered := faceRunAllPrimaryUncached(cssSheet, primary)
	storeTextCoverage(primary, cssSheet, covered)

	return covered
}

// faceRunAllPrimaryUncached is the direct per-rune GlyphID scan.
func faceRunAllPrimaryUncached(cssSheet string, primary *pdf.Font) bool {
	for i := range len(cssSheet) {
		b := cssSheet[i]
		if b >= 0x80 {
			for _, runic := range cssSheet[i:] {
				if !isRuneWhitespace(runic) && primary.GlyphID(runic) == 0 {
					return false
				}
			}

			return true
		}

		if b != ' ' && b != '\t' && b != '\n' && b != '\r' && primary.GlyphID(rune(b)) == 0 {
			return false
		}
	}

	return true
}

func (e *engine) fontAscent(size float64) float64 {
	return e.fontAscentFace(e.font, size)
}

func (e *engine) fontAscentFace(face *pdf.Font, size float64) float64 {
	if face == nil || face.UnitsPerEm() <= 0 {
		return size * fallbackAscentRatio
	}

	return float64(face.Ascent()) * size / float64(face.UnitsPerEm())
}

func (e *engine) fontDescentFace(face *pdf.Font, size float64) float64 {
	if face == nil || face.UnitsPerEm() <= 0 {
		return size * fallbackDescentRatio
	}

	return float64(-face.Descent()) * size / float64(face.UnitsPerEm())
}

// inlineFontMetrics returns the largest ascent/descent pair used by an inline
// item. A line can contain a mix of sans, serif, mono, and fallback faces;
// using the engine default face for all of them shifts baselines and gives
// inline chrome the wrong height.
func (e *engine) inlineFontMetrics(text string, style *ResolvedStyle) (float64, float64) {
	if style == nil {
		return 0, 0
	}

	primary := e.faceFor(style)
	if primary == nil {
		primary = e.font
	}

	ascent, descent, _ := e.inlineFontMetricsWithPrimary(text, style, primary)

	return ascent, descent
}

func (e *engine) inlineFontMetricsWithPrimary(text string, style *ResolvedStyle, primary *pdf.Font) (float64, float64, bool) {
	if style == nil {
		return 0, 0, false
	}

	size := style.FontSize * e.scale
	if text == "" {
		return e.fontAscentFace(primary, size), e.fontDescentFace(primary, size), true
	}

	if primary != nil && faceRunAllPrimary(text, primary) {
		return e.fontAscentFace(primary, size), e.fontDescentFace(primary, size), true
	}

	runs := e.splitTextByFace(text, style)

	if len(runs) == 0 {
		runs = []faceRun{{face: primary}}
	}

	maxAscent, maxDescent := 0.0, 0.0

	for _, run := range runs {
		ascent := e.fontAscentFace(run.face, size)
		descent := e.fontDescentFace(run.face, size)

		if ascent > maxAscent {
			maxAscent = ascent
		}

		if descent > maxDescent {
			maxDescent = descent
		}
	}

	return maxAscent, maxDescent, false
}

// isExternalHref reports whether a link target is an absolute URI
// (http/https/mailto). Local same-document fragments are handled separately
// as internal fragment links.
func isExternalHref(href string) bool {
	low := strings.ToLower(href)

	return strings.HasPrefix(low, "http://") || strings.HasPrefix(low, "https://") || strings.HasPrefix(low, "mailto:")
}

// isLinkHref reports whether an anchor target becomes an OpLinkURI op.
// Relative references are retained so a consumer can resolve them against the
// document base URL.
func isLinkHref(href string) bool {
	href = strings.TrimSpace(href)
	if href == "" {
		return false
	}

	if isExternalHref(href) || isInternalHref(href) {
		return true
	}

	if hasDangerousScheme(href) {
		return false
	}

	return !strings.Contains(href, "://") && !strings.Contains(href, ":")
}

// hasDangerousScheme reports whether href uses a non-navigable URI scheme,
// even when obfuscated with whitespace or control characters between the
// scheme name and the colon.
func hasDangerousScheme(href string) bool {
	low := stripASCIISpace(strings.ToLower(href))

	for _, prefix := range []string{"javascript:", "vbscript:", "data:", "blob:", "file:"} {
		if strings.HasPrefix(low, prefix) {
			return true
		}
	}

	return false
}

// stripASCIISpace removes ASCII whitespace and control characters so scheme
// prefix checks cannot be bypassed with embedded junk characters. Only ASCII
// is stripped: bytes at or below 0x20 (which covers space and all C0
// controls) plus DEL.
func stripASCIISpace(src string) string {
	var compact strings.Builder

	compact.Grow(len(src))

	for _, char := range src {
		if char < 0x80 && (char <= 0x20 || char == 0x7f) {
			continue
		}

		compact.WriteRune(char)
	}

	return compact.String()
}

// isInternalHref reports a same-document fragment link (#id).
func isInternalHref(href string) bool {
	return strings.HasPrefix(href, "#") && len(href) > 1
}

func isTabSizeLength(sty *ResolvedStyle) bool {
	if sty == nil || sty.CustomProps == nil {
		return false
	}

	return sty.CustomProps["__tab_size_is_length"] == "1"
}

type shadowPaint struct {
	x, y, blur float64
	color      [3]float64
}

func (e *engine) collectTextShadows(sty *ResolvedStyle) []shadowPaint {
	if sty == nil || !sty.inlineText().TextShadowSet {
		return nil
	}

	base := shadowPaint{x: sty.inlineText().TextShadowX, y: sty.inlineText().TextShadowY, blur: sty.inlineText().TextShadowBlur, color: sty.inlineText().TextShadowColor}
	shadows := []shadowPaint{base}

	if sty.CustomProps != nil {
		if extra, ok := sty.CustomProps["__text_shadow_extra"]; ok && extra != "" {
			for _, part := range strings.Split(extra, "|") {
				if spec, ok := shadowDecode(part); ok {
					shadows = append(shadows, shadowPaint(spec))
				}
			}
		}
	}

	return shadows
}
