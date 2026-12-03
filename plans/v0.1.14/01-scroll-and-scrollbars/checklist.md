# v0.1.14 - Scroll, scroll snap, overscroll, and scrollbars

> **Parent:** `plans/v0.1.14/README.md` - v0.1.14 unsupported CSS properties rollout (Group 1)
> **Status:** open (0 / 34 implemented)
> **Estimated effort:** 2-3 days (Blinkless parser/export + OwnFrame host/tab + validation)

---

## Overview

Blinkless is a pure-Go HTML and CSS layout engine that emits a static `layout.DisplayList`. It does not run a live scroll loop or paint native OS scrollbars; instead, interactive hosts like OwnFrame read cascaded scroll metadata off `layout.Box.Declared` (and layout geometry where applicable) to drive scrolling, scroll snapping, overscroll chaining, and scrollbar chrome.

Physical `scroll-margin` and its four physical longhands (`scroll-margin-top`, `scroll-margin-right`, `scroll-margin-bottom`, `scroll-margin-left`) already live in `internal/layout/scroll.go`. This checklist covers the remaining 34 unsupported scroll, scroll snap, overscroll, and scrollbar properties from `testdata/css/catalog/properties.json`:

1. Anchor and scroll control: `overflow-anchor`, `scroll-axis-lock`, `scroll-behavior`, `scroll-initial-target`, `scroll-marker-group`, `scroll-target-group` (6).
2. Overscroll chaining: `overscroll-behavior`, `overscroll-behavior-block`, `overscroll-behavior-inline`, `overscroll-behavior-x`, `overscroll-behavior-y` (5).
3. Logical scroll margins: `scroll-margin-block`, `scroll-margin-block-end`, `scroll-margin-block-start`, `scroll-margin-inline`, `scroll-margin-inline-end`, `scroll-margin-inline-start` (6).
4. Scroll padding (shorthand, physical, and logical): `scroll-padding`, `scroll-padding-top`, `scroll-padding-right`, `scroll-padding-bottom`, `scroll-padding-left`, `scroll-padding-block`, `scroll-padding-block-start`, `scroll-padding-block-end`, `scroll-padding-inline`, `scroll-padding-inline-start`, `scroll-padding-inline-end` (11).
5. Scroll snap: `scroll-snap-align`, `scroll-snap-stop`, `scroll-snap-type` (3).
6. Scrollbar styling and gutter: `scrollbar-color`, `scrollbar-gutter`, `scrollbar-width` (3).

File-size guardrail: `scripts/file-size-allowlist.txt` caps `internal/layout/layout.go` (2783 lines) and `internal/layout/style_value_accept.go` (2050 lines) among eight tracked files. All new parsing and normalization code goes into dedicated cohesive files (`internal/layout/declared_scroll.go`, `internal/layout/scroll_logical.go`, `internal/layout/scrollbar_gutter.go`) with only minimal dispatch wiring in `internal/layout/declared_fields.go` and `internal/layout/declared_style.go`.

## Executive Summary

- **Phase 1 (Blinkless parse and cascade):** Add a new `declaredGroupScroll` group to `internal/layout/declared_fields.go` and `internal/layout/declared_style.go`, implement grammar validation and normalization for all 34 properties in `internal/layout/declared_scroll.go`, mark `scrollbar-color` as inherited by default, and cover every grammar rule and rejection case with unit tests.
- **Phase 2 (Blinkless export and layout hooks):** Verify `layout.Box.Declared` exports all 34 normalized values through `internal/layout/placed.go:361-363` and `layout/layout.go:312`; map logical `scroll-margin-block*`/`inline*` onto `ContainmentStyle` in `internal/layout/scroll_logical.go` so `scrollMarginsOf` and `scroll_runtime.go` honor them; and reserve inline gutter space for `scrollbar-gutter: stable` (and `both-edges`) in `internal/layout/scrollbar_gutter.go`.
- **Phase 3 (OwnFrame host and `examples/blinkless-all` tab):** Build host-side scroll, snap, overscroll, and scrollbar logic in `../ownframe/examples/blinkless-all/scroll_host.go`, register the `scroll` tab in `../ownframe/examples/blinkless-all/tab_scroll.go` and `tabs.go`, author visual demos and readouts in `scroll_demo.go`, and test all 34 properties in `scroll_test.go` (plus shared hooks in `../ownframe/examples/blinkless-scroll/host.go` where applicable).
- **Phase 4 (Validation and catalog flip):** Capture headless PNGs and scripted `-demo` frames, inspect the live interactive window, flip all 34 entries in `testdata/css/catalog/properties.json` to `implemented`, regenerate the compatibility matrix, and pass all Blinkless verification gates.

