## Summary

Fixes ten layout bugs: margin collapsing through a parent, empty boxes in table cells, table pseudo-elements, percentage widths on spanning cells, text beside floats, gradient colours, multi-column clipping and the line-clamp ellipsis.

---

## Motivation / context

- Plans: none
- Found while rendering gowkhtmltopdf fixtures and comparing them with Chrome.

---

## Changes

- Margins: a last child's bottom margin collapses through its parent (`internal/layout/margin_collapse_through.go`).
- Tables: sized empty boxes keep the row height (`cell_sized_box.go`); `colspan` percentages size columns (`table_span_pct.go`).
- Pseudo-elements: absolute ones paint on table hosts (`pseudo_table_abs.go`); adjacent cells share an anonymous table.
- Text: wrapping continues to a float's bottom; trailing spaces hang; the ellipsis fits its line.
- Paint: spaced colour functions in gradient stops; anonymous boxes no longer copy `overflow`.

---

## Impact

| Area | Impact |
|------|--------|
| **Performance** | Not measured |
| **Memory** | Not measured |
| **Behavior / correctness** | Many layouts move, mostly because of the margin change |
| **API / CLI** | None |
| **Dependencies** | None |
| **Binary size / build time** | Negligible |

---

## Breaking changes / migration

| Item | Migration |
|------|-----------|
| None | - |

---

## Test plan

- [x] `make lint`
- [x] `make claim-scan`
- [x] New and changed tests, run locally
- [ ] Full suite (CI)

`TestFloatOrphanTailClearsBelow` asserted the old float behaviour and is replaced by `TestFloatTailKeepsWrappingBeside`.

---

## Screenshots / sample output

Drawing-list changes only; compared through gowkhtmltopdf renders.

---

## Related issues

- None filed

---

## Follow-ups (out of scope)

- A first child's top margin still collapses through its parent only after a bottom margin.
- A float after the last child still discards the margin.
- `margin-left` on a `<table>` is ignored.
- Fully transparent text is painted black in gowkhtmltopdf output.

---

## Diff stat by extension

| Extension | Files | Insertions | Deletions |
| --- | ---: | ---: | ---: |
| `.go` | 27 | 1143 | 248 |
| `.md` | 2 | 107 | 2 |
| `.txt` | 1 | 2 | 2 |
| **Total** | **30** | **1252** | **252** |

🤖 Generated with [Claude Code](https://claude.com/claude-code)
