## Summary

Closes five gaps left after the column and vertical text work: list numbering attributes, paragraph splitting in fixed-height and image-output columns, vertical text beside floats and form controls, upright CJK in the WASM drawing list, and vertical punctuation glyphs.

---

## Motivation / context

- Plans: none
- Issues: none

---

## Changes

### Lists
- `<ol start>`, `<ol reversed>` and `<li value>` number items; author `list-item` counters still win.

### Columns
- The block-flow fragmenter now also runs for definite heights and on continuous canvases.
- Three tests changed to match Chrome: widows apply to lines of one block, the page-straddle case sets `PaginatedPDF`, and a bordered paragraph splits.

### Vertical text
- Floats and form controls stay in the vertical flow.
- Upright text uses the font's `vert` glyphs.
- The WASM drawing list emits one unrotated text entry per upright glyph.

---

## Impact

| Area | Impact |
|------|--------|
| **Performance** | Not measured |
| **Memory** | A second copy of the character map per font used upright |
| **Behavior / correctness** | As above |
| **API / CLI** | New `Font.HasVerticalForm`; `UprightGlyphs` takes it as an optional last argument; drawing list `ops` is no longer one-to-one with native ops for upright runs |
| **Dependencies** | None |
| **Binary size / build time** | Not measured |

---

## Breaking changes / migration

| Item | Migration |
|------|-----------|
| None | - |

---

## Test plan

- [x] Targeted `go test -run` on the tests covering each change
- [x] `node scripts/wasm-consumer-check.mjs`
- [ ] `make test`, `make golden`, `make lint` (left to CI)

---

## Screenshots / sample output

Rendered cases were compared with headless Chrome by eye.

---

## Related issues

- None

---

## Follow-ups (out of scope)

- `counter(list-item)` in generated content, `li` wrapped in a `div`, `decimal-leading-zero`.
- `column-height` / `column-wrap` rows and `max-height` without `height` still do not split the same way.
- Vertical text: unsized form controls have no intrinsic size, turned controls turn their padding and borders, some columns wrap a word early, `shape-outside` is ignored, `lang`-specific vertical forms are not chosen.

---

## Diff stat by extension

| Extension | Files | Insertions | Deletions |
| --- | ---: | ---: | ---: |
| `.go` | 23 | 1529 | 135 |
| `.md` | 2 | 15 | 2 |
| **Total** | **25** | **1544** | **137** |

🤖 Generated with [Claude Code](https://claude.com/claude-code)
