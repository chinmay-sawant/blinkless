# v0.1.14 - SVG fill and stroke extensions

> **Parent:** `plans/v0.1.14/README.md` - v0.1.14 unsupported CSS property rollout
> **Status:** open (0 / 20 implemented)
> **Estimated effort:** 3-4 days (1 day CSS parse/cascade/bake, 1.5 days `internal/svg` emulation and tests, 0.5-1 day OwnFrame `svg-paint` tab and manual/screenshot checks)

---

## Overview

Blinkless already parses, cascades, and bakes core SVG 1.1 paint properties (`fill`, `fill-opacity`, `fill-rule`, `stroke`, `stroke-width`, `stroke-opacity`, `stroke-dasharray`, `stroke-dashoffset`, `stroke-linecap`, `stroke-linejoin`, `stroke-miterlimit`) and five SVG leftovers (`text-rendering`, `lighting-color`, `glyph-orientation-vertical`, `baseline-shift`, `marker-side`) through `internal/layout/declared_svg.go` and `internal/layout/svgleft_attrs.go`. Twenty CSS Fill and Stroke Level 3 properties (7 `fill-*` extensions and 13 `stroke-*` extensions) are still marked `unsupported` in `testdata/css/catalog/properties.json`.

This checklist tracks implementing all 20 properties end to end:

1. Accept, normalize, inherit, and export all 20 declarations via `declaredStyle` in `internal/layout/`, and bake them onto inline `<svg>` elements during XML serialization.
2. Emulate observable fill and stroke extensions in `internal/svg/` before `github.com/tdewolff/canvas` parses the SVG, and export every cascaded value on `layout.Box.Declared` (`layout/layout.go:39-42,312`).
3. Add a dedicated `svg-paint` tab (`tab_svg_paint.go`, `svg_paint_demo.go`, `svg_paint_test.go`) to `../ownframe/examples/blinkless-all/` wired into `allTabs()` in `../ownframe/examples/blinkless-all/tabs.go:75-89`.
4. Verify headless PNG output, inspect the live OwnFrame window, flip the 20 catalog rows to `implemented`, regenerate the compatibility matrix, and pass all repo gates.

## Executive Summary

- **Scope:** 20 CSS Fill and Stroke Level 3 properties (7 `fill-*`, 13 `stroke-*`), all currently `unsupported` with `upstream_class: "svg"` in `testdata/css/catalog/properties.json`.
- **File-size discipline (`scripts/file-size-allowlist.txt`):** `internal/layout/layout_svg.go` is 1,956 lines (44 lines below the 2,000-line soft limit) and `internal/layout/style_value_accept.go` is already on the allowlist at 2,050 lines. Put new parsers, normalizers, baking helpers, and SVG emulators in cohesive new files (`internal/layout/declared_svg_paint.go`, `internal/layout/svg_paint_ext.go`, `internal/svg/fill_ext.go`, `internal/svg/stroke_ext.go`) with minimal one-line dispatch hooks in existing files.
- **Rasterizer reality:** `github.com/tdewolff/canvas` (the sole SVG rasterizer per `internal/svg/raster.go:1-8`) does not natively implement CSS Fill and Stroke Level 3 attributes. Just like `paint-order`, `pathLength`, and `vector-effect` in `internal/svg/present.go:12-28`, `internal/svg/` rewrites self-closed shape tags before canvas parses them. Properties that alter visible paint or dash geometry (`fill-color`, `fill-image`, `fill-origin`/`fill-position`/`fill-repeat`/`fill-size`, `stroke-color`, `stroke-image`, `stroke-align`/`stroke-alignment`, `stroke-dash-corner`/`stroke-dashcorner`, `stroke-dash-justify`/`stroke-dashadjust`) produce measurable pixel changes in `internal/svg` tests; fragmentation-only properties (`fill-break`, `stroke-break`) and multi-layer positioning nuances that canvas cannot natively express are baked to SVG XML, exported on `layout.Box.Declared`, and documented honestly in `limitations`.

---

## Property Inventory

Exact `upstream_syntax` values are taken verbatim from `testdata/css/catalog/properties.json` (pinned upstream revision `1f2ec8f74a80c14066b4c7d6822cee59f69fa03b`).

