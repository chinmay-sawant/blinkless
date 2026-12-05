# v0.1.14 - Draft layout, sizing, and values

> **Parent:** `plans/v0.1.14/README.md` - v0.1.14 unsupported CSS properties closure ledger
> **Status:** open (0 / 4 implemented)
> **Estimated effort:** 2-3 days (Blinkless cascade + flex/intrinsic/frame sizing + `layout.Box` export + OwnFrame `sizing` tab and transition hook)

---

## Overview

This checklist covers the 4 unsupported draft layout, sizing, and values properties in `testdata/css/catalog/properties.json`:
- Flexbox 2 (1): `flex-line-count`
- CSS Sizing 4 (2): `frame-sizing`, `min-intrinsic-sizing`
- CSS Values 5 (1): `interpolate-size`

All 4 properties are currently `status: "unsupported"` in `testdata/css/catalog/properties.json` with no cascade handler and no layout or host consumer.

## Executive Summary

1. **Cascade and storage (Phase 1):** Add a dedicated `internal/layout/style_draft_sizing_props.go` (do not grow `style_properties.go` at 1,942 lines or `style_value_accept.go` at 2,050 lines). Register `applyDraftSizingProps` in `styleGroups` (`internal/layout/style_cascade.go`) and inherit `interpolate-size` in `inheritExtraProps` (`internal/layout/style_inheritance.go`, since `inheritableProps` is at the 64-entry `uint64` mask cap).
2. **Layout and display-list export (Phase 2):**
   - Enforce `flex-line-count` inside `internal/layout/flex_lines.go` (keeping `flex.go` at its allowlisted 2,212-line count).
   - Apply `min-intrinsic-sizing` (`zero-if-scroll`, `zero-if-extrinsic`) in `internal/layout/flex_intrinsic.go` and a new `internal/layout/intrinsic_sizing.go` helper.
   - Apply `frame-sizing` to replaced/frame box sizing in `internal/layout/intrinsic_sizing.go` and export it for host-embedded frames.
   - Export `InterpolateSize` (`"numeric-only"` | `"allow-keywords"`) on `layout.Box` (`layout/layout.go`) alongside `Transitions` and `Animations`.
3. **OwnFrame host hook, tab, and tests (Phase 3):** Wire `box.InterpolateSize` into OwnFrame's transition/animation size interpolation helper so `allow-keywords` smoothly interpolates `height: 0` <-> `height: auto` (measured target) while `numeric-only` snaps discretely. Register a `sizing` tab in `../ownframe/examples/blinkless-all` (`tab_sizing.go`, `sizing_demo.go`, `sizing_test.go`, `tabs.go`).
4. **Validation and catalog flip (Phase 4):** Run headless PNG screenshot and manual window checks in OwnFrame, flip all 4 rows in `testdata/css/catalog/properties.json` to `implemented`, regenerate the matrix, and pass all repo gates.

## Property Inventory

| Property | Exact `upstream_syntax` | Inherited | Blinkless seam | OwnFrame demo / host seam |
| --- | --- | --- | --- | --- |
| `flex-line-count` | `<integer [1,∞]>` | No | `internal/layout/style_draft_sizing_props.go` + `internal/layout/flex_lines.go` | `tab_sizing.go` / `sizing_demo.go`: wrapped flex row capped at 2 lines vs. uncapped control |
| `frame-sizing` | `auto \| content-width \| content-height \| content-block-size \| content-inline-size` | No | `internal/layout/style_draft_sizing_props.go` + `internal/layout/intrinsic_sizing.go` + `layout.Box` export | `sizing_demo.go`: embedded frame box sized by `content-height` / `content-width` vs. `auto` |
| `min-intrinsic-sizing` | `legacy \| zero-if-scroll \|\| zero-if-extrinsic` | No | `internal/layout/style_draft_sizing_props.go` + `internal/layout/flex_intrinsic.go` / `intrinsic_sizing.go` | `sizing_demo.go`: scroll/extrinsic flex item shrinking to 0 vs. `legacy` min-content floor |
| `interpolate-size` | `numeric-only \| allow-keywords` | Yes | `internal/layout/style_draft_sizing_props.go` + `internal/layout/style_inheritance.go` + `layout/layout.go` (`Box.InterpolateSize`) | `sizing_demo.go` + OwnFrame transition size interpolator: `allow-keywords` smooth expansion vs. `numeric-only` snap |

