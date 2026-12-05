# v0.1.14 - MathML layout

> **Parent:** `plans/v0.1.14/README.md` - v0.1.14 unsupported CSS properties closure ledger
> **Status:** open (0 / 3 implemented)
> **Estimated effort:** 2 days (Blinkless cascade + MathML Core font-size/script/style layout + OwnFrame `mathml` tab and validation)

---

## Overview

This checklist covers the 3 unsupported CSS MathML Core (`mathml-core`) properties in `testdata/css/catalog/properties.json`:
- `math-depth`
- `math-shift`
- `math-style`

All 3 properties are currently `status: "unsupported"` in `testdata/css/catalog/properties.json` with no cascade handler and no layout consumer.

## Executive Summary

1. **Cascade and inheritance (Phase 1):** Add a dedicated `internal/layout/style_math_props.go` (do not grow `style_properties.go` at 1,942 lines or `style_value_accept.go` at 2,050 lines). Store `MathDepth`, `MathShift`, and `MathStyle` in `styleFont` (`internal/layout/style_groups.go`), register `applyMathProps` in `styleGroups` (`internal/layout/style_cascade.go`), and inherit all 3 properties in `inheritExtraProps` (`internal/layout/style_inheritance.go`, since `inheritableProps` is at the 64-entry `uint64` mask cap).
2. **Layout behavior (Phase 2):** Add a dedicated `internal/layout/math_layout.go` implementing:
   - `math-depth` computed-value arithmetic (`auto-add`, `add(<integer>)`, `<integer>`) and MathML Core script font-size scaling (`0.71` per depth step when `font-size: math` or math script scaling applies).
   - `math-shift` (`normal` vs. `compact`) controlling superscript vertical lift in `internal/layout/inline_vertical_align.go`.
   - `math-style` (`normal` vs. `compact`) driving `math-depth: auto-add` increments and display vs. cramped inline spacing for stacked math scripts and fractions.
3. **OwnFrame demo and tests (Phase 3):** Add a `mathml` tab in `../ownframe/examples/blinkless-all` (`tab_mathml.go`, `mathml_demo.go`, `mathml_test.go`, registered in `tabs.go`) comparing control vs. `math-depth`, `math-shift`, and `math-style` formulas with font-size and baseline Y readouts.
4. **Validation and catalog flip (Phase 4):** Run headless PNG screenshot and interactive window checks in OwnFrame, flip all 3 rows in `testdata/css/catalog/properties.json` to `implemented`, regenerate the matrix, and pass all repo gates.

## Property Inventory

| Property | Exact `upstream_syntax` | Inherited | Blinkless seam | OwnFrame demo / host seam |
| --- | --- | --- | --- | --- |
| `math-depth` | `auto-add \| add(<integer>) \| <integer>` | Yes | `internal/layout/style_math_props.go` + `internal/layout/style_cascade.go` (`applyFontSizeValue`) + `internal/layout/math_layout.go` | `tab_mathml.go` / `mathml_demo.go`: nested scripts shrinking via `add(1)`, `auto-add`, and explicit integer depth |
| `math-shift` | `normal \| compact` | Yes | `internal/layout/style_math_props.go` + `internal/layout/math_layout.go` + `internal/layout/inline_vertical_align.go` | `mathml_demo.go`: superscript baseline Y comparison between `normal` and `compact` shift |
| `math-style` | `normal \| compact` | Yes | `internal/layout/style_math_props.go` + `internal/layout/math_layout.go` | `mathml_demo.go`: display (`normal`) vs. inline cramped (`compact`) script/fraction height and `auto-add` trigger |

---

## Phase 1: Blinkless CSS parsing, validation, and cascade

Keep all parsing, validation, and cascade logic in a dedicated `internal/layout/style_math_props.go` file so `style_value_accept.go` (allowlisted at 2,050 lines) and `style_properties.go` (1,942 lines) stay within budget.

### 1.1 Style storage and defaults
- [ ] Add MathML fields to `styleFont` in `internal/layout/style_groups.go`:
  - `MathDepth int` (initial `0`).
  - `MathShift string` (initial `"normal"`).
  - `MathStyle string` (initial `"normal"`).
- [ ] Confirm `ResolvedStyle` size tests pass (`go test ./internal/layout -run 'TestStyle' -count=1 -p 1`).

### 1.2 Acceptance gate, applier, and inheritance
- [ ] Create `internal/layout/style_math_props.go` with `mathDeclarationValueAccepted(prop, value string) (bool, bool)` and wire a single call from `internal/layout/style_value_accept.go`:
  - `math-depth`: accept `auto-add`, `add(<integer>)` (signed integer inside parentheses with optional inner whitespace), or `<integer>` (signed base-10 integer; reject floats, units, empty `add()`, or unknown keywords).
  - `math-shift`: accept `normal | compact`.
  - `math-style`: accept `normal | compact`.
