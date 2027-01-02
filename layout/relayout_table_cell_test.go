package layout_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/chinmay-sawant/blinkless/css"
	"github.com/chinmay-sawant/blinkless/html"
	"github.com/chinmay-sawant/blinkless/layout"
)

// dataGridSource is an auto-width table under a paragraph, the shape of a data
// grid: no row or cell but the edited ones has an id.
func dataGridSource(rows int) string {
	var out strings.Builder

	out.WriteString(`<html><head><style>*{box-sizing:border-box}body{margin:0;font:14px sans-serif}` +
		`table{width:100%;border-collapse:collapse}td,th{padding:5px 10px;border-bottom:1px solid #dde0e6;text-align:left}` +
		`</style></head><body><div><p id="value">0</p><table id="grid"><tr><th>Name</th><th>A</th><th>B</th><th>C</th></tr>`)

	for row := range rows {
		fmt.Fprintf(&out, `<tr id="r%d"><td id="t%d">Item number %d</td><td>%d</td><td>%d.5</td><td>open</td></tr>`,
			row, row, row, row*7, row*3)
	}

	out.WriteString(`</table><div id="after">After</div></div></body></html>`)

	return out.String()
}

// TestRelayoutTableCellMatchesFullLayout patches cells of an auto-width table,
// with text that fits its column and with text that moves every column, and
// compares each step with a full layout.
func TestRelayoutTableCellMatchesFullLayout(t *testing.T) {
	t.Parallel()

	for _, batch := range []bool{false, true} {
		t.Run(fmt.Sprintf("batch %t", batch), func(t *testing.T) {
			t.Parallel()
			patchTableCells(t, batch)
		})
	}
}

func patchTableCells(t *testing.T, batch bool) {
	t.Helper()

	tree, display := layTableRetained(t, dataGridSource(30))

	for step, edit := range []struct{ id, text string }{
		{"t2", "Changed 2"},
		{"t2", "Item number 9"},
		{"t7", ""},
		{"t7", "two words"},
		{"t2", "a name wider than every other"}, // the columns move
		{"t7", "short"},
		{"after", "Later"},
		{"t2", "Item 1"}, // and move back
		{"t29", "last"},
	} {
		if !tree.SetText(edit.id, edit.text) {
			t.Fatalf("step %d: no element %q", step, edit.id)
		}

		styled := mustApply(t, tree, 400, 300, "", "", "")

		next, err := patchOne(t, styled, display, edit.id, batch)
		if err != nil {
			t.Fatalf("step %d, %s = %q: %v", step, edit.id, edit.text, err)
		}

		display = next

		comparePatchedPage(t, fmt.Sprintf("step %d", step), display, layFreshDisplay(t, tree))
	}
}

// layFreshDisplay lays the tree out from nothing.
func layFreshDisplay(t *testing.T, tree *html.Document) *layout.Display {
	t.Helper()

	return layRetained(t, mustApply(t, tree, 400, 300, "", "", ""))
}

func patchOne(
	t *testing.T, styled *css.Document, display *layout.Display, elementID string, batch bool,
) (*layout.Display, error) {
	t.Helper()

	options := layout.Options{RetainState: true}
	if batch {
		return layout.RelayoutElements(t.Context(), styled, display, []string{elementID}, options)
	}

	patch, err := layout.RelayoutElement(t.Context(), styled, display, elementID, options)
	if err != nil {
		return nil, err
	}

	return patch.Display, nil
}
