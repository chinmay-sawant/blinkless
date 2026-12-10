package layout_test

import (
	"testing"

	"github.com/chinmay-sawant/blinkless/layout"
)

// boxSpacingSource gives one card every margin and padding form the Box fields
// must read: a shorthand, a longhand, a negative margin, and an auto margin.
const boxSpacingSource = `
<style>
  .row { display: flex; width: 300px; height: 80px; }
  .card { width: 100px; height: 40px; margin: 3px 5px 7px 9px; padding: 2px 4px 6px 8px; }
</style>
<div id="row" class="row">
  <div id="card" class="card">Card</div>
  <div id="bare" style="width:50px;height:20px">Bare</div>
  <div id="neg" style="width:50px;height:20px;margin-left:-6px;margin-right:auto">Neg</div>
</div>
`

// assertSpacing compares a Box.Margin or Box.Padding quad with want.
func assertSpacing(t *testing.T, label string, got, want [4]float64) {
	t.Helper()

	for side, name := range [4]string{"top", "right", "bottom", "left"} {
		nearBox(t, label+" "+name, got[side], want[side])
	}
}

// TestBoxMarginAndPaddingReadComputedValues pins the computed spacing: CSS
// pixels, top right bottom left, with the element that declares none at zero.
func TestBoxMarginAndPaddingReadComputedValues(t *testing.T) {
	t.Parallel()

	_, styled := overridePage(t, boxSpacingSource)
	display := layRetained(t, styled)

	card := boxByID(t, display, "card")
	assertSpacing(t, "card margin", card.Margin, [4]float64{3, 5, 7, 9})
	assertSpacing(t, "card padding", card.Padding, [4]float64{2, 4, 6, 8})

	bare := boxByID(t, display, "bare")
	assertSpacing(t, "bare margin", bare.Margin, [4]float64{})
	assertSpacing(t, "bare padding", bare.Padding, [4]float64{})

	// A negative margin is kept as written; auto reads as zero.
	neg := boxByID(t, display, "neg")
	assertSpacing(t, "neg margin", neg.Margin, [4]float64{0, 0, 0, -6})
}

// TestBoxMarginAndPaddingFollowOverrides proves a relayout reports the
// overridden spacing, so a host that sends absolute overrides reads back what
// it sent and can derive the declared value from a display it did not produce.
func TestBoxMarginAndPaddingFollowOverrides(t *testing.T) {
	t.Parallel()

	_, styled := overridePage(t, boxSpacingSource)
	display := layRetained(t, styled)

	patch, err := layout.RelayoutElementWithOverrides(t.Context(), styled, display, "card",
		[]layout.Override{
			{Property: "margin-top", Value: "11px"},
			{Property: "padding-left", Value: "20px"},
		},
		layout.Options{})
	if err != nil {
		t.Fatalf("RelayoutElementWithOverrides: %v", err)
	}

	card := patchBoxByID(t, patch, "card")
	assertSpacing(t, "patched margin", card.Margin, [4]float64{11, 5, 7, 9})
	assertSpacing(t, "patched padding", card.Padding, [4]float64{2, 4, 6, 20})

	// The patched display carries the same values, not only the patch list.
	assertSpacing(t, "display margin", boxByID(t, patch.Display, "card").Margin, [4]float64{11, 5, 7, 9})
}

// TestBoxMarginReportsOverrideThatMovesNothing covers the case a geometry
// compare cannot see: a right margin on a fixed-width block box moves no box
// and emits no new operation, yet the box must still report the new margin.
func TestBoxMarginReportsOverrideThatMovesNothing(t *testing.T) {
	t.Parallel()

	_, styled := overridePage(t, `<div id="wrap" style="width:300px;height:80px">`+
		`<div id="card" style="width:100px;height:40px">Card</div></div>`)
	display := layRetained(t, styled)

	patch, err := layout.RelayoutElementWithOverrides(t.Context(), styled, display, "card",
		[]layout.Override{{Property: "margin-right", Value: "15px"}}, layout.Options{})
	if err != nil {
		t.Fatalf("RelayoutElementWithOverrides: %v", err)
	}

	assertSpacing(t, "patched margin", patchBoxByID(t, patch, "card").Margin, [4]float64{0, 15, 0, 0})
	assertSpacing(t, "display margin", boxByID(t, patch.Display, "card").Margin, [4]float64{0, 15, 0, 0})
}

// TestBoxMarginAndPaddingResolveEmLengths pins that em spacing is reported as
// the pixels it resolved to.
func TestBoxMarginAndPaddingResolveEmLengths(t *testing.T) {
	t.Parallel()

	_, styled := overridePage(t, `<div style="display:flex;width:300px;height:80px">`+
		`<div id="card" style="width:100px;height:40px;font-size:10px;margin-left:2em;padding-top:1.5em">Card</div></div>`)
	card := boxByID(t, layRetained(t, styled), "card")

	nearBox(t, "em margin", card.Margin[3], 20)
	nearBox(t, "em padding", card.Padding[0], 15)
}
