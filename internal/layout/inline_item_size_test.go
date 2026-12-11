package layout

import (
	"testing"
	"unsafe"
)

// maxInlineItemBytes bounds inlineItem. spliceInlineParts shifts the rest of
// the item slice for every mid-token split, so the cost of a paragraph with many
// over-wide tokens grows with this size. Raise it on purpose, not by accident.
const maxInlineItemBytes = 256

func TestInlineItemStaysSmall(t *testing.T) {
	t.Parallel()

	if size := unsafe.Sizeof(inlineItem{}); size > maxInlineItemBytes {
		t.Fatalf("inlineItem is %d bytes, limit %d", size, maxInlineItemBytes)
	}
}
