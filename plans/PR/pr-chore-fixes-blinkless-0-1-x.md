# chore(layout): engine fixes and pagination exports from the ownframe and gowkhtmltopdf integration

## MERGE ORDER - read first

This PR must merge first. skialess, ownframe and gowkhtmltopdf depend on it. See sibling PRs for skialess, ownframe, gowkhtmltopdf.

The downstream repos pin blinkless commit `778ccf6` by pseudo-version in `go.mod`. Please use a **merge commit or a rebase merge, not a squash**. A squash creates a new commit and `778ccf6` is no longer reachable from master. Then every downstream `go.mod` pin has to be redone against the merged commit.

---

## Summary

- 21 commits of engine fixes found while wiring blinkless into ownframe and gowkhtmltopdf. Six of them are the latest, smaller fixes (shadows, rule visibility, overflow, clip-path, box-decoration-break, coalescing).
- Earlier commits export pagination data (`PaginationMeta`, `PrintBox`, document metadata, `@page` rules) so a PDF backend can paginate from the blinkless layout, and fix cascade, gradient, mask, border and positioning bugs.

---

## Motivation / context

- gowkhtmltopdf now uses blinkless as its layout engine, and skialess paints blinkless display lists. Each fix below came from a page that rendered wrong or that a painter refused.
- Issues: see **Related issues**

---

## Changes

### 1. The engine fixes since the first review

| Commit | Fix | Before | After |
|--------|-----|--------|-------|
| `fe573f1` | Blurred box-shadow layers stay circular (`stampOneOpRadiiY`) | `stampOneOpRadiiY` overwrote the Y radii of every chrome fill with the box's own. A shadow layer whose X radius had grown by its blur expand got an elliptical corner. skialess replays circular arcs only, so it rejected the whole display. | An op that already carries Y radii keeps them. |
| `7e65e3c` | `rule-visibility-items` shorthand sets both axes | The shorthand was an alias of `row-rule-visibility-items` only, so multicol containers and grid columns never got it. | It expands to `column-rule-visibility-items` and `row-rule-visibility-items`, like `rule-break`. The unused `aliasGapLonghand` helper is removed. |
| `4025889` | `overflow` visible axis, and two-token `text-emphasis-position` | `overflow-x: hidden` alone clipped only x (changed in `5a4ff3b`). `text-emphasis-position: under left` was rejected because the validity gate allowed only `over` and `under`. | A visible axis computes to `auto` when the other axis is hidden, scroll or auto (css-overflow-3 section 3.1), so y clips too. `clip` does not force it. The position grammar is `[ over \| under ] && [ right \| left ]?`, so `under left` and `left under` are valid. |
| `4909663` | An empty `clip-path` drops its mask group (`clip_path_empty.go`) | `inset(50%)`, `circle(0)` or a degenerate polygon paints nothing, but blinkless still wrapped the element in a mask group. skialess cannot buffer a masked group across a fixed or z-indexed band, so a visually-hidden label in a fixed header sent the page to the bitmap path. | At pop time, when the box size is known, the group made for the clip-path alone is removed: its ops are deactivated and its markers and group links cleared. A blend mode, filter or backdrop filter on the same element keeps its group. |
| `7a9cdf6` | `box-decoration-break: slice` cuts at line breaks (`inline_slice_chrome.go`) | A wrapped inline kept the full padding and border on every fragment, the same as `clone`. | `slice` lays the element out unbroken and cuts it at the breaks. The first fragment keeps the start chrome, the last keeps the end chrome, and a cut edge loses its border and rounded corners. The line breaker measures the reduced widths, wrap and hyphen splits mark their new cut edges, and under `direction: rtl` the start edge is the right edge. Also records this session's fixes in the changelog and moves the group marker code out of `layout.go` and the inline chrome painter out of `inline_paint.go` so the over-limit files do not grow. |
| `e3130fa` | Narrower coalescing guard | The guard added with `slice` stopped any item with slice chrome from merging into an item of another element, including a counter or marker run that used to share its box. | It applies only when both items are slice chrome of different elements. Two adjacent spans keep their own boxes and everything else merges as before. |
| `b7afd3d` | A patched element keeps its paint order among positioned elements (`blend_group_scope.go`, `relayout_ancestor_paint.go`) | A hover patch laid out one element alone and numbered its positioned ancestors from 1. A row inside a fixed sidebar got a lower `PositionedSeq` than the sidebar's own background and painted under it, so the row vanished on hover in ownframe's vector replay path. | A full layout numbers positioned elements 256 apart and records the numbers on each box. A patch reuses its ancestors' numbers and numbers its own subtree one apart inside the gap after its base, so spliced ops sort between the earlier and later untouched ones, even when a tooltip adds or removes positioned elements. Same commit repoints four catalog rows at renamed symbols and regenerates the compatibility matrix, which fixes the CI job "claim, catalog, and matrix gates". Tests: `layout/relayout_positioned_seq_test.go`; the existing tooltip and batch parity tests caught my first, simpler numbering. |
| `778ccf6` | Plain text no longer builds a feature string per run (`text_kerning.go`) | `5a4ff3b` made `kernTextWidth` call `textShapingFeaturesRequested` for every style whose kerning is not `normal`. It built the full OpenType feature string (a map, a builder, three `strings.Fields` slices) per text run. A large redraw went from 2,219 to 12,900 allocations per op and failed ownframe's performance gate. | The check returns false at once when no variant property or `font-feature-settings` is set. `LargeRedraw` is back to 2,208 allocs/op. Tests: `internal/layout/text_shaping_features_test.go` holds the early exit to the full computation and requires zero allocations for a default style. |

