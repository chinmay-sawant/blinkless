# Layout engine

`internal/layout` turns a parsed HTML tree and its CSS into boxes and a drawing list. The public `layout` package exposes that list as `DisplayList`. Nothing here writes a PDF page or paints a page bitmap; the drawing list is the output.

Public boxes are CSS pixels, y down, origin at the top left. `DisplayList` operations are canvas points (1 point is 1/72 inch, and 1 CSS pixel is 0.75 points), y down; for text, Y is the baseline (`layout/displaylist.go:16-19`, `:30-44`).

## The display list

`layout.DisplayList` (`layout/displaylist.go:242`) and `DisplayListOptions` (`:254`) return a `Display` (`:158-221`): `Ops`, `OpOwners`, an `Order` index in paint order, `Boxes`, the canvas size in CSS pixels, and the point/pixel conversion factors. `DisplayOp` is the internal `Op` type under an exported name (`:64`); the record itself is `internal/layout/layout.go:424`.

- Operation kinds (`layout/displaylist.go:122-150`): fill and stroke rectangles, line, text run, image, link URI, list bullet, and table grid run. Two kinds carry no paint: `DisplayOpNoop`, which the overflow clip pass writes when it removes an op, and `DisplayOpUnknown`, the boundary marker for a blend or isolation group.
- A print layout is fitted to the canvas width before it returns: when the laid-out content draws past it, `DisplayListOptions` re-runs `LayoutContext` with `Zoom = width/contentWidth` (`layout/displaylist.go:406-430`), the same factor the native PDF path applies as smart shrinking. Fixture 47 is the pin: its 1.23x-scaled absolute background drew 86pt past the one-page canvas before the fit, and a paginating consumer split the document (`internal/layout/fixture_47_certificate_test.go`). Screen media does not fit.
- Paint order comes from `ilayout.PaintOrder` (`internal/layout/paint_order.go:14`). That is the sequence a painter should follow so z-index, the outline layer, and backgrounds below content come out right; `DisplayOrder` exposes it to callers (`layout/displaylist.go:478`).
- `Boxes` comes from `PlacedElements` (`internal/layout/placed.go:29`) converted to CSS pixels by `boxesFrom` (`layout/layout.go:111-138`).
- An image op keeps its encoded bytes. When orientation or a clip cannot stay in those bytes, that one op is re-encoded as a PNG (`internal/layout/image_exif.go:497`; callers at `internal/layout/layout_images.go:384` and `internal/layout/clip_path.go:535`). That is the bitmap fallback, not a picture of the page (`layout/displaylist.go:223-241`).

The engine entry is `ilayout.LayoutContext` (`internal/layout/layout.go:1178`). `Result` (`:167`) carries the ops, canvas bounds, the box tree, and the retained styles and box root (`:167-223`). An unset viewport width falls back to 1024 CSS pixels (`layout/displaylist.go:23`, `:457-470`); an unset height uses that width as the percentage-height containing block. Canvas height is the taller of the content and the requested minimum (`layout/displaylist.go:188-193`).

No page splitter and no PDF writer remain in the tree. `page-break-*` values are still parsed onto the style (`internal/layout/style_properties.go:1594-1595`), but nothing splits the list. One path still treats `Options.Height` as a page boundary. Multicol snaps its column lines there (`internal/layout/multicol.go:360-367`). `IndependentBlocks` (`internal/layout/independent_blocks.go:21`) reports body children that can be laid out one at a time; only tests consume it today.

## Screen pixel alignment

Layout is exact in CSS points. Border widths, table rules, text decorations, and outlines keep the value the stylesheet asked for (`internal/layout/style_values.go:493-510`, `:512-518`); nothing floors them onto a device grid in computed styles, layout geometry, boxes, or hit testing. A widthless border shorthand takes the CSS initial medium, 3 CSS px = 2.25pt (`internal/layout/style_values.go:375-432`, default at `:425-427`), and an outline with a visible style and no width takes the same medium (`internal/layout/outline.go:38-48`).