---

## Property Inventory

| # | Property | Exact `upstream_syntax` (`properties.json`) | Blinkless Seam | OwnFrame Host Seam |
|---|----------|---------------------------------------------|----------------|--------------------|
| 1 | `overflow-anchor` | `auto \| none` | `declared_scroll.go` -> `Box.Declared["overflow-anchor"]` | `scroll_host.go`: keep or skip scroll-anchor adjustment on DOM/layout shift |
| 2 | `overscroll-behavior` | `[ contain \| none \| auto \| chain ]{1,2}` | `declared_scroll.go` -> `Box.Declared["overscroll-behavior"]` | `scroll_host.go`: resolve X/Y chaining and bounce policy |
| 3 | `overscroll-behavior-block` | `contain \| none \| auto \| chain` | `declared_scroll.go` -> `Box.Declared["overscroll-behavior-block"]` | `scroll_host.go`: block-axis overscroll override |
| 4 | `overscroll-behavior-inline` | `contain \| none \| auto \| chain` | `declared_scroll.go` -> `Box.Declared["overscroll-behavior-inline"]` | `scroll_host.go`: inline-axis overscroll override |
| 5 | `overscroll-behavior-x` | `contain \| none \| auto \| chain` | `declared_scroll.go` -> `Box.Declared["overscroll-behavior-x"]` | `scroll_host.go`: horizontal scroll chaining clamp |
| 6 | `overscroll-behavior-y` | `contain \| none \| auto \| chain` | `declared_scroll.go` -> `Box.Declared["overscroll-behavior-y"]` | `scroll_host.go`: vertical scroll chaining clamp |
| 7 | `scroll-axis-lock` | `auto \| none` | `declared_scroll.go` -> `Box.Declared["scroll-axis-lock"]` | `scroll_host.go`: lock diagonal wheel/drag delta to dominant axis |
| 8 | `scroll-behavior` | `auto \| smooth` | `declared_scroll.go` -> `Box.Declared["scroll-behavior"]` | `scroll_host.go`: instant jump (`auto`) vs eased interpolation (`smooth`) |
| 9 | `scroll-initial-target` | `none \| nearest` | `declared_scroll.go` -> `Box.Declared["scroll-initial-target"]` | `scroll_host.go`: pick initial scroll offset for first `nearest` descendant |
| 10 | `scroll-marker-group` | `none \| [ [ before \| after ] \|\| [ links \| tabs ] ]` | `declared_scroll.go` -> `Box.Declared["scroll-marker-group"]` | `scroll_host.go`: place marker strip before/after scroller in link/tab mode |
| 11 | `scroll-target-group` | `none \| auto` | `declared_scroll.go` -> `Box.Declared["scroll-target-group"]` | `scroll_host.go`: track active scroll-target marker link for current offset |
| 12 | `scroll-margin-block` | `<length>{1,2}` | `declared_scroll.go` + `scroll_logical.go` -> `Box.Declared` & `ContainmentStyle` | `scroll_host.go`: expand target snap area on block start/end |
| 13 | `scroll-margin-block-end` | `<length>` | `declared_scroll.go` + `scroll_logical.go` -> `Box.Declared` & `ContainmentStyle` | `scroll_host.go`: expand target snap area on block end |
| 14 | `scroll-margin-block-start` | `<length>` | `declared_scroll.go` + `scroll_logical.go` -> `Box.Declared` & `ContainmentStyle` | `scroll_host.go`: expand target snap area on block start |
| 15 | `scroll-margin-inline` | `<length>{1,2}` | `declared_scroll.go` + `scroll_logical.go` -> `Box.Declared` & `ContainmentStyle` | `scroll_host.go`: expand target snap area on inline start/end |
| 16 | `scroll-margin-inline-end` | `<length>` | `declared_scroll.go` + `scroll_logical.go` -> `Box.Declared` & `ContainmentStyle` | `scroll_host.go`: expand target snap area on inline end |
| 17 | `scroll-margin-inline-start` | `<length>` | `declared_scroll.go` + `scroll_logical.go` -> `Box.Declared` & `ContainmentStyle` | `scroll_host.go`: expand target snap area on inline start |
| 18 | `scroll-padding` | `[ auto \| <length-percentage [0,∞]> ]{1,4}` | `declared_scroll.go` -> `Box.Declared["scroll-padding"]` | `scroll_host.go`: inset scroller snapport on all four sides |
| 19 | `scroll-padding-block` | `[ auto \| <length-percentage [0,∞]> ]{1,2}` | `declared_scroll.go` -> `Box.Declared["scroll-padding-block"]` | `scroll_host.go`: inset scroller snapport on block start/end |
| 20 | `scroll-padding-block-end` | `auto \| <length-percentage [0,∞]>` | `declared_scroll.go` -> `Box.Declared["scroll-padding-block-end"]` | `scroll_host.go`: inset scroller snapport on block end |
| 21 | `scroll-padding-block-start` | `auto \| <length-percentage [0,∞]>` | `declared_scroll.go` -> `Box.Declared["scroll-padding-block-start"]` | `scroll_host.go`: inset scroller snapport on block start |
| 22 | `scroll-padding-bottom` | `auto \| <length-percentage [0,∞]>` | `declared_scroll.go` -> `Box.Declared["scroll-padding-bottom"]` | `scroll_host.go`: inset scroller snapport bottom edge |
| 23 | `scroll-padding-inline` | `[ auto \| <length-percentage [0,∞]> ]{1,2}` | `declared_scroll.go` -> `Box.Declared["scroll-padding-inline"]` | `scroll_host.go`: inset scroller snapport on inline start/end |
| 24 | `scroll-padding-inline-end` | `auto \| <length-percentage [0,∞]>` | `declared_scroll.go` -> `Box.Declared["scroll-padding-inline-end"]` | `scroll_host.go`: inset scroller snapport on inline end |
| 25 | `scroll-padding-inline-start` | `auto \| <length-percentage [0,∞]>` | `declared_scroll.go` -> `Box.Declared["scroll-padding-inline-start"]` | `scroll_host.go`: inset scroller snapport on inline start |
| 26 | `scroll-padding-left` | `auto \| <length-percentage [0,∞]>` | `declared_scroll.go` -> `Box.Declared["scroll-padding-left"]` | `scroll_host.go`: inset scroller snapport left edge |
| 27 | `scroll-padding-right` | `auto \| <length-percentage [0,∞]>` | `declared_scroll.go` -> `Box.Declared["scroll-padding-right"]` | `scroll_host.go`: inset scroller snapport right edge |
| 28 | `scroll-padding-top` | `auto \| <length-percentage [0,∞]>` | `declared_scroll.go` -> `Box.Declared["scroll-padding-top"]` | `scroll_host.go`: inset scroller snapport top edge |
| 29 | `scroll-snap-align` | `[ none \| start \| end \| center ]{1,2}` | `declared_scroll.go` -> `Box.Declared["scroll-snap-align"]` | `scroll_host.go`: align target start/center/end to snapport |
| 30 | `scroll-snap-stop` | `normal \| always` | `declared_scroll.go` -> `Box.Declared["scroll-snap-stop"]` | `scroll_host.go`: prevent fling from skipping `always` snap points |
| 31 | `scroll-snap-type` | `none \| [ x \| y \| block \| inline \| both \| pair ] [ mandatory \| proximity ]?` | `declared_scroll.go` -> `Box.Declared["scroll-snap-type"]` | `scroll_host.go`: enable snap axis and mandatory/proximity threshold |
| 32 | `scrollbar-color` | `auto \| <color>{2}` | `declared_scroll.go` (inherited) -> `Box.Declared["scrollbar-color"]` | `scroll_host.go`: tint scrollbar thumb and track rectangles |
| 33 | `scrollbar-gutter` | `auto \| stable && both-edges?` | `declared_scroll.go` + `scrollbar_gutter.go` -> `Box.Declared` & inline inset | `scroll_host.go`: paint reserved gutter track on one or both edges |
| 34 | `scrollbar-width` | `auto \| thin \| none` | `declared_scroll.go` -> `Box.Declared["scrollbar-width"]` | `scroll_host.go`: size painted scrollbar track (12px / 6px / hidden) |

