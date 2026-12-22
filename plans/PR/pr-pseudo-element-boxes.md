## Summary

- `::before` and `::after` now make real boxes.
- A block keeps its bottom margin when inline text follows it.
- Absolute boxes keep their margins and, with no offsets, sit inline after the text.

## Changes

- `display`, size, margin, padding, border, background, float and clear work on pseudo-elements, including `content:""` and the clearfix pattern (`internal/layout/pseudo_boxes.go`).
- Table, row group and row hosts get generated rows and cells (`internal/layout/pseudo_table.go`).
- Absolute elements no longer split a line (`internal/layout/inline_abs.go`). A relative inline parent is now their containing block.

## Breaking changes / migration

| Item | Migration |
|------|-----------|
| Kept bottom margins make pages taller and can add a page (one test document goes from 8 to 9 pages) | Remove the margin if the old layout was wanted |
| Pseudo-element decorations that were invisible now paint | Remove the rule if unwanted |

## Test plan

- [x] `go build ./...`, `make test-quick`, `make golden`, `make lint`, `make claim-scan`, `make matrix-check`
- [x] Compared gowkhtmltopdf test HTML with and without the change
- [ ] Race tests (left to CI)

## Follow-ups (out of scope)

- Absolute pseudo-elements on table and row hosts are not painted.
- `col`, `colgroup` and `::marker` are unchanged.
- A last child's bottom margin is still lost when its parent has no bottom border or padding.

## Diff stat by extension

| Extension | Files | Insertions | Deletions |
| --- | ---: | ---: | ---: |
| `.go` | 23 | 1153 | 273 |
| `.md` | 3 | 51 | 5 |
| `.txt` | 1 | 2 | 2 |
| **Total** | **27** | **1206** | **280** |

🤖 Generated with [Claude Code](https://claude.com/claude-code)
