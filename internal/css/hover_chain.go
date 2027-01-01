package css

import (
	"slices"
	"sync/atomic"

	"github.com/chinmay-sawant/blinkless/internal/html"
)

// An element is hovered while the pointer is on it or on a descendant
// (Selectors 4, section 9.1), so the hovered id stands for a whole chain: the
// element that carries it and every ancestor.

// hoverChain is that chain in one version of a tree, innermost first.
type hoverChain struct {
	id      string
	version uint64
	nodes   []*html.Node
}

// hoverTree finds the chain once for all the matches of a state. The first
// :hover that is tried looks it up, so a sheet without one costs nothing.
type hoverTree struct {
	root  *html.Node
	chain atomic.Pointer[hoverChain]
}

// NewMatchState returns the state for elements of the tree at root.
func NewMatchState(root *html.Node, focus, hover, active string) MatchState {
	state := MatchState{Focus: focus, Hover: hover, Active: active, budget: nil, tree: nil}
	if root != nil && hover != "" {
		state.tree = &hoverTree{root: root}
	}

	return state
}

// Hovered reports whether :hover matches node.
func (st MatchState) Hovered(node *html.Node) bool {
	if st.Hover == "" || node == nil {
		return false
	}

	if st.tree == nil {
		return holdsID(node, st.Hover)
	}

	return slices.Contains(st.tree.hovered(st.Hover), node)
}

func (t *hoverTree) hovered(id string) []*html.Node {
	if chain := t.chain.Load(); chain != nil && chain.id == id && chain.version == t.root.MutationVersion {
		return chain.nodes
	}

	chain := &hoverChain{id: id, version: t.root.MutationVersion, nodes: appendIDChain(nil, t.root, id)}
	t.chain.Store(chain)

	return chain.nodes
}

// appendIDChain appends every element with the id and the ancestors of each.
func appendIDChain(dst []*html.Node, node *html.Node, id string) []*html.Node {
	before := len(dst)
	for _, child := range node.Children {
		dst = appendIDChain(dst, child, id)
	}

	if node.Type == html.ElementNode && (len(dst) > before || matchStateID(id, node)) {
		dst = append(dst, node)
	}

	return dst
}

// holdsID reports whether node or a descendant has the id.
func holdsID(node *html.Node, id string) bool {
	if node.Type != html.ElementNode {
		return false
	}

	return matchStateID(id, node) ||
		slices.ContainsFunc(node.Children, func(child *html.Node) bool { return holdsID(child, id) })
}
