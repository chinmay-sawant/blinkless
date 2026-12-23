package layout

import "testing"

// start and end follow the direction of the box that uses them.
func TestTextAlignStartEndFollowDirection(t *testing.T) {
	t.Parallel()

	x := func(decl string) float64 {
		return verticalTextOps(t, "width:300px;"+decl, "aa")[0].X
	}
	left, right := x("text-align:left"), x("text-align:right")

	for decl, want := range map[string]float64{
		"text-align:start":                                   left,
		"text-align:end":                                     right,
		"direction:rtl;text-align:start":                     right,
		"direction:rtl;text-align:end":                       left,
		"direction:rtl;text-align-last:start":                right,
		"direction:rtl;text-align-last:end":                  left,
		"direction:rtl;text-align:justify":                   right,
		"direction:rtl;text-align:left;text-align-last:auto": left,
	} {
		if got := x(decl); !near(got, want) {
			t.Errorf("%s: x %v, want %v", decl, got, want)
		}
	}
}

// inter-character spaces the letters of every column but the last out to its
// foot.
func TestVerticalInterCharacterJustify(t *testing.T) {
	t.Parallel()

	for _, mode := range []string{"vertical-rl", "vertical-lr"} {
		decl := "height:150px;text-align:justify;writing-mode:" + mode + ";"
		at := func(justify string) []Op {
			return verticalTextOps(t, decl+"text-justify:"+justify, "aa bb cc dddddddd")
		}
		plain, spaced := at("none"), at("inter-character")

		if spaced[0].LetterSpacing <= 0 {
			t.Errorf("%s: no letter spacing: %+v", mode, spaced[0])
		}

		if last := spaced[len(spaced)-1]; last.LetterSpacing != 0 || !near(last.Y, plain[len(plain)-1].Y) {
			t.Errorf("%s: last column spaced: %+v", mode, last)
		}
	}
}
