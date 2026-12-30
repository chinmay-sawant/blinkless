## Summary

- `color-scheme: light dark` painted a dark canvas and light text while `prefers-color-scheme` reported light. A page that supports both schemes now gets the light one.

---

## Motivation / context

A page that supports both schemes keeps its dark colors in `@media (prefers-color-scheme: dark)`. That query is false here (`matchPreference`, `internal/css/media.go:169`), and `light-dark()` takes its first color, but any value containing `dark` made the canvas dark (`colorSchemeHasDark`, `internal/layout/style_color_adjust_props.go:181` on master). The result was a mix: a dark page and light text under the light styles.

CSS Color Adjustment 1, section 2.1, picks the scheme the user prefers among those the page lists.

Example:

```
:root { color-scheme: light dark }
```

---

## Changes

### Fix

- `colorSchemeHasDark` becomes `colorSchemeUsesDark`: `dark` and `only dark` are dark, and a list with both schemes is light.

### Tests

- `layout/color_scheme_preference_test.go`: canvas and text for six values.
- **Two existing tests changed.** `TestBehaviorColorSchemeDarkDefaults` and `TestColorSchemeUsesDarkMatchesFields` (renamed with the function) expected dark for `light dark` and `dark light`. A browser gives that answer only when the user prefers dark, which is not what the engine reports.

The new tests fail on `master` and pass with the fix.

---

## Impact

| Area | Impact |
|------|--------|
| **Performance** | Not benchmarked. The function still allocates nothing, which `TestColorSchemeUsesDarkDoesNotAllocate` checks. |
| **Memory** | None |
| **Behavior / correctness** | `dark` and `only dark` are unchanged, so fixture 63 is too. |
| **API / CLI** | None |
| **Dependencies** | None |
| **Binary size / build time** | None |

---

## Breaking changes / migration

| Item | Migration |
|------|-----------|
| `color-scheme: light dark` is painted light | Use `color-scheme: dark` for a page that is always dark |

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
- [x] Filled body committed under `plans/PR/pr-color-scheme-light-dark.md`

---

## Follow-ups (out of scope)

- An option for the host to set the preferred scheme, read by the media query, `light-dark()` and the canvas.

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
| `.go` | 5 | 73 | 31 |
| `.md` | 2 | 128 | 0 |
| **Total** | **7** | **201** | **31** |

🤖 Generated with [Claude Code](https://claude.com/claude-code)