A consumer that paints a screen raster opts in at the display-list boundary: `layout.SnapDisplayToDevicePixels` (`layout/displaylist_snap.go:36`) returns a copy whose positive `OpStrokeRect` and `OpLine` widths are quantized to `max(1, floor(cssPx*dsf+1e-6))/dsf` CSS pixels (`layout/displaylist_snap.go:68-81`), converting through `cssPxToPt = 0.75` (`layout/displaylist.go:15`). Coordinates, `Boxes`, `Order`, the canvas size, and payloads are untouched. `OpGridRun` segments keep their exact widths (`layout/displaylist_snap.go:50-63`), because a collapsed table row replays as one batched run. A print consumer replays the unquantized list, so print geometry stays exact. A nil display is `ErrNilDocument` and a non-finite or non-positive device scale factor is `ErrBadDeviceScale` (`layout/errors.go:9-15`).

## Element patches

`internal/layout.RelayoutSubtree` (`internal/layout/relayout_subtree.go:55`)
re-places one element's subtree inside the placement a `Result` already holds.
It resolves the subtree's styles from the parent's resolved style, lays the
element out in the width its kept box carries, splices the new operations over
the range the old box owned, shifts the operation tail when the count changes,
and updates the box tree and the ancestor ranges. The element keeps its place
and its size; a change that moves or resizes it is refused, so the boxes after
it stay valid.

The public `layout.RelayoutElement` (`layout/relayout_element.go:82`) finds the
element by id, calls `RelayoutSubtree`, and returns an `ElementPatch`. The patch
carries the element's operations, owners, and boxes, its old and new bounds, and
`Display`, the whole patched page. A host adopts `patch.Display`: a count change
moves every later operation index and the paint order and owners with it. The
element subset is for inspection, not manual splicing.

`Display` keeps the placement it was built from in an unexported field
(`layout/displaylist.go:215`) and the scale a print layout was fitted to in
another (`layout/displaylist.go:220`), so a later patch uses the same scale as
the page it patches.

That retained placement is opt-in. `layout.Options.RetainState` asks for it,
and `DisplayListOptions` keeps the placement only when the option is set
(`layout/displaylist.go:337`). Without it the placement is dropped when the
layout returns, and the resolved styles and the box tree the layout built
become garbage instead of living as long as the display does. A host that
patches asks for it, and `RelayoutElement` refuses a display without it
(`layout.ErrNoRetainedState`).

The retained state is not free. On a page of 283 elements a display keeps
579 KB alive with the retention on and 302 KB with it off, so the state costs
277 KB per laid-out page on the machine that recorded the benchmark. Most of
that is the resolved styles: the style store keeps the distinct styles of a
page in backing arrays, one `ResolvedStyle` record is 5872 bytes, and the
first array holds eight records and the arrays grow from there to sixty four
(`internal/layout/style.go:1066`). The rest is the box tree, about 420 bytes
per element. The measurement is `BenchmarkDisplayRetainedBytes` in
`layout/displaylist_retain_test.go`.

The patch uses two pieces that already live in the engine:

- `resolveStylesForSubtree` (`internal/layout/style_subtree.go:27`) cascades
  one subtree and no other branch, so a host can re-style one branch without
  re-cascading the document. Its test pins that the subtree pass inherits the
  same parent style, the same used font size, and the same custom properties
  as the full-document walk (`internal/layout/style_subtree_test.go:86`).
- `Result.boxForID` and `Result.nodeForID`
  (`internal/layout/layout_state.go:14`, `:26`) find the placed box and the
  laid-out node for one id, searching table cells too.

## Selector index

`internal/style/ruleindex.go` (package `internal/style`, moved out of
`internal/layout`; it imports only `internal/css` and `internal/html`) narrows
the selectors one style pass has to test. `NewRuleIndex`
(`ruleindex.go:70`) walks every sheet once and puts each selector in the
bucket of its rightmost compound: an id, else the first class, else the tag,
else the universal bucket (`ruleBucket`, `ruleindex.go:46`). One key is enough because every key a selector lists
must be present for the selector to match.

