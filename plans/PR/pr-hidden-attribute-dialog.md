## Summary

- Elements with the `hidden` attribute and `<dialog>` elements that are not open were drawn. They now get `display: none` from the user-agent rules, and an open dialog is a block.

---

## Motivation / context

Pages use `hidden` for menus, messages and templates that a script shows later, and all of it was visible at once. The user-agent table is keyed by element name only (`internal/layout/style_values.go:1547` on master), so it could not say anything about an attribute.

Example:

```
<p hidden>not shown</p>  <dialog>not shown</dialog>  <dialog open>shown</dialog>
```

---

## Changes

### Fix

- `internal/layout/ua_hidden.go`: `uaHidden` holds the two rules. `cascadeRawWithInline` applies them with the user-agent sheet, so an author `display` wins.
- `internal/layout/control_select.go`: the style memo key includes the result. Without it a hidden element could share the style of a visible sibling.
- `internal/layout/style_values.go`: `dialog` is a block.

### Tests

- `internal/layout/ua_hidden_test.go`: twelve elements on one page, including siblings that differ only in the attribute, author overrides, an input and a list.

The new tests fail on `master` and pass with the fix.

---

## Impact

| Area | Impact |
|------|--------|
| **Performance** | `BenchmarkInvoiceScale` and `BenchmarkRelayoutMedium` are within the noise. `BenchmarkStyleResolutionContext` is about 6% slower with the same allocations: every element has one more attribute lookup. |
| **Memory** | None |
| **Behavior / correctness** | `hidden="until-found"` stays visible, because hiding it properly needs `content-visibility`. `svg` and `math` roots ignore the attribute, since the HTML rule is for HTML elements. |
| **API / CLI** | None |
| **Dependencies** | None |
| **Binary size / build time** | None |

---

## Breaking changes / migration

| Item | Migration |
|------|-----------|
| Hidden content is no longer drawn | Remove the attribute, or set `display` in a style sheet |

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
- [x] Filled body committed under `plans/PR/pr-hidden-attribute-dialog.md`

---

## Follow-ups (out of scope)

- The rest of the default dialog style: position, border, padding and centering.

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
| `.go` | 5 | 102 | 0 |
| `.md` | 2 | 127 | 0 |
| **Total** | **7** | **229** | **0** |

🤖 Generated with [Claude Code](https://claude.com/claude-code)
