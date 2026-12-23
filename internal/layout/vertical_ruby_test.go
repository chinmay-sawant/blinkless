package layout

import "testing"

// A ruby annotation sits to the right of its base, spread along it, and the
// cell takes the longer of the two.
func TestVerticalRubyBesideBase(t *testing.T) {
	t.Parallel()

	ops := verticalTextOps(t, "height:400px", "한<ruby>국<rp>(</rp><rt>가나</rt><rp>)</rp></ruby>일")
	at := map[string]Op{}

	for _, op := range ops {
		at[op.Text] = op
	}

	base, annot, next := at["국"], at["가나"], at["일"]
	if len(ops) != 4 {
		t.Fatalf("ops = %d %q", len(ops), orientations(ops))
	}

	// The half-size annotation is as long as the base here.
	if !near(annot.Size, base.Size/2) || !(annot.X > base.X) || !near(annot.Y, base.Y) || !near(annot.W, base.W) {
		t.Errorf("annotation %+v beside base %+v", annot, base)
	}

	if !near(next.Y, base.Y+base.W) {
		t.Errorf("text after ruby starts at %v, want %v", next.Y, base.Y+base.W)
	}
}

// A shorter annotation is spread along its base.
func TestVerticalRubySpread(t *testing.T) {
	t.Parallel()

	ops := verticalTextOps(t, "height:400px", "<ruby>한국어<rt>가나</rt></ruby>")
	if len(ops) != 3 {
		t.Fatalf("ops = %d %q", len(ops), orientations(ops))
	}

	// Two 7.5pt runes over 45pt of base: 15pt of space around each.
	base, first, second := ops[0], ops[1], ops[2]
	if !near(first.Y-base.Y, 7.5) || !near(second.Y-first.Y, 22.5) {
		t.Errorf("annotation at %v, %v from %v", first.Y, second.Y, base.Y)
	}
}
