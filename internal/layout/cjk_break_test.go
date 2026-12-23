package layout

import (
	"fmt"
	"math"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/chinmay-sawant/blinkless/internal/css"
	pdf "github.com/chinmay-sawant/blinkless/internal/fonts"
)

// Chrome 143 line breaks for CJK text, recorded with the same font through
// @font-face. Each case is a box em ems wide.
func TestCJKLineBreaksMatchChrome(t *testing.T) {
	t.Parallel()

	reg := pdf.ScanFontDirs([]string{
		filepath.Join("..", "..", "testdata", "fonts"),
		filepath.Join("..", "..", "testdata", "fixture-27-fonts"),
	})
	cssSheet := sheet(t, `body{margin:0;font-family:"Droid Sans Fallback","Noto Sans KR";font-size:20px}div{margin:0}`)

	cases := []struct {
		name, decl, body string
		em               float64
		want             []string
	}{
		{"fullwidth comma", "", "一二三四五，六七", 5, []string{"一二三四", "五，六七"}},
		{"opening bracket", "", "一二三四「五六", 5, []string{"一二三四", "「五六"}},
		{"small kana normal", "", "一二三四五っ六", 5, []string{"一二三四五", "っ六"}},
		{"small kana strict", "line-break:strict", "一二三四五っ六", 5, []string{"一二三四", "五っ六"}},
		{"iteration mark", "", "一二三四五々六", 5, []string{"一二三四", "五々六"}},
		{"fill after latin", "", "ab 一二三四五六七八", 5, []string{"ab 一二三", "四五六七八"}},
		{"latin word kept", "", "一二三Golang四五", 5, []string{"一二三", "Golang四", "五"}},
		{"keep-all punctuation", "word-break:keep-all", "一二三、四五六、七", 5, []string{"一二三、", "四五六、七"}},
		{"keep-all overlong unit", "word-break:keep-all", "一二三四五六，七", 5, []string{"一二三四五六，", "七"}},
		{"break-all kinsoku", "word-break:break-all", "一二三四五。六", 5, []string{"一二三四", "五。六"}},
		{"close punct in next element", "", "一二三四<b>五</b>。六", 5, []string{"一二三四", "五。六"}},
		{"open bracket ends element", "", "一二三四<b>「</b>五六", 5, []string{"一二三四", "「五六"}},
		{"hangul syllables", "", "한국어는 좋다", 3, []string{"한국어", "는 좋", "다"}},
		{"hangul keep-all", "word-break:keep-all", "한국어는 좋다", 4, []string{"한국어는", "좋다"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			src := `<html><body><div style="width:` + pxWidth(tc.em) + `;` + tc.decl + `">` + tc.body + `</div></body></html>`
			res := layoutHTMLRegistry(t, src, reg, []*css.Stylesheet{cssSheet}...)

			got := opLines(res)
			if !slices.Equal(got, tc.want) {
				t.Errorf("lines = %q, want %q", got, tc.want)
			}
		})
	}
}

// opLines joins the text ops that share a baseline. A line splits into
// several ops at style and fallback-face boundaries.
func opLines(res *Result) []string {
	var (
		lines []string
		lineY float64
	)

	for _, op := range res.Ops {
		if op.Kind != OpText {
			continue
		}

		if len(lines) == 0 || math.Abs(op.Y-lineY) >= 0.5 {
			lines = append(lines, "")
			lineY = op.Y
		}

		lines[len(lines)-1] += op.Text
	}

	for i := range lines {
		lines[i] = strings.TrimSpace(lines[i])
	}

	return lines
}

// Vertical columns use the same breaker, with the box height as the limit.
func TestCJKVerticalColumnBreaks(t *testing.T) {
	t.Parallel()

	reg := pdf.ScanFontDirs([]string{filepath.Join("..", "..", "testdata", "fonts")})
	cssSheet := sheet(t, `body{margin:0;font-family:"Noto Sans KR";font-size:20px}`)
	src := `<html><body><div style="writing-mode:vertical-rl;height:102px">ab 一二三四五，六七</div></body></html>`
	res := layoutHTMLRegistry(t, src, reg, cssSheet)

	var (
		got  []string
		colX float64
	)

	for _, op := range res.Ops {
		if op.Kind != OpText {
			continue
		}

		if len(got) == 0 || math.Abs(op.X-colX) >= 0.5 {
			got = append(got, "")
			colX = op.X
		}

		got[len(got)-1] += op.Text
	}

	for i := range got {
		got[i] = strings.TrimSpace(got[i])
	}

	want := []string{"ab 一二三", "四五，六七"}
	if !slices.Equal(got, want) {
		t.Errorf("columns = %q, want %q", got, want)
	}
}

// Min-content of CJK text is its widest unbreakable unit, not the whole run,
// so a table in a narrow box shrinks its column and wraps.
func TestCJKMinContentWidth(t *testing.T) {
	t.Parallel()

	reg := pdf.ScanFontDirs([]string{filepath.Join("..", "..", "testdata", "fonts")})
	cssSheet := sheet(t, `body{margin:0;font-family:"Noto Sans KR";font-size:20px}`+
		`table{border-spacing:0}td{padding:0}`)
	// The Hangul subset has no ideographs, so each one measures as the '?'
	// the PDF writer paints. The box fits five of them.
	mark := reg.Lookup([]string{"Noto Sans KR"}, 400, false).AdvanceInPoints('?', 20)
	src := fmt.Sprintf(`<html><body><div style="width:%gpx"><table><tr><td>一二三四五六七八</td></tr></table></div></body></html>`, 5*mark+1)

	want := []string{"一二三四五", "六七八"}
	if got := opLines(layoutHTMLRegistry(t, src, reg, cssSheet)); !slices.Equal(got, want) {
		t.Errorf("table cell lines = %q, want %q", got, want)
	}
}

func pxWidth(em float64) string {
	return fmt.Sprintf("%gpx", em*20+1)
}