The index keeps the element cascade and the generated-content pass apart:
`RuleIndex.host` holds selectors that end on the element, `RuleIndex.pseudo`
holds selectors that end on `::before` or `::after`, and `RuleIndex.content`
records whether any pseudo rule declares `content`, so the generated-content
walk can skip pseudo matching when no rule can generate content
(`ruleindex.go:35`). `Candidates` (`:320`) returns the selectors
whose rightmost compound can match the node, and `SortCandidates` (`:397`)
restores the sheet, rule, and selector order the linear walk used, so
equal-order ties keep their result.

`styleContext.matchedRules` (`internal/layout/style_match_cache.go:532`) takes
the pass's shared index (`sharedRuleIndex`, `style_match_cache.go:149`, built
by `style.NewRuleIndex` at `:140`) and asks it for candidates before the
media, container, and `@supports` gates. The
matcher still walks every part of a candidate. `forEachClass`
(`ruleindex.go:414`) splits class attributes on the same Unicode
whitespace the matcher uses (`internal/css/match.go:789`, `:818`), so the index
never skips a class the matcher would accept. The generated-content path builds
its own index (`engine.styleRuleIndex`, `internal/layout/pseudo_content.go:116`).

`css.Document.UsesStatePseudo` lets a host skip a redraw for `:hover`,
`:active`, or `:focus` when no selector can match that state
(`css/state_pseudos.go:13`).

## One-pass grid paths

Two grid fast paths build each item once instead of measuring and then placing.
`layoutStandardGrid` tries them in order (`internal/layout/grid.go:110`,
`:116`).

- **Single column.** `canBuildSingleColumnGrid` (`grid_single.go:9`) accepts a
  one-column grid with no explicit rows or areas, no non-`auto` auto-rows, and
  one item per row with no column offset or span. `layoutSingleColumnGrid`
  (`:56`) builds each item once at its final row top from the resolved track
  width, keeps row gaps and gap rules, applies justify and align-content, and
  resolves the used height. Explicit rows or areas, placement, spans, and
  percentage heights stay on the two-pass path.
- **Multi-column auto rows.** `canBuildAutoRowGrid` (`grid_auto_row.go:30`)
  accepts a grid with two or more columns, auto-sized rows, one item per cell,
  and row-major fill order. It builds each row's items at the cell widths,
  takes the tallest item as the row height, and stretches shorter items by
  extending the border box and regenerating their background and border chrome.
  It falls back for percentage heights, explicit placement, out-of-flow items,
  transforms, blend or isolation groups, clipping, flex, multicol, table,
  subgrid, vertical writing, and nested grids that need a measure pass
  (`grid_auto_row.go:56-204`).

## How a document gets there

1. `html.Parse` builds the tree (`internal/html`).
2. `css.Apply` attaches stylesheets.
3. `layout.DisplayList` calls `ilayout.LayoutContext`, which resolves styles, loads the default face from `internal/fonts`, and emits operations.

`ResolveStyles` (`internal/layout/layout_section.go:15`) exposes the same cascade for callers that need style pointers, and `NodeWithWorkspace` (`:40`) builds one already-styled node. The parse and match layer is described in `06-css.md`; the cascade and its acceptance gate live in `internal/layout/style_cascade.go` and `internal/layout/style_value_accept.go`.

## What layout owns

- Block, inline, table, flex, grid, multicol, and float placement
- The drawing list (`Op` / `DisplayOp`)
- Font choice and glyph positions through `internal/fonts`
- Paint appearance resolution for replay consumers: `StyleOf` (`internal/layout/paint_style.go:18`) resolves fill color, alpha, stroke width, and fake bold for an op, and `FakeBoldFor` (`:42`) answers the fake-bold question, which `layout.DisplayFakeBold` exposes (`layout/displaylist.go:486`)

