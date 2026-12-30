## Summary

- An icon button with a visually hidden label (`position: absolute`, 1px wide) became as wide as the label. A flex item was as wide as the menu that hangs below it. Out-of-flow descendants are now left out when content is measured.

---

## Motivation / context

Hiding a label this way for screen readers is common. Wikipedia does it in the arrows of its contents list, which ended up in the middle of the list.

The cause: `walkBlockChildren` (`internal/layout/layout_measure.go:608` on master) measures every child, and `measureFlexItemMaxContent` (`internal/layout/flex_intrinsic.go:14`) every descendant of a flex item, while flex containers and inline runs already skip those.

Example:

```
<button style="position: absolute">
  <i style="display: inline-block; width: 20px"></i>
  <span style="position: absolute; width: 1px; overflow: hidden">Toggle the section</span>
</button>
```

---

## Changes

### Fix

- `internal/layout/layout_measure.go`: absolute and fixed children are skipped.
- `internal/layout/flex_intrinsic.go`: so are those inside a flex item.
- `internal/layout/layout_flow.go`: a box with nothing but such children is empty, so it does not fall back to all the room there is.

### Tests

- `internal/layout/measure_out_of_flow_test.go`: absolute boxes, floats, an inline block, a fixed and a nested label, a label alone, a label in flow, a table column, and a flex item with a menu.

The new tests fail on `master` and pass with the fix.

---

## Impact

| Area | Impact |
|------|--------|
| **Performance** | Not benchmarked. One comparison of the style for each child that is measured. |
| **Memory** | None |
| **Behavior / correctness** | Floats, absolutely positioned boxes, inline blocks, flex items and table columns get narrower when they hold out-of-flow descendants with text wider than the rest. |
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
- [x] Filled body committed under `plans/PR/pr-measure-out-of-flow.md`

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
| `.go` | 4 | 98 | 2 |
| `.md` | 2 | 132 | 0 |
| **Total** | **6** | **230** | **2** |

🤖 Generated with [Claude Code](https://claude.com/claude-code)
