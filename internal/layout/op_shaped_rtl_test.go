package layout

import (
	"testing"

	pdf "github.com/chinmay-sawant/blinkless/internal/fonts"
)

func TestShapedTextTurnsHebrewAndArabicIntoVisualForm(t *testing.T) {
	t.Parallel()

	face, err := pdf.DefaultFont()
	if err != nil {
		t.Fatal(err)
	}

	for _, text := range []string{"שלום", "سلام"} {
		op := Op{Text: text, Font: face, Size: 12}

		want := pdf.ShapeTextFont(text, face)
		if got := op.ShapedText(); got != want || got == text {
			t.Errorf("ShapedText(%q) = %q, want the PDF form %q", text, got, want)
		}
	}

	latin := Op{Text: "office", Font: face, Size: 12}
	if got := latin.ShapedText(); got != latin.Text {
		t.Errorf("Latin text was reshaped to %q", got)
	}
}
