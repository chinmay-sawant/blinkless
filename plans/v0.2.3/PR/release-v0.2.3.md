## Blinkless v0.2.3

A patch release with two layout fixes and cheaper rounded backgrounds.

- **Compare:** https://github.com/chinmay-sawant/blinkless/compare/v0.2.2...v0.2.3

### Fixes
- Blank runs are kept under `white-space: pre` and `pre-wrap`.
- A flex item's percentage `max-width` is resolved once.

### Performance
- Rounded background masks are cached and clipped at the corners only, and `isArabicRune` has a fast path.
- The image digest of a display op is cached.
- `CloneResultForBatch` shares read-only image bytes instead of copying them.

### API additions
- `layout.Options.HostRoundedBackgrounds`: a painter that clips `border-radius` on image ops itself can ask for corner radii instead of pre-masked PNGs. Off by default.
- `DisplayOp.ImageDigest()` returns the digest of an op's image payload.

### Install
```sh
go get github.com/chinmay-sawant/blinkless@v0.2.3
```