## What it does not own

- Fetching URLs (`internal/load`)
- Writing image files or page rasters. The page image pipeline was removed; the only encoder left is the single-op PNG fallback (`internal/layout/image_exif.go:497`).
- Producing PDF files, page numbers, headers, footers, outlines, or a table of contents. The PDF writer is gone from this tree.
- JavaScript. `<script>` is parsed as raw text and never executed.

## Geometry fixes from the review waves

Waves B and E fixed five defects found by the wave A CSS review and one found by the wave D geometry recheck. The rows and their evidence live at `plans/v0.0.1/html-css-json-compatibility-checklist.md:141-146`. All six are in the current tree.

**C1, distributed justify-content kept the gap.** `justifyDistributed` (`internal/layout/flex.go:1338-1367`) subtracts the fixed gaps before it shares the leftover space, then adds the shared amount on top of the gap. Row lines call it at `flex.go:1331-1332`, columns at `internal/layout/flex_columns.go:410-411`.

**C2, `fr` tracks share free space.** `distributeFrGridTracks` (`internal/layout/grid_tracks.go:274-296`) sizes fractional tracks from the space left after the non-flexible bases, divides by the total of the `fr` values, and floors each track at its own base size. The state and share passes are `frGridTrackState` (`:300-321`) and `frTrackShare` (`:325-353`); the entry is `resolveGridTrackSizes` (`:404-437`). Column intrinsics keep min-content and max-content separate (`:144-151`): the smallest width the content can take, and the width it wants without wrapping. That separation is what stopped `1fr` tracks from sizing from their content.

**C3, normal line height comes from face metrics.** `lineHeightOf` (`internal/layout/line_height.go:13-23`) returns a declared line height or `normalLineHeight` (`:30-50`), which reads the face's horizontal-header table (`hhea`) ascent, descent, and line gap (`:52-94`) and rounds each to whole CSS pixels. The 1.2 ratio remains the fallback when the face is unusable (`internal/layout/inline_collect.go:13`; `line_height.go:33`, `:46`). Residual: the rounding at `line_height.go:40-44` differs from the raw ascent and descent paint uses (`internal/layout/inline_paint.go:1824-1838`), a drift smaller than the 1.0 px geometry tolerance recorded by the wave D recheck.

**C4, root margin reporting.** `applyRootBoxMargins` (`internal/layout/root_margin.go:35-46`) shifts the body box by the collapsed first-child top margin (`applyRootBodyMargins` `:169-188`) and lets the escaped bottom margin extend the html height (`extendRootHTMLHeight` `:192-210`). In-flow children do not move (`:9-14`). Limits: the body shift applies only when the body's own top margin is zero (`:169-172`), and nonzero body margins keep the older stacking with a height correction (`rootBodyTopCorrection` `:216-234`).

**C5, a flex item's auto height encloses floats.** `isFlexItemNode` (`internal/layout/flex.go:1302-1317`) marks direct children of flex containers. `buildBlock` forces a fresh float state for them (`internal/layout/layout.go:1651`; `pushBFCFloatsForce` `internal/layout/layout_flow.go:849-871`), so the item height includes floating descendants.

**C6, absolute boxes anchor to the initial containing block.** `flowAbsCB` (`internal/layout/layout_flow.go:309-349`) returns the padding box, which is the content box plus the parent's padding, for a positioned, transformed, or containment parent; the initial containing block (the viewport box) for a root body with no containing-block ancestor (`absAnchorsToICB` `:365-381`); and the content box otherwise. The ICB height is the viewport height (`:284-287`). `TestAbsPositionedRootBodyAnchorsToICB` (`internal/layout/css_review_02_test.go:261-297`) pins both the plain body and the `position:relative` body against the Chrome reference in its comment. Remaining scope: absolute children of non-positioned intermediate blocks and `html{position:relative}` still use the immediate parent box (checklist row CSS-REVIEW-02-C6).

