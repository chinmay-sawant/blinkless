## Summary

- A follow-up `ponytail-review` audit across the repo and PR #70 found 42 concrete issues (18 follow-up bugs/gaps in PR #70 and 24 new findings in connected code). This PR fixes all 42 items (26 Must-Fix, 11 Should-Fix, 5 Nice-to-Have), adds focused regression tests for each behavioral and security fix, and cross-validates all 42 fixes with zero remaining issues.

---

## Motivation / context

- Audit scope: full codebase plus PR #70 (`7947f54`), reviewed in parallel by 5 read-only subagents and then cross-validated 21 + 21 by 2 independent validators after implementation.
- Load assumed: a pure-Go HTML/CSS layout library (including `js/wasm`) processing untrusted HTML and CSS concurrently across many documents in a long-running process.
- Issues: see **Related issues**.

---

## Changes

### Relayout, public layout, and WASM

- Invalidate cached relayout fingerprints in `layout/relayout_fingerprint.go` whenever `RelayoutElementWithOverrides`, `RelayoutElementsWithOverrides`, `RestampTransforms`, or `RestyleInlineSVG` mutates `prev.result` in place.
- Add closing element markers (`"/e;"`) and length-prefixed tag/text/attribute hashing in `writeRelayoutSubtree` so tag-boundary edits cannot collide.
- Mark `need.whole = true` in `noteSelectorContext` for `:empty` and `:focus-within`, and merge the two stylesheet scans into a weak-pointer cached single pass with a zero-allocation ASCII check for `attr(`.
- Clear `snapped.result`, `snapped.boxByID`, and `snapped.ownsBoxes` in `SnapDisplayToDevicePixels` so releasing a snapped copy never double-releases the source display's pooled layout state.
- Validate `engineStyleOverrides` before the inert override fast path and reject negative `font-size` values.
- Accumulate sticky op deltas in one pass in `StickyView` (`O(N)` instead of `O(S * N)`), check `ctx.Err()` in `Outline` and `CopiedFragments`, and `defer display.Release()` in `bindings/wasm/contract.go`.

### Layout core and tilelayout

- Clear `measureStyleTable.ids` when reaching the 4,096 bound while keeping `t.next` monotonically increasing so per-document `*pdf.Registry` pointers are not pinned forever and shared text-width caching stays active.
- Add `inlineStream` (`internal/layout/inline_split.go`) with a LIFO pending stack so mid-token and soft-hyphen splits run in `O(1)` without shifting `items`, and guard `preferFloatClearForTailStream` with `tailFits` so long paragraphs beside tall floats stay linear.
- Replace `O(N^2)` collapsed-border table scans in `internal/layout/layout_tables.go` with a single linear `buildCollapsedGrid` pass.
- Reject non-finite CSS floats (`NaN`/`Inf`) in `scale`, `grid-template-columns` percentages (plus negative percentages), `opacity`, `tab-size`, and `internal/tilelayout/tilelayout.go`.
- Use binary search in `breakCollector.keepOut` over sorted forced breaks.

### CSS and cascade layers

- Clear inner `layerNames` and `Layers` on anonymous `WrapInLayer("")`, propagate outer layers through nested `@import` chains in `internal/convert/prepare/styles.go`, rank cross-sheet sublayers below parent layers in `internal/style/ruleindex.go`, preserve inner ranks in nested `@layer` blocks, and reject invalid empty `layer()` preludes.
- Cache focused weak node pointers per `(root, MutationVersion, Focus)` in `internal/css/form_state_pseudos.go` so `:focus-within` runs in `O(depth)` instead of `O(N^2)`, and stop `<option>` from inheriting disabled state from `<fieldset disabled>`.
- Fix multi-`var()` fallbacks in `ResolveVar` / `parseVarFn`, cap total parsed selectors and declarations at `maxParsedRules`, support quoted `]` in attribute selectors (`input[name="items[0]"]`), and strip CSS comments in `ParseInline`.

### HTML, SVG, fonts, and loader

