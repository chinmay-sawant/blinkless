package layout_test

import "testing"

// TestDisplayCanvasSizeIsClampedAndRoundedUp pins Display.Width and Height:
// a huge declared height gives a positive clamped size instead of an
// implementation-defined float to int conversion, and fractional content
// rounds up so a host does not allocate a canvas one pixel short.
func TestDisplayCanvasSizeIsClampedAndRoundedUp(t *testing.T) {
	t.Parallel()

	huge := renderDisplay(t, `<html><body style="margin:0"><div style="height:1e20px"></div></body></html>`, "")
	if huge.Height <= 0 || huge.Height > 1<<30 {
		t.Fatalf("huge height canvas = %d, want a positive value clamped to 1<<30", huge.Height)
	}

	if huge.Width <= 0 {
		t.Fatalf("huge height canvas width = %d, want positive", huge.Width)
	}

	// The viewport is 100px tall in renderDisplay, so 150.2px of content sets
	// the canvas height.
	frac := renderDisplay(t, `<html><body style="margin:0"><div style="height:150.2px"></div></body></html>`, "")
	if frac.Height != 151 {
		t.Fatalf("150.2px content canvas height = %d, want 151 (rounded up)", frac.Height)
	}
}
