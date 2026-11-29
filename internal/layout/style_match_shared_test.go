package layout

import (
	"testing"

	"github.com/chinmay-sawant/blinkless/internal/css"
	"github.com/chinmay-sawant/blinkless/internal/html"
)

const sharedMatchPage = `<html><body><section><span class="tick">a</span></section>` +
	`<div><span class="tick">b</span><span class="tick">c</span></div></body></html>`

// colorsOf resolves the fixture page and returns the .tick colors in order.
func colorsOf(t *testing.T, sheets []*css.Stylesheet, width float64) [][3]float64 {
	t.Helper()

	root := mustParse(t, sharedMatchPage)
	styles := resolveStyles(root, sheets, "screen", width, 800)

	var out [][3]float64
	for _, span := range tickSpans(t, root) {
		out = append(out, styles[span].Color)
	}

	return out
}

// A second layout of the same sheets reads the first layout's cached
// outcomes. It must still match the contextual selectors against its own
// tree, and a different viewport must not reuse a media-gated outcome.
func TestSharedMatchCacheAcrossLayouts(t *testing.T) {
	t.Parallel()

	sheets := []*css.Stylesheet{sheet(t, `.tick { color: red } section .tick { color: blue } `+
		`.tick + .tick { color: lime } @media (min-width: 900px) { .tick { color: black } }`)}

	want := [][3]float64{{0, 0, 1}, {1, 0, 0}, {0, 1, 0}}
	wide := [][3]float64{{0, 0, 1}, {0, 0, 0}, {0, 1, 0}}

	for pass := range 3 {
		if got := colorsOf(t, sheets, 600); !equalColors(got, want) {
			t.Fatalf("narrow pass %d colors = %v, want %v", pass, got, want)
		}
	}

	if got := colorsOf(t, sheets, 1000); !equalColors(got, wide) {
		t.Fatalf("wide colors = %v, want %v", got, wide)
	}

	if got := colorsOf(t, sheets, 600); !equalColors(got, want) {
		t.Fatalf("narrow after wide colors = %v, want %v", got, want)
	}
}

func equalColors(a, b [][3]float64) bool {
	if len(a) != len(b) {
		return false
	}

	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}

	return true
}

// resolveAll resolves the fixture page and returns every element's style in
// document order.
func resolveAll(t *testing.T, sheets []*css.Stylesheet, off bool) []*ResolvedStyle {
	t.Helper()

	root := mustParse(t, sharedMatchPage)
	ctx := &styleContext{
		ctx: t.Context(), sheets: sheets, media: "screen", viewportW: 700, viewportH: 800,
		properties: registeredProperties(sheets), sharedStylesOff: off, sharedMatchOff: off,
	}

	styles, _, err := resolveStylesCtxCount(root, ctx)
	if err != nil {
		t.Fatal(err)
	}

	ctx.releaseMatchCache()

	var out []*ResolvedStyle

	var walk func(*html.Node)
	walk = func(node *html.Node) {
		if node.Type == html.ElementNode {
			out = append(out, styles[node])
		}

		for _, child := range node.Children {
			walk(child)
		}
	}
	walk(root)

	return out
}

// Layouts that share records must resolve the same styles as layouts that do
// not, on every repeat, and a later layout must receive the very records an
// earlier one interned.
func TestSharedStyleSetMatchesUnsharedResolution(t *testing.T) {
	t.Parallel()

	sheets := []*css.Stylesheet{sheet(t, `body { font-size: 14px } .tick { color: red; padding: 2px } `+
		`section .tick { color: blue } .tick + .tick { color: lime } div { margin: 3px }`)}

	want := resolveAll(t, sheets, true)
	first := resolveAll(t, sheets, false)
	second := resolveAll(t, sheets, false)

	if len(first) != len(want) || len(second) != len(want) {
		t.Fatalf("element counts differ: %d %d %d", len(want), len(first), len(second))
	}

	for i := range want {
		if !styleInternEqual(want[i], first[i]) || !styleInternEqual(want[i], second[i]) {
			t.Fatalf("element %d: shared resolution differs from unshared", i)
		}

		if first[i] != second[i] {
			t.Fatalf("element %d: second layout did not reuse the interned record", i)
		}
	}
}
