## Summary

- An `inline-grid`, or a float, flex item or inline block with a grid inside, was as wide as the widest item of the grid. It now has room for all columns.

---

## Motivation / context

An icon and a label in a two-column grid ended up on top of each other: the box was as wide as the label alone.

The cause: `measureCellMinMax` (`internal/layout/layout_measure.go`) has no case for grids, so `walkBlockChildren` (line 608 on master) puts each item on a line of its own.

Example:

```
<span style="display: inline-grid; grid-template-columns: auto auto">
  <i>icon</i><b>label</b>
</span>
```

---

## Changes

### Fix

- `internal/layout/grid_intrinsic.go`: places the items as the layout does, measures each column and adds the gaps. `fr` columns keep their ratio, percentages count as `auto`, and an item over several columns widens the last one.
- `internal/layout/layout_measure.go`: grids use it, alone or nested.

### Tests

- `internal/layout/grid_intrinsic_test.go`: seventeen grids, each in five kinds of boxes.

The new tests fail on `master` and pass with the fix.

---

## Impact

| Area | Impact |
|------|--------|
| **Performance** | Not benchmarked. The items of a grid are placed once more when its content width is needed. The width of each item is already kept for the layout. |
| **Memory** | None |
| **Behavior / correctness** | Boxes sized by content get wider when they hold a grid of several columns. `auto-fill`, `auto-fit`, subgrids and masonry keep the old measure. |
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

- [x] `make test`
- [x] `make lint`
- [x] `make build`
- [x] `make golden`
- [x] `make catalog-check`, `make matrix-check`
- [ ] `make claim-scan` (not needed, no documentation claim changed)
- [ ] `make test-race` (left to CI)

### Commands

```sh
make test
make golden
make lint
```

---

## Screenshots / sample output

The drawing-list tests (`make golden`) pass unchanged.

---

## Related issues

- None

---

## PR metadata checklist (author)

- [ ] Self-assigned (`--assignee @me`)
- [ ] Labels applied (`bug`)
- [x] Related issues filled with real ticket IDs (none exist)
- [x] Filled body committed under `plans/PR/pr-grid-intrinsic-width.md`

---

## Follow-ups (out of scope)

- None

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
| `.go` | 3 | 215 | 0 |
| `.md` | 2 | 130 | 0 |
| **Total** | **5** | **345** | **0** |

🤖 Generated with [Claude Code](https://claude.com/claude-code)