---

## Phase 1: Blinkless CSS parsing, validation, and cascade

Keep all parsing and cascade logic in a dedicated `internal/layout/style_draft_sizing_props.go` file so `style_value_accept.go` (allowlisted at 2,050 lines) and `style_properties.go` (1,942 lines) stay within budget.

### 1.1 Style storage and defaults
- [ ] Add fields to `internal/layout/style_groups.go`:
  - `styleFlex.FlexLineCount int` (initial `0`, meaning uncapped / not set).
  - `styleGeometry.FrameSizing string` (initial `"auto"`).
  - `styleGeometry.MinIntrinsicSizing string` (initial `"legacy"`).
  - `styleMotion.InterpolateSize string` (initial `"numeric-only"`).
- [ ] Verify `ResolvedStyle` size tests remain green (`go test ./internal/layout -run 'TestStyle' -count=1 -p 1`).

### 1.2 Acceptance gate, applier, and inheritance
- [ ] Create `internal/layout/style_draft_sizing_props.go` with `draftSizingDeclarationValueAccepted(prop, value string) (bool, bool)` and wire a single call from `internal/layout/style_value_accept.go`:
  - `flex-line-count`: strict positive integer `>= 1` (reject `0`, negatives, floats, keywords).
  - `frame-sizing`: exact match on `auto | content-width | content-height | content-block-size | content-inline-size`.
  - `min-intrinsic-sizing`: either `legacy`, or 1-2 unique tokens from `{zero-if-scroll, zero-if-extrinsic}` (canonicalize order to `"zero-if-scroll zero-if-extrinsic"` when both appear; reject duplicates or mixing `legacy` with `zero-if-*`).
  - `interpolate-size`: exact match on `numeric-only | allow-keywords`.
- [ ] Implement `applyDraftSizingProps` in `internal/layout/style_draft_sizing_props.go` and register it in `styleGroups` (`internal/layout/style_cascade.go`).
- [ ] Copy `InterpolateSize` from parent in `inheritExtraProps` (`internal/layout/style_inheritance.go`) when `interpolate-size` is not declared on the child. Keep `flex-line-count`, `frame-sizing`, and `min-intrinsic-sizing` non-inherited.
- [ ] Add unit tests in `internal/layout/style_draft_sizing_props_test.go` covering grammar acceptance, invalid fallback, canonicalization of `zero-if-scroll zero-if-extrinsic`, and `interpolate-size` inheritance (`go test ./internal/layout -run 'TestDraftSizingStyle' -count=1 -p 1`).

```go
// internal/layout/style_draft_sizing_props.go
func parseMinIntrinsicSizing(value string) (string, bool) {
	fields := strings.Fields(normalizeCSSValue(value))
	if len(fields) == 0 || len(fields) > 2 {
		return "", false
	}

	if len(fields) == 1 && fields[0] == "legacy" {
		return "legacy", true
	}

	var hasScroll, hasExtrinsic bool
	for _, tok := range fields {
		switch tok {
		case "zero-if-scroll":
			if hasScroll {
				return "", false
			}
			hasScroll = true
		case "zero-if-extrinsic":
			if hasExtrinsic {
				return "", false
			}
			hasExtrinsic = true
		default:
			return "", false
		}
	}

	switch {
	case hasScroll && hasExtrinsic:
		return "zero-if-scroll zero-if-extrinsic", true
	case hasScroll:
		return "zero-if-scroll", true
	default:
		return "zero-if-extrinsic", true
	}
}
```

---

## Phase 2: Blinkless layout / paint / display-list behavior

Keep `internal/layout/flex.go` at or below its allowlisted 2,212 lines by placing flex-line capping in `internal/layout/flex_lines.go` and sizing helpers in `internal/layout/intrinsic_sizing.go`.

### 2.1 Flex line count (`flex-line-count`)
- [ ] Thread `maxLines := containerStyle.flex().FlexLineCount` into `flexWrapLines` and `flexWrapPlaceItem` in `internal/layout/flex_lines.go`.
- [ ] When `maxLines > 0` and `len(*lines)+1 >= maxLines`, suppress line breaks in `flexWrapPlaceItem` (both overflow breaks and `wrap-before`/`wrap-after` breaks) so all remaining flex items stay on the final allowed line and flex-shrink / overflow according to normal single-line resolution.
- [ ] Verify column-direction wrapping in `internal/layout/flex_columns.go` respects the same `FlexLineCount` cap.

