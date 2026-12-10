package layout_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/chinmay-sawant/blinkless/layout"
)

// twoRowsSource holds two flex rows one after the other in the flow, so a card
// of each row has its own containing block.
const twoRowsSource = `
<style>
  .row { display: flex; width: 300px; height: 60px; }
  .card { width: 100px; height: 40px; }
</style>
<div id="row1" class="row">
  <div id="a1" class="card">A1</div>
  <div id="b1" class="card">B1</div>
</div>
<div id="row2" class="row">
  <div id="a2" class="card">A2</div>
  <div id="b2" class="card">B2</div>
</div>
`

// nestedBlocksSource puts a flex row and a plain block in one fixed-size outer
// block: a card of the row has the row as its containing block, the side block
// has the outer block, and the outer block's subtree covers both.
const nestedBlocksSource = `
<style>
  .outer { width: 320px; height: 200px; }
  .row { display: flex; width: 300px; height: 60px; }
  .card { width: 100px; height: 40px; }
  .side { width: 100px; height: 20px; }
</style>
<div id="outer" class="outer">
  <div id="row" class="row">
    <div id="a" class="card">A</div>
    <div id="b" class="card">B</div>
  </div>
  <div id="side" class="side">Side</div>
</div>
`

// widths builds one width override per element id, in the order given.
func widths(sizes map[string]string, order ...string) []layout.Override {
	overrides := make([]layout.Override, 0, len(order))
	for _, id := range order {
		overrides = append(overrides, layout.Override{ElementID: id, Property: "width", Value: sizes[id]})
	}

	return overrides
}

// TestRelayoutElementsWithOverridesHoldsSiblings is the case the one-element
// call cannot do: both cards of one row hold their overridden width at once, and
// the row places them after one another.
func TestRelayoutElementsWithOverridesHoldsSiblings(t *testing.T) {
	t.Parallel()

	_, styled := overridePage(t, overrideFlexSource)
	display := layRetained(t, styled)
	rowBefore := boxByID(t, display, "row")

	patched, err := layout.RelayoutElementsWithOverrides(t.Context(), styled, display,
		widths(map[string]string{"card": "180px", "tail": "90px"}, "card", "tail"), layout.Options{})
	if err != nil {
		t.Fatalf("RelayoutElementsWithOverrides: %v", err)
	}

	card, tail, row := boxByID(t, patched, "card"), boxByID(t, patched, "tail"), boxByID(t, patched, "row")
	assertCSSPixels(t, "card width", card.W, 180)
	assertCSSPixels(t, "tail width", tail.W, 90)
	assertCSSPixels(t, "tail x", tail.X, card.X+180)
	assertCSSPixels(t, "row width", row.W, rowBefore.W)
}

// TestRelayoutElementsWithOverridesMatchesDeclaredSizes proves the patched page
// is the page a stylesheet with those sizes would lay out.
func TestRelayoutElementsWithOverridesMatchesDeclaredSizes(t *testing.T) {
	t.Parallel()

	_, styled := overridePage(t, overrideFlexSource)
	display := layRetained(t, styled)

	patched, err := layout.RelayoutElementsWithOverrides(t.Context(), styled, display,
		widths(map[string]string{"card": "180px", "tail": "90px"}, "card", "tail"), layout.Options{})
	if err != nil {
		t.Fatalf("RelayoutElementsWithOverrides: %v", err)
	}

	_, declared := overridePage(t, `
<style>
  .row { display: flex; width: 300px; height: 60px; }
  .card { width: 100px; height: 40px; }
  #card { width: 180px; }
  #tail { width: 90px; }
</style>
<div id="row" class="row">
  <div id="card" class="card">Card</div>
  <div id="tail" class="card">Tail</div>
</div>
`)
	want := layRetained(t, declared)

	for _, id := range []string{"row", "card", "tail"} {
		got, exp := boxByID(t, patched, id), boxByID(t, want, id)
		assertCSSPixels(t, id+" x", got.X, exp.X)
		assertCSSPixels(t, id+" y", got.Y, exp.Y)
		assertCSSPixels(t, id+" w", got.W, exp.W)
		assertCSSPixels(t, id+" h", got.H, exp.H)
	}
}

