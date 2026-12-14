package layout

import (
	"strings"
	"unicode"
)

const (
	// autospaceGapEm is the lite inter-script gap for ideograph-alpha (1/8 em).
	autospaceGapEm = 0.125
	// softHyphenRune is Unicode SOFT HYPHEN (U+00AD).
	softHyphenRune              = '\u00AD'
	textAutospaceNone           = "no-autospace"
	textAutospaceIdeographAlpha = "ideograph-alpha"
	textSpacingTrimRatio        = 0.5
)

// textAutospaceGap returns the extra advance inserted between prev and cur
// when text-autospace requests ideograph/alpha spacing.
func textAutospaceGap(style *ResolvedStyle, prev, cur rune, emSize float64) float64 {
	if style == nil || !autospaceIdeographAlpha(style.inlineText().TextAutospace) {
		return 0
	}

	if prev == 0 || cur == 0 || prev == softHyphenRune || cur == softHyphenRune {
		return 0
	}

	if IsIdeographAlphaBoundary(prev, cur) {
		return emSize * autospaceGapEm
	}

	return 0
}

// IsIdeographAlphaBoundary reports either direction of an ideograph/Latin
// boundary. The image painter uses the same classifier as layout measurement.
func IsIdeographAlphaBoundary(a, b rune) bool {
	return ideographAlphaPair(a, b) || ideographAlphaPair(b, a)
}

// TextAutospaceGap returns the point-sized gap requested by a text op.
// Paint backends use it to reproduce the layout advance between the same
// ideograph and alphabetic boundaries.
func (op Op) TextAutospaceGap() float64 {
	if !autospaceIdeographAlpha(op.TextAutospace()) || op.Size <= 0 {
		return 0
	}

	return op.Size * autospaceGapEm
}

func autospaceIdeographAlpha(val string) bool {
	if val == "" || val == textAutospaceNone {
		return false
	}

	if val == textAutospaceIdeographAlpha || val == "auto" || val == contentNormal {
		return true
	}

	for _, tok := range strings.Fields(val) {
		if tok == textAutospaceIdeographAlpha || tok == "auto" {
			return true
		}
	}

	return false
}

// autospaceRun is the per-run hoisted form of the text-autospace decision:
// one style read serves the whole run instead of one per rune boundary.
type autospaceRun struct {
	enabled bool
}

// autospaceForRun hoists the ideograph-alpha autospace decision for sty.
// A nil style never inserts gaps, matching textAutospaceGap.
func autospaceForRun(sty *ResolvedStyle) autospaceRun {
	if sty == nil {
		return autospaceRun{enabled: false}
	}

	return autospaceRun{enabled: autospaceIdeographAlpha(sty.inlineText().TextAutospace)}
}

// gap returns the extra advance between prev and cur, matching
// textAutospaceGap exactly without re-reading the style.
func (a autospaceRun) gap(prev, cur rune, emSize float64) float64 {
	if !a.enabled {
		return 0
	}

	if prev == 0 || cur == 0 || prev == softHyphenRune || cur == softHyphenRune {
		return 0
	}

	if IsIdeographAlphaBoundary(prev, cur) {
		return emSize * autospaceGapEm
	}

	return 0
}

func ideographAlphaPair(a, b rune) bool {
	return isIdeographicRune(a) && isLatinAlphaRune(b)
}

func isIdeographicRune(candidate rune) bool {
	switch {
	case candidate >= 0x3040 && candidate <= 0x30FF: // Hiragana + Katakana
		return true
	case candidate >= 0x3400 && candidate <= 0x9FFF: // CJK unified + ext A
		return true
	case candidate >= 0xF900 && candidate <= 0xFAFF: // CJK compatibility ideographs
		return true
	case candidate >= 0xFF66 && candidate <= 0xFF9D: // halfwidth katakana
		return true
	default:
		return unicode.In(candidate, unicode.Han, unicode.Hiragana, unicode.Katakana)
	}
}

func isLatinAlphaRune(r rune) bool {
	return (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z')
}

// textSpacingTrimLeading returns how much to hang/trim at the start of a line
// for text-spacing-trim (lite: leading fullwidth punctuation only).
func (e *engine) textSpacingTrimLeading(style *ResolvedStyle, text string) float64 {
	if style == nil || text == "" {
		return 0
	}

	trim := style.inlineText().TextSpacingTrim
	if trim == "" || trim == "space-all" || trim == contentNormal {
		return 0
	}

	// trim-all carries the leading side too, like trim-start and trim-both.
	if trim != textBoxTrimStartKeyword && trim != textBoxTrimBothKeyword &&
		trim != "space-or-trim" && trim != trimAllKeyword {
		return 0
	}

	r := []rune(text)[0]
	if !isTextSpacingTrimLeadingRune(r) {
		return 0
	}

	return e.measureRuneFace(r, style) * textSpacingTrimRatio
}

func isFullwidthOpenPunct(r rune) bool {
	switch r {
	case '「', '『', '（', '［', '｛', '｢', '〈', '《', '【', '〔':
		return true
	default:
		return false
	}
}

// textGroupAlignShift returns the horizontal group offset for CSS Text 4
// text-group-align. All lines in the block shift together by the offset
// computed from the widest line (maxLineW) inside contentW, keeping each line's
// own text-align relative to the group rather than re-centering each line.
func textGroupAlignShift(block *ResolvedStyle, contentW, maxLineW float64) float64 {
	if block == nil || contentW <= maxLineW {
		return 0
	}

	groupAlign := block.inlineText().TextGroupAlign
	if groupAlign == "" || groupAlign == cssDisplayNone {
		return 0
	}

	// Only apply when text-align left the lines start-aligned (left/start/"").
	textAlign := block.TextAlign
	if textAlign != "" && textAlign != floatLeft && textAlign != fxStart {
		return 0
	}

	free := contentW - maxLineW
	switch groupAlign {
	case "center":
		return free / 2
	case fxEnd, "right":
		return free
	case fxStart, "left":
		return 0
	default:
		return 0
	}
}

// applyBlockTextGroupAlign shifts all inline ops emitted for a block container
// as one group per CSS Text 4 text-group-align, measuring the widest line
// across the entire block (including across <br> line breaks).
func applyBlockTextGroupAlign(ops []Op, block *ResolvedStyle, contentX, contentW float64) {
	if len(ops) == 0 || block == nil {
		return
	}

	groupAlign := block.inlineText().TextGroupAlign
	if groupAlign == "" || groupAlign == cssDisplayNone {
		return
	}

	maxRight := contentX
	found := false
	for i := range ops {
		op := &ops[i]
		if op.Kind == OpText || op.Kind == OpImage || op.Kind == OpFillRect || op.Kind == OpStrokeRect || op.Kind == OpLine {
			if right := op.X + op.W; right > maxRight {
				maxRight = right
				found = true
			}
		}
	}
	if !found {
		return
	}

	if dx := textGroupAlignShift(block, contentW, maxRight-contentX); dx != 0 {
		shiftInlineGroupOps(ops, dx)
	}
}

// shiftInlineGroupOps shifts all ops emitted for an inline formatting context
// horizontally by dx for text-group-align.
func shiftInlineGroupOps(ops []Op, dx float64) {
	if dx == 0 {
		return
	}

	for i := range ops {
		shiftOpX(&ops[i], dx)
	}
}
