package css

import (
	"sync"
	"weak"

	"github.com/chinmay-sawant/blinkless/internal/html"
)

// Pseudo-classes that read form state or descendant focus.
const (
	pseudoClassDisabled    = "disabled"
	pseudoClassEnabled     = "enabled"
	pseudoClassFocusWithin = "focus-within"

	focusCacheSoftCap = 256
	focusCacheHardCap = 1024
)

type focusIDEntry struct {
	version uint64
	focusID string
	nodes   []weak.Pointer[html.Node]
}

var (
	focusMu    sync.RWMutex
	focusCache map[weak.Pointer[html.Node]]*focusIDEntry
)

// matchFocusWithin reports whether node is the focused element or contains
// it. The focused node(s) for a document root are resolved once per
// (root, MutationVersion, Focus) and cached via weak pointers, so checking
// :focus-within across every element in a large document is O(depth) per node
// instead of O(N^2).
func matchFocusWithin(state MatchState, node *html.Node) bool {
	if state.Focus == "" || node == nil {
		return false
	}

	if node.Type == html.ElementNode && matchStateID(state.Focus, node) {
		return true
	}

	root := node
	for root.Parent != nil {
		root = root.Parent
	}

	focused := focusedNodesForRoot(state, root)
	for _, target := range focused {
		for cur := target.Parent; cur != nil; cur = cur.Parent {
			if cur == node {
				return true
			}
		}
	}

	return false
}

func focusedNodesForRoot(state MatchState, root *html.Node) []*html.Node {
	key := weak.Make(root)
	ver := root.MutationVersion

	focusMu.RLock()
	entry := focusCache[key]
	focusMu.RUnlock()

	if entry != nil && entry.version == ver && entry.focusID == state.Focus {
		out := make([]*html.Node, 0, len(entry.nodes))
		valid := true

		for _, wp := range entry.nodes {
			n := wp.Value()
			if n == nil {
				valid = false

				break
			}

			out = append(out, n)
		}

		if valid {
			return out
		}
	}

	var (
		found     []*html.Node
		exhausted bool
		walk      func(n *html.Node)
	)

	walk = func(n *html.Node) {
		if exhausted {
			return
		}

		if state.budget != nil && !chargeHasVisit(state) {
			exhausted = true

			return
		}

		if n.Type == html.ElementNode && matchStateID(state.Focus, n) {
			found = append(found, n)
		}

		for _, child := range n.Children {
			walk(child)
			if exhausted {
				return
			}
		}
	}

	walk(root)

	if !exhausted {
		weakNodes := make([]weak.Pointer[html.Node], len(found))
		for i, n := range found {
			weakNodes[i] = weak.Make(n)
		}

		newEntry := &focusIDEntry{
			version: ver,
			focusID: state.Focus,
			nodes:   weakNodes,
		}

		focusMu.Lock()
		if focusCache == nil {
			focusCache = make(map[weak.Pointer[html.Node]]*focusIDEntry)
		}

		if len(focusCache) >= focusCacheSoftCap {
			victims := len(focusCache) / 4
			for k := range focusCache {
				delete(focusCache, k)
				victims--
				if victims <= 0 {
					break
				}
			}
		}

		if len(focusCache) > focusCacheHardCap {
			focusCache = make(map[weak.Pointer[html.Node]]*focusIDEntry)
		}

		focusCache[key] = newEntry
		focusMu.Unlock()
	}

	return found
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

		return false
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