### 2. Pagination and print exports for the PDF backend

- `0980a2f` Opt-in `PaginationMeta` seam on `Display`: `PrintBox`, `PaginationMeta`, `ExtractPaginationMeta` in `internal/layout/pagination_export.go`. Off by default (`Options.IncludePagination`), so image-only callers pay nothing. Test: `TestDisplayListIncludePagination`.
- `a503396` `PrintBox` gets the full pagination style fields (display, flex-wrap, position, float, margins, heights, callout chrome flag). `gap` shorthand now keeps `calc(...)` values with inner spaces whole.
- `4e20157` Exports document metadata, `@page` rules and `PrintBox` bookmark fields.
- `787a3d3` Also in this commit: `PrintBox` exports `WKTarget`, sticky id and insets, and overflow; `Display.AnchorVisible`; exact-point viewport (`ViewportWidthPt`, `ViewportHeightPt`) and opt-in `NormalLineHeightRatio`; `PaginatedPDF` flattens perspective to an affine.

### 3. Cascade and positioning

- `787a3d3` A later declaration must be valid (checked through the property applier on scratch styles) before it can replace an earlier winner. New accept-table grammars for grid tracks, columns, column-rule, logical borders, text-stroke, line-break, overflow-clip-margin and border-image. An absolute box uses the nearest positioned ancestor's padding box, percent insets resolve against it, and relative boxes join paint order. Absolute img, svg and hr are placed and painted. `Op.ZIndex` is `int32` to keep `Op` at 256 bytes. Test expectation fixed: column-rule-visibility `around` and `all` paint only the gap rule (css-gaps-1 3.4).
- `5a4ff3b` Cascade validity plus SVG, text, box, multicol and container fixes for gowkhtmltopdf.
- `bea7b63` iframe and frame sizing, math vertical-align, `shape-outside` polygon, min-intrinsic sizing.
- `6735cf5` Property demo fixes: masks, clip-path, block-step, floats, multicol, MathML, anchors, bidi, exclusions.

### 4. Visual validation fixes

