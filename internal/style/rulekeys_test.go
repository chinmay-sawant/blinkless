package style

import (
	"testing"

	"github.com/chinmay-sawant/blinkless/internal/css"
	"github.com/chinmay-sawant/blinkless/internal/html"
)

// Rules that cannot match an element must not be offered for it: with nested
// sheets and design tokens most of a sheet is :root, :is() and :where().
func TestRuleIndexFilesListsAndRoot(t *testing.T) {
	t.Parallel()

	index := NewRuleIndex([]*css.Stylesheet{sheet(t, `:root { --a: 1 } :where(.a, #b, i) { color: red }
		:is(.a):hover { color: red } :is(.a, .c) > :is(.a .c) { color: red } :is(:where(.a), :root) { color: red }`)})

	for source, want := range map[string]int{
		`<b></b>`:              0,
		`<b class="a"></b>`:    3,
		`<b class="c"></b>`:    1,
		`<b id="b"></b>`:       1,
		`<b class="a c"></b>`:  4,
		`<b class="a" id=b />`: 3,
	} {
		if got := SortCandidates(index.Candidates(nil, indexNode(t, source, "b"), "")); len(got) != want {
			t.Errorf("%s: %d candidates, want %d", source, len(got), want)
		}
	}

	if got := index.Candidates(nil, indexNode(t, `<p>`, "html"), ""); len(got) != 2 {
		t.Errorf("html: %d candidates, want the two for :root", len(got))
	}
}

// A list with a selector that fits any element, or with too many keys, is
// offered for all.
func TestRuleIndexKeepsOpenLists(t *testing.T) {
	t.Parallel()

	for _, selector := range []string{
		`:is(.a, [title])`, `:where(*, .a)`, `:is(.a, :not(.b))`, `:is(.a, :where(.b, :hover))`,
		`:is(.a, .b, .c, .d, .e, .f, .g, .h, .i, .j, .k, .l, .m, .n, .o, .p, .q)`,
	} {
		index := NewRuleIndex([]*css.Stylesheet{sheet(t, selector+` { color: red }`)})
		if got := index.Candidates(nil, indexNode(t, `<b></b>`, "b"), ""); len(got) != 1 {
			t.Errorf("%s: %d candidates, want 1", selector, len(got))
		}
	}
}

func TestRuleIndexNeedsAbove(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		selector string
		above    string
		ok       bool
	}{
		{`.a b`, "a", true},
		{`.a b`, "x", false},
		{`.a > .c b`, "a c x", true},
		{`.a > .c b`, "a", false},
		{`.a + b`, "", true},
		{`.a .c + b`, "a", true},
		{`.a .c + b`, "c", false},
		{`.a ~ .c b`, "c", true},
		{`:is(.a) b`, "x", false},
		{`:is(.a, .c) b`, "c", true},
		{`:not(.a) b`, "", true},
		{`p b`, "", true},
	} {
		index := NewRuleIndex([]*css.Stylesheet{sheet(t, test.selector+` { color: red }`)})

		var set ClassSet

		set.AddClasses(&html.Node{Type: html.ElementNode, Name: "p", Attrs: map[string]string{"class": test.above}})

		need := index.NeedsAbove(index.Candidates(nil, indexNode(t, `<b></b>`, "b"), "")[0])
		if got := need == nil || set.Holds(need); got != test.ok {
			t.Errorf("%s below %q: %v, want %v", test.selector, test.above, got, test.ok)
		}
	}
}
