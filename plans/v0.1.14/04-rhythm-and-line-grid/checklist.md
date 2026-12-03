# v0.1.14 - Rhythmic sizing and line grid

> **Parent:** `plans/v0.1.14/README.md` - v0.1.14 unsupported CSS properties closure ledger
> **Status:** open (0 / 9 implemented)
> **Estimated effort:** 3-4 days (Blinkless cascade + block/inline rhythm & line-grid geometry + OwnFrame `rhythm` tab and validation)

---

## Overview

This checklist covers the 9 unsupported CSS Rhythmic Sizing (`css-rhythm-1`) and CSS Line Grid (`css-line-grid-1`) properties in `testdata/css/catalog/properties.json`:
- Block step sizing (5): `block-step`, `block-step-align`, `block-step-insert`, `block-step-round`, `block-step-size`
- Line height step (1): `line-height-step`
- Line grid and snapping (3): `line-grid`, `line-snap`, `box-snap`

All 9 properties are currently `status: "unsupported"` in `testdata/css/catalog/properties.json` with no cascade handler and no layout consumer.

## Executive Summary

1. **Cascade and storage (Phase 1):** Add a dedicated `internal/layout/style_rhythm_props.go` (do not grow `internal/layout/style_properties.go`, which is at 1,942 lines, or `internal/layout/style_value_accept.go`, which is over the 2,000-line allowlist at 2,050 lines). Register `applyRhythmProps` in `styleGroups` (`internal/layout/style_cascade.go`) and copy inherited properties (`line-height-step`, `line-snap`) in `inheritExtraProps` (`internal/layout/style_inheritance.go`, since `inheritableProps` is at the 64-entry `uint64` mask cap).
2. **Layout geometry (Phase 2):** Add dedicated layout files (`internal/layout/rhythm_layout.go` and `internal/layout/line_grid.go`) instead of growing `internal/layout/inline.go` (1,985 lines) or `internal/layout/layout.go` (2,783 lines, allowlisted). Apply `line-height-step` rounding in `lineMetrics`, `block-step-*` height rounding and extra-space distribution in `layoutBlockChild`, and `line-grid` / `line-snap` / `box-snap` Y-snapping against an ancestor grid origin and baseline cadence.
3. **OwnFrame demo and tests (Phase 3):** Add a `rhythm` tab in `../ownframe/examples/blinkless-all` (`tab_rhythm.go`, `rhythm_demo.go`, `rhythm_test.go`, registered in `tabs.go`) comparing control vs. rhythmic/snapped boxes with numeric geometry readouts from `layout.Display`.
4. **Validation and catalog flip (Phase 4):** Verify headless PNG output, inspect the interactive OwnFrame window, flip all 9 rows in `testdata/css/catalog/properties.json` to `implemented`, regenerate the matrix, and pass all repo gates.

## Property Inventory

| Property | Exact `upstream_syntax` | Inherited | Blinkless seam | OwnFrame demo / host seam |
| --- | --- | --- | --- | --- |
| `block-step` | `<'block-step-size'> \|\| <'block-step-insert'> \|\| <'block-step-align'> \|\| <'block-step-round'>` | No | `internal/layout/style_rhythm_props.go` shorthand expansion onto the 4 `block-step-*` longhands | `tab_rhythm.go` / `rhythm_demo.go`: shorthand card vs. plain control |
| `block-step-align` | `auto \| center \| start \| end` | No | `internal/layout/style_rhythm_props.go` + `internal/layout/rhythm_layout.go` extra-space placement | `rhythm_demo.go`: 4 cards showing top/center/bottom shift inside step slot |
| `block-step-insert` | `margin-box \| padding-box \| content-box` | No | `internal/layout/style_rhythm_props.go` + `internal/layout/rhythm_layout.go` box layer receiving slack | `rhythm_demo.go`: border-box height vs. margin-box stride readout |
| `block-step-round` | `up \| down \| nearest` | No | `internal/layout/style_rhythm_props.go` + `internal/layout/rhythm_layout.go` step rounding mode | `rhythm_demo.go`: 52px box on 24px grid comparing `up` (72px), `down` (48px), `nearest` (48px) |
| `block-step-size` | `none \| <length [0,∞]>` | No | `internal/layout/style_rhythm_props.go` + `internal/layout/layout_flow.go` -> `rhythm_layout.go` | `rhythm_demo.go`: sibling Y-stride locked to 24px step multiples |
| `line-height-step` | `<length [0,∞]>` | Yes | `internal/layout/style_rhythm_props.go` + `internal/layout/inline.go` (`lineMetrics`) -> `rhythm_layout.go` | `rhythm_demo.go`: mixed font-size inline lines quantized to 24px multiples |
| `box-snap` | `none \| block-start \| block-end \| center \| baseline \| last-baseline` | No | `internal/layout/style_rhythm_props.go` + `internal/layout/line_grid.go` block edge/baseline snapping | `rhythm_demo.go`: callout box snapped to parent line grid by `block-start`, `center`, `baseline` |
| `line-grid` | `match-parent \| create` | No | `internal/layout/style_rhythm_props.go` + `internal/layout/line_grid.go` grid stack on `engine` | `rhythm_demo.go`: container establishing a 24px ruled line grid |
| `line-snap` | `none \| baseline \| contain` | Yes | `internal/layout/style_rhythm_props.go` + `internal/layout/line_grid.go` line-box baseline/containment snapping | `rhythm_demo.go`: heading + body text aligned to shared horizontal grid lines |

