package layout

import (
	"testing"

	"github.com/chinmay-sawant/blinkless/internal/css"
)

// TestPlainElementKeepsSharedColumnsGroup holds the restyle allocation fix:
// an element that declares no column rule must keep the shared initial columns
// group. Writing the text color into it made every element copy the group.
func TestPlainElementKeepsSharedColumnsGroup(t *testing.T) {
	t.Parallel()

	cssSheet := sheet(t, `.plain { color: #123456 } .ruled { color: #123456; column-rule: 1px solid }`)
	root := mustParse(t, `<html><body><div class="plain">P</div><div class="ruled">R</div></body></html>`)
	styles := resolveStyles(root, []*css.Stylesheet{cssSheet}, "print", 500, 800)

	plain := styleByClass(t, styles, "plain")
	if plain.columnsGroup != &initialStyleColumns {
		t.Fatalf("plain element copied the columns group: %+v", plain.columns().ColumnRuleColor)
	}

	ruled := styleByClass(t, styles, "ruled")
	if ruled.columns().ColumnRuleColor != ruled.Color {
		t.Fatalf("visible rule color = %v, want currentColor %v", ruled.columns().ColumnRuleColor, ruled.Color)
	}
}

// TestStampPushZStartsWithRoomForNesting requires one allocation to open a
// scope stack that nests dozens of elements, not one per slice growth step.
func TestStampPushZStartsWithRoomForNesting(t *testing.T) {
	style := &ResolvedStyle{}

	allocs := testing.AllocsPerRun(50, func() {
		var eng engine
		for range 24 {
			eng.stampPushZ(style, false)
		}
	})
	if allocs > 1 {
		t.Fatalf("stampPushZ allocates %v times for 24 nested scopes, want 1", allocs)
	}
}
