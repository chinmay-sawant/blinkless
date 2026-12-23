// Upright glyphs in vertical text (css-writing-modes-4 text-orientation). Under
// mixed, the default, CJK stands upright in a 1em cell and everything else is
// turned with the line; upright stands every glyph up. An upright run keeps the
// quarter turn of its column, so pagination treats it like any vertical run,
// and is marked so the painter draws it glyph by glyph.
package layout

import (
	"math"
	"strings"
	"unicode"
	"unicode/utf8"

	ot "github.com/go-text/typesetting/font/opentype"

	pdf "github.com/chinmay-sawant/blinkless/internal/fonts"
	"github.com/chinmay-sawant/blinkless/internal/html"
)

// Values the horizontal measuring copy of a vertical style carries in its
// text-orientation, so advances are those of the column.
const (
	measureColumnMixed   = "column-mixed"
	measureColumnUpright = "column-upright"
)

const (
	// rotatedUpright are the CJK runes mixed turns when the face has no
	// vertical form for them: brackets, dashes and the marks whose vertical
	// form is their horizontal one turned (UAX 50 Tr).
	rotatedUpright = "〈〉《》「」『』【】〔〕〖〗〘〙〚〛（）［］｛｝｟｠：；｜～〜ー゠〰＿"
	// alwaysTurned keep their turn whatever the face offers (UAX 50 R).
	alwaysTurned = "＝－"
	// cornerPunct moves to the upper right of its cell when it stands upright.
	cornerPunct = "、。，．"
	// defaultEmOver places the baseline when a face states no line metrics.
	defaultEmOver = 0.88
)

// columnMeasureMode is the measuring mode of a vertical style, or "" when its
// runs are all turned.
func columnMeasureMode(style *ResolvedStyle) string {
	mode := style.positioning().WritingMode
	if !isVerticalWritingMode(mode) || isSidewaysWritingMode(mode) {
		return ""
	}

	switch strings.ToLower(strings.TrimSpace(style.inlineText().TextOrientation)) {
	case textOrientationSideways:
		return ""
	case textOrientationUpright:
		return measureColumnUpright
	default:
		if isGlyphOrientationVerticalUpright(style) {
			return measureColumnUpright
		}

		return measureColumnMixed
	}
}

// isUprightRune reports a rune that stands upright under mixed orientation in
// face, which may be nil.
func isUprightRune(face *pdf.Font, r rune) bool {
	if strings.ContainsRune(rotatedUpright, r) {
		return face.HasVerticalForm(r)
	}

	if strings.ContainsRune(alwaysTurned, r) {
		return false
	}

	return r >= 0x1100 && r <= 0x11ff || r >= 0x2e80 && r <= 0x9fff || r >= 0xac00 && r <= 0xd7a3 ||
		r >= 0xf900 && r <= 0xfaff || r >= 0xfe10 && r <= 0xfe1f || r >= 0xff01 && r <= 0xff60 ||
		r >= 0xffe0 && r <= 0xffe6 || r >= 0x20000 && r <= 0x3ffff || r == '‖' || r == '※'
}

// isClusterTail reports a rune drawn in the cell of the rune before it.
func isClusterTail(r rune) bool {
	return unicode.In(r, unicode.Mn, unicode.Me) || isVariationSelector(r)
}

// uprightCell is the length one upright glyph takes down its column, as Chrome
// sets it: 1em when the face has vertical metrics, else its ascent plus its
// descent, each rounded to a CSS pixel. px is the font size in CSS pixels.
func uprightCell(face *pdf.Font, size, px float64) float64 {
	if face == nil || face.UnitsPerEm() <= 0 || px <= 0 || face.HasVerticalMetrics() {
		return size
	}

	perUnit := px / float64(face.UnitsPerEm())
	extent := math.Round(float64(face.Ascent())*perUnit) + math.Round(math.Abs(float64(face.Descent()))*perUnit)

	return size * extent / px
}

