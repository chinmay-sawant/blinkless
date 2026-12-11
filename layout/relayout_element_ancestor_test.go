package layout

import (
	"sync/atomic"
	"testing"
)

// patchAfterEdit warms a patch of element t, applies edit to the tree, and
// patches t again. It fails when the second call took the no-op shortcut.
func patchAfterEdit(t *testing.T, source string, edit func(setAttr func(id, name, value string))) *ElementPatch {
	t.Helper()

	tree := fastTree(t, source)
	styled := fastStyled(t, tree)
	display := fastRetained(t, styled)

	warm, err := RelayoutElement(t.Context(), styled, display, "t", Options{})
	if err != nil {
		t.Fatalf("warm relayout: %v", err)
	}

	edit(func(id, name, value string) {
		t.Helper()

		if !tree.SetAttribute(id, name, value) {
			t.Fatalf("SetAttribute(%q) reported no element", id)
		}
	})

	beforeHits := atomic.LoadInt64(&relayoutFastHits)

	second, err := RelayoutElement(t.Context(), styled, warm.Display, "t", Options{})
	if err != nil {
		t.Fatalf("relayout after the edit: %v", err)
	}

	if atomic.LoadInt64(&relayoutFastHits) != beforeHits || len(second.Ops) == 0 {
		t.Fatal("the no-op shortcut handed back the old display after a change it could not see")
	}

	return second
}

// TestFastNoopSeesAncestorClassChange pins that the no-op shortcut does not
// hide a change in an ancestor. The patched element's own subtree is
// identical, but a descendant selector now matches it.
func TestFastNoopSeesAncestorClassChange(t *testing.T) {
	patchAfterEdit(t,
		`<style>body{margin:0}#t{height:10px;width:50px}.hot #t{background:#f00}</style>`+
			`<div id="wrap"><p id="t">hi</p></div>`,
		func(set func(id, name, value string)) { set("wrap", "class", "hot") })
}

// TestFastNoopSeesPrecedingSiblingChange covers the sibling combinators: a
// class on an earlier sibling decides which rule the element matches.
func TestFastNoopSeesPrecedingSiblingChange(t *testing.T) {
	patchAfterEdit(t,
		`<style>body{margin:0}#t{height:10px;width:50px}.on + #t{background:#f00}</style>`+
			`<div id="wrap"><i id="s"></i><p id="t">hi</p></div>`,
		func(set func(id, name, value string)) { set("s", "class", "on") })
}

// TestFastNoopSeesHasChange covers :has(), which reads descendants of an
// ancestor that are not on the path to the element.
func TestFastNoopSeesHasChange(t *testing.T) {
	patchAfterEdit(t,
		`<style>body{margin:0}#t{height:10px;width:50px}#wrap:has(.flag) #t{background:#f00}</style>`+
			`<div id="wrap"><b id="s"></b><p id="t">hi</p></div>`,
		func(set func(id, name, value string)) { set("s", "class", "flag") })
}

// TestFastNoopIgnoresUnrelatedAttributeOnSibling keeps the shortcut working
// when a sibling changes only an attribute no selector reads.
func TestFastNoopIgnoresUnrelatedAttributeOnSibling(t *testing.T) {
	tree := fastTree(t, `<style>body{margin:0}#t{height:10px;width:50px}.on + #t{background:#f00}</style>`+
		`<div id="wrap"><i id="s"></i><p id="t">hi</p></div>`)
	styled := fastStyled(t, tree)
	display := fastRetained(t, styled)

	warm, err := RelayoutElement(t.Context(), styled, display, "t", Options{})
	if err != nil {
		t.Fatalf("warm relayout: %v", err)
	}

	if !tree.SetAttribute("s", "title", "tip") {
		t.Fatal("SetAttribute reported no element")
	}

	beforeHits := atomic.LoadInt64(&relayoutFastHits)

	second, err := RelayoutElement(t.Context(), styled, warm.Display, "t", Options{})
	if err != nil {
		t.Fatalf("relayout: %v", err)
	}

	if second.Display != warm.Display || atomic.LoadInt64(&relayoutFastHits) != beforeHits+1 {
		t.Fatal("an unrelated sibling attribute defeated the no-op shortcut")
	}
}