---

## Phase 1: Blinkless CSS parsing, validation, and cascade

Keep all new parsing, validation, and cascade code in a dedicated `internal/layout/style_rhythm_props.go` file so `style_properties.go` and `style_value_accept.go` stay within the `scripts/file-size-allowlist.txt` budget.

### 1.1 Style storage and defaults
- [ ] Add rhythm and line-grid fields to `styleInlineText` (or a new `styleRhythm` sub-struct if cleaner) in `internal/layout/style_groups.go` with CSS initial values (`BlockStepSize: 0`, `BlockStepInsert: "margin-box"`, `BlockStepAlign: "auto"`, `BlockStepRound: "up"`, `LineHeightStep: 0`, `LineGrid: "match-parent"`, `LineSnap: "none"`, `BoxSnap: "none"`).
- [ ] Regenerate or update `style_groups_gen.go` / `style_intern_gen.go` if a new group struct is introduced, and confirm `go test ./internal/layout -run 'TestStyle' -count=1 -p 1` passes without growing `ResolvedStyle` beyond pinned size tests.

### 1.2 Acceptance gate and applier
- [ ] Create `internal/layout/style_rhythm_props.go` with `rhythmDeclarationValueAccepted(prop, value string) (bool, bool)` and wire a single dispatch call from `internal/layout/style_value_accept.go` (keep the edit in `style_value_accept.go` to 3 lines so the allowlisted line count does not grow meaningfully).
- [ ] Implement `applyRhythmProps` in `internal/layout/style_rhythm_props.go` covering all 9 properties:
  - `block-step-size`: `none` (0) or non-negative `<length [0,∞]>` (reject negative lengths).
  - `block-step-insert`: `margin-box | padding-box | content-box`.
  - `block-step-align`: `auto | center | start | end`.
  - `block-step-round`: `up | down | nearest`.
  - `block-step`: order-independent shorthand (`||`) expanding to all 4 longhands and resetting omitted longhands to their initial values; reject duplicate categories or unknown tokens so earlier valid declarations stay intact.
  - `line-height-step`: non-negative `<length [0,∞]>` (reject `none` and negative lengths).
  - `line-grid`: `match-parent | create`.
  - `line-snap`: `none | baseline | contain`.
  - `box-snap`: `none | block-start | block-end | center | baseline | last-baseline`.
- [ ] Register `applyRhythmProps` in `styleGroups` (`internal/layout/style_cascade.go`).
- [ ] Add inheritance for `line-height-step` and `line-snap` in `inheritExtraProps` (`internal/layout/style_inheritance.go`), leaving the 7 non-inherited properties (`block-step*`, `line-grid`, `box-snap`) at their initials unless explicitly declared or set to `inherit`.
- [ ] Add unit tests in `internal/layout/style_rhythm_props_test.go` covering valid values, invalid value rejection (cascade fallback), shorthand reset semantics, and inheritance (`go test ./internal/layout -run 'TestRhythmStyle' -count=1 -p 1`).

```go
// internal/layout/style_rhythm_props.go
func applyRhythmProps(
	style *ResolvedStyle, prop, value string, fsize float64, ctx *styleContext,
	_ *ResolvedStyle, _ bool,
) bool {
	switch prop {
	case "block-step":
		applyBlockStepShorthand(style, value, fsize, ctx)
	case "block-step-size":
		if pt, ok := parseNonNegRhythmLength(value, true, fsize, ctx); ok {
			style.editInlineText().BlockStepSize = pt
		}
	case "block-step-insert":
		if v := normalizeCSSValue(value); v == "margin-box" || v == "padding-box" || v == "content-box" {
			style.editInlineText().BlockStepInsert = v
		}
	case "block-step-align":
		if v := normalizeCSSValue(value); v == "auto" || v == "center" || v == "start" || v == "end" {
			style.editInlineText().BlockStepAlign = v
		}
	case "block-step-round":
		if v := normalizeCSSValue(value); v == "up" || v == "down" || v == "nearest" {
			style.editInlineText().BlockStepRound = v
		}
	case "line-height-step":
		if pt, ok := parseNonNegRhythmLength(value, false, fsize, ctx); ok {
			style.editInlineText().LineHeightStep = pt
		}
	case "line-grid":
		if v := normalizeCSSValue(value); v == "match-parent" || v == "create" {
			style.editInlineText().LineGrid = v
		}
	case "line-snap":
		if v := normalizeCSSValue(value); v == "none" || v == "baseline" || v == "contain" {
			style.editInlineText().LineSnap = v
		}
	case "box-snap":
		if isBoxSnapKeyword(value) {
			style.editInlineText().BoxSnap = normalizeCSSValue(value)
		}
	default:
		return false
	}

	return true
}
```