// TestRelayoutElementsWithOverridesOneElementCallsLoseTheFirst records why the
// batch exists: two one-element calls leave only the last element at its size.
func TestRelayoutElementsWithOverridesOneElementCallsLoseTheFirst(t *testing.T) {
	t.Parallel()

	_, styled := overridePage(t, overrideFlexSource)
	display := layRetained(t, styled)

	first, err := layout.RelayoutElementWithOverrides(t.Context(), styled, display, "card",
		[]layout.Override{{ElementID: "card", Property: "width", Value: "180px"}}, layout.Options{})
	if err != nil {
		t.Fatalf("first call: %v", err)
	}

	second, err := layout.RelayoutElementWithOverrides(t.Context(), styled, first.Display, "tail",
		[]layout.Override{{ElementID: "tail", Property: "width", Value: "90px"}}, layout.Options{})
	if err != nil {
		t.Fatalf("second call: %v", err)
	}

	assertCSSPixels(t, "tail width", boxByID(t, second.Display, "tail").W, 90)
	assertCSSPixels(t, "card width after the second call", boxByID(t, second.Display, "card").W, 100)
}

// TestRelayoutElementsWithOverridesSeparateBlocks patches two rows, one block
// each, in one call and keeps both.
func TestRelayoutElementsWithOverridesSeparateBlocks(t *testing.T) {
	t.Parallel()

	_, styled := overridePage(t, twoRowsSource)
	display := layRetained(t, styled)

	patched, err := layout.RelayoutElementsWithOverrides(t.Context(), styled, display,
		widths(map[string]string{"a1": "180px", "a2": "60px"}, "a1", "a2"), layout.Options{})
	if err != nil {
		t.Fatalf("RelayoutElementsWithOverrides: %v", err)
	}

	assertCSSPixels(t, "a1 width", boxByID(t, patched, "a1").W, 180)
	assertCSSPixels(t, "b1 x", boxByID(t, patched, "b1").X, boxByID(t, patched, "a1").X+180)
	assertCSSPixels(t, "a2 width", boxByID(t, patched, "a2").W, 60)
	assertCSSPixels(t, "b2 x", boxByID(t, patched, "b2").X, boxByID(t, patched, "a2").X+60)
}

// TestRelayoutElementsWithOverridesNestedBlocks patches two cards of the inner
// row and a block of the outer block together: the outer block's re-placement
// covers the row, and every size holds.
func TestRelayoutElementsWithOverridesNestedBlocks(t *testing.T) {
	t.Parallel()

	_, styled := overridePage(t, nestedBlocksSource)
	display := layRetained(t, styled)

	patched, err := layout.RelayoutElementsWithOverrides(t.Context(), styled, display,
		widths(map[string]string{"a": "180px", "side": "250px", "b": "70px"}, "side", "a", "b"), layout.Options{})
	if err != nil {
		t.Fatalf("RelayoutElementsWithOverrides: %v", err)
	}

	assertCSSPixels(t, "a width", boxByID(t, patched, "a").W, 180)
	assertCSSPixels(t, "b width", boxByID(t, patched, "b").W, 70)
	assertCSSPixels(t, "b x", boxByID(t, patched, "b").X, boxByID(t, patched, "a").X+180)
	assertCSSPixels(t, "side width", boxByID(t, patched, "side").W, 250)
}

// TestRelayoutElementsWithOverridesNextCallStartsFromTheDeclaredPage proves no
// override survives: a second call that leaves an element out shows that
// element at its declared size.
func TestRelayoutElementsWithOverridesNextCallStartsFromTheDeclaredPage(t *testing.T) {
	t.Parallel()

	_, styled := overridePage(t, overrideFlexSource)
	display := layRetained(t, styled)

	first, err := layout.RelayoutElementsWithOverrides(t.Context(), styled, display,
		widths(map[string]string{"card": "180px", "tail": "90px"}, "card", "tail"), layout.Options{})
	if err != nil {
		t.Fatalf("first call: %v", err)
	}

	second, err := layout.RelayoutElementsWithOverrides(t.Context(), styled, first,
		widths(map[string]string{"card": "120px"}, "card"), layout.Options{})
	if err != nil {
		t.Fatalf("second call: %v", err)
	}

	assertCSSPixels(t, "card width", boxByID(t, second, "card").W, 120)
	assertCSSPixels(t, "tail width back at its declared size", boxByID(t, second, "tail").W, 100)
}

