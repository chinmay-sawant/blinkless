## Summary

- With two `float: right; clear: right` boxes before a paragraph, lines beside the first box used the edge of the second, and ran over the first when it was wider. Each line now uses the floats it is beside.

---

## Motivation / context

Articles often start with an info box and a second box or picture below it, followed by the text.

The cause: `clearRight` forgets the float when the next one clears it (`internal/layout/float.go:101` on master), though its lines are still to come. Without `clear`, when a float goes below for lack of room, both were merged into one edge.

Example:

```
<div style="float: right; clear: right; width: 300px; height: 200px"></div>
<div style="float: right; clear: right; width: 100px; height: 200px"></div>
<p>A long text …</p>
```

---

## Changes

### Fix

- `internal/layout/float_above.go`: floats that a later one is placed below are set aside with their top, bottom, edge and contour.
- `internal/layout/float.go`: `exclusion` takes every row that the line is beside. A line that reaches from one row into the next respects both.
- `internal/layout/layout_flow.go`: a float that clears others sets them aside. In-flow boxes clear as before.
- `internal/layout/inline.go`, `internal/layout/inline_vertical_float.go`: the height of the line is known in this case, and vertical text looks at the rows above too.

### Tests

- `internal/layout/float_above_test.go`: eight pairs of floats, left and right, cleared and not, with the narrower one first and last, and a line that reaches into the second float.

The new tests fail on `master` and pass with the fix.

---

## Impact

| Area | Impact |
|------|--------|
| **Performance** | Not benchmarked. Nothing is allocated unless a float goes below another, and a line then looks at one more row for each. |
| **Memory** | None |
| **Behavior / correctness** | Only text beside floats that sit below each other changes. With one row of floats per side the result is the same. |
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
- [x] Filled body committed under `plans/PR/pr-stacked-floats.md`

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
| `.go` | 6 | 192 | 31 |
| `.md` | 2 | 132 | 0 |
| **Total** | **8** | **324** | **31** |

🤖 Generated with [Claude Code](https://claude.com/claude-code)
