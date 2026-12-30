## Summary

- A page with one `@container` rule resolved its styles a second time without any cache, at several times the cost of the first pass. The later passes now use the same caches.

---

## Motivation / context

Container queries are common in component libraries, so most of the layout time of such pages went to this pass.

The cause: three guards on `ctx.containers != nil`, in `internal/layout/style_match_cache.go:316`, `style_memo.go:131` and `style_shared.go:157` on master. They are stricter than needed: whether a gated rule applies is checked again each time a cached match is used, and the key of the style memo holds the rules that did apply.

Example:

```
.card { container-type: inline-size }
@container (min-width: 300px) { .title { color: green } }
```

---

## Changes

### Fix

- `internal/layout/style_match_cache.go`: container passes have match sets of their own, since their lists keep the gated rules that the first pass drops.
- `internal/layout/style_memo.go`, `style_shared.go`: the guards are gone.

### Tests

- `internal/layout/container_pass_cache_test.go`: equal elements in containers of different sizes get different styles, and the later pass does use the cache.

The new tests fail on `master` and pass with the fix.

---

## Impact

| Area | Impact |
|------|--------|
| **Performance** | Whole layout of two saved pages with 17,530 and 23,401 style rules, Core i5-6440HQ, `-benchtime 3x`. The pages are not in the repository.

| Page | master | this branch |
|---|---|---|
| project page | 2.35 s | 1.14 s |
| pull request page | 2.52 s | 1.34 s | |
| **Memory** | None |
| **Behavior / correctness** | None. The same rules match. |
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
- [x] Filled body committed under `plans/PR/pr-container-pass-cache.md`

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
| `.go` | 6 | 91 | 16 |
| `.md` | 2 | 134 | 0 |
| **Total** | **8** | **225** | **16** |

🤖 Generated with [Claude Code](https://claude.com/claude-code)
