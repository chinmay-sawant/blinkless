package fonts

import (
	"math"
	"testing"
)

// glyphBox returns the bounds of the flattened outline of r.
func glyphBox(tb testing.TB, fnt *Font, r rune) [4]float64 {
	tb.Helper()

	box := [4]float64{math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)}

	grow := func(x, y float64) {
		box = [4]float64{min(box[0], x), min(box[1], y), max(box[2], x), max(box[3], y)}
	}

	for _, contour := range fnt.GlyphContours(r) {
		for i, p := range contour {
			if p.On {
				grow(p.X, p.Y)

				continue
			}

			// Sample the quadratic around this control point; a missing
			// on-curve neighbour is the midpoint of two control points.
			prev, next := contour[(i+len(contour)-1)%len(contour)], contour[(i+1)%len(contour)]
			if !prev.On {
				prev.X, prev.Y = (prev.X+p.X)/2, (prev.Y+p.Y)/2
			}

			if !next.On {
				next.X, next.Y = (next.X+p.X)/2, (next.Y+p.Y)/2
			}

			for step := 1; step < 8; step++ {
				t := float64(step) / 8
				u := 1 - t
				grow(u*u*prev.X+2*u*t*p.X+t*t*next.X, u*u*prev.Y+2*u*t*p.Y+t*t*next.Y)
			}
		}
	}

	return box
}

func TestDecodeWOFF2CFF(t *testing.T) {
	t.Parallel()

	source, err := ParseTTF(readFixture(t, "fixture.ttf"))
	if err != nil {
		t.Fatal(err)
	}

	sfnt, err := DecodeWOFF2(readFixture(t, "fixture-cff.woff2"))
	if err != nil {
		t.Fatalf("decode: %v", err)
	}

	got, err := ParseTTF(sfnt)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}

	// Font units are 2048 per em; allow for CFF rounding and the cubic fit.
	const tolerance = 4

	for _, r := range "ABCOSWagio\u00c0\u00e9.0123" {
		if got.Advance(r) != source.Advance(r) {
			t.Fatalf("advance of %q = %v, want %v", r, got.Advance(r), source.Advance(r))
		}

		have, want := glyphBox(t, got, r), glyphBox(t, source, r)
		for i := range want {
			if math.Abs(have[i]-want[i]) > tolerance {
				t.Fatalf("bounds of %q = %v, want %v", r, have, want)
			}
		}
	}
}