---

## Phase 2: Blinkless layout / paint / display-list behavior

Place rhythm rounding and line-grid tracking in dedicated files (`internal/layout/rhythm_layout.go` and `internal/layout/line_grid.go`) so `inline.go` (1,985 lines) and `layout.go` (2,783 lines) do not cross or exceed their size budgets.

### 2.1 Line height step (`line-height-step`)
- [ ] Create `internal/layout/rhythm_layout.go` with `applyLineHeightStep(lineH, baselineOffset, stepPt float64) (float64, float64)`: when `stepPt > 0`, round `lineH` up to `math.Ceil(lineH/stepPt) * stepPt` and split the added slack evenly above and below the baseline (`baselineOffset += (snapped - lineH) / 2`).
- [ ] Call `applyLineHeightStep` at the end of `lineMetrics` in `internal/layout/inline.go` using `block.inlineText().LineHeightStep * e.scale`.

### 2.2 Block step sizing (`block-step-*`)
- [ ] Implement `applyBlockStep(b *box, st *ResolvedStyle, scale float64)` in `internal/layout/rhythm_layout.go`:
  - Compute the target height multiple of `step := st.inlineText().BlockStepSize * scale` using `BlockStepRound` (`up`: `math.Ceil`, `down`: `math.Floor` clamped to `>= step` when content > 0, `nearest`: `math.Round`).
  - Distribute `delta = target - currentH` according to `BlockStepInsert`:
    - `margin-box`: adjust outer flow advance / vertical margins without changing painted background/border height.
    - `padding-box`: grow border/background box height and shift inner ops according to `BlockStepAlign` (`start` = 0, `end` = `delta`, `center` / `auto` = `delta/2`).
    - `content-box`: grow content height and shift inner ops according to `BlockStepAlign`.
- [ ] Call `applyBlockStep` from `finishBlockChild` in `internal/layout/layout_flow.go` when `cstate.inlineText().BlockStepSize > 0`.

### 2.3 Line grid, line snap, and box snap (`line-grid`, `line-snap`, `box-snap`)
- [ ] Create `internal/layout/line_grid.go` with an `activeLineGrid` stack on `engine` holding `{originY, stepY, baselineOffset float64}`.
- [ ] When a block declares `line-grid: create`, push a new grid entry rooted at the block's content-box top with `stepY = e.lineHeightOf(st) * e.scale` and `baselineOffset = ascent` from `e.strutMetrics(st, false, false)`; pop it when leaving that block. `match-parent` inherits the current top of stack without pushing.
- [ ] Implement `snapLineToGrid(grid activeLineGrid, lineY, lineH, baselineOffset float64, mode string) float64`:
  - `line-snap: baseline`: shift `lineY` downward by the smallest non-negative offset so `lineY + baselineOffset` lands on `grid.originY + grid.baselineOffset + k*grid.stepY`.
  - `line-snap: contain`: shift `lineY` downward so the full line box `[lineY, lineY+lineH]` fits within an integer span of grid lines, centered vertically inside those grid slots.
- [ ] Implement `snapBoxToGrid(grid activeLineGrid, b *box, mode string) float64`:
  - Shift `b` (and its ops `[b.opStart, b.opEnd]`) downward to align the chosen edge (`block-start`, `block-end`, `center`) or text baseline (`baseline` via first text op, `last-baseline` via last text op, reusing `inlineBlockTextBaselines` from `internal/layout/inline_baseline_source.go`) to the nearest forward grid line.
- [ ] Add focused layout tests in `internal/layout/rhythm_layout_test.go` and `internal/layout/line_grid_test.go` proving exact Y coordinates and box heights for all 9 properties.
  - Proof: `go test ./internal/layout -run 'TestRhythm|TestLineGrid|TestBlockStep|TestBoxSnap' -count=1 -p 1`

```go
// internal/layout/rhythm_layout.go
func roundBlockStep(height, step float64, mode string) float64 {
	if step <= 0 {
		return height
	}

	units := height / step
	switch mode {
	case "down":
		n := math.Floor(units + layoutEpsilon)
		if n < 1 && height > layoutEpsilon {
			n = 1
		}
		return n * step
	case "nearest":
		n := math.Round(units)
		if n < 1 && height > layoutEpsilon {
			n = 1
		}
		return n * step
	default: // "up"
		return math.Ceil(units-layoutEpsilon) * step
	}
}
```