- `5ac593a` Twelve discrepancies: `backdrop-filter` bounds follow the box when a flex parent shifts it (group markers now sit inside `opStart..opEnd`), clipped background images are cropped by pixel (`cropBackgroundImageOp`), and clipped borders keep the exact gap (`LineInset` set in `clipBorderOps`). Three new tests in `visual_validation_fixes_test.go`.
- `016b755` Hanging alignment (`vertical-align` is no longer inherited), grid and multicol rule occupancy (`around` and `between` follow which tracks hold cells; outer content-edge rules removed), new `box-snap` consumer (`box_snap_apply.go`), `word-spacing` carried on text ops (`DisplayWordSpacing`), and `box-decoration-break: slice` fills no longer grow across lines.
- `de82a84` Continuation lines drop the collapsible space after a wrapped inline unless the text is `pre` or `pre-wrap`. Border-boundary arcs carry their own bounding box (all four used to draw at the child top-left).
- `425f634` Fixed backgrounds anchor to a viewport grown to the box, for full-page captures.
- `a09239a` Gradient mask layers re-render at laid-out size; `background-attachment: fixed` outside the viewport keeps the box origin; the clamp marker follows the last word without the wrap space.
- `52e72d5` CSS gradient stops (lengths, two-position stops, radial shape and size, premultiplied fade), `baseline-shift` on inline boxes, `baseline-source: last`, `block-ellipsis: auto`.
- `eab84fd` `background-clip: text` paints the gradient through the glyphs; `mask-border-source` accepts gradients; `background-position-inline` and `-block` accept `start` and `end`.

### 5. Lint

- `7986aea` Deletes 16 superseded helpers (grepped across all three repos), clamps int32 conversions for z-index and sequence stamps instead of suppressing gosec, drops never-used parameters, and brings `scripts/file-size-allowlist.txt` current at 12 files.

---

## All commits (23, oldest listed last)

| Commit | Message |
|--------|---------|
| `778ccf6` | perf(layout): skip the feature string when a style requests no shaping features |
| `b7afd3d` | fix(layout): keep positioned paint order when a patch is spliced into a full layout |
| `e3130fa` | fix(layout): only keep separate slice elements apart when coalescing |
| `7a9cdf6` | feat(layout): box-decoration-break slice cuts the fragment edges at line breaks |
| `4909663` | fix(layout): drop the mask group of a clip-path that clips everything |
| `4025889` | fix(layout): clip the visible overflow axis and accept two-token text-emphasis-position |
| `7e65e3c` | fix(layout): rule-visibility-items shorthand sets both column and row axes |
| `fe573f1` | fix(layout): keep blurred shadow layers circular by not restamping Y radii |
| `4e20157` | feat(html,css,layout): export document metadata, @page rules, and PrintBox bookmark fields |
| `7986aea` | fix(lint): clear lint gate and remove unused layout helpers |
| `bea7b63` | fix: iframe/frame-sizing, math vertical-align, shape-outside polygon, and min-intrinsic-sizing |
| `5a4ff3b` | fix: cascade validity, SVG/text/box/multicol/container fixes for gowkhtmltopdf |
| `787a3d3` | fix(layout,css): cascade validity, padding-box abs containing block, print-backend exports |
| `a503396` | feat(layout): export full pagination style fields on PrintBox and preserve calc() in gap shorthand |
| `0980a2f` | feat(layout): export opt-in PaginationMeta seam on Display for paginating PDF backends |
| `5ac593a` | fix(layout): align backdrop-filter group bounds, crop clipped background images, and inset clipped borders |
| `016b755` | fix(layout): hanging alignment inheritance, grid rule occupancy, box-snap consumer, word-spacing carrier, per-line decoration fills |
| `6735cf5` | fix(layout): property demo engine fixes (masks, clip-path, block-step, floats, multicol, MathML, anchors, bidi, exclusions) |
| `de82a84` | fix(layout): trim wrap-leading spaces and place border-boundary arcs |
| `425f634` | fix(layout): fixed backgrounds anchor to a viewport grown to the box |
| `a09239a` | fix(layout): mask gradients at laid-out size, fixed backgrounds, ellipsis spacing |
| `52e72d5` | fix(layout): CSS gradient stops, baseline-shift, baseline-source last, block-ellipsis auto |
| `eab84fd` | fix(layout): clip gradient to text, mask-border gradients, logical bg positions |

