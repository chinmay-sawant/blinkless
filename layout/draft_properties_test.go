package layout_test

import (
	"fmt"
	"testing"
)

// TestDraftPropertiesExport checks that each draft property reaches
// Box.Declared in canonical form and that an invalid value is dropped.
func TestDraftPropertiesExport(t *testing.T) {
	t.Parallel()

	good := map[string]string{
		"block-step":           "nearest 12px margin-box center",
		"block-step-align":     "center",
		"block-step-insert":    "padding-box",
		"block-step-round":     "down",
		"block-step-size":      "none",
		"line-height-step":     "18px",
		"box-snap":             "last-baseline",
		"line-grid":            "create",
		"line-snap":            "contain",
		"flex-line-count":      "3",
		"frame-sizing":         "content-height",
		"min-intrinsic-sizing": "zero-if-extrinsic zero-if-scroll",
		"interpolate-size":     "allow-keywords",
		"math-depth":           "2",
		"math-shift":           "compact",
		"math-style":           "compact",
	}
	want := map[string]string{
		"block-step":           "12px margin-box center nearest",
		"min-intrinsic-sizing": "zero-if-scroll zero-if-extrinsic",
	}

	for prop, value := range good {
		display := renderDisplay(t, `<div id="a">x</div>`, fmt.Sprintf("#a{%s:%s}", prop, value))

		expected := value
		if w, ok := want[prop]; ok {
			expected = w
		}

		if got := boxByID(t, display, "a").Declared[prop]; got != expected {
			t.Errorf("%s: %q declared, got %q want %q", prop, value, got, expected)
		}
	}

	bad := map[string]string{
		"block-step":           "12px 14px",
		"block-step-size":      "10%",
		"line-height-step":     "-1px",
		"flex-line-count":      "0",
		"frame-sizing":         "content",
		"min-intrinsic-sizing": "legacy zero-if-scroll",
		"math-depth":           "1.5",
		"math-shift":           "up",
	}

	for prop, value := range bad {
		display := renderDisplay(t, `<div id="a">x</div>`, fmt.Sprintf("#a{%s:%s}", prop, value))
		if got := boxByID(t, display, "a").Declared[prop]; got != "" {
			t.Errorf("%s: invalid %q was kept as %q", prop, value, got)
		}
	}
}

// TestMathDepthComputed checks the math-depth arithmetic and inheritance.
func TestMathDepthComputed(t *testing.T) {
	t.Parallel()

	page := `<div id="p"><div id="n"><div id="c"><div id="d"><div id="e">x</div></div></div></div></div>`
	sheet := `#p{math-style:compact}` +
		`#n{math-depth:auto-add}` + // parent compact: 0 + 1
		`#c{math-depth:add(2)}` + // 1 + 2
		`#d{math-style:compact}` +
		`#e{math-depth:auto-add}` // parent d compact: 3 + 1
	display := renderDisplay(t, page, sheet)

	for id, want := range map[string]string{"n": "1", "c": "3", "d": "3", "e": "4"} {
		if got := boxByID(t, display, id).Declared["math-depth"]; got != want {
			t.Errorf("#%s math-depth = %q, want %q", id, got, want)
		}
	}

	if got := boxByID(t, display, "n").Declared["math-style"]; got != "compact" {
		t.Errorf("math-style should inherit, got %q", got)
	}
}

// TestFlexLineCountCapsLines checks that flex-line-count stops a wrapping row
// from opening more lines than it allows.
func TestFlexLineCountCapsLines(t *testing.T) {
	t.Parallel()

	const items = `<div id="i1" class="i"></div><div id="i2" class="i"></div><div id="i3" class="i"></div>` +
		`<div id="i4" class="i"></div><div id="i5" class="i"></div>`

	rows := func(extra string) int {
		sheet := `#f{display:flex;flex-wrap:wrap;width:210px;` + extra + `}` + `.i{width:90px;height:20px}`
		display := renderDisplay(t, `<div id="f">`+items+`</div>`, sheet)

		seen := map[float64]bool{}

		for _, id := range []string{"i1", "i2", "i3", "i4", "i5"} {
			seen[boxByID(t, display, id).Y] = true
		}

		return len(seen)
	}

	if got := rows(""); got != 3 {
		t.Fatalf("uncapped container: %d lines, want 3", got)
	}

	if got := rows("flex-line-count:2"); got != 2 {
		t.Errorf("flex-line-count:2: %d lines, want 2", got)
	}

	if got := rows("flex-line-count:1"); got != 1 {
		t.Errorf("flex-line-count:1: %d lines, want 1", got)
	}
}

// TestBlockStepShorthand checks that block-step expands to its four longhands,
// fills omitted sub-values with their CSS Rhythm 1 initial values, and lets a
// later longhand override cleanly.
func TestBlockStepShorthand(t *testing.T) {
	t.Parallel()

	display := renderDisplay(t, `<div id="a">x</div><div id="b">y</div>`,
		`#a{block-step:24px margin-box center nearest}`+
			`#b{block-step:16px;block-step-round:down}`)

	a := boxByID(t, display, "a").Declared
	if a["block-step-size"] != "24px" || a["block-step-insert"] != "margin-box" ||
		a["block-step-align"] != "center" || a["block-step-round"] != "nearest" {
		t.Errorf("block-step full expansion mismatch: %+v", a)
	}

	b := boxByID(t, display, "b").Declared
	if b["block-step-size"] != "16px" || b["block-step-insert"] != "margin-box" ||
		b["block-step-align"] != "auto" || b["block-step-round"] != "down" {
		t.Errorf("block-step partial + override mismatch: %+v", b)
	}
}
