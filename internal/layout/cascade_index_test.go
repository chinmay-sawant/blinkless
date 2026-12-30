package layout

import (
	"testing"

	"github.com/chinmay-sawant/blinkless/internal/css"
	"github.com/chinmay-sawant/blinkless/internal/html"
)

// The index only leaves out what the matcher would turn down.
func TestCascadeIndexKeepsMatches(t *testing.T) {
	t.Parallel()

	body := `<div class="a"><p class="b"><i>x</i></p><p class="c"><i class="d">x</i></p></div><p class="b"><i>x</i></p>`

	for selector, want := range map[string]string{
		`.a i`:                     "110",
		`.a .b i`:                  "100",
		`.b + .c i`:                "010",
		`.a > .b ~ .c > i`:         "010",
		`:is(.a) :where(i)`:        "110",
		`:is(.a .c, .none) :is(i)`: "010",
		`:is(.d, .a i)`:            "110",
		`:root i`:                  "111",
		`:not(.a) > i`:             "111",
		`.none i`:                  "000",
		`.a i.d, .c :is(i, .d)`:    "010",
	} {
		t.Run(selector, func(t *testing.T) {
			t.Parallel()

			root := mustParse(t, body)
			styles := resolveStyles(root, []*css.Stylesheet{sheet(t, selector+` { color: red }`)}, "screen", testViewport, 800)

			got := ""

			for _, node := range indexedElements(root, "i") {
				if styles[node].Color == [3]float64{1, 0, 0} {
					got += "1"
				} else {
					got += "0"
				}
			}

			if got != want {
				t.Errorf("matched %s, want %s", got, want)
			}
		})
	}
}

func indexedElements(root *html.Node, name string) []*html.Node {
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
