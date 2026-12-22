package layout

import "strings"

// writing-mode has two families. The vertical-* modes and sideways-rl set text
// top to bottom with glyph tops to the right. sideways-lr sets it bottom to top
// with glyph tops to the left. The block axis of *-rl runs right to left and of
// *-lr left to right.

const (
	writingModeSidewaysRL = "sideways-rl"
	writingModeSidewaysLR = "sideways-lr"
)

func isVerticalWritingMode(mode string) bool {
	return isBlockRightToLeft(mode) || mode == writingModeVerticalLR || mode == writingModeSidewaysLR
}

func isBlockRightToLeft(mode string) bool {
	return mode == writingModeVerticalRL || mode == writingModeSidewaysRL
}

func isSidewaysWritingMode(mode string) bool {
	return mode == writingModeSidewaysRL || mode == writingModeSidewaysLR
}

// blockFlowMode folds the sideways modes into the vertical mode with the same
// block axis, for code that only maps block-start and block-end.
func blockFlowMode(mode string) string {
	switch mode {
	case writingModeSidewaysRL:
		return writingModeVerticalRL
	case writingModeSidewaysLR:
		return writingModeVerticalLR
	default:
		return mode
	}
}

// inlineReversed reports an inline axis whose start is the right or bottom
// edge: direction rtl, flipped again by sideways-lr.
func inlineReversed(style *ResolvedStyle) bool {
	positioning := style.positioning()

	return (positioning.Direction == cssDirectionRTL) != (positioning.WritingMode == writingModeSidewaysLR)
}

// writingModeRotate is the turn of a rotated run: -90 reads top to bottom and
// 90, for sideways-lr, bottom to top.
func writingModeRotate(mode string) float64 {
	switch {
	case mode == writingModeSidewaysLR:
		return 90
	case isVerticalWritingMode(mode):
		return -90
	}

	return 0
}

// inlineRunRotation returns the text matrix rotation for one run. Horizontal
// writing modes never rotate. In vertical writing modes:
//   - text-orientation:upright draws glyphs upright (0 degrees)
//   - text-combine-upright combines a whole digit run into one upright cell
//   - mixed and sideways keep the existing rotated run
//   - the sideways-rl and sideways-lr writing modes rotate every run and
//     ignore text-orientation
//
// Subset: there is no per-character orientation pass and no scaled combine
// cell, so a combined run is painted upright at its normal font size.
func inlineRunRotation(sty *ResolvedStyle, text string) float32 {
	if sty == nil || !isVerticalWritingMode(sty.positioning().WritingMode) {
		return 0
	}

	if isSidewaysWritingMode(sty.positioning().WritingMode) {
		return float32(writingModeRotate(sty.positioning().WritingMode))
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

// A quarter-turned run is emitted with X on its baseline and Y at the top of
// its span. placeUpwardRun moves a bottom-to-top run to its origin, where its
// first glyph is: the foot of the span.
func placeUpwardRun(op Op) Op {
	if op.RotateDeg > 0 {
		op.Y += op.W
	}

	return op
}

func isWritingModeKeyword(value string) bool {
	return value == writingModeHorizontalTB || isVerticalWritingMode(value)
}
