package layout

import (
	"strings"

	"github.com/chinmay-sawant/blinkless/internal/css"
)

// boxOrderKey is the raw-map entry that holds the cascade order of the box
// sides, as a comma-separated property list from the weakest winner to the
// strongest. No author property can have this name.
const boxOrderKey = "\x00box-order"

// boxSideFamily is a set of properties that write the same four used values.
// Which physical side a logical one means depends on the direction and writing
// mode, which are not known during the cascade, so its members each keep their
// own winner there.
type boxSideFamily struct {
	shorthand string
	props     []string
}

var boxSideFamilies = [...]boxSideFamily{
	{marginProperty, []string{
		"margin-top", "margin-right", "margin-bottom", "margin-left",
		cssPropMarginInline, propMarginInlineStart, propMarginInlineEnd,
		cssPropMarginBlock, propMarginBlockStart, propMarginBlockEnd,
	}},
	{paddingProperty, []string{
		propPaddingTop, propPaddingRight, propPaddingBottom, propPaddingLeft,
		cssPropPaddingInline, propPaddingInlineStart, propPaddingInlineEnd,
		cssPropPaddingBlock, propPaddingBlockStart, propPaddingBlockEnd,
	}},
	{insetKeyword, []string{
		floatLeft, floatRight, cssPropInsetInline, cssPropInsetInlineStart, cssPropInsetInlineEnd,
	}},
}

// isLogicalBoxSide reports whether prop is a logical side that reaches the
// resolved-style pass under its own name.
func isLogicalBoxSide(prop string) bool {
	switch prop {
	case cssPropMarginInline, propMarginInlineStart, propMarginInlineEnd,
		cssPropMarginBlock, propMarginBlockStart, propMarginBlockEnd,
		cssPropPaddingInline, propPaddingInlineStart, propPaddingInlineEnd,
		cssPropPaddingBlock, propPaddingBlockStart, propPaddingBlockEnd,
		cssPropInsetInline, cssPropInsetInlineStart, cssPropInsetInlineEnd:
		return true
	default:
		return false
	}
}

// boxSideOrder lists the winning box-side properties of each family that has
// more than one, weakest first. applyRestProps applies them in that order, so
// for every used side the declaration that wins the cascade is the last to
// write it, whether it was logical or physical (CSS Logical Properties 1,
// section 4).
func boxSideOrder(wins map[string]cascadeWin, hits []ruleHit, inline []css.Declaration) string {
	var order []string

	for _, family := range boxSideFamilies {
		first := len(order)

		for _, prop := range family.props {
			win, ok := wins[prop]
			if !ok {
				continue
			}

			at := len(order)
			for at > first && boxSideOutranks(wins[order[at-1]], win, order[at-1], prop, family.shorthand, hits, inline) {
				at--
			}

			order = append(order, "")
			copy(order[at+1:], order[at:])
			order[at] = prop
		}

		if len(order) == first+1 {
			order = order[:first]
		}
	}

	return strings.Join(order, ",")
}

// boxSideOutranks reports whether win, which sets prop, beats other. Two
// winners from one rule tie on everything but their place in it.
func boxSideOutranks(
	win, other cascadeWin, prop, otherProp, shorthand string, hits []ruleHit, inline []css.Declaration,
) bool {
	if !win.beats(other) {
		return false
	}

	if !other.beats(win) {
		return true
	}

	decls := inline

	if win.order != inlineStylePriority {
		decls = nil

		for _, hit := range hits {
			if hit.order == win.order {
				decls = hit.rule.Decls
			}
		}
	}

	return lastBoxSideDecl(decls, prop, shorthand, win.important) > lastBoxSideDecl(decls, otherProp, shorthand, win.important)
}

// lastBoxSideDecl returns the index of the last declaration that sets prop,
// itself or through the family's shorthand, or -1.
func lastBoxSideDecl(decls []css.Declaration, prop, shorthand string, important bool) int {
	for idx := len(decls) - 1; idx >= 0; idx-- {
		decl := decls[idx]
		if decl.Important != important || !supportedDeclaration(decl.Prop, decl.Value) {
			continue
		}

		name, _ := remapVendorDeclaration(decl.Prop, decl.Value)
		if name == prop || name == shorthand && !isLogicalBoxSide(prop) {
			return idx
		}
	}

	return -1
}
