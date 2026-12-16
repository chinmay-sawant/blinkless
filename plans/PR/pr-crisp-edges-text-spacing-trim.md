# feat(layout): crispEdges at any zoom, adjacent text-spacing-trim, page implemented

## Summary

- Three CSS properties that the demo audit found only partly working now work in the PNG and PDF outputs: `shape-rendering: crispEdges` on any shape, `text-spacing-trim: normal` between adjacent fullwidth punctuation, and `page`.
- The branch also carries an earlier layout commit (`ba5fc79`): SVG marker `auto-start-reverse`, percentage image sizes, and stretched grid auto rows.

---

## Motivation / context

- The 625-property demo audit in `gowkhtmltopdf` (`testdata/properties/`) found three rows that a screenshot showed as identical or ignored: 528, 589 and 590, plus a stale "intentionally ignored" label on `page` (625).
- Plans: `plans/` ledger lives in `gowkhtmltopdf`.
- Issues: see **Related issues**.

---

## Changes

### `crispEdges` (`internal/svg/crisp_raster.go`, `internal/svg/raster.go`)

- Before this PR only `rect`, `circle`, `ellipse` and `line` had their coordinates rounded. A polygon or path still had smooth edges.
- A document that asks for `crispEdges` is now drawn at one pixel per CSS pixel and every pixel is made fully opaque or fully clear.
- The raster is no longer 4x. A 4x raster gets averaged back down when painted at normal size, which brings the soft edges back.
- Zoom (`internal/layout/layout_svg.go`, `layout_flow.go`, `layout_images.go`, `inline_image.go`): a 1x raster would be filtered when the page is zoomed. The image op now carries `image-rendering: pixelated` for a crisp SVG unless the author set a keyword, and `skialess` already scales that keyword with nearest-neighbour sampling. Measured at zoom 0.5, 1, 1.5, 2 and 3, the crisp triangle has 0 blended pixels each time; the smooth one has 162 to 1126.

### `text-spacing-trim: normal` and `trim-all` (`internal/layout/text_spacing_trim_adjacent.go`)

- A closing bracket or stop followed by another bracket or stop keeps half its width. An opening bracket followed by another opening bracket does too.
- Each trimmed mark is split into its own text item with letter-spacing of minus half the font size. Measurement, line breaking and every paint backend already honour letter-spacing, so `skialess` and the PDF writer need no change.
- `text-spacing: normal` mirrors onto `text-spacing-trim`, so the shorthand works too.

### `page` (`testdata/css/catalog/properties.json`)

- Blinkless already resolves `page`, inherits it and exports it as `PageName` on pagination boxes. A paged host (the PDF engine) picks the `@page` rule. Only the catalog label said "ignored". Now `implemented`, with the limitation text rewritten and a second test linked.
- Catalog summary: 778 implemented, 7 intentionally ignored. `scripts/css-catalog-map.py --check` shows no drift.

### Earlier commit on this branch (`ba5fc79`)

- `auto-start-reverse` SVG markers, percentage image height against the containing block, stretched definite-height grid auto rows, plus tests for marker, image, grid, motion path and ruby behavior.

### Tests

- `internal/svg/crisp_raster_test.go`, `internal/layout/crisp_svg_rendering_test.go`, `internal/layout/text_spacing_trim_adjacent_test.go`.
- Two existing tests (`css_behavior_paint_output_test.go`, `css_behavior_raster_cases_test.go`) pinned equal raster sizes for crisp and smooth. A crisp raster is now smaller on purpose, so they use `svgBakeDiffOrResized`.

---

## Impact

| Area | Impact |
|------|--------|
| **Performance** | A crisp SVG is rasterized at 1x, so it costs less than the supersampled raster. Other SVGs are unchanged. Text with adjacent fullwidth punctuation under `normal` or `trim-all` gets extra items. Not benchmarked. |
| **Memory** | Smaller rasters for `crispEdges` documents. |
| **Behavior / correctness** | `crispEdges` polygons and paths are hard-edged. `normal` and `trim-all` trim adjacent punctuation. Output for documents that use neither is unchanged. |
| **API / CLI** | New exported `svg.WantsCrispEdges`. No CLI change. |
| **Dependencies** | None. |
| **Binary size / build time** | Negligible. |

---

## Breaking changes / migration

| Item | Migration |
|------|-----------|
| `crispEdges` raster size is now 1x instead of the supersampled size | Hosts that read the PNG size of a crisp SVG get the CSS size. Paint through `image-rendering` as the display list already says. |

---

## Test plan

- [x] `go test -p 2 ./...` (all packages ok)
- [x] `python3 scripts/css-catalog-map.py --check` (no summary drift)
- [ ] `make lint` (2 findings, both in files this PR does not touch: `internal/svg/marker_emulate.go:322`, `internal/layout/multicol_anon_page_snap_test.go:40`)

### Commands

```sh
go test -p 2 ./internal/layout ./internal/svg
python3 scripts/css-catalog-map.py --check
```

---

## Screenshots / sample output

See `testdata/properties/img/prop-042.png`, `prop-047.png`, `prop-048.png` and `prop-050.png` in the `gowkhtmltopdf` PR.

---

## Related issues

- None filed.

---

## PR metadata checklist (author)

- [x] Self-assigned (`--assignee @me`)
- [x] Labels applied
- [x] Related issues filled (none exist)
- [x] Filled body committed under `plans/PR/pr-crisp-edges-text-spacing-trim.md`

---

## Follow-ups (out of scope)

- The PDF writer embeds the 1x `crispEdges` raster, so a PDF viewer may smooth it when zoomed in.
- Adjacent trimming covers closing, opening and stop marks. Middle dots and colons are not trimmed.
- The two lint findings above predate this PR.

---

## Reviewer checklist

- [ ] Behavior matches summary and test plan
- [ ] No unrelated changes in diff
- [ ] Public API / CLI changes documented
- [ ] New rules have fixture coverage when applicable
- [ ] PR has assignee and labels
- [ ] Related issues use correct Closes/Relates keywords
- [ ] No secrets or generated artifacts committed
- [ ] Diff-stat-by-extension table pasted at the bottom

---

## Diff stat by extension

| Extension | Files | Insertions | Deletions |
| --- | ---: | ---: | ---: |
| `.go` | 43 | 2844 | 91 |
| `.json` | 1 | 8 | 4 |
| `.md` | 2 | 132 | 3 |
| **Total** | **46** | **2984** | **98** |
