## Summary

- `max-width: 600px; margin: 0 auto` left the box at the left edge. It is now centered, as with `width: 100%` added.

---

## Motivation / context

It is the usual way to write a centered column of text, on `body` or on a wrapper.

The cause: `resolveAutoMargins` needs a definite width, and `resolveBlockWidth` reported one only for an authored `width` (`internal/layout/layout_width.go:61` on master).

Example:

```
body { max-width: 26em; margin: auto }
```

---

## Changes

### Fix

- `internal/layout/layout_width.go`: a width that the min and max clamp made smaller counts as definite when the margins are resolved. Passes that measure in an unlimited width are left out.

### Tests

- `internal/layout/auto_margin_clamp_test.go`: fifteen cases on one box, among them percentages, paddings, `box-sizing`, right-to-left text, flex and grid containers; the page body; items of column flex and grid containers, which must move once.

The new tests fail on `master` and pass with the fix.

---

## Impact

| Area | Impact |
|------|--------|
| **Performance** | Not benchmarked. One comparison per block. |
| **Memory** | None |
| **Behavior / correctness** | One or two auto margins take the room left beside a clamped box, in left-to-right and right-to-left text. Boxes that `max-width` does not narrow are unchanged. Flex and grid containers already did this, and flex and grid items are placed by their container. |
| **API / CLI** | None |
| **Dependencies** | None |
| **Binary size / build time** | None |

---

## Breaking changes / migration

| Item | Migration |
|------|-----------|
| Pages with this pattern move to the center | None needed; drop the auto margins to keep a box at the left |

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
- [x] Filled body committed under `plans/PR/pr-auto-margin-clamp.md`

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
| `.go` | 2 | 90 | 1 |
| `.md` | 2 | 127 | 0 |
| **Total** | **4** | **217** | **1** |

🤖 Generated with [Claude Code](https://claude.com/claude-code)
