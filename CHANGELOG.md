# Changelog

All notable changes to blinkless are recorded here. The project follows
semantic versioning. There is no `VERSION` file, and GitHub CI does not
compare tags to source version stamps.

The imported 0.1.x through 0.2.x changelog entries predate this repository
and are not listed here.

## Unreleased

### Added
- `layout.Options.Previous` and `Display.ReuseCounts`. A layout that gets the last display of the same page copies the subtrees and table cells that did not change, moved or recolored where needed, and lays out the rest. The result is the one a layout from nothing gives.
- `display: contents`. The element has no box, and its children and generated content take part in the layout of the parent, in block, inline, flex, grid, table and multi-column layout.
- CSS nesting: style rules inside style rules, `&`, and `@media`, `@supports`, `@container` and `@layer` inside a style rule. Such rules were dropped before, with the declaration after them.

### Fixed
- Escapes in selectors are decoded, so class names such as `md:flex` and `w-1/2` match. An escaped quote no longer loses the whole style sheet.
- Rules inside `@layer` beat the browser defaults, so a reset in a layer takes effect.
- `currentColor` in the paint attributes of an inline SVG is the element's color instead of black.
- Elements with the `hidden` attribute and dialogs without `open` are not displayed, and an open `dialog` is a block.
- The `background` shorthand resets the longhands it does not name, so `background: none` clears an earlier `background-color`. Values without a color or image, such as `background: 0 0`, are accepted.
- A `box-shadow` layer with a fully transparent color paints nothing instead of opaque black.
- Bare text in a flex container no longer repeats the container's shadow, gradient, outline, opacity, filter or mask.
- Logical and physical `margin`, `padding` and inset sides compete by cascade order instead of the physical one always winning.
- A math function that gives a negative padding clamps to zero, and a plain negative padding is dropped.
- `color-scheme: light dark` paints the light scheme, the preference `prefers-color-scheme` reports, instead of the dark one.
- `:any-link` matches like `:link`; it used to match nothing.
- `input`, `select`, `textarea`, `meter` and `progress` keep their face and text with a flex or grid `display`. They were laid out as empty containers.
- `margin: auto` centers a box that `max-width` alone keeps narrower than its container.
- Viewport units (`vw`, `vh`, `vmin`, `vmax` and their `sv`, `lv` and `dv` forms) work in every length, and `vh` inside `calc()` always measures the height of the viewport.
- `margin: auto` centers a block-level `img` or `svg`, and a block-level `svg` keeps its left margin.
- An SVG file used as an image takes its size from its `width` and `height`, not from its `viewBox`.
- `initial`, `unset` and `revert` reset the position, border, background and color of an element, where they gave wrong values.
- The padding of an image in a line is room around the picture, instead of stretching it.
- The width and height of a button include its padding and border.
- `white-space: nowrap` keeps images and inline-blocks on one line, not only words.
- Floats and other boxes that fit their content count the `min-width` of an inline-block, blocks inside one, and all items of a flex row.
- Text beside a float ends at that float, also when a later float of the same side sits below it.
- Media and container size queries accept lengths written with `calc()`, `min()`, `max()` and `clamp()`.
- `url()` addresses written with CSS escapes, such as `\"` in an inline SVG, are read.
- Boxes, flex items and table columns sized by their content no longer make room for absolutely positioned descendants.
- Boxes sized by content with `white-space: nowrap` no longer count collapsed spaces and line breaks.
- Boxes sized by their content make room for the `min-width` of the boxes inside.
- `inline-flex` boxes are as wide as their items and the gaps between them.
- `initial`, `unset` and `revert` on `top`, `right`, `bottom`, `left` and `inset` mean `auto`, not 0.
- `position: fixed` boxes without offsets stay where they would be in the flow, not in the corner of the viewport.
- A `var()` in `margin`, `padding`, `inset`, `border-width`, `border-style` or `border-color` can stand for several sides.
- `auto` grid columns take the width of their content before free space is shared, and stay that wide when `justify-content` places the rest.
- Boxes sized by their content are as wide as all the columns of a grid inside, not as its widest item.
- The margins of images, SVGs and checkboxes count in the width of boxes sized by their content.
- A flex row aligns and stretches its items in the height that `min-height` gives it.
- `inline-flex` and `inline-grid` boxes line up with the text beside them by the baseline of their first item.
- Floats and positioned boxes that hold an image are as wide as all their content, not as the image.
- An `li` whose `display` is not `list-item` no longer has a marker.
- An `[id]` selector in a style sheet no longer turns off the sharing of matched rules between elements.
- Selectors that end in `:root`, `:is()` or `:where()`, and those that need a class on an ancestor, are tried on far fewer elements.
- Pages with `@container` rules reuse matched rules and styles in the passes that follow the first.
- Bare text in a grid or inline-grid is painted and sized as a grid item. It was skipped, and
  an inline-grid holding only text shrank to its padding.
- An `a` element without an `href` is no longer blue and underlined.

## 0.2.4 (2026-12-27)

### Added
- `layout.StickyViewInto(dst, display, scrollX, scrollY, viewportW, viewportH)` to project sticky elements into a reusable `*layout.Display` buffer without per-scroll allocations.
- `data-bl-viewport-top` attribute on page containers so a host painting a top toolbar can offset the viewport top edge for `position: fixed` boxes.

### Changed
- Capped CJK fallback font memory, pruned dead style match-cache candidates, shared identical style match results, and skipped unnecessary text copies.
- Collected generated-content counter environments in a single pass.
- Batched paint-only patches rebuild each ambiguous ancestor's text once per batch instead of once per patched element.
- Text measurement skips small-caps run allocation when small caps are off, and fixed-width flex items skip content measurement when their minimum size cannot exceed their base size.

### Fixed
- `opacity: 0` renders invisible instead of opaque.
- Inline SVGs preserve their `viewBox` aspect ratio and resolve percentage dimensions against their container.
- Paint-only relayout patches refresh descendant box text via subtree splicing when child boxes change.
- Wrapped flex items are measured as they are laid out for accurate cross-axis heights.
- System font fallback supports Indic, Thai, and emoji scripts, and joined runs are sized by their shaped advance.
- CSS Grid area parsing, track sizing, placement, and absolutely positioned grid children are handled more accurately.
- Tables clamp min/max widths and cap percentage column widths at the table width.
- Absolute and fixed positioned elements establish a block formatting context (BFC).
- Unresolved `mask-image` descriptors are skipped, `background-position` keywords are accepted in either order, and counters declared on `::before` and `::after` are counted.
- Additional cascade, media preference, `calc()`, `currentColor`, and `transform` fixes.

## 0.2.3 (2026-12-25)

### Added
- `layout.Options.HostRoundedBackgrounds` for painters that clip `border-radius` on image ops themselves. Off by default.
- `DisplayOp.ImageDigest()`.

### Changed
- Rounded background masks are cached and clipped at the corners only; `isArabicRune` has a fast path.
- `CloneResultForBatch` shares read-only image bytes.

### Fixed
- Blank runs are kept under `white-space: pre` and `pre-wrap`.
- A flex item's percentage `max-width` is resolved once.

## 0.2.2 (2026-12-23)

