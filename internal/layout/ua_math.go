package layout

import (
	"math"
	"strings"
	"unicode/utf8"

	"github.com/chinmay-sawant/blinkless/internal/html"
)

// Minimal MathML layout (MathML Core subset). The built-in sheet below gives
// each element a box: a fraction is a column with a bar under the numerator,
// a root is a radical sign plus an overlined body, scripts are children
// whose math-depth goes up by one. applyMathMLStyle then finishes what CSS
// cannot say: font-size scaling from math-depth (font-size: math), script
// shifts from math-shift, italic single-letter identifiers and the spacing
// around operators. Only elements named like MathML inside the document are
// touched, and the sheet is added only when the document has a math element.
const uaMathCSS = `
math { display: inline-block; white-space: nowrap; math-style: compact; math-depth: 0; math-shift: normal; }
math[display="block"] { display: block; text-align: center; math-style: normal; }
mfrac { line-height: 1.15; display: inline-flex; flex-direction: column; align-items: center; vertical-align: middle; }
mfrac > * { math-depth: auto-add; math-style: compact; }
mfrac > :first-child { border-bottom: 1px solid currentColor; padding: 0 0.15em 0.08em; }
mfrac > :nth-child(2) { math-shift: compact; padding: 0.08em 0.15em 0; }
msup > :nth-child(2), msub > :nth-child(2), msubsup > :nth-child(n+2) { math-depth: add(1); math-style: compact; }
msubsup { display: inline-grid; grid-template-columns: auto auto; grid-template-rows: auto auto; align-items: center; vertical-align: middle; line-height: 1; }
msubsup > :first-child { grid-column: 1; grid-row: 1 / 3; }
msubsup > :nth-child(2) { grid-column: 2; grid-row: 2; align-self: end; }
msubsup > :nth-child(3) { grid-column: 2; grid-row: 1; align-self: start; }
mroot > :nth-child(2) { math-depth: add(2); math-style: compact; position: absolute; left: 0.04em; top: -0.05em; }
msqrt, mroot { display: inline-block; position: relative; padding: 0.14em 0.12em 0 0.72em; vertical-align: baseline; }
mroot { padding-left: 1.08em; }
`

const (
	mathScriptScale       = 0.71
	mathScriptScriptScale = 0.5
	mathSuperShift        = 0.363
	mathSuperShiftCramped = 0.289
	mathSubShift          = 0.247
	mathFractionBaseBoost = 0.5
	mathBinarySpace       = 0.2222
	mathRelationSpace     = 0.2778
)

var mathMLNames = map[string]bool{
	"math": true, "mi": true, "mn": true, "mo": true, "mrow": true, "mfrac": true,
	"msup": true, "msub": true, "msubsup": true, "msqrt": true, "mroot": true,
	"mtext": true, "mspace": true, "mstyle": true, "mpadded": true, "mphantom": true,
	"menclose": true, "mover": true, "munder": true, "munderover": true, "ms": true,
}

// mathFontScale is the font-size factor for a change in math-depth.
func mathFontScale(diff int) float64 {
	switch {
	case diff == 0:
		return 1
	case diff < 0:
		return 1 / mathFontScale(-diff)
	case diff == 1:
		return mathScriptScale
	case diff == 2:
		return mathScriptScriptScale
	default:
		return mathScriptScriptScale * math.Pow(mathScriptScale, float64(diff-2))
	}
}

// applyMathMLStyle finishes the style of one MathML element after the
// cascade. Author font-size other than the keyword math wins.
func applyMathMLStyle(node *html.Node, parent, sty *ResolvedStyle, raw map[string]string) {
	if node == nil || len(node.Name) < 2 || node.Name[0] != 'm' || !mathMLNames[node.Name] {
		return
	}

	applyMathFontSize(node, parent, sty, raw)

	switch node.Name {
	case "mi":
		if utf8.RuneCountInString(strings.TrimSpace(node.TextContent())) == 1 {
			sty.FontItalic = true
		}
	case "mo":
		applyMathOperatorSpace(node, sty)
	}

	applyMathScriptShift(node, parent, sty)
}

func applyMathFontSize(node *html.Node, parent, sty *ResolvedStyle, raw map[string]string) {
	if parent == nil {
		return
	}

	rawVal, hasRaw := raw["font-size"]
	isMathFont := hasRaw && strings.ToLower(strings.TrimSpace(rawVal)) == "math"
	if hasRaw && !isMathFont {
		return
	}

	// <math> resets math-depth to 0 in the UA stylesheet; do not scale UP when
	// resetting from an ancestor's positive math-depth unless font-size: math is explicit.
	diff := mathDepthOf(sty) - mathDepthOf(parent)
	if node != nil && node.Name == "math" && !isMathFont && diff < 0 {
		return
	}

	ratio := mathFontScale(diff)
	if ratio == 1 {
		return
	}

	old := sty.FontSize
	sty.FontSize = parent.FontSize * ratio

	if sty.LineHeightUnitless > 0 {
		sty.LineHeight = sty.FontSize * sty.LineHeightUnitless
	} else if old > 0 {
		sty.LineHeight *= sty.FontSize / old
	}
}

// applyMathOperatorSpace adds the operator spacing of a binary or relation
// operator that sits between two siblings.
func applyMathOperatorSpace(node *html.Node, sty *ResolvedStyle) {
	var space float64

	switch strings.TrimSpace(node.TextContent()) {
	case "+", "-", "−", "±", "×", "÷", "*":
		space = mathBinarySpace
	case "=", "<", ">", "≤", "≥", "≠", "≈":
		space = mathRelationSpace
	default:
		return
	}

	hasPrev, hasNext := false, false

	if node.Parent != nil {
		seen := false

		for _, sib := range node.Parent.Children {
			if sib.Type != html.ElementNode {
				continue
			}

			if sib == node {
				seen = true

				continue
			}

			if seen {
				hasNext = true
			} else {
				hasPrev = true
			}
		}
	}

	if hasPrev && hasNext {
		sty.MarginLeft += space * sty.FontSize
		sty.MarginRight += space * sty.FontSize
	}
}

// applyMathScriptShift raises or lowers the script child of msup, msub and
// msubsup. A superscript sits lower when the msup is in compact math-shift.
func applyMathScriptShift(node *html.Node, parent, sty *ResolvedStyle) {
	if parent == nil || node.Parent == nil {
		return
	}

	kind := node.Parent.Name
	if kind != "msup" && kind != "msub" {
		return
	}

	index := -1
	count := 0
	base := ""

	for _, sib := range node.Parent.Children {
		if sib.Type != html.ElementNode {
			continue
		}

		if count == 0 {
			base = sib.Name
		}

		if sib == node {
			index = count
		}

		count++
	}

	var shift float64

	em := parent.FontSize

	switch {
	case index == 1 && kind == "msup", index == 2 && kind == "msubsup":
		shift = mathSuperShift
		if parent.declared().MathShift == mathKeywordCompact {
			shift = mathSuperShiftCramped
		}

		if base == "mfrac" {
			shift += mathFractionBaseBoost
		}
	case index == 1 && (kind == "msub" || kind == "msubsup"):
		shift = -mathSubShift
	default:
		return
	}

	sty.editInlineText().VerticalAlignShift = shift * em
}
