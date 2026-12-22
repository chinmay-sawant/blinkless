package layout

import (
	"slices"
	"testing"
)

// A combined cell takes 1em down its column, breaks lines and is
// squeezed to the cell when wider.
func TestVerticalCombineCells(t *testing.T) {
	t.Parallel()

	const tcy = `<span style="text-combine-upright:all;letter-spacing:4px">`

	ops := verticalTextOps(t, "", "한국"+tcy+"12</span>일"+tcy+"2026</span>"+tcy+"!?</span>")

	var got []string
	for _, op := range ops {
		got = append(got, op.Text)
	}

	want := []string{"한국", "12", "일", "2026", "!?"}
	if !slices.Equal(got, want) {
		t.Fatalf("ops = %q, want %q", got, want)
	}

	// 102px holds five 20px cells, so "!?" starts the second column.
	twelve, year, mark := ops[1], ops[3], ops[4]
	if twelve.RotateDeg != 0 || year.RotateDeg != 0 {
		t.Errorf("combined ops are turned: %v, %v", twelve.RotateDeg, year.RotateDeg)
	}

	if !(mark.X < year.X && mark.Y < year.Y) {
		t.Errorf("%q at %v,%v did not start a column after %v,%v", mark.Text, mark.X, mark.Y, year.X, year.Y)
	}

	// Two cells (한국), then 12, 일 and 2026, each 15pt below the last.
	if !near(year.Y-twelve.Y, 30) {
		t.Errorf("2026 is %v below 12, want 30", year.Y-twelve.Y)
	}

	if !near(year.W, 15) || !(year.XformValue().A > 0 && year.XformValue().A < 1) {
		t.Errorf("2026 W = %v, scale = %v, want a 15pt squeezed cell", year.W, year.XformValue().A)
	}
}
