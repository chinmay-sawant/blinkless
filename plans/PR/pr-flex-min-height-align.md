## Summary

- With `min-height` and no `height`, `align-items: center` left the items of a flex row at the top, and `stretch` did not stretch them. Both now use the whole height.

---

## Motivation / context

Buttons and header bars are often written this way: a `min-height`, and `align-items: center` for the label.

The cause: the line of the row is measured from its items only (`placeFlexLineMeasured`, `internal/layout/flex.go:1241` on master). CSS Flexbox 1, section 9.4, step 8, clamps the only line of a container to its minimum height.

Example:

```
<div style="display: flex; min-height: 60px; align-items: center">text</div>
```

---

## Changes

### Fix

- `internal/layout/flex_items.go`: `flexRowMinCross` gives the content height that `min-height` keeps.
- `internal/layout/flex.go`: the only line of a row is at least that tall. The recorded size of the file goes down by 13 lines.

### Tests

- `internal/layout/flex_min_height_align_test.go`: each alignment, auto margins, both kinds of box sizing, items taller than the minimum, and a `height` beside it, for `flex` and `inline-flex`, with one and two items.

The new tests fail on `master` and pass with the fix.

---

## Impact

| Area | Impact |
|------|--------|
| **Performance** | Not benchmarked. Rows with a `min-height` measure their items once more before they are placed. |
| **Memory** | None |
| **Behavior / correctness** | Items move or stretch in rows whose `min-height` is larger than their content. Rows that wrap do not change. |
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
- [x] Filled body committed under `plans/PR/pr-flex-min-height-align.md`

---

## Follow-ups (out of scope)

- A percentage `min-height`, and rows that wrap.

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
| `.go` | 3 | 80 | 22 |
| `.md` | 2 | 129 | 0 |
| `.txt` | 1 | 1 | 1 |
| **Total** | **6** | **210** | **23** |

🤖 Generated with [Claude Code](https://claude.com/claude-code)
