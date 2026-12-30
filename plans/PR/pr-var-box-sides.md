## Summary

- `padding: var(--p)` with `--p: 8px 11px` gave no padding at all. The shorthand is now split into sides after the variable is substituted.

---

## Motivation / context

Design systems keep the padding of their buttons and menus in one variable. All of it was lost as soon as the variable held more than one value.

The cause: `applyCascadeDeclarationWithLosers` (`internal/layout/style_cascade.go:709` on master) splits the shorthand before substitution, so `var(--p)` counts as one value for the four sides, and each side becomes `8px 11px`, which is not a length.

Example:

```
<div style="--p: 8px 11px; padding: var(--p)">text</div>
```

---

## Changes

### Fix

- `internal/layout/style_cascade.go`: with a `var()` in the value, each longhand keeps the whole value through the cascade and `resolveRawVars` picks its side. This is how `list-style` and `mask` already work.

### Tests

- `internal/layout/var_box_sides_test.go`: one, two and four values, a value beside the variable, fallbacks, longhands before and after, border widths and styles, undefined and invalid variables, `margin`, `inset`, and the default padding of a button.

The new tests fail on `master` and pass with the fix.

---

## Impact

| Area | Impact |
|------|--------|
| **Performance** | Not benchmarked. Declarations without `var()` only gain one check of the property name. |
| **Memory** | None |
| **Behavior / correctness** | The six shorthands work with variables holding one to four values, alone or beside other values. A value that has no sides after substitution is dropped, so the property gets its initial value. Values without `var()` take the same path as before. |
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
- [x] Filled body committed under `plans/PR/pr-var-box-sides.md`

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
| `.go` | 2 | 115 | 2 |
| `.md` | 2 | 127 | 0 |
| **Total** | **4** | **242** | **2** |

🤖 Generated with [Claude Code](https://claude.com/claude-code)