- [ ] Implement `applyMathProps` in `internal/layout/style_math_props.go` using the `parent *ResolvedStyle` and `hasParent bool` parameters:
  - `math-depth: <integer>` sets `MathDepth = n`.
  - `math-depth: add(<integer>)` sets `MathDepth = parentDepth + n`.
  - `math-depth: auto-add` sets `MathDepth = parentDepth + 1` when `parentStyle.font().MathStyle == "compact"` (and `parentDepth` when `"normal"`).
  - `math-shift` and `math-style` store `"normal"` or `"compact"`.
- [ ] Register `applyMathProps` in `styleGroups` (`internal/layout/style_cascade.go`). Ensure `math-style` and `math-depth` resolve before or alongside `font-size: math` scaling in `applyFontProps`.
- [ ] Copy `MathDepth`, `MathShift`, and `MathStyle` from parent in `inheritExtraProps` (`internal/layout/style_inheritance.go`) when not declared on the child.
- [ ] Add unit tests in `internal/layout/style_math_props_test.go` covering `auto-add` under `normal` vs. `compact` parent `math-style`, `add(-1)` / `add(2)`, negative integers, invalid token rejection, and inheritance (`go test ./internal/layout -run 'TestMathStyleProps' -count=1 -p 1`).

```go
// internal/layout/style_math_props.go
func applyMathProps(
	style *ResolvedStyle, prop, value string, _ float64, _ *styleContext,
	parent *ResolvedStyle, hasParent bool,
) bool {
	switch prop {
	case "math-depth":
		parentDepth := 0
		parentCompact := false
		if hasParent && parent != nil {
			parentDepth = parent.font().MathDepth
			parentCompact = parent.font().MathStyle == "compact"
		}
		if depth, ok := resolveMathDepth(value, parentDepth, parentCompact); ok {
			style.editFont().MathDepth = depth
		}
	case "math-shift":
		if v := normalizeCSSValue(value); v == "normal" || v == "compact" {
			style.editFont().MathShift = v
		}
	case "math-style":
		if v := normalizeCSSValue(value); v == "normal" || v == "compact" {
			style.editFont().MathStyle = v
		}
	default:
		return false
	}

	return true
}
```

---

## Phase 2: Blinkless layout / paint / display-list behavior

Place MathML layout calculations in a dedicated `internal/layout/math_layout.go` file so `inline.go` (1,985 lines) and `inline_paint.go` (2,273 lines, allowlisted) do not grow past their budgets.

### 2.1 Math depth font scaling (`math-depth`)
- [ ] Create `internal/layout/math_layout.go` with `mathDepthFontScale(parentDepth, depth int) float64` implementing MathML Core script size scaling (`0.71` per depth increase, `0.71^delta`, with inverse scaling when depth decreases).
- [ ] Support `font-size: math` in `applyFontSizeValue` (`internal/layout/style_cascade.go`) by calling `mathDepthFontScale(parentDepth, style.font().MathDepth) * parentSize` so elements whose `math-depth` increases automatically step down in font size.

### 2.2 Math shift superscript adjustment (`math-shift`)
- [ ] Implement `mathSuperscriptLiftFactor(st *ResolvedStyle) float64` in `internal/layout/math_layout.go`: return the standard superscript factor (`0.4` em, matching `verticalAlignSuperFactor` in `style_properties.go`) when `math-shift` is `normal`, and a cramped/compact factor (`0.26` em) when `math-shift` is `compact`.
- [ ] Hook `mathSuperscriptLiftFactor` into superscript vertical alignment (`internal/layout/inline_vertical_align.go` / `style_properties.go`) so `math-shift: compact` lowers superscripts closer to the x-height baseline.

### 2.3 Math style display vs. compact metrics (`math-style`)
- [ ] Implement `mathStyleLineSpacing(st *ResolvedStyle, baseGap float64) float64` in `internal/layout/math_layout.go` so `math-style: compact` tightens stacked script/fraction padding and interacts with `math-depth: auto-add` (parent `math-style: compact` increments child `auto-add` depth by +1 while `math-style: normal` keeps depth unchanged).
- [ ] Add focused layout tests in `internal/layout/math_layout_test.go` verifying computed `OpText.Size` for nested `math-depth` (`add(1)`, `auto-add`, explicit `2`), superscript baseline Y delta between `math-shift: normal` and `compact`, and `math-style: normal` vs. `compact` behavior.
  - Proof: `go test ./internal/layout -run 'TestMathDepth|TestMathShift|TestMathStyle' -count=1 -p 1`

