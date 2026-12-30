## Summary

- `padding-left: calc(10px - 50px)` moved the text 40px to the left of its box. It now clamps to zero, and a plain negative padding such as `-5px` is dropped as invalid.

---

## Motivation / context

Padding used the same length reader as margins, `marginLen` (`internal/layout/style_values.go:833` on master), which allows negative results. CSS Values 4, section 10.12, clamps a math result to the range the property allows. A literal negative length is outside the padding grammar.

Example:

```
#a { padding-left: calc(10px - 50px) }
```

---

## Changes

### Fix

- `internal/layout/style.go`: `clampNegativePadding` runs once on the used style, so it covers the sides, the shorthand and the logical forms.
- `internal/layout/style_value_accept.go`: `paddingLengthValueAccepted` rejects a plain negative length. The file keeps its recorded line count.

### Tests

- `internal/layout/style_padding_negative_test.go`: nine declarations over the three forms, and a check that negative margins still work.

The new tests fail on `master` and pass with the fix.

---

## Impact

| Area | Impact |
|------|--------|
| **Performance** | Not benchmarked. Four comparisons per styled element. |
| **Memory** | None |
| **Behavior / correctness** | Used padding is never negative. Margins keep negative values. |
| **API / CLI** | None |
| **Dependencies** | None |
| **Binary size / build time** | None |

---

## Breaking changes / migration

| Item | Migration |
|------|-----------|
| `@supports (padding: -5px)` is now false | None needed, the value was never valid |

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
- [x] Filled body committed under `plans/PR/pr-negative-calc-padding.md`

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
| `.go` | 3 | 85 | 3 |
| `.md` | 2 | 126 | 0 |
| **Total** | **5** | **211** | **3** |

🤖 Generated with [Claude Code](https://claude.com/claude-code)