| # | Property | `upstream_syntax` | Blinkless seam (`internal/layout` + `internal/svg`) | OwnFrame demo seam (`../ownframe/examples/blinkless-all/`) |
|---|----------|-------------------|-----------------------------------------------------|------------------------------------------------------------|
| 1 | `fill-break` | `bounding-box \| slice \| clone` | `declared_svg_paint.go`, `svg_paint_ext.go`, `Box.Declared` | `tab_svg_paint.go` (`demoSvgFillBreak`) |
| 2 | `fill-color` | `<color>` | `declared_svg_paint.go`, `svg_paint_ext.go`, `internal/svg/fill_ext.go` | `tab_svg_paint.go` (`demoSvgFillColor`) |
| 3 | `fill-image` | `<paint>#` | `declared_svg_paint.go`, `svg_paint_ext.go`, `internal/svg/fill_ext.go` | `tab_svg_paint.go` (`demoSvgFillImage`) |
| 4 | `fill-origin` | `match-parent \| fill-box \| stroke-box \| content-box \| padding-box \| border-box` | `declared_svg_paint.go`, `svg_paint_ext.go`, `internal/svg/fill_ext.go` | `tab_svg_paint.go` (`demoSvgFillBox`) |
| 5 | `fill-position` | `<position>#` | `declared_svg_paint.go`, `svg_paint_ext.go`, `internal/svg/fill_ext.go` | `tab_svg_paint.go` (`demoSvgFillBox`) |
| 6 | `fill-repeat` | `<repeat-style>#` | `declared_svg_paint.go`, `svg_paint_ext.go`, `internal/svg/fill_ext.go` | `tab_svg_paint.go` (`demoSvgFillBox`) |
| 7 | `fill-size` | `<bg-size>#` | `declared_svg_paint.go`, `svg_paint_ext.go`, `internal/svg/fill_ext.go` | `tab_svg_paint.go` (`demoSvgFillBox`) |
| 8 | `stroke-align` | `center \| inset \| outset` | `declared_svg_paint.go`, `svg_paint_ext.go`, `internal/svg/stroke_ext.go` | `tab_svg_paint.go` (`demoSvgStrokeAlign`) |
| 9 | `stroke-alignment` | `center \| inner \| outer` | `declared_svg_paint.go`, `svg_paint_ext.go`, `internal/svg/stroke_ext.go` | `tab_svg_paint.go` (`demoSvgStrokeAlign`) |
| 10 | `stroke-break` | `bounding-box \| slice \| clone` | `declared_svg_paint.go`, `svg_paint_ext.go`, `Box.Declared` | `tab_svg_paint.go` (`demoSvgStrokeBreak`) |
| 11 | `stroke-color` | `<color>#` | `declared_svg_paint.go`, `svg_paint_ext.go`, `internal/svg/stroke_ext.go` | `tab_svg_paint.go` (`demoSvgStrokeColor`) |
| 12 | `stroke-dash-corner` | `none \| <length>` | `declared_svg_paint.go`, `svg_paint_ext.go`, `internal/svg/stroke_ext.go` | `tab_svg_paint.go` (`demoSvgStrokeDashCorner`) |
| 13 | `stroke-dash-justify` | `none \| [ stretch \| compress ] \|\| [ dashes \|\| gaps ]` | `declared_svg_paint.go`, `svg_paint_ext.go`, `internal/svg/stroke_ext.go` | `tab_svg_paint.go` (`demoSvgStrokeDashJustify`) |
| 14 | `stroke-dashadjust` | `none \| [stretch \| compress] [dashes \| gaps]?` | `declared_svg_paint.go`, `svg_paint_ext.go`, `internal/svg/stroke_ext.go` | `tab_svg_paint.go` (`demoSvgStrokeDashJustify`) |
| 15 | `stroke-dashcorner` | `none \| <length>` | `declared_svg_paint.go`, `svg_paint_ext.go`, `internal/svg/stroke_ext.go` | `tab_svg_paint.go` (`demoSvgStrokeDashCorner`) |
| 16 | `stroke-image` | `<paint>#` | `declared_svg_paint.go`, `svg_paint_ext.go`, `internal/svg/stroke_ext.go` | `tab_svg_paint.go` (`demoSvgStrokeImage`) |
| 17 | `stroke-origin` | `match-parent \| fill-box \| stroke-box \| content-box \| padding-box \| border-box` | `declared_svg_paint.go`, `svg_paint_ext.go`, `internal/svg/stroke_ext.go` | `tab_svg_paint.go` (`demoSvgStrokeBox`) |
| 18 | `stroke-position` | `<position>#` | `declared_svg_paint.go`, `svg_paint_ext.go`, `internal/svg/stroke_ext.go` | `tab_svg_paint.go` (`demoSvgStrokeBox`) |
| 19 | `stroke-repeat` | `<repeat-style>#` | `declared_svg_paint.go`, `svg_paint_ext.go`, `internal/svg/stroke_ext.go` | `tab_svg_paint.go` (`demoSvgStrokeBox`) |
| 20 | `stroke-size` | `<bg-size>#` | `declared_svg_paint.go`, `svg_paint_ext.go`, `internal/svg/stroke_ext.go` | `tab_svg_paint.go` (`demoSvgStrokeBox`) |