---

## Phase 1: Blinkless CSS parsing, normalization, and cascade

### 1.1 Register the `scroll` declared-property group

- [ ] Add `declaredGroupScroll = "scroll"`, the 34 `declProp...` constants, and the 34 fields on `declaredStyle` in `internal/layout/declared_fields.go`. Bump `declaredPropCount` from `61` to `95`, add `declaredScrollNames()`, and append it inside `buildDeclaredPropNames()`.
- [ ] Add `declPropScrollbarColor` to `cachedDeclaredInheritedNames` and `declaredInheritsByDefault` in `internal/layout/declared_fields.go` (CSS Scrollbars 1: `scrollbar-color` inherits; the other 33 properties do not).
- [ ] Wire `declaredGroupOf` and `declaredField` in `internal/layout/declared_fields.go` to `declaredScrollField` (split into small helpers like `declaredScrollField1`/`2`/`3` to match `declaredNavField`).
- [ ] Wire `case declaredGroupScroll: return normalizeScrollDeclared(prop, value)` inside `normalizeDeclared` in `internal/layout/declared_style.go`. Because `familyDeclarationValueAccepted` (`internal/layout/timeline_style.go:143`), `applyDeclaredProps` (`internal/layout/timeline_style.go:500`), and `inheritDeclaredProps` (`internal/layout/image_rendering.go:53`) already route through `declared_style.go`, no changes to `internal/layout/style_cascade.go` or `internal/layout/style_value_accept.go` are needed.

