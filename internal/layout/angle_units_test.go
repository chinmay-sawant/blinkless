package layout

import (
	"math"
	"testing"
)

func TestAngleParsersAcceptEveryUnit(t *testing.T) {
	t.Parallel()

	cases := []struct {
		in  string
		deg float64
		ok  bool
	}{
		{"90deg", 90, true}, {"100grad", 90, true}, {"90GRAD", 81, true},
		{"1turn", 360, true}, {"3.14159265358979rad", 180, true},
		{"45", 45, true}, {"nanrad", 0, false}, {"infgrad", 0, false},
		{"grad", 0, false}, {"12px", 0, false},
	}

	for _, tc := range cases {
		deg, ok := parseAngleDeg(tc.in)
		if ok != tc.ok || (ok && math.Abs(deg-tc.deg) > 1e-6) {
			t.Errorf("parseAngleDeg(%q) = %v, %v; want %v, %v", tc.in, deg, ok, tc.deg, tc.ok)
		}

		rad, ok := parseCSSAngle(tc.in)
		if ok != tc.ok || (ok && math.Abs(rad*180/math.Pi-tc.deg) > 1e-6) {
			t.Errorf("parseCSSAngle(%q) = %v, %v; want %v deg, %v", tc.in, rad, ok, tc.deg, tc.ok)
		}
	}
}
