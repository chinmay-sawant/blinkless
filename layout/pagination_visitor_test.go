package layout

import (
	"reflect"
	"testing"

	"github.com/chinmay-sawant/blinkless/css"
	"github.com/chinmay-sawant/blinkless/html"
)

const visitorFixture = `<!DOCTYPE html><html><head><style>
	body { margin: 0; }
	section { break-inside: avoid; border-left: 3px solid #333; }
	table { width: 100%; border-collapse: collapse; }
</style></head><body>
	<section id="a" class="x"><h1>Title</h1>
		<table><thead><tr><th>Col</th></tr></thead>
		<tbody><tr><td>Val</td></tr><tr><td>Two</td></tr></tbody></table>
	</section>
	<section id="b"><p>Text</p></section>
</body></html>`

func visitorStyled(t *testing.T) *css.Document {
	t.Helper()

	doc, err := html.Parse([]byte(visitorFixture))
	if err != nil {
		t.Fatalf("parse html: %v", err)
	}

	styled, err := css.Apply(t.Context(), doc, css.Options{WidthPx: 600, HeightPx: 800, Media: "print"})
	if err != nil {
		t.Fatalf("css apply: %v", err)
	}

	return styled
}

// TestPaginationVisitorMatchesBoxes pins that the visitor sees exactly the
// boxes, in the same order and with the same indices, that the default path
// stores in Pagination.Boxes, and that it leaves Boxes empty.
func TestPaginationVisitorMatchesBoxes(t *testing.T) {
	t.Parallel()

	styled := visitorStyled(t)

	kept, err := DisplayListOptions(t.Context(), styled, Options{IncludePagination: true})
	if err != nil {
		t.Fatalf("display kept: %v", err)
	}
	defer kept.Release()

	var (
		seen    []PrintBox
		indices []int
	)

	visited, err := DisplayListOptions(t.Context(), styled, Options{
		IncludePagination: true,
		PaginationVisitor: func(meta *PaginationMeta, idx int, box *PrintBox) {
			if meta == nil {
				t.Error("visitor got nil meta")
			}

			indices = append(indices, idx)
			seen = append(seen, *box) // the PrintBox is reused, so copy it
		},
	})
	if err != nil {
		t.Fatalf("display visited: %v", err)
	}
	defer visited.Release()

	if len(visited.Pagination.Boxes) != 0 {
		t.Fatalf("Boxes has %d entries with a visitor, want 0", len(visited.Pagination.Boxes))
	}

	if want := len(kept.Pagination.Boxes); visited.Pagination.Count != want || kept.Pagination.Count != want {
		t.Fatalf("Count = %d (visited) / %d (kept), want %d", visited.Pagination.Count, kept.Pagination.Count, want)
	}

	for want, got := range indices {
		if got != want {
			t.Fatalf("visit %d got index %d", want, got)
		}
	}

	if !reflect.DeepEqual(seen, kept.Pagination.Boxes) {
		t.Fatalf("visited boxes differ from Pagination.Boxes\n got %d boxes\nwant %d boxes", len(seen), len(kept.Pagination.Boxes))
	}

	if visited.Pagination.RootColorScheme != kept.Pagination.RootColorScheme ||
		visited.Pagination.RootColorAdjust != kept.Pagination.RootColorAdjust {
		t.Fatalf("root color fields differ between visitor and kept paths")
	}
}

// TestSkipBoxesKeepsOpsAndPagination pins that dropping Display.Boxes changes
// nothing a PDF host reads: the ops, owners, order and pagination boxes match.
func TestSkipBoxesKeepsOpsAndPagination(t *testing.T) {
	t.Parallel()

	styled := visitorStyled(t)

	full, err := DisplayListOptions(t.Context(), styled, Options{IncludePagination: true})
	if err != nil {
		t.Fatalf("display full: %v", err)
	}
	defer full.Release()

	skipped, err := DisplayListOptions(t.Context(), styled, Options{IncludePagination: true, SkipBoxes: true})
	if err != nil {
		t.Fatalf("display skipped: %v", err)
	}
	defer skipped.Release()

	if len(full.Boxes) == 0 {
		t.Fatal("control display has no Boxes")
	}

	if len(skipped.Boxes) != 0 {
		t.Fatalf("SkipBoxes left %d Boxes", len(skipped.Boxes))
	}

	if !reflect.DeepEqual(full.Ops, skipped.Ops) ||
		!reflect.DeepEqual(full.OpOwners, skipped.OpOwners) ||
		!reflect.DeepEqual(full.Order, skipped.Order) ||
		!reflect.DeepEqual(full.Pagination, skipped.Pagination) {
		t.Fatal("SkipBoxes changed ops, owners, order or pagination")
	}
}