```go
// internal/layout/declared_fields.go
const declaredGroupScroll = "scroll"

const (
	declPropOverflowAnchor         = "overflow-anchor"
	declPropOverscrollBehavior     = "overscroll-behavior"
	declPropOverscrollBehaviorX    = "overscroll-behavior-x"
	declPropOverscrollBehaviorY    = "overscroll-behavior-y"
	declPropScrollBehavior         = "scroll-behavior"
	declPropScrollSnapType         = "scroll-snap-type"
	declPropScrollbarColor         = "scrollbar-color"
	declPropScrollbarGutter        = "scrollbar-gutter"
	declPropScrollbarWidth         = "scrollbar-width"
	// ... remaining 25 scroll-* and overscroll-* constants
)
```

### 1.2 Single-keyword and control properties (11 properties)

- [ ] Create `internal/layout/declared_scroll.go` with `scrollKeywordSets = sync.OnceValue(buildScrollKeywordSets)` and `normalizeScrollDeclared(prop, value string) (string, bool)`.
- [ ] Implement fixed-keyword validation for `overflow-anchor`, `overscroll-behavior-block`, `overscroll-behavior-inline`, `overscroll-behavior-x`, `overscroll-behavior-y`, `scroll-axis-lock`, `scroll-behavior`, `scroll-initial-target`, `scroll-target-group`, `scroll-snap-stop`, and `scrollbar-width`.
- [ ] Implement `overscroll-behavior` shorthand (`[ contain | none | auto | chain ]{1,2}`): accept 1 or 2 valid keywords, lowercase and join with a single space, reject 0 or 3+ tokens or unknown keywords.
- [ ] Implement `scroll-marker-group` (`none | [ [ before | after ] || [ links | tabs ] ]`): accept `none`, or 1-2 tokens with at most one position (`before`/`after`) and at most one mode (`links`/`tabs`), rejecting duplicates like `before after` or `none links`.

```go
// internal/layout/declared_scroll.go
var scrollKeywordSets = sync.OnceValue(buildScrollKeywordSets)

func buildScrollKeywordSets() map[string][]string {
	overscroll := []string{"contain", "none", "auto", "chain"}
	return map[string][]string{
		declPropOverflowAnchor:           {"auto", "none"},
		declPropOverscrollBehaviorBlock:  overscroll,
		declPropOverscrollBehaviorInline: overscroll,
		declPropOverscrollBehaviorX:      overscroll,
		declPropOverscrollBehaviorY:      overscroll,
		declPropScrollAxisLock:           {"auto", "none"},
		declPropScrollBehavior:           {"auto", "smooth"},
		declPropScrollInitialTarget:      {"none", "nearest"},
		declPropScrollTargetGroup:        {"none", "auto"},
		declPropScrollSnapStop:           {"normal", "always"},
		declPropScrollbarWidth:           {"auto", "thin", "none"},
	}
}
```

