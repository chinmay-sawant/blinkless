package layout

import (
	"testing"

	"github.com/chinmay-sawant/blinkless/css"
	"github.com/chinmay-sawant/blinkless/html"
)

func TestDisplayListIncludePagination(t *testing.T) {
	t.Parallel()

	src := `<!DOCTYPE html><html><head><style>
		body { margin: 0; }
		section.wide { page: landscape; break-inside: avoid; }
		table { width: 100%; border-collapse: collapse; }
	</style></head><body>
		<section id="sec" class="wide">
			<table>
				<thead><tr><th>Col</th></tr></thead>
				<tbody><tr><td>Val</td></tr></tbody>
			</table>
		</section>
	</body></html>`

	doc, err := html.Parse([]byte(src))
	if err != nil {
		t.Fatalf("parse html: %v", err)
	}

	styled, err := css.Apply(t.Context(), doc, css.Options{WidthPx: 600, HeightPx: 800, Media: "print"})
	if err != nil {
		t.Fatalf("css apply: %v", err)
	}

	plain, err := DisplayListOptions(t.Context(), styled, Options{})
	if err != nil {
		t.Fatalf("display plain: %v", err)
	}
	defer plain.Release()

	if plain.Pagination != nil {
		t.Fatalf("Pagination populated without IncludePagination")
	}

	paged, err := DisplayListOptions(t.Context(), styled, Options{IncludePagination: true})
	if err != nil {
		t.Fatalf("display paged: %v", err)
	}
	defer paged.Release()

	if paged.Pagination == nil || len(paged.Pagination.Boxes) == 0 {
		t.Fatalf("Pagination missing or empty when IncludePagination is true")
	}

	var foundSection, foundTable, foundTheadCell, foundCell bool
	for _, b := range paged.Pagination.Boxes {
		if b.ID == "sec" {
			foundSection = true
			if b.PageName != "landscape" {
				t.Errorf("section PageName = %q, want %q", b.PageName, "landscape")
			}
			if b.BreakInside != "avoid" {
				t.Errorf("section BreakInside = %q, want %q", b.BreakInside, "avoid")
			}
			if b.OpEnd < b.OpStart || b.OpStart < 0 || b.OpEnd >= len(paged.Ops) {
				t.Errorf("section OpStart..OpEnd = %d..%d invalid for %d ops", b.OpStart, b.OpEnd, len(paged.Ops))
			}
		}
		if b.IsTable {
			foundTable = true
		}
		if b.IsThead {
			foundTheadCell = true
		}
		if b.IsTableCell {
			foundCell = true
		}
	}

	if !foundSection || !foundTable || !foundTheadCell || !foundCell {
		t.Fatalf("missing expected pagination boxes: section=%v table=%v theadCell=%v cell=%v",
			foundSection, foundTable, foundTheadCell, foundCell)
	}
}