Work after tag `v0.2.1`, across 20 merged pull requests (PR #84 through PR #103), covering 147 commits (116 non-merge commits, 357 files changed, +26,988 / -2,566 lines). All exported Go API changes are additive; no exported symbol was removed or had a signature break.

### Breaking changes and migration
- **Table cells are vertically centred by default (PR #91).** `thead`, `tbody`, and `tfoot` default to `vertical-align: middle`, and `tr`, `td`, and `th` inherit it, matching Chrome. Text in a cell shorter than its row moves down from the top; add `td, th { vertical-align: top }` to restore the old look. `display: table-cell` outside a `<table>` is unchanged.
- **Bare paths and quoted strings are rejected as image sources (PR #88).** `background-image`, `border-image-source`, `mask-image`, and `mask-border-source` require a CSS function such as `url()` or a keyword. Replace bare paths like `background-image: a.png` with `url(a.png)`. `var()` cannot sit inside `url()` or concatenate fragments into a `url()`.
- **Stylesheet `url()` resolution and remote sheet filtering (PR #86, PR #88).** `url()` in a linked or imported stylesheet resolves against that stylesheet and reaches `layout.Options.Images` already resolved; a relative `url()` inside a custom property resolves against the sheet that uses `var()`. Remote stylesheets keep only `http`, `https`, `data:`, and `#fragment` addresses (local `file:` and relative paths are dropped).
- **WOFF2 `@font-face` security policy relaxed (PR #85, PR #94).** Local files, `data:` URLs, and `http(s)` WOFF2 fonts (including CFF/OTTO outlines) now decode under the normal loader policy and a 128 MiB per-document decoded `@font-face` byte budget (`data:` TTF, OTF, and WOFF1 remain refused). Review `documentation/THREAT-MODEL.md` if rendering untrusted HTML.
- **Layout shifts from Chrome parity fixes (PR #84-#103).** Real `::before`/`::after` boxes, preserved block bottom margins before text, first/last-child margin collapsing through parents, `<table>` horizontal/auto margins, CSS/HTML table and cell widths and heights, hanging trailing spaces, trailing `<tfoot>` rows, translucent text alpha, and right-to-left block/table/list layout change box geometry and page breaks in documents that exercise them.
- **WASM drawing-list upright expansion (PR #98).** `bindings/wasm` expands upright vertical CJK runs into one horizontal `text` entry per glyph (`Display.ExpandUprightText()`), so WASM op counts are no longer 1-to-1 with native ops for upright runs.

### Added
- **Full WOFF2 `@font-face` support and public decoder (PR #85, PR #94).** Reverses WOFF2 `glyf`/`loca` and `hmtx` transforms (`internal/fonts/woff2.go`, `internal/fonts/woff2_glyf.go`), converts CFF (`OTTO`) outlines to TrueType (`internal/fonts/cff.go`, `internal/fonts/cff_parse.go`), accepts WOFF2 from local files, `data:` URLs, `http(s)` sources, and `css.Options.FontPaths`, caps decoded `@font-face` output at 128 MiB per document, and exports `css.DecodeWOFF2(data []byte) ([]byte, error)` (`css/woff2.go`).
- **Stylesheet and font diagnostics (PR #85).** Added `css.Options.Log` (`io.Writer`, carried across `css.Relayout`) to report refused or undecodable stylesheets and `@font-face` sources (`css/css.go`, `css/relayout.go`).
- **UAX #9 Unicode bidi and right-to-left layout (PR #100, PR #102, PR #103).** Multi-line Hebrew and Arabic paragraphs break lines in logical order and reorder each line via UAX #9 (`golang.org/x/text` promoted to direct dependency); `dir` sets `direction`; `<bdo dir>` and `unicode-bidi: bidi-override` work for LTR and RTL; brackets mirror; isolates stay neutral; Arabic words shape to their joined width in both PDF and image output; `text-align: start`/`end` follow `direction`; RTL tables lay columns right to left; RTL lists indent via `padding-inline-start: 40px`; RTL `text-indent` indents from the right; fixed-width blocks/tables/multicol boxes in RTL containing blocks resolve over-constrained margins from the right (CSS 2.1 section 10.3.3); RTL ordered markers render visually (`.1`, `.2-`).
- **CSS footnote model (PR #100).** Added footnote calls, markers, and bodies (`internal/layout/footnote_flow.go`, `internal/layout/footnote.go`) and exported `DisplayOp.FootnoteCall() (int, float64)`.
- **Vertical and sideways writing modes (PR #85, PR #94, PR #96, PR #98, PR #99, PR #100).** Added `writing-mode: sideways-rl` and `sideways-lr`, column wrapping for `vertical-rl`/`vertical-lr`, upright CJK and upright Latin (`text-orientation: upright`), `vert` GSUB glyph forms respecting `lang`, `font-language-override`, and `font-feature-settings: "vert" 0`, `text-combine-upright`, vertical ruby, vertical `text-justify: inter-character`, vertical `shape-outside` floats, and exported `layout.UprightGlyph`, `layout.UprightGlyphs`, `layout.UprightCells`, `(*layout.Display).ExpandUprightText()`, `DisplayOp.UprightText()`, `PrintBox.WritingMode`, and `(*fonts.Font).HasVerticalMetrics`/`Vertical`/`VerticalFor`/`HasVerticalForm`.
- **Host painter and pagination APIs (PR #85, PR #93, PR #94, PR #100, PR #101, PR #103).** Added `layout.Options.HostFilters`, `layout.Options.InsideBorders`, `layout.Options.KeepProjection`, `PrintBox.IsTfoot`, `PrintBox.RepaintBackground`, `PrintBox.BorderRight`, `DisplayOp.TextFlatAlpha()`, `DisplayOp.IsCanvasFill()`, and `DisplayOp.MarkerShape()` (vector shapes for `disc`, `circle`, and `square` list markers).
- **Table backgrounds, `<mark>`, and `::placeholder` (PR #94, PR #100).** Gradient and image backgrounds paint on tables, row groups, rows, and cells; `<mark>` is highlighted and inline background colors paint in vertical text; `::placeholder` and `::-webkit-input-placeholder` selectors parse and paint grey placeholders on inputs and textareas.

### Changed
- **Default table cell alignment and baseline metrics (PR #91).** Table cells inherit `vertical-align: middle` from row groups; HTML `valign` attribute works on row groups, rows, and cells; `vertical-align: inherit` and `revert` work; inline-block-only cell lines take the cell's line height; inline-blocks align on their text baseline during measurement as well as paint; percentage cell widths apply in `width: auto` tables; spacer-only and trailing spacer rows keep their height (`internal/layout/table_defaults_test.go`).
- **`<hr>` styling and `inset`/`outset` borders (PR #102).** `<hr>` lays out as a regular block with Chrome UA defaults (`color: gray`, `border: 1px inset`, `margin: 0.5em auto`) and legacy HTML hints (`color`, `noshade`, `size`, `width`, `align`). `border-style: inset` and `outset` paint shaded borders on any element.
- **Direct dependency allowlist updated to three modules (PR #100).** Promoted `golang.org/x/text v0.45.0` from `// indirect` to direct in `go.mod` for UAX #9 Unicode bidi reordering alongside `github.com/go-text/typesetting` and `github.com/tdewolff/canvas`.

### Fixed
- **Real boxes for `::before` and `::after` and inline absolute positioning (PR #90, PR #92).** `::before` and `::after` generate real layout boxes (block, inline-block, table, flex, grid, float, clear, absolute/fixed, `content: ""`, `content: var(...)`, and anonymous rows/cells on tables/row-groups/rows); generated content renders once per mixed block; `position: absolute`/`fixed` elements no longer split inline lines and retain their margins; `position: relative` inline elements act as containing blocks.
- **Tables and `<tfoot>` (PR #84, PR #89, PR #92, PR #94, PR #100, PR #101).** `<tfoot>` / `table-footer-group` rows render after body rows (with `thead` first and body `rowspan` stopping before `<tfoot>`); non-`<table>` elements with `display: table` get table layout; CSS `height` on `<table>`/`<tr>`/`<td>`/`<th>` acts as minimum height; HTML `width`/`height` attributes work; `width` and percentage `colspan` widths apply in `width: auto` and fixed/definite tables; `table-layout: fixed` distributes percentage/point/auto remainders and `content-box` padding/border like browsers; vertical `<td>` cells size their row; empty-sized-box cells and empty heighted `<tr>` spacers keep height; adjacent `display: table-cell` boxes share an anonymous table; collapsed rows share borders without double-counting explicit cell widths; columns inside table cells do not break at page edges.
- **Margin collapsing and spacing (PR #90, PR #92, PR #93, PR #94).** Preserved block bottom margins before text; first-child top margin and last-child bottom margin pass through parents without blocking edges (contained by flex/grid items, absolute boxes, fieldsets, and multicol); empty blocks self-collapse; negative and mixed-sign sets collapse per CSS; `<table>` honors `margin-left`, `margin-right`, and `auto` margins; grid items, shrink-to-fit widths, pinned absolute auto-centering, floats, clearance, `overflow: clip`, and empty inlines match browsers.
- **Multi-column layout and floats (PR #84, PR #86, PR #87, PR #88, PR #92, PR #95, PR #96, PR #97, PR #98, PR #99, PR #100).** Multicol overflow moves to extra columns or rows instead of dropping; `row-gap` separates wrapped multicol rows; floats preserve following text, fragment tall text/images/chrome across columns, keep wrapping down to the float bottom, and drop phantom measured backgrounds inside table cells; `overflow` on multicol containers no longer clips later columns; mid-page multicol paginates and balances the last page; fixed-height, `max-height`, and continuous-canvas (image) multicol containers split paragraphs/lists/floats and honor orphans/widows; column borders stay whole at cuts; column rules keep `rgb()`/`rgba()`/`hsl()` alpha, shorthand/longhand order, `double`/`groove`/`ridge`/`inset`/`outset` styles, and column caps; multi-column page-foot fitting keeps lines that fit.
- **Vertical text, CJK line breaking, and line wrapping (PR #92, PR #95, PR #96, PR #98, PR #99, PR #100, PR #102).** Vertical and sideways runs stay inside their line box; vertical text flows `::before`/`::after`, inline-blocks, images, relative spans, floats, and form controls; CJK breaking follows Chrome kinsoku rules (`keep-all`, `strict`, `loose`); collapsible trailing spaces hang past the line edge (including in `wrap-inside: avoid` and RTL lines); `line-clamp` ellipsis fits inside the line; `<br>` on empty lines leaves a blank line; `text-box` trimming reaches nested first/last blocks and trims only outer lines across `<br>`; missing non-Latin1 glyphs measure with `'?'` width to avoid overflow; `letter-spacing` no longer splits Arabic joins.
- **Lists and form controls (PR #97, PR #98, PR #99, PR #100).** Wide list markers hang into the margin; list numbering follows `<ol start>`, `<ol reversed>`, `<li value>`, wrapped `<li>`, `type`, `counter(list-item)`/`counters()` with counter styles, and `decimal-leading-zero`; nested `ul`/`ol`/`menu`/`dir`/`dl` margins and bullets match Chrome. Text inputs, textareas, ranges, buttons, submits, resets, progress, meter, closed `<select>` (selected option + arrow), and `multiple`/`size` list boxes get Chrome intrinsic sizes and painting, keeping physical edges in vertical text.
- **Color, paint, gradients, masks, flex, and projection (PR #88, PR #92, PR #93, PR #94, PR #100, PR #101).** `color` and `-webkit-text-fill-color` alpha apply to text, bullets, controls, decorations, and `currentcolor` strokes; translucent borders/decorations/strokes stay translucent; `-webkit-text-fill-color` no longer paints borders or outlines; inline boxes paint `background-image`; each background layer keeps its `repeat`/`position` and follows `border-radius`; gradient stops with spaces in `rgba()`/`hsl()` keep their color; clipped gradient text preserves tint and translucent outline color; upright vertical text gradients align to their column; `list-style: var(--c) inside` keeps the image; `-webkit-mask-box-image` keeps the center `fill` slice; `mask-border-repeat: space` tiles fill frame thickness; flex `min-width`/`max-width` respect `box-sizing`; perspective images no longer fail `FinalizeDisplayOps` and projected text `GlyphBasis` uses run endpoints and midpoint height; `css.Apply` warnings drop the `object 0:` prefix.

## 0.2.1 (2026-12-21)

Work after tag `v0.2.0`, in PR #77, PR #78, PR #79, PR #80, PR #81, PR #82, and PR #83 (26 commits, 20 non-merge commits, 94 files changed).

### Breaking changes
- **`shape-rendering: crispEdges` SVGs** render at one pixel per CSS pixel with binary alpha and default `image-rendering: pixelated` (PR #78).
- **`appearance: none` and `-webkit-appearance: none`** on `<input type="range">` hide the painted track while keeping the range thumb (PR #82).

### Added
- **Seven UI properties through `Box.Declared` (PR #82).** Implemented `appearance`, `caret-color`, `cursor`, `pointer-events`, `resize`, `touch-action`, and `user-select` (`internal/layout/declared_ui.go`), completing the CSS catalog at 785 implemented rows with 0 partial, 0 unsupported, and 0 intentionally ignored.
- **`page` marked implemented and `text-spacing-trim` / `crispEdges` (PR #78).** Added `text-spacing-trim: normal` and `trim-all` for adjacent fullwidth punctuation, `svg.WantsCrispEdges` for crisp SVG shapes at any zoom, SVG marker `auto-start-reverse`, percentage image heights against containing blocks, and stretched definite-height grid auto rows.
- **Pagination memory options (PR #79).** Added `layout.Options.SkipBoxes` and `layout.Options.PaginationVisitor` (with `PaginationMeta.Count`) to eliminate per-box heap allocations for paginating hosts.
- **Lightning CSS parse benchmark harness (PR #81).** Added `tools/benchmarks` and `documentation/benchmarks.md`.

### Fixed and performance
- **Hairline gradient bands and triangle emphasis marks (PR #80).** Supersampled 4 points per pixel along gradient lines (`internal/layout/gradient.go`) and drew triangle paths for `text-emphasis-style: triangle` (`internal/layout/inline_paint.go`).
- **Faster CSS selector parsing (PR #81).** Recorded selector tokens as source ranges and skipped plain bytes via lookup tables (20% to 29% faster parsing, 49% fewer allocations on Bootstrap 4.6.2).
- **Lazy ancestor text for batched paint-only patches (PR #83).** Spliced changed text lazily in `internal/layout/relayout_subtree.go` (4.79 ms to 3.31 ms on a 4,000-row table 3-element patch).
- **Documentation sync (PR #77).** Synced documentation, changelog, and site version pin with `v0.2.0`.

## 0.2.0 (2026-12-14)

Work after tag `v0.1.15`, in PR #69, PR #70, PR #71, PR #72, PR #73, PR #75,
and PR #76 (including `v0.1.16-allocfix.1` through `v0.1.16-allocfix.3`).

### Breaking changes
- **`DisplayOp.ZIndex` is now `int32`** (was `int`). Convert wider `int` values
  to `int32`.
- **Minimum Go version bumped to `1.26.12`** (was `1.26.1`).
- **`file:` subresources are blocked from `http:` and `https:` document bases**
  (`internal/load/load.go:1617-1619`).
- **Loader cookie jar removed.** `internal/load` no longer keeps or forwards
  cookies between fetches or across redirects (`internal/load/load.go:585`).
- **Non-base64 `data:` URLs preserve literal `+`** (matching RFC 2397; use
  `%20` for spaces).
- **`Display.Width` and `Display.Height` clamp to `math.MaxInt32`** on oversize
  canvases.
- **Cascade and layout alignment with browsers:** rigid flex items
  (`flex-grow: 0`) do not stretch into free space; later stylesheets win
  equal-specificity ties across sheets; `@import ... layer()` keeps imported
  rules inside the named layer; `:disabled`, `:enabled`, and `:focus-within`
  now match; negative `font-size` and mismatched override element IDs return
  errors instead of silently applying.

### Added
- **Opt-in pagination exports for PDF backends (PR #76).** Setting
  `layout.Options.IncludePagination` populates `Display.Pagination`
  (`PaginationMeta`, `PrintBox`) and `Display.AnchorVisible`
  (`AnchorVisiblePair`) with box-tree op ranges, break rules, named pages,
  table/thead flags, `WKTarget`, sticky IDs and insets, overflow, callout
  chrome, and bookmark fields. Off by default so image-only callers pay zero
  extra allocation.
- **Document metadata and `@page` rules (PR #76).** Added
  `html.Document.Title()`, `html.Document.Lang()`, and
  `css.Document.PageRules()` (`PageStyle`, `PageRule`, `PageMarginBoxes`), plus
  `css.Options.ViewportWidthPt`, `ViewportHeightPt`, `PageBoxViewport`,
  `layout.Options.NormalLineHeightRatio`, `layout.BgFixedInfo`, and
  `layout.DisplayWordSpacing`.
- **Public host options (PR #75).** Exposed `BaseURL`, `Fetch`, `FontPaths`,
  and `RestrictNetwork` on `css.Options`, plus `Zoom` and `NoBackground` on
  `layout.Options`. All options carry across `css.Document.Relayout`, and
  `ScanFontDirs` accepts individual font files in addition to directories.
- **`layout.Box.Margin` and `layout.Box.Padding` (PR #69, closes #68).** Each
  is the computed spacing of the element in CSS pixels, ordered top, right,
  bottom, left. An auto margin reads as 0. After an element override the
  overridden element reports the override it was laid out with. A hover or class
  patch that changes only margin or padding no longer takes the paint-only
  path, which reused the kept boxes and would have left the old spacing in
  place (`internal/layout/relayout_subtree.go`, `sameBoxSpacing`). Tests:
  `layout/box_spacing_test.go`.
- **`layout.RelayoutElementsWithOverrides` and `ErrPartialRelayout` (PR #69).**
  Applies the property overrides of several elements together and places the
  containing block once, so two elements that share a block keep their
  overridden sizes, where two `RelayoutElementWithOverrides` calls leave only
  the second one. Containing blocks that do not nest are patched one after the
  other, and one that nests in another merges into it. Targets and values are
  validated before the first block is built. A build-time failure after an
  earlier block was patched returns the patched display with an error that
  wraps `ErrPartialRelayout`. Tests: `layout/relayout_elements_override_test.go`.
- **Text fill tint (PR #69).** `Op.SetTextFillTint(r, g, b, mix)` and
  `Op.TextFillTint()` let a host recolor the gradient or image paint of a text
  run (`TextFillImage`) toward a color without touching the shared image bytes.
  The tint is part of the op comparison (`SameExtra`). The host applies it when
  it draws the image. Fill layer only; `TextStrokeFillImage` is not tinted.

### Fixed
- **Hostile-input hardening and 42 review follow-ups (PR #70, PR #71).** Removed
  quadratic HTML/CSS/SVG/layout paths, added 64 MiB limit to `markup.Parse`,
  capped `var()` resolution and `offset-path` at 64 KiB, enforced the 1M
  rule/selector/declaration cap during parsing, added composite-glyph budgets
  (4,096 components, 65,536 points), capped `css.Apply` fetched bodies at 32
  MiB, blocked `file:` subresources from `http(s)` bases, removed the loader
  cookie jar, and added wall-clock deadline checks in WASM busy loops.
- **Restyle and layout allocate as little as before the cascade work.** Four
  per-call costs added in the cascade and stacking-context commits are gone.
  `colorSchemeHasDark` walks the value in place instead of lowering it and
  splitting it into a slice. The stacking-scope stack opens with room for 32
  scopes instead of growing from nil on every layout. `css.collect` no longer
  captures its whole options struct in a closure, which put the struct on the
  heap even when no `PageBoxViewport` was set. An element with no visible
  column rule keeps the shared initial columns group instead of copying it to
  record its text color. A click redraw in ownframe drops from 219 to 208
  allocs/op (the pre-cascade stack: 209) and `CSSApply` is back to 18.
- **Plain text no longer builds a feature string per run.** Since the shaping
  hints landed, `kernTextWidth` asked `textShapingFeaturesRequested` for every
  style whose font-kerning is not `normal`, and that answered by building the
  whole OpenType feature string: a map, a builder and three `strings.Fields`
  slices per text run. A redraw of a large page went from 2,219 to 12,900
  allocations per op. The check now returns false straight away when none of
  the variant properties or font-feature-settings is set, and the full string
  is built only when one is (`internal/layout/text_kerning.go`). Tests:
  `internal/layout/text_shaping_features_test.go` holds the early exit to the
  full computation and requires zero allocations for a default style.
- **A patched element keeps its paint order among positioned elements.** A
  hover or class patch lays out one element on its own and splices its ops into
  the full layout's. The patch numbered its positioned ancestors from one, so a
  row inside a fixed sidebar got a lower `PositionedSeq` than the sidebar's own
  background and painted underneath it: the row vanished on hover. A full
  layout now numbers positioned elements 256 apart and records the numbers on
  each box. A patch reuses its ancestors' numbers and numbers its own subtree
  one apart inside the gap after its base, so the spliced ops sort after every
  earlier untouched element and before every later one, even when the subtree
  gains or loses positioned elements such as a tooltip
  (`internal/layout/blend_group_scope.go`,
  `internal/layout/relayout_ancestor_paint.go`). Tests:
  `layout/relayout_positioned_seq_test.go`.
- **`box-decoration-break: slice` cuts at the line breaks.** A wrapped inline
  now keeps its start padding and border only on its first fragment and its
  end padding and border only on its last. A cut edge loses its border and its
  rounded corners, and the line breaker measures the reduced widths. Before,
  slice painted the full chrome on every fragment, the same as `clone`. The
  start edge is the right edge under `direction: rtl`
  (`internal/layout/inline_slice_chrome.go`). Tests:
  `layout/box_decoration_slice_test.go`.
- **A clip-path that clips everything no longer opens a mask group.** An
  element whose clip-path has no area (`inset(50%)`, `circle(0)`, a degenerate
  polygon) paints nothing, so its ops are now deactivated and its group
  markers removed at pop time. A blend mode, filter or backdrop filter on the
  same element keeps its group. This keeps a visually-hidden label inside a
  fixed or z-indexed band replayable by painters that cannot buffer a masked
  group across it (`internal/layout/clip_path_empty.go`). Tests:
  `layout/clip_path_empty_test.go`.
- **Blurred box-shadow layers stay circular.** `stampOneOpRadiiY` overwrote the
  Y radii of every chrome fill with the box's, so a layer whose X radius had
  grown by its blur expand became elliptical. An op that already carries Y
  radii keeps them (`internal/layout/border_radius.go`). Tests:
  `layout/box_shadow_circular_test.go`.
- **`rule-visibility-items` sets both axes.** The shorthand only reached the row
  axis. It now expands to `column-rule-visibility-items` and
  `row-rule-visibility-items` (`internal/layout/style_gap_rules.go`). Tests:
  `layout/rule_visibility_shorthand_test.go`.
- **A visible overflow axis clips when the other axis does.** `overflow-x:
  hidden` alone now clips y too, as css-overflow-3 computes visible to auto;
  `clip` does not force it (`internal/layout/overflow_clip.go`).
- **`text-emphasis-position` accepts a side keyword.** `under left` and `left
  under` are valid (`[ over | under ] && [ right | left ]?`)
  (`internal/layout/style_decoration_valid.go`). Tests:
  `layout/text_emphasis_position_test.go`.
- **No allocations for boxes without headings (PR #73).** `addHeadingKeeps`
  built the heading group tables for every box with children, so a 1,000-row
  list paid about one extra allocation per row on each layout, and class and
  attribute patches went from about 140 to about 1,140 allocations. It now
  builds them at the first heading, so boxes without one allocate nothing
  (`internal/layout/pagebreaks.go`). Test:
  `TestAddHeadingKeepsNoHeadingsAllocatesNothing`.
- **`css.Apply` no longer sets up HTTP/2 when it fetches nothing (PR #73).**
  Apply closed its loader's idle connections on every call. On a client that
  never dialed, that still made `net/http` configure HTTP/2 on the transport,
  so `css.Apply` cost about 13 allocations and 650 ns more per call. The loader
  now records that a connection was dialed and skips the close otherwise
  (`internal/load/load.go`). Test: `TestCloseIdleConnectionsSkipsUnusedClient`.

### Changed
- **Toolchain and dependencies (PR #72).** Bumped `go.mod` to `go 1.26.12` and
  upgraded `github.com/go-text/typesetting` (`v0.3.4` -> `v0.3.5`),
  `github.com/tdewolff/canvas`, `golang.org/x/image` (`v0.43.0` -> `v0.49.0`,
  fixing `GO-2026-6222`), `golang.org/x/net`, `golang.org/x/text`, and
  `github.com/andybalholm/brotli`. Direct module allowlist is unchanged.

## 0.1.15 (2026-12-06)

Work after tag `v0.1.14`, in PR #65 and PR #66. Full release note in
`plans/v0.1.15/PR/release-v0.1.15.md`.

### Changed
- **Frontend release and CSS catalog sync.** The site now identifies Blinkless as
  `v0.1.15` (`frontend/src/data/properties.ts:8-14`). Its catalog page reads
  property rows and calculates the displayed counts from the exported catalog
  (`frontend/src/components/Documentation.tsx:15-20,293-298`). The checked
  catalog has 785 rows, with 777 implemented, 0 partial, 0 unsupported, and 8
  intentionally ignored (`scripts/css-catalog-map.py:781-784`).

### Fixed
- **Parallel SVG tests use the Canvas lock.** Production rasterization holds
  `canvasSem` while it rewrites SVG input (`internal/svg/raster.go:389-417`).
  The parallel tests now take the same lock around `emulatePresentation`
  (`internal/svg/present_test.go:10-16`), preventing test calls from
  overlapping while Canvas uses shared path state. This changes test
  scheduling only; engine behavior and API are unchanged.

## 0.1.14 (2026-12-06)

Work after tag `v0.1.13`, merged in PR #63 and PR #64. Full release note in `plans/v0.1.14/release/v0.1.14.md`.

### Added
- **All 89 remaining unsupported CSS properties are implemented (`internal/layout/declared_*.go`, `internal/layout/draft_layout.go`, `internal/layout/flex_lines.go`).** The catalog moves from 688 to 777 implemented rows, with 0 partial, 0 unsupported and 8 intentionally ignored (`testdata/css/catalog/properties.json`, `documentation/compatibility-matrix.md`). Each property parses, normalizes, inherits where the spec says so, and is exported on `Box.Declared`. Scroll, snap, overscroll and scrollbar properties (34, `declared_scroll.go`), speech and aural properties (19, `declared_speech.go`, with `cue`, `pause` and `rest` shorthand expansion), rhythmic sizing and line grid (9), draft sizing values (4) and MathML layout (3) are exported for a host; the engine has no scroll viewport, speech synthesis, rhythm snapping or MathML layout. `flex-line-count` caps flex lines in the engine, and `math-depth` resolves parent-relative arithmetic. The plan is `plans/v0.1.14/`.
- **SVG fill and stroke draft extensions are painted (`internal/svg/paint_ext_*.go`, `internal/layout/svg_paint_ext.go`).** `stroke-align` and `stroke-alignment` (inner and outer strokes on closed shapes), `stroke-dash-justify`, `stroke-dashadjust`, `stroke-dash-corner` and `stroke-dashcorner`, and the `fill-` and `stroke-` `origin`, `position`, `repeat` and `size` longhands for gradient paints now change pixels, by rewriting shape geometry before canvas parses the SVG (canvas has no `clipPath`, `mask` or general pattern tile). The catalog `limitations` text and `documentation/deferred.md` say which cases paint.
- **`fill-break` and `stroke-break` paint on SVG text (`internal/svg/text_outline_break.go`, `internal/layout/svg_paint_ext.go`).** A `<text>` with several text chunks (a tspan with its own `x` or `y` starts a new line) and a `url(#id)` gradient `fill-image` or `stroke-image` now places the gradient by break: `bounding-box` (the initial value) is one gradient over the union of all lines, `slice` lays the lines end to end in one strip so each line takes the next slice, `clone` gives each line a whole copy. A shape has one fragment, so a break changes nothing there. HTML text is painted separately, see the entry below.
- **`fill-image`, `fill-color`, `stroke-image`, `stroke-color` and the breaks paint HTML text (`internal/layout/text_fill.go`, `internal/layout/inline_paint.go`).** A CSS gradient `fill-image` (linear, radial or conic, repeating or not) paints the glyphs of an element's text, and a gradient `stroke-image` paints its `-webkit-text-stroke` outline. `fill-break` and `stroke-break` place the gradient over the lines a wrapped paragraph breaks into: `bounding-box` (the initial value) is one gradient over the union box of all lines, `slice` lays the lines end to end in one strip, `clone` gives each line a whole gradient. `fill-color` recolors the text, and `stroke-color` the outline, when no ordinary `color` or `-webkit-text-stroke-color` is closer. The public display list gains `DisplayOp.TextFillImage` and `DisplayOp.TextStrokeFillImage` (`layout/displaylist.go`): an `OpImage` op in canvas points that holds the gradient PNG and the rectangle it covers, stored relative to the text op so a host can move the op without recomputing it. A run with no gradient answers false, so a host that never asks paints the flat color as before. `fill-image` and `stroke-image` now also accept a CSS gradient as a `<paint>` (an SVG shape keeps its color, since the rasterizer has no use for one). `TextColorWins` joins the inline text style group to record the nearest `color` rule.
- **`fill-image` and `stroke-image` paint a color or a `url()` image on HTML text, and `text-shadow` no longer splits a gradient group (`internal/layout/text_fill.go`, `internal/layout/inline_paint.go`).** A plain color (or `none`) as the first item of `fill-image` is a flat paint: it recolors the run like `fill-color`, under the same rule that an ordinary `color` closer to the text wins, and it layers above `fill-color` on one element; `stroke-image` does the same for the `-webkit-text-stroke` outline. A `url(...)` raster or SVG image is loaded through the resolver and decoder `background-image` uses (a host with no `Options.Images` loads nothing, and `url(#id)` is skipped) and rides on the run as the same `TextFill` as a gradient, so `DisplayOp.TextFillImage` and `TextStrokeFillImage` return it with `IsJPEG` set for a JPEG; it is placed per `fill-break` and stretched to that rectangle unless a sizing longhand is set (see the next entry). A `url()` that does not load paints its optional fallback color (`url(x) #rrggbb`) or the run color. The `text-shadow` copies of a run are marked on the op and skipped when runs are grouped, so one gradient rectangle spans every line of a shadowed paragraph, and the shadows stay the plain shadow color.
- **`fill-repeat`, `fill-size`, `fill-position` and `fill-origin` (and the `stroke-` twins) apply to a `url()` image or gradient on HTML text (`internal/layout/text_fill_tile.go`, `internal/tilelayout`).** The positioning area is the `fill-break` rectangle of the fragment (bounding-box, slice or clone). Every origin keyword means that rectangle, except `stroke-box`, which grows it by half the text stroke width when the run has a stroke. `fill-size` is `auto` (natural size of a `url()` image, the whole area for a gradient), one or two lengths or percentages, `cover` or `contain`; `fill-position` takes keywords, lengths, percentages and edge offsets; `fill-repeat` takes `repeat`, `no-repeat`, `repeat-x`, `repeat-y`, `space` and `round`. The tiles are composed into the PNG that `DisplayOp.TextFillImage` and `TextStrokeFillImage` return (one pixel per CSS px, composed over the flat color of the run, so a glyph the tiles do not reach keeps its color as CSS paints `fill-color` under `fill-image`), so a host needs no tiling of its own. A run that sets none of size, position and repeat keeps the stretched image. Only the first layer of a list paints. More than 16384 tiles, an invalid value or an image that does not decode leaves the stretched image. The SVG tile math (size, repeat modes, position) moved to the shared `internal/tilelayout`, which `internal/svg/paint_ext_tile.go` now calls with the same 400-tile cap and unchanged results.
- **Color alpha on text and SVG paints, and a new `DisplayOp.TextStrokeAlpha`.** The alpha of `fill-color`, a color `fill-image` and `stroke-color` (`rgba()`, `hsla()`, `#rrggbbaa`, `transparent`, `/ alpha`) was ignored. On HTML text the fill alpha is now the op's `Alpha`, which `Opacity()` folds in and every painter applies, and the outline alpha is `TextStrokeAlpha()` (1 when opaque; the zero op answers 1). A color under a gradient or image is only the fallback and keeps its alpha out of the picture. A host that draws the outline separately applies `TextStrokeAlpha()` in place of the op's `Alpha`. On SVG the color is written as a hex `fill` or `stroke` attribute plus `fill-opacity` or `stroke-opacity`, multiplied by an opacity the style sets; an opacity authored on the element stays. `color: rgba(...)` on ordinary text still ignores its alpha, as before.
- **`block-step` shorthand expansion (`internal/layout/declared_draft.go`).** `block-step` expands to `block-step-size`, `block-step-insert`, `block-step-align` and `block-step-round`; omitted parts take their CSS Rhythm Level 1 initial values and CSS-wide keywords reach all four longhands.

### Fixed
- **`fill-break` sees every line of a block (`internal/layout/layout_flow.go`, `text_fill.go`).** Gradient and image text fills were resolved once per inline run, so lines split by `<br>` each formed their own group and `bounding-box` and `slice` behaved like `clone`. They now resolve once the whole block is placed, and a page without such text skips the scan.
- **Space-separated `rgb()` and `hsl()` colors parsed as invalid (`internal/css/color_space_syntax.go`).** `rgb(0 255 0)`, `rgb(0 255 0 / 50%)`, `hsl(120 100% 50% / .5)` and the `none` keyword were rejected by `css.ParseColor` and `css.ParseColorWide`, so `color`, `background`, `fill-color` and every other color property dropped the declaration. The comma forms read first and unchanged; the space form only runs when they decline.
- **A gradient paint on SVG `<text>` painted black (`internal/svg/text_outline.go`).** The text outline wraps its glyph paths in a group, and the canvas rasterizer does not pass a `url(#id)` paint from a group to its children. A text with `fill="url(#g)"` or `stroke="url(#g)"` now writes the paint on each run path, so the gradient shows.
- **`stroke-dasharray` and `stroke-dashoffset` are drawn in user units (`internal/svg/dash_renderer.go`).** The canvas rasterizer multiplies dash lengths by the stroke width, so `stroke-width:4` with `stroke-dasharray:"14 8"` drew 56 and 32 instead of 14 and 8. Dashed SVG strokes with a stroke width other than 1 now match the spec and other browsers.

## 0.1.12 (2026-11-28)

Work after tag `v0.1.11`. Full release note in `plans/v0.1.12/release/v0.1.12.md`.

### Performance
- **Empty and single-class fast paths in CSS selector matching (`internal/css/match.go`).** Short-circuited `hasClasses` and `hasClassToken` for empty `class` attributes and single-token class values without ASCII whitespace, avoiding token-scanning overhead across dense syntax-highlighted DOMs.

## 0.1.11 (2026-11-28)

Work after tag `v0.1.10`. Full release note in `plans/v0.1.11/release/v0.1.11.md`.

### Added
- **Retained DOM mutation APIs (`html/mutate.go`, `html/attribute.go`).** Added `RemoveAttribute`, `AddClass`, `RemoveClass`, `ToggleClass`, `RemoveElement`, `SetInnerHTML`, and `AppendHTML` on `*html.Document` with `elementIndex` synchronization, context-aware fragment parsing, and `DirtyStructural()` tracking.

### Performance
- **Copy-on-write batch relayout and lazy `OpOwners`/`Order` (`layout/relayout_elements.go`, `internal/layout/`).** Replaced eager full-tree box cloning in `CloneResultForBatch` with copy-on-write path copying (`boxesShared`), deferred `OpOwners`/`Order` copies and ordering scans to non-paint-only splices, short-circuited `cloneOps` when no op owns extras, deduplicated ancestor text splices, and reduced `thread.lookup` to 1x per ID. Cuts 1,000-row `RelayoutElements` (`Text1Row`) by **3.88x** (`471.5 µs` -> `121.5 µs`, `-65.5%` bytes).
- **`SheetVersion` stylesheet reuse (`internal/html/html.go`, `html/`, `css/relayout.go`).** Tracked `NonSheetMutations` so `css.Relayout` reuses collected sheets across non-`<style>`/`<link>` leaf edits without walking the DOM.

## 0.1.10 (2026-11-27)

Work after tag `v0.1.9`, merged in PR #57 and PR #58. Full release note in `plans/v0.1.10/release/v0.1.10.md`.

### Added
- **Opt-in vertical viewport culling (`layout/layout.go`, `layout/displaylist.go`, `internal/layout/layout_flow.go`).** Added `Options.CullWindow` (`TopPx`, `BottomPx`) so fixed-height in-flow block and flex containers outside the cull band advance flow Y without laying out children or emitting display ops, preserving exact canvas height and cutting 1,000-row `DisplayList` latency by **7.83×** (`9.73 ms` → `1.24 ms`).

### Performance
- **Zero-boxing `flowCBState` and pooled `Box` cap (`internal/layout/layout_height_context.go`, `layout/displaylist.go`).** Replaced `flowCBHeight *float64` with value struct `flowCBState` and raised `maxPooledBoxSliceCap` to `8192`, cutting 1,000-row `DisplayList` allocations by **92.6%** (`4,316` → `318`).
- **Lazy box indices and restamp pooling (`internal/layout/layout_state.go`, `reproject.go`, `transform.go`, `layout/reproject.go`).** Lazily cached `idBoxes`, `boxParents`, and `boxOrder` on `Result` and `boxByID` on `Display`, pooled `covered []bool` in `restampBoxTransformsWithCovered`, and passed stack `[16]string` buffers to `splitTransformArgsInto`, cutting `BenchmarkAnimationTick` by **1.89×** (`98.87 µs` → `52.36 µs`, `38` → `20` allocs).
- **Partitioned text-width maps and style/default fast paths (`internal/layout/text_measure_cache.go`, `layout.go`, `layout_faces.go`, `flex*.go`, `inline_*.go`, `mask_*.go`, `blend_group.go`).** Partitioned per-layout text-width caches by interned `styleID`, added a 4-slot `stylePtr` cache, threaded `*ResolvedStyle` through `flexMeas`/`flexPlacedItem`, added a `faceFor` pointer fast path, and short-circuited empty/`none`/`baseline` defaults before `strings.TrimSpace`.
- **In-place `position: absolute` splicing and `CustomProps` intern hash caching (PR #57).** Spliced moved `position: absolute` boxes in place with a `tryAbsTranslate` fast path, filtered unused attributes from `matchCache`, and memoized base styles for inline `px` boxes.

## 0.1.9 (2026-11-25)

Work after tag `v0.1.8` (`787ca05`), merged in PR #56. Full release note in `plans/v0.1.9/release/v0.1.9.md`.

### Performance
- **Two-pass ancestor-only animation restamping & pooled restamp scratch (`internal/layout/reproject.go`, `layout/reproject.go`).** Replaced full-tree `advanceStamp` traversal in `stampStateAt` with a lightweight ancestor-chain DFS (`findBoxAncestors`) followed by `advanceStamp` only on the target's ancestors (capturing `perspAncestor` in the same pass). Added `sync.Pool`-backed `restampScratch`, zero-alloc pristine geometry reuse after frame 1, and zero-copy 3-index sub-slices in `restampElementPatch` and `restampedBoxes`. Cuts full 534-op CSS animation gallery ticks by **4.77×** (`465.8 µs → 97.7 µs`) and memory by **13.6×** (`226 KB → 16.6 KB`, `180 → 38 allocs`).
- **Lock-free bit-exact ASCII font tables & hoisted face lookups (`internal/fonts`, `internal/layout/inline_paint.go`).** Precomputed immutable `[128]` ASCII glyph ID, advance-unit, and scaled-point tables plus `ScaledFace.MeasureSimpleASCII`, hoisted `SharedScaledFace` out of per-rune loops, and deduplicated `faceFor` / `faceRunAllPrimary` in `emitInlineText`.
- **Single-pass `O(N)` `TextContent` indexing & `O(1)` op-owner fast path (`internal/layout/placed.go`, `op_owners.go`).** Replaced repeated subtree `TextContent()` walks during `WalkPlacedWithOptions(..., IncludeText: true)` with a single-pass `placedTextIndex`, and short-circuited nested parent-chain walks in `walkOperationOwnersParents`.
- **Selector match-cache `id` elision, pooled `childSlabs`, and multi-word single-line fast path (`internal/style/ruleindex.go`, `internal/layout/style_match_cache.go`, `layout_chunks.go`, `flex.go`, `inline_single.go`).** Unreferenced `id` attributes no longer bust selector match caching across large lists; `box.children` slices draw from pooled 256-entry slabs; nowrap flex rows use stack `[1][]flexMeas`; and single-line multi-word ASCII runs bypass word splitting and coalescing builders. Cuts 1,000-row `DisplayList` allocations by **4.22×** (`18,312 → 4,338`) and wall-clock time to **12.57 ms**.
- **`O(1)` viewport-only `css.Relayout` fast path (`css/relayout.go`, `internal/convert/prepare/sheet_cache*.go`).** Tracked `viewportGating` on `SheetCache` so viewport-only relayouts reuse `registry`, `states`, and cloned `sheets` without recreating loaders or walking the DOM when no media-gated `<link>`/`@import` sheets exist (**333× faster**: `19.7 µs → 59.2 ns`, `7 → 1 alloc`).
- **CSS Grid allocation parity (`internal/layout/grid*.go`).** Added pooled dense `[]uint64` row bitsets for grids with `<= 64` columns, removed per-item closure and `[][]int` row-staging allocations, rewrote `tokenizeGridTracks` to slice directly without `strings.Builder`, and skipped `measureTrackIntrinsics` when no intrinsic tracks exist. Cuts 200-row Grid allocations by **2.99×** (`7,204 → 2,410`) and speeds up layout by **25%** (`2.98 ms → 2.37 ms`).

## 0.1.8 (2026-11-25)

Work after tag `v0.1.7` (`6bd675b`). Full release note in `plans/v0.1.8/release/v0.1.8.md`.

### Added
- **Minimal MIT-licensed OpenType, variable, and color-palette demo fonts.** Bundled `BlinklessOT-Regular.ttf` (4.4 KB, regular-only with `GSUB tnum` and `ruby` tables), `BlinklessVar-VF.ttf` (1.3 KB, `wght` and `opsz` variable axes), and lazy in-memory `Blinkless Palette` (`COLR`+`CPAL` via `PaletteDemoTTF`) under `internal/fonts`.
- **SVG `fill-rule: evenodd` and `<clipPath>` / `clip-rule: evenodd` emulation** in `internal/svg/clip_emulate.go` for self-crossing paths and polygons.

### Fixed
- **Retained table paint ranges on incremental updates.** Shifted retained table op ranges once instead of double-shifting when incremental patches move or replace rows.
- **CSS layout, border-image, grid, and anchor positioning gaps.** Fixed CSS gradient extraction and rasterization priority in `border-image` / `border-image-source`, skipped box chrome on `visibility: hidden`/`collapse`, added 2-value `gap` shorthand and percentage `scale()`, handled `inherit` for `border-*-color` and `outline-color`, expanded implicit columns for `grid-auto-flow: column` sized by `grid-auto-columns`, fixed sparse grid auto-placement for row-pinned items, and completed CSS Anchor Positioning (`anchor-center`, `span-*`, `position-try-order`, `flip-start`).
- **SVG presentation cascade and rasterization.** Last-declaration-wins lookup in `svgStyleDecls.prop()`, inline `style` overriding XML presentation attributes (`cx`, `cy`, `r`, `x`, `y`, `stop-color`, `stop-opacity`, `marker-*`), `marker` shorthand/longhand resolution in declaration order, `paint-order` inheritance, unitless `objectBoundingBox` gradient coordinates, deferred `stroke-linejoin` after `stroke-miterlimit`, `color-interpolation: linearRGB` gradient subdivision, `color-interpolation-filters` style fallback, and baked `clip-path: url(#...)`.
- **Filter blur, mask box geometry, mask-border, text, and dark controls.** Added `BlendGroup.Filter` for `filter: blur(...)`, `MaskDescriptor` border/padding insets for `mask-origin`/`mask-clip`, `mask-border` layer composition, outset expansion, and vertical edge tiling (`round`/`space`), custom quoted strings in `text-overflow` and `text-emphasis-style`, `font-width` horizontal glyph scaling, and `color-scheme: dark` form-control defaults.

### Performance
- **Subtree relayout and incremental text overhead.** Cut subtree relayout cloning, anchor scan overhead, and ancestor text splicing cost.

## 0.1.6 (2026-11-23)

Work after tag `v0.1.5` (`d486e95`), merged in PRs #45 to #49. The full account is in `plans/v0.1.6/release/v0.1.6.md`.

### Added
- **Automatic system CJK font fallback.** Han, kana, Hangul, and fullwidth characters that no CSS family, bundled face, or opt-in registry face covers now resolve to an installed operating-system face instead of a missing-glyph box. It is on by default, reads a short per-OS candidate list lazily (Yu Gothic, Meiryo, and MS Gothic on Windows, Hiragino and Arial Unicode on macOS, common TrueType CJK families on Linux and Android, and the Windows font folder under WSL), and never runs for Latin text. Turn it off with `layout.SetSystemFontFallback(false)` or `BLINKLESS_SYSTEM_FONTS=off`.
- **TrueType collection (`.ttc`) support** for system fallback faces. `fonts.SplitTTC` rebuilds each member as a standalone SFNT, so shapers that load one face per byte slice keep working.

### Fixed
- **`html.Document` memory leak.** Moved the per-document element index and dirty set onto unexported fields of `html.Document` and removed the global `elementRegistry`/`dirtyRegistry` maps and dead finalizer so discarded documents are garbage-collected.
- **`CloneResult` style map and chunk ownership isolation.** `CloneResult` now clones `Result.styles` and leaves `styleChunks`/`storeChunks` unowned until a batch commits via `TransferChunksTo`, so aborted `RelayoutElements` batches leave `prev` intact and releasing a clone alongside its source cannot double-free pooled chunks.
- **Blend-group splice leaks on layout overrides and group removal.** Wired `relayoutGroupWindow` into `RelayoutSubtreeWithOverrides` and `spliceOverridePatch`, and updated `widenGroupWindow` so removing a blend group (such as hover-leave dropping `backdrop-filter` or `isolation: isolate`) strips its stale begin/end markers cleanly.
- **`cloneOpExtraInto` display path deep copy.** Deep-copied `Path.Points` during slab op cloning so mutating a cloned op's path points cannot mutate the source.
- **Stacking-context classification on ancestor paint replay.** `relayoutEnterAncestorPaint` and `pushZ` now use `initiatesBlendGroup(style)`, fixing empty `MixBlendMode` falsely forcing `zIndexSet` and including `backdrop-filter` stacking contexts.
- **`clip-path: ellipse(...)` mixed radii and `outline-style: solid`.** `resolveEllipseRadii` now resolves `rx` and `ry` independently per axis, and `hasPotentialChrome`/`prependChrome` guard outlines with `outlinePaints(sty)` so `outline-style: solid` paints with default `medium` width.
- **Bounded LRU image effect caches and filter gating.** `image_effect_cache.go` now trims cached PNG slices with `bytes.Clone` (exact `cap == len`), bounds total bytes (32 MiB) with LRU eviction instead of full-map clears, and aligns `applyImageFilterToImageWithInterp` with implemented filter kinds.
- **Allocation-free `paintOnlyBGDelta`.** Replaced struct copies and `reflect.DeepEqual` in `paintOnlyBGDelta` with generated `styleInternEqualExceptBG`.

- **Go review hardening (PR #48, PR #49).** Fixed the `Node.EnsureAttrs` race, the `prepare.SheetCache` map race, and the shared `transitionsFrom` slice, so callers no longer need an engine-wide lock. Fixed combinator backtracking, UTF-8 offset bugs, case-sensitive custom-property resolution (depth cap 64), sibling cache invalidation, and nested `@media` ordering with a 64-entry cross-product cap. `html.Parse` now caps source at 64 MiB, and `html.ParseWithLimit` takes an explicit limit. `css.Apply` clones `opts.Extra`.
- **`ResolvedStyle` shrinks from 5,872 to 512 bytes (PR #46)** through lazily shared groups. Benchmarks were mixed: invoice layout 3.2% slower, medium relayout 6.7% faster.

### Changed
- **Pointer `*ResolvedStyle` in chrome helpers.** Updated internal chrome paint helpers called from `layout_chrome.go` to take `*ResolvedStyle` instead of copying the struct by value.
- **Dead code and CI hygiene.** Removed unwired `resolveStylesRetainedWithContext` and the dead `bench-lib` Makefile target, pinned GitHub Actions SHAs with least-privilege permissions, and added race/claim/catalog/matrix gates to CI.

## 0.1.5 (2026-11-22)

Work after tag `v0.1.4` (`a208693`), merged in PR #44.

### Added
- **Paint restyle for background-color changes.** `layout.RelayoutElements`
  no longer lays out an element whose only change is the background color of
  boxes it already placed. The batch resolves the new subtree styles, proves
  each changed element differs only in `BGColor`, that it is a plain
  block-level box with one solid unclipped fill the kept window holds exactly
  once, and that the DOM and text are unchanged, then rewrites that fill's
  color in its private copy. The code is `internal/layout/paint_restyle.go`,
  and `layout/relayout_paint_restyle_test.go` compares every case with a full
  layout and with the forced slow path.
- **Cloned operation payloads come from one slab.** `cloneOps` carves op
  payloads from a single slice per clone instead of one allocation per op
  (`internal/layout/clone_ops_slab_test.go`).

### Changed
- **Layout animations reuse base styles between frames.** Layout overrides
  such as animated `margin-left` reuse the containing block's resolved
  styles while the inputs and retained styles still match.
- **Image filter and clip-path mask raster caching.** `applyImageFilterToImageWithInterp`
  and `maskImageWithClipPath` cache encoded PNG outputs keyed by SHA-256 of
  the source bytes, relative box geometry, and canonical filter/shape
  signatures, plus a direct-`Pix` fast path for `clip-path: inset(...)`.
- **Zero-copy ASCII word breaking and pointer `ResolvedStyle`.** `(*engine).breakToken`
  takes `*ResolvedStyle` instead of copying the struct by value, and
  `splitTextToWidthASCII` slices ASCII tokens directly without `[]rune`
  allocations.

### Fixed
- **Explicit font kerning changes text width.** `font-kerning: normal` and
  an explicit OpenType `kern` setting tighten or widen layout widths to match
  the kerning used by a shaping host. `font-kerning: auto` keeps its
  existing layout widths.
- **Grouped element patches replace their group markers.** Patching an
  element with a backdrop filter, blend mode, or isolation replaces its group
  markers on hover in single-element and batch relayout.
- **Element patch checks the root's own margin change.** `relayoutBuild`
  compares the element's margins against `prev.styles` and reports a change
  as `errSubtreeResized` so the escalation re-lays out the holder
  (`layout/relayout_root_margin_test.go`).

## 0.1.4 (2026-11-21)

Work after tag `v0.1.3` (`4c8b22b`), merged in PR #43.

### Changed
- **Sub-millisecond hover relayout.** Added `SameBoxes` incremental box
  patching, persisted immutable flex style overrides across subtree relayouts,
  pooled clone box arenas and `Display.Boxes` slices, and switched hot `Op`
  helpers to pointer receivers to cut hover relayout allocations and latency.

## 0.1.3 (2026-11-21)

Work after tag `v0.1.2` (`7abfce3`), merged in PR #41 and PR #42.

### Changed
- **Engine allocation and throughput pass.** Eliminated `O(N^2)` deferred
  chrome scans, moved `ResolvedStyle` `Declared` and `Triggers` behind lazy
  pointers, added single-pass flex column/row fast paths, cached
  `measureStyleID`, pooled PNG encoders and per-layout text/rune width caches,
  slab-allocated HTML nodes and small attribute maps, and bounded flex
  override caches.
- **Website catalog refresh.** Rebuilt the site catalog from the updated CSS
  property inventory.

## 0.1.2 (2026-11-19)

Work after tag `v0.1.1` (`bddc6e5`), merged in PR #38, PR #39, and PR #40.
Tracked in [`plans/v0.1.2/`](plans/v0.1.2/README.md).

### Added
- **Viewport sticky placement and height media queries.** Added viewport
  sticky placement and height media query support (PR #39).
- **Font feature tests.** `internal/layout/font_feature_settings_test.go` pins how `font-feature-settings`, `font-kerning`, `font-variant-ligatures` and the `font-variant` shorthand reach `Op.FontFeatures`.
- **61 additional CSS properties exported on `Box.Declared`.** Added storage, export, and layout/host behavior for caret, `nav-*`, `spatial-navigation-*`, reading order, `border-shape`, `border-boundary`, `border-*-clip`, `border-limit`, `column-rule-visibility-items`, `text-fit`, `float-defer`, `shape-image-threshold`, `offset-*` motion path, `bookmark-*`, `block-ellipsis`, `margin-break`, `background-attachment: fixed`, `-webkit-text-stroke`, and SVG geometry/text/paint-order properties.
- **Timeline, trigger, interest, and interactivity export.** Stored and exported 27 timeline and trigger styles on `layout.Box` (`scroll-timeline*`, `view-timeline*`, `timeline-scope`, `pointer-timeline*`, `timeline-trigger*`, `event-trigger*`, `interest-delay*`, `interactivity`) with comma-list and scroller resolution (`layout/timeline_list_test.go`).
- **Compatibility matrix sync.** Synced `documentation/compatibility-matrix.md` and the site catalog with the updated property set (PR #40).

## 0.1.1 (2026-11-10)

Work after tag `v0.1.0` (`2e2abfc`), tracked in
[`plans/v0.1.1/`](plans/v0.1.1/README.md). Release note:
[`plans/v0.1.1/release-note/v0.1.1.md`](plans/v0.1.1/release-note/v0.1.1.md).
39 commits across six merged pull requests (#31 through #36). No new
output format and no dependency change.

### Added

- **Batch subtree relayout.** `layout.RelayoutElements` re-places several
  element ids over one retained placement and builds one display. A
  size-changing patch widens to the nearest size-stable ancestor, and
  table cells, rows, and inline content retarget to the owning table. The
  batch is all-or-nothing (`layout/relayout_elements.go`).
- **Display release.** `layout.Display.Release` returns retained box,
  style, and store chunks to their pools. It is nil-safe and idempotent
  (`layout/displaylist.go:227`).
- **Hover scopes and dirty accessors.**
  `css.Document.HoverChangedScopes` returns the nearest id-bearing
  subtrees whose hover selector match changed. `html.Document.DirtyIDs`,
  `DirtyStructural`, and `ClearDirty` record edits from `SetAttribute` and
  `SetText` (`css/hover_scopes.go`, `html/attribute.go`).
- **Backdrop filter metadata.** `backdrop-filter` parses and rides the
  element's display group as `DisplayGroup.BackdropFilter`. The catalog
  moves the property from Unsupported to Partial, with 785 rows: 555
  implemented, 4 partial, 218 unsupported, 8 intentionally ignored, dated
  2026-11-02.

### Performance

- **Render cost.** Four waves pool box and style chunks, roll back
  speculative measurement chunks, cache gradient textures, request a
  one-pixel texture for pure 1D linear gradients, pool flex child slices
  and PNG buffers, bypass chrome-less nodes, skip already-sorted paint
  orders, build display boxes and parents in one placed walk, and derive
  owners from the parent slice.
- **Patch path.** No-op and inert patches skip the engine, text-free
  patches skip font loads, paint-only batches reuse the previous boxes and
  breaks, and simple flex rows and stacks avoid a measure build. Text
  measurement, selector matching, grid placement, and HTML edits gain
  bounded caches and an id index.
- **Cache lifetime.** Grid memos are pass-scoped, flex builds borrow the
  cascade style, selector and fingerprint caches use weak keys, and the
  shared 16-cap style pool keeps up to 32 chunks (about 2.9 MiB, under the
  existing 4 MiB test bound). Released documents and layout results are
  shown collectible by focused tests.
- PR #31 records a downstream OwnFrame example measurement of 3,745 ms to
  537 ms cold latency and 2,134 MB to 160 MB heap. Those are example-app
  figures outside this tree, not a committed Blinkless benchmark. The
  invoice benchmark figures stay TBD.

### Fixed

- Subtree relayout preserves inherited positioning and stacking state and
  keeps viewport-fixed boxes patchable (`24a7ab7`).
- Hidden atomic inline boxes stay in the box tree, so row visibility
  toggles patch instead of failing (`08a18a7`).
- Each weak cache miss rebuilds from live state, so a collected entry
  cannot serve stale data (`780905b`).
- The backdrop-filter PR's lint and size failures were repaired in
  `2c7a05d`.
- `.golangci.yml` keeps correctness linters on tests while dropping
  production cuddling, identifier-length, and complexity budgets from test
  files. `scripts/file-size-allowlist.txt` records eight over-limit files.

### Documentation and data

- `documentation/architecture/07-layout.md` records cache lifetimes during
  interactive layout.
- `documentation/library-api.md` records the batch relayout API and the
  scale benchmark.
- `documentation/fidelity.md` and
  `documentation/compatibility-matrix.md` match the 2026-11-02 catalog.
- The catalog JSON is ASCII-escaped again after regeneration.

### Designed but not wired

- The retained-style resolve (`internal/layout/style_retain.go`,
  `resolveStylesRetainedWithContext`), the block intrinsic memo
  (`internal/layout/memo_block.go`), some per-box pools in
  `internal/layout/box_alloc.go`, and the batch damage windows
  (`SubtreeBatchResult.Windows`) are present and tested but have no
  production caller. Do not treat them as shipped behavior.
- The `html` id and dirty registries still key on `*Document`, so the
  finalizer cannot run. The release does not claim dropped documents are
  always collectible.

### Known issue

- `outline-style: solid` with no explicit width can paint no outline. The
  chrome early exit tests raw `OutlineWidth`
  (`internal/layout/layout_chrome.go:497`), but CSS gives a visible style
  the `medium` width (`internal/layout/outline.go:38-45`). The fix and its
  test are tracked in
  [`plans/v0.1.1/context/follow-up-backlog.md`](plans/v0.1.1/context/follow-up-backlog.md).

## 0.1.0 (2026-10-30)

Stabilization release for OwnFrame. It hardens the drawing-list surface
OwnFrame consumes (restamp pass, timelines, SVG paint records, override
relayout, race-free pipelines) and cuts first-launch layout cost. The
window holds 26 commits across six merged pull requests (#25 through #30),
tracked in [`plans/v0.1.0/`](plans/v0.1.0/README.md). Tag `v0.1.0` is
`2e2abfc`. This section was added in the 0.1.1 release PR; the 0.1.0 tag
was cut before the CHANGELOG section landed.

## 0.0.3 (2026-10-23)

Work after tag `v0.0.2`, tracked in [`plans/v0.0.3/`](plans/v0.0.3/README.md).
Release note:
[`plans/v0.0.3/release-note/v0.0.3.md`](plans/v0.0.3/release-note/v0.0.3.md).

### Added

- **Element patches.** `layout.Options.RetainState` keeps the resolved styles
  and box tree a patch needs, and `layout.RelayoutElement` re-places one block
  subtree inside the retained page and returns the whole patched display.
  `html.Document.SetAttribute` and `html.Document.SetText` edit the tree in
  place (`6b29cc9`).
- **Selector index and one-pass grids.** The cascade indexes selectors by
  their rightmost compound, single-column and multi-column auto-row grids
  build items in one pass, and inline splitting grows geometrically
  (`81910e0`, `3fa0a49`, `e0c3c9c`).
- **Corner shapes.** `border-radius` corners accept the `corner-shape`
  family and paint through a path operation (`4896ac9`, with fixes
  `bc917a2` and `20606e1`).
- **Anchor positioning.** Absolute and fixed boxes can place against a named
  anchor, with `position-area`, `position-try`, fallbacks, and
  `position-visibility` (`dbc98fa`, `bb06e35`).
- **3D aliases, gradient mask sources, and row rules.** The `-webkit-` 3D
  aliases, gradient and `image-set()` mask sources, and `row-rule*` /
  `rule*` gap lines are implemented (`c13a036`, with fixes `9882877`,
  `7cc73fc`, and `2d1a7c8`). Junction-aware gap rules and mask parity
  followed in `91dc0a0`.
- **Mask borders.** The `mask-border` descriptor, shorthand, and WebKit
  aliases compose a nine-slice frame raster on the element group, and the
  WASM drawing list carries the frame data (`ac4b438`, `06de259`,
  `361e5e1`).
- **Interior shapes.** `shape-inside` and `shape-padding` now wrap content
  inside a shape (`b66ed39`).
- **Named flows and regions.** Named flows, masonry tolerance, exclusions,
  and wrap breaks are implemented on the single drawing list (`e6abe07`).
- **Animation and transition metadata.** Accepted animation and transition
  values, keyframes, and aligned timing records are exposed on the public
  element boxes and the display list. Blinkless does not advance time or
  interpolate values (`b26de13`).
- **Frontend site.** The `frontend/` source and the built `docs/` site were
  re-added and expanded, with generated catalog and specimen data
  (`04c167a`, `eba3139`).
- **CSS catalog expansion.** The catalog moved from 389 implemented rows at
  `v0.0.2` to 555 implemented, 3 partial, 219 unsupported, and 8
  intentionally ignored. The catalog is dated 2026-10-20 and the upstream
  pin is unchanged.

### Fixed

- Frontend catalog export keeps `implementation_scope` and the committed
  ASCII-only JSON style, so regenerating the catalog no longer drops the 43
  Blinkless+OwnFrame rows (`1c68b28`).
- Root canvas background painting (`320dc96`).
- Table rows, headings, and one-line blocks stay whole (`fbde5d6`).
- Print width fit on the canvas (`7a948be`).
- Grid percentage widths (`16d26a3`).
- `object-fit` clipping (`b3d9123`).
- Remainder-short avoid groups and tolerance defaults (`26f54ec`).

### Removed

- **C shared-library binding.** `bindings/c`, `make c-shared`,
  `BINDINGS_VERSION`, and the generated `libblinkless` artifacts are
  removed. The engine is consumed through the Go packages and the WASM
  binding. This removal shipped in `v0.0.3`.

### Documentation and data

- Catalog counts in `documentation/fidelity.md` and
  `documentation/compatibility-matrix.md` now match
  `testdata/css/catalog/properties.json`: 785 rows, 555 implemented,
  3 partial, 219 unsupported, 8 intentionally ignored.
- `documentation/deferred.md` now points at the live `plans/` index and the
  v0.0.3 ledgers instead of the removed 0.2.x plans.
- The frontend catalog and specimen data were regenerated, and the built
  site under `docs/` was rebuilt.

## 0.0.2 (2026-10-15)

Security release after `v0.0.1`, tag `23cc975`. The output is still
`layout.DisplayList`. This release adds no CSS or layout features, and the
catalog is unchanged from 0.0.1.

### Security

- Stylesheet source over 32 MiB is rejected. HTML element depth and the
  active formatting list stop at 1024. `html.Parse` still does not cap its
  own byte length. `ParseWithLimit` does, with a 64 MiB default.
- Dashed edges, text-decoration steps, and border-image tiles stop at 1024.
  Decoded images stop at 16,777,216 pixels (16 Mi pixels). SVG `text`,
  `tspan`, and `textPath` are removed before raster.
- Restricted local-file reads use `os.Root`; the unrestricted path opens the
  file directly. FIFOs are rejected. Restricted mode refuses private
  addresses unless explicitly allowlisted, and refuses a proxied hostname.
- The C binding caps the allow list and the last-error buffer, rejects an
  HTML length at or above 2^63, and recovers panics. WASM applies the JSON
  and HTML byte caps.
- Other caps cover `:has` inspection, grid repeat, font metrics and
  composite glyphs, nested `var()`, fetch and header budgets, SVG tag
  rewriting, multicast and broadcast addresses, redirect `Location`
  redaction, CPAL offsets, and regular-file checks.
- At this tag the C binding is a rendering stub: it validates arguments and
  returns the image-encoding removal error. It has no drawing-list export.
- Records: `plans/v0.0.1/security/` ledgers 01 through 09. Release note:
  [`plans/v0.0.2/release-note/v0.0.2.md`](plans/v0.0.2/release-note/v0.0.2.md).

### Removed

- **Python package, PyPI publish, and the tag-vs-source version gate.**
  `bindings/python`, `.github/workflows/publish-pypi.yml`,
  `scripts/check_versions.sh`, and `make check-versions` are removed.
  `bindings/c` and `bindings/wasm` stay at this tag. GitHub CI runs
  `make test` and `make lint` only, and there is no `VERSION` file.

### Version strings

At `v0.0.2`, the C header still reported `BLINKLESS_VERSION "0.2.6"` and the
Makefile binding stamps were `0.0.1`. The C binding was removed after this
tag; see 0.0.3 above.

## 0.0.1 (2026-10-15)

Renderer cut, tag `108c2c9`. The release note covers 54 engine commits from
`23061d8` through `c085b34`; six release-doc commits follow through the tag.
HTML and CSS go in, and a `layout.DisplayList` drawing list comes out. This
tree does not write a PDF, does not encode a page as PNG or JPEG, and does
not ship a `blinkless` command.

### Added

- **Drawing-list output and public API.** `layout.DisplayList` returns a
  retained list of vector operations instead of a flattened bitmap. The
  public surface includes `Display`, `DisplayOp`, `DisplayGroup`,
  `DisplayKind`, `DisplayOrder`, `DisplayFakeBold`,
  `DisplayTransformText`, the `DisplayOp*` constants, the nil-safe accessors
  on an operation, and `layout.SnapDisplayToDevicePixels` for optional
  screen stroke snapping. The public packages are `html`, `css`, `layout`,
  and `markup`.
- **HTML parser work.** The tokenizer and tree construction gained input
  preprocessing, NUL replacement, raw-text and script-data states, doctypes,
  foreign namespaces, foster parenting, the adoption agency, templates,
  `select`, fragment parsing, ruby recovery, and frameset recovery
  (`a9381bf`, `c6ff6dc`, `9bd5d38`, `6f1a31a`).
- **CSS catalog and layout coverage.** The catalog reached 785 rows, with
  389 implemented, 19 partial, 369 unsupported, and 8 intentionally
  ignored. Layout work covered flex gaps, `fr` grid tracks, `line-height:
  normal`, margin collapse, `text-wrap-style`, border-image tiling,
  `text-justify`, `white-space-trim`, inline SVG stroke, ruby, `clip-rule`,
  dark `color-scheme`, variable fonts, 2D-projected 3D transforms, multicol
  breaks, and wide-gamut color.
- **First-wave masks.** Ten standard mask properties and eight `-webkit-`
  aliases are carried as group metadata on the drawing list. The host
  composites the pixels; there is no mask operation kind and no in-engine
  pixel replay (`30971e1`, merged at `c085b34`).
- **Drawing-list JSON.** The WASM binding returns schema
  `blinkless.drawinglist/1` with operations, paint order, boxes, groups,
  fonts, and images.

### Fixed

- A border shorthand with no width defaults to `medium` (3 CSS pixels,
  2.25 points). Explicit `0` stays `0`; `thin` is 1 CSS pixel and `thick`
  is 5 (`6892dc5`).
- The swapped `PointsPerPixel` and `PixelPerPoint` field names were
  corrected (`a9381bf`).

### Removed

- **PDF writer, page rasterizer, and CLI.** `internal/pdf`,
  `internal/pdfprofile`, the PDF paint path, `internal/imageout`,
  `screen.Render`, `ImageDocument`, `layout.Lay`, `cmd/blinkless`, and
  `internal/cli` are gone. One image operation keeps its encoded bytes and
  re-encodes that one payload as a PNG when orientation or a clip requires
  it.
- **Old frontend and docs.** `frontend/` and the built `docs/` site were
  removed at 0.0.1. The site returned after 0.0.2; see 0.0.3 above.
- **Old plans and `VERSION`.** The imported plan trees and the `VERSION`
  file were removed.
- **PDF exports and Python helpers.** The C header dropped
  `blinkless_html_to_pdf` and `GwkPdfOptions`. `blinkless_html_to_image`
  reports that image encoding was removed. The Python PDF helpers raise
  `RuntimeError` with the same removal message.
