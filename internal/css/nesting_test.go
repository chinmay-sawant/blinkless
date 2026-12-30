package css

import (
	"fmt"
	"math/rand"
	"strings"
	"testing"

	"github.com/chinmay-sawant/blinkless/internal/html"
)

// nestingApplied lists, for every element and its ::before, the declarations
// that apply in source order with their specificity and gates.
func nestingApplied(t *testing.T, source string, root *html.Node) string {
	t.Helper()

	sheet, err := Parse(source)
	if err != nil {
		t.Fatalf("%.200s: %v", source, err)
	}

	var out strings.Builder

	var walk func(node *html.Node)

	walk = func(node *html.Node) {
		for index := range sheet.Rules {
			rule := &sheet.Rules[index]
			best := map[string][3]int{}

			for _, sel := range rule.Selectors {
				a, b, c := computeSpecificity(sel)
				if x, y, z := Specificity(sel); x != a || y != b || z != c {
					t.Errorf("%s: cached specificity %d,%d,%d, want %d,%d,%d", source, x, y, z, a, b, c)
				}

				pseudo := sel.Parts[len(sel.Parts)-1].PseudoElement
				if pseudo == "" && !Match(sel, node) || pseudo != "" && !MatchPseudo(sel, node, pseudo) {
					continue
				}

				if spec, ok := best[pseudo]; !ok || a*1e6+b*1e3+c > spec[0]*1e6+spec[1]*1e3+spec[2] {
					best[pseudo] = [3]int{a, b, c}
				}
			}

			for _, pseudo := range []string{"", "before"} {
				if spec, ok := best[pseudo]; ok {
					for _, decl := range rule.Decls {
						fmt.Fprintf(&out, "%s#%s%s %s:%s %v %s %v %v %d\n", node.Name, node.Attribute("id"), pseudo,
							decl.Prop, decl.Value, spec, rule.Media, rule.Container != nil, rule.Supports != nil, rule.Layer)
					}
				}
			}
		}

		for _, child := range node.Children {
			if child.Type == html.ElementNode {
				walk(child)
			}
		}
	}
	walk(root)

	return out.String()
}

const nestingPage = `<html><body><div id="n1" class="a b"><p id="n2" class="c">x<b id="n3" class="a">y</b></p>
	<p id="n4" class="b">z</p><i id="n5" class="c d"></i></div><section id="n6" class="a"><div id="n7" class="d">
	<div id="n8" class="a c" title="&amp;">w</div></div><p id="n9">v</p></section></body></html>`

func nestingTree(t *testing.T) *html.Node {
	t.Helper()

	root, err := html.Parse(nestingPage)
	if err != nil {
		t.Fatal(err)
	}

	return root
}