// TestRelayoutElementsWithOverridesRefusalsLeaveTheDisplayUntouched covers the
// errors found before any block is built, including a valid first element ahead
// of an invalid second one.
func TestRelayoutElementsWithOverridesRefusalsLeaveTheDisplayUntouched(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name      string
		overrides []layout.Override
		want      error
	}{
		{"unknown property second", []layout.Override{
			{ElementID: "a1", Property: "width", Value: "180px"},
			{ElementID: "a2", Property: "flibbertigibbet", Value: "1"},
		}, layout.ErrUnknownOverrideProperty},
		{"invalid value second", []layout.Override{
			{ElementID: "a1", Property: "width", Value: "180px"},
			{ElementID: "a2", Property: "width", Value: "wide"},
		}, layout.ErrInvalidOverrideValue},
		{"missing element", []layout.Override{
			{ElementID: "a1", Property: "width", Value: "180px"},
			{ElementID: "nope", Property: "width", Value: "10px"},
		}, layout.ErrNoElement},
		{"no element id", []layout.Override{
			{ElementID: "a1", Property: "width", Value: "180px"},
			{Property: "width", Value: "10px"},
		}, layout.ErrNoElement},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			_, styled := overridePage(t, twoRowsSource)
			display := layRetained(t, styled)
			ops := slices.Clone(display.Ops)
			boxes := slices.Clone(display.Boxes)

			patched, err := layout.RelayoutElementsWithOverrides(t.Context(), styled, display, tc.overrides, layout.Options{})
			if !errors.Is(err, tc.want) {
				t.Fatalf("error = %v, want %v", err, tc.want)
			}

			if patched != nil {
				t.Fatal("a refused call returned a display")
			}

			assertDisplayUnchanged(t, display, ops, boxes)
		})
	}
}

// partialRowsSource has a fixed first row and a second row that grows with its
// card, so a taller card there escapes the second row's containing block.
const partialRowsSource = `
<style>
  .row { display: flex; width: 300px; }
  .fixed { height: 60px; }
  .card { width: 100px; height: 40px; }
</style>
<div id="row1" class="row fixed">
  <div id="a1" class="card">A1</div>
</div>
<div id="row2" class="row">
  <div id="a2" class="card">A2</div>
</div>
`

// TestRelayoutElementsWithOverridesReportsAPartialPatch proves a failure the
// build finds in a later block comes back with the display of the blocks that
// were already patched, so the host never keeps a stale picture of them.
func TestRelayoutElementsWithOverridesReportsAPartialPatch(t *testing.T) {
	t.Parallel()

	_, styled := overridePage(t, partialRowsSource)
	display := layRetained(t, styled)

	patched, err := layout.RelayoutElementsWithOverrides(t.Context(), styled, display, []layout.Override{
		{ElementID: "a1", Property: "width", Value: "180px"},
		{ElementID: "a2", Property: "height", Value: "120px"},
	}, layout.Options{})
	if !errors.Is(err, layout.ErrPartialRelayout) || !errors.Is(err, layout.ErrOverrideReflow) {
		t.Fatalf("error = %v, want both ErrPartialRelayout and ErrOverrideReflow", err)
	}

	if patched == nil {
		t.Fatal("a partial patch returned no display")
	}

	assertCSSPixels(t, "a1 width", boxByID(t, patched, "a1").W, 180)
	assertCSSPixels(t, "a2 height stays declared", boxByID(t, patched, "a2").H, 40)
}

// TestRelayoutElementsWithOverridesEmptyReturnsPrev checks the no-op input.
func TestRelayoutElementsWithOverridesEmptyReturnsPrev(t *testing.T) {
	t.Parallel()

	_, styled := overridePage(t, overrideFlexSource)
	display := layRetained(t, styled)

	got, err := layout.RelayoutElementsWithOverrides(t.Context(), styled, display, nil, layout.Options{})
	if err != nil || got != display {
		t.Fatalf("got (%v, %v), want the display and no error", got, err)
	}
}
