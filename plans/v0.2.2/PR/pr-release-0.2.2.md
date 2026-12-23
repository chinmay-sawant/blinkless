## Summary

This release preparation promotes Blinkless to `v0.2.2` after 20 merged feature and fix pull requests (PR #84 through PR #103), backfills the missing `v0.2.1` section in `CHANGELOG.md`, updates user and architecture docs for the new exported APIs and 3-module direct dependency allowlist, and refreshes the frontend catalog (785/785 implemented) and site build for `v0.2.2`.

## Motivation / context

- Plans: `plans/v0.2.2/PR/release-v0.2.2.md`, `plans/README.md`
- Issues: None

## Changes

### Release records and notes

- Promoted `CHANGELOG.md` `## Unreleased` into `## 0.2.2 (2026-12-23)` covering PRs #84 through #103 (reconciling WOFF2 bullets, adding PR #101-#103 and missing PR #100 commits, and documenting exported APIs) and left an empty `## Unreleased` heading on top.
- Backfilled `## 0.2.1 (2026-12-21)` in `CHANGELOG.md` covering PRs #77 through #83.
- Updated `RELEASE.md`, `README.md`, and `plans/README.md` to `v0.2.2`.
- Added GitHub Release notes at `plans/v0.2.2/PR/release-v0.2.2.md`.

### Documentation and site sync

- Updated `documentation/overview.md`, `documentation/getting-started.md`, `documentation/architecture/05-html-parser.md`, and `documentation/architecture/06-css.md` to reflect the 3 direct modules (`go-text/typesetting`, `tdewolff/canvas`, `golang.org/x/text`).
- Updated `documentation/library-api.md` and `documentation/architecture/02-library-api.md` with the exported APIs added in `v0.2.1` and `v0.2.2` (`css.DecodeWOFF2`, `layout.Options.{SkipBoxes,PaginationVisitor,HostFilters,InsideBorders,KeepProjection}`, `layout.Upright*`, `Display.ExpandUprightText`, `DisplayOp` helpers, and `PrintBox` fields).
- Updated `documentation/fidelity.md` and `documentation/deferred.md` to reflect the 785/785 implemented CSS catalog (0 partial, 0 unsupported, 0 intentionally ignored).
- Updated `frontend/src/data/properties.ts` (`v0.2.2`, 3 direct dependencies) and `frontend/src/components/ProductLanding.tsx`, re-exported `frontend/src/data/catalog.json` via `go run ./scripts/export-frontend-data`, and rebuilt `docs/` via `npm --prefix frontend run build`.

## Impact

| Area | Impact |
|------|--------|
| **Performance** | No engine runtime change. |
| **Memory** | No engine runtime change. |
| **Behavior / correctness** | Release records, docs, and site match `master` at PR #103. |
| **API / CLI** | No code change; docs now cover all exported `v0.2.1` and `v0.2.2` APIs. |
| **Dependencies** | No change (docs updated to reflect `golang.org/x/text` added in PR #100). |
| **Binary size / build time** | No engine build change; rebuilt frontend assets under `docs/`. |

## Breaking changes / migration

| Item | Migration |
|------|-----------|
| None in this release-prep PR | Full `v0.2.2` migration table is in `CHANGELOG.md` and `plans/v0.2.2/PR/release-v0.2.2.md`. |

## Test plan

- [x] `CGO_ENABLED=0 go build ./...`
- [x] `make test-quick`
- [x] `make golden`
- [x] `make lint`
- [x] `make test-race`
- [x] `make claim-scan`
- [x] `make matrix-check`
- [x] `npm --prefix frontend run build`

### Commands

```sh
CGO_ENABLED=0 go build ./...
make test-quick
make golden
make lint
make test-race
make claim-scan
make matrix-check
npm --prefix frontend run build
```

## Screenshots / sample output

No engine layout behavior changed in this PR. `npm --prefix frontend run build` succeeded (`tsc && vite build`, `docs/index.html`, `docs/assets/index-D5g5rjbf.css`, `docs/assets/index-CGYpg-q-.js`).

## Related issues

- None

## PR metadata checklist (author)

- [x] Self-assigned (`--assignee @me`)
- [x] Labels applied (`documentation`, `enhancement`)
- [x] Related issues checked (none)
- [x] Filled body committed under `plans/v0.2.2/PR/pr-release-0.2.2.md`

## Follow-ups (out of scope)

- Tag `v0.2.2` after merge and publish release notes on GitHub.
- Downstream version bumps for `skialess` and `gowkhtmltopdf` follow separately.

## Reviewer checklist

- [ ] Behavior matches summary and test plan
- [ ] No unrelated changes in diff
- [ ] Public API / CLI changes documented
- [ ] New rules have fixture coverage when applicable
- [ ] PR has assignee and labels
- [ ] Related issues use correct Closes/Relates keywords
- [ ] No secrets or generated artifacts committed
- [x] Diff-stat-by-extension table pasted at the bottom

## Diff stat by extension

| Extension | Files | Insertions | Deletions |
| --- | ---: | ---: | ---: |
| `.html` | 1 | 1 | 1 |
| `.js` | 1 | 13 | 13 |
| `.json` | 1 | 49 | 1 |
| `.md` | 14 | 290 | 299 |
| `.ts` | 1 | 4 | 4 |
| `.tsx` | 1 | 2 | 2 |
| **Total** | **19** | **359** | **320** |