### 2.2 Minimum intrinsic sizing (`min-intrinsic-sizing`)
- [ ] Create `internal/layout/intrinsic_sizing.go` with `compressesMinIntrinsicSize(st *ResolvedStyle, axis string) bool`:
  - Returns `false` when `MinIntrinsicSizing == ""` or `"legacy"`.
  - When `zero-if-scroll` is active and the element is a scroll container on that axis (`overflow-x`/`overflow-y` is `auto`, `scroll`, or `hidden`), returns `true`.
  - When `zero-if-extrinsic` is active and the element has a definite extrinsic size on that axis (`Width >= 0` / `WidthPercent >= 0` or `Height >= 0` / `HeightPercent >= 0`), returns `true`.
- [ ] Apply `compressesMinIntrinsicSize` in `internal/layout/flex_intrinsic.go` (automatic minimum size of flex items) and block intrinsic min-content width calculation so compressed items contribute `0` minimum intrinsic size instead of forcing overflow.

### 2.3 Frame sizing (`frame-sizing`)
- [ ] In `internal/layout/intrinsic_sizing.go`, implement `resolveFrameSizing(node *html.Node, st *ResolvedStyle, intrinsicW, intrinsicH, defaultW, defaultH float64) (float64, float64)`:
  - Map logical keywords (`content-inline-size`, `content-block-size`) to physical width/height using `st.positioning().WritingMode`.
  - For replaced frame elements (`iframe`, `object`, `embed`) with `auto` width/height, adopt the intrinsic content dimension on the selected axis instead of falling back to the 300x150 default replaced size.
- [ ] Export `FrameSizing` on `layout.Box` (or `Box.Declared["frame-sizing"]` if host-only override is needed) so a host embedding nested documents can read the requested sizing mode.

### 2.4 Interpolate size export (`interpolate-size`)
- [ ] Add `InterpolateSize string` to `ilayout.Box` and public `layout.Box` (`layout/layout.go`), copying `st.motion().InterpolateSize` during box export (default `"numeric-only"`).
- [ ] Add focused layout and public API tests in `internal/layout/draft_sizing_layout_test.go` and `layout/interpolate_size_test.go`:
  - Proof: `go test ./internal/layout -run 'TestFlexLineCount|TestMinIntrinsicSizing|TestFrameSizing|TestInterpolateSize' -count=1 -p 1`
  - Proof: `go test ./layout -run 'TestInterpolateSize' -count=1 -p 1`

```go
// internal/layout/flex_lines.go (excerpt inside flexWrapPlaceItem)
atLineCap := maxLines > 0 && len(*lines)+1 >= maxLines
if !atLineCap && len(line) > 0 && e.flexWrapBreakBefore(item) {
	*lines = append(*lines, finalizeFlexLine(line, reverse))
	line = nil
}
// ... fit trial ...
if !atLineCap && len(line) > 0 && !e.flexLineFitsInto(trial[:n+1], contentW, colGap, widthScratch[:n+1], frozenScratch[:n+1]) {
	*lines = append(*lines, finalizeFlexLine(line, reverse))
	line = nil
}
```

---

## Phase 3: OwnFrame host / examples/blinkless-all tab and tests

### 3.1 OwnFrame transition sizing hook for `interpolate-size`
- [ ] Add a size-keyword interpolation helper in `../ownframe/examples/blinkless-all/sizing_host.go` (and/or `../ownframe/internal/frame/` if shared by compositor animations) that inspects `box.InterpolateSize`:
  - When `box.InterpolateSize == "allow-keywords"`, interpolate smoothly from `0px` (or numeric start) to the laid-out `auto` height/width across `t in [0, 1]`.
  - When `box.InterpolateSize == "numeric-only"` (or empty), snap discretely at `t >= 0.5` instead of interpolating intermediate pixel sizes.

