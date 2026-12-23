package layout

import "github.com/chinmay-sawant/blinkless/internal/html"

const pseudoPlaceholder = "placeholder"

// placeholderStyle is the style of a control's placeholder text: the control's
// text style in Chrome's grey, then the author's ::placeholder rules. The
// second result is the opacity those rules set, else 1.
func (e *engine) placeholderStyle(node *html.Node, host ResolvedStyle) (ResolvedStyle, float64) {
	host.Color = placeholderColor

	if !e.styleRuleIndex().MayMatchPseudo(node, pseudoPlaceholder) {
		return host, 1
	}

	ctx := e.pseudoStyleContext()

	raw := cascadePseudoRaw(ctx, node, pseudoPlaceholder)
	if len(raw) == 0 {
		return host, 1
	}

	var style ResolvedStyle

	applyRawToUsed(nil, ctx, &host, &style, raw)

	return style, style.Opacity
}
