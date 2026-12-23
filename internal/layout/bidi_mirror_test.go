package layout

import (
	"slices"
	"testing"
)

func TestBracketsMirrorInRightToLeftText(t *testing.T) {
	t.Parallel()

	res := layoutHTML(t, `<body style="margin:0"><p dir="rtl">אא (בב) [גג].</p>`)

	// Left to right as painted: the period, then both pairs still opening left.
	if got, want := lineWords(res), []string{".[ גג ] ( בב ) אא"}; !slices.Equal(got, want) {
		t.Fatalf("lines %q, want %q", got, want)
	}
}

// Expectations match Chrome 143, which reverses characters under an override.
func TestRightToLeftOverrideBreaksThenReverses(t *testing.T) {
	t.Parallel()

	res := layoutHTML(t, `<body style="margin:0;font:20px 'Liberation Sans'">`+
		`<div style="direction:rtl;unicode-bidi:bidi-override;width:110px">one two (three) four five</div>`)

	want := []string{"owt eno", "ruof ( eerht )", "evif"}
	if got := lineWords(res); !slices.Equal(got, want) {
		t.Fatalf("lines %q, want %q", got, want)
	}
}

func TestInlineRightToLeftOverride(t *testing.T) {
	t.Parallel()

	res := layoutHTML(t, `<body style="margin:0"><p>a `+
		`<span style="direction:rtl;unicode-bidi:bidi-override">ABC (12)</span> b</p>`)

	if got, want := paintedText(res), "a (21) CBA b"; got != want {
		t.Fatalf("painted %q, want %q", got, want)
	}
}
