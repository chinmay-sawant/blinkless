package css

import (
	"math"
	"testing"
)

func TestParseNumberRejectsNonFinite(t *testing.T) {
	t.Parallel()

	for _, bad := range []string{"nan", "NaN", "inf", "+inf", "-Inf", "infinity", "1e999", "-1e999", "0x1p3", "1_0", ""} {
		if f, ok := ParseNumber(bad); ok {
			t.Errorf("ParseNumber(%q) = %v, want rejected", bad, f)
		}
	}

	for good, want := range map[string]float64{"1e3": 1000, ".5": 0.5, "-2": -2, "12": 12, "+1.5": 1.5, "1E2": 100} {
		if f, ok := ParseNumber(good); !ok || f != want {
			t.Errorf("ParseNumber(%q) = %v,%v want %v", good, f, ok, want)
		}
	}
}

func TestParseLengthRejectsNonFinite(t *testing.T) {
	t.Parallel()

	for _, bad := range []string{"nanpx", "infpx", "1e999px", "0x10px"} {
		if v, _, ok := ParseLength(bad); ok {
			t.Errorf("ParseLength(%q) = %v, want rejected", bad, v)
		}
	}
}

func TestParseColorRejectsNonFinite(t *testing.T) {
	t.Parallel()

	for _, bad := range []string{
		"rgb(nan 0 0)", "rgb(inf, 0, 0)", "rgb(0, 1e999, 0)", "hsl(nan 50% 50%)",
		"oklab(nan 0 0)", "oklch(0.5 inf 20)", "color-mix(in srgb, red nan%, blue)",
	} {
		if r, g, b, a, ok := ParseColor(bad); ok {
			t.Errorf("ParseColor(%q) = %d,%d,%d,%v want rejected", bad, r, g, b, a)
		}
	}

	if _, _, _, _, ok := ParseColor("rgb(10 20 30)"); !ok {
		t.Error("rgb(10 20 30) must still parse")
	}
}

func TestLengthToPtOverflow(t *testing.T) {
	t.Parallel()

	huge, ok := ParseNumber("1e308")
	if !ok || math.IsInf(huge, 0) {
		t.Fatalf("fixture: ParseNumber(1e308) = %v,%v", huge, ok)
	}

	if pt, ok := LengthToPt(huge, "in", 12); ok {
		t.Errorf("LengthToPt(huge, in) = %v, want not ok", pt)
	}

	if pt, ok := LengthToPt(1, "in", 12); !ok || pt != 72 {
		t.Errorf("LengthToPt(1, in) = %v,%v", pt, ok)
	}
}

func TestClampByteNaN(t *testing.T) {
	t.Parallel()

	if got := clampByte(math.NaN()); got != 0 {
		t.Errorf("clampByte(NaN) = %d, want 0", got)
	}
}
