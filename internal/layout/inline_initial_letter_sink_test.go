package layout

import (
	"fmt"
	"testing"
)

func TestInitialLetterSinkLinesExact(t *testing.T) {
	t.Parallel()

	variants := []struct {
		name  string
		extra string
	}{
		{"plain", ""},
		{"alphabetic", "initial-letter-align:alphabetic;"},
		{"hanging", "initial-letter-align:hanging;"},
		{"wrap-none", "initial-letter-wrap:none;"},
		{"wrap-first", "initial-letter-wrap:first;"},
	}

	for _, v := range variants {
		for _, topPx := range []float64{0, 13.3, 100, 157.5, 213.7, 300.2, 412.6} {
			doc := fmt.Sprintf(`<!DOCTYPE html><html><body style="margin:0">`+
				`<div style="margin-top:%.1fpx;font-size:8pt;line-height:1.3;border:1px solid #94a3b8;padding:4px 6px;width:96px;box-sizing:border-box;">`+
				`<span style="color:#1f4b99;font-weight:bold;margin-right:4px;initial-letter:3;%s">D</span>`+
				`rop cap text runs beside a tall first letter before returning to full width.`+
				`</div></body></html>`, topPx, v.extra)

			res := layoutHTML(t, doc)
			texts := opsOfKind(res, OpText)
			if len(texts) < 6 {
				t.Fatalf("%s topPx=%.1f: got %d text ops, want >= 6", v.name, topPx, len(texts))
			}
			marginX := texts[0].X
			indented := 0
			for _, op := range texts[1:] {
				if op.X > marginX+1 {
					indented++
				}
			}
			if indented != 3 {
				t.Errorf("%s topPx=%.1f: indented %d lines, want 3 (line4 x=%.4f marginX=%.4f text=%q)",
					v.name, topPx, indented, texts[4].X, marginX, texts[4].Text)
			}
		}
	}
}