## text-wrap-style: balance

- The acceptance gate takes `auto`, `balance`, and `stable` (`internal/layout/style_value_accept.go:185-186`); the `text-wrap` shorthand takes at most one mode and one style (`:329-363`).
- `balanceCanApply` (`internal/layout/inline_balance.go:92-102`) requires `balance`, no cap on the number of rendered lines, no first-line indent, and no active float.
- `balanceLineWidth` (`:44-72`) packs the segment at full width and gives up outside two to six lines or when an item cannot fit whole (`:79-90`, `:129-162`). Inside that window it bisects for the widest width that keeps the line count, starting at 80% of the average normal line width and stopping when the remaining range is under one CSS pixel (constants `:12-19`).
- `inline.go` computes the width lazily at the start of each forced-break segment, meaning the items between two `<br>` tags (`internal/layout/inline.go:213-250`; `balanceSegmentWidth` `inline_balance.go:106-108`, `inlineSegmentEnd` `:114-122`), and breaks at `min(lineW, balanceW)` while alignment keeps the full line width (`inline.go:276-281`).
- Limits: `stable` wraps greedily like `auto` (`inline_balance.go:3-10`). `pretty` and `avoid-short-last-line` are rejected by the acceptance gate and fall back to greedy wrapping (`style_value_accept.go:357-358`). Blink tries a dynamic-programming breaker (ScoreLineBreaker) before its bisection; the two agree on the pinned cases and can pick different break sets when uneven word widths leave several valid sets (`inline_balance.go:31-35`).

## The declaration acceptance gate

`supportedDeclaration` (`internal/layout/style_value_accept.go:83-113`) is the single check that decides whether a declaration's value is usable. The cascade and the `@supports` probe share it:

- Custom properties, CSS-wide keywords, and values containing `var()` pass with no property check (`:89-105`).
- Everything else goes through `declarationValueAccepted` (`:137-207`) and its extended tables (`:427-473`, `:481-588`). A property with no entry is accepted (`:585-586`, rule stated at `:126-134`).

The cascade calls the gate before a declaration can win: author sheets (`internal/layout/style_cascade.go:647`), inline style (`:658`), and pseudo-element rules (`:712`). An invalid later declaration cannot replace an earlier valid one. `engineSupportsProperty` (`:1614-1648`) applies the same predicate and then checks that a property handler exists, so `@supports (display: bogus)` is false.

This is the gate that keeps `pretty` and `avoid-short-last-line` out of line breaking and stops an invalid `display` value from removing a box. The table models all 90 advertised implemented properties after the grid and grid-template grammar landed (`style_value_accept.go:519-522`; checklist row CSS-01b). An unlisted property still relies on its applier to drop a bad value, so an invalid higher-priority value for an unmodeled property can win the cascade.

## Generated content

`::before` and `::after` become ordinary boxes (`internal/layout/pseudo_boxes.go`).

- `pseudoBox` makes a node named `::before` or `::after` whose parent is the host, with the pseudo-element's computed style and one child: the content text, or an `img` for `content: url()`. The image goes through the same resolver as any `<img>`.
- The node is never added to the DOM, so selectors and counters see the source tree. Layout reads child lists through `engine.kids`, which puts the box first or last. Block flow, inline collection, flex, grid, cells and width measurement all use it, so the box follows the same rules as an element.
- `blockifyPseudo` makes the box block-level when it floats, is absolute or fixed, or sits in a flex or grid container.
- `content: none`, `content: normal` and `display: none` make no box. Neither does empty content on an inline box outside flex and grid, because there is nothing to paint.
- Elements without a content box (`img`, `br`, `input` and other replaced elements) and columns (`col`, `colgroup`) get no generated boxes.
- Tables, row groups and rows read `engine.tableKids` (`internal/layout/pseudo_table.go`), which puts the box in an anonymous cell, inside an anonymous row unless the host is a row. A `table-cell` box outside a row gets the shrink-to-fit width of the anonymous table around it.
- A paint-only restyle declines a tree that holds generated boxes, because it would not refresh their styles (`matchKeptElements`, `paint_restyle.go`).
- Limits: an absolute pseudo-element of a table, row group or row is not painted. Adjacent `table-cell` boxes outside a row do not share one anonymous table. `::marker` is not one of these boxes.

