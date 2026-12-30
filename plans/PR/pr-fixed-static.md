## Summary

- A `position: fixed` box with `left` and `right` both `auto`, or `top` and `bottom` both `auto`, went to the corner of the viewport. It now keeps its static position on that axis, as absolute boxes do.

---

## Motivation / context

Pages place side panels this way: `position: fixed; bottom: 1em` with no `left` keeps the panel in its column. It ended up at the left edge of the window, partly outside when it had a negative margin.

The cause: `buildOutOfFlow` (`internal/layout/layout.go:2360` on master) computes the static position, then ignores it for boxes fixed to the viewport.

Example:

```
<div style="padding: 40px">
  <div style="position: fixed">at 40,40, was at 0,0</div>
</div>
```

---

## Changes

### Fix

- `internal/layout/layout.go`: the static position is used for fixed boxes too. The recorded size of the file goes down by three lines.
- `layout/grid_absolute_test.go`: the fixed container of this test had no offsets and relied on landing in the corner. It now says `top: 0; left: 0`.

### Tests

- `internal/layout/fixed_static_test.go`: no offsets, margins, and one or both offsets set.

The new tests fail on `master` and pass with the fix.

---

## Impact

| Area | Impact |
|------|--------|
| **Performance** | Not benchmarked. No work was added. |
| **Memory** | None |
| **Behavior / correctness** | Fixed boxes without offsets on an axis move to their static position on that axis. Boxes with offsets do not change. |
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
- [x] Filled body committed under `plans/PR/pr-fixed-static.md`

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
| `.go` | 3 | 42 | 9 |
| `.md` | 2 | 131 | 0 |
| `.txt` | 1 | 1 | 1 |
| **Total** | **6** | **174** | **10** |

🤖 Generated with [Claude Code](https://claude.com/claude-code)
