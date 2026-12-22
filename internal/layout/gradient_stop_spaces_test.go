package layout

import "testing"

// A color function with spaces after its commas is one color token, not
// several: each stop keeps its own color instead of falling back to
// currentColor.
func TestGradientStopColorFunctionWithSpaces(t *testing.T) {
	t.Parallel()

	stops := parseGradientStops(
		[]string{"rgba(67, 34, 10, 0.2) 0%", "rgb(14 14 18) 70%"}, [3]float64{1, 0, 0},
	)
	if len(stops) != 2 {
		t.Fatalf("stops = %d, want 2", len(stops))
	}

	want := []gradientStop{
		{r: 67.0 / 255, g: 34.0 / 255, b: 10.0 / 255, a: 0.2, pos: 0, hasPos: true},
		{r: 14.0 / 255, g: 14.0 / 255, b: 18.0 / 255, a: 1, pos: 0.7, hasPos: true},
	}
	for i := range want {
		if stops[i] != want[i] {
			t.Errorf("stop %d = %+v, want %+v", i, stops[i], want[i])
		}
	}
}
