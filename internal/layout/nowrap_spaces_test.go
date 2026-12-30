package layout

import "testing"

// TestNowrapCollapsesSpacesWhenMeasured: white-space: nowrap keeps a box on one
// line, and the line breaks and indentation of the source still collapse.
func TestNowrapCollapsesSpacesWhenMeasured(t *testing.T) {
	t.Parallel()

	width := func(t *testing.T, css, inner string) float64 {
		t.Helper()

		res := layoutHTML(t, `<html><body><div>`+inner+`</div></body></html>`,
			sheet(t, `div { float: left; white-space: nowrap; } i { display: inline-block; width: 20px; height: 20px; } `+css))

		return findBox(t, res, "div").w
	}

	for _, tc := range []struct{ name, css, inner, same string }{
		{"around a box", "", "\n    <i></i>\n    ", "<i></i>"},
		{"between boxes", "", "\n    <i></i>\n    <i></i>\n", "<i></i> <i></i>"},
		{"around text", "", "\n    two words\n  ", "two words"},
		{"inside text", "", "two\n     words", "two words"},
		{"between text and a box", "", "text\n    <i></i>", "text <i></i>"},
		{"across elements", "", "text \n <b> \n  bold</b>", "text <b>bold</b>"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got, want := width(t, tc.css, tc.inner), width(t, tc.css, tc.same); !near(got, want) {
				t.Errorf("%.2fpt wide, want %.2fpt as without the extra spaces", got, want)
			}
		})
	}

	// pre keeps them.
	pre := `div { white-space: pre; }`
	if got, want := width(t, pre, "two   words"), width(t, pre, "two words"); got <= want {
		t.Errorf("pre: %.2fpt wide with three spaces, %.2fpt with one", got, want)
	}
}
