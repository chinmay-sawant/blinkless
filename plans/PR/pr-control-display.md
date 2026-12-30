## Summary

- An `input`, `select` or `textarea` with a flex or grid `display` was drawn as an empty box. It now shows its text and keeps its size.

---

## Motivation / context

Button classes often use `display: inline-flex` to center an icon, and the same class ends up on `<input type="submit">`. Such a button had its background and no label, and one without a set height was a few pixels tall.

The cause: the flex and grid builders lay out children and never reach `paintWidgetControl`, which draws the face of a control (`internal/layout/layout_widgets.go:392` on master). A control has no children to arrange, and browsers use the value for its outer display only.

Example:

```
<input type="submit" value="Send" style="display: inline-flex; height: 40px">
```

---

## Changes

### Fix

- `internal/layout/control_display.go`: `controlDisplay` turns flex and grid into block, and their inline forms into inline-block, for `input`, `select`, `textarea`, `meter` and `progress`.
- `internal/layout/style.go`: it runs once at the end of style resolution, next to the float rule.

### Tests

- `internal/layout/control_display_test.go`: four controls, four displays, in a block, a flex and a grid form, compared with the block and inline-block result; a hidden control; a `<button>` that stays a flex container.

The new tests fail on `master` and pass with the fix.

---

## Impact

| Area | Impact |
|------|--------|
| **Performance** | Not benchmarked. One string switch per styled element. |
| **Memory** | None |
| **Behavior / correctness** | These controls are laid out as with `block` or `inline-block`. `<button>` is untouched, because it is a container and arranges its children. `display: none` is untouched. |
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
- [x] Filled body committed under `plans/PR/pr-control-display.md`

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
| `.go` | 3 | 99 | 0 |
| `.md` | 2 | 128 | 0 |
| **Total** | **5** | **227** | **0** |

🤖 Generated with [Claude Code](https://claude.com/claude-code)
