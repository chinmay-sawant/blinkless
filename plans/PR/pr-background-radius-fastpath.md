## Summary

- Eliminates a ~14x performance regression in `maskBackgroundRadii` on rounded gradients and background images (and adds an ASCII fast path in `isArabicRune`), cutting 2-sheet `complex-css` conversion in `gowkhtmltopdf` from 486 ms to 95 ms (5.1x faster) and 100-sheet conversion from 4.56 s to 1.20 s (3.8x faster) with zero changed pixels.
- Preserves byte-for-byte pixel equivalence across PDF, raster image, and GPU outputs.

## Motivation / context

- Plans: None
- Issues: None

## Changes

### Rounded background masking fast path

- `internal/layout/background_radius.go`: moves `clipPathMaskCache` lookup before upscaling (keyed on original `op.Image` bytes and target `dstW`/`dstH`), drops the redundant intermediate PNG encode/decode between `upscaleForMask` and `maskImageWithClipPath`, masks the upscaled `*image.NRGBA` in place with `maskNRGBAWithRoundedInset`, and encodes once with the existing pooled `fastPNGEncoder` (`png.BestSpeed`, lossless).
- `internal/layout/clip_path.go`: adds `resolveRoundedInset` and `maskNRGBAWithRoundedInset`, hoisting corner geometry and overlap scaling out of the pixel loop and skipping the flat interior outside the 4 corner bounding rectangles (with a 1-pixel safety margin around the skip range).
- `internal/layout/image_effect_cache.go`: adds `dstW`/`dstH` to `clipPathMaskCacheKey` and `makeClipPathMaskCacheKeyScaled`.
- `internal/layout/background_radius_test.go`: adds `TestMaskNRGBAWithRoundedInsetMatchesGenericShape` asserting exact byte-for-byte pixel equivalence against `maskNRGBAWithShape` across asymmetric radii, overlapping radii, offset tiles, and non-zero rounded insets.

### Inline Arabic check fast path

- `internal/layout/text_joined_form.go`: adds `if r < 0x0600 { return false }` in `isArabicRune` (`unicode.Arabic.R16[0].Lo == 0x0600`) to avoid `unicode.Is` binary searches on ASCII/Latin text runs.

## Impact

| Area | Impact |
|------|--------|
| **Performance** | `complex-css` in `gowkhtmltopdf`: 2 sheets 486 ms -> 95 ms (5.1x faster), 10 sheets 1.13 s -> 212 ms (5.3x faster), 100 sheets 4.56 s -> 1.20 s (3.8x faster). 500-page report CLI: 340 ms -> 315 ms. |
| **Memory** | Removes redundant 4x intermediate PNG encode/decode buffers and avoids upscaling on cache hits. |
| **Behavior / correctness** | Pixel-identical output verified (0 changed pixels across 7.47M pixels in PDF 150 DPI renders and `gowkhtmltoimage` PNG, plus byte-for-byte unit test). |
| **API / CLI** | No exported API changes. |
| **Dependencies** | None. |
| **Binary size / build time** | Negligible. |

## Breaking changes / migration

| Item | Migration |
|------|-----------|
| None | - |

## Test plan

- [x] `CGO_ENABLED=0 go build ./...`
- [x] `make test`
- [x] `make golden`
- [x] `go test -race -count=1 ./internal/layout -run 'TestBackgroundImageFollowsBorderRadius|TestMaskNRGBAWithRoundedInset|TestClipPath'`
- [x] `make lint` (`golangci-lint` host + wasm + `size-check`)
- [x] `make claim-scan`
- [x] `make matrix-check`
- [x] `GOOS=js GOARCH=wasm go build ./bindings/wasm`
- [x] `make mod-verify`

### Commands

```sh
CGO_ENABLED=0 go build ./...
make test
make golden
make lint
make claim-scan
make matrix-check
GOOS=js GOARCH=wasm go build ./bindings/wasm
make mod-verify
```

## Screenshots / sample output

Before/after pixel diff on 2-sheet `complex-css.html.tmpl` in `gowkhtmltopdf`:
- PDF page 1 (150 DPI, 1754x1240): 0 changed pixels, max channel diff 0
- PDF page 2 (150 DPI, 1754x1240): 0 changed pixels, max channel diff 0
- `gowkhtmltoimage` PNG (762x4096): 0 changed pixels, max channel diff 0
- `gowkhtmltopdf` `make golden` (63 fixtures): PASS in 18.460s (`complex-css.html` 12.54s -> 2.98s)

## Related issues

- None

## PR metadata checklist (author)

- [x] Self-assigned (`--assignee @me`)
- [x] Labels applied (`enhancement`)
- [x] Related issues checked (none)
- [x] Filled body committed under `plans/PR/pr-background-radius-fastpath.md`

## Follow-ups (out of scope)

- Pin the merged commit or next release tag in downstream `skialess` and `gowkhtmltopdf` when ready.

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
| `.go` | 5 | 396 | 21 |
| `.md` | 1 | 102 | 0 |
| **Total** | **6** | **498** | **21** |
