## Summary

This release preparation updates the site to report Blinkless v0.1.15, records the current CSS catalog, and documents the SVG test race fix merged in PR #66.

## Motivation / context

- Plans: `plans/v0.1.15/README.md`
- Issues: None

## Changes

### Release records and site

- Promoted the changelog and updated the release instructions to v0.1.15.
- Updated `ENGINE_STATS.version` (`frontend/src/data/properties.ts:8-14`) and rebuilt the site bundle.
- Indexed the release notes and recorded the catalog totals checked by `make catalog-check`.

### SVG test synchronization

- Recorded the Canvas lock fix from PR #66. Production rasterization holds the lock while rewriting SVG input (`internal/svg/raster.go:389-417`); parallel tests now use that lock (`internal/svg/present_test.go:10-16`).

## Impact

| Area | Impact |
|------|--------|
| **Performance** | No engine runtime change. |
| **Memory** | No engine runtime change. |
| **Behavior / correctness** | Frontend version and catalog status are current. SVG test calls now follow the production Canvas lock. |
| **API / CLI** | No change. |
| **Dependencies** | No change. |
| **Binary size / build time** | No engine runtime change. |

## Breaking changes / migration

| Item | Migration |
|------|-----------|
| None | - |

## Test plan

- [x] `go build ./...`
- [x] `make test-quick`
- [x] `make golden`
- [x] `make lint`
- [x] `make test-race`
- [x] `make claim-scan`
- [x] `make catalog-check`
- [x] `make matrix-check`
- [x] `npm --prefix frontend run build`

### Commands

```sh
go build ./...
make test-quick
make golden
make lint
make test-race
make claim-scan
make catalog-check
make matrix-check
npm --prefix frontend run build
```

## Screenshots / sample output

No visual behavior changed. The frontend production build is the output check.

## Related issues

- None

## PR metadata checklist (author)

- [ ] Self-assigned
- [ ] Labels applied
- [x] Related issues checked; there is no related issue
- [x] Filled body saved under `plans/v0.1.15/PR/`

## Follow-ups (out of scope)

- OwnFrame dependency update and release are handled separately by the user.

## Reviewer checklist

- [ ] Behavior matches summary and test plan
- [ ] No unrelated changes in diff
- [ ] Public API / CLI changes documented
- [ ] New rules have fixture coverage when applicable
- [ ] PR has assignee and labels
- [ ] Related issues use correct Closes/Relates keywords
- [ ] No secrets or generated artifacts committed
- [ ] Diff-stat-by-extension table pasted at the bottom

## Diff stat by extension

| Extension | Files | Insertions | Deletions |
| --- | ---: | ---: | ---: |
| `.html` | 1 | 1 | 1 |
| `.js` | 1 | 1 | 1 |
| `.md` | 7 | 164 | 10 |
| `.ts` | 1 | 1 | 1 |
| **Total** | **10** | **167** | **13** |
