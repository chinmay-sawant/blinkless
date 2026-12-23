# Deferred features and workload priority

This page is the product-facing inventory of work that is **partial**,
**not implemented**, or **not planned**. The current planning index is
[`plans/README.md`](../plans/README.md). CSS coverage work is tracked in
[`plans/v0.0.3/README.md`](../plans/v0.0.3/README.md), with the active
capability checklist in
[`plans/v0.0.1/html-css-json-compatibility-checklist.md`](../plans/v0.0.1/html-css-json-compatibility-checklist.md).
Fidelity language and degrade rules: [fidelity.md](fidelity.md). The
normative per-property contract is [compatibility-matrix.md](compatibility-matrix.md).

Status here is about layout and CSS. PDF writing, PDF/A, and PDF/UA are not deferred. They are not in the product.

---

## Workload priority

The dominant practical workload for this engine is backend-generated
business documents, not arbitrary public websites:

```text
application data
  -> server-side HTML template
  -> HTML/CSS
  -> drawing list
```

Typical documents are invoices, receipts, reports, statements, purchase
orders, contracts, certificates, and shipping documents. Integrations in
Python, PHP, Ruby, and Go commonly expose both HTML/string/file input and
URL input. The template path is usually the primary path because it avoids
an HTTP loopback, authentication and cookie problems, and makes assets and
testing more predictable.

URL input is still valuable when it points to a server-rendered internal
page, such as `/orders/123/print`: it reuses an existing web view, CSS,
data loading, and localisation. It should not be conflated with a
client-rendered SPA URL. A dossier URL whose initial HTML is an empty root
element, with React constructing the document in JavaScript, is a
lower-frequency browser-rendering workload and is not representative of the
core invoice or report path.

Highest-impact order for blinkless:

1. **HTML strings** (in-memory / library `InlineHTML` and similar)
2. **Local HTML template files**
3. **Server-rendered internal URLs**
4. **JavaScript-heavy SPA URLs**

The core product should prioritise tables, pagination, headers and footers,
images, fonts, CSS layout, page breaks, and repeated sections. SPA execution
should remain a separate capability rather than the definition of the main
document workload.

String input via the library is the first-class path for (1). There is no
CLI; stdin HTML is **not** implemented - see the table. Do not treat a public
SPA URL as the acceptance bar for report work.

