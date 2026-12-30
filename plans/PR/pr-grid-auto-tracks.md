## Summary

- `minmax(0, auto)` columns could be narrower than their content with room to spare, and `justify-content: center` had no effect on `auto` columns. Columns now grow to their content first.

---

## Motivation / context

A common button is a centred grid of `min-content minmax(0, auto) min-content` for icon, label and arrow. The free space went to the three columns alike, so the label ran over the arrow and the icon stood apart from it.

The cause: `distributeAutoGridTracks` (`internal/layout/grid_tracks.go:688` on master) gives an equal share to `auto`, `min-content` and `max-content` columns, starting from the minimum. What the last two cannot take is lost. CSS Grid 1 grows columns to their limit first (11.6) and stretches only `auto` ones, and only for `justify-content: normal` or `stretch` (11.8).

Example:

```
<div style="display: grid; width: 200px; justify-content: center;
            grid-template-columns: min-content minmax(0, auto)">
  <i>icon</i><b>A long label</b>
</div>
```

---

## Changes

### Fix

- `internal/layout/grid_tracks.go`: `resolveGridColumnSizes` caps `auto` columns at their max-content width, then shares what is left between them. `growSpannedColumns` makes room for the items over several columns.
- `internal/layout/grid.go`: columns go through it. Rows do not change.

### Tests

- `internal/layout/grid_auto_columns_test.go`: twelve lists of columns with and without `justify-content`, and items over several columns.

The new tests fail on `master` and pass with the fix.

---

## Impact

| Area | Impact |
|------|--------|
| **Performance** | Not benchmarked. Columns with an `auto` maximum and a fixed minimum are now measured, which they were not. |
| **Memory** | None |
| **Behavior / correctness** | `auto` columns get the whole free space, also beside `min-content` and `max-content` columns, whose share of it was lost. `auto` columns of different content are no longer equally wide when there is room, and do not stretch when `justify-content` is set. |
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
- [x] Filled body committed under `plans/PR/pr-grid-auto-tracks.md`

---

## Follow-ups (out of scope)

- The initial value of `justify-content` is stored as `flex-start`, so a grid that asks for `flex-start` still stretches its `auto` columns.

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
| `.go` | 3 | 183 | 2 |
| `.md` | 2 | 131 | 0 |
| **Total** | **5** | **314** | **2** |

🤖 Generated with [Claude Code](https://claude.com/claude-code)
