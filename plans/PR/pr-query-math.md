## Summary

- `@media (max-width: calc(1120px - 1px))` never matched, whatever the width. Media and container size queries now evaluate `calc()`, `min()`, `max()` and `clamp()`.

---

## Motivation / context

Style sheets built from variables often write "one pixel less than the next breakpoint" this way. Wikipedia writes all its rules for narrow windows like this, and they were all dropped.

The cause: `parseSizeFeature` takes only what `ParseLength` reads (`internal/css/container.go:649` on master), and an unknown feature is false.

Example:

```
@media screen and (max-width: calc(1120px - 1px)) {
  .contents { display: none }
}
```

---

## Changes

### Fix

- `internal/css/container.go`: `SizeFeature` keeps a math function as written and evaluates it with the existing `EvalMath`, with the font size of the query for em. The colon form and the range form both take it.
- `internal/css/media.go`: `matchesAxis` compares with that length.

### Tests

- `internal/css/query_math_test.go`: media queries in both forms, nested functions, lengths that have no meaning in a query, and container queries with em.

The new tests fail on `master` and pass with the fix.

---

## Impact

| Area | Impact |
|------|--------|
| **Performance** | Not benchmarked. Plain lengths take the same path as before. |
| **Memory** | None |
| **Behavior / correctness** | Queries with a math function can now match. Those with a percentage or a viewport unit inside stay false, as plain viewport units do today. Other queries are unchanged. |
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
- [x] Filled body committed under `plans/PR/pr-query-math.md`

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
| `.go` | 3 | 124 | 8 |
| `.md` | 2 | 130 | 0 |
| **Total** | **5** | **254** | **8** |

🤖 Generated with [Claude Code](https://claude.com/claude-code)