---

## Phase 1: Blinkless CSS parsing, validation, and SVG attribute baking

Goal: register all 20 properties in the `declaredStyle` pipeline (`internal/layout/declared_fields.go`, `internal/layout/declared_style.go`) so the cascade gate (`declaredDeclarationValueAccepted`), inheritance (`inheritDeclaredProps`), and wide keywords (`inherit`, `initial`, `unset`, `var()`) work without touching the over-limit `internal/layout/style_value_accept.go`, then bake cascaded values onto inline `<svg>` shapes during XML serialization.

### 1.1 Declared store registration and inheritance

- [ ] Add `declaredGroupSvgPaint = "svg-paint"` and the 20 property constants (`declPropFillBreak` through `declPropStrokeSize`) plus corresponding `string` fields on `declaredStyle` in `internal/layout/declared_fields.go`.
- [ ] Add all 20 property names to `declaredPropNames()`, `declaredGroupOf()`, and a dedicated `declaredSvgPaintField(store *declaredStyle, prop string) *string` switch called from `declaredField()` in `internal/layout/declared_fields.go`.
- [ ] Register all 20 properties in `cachedDeclaredInheritedNames` and `declaredInheritsByDefault()` in `internal/layout/declared_fields.go:334-348` (CSS Fill and Stroke Level 3 defines `fill-*` and `stroke-*` as inherited properties, matching `fill` and `stroke`).
- [ ] Dispatch `declaredGroupSvgPaint` from `normalizeDeclared()` in `internal/layout/declared_style.go:11-28` to `normalizeSvgPaintDeclared(prop, value)`.

```go
// internal/layout/declared_style.go (hook inside normalizeDeclared)
	case declaredGroupSvg:
		return normalizeSvgDeclared(prop, value)
	case declaredGroupSvgPaint:
		return normalizeSvgPaintDeclared(prop, value)
```

### 1.2 Value parsers and normalizers (`internal/layout/declared_svg_paint.go`)

Create cohesive new file `internal/layout/declared_svg_paint.go` so `internal/layout/declared_svg.go` stays focused on the 5 SVG leftovers.

- [ ] Implement `normalizeSvgPaintDeclared(prop, value string) (string, bool)` dispatching the 7 `fill-*` and 13 `stroke-*` properties.
- [ ] Implement `fill-break` and `stroke-break` validation: accept exact keywords `bounding-box`, `slice`, `clone` (case-insensitive, normalized lowercase).
- [ ] Implement `fill-color` (`<color>`) and `stroke-color` (`<color>#`, comma-separated list of valid colors): validate each color with `parseUsedColor` (reusing the same helper as `svgLightingColor` in `internal/layout/declared_svg.go:34-40`) plus `currentcolor` and `transparent`.
- [ ] Implement `fill-image` and `stroke-image` (`<paint>#`): accept comma-separated list where each layer is `none`, `url(...)`, `linear-gradient(...)`, `radial-gradient(...)`, `repeating-linear-gradient(...)`, `repeating-radial-gradient(...)`, `child`, `child(<integer>)`, or `context-fill` / `context-stroke`; reject empty items and unbalanced parentheses.
- [ ] Implement `fill-origin` and `stroke-origin`: accept `match-parent`, `fill-box`, `stroke-box`, `content-box`, `padding-box`, `border-box`.
- [ ] Implement `fill-position` and `stroke-position` (`<position>#`): accept comma-separated CSS 1-, 2-, 3-, or 4-token positions (`left`, `center`, `right`, `top`, `bottom`, lengths, percentages, bare `0`).
- [ ] Implement `fill-repeat` and `stroke-repeat` (`<repeat-style>#`): accept comma-separated `repeat-x`, `repeat-y`, or 1-2 tokens from `repeat`, `space`, `round`, `no-repeat`.
- [ ] Implement `fill-size` and `stroke-size` (`<bg-size>#`): accept comma-separated `cover`, `contain`, or 1-2 tokens of `auto` / non-negative length / non-negative percentage.
- [ ] Implement `stroke-align` (`center | inset | outset`) and `stroke-alignment` (`center | inner | outer`).
- [ ] Implement `stroke-dash-corner` and `stroke-dashcorner` (`none | <length>`): accept `none`, bare `0`, or any non-negative length validated with `shapesNumberUnit` + `shapesLengthUnit` (matching `svgBaselineShift` in `internal/layout/declared_svg.go:67-87`).
- [ ] Implement `stroke-dash-justify` (`none | [ stretch | compress ] || [ dashes || gaps ]`) and `stroke-dashadjust` (`none | [stretch | compress] [dashes | gaps]?`): enforce no duplicate tokens, reject combining `stretch` with `compress`, and require `stretch`/`compress` before `dashes`/`gaps` for `stroke-dashadjust`.

