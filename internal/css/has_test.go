package css

import (
	"testing"

	"github.com/chinmay-sawant/blinkless/internal/html"
)

func byID(root *html.Node, idVal string) *html.Node {
	var found *html.Node

	var walk func(*html.Node)
	walk = func(count *html.Node) {
		if found != nil || count == nil {
			return
		}

		if count.Type == html.ElementNode && count.Attribute("id") == idVal {
			found = count

			return
		}

		for _, c := range count.Children {
			walk(c)
		}
	}
	walk(root)

	return found
}

func TestHasParseAndMatch(t *testing.T) {
	t.Parallel()
	root := treeFor(t, `<html><body>
		<table>
			<tr id="warn"><td class="warning">x</td></tr>
			<tr id="ok"><td>y</td></tr>
		</table>
		<section id="sec"><h2>Title</h2><p>body</p></section>
		<section id="empty"><p>only</p></section>
		<div id="a">A</div><p id="p1">P</p><span id="s">S</span><p id="p2">P2</p>
		<article id="art"><span class="footnote">fn</span></article>
		<article id="plain">no fn</article>
		<div id="neg"><span class="x">1</span></div>
		<div id="pos"><span class="y">2</span></div>
	</body></html>`)

	cases := []struct {
		sel  string
		id   string
		want bool
	}{
		{"tr:has(td.warning)", "warn", true},
		{"tr:has(td.warning)", "ok", false},
		{"section:has(> h2)", "sec", true},
		{"section:has(> h2)", "empty", false},
		{"div:has(+ p)", "a", true},
		{"div:has(+ p)", "neg", false},
		{"span:has(~ p)", "s", true},
		{"div:has(~ p)", "a", true},
		{"article:has(.footnote)", "art", true},
		{"article:has(.footnote)", "plain", false},
		{"div:has(span:not(.x))", "pos", true},
		{"div:has(span:not(.x))", "neg", false},
		{"tr:has(td.warning, td.missing)", "warn", true},
		{"tr:has(td.missing)", "warn", false},
	}
	for _, testCase := range cases {
		sel, ok := parseSelector(testCase.sel)
		if !ok {
			t.Fatalf("parseSelector(%q) failed", testCase.sel)
		}

		n := byID(root, testCase.id)
		if n == nil {
			t.Fatalf("missing id %q", testCase.id)
		}

		if got := Match(sel, n); got != testCase.want {
			t.Errorf("Match(%q, #%s) = %v, want %v", testCase.sel, testCase.id, got, testCase.want)
		}
	}
}

func TestHasInvalid(t *testing.T) {
	t.Parallel()

	invalid := []string{
		"div:has()",
		"div:has",
		"div:has(:has(span))",
		"div:has(::before)",
		"div:has(:before)",
		"div:has(span::after)",
	}
	for _, src := range invalid {
		if sel, ok := parseSelector(src); ok {
			t.Errorf("parseSelector(%q) ok unexpectedly: %+v", src, sel)
		}
	}
	// nested via stylesheet: whole rule dropped
	s := mustSheet(t, `div:has(:has(.x)) { color: red } p { color: blue }`)
	if len(s.Rules) != 1 || s.Rules[0].Selectors[0].Parts[0].Tag != "p" {
		t.Fatalf("expected only p rule, got %+v", s.Rules)
	}
}

func TestHasSpecificity(t *testing.T) {
	t.Parallel()

	cases := []struct {
		sel     string
		a, b, c int
	}{
		{"div:has(.warning)", 0, 1, 1},
		{"tr:has(td.warning)", 0, 1, 2},
		{"section:has(> h2)", 0, 0, 2},
		{"div:has(#x, .y)", 1, 0, 1},
		{"p:not(.a)", 0, 1, 1},
		{"div:has(span:not(.x))", 0, 1, 2},
	}
	for _, testCase := range cases {
		sel, ok := parseSelector(testCase.sel)
		if !ok {
			t.Fatalf("parseSelector(%q) failed", testCase.sel)
		}

		a, b, c := Specificity(sel)
		if a != testCase.a || b != testCase.b || c != testCase.c {
			t.Errorf("Specificity(%q) = (%d,%d,%d), want (%d,%d,%d)", testCase.sel, a, b, c, testCase.a, testCase.b, testCase.c)
		}
	}
}