The opt-in browser adapter is narrower than a browser renderer. It accepts
inline HTML, runs the existing engine in a Web Worker, and returns one
versioned drawing-list JSON document, schema `blinkless.drawinglist/1`, instead
of PDF, PNG, or JPEG bytes. It does not execute document JavaScript or provide
native file, arbitrary network, or Chrome-parity behavior. See
[WASM drawing-list JSON](library-api.md#wasm-drawing-list-json).

---

## Deferred inventory

| Item | Status / reason | Next gate |
|------|-----------------|-----------|
| JavaScript | No JavaScript engine and no CLI. JS-related wkhtmltopdf keys are unknown or land in the settings ignored sink (`web.javascript`); `<script>` is never executed. | Permanent boundary |
| Full CSS / Chrome print parity | Not a product goal for this layout engine based on HTML templates (without any wrappers). | Phase 23 deferred |
| Full flex / grid / subgrid / masonry | **Partial** print CSS subset (fixtures 25/28/32-35). Joint subgrid intrinsic sizing and CSS Grid L3 masonry are out. | - |
| Nested sticky scroll spaces | Viewport scrolling has an explicit `layout.StickyView` contract. Nested overflow scrolling, nested sticky elements, and transformed ancestors remain outside it. See [scrolling.md](scrolling.md). | Unsupported |
| CJK / complex scripts | Bundled faces plus `@font-face`; Arabic OpenType (GSUB) with presentation-form fallback; Indic **Partial**. `writing-mode: vertical-rl` and `vertical-lr` rotate glyphs (`RotateDeg == -90`) and wrap a block's text into columns; block children still stack downward. `sideways-rl` and `sideways-lr` are supported; a `sideways-lr` box taller than a page is not split. | No CGO HarfBuzz |
| AcroForm / `--enable-forms` | No form model; the PDF writer is gone. The `produce-forms` key is inert. | Not planned |
| XSLT TOC (`--xsl-style-sheet`) | Not implemented; there is no TOC pass in this tree. | Not planned |
| SVG image **output** (`--format svg`) | No image-file output mode; the drawing list carries encoded image payloads. | Not planned |
| BMP output | No image-file output mode. | Not planned |
| SOCKS5 proxy | `parseProxy` accepts `http` / `https` only. | Not planned |
| PDF 1.7 + PDF/A-3a / PDF/UA-1 | **Removed with the PDF writer** in the 0.0.1 renderer cut. The version/profile keys still parse and round-trip; nothing consumes them. | Not in the product |
| PDF 2.0 (ISO 32000-2) | **Removed with the PDF writer** in the 0.0.1 renderer cut. Version keys still parse and round-trip; nothing consumes them. | Not in the product |
| PDF/A-4 / PDF/UA-2 (PDF 2.0 conformance profiles) | **Removed with the PDF writer** in the 0.0.1 renderer cut. Profile keys still parse and round-trip; nothing consumes them. | Not in the product |
| PDF encryption / AcroForm / signatures | Out of scope; there is no writer. | Not planned |
| Browser WASM preview | **Shipped in 0.0.2**: opt-in `make wasm` build for inline HTML, returning a versioned drawing-list JSON document (schema `blinkless.drawinglist/1`, documented under [WASM drawing-list JSON](library-api.md#wasm-drawing-list-json)). The adapter runs in a worker with bounded input, output, image dimensions, and request lifetime; obsolete PDF/PNG/JPEG output modes and writer fields are rejected. | Future resource bridge with explicit origin, CORS, size, timeout, and cancellation rules |
| `--read-args-from-stdin` | **Not implemented.** No CLI; the `readargsfromstdin` key is inert. | Not planned |
| Stdin HTML input (`-`) | **Not implemented.** No CLI. `load.GuessURL("-")` falls through to **`http://-`**. Library callers should pass inline HTML. | Document honestly; not a hidden feature |
| `data:` TTF, OTF, WOFF1 `@font-face` | Refused. WOFF2 loads from local files, `data:` URLs and `http(s)`; local and `http(s)` TTF/OTF/WOFF1 work. | Security policy |
| `[subject]` placeholder | No writer and no metadata pass; expands **empty**. | Not planned |
| HTML header / footer | No header/footer engine in this tree; the settings keys are inert. | Not planned |
| `:hover` / `:focus` / `:active` | Parsed onto the compound; `matchPseudo` **never matches** (print has no pointer/focus). | - |
| `table-layout: fixed` | **Implemented** (fixed lite): consumed when `fixed` and table width is definite (`layout_tables.go:32`, `:61`). Content max-content ignored. | Matrix §2.1 |
| `@page size` | Parsed into the sheet; the writer-era `applyCSSPageMargins` consumer is gone, so nothing applies it. | Not in the product |
| `background-image` / gradients | **Implemented** multi-layer background images with pure-Go linear and radial gradient rasterization (`background_image.go`, `gradient.go`). | Phase 52 [x] |
| Overflow clip | **Partial**: `hidden`/`clip`/`auto`/`scroll` clip descendant paint to the padding box (`overflow_clip.go`). Sticky still uses overflow as scrollport at offset 0. | Phase 52 |
| Leftover print CSS | Current ledgers: [`plans/v0.0.3/README.md`](../plans/v0.0.3/README.md) and [`plans/v0.0.1/html-css-json-compatibility-checklist.md`](../plans/v0.0.1/html-css-json-compatibility-checklist.md). The catalog is authoritative for per-property status. | Remaining gaps include float defer, box-decoration-break, break-inside, footnotes, margin-break, and generated-content names |
| `box-shadow` | **Implemented** (un-inset offset fill plus lite stacked-rect blur in `box_shadow.go`). Inset and spread ignored. | 52.5 `[x]` |
| `list-style-image` | Paints via the img fetch path; type marker fallback. | 53.4 `[x]` |
| `@page :first` / `:left` / `:right` | Parsed into the sheet; no page-rule consumer in this tree. | 54.1.2 `[x]` (parser only) |
| `page: ident` | **Shipped in 0.2.1**: resolved, inherited, and exported as `PrintBox.PageName` when `IncludePagination` is set. | Matrix §2.1 |
| `@page` margin boxes (`@top-center`) | Unnamed quoted `@top-*` / `@bottom-*` are parsed into the sheet; no layout consumer in this tree. `running()` / corners out. | 54.3 `[x]` lite |
| MathML and rhythmic niche (12 properties: `block-step*`, `box-snap`, `line-grid`, `line-height-step`, `line-snap`, `math-depth`, `math-shift`, `math-style`) | Parsed, normalized, inherited where the spec says so, and exported on `Box.Declared`; the `block-step` shorthand expands to its four longhands. The engine does not snap lines to a rhythm or lay out MathML, so a host that wants either reads the exported values. The 4 `ruby-*` properties are implemented. | Exported for hosts; no rhythmic snapping or MathML layout in this tree |
| Draft gap/row-rule decorations (27 properties: row-rule*, rule*) | Row and rule width, style, and color paint line ops in the gap; break, cap and junction insets, visibility, and overlap are painted. Grid column rules paint in grid gaps; multicol column rules honor cap insets. Known divergences: flex has no junction paint and no column rules, `normal` acts as `between`, decorations paint after items, and column-rule extents use the content box. The host draws the line ops. | Drawing-list lines, not a page bitmap |
| SVG fill/stroke draft extensions (20 properties: `fill-*` and `stroke-*` color, image, origin, position, repeat, size, break, align, alignment and the dash adjust, justify and corner longhands) | SVG-as-`<img>` is rasterized via `internal/svg` (canvas has no `clipPath`, `mask` or general pattern tile, so the extensions are emulated by rewriting shape geometry before parsing; see `internal/svg/paint_ext_emulate.go`). **Painted:** `fill-color`, `fill-image`, `stroke-color`, `stroke-image`; `stroke-align` and `stroke-alignment` on closed shapes; `stroke-dash-justify`, `stroke-dashadjust`, `stroke-dash-corner` and `stroke-dashcorner` on dashed strokes; `fill-` and `stroke-` `origin`, `position`, `repeat` and `size` for a `url(#id)` paint that names a `linearGradient` or `radialGradient` in objectBoundingBox units (first layer only, at most 400 tiles). **Painted for text:** `fill-break` and `stroke-break` on an SVG `<text>` with several text chunks (lines started by a tspan with its own `x` or `y`) and a `url(#id)` gradient paint: `bounding-box` is one gradient over the union of the fragments, `slice` lays the lines end to end in one strip, `clone` gives each line a whole gradient (`internal/svg/text_outline_break.go`; a fragment box is the ink bounds of its glyph outlines, and the value is read from the `<text>` element only). A shape, a color paint and a text of one line have one fragment, so a break changes nothing there. **Painted for HTML text:** a CSS gradient `fill-image` paints the glyphs of an element's text runs and a gradient `stroke-image` its `-webkit-text-stroke` outline; `fill-color` and `stroke-color` give the flat color when no ordinary `color` or `-webkit-text-stroke-color` is closer; `fill-break` and `stroke-break` place the gradient over the wrapped lines (`bounding-box`, `slice`, `clone`). A plain color `fill-image` or `stroke-image` follows the `fill-color` and `stroke-color` precedence, and a `url()` raster or SVG image (the `background-image` resolver; a failed load paints the fallback color or the run color) is stretched to the break rectangle like a gradient unless a sizing longhand is set. **Tiling on HTML text:** `fill-size`, `fill-position`, `fill-repeat` and `fill-origin` (and the `stroke-` twins) size, place and tile the image inside the break rectangle: `auto` is the natural size of a `url()` image and the whole area for a gradient, `stroke-box` grows the rectangle by half the text stroke width and every other origin keyword is the rectangle, first layer only, composed into the PNG the host draws through the glyph mask (`internal/layout/text_fill_tile.go`; more than 16384 tiles, an invalid value or an undecodable image leaves the stretched image). **Color alpha and syntax:** space-separated `rgb()` and `hsl()` parse; the alpha of `fill-color`, a color `fill-image` and `stroke-color` is the run's `Alpha` (fill) and `TextStrokeAlpha` (outline) on HTML text and `fill-opacity` or `stroke-opacity` on SVG. A color under a gradient or image is only the fallback, and `color: rgba()` on ordinary text still ignores its alpha. The `text-shadow` copies of a run do not split a group and stay the plain shadow color. A run carries the paint as `Op.TextFillImage` / `Op.TextStrokeFillImage` (`internal/layout/text_fill.go`). A run with a CSS transform (2D or 3D) or a quarter turn from `writing-mode: vertical-rl` / `vertical-lr` keeps its gradient: the rectangle is stored in the run's own unrotated text space and the host turns it with the glyphs, so the gradient runs along the text (ownframe pictures: `TestGPUTextFillTransformed`, `TestGPUTextFillPerspective`, `TestGPUTextFillVertical`). Gradient placement by `fill-break` over wrapped vertical columns is not tested. Not painted: open shapes for alignment, colors, patterns, userSpaceOnUse gradients and external images for the tile properties. | Painted by geometry emulation; breaks painted for SVG text and HTML text |
| Mask, clip, and filter effects (`clip`, `clip-path`, `clip-rule`, `mask`, `mask-*`, `mask-border*`, `backdrop-filter`) | **Implemented** across all 18 mask-family rows (including `mask-type` and `-webkit-mask-composite`), all 13 `mask-border*` rows, `clip`, `clip-path`, `clip-rule`, and `backdrop-filter`. `mask-image` accepts `url()`, `none`, CSS gradients, and `image-set()`. Mask pixel replay and `backdrop-filter` blur/saturation/refraction stay with the host. | Host pixel replay contract |
| CSS Regions and Exclusions (9 properties: flow-from, flow-into, flow-tolerance, region-fragment, wrap-after, wrap-before, wrap-flow, wrap-inside, wrap-through) | Implemented as four one-canvas contracts: named flows (`flow-into`, `flow-from`, `region-fragment`), masonry tolerance (`flow-tolerance`), exclusions (`wrap-flow`, `wrap-through`), and line/flex wrap breaks (`wrap-before`, `wrap-after`, `wrap-inside`). The engine returns one display list and never allocates `Result.Pages`; paged fragmentation stays a non-goal. | One canvas, no paged fragmentation. See `plans/v0.0.3/regions/regions-checklist.md`. |
| Animation, transition, trigger, and view-transition runtime | **Blinkless exports metadata.** Layout accepts these declarations and puts their cascaded values and timing records on public element boxes. Parsed `@keyframes` rules are included in the display list. The paired OwnFrame checkout samples 43 motion property cases from this data, but the host supplies time, timeline progress, trigger events, and old and new displays. Blinkless does not advance time, compare successive styles, start triggers, capture snapshots, or compose view-transition layers. See `layout/layout.go:12-79`, `layout/displaylist.go:167-173`, and `plans/v0.0.3/animation/animation-checklist.md`. | Blinkless stops at the display list; OwnFrame samples it with host inputs |
| Scroll snap, overscroll, and scrollbar properties (38 names: overscroll-behavior-*, scroll-behavior, scroll-margin-*, scroll-padding-*, scroll-snap-*, scrollbar-*) | Parsed, normalized, shorthand-expanded and exported on `Box.Declared`. The engine has no interactive scroll viewport, scroll snapping or scrollbar chrome, so it paints nothing for them; a host such as OwnFrame reads the values and supplies the scrollbars, snapping and smooth scroll. The `scroll-timeline-*` names are stored and exported on `layout.Box.Timelines`; a host computes progress. | Exported for hosts; no scroll viewport in the engine |
| Pointer, caret, and form UI properties (`appearance`, `caret-color`, `cursor`, `pointer-events`, `resize`, `touch-action`, `user-select`, plus `nav-*`, `field-sizing`, `window-drag`) | **Shipped in 0.2.1**: all seven UI-chrome names (`appearance`, `caret-color`, `cursor`, `pointer-events`, `resize`, `touch-action`, `user-select`) plus `nav-*`, `caret-animation`, `caret-shape`, `field-sizing`, and `window-drag` are validated, normalized, and exported on `Box.Declared` for the host (0 intentionally ignored rows remain in the catalog). | Host UI contract |
| Anchor positioning (8 properties: anchor-name, anchor-scope, position-anchor, position-area, position-try, position-try-fallbacks, position-try-order, position-visibility) | Implemented one-canvas subset in `internal/layout/anchor_position.go`. Absolute and fixed targets place against an in-scope anchor on the single drawing list, with fit-based option selection, fallbacks, and tactic inset swaps matching Chrome 155 print. Scrollport hiding for `anchor-visible` stays with host-scroll work, named in the catalog limitation. | One canvas, no scrollport. See `plans/v0.0.3/anchors/anchors-checklist.md`. |
| Motion path and anchor hints (`offset-*`, `overflow-anchor`, `will-change`) | **Shipped in 0.1.14**: `offset-*` (5 properties), `overflow-anchor`, and `will-change` are implemented (`overflow-anchor` and `will-change` export on `Box.Declared` for the host compositor). `timeline-scope` and `view-timeline-*` are stored and exported on `layout.Box`; a host computes progress. | Exported for hosts |
| Speech and aural CSS properties (19 properties: cue-*, pause-*, rest-*, speak, speak-as, voice-*) | **Shipped in 0.1.14**: parsed, normalized, and exported on `Box.Declared` for hosts; visual layout produces no audio synthesis. | Exported for hosts; no audio synthesis in this tree |
| 3D transform and perspective properties (4 properties: backface-visibility, perspective, perspective-origin, transform-style) | Implemented as a baked 2D matrix on each paint op. The host draws that matrix. Perspective foreshortens rotateY, preserve-3d composes before one flatten, and hidden backface zeroes a face turned away from the viewer. | Drawing-list matrix, not a page bitmap |
| Vendor aliases - Implemented slice A (5) | **Implemented** via `normalizeVendorPrefix` `internal/layout/style_cascade.go:1680` plus `display` value remaps at `internal/layout/style_properties.go:92` and value remaps at `internal/layout/style_cascade.go:1826` (`box-align`/`pack`/`orient`/`ordinal-group`). 5 new + 22 from Phase 69 = **27 total Implemented** (`TestWebkitPrefixAliases` `internal/layout/style_cascade_test.go:508`). List: `-webkit-box-align` -> `align-items`, `-webkit-box-flex` -> `flex-grow`, `-webkit-box-ordinal-group` -> `order` (N-1), `-webkit-box-orient` -> `flex-direction` (horizontal/vertical), `-webkit-box-pack` -> `justify-content` (justify->space-between), plus `display: -webkit-box` -> `flex` and `-webkit-inline-box` -> `inline-flex`. `-webkit-text-fill-color` is its own property (glyph color only, `internal/layout/text_color_alpha.go`), not an alias. | Phase 82 slice A [x] |
| Vendor aliases - group B (3) | **Implemented** - `-webkit-background-clip`, `-webkit-background-origin`, and `-webkit-background-size` remap to their unprefixed properties (`internal/layout/style_webkit_background.go`). | Matrix §2.1 |
| Next-72 leftovers (17) | **Not implemented** by choice. Borders-4 / Round Display drafts: the `border-clip` family, `border-limit` and `border-shape` and `border-boundary` (parent) now paint. `text-fit` (one plain-text line) and `shape-image-threshold` (url() float shapes) now run; `float-defer` moves floats between multicol columns, with no page deferral. `shape-inside` and `shape-padding` now carry the lite subset (`internal/layout/style_shape_inside.go`); Chrome has no BCD support, so this is no parity claim. | 87.4 / 87.6 / 87.7; matrix §2.1, §2.3, §5.5 |
| Vendor aliases - group C (14) | **Implemented.** The six `-webkit-mask-box-image*` aliases normalize onto `mask-border*`, and all eight `-webkit-mask*` aliases (including `-webkit-mask-composite`) share the mask group path. Host pixel replay still applies. | Matrix §2.1 |
| Vendor aliases - group D (20) | **Implemented.** `-webkit-backface-visibility`, `-webkit-perspective`, `-webkit-perspective-origin`, and `-webkit-transform-style` map to the 3D-to-2D paint path. The nine `-webkit-animation*` and five `-webkit-transition*` aliases map to the same host-facing metadata as their unprefixed properties. `-webkit-appearance` and `-webkit-user-select` are exported on `Box.Declared` for the host. | Matrix §2.1 |
| Vendor aliases - group E (4) | **Implemented.** `-webkit-text-stroke`, `-webkit-text-stroke-color`, and `-webkit-text-stroke-width` carry width and color on `Op.TextStroke`, and `-webkit-text-size-adjust` is exported on `Box.Declared` for the host. `-webkit-line-clamp` is not in the catalog. | Matrix §2.1 |

---

## How to use this list

- A row marked **Phase 22** or **Phase 23** is a ledger item, not a shipped
  date. Phase 23 (open-web / browser competition) stays deferred unless the
  roadmap is amended.
- **Not planned** means there is no active design; a future amendment would
  be required.
- **Partial** means a report-shaped subset exists; Chrome/layout-test
  parity is still out.

When behavior claims change, update this table together with
[fidelity.md](fidelity.md) and [compatibility-matrix.md](compatibility-matrix.md).
