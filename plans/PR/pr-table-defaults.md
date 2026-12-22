## Summary

Table cells are now centred vertically by default, as in browsers, and several table gaps are closed.

## Changes

- `tbody`, `thead` and `tfoot` default to `vertical-align: middle`; rows and cells inherit it. HTML `valign`, `inherit` and `revert` work.
- Percentage widths apply in `width: auto` tables.
- A table made only of spacer rows has their height, and a trailing spacer row is kept.
- Cells are measured with their own minimum line height, and a text `inline-block` keeps its text baseline while being measured.

## Breaking changes / migration

| Item | Migration |
|------|-----------|
| Cell text moves to the middle in rows taller than the text | Add `td, th { vertical-align: top }` |
| Row heights can change slightly and move rows to another page | None |

## Test plan

- [x] `go build ./...`, `make test-quick`, `make golden`, `make lint`, `make claim-scan`, `make matrix-check`
- [x] Compared gowkhtmltopdf test HTML with and without the change
- [ ] Race tests (left to CI)

## Follow-ups (out of scope)

- A cell holding only an empty sized `inline-block` still has no height.

## Diff stat by extension

| Extension | Files | Insertions | Deletions |
| --- | ---: | ---: | ---: |
| `.go` | 11 | 470 | 34 |
| `.md` | 2 | 26 | 3 |
| **Total** | **13** | **496** | **37** |

🤖 Generated with [Claude Code](https://claude.com/claude-code)
