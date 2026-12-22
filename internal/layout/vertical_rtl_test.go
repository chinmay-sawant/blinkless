package layout

import (
	"slices"
	"testing"
)

// direction: rtl wraps into columns that start at the bottom.
func TestVerticalRTLColumnsStartAtBottom(t *testing.T) {
	t.Parallel()

	ops := verticalTextOps(t, "direction:rtl", "한국어한국어한")

	var got []string
	for _, op := range ops {
		got = append(got, op.Text)
	}

	if want := []string{"한국어한국", "어한"}; !slices.Equal(got, want) {
		t.Fatalf("columns = %q, want %q", got, want)
	}

	// The box is 102px (76.5pt) long; the columns are 75pt and 30pt.
	if !near(ops[0].Y, 1.5) || !near(ops[1].Y, 46.5) || !(ops[1].X < ops[0].X) {
		t.Errorf("columns at %v,%v and %v,%v", ops[0].X, ops[0].Y, ops[1].X, ops[1].Y)
	}
}
