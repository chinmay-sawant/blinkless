## Summary

Second half of the layout parity work: right-to-left text, form controls, vertical text, page-foot fitting and the CSS footnote model, plus what painters need to draw `filter`, projected images and `mask-border` correctly.

---

## Motivation / context

- Plans: none
- Issues: none

---

## Changes

### Text and layout

- Bidi line order, mirroring, `bdo` override, logical `text-align`, RTL spans and image output.
- `text-box` trimming, blank lines from `br`, isolate ordering, trailing spaces in avoid groups and RTL lines.
- Table widths, cell width, collapsed rows, nested list margins, list type, select, list box and placeholders.
- Lines that fit at the page foot stay there. Vertical combine, ruby and Latin RTL columns.

### Footnotes

- Call, marker and body follow the CSS generated content model.

### Paint data

- Clipped gradient text keeps its tint and outline colour. Upright vertical gradients cover their column.
- New `Options.HostFilters`: images are left unfiltered for a painter that filters groups itself.
- New `Options.ProjectImages`: a paginated result keeps the 3D projection on image operations. A perspective image no longer fails the whole display list.
- `mask-border-repeat: space` tiles span the frame thickness.

---

## Impact

| Area | Impact |
|------|--------|
| **Behavior / correctness** | Line breaks, table widths and footnote placement change in many documents |
| **API / CLI** | Two new layout options, both off by default |
| **Dependencies** | None |
| **Performance, memory, binary size** | Not measured |

---

## Breaking changes / migration

| Item | Migration |
|------|-----------|
| Renderings reflow | Regenerate pinned outputs |

---

## Test plan

- [x] `go test ./internal/layout ./internal/css ./layout`
- [x] `make lint`
- [ ] Full suite (CI)

---

## Related issues

- None

---

## Follow-ups (out of scope)

- `-webkit-mask-box-image` keeps the frame centre only with `fill`; Chrome always keeps it.

---

## Diff stat by extension

| Extension | Files | Insertions | Deletions |
| --- | ---: | ---: | ---: |
| `.go` | 109 | 4596 | 337 |
| `.md` | 4 | 114 | 6 |
| `.mod` | 1 | 1 | 1 |
| `.txt` | 1 | 1 | 1 |
| No extension | 1 | 1 | 0 |
| **Total** | **116** | **4713** | **345** |

🤖 Generated with [Claude Code](https://claude.com/claude-code)
