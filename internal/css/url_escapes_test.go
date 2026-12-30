package css_test

import (
	"testing"

	"github.com/chinmay-sawant/blinkless/internal/css"
)

// TestURLEscapes: an address written with CSS escapes comes out without any.
func TestURLEscapes(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct{ name, value, want string }{
		{"quotes in a data URL", `url("data:image/svg+xml;utf8,<svg width=\"20\"/>")`, `url("data:image/svg+xml;utf8,<svg width=%2220%22/>")`},
		{"single quotes", `url('a\'b.png')`, `url("a%27b.png")`},
		{"parenthesis", `url(a\(1\).png)`, `url("a(1).png")`},
		{"hex, ended by a space", `url("caf\e9 .png")`, `url("café.png")`},
		{"hex, six digits", `url("\0000412.png")`, `url("A2.png")`},
		{"backslash", `url("a\\b")`, `url("a%5Cb")`},
		{"line break", "url(\"a\\\nb\")", `url("ab")`},
		{"not a character", `url("\0 \110000 ")`, "url(\"\uFFFD\uFFFD\")"},
		{"second of two", `url(a.png), url("b\"c") no-repeat`, `url(a.png), url("b%22c") no-repeat`},
		{"no escape", `url('a "b".png')`, `url('a "b".png')`},
		{"escape elsewhere", `"\201C" url(a.png)`, `"\201C" url(a.png)`},
	} {
		sheet, err := css.Parse("a { background-image: " + tc.value + "; color: red }")
		if err != nil || len(sheet.Rules) != 1 || len(sheet.Rules[0].Decls) != 2 {
			t.Errorf("%s: not two declarations: %v", tc.name, err)

			continue
		}

		if got := sheet.Rules[0].Decls[0].Value; got != tc.want {
			t.Errorf("%s: %s, want %s", tc.name, got, tc.want)
		}
	}
}