// TestHasParenAfterQuotedSpan guards matchingParen against skipping the byte
// right after a quoted span. Before the fix the loop's idx++ advanced one
// byte past the closing quote, so the '(' in :has([t="a"(x)]) was never
// counted and the inner ')' was taken as the end of the :has() argument.
func TestHasParenAfterQuotedSpan(t *testing.T) {
	t.Parallel()

	cases := []struct {
		sel   string
		value string
	}{
		{`div:has([t="a"(x)])`, `"a"(x)`},
		{`div:has([t='a'(x)])`, `'a'(x)`},
		{`div:has([t="a"(x, y)])`, `"a"(x, y)`},
	}
	for _, testCase := range cases {
		checkHasParenSpan(t, testCase.sel, testCase.value)
	}

	// takeParenArg must terminate on the outer ')' even when a quoted span
	// is directly followed by '('.
	inner, end, ok := takeParenArg(`([t="a"(x)])`, 0)
	if !ok || inner != `[t="a"(x)]` || end != len(`([t="a"(x)])`) {
		t.Errorf("takeParenArg = (%q, %d, %v), want (%q, %d, true)", inner, end, ok, `[t="a"(x)]`, len(`([t="a"(x)])`))
	}
}

// checkHasParenSpan asserts one :has() attribute case keeps the quoted span
// and the paren that follows it.
func checkHasParenSpan(t *testing.T, selSrc, value string) {
	t.Helper()

	sel, ok := parseSelector(selSrc)
	if !ok {
		t.Errorf("parseSelector(%q) failed", selSrc)

		return
	}

	if len(sel.Parts) != 1 || len(sel.Parts[0].Pseudos) != 1 {
		t.Fatalf("parseSelector(%q) = %+v", selSrc, sel)
	}

	p := sel.Parts[0].Pseudos[0]
	if p.Name != pseudoClassHas || len(p.Has) != 1 || len(p.Has[0].Parts) != 1 {
		t.Fatalf("parseSelector(%q): pseudo = %+v", selSrc, p)
	}

	attrs := p.Has[0].Parts[0].Attrs
	if len(attrs) != 1 || attrs[0].Name != "t" || attrs[0].Value != value {
		t.Fatalf("parseSelector(%q): attrs = %+v, want value %q", selSrc, attrs, value)
	}
}

func TestNotMatch(t *testing.T) {
	t.Parallel()
	root := treeFor(t, `<html><body><p class="note">a</p><p>b</p></body></html>`)
	body := root.FirstChild("html").FirstChild("body")
	note := body.FirstChild("p")
	plain := note

	for _, c := range body.Children {
		if c.Type == html.ElementNode && c.Name == "p" && c.Attribute("class") == "" {
			plain = c
		}
	}

	sel, ok := parseSelector("p:not(.note)")
	if !ok {
		t.Fatal("parse")
	}

	if Match(sel, note) {
		t.Error("p:not(.note) should not match .note")
	}

	if !Match(sel, plain) {
		t.Error("p:not(.note) should match plain p")
	}
}

func TestHasRelativeChainBacktracksToAnchor(t *testing.T) {
	t.Parallel()

	root := treeFor(t, `<html><body>
		<div id="s"><div class="row"><div class="row"><i class="icon"></i></div></div></div>
		<div id="n"><div class="row"><p><i class="icon"></i></p></div></div>
		<div id="s2"><p class="x"></p><p class="x"><b class="y"></b></p></div>
		<div id="s3"><p class="x"></p><p class="x"></p><p class="x"><b class="y"></b></p></div>
		<div id="s4"><div class="row"><div class="row"></div><span class="row"></span></div></div>
	</body></html>`)

	cases := []struct {
		id   string
		sel  string
		want bool
	}{
		{"s", "> .row .icon", true},
		{"s", "> .row > .row > .icon", true},
		{"s", "> .row > .icon", false},
		{"n", "> .row .icon", true},
		{"n", "> .row > .icon", false},
		{"s", ".row .icon", true},
		{"s2", "> .x + .x > .y", true},
		{"s3", "> .x ~ .x > .y", true},
		{"s3", "> .x + .x > .y", true},
		{"s3", "> .x + .x + .x + .x > .y", false},
		{"s4", "> .row > .row", true},
	}

	for _, tc := range cases {
		subject := byID(root, tc.id)
		if subject == nil {
			t.Fatalf("missing #%s", tc.id)
		}

		sel, ok := parseSelector("#" + tc.id + ":has(" + tc.sel + ")")
		if !ok {
			t.Fatalf("parse failed for %q", tc.sel)
		}

		if got := Match(sel, subject); got != tc.want {
			t.Errorf("#%s:has(%s) = %v, want %v", tc.id, tc.sel, got, tc.want)
		}
	}
}

func TestHasSiblingAnchorMultiPart(t *testing.T) {
	t.Parallel()

	// With "+ .a .b" the leftmost element must be the next sibling; a nearer
	// ancestor of .b that also matches .a must not hide it.
	root := treeFor(t, `<html><body>
		<div id="host"></div><div class="a"><div class="a"><i class="b"></i></div></div>
	</body></html>`)

	sel, ok := parseSelector("#host:has(+ .a .b)")
	if !ok {
		t.Fatal("parse failed")
	}

	if !Match(sel, byID(root, "host")) {
		t.Error("#host:has(+ .a .b) = false, want true")
	}
}
