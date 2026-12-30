## Summary

- A button with `height: 30px` was 34 to 36 pixels tall. It is 30 pixels now, for `<button>` and for submit, reset and button inputs.

---

## Motivation / context

A button that is too tall sticks out of the element made for it. When its background is one of several icons in a picture, it also shows a strip of the next one.

The cause: the user-agent rules of buttons do not set `box-sizing`, though those of `<select>` do.

Example:

```
<input type="submit" value="Go" style="height: 30px">
```

---

## Changes

### Fix

- `internal/layout/control_text.go`: `box-sizing: border-box` for submit, reset and button inputs.
- `internal/layout/style_values.go`: the same for `<button>`.

### Tests

- `internal/layout/button_box_sizing_test.go`: each kind of button, one without a border, and one with `content-box`.

The new tests fail on `master` and pass with the fix.

---

## Impact

| Area | Impact |
|------|--------|
| **Performance** | Not benchmarked. One more declaration per button. |
| **Memory** | None |
| **Behavior / correctness** | Buttons with a `width` or `height` get smaller by their padding and border. Buttons without one do not change, and a page can still set `box-sizing: content-box`. |
| **API / CLI** | None |
| **Dependencies** | None |
| **Binary size / build time** | None |

---

## Breaking changes / migration

| Item | Migration |
|------|-----------|
| Buttons with a set width or height get smaller | Set `box-sizing: content-box` on them to keep the old size |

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
- [x] Filled body committed under `plans/PR/pr-button-box-sizing.md`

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
| `.go` | 3 | 36 | 0 |
| `.md` | 2 | 128 | 0 |
| **Total** | **5** | **164** | **0** |

🤖 Generated with [Claude Code](https://claude.com/claude-code)
