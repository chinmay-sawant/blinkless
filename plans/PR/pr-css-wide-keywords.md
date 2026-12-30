## Summary

- A box with `left: unset; right: 18px` was placed at the left edge. It is 18 pixels from the right now. `initial`, `unset` and `revert` also work on borders, backgrounds, `color`, `line-height` and `text-align`.

---

## Motivation / context

Scripts reset one side with `unset` and set the other, and style sheets undo a rule the same way.

The cause: the parser of each property gets the keyword as its value, and those that do not know it read a length of 0 or an initial value. Nothing in the cascade handled the keywords, except on `all` and on `vertical-align: revert`.

Example:

```
<style>div { position: fixed; left: unset; right: 18px; }</style>
```

---

## Changes

### Fix

- `internal/layout/style_wide_keywords.go`: `settleWideKeywords` runs on the winners of the cascade. `unset` leaves the property undeclared, so it inherits or takes its initial value, and `revert` goes back to the user-agent value. `initial` does the same for the positions, borders and backgrounds. The parsers of the other properties already know it.
- Sides of the margin, padding and border get their initial value in words, since the user-agent rules declare whole shorthands that would show through.
- `internal/layout/style_cascade.go`: calls it for elements and generated boxes. It replaces `revertVerticalAlign`, which did this for one property.

### Tests

- `internal/layout/style_wide_keywords_test.go`: 24 properties, each with the keyword alone and over an earlier value, compared with the same page without the declaration. Also the user-agent values of paragraphs, lists, figures, buttons and links.

The new tests fail on `master` and pass with the fix.

---

## Impact

| Area | Impact |
|------|--------|
| **Performance** | `BenchmarkStyleResolutionContext`, two rounds of three runs, taken in turn with master: 0.73 to 0.79 ms against 0.73 to 0.92 ms on master, with the same 24 allocations. No measurable change. |
| **Memory** | None |
| **Behavior / correctness** | Only declarations with one of the three keywords change. Not covered: `inherit` on a position, which still reads as 0, the logical box sides such as `margin-inline-start`, and the container properties, which have their own handling. |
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
- [x] Filled body committed under `plans/PR/pr-css-wide-keywords.md`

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
| `.go` | 3 | 268 | 20 |
| `.md` | 2 | 129 | 0 |
| **Total** | **5** | **397** | **20** |

🤖 Generated with [Claude Code](https://claude.com/claude-code)