// uprightAdjustment is what upright cells add to the horizontal advance of
// text, for the measuring copy of a vertical style.
func (e *engine) uprightAdjustment(text string, sty *ResolvedStyle, primary *pdf.Font, size float64) float64 {
	mode := sty.inlineText().TextOrientation
	if mode != measureColumnMixed && mode != measureColumnUpright {
		return 0
	}

	total := 0.0

	for _, r := range text {
		if r == softHyphenRune {
			continue
		}

		face := primary
		if primary.GlyphID(r) == 0 {
			if fallback := e.faceForRuneFallback(sty, r, primary); fallback != nil {
				face = fallback
			}
		}

		formFace := face
		if !verticalFormsOn(sty) {
			formFace = nil
		}

		if mode == measureColumnMixed && !isUprightRune(formFace, r) {
			continue
		}

		cell := 0.0
		if !isClusterTail(r) {
			cell = uprightCell(face, size, size/e.scale/pxToPtScale)
		}

		total += cell - scaledAdvance(face, size, r)
	}

	return total
}

// verticalFormsOn reports that font-feature-settings leaves vert on.
func verticalFormsOn(style *ResolvedStyle) bool {
	settings := style.font().FontFeatureSettings
	if !strings.Contains(settings, `vert`) {
		return true
	}

	on := true
	for _, feature := range pdf.ParseFontFeatureSettings(settings) {
		if feature.Tag == ot.MustNewTag("vert") {
			on = feature.Value != 0
		}
	}

	return on
}

// verticalLangSys is the OpenType language system tag of node's text:
// font-language-override, else the nearest lang attribute. "" is the default.
func verticalLangSys(node *html.Node, style *ResolvedStyle) string {
	if tag := style.font().FontLanguageOverride; tag != "" && tag != fontVariantNormal {
		return (tag + "    ")[:4]
	}

	for ; node != nil; node = node.Parent {
		if node.Type != html.ElementNode {
			continue
		}

		lang := node.Attribute("xml:lang")
		if lang == "" {
			lang = node.Attribute("lang")
		}

		if lang != "" {
			return langSysOf(lang)
		}
	}

	return ""
}

// langSysOf maps the CJK and Vietnamese lang values to their OpenType tags.
func langSysOf(lang string) string {
	parts := strings.Split(strings.ToLower(strings.ReplaceAll(lang, "_", "-")), "-")

	switch parts[0] {
	case "ja":
		return "JAN "
	case "ko":
		return "KOR "
	case "vi":
		return "VIT "
	case "zh":
		for _, part := range parts[1:] {
			switch part {
			case "hk", "mo":
				return "ZHH "
			case "hant", "tw":
				return "ZHT "
			}
		}

		return "ZHS "
	}

	return ""
}

// columnRun is a face run of one orientation in a column.
type columnRun struct {
	faceRun
	upright bool
}

// orientColumnRuns cuts the face runs where their orientation changes.
// flat is the measuring style, which gives the length of each piece.
func (e *engine) orientColumnRuns(flat *ResolvedStyle, runs []faceRun) []columnRun {
	mode := flat.inlineText().TextOrientation
	out := make([]columnRun, 0, len(runs))

	for _, run := range runs {
		start, upright := 0, false

		face := run.face
		if !verticalFormsOn(flat) {
			face = nil // Brackets then have no vertical form and turn.
		}

		cut := func(end int) {
			part := run
			if start > 0 || end < len(run.text) {
				part.text, part.paint = run.text[start:end], ""
			}

			if upright || start > 0 || end < len(run.text) {
				part.w = e.measureTextFace(transformInlineText(part.text, flat.inlineText().TextTransform), flat)
			}

			out = append(out, columnRun{faceRun: part, upright: upright})
		}

		for at, r := range run.text {
			stands := mode == measureColumnUpright || mode == measureColumnMixed && isUprightRune(face, r)

			switch {
			case at == 0:
				upright = stands
			case stands != upright && !isClusterTail(r):
				cut(at)
				start, upright = at, stands
			}
		}

		cut(len(run.text))
	}

	return out
}

// markUprightRuns turns the text ops of an upright run into column runs that
// the painter stands up glyph by glyph, drawn with the vertical forms of
// langSys unless style turns vert off.
func markUprightRuns(ops []Op, length float64, style *ResolvedStyle, langSys string) {
	forms := verticalFormsOn(style)

	for i := range ops {
		if ops[i].Kind != OpText {
			continue
		}

		ops[i].RotateDeg = float32(writingModeRotate(writingModeVerticalRL))
		ops[i].W = length
		ops[i].detachExtra().UprightText = true

		if forms {
			ops[i].Font = ops[i].Font.VerticalFor(langSys)
		}
	}
}

