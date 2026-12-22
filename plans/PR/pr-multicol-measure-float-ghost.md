## Summary

A float inside columns, where the columns sit in a table cell, painted its background twice: once in the right place and once at the top of the page. PR #86 introduced it.

The pass that sizes the cell now counts overflow lines by building the column text. It threw away the drawing operations afterwards, but box backgrounds wait in a second queue (`deferredChrome`) that was left full. Both are now cleared (`internal/layout/multicol.go`).

## Test plan

- `internal/layout/multicol_measure_float_test.go` fails before the fix and passes after
- `go build ./...`, `make test-quick`, `make golden`, `make lint`, `make claim-scan`, `make matrix-check` all exit 0

## Diff

| Extension | Files | Insertions | Deletions |
| --- | ---: | ---: | ---: |
| `.go` | 2 | 45 | 0 |
| `.md` | 1 | 3 | 0 |
| **Total** | **3** | **48** | **0** |

🤖 Generated with [Claude Code](https://claude.com/claude-code)
