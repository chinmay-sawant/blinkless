## Summary

- Implement all 89 CSS properties that the catalog listed as unsupported (scroll and scrollbars, SVG fill and stroke draft extensions, speech and aural, rhythm and line grid, draft sizing values, MathML layout), so the catalog now reports 0 unsupported rows.
- Paint gradient, color and `url()` image fills on HTML text and SVG text, including `fill-break`/`stroke-break`, so hosts such as ownframe can draw them from the display list.

---

## Motivation / context

- Plans: `plans/v0.1.14/` (six phase-wise checklists, one per property group).
- The v0.1.14 plan was to turn every `unsupported` row in `testdata/css/catalog/properties.json` into `implemented`. Several draft properties only parse or cascade; the fill and stroke family needed pixels to be useful, which required a new text-fill path in the display list.
- Issues: see **Related issues**

---

## Changes

### Catalog and plans

- Add the v0.1.14 phase-wise checklists for the 89 properties and flip every catalog row to `implemented` (`testdata/css/catalog/properties.json`).

### Layout (`layout/`, `internal/layout/`, `internal/css/`)

- Implement CSS groups 01-06 (36 properties in groups 02 and 04-06, then groups 01 and 03), and expand the `block-step` shorthand into its four longhands.
- Paint `fill-image`, `fill-color`, `stroke-image`, `stroke-color` and the `fill-break`/`stroke-break` values on HTML text. `DisplayOp.TextFillImage`, `DisplayOp.TextStrokeFillImage` and `DisplayOp.TextStrokeAlpha` are new public accessors; a host that never calls them paints the flat color as before.
- Size, place and tile `url()` images and gradients on text with `fill-size`, `fill-position`, `fill-repeat` and `fill-origin` (and the `stroke-` twins) through the new shared `internal/tilelayout`.
- Accept modern color syntax (`rgb(0 255 0 / 50%)`, `hsl(...)`, `none`) and honor color alpha on text and SVG paints.
- Resolve fill groups once per block so `fill-break` sees lines split by `<br>`.

### SVG (`internal/svg/`)

- Paint `stroke-align`, `stroke-dash-justify`, `stroke-dashadjust`, `stroke-dash-corner` and the `fill-`/`stroke-` `origin`, `position`, `repeat` and `size` longhands by rewriting shape geometry before canvas parses the SVG.
- Paint `fill-break` and `stroke-break` on multi-line SVG `<text>`.
- Fix a gradient paint on SVG `<text>` painting black, and draw `stroke-dasharray` and `stroke-dashoffset` in user units.

### Docs

- `CHANGELOG.md` (Unreleased), `documentation/deferred.md` and the catalog `limitations` text describe which cases paint.

---

## Impact

| Area | Impact |
|------|--------|
| **Performance** | Fill groups resolve once per block; a page with no gradient or image text fill skips the scan. |
| **Memory** | Tiled text fills compose one PNG per run, capped at 16384 tiles (SVG keeps its 400-tile cap). |
| **Behavior / correctness** | Dashed SVG strokes with a width other than 1 now match the spec. Gradient SVG text no longer paints black. Space-separated `rgb()`/`hsl()` colors now parse. |
| **API / CLI** | Adds `DisplayOp.TextFillImage`, `TextStrokeFillImage`, `TextStrokeAlpha` and `TextColorWins`. No removals. |
| **Dependencies** | None. |
| **Binary size / build time** | Small increase from the new layout and SVG files. |

---

## Breaking changes / migration

| Item | Migration |
|------|-----------|
| None | - |

---

## Test plan

- [ ] CI `test`
- [ ] CI `race`
- [ ] CI `lint`
- [ ] CI `checks` (catalog and matrix sync)
- [ ] CI `wasm`
- [ ] CI `fuzz`
- [ ] CI `security`

### Commands

```sh
make test
make catalog-check
make matrix-check
```

---

## Screenshots / sample output

Painted results are exercised through the ownframe `blinkless-all` example tabs (see the paired ownframe PR); the Go tests in this PR assert on display-list ops and SVG output.

---

## Related issues

- None (planned work from `plans/v0.1.14/`)

---

## PR metadata checklist (author)

- [x] Self-assigned (`--assignee @me`)
- [x] Labels applied (`enhancement`)
- [x] Related issues filled
- [x] Filled body committed under `plans/PR/pr-v0114-unsupported-css.md`

---

## Follow-ups (out of scope)

- Tag a blinkless release once ownframe has run on the master pseudo-version.
- Only the first layer of a `fill-image` list paints.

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
| `.go` | 55 | 10304 | 44 |
| `.json` | 1 | 3380 | 541 |
| `.md` | 11 | 1811 | 95 |
| **Total** | **67** | **15495** | **680** |
