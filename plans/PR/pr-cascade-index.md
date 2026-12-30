## Summary

- Two kinds of selectors were tried on elements they cannot match. `:root`, `:is(...)` and `:where(...)` are now filed in the rule index by what they need, and a selector that needs a class on an ancestor is skipped when no ancestor has it.

---

## Motivation / context

Component libraries wrap most of their selectors in `:where()`, and themes hang on `:root` or on a class near the top. On one page, 952,116 selectors were tried for 1,231 matches.

The cause: `ruleBucket.add` (`internal/style/ruleindex.go:378` on master) files a selector without an id, class or tag of its own in the universal bucket, and contextual selectors are matched in full each time.

Example:

```
:where(.button) { color: green }   /* tried on every element */
.dark .menu a { color: green }     /* tried on every link of a page without .dark */
```

---

## Changes

### Fix

- `internal/style/rulekeys.go`: the keys a selector is filed under. A list gives one key for each of its selectors, and goes to the universal bucket when one of them has none.
- `internal/style/ruleindex.go`: a bucket for `:root`, and the classes each selector needs above the element. `SortCandidates` drops the duplicates a list can give.
- `internal/layout/style_match_cache.go`: a small set of the classes above each element is kept for the pass and checked first. It may let a selector through that does not match, never the reverse.

### Tests

- `internal/style/rulekeys_test.go`: the buckets of lists, nested lists, lists that cannot be filed, and the classes needed above.
- `internal/layout/cascade_index_test.go`: results are the same as with every selector tried.

`rulekeys_test.go` checks what is new. `cascade_index_test.go` passes on `master` too: it guards the results, which must not change.

---

## Impact

| Area | Impact |
|------|--------|
| **Performance** | Whole layout of two saved pages with 17,530 and 23,401 style rules, Core i5-6440HQ, `-benchtime 3x`. The pages are not in the repository.

| Page | master | this branch |
|---|---|---|
| project page | 2.35 s | 1.35 s |
| pull request page | 2.52 s | 1.01 s | |
| **Memory** | None |
| **Behavior / correctness** | None. The same rules match in the same order. |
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
- [x] Filled body committed under `plans/PR/pr-cascade-index.md`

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
| `.go` | 8 | 459 | 52 |
| `.md` | 2 | 136 | 0 |
| **Total** | **10** | **595** | **52** |

🤖 Generated with [Claude Code](https://claude.com/claude-code)