### 1.3 Logical scroll-margin and scroll-padding properties (17 properties)

- [ ] Implement `normalizeScrollMarginLogical(text string, maxTokens int) (string, bool)` in `internal/layout/declared_scroll.go` for `scroll-margin-block`, `scroll-margin-block-start`, `scroll-margin-block-end`, `scroll-margin-inline`, `scroll-margin-inline-start`, and `scroll-margin-inline-end` (`<length>` for single-edge longhands, `<length>{1,2}` for `block`/`inline` shorthands; accept signed lengths and `0`, reject unitless non-zero numbers and percentages).
- [ ] Implement `normalizeScrollPadding(text string, maxTokens int) (string, bool)` in `internal/layout/declared_scroll.go` for `scroll-padding` (1-4 tokens), `scroll-padding-block` / `scroll-padding-inline` (1-2 tokens), and the 8 single-edge longhands (`top`, `right`, `bottom`, `left`, `block-start`, `block-end`, `inline-start`, `inline-end`, 1 token): accept `auto` or non-negative `<length-percentage [0,∞]>` (reject negative lengths like `-4px` or negative percentages like `-10%`).

```go
// internal/layout/declared_scroll.go
func normalizeScrollPadding(text string, maxTokens int) (string, bool) {
	tokens := strings.Fields(strings.ToLower(text))
	if len(tokens) == 0 || len(tokens) > maxTokens {
		return "", false
	}
	for _, tok := range tokens {
		if tok == "auto" {
			continue
		}
		if !isNonNegativeLengthOrPercent(tok) {
			return "", false
		}
	}
	return strings.Join(tokens, " "), true
}
```

### 1.4 Scroll snap and scrollbar styling properties (6 properties)

- [ ] Implement `normalizeScrollSnapAlign(text string) (string, bool)` in `internal/layout/declared_scroll.go` for `scroll-snap-align` (`[ none | start | end | center ]{1,2}`).
- [ ] Implement `normalizeScrollSnapType(text string) (string, bool)` in `internal/layout/declared_scroll.go` for `scroll-snap-type` (`none | [ x | y | block | inline | both | pair ] [ mandatory | proximity ]?`): reject `none mandatory`, `mandatory` alone, or unknown axes.
- [ ] Implement `normalizeScrollbarColor(text string) (string, bool)` in `internal/layout/declared_scroll.go` for `scrollbar-color` (`auto | <color>{2}`): split functional color tokens (`rgb(...)`, `hsl(...)`, `oklch(...)`, hex, named colors) without breaking on spaces inside parens, validate both tokens via the existing CSS color parser, and reject 1-color or 3-color values.
- [ ] Implement `normalizeScrollbarGutter(text string) (string, bool)` in `internal/layout/declared_scroll.go` for `scrollbar-gutter` (`auto | stable && both-edges?`): accept `auto`, `stable`, `stable both-edges`, and `both-edges stable` (canonicalize to `stable both-edges`); reject `both-edges` alone or `auto both-edges`.

### 1.5 Phase 1 unit tests

- [ ] Create `internal/layout/declared_scroll_test.go` testing all 34 properties for: valid inputs, case/whitespace normalization, invalid syntax rejection, CSS-wide keywords (`inherit`, `initial`, `unset`), `var(...)` passthrough at parse time, and default inheritance of `scrollbar-color` vs non-inheritance of the other 33 properties.
- [ ] Proof command: `go test ./internal/layout -run 'TestDeclaredScroll' -count=1 -p 1` exits 0.

---

## Phase 2: Blinkless display-list export and layout hooks

### 2.1 Public `layout.Box.Declared` export verification

