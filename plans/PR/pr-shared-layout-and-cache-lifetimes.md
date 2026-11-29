# PR: Share layout work and release old page sources

## Summary

Reuse resolved CSS styles, rule matches, and parsed inline style sheets across layouts that use the same inputs. Copy page text before storing it in long-lived cache keys, so those caches do not keep old page source strings alive.

## Motivation / context

Repeated layouts were resolving styles and parsing identical inline style text again. Some long-lived caches also kept strings that pointed into an old page's source. The source and cache behavior are described in `internal/layout/style_shared.go:8-16`, `internal/convert/prepare/parse_cache.go:9-18`, and `internal/layout/detach.go:5-13`.

No related issue is linked to these commits.

## Changes

### Reuse resolved styles and rule matches

`sharedStyleSet` keeps immutable resolved style records and memo entries for matching inputs, with limits on retained records and environments (`internal/layout/style_shared.go:8-21`, `39-46`, `99-116`, `119-168`).

### Reuse parsed inline style sheets

Identical inline style text reuses one parsed sheet. The cache is bounded by 64 entries and 16 MiB of source text (`internal/convert/prepare/parse_cache.go:9-21`, `30-69`).

### Release old page sources from long-lived caches

`detach` copies page-derived strings before caches retain them (`internal/layout/detach.go:5-13`). The new retention test lays out 200 distinct pages and checks that heap growth stays below 4 MiB (`layout/retention_test.go:40-82`).

The file-size ledger now records the additional line in `internal/layout/style_value_accept.go` (`scripts/file-size-allowlist.txt:15`).

## Impact

| Area | Impact |
|------|--------|
| Performance | Repeated layouts can reuse style resolution, rule matches, and parsed inline sheets. This PR makes no benchmark speed claim. |
| Memory | Long-lived caches copy strings that would otherwise retain an entire page source. The retention test measured 1.33 MiB of heap growth over 200 distinct pages. |
| Behavior / correctness | Cached results use the same stylesheet and style-resolution inputs as a fresh layout. Existing and new tests pass. |
| API / CLI | No public API or CLI changes. |
| Dependencies | No dependency changes. |
| Binary size / build time | No measurements taken. |

## Breaking changes / migration

| Item | Migration |
|------|-----------|
| None | - |

## Test plan

- [x] `make test`
- [x] `make test-race`
- [x] `make lint`
- [x] `make build`
- [x] `make golden`
- [x] `make claim-scan`
- [x] `make catalog-check`
- [x] `make matrix-check`
- [x] `go test -p 1 ./layout -run '^TestLongLivedCachesDoNotPinOldPages$' -count=1 -v`

## Screenshots / sample output

No visual surface changed. The retention test reported 1.33 MiB of heap growth over 200 distinct pages.

## Related issues

- No related issue is linked to these commits.

## PR metadata checklist (author)

- [x] Self-assigned (`--assignee @me`)
- [x] Labels applied
- [x] Related issues checked; no issue is linked to these commits
- [x] Filled body committed under `plans/PR/`

## Follow-ups (out of scope)

- None.

## Reviewer checklist

- [ ] Behavior matches summary and test plan
- [ ] No unrelated changes in diff
- [ ] Public API / CLI changes documented
- [ ] New rules have fixture coverage when applicable

## Diff stat by extension

| Extension | Files | Insertions | Deletions |
| --- | ---: | ---: | ---: |
| `.go` | 13 | 693 | 4 |
| `.md` | 1 | 91 | 0 |
| `.txt` | 1 | 1 | 1 |
| **Total** | **15** | **785** | **5** |
