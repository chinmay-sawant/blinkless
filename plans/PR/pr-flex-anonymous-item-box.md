## Summary

- Text directly inside a flex container was painted with the container's own shadow, gradient, outline, opacity, filter and mask a second time. The anonymous item around it now takes only inherited properties.

---

## Motivation / context

A button built as `display: flex; box-shadow: ...` with a plain text label showed a second shadow around the label, and `opacity: .5` gave text at .25.

`applyAnonymousFlexItemStyle` started from a copy of the container and reset a hand-written list of fields (`internal/layout/flex_children.go:118` on master). Every property missing from the list leaked.

Example:

```
<div style="display: flex; opacity: .5">Text</div>   <!-- text painted at .25 -->
```

---

## Changes

### Fix

- `applyAnonymousFlexItemStyle` calls `applyRawToUsed` with no declarations, the path a plain child element takes, so there is no list to keep up to date. The other anonymous boxes that use it, in tables, columns and generated content, get the same fix.

### Tests

- `layout/flex_anonymous_item_test.go`: compares bare text with a `<span>` for sixteen container styles, in `flex` and `inline-flex`.

The new tests fail on `master` and pass with the fix.

---

## Impact

| Area | Impact |
|------|--------|
| **Performance** | `BenchmarkFlexInvoiceHeight`: 4% fewer allocations without the override cache, equal with it. `BenchmarkInvoiceScale` and `BenchmarkRelayoutMedium` are equal. |
| **Memory** | None |
| **Behavior / correctness** | Bare text in a flex container paints like the same text in a `<span>`. |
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
- [x] Filled body committed under `plans/PR/pr-flex-anonymous-item-box.md`

---

## Follow-ups (out of scope)

- `vertical-align` and `initial-letter` of a flex container still reach its bare text, because the text run reads the style of its DOM parent.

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
| `.go` | 2 | 73 | 56 |
| `.md` | 2 | 127 | 0 |
| **Total** | **4** | **200** | **56** |

🤖 Generated with [Claude Code](https://claude.com/claude-code)
