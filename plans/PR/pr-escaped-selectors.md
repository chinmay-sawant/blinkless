## Summary

- Selectors with escaped characters never matched, and an escaped quote made the whole style sheet fail to parse. Both work now.

---

## Motivation / context

Utility class names such as `md:flex`, `w-1/2` or `2xl` can only be written with escapes.

Two causes on master:

- `splitSelectorChainInto` dropped the backslash (`internal/css/selector_parser.go:108`), so `parseCompoundCtx` later saw a bare `:` or `/`. Hex escapes were not decoded.
- `findBlock` and `takeBlock` (`internal/css/css.go:1056` and `:1156`) read the quote in `.a\'b` as the start of a string. It never ends, so `Parse` returned an error and every rule was lost.

Example:

```
.md\:flex { color: green }        /* class="md:flex" did not match */
.\32 xl { color: green }          /* class="2xl" did not match */
.a\'b { color: red } p { margin: 0 }   /* no rule survived */
```

---

## Changes

### Fix

- `internal/css/escape.go`: `escapeEnd` finds the end of an escape, `unescape` decodes it, `parseIdent` checks and decodes an identifier.
- `internal/css/selector_parser.go`: escapes stay as written while the selector is split. Tag, class, ID and attribute names and attribute values are decoded when they are read.
- `internal/css/css.go`, `internal/css/has.go`: the scanners for comments, blocks, lists and parentheses step over an escaped character.
- `documentation/compatibility-matrix.md`: a row for escapes.

### Tests

- `internal/css/escape_test.go`: 22 selectors against elements, four invalid ones, nine escaped special characters inside and outside `@media`, and the decoder itself.

The new tests fail on `master` and pass with the fix.

---

## Impact

| Area | Impact |
|------|--------|
| **Performance** | Parsing benchmarks (`BenchmarkScaleParseRules`, `BenchmarkScaleParseNested`, `BenchmarkParseManyAtRules`): same allocations, time within the noise. |
| **Memory** | None |
| **Behavior / correctness** | Escaped names match. One bad selector no longer loses the sheet. |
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
- [x] `FuzzParseCSS` and `FuzzMatchSelector`, 20 seconds each
- [ ] `make claim-scan` (needs `rg`, which was missing; the same patterns searched with `grep` find nothing)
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
- [x] Filled body committed under `plans/PR/pr-escaped-selectors.md`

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
| `.go` | 5 | 336 | 41 |
| `.md` | 3 | 137 | 0 |
| **Total** | **8** | **473** | **41** |

🤖 Generated with [Claude Code](https://claude.com/claude-code)
