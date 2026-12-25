package layout

import "testing"

// Wikipedia places the external-link arrow with "center right".
func TestBackgroundPositionKeywordOrder(t *testing.T) {
	t.Parallel()

	for _, pair := range [][2]string{{"center", "right"}, {"right", "center"}} {
		x, y := resolveBackgroundPosition(pair[0], pair[1], 0, 0, 100, 40, 10, 10)
		if x != 90 || y != 15 {
			t.Errorf("%v resolved to %v,%v, want 90,15", pair, x, y)
		}
	}
}
