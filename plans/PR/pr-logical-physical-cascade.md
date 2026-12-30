## Summary

- When an element had both a logical and a physical declaration for one side, such as `margin` and `margin-inline-start`, the physical one always won. They now compete by importance, layer, specificity and source order.

---

## Motivation / context

The cascade keeps one winner per property name, and `applyRestProps` applies the winners in a fixed order by name (`internal/layout/style_cascade.go:1395` and `:1439` on master). Physical names sort after logical ones, so they wrote last. `padding-inline` also lost to an earlier `padding-inline-start`, which is why `ul { padding-inline: 0 }` kept the default 40px.

The sides cannot be merged during the cascade, because the direction and the writing mode are not known there.

Example:

```
div { margin: 40px; margin-inline-start: 8px }   /* left margin stayed 40px */
ul { padding-inline: 0 }                          /* left padding stayed 40px */
```

---

## Changes

### Fix

- `internal/layout/style_logical_order.go`: `boxSideOrder` sorts the winners of the margin, padding and inset families from weakest to strongest. Two winners from the same rule are ordered by their place in it.
- `internal/layout/style_cascade.go`: the order is stored with the winners only when a logical side is among them, and `applyRestProps` writes those sides again in that order. Every write goes through the existing appliers, so direction and writing mode need no new mapping.

### Tests

- `internal/layout/style_logical_order_test.go`: 17 cascades over padding, margin and inset, with `!important`, layers, right-to-left text and a vertical writing mode; the `style` attribute; browser list padding; the `all` property; and `auto` margins.

The new tests fail on `master` and pass with the fix.

---

## Impact

| Area | Impact |
|------|--------|
| **Performance** | `BenchmarkInvoiceScale`, `BenchmarkRelayoutMedium` and `BenchmarkStyleResolutionContext`: same allocations as master, time within the noise. |
| **Memory** | None |
| **Behavior / correctness** | The declaration that wins the cascade sets the side. Elements without logical sides take the same path as before. |
| **API / CLI** | None |
| **Dependencies** | None |
| **Binary size / build time** | None |

---

## Breaking changes / migration

| Item | Migration |
|------|-----------|
| A physical side no longer beats a stronger or later logical one | Remove the logical declaration, or put the physical one after it |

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
- [x] Filled body committed under `plans/PR/pr-logical-physical-cascade.md`

---

## Follow-ups (out of scope)

- Logical borders and logical sizes (`inline-size` against `width`) have the same fixed order.
- `inherit` on a logical side, such as `padding-inline-start: inherit`, still gives 0 and not the value of the parent.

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
| `.go` | 3 | 297 | 8 |
| `.md` | 2 | 130 | 0 |
| **Total** | **5** | **427** | **8** |

🤖 Generated with [Claude Code](https://claude.com/claude-code)