```go
// internal/layout/declared_svg_paint.go
package layout

import "strings"

func normalizeSvgPaintDeclared(prop, value string) (string, bool) {
	text := strings.TrimSpace(value)
	if text == "" {
		return "", false
	}
	switch prop {
	case declPropFillBreak, declPropStrokeBreak:
		return svgPaintBreak(text)
	case declPropFillColor:
		return svgPaintSingleColor(text)
	case declPropStrokeColor:
		return svgPaintColorList(text)
	case declPropFillImage, declPropStrokeImage:
		return svgPaintImageList(text)
	case declPropFillOrigin, declPropStrokeOrigin:
		return svgPaintOrigin(text)
	case declPropFillPosition, declPropStrokePosition:
		return svgPaintPositionList(text)
	case declPropFillRepeat, declPropStrokeRepeat:
		return svgPaintRepeatList(text)
	case declPropFillSize, declPropStrokeSize:
		return svgPaintSizeList(text)
	case declPropStrokeAlign:
		return svgStrokeAlign(text)
	case declPropStrokeAlignment:
		return svgStrokeAlignment(text)
	case declPropStrokeDashCorner, declPropStrokeDashcorner:
		return svgStrokeDashCorner(text)
	case declPropStrokeDashJustify:
		return svgStrokeDashJustify(text)
	case declPropStrokeDashadjust:
		return svgStrokeDashAdjust(text)
	}
	return "", false
}
```

### 1.3 Baking cascaded values onto serialized `<svg>` elements (`internal/layout/svg_paint_ext.go`)

Keep `internal/layout/layout_svg.go` under 2,000 lines by adding only a one-line call `e.writeSVGPaintExtAttrs(b, node, &written, &decls)` right next to `e.writeSVGLeftoverAttrs(b, node, &written, &decls)` at `internal/layout/layout_svg.go:353`.

- [ ] Create `internal/layout/svg_paint_ext.go` with `func (e *engine) writeSVGPaintExtAttrs(buf *bytes.Buffer, node *html.Node, written *svgWrittenSet, decls *svgStyleDecls)`.
- [ ] Guard emission to SVG paintable elements (`path`, `rect`, `circle`, `ellipse`, `line`, `polyline`, `polygon`, `text`, `tspan`, `textPath`, `use`, `g`, `svg`) so non-paint containers like `<defs>` or `<linearGradient>` do not get noisy attributes.
- [ ] For each of the 20 properties, prefer an inline `style="..."` declaration (normalized via `normalizeSvgPaintDeclared`) over the cascaded `declaredStyle` value, and skip if already present in `written` (`svgWrittenSet`).
- [ ] When `fill-color` is set and no explicit `fill` attribute or `fill` style was written, emit `fill-color="..."` (and let `internal/svg/fill_ext.go` resolve effective fill paint against `fill-image`). Same for `stroke-color` and `stroke-image`.
- [ ] Add unit tests in `internal/layout/declared_svg_paint_test.go` covering accept/normalize/reject for all 20 properties, CSS-wide keywords (`inherit`, `initial`, `unset`), invalid value keeps earlier valid declaration, and XML serialization baking from both `<style>` rules and inline `style="..."`.
- [ ] Proof command: `go test ./internal/layout -run 'TestDeclaredSvgPaint|TestBakeSVGPaintExt' -count=1 -p 1`.

---

## Phase 2: Blinkless SVG rasterization and display-list behavior

Goal: emulate observable fill and stroke extensions in `internal/svg/` before `github.com/tdewolff/canvas` parses the SVG, and verify `layout.Box.Declared` exports every cascaded value cleanly.

### 2.1 Hook SVG paint/stroke emulation into `internal/svg/present.go`

`internal/svg/raster.go:418` already runs `data = emulateDroppedPresentation(emulatePresentation(data))`. Keep `internal/svg/present.go` concise by placing the new rewrite logic in two cohesive files: `internal/svg/fill_ext.go` and `internal/svg/stroke_ext.go`.

