## Summary

- The text of an `inline-flex` or `inline-grid` box sat above the text next to it. The box is now placed by the baseline of its first item.

---

## Motivation / context

Links and badges with an icon are often `inline-flex`, and the more padding they have the further they moved from their line.

The cause: `baselineSourceChoice` (`internal/layout/inline_baseline_source.go:75` on master) finds a baseline for `inline-block` only. The comment at the top of the file already says that other boxes use their first baseline.

Example:

```
<p>before <span style="display: inline-flex; padding: 4px">inside</span></p>
```

---

## Changes

### Fix

- `internal/layout/inline_baseline_source.go`: both displays use the first baseline. It comes from the first item, or from its bottom edge when it has no text, as for an icon (CSS Flexbox 1, section 8.5).

### Tests

- `internal/layout/inline_flex_baseline_test.go`: seven styles and four contents, beside the same boxes as `inline-block`, and a box that starts with an icon.

The new tests fail on `master` and pass with the fix.

---

## Impact

| Area | Impact |
|------|--------|
| **Performance** | Not benchmarked. The search for the baseline is the one `inline-block` already has. |
| **Memory** | None |
| **Behavior / correctness** | These boxes move down on their line, and lines with them can get less tall. |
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
- [x] Filled body committed under `plans/PR/pr-inline-flex-baseline.md`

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
| `.go` | 2 | 104 | 7 |
| `.md` | 2 | 127 | 0 |
| **Total** | **4** | **231** | **7** |

🤖 Generated with [Claude Code](https://claude.com/claude-code)
