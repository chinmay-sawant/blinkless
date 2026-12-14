package layout

import (
	"strings"
	"sync"

	"github.com/chinmay-sawant/blinkless/internal/css"
	"github.com/chinmay-sawant/blinkless/internal/html"
)

// Built-in user-agent rules for <q>. HTML says a q element shows quotation
// marks through q::before and q::after, with marks picked by the document language (see defaultQuotesForLang). The
// sheet goes first in the cascade, so any author rule for q wins. It is only
// added when the document holds a q element.
const uaQuotesCSS = `
q::before { content: open-quote; }
q::after { content: close-quote; }
`

var (
	uaQuotesOnce  sync.Once
	uaQuotesSheet *css.Stylesheet
	uaMathSheet   *css.Stylesheet
)

// scanUAElements reports whether the tree holds a q element and a math
// element, so each built-in sheet is added only when it can match.
func scanUAElements(node *html.Node) (hasQ, hasMath bool) {
	if node == nil {
		return false, false
	}

	if node.Type == html.ElementNode {
		switch node.Name {
		case "q":
			hasQ = true
		case "math":
			hasMath = true
		}
	}

	for _, child := range node.Children {
		childQ, childMath := scanUAElements(child)
		hasQ = hasQ || childQ
		hasMath = hasMath || childMath
	}

	return hasQ, hasMath
}

// withUAQuotes returns sheets with the built-in user-agent rules for the
// elements the document uses (q, math) in front of the author sheets, and
// sheets unchanged when the document uses none.
func withUAQuotes(root *html.Node, sheets []*css.Stylesheet) []*css.Stylesheet {
	hasQ, hasMath := scanUAElements(root)
	if !hasQ && !hasMath {
		return sheets
	}

	uaQuotesOnce.Do(func() {
		uaQuotesSheet, _ = css.Parse(uaQuotesCSS)
		uaMathSheet, _ = css.Parse(uaMathCSS)
	})

	out := make([]*css.Stylesheet, 0, len(sheets)+2)

	if hasQ && uaQuotesSheet != nil {
		out = append(out, uaQuotesSheet)
	}

	if hasMath && uaMathSheet != nil {
		out = append(out, uaMathSheet)
	}

	return append(out, sheets...)
}

// langQuotes holds the default marks for a primary language subtag: outer
// open and close, then inner open and close. English and anything unlisted
// use the curly defaults.
var langQuotes = map[string][4]string{
	"de": {"\u201e", "\u201c", "\u201a", "\u2018"},
	"fr": {"\u00ab\u00a0", "\u00a0\u00bb", "\u2039\u00a0", "\u00a0\u203a"},
	"es": {"\u00ab", "\u00bb", "\u201c", "\u201d"},
	"it": {"\u00ab", "\u00bb", "\u201c", "\u201d"},
	"ru": {"\u00ab", "\u00bb", "\u201e", "\u201c"},
	"ja": {"\u300c", "\u300d", "\u300e", "\u300f"},
	"zh": {"\u201c", "\u201d", "\u2018", "\u2019"},
}

// defaultQuotesForLang picks the default quotes from the nearest lang
// attribute on the node or an ancestor.
func defaultQuotesForLang(node *html.Node) quoteStyle {
	for cur := node; cur != nil; cur = cur.Parent {
		lang := cur.AttrExact("lang")
		if lang == "" {
			continue
		}

		lang = strings.ToLower(strings.TrimSpace(lang))
		if cut := strings.IndexAny(lang, "-_"); cut >= 0 {
			lang = lang[:cut]
		}

		if marks, ok := langQuotes[lang]; ok {
			return quoteStyle{
				opens:  []string{marks[0], marks[2]},
				closes: []string{marks[1], marks[3]},
			}
		}

		break
	}

	return defaultQuotes()
}
