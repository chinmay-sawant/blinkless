package css

import (
	"testing"

	"github.com/chinmay-sawant/blinkless/internal/html"
)

func matchWithState(t *testing.T, st MatchState, selText string, node *html.Node) bool {
	t.Helper()

	sel, ok := parseSelector(selText)
	if !ok {
		t.Fatalf("parseSelector(%q) failed", selText)
	}

	return st.Matches(sel, node)
}

func TestNotIsWhereCarryHoverFocusActive(t *testing.T) {
	t.Parallel()

	root := treeFor(t, `<html><body><a id="x" class="btn" href="#">x</a><a id="y" class="btn" href="#">y</a></body></html>`)
	x, y := byID(root, "x"), byID(root, "y")

	cases := []struct {
		st   MatchState
		sel  string
		node *html.Node
		want bool
	}{
		{MatchState{Hover: "x"}, ".btn:not(:hover)", x, false},
		{MatchState{Hover: "x"}, ".btn:not(:hover)", y, true},
		{MatchState{}, ".btn:not(:hover)", x, true},
		{MatchState{Hover: "x"}, "a:is(:hover, :focus)", x, true},
		{MatchState{Focus: "x"}, "a:is(:hover, :focus)", x, true},
		{MatchState{Focus: "x"}, "a:is(:hover, :focus)", y, false},
		{MatchState{Active: "y"}, "a:where(:active)", y, true},
		{MatchState{Active: "y"}, "a:where(:active)", x, false},
		{MatchState{}, "a:is(:hover, :focus)", x, false},
	}

	for _, tc := range cases {
		if got := matchWithState(t, tc.st, tc.sel, tc.node); got != tc.want {
			t.Errorf("%+v %q on #%s = %v, want %v", tc.st, tc.sel, tc.node.AttrExact("id"), got, tc.want)
		}
	}
}

func TestNthSpacedAnPlusB(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		arg  string
		a, b int
	}{
		{"2n + 1", 2, 1},
		{"2n+1", 2, 1},
		{"-n + 3", -1, 3},
		{"n + 2", 1, 2},
		{"3n - 1", 3, -1},
		{"2n", 2, 0},
	} {
		a, b, ok := parseAnPlusB(tc.arg)
		if !ok || a != tc.a || b != tc.b {
			t.Errorf("parseAnPlusB(%q) = %d,%d,%v want %d,%d", tc.arg, a, b, ok, tc.a, tc.b)
		}
	}

	if _, _, ok := parseAnPlusB("2n + + 1"); ok {
		t.Error("2n + + 1 must be rejected")
	}

	root := treeFor(t, `<html><body><ul><li id="l1"></li><li id="l2"></li><li id="l3"></li><li id="l4"></li><li id="l5"></li></ul></body></html>`)

	cases := []struct {
		sel  string
		id   string
		want bool
	}{
		{"li:nth-child(2n + 1)", "l1", true},
		{"li:nth-child(2n + 1)", "l2", false},
		{"li:nth-child(2n + 1)", "l5", true},
		{"li:nth-child(-n + 3)", "l3", true},
		{"li:nth-child(-n + 3)", "l4", false},
		{"li:nth-of-type( 2n + 1 )", "l3", true},
	}

	for _, tc := range cases {
		sel, ok := parseSelector(tc.sel)
		if !ok {
			t.Fatalf("parseSelector(%q) failed", tc.sel)
		}

		if got := Match(sel, byID(root, tc.id)); got != tc.want {
			t.Errorf("Match(%q, #%s) = %v, want %v", tc.sel, tc.id, got, tc.want)
		}
	}
}

func TestOnlyChildNthLastChildEmpty(t *testing.T) {
	t.Parallel()

	root := treeFor(t, `<html><body>
		<div id="solo"><p id="only"></p></div>
		<ul id="list"><li id="a"></li><li id="b"></li><li id="c"></li><li id="d"></li></ul>
		<span id="e1"></span><span id="e2"><!-- c --></span><span id="e3"> </span><span id="e4"><b></b></span>
	</body></html>`)

	nodes := map[string]*html.Node{}
	for _, id := range []string{"solo", "only", "list", "a", "b", "c", "d", "e1", "e2", "e3", "e4"} {
		nodes[id] = byID(root, id)
	}

	checkSelectorMatchIDs(t, nodes, []struct {
		sel  string
		id   string
		want bool
	}{
		{":only-child", "only", true},
		{":only-child", "a", false},
		{"p:only-child", "only", true},
		{"li:nth-last-child(1)", "d", true},
		{"li:nth-last-child(1)", "c", false},
		{"li:nth-last-child(2)", "c", true},
		{"li:nth-last-child(odd)", "d", true},
		{"li:nth-last-child(odd)", "c", false},
		{"li:nth-last-child(2n + 1)", "c", false},
		{"li:nth-last-child(2n + 1)", "b", true},
		{"li:nth-last-child(-n + 2)", "d", true},
		{"li:nth-last-child(-n + 2)", "b", false},
		{":empty", "e1", true},
		{":empty", "e2", true},
		{":empty", "e3", false},
		{":empty", "e4", false},
		{":empty", "only", true},
		{":empty", "solo", false},
	})
}
