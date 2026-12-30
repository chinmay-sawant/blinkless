package style

import (
	"fmt"
	"strings"
	"testing"

	"github.com/chinmay-sawant/blinkless/internal/css"
	"github.com/chinmay-sawant/blinkless/internal/html"
)

func indexNode(t *testing.T, source, name string) *html.Node {
	t.Helper()

	root, err := html.Parse(source)
	if err != nil {
		t.Fatal(err)
	}

	node := findElementByName(root, name)
	if node == nil {
		t.Fatalf("no %s element", name)
	}

	return node
}

func TestRuleIndexKeepsSheetOrderOnEqualRuleOrder(t *testing.T) {
	t.Parallel()

	first := sheet(t, `div { color: red }`)
	second := sheet(t, `#x { color: blue }`)
	node := indexNode(t, `<html><body><div id="x"></div></body></html>`, "div")

	index := NewRuleIndex([]*css.Stylesheet{first, second})
	cands := index.Candidates(nil, node, "")
	cands = SortCandidates(cands)

	if len(cands) != 2 || cands[0].Sheet != 0 || cands[1].Sheet != 1 {
		t.Fatalf("candidates = %+v, want sheet 0 before sheet 1", cands)
	}
}

func TestRuleIndexFindsSelectorsByAnyClass(t *testing.T) {
	t.Parallel()

	index := NewRuleIndex([]*css.Stylesheet{sheet(t, `.second { color: red }`)})
	node := indexNode(t, `<html><body><div class="first second"></div></body></html>`, "div")

	if cands := index.Candidates(nil, node, ""); len(cands) != 1 {
		t.Fatalf("class candidates = %d, want 1", len(cands))
	}
}

func TestRuleIndexSeparatesPseudoElements(t *testing.T) {
	t.Parallel()

	index := NewRuleIndex([]*css.Stylesheet{sheet(t, `p::before { content: "x" }`)})
	node := indexNode(t, `<html><body><p></p></body></html>`, "p")

	if cands := index.Candidates(nil, node, "before"); len(cands) != 1 {
		t.Fatalf("before candidates = %d, want 1", len(cands))
	}

	if cands := index.Candidates(nil, node, ""); len(cands) != 0 {
		t.Fatalf("host candidates = %d, want 0", len(cands))
	}

	if !index.HasContent() {
		t.Fatal("content flag is false for a pseudo content rule")
	}
}

func TestRuleIndexMarksGroupedSelectorOnce(t *testing.T) {
	t.Parallel()

	index := NewRuleIndex([]*css.Stylesheet{sheet(t, `h1, .missing { color: red }`)})
	node := indexNode(t, `<html><body><h1 class="title"></h1></body></html>`, "h1")

	if cands := index.Candidates(nil, node, ""); len(cands) != 1 {
		t.Fatalf("grouped candidates = %d, want 1", len(cands))
	}
}

func TestRuleIndexContentFlagWithoutContentDecl(t *testing.T) {
	t.Parallel()

	index := NewRuleIndex([]*css.Stylesheet{sheet(t, `p::after { color: red }`)})
	if index.HasContent() {
		t.Fatal("content flag is true without a content declaration")
	}
}

func BenchmarkNewRuleIndex(b *testing.B) {
	var source strings.Builder
	for i := range 1024 {
		fmt.Fprintf(&source, ".item[data-rule-%c] { color: #123456; } ", 'a'+i%26)
	}

	source.WriteString(".item { color: #abcdef; }")

	stress, err := css.Parse(source.String())
	if err != nil {
		b.Fatalf("css.Parse: %v", err)
	}

	sheets := []*css.Stylesheet{stress}
	b.ReportAllocs()
	b.ResetTimer()

	for range b.N {
		idx := NewRuleIndex(sheets)
		if idx == nil {
			b.Fatal("nil index")
		}
	}
}

func BenchmarkNewRuleIndexVaried(b *testing.B) {
	var sb strings.Builder
	for i := range 1000 {
		fmt.Fprintf(&sb, ".cls%d { color: red; }\n", i%100)
		fmt.Fprintf(&sb, "#id%d { color: blue; }\n", i%50)
		fmt.Fprintf(&sb, "tag%d { color: green; }\n", i%30)
		fmt.Fprintf(&sb, "* { margin: 0; }\n")
	}
	s, err := css.Parse(sb.String())
	if err != nil {
		b.Fatal(err)
	}
	sheets := []*css.Stylesheet{s}
	b.ReportAllocs()
	b.ResetTimer()

	for range b.N {
		idx := NewRuleIndex(sheets)
		if idx == nil {
			b.Fatal("nil index")
		}
	}
}

func findElementByName(root *html.Node, name string) *html.Node {
	if root.Type == html.ElementNode && root.Name == name {
		return root
	}

	for _, child := range root.Children {
		if found := findElementByName(child, name); found != nil {
			return found
		}
	}

	return nil
}

func sheet(t *testing.T, src string) *css.Stylesheet {
	t.Helper()

	parsed, err := css.Parse(src)
	if err != nil {
		t.Fatal(err)
	}

	return parsed
}
