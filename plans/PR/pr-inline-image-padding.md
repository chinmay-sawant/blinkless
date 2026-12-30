## Summary

- An `<img>` with `padding: 28px 0 14px` was drawn 42 pixels taller than its height. The padding stays empty now.

---

## Motivation / context

Logos and thumbnails often have padding, and came out stretched. An image with `display: block` was right already.

The cause: `applyInlineImageBorders` takes the padding off only when a border is visible (`internal/layout/inline_image.go:8` on master).

Example:

```
<img src="logo.png" width="272" height="92" style="padding: 28px 0 14px">
```

---

## Changes

### Fix

- `internal/layout/inline_image.go`: the bitmap is inset by the padding and border whether or not the border is visible. This also covers a transparent border and inline `<svg>` elements. Thumbnails in a figure keep their own frame.

### Tests

- `internal/layout/inline_image_padding_test.go`: sizes from attributes, from the style and from the file, with a visible, a transparent and no border, and a block for comparison.

The new tests fail on `master` and pass with the fix.

---

## Impact

| Area | Impact |
|------|--------|
| **Performance** | Not benchmarked. Four additions per inline image. |
| **Memory** | None |
| **Behavior / correctness** | Only inline images with padding or a transparent border change. The box itself had the right size, so nothing around them moves. |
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
- [x] Filled body committed under `plans/PR/pr-inline-image-padding.md`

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
| `.go` | 2 | 53 | 2 |
| `.md` | 2 | 127 | 0 |
| **Total** | **4** | **180** | **2** |

🤖 Generated with [Claude Code](https://claude.com/claude-code)
