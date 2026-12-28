## Summary

- An author rule inside `@layer` lost to the browser default for the same property. Author rules now win whether they are in a layer or not.

---

## Motivation / context

Style sheets that keep their reset in a layer had no reset at all: headings kept their size and margins, lists kept their markers.

The user-agent declarations are recorded with layer 0, which is also the rank of unlayered author rules, and `cascadeCandidateBeats` compared layers without looking at the origin (`internal/layout/style_cascade.go:1213` on master). CSS Cascade 5 sorts by origin before layers.

Example:

```
@layer base { h1 { margin: 0; font-size: 10px } ul { list-style: none } }
```

---

## Changes

### Fix

- `cascadeCandidateBeats` compares the origin after importance and before the layer. The user-agent sheet and the presentational hints share the `cascadeUAOrder` mark it reads.

### Tests

- `internal/layout/style_layer_origin_test.go`: headings, lists, links and a table width hint; the order between author layers; `all: revert` and `all: revert-layer` inside a layer.

The new tests fail on `master` and pass with the fix.

---

## Impact

| Area | Impact |
|------|--------|
| **Performance** | Not benchmarked. One comparison when two declarations meet on a property. |
| **Memory** | None |
| **Behavior / correctness** | Layered author rules override browser defaults and hints such as `<table width>`. The order between layers, and between layered and unlayered rules, is unchanged. |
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
- [x] Filled body committed under `plans/PR/pr-layer-author-over-ua.md`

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
| `.go` | 2 | 96 | 1 |
| `.md` | 2 | 127 | 0 |
| **Total** | **4** | **223** | **1** |

🤖 Generated with [Claude Code](https://claude.com/claude-code)
