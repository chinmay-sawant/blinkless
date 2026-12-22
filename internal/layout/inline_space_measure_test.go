package layout

import "testing"

// The space before or between inline elements counts towards max-content, so
// a shrink-to-fit box does not wrap its only line.
func TestMaxContentKeepsSpaceAcrossInlineElements(t *testing.T) {
	t.Parallel()

	for name, content := range map[string]string{
		"trailing":      `ITEMS INDEXED: <strong>100 / 100</strong>`,
		"between":       `<span>ITEMS</span> <span>INDEXED</span> <span>NOW</span>`,
		"trailing span": `<span>PAGES: </span><strong>42,850</strong>`,
		"both sides":    `<span>PAGES: </span> <strong> 42,850</strong>`,
	} {
		res := layoutHTML(t, `<div style="display:flex;justify-content:space-between;font-family:monospace">`+
			`<div>L</div><div style="display:flex"><span>`+content+`</span></div></div>`)

		lines := map[float64]bool{}
		for _, op := range opsOfKind(res, OpText) {
			if op.Text != "L" {
				lines[op.Y] = true
			}
		}

		if len(lines) != 1 {
			t.Errorf("%s: %d lines, want 1", name, len(lines))
		}
	}
}
