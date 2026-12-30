## Summary

- A float, or a box with `position: absolute` or `fixed`, that has an image anywhere inside was as wide as that image. It is now as wide as all its content.

---

## Motivation / context

A menu with a 20px icon in one of its rows was 20px wide, or as wide as its `min-width`, and its text ran out of it.

The cause: `floatIntrinsicAvail` (`internal/layout/layout_flow.go:1678` on master) returns the width of the largest image as soon as there is one. The rule is there for thumbnails, whose long caption must wrap under the picture.

Example:

```
<div style="position: absolute">
  <img src="icon.png" width="20" height="20">
  <div style="width: 200px">text</div>
</div>
```

---

## Changes

### Fix

- `internal/layout/layout_measure.go`: `captionedImageWidth` gives the width of the image only when the box also has a `figcaption`.
- `internal/layout/layout_flow.go`: it takes the place of the old measure.

### Tests

- `internal/layout/shrink_to_fit_image_test.go`: one image and several, an image in or above a wider block, an image wider than the rest, and captions, for both floats and both kinds of positioned box.

The new tests fail on `master` and pass with the fix.

---

## Impact

| Area | Impact |
|------|--------|
| **Performance** | Not benchmarked. Boxes without a caption are searched for one, where they were searched for images before. |
| **Memory** | None |
| **Behavior / correctness** | Floats and positioned boxes with an image and other content get wider, up to the room there is. A thumbnail whose caption is not a `figcaption` and has no width of its own is now as wide as its caption. |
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
- [x] Filled body committed under `plans/PR/pr-shrink-to-fit-images.md`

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
| `.go` | 3 | 83 | 1 |
| `.md` | 2 | 131 | 0 |
| **Total** | **5** | **214** | **1** |

🤖 Generated with [Claude Code](https://claude.com/claude-code)