- [ ] Verify that `internal/layout/placed.go:361-363` (`item.Declared = declaredValues(sty)`) and `layout/layout.go:312` (`dst.Declared = item.Declared`) automatically carry all 34 scroll properties onto `layout.Box.Declared` with nil map when none are set.
- [ ] Create `layout/declared_scroll_test.go` (mirroring `layout/declared_nav_test.go`) asserting every one of the 34 properties round-trips through `html.Parse` -> `css.Apply` -> `layout.DisplayList` onto `box.Declared[prop]`, and that invalid declarations are dropped while `scrollbar-color` inherits to child boxes.
- [ ] Proof command: `go test ./layout -run 'TestDeclaredScroll' -count=1 -p 1` exits 0.

### 2.2 Logical `scroll-margin-block*` / `scroll-margin-inline*` bridge to `scroll.go`

- [ ] Add `internal/layout/scroll_logical.go` to map `scroll-margin-block`, `scroll-margin-block-start`, `scroll-margin-block-end`, `scroll-margin-inline`, `scroll-margin-inline-start`, and `scroll-margin-inline-end` onto `style.editContainment().ScrollMarginTop/Right/Bottom/Left` according to the element's `WritingMode` and `Direction` (matching `margin-block` / `overflow-clip-margin-block`), while keeping the declared text in `style.Declared` for host readouts.
- [ ] Call the logical bridge from `applyScrollProps` in `internal/layout/scroll.go` (or after logical resolution) so `scrollMarginsOf` and `internal/layout/scroll_runtime.go` observe logical scroll margins in both `horizontal-tb` and `vertical-rl` writing modes.
- [ ] Add regression tests in `internal/layout/scroll_logical_test.go` proving `scroll-margin-block-start` and `scroll-margin-inline-start` shift the visible clip rect in `scroll_runtime.go` for `horizontal-tb` (`ltr` and `rtl`) and `vertical-rl`.
- [ ] Proof command: `go test ./internal/layout -run 'TestScrollMarginLogical' -count=1 -p 1` exits 0.

### 2.3 `scrollbar-gutter` layout reservation hook

- [ ] Add `internal/layout/scrollbar_gutter.go` with a pure helper `scrollbarGutterInset(style *ResolvedStyle) (leftPt, rightPt float64)` that reserves inline gutter space when `scrollbar-gutter` is `stable` (inline-end edge) or `stable both-edges` (both inline edges) on a box whose `overflow-y` is `auto` or `scroll` (and `0` when `scrollbar-width: none`; `thin` uses a narrower gutter than `auto`).
- [ ] Wire `scrollbarGutterInset` into the scroll-container inner content width calculation with minimal 1-2 line dispatch so `internal/layout/layout.go` does not grow past its allowlist count in `scripts/file-size-allowlist.txt`.
- [ ] Add a focused test in `internal/layout/scrollbar_gutter_test.go` proving `scrollbar-gutter: stable` and `scrollbar-gutter: stable both-edges` reduce available child inline width symmetrically without shifting non-scrollable boxes (`overflow: visible`).
- [ ] Proof command: `go test ./internal/layout -run 'TestScrollbarGutter' -count=1 -p 1` exits 0.

```go
// internal/layout/scrollbar_gutter.go
const (
	scrollbarGutterAutoPt = 11.25 // 15px at 96dpi
	scrollbarGutterThinPt = 6.0   // 8px at 96dpi
)

func scrollbarGutterInset(style *ResolvedStyle) (leftPt, rightPt float64) {
	if style == nil || style.Declared == nil {
		return 0, 0
	}
	gutter := style.Declared.ScrollbarGutter
	if gutter != "stable" && gutter != "stable both-edges" {
		return 0, 0
	}
	width := scrollbarGutterAutoPt
	switch style.Declared.ScrollbarWidth {
	case "none":
		return 0, 0
	case "thin":
		width = scrollbarGutterThinPt
	}
	if gutter == "stable both-edges" {
		return width, width
	}
	if style.Direction == "rtl" {
		return width, 0
	}
	return 0, width
}
```

---

## Phase 3: OwnFrame host behavior and `examples/blinkless-all` tab

### 3.1 Host scroll model in `../ownframe/examples/blinkless-all/scroll_host.go`

