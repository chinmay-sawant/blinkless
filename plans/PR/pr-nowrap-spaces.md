## Summary

- With `white-space: nowrap`, a box sized by its content became wider with every space in the source. White space now collapses in the measure, as it does when the text is drawn.

---

## Motivation / context

Markup is usually indented, and buttons usually have `nowrap`: an icon button of 22px came out 48px wide.

The cause: `measureText` (`internal/layout/layout_measure.go:219` on master) has one path for `nowrap` and `pre`, and that path keeps all white space.

Example:

```
<button style="float: left; white-space: nowrap">
    <i style="display: inline-block; width: 20px"></i>
</button>
```

---

## Changes

### Fix

- `internal/layout/layout_measure.go`: text with `nowrap` collapses its spaces before it is measured, and a space at either end counts once and only between contents.

### Tests

- `internal/layout/nowrap_spaces_test.go`: spaces around and between boxes, around and inside text, and across elements measure like single spaces, and `pre` still keeps them.

The new tests fail on `master` and pass with the fix.

---

## Impact

| Area | Impact |
|------|--------|
| **Performance** | Not benchmarked. Text with `nowrap` is copied once to collapse it. |
| **Memory** | None |
| **Behavior / correctness** | Boxes with `nowrap` get narrower when the source has more than single spaces. `pre` keeps them all. |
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
- [x] Filled body committed under `plans/PR/pr-nowrap-spaces.md`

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
| `.go` | 2 | 67 | 1 |
| `.md` | 2 | 129 | 0 |
| **Total** | **4** | **196** | **1** |

🤖 Generated with [Claude Code](https://claude.com/claude-code)