func TestNestedRulesMatchPlainOnes(t *testing.T) {
	t.Parallel()

	for nested, plain := range map[string]string{
		`.a { p { x: 1 } }`:                                         `.a p { x: 1 }`,
		`.a { & p { x: 1 } }`:                                       `.a p { x: 1 }`,
		`.a { &.b { x: 1 } .c & { y: 2 } }`:                         `.a.b { x: 1 } .c .a { y: 2 }`,
		`.a { > p { x: 1 } + section { x: 2 } ~ section { x: 3 } }`: `.a > p { x: 1 } .a + section { x: 2 } .a ~ section { x: 3 }`,
		`.a { > .d & { x: 1 } }`:                                    `.a > .d .a { x: 1 }`,
		`.a { p&, b& { x: 1 } }`:                                    `p.a, b.a { x: 1 }`,
		`.a { &&.b { x: 1 } }`:                                      `.a.a.b { x: 1 }`,
		`.a > .c { && { x: 1 } }`:                                   `.a > .c:is(.a > .c) { x: 1 }`,
		`.a { & + & { x: 1 } & & { x: 2 } }`:                        `.a + .a { x: 1 } .a .a { x: 2 }`,
		`.a { p:not(& > p) { x: 1 } :not(&) { x: 2 } }`:             `p:not(.a > p) { x: 1 } :not(.a) { x: 2 }`,
		`.c { div:has(> &) { x: 1 } &:has(b) { x: 2 } }`:            `div:has(> .c) { x: 1 } .c:has(b) { x: 2 }`,
		`.a > .c { div:has(&) { x: 1 } }`:                           `div:has(:is(.a > .c)) { x: 1 }`,
		`p, #n4 { & { x: 1 } .a & { x: 2 } }`:                       `:is(p, #n4) { x: 1 } .a :is(p, #n4) { x: 2 }`,
		`.a, .d { p, b { x: 1 } }`:                                  `:is(.a, .d) p, :is(.a, .d) b { x: 1 }`,
		`div { i& { x: 1 } p& { x: 2 } section & { x: 3 } }`:        `section div { x: 3 }`,
		`#n8 { #n8& { x: 1 } #n1& { x: 2 } }`:                       `#n8:is(#n8) { x: 1 }`,
		`.a { p { b { x: 1 } } }`:                                   `.a p b { x: 1 }`,
		// Declarations keep their place in the cascade.
		`p { x: 1; .a & { x: 2 } x: 3 }`:          `p { x: 1 } .a p { x: 2 } p { x: 3 }`,
		`p { .a & { x: 2 } x: 3; y: 4 }`:          `.a p { x: 2 } p { x: 3; y: 4 }`,
		`p { x: 1; ; b { x: 2 }; ; y: 3 }`:        `p { x: 1 } p b { x: 2 } p { y: 3 }`,
		`p, #n4 { x: 1; b { y: 1 } x: 2 }`:        `p, #n4 { x: 1 } :is(p, #n4) b { y: 1 } p, #n4 { x: 2 }`,
		`p { --v: {a: b; c {d: e}}; b { x: 1 } }`: `p { --v: {a: b; c {d: e}} } p b { x: 1 }`,
		`p { --v: {a} {b} ; x: 2 }`:               `p { --v: {a} {b}; x: 2 }`,
		`p { x: "{&;}"; y: url(a;{&}) }`:          `p { x: "{&;}"; y: url(a;{&}) }`,
		// At-rules gate the declarations directly inside them.
		`.a { @media (min-width: 9px) { x: 1; p { x: 2 } } }`:                              `@media (min-width: 9px) { .a { x: 1 } .a p { x: 2 } }`,
		`@media print { .a { @media (min-width: 9px) { x: 1 } } }`:                         `@media print and (min-width: 9px) { .a { x: 1 } }`,
		`.a { @supports (x: y) { x: 1; @media print { x: 2 } } }`:                          `@supports (x: y) { .a { x: 1 } @media print { .a { x: 2 } } }`,
		`.a { @container (min-width: 9px) { & { x: 1 } x: 2 } }`:                           `@container (min-width: 9px) { .a { x: 1 } .a { x: 2 } }`,
		`@layer m { .a { @layer n { x: 1 } x: 2 } }`:                                       `@layer m { @layer n { .a { x: 1 } } .a { x: 2 } }`,
		`.a { @apply big; @font-face { x: 1 } @keyframes k { from { x: 1 } } p { x: 2 } }`: `.a p { x: 2 }`,
		// '&' does not stand for a pseudo-element, declarations do.
		`p::before { x: 1; @media print { x: 2 } &:hover { x: 3 } b { x: 4 } y: 5 }`: `p::before { x: 1 } @media print { p::before { x: 2 } } p::before { y: 5 }`,
		`p, i::before { b { x: 1 } }`:  `p b { x: 1 }`,
		`p { &::before { x: 1 } }`:     `p::before { x: 1 }`,
		`.a { &[title="&"] { x: 1 } }`: `.a[title="&"] { x: 1 }`,
		// What cannot be parsed is dropped alone.
		`p { x: 1; &b { x: 2 } b::nope { x: 3 } ..z { i { x: 4 } } y: 5 }`: `p { x: 1 } p { y: 5 }`,
		`p { x: 1; &(, b { x: 2 } } i { x: 3 }`:                            `p { x: 1 } i { x: 3 }`,
		`p { x: 1; @media } i { x: 3 }`:                                    `p { x: 1 } i { x: 3 }`,
		`& { x: 1 } p { x: 2 }`:                                            `p { x: 2 }`,
	} {
		root := nestingTree(t)

		if got, want := nestingApplied(t, nested, root), nestingApplied(t, plain, root); got != want {
			t.Errorf("%s\ngot:\n%swant, from %s:\n%s", nested, got, plain, want)
		}
	}
}

// TestNestedRulesRandom compares generated sheets with the definition of '&':
// the text ":is(<selectors of the rule around it>)".
func TestNestedRulesRandom(t *testing.T) {
	t.Parallel()

	pick := func(rng *rand.Rand, from ...string) string { return from[rng.Intn(len(from))] }
	selector := func(rng *rand.Rand) string {
		if rng.Intn(4) == 0 {
			return pick(rng, "p&", ".a &", "& &", "&&", ":not(&)", "&:not(.c &)", "div:has(> &)", "> .a &", "& + &", "#n1 &")
		}

		return pick(rng, "", "&", "& ", "> ", "+ ", "~ ", "& > ", "& ~ ") +
			pick(rng, ".a", ".c", ".b", ":first-child", ".a.b", ".a .c", ".d > .a", ":is(p, .a)", "#n8")
	}
	counter := 0

	var rule func(rng *rand.Rand, parent string, depth int) (string, string)

	rule = func(rng *rand.Rand, parent string, depth int) (string, string) {
		var texts, full []string

		for range 1 + rng.Intn(2) {
			text := selector(rng)
			if parent == "" {
				text = pick(rng, ".a", "p", "#n1", ".a > *", ".b, #n8", "div, .c", "body .a .c")
			}

			texts = append(texts, text)

			switch {
			case parent == "":
			case strings.ContainsAny(text[:1], ">+~") || !strings.Contains(text, "&"):
				text = "& " + text
			}

			full = append(full, strings.ReplaceAll(text, "&", ":is("+parent+")"))
		}

		var nested, plain strings.Builder

		own := strings.Join(full, ", ")

		for range 1 + rng.Intn(3) {
			if depth > 0 && rng.Intn(2) == 0 {
				inner, expanded := rule(rng, own, depth-1)
				nested.WriteString(inner)
				plain.WriteString(expanded)

				continue
			}

			counter++
			fmt.Fprintf(&nested, "x: %d; ", counter)
			fmt.Fprintf(&plain, "%s { x: %d }\n", own, counter)
		}

		return strings.Join(texts, ", ") + " { " + nested.String() + "}\n", plain.String()
	}

	root := nestingTree(t)
	applied := 0

	for seed := range int64(1500) {
		rng := rand.New(rand.NewSource(seed)) //nolint:gosec // repeatable test input
		nested, plain := rule(rng, "", 3)

		got, want := nestingApplied(t, nested, root), nestingApplied(t, plain, root)
		if got != want {
			t.Fatalf("seed %d: %s\ngot:\n%swant, from %s:\n%s", seed, nested, got, plain, want)
		}

		applied += strings.Count(got, "\n")
	}

	if applied < 1500 {
		t.Errorf("only %d declarations applied: the pages test nothing", applied)
	}
}

