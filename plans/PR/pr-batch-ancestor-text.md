## Summary

- A batch of patched elements now splices the changed text into each ancestor lazily, the way a single patched element already did. Before, any batch of more than one id rebuilt the full text of every shared ancestor, which walks the whole grid.
- On a 4,000 row table, a click that patches three elements dropped from 4.79 ms to 3.31 ms (measured on a busy machine).

## Changes

- `internal/layout/relayout_subtree.go:3346`: the lazy ancestor path in `paintOnlyTexts` no longer requires `len(elementIDs) == 1`. `applyPaintOnlyBoxTexts` already splices each ancestor and `SpliceOrNodeText` falls back to the exact node text when the old text is not unique, so correctness does not depend on the batch size. The file keeps its recorded line count.
- `layout/relayout_elements_batch_text_test.go`: a regression test. It builds 80 rows (past the 64 box threshold), edits the text of two rows and the class of a third in one batch, and compares every box's text with a full relayout.

## Test plan

- [x] `make test-quick` exits 0.
- [x] `make golden` exits 0.
- [x] `make lint` exits 0, including `size-check` (the file is not over its recorded count).
- [x] `go test -race ./layout -run 'Relayout|Patch|Batch|PaintOnly|Splice|Retained|Element'` passes.
- [x] The new test compares 80-row batch texts with a full relayout.

## Related issues

None. Found while profiling the ownframe versus MyGo table benchmark (see the ownframe and ownframe-examples PRs from the `feature/comparison` branches).

## Diff stat by extension

| Extension | Files | Insertions | Deletions |
| --- | ---: | ---: | ---: |
| `.go` | 2 | 73 | 1 |
| **Total** | **2** | **73** | **1** |

🤖 Generated with [Claude Code](https://claude.com/claude-code)