- [ ] Create `../ownframe/examples/blinkless-all/scroll_host.go` reading `layout.Box.Declared` from a `layout.Display` into a typed `scrollConfig` struct per box:
  - Scrollbar chrome: `scrollbar-width` (`auto`/`thin`/`none`), `scrollbar-color` (thumb/track pair), `scrollbar-gutter` (`auto`/`stable`/`stable both-edges`).
  - Snapport and snap targets: `scroll-snap-type`, `scroll-snap-align`, `scroll-snap-stop`, `scroll-padding` + all 10 physical/logical longhands, and `scroll-margin-block*`/`inline*` logical offsets.
  - Overscroll and scroll control: `overscroll-behavior` + 4 axis/logical longhands (clamping parent scroll chaining on `contain`/`none`), `scroll-behavior` (`auto` vs `smooth` easing step), `scroll-axis-lock` (dominant-axis lock), `overflow-anchor` (anchor box delta compensation), `scroll-initial-target` (initial scroll offset selection), `scroll-marker-group` (`before`/`after` + `links`/`tabs`), and `scroll-target-group` (active marker lookup for current offset).

```go
// ../ownframe/examples/blinkless-all/scroll_host.go
type scrollSnapResult struct {
	TargetID string
	OffsetX  float64
	OffsetY  float64
	Stopped  bool // true when scroll-snap-stop: always halted a fling
}

func resolveScrollSnap(container layout.Box, targets []layout.Box, startY, rawY float64) scrollSnapResult {
	// Parse container.Declared["scroll-snap-type"] and scroll-padding* insets,
	// apply each target's scroll-snap-align, scroll-snap-stop, and scroll-margin-*,
	// and return the chosen snap offset.
	_ = container
	_ = targets
	return scrollSnapResult{OffsetY: rawY}
}
```

### 3.2 Register the `scroll` tab and build demos

- [ ] Create `../ownframe/examples/blinkless-all/tab_scroll.go` defining `scrollTab() Tab` with `ID: "scroll"`, `Title: "Scroll and scrollbars"`, and `Props` rows covering all 34 properties via `Name` and `Covers` (every one of the 34 names appears exactly once).
- [ ] Add `scrollTab()` to `allTabs()` in `../ownframe/examples/blinkless-all/tabs.go`.
- [ ] Create `../ownframe/examples/blinkless-all/scroll_demo.go` with HTML/CSS examples and host readouts for each sub-family:
  1. `scroll-snap-type` + `scroll-snap-align` + `scroll-snap-stop` (mandatory vs proximity snap cards, `always` stop guard).
  2. `scroll-padding` + 10 physical/logical longhands (snapport inset visualization and computed snap offset readout).
  3. `scroll-margin-block*` + `scroll-margin-inline*` (target outset visualization and computed snap offset readout).
  4. `overscroll-behavior` + 4 axis/logical longhands (nested scroller chain vs contain/none readout).
  5. `scrollbar-color` + `scrollbar-width` + `scrollbar-gutter` (painted thumb/track swatches, thin/none width, and reserved gutter layout).
  6. `scroll-behavior` + `scroll-axis-lock` + `overflow-anchor` + `scroll-initial-target` + `scroll-marker-group` + `scroll-target-group` (animated vs instant offset, axis-locked delta, anchor retention after prepend, initial target scroll position, and marker strip readout).
- [ ] Wire `-demo` scripted frame capture for `-tab scroll` in `runDemoCommand` (`../ownframe/examples/blinkless-all/main.go`) calling `runScrollDemo` in `scroll_demo.go` so multi-frame smooth scroll, snap settle, and marker-group transitions can be inspected headlessly.

```html
<!-- Sample demo block in ../ownframe/examples/blinkless-all/scroll_demo.go -->
<div id="snap-box" style="overflow-y:auto; height:140px; scroll-snap-type:y mandatory; scroll-padding-top:16px; scrollbar-width:thin; scrollbar-color:#2563eb #e2e8f0; scrollbar-gutter:stable">
  <div id="slide-1" style="height:100px; scroll-snap-align:start; scroll-margin-block-start:8px">Slide 1</div>
  <div id="slide-2" style="height:100px; scroll-snap-align:center; scroll-snap-stop:always">Slide 2</div>
</div>
```

### 3.3 Optional shared live-scroll hooks in `../ownframe/examples/blinkless-scroll/`