- [ ] Extend `emulateMayRewrite(data []byte)` in `internal/svg/present.go:50-55` to return true when `data` contains `fill-color`, `fill-image`, `fill-origin`, `fill-position`, `fill-repeat`, `fill-size`, `stroke-align`, `stroke-alignment`, `stroke-color`, `stroke-image`, `stroke-dash-corner`, `stroke-dashcorner`, `stroke-dash-justify`, `stroke-dashadjust`, `stroke-origin`, `stroke-position`, `stroke-repeat`, or `stroke-size`.
- [ ] Call `emulateFillExt` and `emulateStrokeExt` from `emulateShapeTag` in `internal/svg/present.go:142-186` before `emulateSplitPaintOrder`, so `paint-order` composes cleanly with extended fill/stroke attributes.

### 2.2 Fill extensions in `internal/svg/fill_ext.go`

- [ ] **`fill-color`:** When a shape carries `fill-color` and has no explicit `fill` (or `fill` is unset), rewrite `fill` to the normalized `fill-color` value so canvas paints the fill color. When `fill-image` is also present, emit a bottom `fill-color` shape layer first, then `fill-image` layers on top (CSS Fill & Stroke L3 paint stacking order).
- [ ] **`fill-image`:** Support comma-separated `<paint>#` layers:
  - `url(#id)`: emit a shape copy with `fill="url(#id)"` (stripping `stroke` on fill-only layers).
  - `linear-gradient(...)` / `radial-gradient(...)`: synthesize an inline `<linearGradient>` / `<radialGradient>` in `<defs>` with a deterministic ID and reference it via `fill="url(#...)"`.
  - `none`: skip that layer.
- [ ] **`fill-origin`, `fill-position`, `fill-repeat`, `fill-size`:** When `fill-image` references a `<pattern>` or synthesized gradient, apply `fill-origin` (`fill-box`, `stroke-box`, `content-box`, `padding-box`, `border-box`, `match-parent`), `fill-position` (translate pattern/gradient origin), `fill-repeat` (`no-repeat` clips to one tile; `repeat-x`/`repeat-y` clips along the non-repeating axis), and `fill-size` (`cover`, `contain`, or explicit `<length-percentage>` width/height) onto the rewritten `<pattern>` or `gradientTransform`.
- [ ] **`fill-break`:** Fragmentation across page/column breaks (`bounding-box | slice | clone`) does not change single-shape SVG rasterization; strip `fill-break` before canvas parse so canvas logs no unknown attribute noise, while preserving it in serialized XML and `Box.Declared`.

```go
// internal/svg/fill_ext.go
package svg

// emulateFillExt rewrites fill-color / fill-image / fill-origin / fill-position /
// fill-repeat / fill-size on a leaf shape into standard SVG fill layers that
// tdewolff/canvas can rasterize. Returns (replacementXML, defsXML, true) when rewritten.
func emulateFillExt(name string, attrs []emulateAttr, index map[string]string) (string, string, bool) {
	fillColor := index["fill-color"]
	fillImage := index["fill-image"]
	if fillColor == "" && fillImage == "" {
		return "", "", false
	}
	// Stack bottom fill-color layer, then each fill-image layer (bottom-to-top in CSS list order).
	// Apply fill-origin / fill-position / fill-repeat / fill-size to pattern/gradient layers.
	...
}
```

### 2.3 Stroke extensions in `internal/svg/stroke_ext.go`

- [ ] **`stroke-color` and `stroke-image`:** Support comma-separated paint lists (`<color>#` and `<paint>#`). For a single `stroke-color` without `stroke`, rewrite `stroke="<color>"`. For multiple layers or `stroke-image` (`url(#id)` / CSS gradients), emit stacked stroke-only shape copies (`fill="none"`) in bottom-to-top paint order, reusing the gradient/pattern synthesis helper from `internal/svg/fill_ext.go`.
- [ ] **`stroke-origin`, `stroke-position`, `stroke-repeat`, `stroke-size`:** Apply the same origin/position/repeat/size transform logic to `<pattern>` or synthesized gradient strokes referenced by `stroke-image`, using `stroke-box` as the default reference box when `stroke-origin` is omitted.
- [ ] **`stroke-align` (`center | inset | outset`) and `stroke-alignment` (`center | inner | outer`):** Normalize `inner` -> `inset`, `outer` -> `outset` (`stroke-align` wins if both are set). Emulate `inset` and `outset` on closed shapes (`rect`, `circle`, `ellipse`, `polygon`, closed `path`):
  - `inset`: draw the stroke at `2 * stroke-width` clipped to the shape interior (`clip-path` via existing `emulateClippedShape` machinery in `internal/svg/clip_emulate.go`), or inset geometry by `stroke-width / 2` for axis-aligned `rect`, `circle`, `ellipse`.
  - `outset`: draw the stroke at `2 * stroke-width` behind the fill (or outset geometry by `stroke-width / 2` for `rect`, `circle`, `ellipse`), so only the outer half is visible.
  - `center`: standard SVG stroke behavior (no rewrite needed).