### 3.2 Tab registration, demos, and tests
- [ ] Register `sizingTab()` in `allTabs()` in `../ownframe/examples/blinkless-all/tabs.go`.
- [ ] Create `../ownframe/examples/blinkless-all/tab_sizing.go` defining `Tab{ID: "sizing", Title: "Draft layout, sizing, and values", Props: ...}` covering all 4 properties.
- [ ] Create `../ownframe/examples/blinkless-all/sizing_demo.go` with control-vs-sample boxes and numeric readouts:
  - `demoFlexLineCount`: 6 flex items in a 220px container comparing `flex-wrap: wrap` (3 lines) vs. `flex-wrap: wrap; flex-line-count: 2` (2 lines).
  - `demoFrameSizing`: frame placeholder comparing `frame-sizing: auto` (300x150 default) vs. `frame-sizing: content-height` / `content-width`.
  - `demoMinIntrinsicSizing`: narrow flex container with a long unbreakable word inside an `overflow: auto` item comparing `legacy` (overflows) vs. `zero-if-scroll` (compresses to fit).
  - `demoInterpolateSize`: sampled `t=0.0, 0.5, 1.0` progression cards comparing `interpolate-size: numeric-only` (discrete jump) vs. `interpolate-size: allow-keywords` (mid-height interpolation).
- [ ] Create `../ownframe/examples/blinkless-all/sizing_test.go` asserting all 4 properties are covered, flex line counts match, compressed min-intrinsic items fit inside the container, and `interpolate-size: allow-keywords` produces an intermediate `t=0.5` height (`go test ./examples/blinkless-all -run 'TestSizing' -count=1`).

```go
// ../ownframe/examples/blinkless-all/tab_sizing.go
func sizingTab() Tab {
	return Tab{ID: "sizing", Title: "Draft layout, sizing, and values", Props: []Prop{
		{Name: "flex-line-count",
			Note: "Caps the number of wrapped flex lines; remaining items stay on the last line.",
			Demo: demoFlexLineCount},
		{Name: "frame-sizing",
			Note: "Sizes a replaced frame axis from its content size instead of the default 300x150 fallback.",
			Demo: demoFrameSizing},
		{Name: "min-intrinsic-sizing",
			Note: "Compresses automatic minimum intrinsic size to 0 on scroll containers or extrinsically sized boxes.",
			Demo: demoMinIntrinsicSizing},
		{Name: "interpolate-size",
			Note: "Allows the host transition sampler to interpolate between lengths and intrinsic keywords like auto.",
			Demo: demoInterpolateSize},
	}, Head: sizingHead}
}
```

```html
<!-- Sample markup rendered by demoFlexLineCount -->
<div id="flc-ctrl" style="display:flex; flex-wrap:wrap; width:210px; gap:6px">
  <div style="width:90px; height:24px; background:#93c5fd">1</div>
  <div style="width:90px; height:24px; background:#93c5fd">2</div>
  <div style="width:90px; height:24px; background:#93c5fd">3</div>
  <div style="width:90px; height:24px; background:#93c5fd">4</div>
  <div style="width:90px; height:24px; background:#93c5fd">5</div>
</div>
<div id="flc-cap" style="display:flex; flex-wrap:wrap; flex-line-count:2; width:210px; gap:6px">
  <!-- Same 5 items capped to 2 flex lines -->
</div>
```

---

## Phase 4: Manual validation, screenshot validation, and catalog flip

- [ ] Capture headless PNG screenshot from OwnFrame: `go run ./examples/blinkless-all -tab sizing -png sizing.png` (run in `../ownframe`) and visually inspect `sizing.png`.
- [ ] Launch interactive manual validation window: `go run ./examples/blinkless-all -tab sizing` (run in `../ownframe`) and verify every row badge, picture, and readout matches its note.
- [ ] Flip all 4 properties in `testdata/css/catalog/properties.json` from `"status": "unsupported"` to `"status": "implemented"`, populating `handlers`, `tests`, and `values` accurately.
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

- `internal/layout/flex_lines.go`: owns flex line formation so `flex-line-count` does not grow allowlisted `internal/layout/flex.go` (2,212 lines).
- `internal/layout/style_inheritance.go`: `inheritExtraProps` handles `interpolate-size` inheritance because `inheritableProps` is at the 64-entry `uint64` mask cap.
- `layout/layout.go`: public `Box.InterpolateSize` field must be exported before OwnFrame's transition size hook can read it.
- `scripts/file-size-allowlist.txt`: keep new code in dedicated files (`style_draft_sizing_props.go`, `intrinsic_sizing.go`) rather than growing `style_value_accept.go` or `flex.go`.
