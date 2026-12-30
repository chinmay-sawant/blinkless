## Summary

- The width of an `inline-flex` box left out `gap`, counted the white space between items, and stacked block items. It now uses the measure of flex containers.

---

## Motivation / context

Buttons with an icon, a label and an arrow are often `inline-flex` with a gap. The missing room was taken from the icon, which got squeezed.

The cause: `inlineBlockAvail` (`internal/layout/inline_collect.go:940` on master) calls `measureCellContent` for every inline-level box, while floats already use `flexIntrinsicWidth` for flex containers.

Example:

```
<span style="display: inline-flex; gap: 6px">
  <i style="display: inline-block; width: 20px"></i>
  <i style="display: inline-block; width: 20px"></i>
</span>
```

---

## Changes

### Fix

- `internal/layout/inline_collect.go`: `inline-flex` boxes use `flexIntrinsicWidth`.
- `internal/layout/layout_measure.go`: the padding and borders of an `inline-flex` box count in the box around it, as those of an inline block do.

### Tests

- `internal/layout/inline_flex_width_test.go`: gaps, white space, a generated item, padding and borders, block items, a specified width, and a float around such a box.

The new tests fail on `master` and pass with the fix.

---

## Impact

| Area | Impact |
|------|--------|
| **Performance** | Not benchmarked. The measure is the one that floated flex containers use. |
| **Memory** | None |
| **Behavior / correctness** | `inline-flex` boxes without a width get as wide as their items need. Other boxes only change when they are sized by an `inline-flex` box with padding or borders. |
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
- [x] Filled body committed under `plans/PR/pr-inline-flex-width.md`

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
| `.go` | 3 | 64 | 3 |
| `.md` | 2 | 131 | 0 |
| **Total** | **5** | **195** | **3** |

🤖 Generated with [Claude Code](https://claude.com/claude-code)