---

## Impact

| Area | Impact |
|------|--------|
| **Performance** | Pagination data is opt-in (`Options.IncludePagination`), so image-only callers allocate nothing extra. `Op` stays at 256 bytes. |
| **Memory** | No new default allocation. |
| **Behavior / correctness** | Layout and paint output changes for the cases listed above (shadows, overflow, clip-path, slice decoration, gradients, rule visibility, cascade validity). |
| **API / CLI** | New exported fields on `Display` and `PrintBox`, new `Options` fields (`IncludePagination`, viewport in points, `NormalLineHeightRatio`). `Op.ZIndex` is now `int32`. |
| **Dependencies** | None added. |
| **Binary size / build time** | Not measured. |

---

## Breaking changes / migration

| Item | Migration |
|------|-----------|
| `Op.ZIndex` type is `int32` | Callers that assigned a wider int need a conversion. skialess, ownframe and gowkhtmltopdf are updated in their sibling PRs. |
| Pins | Downstream `go.mod` files pin `778ccf6`. Merge without squashing (see top). |

---

## Test plan

Seen passing in this tree after the last commit (`778ccf6`): `make test`, `make golden`, `make lint`, `make claim-scan` and `make matrix-check` exit 0. CI on this PR at `778ccf6`: lint, test + build, race, fuzz smoke, wasm contract, modules + govulncheck and "claim, catalog, and matrix gates" all pass.

- [x] `make test`
- [x] `make lint` (0 issues, `size-check` clean)
- [x] `make golden`
- [x] `make claim-scan` (re-run while writing this body: `claim-scan: clean`)

### Commands

```sh
make test
make golden
make lint
make claim-scan
```

---

## Screenshots / sample output

No visual surface committed in this PR. The fixes are covered by unit tests under `layout/` and `internal/layout/` (for example `text_emphasis_position_test.go`, `visual_validation_fixes_test.go`, `pagination_meta_test.go`).

---

## Related issues

- None filed. Relates to the sibling PRs for skialess, ownframe and gowkhtmltopdf.

---

## PR metadata checklist (author)

- [x] Self-assigned (`--assignee @me`)
- [x] Labels applied
- [x] Related issues filled (none exist)
- [x] Filled body committed under `plans/PR/pr-chore-fixes-blinkless-0-1-x.md`

---

## Follow-ups (out of scope)

- Re-pin downstream `go.mod` files to the final master commit if the merge strategy changes the commit ids.

---

## Diff stat by extension

Generated with `bash scripts/pr-diff-stat.sh origin/master` before this body file was added. The body file adds one more `.md` file and about 130 lines.

| Extension | Files | Insertions | Deletions |
| --- | ---: | ---: | ---: |
| `.go` | 240 | 20143 | 1805 |
| `.json` | 1 | 1 | 1 |
| `.md` | 2 | 33 | 1 |
| `.txt` | 1 | 9 | 5 |
| **Total** | **244** | **20186** | **1812** |

## Sibling PRs

Merge in this order, with merge commits (not squash):

1. blinkless: https://github.com/chinmay-sawant/blinkless/pull/76 (this PR)
2. skialess: https://github.com/chinmay-sawant/skialess/pull/1
3. ownframe: https://github.com/chinmay-sawant/ownframe/pull/161
4. gowkhtmltopdf: https://github.com/chinmay-sawant/gowkhtmltopdf/pull/96

🤖 Generated with [Claude Code](https://claude.com/claude-code)
