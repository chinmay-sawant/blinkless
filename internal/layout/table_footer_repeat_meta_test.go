package layout

import (
	"slices"
	"testing"
)

// cellFlags returns the IsThead and IsTfoot flag of every exported cell, in
// document order of the box tree.
func cellFlags(t *testing.T, res *Result) ([]bool, []bool) {
	t.Helper()

	meta := ExtractPaginationMeta(res, nil)
	if meta == nil {
		t.Fatal("no pagination metadata")
	}

	var head, foot []bool

	for _, pb := range meta.Boxes {
		if pb.IsTableCell {
			head = append(head, pb.IsThead)
			foot = append(foot, pb.IsTfoot)
		}
	}

	return head, foot
}

// A paginating backend repeats the footer group at the bottom of every page a
// table spans, so it has to know which cells form that group.
func TestPaginationMetaMarksFooterGroupCells(t *testing.T) {
	t.Parallel()

	const (
		head = `<thead><tr><th>Head</th></tr></thead>`
		body = `<tbody><tr><td>One</td></tr><tr><td>Two</td></tr></tbody>`
		foot = `<tfoot><tr><td>Total</td></tr></tfoot>`
	)

	// Rows are laid out head, body, footer whatever the source order.
	want := []bool{false, false, false, true}

	cases := map[string]string{
		"tfoot after tbody":  `<table>` + head + body + foot + `</table>`,
		"tfoot before tbody": `<table>` + head + foot + body + `</table>`,
		"collapsed borders": `<table style="border-collapse:collapse" border="1">` +
			head + body + foot + `</table>`,
		"css footer group": `<table>` + head + body +
			`<tbody style="display:table-footer-group"><tr><td>Total</td></tr></tbody></table>`,
	}

	for name, src := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			headFlags, footFlags := cellFlags(t, layoutHTML(t, src))
			if !slices.Equal(footFlags, want) {
				t.Fatalf("IsTfoot = %v, want %v", footFlags, want)
			}

			if !headFlags[0] || slices.Contains(headFlags[1:], true) {
				t.Fatalf("IsThead = %v, want the first cell only", headFlags)
			}
		})
	}
}

// Only the first footer group repeats; a second one is an ordinary row group.
func TestPaginationMetaSecondFooterGroupIsBody(t *testing.T) {
	t.Parallel()

	_, foot := cellFlags(t, layoutHTML(t, `<table><tfoot><tr><td>Total</td></tr></tfoot>`+
		`<tbody><tr><td>One</td></tr></tbody>`+
		`<tfoot><tr><td>Extra</td></tr></tfoot></table>`))

	if want := []bool{false, false, true}; !slices.Equal(foot, want) {
		t.Fatalf("IsTfoot = %v, want %v", foot, want)
	}
}

// A backend clones the footer row's op range as one block, so no body op may
// sit inside it, the collapsed grid included.
func TestTableFooterRowOpsAreSelfContained(t *testing.T) {
	t.Parallel()

	for name, style := range map[string]string{"separate": "", "collapse": "border-collapse:collapse"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			res := layoutHTML(t, `<table border="1" style="`+style+`">`+
				`<tfoot><tr><td>Total</td></tr></tfoot>`+
				`<tbody><tr><td>One</td></tr><tr><td>Two</td></tr></tbody></table>`)
			meta := ExtractPaginationMeta(res, nil)

			var body, foot []PrintBox

			for _, pb := range meta.Boxes {
				switch {
				case pb.IsTfoot:
					foot = append(foot, pb)
				case pb.IsTableCell:
					body = append(body, pb)
				}
			}

			if len(foot) != 1 || len(body) != 2 {
				t.Fatalf("got %d footer and %d body cells, want 1 and 2", len(foot), len(body))
			}

			for _, pb := range body {
				if pb.OpEnd >= foot[0].OpStart {
					t.Fatalf("body ops %d..%d overlap footer ops %d..%d",
						pb.OpStart, pb.OpEnd, foot[0].OpStart, foot[0].OpEnd)
				}
			}
		})
	}
}