```go
// internal/layout/math_layout.go
const (
	mathScriptScaleStep  = 0.71
	mathShiftNormalEm    = 0.40
	mathShiftCompactEm   = 0.26
)

func mathDepthFontScale(parentDepth, depth int) float64 {
	delta := depth - parentDepth
	if delta == 0 {
		return 1
	}
	return math.Pow(mathScriptScaleStep, float64(delta))
}

func mathSuperscriptLiftFactor(st *ResolvedStyle) float64 {
	if st != nil && st.font().MathShift == "compact" {
		return mathShiftCompactEm
	}
	return mathShiftNormalEm
}
```

---

## Phase 3: OwnFrame host / examples/blinkless-all tab and tests

### 3.1 Tab registration, demos, and tests
- [ ] Register `mathmlTab()` in `allTabs()` in `../ownframe/examples/blinkless-all/tabs.go`.
- [ ] Create `../ownframe/examples/blinkless-all/tab_mathml.go` defining `Tab{ID: "mathml", Title: "MathML layout", Props: ...}` covering all 3 properties (`math-depth`, `math-shift`, `math-style`).
- [ ] Create `../ownframe/examples/blinkless-all/mathml_demo.go` with control-vs-sample math expressions and numeric `OpText.Size` / baseline `OpText.Y` readouts from `layout.Display`:
  - `demoMathDepth`: base expression `x` with nested `font-size: math; math-depth: add(1)` (depth 1 -> 0.71x, depth 2 -> 0.504x) and explicit `math-depth: 0` reset.
  - `demoMathShift`: `x^2` with `math-shift: normal` vs. `math-shift: compact`, printing each superscript's baseline Y offset above the base `x`.
  - `demoMathStyle`: `math-style: normal` vs. `math-style: compact` parent containers with a child using `math-depth: auto-add; font-size: math`, showing `normal` keeps depth 0 (100% size) while `compact` increments to depth 1 (71% size).
- [ ] Create `../ownframe/examples/blinkless-all/mathml_test.go` asserting `mathmlTab()` covers all 3 properties, font sizes shrink per `math-depth`, `math-shift: compact` lowers superscript Y relative to `normal`, and `math-style: compact` triggers `auto-add` scaling (`go test ./examples/blinkless-all -run 'TestMathML' -count=1`).

```go
// ../ownframe/examples/blinkless-all/tab_mathml.go
func mathmlTab() Tab {
	return Tab{ID: "mathml", Title: "MathML layout", Props: []Prop{
		{Name: "math-depth",
			Note: "Tracks script nesting depth (integer, add(N), or auto-add) and scales font-size: math by 0.71 per step.",
			Demo: demoMathDepth},
		{Name: "math-shift",
			Note: "Switches superscript vertical shift between normal (0.40em) and compact (0.26em).",
			Demo: demoMathShift},
		{Name: "math-style",
			Note: "Switches between normal (display) and compact (inline cramped) math layout, driving math-depth: auto-add.",
			Demo: demoMathStyle},
	}, Head: mathmlHead}
}
```

```html
<!-- Sample markup rendered by demoMathStyle -->
<div id="ms-normal" style="font-size:24px; math-style:normal">
  x<span id="ms-normal-child" style="math-depth:auto-add; font-size:math">n</span>
</div>
<div id="ms-compact" style="font-size:24px; math-style:compact">
  x<span id="ms-compact-child" style="math-depth:auto-add; font-size:math">n</span>
</div>
```

---

## Phase 4: Manual validation, screenshot validation, and catalog flip

- [ ] Capture headless PNG screenshot from OwnFrame: `go run ./examples/blinkless-all -tab mathml -png mathml.png` (run in `../ownframe`) and visually inspect `mathml.png`.
- [ ] Launch interactive manual validation window: `go run ./examples/blinkless-all -tab mathml` (run in `../ownframe`) and verify every row badge, formula rendering, and numeric readout matches its note.
- [ ] Flip all 3 properties in `testdata/css/catalog/properties.json` from `"status": "unsupported"` to `"status": "implemented"`, populating `handlers`, `tests`, and `values` accurately.
- [ ] Regenerate the compatibility matrix: `python3 scripts/css-catalog-map.py --matrix`.
- [ ] Run full Blinkless verification gates and confirm exit 0:
  - [ ] `make test`
  - [ ] `make golden`
  - [ ] `make lint`
  - [ ] `make claim-scan`
  - [ ] `make catalog-check`
  - [ ] `make matrix-check`

---

## Dependencies

- `internal/layout/style_cascade.go` (`applyFontProps` / `applyFontSizeValue`): `font-size: math` depends on `math-depth` and `math-style` resolving first.
- `internal/layout/style_inheritance.go`: `inheritExtraProps` is required for all 3 inherited MathML properties because `inheritableProps` is capped at 64 entries.
- `internal/layout/inline_vertical_align.go`: consumes `mathSuperscriptLiftFactor` for `math-shift: compact`.
- `scripts/file-size-allowlist.txt`: keep new code in dedicated files (`style_math_props.go`, `math_layout.go`) rather than growing `style_value_accept.go`, `inline.go`, or `inline_paint.go`.
