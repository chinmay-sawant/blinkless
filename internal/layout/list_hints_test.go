package layout

import (
	"testing"

	"github.com/chinmay-sawant/blinkless/internal/css"
	"github.com/chinmay-sawant/blinkless/internal/html"
)

func TestListTypeAttribute(t *testing.T) {
	t.Parallel()

	doc := mustParse(t, `<html><body>
<ol type="a"><li>x</li></ol><ol type="I"><li>x</li></ol><ul type="SQUARE"><li>x</li></ul>
<ul><li type="circle">x</li></ul><ol><li type="A">x</li></ol><ol type="i" class="own"><li>x</li></ol>
<ul type="a"><li>x</li></ul></body></html>`)
	author := sheet(t, `.own { list-style-type: square }`)
	styles := resolveStyles(doc, []*css.Stylesheet{author}, "print", testViewport, 800)

	// One entry per li, in document order.
	want := []string{
		listStyleLowerAlpha, listStyleUpperRoman, listStyleSquare,
		listStyleCircle, listStyleUpperAlpha, listStyleSquare, listStyleDisc,
	}

	var got []string

	var walk func(*html.Node)
	walk = func(node *html.Node) {
		if node.Name == "li" {
			got = append(got, styles[node].content().ListStyleType)
		}

		for _, child := range node.Children {
			walk(child)
		}
	}
	walk(doc)

	if len(got) != len(want) {
		t.Fatalf("got %d items, want %d", len(got), len(want))
	}

	for i := range want {
		if got[i] != want[i] {
			t.Errorf("item %d: list-style-type = %q, want %q", i, got[i], want[i])
		}
	}
}

func TestBlockquoteAndFigureDefaultMargins(t *testing.T) {
	t.Parallel()

	doc, err := html.Parse(`<html><body><blockquote>x</blockquote><figure>y</figure></body></html>`)
	if err != nil {
		t.Fatal(err)
	}

	styles := resolveStylesWith(doc, Options{}, nil)

	for _, name := range []string{"blockquote", "figure"} {
		node := findElement(doc, name)
		style := styles[node]

		// 1em of 16px is 12pt; 40px is 30pt.
		if style.MarginTop != 12 || style.MarginBottom != 12 || style.MarginLeft != 30 || style.MarginRight != 30 {
			t.Errorf("%s margins = %v %v %v %v, want 12 30 12 30", name,
				style.MarginTop, style.MarginRight, style.MarginBottom, style.MarginLeft)
		}
	}
}

func findElement(node *html.Node, name string) *html.Node {
	if node.Name == name {
		return node
	}

	for _, child := range node.Children {
		if found := findElement(child, name); found != nil {
			return found
		}
	}

	return nil
}
