## Summary

- `left: unset`, `initial` and `revert`, and the same on the other offsets, counted as `left: 0`. They now mean `auto`, the initial value.

---

## Motivation / context

Style sheets use `left: unset` in a media query to give up an offset set elsewhere. The box then stuck to the edge of its containing block, and `right` had no effect.

The cause: `setInsetSide` (`internal/layout/style_position_pct.go:33` on master) hands the keyword to `marginLenAuto`, which reads any unknown word as 0.

Example:

```
<div style="position: relative; padding: 40px">
  <div style="position: absolute; left: 20px; left: unset">at 40px, was at 0</div>
</div>
```

---

## Changes

### Fix

- `internal/layout/style_position_pct.go`: the four keywords set the offset to `auto`.

### Tests

- `internal/layout/unset_offsets_test.go`: each keyword, a vertical offset, the opposite side taking over, and the `inset` shorthand.

The new tests fail on `master` and pass with the fix.

---

## Impact

| Area | Impact |
|------|--------|
| **Performance** | Not benchmarked. One keyword comparison for each offset that is parsed. |
| **Memory** | None |
| **Behavior / correctness** | Offsets with one of these keywords behave as if they were not set. `inherit` is unchanged: it still reads as 0. |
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

- [x] `make test`
- [x] `make lint`
- [x] `make build`
- [x] `make golden`
- [x] `make catalog-check`, `make matrix-check`
- [ ] `make claim-scan` (not needed, no documentation claim changed)
- [ ] `make test-race` (left to CI)

### Commands

```sh
make test
make golden
make lint
```

---

## Screenshots / sample output

The drawing-list tests (`make golden`) pass unchanged.

---

## Related issues

- None

---

## PR metadata checklist (author)

- [ ] Self-assigned (`--assignee @me`)
- [ ] Labels applied (`bug`)
- [x] Related issues filled with real ticket IDs (none exist)
- [x] Filled body committed under `plans/PR/pr-unset-offsets.md`

---

## Follow-ups (out of scope)

- None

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
| `.go` | 2 | 43 | 1 |
| `.md` | 2 | 129 | 0 |
| **Total** | **4** | **172** | **1** |

🤖 Generated with [Claude Code](https://claude.com/claude-code)
