package fonts

import "testing"

// A character the face lacks is painted as '?', so it must measure as '?'.
func TestMissingGlyphAdvancesAsQuestionMark(t *testing.T) {
	face, err := DefaultFont()
	if err != nil {
		t.Fatal(err)
	}

	const devanagariHa = 'ह'
	if face.GlyphID(devanagariHa) != 0 {
		t.Skip("default face covers Devanagari")
	}

	if got, want := face.Advance(devanagariHa), face.Advance('?'); got != want {
		t.Fatalf("Advance(missing) = %v, want the '?' advance %v", got, want)
	}
}