// UprightText reports a vertical run whose glyphs stand upright. X is the
// column's baseline, Y the top of the run and W its length.
func (op Op) UprightText() bool {
	return op.opExtra != nil && op.opExtra.UprightText
}

// UprightGlyph is one glyph of an upright run: its horizontal origin and
// advance.
type UprightGlyph struct {
	Text    string
	X, Y, W float64
}

// UprightGlyphs places the glyphs of an upright run whose column baseline is
// baseX, top is top and length down the column is length; its glyphs share the
// length evenly. ascent and descent are in font units; advance is the
// horizontal advance of a rune at size. placed, if given, reports a rune whose
// glyph is a vertical form, already where it belongs in its cell.
func UprightGlyphs(
	text string, baseX, top, length, size float64, ascent, descent int, advance func(rune) float64,
	placed ...func(rune) bool,
) []UprightGlyph {
	// over is the part of the em above the baseline.
	over := defaultEmOver
	if height := ascent + max(descent, -descent); height > 0 {
		over = float64(ascent) / float64(height)
	}

	cells := UprightCells(text)
	if cells == 0 {
		return nil
	}

	cell := length / float64(cells)
	centre := baseX + size*(over-0.5)
	glyphs := make([]UprightGlyph, 0, cells)

	for at := 0; at < len(text); {
		r, n := utf8.DecodeRuneInString(text[at:])
		end := at + n

		for end < len(text) {
			next, m := utf8.DecodeRuneInString(text[end:])
			if !isClusterTail(next) {
				break
			}

			end += m
		}

		width := advance(r)
		glyph := UprightGlyph{Text: text[at:end], X: centre - width/2, Y: top + (cell-size)/2 + size*over, W: width}

		if strings.ContainsRune(cornerPunct, r) && (len(placed) == 0 || !placed[0](r)) {
			glyph.X += size / 2
			glyph.Y -= size / 2
		}

		glyphs = append(glyphs, glyph)
		top += cell
		at = end
	}

	return glyphs
}

// UprightCells counts the cells text takes down a column: marks and variation
// selectors sit in the cell of their base.
func UprightCells(text string) int {
	cells := 0

	for _, r := range text {
		if !isClusterTail(r) {
			cells++
		}
	}

	return cells
}

// ExpandUprightOp rewrites an upright run as one horizontal text op per glyph.
func ExpandUprightOp(op Op) []Op {
	if op.Font == nil {
		return []Op{op}
	}

	text := transformInlineText(op.Text, op.TextTransformValue())
	glyphs := UprightGlyphs(text, op.X, op.Y, op.W, op.Size, int(op.Font.Ascent()), int(op.Font.Descent()),
		func(r rune) float64 { return op.Font.AdvanceInPoints(r, op.Size) }, op.Font.HasVerticalForm)
	out := make([]Op, len(glyphs))

	for i, glyph := range glyphs {
		part := op
		part.opExtra = op.detachedExtraCopy()
		part.opExtra.UprightText, part.opExtra.TextTransform = false, ""
		part.RotateDeg, part.LetterSpacing = 0, 0
		part.Text, part.X, part.Y, part.W = glyph.Text, glyph.X, glyph.Y, glyph.W
		// Gradient rectangles are relative to the run, so they keep their
		// place on the page when the glyph moves.
		part.opExtra.TextFill = part.opExtra.TextFill.movedBy(op.X-glyph.X, op.Y-glyph.Y)
		part.opExtra.TextStrokeFill = part.opExtra.TextStrokeFill.movedBy(op.X-glyph.X, op.Y-glyph.Y)
		out[i] = part
	}

	return out
}

func (fill *TextFill) movedBy(dx, dy float64) *TextFill {
	if fill == nil {
		return nil
	}

	moved := *fill
	moved.X, moved.Y = moved.X+dx, moved.Y+dy

	return &moved
}
