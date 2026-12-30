## Summary

- In a `white-space: nowrap` element, an inline-block that did not fit went to a second line. It stays on the line now, as in browsers.

---

## Motivation / context

Toolbars, and icons with a label, rely on this to stay in one row.

The cause: `noBreakBefore` returns false for every box (`internal/layout/inline_collect.go:1253` on master), and the style of a box says nothing about the element around it.

Example:

```
<div style="white-space: nowrap; width: 100px">
  <b style="display: inline-block; width: 60px">a</b><b style="display: inline-block; width: 60px">b</b>
</div>
```

---

## Changes

### Fix

- `internal/layout/nowrap_hold.go`: when a nowrap block or inline element has collected its items, `holdNowrapItems` marks each as belonging with the one before. An element inside with `white-space: normal` wraps as before.
- `internal/layout/inline_split.go`: a group that is held together goes to the next line, or below a float, when it does not fit in the rest of the line.
- `internal/layout/wrap_break.go`: no break inside a group.
- `internal/layout/inline.go`, `internal/layout/inline_collect.go`: two flags on the items, and the calls.

### Tests

- `internal/layout/nowrap_hold_test.go`: thirteen combinations of boxes, text, spans and line breaks, with `normal` inside `nowrap` and the reverse, and a group that moves to the next line whole.

The new tests fail on `master` and pass with the fix.

---

## Impact

| Area | Impact |
|------|--------|
| **Performance** | Not benchmarked. One pass over the items of each inline element that has any. |
| **Memory** | None |
| **Behavior / correctness** | Content in nowrap elements that wrapped may now run past the edge, which is what the property asks for. This includes a nowrap text split over several inline elements. Other text does not change. |
| **API / CLI** | None |
| **Dependencies** | None |
| **Binary size / build time** | None |

---

## Breaking changes / migration

| Item | Migration |
|------|-----------|
| Content of nowrap elements may overflow where it wrapped | Remove `white-space: nowrap` where wrapping is wanted |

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
- [x] Filled body committed under `plans/PR/pr-nowrap-boxes.md`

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
| `.go` | 6 | 176 | 2 |
| `.md` | 2 | 132 | 0 |
| **Total** | **8** | **308** | **2** |

🤖 Generated with [Claude Code](https://claude.com/claude-code)