- [ ] **`stroke-dash-corner` and `stroke-dashcorner` (`none | <length>`):** Normalize both aliases (`stroke-dash-corner` takes precedence if both appear). For `rect`, `polygon`, and `polyline` with `stroke-dasharray` and a non-zero corner length `L`, split each segment into explicit `<line>` or `<path>` sub-segments with corner caps of length `L` at every vertex so dashes land cleanly on corners.
- [ ] **`stroke-dash-justify` and `stroke-dashadjust`:** Normalize both aliases (`stroke-dash-justify` wins if both appear). When `stroke-dasharray` is present on a measurable shape (`rect`, `circle`, `ellipse`, `line`, `polygon`, `polyline`, `path`), compute perimeter/length using the existing length helpers in `internal/svg/present.go` and scale the dash lengths (`dashes`), gap lengths (`gaps`), or both (`stretch` rounds dash count down and expands; `compress` rounds dash count up and shrinks) so the pattern ends cleanly on an integer repeat count.
- [ ] **`stroke-break`:** Strip from the canvas-bound tag after baking (same fragmentation-only contract as `fill-break`; preserved in serialized SVG and `Box.Declared`).

### 2.4 Public `layout.Box.Declared` export and verification tests

- [ ] Verify `layout.Box.Declared` (`layout/layout.go:39-42,312`) exports all 20 normalized property values on HTML and `<svg>` boxes without extra plumbing, since `declaredValues()` in `internal/layout/declared_style.go:125-140` iterates `declaredPropNames()`.
- [ ] Add `internal/svg/fill_ext_test.go` with pixel-level PNG assertions proving:
  - `fill-color` paints the expected RGB inside a `<rect>`.
  - `fill-image: linear-gradient(...)` produces distinct left/right pixel colors.
  - `fill-size` and `fill-position` shift the painted pattern/gradient pixels.
- [ ] Add `internal/svg/stroke_ext_test.go` with pixel-level PNG assertions proving:
  - `stroke-color` paints the stroke border in the requested color.
  - `stroke-align: inset` vs `center` vs `outset` (and `stroke-alignment: inner` / `outer`) move the stroke pixels inside vs outside the shape boundary.
  - `stroke-dash-corner` / `stroke-dashcorner` places ink at rectangle corners.
  - `stroke-dash-justify: stretch dashes` / `stroke-dashadjust: compress gaps` adjusts the rewritten `stroke-dasharray` lengths.
- [ ] Add `layout/declared_svg_paint_test.go` mirroring `layout/declared_svg_test.go` to pin grammar accept/normalize/reject, inheritance, and `Box.Declared` export for all 20 properties through the public `layout` package.
- [ ] Proof commands:
  - `go test ./internal/svg -run 'TestFillExt|TestStrokeExt' -count=1 -p 1`
  - `go test ./internal/layout -run 'TestDeclaredSvgPaint|TestBakeSVGPaintExt' -count=1 -p 1`
  - `go test ./layout -run 'TestDeclaredSvgPaint' -count=1 -p 1`

---

## Phase 3: OwnFrame `examples/blinkless-all` SVG fill-stroke tab and tests

Goal: add a dedicated `svg-paint` tab in `../ownframe/examples/blinkless-all/` covering all 20 properties with side-by-side visual SVG demos and `Box.Declared` readouts, following the exact pattern of `tab_svg.go`, `svg_demo.go`, and `svg_test.go`.

### 3.1 Tab definition (`../ownframe/examples/blinkless-all/tab_svg_paint.go`)

