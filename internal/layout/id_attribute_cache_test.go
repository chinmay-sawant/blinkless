package layout

import (
	"fmt"
	"strings"
	"testing"

	"github.com/chinmay-sawant/blinkless/internal/css"
	"github.com/chinmay-sawant/blinkless/internal/html"
)

func idCacheElements(root *html.Node, name string) []*html.Node {
	var out []*html.Node

	var walk func(*html.Node)
	walk = func(node *html.Node) {
		if node.Type == html.ElementNode && node.Name == name {
			out = append(out, node)
		}

		for _, child := range node.Children {
			walk(child)
		}
	}

	walk(root)

	return out
}

// Ids are unique, so a selector on the id attribute must not give every
// element a signature of its own.
func TestIDAttributeSelectorKeepsSignaturesShared(t *testing.T) {
	t.Parallel()

	for _, selector := range []string{`[id="other"]`, `[id$="-tail"]`, `[id^="head-" i]`, `[id~="word"]`, `[id]`, `:not([id])`} {
		t.Run(selector, func(t *testing.T) {
			t.Parallel()

			var body strings.Builder
			for i := range 50 {
				fmt.Fprintf(&body, `<i id="n%d" class="a">x</i>`, i)
			}

			ctx := &styleContext{sheets: []*css.Stylesheet{sheet(t, selector+` { color: red } .a { color: blue }`)}}
			for _, node := range idCacheElements(mustParse(t, body.String()), "i") {
				ctx.matchedRules(node, "")
			}

			if got := len(ctx.matchCache); got != 1 {
				t.Errorf("50 like elements have %d signatures, want 1", got)
			}
		})
	}
}

// Sharing must not hide what an id selector does tell apart.
func TestIDAttributeSelectorsMatchThroughCache(t *testing.T) {
	t.Parallel()

	body := `<i id="n1">x</i><i id="n2">x</i><i>x</i><i id="">x</i><i id="n1-tail">x</i>` +
		`<i id="n3">x</i><i>x</i><i id="HEAD-1">x</i><i id="b">x</i><i class="c" id="n4">x</i>`

	for selector, want := range map[string]string{
		`[id]`:             "1101110111",
		`:not([id])`:       "0010001000",
		`[id="n2"]`:        "0100000000",
		`[id$="-tail"]`:    "0000100000",
		`[id^="head-"]`:    "0000000000",
		`[id^="head-" i]`:  "0000000100",
		`#b`:               "0000000010",
		`#b, [id*="n"]`:    "1100110011",
		`:is(#n3, .c[id])`: "0000010001",
		`[id=""]`:          "0001000000",
	} {
		t.Run(selector, func(t *testing.T) {
			t.Parallel()

			ctx := &styleContext{sheets: []*css.Stylesheet{sheet(t, selector+` { color: red }`)}}

			var got strings.Builder
			for _, node := range idCacheElements(mustParse(t, body), "i") {
				fmt.Fprint(&got, len(ctx.matchedRules(node, "")))
			}

			if got.String() != want {
				t.Errorf("matched %s, want %s", got.String(), want)
			}
		})
	}
}

// An empty id is an id of its own to one rule and like any other to the next.
func TestIDAttributePresenceBesideEmptyValue(t *testing.T) {
	t.Parallel()

	for _, body := range []string{`<i id="x">x</i><i id="">x</i><i>x</i>`, `<i id="">x</i><i id="x">x</i><i>x</i>`} {
		ctx := &styleContext{sheets: []*css.Stylesheet{sheet(t, `[id] { color: red } [id=""] { margin: 0 }`)}}

		for _, node := range idCacheElements(mustParse(t, body), "i") {
			value, found := node.AttrValue("id")
			want := 0

			if found {
				want = 1
				if value == "" {
					want = 2
				}
			}

			if got := len(ctx.matchedRules(node, "")); got != want {
				t.Errorf("%s: id %q matches %d rules, want %d", body, value, got, want)
			}
		}
	}
}
