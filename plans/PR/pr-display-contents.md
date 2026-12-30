## Summary

- `display: contents` was ignored, so the element kept its box. Its children now take part in the layout of the parent.

---

## Motivation / context

Component frameworks and grids often wrap items in an element that is only there for the markup, and remove its box with `display: contents`. Here the wrapper itself became the one flex or grid item, and all its children piled up in it.

`displayValueAccepted` did not know the value (`internal/layout/style_value_accept.go:489` on master).

Example:

```
<div style="display: grid; grid-template-columns: 1fr 1fr">
  <div style="display: contents"><p>left</p><p>right</p></div>   <!-- both in the first column -->
</div>
```

---

## Changes

### Feature

- `internal/layout/display_contents.go`: `boxChildren` replaces such an element by its `::before`, children and `::after`, and `boxParent` skips it. The DOM is not changed.
- The used style keeps inherited properties and counters only. Its margins, colors and position belonged to the box. Replaced elements and form fields get `none`, and the root and `body` stay blocks.
- `kids`, `tableKids` and the other places where layout reads `node.Children` or `node.Parent` for boxes use the two functions. Style, counter, fingerprint and SVG walks still read the DOM.
- `internal/layout/layout.go`: the two caches of the box tree share one struct, so the file keeps its recorded line count.
- `documentation/compatibility-matrix.md`: a row under feature limits.

### Tests

- `layout/display_contents_test.go`: 44 pages, each compared op by op with the same page without the wrapper. The wrapper has margins, borders, a float, a transform and more, and none may show.
- The same file checks inherited properties, generated content, counters, links, replaced elements and a rule inside `@container`.

The new tests fail on `master` and pass with this change.

---

## Impact

| Area | Impact |
|------|--------|
| **Performance** | `BenchmarkInvoiceScale`, `BenchmarkFlexInvoiceHeight` and `BenchmarkRelayoutMedium`: within the noise. A page without the value is checked once per layout. |
| **Memory** | None |
| **Behavior / correctness** | Pages with a `display: contents` wrapper paint the same as without the wrapper. `RelayoutElement` on such an element returns the existing "element has no box" error. |
| **API / CLI** | None |
| **Dependencies** | None |
| **Binary size / build time** | None |

---

## Breaking changes / migration

| Item | Migration |
|------|-----------|
| `@supports (display: contents)` is now true, and the wrapper has no box | None |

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
- [x] Filled body committed under `plans/PR/pr-display-contents.md`

---

## Follow-ups (out of scope)

- An explicit `inherit` of a box property from such an element, such as `gap: inherit`, gives the initial value.
- A link without a box marks inline text only, as links around blocks do today. In vertical text it marks nothing yet.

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
| `.go` | 27 | 436 | 56 |
| `.md` | 3 | 136 | 0 |
| **Total** | **30** | **572** | **56** |

🤖 Generated with [Claude Code](https://claude.com/claude-code)
