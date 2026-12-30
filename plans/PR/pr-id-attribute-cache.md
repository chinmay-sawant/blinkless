## Summary

- A single selector such as `[id^="row-"]` made every element with an id match all rules from scratch. The id now counts only where a selector can tell it from others.

---

## Motivation / context

Large sites have one or two of these selectors, and an id on many elements.

The cause: `idAffectsMatch` (`internal/layout/style_match_cache.go:410` on master) returns true for any id once `HasIDAttrSelector` is true, and the id is part of the key of the match cache.

Example:

```
[id^="row-"] { color: green }
/* <p id="a">, <p id="b">, ... no longer shared anything */
```

---

## Changes

### Fix

- `internal/style/ruleindex.go`: the index keeps the attribute selectors on `id`, and `IDAttrUse` tells whether one of them matches a given id.
- `internal/css/match.go`: `AttrSelector.MatchesValue` checks a value without an element.
- `internal/layout/style_match_cache.go`: an id that only `[id]` can see enters the signature as one value no id can have.

### Tests

- `internal/layout/id_attribute_cache_test.go`: elements that differ by id share a signature, and every operator, `[id]` and `:not([id])` still match the right elements through the cache.

The new tests fail on `master` and pass with the fix.

---

## Impact

| Area | Impact |
|------|--------|
| **Performance** | Whole layout of two saved pages with 17,530 and 23,401 style rules, Core i5-6440HQ, `-benchtime 3x`. The pages are not in the repository.

| Page | master | this branch |
|---|---|---|
| project page | 2.35 s | 1.97 s |
| pull request page | 2.52 s | 1.75 s | |
| **Memory** | None |
| **Behavior / correctness** | An element with an empty `id` now matches `[id]` and `[id=""]`. It shared its rules with elements that have no `id`. Everything else matches as before. |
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
- [x] Filled body committed under `plans/PR/pr-id-attribute-cache.md`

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
| `.go` | 4 | 221 | 44 |
| `.md` | 2 | 135 | 0 |
| **Total** | **6** | **356** | **44** |

🤖 Generated with [Claude Code](https://claude.com/claude-code)
