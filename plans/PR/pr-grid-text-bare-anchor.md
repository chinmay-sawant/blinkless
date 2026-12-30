## Summary

Bare text in a grid is now painted and sized, and an `a` element without an `href` is now plain text.

---

## Motivation / context

A grid collected only element children, so bare text was skipped and an `inline-grid` holding only text shrank to its padding. The default link color and underline applied to every `a`, while browsers apply them only to links (`a:any-link`).

- Plans: none
- Issues: none

---

## Changes

### Grid

- `internal/layout/grid.go`: `collectGridKids` uses the flex child collector, so each run of bare text becomes an anonymous grid item.
- `layout/grid_anonymous_item_test.go`: bare text paints like the same text in a `span`.

### Anchors

- `internal/layout/control_text.go`: `uaRulesForNode` gives no default rules to an `a` without `href`.
- `layout/ua_anchor_test.go`: a bare anchor paints like a `span`, and a link keeps its style.

---

## Impact

| Area | Impact |
|------|--------|
| **Performance** | Not measured. Grids now visit their text children. |
| **Memory** | Not measured. |
| **Behavior / correctness** | Grid text appears. Anchors without `href` lose the blue color and underline. |
| **API / CLI** | None |
| **Dependencies** | None |
| **Binary size / build time** | None expected |

---

## Breaking changes / migration

| Item | Migration |
|------|-----------|
| None | - |

---

## Test plan

- [x] `make test`
- [x] `make lint`
- [x] `make golden`
- [x] `make claim-scan`

Race, fuzz, wasm, vulnerability, matrix and catalog checks were run locally with the grid change only. `make wasm-test` stopped on a local permission error for `go_js_wasm_exec`, and its remaining steps passed when run by hand.

---

## Screenshots / sample output

```
make test, make lint, make golden, make claim-scan: exit 0
```

---

## Related issues

- Relates to #121
- Relates to #151

---

## Diff stat by extension

| Extension | Files | Insertions | Deletions |
| --- | ---: | ---: | ---: |
| `.go` | 4 | 56 | 4 |
| `.md` | 2 | 88 | 0 |
| **Total** | **6** | **144** | **4** |

🤖 Generated with [Claude Code](https://claude.com/claude-code)
