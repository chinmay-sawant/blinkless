## Summary

- WOFF2 fonts now load from local files and `data:` URLs.
- Vertical text wraps into columns instead of running as one line.
- Footer cells are marked so a paginating backend can repeat `<tfoot>` on each page.

---

## Motivation / context

- WOFF2 and `data:` sources were refused (hardening in `1a7cf04`), and the log went to `io.Discard`, so a document silently got another font.
- `writing-mode: vertical-rl` rotated a line but never broke it at the box height.
- Page splitting happens in the backend, which had no way to tell footer cells apart.
- Plans: none
- Issues: see **Related issues**

---

## Changes

### Fonts

- `internal/fonts/woff2_glyf.go` reverses the glyf/loca and hmtx transforms that real WOFF2 files use.
- `internal/convert/prepare/styles.go` accepts WOFF2 from local files and `data:` only, with a 128 MiB per-document cap on decoded `@font-face` bytes.
- New `css.Options.Log` receives stylesheet and font warnings. New `load.DecodeDataURL`.

### Vertical writing

- `internal/layout/inline_vertical_flow.go` runs words through the line breaker with the box height as the line width. Each line becomes a column, and shrink-to-fit boxes widen.

### Tables

- `PrintBox.IsTfoot` marks cells of the footer group. Layout still places the footer once.

---

## Impact

| Area | Impact |
|------|--------|
| **Performance** | Not measured |
| **Memory** | Decoded font bytes are capped at 128 MiB per document |
| **Behavior / correctness** | Vertical text now wraps. WOFF2 fonts that fell back before are now used |
| **API / CLI** | Adds `css.Options.Log`, `load.DecodeDataURL`, `PrintBox.IsTfoot` |
| **Dependencies** | None new |
| **Binary size / build time** | Not measured |

---

## Breaking changes / migration

| Item | Migration |
|------|-----------|
| **Security:** this loosens part of `1a7cf04`. Untrusted HTML can now make the engine decode WOFF2 from a `data:` URL. Network WOFF2 and `data:` TTF/OTF/WOFF1 stay refused | Review `documentation/THREAT-MODEL.md` |

---

## Test plan

- [x] `go build ./...`
- [x] `make test-quick`
- [x] `make golden`
- [x] `make lint`
- [ ] `make test-race` (left to CI)
- [x] `make claim-scan`
- [x] `make matrix-check`
- [ ] `make catalog-check` (fails locally only because the sibling `ownframe` checkout is out of date; CI has no sibling)

WOFF2 fuzz targets ran 40 seconds each with no crashes.

---

## Screenshots / sample output

```
no existing fixture's drawing operations changed
```

---

## Related issues

- None filed

---

## PR metadata checklist (author)

- [x] Self-assigned (`--assignee @me`)
- [x] Labels applied
- [x] Related issues: none filed
- [x] Filled body committed under `plans/PR/pr-<slug>.md` when process-gated

---

## Follow-ups (out of scope)

- CFF/OTTO and font collections inside WOFF2.
- Vertical writing: block children still stack downward, mixed content keeps the old one-line layout, and `sideways-*` is rejected.

---

## Reviewer checklist

- [ ] Behavior matches summary and test plan
- [ ] No unrelated changes in diff
- [ ] No secrets or generated artifacts committed
- [ ] Diff-stat-by-extension table pasted at the bottom

---

## Diff stat by extension

| Extension | Files | Insertions | Deletions |
| --- | ---: | ---: | ---: |
| `.go` | 22 | 2107 | 121 |
| `.json` | 1 | 7 | 2 |
| `.md` | 10 | 82 | 22 |
| `.ttf` | 1 | Binary | Binary |
| `.woff2` | 2 | Binary | Binary |
| **Total** | **36** | **2196** | **145** |

🤖 Generated with [Claude Code](https://claude.com/claude-code)