## Out-of-flow boxes inside a line

An absolute or fixed box does not break the line it is written in (`internal/layout/inline_abs.go`).

- `collectInlineRun` keeps the box inside the run. Collection skips it at any depth and marks the inline item before it (`deferInlineAbs`).
- Painting that item records the box's static position: the end of the item, or the next line for a block-level box. A run with no in-flow content makes no line box.
- A `position: relative` inline ancestor is the containing block. Its rectangle is the union of the items it painted (`recordInlineMarks`).
- The box is built after the flow, like other out-of-flow boxes.

## Tables and the parser-inserted tbody

The HTML parser inserts an implicit `tbody` when it sees `tr`, `td`, or `th` directly under a table (`internal/html/tables.go:78-85`). Layout does not need the source to write `<tbody>`:

- `collectTableRows` (`internal/layout/layout_tables.go:354-391`) flattens row groups into header, body, and footer rows. A `display: table-header-group` child supplies header rows, the first `display: table-footer-group` child supplies footer rows, and any other row group (including a second footer group) is body. `buildTable` (`layout_tables.go:9-19`) lays them out in that order, so a `<tfoot>` written before `<tbody>` still comes last (CSS 2.1 section 17.2). The user-agent style sheet gives `tbody` `display: table-row-group` (`internal/layout/style_values.go:1729-1731`), so the implicit wrapper is collected like a written one.
- A rowspan above the footer stops at the last row before it (`placeTableCells`, `layout_tables.go:434`). Layout places the footer once, after the last body row; it does not split the canvas into pages.
- Repeating a header or footer on each page is the paginating backend's job. `ExtractPaginationMeta` (`internal/layout/pagination_export.go`) marks the cells with `PrintBox.IsThead` and `PrintBox.IsTfoot`; `markFooterCells` (`layout_tables.go`) sets the footer flag for the first footer group only. A footer cell's op range, collapsed grid lines included, holds no body ops, so it can be copied as one block.
- `resolveHeaderRows` (`layout_tables.go:408`) validates the header count after empty rows are stripped and falls back to a leading band of `th` rows. Footer rows are not passed to it, so they never count as a header.
- `useBlockForTableDisplay` (`internal/layout/table_display.go`) treats `display: table` as a real table when a child is `tr`, `tbody`, `thead`, `tfoot`, `colgroup`, `col`, or `caption`, or when `isCSSTable` finds only rows or row groups of cells by computed `display`. Anything else is a block sized to its content, because the table builder skips it. `isTableDisplay` lists the table display values, and `buildTable` (`layout_tables.go`) is the entry.
- CSS `height` on a cell or a `<tr>` is a minimum row height (`internal/layout/table_row_height.go`), kept even when the row has no ink. A cell's height includes its padding and border unless `box-sizing: border-box`. Percentages on cells and rows are not applied. A `<tr>` with a height and no cells is kept as a spacer row; other empty rows are dropped.
- `height` on a table is a minimum border-box height. `growRowsToTableHeight` (same file) gives the surplus to body rows without a height, in proportion to their content, then to all body rows, then to header and footer rows. A percentage needs a definite containing block height.
- The HTML `width` and `height` attributes of `table`, `td`, `th` and `height` of `tr` are presentational hints below every author rule (`internal/layout/table_hints.go`).
- In a table with `width: auto`, a column takes the largest CSS `width` its cells give, never under its min-content width (`internal/layout/table_cell_width.go`). A percentage takes that share of the columns, and the table grows up to the available width to fit it. Spanning cells are sized from content.
- Cells are centred by default: the UA rules give `tbody`, `thead` and `tfoot` `vertical-align: middle`, and `tr`, `td` and `th` `inherit` (`internal/layout/style_values.go`). `valign` is a presentational hint. `vertical-align: revert` returns to these values. A cell is measured in a throwaway box so its lines carry the same strut as when painted (`internal/layout/layout_measure.go`). Vertical-writing cells are not shifted, and `display: table-cell` outside a table stays at the top.
- A table of spacer rows alone has no columns or border spacing but has the rows' height.
- The prepare tolerance test pins the parser side of the same shape (`internal/convert/prepare/tree_tolerance_test.go:5`, `:96-127`).

