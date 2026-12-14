# Release

Blinkless 0.2.0 is the current release on the 0.2 line.
It follows 0.1.15. The PDF writer is not part of this tree.

`VERSION` is not used. There is no image binary and no `internal/cli` package.
The release record is `CHANGELOG.md` plus the GitHub release notes for `v0.2.0`.

## Gates

Run these before calling the tree releasable:

1. `go build ./...`
2. `make test-quick`
3. `make golden`
4. `make lint`
5. `make test-race`, which CI also runs
6. `make claim-scan` after documentation matches the renderer
7. `make catalog-check`
8. `make matrix-check` after documentation matches the catalog
9. `npm --prefix frontend run build` after frontend source or catalog changes

Do not run veraPDF or a PDF byte compare. Those checks measured the writer.

## What ships

- Drawing list from HTML and CSS (`layout.DisplayList`)
- Bitmap fallback on a single image operation when orientation or a clip must re-encode that payload as PNG

## What does not ship

- PDF files, PDF profiles, the `blinkless` command, veraPDF, and the golden PDF corpus
