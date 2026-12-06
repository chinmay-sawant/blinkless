## Summary

Parallel SVG tests called `emulatePresentation` without the package lock. Canvas keeps path-processing state in package globals, so those calls could overlap rasterization tests. Production holds the lock while rewriting SVG input (`internal/svg/raster.go:389-417`). This change makes direct test calls use that same lock.

## Motivation / context

- Plans: None
- Issues: None

## Changes

### SVG test synchronization

- Added `emulatePresentationForTest`, which takes `canvasSem` before calling `emulatePresentation` and releases it afterward (`internal/svg/present_test.go:10-16`).
- Updated the parallel presentation and paint-extension tests to use the helper (`internal/svg/present_test.go:19-56`, `internal/svg/paint_ext_emulate_test.go:161-174`).

## Impact

| Area | Impact |
|------|--------|
| **Performance** | No runtime change. |
| **Memory** | No runtime change. |
| **Behavior / correctness** | Test-only synchronization prevents concurrent access to Canvas path globals. |
| **API / CLI** | No change. |
| **Dependencies** | No change. |
| **Binary size / build time** | No runtime change. |

## Breaking changes / migration

| Item | Migration |
|------|-----------|
| None | - |

## Test plan

- [x] Focused SVG tests, repeated under the race detector
- [x] `make test-race RACE_PKGS=./internal/svg`
- [x] `make test-race`

### Commands

```sh
go test -race -count=10 -p=1 -parallel=2 ./internal/svg -run 'TestPaintExtAlignmentLeavesWhatItCannotAlign|TestPaintExtStrokeAlignment'
make test-race RACE_PKGS=./internal/svg
make test-race
```

## Screenshots / sample output

No visual surface changed.

## Related issues

- None

## PR metadata checklist (author)

- [x] Self-assigned
- [x] Labels applied
- [x] Related issues checked; there is no related issue
- [x] Filled body saved under `plans/PR/`

## Follow-ups (out of scope)

- None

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
| `.go` | 2 | 15 | 6 |
| `.md` | 1 | 84 | 0 |
| **Total** | **3** | **99** | **6** |
