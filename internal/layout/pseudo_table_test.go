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

	if got := pseudoRects(res, 1, 0); len(got) != 2 {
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

// Expected positions are Chrome's for the same document.
func TestPseudoAbsoluteOnTableHostsPaints(t *testing.T) {
	t.Parallel()

	const (
		body = `<div style="height:30pt"></div><div style="margin-left:40pt">
			<table><tbody><tr><td>x</td></tr><tr><td>x</td></tr></tbody></table></div>`
		base = `table { width: 200pt; } td { height: 20pt; }`
		box  = `content: ""; position: absolute; width: 10pt; height: 8pt; background: #f00;`
	)

	cases := map[string]struct {
		css        string
		x, y, w, h float64
	}{
		"table with insets":     {`table { position: relative; } table::after { ` + box + ` right: 0; bottom: 0; }`, 230, 62, 10, 8},
		"row group static":      {`tbody::before { ` + box + ` }`, 40, 30, 10, 8},
		"row group static last": {`tbody::after { ` + box + ` }`, 40, 70, 10, 8},
		"row static":            {`tr:last-child::after { ` + box + ` }`, 240, 50, 10, 8},
		"positioned row":        {`tr:last-child { position: relative; } tr:last-child::before { ` + box + ` bottom: 0; }`, 40, 62, 10, 8},
		"percentages": {`tbody { position: relative; } tbody::after { content: ""; position: absolute;
			left: 0; top: 50%; width: 50%; height: 25%; background: #f00; }`, 40, 50, 100, 10},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			res := layoutPseudo(t, body, tableReset+base+tc.css)

			wantRect(t, redRect(t, res), tc.x, tc.y, tc.w, tc.h)
		})
	}
}

// Consecutive table-cell boxes outside a row share one anonymous table, so
// they sit side by side as in Chrome.
func TestPseudoAdjacentStrayTableCellsShareATable(t *testing.T) {
	t.Parallel()

	const css = `.h::before { content: "aa"; display: table-cell; background: #f00; }
		.h::after { content: "bbbb"; display: table-cell; background: #00f; }
		.c { display: table-cell; width: 50pt; height: 12pt; background: #0f0; }`

	for name, tc := range map[string]struct {
		body string
		gap  float64
	}{
		"empty host":     {`<div class="h"></div>`, 0},
		"between a cell": {`<div class="h"> <div class="c"></div> </div>`, 50},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			res := layoutPseudo(t, tc.body, tableReset+css)

			red := redRect(t, res)
			blue := pseudoRects(res, 0, 1)

			if len(blue) != 1 {
				t.Fatalf("blue rects = %d, want 1", len(blue))
			}

			if !near(blue[0].Y, red.Y) || !near(blue[0].X, red.X+red.W+tc.gap) {
				t.Errorf("after at (%.2f, %.2f), before at (%.2f, %.2f, w %.2f): want one row with %.0fpt between",
					blue[0].X, blue[0].Y, red.X, red.Y, red.W, tc.gap)
			}
		})
	}
}
