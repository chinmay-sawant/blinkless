## Summary

- Viewport units were ignored in paddings, margins, insets, gaps, `font-size` and `line-height`, and `vh` in a `calc()` or in a `width` measured the width of the viewport. They now work wherever a length does.

---

## Motivation / context

Landing pages place their content with `padding: 25vh 2em` and size titles with `font-size: 5vw`. Both did nothing.

The cause: `marginLenFromUnit` has no case for the units and returns 0 (`internal/layout/style_values.go:863` on master), other readers reject them, and `mathLength` evaluates `vw` and `vh` against the one length it is given (`:915`).

Example:

```
#a { padding-top: 25vh; font-size: 5vw; margin-top: calc(10vh + 10px) }
```

---

## Changes

### Fix

- `internal/layout/viewport_units.go`: `viewportUnitsToPx` replaces each viewport length of a value. Strings, `url()` and names keep their text, properties that are only handed to the host keep their value as written, and a value without such a unit costs one byte search.
- `internal/layout/style.go`: it runs on the cascaded values after `var()`, so variables work too.
- `internal/layout/relayout_element.go`: style overrides go through it as well.
- The three checks that ask whether a value is valid see the rewritten value, so `@supports` and the cascade accept what layout accepts. `style_value_accept.go` keeps its recorded line count.
- `documentation/compatibility-matrix.md`: the rows of the units.

### Tests

- `internal/layout/viewport_units_test.go`: sixteen declarations over nine properties, variables and math functions included; placed boxes; twelve values with strings, `url()` and names that look like units; `@supports`.

The new tests fail on `master` and pass with the fix.

---

## Impact

| Area | Impact |
|------|--------|
| **Performance** | `BenchmarkStyleResolutionContext` is within the noise with the same allocations: 0.74 ms before and after, on a sheet without viewport units. |
| **Memory** | None |
| **Behavior / correctness** | `vw`, `vh`, `vmin` and `vmax`, and their `sv`, `lv` and `dv` forms, resolve against the viewport given to `Layout`. The three viewport sizes are the same one. |
| **API / CLI** | None |
| **Dependencies** | None |
| **Binary size / build time** | None |

---

## Breaking changes / migration

| Item | Migration |
|------|-----------|
| `vh` in `width` and in `calc()` now measures the height | None needed, the old result was wrong |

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
- [x] Filled body committed under `plans/PR/pr-viewport-units.md`

---

## Follow-ups (out of scope)

- `vi` and `vb` are still not read, since they depend on the writing mode of the root.
- Keyframes and container conditions read their units on their own paths and are unchanged.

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
| `.go` | 7 | 305 | 1 |
| `.md` | 3 | 135 | 3 |
| **Total** | **10** | **440** | **4** |

🤖 Generated with [Claude Code](https://claude.com/claude-code)
