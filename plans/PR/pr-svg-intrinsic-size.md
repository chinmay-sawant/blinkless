## Summary

- An SVG file with `width="32" height="32" viewBox="0 0 512 512"` was laid out at 512 by 512 pixels. It is 32 by 32 now, as an `<img>` and as a background.

---

## Motivation / context

Icon files have a viewBox in the units of the drawing and a much smaller size. Without a size in the page, such an icon covered the text around it. The other way round, a large picture with a small viewBox came out tiny.

The cause: `svgSizeAttrs` lets the viewBox win (`internal/svg/raster.go:565` on master), which is right for how densely to draw, but the same number was used as the size.

Example:

```
<img src="icon.svg">   <!-- width="32" height="32" viewBox="0 0 512 512" -->
```

---

## Changes

### Fix

- `internal/svg/intrinsic.go`: `IntrinsicSize` reads the root `width` and `height`, with units. A percentage gives no size, and the viewBox stands in as before.
- `internal/svg/raster.go`: the raster keeps the density of the viewBox, so an icon that CSS enlarges stays sharp, and gets denser when the size is larger than the viewBox.
- `internal/layout/layout_flow.go`: `decodeImageRef` uses the size.
- `internal/layout/image_pixels.go`: `pixelRect` converts a crop from CSS pixels to raster pixels, for `object-fit`, `object-view-box` and border images. They took the two as equal, which small SVG files already were not.

### Tests

- `internal/layout/svg_intrinsic_size_test.go`: ten combinations of attributes, the density of the raster, a background, and crops with `object-fit` and `object-view-box`.

The new tests fail on `master` and pass with the fix.

---

## Impact

| Area | Impact |
|------|--------|
| **Performance** | Not benchmarked. One more scan of the root tag per SVG file, which is cached per layout. A file whose size is larger than its viewBox gets a larger raster, up to the existing cap. |
| **Memory** | None |
| **Behavior / correctness** | SVG files with a `width` or `height` that differs from their viewBox change size where the page gives none. Inline `<svg>` elements and masks are unchanged. |
| **API / CLI** | None |
| **Dependencies** | None |
| **Binary size / build time** | None |

---

## Breaking changes / migration

| Item | Migration |
|------|-----------|
| SVG files without a size in the page may change size | Set `width` or `height` in the page to keep the old one |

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
- [x] Filled body committed under `plans/PR/pr-svg-intrinsic-size.md`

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
| `.go` | 8 | 282 | 4 |
| `.md` | 2 | 130 | 0 |
| **Total** | **10** | **412** | **4** |

🤖 Generated with [Claude Code](https://claude.com/claude-code)
