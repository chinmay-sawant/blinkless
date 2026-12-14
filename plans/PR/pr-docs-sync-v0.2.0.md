## Summary

Syncs Blinkless documentation, changelog, release notes pointer, and site version pin with the `v0.2.0` release and current `master` source. Removes stale `v0.1.15` / `v0.1.6` references and documents the `v0.2.0` public APIs and breaking changes against real code.

---

## Motivation / context

- Release audited: `v0.2.0` (`7ce09d7`, PRs #69, #70, #71, #72, #73, #75, #76)
- Issues: see **Related issues**

---

## Changes

### Release and version sync
- `README.md`, `RELEASE.md`, `documentation/overview.md`, `plans/README.md`: updated current release references from `v0.1.15` / `v0.1.6` to `v0.2.0` (Go `1.26.12`) with accurate capability summaries.
- `CHANGELOG.md`: promoted `## 0.2.0 (2026-12-14)` with breaking changes, added APIs, hardening/allocation fixes, and Go `1.26.12` dependency updates; moved post-`v0.1.15` PR #69/#73/#76 entries out of `Unreleased` and `0.1.15` into `0.2.0`.
- `frontend/src/data/properties.ts` and `docs/`: updated `ENGINE_STATS.version` to `v0.2.0` and rebuilt the static site via `npm --prefix frontend run build`.

### Public API and architecture docs
- `documentation/library-api.md` and `documentation/architecture/02-library-api.md`: documented `html.Document.Title()` / `Lang()`, `html.ParseWithLimit`, `css.Options` (`BaseURL`, `Fetch`, `FontPaths`, `RestrictNetwork`, `ViewportWidthPt`, `ViewportHeightPt`, `PageBoxViewport`), `css.Document.PageRules()` (`PageStyle`, `PageRule`, `PageMarginBoxes`), `layout.Options` (`Zoom`, `NoBackground`, `NormalLineHeightRatio`, `IncludePagination`), `Display.Pagination` (`PaginationMeta`, `PrintBox`), `Display.AnchorVisible` (`AnchorVisiblePair`), `Box.Margin` / `Box.Padding`, `layout.RelayoutElementsWithOverrides` / `ErrPartialRelayout`, `DisplayOp.SetTextFillTint` / `TextFillTint`, `DisplayOp.ZIndex int32`, `DisplayWordSpacing`, and `BgFixedInfo`. Replaced stale `5872 bytes` `ResolvedStyle` reference.

### Security and loader docs
- `documentation/architecture/04-load.md` and `documentation/THREAT-MODEL.md`: removed stale stdlib cookie-jar descriptions (`internal/load` carries no cookie jar as of `v0.2.0`), documented blocking `file:` subresources from `http://` and `https://` document bases (`internal/load/load.go:1617-1619`), and noted `css.Options.RestrictNetwork` and the 32 MiB `css.Apply` fetch body cap.

---

## Impact

| Area | Impact |
|------|--------|
| **Performance** | None (documentation and site version string only) |
| **Memory** | None |
| **Behavior / correctness** | None |
| **API / CLI** | Documents existing `v0.2.0` public APIs and breaking changes |
| **Dependencies** | None |
| **Binary size / build time** | None |

---

## Breaking changes / migration

| Item | Migration |
|------|-----------|
| None in this PR (documents `v0.2.0` breaking changes) | See `CHANGELOG.md` under `0.2.0` |

---

## Test plan

- [x] `npm --prefix frontend run build`
- [x] `make lint-frontend`
- [x] `make claim-scan`
- [x] `make matrix-check`
- [x] `make size-check`
- [x] `make test-quick`

### Commands

```sh
npm --prefix frontend run build
make lint-frontend
make claim-scan
make matrix-check
make size-check
make test-quick
```

---

## Screenshots / sample output

```
no visual surface changed (site version badge updated from v0.1.15 to v0.2.0)
```

---

## Related issues

- Relates to #68

---

## PR metadata checklist (author)

- [x] Self-assigned (`--assignee @me`)
- [x] Labels applied (`documentation`)
- [x] Related issues filled with real ticket IDs
- [x] Filled body committed under `plans/PR/pr-docs-sync-v0.2.0.md`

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
| `.html` | 1 | 1 | 1 |
| `.js` | 1 | 1 | 1 |
| `.md` | 9 | 199 | 86 |
| `.ts` | 1 | 1 | 1 |
| **Total** | **12** | **202** | **89** |
