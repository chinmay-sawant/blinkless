package layout

import "testing"

func TestExactReuseMove(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		name     string
		old, now float64
		shadow   bool
		want     bool
	}{
		{"no move", 1e12, 1e12, true, true},
		{"any move", 10, 23.7, false, true},
		{"shadow by whole steps", 10.3, 23.8, true, true},
		{"shadow between steps", 10, 23.7, true, false},
		{"back from past a forced break", 1e12, 40, false, false},
		{"past a forced break", 40, 1e12, false, false},
	} {
		if got := exactReuseMove(test.old, test.now, test.shadow); got != test.want {
			t.Errorf("%s: got %v, want %v", test.name, got, test.want)
		}
	}
}
