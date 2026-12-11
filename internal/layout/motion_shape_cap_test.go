package layout

import (
	"strings"
	"testing"
)

// TestParseMotionShapeRejectsOversizePath pins the length cap on offset-path
// function arguments while an ordinary path still parses.
func TestParseMotionShapeRejectsOversizePath(t *testing.T) {
	t.Parallel()

	if _, ok := parseMotionShape(`path("M0 0 L10 10")`); !ok {
		t.Fatal("an ordinary path() was rejected")
	}

	huge := `path("M0 0` + strings.Repeat(" L1 1", maxMotionShapeBytes) + `")`
	if _, ok := parseMotionShape(huge); ok {
		t.Fatalf("a path() of %d bytes was accepted", len(huge))
	}

	if _, ok := parseMotionShape(`polygon(` + strings.Repeat("1px 1px,", maxMotionShapeBytes) + `0 0)`); ok {
		t.Fatal("an oversize polygon() was accepted")
	}
}
