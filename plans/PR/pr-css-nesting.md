## Summary

- Style rules inside style rules were dropped, together with the declaration after them. They now apply, with `&` and with `@media`, `@supports`, `@container` and `@layer` inside a style rule.

---

## Motivation / context

All current browsers support nesting, so sites and build tools ship sheets with it. Here such a sheet lost its hover, layout and media rules.

The body of a rule went to `parseDeclarationsCapped` as a whole (`internal/css/css.go:610` on master), which knows declarations only.

Example:

```
.card {
  color: black;
  &.wide { padding: 12px }              /* dropped */
  > p { margin: 0 }                     /* dropped */
  @media (min-width: 600px) { gap: 9px } /* dropped */
  margin: 4px;                          /* dropped with the rule before it */
}
```

---

## Changes

### Feature

- `internal/css/nesting.go`: splits the body of a rule into runs of declarations, nested rules and at-rules. Each run is a rule in source order, so a declaration after a nested rule wins over it at equal specificity.
- `&` is replaced in the parsed selector, not in the text, so strings and escapes with `&` are left alone. One short parent selector is written out, and the rule index still finds `.a { &:hover }` by its class. A list becomes `:is()`, with the specificity of its most specific member.
- `internal/css/css.go`: `parseTopLevelRule` and `parseRuleList` call `appendStyleRule`. A body without `{` takes the same path as before.
- `internal/css/has.go`: the caching of specificity moved to a method, because a resolved selector needs it again.
- Limits: a selector that stands for more than 4096 compounds is dropped, because `&&` doubles the match work at each level. A selector that leads through two or more `:is()` parents remembers which elements they match (`listMemo`), or the time would grow with the page depth to the power of the levels. Repeated parent lists count toward `maxParsedRules`.
- `documentation/architecture/06-css.md` and `documentation/compatibility-matrix.md`: nesting is no longer listed as skipped.

### Tests

- `internal/css/nesting_test.go`: 38 nested sheets, each compared with a plain one on a small page: the declarations that apply to each element, their order, specificity and conditions.
- The same file compares 1500 generated sheets with the text `:is(parent)` in place of `&`, and checks that small sheets with 100 levels of `&&` stay within the limit. Another matches 7 levels on a page 100 elements deep.
- `layout/css_nesting_test.go`: a page with a nested sheet paints like the page with the plain sheet.

The new tests fail on `master` and pass with this change.

---

## Impact

| Area | Impact |
|------|--------|
| **Performance** | `BenchmarkScaleParseRules`, `BenchmarkScaleParseNested`, `BenchmarkParseManyAtRules` and `BenchmarkStyleResolutionContext`: within the noise. `BenchmarkMatchHot*`: 1 to 3% slower. Same number of allocations. |
| **Memory** | None |
| **Behavior / correctness** | Nested rules apply. A sheet without nesting gives the same rules as before. |
| **API / CLI** | None |
| **Dependencies** | None |
| **Binary size / build time** | None |

---

## Breaking changes / migration

| Item | Migration |
|------|-----------|
| Nested rules and the declarations after them now apply | None |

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
- [ ] Labels applied (`enhancement`)
- [x] Related issues filled with real ticket IDs (none exist)
- [x] Filled body committed under `plans/PR/pr-css-nesting.md`

---

## Follow-ups (out of scope)

- `&` outside a style rule is invalid instead of matching `:scope`.
- `@scope` and `@starting-style` are skipped inside a style rule, as they are outside one.
- `@supports selector(&)` is still false.
- Existing limits of nested at-rules stay: an inner `@container` replaces the outer one, and a `not` media query cannot be combined with an outer query.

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
| `.go` | 6 | 1008 | 18 |
| `.md` | 4 | 154 | 3 |
| **Total** | **10** | **1162** | **21** |

🤖 Generated with [Claude Code](https://claude.com/claude-code)
