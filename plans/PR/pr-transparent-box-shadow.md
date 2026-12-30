## Summary

- A `box-shadow` layer with a fully transparent color was painted opaque black. It now paints nothing.

---

## Motivation / context

Focus rings and utility style sheets often start from `box-shadow: 0 0 #0000` and swap the color later. Such boxes got a black outline or a black blur.

The cause: `appendOuterBoxShadow` and `appendInsetBoxShadow` replaced an alpha of zero with 1 (`internal/layout/box_shadow.go:377` and `:453` on master).

Example:

```
#a { width: 50px; height: 20px; background: green; box-shadow: 0 0 5px transparent }
```

---

## Changes

### Fix

- `appendBoxShadow` skips a layer whose alpha is zero, for outer and inset shadows, and the two fallbacks to 1 are gone.

### Tests

- `layout/box_shadow_transparent_test.go`: five transparent forms, outer and inset, and a list that mixes a transparent and a visible layer.

The new tests fail on `master` and pass with the fix.

---

## Impact

| Area | Impact |
|------|--------|
| **Performance** | Not benchmarked. One comparison per shadow layer, and skipped layers paint nothing. |
| **Memory** | None |
| **Behavior / correctness** | Transparent shadow layers disappear. Visible layers in the same list still paint. |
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
- [x] Filled body committed under `plans/PR/pr-transparent-box-shadow.md`

---

## Follow-ups (out of scope)

- An outer shadow is painted under the whole box. When the box itself has no background the shadow shows through it, while CSS clips it to the outside of the border box. That needs a clip-out shape in the drawing list.
- `box-shadow-color` without a `box-shadow` shorthand still ignores the alpha of its color.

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
| `.go` | 2 | 70 | 11 |
| `.md` | 2 | 128 | 0 |
| **Total** | **4** | **198** | **11** |

🤖 Generated with [Claude Code](https://claude.com/claude-code)
