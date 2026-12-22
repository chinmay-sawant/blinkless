## Summary

Fixes a line breaking bug where the space after a word counted against the line width, so lines wrapped a word early. Also closes gaps in form controls, list numbering, columns and vertical text.

---

## Motivation / context

- Plans: none
- Issues: none

---

## Changes

### Line breaking
- Collapsible trailing spaces hang in every fit check. Four tests that relied on the old wrapping were retuned.

### Form controls
- Inputs, ranges, buttons, progress and meter get intrinsic sizes and tracks; turned controls keep authored borders on the right sides.

### Lists
- Markers and `counter()` share one list-item counter; wrapped `li` continue numbering; `decimal-leading-zero` pads.

### Columns
- `max-height`, `column-height`/`column-wrap`, `column-fill: auto` and widows.

### Vertical text
- `shape-outside`, `vert` by `lang` and `font-feature-settings`, upright Latin.

---

## Impact

| Area | Impact |
|------|--------|
| **Performance** | Not measured; list numbers now come from one cached walk |
| **Memory** | Not measured |
| **Behavior / correctness** | Line breaks change in many documents |
| **API / CLI** | New `Font.VerticalFor` |
| **Dependencies** | None |
| **Binary size / build time** | Not measured |

---

## Breaking changes / migration

| Item | Migration |
|------|-----------|
| Lines hold more words, so committed renderings change | Regenerate samples |

---

## Test plan

- [x] Targeted `go test`, golangci-lint, `make size-check`, `node scripts/wasm-consumer-check.mjs`
- [ ] `make test`, `make golden` (left to CI)

---

## Related issues

- None

---

## Follow-ups (out of scope)

- `<select>` paints its options on one line; textarea placeholder is not painted.
- Ruby, right-to-left and `text-combine-upright` vertical text use the old layout.
- One line less than Chrome at the foot of a tall fixed-height page.
- Nested lists get extra vertical space compared with Chrome.

---

## Diff stat by extension

| Extension | Files | Insertions | Deletions |
| --- | ---: | ---: | ---: |
| `.go` | 36 | 1819 | 400 |
| `.md` | 1 | 14 | 0 |
| `.txt` | 1 | 1 | 1 |
| **Total** | **38** | **1834** | **401** |

🤖 Generated with [Claude Code](https://claude.com/claude-code)
