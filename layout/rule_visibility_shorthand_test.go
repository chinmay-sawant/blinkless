package layout_test

import (
	"testing"

	"github.com/chinmay-sawant/blinkless/layout"
)

// verticalRules counts the zero-width, positive-height lines the display
// paints, which is how a column rule appears in the display list.
func verticalRules(display *layout.Display) int {
	n := 0

	for i := range display.Ops {
		op := display.Ops[i]
		if op.Kind == layout.DisplayOpLine && op.W == 0 && op.H > 0 {
			n++
		}
	}

	return n
}

// TestRuleVisibilityItemsShorthandSetsColumns: the rule-visibility-items
// shorthand sets both axes, so it reaches a multicolumn container. With text in
// the first of three columns, all paints both gaps while the multicol default
// (between) paints none.
func TestRuleVisibilityItemsShorthandSetsColumns(t *testing.T) {
	t.Parallel()

	page := func(decl string) string {
		return `<html><body style="margin:0"><div style="width:230px;height:40px;column-count:3;` +
			`column-fill:auto;column-gap:20px;column-rule:3px solid #c00;font-size:11px;` + decl + `">one</div></body></html>`
	}

	if got := verticalRules(displayOf(t, page(""))); got != 0 {
		t.Fatalf("control paints %d column rules, want 0", got)
	}

	if got := verticalRules(displayOf(t, page("rule-visibility-items:all"))); got != 2 {
		t.Fatalf("rule-visibility-items:all paints %d column rules, want 2", got)
	}
}
