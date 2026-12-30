## Summary

- `:any-link` never matched. It now matches the same anchors as `:link`.

---

## Motivation / context

`a:any-link { ... }` is common in browser reset sheets. The selector parsed, but `matchPseudo` had no case for it and unknown pseudo-classes never match (`internal/css/match.go:959` on master).

Example:

```
a:any-link { color: green }   /* <a href="x"> stayed blue */
```

---

## Changes

### Fix

- `internal/css/match.go`, `internal/css/selector_parser.go`: `any-link` joins `link` and `visited` when parsing, when matching, and in the list of pseudo-classes that depend on the element alone.
- `documentation/compatibility-matrix.md`: the `:link` row names it.

### Tests

- `TestLinkVisitedPseudos` in `internal/css/css_test.go` has seven new rows, `:not(:any-link)` and upper case included.

The new tests fail on `master` and pass with the fix.

---

## Impact

| Area | Impact |
|------|--------|
| **Performance** | Not benchmarked. One more case in two switches. |
| **Memory** | None |
| **Behavior / correctness** | `:any-link` matches an `a` with a non-empty `href`, and `:not(:any-link)` the others. |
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
- [x] Filled body committed under `plans/PR/pr-any-link-pseudo-class.md`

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
| `.go` | 4 | 13 | 5 |
| `.md` | 3 | 127 | 1 |
| **Total** | **7** | **140** | **6** |

🤖 Generated with [Claude Code](https://claude.com/claude-code)
