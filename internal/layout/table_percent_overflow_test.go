package layout

import "testing"

// Wikipedia navboxes pair a 1% label column with a 100% list column.
func TestPercentColumnsDoNotExceedTheTable(t *testing.T) {
	t.Parallel()

	res := layoutHTML(t, `<html><body><table style="width:300pt;border-spacing:0"><tr>
<th style="width:1%;background:#f00">International</th>
<td style="width:100%;background:#00f">a b c</td></tr></table></body></html>`)

	for _, op := range res.Ops {
		if right := op.X + op.W; right > 307 {
			t.Fatalf("op reaches %v, want the 300pt table to end by 306pt", right)
		}
	}
}