---

## Phase 3: OwnFrame host / examples/blinkless-all tab and tests

### 3.1 Tab registration and demos
- [ ] Register `rhythmTab()` in `allTabs()` in `../ownframe/examples/blinkless-all/tabs.go`.
- [ ] Create `../ownframe/examples/blinkless-all/tab_rhythm.go` defining `Tab{ID: "rhythm", Title: "Rhythmic sizing and line grid", Props: ...}` covering all 9 properties via `Name` / `Covers` with plain `Note` and `Validate` strings.
- [ ] Create `../ownframe/examples/blinkless-all/rhythm_demo.go` with control-vs-sample HTML/CSS demos and numeric geometry readouts from `layout.Display`:
  - `demoBlockStepShorthand`: control box vs. `block-step: 24px padding-box center up`.
  - `demoBlockStepInsertAlignRound`: side-by-side cards comparing `margin-box` / `padding-box` / `content-box`, `start` / `center` / `end`, and `up` / `down` / `nearest`.
  - `demoLineHeightStep`: paragraph with a 20px inline span comparing plain line spacing vs. `line-height-step: 24px`.
  - `demoLineGridSnap`: ruled 24px background container with `line-grid: create`, showing `line-snap: baseline`, `line-snap: contain`, and `box-snap: block-start` / `center` / `baseline`.
- [ ] Create `../ownframe/examples/blinkless-all/rhythm_test.go` asserting that `rhythmTab()` covers all 9 properties and that laid-out display boxes satisfy the expected step multiples and grid-line alignments (`go test ./examples/blinkless-all -run 'TestRhythm' -count=1`).

```go
// ../ownframe/examples/blinkless-all/tab_rhythm.go
func rhythmTab() Tab {
	return Tab{ID: "rhythm", Title: "Rhythmic sizing and line grid", Props: []Prop{
		{Name: "block-step",
			Covers: []string{"block-step-size", "block-step-insert", "block-step-align", "block-step-round"},
			Note:   "Rounds a block's height to a multiple of the step size and places extra slack in the chosen box layer.",
			Demo:   demoBlockStep},
		{Name: "line-height-step",
			Note: "Rounds each line box height up to a multiple of the step length, centering glyphs in the added slack.",
			Demo: demoLineHeightStep},
		{Name: "line-grid",
			Covers: []string{"line-snap", "box-snap"},
			Note:   "Creates a baseline rhythm grid and snaps descendant line boxes and blocks onto its lines.",
			Demo:   demoLineGrid},
	}, Head: rhythmHead}
}
```

```html
<!-- Sample markup rendered by demoLineGrid -->
<div style="line-grid:create; line-height:24px; background:repeating-linear-gradient(to bottom, #e5e7eb 0 1px, transparent 1px 24px)">
  <h3 id="lg-head" style="font-size:20px; line-snap:baseline; margin:0">Snapped heading</h3>
  <div id="lg-box" style="height:30px; box-snap:block-start; background:#dbeafe">Box snapped to start</div>
  <p id="lg-body" style="line-snap:contain; margin:0">Body text contained on the 24px line grid.</p>
</div>
```

---

## Phase 4: Manual validation, screenshot validation, and catalog flip

- [ ] Capture headless PNG screenshot from OwnFrame: `go run ./examples/blinkless-all -tab rhythm -png rhythm.png` (run in `../ownframe`) and visually inspect `rhythm.png` for aligned baselines, step heights, and readable readouts.
- [ ] Launch interactive manual validation window: `go run ./examples/blinkless-all -tab rhythm` (run in `../ownframe`) and verify every row badge, picture, and readout matches its note.
- [ ] Flip all 9 properties in `testdata/css/catalog/properties.json` from `"status": "unsupported"` to `"status": "implemented"`, populating `handlers`, `tests`, and `values` accurately.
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

- `internal/layout/inline_baseline_source.go`: reused by `box-snap: baseline` / `last-baseline` to locate first and last text baselines inside a block.
- `internal/layout/style_inheritance.go`: `inheritExtraProps` is required for `line-height-step` and `line-snap` because `inheritableProps` is capped at 64 entries.
- `scripts/file-size-allowlist.txt`: new code must stay in dedicated files (`style_rhythm_props.go`, `rhythm_layout.go`, `line_grid.go`) to avoid growing `style_value_accept.go`, `inline.go`, or `layout.go`.
- OwnFrame `examples/blinkless-all` depends on the updated Blinkless module (local `replace` or tagged version) before running `rhythm_test.go` and PNG/window checks.
