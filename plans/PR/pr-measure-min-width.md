## Summary

- A box sized by its content was too narrow when something in it had a `min-width` larger than its own content. The measure now includes it.

---

## Motivation / context

An icon button is often 20px of icon in a button with `min-width: 32px`. The box around it came out 20px wide, and the button was drawn over what follows.

The cause: `walkBlockChildren` (`internal/layout/layout_measure.go:608` on master) and the flex measures in `internal/layout/flex_intrinsic.go` look at `width` and at the content, not at `min-width`.

Example:

```
<div style="float: left">
  <span style="display: inline-block; min-width: 32px"><i style="display: inline-block; width: 20px"></i></span>
</div>
```

---

## Changes

### Fix

- `internal/layout/layout_measure.go`: `applyMinWidth` widens an element to its `min-width` after it is walked.
- `internal/layout/flex_intrinsic.go`: the content of a flex item and the items of a nested flex container do the same.

### Tests

- `internal/layout/measure_min_width_test.go`: inline blocks, flex boxes and blocks in floats and flex items, padding, margin, `border-box`, em, and the cases where nothing changes.

The new tests fail on `master` and pass with the fix.

---

## Impact

| Area | Impact |
|------|--------|
| **Performance** | Not benchmarked. One style lookup for each element that is measured. |
| **Memory** | None |
| **Behavior / correctness** | Floats, absolutely positioned boxes, inline blocks, flex items and table columns get wider when a box inside has a `min-width` above its content. Inline text has no minimum, and percentages do not count, as before. |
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
- [x] Filled body committed under `plans/PR/pr-measure-min-width.md`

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
| `.go` | 3 | 85 | 0 |
| `.md` | 2 | 130 | 0 |
| **Total** | **5** | **215** | **0** |

🤖 Generated with [Claude Code](https://claude.com/claude-code)