// TestNestedRulesKeepKey pins that one parent is written out, so the rule
// index can still find the rule by class.
func TestNestedRulesKeepKey(t *testing.T) {
	t.Parallel()

	sheet, err := Parse(`.a .b { &:hover { x: 1 } }`)
	if err != nil || len(sheet.Rules) != 1 {
		t.Fatalf("rules %v, error %v", sheet, err)
	}

	parts := sheet.Rules[0].Selectors[0].Parts
	if len(parts) != 2 || parts[1].Combinator != " " || len(parts[1].Classes) != 1 || parts[1].Classes[0] != "b" ||
		len(parts[1].Pseudos) != 1 {
		t.Errorf("parts %+v, want .a .b:hover", parts)
	}
}

// TestNestedRulesBounded pins that a small sheet cannot ask for exponential
// work, and that the rules after it survive.
func TestNestedRulesBounded(t *testing.T) {
	t.Parallel()

	root := nestingTree(t)

	for _, step := range []string{"&&", ".z & &, .a", "& &", "&:is(&, &) &", "b, c, d, e, f, g, h", ":not(&, &)", "@media (min-width: 1px)"} {
		source := ".a, .c { " + strings.Repeat(step+" { ", 100) + "x: 1" + strings.Repeat("}", 101) + " p { x: 2 }"

		sheet, err := Parse(source)
		if err != nil {
			t.Fatalf("%s: %v", step, err)
		}

		for index := range sheet.Rules {
			for _, sel := range sheet.Rules[index].Selectors {
				if cost := selectorCost(sel.Parts); cost > maxNestedSelectorCost {
					t.Errorf("%s: a selector of cost %d", step, cost)
				}
			}
		}

		if got := nestingApplied(t, source, root); !strings.Contains(got, "p#n2 x:2") {
			t.Errorf("%s: the rule after it is lost", step)
		}
	}

	// A parent that can be written out is copied once for a compound.
	classes := ".a.b" + strings.Repeat(".a", 14)

	sheet, err := Parse(classes + " { " + strings.Repeat("&", 4000) + " { x: 1 } }")
	if err != nil || len(sheet.Rules) != 1 {
		t.Fatalf("rules %v, error %v", sheet, err)
	}

	if got := len(sheet.Rules[0].Selectors[0].Parts[0].Classes); got != 16 {
		t.Errorf("%d classes, want 16", got)
	}

	many := strings.Repeat(".a, ", 2000) + ".a { " + strings.Repeat("x: 1; b { y: 1 } ", 2000) + "}"
	if _, err := Parse(many); err == nil {
		t.Error("two million repeated selectors were accepted")
	}
}

// TestNestedRulesMatchDeepPage pins that matching stays polynomial in the page
// depth. Without the memo each level multiplies the time by the depth, and this
// test does not end.
func TestNestedRulesMatchDeepPage(t *testing.T) {
	t.Parallel()

	root, err := html.Parse(strings.Repeat(`<div class="a">`, 100))
	if err != nil {
		t.Fatal(err)
	}

	leaf := root
	for len(leaf.Children) > 0 {
		leaf = leaf.Children[len(leaf.Children)-1]
	}

	const levels = 7

	for step, want := range map[string]bool{".z & &, .a": true, ".z & &, .y": false, ".a :not(.z & &)": true} {
		sheet, err := Parse(".a { " + strings.Repeat(step+" { ", levels) + "x: 1" + strings.Repeat("}", levels+1))
		if err != nil || len(sheet.Rules) != 1 {
			t.Fatalf("%s: rules %v, error %v", step, sheet, err)
		}

		got := false
		for _, sel := range sheet.Rules[0].Selectors {
			got = Match(sel, leaf) || got
		}

		if got != want {
			t.Errorf("%s: matched %v, want %v", step, got, want)
		}
	}
}
