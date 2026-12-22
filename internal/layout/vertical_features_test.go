package layout

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"slices"
	"testing"

	pdf "github.com/chinmay-sawant/blinkless/internal/fonts"
)

// gsubVertByLang is a GSUB table with one kana script whose default system
// draws glyph as def and whose JAN system draws it as jan.
func gsubVertByLang(glyph, def, jan uint16) []byte {
	var out []byte

	words := func(values ...uint16) {
		for _, v := range values {
			out = binary.BigEndian.AppendUint16(out, v)
		}
	}
	tag := func(t string) { out = append(out, t...) }

	words(1, 0, 10, 46, 74) // header: script, feature and lookup list offsets
	words(1)                // script list at 10
	tag("kana")
	words(8)
	words(10, 1) // script at 18: default system, one other
	tag("JAN ")
	words(18)
	words(0, 0xffff, 1, 0) // default system at 28
	words(0, 0xffff, 1, 1) // JAN system at 36
	words(0)               // padding up to 46
	words(2)               // feature list at 46
	tag("vert")
	words(14)
	tag("vert")
	words(20)
	words(0, 1, 0)    // feature 0 at 60: lookup 0
	words(0, 1, 1, 0) // feature 1 at 66: lookup 1, padded
	words(2, 6, 28)   // lookup list at 74

	for _, form := range []uint16{def, jan} { // lookups at 80 and 102
		words(1, 0, 1, 8)    // single substitution, one subtable
		words(2, 8, 1, form) // format 2, coverage at 8
		words(1, 1, glyph)   // coverage
	}

	return out
}

// vert takes the forms of the text's lang, and font-feature-settings can turn
// it off.
func TestVerticalFormsByLangAndSetting(t *testing.T) {
	t.Parallel()

	data, err := os.ReadFile(filepath.Join("..", "..", "testdata", "fonts", "NotoSansKR-HangulSubset.ttf"))
	if err != nil {
		t.Fatal(err)
	}

	base, err := pdf.ParseTTF(data)
	if err != nil {
		t.Fatal(err)
	}

	stop := base.GlyphID('。')
	def, jan := base.GlyphID('.'), base.GlyphID('~')
	data = withTable(data, "GSUB", gsubVertByLang(stop, def, jan))
	dir := t.TempDir()

	if err := os.WriteFile(filepath.Join(dir, "vert.ttf"), data, 0o600); err != nil { //nolint:gosec // test temp dir
		t.Fatal(err)
	}

	reg := pdf.ScanFontDirs([]string{dir})
	cssSheet := sheet(t, `body{margin:0;font-family:"Noto Sans KR";font-size:20px}`)

	for _, tc := range []struct {
		attrs string
		want  uint16
	}{
		{``, def},
		{`lang="ja"`, jan},
		{`lang="ko"`, def},
		{`style="font-language-override:'JAN'"`, jan},
		{`lang="ja" style="font-feature-settings:'vert' 0"`, stop},
	} {
		src := `<html><body><div style="writing-mode:vertical-rl;height:400px"><p ` + tc.attrs +
			`><span>한。</span></p></div></body></html>`

		var got []uint16

		for _, op := range layoutHTMLRegistry(t, src, reg, cssSheet).Ops {
			if op.Kind != OpText {
				continue
			}

			op.bindEmptyExtra()

			if op.UprightText() && slices.Contains([]rune(op.Text), '。') {
				got = append(got, op.Font.GlyphID('。'))
			}
		}

		if !slices.Equal(got, []uint16{tc.want}) {
			t.Errorf("%q: glyphs %d, want %d (default %d, JAN %d)", tc.attrs, got, tc.want, def, jan)
		}
	}
}

// Upright Latin is broken into columns like other vertical text, one glyph per
// cell.
func TestVerticalUprightLatinColumns(t *testing.T) {
	t.Parallel()

	ops := verticalTextOps(t, "text-orientation:upright", "abc def ghi")
	if len(ops) < 3 {
		t.Fatalf("ops = %d, want a column per word", len(ops))
	}

	for i, op := range ops {
		if !op.UprightText() || op.Y != ops[0].Y {
			t.Errorf("op %q upright=%v starts at %v", op.Text, op.UprightText(), op.Y)
		}

		if i > 0 && op.X >= ops[i-1].X {
			t.Errorf("column %q at %v is not left of %v", op.Text, op.X, ops[i-1].X)
		}
	}
}