- [ ] Inspect `../ownframe/examples/blinkless-scroll/host.go` (`Host.scrollers`) and expose a clean hook (or reuse helper functions) if `blinkless-scroll` live sessions need `overscroll-behavior` chaining clamps or `scroll-snap-type` settle on wheel release. Keep `blinkless-scroll` tests green.

### 3.4 OwnFrame unit tests

- [ ] Create `../ownframe/examples/blinkless-all/scroll_test.go` verifying:
  - `scrollTab().Count() == 34` and every property name matches `testdata/css/catalog/properties.json`.
  - Host calculations for snap alignment, `scroll-snap-stop: always`, `scroll-padding-*` insets, `scroll-margin-block/inline*` outsets, `overscroll-behavior*` chaining clamps, `scroll-axis-lock`, `overflow-anchor`, `scroll-initial-target`, `scroll-marker-group`/`scroll-target-group`, and `scrollbar-*` styling/gutter.
  - Headless page render of `-tab scroll` produces non-empty PNG bytes with zero layout errors.
- [ ] Proof command (run in `../ownframe`): `go test ./examples/blinkless-all -run 'TestScroll' -count=1` and `go test ./examples/blinkless-scroll -count=1` exit 0.

---

## Phase 4: Manual validation, screenshot validation, and catalog flip

### 4.1 Screenshot and scripted demo validation (OwnFrame)

- [ ] Run headless PNG screenshot in `../ownframe`: `go run ./examples/blinkless-all -tab scroll -png /tmp/v0.1.14-scroll.png` and inspect the PNG to verify all 34 properties render cleanly with readable swatches, snap diagrams, gutter bars, and host readouts.
- [ ] Run scripted demo frames in `../ownframe`: `go run ./examples/blinkless-all -tab scroll -demo -demo-out /tmp/v0.1.14-scroll-demo` and inspect the generated frames for smooth scroll easing, mandatory snap settle, `always` stop behavior, and active `scroll-target-group` highlight.
- [ ] Run manual interactive window check in `../ownframe`: `go run ./examples/blinkless-all -tab scroll` and confirm tab switching, wheel/scroll interactions, and status badges look right.

### 4.2 Catalog flip and matrix regeneration (Blinkless)

- [ ] Flip all 34 properties in `testdata/css/catalog/properties.json` from `"status": "unsupported"` to `"status": "implemented"` (with accurate notes referencing `internal/layout/declared_scroll.go` and `layout.Box.Declared`).
- [ ] Regenerate the CSS compatibility matrix: `python3 scripts/css-catalog-map.py --matrix`.

### 4.3 Final Blinkless verification gates

- [ ] Run `make test` and confirm exit 0.
- [ ] Run `make golden` and confirm exit 0.
- [ ] Run `make lint` (includes `size-check` against `scripts/file-size-allowlist.txt` and `GOOS=js GOARCH=wasm` build) and confirm exit 0.
- [ ] Run `make claim-scan` and confirm exit 0.
- [ ] Run `make catalog-check` and confirm exit 0.
- [ ] Run `make matrix-check` and confirm exit 0.

---

## Dependencies

- **Blinkless internal seams:**
  - `internal/layout/declared_fields.go` and `internal/layout/declared_style.go` (declared property storage, inheritance, and cascade gate)
  - `internal/layout/placed.go:361-363` and `layout/layout.go:312` (`layout.Box.Declared` public export)
  - `internal/layout/scroll.go` and `internal/layout/scroll_runtime.go` (existing physical `scroll-margin*` storage and viewport clip seam)
  - `scripts/file-size-allowlist.txt` (enforces ~2,000-line soft limit; no growth in allowlisted files)
- **Catalog and matrix tooling:**
  - `testdata/css/catalog/properties.json`
  - `scripts/css-catalog-map.py` (`--matrix`)
- **OwnFrame host repository (`../ownframe`):**
  - `../ownframe/examples/blinkless-all/tabs.go` and `main.go` (tab registration and `-png` / `-demo` CLI flags)
  - `../ownframe/examples/blinkless-scroll/host.go` (optional shared live-scroll host hooks)
  - `../ownframe/go.mod` replace/version pointing at the updated Blinkless tree when running Phase 3 and Phase 4 checks