- [ ] Create `../ownframe/examples/blinkless-all/tab_svg_paint.go` defining `func svgPaintTab() Tab` with `ID: "svg-paint"`, `Title: "SVG fill and stroke"`, and `Head: shapesHead`.
- [ ] Cover all 20 properties via `Name` + `Covers` (zero duplicates, total `svgPaintTab().Count() == 20`):
  - `fill-color` (`demoSvgFillColor`)
  - `fill-image` (`demoSvgFillImage`)
  - `fill-origin` covering `fill-position`, `fill-repeat`, `fill-size` (`demoSvgFillBox`)
  - `fill-break` (`demoSvgFillBreak`)
  - `stroke-color` (`demoSvgStrokeColor`)
  - `stroke-image` (`demoSvgStrokeImage`)
  - `stroke-align` covering `stroke-alignment` (`demoSvgStrokeAlign`)
  - `stroke-dash-corner` covering `stroke-dashcorner` (`demoSvgStrokeDashCorner`)
  - `stroke-dash-justify` covering `stroke-dashadjust` (`demoSvgStrokeDashJustify`)
  - `stroke-origin` covering `stroke-position`, `stroke-repeat`, `stroke-size` (`demoSvgStrokeBox`)
  - `stroke-break` (`demoSvgStrokeBreak`)
- [ ] Wire `svgPaintTab()` into `allTabs()` in `../ownframe/examples/blinkless-all/tabs.go:75-89` right after `svgTab()`.

```go
// ../ownframe/examples/blinkless-all/tab_svg_paint.go
package main

// svgPaintTab is the "SVG fill and stroke" tab: 20 properties in 11 examples.
func svgPaintTab() Tab {
	return Tab{ID: "svg-paint", Title: "SVG fill and stroke", Props: []Prop{
		{Name: "fill-color",
			Note: "Paints the SVG shape interior with the cascaded fill-color when fill is unset.",
			Demo: demoSvgFillColor},
		{Name: "fill-image",
			Note: "Paints gradient or url() paint layers over fill-color.",
			Demo: demoSvgFillImage},
		{Name: "fill-origin", Covers: []string{"fill-position", "fill-repeat", "fill-size"},
			Note: "Positions, repeats, and sizes the fill-image paint box.",
			Demo: demoSvgFillBox},
		{Name: "fill-break",
			Note: "Accepted, baked to SVG XML, and exported; single-page SVG draws no fragment break.",
			Demo: demoSvgFillBreak},
		{Name: "stroke-color",
			Note: "Paints the SVG stroke with one or more cascaded stroke-color layers.",
			Demo: demoSvgStrokeColor},
		{Name: "stroke-image",
			Note: "Paints gradient or url() stroke layers over stroke-color.",
			Demo: demoSvgStrokeImage},
		{Name: "stroke-align", Covers: []string{"stroke-alignment"},
			Note: "Shifts the stroke to center, inset/inner, or outset/outer relative to the shape edge.",
			Demo: demoSvgStrokeAlign},
		{Name: "stroke-dash-corner", Covers: []string{"stroke-dashcorner"},
			Note: "Places solid corner dashes at polygon and rect vertices.",
			Demo: demoSvgStrokeDashCorner},
		{Name: "stroke-dash-justify", Covers: []string{"stroke-dashadjust"},
			Note: "Stretches or compresses dashes and gaps so the pattern closes evenly.",
			Demo: demoSvgStrokeDashJustify},
		{Name: "stroke-origin", Covers: []string{"stroke-position", "stroke-repeat", "stroke-size"},
			Note: "Positions, repeats, and sizes the stroke-image paint box.",
			Demo: demoSvgStrokeBox},
		{Name: "stroke-break",
			Note: "Accepted, baked to SVG XML, and exported; single-page SVG draws no fragment break.",
			Demo: demoSvgStrokeBreak},
	}, Head: shapesHead}
}
```

### 3.2 Demo builders (`../ownframe/examples/blinkless-all/svg_paint_demo.go`)

- [ ] Create `../ownframe/examples/blinkless-all/svg_paint_demo.go` reusing `svgShow()` and `declaredByID()` from `svg_demo.go` (or a small multi-prop helper `svgShowMulti` when a row covers 2-4 properties so every covered property prints its exported `Box.Declared` readout).
- [ ] Build visual side-by-side `<svg width="300" height="90" viewBox="0 0 300 90">` comparisons for every row (for example: `stroke-align: inset` vs `center` vs `outset` on three identical `60x60` rects with a thin reference hairline so the eye sees the shift immediately).

```go
// ../ownframe/examples/blinkless-all/svg_paint_demo.go (excerpt)
func demoSvgStrokeAlign() string {
	return svgShow("sp-sa", "stroke-align", "stroke-align:inset;stroke-alignment:inner",
		`<rect x="16" y="18" width="56" height="54" fill="#e2e8f0" stroke="#1d4ed8" stroke-width="10" style="stroke-align:inset"/>`+
			`<rect x="122" y="18" width="56" height="54" fill="#e2e8f0" stroke="#1d4ed8" stroke-width="10" style="stroke-align:center"/>`+
			`<rect x="228" y="18" width="56" height="54" fill="#e2e8f0" stroke="#1d4ed8" stroke-width="10" style="stroke-align:outset"/>`,
		"left to right: inset (inner), center, outset (outer) on three 56x54 rects")
}
```

