package layout

import (
	"math"
	"testing"
)

// textFillTintOps lays out the gradient paragraph and returns pointers into
// the result, so a write lands on the op a host would retain.
func textFillTintOps(t *testing.T) []*Op {
	t.Helper()

	res := layoutHTML(t, `<html><body style="margin:0"><p style="margin:0;width:140px;color:#000;`+
		`font-size:16px;line-height:20px;`+textFillGradient+
		`">alpha beta gamma delta epsilon zeta eta theta</p></body></html>`)

	var ops []*Op

	for i := range res.Ops {
		if res.Ops[i].Kind == OpText && res.Ops[i].Text != "" {
			ops = append(ops, &res.Ops[i])
		}
	}

	if len(ops) < 3 {
		t.Fatalf("paragraph wrapped to %d runs, want at least 3", len(ops))
	}

	return ops
}

func TestTextFillTintRoundTripsAndClears(t *testing.T) {
	t.Parallel()

	op := textFillTintOps(t)[0]

	if _, _, _, mix := op.TextFillTint(); mix != 0 {
		t.Fatalf("fresh op mix = %v, want 0", mix)
	}

	op.SetTextFillTint(1, 0.5, 0, 0.25)

	r, g, b, mix := op.TextFillTint()
	if r != 1 || g != 0.5 || b != 0 || mix != 0.25 {
		t.Fatalf("tint = %v %v %v %v, want 1 0.5 0 0.25", r, g, b, mix)
	}

	// The gradient image itself is untouched.
	if _, ok := op.TextFillImage(); !ok {
		t.Fatal("tint removed the text fill image")
	}

	op.SetTextFillTint(1, 0.5, 0, 0)

	if _, _, _, mix = op.TextFillTint(); mix != 0 {
		t.Fatalf("mix 0 left mix = %v, want cleared", mix)
	}

	op.SetTextFillTint(0, 0, 0, 0.5)
	op.SetTextFillTint(0, 0, 0, math.NaN())

	if _, _, _, mix = op.TextFillTint(); mix != 0 {
		t.Fatalf("NaN mix left mix = %v, want cleared", mix)
	}
}

func TestTextFillTintClamps(t *testing.T) {
	t.Parallel()

	op := textFillTintOps(t)[0]
	op.SetTextFillTint(2, -1, 0.5, 7)

	r, g, b, mix := op.TextFillTint()
	if r != 1 || g != 0 || b != 0.5 || mix != 1 {
		t.Fatalf("tint = %v %v %v %v, want 1 0 0.5 1", r, g, b, mix)
	}
}

// TestTextFillTintStaysOnItsOp pins that the write reaches one op only: the
// other runs of the group keep their paint.
func TestTextFillTintStaysOnItsOp(t *testing.T) {
	t.Parallel()

	ops := textFillTintOps(t)
	ops[0].SetTextFillTint(0, 1, 0, 1)

	for i, op := range ops[1:] {
		if _, _, _, mix := op.TextFillTint(); mix != 0 {
			t.Errorf("run %d picked up the tint of run 0 (mix %v)", i+1, mix)
		}
	}
}

// TestTextFillTintIsPaint pins that a tinted op does not compare equal to the
// same op untinted, so a host's change detection sees the recolor.
func TestTextFillTintIsPaint(t *testing.T) {
	t.Parallel()

	op := textFillTintOps(t)[0]
	before := op.Clone()

	if same, _ := op.SameExtra(&before); !same {
		t.Fatal("a clone does not compare equal to its op")
	}

	op.SetTextFillTint(0, 1, 0, 0.5)

	if same, _ := op.SameExtra(&before); same {
		t.Fatal("a tinted op compares equal to its untinted copy")
	}
}

func TestTextFillTintRewriteAllocatesNothing(t *testing.T) {
	op := textFillTintOps(t)[0]
	op.SetTextFillTint(0, 1, 0, 0.1)

	step := 0.0

	allocs := testing.AllocsPerRun(100, func() {
		step += 0.001
		op.SetTextFillTint(0, 1, 0, 0.1+step)
		op.TextFillTint()
	})
	if allocs != 0 {
		t.Fatalf("rewriting a tint allocated %v times, want 0", allocs)
	}
}

func TestTextFillTintClearOnPlainOpAllocatesNothing(t *testing.T) {
	op := Op{Kind: OpText}

	allocs := testing.AllocsPerRun(100, func() { op.SetTextFillTint(1, 1, 1, 0) })
	if allocs != 0 {
		t.Fatalf("clearing an untinted op allocated %v times, want 0", allocs)
	}
}
