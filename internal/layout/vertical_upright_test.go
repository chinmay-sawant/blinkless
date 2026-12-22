package layout

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	pdf "github.com/chinmay-sawant/blinkless/internal/fonts"
)

// verticalTextOps lays out body in a 20px-per-em vertical-rl block and returns
// its text ops.
func verticalTextOps(t *testing.T, decl, body string) []Op {
	t.Helper()

	reg := pdf.ScanFontDirs([]string{filepath.Join("..", "..", "testdata", "fonts")})
	cssSheet := sheet(t, `body{margin:0;font-family:"Noto Sans KR";font-size:20px}a{color:black}`)
	src := `<html><body><div style="writing-mode:vertical-rl;height:102px;` + decl + `">` + body + `</div></body></html>`

	var ops []Op

	for _, op := range layoutHTMLRegistry(t, src, reg, cssSheet).Ops {
		if op.Kind == OpText {
			op.bindEmptyExtra()
			ops = append(ops, op)
		}
	}

	return ops
}

func orientations(ops []Op) []string {
	var got []string

	for _, op := range ops {
		kind := "rotated:"
		if op.UprightText() {
			kind = "upright:"
		}

		// Font fallback splits a run too; join the pieces of one orientation.
		if n := len(got); n > 0 && strings.HasPrefix(got[n-1], kind) {
			got[n-1] += op.Text
		} else {
			got = append(got, kind+op.Text)
		}
	}

	return got
}

// text-orientation: mixed stands CJK upright, 1em each, and turns the rest.
func TestVerticalMixedOrientation(t *testing.T) {
	t.Parallel()

	ops := verticalTextOps(t, "height:400px", "한국。ab「汉」")
	want := []string{"upright:한국。", "rotated:ab「", "upright:汉", "rotated:」"}

	if got := orientations(ops); !slices.Equal(got, want) {
		t.Fatalf("ops = %q, want %q", got, want)
	}

	// Each CJK rune is one 15pt em, one above the next.
	for i := 1; i < len(ops); i++ {
		if !near(ops[i].Y, ops[i-1].Y+ops[i-1].W) {
			t.Errorf("op %d starts at %v, want %v", i, ops[i].Y, ops[i-1].Y+ops[i-1].W)
		}

		if ops[i].UprightText() && !near(ops[i].W, 15*float64(utf8.RuneCountInString(ops[i].Text))) {
			t.Errorf("upright %q W = %v, want 15pt per rune", ops[i].Text, ops[i].W)
		}
	}
}

// Hangul columns break at 1em per syllable, as Chrome does, not at the
// narrower horizontal advance.
func TestVerticalHangulBreaks(t *testing.T) {
	t.Parallel()

	var got []string

	for _, op := range verticalTextOps(t, "", "대한민국은동아시아의") {
		got = append(got, op.Text)
	}

	want := []string{"대한민국은", "동아시아의"}
	if !slices.Equal(got, want) {
		t.Errorf("columns = %q, want %q", got, want)
	}
}

func TestVerticalTextOrientationValues(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		decl string
		want []string
	}{
		{"text-orientation:sideways", []string{"rotated:汉ab"}},
		{"writing-mode:sideways-rl", []string{"rotated:汉ab"}},
		{"writing-mode:sideways-lr", []string{"rotated:汉ab"}},
		{"writing-mode:vertical-lr", []string{"upright:汉", "rotated:ab"}},
		{"text-orientation:upright", []string{"upright:汉ab"}},
	} {
		if got := orientations(verticalTextOps(t, tc.decl, "汉ab")); !slices.Equal(got, tc.want) {
			t.Errorf("%s: ops = %q, want %q", tc.decl, got, tc.want)
		}
	}
}

// A raster host that draws every text op as one line gets one op per glyph.
func TestUprightGlyphOps(t *testing.T) {
	t.Parallel()

	ops := verticalTextOps(t, "", "한。")
	glyphs := ExpandUprightOp(ops[0])

	if len(glyphs) != 2 || glyphs[0].Text != "한" || glyphs[1].Text != "。" {
		t.Fatalf("glyphs = %+v", glyphs)
	}

	for _, glyph := range glyphs {
		if glyph.RotateDeg != 0 || glyph.UprightText() {
			t.Errorf("glyph %q is still turned", glyph.Text)
		}
	}

	// 。 sits in the upper right of its cell: half an em right of and above
	// where its horizontal glyph would.
	dx := glyphs[1].X + glyphs[1].W/2 - glyphs[0].X - glyphs[0].W/2
	if dy := glyphs[1].Y - glyphs[0].Y; !near(dx, 7.5) || !near(dy, 7.5) {
		t.Errorf("。 offset = %v,%v, want 7.5,7.5", dx, dy)
	}
}
