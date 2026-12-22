## Summary

Table layout ignored several sizes, so content overlapped or spacing was lost.

## Changes

- Vertical writing-mode text set on a `<td>` now makes the row tall enough.
- CSS `height` on `<td>`, `<th>`, `<tr>` and `<table>` is a minimum height.
- The HTML `height` attribute (`table`, `td`, `th`, `tr`) and `width` attribute (`table`, `td`, `th`) are read. Author CSS overrides them.
- CSS `width` on a cell applies in tables with `width: auto`.
- An empty `<tr>` with a height is kept as a spacer row.

## Breaking changes / migration

| Item | Migration |
|------|-----------|
| Documents that set any of these sizes now honour them, so row heights, column widths and page breaks can move | Remove the size if the old layout was wanted |

## Test plan

- [x] `go build ./...`, `make test-quick`, `make golden`, `make lint`, `make claim-scan`, `make matrix-check`
- [x] 132 gowkhtmltopdf test HTML files render the same with and without this change
- [ ] Race tests (left to CI)

## Follow-ups (out of scope)

- Cells default to top alignment; browsers centre them.
- Percentage widths in auto-width tables are still sized from content.
- A table holding only spacer rows has no height.

## Diff stat by extension

| Extension | Files | Insertions | Deletions |
| --- | ---: | ---: | ---: |
| `.go` | 13 | 670 | 15 |
| `.md` | 2 | 27 | 0 |
| **Total** | **15** | **697** | **15** |

🤖 Generated with [Claude Code](https://claude.com/claude-code)
