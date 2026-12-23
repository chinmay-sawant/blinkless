package layout

import "testing"

// An image under perspective keeps its rectangle and projection: it has no
// vector form, and the painter maps it.
func TestFinalizeDisplayOpsKeepsImageProjection(t *testing.T) {
	t.Parallel()

	ops := []Op{{Kind: OpImage, X: 1, Y: 2, W: 3, H: 4, XformSet: true}}
	projection := ProjectiveTransform{A: 1, D: 1, G: 0.01, I: 1}
	ops[0].setProjectiveTransform(projection)

	if err := FinalizeDisplayOps(ops); err != nil {
		t.Fatal(err)
	}

	got, ok := ops[0].ProjectiveTransformValue()
	if !ok || got != projection || ops[0].XformSet || ops[0].W != 3 {
		t.Fatalf("image op = %+v, projection %+v (ok %v)", ops[0], got, ok)
	}
}
