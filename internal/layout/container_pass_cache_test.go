package layout

import (
	"testing"

	"github.com/chinmay-sawant/blinkless/internal/css"
	"github.com/chinmay-sawant/blinkless/internal/html"
)

func containedElements(root *html.Node, name string) []*html.Node {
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

// The caches outlive a pass and must not keep what one container size decided.
func TestContainerPassesShareCaches(t *testing.T) {
	t.Parallel()

	sheets := []*css.Stylesheet{sheet(t, `div { container-type: inline-size } i { color: red }
		@container (min-width: 200px) { i { color: blue } section i { color: lime } .none { color: black } }`)}
	red, blue, lime := [3]float64{1, 0, 0}, [3]float64{0, 0, 1}, [3]float64{0, 1, 0}

	for pass, test := range []struct {
		first, second float64 // container widths, px
		want          [3][3]float64
	}{
		{300, 100, [3][3]float64{blue, lime, red}},
		{100, 300, [3][3]float64{red, red, blue}},
		{300, 300, [3][3]float64{blue, lime, blue}},
		{100, 100, [3][3]float64{red, red, red}},
		{300, 100, [3][3]float64{blue, lime, red}},
	} {
		root := mustParse(t, `<div><i>x</i><section><i>x</i></section></div><div><i>x</i></div>`)
		boxes := containedElements(root, "div")
		containers := map[*html.Node]sizeContainer{
			boxes[0]: {inlineSize: test.first * 0.75}, boxes[1]: {inlineSize: test.second * 0.75},
		}
		ctx := &styleContext{ctx: t.Context(), sheets: sheets, media: "screen", viewportW: 700, viewportH: 800, containers: containers}

		styles, _, err := resolveStylesCtxCount(root, ctx)
		if err != nil {
			t.Fatal(err)
		}

		for i, node := range containedElements(root, "i") {
			if got := styles[node].Color; got != test.want[i] {
				t.Errorf("pass %d, element %d: color %v, want %v", pass, i, got, test.want[i])
			}
		}

		if set := ctx.sharedMatches(); set == nil || len(set.entries) == 0 {
			t.Error("the pass shares no matches")
		}

		if ctx.memo.shared == nil {
			t.Error("the pass shares no styles")
		}

		// A pass that measured nothing keeps lists of its own.
		if got := resolveStyles(root, sheets, "screen", 700, 800)[containedElements(root, "i")[0]].Color; got != red {
			t.Errorf("pass %d without containers: color %v, want red", pass, got)
		}
	}
}
