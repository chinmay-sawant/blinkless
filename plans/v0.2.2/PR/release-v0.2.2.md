# Blinkless v0.2.2 release notes

Released 2026-12-23 after `v0.2.1`. This release includes 20 merged feature and fix pull requests (PR #84 through PR #103), covering 147 commits (116 non-merge commits, 357 files changed, +26,988 / -2,566 lines), plus the release docs sync PR.

Blinkless produces a layout drawing list (`layout.DisplayList`) from HTML and CSS. It does not write PDF files or page bitmaps; the only bitmap fallback re-encodes a single image operation as PNG when orientation or a clip requires it. This release adds full WOFF2 `@font-face` support (including CFF/OTTO outlines and network loading), real `::before`/`::after` boxes, UAX #9 Unicode bidi and right-to-left layout, CSS footnotes, upright vertical and CJK text with `vert` glyph forms and sideways writing modes, multi-column fragmentation and overflow, Chrome-aligned table defaults and margin collapsing, stylesheet URL resolution and `var()` URL hardening, and new host painter options. All exported Go API additions are backwards compatible.

## Breaking changes and migration

| Item | Migration |
|---|---|
| Table cells default to `vertical-align: middle` (PR #91) | `thead`, `tbody`, and `tfoot` default to `middle`, and `tr`, `td`, and `th` inherit it (matching Chrome). Add `td, th { vertical-align: top }` to restore top alignment. `display: table-cell` outside `<table>` is unchanged. |
| Bare paths and strings rejected as image sources (PR #88) | `background-image`, `border-image-source`, `mask-image`, and `mask-border-source` now require a CSS function such as `url()` or a keyword. Replace bare paths like `background-image: a.png` with `url(a.png)`. `var()` cannot sit inside `url()` or join pieces into one. |
| Linked stylesheet `url()` and `var()` resolution (PR #86, PR #88) | `url()` in a linked or imported stylesheet now arrives at `layout.Options.Images` already resolved against that sheet. A relative `url()` in a custom property resolves against the sheet that uses `var()`. Remote stylesheets strip `file:` and local paths, keeping only `http`, `https`, `data:`, and `#fragment`. |
| WOFF2 `@font-face` policy relaxed (PR #85, PR #94) | Local, `data:`, and `http(s)` WOFF2 fonts (including CFF/OTTO outlines) now decode under the normal loader policy and a 128 MiB per-document decoded `@font-face` budget (`data:` TTF, OTF, and WOFF1 remain refused). Review `documentation/THREAT-MODEL.md` if rendering untrusted HTML. |
| Layout shifts from Chrome parity fixes (PR #84-#103) | Real `::before`/`::after` boxes, preserved block bottom margins before text, parent margin pass-through, table margins and sizes, `<tfoot>` rendering, hanging trailing spaces, translucent text alpha, and RTL layout change geometry and page breaks where used. |
| WASM upright text expansion (PR #98) | `bindings/wasm` runs `Display.ExpandUprightText()`, emitting one horizontal `text` entry per upright CJK glyph. WASM op counts are no longer 1-to-1 with native ops for upright runs. |

## Right-to-left text, bidi, and footnotes (PR #100, PR #102, PR #103)

- **UAX #9 bidirectional line reordering (PR #100).** Multi-line Hebrew and Arabic paragraphs break lines in logical order first and then reorder each line using `golang.org/x/text` (`internal/layout/bidi*.go`). The HTML `dir` attribute sets `direction`, `<bdo dir>` and `unicode-bidi: bidi-override` work for both `ltr` and `rtl`, brackets mirror in RTL runs, and isolates stay neutral to surrounding text.
- **Arabic joined shaping and image parity (PR #100).** Arabic words shape to their joined width in both PDF and image output, `DisplayOp.ShapedText()` shapes strong RTL runs even with empty `FontFeatures`/`TextLanguage`, padded RTL spans keep their spacing, and `letter-spacing` no longer splits Arabic joins (`internal/layout/text_joined_form.go`, `internal/layout/op_shaped_text.go`).
- **Right-to-left blocks, tables, lists, and indents (PR #100, PR #102, PR #103).** `text-align: start` and `end` follow `direction`; RTL tables lay columns from the right; RTL lists indent via `padding-inline-start: 40px`; RTL `text-indent` indents from the right; fixed-width blocks, tables, and multicol boxes in RTL containing blocks resolve over-constrained margins from the right per CSS 2.1 section 10.3.3 (`internal/layout/rtl_margins.go`); RTL ordered markers render visually (`.1`, `.2-`).
- **CSS footnote model (PR #100).** Added footnote calls, markers, and bodies (`internal/layout/footnote_flow.go`, `internal/layout/footnote.go`) and exported `DisplayOp.FootnoteCall() (int, float64)`.

## Fonts and WOFF2 (PR #85, PR #94, PR #102)

- **Full WOFF2 decoding (PR #85, PR #94).** Reverses WOFF2 `glyf`/`loca` and `hmtx` transforms (`internal/fonts/woff2.go`, `internal/fonts/woff2_glyf.go`) and converts CFF (`OTTO`) outlines to TrueType (`internal/fonts/cff.go`, `internal/fonts/cff_parse.go`). Accepts WOFF2 from local files, `data:` URLs, `http(s)` `@font-face` sources, and `css.Options.FontPaths`, with a 128 MiB per-document decoded `@font-face` budget. Exports `css.DecodeWOFF2(data []byte) ([]byte, error)` (`css/woff2.go`).
- **Stylesheet and font warnings (PR #85).** Added `css.Options.Log` (`io.Writer`, preserved across `css.Relayout`) to report refused or undecodable stylesheets and `@font-face` sources (`css/css.go`). Single-document `css.Apply` warnings also drop the `object 0:` prefix (PR #88).
- **Missing glyph width (PR #102).** Non-Latin1 characters missing from a font measure with the `'?'` glyph advance instead of `.notdef` (`internal/fonts/advance_cache.go`), matching what PDF writers paint so lines wrap before overflowing.

## Vertical and CJK text (PR #85, PR #89, PR #94, PR #95, PR #96, PR #98, PR #99, PR #100)

- **Vertical wrapping and sideways writing modes (PR #85, PR #94, PR #95).** `writing-mode: vertical-rl` and `vertical-lr` wrap into columns at box height (or page content height) and widen shrink-to-fit boxes (`internal/layout/inline_vertical_flow.go`); `sideways-rl` and `sideways-lr` are supported (`internal/layout/writing_mode.go`); vertical and sideways runs sit inside their line box so descenders do not cross borders.
- **Upright CJK, upright Latin, and `vert` glyph forms (PR #96, PR #98, PR #99).** Upright CJK and `text-orientation: upright` Latin flow into columns, use OpenType `vert` GSUB glyph forms honoring `lang`, `font-language-override`, and `font-feature-settings: "vert" 0` (`internal/fonts/vertical.go`, `internal/layout/inline_vertical_upright.go`), and expose `layout.UprightGlyph`, `layout.UprightGlyphs`, `layout.UprightCells`, `(*layout.Display).ExpandUprightText()`, `DisplayOp.UprightText()`, and `PrintBox.WritingMode`.
- **Vertical inline flow, floats, ruby, combine, and CJK line breaking (PR #96, PR #98, PR #99, PR #100).** Vertical text flows `::before`/`::after`, inline-blocks, images, relative spans, floats with `shape-outside`, and form controls; supports `text-combine-upright`, vertical ruby, Latin RTL columns, and vertical `text-justify: inter-character`. CJK line breaking follows Chrome kinsoku punctuation rules, `keep-all`, `strict`, and `loose` (`internal/layout/inline_cjk_break.go`).

## Tables, pseudo-elements, and margin collapsing (PR #84, PR #89, PR #90, PR #91, PR #92, PR #93, PR #94, PR #100, PR #101)

- **Table structure, `<tfoot>`, and sizing (PR #84, PR #89, PR #91, PR #92, PR #94, PR #100, PR #101).** `<tfoot>` / `table-footer-group` rows lay out after body rows (with `thead` first, body `rowspan` stopping before `<tfoot>`, and `PrintBox.IsTfoot` marking footer cells for paginators); non-`<table>` elements with `display: table` get table layout; CSS `height` on `<table>`/`<tr>`/`<td>`/`<th>` acts as minimum height; HTML `width`/`height`/`valign` attributes work; `width` and percentage `colspan` widths apply in `width: auto` and fixed/definite tables; `table-layout: fixed` allocates percentage/point/auto remainders and `content-box` padding/border like browsers (`internal/layout/table_fixed_width.go`); vertical `<td>` cells size their row; empty-sized-box cells and empty heighted `<tr>` spacers keep height; collapsed rows share borders without double-counting explicit cell widths; table/row-group/row/cell gradient and image backgrounds paint (`internal/layout/table_background.go`).
- **Real `::before` and `::after` boxes and inline absolutes (PR #90, PR #92).** `::before` and `::after` generate real layout boxes (block, inline-block, table, flex, grid, float, clear, absolute/fixed, `content: ""`, `content: var(...)`, and anonymous rows/cells on tables/row-groups/rows). Absolute and fixed boxes no longer split inline lines, keep their margins, and use `position: relative` inline ancestors as containing blocks (`internal/layout/pseudo_boxes.go`, `internal/layout/inline_abs.go`).
- **Chrome-aligned margin collapsing (PR #90, PR #92, PR #93, PR #94).** Block bottom margins survive before following text; first-child top and last-child bottom margins pass through parents without blocking edges (contained by flex/grid items, absolutes, fieldsets, and multicol); empty blocks self-collapse; negative and mixed-sign sets collapse per CSS; `<table>` honors `margin-left`, `margin-right`, and `auto`; grid items, shrink-to-fit widths, pinned absolute auto-centering, floats, clearance, `overflow: clip`, and empty inlines match browsers (`internal/layout/margin_collapse_through.go`).

## Multi-column layout, floats, lists, and form controls (PR #84, PR #86, PR #87, PR #88, PR #92, PR #95, PR #96, PR #97, PR #98, PR #99, PR #100, PR #101, PR #103)

- **Multi-column splitting, overflow, pagination, and rules (PR #84, PR #86, PR #87, PR #88, PR #92, PR #95, PR #96, PR #97, PR #98, PR #99, PR #100).** Multicol overflow flows into extra columns or wrapped rows with `row-gap` instead of dropping; tall floats fragment text, images, and borders across columns without ghost measured backgrounds; `overflow` on multicol containers no longer clips later columns; mid-page multicol paginates and balances the last page; fixed-height, `max-height`, and continuous-canvas (image) column boxes split paragraphs/lists/floats and honor orphans/widows; column borders stay whole at cuts; column rules keep `rgb()`/`rgba()`/`hsl()` alpha, shorthand/longhand order, `double`/`groove`/`ridge`/`inset`/`outset` styles, and column caps; multi-column page-foot fitting keeps lines that fit.
- **Line breaking and `text-box` trimming (PR #92, PR #99, PR #100).** Trailing collapsible spaces hang past the line edge instead of wrapping a word early (including in `wrap-inside: avoid` and RTL lines); `line-clamp` ellipsis fits inside the line; `<br>` on empty lines leaves a blank line; `text-box` trimming reaches nested first/last blocks and trims only outer lines across `<br>`.
- **Lists and vector markers (PR #97, PR #98, PR #99, PR #100, PR #101, PR #103).** Wide list markers hang into the margin; list numbering honors `<ol start>`, `<ol reversed>`, `<li value>`, wrapped `<li>`, `type`, `counter(list-item)`/`counters()` with counter styles, and `decimal-leading-zero`; nested `ul`/`ol`/`menu`/`dir`/`dl` margins and bullets match Chrome; `DisplayOp.MarkerShape()` exposes `disc`, `circle`, and `square` markers as vector fill/stroke shapes (`internal/layout/marker_symbol.go`).
- **Form controls and placeholders (PR #99, PR #100).** Intrinsic sizes and Chrome-style tracks/painting for text inputs, textareas, range, progress, meter, buttons, submits, resets, closed `<select>` (selected option + arrow), and `multiple`/`size` list boxes; physical edges preserved in vertical text; `::placeholder` / `::-webkit-input-placeholder` selectors paint grey placeholders.

## Color, paint, masks, and stylesheet URL security (PR #86, PR #88, PR #92, PR #93, PR #94, PR #100, PR #101, PR #102, PR #103)

- **Stylesheet URL resolution and `var()` hardening (PR #86, PR #88).** Linked and `@import`ed sheets rebase `url()` against the sheet URL; remote sheets drop local/`file:` paths; `imageValueShape` enforces function/keyword syntax so `var()` and `@property` `initial-value` cannot leak local paths to `layout.Options.Images` (`internal/convert/prepare/sheet_urls.go`, `internal/css/url_values.go`).
- **Text alpha, backgrounds, borders, and masks (PR #88, PR #92, PR #93, PR #94, PR #100, PR #101, PR #102, PR #103).** `color` and `-webkit-text-fill-color` alpha apply across text, bullets, controls, decorations, and `currentcolor` strokes (with `DisplayOp.TextFlatAlpha()`); translucent borders/decorations/strokes stay translucent; inline boxes paint `background-image`; per-layer `background-repeat`/`background-position` and `border-radius` clipping work; `<mark>` highlights; `<hr>` renders as a Chrome-default inset block with legacy HTML hints; `border-style: inset`/`outset` paint shaded borders; clipped gradient text preserves tint and translucent outline color; upright vertical gradients align to their column; `-webkit-mask-box-image` keeps the center `fill` slice; `mask-border-repeat: space` fills frame thickness; `list-style: var(--c) inside` preserves the image.
- **Flex sizing and 3D projection (PR #100, PR #101, PR #103).** Flex `min-width`/`max-width` honor `box-sizing` (`internal/layout/flex_intrinsic.go`); perspective `OpImage` no longer fails `FinalizeDisplayOps`; `layout.Options.KeepProjection` keeps 3D projections on all ops in paginated output; projected text `GlyphBasis` uses run endpoints and midpoint height; `layout.Options.HostFilters` lets hosts filter groups directly; `layout.Options.InsideBorders` paints stroked borders inside the border box for crisp 1px raster lines.

## New exported Go APIs

All additions are backwards compatible:

- **`css`**: `Options.Log io.Writer` (`css/css.go`), `DecodeWOFF2(data []byte) ([]byte, error)` (`css/woff2.go`).
- **`layout`**: `Options.HostFilters`, `Options.InsideBorders`, `Options.KeepProjection` (`layout/layout.go`); `UprightGlyph`, `UprightGlyphs`, `UprightCells`, `(*Display).ExpandUprightText()` (`layout/upright.go`).
- **`layout.DisplayOp`**: `UprightText() bool`, `FootnoteCall() (int, float64)`, `IsCanvasFill() bool`, `TextFlatAlpha() float64`, `MarkerShape() (Op, bool)` (and RTL shaping in `ShapedText()`).
- **`layout.PrintBox`**: `IsTfoot bool`, `RepaintBackground`, `BorderRight float64`, `WritingMode string`.
- **`DisplayOp.Font` (`*internal/fonts.Font`)**: `HasVerticalMetrics() bool`, `Vertical() *Font`, `VerticalFor(langSys string) *Font`, `HasVerticalForm(r rune) bool`.

## Dependencies and toolchain

- Go toolchain unchanged at `go 1.26.12` (`CGO_ENABLED=0` default build).
- **`golang.org/x/text v0.45.0`** promoted from `// indirect` to a direct dependency in PR #100 for UAX #9 Unicode bidi line reordering. The direct module allowlist is now three modules: `github.com/go-text/typesetting`, `github.com/tdewolff/canvas`, and `golang.org/x/text` (`TestDirectModuleAllowlist`).

## Included pull requests

- PR #84 (`0992e18`): `fix(layout): stop dropping table footers and multicol overflow text`
- PR #85 (`4a46c48`): `feat: load WOFF2 fonts, wrap vertical text and mark table footers`
- PR #86 (`108e0af`): `fix: resolve stylesheet urls, keep float multicol text and honor row-gap`
- PR #87 (`e1a719c`): `fix: drop measured float backgrounds in multicol`
- PR #88 (`1d2cf5e`): `fix: close var() url leaks, fragment tall floats and paint inline images`
- PR #89 (`5a023d6`): `fix: honour table sizes and vertical text row height`
- PR #90 (`d6ff466`): `feat: real boxes for ::before and ::after, keep block bottom margins`
- PR #91 (`093294a`): `fix: centre table cells by default and close table gaps`
- PR #92 (`076db6c`): `fix(layout): margin, table, pseudo-element, float and clipping gaps`
- PR #93 (`67eeed4`): `fix(layout): text alpha, table margins and margin collapsing`
- PR #94 (`75e8bda`): `fix(layout): tables, margins, colour, fonts and writing modes`
- PR #95 (`8d6aa4a`): `fix(layout): vertical text baseline and multi-column reading order`
- PR #96 (`ff4c98d`): `fix(layout): column boxes, column rules, vertical and CJK text`
- PR #97 (`8b4bd93`): `fix(layout): column borders and wide list markers`
- PR #98 (`0b623d4`): `fix(layout): list numbering, column splitting and vertical text gaps`
- PR #99 (`ae14152`): `fix(layout): line breaking, form controls, lists, columns and vertical text`
- PR #100 (`19dfc20`): `fix(layout): right-to-left text, footnotes, vertical text and painter data`
- PR #101 (`9196ec8`): `fix(layout): flex min width, fixed table columns, list markers and projection`
- PR #102 (`6c577ed`): `fix(layout): right-to-left tables and lists, hr and missing glyph width`
- PR #103 (`47e6f10`): `fix(layout): right-to-left block position and markers, inside borders`

CI on `master` at `47e6f10` (merge of PR #103) passed: https://github.com/chinmay-sawant/blinkless/actions/runs/51327704258

Full changelog: https://github.com/chinmay-sawant/blinkless/compare/v0.2.1...v0.2.2
