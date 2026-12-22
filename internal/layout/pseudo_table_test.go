package layout

import (
	"strings"
	"testing"
)

const tableReset = `table { border-spacing: 0; border-collapse: separate; } td, th { padding: 0; }`

func textRows(res *Result) string {
	return strings.ReplaceAll(opText(res), "|", " ")
}

func TestPseudoRowHostAddsCells(t *testing.T) {
	t.Parallel()

	res := layoutPseudo(t, `<table><tr><td>aa</td></tr><tr><td>bb</td></tr></table>`, tableReset+
		`table { counter-reset: r; } tr { counter-increment: r; }
		tr::before { content: counter(r) "."; } tr::after { content: "z"; display: table-cell; background: #f00; }`)

	one, aa := textOp(t, res, "1."), textOp(t, res, "aa")
	if !near(one.Y, aa.Y) || one.X >= aa.X {
		t.Errorf("number at (%.2f, %.2f), cell at (%.2f, %.2f): want one row, number first", one.X, one.Y, aa.X, aa.Y)
	}

	z := textOp(t, res, "z")
	if !near(z.Y, aa.Y) || z.X <= aa.X {
		t.Errorf("z at (%.2f, %.2f), want right of aa on its row", z.X, z.Y)
	}

	if got := pseudoRects(res, 1, 0, 0); len(got) != 2 {
		t.Errorf("cell backgrounds = %d, want 2", len(got))
	}
}

func TestPseudoTableHostAddsRows(t *testing.T) {
	t.Parallel()

	res := layoutPseudo(t, `<table><thead><tr><th>head</th></tr></thead><tfoot><tr><td>foot</td></tr></tfoot>
		<tbody><tr><td>body</td></tr></tbody></table>`, tableReset+
		`table::before { content: "first"; } table::after { content: "last"; display: block; }`)

	if got := textRows(res); got != "head first body last foot" {
		t.Errorf("row order = %q, want head first body last foot", got)
	}
}

func TestPseudoRowGroupHostAddsRows(t *testing.T) {
	t.Parallel()

	res := layoutPseudo(t, `<table><tbody><tr><td>body</td></tr></tbody></table>`, tableReset+
		`tbody::after { content: "more"; }`)

	body, more := textOp(t, res, "body"), textOp(t, res, "more")
	if !near(body.X, more.X) || more.Y <= body.Y {
		t.Errorf("more at (%.2f, %.2f), body at (%.2f, %.2f): want the row below", more.X, more.Y, body.X, body.Y)
	}
}

// A lone table-cell pseudo-element gets an anonymous table around it, which
// shrinks to its content.
func TestPseudoStrayTableCellShrinksToContent(t *testing.T) {
	t.Parallel()

	res := layoutPseudo(t, `<div>host</div>`,
		`div::before { content: ""; display: table-cell; width: 30pt; height: 8pt; background: #f00; }`)

	wantRect(t, redRect(t, res), 0, 0, 30, 8)
}

func TestPseudoAutoWidthStrayTableCellShrinks(t *testing.T) {
	t.Parallel()

	res := layoutPseudo(t, `<div>host</div>`,
		`div::before { content: "ab"; display: table-cell; background: #f00; }`)

	if got := redRect(t, res); got.W > 40 {
		t.Errorf("width = %.2f, want the width of its text", got.W)
	}
}
