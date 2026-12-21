## Summary

- `<tfoot>` rows were silently dropped from the output. Footer-group rows are now laid out after all body rows.

---

## Motivation / context

- The row collector, `collectTableRows` in `internal/layout/layout_tables.go`, only stepped into `table-header-group` and displays ending in `row-group`. `table-footer-group` matches neither, so an invoice lost its totals row with no error.
- Plans: none
- Issues: see **Related issues**

---

## Changes

### Table layout

- `collectTableRows` returns header, body and footer rows, and `buildTable` joins them in that order, so `<tfoot>` before `<tbody>` still renders last. Only the first footer group is the footer; later ones are body rows (CSS 2.1 section 17.2).
- Header group rows are laid out first too, so a `<thead>` written after `<tbody>` now moves to the top.
- A body `rowspan` stops before the footer instead of covering it (`placeTableCells`).
- Header detection runs before the footer is appended, so footer `<th>` rows are never counted as a header.

### Tests and docs

- `internal/layout/table_footer_group_test.go` covers source order, `display: table-footer-group` on a `tbody`, a second footer group, rowspan, the `<th>` heuristic and a table longer than one page.
- `documentation/architecture/07-layout.md` and `CHANGELOG.md` (Unreleased) updated.

---

## Impact

| Area | Impact |
|------|--------|
| **Performance** | No measured change; one extra slice pass per table |
| **Memory** | Not measured |
| **Behavior / correctness** | Tables with a footer group now paint it, so they are taller than before and can affect column widths and page breaks |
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

The new tests fail on the previous `layout_tables.go`, except the footer `<th>` guard, which passed there only because the footer was dropped.

---

## Screenshots / sample output

```
no visual surface changed beyond footer rows now appearing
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
- A `display: table` host built only from `<div>` rows is laid out as a block (`useBlockForTableDisplay`, `internal/layout/layout.go`), so CSS-only tables do not get table layout.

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
| `.go` | 2 | 197 | 27 |
| `.md` | 2 | 12 | 2 |
| **Total** | **4** | **209** | **29** |

🤖 Generated with [Claude Code](https://claude.com/claude-code)
