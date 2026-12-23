package layout

import (
	"slices"
	"strings"

	"github.com/chinmay-sawant/blinkless/internal/css"
	"github.com/chinmay-sawant/blinkless/internal/html"
)

// Browser user-agent rules for lists inside lists, matching Chrome:
//
//	:is(dir,dl,menu,ol,ul) :is(dir,dl,menu,ol,ul) { margin-block: 0 }
//	:is(dir,menu,ol,ul) :is(dir,menu,ul) { list-style-type: circle }
//	:is(dir,menu,ol,ul) :is(dir,menu,ol,ul) :is(dir,menu,ul) { list-style-type: square }
//
// They stay at user-agent level (not a built-in sheet) so every author rule,
// layered or not, still wins.
const (
	uaListTopLevel uint8 = iota // not a list, or no list around it
	uaListInDL                  // only dl around it: no block margins
	uaListDepth1                // one bulleted or numbered list around it
	uaListDepth2                // two or more
)

// uaListNesting says which nesting rules apply to node. The style memo keys on
// it because the answer depends on ancestors, not on the matched rules.
func uaListNesting(node *html.Node) uint8 {
	if !isUAListName(node.Name) && !strings.EqualFold(node.Name, "dl") {
		return uaListTopLevel
	}

	nesting := uaListTopLevel

	for cur := node.Parent; cur != nil; cur = cur.Parent {
		switch {
		case strings.EqualFold(cur.Name, "dl"):
			nesting = max(nesting, uaListInDL)
		case !isUAListName(cur.Name):
		case nesting >= uaListDepth1:
			return uaListDepth2
		default:
			nesting = uaListDepth1
		}
	}

	return nesting
}

func isUAListName(name string) bool {
	return strings.EqualFold(name, "ul") || strings.EqualFold(name, "ol") ||
		strings.EqualFold(name, "menu") || strings.EqualFold(name, "dir")
}

// uaListRules returns node's user-agent declarations with the nesting rules.
func uaListRules(node *html.Node) []css.Declaration {
	rules := uaRules(node.Name)

	nesting := uaListNesting(node)
	if nesting == uaListTopLevel {
		return rules
	}

	rules = append(slices.Clip(rules),
		css.Declaration{Prop: "margin-top", Value: "0"},
		css.Declaration{Prop: "margin-bottom", Value: "0"},
	)

	if nesting >= uaListDepth1 && !strings.EqualFold(node.Name, "ol") && !strings.EqualFold(node.Name, "dl") {
		bullet := listStyleCircle
		if nesting == uaListDepth2 {
			bullet = listStyleSquare
		}

		rules = append(rules, css.Declaration{Prop: "list-style-type", Value: bullet})
	}

	return rules
}
