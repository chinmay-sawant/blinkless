## Summary

- `<tfoot>` rows were silently dropped from the output. Footer-group rows are now laid out after all body rows.
- Multicol text past the last column was silently dropped. It now goes to overflow columns or further rows.
- A `display: table` box built from `<div>` rows and cells now gets table layout instead of block layout.

---

## Motivation / context

- The row collector, `collectTableRows` in `internal/layout/layout_tables.go`, only stepped into `table-header-group` and displays ending in `row-group`. `table-footer-group` matches neither, so an invoice lost its totals row with no error.
- Two words and six list items of gowkhtmltopdf's `fixture-64` never reached the output, and `column-count:2; column-fill:auto; height:24px` lost everything past the second column. In both, the column builder switched off any line past the last column (`placeMulticolAnonColumns`, `internal/layout/multicol.go`).
- `useBlockForTableDisplay` (now `internal/layout/table_display.go`) sent every host without `<tr>`-style child tags to block layout. That keeps wiki figure thumbs, which use `display:table` only to shrink to fit, from losing their image.
- Plans: none
- Issues: see **Related issues**

---

## Changes

### Table layout

- `collectTableRows` returns header, body and footer rows, and `buildTable` joins them in that order, so `<tfoot>` before `<tbody>` still renders last. Only the first footer group is the footer; later ones are body rows (CSS 2.1 section 17.2).
- Header group rows are laid out first too, so a `<thead>` written after `<tbody>` now moves to the top.
- A body `rowspan` stops before the footer instead of covering it (`placeTableCells`).
- Header detection runs before the footer is appended, so footer `<th>` rows are never counted as a header.

### Multicol overflow

- `multicolOverflowsInline` picks the direction. Sideways (CSS Multicol 1 section 8.2, Multicol 2 `column-wrap: nowrap`): the author constrained the column height. Down: `column-wrap` resolves to `wrap`, or only the page limits the height.
- An authored `column-height` is the row height wherever the box starts. It was clamped to the space left on the page, so a table cell was sized from a different wrap than the one painted.
- The measuring pass for table cells emits no ops (`add`, `internal/layout/layout.go`), so a plain text strip now emits during measuring, has its lines counted, and drops the ops again.
- A text strip is cut into whole lines per column (`internal/layout/multicol_overflow.go`). Content that already fit is placed as before.
- Block children that overflow sideways are stacked in order into as many columns as they need.
- `column-fill: balance` with a plain `height` is unchanged, because flex stretch sets a height the author never wrote (see `multicolColumnHeight`).

### CSS tables

- `isCSSTable` allows table layout only when every child is a row or row group and every row holds only cells, by computed `display`. The table builder skips anything else.

### Test isolation

- `TestCrossLayoutSharesCompiledIndex` no longer runs in parallel. The shared index map evicts a random entry at 64, so other tests could drop its entry between the two layouts.

### Tests and docs

- `internal/layout/table_footer_group_test.go` covers source order, `display: table-footer-group` on a `tbody`, a second footer group, rowspan, the `<th>` heuristic and a table longer than one page.
- `internal/layout/multicol_overflow_test.go` and `internal/layout/table_css_display_test.go`.
- `documentation/architecture/07-layout.md` and `CHANGELOG.md` (Unreleased) updated.

---

## Impact

| Area | Impact |
|------|--------|
| **Performance** | No measured change; one extra slice pass per table |
| **Memory** | Not measured |
| **Behavior / correctness** | Tables with a footer group now paint it, so they are taller than before and can affect column widths and page breaks. Multicol boxes can now paint past their right edge or add rows. Well formed `<div>` tables now put cells side by side |
| **API / CLI** | None |
| **Dependencies** | None |
| **Binary size / build time** | None |

---

## Breaking changes / migration

| Item | Migration |
|------|-----------|
| None | - |

---

## Test plan

- [x] `go build ./...`
- [x] `make test-quick`
- [x] `make golden`
- [x] `make lint`
- [ ] `make test-race` (not run locally; CI runs it on this PR)
- [x] `make claim-scan`
- [x] `make catalog-check` (passes without a sibling `ownframe` checkout, as in CI; with a local out-of-date one it cannot resolve test files)
- [x] `make matrix-check`

The new tests fail on the previous `layout_tables.go`, except the footer `<th>` guard, which passed there only because the footer was dropped. The multicol and CSS table tests also fail without their fixes, except the `column-height` block-children case, which already worked.

---

## Screenshots / sample output

```
footer rows now appear, multicol text past the last column is painted,
and well formed <div> tables put cells side by side
```

---

## Related issues

- None filed

---

## PR metadata checklist (author)

- [x] Self-assigned (`--assignee @me`)
- [x] Labels applied (`bug`)
- [x] Related issues: none filed
- [x] Filled body committed under `plans/PR/pr-<slug>.md` when process-gated

---

## Follow-ups (out of scope)

- Repeat the footer group on every page.
- CSS tables with loose cells or other content are still laid out as blocks; the engine does not generate anonymous rows or cells.
- WOFF2 and `data:` font sources are still refused (hardening from `1a7cf04`), and the fallback to another font is silent.
- Multicol rows ignore `row-gap`, and the last wrapped row is not balanced for plain text.

---

## Reviewer checklist

- [ ] Behavior matches summary and test plan
- [ ] No unrelated changes in diff
- [ ] No secrets or generated artifacts committed
- [ ] Diff-stat-by-extension table pasted at the bottom

---

## Diff stat by extension

| Extension | Files | Insertions | Deletions |
| --- | ---: | ---: | ---: |
| `.go` | 10 | 660 | 81 |
| `.md` | 3 | 168 | 3 |
| `.txt` | 1 | 1 | 1 |
| **Total** | **14** | **829** | **85** |

🤖 Generated with [Claude Code](https://claude.com/claude-code)
