## Summary

- A float around two items in a flex row was as wide as one of them. It is as wide as both now. Inline-blocks count with their `min-width`, and with the blocks inside them.

---

## Motivation / context

A box that is too narrow wraps or squeezes what is in it, such as the links in a page header.

The cause: the measure walks the content of an inline-block as if it were part of the line, so a block inside ends the line and `min-width` is never read. The width of a float comes from the same measure, which knows nothing of flex rows.

Example:

```
<div style="float: right; display: flex">
  <div>Mail</div><div>Images</div>
</div>
```

---

## Changes

### Fix

- `internal/layout/layout_measure.go`: `measureInlineBlock` measures an inline-block by itself and adds it to the line as one unit.
- `internal/layout/layout_flow.go`: `floatIntrinsicAvail` uses the width that flex containers already have elsewhere.

### Tests

- `internal/layout/shrink_to_fit_width_test.go`: eleven floats around inline-blocks with a width, a `min-width` or blocks inside, and around flex rows and columns.

The new tests fail on `master` and pass with the fix.

---

## Impact

| Area | Impact |
|------|--------|
| **Performance** | Not benchmarked. The content of an inline-block is still walked once per measure. |
| **Memory** | None |
| **Behavior / correctness** | Boxes that fit their content get wider in these cases. A floated flex container with an image is no longer sized to that image alone. |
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
- [x] Filled body committed under `plans/PR/pr-shrink-to-fit-width.md`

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
| `.go` | 3 | 69 | 1 |
| `.md` | 2 | 130 | 0 |
| **Total** | **5** | **199** | **1** |

🤖 Generated with [Claude Code](https://claude.com/claude-code)
