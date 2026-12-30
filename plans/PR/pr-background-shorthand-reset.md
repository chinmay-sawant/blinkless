## Summary

- `background: none` and `background: 0 0` left an earlier `background-color` in place. The shorthand now resets every longhand it does not name.

---

## Motivation / context

The usual way to strip a button or an inherited card style is `background: none`, and minifiers write it as `background: 0 0`. Neither removed the color.

Two causes on master: `ExpandBackgroundShorthand` emitted only the components present in the value (`internal/layout/style_background_shorthand.go:97`), and `backgroundValueAccepted` rejected a value with neither a color nor an image (`internal/layout/style_value_accept.go:1014`).

Example:

```
#a { background-color: red }
#a { background: none }   /* stayed red */
```

---

## Changes

### Fix

- `ExpandBackgroundShorthand` emits the initial value for every component that is not named. `background-blend-mode` is still emitted only when named.
- `backgroundLayersAccepted` accepts valid shorthands without a color or an image and rejects unknown words and bare numbers.

### Tests

- `internal/layout/background_shorthand_reset_test.go`: ten cascades for the color, the other longhands, and a button in light and dark schemes.
- **Two existing tests changed.** `TestSupportedDeclarationBackgroundFontGrammar` and `TestDisplaySupportsQueryValueAcceptance` used `background: no-repeat center` as their example of an invalid value. It is valid CSS, so they now expect it to be accepted, and `no-repeat bogus` takes its place as the invalid one.

The new tests fail on `master` and pass with the fix.

---

## Impact

| Area | Impact |
|------|--------|
| **Performance** | `BenchmarkInvoiceScale`, `BenchmarkRelayoutMedium` and `BenchmarkStyleResolutionContext`: same allocations as master, within 1%. |
| **Memory** | None |
| **Behavior / correctness** | A later `background` clears an earlier color, image, position, size and repeat. Specificity, source order and `!important` work as before. |
| **API / CLI** | None |
| **Dependencies** | None |
| **Binary size / build time** | None |

---

## Breaking changes / migration

| Item | Migration |
|------|-----------|
| An earlier `background-*` longhand no longer survives a later `background` | Put the longhand after the shorthand |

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
- [x] Filled body committed under `plans/PR/pr-background-shorthand-reset.md`

---

## Follow-ups (out of scope)

- A `background` that contains `var()` is applied after substitution on another path, which does not reset the other longhands yet.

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
| `.go` | 5 | 137 | 13 |
| `.md` | 2 | 130 | 0 |
| **Total** | **7** | **267** | **13** |

🤖 Generated with [Claude Code](https://claude.com/claude-code)
