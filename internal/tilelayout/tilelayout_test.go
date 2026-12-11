package tilelayout

import (
	"math"
	"strconv"
	"strings"
	"testing"
)

// px reads "12px" and a bare number.
func px(token string) (float64, bool) {
	num, err := strconv.ParseFloat(strings.TrimSuffix(token, "px"), 64)

	return num, err == nil
}

func TestTileSizeIntrinsic(t *testing.T) {
	t.Parallel()

	nat := Natural{W: 20, H: 10}

	cases := []struct {
		size         string
		wantW, wantH float64
	}{
		{"", 20, 10},
		{"auto", 20, 10},
		{"40px", 40, 20},
		{"auto 30px", 60, 30},
		{"30px auto", 30, 15},
		{"50% 25%", 50, 10},
		{"contain", 80, 40},
		{"cover", 100, 50},
		{"7px 9px", 7, 9},
	}

	for _, tc := range cases {
		gotW, gotH, ok := TileSize(tc.size, 100, 40, nat, px)
		if !ok || math.Abs(gotW-tc.wantW) > 1e-9 || math.Abs(gotH-tc.wantH) > 1e-9 {
			t.Errorf("size %q: %.2f x %.2f ok=%v, want %.2f x %.2f", tc.size, gotW, gotH, ok, tc.wantW, tc.wantH)
		}
	}

	// Without an intrinsic size (a gradient) the box stands in.
	for _, size := range []string{"", "auto", "cover", "contain"} {
		gotW, gotH, ok := TileSize(size, 100, 40, Natural{}, px)
		if !ok || gotW != 100 || gotH != 40 {
			t.Errorf("no intrinsic size, %q: %v x %v ok=%v, want the box", size, gotW, gotH, ok)
		}
	}

	for _, bad := range []string{"1 2 3", "cover 5px", "-5px", "0px", "x"} {
		if _, _, ok := TileSize(bad, 100, 40, nat, px); ok {
			t.Errorf("size %q accepted", bad)
		}
	}
}

func TestRectsCapAndModes(t *testing.T) {
	t.Parallel()

	box := Rect{X1: 100, Y1: 40}

	rects, ok := Rects(Spec{Size: "10px 10px"}, box, box, Natural{}, px, 400)
	if !ok || len(rects) != 40 {
		t.Fatalf("10x10 tiles over 100x40: %d ok=%v, want 40", len(rects), ok)
	}

	if _, ok := Rects(Spec{Size: "1px 1px"}, box, box, Natural{}, px, 400); ok {
		t.Error("4000 tiles accepted under a cap of 400")
	}

	if rects, ok := Rects(Spec{Size: "1px 1px"}, box, box, Natural{}, px, 4000); !ok || len(rects) != 4000 {
		t.Errorf("4000 tiles under a cap of 4000: %d ok=%v", len(rects), ok)
	}

	// no-repeat at a position keeps the one tile inside the box.
	rects, ok = Rects(Spec{Size: "20px 10px", Repeat: "no-repeat", Position: "right bottom"}, box, box, Natural{}, px, 400)
	if !ok || len(rects) != 1 || rects[0].X0 != 80 || rects[0].Y0 != 30 {
		t.Errorf("no-repeat right bottom: %+v ok=%v", rects, ok)
	}

	// A natural-size tile when size is auto.
	rects, ok = Rects(Spec{Repeat: "no-repeat"}, box, box, Natural{W: 12, H: 6}, px, 400)
	if !ok || rects[0].W() != 12 || rects[0].H() != 6 {
		t.Errorf("natural tile: %+v ok=%v", rects, ok)
	}
}

func TestNonFiniteValuesRejected(t *testing.T) {
	t.Parallel()

	nat := Natural{W: 20, H: 10}

	for _, bad := range []string{"nan%", "inf%", "-inf%", "nanpx", "infpx", "10px infpx"} {
		if _, _, ok := TileSize(bad, 100, 40, nat, px); ok {
			t.Errorf("TileSize(%q) accepted non-finite input", bad)
		}
	}

	for _, bad := range []string{"nan%", "inf%", "-inf%", "nanpx", "infpx", "left inf% top 0px"} {
		if _, _, ok := Position(bad, 100, 40, px); ok {
			t.Errorf("Position(%q) accepted non-finite input", bad)
		}
	}

	if starts := AxisStarts("repeat", 0, 100, 10, math.NaN(), 0, 100, 100); starts != nil {
		t.Errorf("AxisStarts(NaN) = %v, want nil", starts)
	}

	if starts := AxisStarts("repeat", 0, 100, 10, math.Inf(1), 0, 100, 100); starts != nil {
		t.Errorf("AxisStarts(Inf) = %v, want nil", starts)
	}
}
