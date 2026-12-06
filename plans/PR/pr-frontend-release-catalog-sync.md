## Summary

Update the website and README to show Blinkless `v0.1.14`. Regenerate the frontend CSS catalog from the engine catalog so the website lists all 777 implemented properties.

---

## Motivation / context

- `README.md:13` and `frontend/src/data/properties.ts:9` held old release numbers.
- `frontend/src/data/catalog.json` had 688 rows dated `2026-11-02`; the engine catalog has 777 implemented rows and no partial or unsupported rows (`testdata/css/catalog/properties.json`). The website counts and lists the rows in this JSON (`frontend/src/components/Documentation.tsx:15-18`, `295-297`).

## Changes

### Release display

- Set the frontend release display to `v0.1.14`.
- Update the README's current release line from `v0.1.6` to `v0.1.14`.

### CSS catalog

- Regenerate `frontend/src/data/catalog.json` with `go run ./scripts/export-frontend-data`. The exporter keeps implemented and partial rows and carries the source catalog date (`scripts/export-frontend-data/main.go:306-340`).
- Rebuild the checked-in Pages output so it serves the updated release and catalog.

## Impact

| Area | Impact |
|------|--------|
| **Performance** | None |
| **Memory** | None |
| **Behavior / correctness** | The website shows `v0.1.14` and 777 implemented CSS properties. |
| **API / CLI** | None |
| **Dependencies** | None |
| **Binary size / build time** | None |

## Breaking changes / migration

| Item | Migration |
|------|-----------|
| None | - |

## Test plan

- [x] `npm --prefix frontend run build`
- [x] `make catalog-check`
- [x] `make claim-scan`
- [x] Compare the generated catalog to the engine catalog and check that the published bundle contains every catalog name and `v0.1.14`.

### Commands

```sh
go run ./scripts/export-frontend-data
npm --prefix frontend run build
make catalog-check
make claim-scan
```

## Screenshots / sample output

The generated site catalog contains 777 implemented rows and zero partial rows. No screenshot was captured.

## Related issues

- None. This change follows the release and catalog update request.

## PR metadata checklist (author)

- [x] Self-assigned (`--assignee @me`)
- [x] Labels applied (`documentation`)
- [x] Related issues filled
- [x] Filled body committed under `plans/PR/pr-frontend-release-catalog-sync.md`

## Follow-ups (out of scope)

- None.

## Reviewer checklist

- [x] Behavior matches summary and test plan
- [x] No unrelated changes in diff
- [x] Public API / CLI changes documented
- [x] New rules have fixture coverage when applicable

## Diff stat by extension

| Extension | Files | Insertions | Deletions |
| --- | ---: | ---: | ---: |
| `.html` | 1 | 1 | 1 |
| `.js` | 2 | 205 | 205 |
| `.json` | 1 | 535 | 1 |
| `.md` | 2 | 93 | 1 |
| `.ts` | 1 | 1 | 1 |
| **Total** | **7** | **835** | **209** |
