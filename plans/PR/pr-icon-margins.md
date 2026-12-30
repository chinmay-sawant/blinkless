## Summary

- A box sized by its content was too narrow by the margins of the images, inline SVGs and checkboxes in it. The margins are now part of the measure.

---

## Motivation / context

Tabs and buttons usually have an icon with a margin before the label. The label did not fit any more and wrapped under the icon.

The cause: `measureElement` adds the width of these elements alone (`internal/layout/layout_measure.go:397` on master), while the layout adds their margins.

Example:

```
<div style="display: inline-block">
  <svg width="16" height="16" style="margin-right: 8px"></svg>Commits
</div>
```

---

## Changes

### Fix

- `internal/layout/layout_measure.go`: `replacedMargins` is added for the three kinds of elements, except for the box being measured, whose margins the caller adds.

### Tests

- `internal/layout/icon_margins_test.go`: one side, both sides, negative and vertical margins, in floats, inline blocks and absolute boxes, and margins that must count once.

The new tests fail on `master` and pass with the fix.

---

## Impact

| Area | Impact |
|------|--------|
| **Performance** | Not benchmarked. Two additions for each such element. |
| **Memory** | None |
| **Behavior / correctness** | Boxes sized by content get wider by these margins, or narrower when they are negative. |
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
- [x] Filled body committed under `plans/PR/pr-icon-margins.md`

---

## Follow-ups (out of scope)

- A float or an absolute box with an image is as wide as the image, whatever text it holds. That rule is there for thumbnails with a caption, and it does not change here.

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
| `.go` | 2 | 69 | 3 |
| `.md` | 2 | 129 | 0 |
| **Total** | **4** | **198** | **3** |

🤖 Generated with [Claude Code](https://claude.com/claude-code)
