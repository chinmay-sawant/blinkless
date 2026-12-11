package css

import (
	"fmt"
	"strings"
	"testing"
)

func TestDisabledEnabledPseudos(t *testing.T) {
	t.Parallel()

	root := treeFor(t, `<html><body>
<button id="b1" disabled>a</button><button id="b2">b</button>
<input id="i1" disabled><input id="i2" type="hidden">
<div id="d">not a control</div>
<select id="s"><optgroup id="og" disabled><option id="o1">x</option></optgroup><option id="o2">y</option></select>
<fieldset id="fs" disabled><legend id="lg"><input id="inlegend"></legend><legend id="lg2"><input id="inlegend2"></legend>
<div><input id="infs"></div><select id="selinfs"><option id="optinfs">z</option></select><fieldset id="nested"></fieldset></fieldset>
<form><fieldset id="ok"><input id="inok"></fieldset></form>
</body></html>`)

	cases := []struct {
		id               string
		disabled, enable bool
	}{
		{"b1", true, false}, {"b2", false, true},
		{"i1", true, false}, {"i2", false, true},
		{"d", false, false},
		{"og", true, false}, {"o1", true, false}, {"o2", false, true}, {"s", false, true},
		{"fs", true, false}, {"infs", true, false}, {"nested", true, false},
		{"selinfs", true, false}, {"optinfs", false, true},
		{"inlegend", false, true}, {"inlegend2", true, false},
		{"ok", false, true}, {"inok", false, true},
	}

	for _, tc := range cases {
		n := byID(root, tc.id)
		if got := matchWithState(t, MatchState{}, ":disabled", n); got != tc.disabled {
			t.Errorf("#%s :disabled = %v, want %v", tc.id, got, tc.disabled)
		}

		if got := matchWithState(t, MatchState{}, ":enabled", n); got != tc.enable {
			t.Errorf("#%s :enabled = %v, want %v", tc.id, got, tc.enable)
		}
	}

	if !matchWithState(t, MatchState{}, "input:not(:disabled)", byID(root, "inok")) {
		t.Error("input:not(:disabled) should match an enabled input")
	}
}

func TestFocusWithinPseudo(t *testing.T) {
	t.Parallel()

	root := treeFor(t, `<html><body><div id="a"><div id="b"><input id="in"></div></div><div id="c"></div></body></html>`)

	cases := []struct {
		focus string
		id    string
		want  bool
	}{
		{"in", "in", true}, {"in", "b", true}, {"in", "a", true}, {"in", "c", false},
		{"b", "in", false}, {"", "a", false}, {"in", "a", true},
	}

	for _, tc := range cases {
		if got := matchWithState(t, MatchState{Focus: tc.focus}, ":focus-within", byID(root, tc.id)); got != tc.want {
			t.Errorf("focus=%q #%s :focus-within = %v, want %v", tc.focus, tc.id, got, tc.want)
		}
	}

	if got := matchWithState(t, MatchState{Focus: "in"}, "div:not(:focus-within)", byID(root, "c")); !got {
		t.Error("div:not(:focus-within) should match an unrelated div")
	}

	if SelectorIsElementLocal(mustSel(t, "div:focus-within")) {
		t.Error(":focus-within reads descendants, so it must not be element-local")
	}
}

func TestFocusWithinLargeTreeLinear(t *testing.T) {
	t.Parallel()

	var b strings.Builder
	b.WriteString(`<html><body><div id="wrap">`)
	for i := range 2000 {
		fmt.Fprintf(&b, `<div id="n%d"><span>x</span></div>`, i)
	}
	b.WriteString(`<div id="target-parent"><input id="focused"></div></div></body></html>`)

	root := treeFor(t, b.String())
	sel := mustSel(t, "div:focus-within")
	st := MatchState{Focus: "focused"}

	if !st.Matches(sel, byID(root, "wrap")) {
		t.Fatal("wrap should match :focus-within")
	}
	if !st.Matches(sel, byID(root, "target-parent")) {
		t.Fatal("target-parent should match :focus-within")
	}
	for i := range 2000 {
		if st.Matches(sel, byID(root, fmt.Sprintf("n%d", i))) {
			t.Fatalf("n%d should not match :focus-within", i)
		}
	}
}

func mustSel(t *testing.T, s string) Selector {
	t.Helper()

	sel, ok := parseSelector(s)
	if !ok {
		t.Fatalf("parseSelector(%q) failed", s)
	}

	return sel
}
