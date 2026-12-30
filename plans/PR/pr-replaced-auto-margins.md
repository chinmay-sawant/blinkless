## Summary

- `display: block; margin: 0 auto` did not center an image or an inline SVG. It does now, and the left margin of a block-level `svg` is no longer dropped.

---

## Motivation / context

It is the usual way to center a picture or an icon.

The cause: `buildImage` and `buildInlineSVG` place the box at the position they are given, and only the `img` slot was moved by its margin, where an auto margin counts as zero (`insetImageMargins`, `internal/layout/layout_flow.go:879` on master).

Example:

```
img, svg { display: block; margin: 0 auto }
```

---

## Changes

### Fix

- `internal/layout/replaced_margins.go`: `placeReplacedBlock` moves the built box and what it painted to its used left margin, with the same function as other blocks.
- `internal/layout/layout_flow.go`: `layoutBlockChild` calls it after the build.

### Tests

- `internal/layout/replaced_margins_test.go`: eleven cases, each for an `img` and an `svg`, for the box and for the painted picture; a right-to-left container.

The new tests fail on `master` and pass with the fix.

---

## Impact

| Area | Impact |
|------|--------|
| **Performance** | Not benchmarked. Two string comparisons per block. |
| **Memory** | None |
| **Behavior / correctness** | Auto margins center or push block-level images and SVGs, and in a right-to-left container such a box starts at the right. Floated, positioned and inline ones are unchanged, as are flex and grid items. |
| **API / CLI** | None |
| **Dependencies** | None |
| **Binary size / build time** | None |

---

## Breaking changes / migration

| Item | Migration |
|------|-----------|
| Pictures with this pattern move to the center | None needed; drop the auto margins to keep them at the left |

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
- [x] Filled body committed under `plans/PR/pr-replaced-auto-margins.md`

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
| `.go` | 3 | 125 | 0 |
| `.md` | 2 | 128 | 0 |
| **Total** | **5** | **253** | **0** |

🤖 Generated with [Claude Code](https://claude.com/claude-code)
