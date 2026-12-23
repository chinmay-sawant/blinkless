package layout

import (
	"testing"
)

func TestReverseClustersKeepsMarksAndMirrors(t *testing.T) {
	t.Parallel()

	for in, want := range map[string]string{
		"\u05d0\u05b7\u05d1": "\u05d1\u05d0\u05b7",
		"\u05d0(\u05d1":      "\u05d1)\u05d0",
	} {
		if got := rtlSpan.ReplaceAllStringFunc(in, reverseClusters); got != want {
			t.Errorf("reverse %q = %q, want %q", in, got, want)
		}
	}

	// Punctuation outside the letters stays where it is.
	if got := rtlSpan.ReplaceAllStringFunc("(\u05d0\u05d1) 12", reverseClusters); got != "(\u05d1\u05d0) 12" {
		t.Errorf("parenthesized word = %q", got)
	}
}

// The op text is what the shaper receives: it turns Hebrew around once more,
// which gives the logical order Chrome 143 paints.
func TestLeftToRightOverrideTurnsTextForTheShaper(t *testing.T) {
	t.Parallel()

	res := layoutHTML(t, `<body style="margin:0"><div style="unicode-bidi:bidi-override">`+
		"\u05d0\u05d1 (\u05d2\u05d3) 12</div>")

	if got, want := paintedText(res), "\u05d1\u05d0 (\u05d3\u05d2) 12"; got != want {
		t.Fatalf("painted %q, want %q", got, want)
	}
}

func TestSpacesStayOutsideRightToLeftBoxes(t *testing.T) {
	t.Parallel()

	res := layoutHTML(t, `<body style="margin:0"><p dir="rtl">`+"\u05d0\u05d1 "+
		`<span style="border:1px solid red;padding:0 6px">`+"(\u05d2\u05d3) \u05d6\u05d7</span> \u05d4\u05d5</p>")

	// Left to right as painted. Ops are also split by font, so compare the
	// joined text.
	if got, want := paintedText(res), "\u05d4\u05d5 \u05d6\u05d7 (\u05d2\u05d3) \u05d0\u05d1"; got != want {
		t.Fatalf("painted %q, want %q", got, want)
	}
}
