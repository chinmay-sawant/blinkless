package layout_test

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/chinmay-sawant/blinkless/html"
	"github.com/chinmay-sawant/blinkless/layout"
)

const hoverTablePage = `<html><head><style>table{border-collapse:collapse}td,th{padding:4px;border-bottom:1px solid #123456}tr+tr td{border-left:2px solid #345678}%s</style></head><body>
<p id="above">above</p><table id="grid">
<thead id="head"><tr id="h"><th id="h1">A</th><th>B</th></tr></thead>
<tbody id="rows">
<tr id="r1"><td id="a1">a1</td><td>b1</td></tr>
<tr id="r2"><td id="a2" rowspan="2">a2</td><td>b2</td></tr>
<tr id="r3"><td id="b3">b3</td></tr>
<tr><td id="a4">a4</td><td>b4</td></tr>
<tr id="r5"><td id="a5"><table><tr id="n1"><td id="n1a">x</td><td>y</td></tr><tr><td>z</td><td>w</td></tr></table></td><td>b5</td></tr>
</tbody>
<tfoot><tr id="f"><td id="f1">f</td><td>g</td></tr></tfoot>
</table></body></html>`

// hoverTableSteps moves the pointer over every kind of row, from one row to the
// next, and off the table.
var hoverTableSteps = []string{"a1", "r1", "r2", "a2", "r3", "b3", "a4", "h1", "h", "a5", "n1a", "n1", "r5", "f1", "f", "rows", "above", "", "r1"}

// redCells returns the text of the cells that paint a red background of their
// own or of their row.
func redCells(display *layout.Display) []string {
	red := map[uint64]bool{}

	for i := range display.Ops {
		paintOp := &display.Ops[i]
		if paintOp.Kind == layout.DisplayOpFillRect && paintOp.R == 1 && paintOp.G == 0 && paintOp.B == 0 {
			red[paintOp.ID] = true
		}
	}

	var cells []string

	// Inner boxes come last, and the operations of a cell hold those of the
	// cells inside it.
	for _, box := range slices.Backward(display.Boxes) {
		if (box.Tag == "td" || box.Tag == "th") && len(box.OperationIDs) > 0 && red[box.OperationIDs[0]] {
			red[box.OperationIDs[0]] = false
			cells = append(cells, strings.Join(strings.Fields(box.Text), " "))
		}
	}

	slices.Reverse(cells)

	return cells
}

func TestHoverTableRow(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		css  string
		want map[string][]string
	}{
		{"tr:hover{background:#f00}", map[string][]string{
			"a1": {"a1", "b1"}, "r1": {"a1", "b1"}, "a2": {"a2", "b2"}, "r2": {"a2", "b2"}, "r3": {"b3"}, "a4": {"a4", "b4"},
			"h1": {"A", "B"}, "n1a": {"xyzw", "x", "y", "b5"}, "f1": {"f", "g"}, "rows": nil, "above": nil, "": nil,
		}},
		{"tr:hover td{background:#f00}", map[string][]string{
			"a1": {"a1", "b1"}, "a4": {"a4", "b4"}, "h1": nil, "f": {"f", "g"}, "": nil,
		}},
		{"tbody:hover{background:#f00}", map[string][]string{
			"b3": {"a1", "b1", "a2", "b2", "b3", "a4", "b4", "xyzw", "b5"}, "h1": nil, "f1": nil,
		}},
		{"#n1:hover td{background:#f00}", map[string][]string{"n1a": {"x", "y"}, "a5": nil}},
		{"td:hover{background:#f00}", map[string][]string{"a1": {"a1"}, "r1": nil, "n1a": {"xyzw", "x"}}},
		{"tr:not(:hover) td{background:#f00}", map[string][]string{"n1": {"a1", "b1", "a2", "b2", "b3", "a4", "b4", "z", "w", "f", "g"}}},
	} {
		tree, err := html.Parse(fmt.Appendf(nil, hoverTablePage, test.css))
		if err != nil {
			t.Fatal(err)
		}

		for hover, want := range test.want {
			if got := redCells(layRetained(t, mustApply(t, tree, 400, 600, "", hover, ""))); !slices.Equal(got, want) {
				t.Errorf("%s on %q: red cells %q, want %q", test.css, hover, got, want)
			}
		}
	}
}

// TestHoverTablePatch moves the hover over the table and patches the subtrees
// HoverChangedScopes names, or lays the page out next to the shown display when
// one of them has no box. The page has to equal a fresh layout either way.
func TestHoverTablePatch(t *testing.T) {
	t.Parallel()

	for _, rules := range []string{
		"tr:hover{background:#f00}",
		"tr:hover{background:#f00}td:hover{background:rgba(0,0,255,.5)}",
		"tr:hover td{color:#f00;padding:6px}#grid:hover{background:#eee}",
		"td:hover{background:#00f}p:hover{color:#f00}",
	} {
		t.Run(rules, func(t *testing.T) {
			t.Parallel()

			tree, err := html.Parse(fmt.Appendf(nil, hoverTablePage, rules))
			if err != nil {
				t.Fatal(err)
			}

			display, last, patched := layRetained(t, mustApply(t, tree, 400, 600, "", "", "")), "", 0

			for _, hover := range hoverTableSteps {
				doc := mustApply(t, tree, 400, 600, "", hover, "")
				full := layRetained(t, doc)

				ids, ok := doc.HoverChangedScopes(last)
				if !ok {
					t.Fatalf("%q to %q: no scope", last, hover)
				}

				next := display

				if len(ids) > 0 {
					next, err = layout.RelayoutElements(t.Context(), doc, display, ids, layout.Options{})
				}

				if err != nil {
					next = full
				} else {
					patched++
				}

				comparePatchedPage(t, fmt.Sprintf("%q to %q", last, hover), next, full)

				display, last, err = next, hover, nil
			}

			t.Logf("%d of %d moves patched", patched, len(hoverTableSteps))
		})
	}
}

// A cell names its row, which has no box.
func TestTableCellRowID(t *testing.T) {
	t.Parallel()

	tree, err := html.Parse(fmt.Appendf(nil, hoverTablePage, ""))
	if err != nil {
		t.Fatal(err)
	}

	got := map[string]string{}

	for _, box := range layRetained(t, mustApply(t, tree, 400, 600, "", "", "")).Boxes {
		if box.RowID != "" {
			got[strings.Join(strings.Fields(box.Text), " ")] = box.RowID
		}
	}

	want := map[string]string{
		"A": "h", "B": "h", "a1": "r1", "b1": "r1", "a2": "r2", "b2": "r2", "b3": "r3", "a4": "rows", "b4": "rows",
		"xyzw": "r5", "x": "n1", "y": "n1", "b5": "r5", "f": "f", "g": "f",
	}
	if !maps.Equal(got, want) {
		t.Fatalf("rows %v, want %v", got, want)
	}
}
