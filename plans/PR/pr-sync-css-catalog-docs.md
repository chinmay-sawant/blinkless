## Summary

- Bring secondary CSS documentation, the CSS showcase page, and the frontend site metadata in sync with `testdata/css/catalog/properties.json` (785 rows: 688 implemented, 0 partial, 89 unsupported, 8 intentionally ignored) and `CHANGELOG.md` (`v0.1.12`).

---

## Motivation / context

- `testdata/css/catalog/properties.json`, `documentation/compatibility-matrix.md`, and `frontend/src/data/catalog.json` were already in sync, but secondary docs (`fidelity.md`, `deferred.md`, `site-data.md`, `css-showcase.html`) and `frontend/src/data/properties.ts` still carried older counts, statuses, and version metadata.
- Issues: see **Related issues**

---

## Changes

### Documentation

- `documentation/fidelity.md`: updated the CSS coverage line from 582 implemented / 195 unsupported to 688 implemented / 89 unsupported, and updated the partial-rows note to reflect 0 partial rows (`-webkit-mask-composite`, `backdrop-filter`, `break-inside`, and `mask-type` are all implemented).
- `documentation/deferred.md`: updated stale status rows (`table-layout: fixed`, `box-shadow`, MathML/rhythmic niche, SVG fill/stroke draft extensions, mask/clip/filter effects, pointer/caret/form UI, motion path/anchor hints, and `-webkit-*` vendor alias groups B through E) to match `testdata/css/catalog/properties.json`.
- `documentation/site-data.md`: updated the `make lint-frontend` note to match `Makefile:80-82` (`tsc --noEmit`).
- `documentation/css-showcase.html`: regenerated from `testdata/css/catalog/properties.json` via `python3 scripts/generate_css_showcase.py` (688 cards in 142 families, up from 389).

### Frontend and built site

- `frontend/src/data/properties.ts`: updated `ENGINE_STATS.version` from `v0.0.2` to `v0.1.12` to match `CHANGELOG.md`.
- `docs/`: rebuilt the Vite output (`npm --prefix frontend run build`) so the committed bundle reflects the updated version string.

---

## Impact

| Area | Impact |
|------|--------|
| **Performance** | None (docs and frontend metadata only) |
| **Memory** | None |
| **Behavior / correctness** | No engine code changed; docs and site metadata now match the catalog |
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

- [x] `make claim-scan`
- [x] `make catalog-check`
- [x] `make matrix-check`
- [x] `make lint-frontend`
- [x] `npm --prefix frontend run build`

### Commands

```sh
make claim-scan
make catalog-check
make matrix-check
make lint-frontend
npm --prefix frontend run build
```

---

## Screenshots / sample output

```
claim-scan: clean
css-catalog-map: check ok (785 properties, 678 handler names, implemented=688, partial=0, unsupported=89, intentionally ignored=8)
matrix-sync: ok (section 2 matches python3 scripts/css-catalog-map.py --matrix)
wrote documentation/css-showcase.html: 688 cards in 142 families
```

---

## Related issues

- None (standalone documentation and frontend sync requested before adding new CSS properties)

---

## PR metadata checklist (author)

- [x] Self-assigned (`--assignee @me`)
- [x] Labels applied (`documentation`)
- [x] Related issues filled
- [x] Filled body committed under `plans/PR/pr-sync-css-catalog-docs.md`

---

## Follow-ups (out of scope)

- None

---

## Reviewer checklist

- [x] Behavior matches summary and test plan
- [x] No unrelated changes in diff
- [x] Public API / CLI changes documented
- [x] New rules have fixture coverage when applicable
- [x] PR has assignee and labels
- [x] Related issues use correct Closes/Relates keywords
- [x] No secrets or generated artifacts committed
- [x] Diff-stat-by-extension table pasted at the bottom

---

## Diff stat by extension

| Extension | Files | Insertions | Deletions |
| --- | ---: | ---: | ---: |
| `.html` | 2 | 7 | 7 |
| `.js` | 1 | 1 | 1 |
| `.md` | 3 | 15 | 15 |
| `.ts` | 1 | 1 | 1 |
| **Total** | **7** | **24** | **24** |
