package layout

import "testing"

// text-spacing-trim: normal closes up two adjacent fullwidth marks: the
// text after a closing bracket that is followed by an opening bracket sits
// half an em further left than under space-all. The shorthand carries the
// same keyword.
func TestTextSpacingTrimNormalClosesAdjacentBrackets(t *testing.T) {
	t.Parallel()

	endX := func(rule string) float64 {
		doc := layoutHTML(t, `<html><body style="margin:0"><p style="margin:0;font-size:20pt;`+rule+
			`">「a」「b」<span style="color:red">Zz</span></p></body></html>`)

		texts := opsOfKind(doc, OpText)
		if len(texts) == 0 {
			t.Fatalf("no text ops for %q", rule)
		}

		for _, op := range texts {
			if op.Text == "Zz" {
				return op.X
			}
		}

		t.Fatalf("no probe op for %q", rule)

		return 0
	}

	spaced := endX("text-spacing-trim:space-all")
	normal := endX("text-spacing-trim:normal")
	shorthand := endX("text-spacing:normal")

	const half = 20 * 0.5 // 20pt font, half an em

	if d := spaced - normal; d < half*0.9 || d > half*1.1 {
		t.Errorf("normal trimmed %.2fpt, want about %.2fpt (one 」「 pair)", d, half)
	}

	if shorthand != normal {
		t.Errorf("text-spacing:normal X=%.2f, want text-spacing-trim:normal %.2f", shorthand, normal)
	}
}
