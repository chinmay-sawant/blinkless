## Summary

- An `li` with `display: block` had a bullet. Only boxes with `display: list-item` have one now.

---

## Motivation / context

Menus, tabs and button groups are often lists whose items are `display: block`, with no `list-style: none`.

The cause: `finishBlockWritingAndMarker` (`internal/layout/layout.go:2167` on master) looked at the name of the element as well as at its display.

Example:

```
<ul><li style="display: block">no bullet here</li></ul>
```

---

## Changes

### Fix

- `internal/layout/layout.go`: the marker depends on the display only.
- `internal/layout/layout_flow.go`: so does the room that a marker inside the box takes.
- `internal/layout/style_cascade.go`: a floated `list-item` stays one. CSS 2.1, section 9.7, changes the inline and table displays only, and without this floated items would lose their bullets.

### Tests

- `internal/layout/list_item_markers_test.go`: eight displays of the item or its list, floats, positioned items, `list-style: none`, a `div` as a list item, and the place of the text with `list-style-position: inside`.

The new tests fail on `master` and pass with the fix.

---

## Impact

| Area | Impact |
|------|--------|
| **Performance** | Not benchmarked. One comparison fewer. |
| **Memory** | None |
| **Behavior / correctness** | Items with `display: block` or `inline-block` lose a marker that browsers do not draw. Their numbers in an `ol` still count, as before. |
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
- [x] Filled body committed under `plans/PR/pr-list-item-markers.md`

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
| `.go` | 4 | 83 | 4 |
| `.md` | 2 | 129 | 0 |
| **Total** | **6** | **212** | **4** |

🤖 Generated with [Claude Code](https://claude.com/claude-code)
