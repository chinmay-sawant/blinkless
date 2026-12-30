package layout

import (
	"strings"

	"github.com/chinmay-sawant/blinkless/internal/html"
)

// settleWideKeywords replaces the winners that are initial, unset or revert by
// what they stand for, so the parsers of single properties never see them.
// An unset property is like one that nothing declares: it inherits or takes its
// initial value. revert goes back to the user-agent value, and is unset without
// one. node is nil for generated boxes, which have no user-agent rules.
//
// inherit and revert-layer keep their own paths, and so do custom properties,
// the container properties and the logical box sides, which compete with the
// physical ones later.
func settleWideKeywords(wins map[string]cascadeWin, node *html.Node) {
	for prop, win := range wins {
		if !mayBeWideKeyword(win.value) || prop == allProperty ||
			strings.HasPrefix(prop, "--") || logicalSide(prop) ||
			strings.HasPrefix(prop, "container") {
			continue
		}

		switch resetValue(win.value) {
		case resetUnset:
			setInitial(wins, prop, win)
		case resetInitial:
			if initialIsUndeclared(prop) {
				setInitial(wins, prop, win)
			}
		case resetRevert:
			delete(wins, prop)

			if node == nil {
				continue
			}

			for _, d := range uaRulesForNode(node) {
				if d.Prop == prop {
					wins[prop] = cascadeWin{value: d.Value, order: cascadeUAOrder}
				}
			}

			// The hidden attribute and a closed dialog are user-agent rules too.
			if prop == "display" && uaHidden(node) {
				wins[prop] = cascadeWin{value: cssDisplayNone, order: cascadeUAOrder}
			}
		}
	}
}

// setInitial drops the winner of prop. A side of a box gets its initial value in
// words instead: user-agent rules declare whole shorthands, which would show
// through a side that is missing.
func setInitial(wins map[string]cascadeWin, prop string, win cascadeWin) {
	switch {
	case strings.HasPrefix(prop, "margin-"), strings.HasPrefix(prop, "padding-"):
		win.value = "0"
	case !strings.HasPrefix(prop, "border-"):
		delete(wins, prop)

		return
	case strings.HasSuffix(prop, "-width"):
		win.value = "medium"
	case strings.HasSuffix(prop, "-style"):
		win.value = cssDisplayNone
	case strings.HasSuffix(prop, "-color"):
		win.value = "currentcolor"
	default:
		delete(wins, prop)

		return
	}

	wins[prop] = win
}

// logicalSide reports whether prop names a side by the direction of the text.
func logicalSide(prop string) bool {
	return strings.Contains(prop, "-inline") || strings.Contains(prop, "-block")
}

// mayBeWideKeyword is a cheap test that nearly every value fails.
func mayBeWideKeyword(value string) bool {
	if value == "" {
		return false
	}

	switch value[0] {
	case 'i', 'I', 'u', 'U', 'r', 'R', ' ':
		return true
	default:
		return false
	}
}

// initialIsUndeclared lists the properties that do not inherit and whose own
// parser has no arm for initial. Leaving them undeclared gives the same value.
func initialIsUndeclared(prop string) bool {
	switch prop {
	case "top", "right", "bottom", "left":
		return true
	default:
		return strings.HasPrefix(prop, "background-") || strings.HasPrefix(prop, "border-") &&
			prop != "border-collapse" && prop != "border-spacing"
	}
}

// wideShorthandValue rewrites a wide keyword on the background and border
// shorthands. Both reset every longhand to a value that does not inherit, which
// is what none does and what the expansion of a shorthand understands.
func wideShorthandValue(prop, value string) string {
	switch prop {
	case "background", borderProperty, "border-top", "border-right", "border-bottom", "border-left":
	default:
		return value
	}

	if !mayBeWideKeyword(value) {
		return value
	}

	switch resetValue(value) {
	case resetInitial, resetUnset, resetRevert:
	default:
		return value
	}

	if prop == "background" {
		return "transparent none"
	}

	return cssDisplayNone
}
