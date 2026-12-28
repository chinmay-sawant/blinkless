package css_test

import (
	"testing"

	"github.com/chinmay-sawant/blinkless/internal/css"
)

// TestMediaMatchesMath: a length in a size query may be a math function.
func TestMediaMatchesMath(t *testing.T) {
	t.Parallel()

	const width, height = 735.0, 480.0 // 980px x 640px

	for _, tc := range []struct {
		query string
		want  bool
	}{
		{"screen and (max-width: calc(1120px - 1px))", true},
		{"screen and (max-width: calc(640px - 1px))", false},
		{"screen and (min-width: calc(640px - 1px)) and (max-width: calc(1680px - 1px))", true},
		{"(min-width: calc(60em + 1em))", true},
		{"(min-width: calc(60em + 2em))", false},
		{"(min-width:CALC(2 * 490px))", true},
		{"(max-height: min(700px, 40rem))", true},
		{"(max-height: min(600px, 40rem))", false},
		{"(min-width: max(10px, clamp(1px, 900px, 990px)))", true},
		{"(width < calc(1000px - 10px))", true},
		{"(width < calc(1000px - 20px))", false},
		{"(calc(1000px - 20px) <= width)", true},
		{"(calc(1000px - 10px) <= width)", false},
		// Not a length to compare with.
		{"(min-width: calc(10% + 1px))", false},
		{"(min-width: calc(1vw))", false},
		{"(min-width: calc(1px)", false},
		{"(min-width: sin(1px))", false},
		{"(width > calc(1px +))", false},
	} {
		if got := css.MediaMatches(tc.query, "screen", width, height); got != tc.want {
			t.Errorf("MediaMatches(%q) = %v, want %v", tc.query, got, tc.want)
		}
	}
}

// TestContainerMatchesMath: container queries take the same lengths, with em
// of the container's own font size.
func TestContainerMatchesMath(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		cond string
		want bool
	}{
		{"(min-width: calc(200px - 1px))", true},
		{"(min-width: calc(200px + 1px))", false},
		{"(min-width: calc(10em - 1px))", true},
		{"(min-width: calc(10em + 1px))", false},
		{"(width > calc(100px + 5em)) and (width < calc(100px + 6em))", false},
		{"(width >= calc(100px + 5em)) and (width < calc(100px + 6em))", true},
	} {
		sheet, err := css.Parse("@container " + tc.cond + " { a { color: red } }")
		if err != nil || len(sheet.Rules) != 1 || sheet.Rules[0].Container == nil {
			t.Errorf("%s: not parsed: %v", tc.cond, err)

			continue
		}

		// 200px wide, with a 20px font.
		if got := sheet.Rules[0].Container.Cond.Matches(150, 15); got != tc.want {
			t.Errorf("%s matches: %v, want %v", tc.cond, got, tc.want)
		}
	}
}
