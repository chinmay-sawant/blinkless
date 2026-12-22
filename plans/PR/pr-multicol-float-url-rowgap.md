<!-- Title: fix(layout): keep multicol float overflow, apply row-gap, resolve sheet url() -->

## Summary

- A multi-column box with a float before its text dropped every line past the last column.
- Wrapped rows of columns ignored `row-gap`.
- A `url()` in a linked stylesheet resolved against the document, so fonts and images beside the sheet did not load, and a remote sheet could name local files.

---

## Motivation / context

- Plans: none
- Issues: see **Related issues**

---

## Changes

### Multicol float overflow

- Overflow columns and rows are computed with a float present (`internal/layout/multicol.go`).
- Text inside the float is left out of the line count, and the float's operations stay in the first column (`internal/layout/multicol_overflow.go`).
- The table cell measuring pass counts overflow rows for a float bundle too.

### Multicol row-gap

- `row-gap` (or `gap`) separates rows made by `column-height`, or by `column-wrap: wrap` with `column-fill: auto` and a height. Page strips and `nowrap` are unchanged.

### Stylesheet-relative url()

- `rebaseSheetURLs` (`internal/convert/prepare/sheet_urls.go`) rewrites addresses in declarations, keyframes and `@font-face src` when a sheet is in another directory or host.
- A remote sheet, and anything it imports, keeps only `http`, `https`, `data:` and `#fragment` addresses.

---

## Impact

| Area | Impact |
|------|--------|
| **Performance** | One pass over the declarations of each fetched sheet. Strings without `url(` are not copied. |
| **Memory** | A float in a multicol strip copies the strip's operations once to count lines. |
| **Behavior / correctness** | See Summary. |
| **API / CLI** | No signature change. `layout.Options.Images` receives resolved addresses for sheets outside the document's directory. |
| **Dependencies** | None |
| **Binary size / build time** | Negligible |

---

## Breaking changes / migration

| Item | Migration |
|------|-----------|
| `Images` and `css.Options.Fetch` hosts see resolved addresses for `url()` in linked sheets from another directory or host | Stop resolving them again against the sheet's folder |
| Remote sheets can no longer name `file:` or local paths | Use `http(s)` or `data:` addresses |

---

## Test plan

- [x] `make test-quick` (`TEST_P=1 TEST_PARALLEL=1`)
- [x] `make lint`
- [x] `go build ./...`
- [x] `make golden`
- [x] `make claim-scan`
- [x] `make matrix-check`

### Commands

```sh
go build ./...
make test-quick TEST_P=1 TEST_PARALLEL=1
make golden
make lint
make claim-scan
make matrix-check
```

---

## Screenshots / sample output

```
no screenshots; drawing-list tests cover the change
```

---

## Related issues

- None filed

---

## PR metadata checklist (author)

- [ ] Self-assigned (`--assignee @me`)
- [ ] Labels applied
- [ ] Related issues filled with real ticket IDs
- [ ] Filled body committed under `plans/PR/pr-<slug>.md` when process-gated

---

## Follow-ups (out of scope)

- A custom property that holds a `url()` resolves against the sheet that declares it, not the sheet that uses `var()`.
- A bare path (not `url()`) that reaches `background-image` through `var()` is not filtered. Layout accepts bare paths there, which CSS does not.
- A float taller than its column is clipped, not fragmented.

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
| `.go` | 9 | 813 | 35 |
| `.md` | 5 | 28 | 2 |
| **Total** | **14** | **841** | **37** |

🤖 Generated with [Claude Code](https://claude.com/claude-code)
