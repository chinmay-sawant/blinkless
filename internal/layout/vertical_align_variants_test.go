package layout

import (
	"slices"
	"testing"
)

// text-align moves text along its column in both block directions.
func TestVerticalTextAlignAlongColumn(t *testing.T) {
	t.Parallel()

	for _, mode := range []string{"vertical-rl", "vertical-lr"} {
		decl := "writing-mode:" + mode + ";height:400px;"
		at := func(align string) Op { return verticalTextOps(t, decl+"text-align:"+align, "한국")[0] }
		start, center, end := at("start"), at("center"), at("end")

		// The box is 300pt long and the text 30pt.
		if !near(center.Y-start.Y, 135) || !near(end.Y-start.Y, 270) {
			t.Errorf("%s: start %v center %v end %v", mode, start.Y, center.Y, end.Y)
		}

		if !near(center.X, start.X) || !near(end.X, start.X) {
			t.Errorf("%s: columns moved: %v %v %v", mode, start.X, center.X, end.X)
		}
	}
}

// digits N combines the short digit runs inside longer text.
func TestVerticalCombineDigitRuns(t *testing.T) {
	t.Parallel()

	ops := verticalTextOps(t, "height:400px;text-combine-upright:digits 2", "한12일345월6")

	var got []string
	for _, op := range ops {
		got = append(got, op.Text)
	}

	if want := []string{"한", "12", "일", "345", "월", "6"}; !slices.Equal(got, want) {
		t.Fatalf("ops = %q, want %q", got, want)
	}

	// The 15pt cell of "12" sits between 한 and 일.
	if ops[1].RotateDeg != 0 || ops[5].RotateDeg != 0 || !near(ops[2].Y-ops[0].Y, 30) {
		t.Errorf("cells %+v %+v, 일 at %v", ops[1], ops[5], ops[2].Y)
	}
}

func TestVerticalRubyAlignVariants(t *testing.T) {
	t.Parallel()

	offsets := func(align string) []float64 {
		ops := verticalTextOps(t, "height:400px;ruby-align:"+align, "<ruby>한국어<rt>가나</rt></ruby>")

		var out []float64
		for _, op := range ops[1:] {
			out = append(out, op.Y-ops[0].Y)
		}

		return out
	}

	// 15pt of annotation over 45pt of base.
	if got := offsets("center"); len(got) != 1 || !near(got[0], 15) {
		t.Errorf("center at %v", got)
	}

	if got := offsets("space-between"); len(got) != 2 || !near(got[0], 0) || !near(got[1], 37.5) {
		t.Errorf("space-between at %v", got)
	}
}

func TestVerticalRubyMergeAndOverhang(t *testing.T) {
	t.Parallel()

	const pairs = "<ruby>한<rt>가나다라</rt>국<rt>마</rt></ruby>"

	next := func(decl string) float64 {
		ops := verticalTextOps(t, "height:400px;"+decl, "일"+pairs+"일")

		return ops[len(ops)-1].Y - ops[0].Y
	}

	// Separate cells are 30pt and 15pt; merged, 37.5pt of annotation over 30pt.
	separate, merged := next("ruby-overhang:spaces"), next("ruby-overhang:spaces;ruby-merge:merge")
	if !near(separate, 60) || !near(merged, 52.5) {
		t.Errorf("separate %v, merged %v", separate, merged)
	}

	if auto := next(""); !(auto < separate) {
		t.Errorf("overhang auto %v is not shorter than spaces %v", auto, separate)
	}
}
