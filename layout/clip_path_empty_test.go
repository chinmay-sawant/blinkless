package layout_test

import (
	"testing"

	"github.com/chinmay-sawant/blinkless/layout"
)

func groupedOps(display *layout.Display) (grouped, boundaries int) {
	for i := range display.Ops {
		op := display.Ops[i]
		if op.Group() != nil {
			grouped++
		}

		if op.GroupBoundary() != 0 {
			boundaries++
		}
	}

	return grouped, boundaries
}

// TestEmptyClipPathLeavesNoGroup: a clip-path with no area, such as the
// visually-hidden idiom inset(50%), clips the element and its content away, so
// the display list carries no mask group for it. A fixed, z-indexed ancestor
// must not make the list unreplayable for painters that cannot buffer a masked
// group across the fixed band.
func TestEmptyClipPathLeavesNoGroup(t *testing.T) {
	t.Parallel()

	page := func(clip string) *layout.Display {
		return displayOf(t, `<html><body style="margin:0"><div style="position:fixed;top:0;left:0;z-index:40;`+
			`width:200px;height:30px;background:#eee">Hi<span style="position:absolute;width:1px;height:1px;`+
			`overflow:hidden;white-space:nowrap;`+clip+`">Online</span></div></body></html>`)
	}

	for _, clip := range []string{
		"clip-path:inset(50%)",
		"clip-path:circle(0)",
		"clip-path:ellipse(0 5px)",
		"clip-path:polygon(0 0,100% 0,100% 0)",
	} {
		if grouped, boundaries := groupedOps(page(clip)); grouped != 0 || boundaries != 0 {
			t.Errorf("%s: %d grouped ops and %d boundaries, want none", clip, grouped, boundaries)
		}
	}

	if _, boundaries := groupedOps(page("clip-path:inset(10%)")); boundaries == 0 {
		t.Error("a clip-path with area must keep its group")
	}

	if _, boundaries := groupedOps(page("")); boundaries != 0 {
		t.Error("an element without clip-path must not get a group")
	}
}

// TestEmptyClipPathKeepsOtherGroupReasons: a blend mode on the same element
// keeps its group even when the clip-path is empty.
func TestEmptyClipPathKeepsOtherGroupReasons(t *testing.T) {
	t.Parallel()

	display := displayOf(t, `<html><body style="margin:0"><div style="width:20px;height:20px;`+
		`clip-path:inset(50%);mix-blend-mode:multiply;background:#c00">x</div></body></html>`)

	if _, boundaries := groupedOps(display); boundaries == 0 {
		t.Error("mix-blend-mode must keep its group")
	}
}
