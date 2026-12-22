package layout

import (
	"slices"

	ilayout "github.com/chinmay-sawant/blinkless/internal/layout"
)

// Upright vertical text. A DisplayOpText with op.UprightText() is a column run
// whose glyphs stand upright: X is the column baseline, Y the top, W the
// length down the column and RotateDeg the column's quarter turn. A painter
// either places the glyphs itself with UprightGlyphs or calls
// ExpandUprightText first; drawing the op as it stands turns the glyphs.

// UprightGlyph is one glyph of an upright run.
type UprightGlyph = ilayout.UprightGlyph

// UprightGlyphs places the glyphs of an upright run whose column baseline is
// baseX, top is top and length down the column is length. ascent and descent
// are in font units; advance is the horizontal advance of a rune at size.
// placed, if given, reports a rune drawn with a vertical glyph form, such as
// op.Font.HasVerticalForm; corner punctuation without one is moved to the
// upper right of its cell. An upright op's Font already draws the forms.
func UprightGlyphs(
	text string, baseX, top, length, size float64, ascent, descent int, advance func(rune) float64,
	placed ...func(rune) bool,
) []UprightGlyph {
	return ilayout.UprightGlyphs(text, baseX, top, length, size, ascent, descent, advance, placed...)
}

// UprightCells counts the glyph cells text takes down a column.
func UprightCells(text string) int { return ilayout.UprightCells(text) }

// ExpandUprightText returns a display whose upright runs are one horizontal
// text op per glyph, for a painter that draws each text op as one line. It
// returns d itself when there is no upright run.
func (d *Display) ExpandUprightText() *Display {
	upright := func(op DisplayOp) bool { return op.Kind == DisplayOpText && op.UprightText() }
	if d == nil || !slices.ContainsFunc(d.Ops, upright) {
		return d
	}

	out := *d
	out.Ops = make([]DisplayOp, 0, len(d.Ops))
	out.OpOwners = make([]int, 0, len(d.OpOwners))

	for i, op := range d.Ops {
		parts := []DisplayOp{op}
		if upright(op) {
			parts = ilayout.ExpandUprightOp(op)
		}

		out.Ops = append(out.Ops, parts...)

		if i < len(d.OpOwners) {
			out.OpOwners = append(out.OpOwners, slices.Repeat([]int{d.OpOwners[i]}, len(parts))...)
		}
	}

	out.Order = DisplayOrder(out.Ops)

	return &out
}
