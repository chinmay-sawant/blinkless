package layout

import (
	"errors"
	"sync/atomic"
	"testing"

	"github.com/chinmay-sawant/blinkless/css"
	"github.com/chinmay-sawant/blinkless/internal/pubstate"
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

// TestFastNoopInvalidatedByOverridePatch pins #1: after warming RelayoutElement
// and applying an in-place override patch, a subsequent RelayoutElement must
// revert to the base style instead of returning the overridden display as a
// no-op.
func TestFastNoopInvalidatedByOverridePatch(t *testing.T) {
	tree := fastTree(t, `<style>body{margin:0}#t{width:50px;height:20px;background:#00f}</style>`+
		`<div id="t">hi</div>`)
	styled := fastStyled(t, tree)
	display := fastRetained(t, styled)
	defer display.Release()

	warm, err := RelayoutElement(t.Context(), styled, display, "t", Options{})
	if err != nil {
		t.Fatalf("warm relayout: %v", err)
	}
	defer warm.Display.Release()

	overridden, err := RelayoutElementWithOverrides(
		t.Context(), styled, warm.Display, "t",
		[]Override{{Property: "width", Value: "120px"}}, Options{},
	)
	if err != nil {
		t.Fatalf("override relayout: %v", err)
	}
	defer overridden.Display.Release()

	if got := overridden.New.Dx(); got != 120 {
		t.Fatalf("overridden width = %d, want 120", got)
	}

	beforeHits := atomic.LoadInt64(&relayoutFastHits)

	reverted, err := RelayoutElement(t.Context(), styled, overridden.Display, "t", Options{})
	if err != nil {
		t.Fatalf("revert relayout: %v", err)
	}
	defer reverted.Display.Release()

	if atomic.LoadInt64(&relayoutFastHits) != beforeHits {
		t.Fatal("RelayoutElement took the no-op shortcut and returned stale overridden display")
	}

	if got := reverted.New.Dx(); got != 50 {
		t.Fatalf("reverted width = %d, want 50", got)
	}
}

// TestSubtreeFingerprintDistinguishesTagBoundaries pins #2: moving text across
// an element close tag or putting delimiter-like characters in text must not
// collide in relayoutSubtreeFingerprint.
func TestSubtreeFingerprintDistinguishesTagBoundaries(t *testing.T) {
	t.Parallel()

	fp := func(src string) uint64 {
		tree := fastTree(t, src)
		styled := fastStyled(t, tree)
		state, ok := pubstate.StyledOf(styled)
		if !ok {
			t.Fatal("StyledOf failed")
		}

		node := elementByID(state.Root, "t")
		if node == nil {
			t.Fatal("missing #t")
		}

		return relayoutSubtreeFingerprint(state, node)
	}

	a := fp(`<div id="t"><span>a</span></div>`)
	b := fp(`<div id="t"><span></span>a</div>`)
	if a == b {
		t.Fatal("tag-boundary edit produced identical fingerprint")
	}

	c := fp(`<div id="t">e:span;</div>`)
	d := fp(`<div id="t"><span></span></div>`)
	if c == d {
		t.Fatal("delimiter text spoofed an element tag in fingerprint")
	}
}

// TestFastNoopSeesSiblingEmptyChange pins #3 for :empty with a sibling
// combinator: adding text to a preceding sibling changes #s:empty + #t.
func TestFastNoopSeesSiblingEmptyChange(t *testing.T) {
	tree := fastTree(t, `<style>body{margin:0}#t{height:10px;width:50px}#s:empty + #t{background:#f00}</style>`+
		`<div id="wrap"><i id="s"></i><p id="t">hi</p></div>`)
	styled := fastStyled(t, tree)
	display := fastRetained(t, styled)
	defer display.Release()

	warm, err := RelayoutElement(t.Context(), styled, display, "t", Options{})
	if err != nil {
		t.Fatalf("warm relayout: %v", err)
	}
	defer warm.Display.Release()

	if !tree.SetText("s", "filled") {
		t.Fatal("SetText(s) failed")
	}

	beforeHits := atomic.LoadInt64(&relayoutFastHits)

	second, err := RelayoutElement(t.Context(), styled, warm.Display, "t", Options{})
	if err != nil {
		t.Fatalf("relayout after sibling empty change: %v", err)
	}
	defer second.Display.Release()

	if atomic.LoadInt64(&relayoutFastHits) != beforeHits || len(second.Ops) == 0 {
		t.Fatal("no-op shortcut missed sibling :empty change")
	}
}

// TestFastNoopSeesFocusWithinDescendantChange pins #3 for :focus-within:
// changing the id of a focused descendant outside #t changes #wrap:focus-within.
func TestFastNoopSeesFocusWithinDescendantChange(t *testing.T) {
	tree := fastTree(t, `<style>body{margin:0}#t{height:10px;width:50px}#wrap:focus-within #t{background:#f00}</style>`+
		`<div id="wrap"><span id="f"></span><p id="t">hi</p></div>`)

	styled, err := css.Apply(t.Context(), tree, css.Options{
		WidthPx: 400, HeightPx: 300, Media: "screen", Focus: "f",
	})
	if err != nil {
		t.Fatalf("css.Apply: %v", err)
	}

	display := fastRetained(t, styled)
	defer display.Release()

	warm, err := RelayoutElement(t.Context(), styled, display, "t", Options{})
	if err != nil {
		t.Fatalf("warm relayout: %v", err)
	}
	defer warm.Display.Release()

	if !tree.SetAttribute("f", "id", "other") {
		t.Fatal("SetAttribute(f, id) failed")
	}

	beforeHits := atomic.LoadInt64(&relayoutFastHits)

	second, err := RelayoutElement(t.Context(), styled, warm.Display, "t", Options{})
	if err != nil {
		t.Fatalf("relayout after focus-within change: %v", err)
	}
	defer second.Display.Release()

	if atomic.LoadInt64(&relayoutFastHits) != beforeHits || len(second.Ops) == 0 {
		t.Fatal("no-op shortcut missed :focus-within descendant change")
	}
}

// TestInertOverrideValidatesElementIDAndFontSize pins #26: the inert fast path
// must not mask mismatched ElementID errors or accept negative font-size.
func TestInertOverrideValidatesElementIDAndFontSize(t *testing.T) {
	tree := fastTree(t, `<style>body{margin:0}#box{width:50px;height:20px}</style><div id="box"></div>`)
	styled := fastStyled(t, tree)
	display := fastRetained(t, styled)
	defer display.Release()

	if _, err := RelayoutElementWithOverrides(
		t.Context(), styled, display, "box",
		[]Override{{ElementID: "other", Property: "font-size", Value: "16px"}}, Options{},
	); !errors.Is(err, ErrNoElement) {
		t.Fatalf("mismatched ElementID on textless box: err = %v, want ErrNoElement", err)
	}

	if _, err := RelayoutElementWithOverrides(
		t.Context(), styled, display, "box",
		[]Override{{Property: "font-size", Value: "-10px"}}, Options{},
	); !errors.Is(err, ErrInvalidOverrideValue) {
		t.Fatalf("negative font-size on textless box: err = %v, want ErrInvalidOverrideValue", err)
	}
}
