package layout_test

import "testing"

const statePseudoPage = `<html><head><style>
body{margin:0}
.wrap{height:20px;background:#eee}
.wrap:focus-within{height:60px}
button{display:block;height:10px;width:40px}
button:disabled{height:30px}
button:enabled{width:80px}
</style></head><body>
<div class="wrap" id="w"><input id="in"></div>
<button id="b1" disabled>x</button><button id="b2">y</button>
</body></html>`

func boxHeight(t *testing.T, focus, id string) float64 {
	t.Helper()

	for _, b := range displayAt(t, statePseudoPage, 400, 300, focus, "", "").Boxes {
		if b.ID == id {
			return b.H
		}
	}

	t.Fatalf("no box %q", id)

	return 0
}

func TestFocusWithinStyleApplies(t *testing.T) {
	t.Parallel()

	plain, focused := boxHeight(t, "", "w"), boxHeight(t, "in", "w")
	if focused <= plain {
		t.Fatalf("wrapper height with focus inside = %v, without = %v; :focus-within did not apply", focused, plain)
	}
}

func TestDisabledEnabledStyleApplies(t *testing.T) {
	t.Parallel()

	if b1, b2 := boxHeight(t, "", "b1"), boxHeight(t, "", "b2"); b1 <= b2 {
		t.Fatalf("disabled button height %v should exceed enabled %v", b1, b2)
	}
}