## Vertical writing

`writing-mode: vertical-rl` and `vertical-lr` turn a block's text a quarter turn and break it into columns (`internal/layout/inline_vertical_flow.go`):

- `breakVerticalColumns` measures the words as if they were horizontal and runs the normal line breaker with the box height as the line width. Each line becomes one column. `vertical-rl` places columns from the right edge leftward, `vertical-lr` from the left edge rightward.
- `verticalLineLimit` picks the column length: the box's own `height`, else the height of a vertical parent, else the page content height (`Options.Height`), capped by `max-height`.
- A box that shrinks to fit (flex item, float, inline-block, absolute box, table cell, or a child of a horizontal block) is as wide as its columns (`measureCellMinMax`, `layout_measure.go`).
- A table cell sizes its row from its columns, and from its CSS `height` when that is taller; a definite height is also the column length (`internal/layout/table_cell_vertical.go`).
- The path takes text, `br`, and plain inline elements such as `b`, `span`, and `a`. A block holding anything else (block children, images, inline-blocks, floats, positioned or relatively offset spans, blend effects, generated `::before` or `::after` content, upright glyphs, RTL) keeps the older layout, where each run is one unbroken line.
- Limits: block children stack downward, not sideways; `text-align` along the column, margins and backgrounds of inline spans, `line-clamp`, and `text-overflow` are not applied; `sideways-rl` lays out like `vertical-rl`; `sideways-lr` columns read bottom to top.

## Multicol balance

`buildMulticol` (`internal/layout/multicol.go:26-34`) implements `column-count`, `column-width`, `column-gap`, `column-span`, and `column-fill: balance|auto`. Balance is the initial value (`balance := style.ColumnFill != overflowAuto` at `:374`).

- A single anonymous text item goes through `placeMulticolAnonColumns` (`:442-567`), which lays the strip out at one column width and shifts line bands into the following columns. Item batches go through `placeMulticolLine` (`:694-746`) with `target = totalH/nCols` (`:707-713`).
- `advanceMulticolColumn` (`:761-779`) starts a new column when the next item would overflow the usable height, or when balance has passed its target.
- Content past the last column is never dropped. `multicolOverflowsInline` (`internal/layout/multicol_overflow.go`) sends it to overflow columns beside the box when the author constrained the column height (`column-fill: auto` with a height, or `column-height` with `column-wrap: nowrap`), and otherwise to further rows. `column-fill: balance` with a plain `height` stays unclamped, for the reason below. A float written before text in the box does not change this: its own text is left out of the line count and it stays in the first column (`multicolStripBaselines`, same file). A float with text that is taller than the column fragments with the strip instead (`splitTallFloats`), and `fragmentFloatChrome` (`internal/layout/multicol_float_chrome.go`) slices its backgrounds and borders at the same column edges. Corners are squared on a cut edge; `box-decoration-break: clone` is not applied there.
- Wrapped rows are separated by `row-gap` (`multicolRowGap`, same file): rows set by `column-height`, or by `column-wrap: wrap` with `column-fill: auto` and a height. Rows that are page strips, and `column-wrap: nowrap`, get no gap.
- Balance does not clamp the usable column height to a definite container height; only `column-fill: auto` does (`:611-625`). The comment records why. Flex stretch rebuilds children with a Height. The height resolver cannot tell that Height apart from an author height, so capping balance to it made a short fixture snap to a new page repeatedly.
- A multicol line never straddles a page boundary. `multicolColumnHeight` (`:585-642`) snaps to the next page when too little space remains, and `TestMulticolLinesDoNotStraddlePages` (`internal/layout/multicol_test.go:188-257`) checks that every text op's ascent and descent, the space its glyphs occupy above and below the baseline, stays inside one page of `Options.Height`.
- The wave B normal-line-height fix changed the line metrics. The same wave adjusted `multicol.go` to keep the no-straddle invariant (`temps/waveB-followups.md:85-87`), and the test now derives the line box from face metrics instead of the removed 1.2em estimate (`multicol_test.go:226-228`).
- Limit: floats and absolute boxes inside columns use the ordinary block formatting context path. Chrome balances floats across columns; this engine does not (`multicol.go:32-33`).

