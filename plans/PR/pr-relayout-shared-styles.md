## Summary

`RelayoutElements` and `RelayoutElement` now resolve styles against the same cross-layout cache a full layout uses. Before this, a patch after a size change cascaded the whole widened subtree again.

## Motivation / context

- Found while profiling a sidebar drag in an app built on `ownframe`, where every step widens to nearly the whole page. Patching that way was slower than laying out from scratch.
- The change is general: it applies to any relayout patch.

## Changes

### Relayout style pass

- `internal/layout/relayout_subtree.go`: `relayoutSubtreeStyles` attaches `sharedStyles()` to the pooled store and its memo, and detaches it before the store returns to the pool.

## Impact

| Area | Impact |
|------|--------|
| **Performance** | In the app that showed it (about 1900 elements restyled per step), a patched step went from about 13.5 ms to about 9 ms, level with a full layout (8.8 to 9.8 ms). It is not faster than a full layout there. The `Relayout` benchmarks in `./layout` show no change. |
| **Memory** | Records are shared with full layouts, under the existing bounds of the shared set. |
| **Behavior / correctness** | The memo key names every input of an element resolution, so a hit matches a fresh resolution. Box geometry in the app run matched a full layout. |
| **API / CLI** | None |
| **Dependencies** | None |
| **Binary size / build time** | None |

## Breaking changes / migration

| Item | Migration |
|------|-----------|
| None | - |

## Test plan

- [x] `go test ./internal/layout ./layout`
- [x] `go test -race` for the relayout, subtree and shared style tests in those packages
- [x] `golangci-lint run ./internal/layout/ ./layout/`
- [x] `go test -bench Relayout ./layout` before and after
- [ ] `make test` (not run locally)
- [ ] `make golden` (not run locally)

## Related issues

- None

## Follow-ups (out of scope)

- Reusing placed boxes whose width did not change. Flow is now the main cost of a patched step.
- `ownframe` refuses this patch path when the stylesheet has selectors that can reach outside the edited element, so the app above does not take it yet.

## Diff stat by extension

| Extension | Files | Insertions | Deletions |
| --- | ---: | ---: | ---: |
| `.go` | 1 | 11 | 0 |
| `.md` | 1 | 52 | 0 |
| **Total** | **2** | **63** | **0** |

🤖 Generated with [Claude Code](https://claude.com/claude-code)