- Compare `Attrs` maps in `O(M)` in `sameFormattingElement` and stop scanning at 3 matches in `pushActiveFormatting`.
- Guard depth-capped `<form>`, `<frame>`, `<template>`, and raw-text elements so parser stack and mode are never corrupted or leaked as visible text.
- Separate element depth (<= 1024) from leaf depth (<= 1025) in `html/mutate.go`, match `AttrList[i].Key()` in `SetAttribute`, skip the redundant `preprocessInput` scan in `ParseDocument*` (extracting `internal/html/normalize.go`), call `applySelectedContentIfNeeded()` in `ParseFragment`, and drop the no-op `scanRawText` copy in RCDATA fragments.
- Add a 65,536 total point budget in `internal/fonts/glyph.go` to block composite glyph memory amplification, release `instMu` around `instanceFont` and deduplicate variation axis tags (last wins) in `internal/fonts/font_instance.go`, and close WOFF1 `zlib.Reader` per table instead of deferring inside the loop.
- Store SVG raster memo entries under the original `origData` key before rewrites, handle namespaced `<svg:text>` / `<svg:tspan>` in strip and outline passes, and step over skipped `<text>` elements in `outlineSVGText` without popping the parent style stack.
- Preserve literal `+` in RFC 2397 `data:` URLs, fix `base64PaddingBytes` on unpadded input, handle uppercase `DATA:` / `INLINE:` schemes, and trim whitespace in `baseIsNetwork`.

### Dead code and file-size ledger

- Remove unused `grid` slice in `composeTextTiles`, dead `defaultNoReconstruct` map, duplicate free `applyAttributes`, six unread `internal/settings` fields plus unused `HttpErrorCode` helpers, and unused `internal/line.SeverityOf`.
- Update `scripts/file-size-allowlist.txt` for the shrunk line counts of `internal/html/html.go` (2090 -> 2022) and `internal/html/tree.go` (2180 -> 2123).

---

## Impact

| Area | Impact |
|------|--------|
| **Performance** | Eliminates quadratic paths in collapsed-border tables, inline token splits, float tails, `:focus-within`, `StickyView`, and HTML active formatting; fixes broken SVG raster memo hits and double HTML input scans. |
| **Memory** | Stops `*pdf.Registry` pinning in `measureStyleTable`, caps composite glyph output points at 65,536, caps CSS selector/declaration totals, closes WOFF1 zlib readers per table, and releases WASM `Display.Boxes`. |
| **Behavior / correctness** | Fixes relayout cache staleness/collisions, `SnapDisplayToDevicePixels` double-release, cascade layer ordering, `<option>:disabled`, `data:` `+` decoding, multi-`var()` fallbacks, quoted `]` selectors, inline CSS comments, and depth-capped HTML raw-text handling. |
| **API / CLI** | No public API changes. |
| **Dependencies** | None. |
| **Binary size / build time** | Neutral; ~120 lines of dead code removed. |

---

## Breaking changes / migration

| Item | Migration |
|------|-----------|
| Non-base64 `data:` URLs now preserve literal `+` instead of converting it to a space | Matches RFC 2397; use `%20` for spaces in `data:` URLs. |
| Negative `font-size` and mismatched `Override.ElementID` on textless boxes now return errors instead of silently succeeding | Fix invalid override calls. |

---

## Test plan

- [x] `make test`
- [x] `make lint` (host + `GOOS=js GOARCH=wasm` + `size-check`)
- [x] `make golden`
- [x] `make claim-scan`
- [x] Independent 2-agent cross-validation of all 42 fixes (21 + 21, all PASS)

### Commands

```sh
make test
make lint
make golden
make claim-scan
```

---

## Screenshots / sample output

```
no visual surface changed; drawing-list tests (make golden) pass
```

---

## Related issues

- Relates to #70

---

## PR metadata checklist (author)

- [x] Self-assigned (`--assignee @me`)
- [x] Labels applied (`bug`, `enhancement`)
- [x] Related issues filled (`Relates to #70`)
- [x] Filled body committed under `plans/PR/pr-ponytail-review-followups.md`

---

## Follow-ups (out of scope)

- None.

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
| `.go` | 73 | 2565 | 1026 |
| `.txt` | 1 | 2 | 2 |
| **Total** | **74** | **2567** | **1028** |
