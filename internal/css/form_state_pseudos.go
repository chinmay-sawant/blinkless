package css

import "github.com/chinmay-sawant/blinkless/internal/html"

// Pseudo-classes that read form state or descendant focus.
const (
	pseudoClassDisabled    = "disabled"
	pseudoClassEnabled     = "enabled"
	pseudoClassFocusWithin = "focus-within"
)

// matchFocusWithin reports whether node is the focused element or contains
// it. Only the focused id is known, so the walk looks for it below node. The
// walk spends the shared visit budget, or a fresh one when the caller has
// none, and fails closed when it runs out.
func matchFocusWithin(state MatchState, node *html.Node) bool {
	if state.Focus == "" {
		return false
	}

	state = state.ensureHasBudget()

	var walk func(n *html.Node) bool

	walk = func(n *html.Node) bool {
		if !chargeHasVisit(state) {
			return false
		}

		if n.Type == html.ElementNode && matchStateID(state.Focus, n) {
			return true
		}

		for _, child := range n.Children {
			if walk(child) {
				return true
			}
		}

		return false
	}

	return walk(node)
}

// canBeDisabled reports whether the element is one that :disabled and
// :enabled apply to.
func canBeDisabled(node *html.Node) bool {
	for _, name := range [...]string{"button", "input", "select", "textarea", "fieldset", "optgroup", "option"} {
		if asciiEqualFold(node.Name, name) {
			return true
		}
	}

	return false
}

// matchDisabled reports whether node is a disabled form control.
func matchDisabled(node *html.Node) bool {
	if !canBeDisabled(node) {
		return false
	}

	return isDisabled(node)
}

// matchEnabled reports whether node is a form control that is not disabled.
func matchEnabled(node *html.Node) bool {
	if !canBeDisabled(node) {
		return false
	}

	return !isDisabled(node)
}

// isDisabled applies the HTML rules: the disabled attribute, an option inside
// a disabled optgroup, and a control inside a disabled fieldset unless it sits
// in that fieldset's first legend.
func isDisabled(node *html.Node) bool {
	if node.HasAttr("disabled") {
		return true
	}

	if asciiEqualFold(node.Name, "optgroup") {
		return false
	}

	if asciiEqualFold(node.Name, "option") {
		parent := node.Parent
		if parent != nil && asciiEqualFold(parent.Name, "optgroup") && parent.HasAttr("disabled") {
			return true
		}
	}

	return insideDisabledFieldset(node)
}

// insideDisabledFieldset walks the ancestors looking for a disabled fieldset
// whose first legend child is not on the path to node.
func insideDisabledFieldset(node *html.Node) bool {
	child := node

	for anc := node.Parent; anc != nil; child, anc = anc, anc.Parent {
		if !asciiEqualFold(anc.Name, "fieldset") || !anc.HasAttr("disabled") {
			continue
		}

		if first := firstLegendChild(anc); first != nil && first == child {
			continue
		}

		return true
	}

	return false
}

// firstLegendChild returns the first legend element child of fieldset.
func firstLegendChild(fieldset *html.Node) *html.Node {
	for _, c := range fieldset.Children {
		if c.Type == html.ElementNode && asciiEqualFold(c.Name, "legend") {
			return c
		}
	}

	return nil
}
