package layout

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"slices"
	"testing"

	pdf "github.com/chinmay-sawant/blinkless/internal/fonts"
)

// gsubVert is a GSUB table whose vert feature replaces glyphs[i] with
// forms[i]. glyphs must be in increasing order.
func gsubVert(glyphs, forms []uint16) []byte {
	words := func(values ...uint16) []byte {
		var out []byte
		for _, v := range values {
			out = binary.BigEndian.AppendUint16(out, v)
		}

		return out
	}

	// Header, an empty script list, one feature and one single-substitution
	// lookup.
	out := words(1, 0, 10, 12, 26)
	out = append(out, words(0)...)
	out = append(append(out, words(1)...), "vert"...)
	out = append(out, words(8, 0, 1, 0)...)
	out = append(out, words(1, 4, 1, 0, 1, 8)...)
	out = append(out, words(2, uint16(6+2*len(forms)), uint16(len(forms)))...) //nolint:gosec // tiny synthetic table
	out = append(out, words(forms...)...)
	out = append(out, words(1, uint16(len(glyphs)))...) //nolint:gosec // tiny synthetic table

	return append(out, words(glyphs...)...)
}

// withTable returns the sfnt data with table in place of its tag table.
func withTable(data []byte, tag string, table []byte) []byte {
	be := binary.BigEndian
	count := int(be.Uint16(data[4:6]))
	out := slices.Clone(data)

	for len(out)%4 != 0 {
		out = append(out, 0)
	}

	for i := range count {
		rec := out[12+16*i : 28+16*i]
		if string(rec[0:4]) == tag {
			be.PutUint32(rec[8:12], uint32(len(out)))    //nolint:gosec // tiny synthetic table
			be.PutUint32(rec[12:16], uint32(len(table))) //nolint:gosec // tiny synthetic table

			return append(out, table...)
		}
	}

	return nil
}

// vertFormsFont registers the Hangul test face with a vert feature that draws
// each key of forms with the glyph of its value.
func vertFormsFont(t *testing.T, forms map[rune]rune) (*pdf.Registry, *pdf.Font) {
	t.Helper()

	path := filepath.Join("..", "..", "testdata", "fonts", "NotoSansKR-HangulSubset.ttf")

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	base, err := pdf.ParseTTF(data)
	if err != nil {
		t.Fatal(err)
	}

	bySource := map[uint16]uint16{}

	for from, to := range forms {
		if base.GlyphID(from) == 0 || base.GlyphID(to) == 0 {
			t.Fatalf("test face lacks %q or %q", from, to)
		}

		bySource[base.GlyphID(from)] = base.GlyphID(to)
	}

	var glyphs, targets []uint16
	for glyph := range bySource {
		glyphs = append(glyphs, glyph)
	}

	slices.Sort(glyphs)

	for _, glyph := range glyphs {
		targets = append(targets, bySource[glyph])
	}

	dir := t.TempDir()

	data = withTable(data, "GSUB", gsubVert(glyphs, targets))
	if err := os.WriteFile(filepath.Join(dir, "vert.ttf"), data, 0o600); err != nil { //nolint:gosec // test temp dir
		t.Fatal(err)
	}

	face, err := pdf.ParseTTF(data)
	if err != nil {
		t.Fatal(err)
	}

	return pdf.ScanFontDirs([]string{dir}), face
}

// Upright runs draw the face's vert glyphs through the same characters, a
// turned bracket with a vertical form stands up in a 1em cell, and corner
// punctuation with a form is not moved again.
func TestVerticalGlyphForms(t *testing.T) {
	t.Parallel()

	reg, face := vertFormsFont(t, map[rune]rune{'。': '.', '：': '~'})
	cssSheet := sheet(t, `body{margin:0;font-family:"Noto Sans KR";font-size:20px}`)
	src := `<html><body><div style="writing-mode:vertical-rl;height:400px">한。：</div></body></html>`

	var ops []Op

	for _, op := range layoutHTMLRegistry(t, src, reg, cssSheet).Ops {
		if op.Kind == OpText {
			op.bindEmptyExtra()
			ops = append(ops, op)
		}
	}

	want := []string{"upright:한。："}
	if got := orientations(ops); !slices.Equal(got, want) {
		t.Fatalf("ops = %q, want %q", got, want)
	}

	// A face without a form for ： keeps it turned (TestVerticalMixedOrientation
	// covers the brackets).
	if isUprightRune(face, '：') != true || isUprightRune(nil, '：') {
		t.Error("： stands up only with a vertical form")
	}

	var glyphs []Op

	for _, op := range ops {
		if op.UprightText() {
			glyphs = append(glyphs, ExpandUprightOp(op)...)
		}
	}

	if len(glyphs) != 3 {
		t.Fatalf("glyphs = %d, want 3", len(glyphs))
	}

	drawn := glyphs[1].Font
	if drawn.GlyphID('。') != face.GlyphID('.') || drawn.GlyphID('：') != face.GlyphID('~') {
		t.Errorf("upright face draws %d %d", drawn.GlyphID('。'), drawn.GlyphID('：'))
	}

	if drawn.GlyphID('한') != face.GlyphID('한') || face.Vertical() == face {
		t.Error("other characters changed, or no vertical face")
	}

	// Both forms sit where a plain upright glyph would, a cell apart.
	centre := func(op Op) float64 { return op.X + op.W/2 }
	for i := 1; i < len(glyphs); i++ {
		if !near(centre(glyphs[i]), centre(glyphs[0])) || !near(glyphs[i].Y, glyphs[i-1].Y+15) {
			t.Errorf("glyph %q at %v,%v", glyphs[i].Text, centre(glyphs[i]), glyphs[i].Y)
		}
	}
}