## Fidelity evidence, current numbers

- Drawing-list tests: `make golden` runs `TestDisplay` in `./layout`.
- Geometry runs (2026-10-09): 11 flex, grid, logical-property, and text fixtures compared against Chrome `143.0.7499.40` at 1024x768 with a 1.0 px tolerance. The wave A baseline had 101 of 215 like-for-like units within tolerance, where a unit is one element box measured in both engines; the wave D recheck after the C1-C5 fixes had 151 of 215 (`documentation/fidelity.md:57`). These are per-case comparisons, not a parity claim.
- Chrome cases: `test/chrome` holds 40 selected Flexbox targets. The manifest records 26 completed and 14 blocked (`test/chrome/README.md:26`). The blocked root causes are clustered in `temps/chrome-cases/blocked-dossier.md`; the CAT-07 row points there (`plans/v0.0.1/html-css-json-compatibility-checklist.md:116`). The dossier notes that the C6 fix closed the panel deltas in cases 17, 18, and 19, and that everything else was still open at its date (`temps/chrome-cases/blocked-dossier.md:15-20`).
- Defect rows and evidence: `plans/v0.0.1/html-css-json-compatibility-checklist.md:141-146` for C1 through C6.

## Cache lifetime during interactive layout

Grid track intrinsic measurements belong to one layout pass. Their keys contain
node and resolved-style pointers, so the old process-wide `trackKidMemo` kept
obsolete document trees and style chunks alive. The memo now lives in
`gridCaches` on the engine (`internal/layout/grid_memo.go:9-14`), is cleared by
`releaseScratch` (`internal/layout/layout.go:901`), and nested measurements in
the same pass can still reuse it.

Flex container builds borrow the resolved style (`internal/layout/flex.go`,
`internal/layout/aspect_ratio.go:5-15`). Only an aspect ratio that supplies an
auto height allocates a private copy. The original cascade record stays
immutable.

The public element-patch fingerprint memo uses weak result and document keys
(`layout/relayout_element.go:77-78`) and is capped at 1024 entries, cleared
wholesale on overflow. The sibling-selector memo uses weak node keys and weak
sibling-data values (`internal/css/match.go:93`), and the attribute memo uses
weak node keys (`internal/css/match.go:664`). A collected key or value makes
the entry a miss, which recomputes from the live document. The dead map entry
and its strings stay until the existing soft-cap eviction or the fingerprint
cap clears them. The sibling and attribute memos evict at a 2048 soft cap and
clear at 16384. These caches do not own the document's lifetime.

The shared style free list is process-wide as well. It retains at most 32
chunks of 16 records (`internal/layout/layout_chunks.go:68-78`), about 2.9 MiB
at the documented 5872-byte record size. That stays below the 4 MiB test bound
in `TestStyleChunkPoolMemoryBound`; it is a reuse pool for successive full
layouts, not a layout cache.

Collection tests cover discarded grid trees, selector trees, CSS documents,
and released layout results (`internal/layout/grid_lifetime_test.go`,
`internal/css/match_lifetime_test.go`, `layout/relayout_element_fast_test.go`).