### 3.3 Tab unit tests (`../ownframe/examples/blinkless-all/svg_paint_test.go`)

- [ ] Create `../ownframe/examples/blinkless-all/svg_paint_test.go` mirroring `svg_test.go`:
  - `TestSvgPaintTabCounts`: assert `svgPaintTab().Count() == 20`.
  - `TestSvgPaintBoxesExportAllTwentyValues`: assert every one of the 20 properties appears in its demo's exported `Box.Declared` readout.
- [ ] Proof command (run in `../ownframe`): `go test ./examples/blinkless-all -run 'TestSvgPaint' -count=1`.

---

## Phase 4: Manual validation, screenshot validation, and catalog flip

Goal: visually verify the rendered `svg-paint` tab, flip all 20 properties in the CSS catalog from `unsupported` to `implemented`, regenerate the compatibility matrix, and pass every Blinkless verification gate.

### 4.1 Screenshot and manual window validation (in `../ownframe`)

- [ ] Render the headless PNG screenshot:
  `go run ./examples/blinkless-all -tab svg-paint -png svg-paint.png`
- [ ] Inspect `svg-paint.png` to verify:
  - `fill-color` and `fill-image` paint distinct solid and gradient fills.
  - `fill-origin` / `fill-position` / `fill-repeat` / `fill-size` visibly shift/scale the pattern or gradient.
  - `stroke-align` (`inset`, `center`, `outset`) and `stroke-alignment` (`inner`, `outer`) show the stroke inside, straddling, and outside the rect edge.
  - `stroke-dash-corner` / `stroke-dashcorner` place solid ink on corners, and `stroke-dash-justify` / `stroke-dashadjust` visibly adjust dash spacing.
  - Every row displays its exported `Box.Declared` readout and zero layout errors.
- [ ] Open the live OwnFrame window for manual inspection:
  `go run ./examples/blinkless-all -tab svg-paint`
  Confirm scrolling, tab selection, and status badges render cleanly. Remove any temporary `svg-paint.png` after inspection so the working tree stays clean.

### 4.2 Catalog flip and matrix regeneration (in Blinkless)

- [ ] Update all 20 property entries in `testdata/css/catalog/properties.json`:
  - Change `"status": "unsupported"` to `"status": "implemented"`.
  - Populate `"handlers"` (pointing to `internal/layout/declared_svg_paint.go`, `internal/layout/svg_paint_ext.go`, and `internal/svg/fill_ext.go` or `internal/svg/stroke_ext.go`), `"values"`, `"tests"`, and honest `"limitations"` (noting fragmentation-only no-ops for `fill-break` / `stroke-break` and any shape-type bounds on `stroke-align` / `stroke-dash-corner`).
- [ ] Regenerate the CSS compatibility matrix:
  `python3 scripts/css-catalog-map.py --matrix`

### 4.3 Final verification gates (in Blinkless)

Run each gate and record exit status 0 before closing this checklist:

- [ ] `make test`
- [ ] `make golden`
- [ ] `make lint` (includes `size-check` against `scripts/file-size-allowlist.txt` and `bindings/wasm`)
- [ ] `make claim-scan`
- [ ] `make catalog-check`
- [ ] `make matrix-check`

---

## Dependencies

- **Blinkless internal seams:**
  - `internal/layout/declared_fields.go` and `internal/layout/declared_style.go` (declared property registry, inheritance, `Box.Declared` export).
  - `internal/layout/layout_svg.go:353` (inline `<svg>` XML serializer hook; 1,956 lines, keep under 2,000-line soft limit).
  - `internal/svg/present.go:50-55,142-186` and `internal/svg/raster.go:418` (pre-canvas SVG rewrite hook).
  - `internal/svg/clip_emulate.go` (reusable interior clipping for `stroke-align: inset`).
  - `layout/layout.go:39-42,312` (`Box.Declared` public export).
- **Direct module allowlist:** Zero new third-party dependencies. All parsing, geometry, and SVG rewriting use Go stdlib and the already-pinned `github.com/tdewolff/canvas`.
- **Sibling repo:** `../ownframe/examples/blinkless-all/` (`tabs.go`, `svg_demo.go`, `tab_svg.go`) must point to the updated Blinkless module (via `replace` or local module path) when running Phase 3 and Phase 4 checks.
