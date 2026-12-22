package layout

import (
	"math"
	"testing"
)

// A cell whose only content is an empty sized inline-block still has a line
// box, so the row takes its height. The wanted row heights are headless Chrome
// getBoundingClientRect values in CSS px.
func TestEmptyInlineBlockSizesTableCell(t *testing.T) {
	t.Parallel()

	const css = `body{margin:0;font:16px/20px serif}table{border-spacing:2px}td{padding:1px;background:#ff0000}
span{display:inline-block;width:20px;height:30px}`

	cases := map[string]struct {
		html string
		want float64
	}{
		"only":       {`<table><tr><td><span></span></td></tr></table>`, 37},
		"whitespace": {`<table><tr><td> <span></span> </td></tr></table>`, 37},
		"block":      {`<table><tr><td><div style="height:30px"></div></td></tr></table>`, 32},
		"newlines":   {"<table><tr><td>\n  <span></span>\n  </td></tr></table>", 37},
		"inDiv":      {`<table><tr><td><div><span></span></div></td></tr></table>`, 37},
	}

	for name, tc := range cases {
		res := layoutHTML(t, tc.html, sheet(t, css))
		height := 0.0

		for _, op := range res.Ops {
			if op.Kind == OpFillRect && op.R == 1 && op.G == 0 {
				height = op.H / pxToPt(1)
			}
		}

		if math.Abs(height-tc.want) > 1 {
			t.Errorf("%s: cell height %.2fpx, want %.0fpx", name, height, tc.want)
		}
	}
}
